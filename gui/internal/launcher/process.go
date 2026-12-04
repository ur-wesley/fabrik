package launcher

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// LaunchHooks provides runtime callbacks for URL opening and log persistence.
type LaunchHooks struct {
	BrowserOpen func(string) error
	OnLog       func(LogEvent)
	OnState     func(ActionStateEvent)
}

type stackHandle struct {
	cancel context.CancelFunc
}

type trackedEntry struct {
	cancel  context.CancelFunc
	info    RunningProcess
	stopped atomic.Bool
}

// Manager owns spawned processes, PID tracking, log streaming, and stack cancellation.
type Manager struct {
	emit        events.Emitter
	processes   map[int]*trackedEntry
	stackCancel map[string]*stackHandle
	seq         atomic.Uint64
	mu          sync.RWMutex
}

// NewManager constructs a launcher Manager using emit for live log and state events.
func NewManager(emit events.Emitter) *Manager {
	if emit == nil {
		emit = events.Nop()
	}
	return &Manager{
		emit:        emit,
		processes:   make(map[int]*trackedEntry),
		stackCancel: make(map[string]*stackHandle),
	}
}

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

// ListRunning returns currently tracked processes, pruning any that already exited,
// and attaches active listening ports discovered for each process tree.
func (m *Manager) ListRunning() []RunningProcess {
	m.mu.Lock()
	out := make([]RunningProcess, 0, len(m.processes))
	pids := make([]int, 0, len(m.processes))
	for pid, entry := range m.processes {
		if !isPIDAlive(pid) {
			delete(m.processes, pid)
			continue
		}
		out = append(out, entry.info)
		pids = append(pids, pid)
	}
	m.mu.Unlock()

	if len(pids) == 0 {
		return out
	}
	portsByRoot := snapshotListeningPortsByPIDTree(pids)
	for i := range out {
		if ports := portsByRoot[out[i].PID]; len(ports) > 0 {
			out[i].Ports = ports
		}
	}
	return out
}

// StopProcess terminates a tracked process tree by PID.
func (m *Manager) StopProcess(pid int) error {
	if pid <= 0 {
		return errors.New("invalid process id")
	}
	m.mu.Lock()
	entry, ok := m.processes[pid]
	if ok && entry != nil {
		entry.stopped.Store(true)
		if entry.cancel != nil {
			entry.cancel()
		}
		delete(m.processes, pid)
	}
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("process %d is not tracked by launcher", pid)
	}
	err := terminatePIDTree(pid)
	if err == nil && entry != nil {
		m.emitState(ActionStateEvent{
			RunID:     entry.info.RunID,
			StackID:   entry.info.StackID,
			ActionID:  entry.info.ActionID,
			Status:    "cancelled",
			PID:       pid,
			Timestamp: nowRFC3339(),
		}, nil)
	}
	return err
}

// StopStack cancels an active stack execution and stops all tracked processes for stackID.
func (m *Manager) StopStack(stackID string) error {
	m.mu.Lock()
	if handle, ok := m.stackCancel[stackID]; ok && handle != nil && handle.cancel != nil {
		handle.cancel()
		delete(m.stackCancel, stackID)
	}
	var pids []int
	for pid, entry := range m.processes {
		if entry.info.StackID == stackID {
			pids = append(pids, pid)
		}
	}
	m.mu.Unlock()

	var errs []string
	for _, pid := range pids {
		if err := m.StopProcess(pid); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// Shutdown cancels running stack contexts on app exit. Detached launches stay alive.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	for id, handle := range m.stackCancel {
		if handle != nil && handle.cancel != nil {
			handle.cancel()
		}
		delete(m.stackCancel, id)
	}
	m.mu.Unlock()
}

