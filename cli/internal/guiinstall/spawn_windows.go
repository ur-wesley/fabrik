//go:build windows

package guiinstall

import (
	"os/exec"
	"syscall"
)

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

func configureDetachedProcess(cmd *exec.Cmd, background bool) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    background,
		CreationFlags: detachedProcess | createNewProcessGroup | createNoWindow,
	}
}
