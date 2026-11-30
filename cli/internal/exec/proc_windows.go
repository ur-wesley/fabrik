//go:build windows

package exec

import (
	"os/exec"
	"syscall"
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
}