// LaunchSingle executes or opens a single target according to req.Kind and req.Action.
func (m *Manager) LaunchSingle(ctx context.Context, req LaunchRequest, hooks LaunchHooks) (LaunchResult, error) {
	if ctx == nil {
		return LaunchResult{Success: false, Message: "nil context"}, errors.New("launcher: nil context")
	}
	vars := req.Variables
	target := strings.TrimSpace(SubstituteVariables(req.Target, vars))
	rawArgs := strings.TrimSpace(SubstituteVariables(req.RawArgs, vars))
	args := SubstituteArgs(req.Args, vars)
	if len(args) == 0 && rawArgs != "" {
		parsed, err := SplitCommandArgs(rawArgs)
		if err != nil {
			return LaunchResult{Success: false, Message: err.Error()}, err
		}
		args = parsed
	}
	workingDir := strings.TrimSpace(SubstituteVariables(req.WorkingDir, vars))

	switch req.Kind {
	case KindURL:
		if err := OpenURL(target, hooks.BrowserOpen); err != nil {
			return LaunchResult{Success: false, Message: err.Error()}, err
		}
		return LaunchResult{Success: true, Message: "Opened URL: " + target}, nil

	case KindDir:
		return m.launchDirectoryTarget(req, target)

	case KindFile, KindImage:
		return m.launchFileTarget(req, target)

	case KindDelay:
		return launchDelayTarget(ctx, req)

	case KindBinary, KindCLI, KindCommand, KindTool, "":
		if req.Action == ActionReveal {
			abs := normalizeAbsPath(target)
			if err := RevealFile(abs); err != nil {
				return LaunchResult{Success: false, Message: err.Error()}, err
			}
			return LaunchResult{Success: true, Message: "Revealed: " + abs}, nil
		}
		return m.launchProcess(ctx, req, target, args, workingDir, hooks)

	case KindStack:
		err := fmt.Errorf("stack kind requires ExecuteStack, not LaunchSingle")
		return LaunchResult{Success: false, Message: err.Error()}, err

	default:
		err := fmt.Errorf("unsupported launch kind %q", req.Kind)
		return LaunchResult{Success: false, Message: err.Error()}, err
	}
}

// launchDirectoryTarget opens a folder in the editor or the system file browser.
func (m *Manager) launchDirectoryTarget(req LaunchRequest, target string) (LaunchResult, error) {
	if req.Action == ActionEditor {
		abs := normalizeAbsPath(target)
		if err := OpenInEditor(abs, 0, 0, req.EditorPreset, req.CustomEditor); err != nil {
			return LaunchResult{Success: false, Message: err.Error()}, err
		}
		return LaunchResult{Success: true, Message: "Opened folder in editor: " + abs}, nil
	}
	if err := OpenDirectory(target); err != nil {
		return LaunchResult{Success: false, Message: err.Error()}, err
	}
	return LaunchResult{Success: true, Message: "Opened folder: " + target}, nil
}

// launchFileTarget reveals or opens a file according to req.Action.
func (m *Manager) launchFileTarget(req LaunchRequest, target string) (LaunchResult, error) {
	abs := normalizeAbsPath(target)
	if abs == "" {
		err := errors.New("empty file path")
		return LaunchResult{Success: false, Message: err.Error()}, err
	}
	var err error
	switch req.Action {
	case ActionReveal:
		err = RevealFile(abs)
	case ActionEditor:
		err = OpenInEditor(abs, 0, 0, req.EditorPreset, req.CustomEditor)
	case ActionDefault, ActionLaunch, ActionOpen:
		err = OpenSystemDefault(abs)
	default:
		err = OpenSystemDefault(abs)
	}
	if err != nil {
		return LaunchResult{Success: false, Message: err.Error()}, err
	}
	return LaunchResult{Success: true, Message: "Opened: " + abs}, nil
}

// launchDelayTarget waits for req.DurationMs unless ctx is cancelled first.
func launchDelayTarget(ctx context.Context, req LaunchRequest) (LaunchResult, error) {
	ms := req.DurationMs
	if ms < 0 {
		ms = 0
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return LaunchResult{Success: false, Message: "Delay cancelled"}, ctx.Err()
	case <-timer.C:
		return LaunchResult{Success: true, Message: fmt.Sprintf("Delayed %d ms", ms)}, nil
	}
}

func (m *Manager) launchProcess(
	ctx context.Context,
	req LaunchRequest,
	target string,
	args []string,
	workingDir string,
	hooks LaunchHooks,
) (LaunchResult, error) {
	if target == "" {
		err := errors.New("command or binary path is empty")
		return LaunchResult{Success: false, Message: err.Error()}, err
	}

	program, effectiveArgs, splitErr := SplitCommandAndArgs(target, args)
	if splitErr != nil {
		return LaunchResult{Success: false, Message: splitErr.Error()}, splitErr
	}

	cwd, cwdErr := resolveProcessWorkingDir(workingDir, program, req.RepoPath)
	if cwdErr != nil {
		return LaunchResult{Success: false, Message: cwdErr.Error()}, cwdErr
	}
	resolvedBin, _, found := ResolveExecutable(program, cwd, req.ExtraPaths)
	if !found {
		err := fmt.Errorf("%q not found on disk or PATH", program)
		return LaunchResult{Success: false, Message: err.Error()}, err
	}

	execBin, execArgs := buildOSSpawnCommand(resolvedBin, effectiveArgs)
	env := buildProcessEnv(req.Variables, req.ExtraPaths)

	// Only fire-and-forget detached launches (not tracking PID/output) skip stdio pipes.
	if req.Detached && !req.TrackProcess {
		return m.launchDetachedProcess(execBin, execArgs, cwd, env, req, resolvedBin)
	}

	return m.launchTrackedProcess(ctx, req, execBin, execArgs, cwd, env, resolvedBin, hooks)
}

