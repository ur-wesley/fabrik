//go:build !windows

package appupdate

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// waitThenExecScript polls until the PID in $0 is gone (max ~30s), then execs "$@".
// The GUI is single-instance: a copy started while this process still holds the
// instance lock would hand its arguments over and exit, leaving no window.
const waitThenExecScript = `i=0; while kill -0 "$0" 2>/dev/null && [ "$i" -lt 150 ]; do sleep 0.2; i=$((i+1)); done; exec "$@"`

// waitThenExecArgs returns the /bin/sh argv that relaunches name after pid exits.
func waitThenExecArgs(pid int, name string, args []string) []string {
	return append([]string{"-c", waitThenExecScript, strconv.Itoa(pid), name}, args...)
}

// spawnDetached starts name in its own process group, after this process has
// exited, so it survives the quit and does not collide with the single-instance
// lock. rawCmdLine is only meaningful on Windows and is ignored here.
func spawnDetached(name string, args []string, _ string) error {
	cmd := exec.Command("/bin/sh", waitThenExecArgs(os.Getpid(), name, args)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
