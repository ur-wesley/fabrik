package terminal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aymanbagabas/go-pty"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// Manager owns active PTY terminal sessions and streams events through Emitter.
type Manager struct {
	emit       events.Emitter
	sessions   map[string]*session
	extraEnvFn func() []string
	order      []string
	counter    atomic.Uint64
	procSnap   *processTable
	procAt     time.Time
	procMu     sync.Mutex
	mu         sync.RWMutex
}

// SetExtraEnv configures a dynamic callback supplying extra environment variables
// (such as PATH/RTK_BIN overrides) for newly spawned PTY sessions.
func (m *Manager) SetExtraEnv(fn func() []string) {
	m.mu.Lock()
	m.extraEnvFn = fn
	m.mu.Unlock()
}

// NewManager creates a terminal Manager emitting output/state updates to emit.
func NewManager(emit events.Emitter) *Manager {
	if emit == nil {
		emit = events.Nop()
	}
	return &Manager{
		sessions: make(map[string]*session),
		emit:     emit,
	}
}

func clampDimensions(cols, rows int) (int, int) {
	if cols <= 0 {
		cols = defaultCols
	} else if cols < 20 {
		cols = 20
	} else if cols > 500 {
		cols = 500
	}
	if rows <= 0 {
		rows = defaultRows
	} else if rows < 5 {
		rows = 5
	} else if rows > 200 {
		rows = 200
	}
	return cols, rows
}