// launchTrackedProcess starts a child with stdio pipes, registers it, and streams output.
func (m *Manager) launchTrackedProcess(
	ctx context.Context,
	req LaunchRequest,
	execBin string,
	execArgs []string,
	cwd string,
	env []string,
	resolvedBin string,
	hooks LaunchHooks,
) (LaunchResult, error) {
	var runCtx context.Context
	var cancel context.CancelFunc
	if req.TimeoutSecs > 0 {
		runCtx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutSecs)*time.Second)
	} else {
		runCtx, cancel = context.WithCancel(ctx)
	}

	cmd := exec.CommandContext(runCtx, execBin, execArgs...) //nolint:gosec // resolved binary, validated args
	if cwd != "" {
		cmd.Dir = cwd
	}
	if len(env) > 0 {
		cmd.Env = env
	}
	proc.HideWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return LaunchResult{Success: false, Message: err.Error()}, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		//nolint:errcheck // best-effort pipe cleanup on launch failure
		_ = stdout.Close()
		cancel()
		return LaunchResult{Success: false, Message: err.Error()}, err
	}

	if err := cmd.Start(); err != nil {
		//nolint:errcheck // best-effort pipe cleanup on launch failure
		_ = stdout.Close()
		//nolint:errcheck // best-effort pipe cleanup on launch failure
		_ = stderr.Close()
		cancel()
		return LaunchResult{Success: false, Message: err.Error()}, err
	}

	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	var entry *trackedEntry
	if pid > 0 {
		entry = m.registerProcess(pid, req, resolvedBin, cwd, cancel)
	}

	m.emitState(ActionStateEvent{
		RunID:     req.RunID,
		StackID:   req.StackID,
		ActionID:  req.ActionID,
		Status:    "running",
		PID:       pid,
		Timestamp: nowRFC3339(),
	}, hooks.OnState)

	startDir := cwd
	if startDir == "" {
		startDir = "(default dir)"
	}
	m.emitLog(
		"info",
		req,
		fmt.Sprintf("Started %s (PID %d) in %s", filepath.Base(resolvedBin), pid, startDir),
		hooks.OnLog,
	)

	var wg sync.WaitGroup
	wg.Add(2)
	go m.pipeStream(&wg, stdout, "info", req, hooks.OnLog)
	go m.pipeStream(&wg, stderr, "error", req, hooks.OnLog)
	go m.reapTrackedProcess(&wg, cmd, pid, entry, req, hooks, cancel)

	return LaunchResult{
		Success:        true,
		Message:        fmt.Sprintf("Started %s (PID %d)", filepath.Base(resolvedBin), pid),
		PID:            pid,
		RunID:          req.RunID,
		ResolvedBinary: resolvedBin,
		WorkingDir:     cwd,
	}, nil
}

