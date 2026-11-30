//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

// HideWindow is a no-op on non-Windows platforms.
func HideWindow(_ *exec.Cmd) {}

// DetachedAttr returns SysProcAttr that starts a new session on Unix platforms.
func DetachedAttr() syscall.SysProcAttr {
	return syscall.SysProcAttr{Setsid: true}
}

// StartDetached starts cmd in a new session and reaps the child asynchronously to prevent zombies.
func StartDetached(cmd *exec.Cmd) error {
	attr := DetachedAttr()
	cmd.SysProcAttr = &attr
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
