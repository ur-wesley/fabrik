//go:build !windows

package exec

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// HideWindow is a no-op on non-Windows platforms.
func HideWindow(_ *exec.Cmd) {}

// ConfigureProcessTree places cmd in its own process group so context
// cancellation kills the entire child tree instead of leaving pipe-holding
// grandchildren alive.
func ConfigureProcessTree(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 3 * time.Second
	}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := cmd.Process.Pid
		if pid > 0 {
			if err := syscall.Kill(-pid, syscall.SIGKILL); err == nil || errors.Is(err, syscall.ESRCH) {
				return nil
			}
		}
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		return nil
	}
}
