//go:build !windows

package chatbuild

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// prepareCommand puts the build in its own process group so cancellation kills
// the whole tree instead of leaving pipe-holding children behind.
func prepareCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 2 * time.Second
	}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := cmd.Process.Pid
		if pid > 0 {
			if groupErr := syscall.Kill(-pid, syscall.SIGKILL); groupErr == nil || errors.Is(groupErr, syscall.ESRCH) {
				return nil
			}
		}
		if killErr := cmd.Process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
			return killErr
		}
		return nil
	}
}
