package canvasacp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// acpWorkspaceFS implements the client side of ACP `fs/*` with a
// workspace-scoped sandbox: paths resolve under root and `..` escapes are
// rejected. Read-only mode rejects writes with JSON-RPC error -32001.
func acpResolveWorkspacePath(root, p string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("fabrik: path is required")
	}
	var abs string
	if filepath.IsAbs(p) {
		abs = filepath.Clean(p)
	} else {
		abs = filepath.Join(absRoot, filepath.FromSlash(p))
	}
	abs = filepath.Clean(abs)
	rel, err := filepath.Rel(absRoot, abs)
	if err != nil {
		return "", fmt.Errorf("fabrik: path escapes workspace")
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("fabrik: path escapes workspace")
	}
	return abs, nil
}

type acpFSReadParams struct {
	Path  string `json:"path"`
	Line  *int   `json:"line,omitempty"`
	Limit *int   `json:"limit,omitempty"`
}

type acpFSWriteParams struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func acpIsReadOnly(accessMode string) bool {
	m := strings.ToLower(strings.TrimSpace(accessMode))
	return m == "read-only" || m == "readonly"
}

func acpHandleFSRead(root string, params json.RawMessage) (any, *acpRPCError) {
	var p acpFSReadParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &acpRPCError{Code: -32602, Message: "invalid fs/read_text_file params"}
	}
	abs, err := acpResolveWorkspacePath(root, p.Path)
	if err != nil {
		return nil, &acpRPCError{Code: -32602, Message: err.Error()}
	}
	//nolint:gosec // G304: path is sandboxed to the workspace root above.
	raw, err := os.ReadFile(filepath.Clean(abs))
	if err != nil {
		return nil, &acpRPCError{Code: -32000, Message: err.Error()}
	}
	text := string(raw)
	if p.Line != nil || p.Limit != nil {
		lines := strings.Split(text, "\n")
		start := 0
		if p.Line != nil && *p.Line > 1 {
			start = *p.Line - 1
		}
		if start < 0 {
			start = 0
		}
		if start > len(lines) {
			start = len(lines)
		}
		end := len(lines)
		if p.Limit != nil && *p.Limit >= 0 {
			end = start + *p.Limit
			if end > len(lines) {
				end = len(lines)
			}
		}
		text = strings.Join(lines[start:end], "\n")
	}
	return map[string]any{"content": text}, nil
}

func acpHandleFSWrite(root, accessMode string, params json.RawMessage) (any, *acpRPCError) {
	if acpIsReadOnly(accessMode) {
		return nil, &acpRPCError{Code: acpReadOnlyErrorCode, Message: "fabrik: writes are disabled in read-only mode"}
	}
	var p acpFSWriteParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &acpRPCError{Code: -32602, Message: "invalid fs/write_text_file params"}
	}
	abs, err := acpResolveWorkspacePath(root, p.Path)
	if err != nil {
		return nil, &acpRPCError{Code: -32602, Message: err.Error()}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		return nil, &acpRPCError{Code: -32000, Message: err.Error()}
	}
	if err := os.WriteFile(abs, []byte(p.Content), 0o644); err != nil {
		return nil, &acpRPCError{Code: -32000, Message: err.Error()}
	}
	return map[string]any{}, nil
}

// ---------------------------------------------------------------------------
// Managed terminal/* subsystem.
// ---------------------------------------------------------------------------

const acpDefaultTerminalOutputLimit = 64 * 1024

type acpTerminalEntry struct {
	id        string
	command   string
	cwd       string
	cmd       *exec.Cmd
	mu        sync.Mutex
	buf       []byte
	limit     int
	done      chan struct{}
	exitCode  *int
	truncated bool
}

func (e *acpTerminalEntry) appendBytes(p []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.limit <= 0 {
		e.limit = acpDefaultTerminalOutputLimit
	}
	e.buf = append(e.buf, p...)
	if len(e.buf) > e.limit {
		e.buf = append([]byte(nil), e.buf[len(e.buf)-e.limit:]...)
		e.truncated = true
	}
}

func (e *acpTerminalEntry) snapshot() (string, *int, bool, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := string(append([]byte(nil), e.buf...))
	var code *int
	if e.exitCode != nil {
		c := *e.exitCode
		code = &c
	}
	select {
	case <-e.done:
		return out, code, false, e.truncated
	default:
		return out, code, true, e.truncated
	}
}

