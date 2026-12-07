package providerauth

import (
	"errors"
	"os/exec"
	"sync"

	"github.com/aymanbagabas/go-pty"
)

type session struct {
	pty     pty.Pty
	done    chan struct{}
	drained chan struct{}
	cmd     *pty.Cmd
	info    SessionInfo
	outMu   sync.Mutex
	seq     int64
	// closeOnce guards done/ptmx/process teardown.
	closeOnce sync.Once
	mu        sync.Mutex
}

func (s *session) snapshot() SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *session) snapshotLocked() SessionInfo {
	cp := s.info
	if s.info.ExitCode != nil {
		code := *s.info.ExitCode
		cp.ExitCode = &code
	}
	return cp
}

// recordOutput counts output bytes and returns the new sequence number.
func (s *session) recordOutput(_ uint64) int64 {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	s.seq++
	return s.seq
}

func (s *session) close() {
	s.closeOnce.Do(func() {
		close(s.done)
		s.mu.Lock()
		ptmx := s.pty
		cmd := s.cmd
		s.mu.Unlock()
		if ptmx != nil {
			if err := ptmx.Close(); err != nil {
				// Best-effort cleanup; nothing to report.
				_ = err
			}
		}
		if cmd != nil && cmd.Process != nil {
			if err := cmd.Process.Kill(); err != nil {
				// Process may have already exited; nothing to report.
				_ = err
			}
		}
	})
}

func exitCodeOf(err error, sess *session) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.cmd != nil && sess.cmd.ProcessState != nil {
		return sess.cmd.ProcessState.ExitCode()
	}
	return 1
}
