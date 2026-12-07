//go:build windows

package appupdate

import (
	"os/exec"
	"syscall"
)

// Process creation flags from the Windows API. syscall does not export DETACHED_PROCESS.
const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

// spawnDetached starts name detached from this process. When rawCmdLine is set it
// is passed verbatim as the Windows command line, so Go does not re-quote it.
func spawnDetached(name string, args []string, rawCmdLine string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       rawCmdLine,
		CreationFlags: detachedProcess | createNewProcessGroup,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
