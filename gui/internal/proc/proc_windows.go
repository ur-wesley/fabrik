//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

const (
	createNewConsole      = 0x00000010
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// HideWindow configures cmd to suppress flashing a console window on Windows.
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

// DetachedAttr returns SysProcAttr suitable for launching a background GUI/editor process.
func DetachedAttr() syscall.SysProcAttr {
	return syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | createNoWindow,
	}
}

// StartDetached starts cmd detached from the parent console without waiting on exit.
func StartDetached(cmd *exec.Cmd) error {
	attr := DetachedAttr()
	cmd.SysProcAttr = &attr
	return cmd.Start()
}