type acpTerminalManager struct {
	terms     map[string]*acpTerminalEntry
	mu        sync.Mutex
	next      int
	readOnly  bool
	outputCap int
}

func newACPTerminalManager(readOnly bool) *acpTerminalManager {
	return &acpTerminalManager{terms: map[string]*acpTerminalEntry{}, readOnly: readOnly, outputCap: acpDefaultTerminalOutputLimit}
}

func (m *acpTerminalManager) setReadOnly(ro bool) {
	m.mu.Lock()
	m.readOnly = ro
	m.mu.Unlock()
}

func (m *acpTerminalManager) isReadOnly() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.readOnly
}

type acpTerminalCreateParams struct {
	Command         json.RawMessage   `json:"command,omitempty"`
	Args            []string          `json:"args,omitempty"`
	Cwd             string            `json:"cwd,omitempty"`
	Env             map[string]string `json:"env,omitempty"`
	OutputByteLimit *int              `json:"outputByteLimit,omitempty"`
	OutputByteLimitAlt *int           `json:"output_byte_limit,omitempty"`
}

// create spawns a process for terminal/create params.
func (m *acpTerminalManager) create(workspace string, params json.RawMessage) (string, *acpRPCError) {
	if m.isReadOnly() {
		return "", &acpRPCError{Code: acpReadOnlyErrorCode, Message: "fabrik: terminal commands are disabled in read-only mode"}
	}
	var p acpTerminalCreateParams
	if err := json.Unmarshal(params, &p); err != nil {
		return "", &acpRPCError{Code: -32602, Message: "invalid terminal/create params"}
	}
	bin, args, display := acpParseTerminalCommand(p.Command, p.Args)
	if strings.TrimSpace(bin) == "" && strings.TrimSpace(display) == "" {
		return "", &acpRPCError{Code: -32602, Message: "terminal/create needs a command"}
	}
	cwd := strings.TrimSpace(p.Cwd)
	if cwd == "" {
		cwd = strings.TrimSpace(workspace)
	}
	limit := m.outputCap
	if p.OutputByteLimit != nil && *p.OutputByteLimit > 0 {
		limit = *p.OutputByteLimit
	} else if p.OutputByteLimitAlt != nil && *p.OutputByteLimitAlt > 0 {
		limit = *p.OutputByteLimitAlt
	}
	if limit <= 0 {
		limit = acpDefaultTerminalOutputLimit
	}
	var cmd *exec.Cmd
	if bin == "" {
		// Shell string.
		if isWindowsOS() {
			//nolint:gosec // G204: ACP agent requested shell execution inside the workspace sandbox.
			cmd = exec.CommandContext(context.Background(), "cmd", "/C", display)
		} else {
			//nolint:gosec // G204: ACP agent requested shell execution inside the workspace sandbox.
			cmd = exec.CommandContext(context.Background(), "sh", "-c", display)
		}
	} else {
		//nolint:gosec // G204: ACP agent requested process execution inside the workspace sandbox.
		cmd = exec.CommandContext(context.Background(), bin, args...)
	}
	iexec.ConfigureProcessTree(cmd)
	if cwd != "" {
		cmd.Dir = cwd
	}
	// Pin the resolved fabrik CLI so agent shell tools resolve `fabrik` to the
	// same build as the app instead of a stale global install earlier on PATH.
	extra := append([]string(nil), fabrikBinEnvOverrides(workspace)...)
	for k, v := range p.Env {
		if strings.TrimSpace(k) == "" {
			continue
		}
		extra = append(extra, k+"="+v)
	}
	if len(extra) > 0 {
		cmd.Env = iexec.MergeEnv(os.Environ(), extra)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", &acpRPCError{Code: -32000, Message: err.Error()}
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		//nolint:errcheck,gosec // best-effort cleanup.
		stdout.Close()
		return "", &acpRPCError{Code: -32000, Message: err.Error()}
	}
	m.mu.Lock()
	m.next++
	id := fmt.Sprintf("term-%d", m.next)
	m.mu.Unlock()
	entry := &acpTerminalEntry{id: id, command: display, cwd: cwd, cmd: cmd, limit: limit, done: make(chan struct{})}
	if bin != "" && display == "" {
		entry.command = strings.TrimSpace(bin + " " + strings.Join(args, " "))
	}
	if entry.command == "" {
		entry.command = bin
	}
	m.mu.Lock()
	m.terms[id] = entry
	m.mu.Unlock()
	copyStream := func(r io.Reader) {
		buf := make([]byte, 8192)
		for {
			n, rerr := r.Read(buf)
			if n > 0 {
				entry.appendBytes(append([]byte(nil), buf[:n]...))
			}
			if rerr != nil {
				return
			}
		}
	}
	if serr := cmd.Start(); serr != nil {
		m.mu.Lock()
		delete(m.terms, id)
		m.mu.Unlock()
		return "", &acpRPCError{Code: -32000, Message: serr.Error()}
	}
	go copyStream(stdout)
	go copyStream(stderr)
	go func() {
		werr := cmd.Wait()
		code := 0
		if werr != nil {
			if ee, ok := werr.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				code = 1
			}
			entry.appendBytes([]byte("\n[" + werr.Error() + "]\n"))
		}
		entry.mu.Lock()
		c := code
		entry.exitCode = &c
		entry.mu.Unlock()
		close(entry.done)
	}()
	return id, nil
}