// launchDetachedProcess starts a fire-and-forget process without stdio pipes.
// The child outlives the parent context, so no context is attached.
func (m *Manager) launchDetachedProcess(
	execBin string,
	execArgs []string,
	cwd string,
	env []string,
	req LaunchRequest,
	resolvedBin string,
) (LaunchResult, error) {
	cmd := exec.Command(execBin, execArgs...) //nolint:noctx,gosec // detached; validated binary
	if cwd != "" {
		cmd.Dir = cwd
	}
	if len(env) > 0 {
		cmd.Env = env
	}
	if err := proc.StartDetached(cmd); err != nil {
		return LaunchResult{Success: false, Message: err.Error()}, err
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	if req.TrackProcess && pid > 0 {
		m.registerProcess(pid, req, resolvedBin, cwd, nil)
	}
	return LaunchResult{
		Success:        true,
		Message:        fmt.Sprintf("Launched %s", filepath.Base(resolvedBin)),
		PID:            pid,
		RunID:          req.RunID,
		ResolvedBinary: resolvedBin,
		WorkingDir:     cwd,
	}, nil
}

// reapTrackedProcess waits for a tracked child, then records its exit status.
func (m *Manager) reapTrackedProcess(
	wg *sync.WaitGroup,
	cmd *exec.Cmd,
	pid int,
	entry *trackedEntry,
	req LaunchRequest,
	hooks LaunchHooks,
	cancel context.CancelFunc,
) {
	wg.Wait()
	waitErr := cmd.Wait()
	cancel()
	if pid > 0 {
		m.mu.Lock()
		delete(m.processes, pid)
		m.mu.Unlock()
	}
	if entry != nil && entry.stopped.Load() {
		return
	}
	code := 0
	status := "completed"
	errMsg := ""
	if waitErr != nil {
		status = "failed"
		errMsg = waitErr.Error()
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			code = -1
		}
		m.emitLog(
			"error",
			req,
			fmt.Sprintf("Process exited with code %d: %s", code, RedactSecrets(errMsg, req.Secrets)),
			hooks.OnLog,
		)
	} else {
		m.emitLog(
			"info",
			req,
			fmt.Sprintf("Process exited cleanly (code %d)", code),
			hooks.OnLog,
		)
	}
	m.emitState(ActionStateEvent{
		RunID:     req.RunID,
		StackID:   req.StackID,
		ActionID:  req.ActionID,
		Status:    status,
		PID:       pid,
		ExitCode:  &code,
		Error:     errMsg,
		Timestamp: nowRFC3339(),
	}, hooks.OnState)
}

func (m *Manager) registerProcess(pid int, req LaunchRequest, bin, cwd string, cancel context.CancelFunc) *trackedEntry {
	seq := m.seq.Add(1)
	name := strings.TrimSpace(req.ActionName)
	if name == "" {
		name = filepath.Base(bin)
	}
	entry := &trackedEntry{
		info: RunningProcess{
			ID:         fmt.Sprintf("%d-%d", pid, seq),
			StackID:    req.StackID,
			ActionID:   req.ActionID,
			ActionName: name,
			PID:        pid,
			RunID:      req.RunID,
			Command:    bin,
			WorkingDir: cwd,
			StartedAt:  nowRFC3339(),
			Status:     "running",
		},
		cancel: cancel,
	}
	m.mu.Lock()
	m.processes[pid] = entry
	m.mu.Unlock()
	return entry
}

func (m *Manager) emitLog(level string, req LaunchRequest, rawMsg string, sink func(LogEvent)) {
	redacted := RedactSecrets(rawMsg, req.Secrets)
	line, _ := stripANSIAndControl(redacted)
	ev := LogEvent{
		RunID:     req.RunID,
		StackID:   req.StackID,
		ActionID:  req.ActionID,
		Level:     level,
		Message:   line,
		Timestamp: nowRFC3339(),
	}
	m.emit.Emit("launcher:log", ev)
	if sink != nil {
		sink(ev)
	}
}

func scanLinesCRLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		adv := i + 1
		if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			adv++
		}
		return adv, data[0:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

const (
	maxLauncherLogLineBytes  = 16 * 1024
	launcherLogBatchMaxBytes = 32 * 1024
	launcherLogBatchInterval = 50 * time.Millisecond
)

func truncateLauncherLogLine(line string) string {
	if len(line) <= maxLauncherLogLineBytes {
		return line
	}
	return line[:maxLauncherLogLineBytes] + "… [truncated]"
}

func (m *Manager) pipeStream(
	wg *sync.WaitGroup,
	r io.Reader,
	level string,
	req LaunchRequest,
	sink func(LogEvent),
) {
	defer wg.Done()
	lineCh := make(chan string, 64)
	go func() {
		defer close(lineCh)
		scanner := bufio.NewScanner(r)
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, 512*1024)
		scanner.Split(scanLinesCRLF)
		for scanner.Scan() {
			decoded := decodeCapturedBytes(scanner.Bytes())
			cleaned, hadEscape := stripANSIAndControl(decoded)
			if hadEscape && strings.TrimSpace(cleaned) == "" {
				continue
			}
			lineCh <- truncateLauncherLogLine(cleaned)
		}
	}()

	ticker := time.NewTicker(launcherLogBatchInterval)
	defer ticker.Stop()

	var batch strings.Builder
	dropped := 0
	flush := func() {
		if batch.Len() == 0 && dropped == 0 {
			return
		}
		if dropped > 0 {
			if batch.Len() > 0 {
				batch.WriteByte('\n')
			}
			fmt.Fprintf(&batch, "[truncated %d lines during log burst]", dropped)
			dropped = 0
		}
		msg := batch.String()
		batch.Reset()
		m.emitLog(level, req, msg, sink)
	}

	for {
		select {
		case line, ok := <-lineCh:
			if !ok {
				flush()
				return
			}
			addLen := len(line)
			if batch.Len() > 0 {
				addLen++
			}
			if batch.Len()+addLen > launcherLogBatchMaxBytes {
				if batch.Len() == 0 {
					m.emitLog(level, req, line, sink)
				} else {
					dropped++
				}
				continue
			}
			if batch.Len() > 0 {
				batch.WriteByte('\n')
			}
			batch.WriteString(line)
		case <-ticker.C:
			flush()
		}
	}
}

