//go:build !windows

package mcpdaemon

import (
	"os/exec"
	"syscall"
)

// configureDetached starts cmd in a new session so the daemon survives the
// agent host that spawned it (no terminal signal propagation, no controlling
// TTY).
func configureDetached(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}
