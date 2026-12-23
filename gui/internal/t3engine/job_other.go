//go:build !windows

package t3engine

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

// processTree runs the child in its own process group and kills the entire
// group on Stop so grandchildren do not leak.
type processTree struct {
	mu   sync.Mutex
	pgid int
}

func newPlatformCommand(binary string, args []string) (*exec.Cmd, *processTree) {
	cmd := exec.Command(binary, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	proc.HideWindow(cmd)
	return cmd, &processTree{}
}

func (p *processTree) attach(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return errors.New("attach t3 process group: process not started")
	}
	p.mu.Lock()
	p.pgid = cmd.Process.Pid
	p.mu.Unlock()
	return nil
}

func (p *processTree) kill() error {
	p.mu.Lock()
	pgid := p.pgid
	p.mu.Unlock()
	if pgid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

func (p *processTree) close() {}