func (m *Manager) emitState(ev ActionStateEvent, sink func(ActionStateEvent)) {
	m.emit.Emit("launcher:action-state", ev)
	if sink != nil {
		sink(ev)
	}
}

func buildOSSpawnCommand(resolvedBin string, args []string) (string, []string) {
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(resolvedBin))
		switch ext {
		case ".bat", ".cmd":
			out := make([]string, 0, len(args)+2)
			out = append(out, "/C", resolvedBin)
			out = append(out, args...)
			return "cmd.exe", out
		case ".ps1":
			out := make([]string, 0, len(args)+5)
			out = append(out, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", resolvedBin)
			out = append(out, args...)
			return "powershell.exe", out
		}
	}
	return resolvedBin, args
}

func resolveProcessWorkingDir(workingDir, program, repoPath string) (string, error) {
	if trimmed := strings.TrimSpace(workingDir); trimmed != "" {
		abs := normalizeAbsPath(trimmed)
		fi, err := os.Stat(abs)
		if err != nil || !fi.IsDir() {
			return "", fmt.Errorf("working directory does not exist: %s", abs)
		}
		return abs, nil
	}
	if filepath.IsAbs(repopath.ExpandHome(program)) {
		dir := filepath.Dir(repopath.ExpandHome(program))
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir, nil
		}
	}
	if trimmedRepo := strings.TrimSpace(repoPath); trimmedRepo != "" {
		abs := normalizeAbsPath(trimmedRepo)
		if fi, err := os.Stat(abs); err == nil && fi.IsDir() {
			return abs, nil
		}
	}
	return "", nil
}

func normalizeAbsPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	cleaned := repopath.CleanAbs(trimmed)
	if cleaned != "" {
		return cleaned
	}
	return filepath.Clean(repopath.ExpandHome(trimmed))
}

func buildProcessEnv(vars map[string]string, extraPaths []string) []string {
	if len(vars) == 0 && len(extraPaths) == 0 {
		return nil
	}
	base := os.Environ()
	envMap := make(map[string]string, len(base)+len(vars))
	var keys []string
	for _, item := range base {
		k, v, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if _, exists := envMap[k]; !exists {
			keys = append(keys, k)
		}
		envMap[k] = v
	}
	for k, v := range vars {
		if _, exists := envMap[k]; !exists {
			keys = append(keys, k)
		}
		envMap[k] = v
	}
	if len(extraPaths) > 0 {
		mergeExtraPaths(envMap, &keys, extraPaths)
	}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+envMap[k])
	}
	return out
}

// mergeExtraPaths prepends extraPaths to PATH in envMap, tracking key order in keys.
func mergeExtraPaths(envMap map[string]string, keys *[]string, extraPaths []string) {
	pathKey := "PATH"
	for k := range envMap {
		if strings.EqualFold(k, "PATH") {
			pathKey = k
			break
		}
	}
	cur := envMap[pathKey]
	sep := string(os.PathListSeparator)
	var cleanExtra []string
	for _, p := range extraPaths {
		if t := strings.TrimSpace(p); t != "" {
			cleanExtra = append(cleanExtra, repopath.ExpandHome(t))
		}
	}
	if len(cleanExtra) == 0 {
		return
	}
	if cur != "" {
		envMap[pathKey] = strings.Join(cleanExtra, sep) + sep + cur
	} else {
		envMap[pathKey] = strings.Join(cleanExtra, sep)
	}
	if !containsKey(*keys, pathKey) {
		*keys = append(*keys, pathKey)
	}
}

func containsKey(keys []string, target string) bool {
	for _, k := range keys {
		if k == target {
			return true
		}
	}
	return false
}
