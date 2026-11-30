//go:build windows

package exec

import (
	"os/exec"
	"syscall"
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
