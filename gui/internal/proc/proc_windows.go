//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

const createNewProcessGroup = 0x00000200

// HideWindow configures cmd to suppress flashing a console window on Windows.
func HideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
}

// DetachedAttr returns SysProcAttr suitable for launching a background GUI/editor process.
func DetachedAttr() syscall.SysProcAttr {
	return syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup,
	}
}

// StartDetached starts cmd detached from the parent console without waiting on exit.
func StartDetached(cmd *exec.Cmd) error {
	attr := DetachedAttr()
	cmd.SysProcAttr = &attr
	return cmd.Start()
}
