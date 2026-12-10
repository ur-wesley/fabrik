package canvasacp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	Line  *int   `json:"line,omitempty"`
	Limit *int   `json:"limit,omitempty"`
	Path  string `json:"path"`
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
	return map[string]any{"content": acpSliceLines(string(raw), p.Line, p.Limit)}, nil
}

// acpSliceLines applies the optional 1-based line window of fs/read_text_file.
func acpSliceLines(text string, line, limit *int) string {
	if line == nil && limit == nil {
		return text
	}
	lines := strings.Split(text, "\n")
	start := 0
	if line != nil && *line > 1 {
		start = *line - 1
	}
	start = min(max(start, 0), len(lines))
	end := len(lines)
	if limit != nil && *limit >= 0 {
		end = min(start+*limit, len(lines))
	}
	return strings.Join(lines[start:end], "\n")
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
	if err := os.WriteFile(abs, []byte(p.Content), 0o600); err != nil {
		return nil, &acpRPCError{Code: -32000, Message: err.Error()}
	}
	return map[string]any{}, nil
}

// ---------------------------------------------------------------------------
// Managed terminal/* subsystem.
// ---------------------------------------------------------------------------

const acpDefaultTerminalOutputLimit = 64 * 1024

// acpReadOnlyTerminalMessage is returned when an agent asks for shell access in read-only mode.
const acpReadOnlyTerminalMessage = "fabrik: terminal commands are disabled in read-only mode"

type acpTerminalEntry struct {
	cmd       *exec.Cmd
	done      chan struct{}
	exitCode  *int
	id        string
	command   string
	cwd       string
	buf       []byte
	limit     int
	mu        sync.Mutex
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
	return &acpTerminalManager{
		terms:     map[string]*acpTerminalEntry{},
		readOnly:  readOnly,
		outputCap: acpDefaultTerminalOutputLimit,
	}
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
	Env                map[string]string `json:"env,omitempty"`
	OutputByteLimit    *int              `json:"outputByteLimit,omitempty"`
	OutputByteLimitAlt *int              `json:"output_byte_limit,omitempty"`
	Cwd                string            `json:"cwd,omitempty"`
	Command            json.RawMessage   `json:"command,omitempty"`
	Args               []string          `json:"args,omitempty"`
}

// create spawns a process for terminal/create params.
// create spawns a process for terminal/create params.
func (m *acpTerminalManager) create(
	ctx context.Context, workspace string, params json.RawMessage,
) (string, *acpRPCError) {
	if m.isReadOnly() {
		return "", &acpRPCError{Code: acpReadOnlyErrorCode, Message: acpReadOnlyTerminalMessage}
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
	entry, rerr := m.launchTerminal(ctx, acpTerminalSpec{
		bin:       bin,
		args:      args,
		display:   display,
		cwd:       cwd,
		workspace: workspace,
		env:       p.Env,
		limit:     m.outputLimit(p),
	})
	if rerr != nil {
		return "", rerr
	}
	return entry.id, nil
}

// acpTerminalSpec carries the resolved fields of one terminal/create request.
type acpTerminalSpec struct {
	env       map[string]string
	bin       string
	display   string
	cwd       string
	workspace string
	args      []string
	limit     int
}

// outputLimit resolves the effective output cap for a create request.
func (m *acpTerminalManager) outputLimit(p acpTerminalCreateParams) int {
	limit := m.outputCap
	if p.OutputByteLimit != nil && *p.OutputByteLimit > 0 {
		limit = *p.OutputByteLimit
	} else if p.OutputByteLimitAlt != nil && *p.OutputByteLimitAlt > 0 {
		limit = *p.OutputByteLimitAlt
	}
	if limit <= 0 {
		limit = acpDefaultTerminalOutputLimit
	}
	return limit
}

// launchTerminal builds, registers, and starts one terminal process.
func (m *acpTerminalManager) launchTerminal(
	ctx context.Context, spec acpTerminalSpec,
) (*acpTerminalEntry, *acpRPCError) {
	cmd, rerr := acpBuildTerminalCmd(ctx, spec)
	if rerr != nil {
		return nil, rerr
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, &acpRPCError{Code: -32000, Message: err.Error()}
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		//nolint:errcheck,gosec // best-effort cleanup.
		stdout.Close()
		return nil, &acpRPCError{Code: -32000, Message: err.Error()}
	}
	entry := &acpTerminalEntry{
		id:      m.nextTerminalID(),
		command: acpTerminalCommandLabel(spec.bin, spec.args, spec.display),
		cwd:     spec.cwd,
		cmd:     cmd,
		limit:   spec.limit,
		done:    make(chan struct{}),
	}
	m.mu.Lock()
	m.terms[entry.id] = entry
	m.mu.Unlock()
	if serr := cmd.Start(); serr != nil {
		m.forget(entry.id)
		return nil, &acpRPCError{Code: -32000, Message: serr.Error()}
	}
	go acpCopyTerminalStream(entry, stdout)
	go acpCopyTerminalStream(entry, stderr)
	go acpAwaitTerminalExit(entry)
	return entry, nil
}

// forget drops a terminal entry that never started.
func (m *acpTerminalManager) forget(id string) {
	m.mu.Lock()
	delete(m.terms, id)
	m.mu.Unlock()
}

// nextTerminalID mints the next terminal id.
func (m *acpTerminalManager) nextTerminalID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	return fmt.Sprintf("term-%d", m.next)
}