func resolveWorkingDir(repoPath string) (string, error) {
	norm := repopath.CleanAbs(repoPath)
	if norm != "" {
		info, err := os.Stat(norm)
		if err != nil {
			return "", fmt.Errorf("invalid project path %q: %w", repoPath, err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("project path %q is not a directory", repoPath)
		}
		return norm, nil
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home, nil
	}
	return os.Getwd()
}

func resolveSessionWorkingDir(repoPath, workingDir string) (string, error) {
	wd := strings.TrimSpace(workingDir)
	if wd == "" {
		return resolveWorkingDir(repoPath)
	}
	candidate := wd
	if !filepath.IsAbs(candidate) {
		repoNorm := repopath.CleanAbs(repoPath)
		if repoNorm != "" {
			candidate = filepath.Join(repoNorm, filepath.FromSlash(wd))
		}
	}
	norm := repopath.CleanAbs(candidate)
	info, err := os.Stat(norm)
	if err != nil {
		return "", fmt.Errorf("invalid working directory %q: %w", workingDir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("working directory %q is not a directory", workingDir)
	}
	return norm, nil
}

// DetectShells lists available interactive shell profiles on the host.
func (m *Manager) DetectShells() ([]ShellProfile, error) {
	out := DetectShells()
	if out == nil {
		out = []ShellProfile{}
	}
	return out, nil
}

const maxExitedSessionsPerRepo = 8

// detectChildTask reports the running child task of pid from a process-table
// snapshot shared by every open session for one poll tick. Without the cache
// each session's 400ms monitor would take its own snapshot/`ps` call, so N
// terminals cost N full process-table walks per tick.
func (m *Manager) detectChildTask(pid int) (bool, string) {
	m.procMu.Lock()
	now := time.Now()
	if m.procSnap == nil || now.Sub(m.procAt) >= procTableTTL {
		if table, ok := snapshotProcessTable(); ok {
			m.procSnap = table
			m.procAt = now
		} else {
			m.procSnap = nil
		}
	}
	table := m.procSnap
	m.procMu.Unlock()
	if table == nil {
		return false, ""
	}
	return table.childTask(pid)
}

func (m *Manager) pruneExitedLocked(repoKey string, keep int) {
	if keep < 0 {
		keep = 0
	}
	var exitedIDs []string
	for _, id := range m.order {
		sess := m.sessions[id]
		if sess == nil {
			continue
		}
		snap := sess.snapshot()
		if snap.Status == "exited" && (repoKey == "" || snap.RepoPath == repoKey) {
			exitedIDs = append(exitedIDs, id)
		}
	}
	excess := len(exitedIDs) - keep
	if excess <= 0 {
		return
	}
	drop := make(map[string]bool, excess)
	for i := 0; i < excess; i++ {
		id := exitedIDs[i]
		drop[id] = true
		if sess := m.sessions[id]; sess != nil {
			sess.close()
			delete(m.sessions, id)
		}
	}
	filtered := make([]string, 0, len(m.order))
	for _, id := range m.order {
		if !drop[id] {
			filtered = append(filtered, id)
		}
	}
	m.order = filtered
}

// Create spawns a new PTY-backed interactive shell rooted at req.RepoPath.
func (m *Manager) Create(req CreateRequest) (*SessionInfo, error) {
	profile, err := resolveShellProfile(req.ShellID)
	if err != nil {
		return nil, err
	}
	cwd, err := resolveSessionWorkingDir(req.RepoPath, req.WorkingDir)
	if err != nil {
		return nil, err
	}
	cols, rows := clampDimensions(req.Cols, req.Rows)

	ptmx, err := pty.New()
	if err != nil {
		return nil, fmt.Errorf("create pty: %w", err)
	}
	if err := ptmx.Resize(cols, rows); err != nil {
		// Best-effort initial sizing; session continues with default size.
		_ = err
	}

	cmd := ptmx.Command(profile.Command, profile.Args...)
	cmd.Dir = cwd
	m.mu.RLock()
	extraFn := m.extraEnvFn
	m.mu.RUnlock()
	var extraEnv []string
	if extraFn != nil {
		extraEnv = extraFn()
	}
	cmd.Env = mergeTerminalEnv(cwd, extraEnv)
	if err := cmd.Start(); err != nil {
		if cerr := ptmx.Close(); cerr != nil {
			// Best-effort cleanup; returning start error below.
			_ = cerr
		}
		return nil, fmt.Errorf("start shell %s: %w", profile.Command, err)
	}

	seqID := m.counter.Add(1)
	id := fmt.Sprintf("term-%d-%d", time.Now().UnixMilli(), seqID)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = profile.Label
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}

	sess := &session{
		info: SessionInfo{
			ID:         id,
			RepoPath:   repopath.NormalizeKey(req.RepoPath),
			ShellID:    profile.ID,
			ShellLabel: profile.Label,
			Title:      title,
			PID:        pid,
			Cols:       cols,
			Rows:       rows,
			Status:     "running",
			CreatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
		},
		pty:     ptmx,
		cmd:     cmd,
		ring:    newRingBuffer(ringBufferBytes),
		done:    make(chan struct{}),
		readyCh: make(chan struct{}),
		workDir: cwd,
	}

	repoKey := repopath.NormalizeKey(req.RepoPath)
	m.mu.Lock()
	m.pruneExitedLocked(repoKey, maxExitedSessionsPerRepo)
	m.sessions[id] = sess
	m.order = append(m.order, id)
	m.mu.Unlock()

	go pumpOutput(sess, m.emit)
	go monitorProcess(sess, m.emit, m.detectChildTask)

	if initialCmd := strings.TrimSpace(req.Command); initialCmd != "" {
		go func() {
			timer := time.NewTimer(150 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-sess.done:
				return
			case <-sess.readyCh:
			case <-timer.C:
			}
			select {
			case <-sess.done:
				return
			default:
			}
			if werr := m.Write(id, initialCmd+"\r"); werr != nil {
				data := fmt.Sprintf("\r\n[fabrik] failed to send initial command: %v\r\n", werr)
				m.emit.Emit(EventOutput, OutputEvent{
					SessionID: id,
					RepoPath:  repoKey,
					Data:      data,
					Seq:       sess.recordOutput([]byte(data)),
				})
			}
		}()
	}

	snap := sess.snapshot()
	m.emit.Emit(EventState, StateEvent{Session: snap})
	return &snap, nil
}

// List returns terminal sessions, optionally filtered to repoPath.
func (m *Manager) List(repoPath string) ([]SessionInfo, error) {
	wantRepo := repopath.NormalizeKey(repoPath)
	m.mu.RLock()
	out := make([]SessionInfo, 0, len(m.order))
	for _, id := range m.order {
		sess := m.sessions[id]
		if sess == nil {
			continue
		}
		snap := sess.snapshot()
		if wantRepo != "" && snap.RepoPath != wantRepo {
			continue
		}
		out = append(out, snap)
	}
	m.mu.RUnlock()
	return out, nil
}

// Write forwards user input bytes to the session PTY.
func (m *Manager) Write(sessionID, data string) error {
	sess, err := m.find(sessionID)
	if err != nil {
		return err
	}
	if data == "" {
		return nil
	}
	sess.mu.Lock()
	if sess.info.Status != "running" {
		sess.mu.Unlock()
		return errors.New("terminal session is not running")
	}
	ptmx := sess.pty
	if ptmx == nil {
		sess.mu.Unlock()
		return errors.New("terminal pty is closed")
	}
	captureSubmittedInputLine(sess, data)
	sess.mu.Unlock()
	_, werr := io.WriteString(ptmx, data)
	return werr
}

// Resize updates the backend PTY dimensions.
func (m *Manager) Resize(sessionID string, cols, rows int) error {
	sess, err := m.find(sessionID)
	if err != nil {
		return err
	}
	c, r := clampDimensions(cols, rows)
	sess.mu.Lock()
	ptmx := sess.pty
	sess.info.Cols = c
	sess.info.Rows = r
	sess.mu.Unlock()
	if ptmx == nil {
		return nil
	}
	return ptmx.Resize(c, r)
}

// Buffer returns the buffered PTY output for replay.
func (m *Manager) Buffer(sessionID string) (string, error) {
	snap, err := m.BufferSnapshot(sessionID)
	if err != nil {
		return "", err
	}
	return snap.Data, nil
}

// BufferSnapshot returns the replay buffer with the sequence number of the last chunk it contains.
// Live output events with a Seq at or below it are already in Data.
func (m *Manager) BufferSnapshot(sessionID string) (BufferSnapshot, error) {
	sess, err := m.find(sessionID)
	if err != nil {
		return BufferSnapshot{}, err
	}
	return sess.bufferSnapshot(), nil
}

// Info returns the current info of one session, including its repo path.
func (m *Manager) Info(sessionID string) (SessionInfo, error) {
	sess, err := m.find(sessionID)
	if err != nil {
		return SessionInfo{}, err
	}
	return sess.snapshot(), nil
}

// SendSignal sends INT, EOF, or KILL to an active session.
func (m *Manager) SendSignal(sessionID, signal string) error {
	sess, err := m.find(sessionID)
	if err != nil {
		return err
	}
	switch strings.ToUpper(strings.TrimSpace(signal)) {
	case "INT", "SIGINT":
		return m.Write(sessionID, "\x03")
	case "EOF":
		return m.Write(sessionID, "\x04")
	case "KILL", "SIGKILL":
		sess.mu.Lock()
		cmd := sess.cmd
		sess.mu.Unlock()
		if cmd != nil && cmd.Process != nil {
			return cmd.Process.Kill()
		}
		return nil
	default:
		return fmt.Errorf("unsupported terminal signal %q", signal)
	}
}

// Close terminates a terminal session and removes it from the manager.
func (m *Manager) Close(sessionID string) error {
	m.mu.Lock()
	sess, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
		filtered := make([]string, 0, len(m.order))
		for _, id := range m.order {
			if id != sessionID {
				filtered = append(filtered, id)
			}
		}
		m.order = filtered
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	sess.close()
	return nil
}

// CloseRepo closes all terminal sessions belonging to repoPath.
func (m *Manager) CloseRepo(repoPath string) error {
	want := repopath.NormalizeKey(repoPath)
	if want == "" {
		return nil
	}
	var toClose []*session
	m.mu.Lock()
	kept := make([]string, 0, len(m.order))
	for _, id := range m.order {
		sess := m.sessions[id]
		if sess != nil && sess.snapshot().RepoPath == want {
			delete(m.sessions, id)
			toClose = append(toClose, sess)
			continue
		}
		kept = append(kept, id)
	}
	m.order = kept
	m.mu.Unlock()
	for _, sess := range toClose {
		sess.close()
	}
	return nil
}

// CloseByDirPrefix closes every terminal session whose repo path or working
// directory lives inside dir. Wave 4 worktree teardown (E8) calls this
// before `git worktree remove` so open PTY shells never lock the worktree on
// disk. Matching is prefix-based on normalized keys (case-insensitive on
// Windows), so a session rooted at the repo but cwd'd into the worktree is
// still caught.
func (m *Manager) CloseByDirPrefix(dir string) {
	prefix := repopath.NormalizeKey(dir)
	if prefix == "" {
		return
	}
	sep := string(filepath.Separator)
	var toClose []*session
	m.mu.Lock()
	kept := make([]string, 0, len(m.order))
	for _, id := range m.order {
		sess := m.sessions[id]
		if sess == nil {
			continue
		}
		sess.mu.Lock()
		repo, work := sess.info.RepoPath, repopath.NormalizeKey(sess.workDir)
		sess.mu.Unlock()
		if dirContains(prefix, repo, sep) || (work != "" && dirContains(prefix, work, sep)) {
			delete(m.sessions, id)
			toClose = append(toClose, sess)
			continue
		}
		kept = append(kept, id)
	}
	m.order = kept
	m.mu.Unlock()
	for _, sess := range toClose {
		sess.close()
	}
}

// dirContains reports whether path equals prefix or lives beneath it.
func dirContains(prefix, path, sep string) bool {
	if path == "" {
		return false
	}
	return path == prefix || strings.HasPrefix(path, prefix+sep)
}

// Shutdown closes all active PTY sessions cleanly.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	all := make([]*session, 0, len(m.sessions))
	for id, sess := range m.sessions {
		all = append(all, sess)
		delete(m.sessions, id)
	}
	m.order = nil
	m.mu.Unlock()
	for _, sess := range all {
		sess.close()
	}
}

// ActiveCounts returns running terminal task counts grouped by repo path.
func (m *Manager) ActiveCounts() map[string]int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]int)
	for _, sess := range m.sessions {
		snap := sess.snapshot()
		if snap.Status == "running" && snap.RunningTask {
			out[snap.RepoPath]++
		}
	}
	return out
}

func (m *Manager) find(sessionID string) (*session, error) {
	m.mu.RLock()
	sess, ok := m.sessions[sessionID]
	m.mu.RUnlock()
	if !ok || sess == nil {
		return nil, fmt.Errorf("terminal session %q not found", sessionID)
	}
	return sess, nil
}