func acpParseTerminalCommand(cmdRaw json.RawMessage, args []string) (bin string, outArgs []string, display string) {
	if len(bytes.TrimSpace(cmdRaw)) == 0 {
		if len(args) > 0 {
			return args[0], args[1:], strings.Join(args, " ")
		}
		return "", nil, ""
	}
	var s string
	if err := json.Unmarshal(cmdRaw, &s); err == nil {
		s = strings.TrimSpace(s)
		if len(args) > 0 {
			return s, args, strings.TrimSpace(s + " " + strings.Join(args, " "))
		}
		return "", nil, s
	}
	var arr []string
	if err := json.Unmarshal(cmdRaw, &arr); err == nil && len(arr) > 0 {
		extra := append([]string(nil), arr[1:]...)
		extra = append(extra, args...)
		return arr[0], extra, strings.TrimSpace(strings.Join(append([]string{arr[0]}, extra...), " "))
	}
	return "", nil, strings.TrimSpace(string(cmdRaw))
}

func isWindowsOS() bool {
	return runtime.GOOS == "windows"
}

func runtimeIsWindows() bool { return runtime.GOOS == "windows" }

func (m *acpTerminalManager) lookup(id string) (*acpTerminalEntry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.terms[strings.TrimSpace(id)]
	return e, ok
}

func (m *acpTerminalManager) output(id string) (map[string]any, *acpRPCError) {
	e, ok := m.lookup(id)
	if !ok {
		return nil, &acpRPCError{Code: -32602, Message: fmt.Sprintf("unknown terminal %q", id)}
	}
	out, code, running, truncated := e.snapshot()
	res := map[string]any{"output": out, "truncated": truncated, "running": running}
	if code != nil {
		res["exitCode"] = *code
		res["exitStatus"] = map[string]any{"exitCode": *code}
	}
	_ = running
	return res, nil
}

func (m *acpTerminalManager) waitForExit(ctx context.Context, id string) (map[string]any, *acpRPCError) {
	e, ok := m.lookup(id)
	if !ok {
		return nil, &acpRPCError{Code: -32602, Message: fmt.Sprintf("unknown terminal %q", id)}
	}
	select {
	case <-ctx.Done():
		return nil, &acpRPCError{Code: -32000, Message: ctx.Err().Error()}
	case <-e.done:
	}
	_, code, _, _ := e.snapshot()
	c := 0
	if code != nil {
		c = *code
	}
	return map[string]any{"exitCode": c, "exitStatus": map[string]any{"exitCode": c}}, nil
}

func (m *acpTerminalManager) kill(id string) (map[string]any, *acpRPCError) {
	e, ok := m.lookup(id)
	if !ok {
		return nil, &acpRPCError{Code: -32602, Message: fmt.Sprintf("unknown terminal %q", id)}
	}
	if e.cmd != nil && e.cmd.Process != nil {
		//nolint:errcheck,gosec // best-effort kill.
		e.cmd.Process.Kill()
	}
	return map[string]any{}, nil
}

