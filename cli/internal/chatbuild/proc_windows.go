//go:build windows

package chatbuild

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// prepareCommand hides the build's console window, puts it in its own process
// group and makes cancellation terminate the whole console child tree.
func prepareCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow | createNewProcessGroup
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 2 * time.Second
	}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := cmd.Process.Pid
		//nolint:contextcheck // cancellation cleanup needs an uncancelled short context.
		killCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		//nolint:gosec // G204: fixed system taskkill binary with a numeric PID.
		killCmd := exec.CommandContext(killCtx, "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
		killCmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: createNoWindow,
		}
		if killErr := killCmd.Run(); killErr == nil {
			if killRootErr := cmd.Process.Kill(); killRootErr != nil && !errors.Is(killRootErr, os.ErrProcessDone) {
				return killRootErr
			}
			return nil
		}
		if killErr := cmd.Process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
			return killErr
		}
		return nil
	}
}
