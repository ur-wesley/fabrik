//go:build !windows

package mcpdaemon

import "syscall"

// processAlive reports whether pid exists (signal 0 probe).
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}