func (m *acpTerminalManager) release(id string) (map[string]any, *acpRPCError) {
	m.mu.Lock()
	e, ok := m.terms[strings.TrimSpace(id)]
	if ok {
		delete(m.terms, strings.TrimSpace(id))
	}
	m.mu.Unlock()
	if !ok {
		return nil, &acpRPCError{Code: -32602, Message: fmt.Sprintf("unknown terminal %q", id)}
	}
	select {
	case <-e.done:
	default:
		if e.cmd != nil && e.cmd.Process != nil {
			//nolint:errcheck,gosec // best-effort kill on release.
			e.cmd.Process.Kill()
		}
	}
	return map[string]any{}, nil
}

// snapshot builds a *ToolExecEvent from the terminal's current output.
func (m *acpTerminalManager) snapshot(id string) *ToolExecEvent {
	e, ok := m.lookup(id)
	if !ok {
		return nil
	}
	out, code, running, truncated := e.snapshot()
	ev := &ToolExecEvent{Command: e.command, Cwd: e.cwd, Running: running, Truncated: truncated}
	if code != nil {
		c := *code
		ev.ExitCode = &c
	}
	if out != "" {
		if c, cut := capStructuredString(out); cut {
			out = c
			ev.Truncated = true
		}
		ev.Output = outputSnippetString(out)
	}
	return ev
}

func (m *acpTerminalManager) closeAll() {
	m.mu.Lock()
	entries := make([]*acpTerminalEntry, 0, len(m.terms))
	for id, e := range m.terms {
		entries = append(entries, e)
		delete(m.terms, id)
	}
	m.mu.Unlock()
	for _, e := range entries {
		if e.cmd != nil && e.cmd.Process != nil {
			select {
			case <-e.done:
			default:
				//nolint:errcheck,gosec // best-effort teardown.
				e.cmd.Process.Kill()
			}
		}
	}
}

// acpDispatchClientRequest handles one incoming agent->client request.
// Returns (result, rpcErr, handled).
func acpDispatchClientRequest(workspace, accessMode string, terms *acpTerminalManager, method string, params json.RawMessage) (any, *acpRPCError, bool) {
	switch strings.TrimSpace(method) {
	case acpMethodFSRead:
		res, rerr := acpHandleFSRead(workspace, params)
		return res, rerr, true
	case acpMethodFSWrite:
		res, rerr := acpHandleFSWrite(workspace, accessMode, params)
		return res, rerr, true
	case acpMethodTerminalCreate:
		id, rerr := terms.create(workspace, params)
		if rerr != nil {
			return nil, rerr, true
		}
		return map[string]any{"terminalId": id}, nil, true
	case acpMethodTerminalOutput:
		var p struct {
			TerminalID string `json:"terminalId"`
			TerminalIDAlt string `json:"terminal_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &acpRPCError{Code: -32602, Message: "invalid terminal/output params"}, true
		}
		id := strings.TrimSpace(p.TerminalID)
		if id == "" {
			id = strings.TrimSpace(p.TerminalIDAlt)
		}
		res, rerr := terms.output(id)
		return res, rerr, true
	case acpMethodTerminalWait:
		var p struct {
			TerminalID string `json:"terminalId"`
			TerminalIDAlt string `json:"terminal_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &acpRPCError{Code: -32602, Message: "invalid terminal/wait_for_exit params"}, true
		}
		id := strings.TrimSpace(p.TerminalID)
		if id == "" {
			id = strings.TrimSpace(p.TerminalIDAlt)
		}
		res, rerr := terms.waitForExit(context.Background(), id)
		return res, rerr, true
	case acpMethodTerminalKill:
		var p struct {
			TerminalID string `json:"terminalId"`
			TerminalIDAlt string `json:"terminal_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &acpRPCError{Code: -32602, Message: "invalid terminal/kill params"}, true
		}
		id := strings.TrimSpace(p.TerminalID)
		if id == "" {
			id = strings.TrimSpace(p.TerminalIDAlt)
		}
		res, rerr := terms.kill(id)
		return res, rerr, true
	case acpMethodTerminalRelease:
		var p struct {
			TerminalID string `json:"terminalId"`
			TerminalIDAlt string `json:"terminal_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &acpRPCError{Code: -32602, Message: "invalid terminal/release params"}, true
		}
		id := strings.TrimSpace(p.TerminalID)
		if id == "" {
			id = strings.TrimSpace(p.TerminalIDAlt)
		}
		res, rerr := terms.release(id)
		return res, rerr, true
	default:
		return nil, nil, false
	}
}