// acpBuildTerminalCmd builds the process for one terminal/create request.
// The process intentionally outlives the triggering request, so its lifetime is
// bound to release/kill/closeAll rather than to ctx.
func acpBuildTerminalCmd(ctx context.Context, spec acpTerminalSpec) (*exec.Cmd, *acpRPCError) {
	var cmd *exec.Cmd
	switch {
	case spec.bin == "" && isWindowsOS():
		//nolint:gosec // G204: ACP agent requested shell execution inside the workspace sandbox.
		cmd = exec.CommandContext(ctx, "cmd", "/C", spec.display)
	case spec.bin == "":
		//nolint:gosec // G204: ACP agent requested shell execution inside the workspace sandbox.
		cmd = exec.CommandContext(ctx, "sh", "-c", spec.display)
	default:
		//nolint:gosec // G204: ACP agent requested process execution inside the workspace sandbox.
		cmd = exec.CommandContext(ctx, spec.bin, spec.args...)
	}
	//nolint:contextcheck // ConfigureProcessTree takes no ctx: it only installs cmd.Cancel.
	iexec.ConfigureProcessTree(cmd)
	if spec.cwd != "" {
		cmd.Dir = spec.cwd
	}
	cmd.Env = acpTerminalEnv(spec.workspace, spec.env)
	return cmd, nil
}

// acpTerminalEnv merges the fabrik pin overrides and per-request env vars.
func acpTerminalEnv(workspace string, extra map[string]string) []string {
	overrides := append([]string(nil), fabrikBinEnvOverrides(workspace)...)
	for k, v := range extra {
		if strings.TrimSpace(k) == "" {
			continue
		}
		overrides = append(overrides, k+"="+v)
	}
	if len(overrides) == 0 {
		return nil
	}
	return iexec.MergeEnv(os.Environ(), overrides)
}

// acpTerminalCommandLabel renders the command shown for a terminal entry.
func acpTerminalCommandLabel(bin string, args []string, display string) string {
	if label := strings.TrimSpace(display); label != "" {
		return label
	}
	joined := strings.TrimSpace(strings.Join(append([]string{bin}, args...), " "))
	if joined != "" {
		return joined
	}
	return strings.TrimSpace(bin)
}

// acpCopyTerminalStream appends one output stream to the terminal buffer.
func acpCopyTerminalStream(entry *acpTerminalEntry, r io.Reader) {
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

// acpAwaitTerminalExit records the exit code and closes the done channel.
func acpAwaitTerminalExit(entry *acpTerminalEntry) {
	werr := entry.cmd.Wait()
	code := 0
	if werr != nil {
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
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
	c := e.exitCodeValue()
	return map[string]any{"exitCode": c, "exitStatus": map[string]any{"exitCode": c}}, nil
}

// exitCodeValue reports the recorded exit code, or 0 when the process has not exited.
func (e *acpTerminalEntry) exitCodeValue() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.exitCode == nil {
		return 0
	}
	return *e.exitCode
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
func acpDispatchClientRequest(
	ctx context.Context, workspace, accessMode string, terms *acpTerminalManager,
	method string, params json.RawMessage,
) (any, *acpRPCError, bool) {
	switch strings.TrimSpace(method) {
	case acpMethodFSRead:
		res, rerr := acpHandleFSRead(workspace, params)
		return res, rerr, true
	case acpMethodFSWrite:
		res, rerr := acpHandleFSWrite(workspace, accessMode, params)
		return res, rerr, true
	case acpMethodTerminalCreate:
		id, rerr := terms.create(ctx, workspace, params)
		if rerr != nil {
			return nil, rerr, true
		}
		return map[string]any{"terminalId": id}, nil, true
	case acpMethodTerminalOutput:
		var p struct {
			TerminalID    string `json:"terminalId"`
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
			TerminalID    string `json:"terminalId"`
			TerminalIDAlt string `json:"terminal_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &acpRPCError{Code: -32602, Message: "invalid terminal/wait_for_exit params"}, true
		}
		id := strings.TrimSpace(p.TerminalID)
		if id == "" {
			id = strings.TrimSpace(p.TerminalIDAlt)
		}
		res, rerr := terms.waitForExit(ctx, id)
		return res, rerr, true
	case acpMethodTerminalKill:
		var p struct {
			TerminalID    string `json:"terminalId"`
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
			TerminalID    string `json:"terminalId"`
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
