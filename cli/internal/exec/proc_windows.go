//go:build windows

package exec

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
	createNewConsole = 0x00000010
	detachedProcess  = 0x00000008
	createNoWindow   = 0x08000000
)

// HideWindow configures cmd on Windows to suppress spawning a visible console window.
func HideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	if cmd.SysProcAttr.CreationFlags&(createNewConsole|detachedProcess) == 0 {
		cmd.SysProcAttr.CreationFlags |= createNoWindow
	}
}

// ConfigureProcessTree configures cmd so context cancellation terminates the
// entire child process tree cleanly without flashing a console window.
func ConfigureProcessTree(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	HideWindow(cmd)
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 3 * time.Second
	}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := cmd.Process.Pid
		if pid > 0 {
			//nolint:contextcheck // cmd.Cancel runs after parent ctx cancellation; cleanup requires an uncancelled timeout.
			killCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			//nolint:gosec // G204: fixed taskkill binary with numeric PID to terminate child tree.
			killCmd := exec.CommandContext(killCtx, "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
			HideWindow(killCmd)
			if err := killCmd.Run(); err == nil {
				if kerr := cmd.Process.Kill(); kerr != nil && !errors.Is(kerr, os.ErrProcessDone) {
					return kerr
				}
				return nil
			}
		}
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		return nil
	}
}
