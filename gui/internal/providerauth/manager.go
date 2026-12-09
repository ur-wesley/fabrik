package providerauth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aymanbagabas/go-pty"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// Manager owns active provider-auth PTY sessions and streams events through Emitter.
type Manager struct {
	emit     events.Emitter
	onExit   func(provider string)
	sessions map[string]*session
	counter  atomic.Uint64
	mu       sync.RWMutex
	// exitPruneGrace is how long an exited session stays addressable so a connected client can still read its exit
	// code and buffered output. After that it is pruned, so a client that disconnects without calling Close cannot
	// leak a session per auth attempt.
	exitPruneGrace time.Duration
}

// NewManager creates a provider-auth Manager emitting output/state updates to emit.
// onExit (may be nil) runs after a session exits and its caches are invalidated.
func NewManager(emit events.Emitter, onExit func(provider string)) *Manager {
	if emit == nil {
		emit = events.Nop()
	}
	return &Manager{
		sessions:       make(map[string]*session),
		emit:           emit,
		onExit:         onExit,
		exitPruneGrace: defaultExitPruneGrace,
	}
}

func clampDims(cols, rows int) (int, int) {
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

// resolveBinary returns the absolute binary path when spec names a bare command,
// so PTY spawn does not resolve it against the session working directory.
func resolveBinary(spec canvasapi.ProviderAuthCommandSpec) string {
	bin := strings.TrimSpace(spec.Binary)
	if bin == "" || filepath.IsAbs(bin) || strings.ContainsAny(bin, `/\`) {
		return spec.Binary
	}
	if resolved, err := osexec.LookPath(bin); err == nil && strings.TrimSpace(resolved) != "" {
		return resolved
	}
	return spec.Binary
}

func resolveDir() string {
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return home
	}
	if cwd, err := os.Getwd(); err == nil && strings.TrimSpace(cwd) != "" {
		return cwd
	}
	return ""
}

// Start resolves the interactive login/logout command for provider and spawns it in a PTY.
func (m *Manager) Start(ctx context.Context, provider, mode string, cols, rows int) (*SessionInfo, error) {
	spec, err := canvasapi.ResolveProviderAuthCommand(ctx, provider, mode)
	if err != nil {
		return nil, err
	}
	return m.StartSpec(spec, mode, cols, rows)
}

// StartSpec spawns spec in a PTY. It is the testable core of Start: unit tests
// pass a trivial spec instead of resolving a real provider binary.
func (m *Manager) StartSpec(spec canvasapi.ProviderAuthCommandSpec, mode string, cols, rows int) (*SessionInfo, error) {
	mnorm := strings.ToLower(strings.TrimSpace(mode))
	if mnorm != "login" && mnorm != "logout" {
		return nil, fmt.Errorf("fabrik: invalid auth mode %q (want login|logout)", mode)
	}
	if strings.TrimSpace(spec.Binary) == "" {
		return nil, errors.New("fabrik: provider auth command has no binary")
	}
	c, r := clampDims(cols, rows)

	ptmx, err := pty.New()
	if err != nil {
		return nil, fmt.Errorf("create pty: %w", err)
	}
	if err := ptmx.Resize(c, r); err != nil {
		// Best-effort initial sizing; session continues with default size.
		_ = err
	}

	cmd := ptmx.Command(resolveBinary(spec), spec.Args...)
	if len(spec.Env) > 0 {
		cmd.Env = spec.Env
	}
	if dir := resolveDir(); dir != "" {
		cmd.Dir = dir
	}
	if err := cmd.Start(); err != nil {
		if cerr := ptmx.Close(); cerr != nil {
			// Best-effort cleanup; returning start error below.
			_ = cerr
		}
		return nil, fmt.Errorf("start provider auth %s: %w", spec.Binary, err)
	}

	seqID := m.counter.Add(1)
	id := fmt.Sprintf("provider-auth-%d-%d", time.Now().UnixMilli(), seqID)

	sess := &session{
		pty:     ptmx,
		cmd:     cmd,
		done:    make(chan struct{}),
		drained: make(chan struct{}),
		info: SessionInfo{
			ID:        id,
			Provider:  spec.Provider,
			Mode:      mnorm,
			Status:    "running",
			Cols:      c,
			Rows:      r,
			CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
	}
	m.mu.Lock()
	m.sessions[id] = sess
	m.mu.Unlock()

	go pumpOutput(sess, m.emit)
	go m.monitorProcess(sess)

	snap := sess.snapshot()
	m.emit.Emit(EventState, StateEvent{Session: snap})
	return &snap, nil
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
		return errors.New("provider auth session is not running")
	}
	ptmx := sess.pty
	sess.mu.Unlock()
	if ptmx == nil {
		return errors.New("provider auth pty is closed")
	}
	_, werr := io.WriteString(ptmx, data)
	return werr
}

// Resize updates the backend PTY dimensions.
func (m *Manager) Resize(sessionID string, cols, rows int) error {
	sess, err := m.find(sessionID)
	if err != nil {
		return err
	}
	c, r := clampDims(cols, rows)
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

// Close terminates a provider-auth session and removes it from the manager.
func (m *Manager) Close(sessionID string) error {
	m.mu.Lock()
	sess, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	sess.close()
	return nil
}

// Shutdown closes all active PTY sessions cleanly.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	all := make([]*session, 0, len(m.sessions))
	for id, sess := range m.sessions {
		all = append(all, sess)
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	for _, sess := range all {
		sess.close()
	}
}

// Info returns the current info of one session.
func (m *Manager) Info(sessionID string) (SessionInfo, error) {
	sess, err := m.find(sessionID)
	if err != nil {
		return SessionInfo{}, err
	}
	return sess.snapshot(), nil
}

func (m *Manager) find(sessionID string) (*session, error) {
	m.mu.RLock()
	sess, ok := m.sessions[sessionID]
	m.mu.RUnlock()
	if !ok || sess == nil {
		return nil, fmt.Errorf("provider auth session %q not found", sessionID)
	}
	return sess, nil
}

func (m *Manager) monitorProcess(sess *session) {
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- sess.cmd.Wait()
	}()

	select {
	case err := <-waitCh:
		exitCode := 0
		if err != nil {
			exitCode = exitCodeOf(err, sess)
		} else if sess.cmd.ProcessState != nil {
			exitCode = sess.cmd.ProcessState.ExitCode()
		}
		sess.mu.Lock()
		sess.info.Status = "exited"
		cp := exitCode
		sess.info.ExitCode = &cp
		snap := sess.snapshotLocked()
		provider := sess.info.Provider
		sess.mu.Unlock()
		canvasapi.InvalidateProviderAuthCaches()
		if m.onExit != nil {
			m.onExit(provider)
		}
		m.emit.Emit(EventState, StateEvent{Session: snap})
		// Let the pump drain the final PTY output before the PTY is
		// closed, so the last bytes are not discarded with the handle.
		select {
		case <-sess.drained:
		case <-time.After(5 * time.Second):
		}
		sess.close()
		// The final state has been emitted and the last output drained, so the session only stays reachable for a
		// client that is still attached. Prune it after the grace period: a client that disconnected never sends
		// Close, and one leaked session per auth attempt would grow without bound.
		m.schedulePrune(snap.ID)
	case <-sess.done:
		return
	}
}

// schedulePrune drops an exited session once the grace period ends. A zero or negative grace prunes immediately.
func (m *Manager) schedulePrune(sessionID string) {
	grace := m.exitPruneGrace
	if grace <= 0 {
		m.removeSession(sessionID)
		return
	}
	go func() {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		<-timer.C
		m.removeSession(sessionID)
	}()
}

// removeSession drops a session from the manager. It reports whether the session was still registered, so a prune
// never removes a session that a caller already closed or replaced.
func (m *Manager) removeSession(sessionID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[sessionID]; !ok {
		return false
	}
	delete(m.sessions, sessionID)
	return true
}

func pumpOutput(sess *session, emit events.Emitter) {
	defer close(sess.drained)
	chunkCh := make(chan []byte, 64)
	go func() {
		defer close(chunkCh)
		buf := make([]byte, 8192)
		for {
			n, err := sess.pty.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				// Blocking send: the pump drains chunkCh until it is
				// closed, so no PTY output is dropped on teardown.
				chunkCh <- cp
			}
			if err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	var pending bytes.Buffer
	flush := func() {
		if pending.Len() == 0 {
			return
		}
		raw := pending.Bytes()
		// Cap any single UI event payload to maxBatchBytes; the sequence keeps counting.
		emitRaw := raw
		if len(emitRaw) > maxBatchBytes {
			emitRaw = emitRaw[len(emitRaw)-maxBatchBytes:]
		}
		payload := string(emitRaw)
		seq := sess.recordOutput(uint64(len(raw)))

		if pending.Cap() > ringBufferBytes {
			pending = bytes.Buffer{}
		} else {
			pending.Reset()
		}
		snap := sess.snapshot()
		emit.Emit(EventOutput, OutputEvent{
			SessionID: snap.ID,
			Provider:  snap.Provider,
			Data:      payload,
			Seq:       seq,
		})
	}

	for {
		select {
		case chunk, ok := <-chunkCh:
			if !ok {
				flush()
				return
			}
			pending.Write(chunk)
			// Bound pending during bursts so a flooded PTY never grows pending past ringBufferBytes.
			if pending.Len() > ringBufferBytes*2 {
				tail := append([]byte(nil), pending.Bytes()[pending.Len()-ringBufferBytes:]...)
				pending = bytes.Buffer{}
				pending.Write(tail)
			}
		case <-ticker.C:
			flush()
		case <-sess.done:
			// The process exited (or Close ran): drain every chunk the
			// reader already pulled from the PTY, then flush and return.
			// The reader always closes chunkCh on return, so range ends.
			for chunk := range chunkCh {
				pending.Write(chunk)
				if pending.Len() > ringBufferBytes*2 {
					tail := append([]byte(nil), pending.Bytes()[pending.Len()-ringBufferBytes:]...)
					pending = bytes.Buffer{}
					pending.Write(tail)
				}
			}
			flush()
			return
		}
	}
}
