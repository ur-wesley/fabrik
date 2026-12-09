//go:build windows

package mcpdaemon

import "os"

// processAlive reports whether pid exists. os.FindProcess on Windows calls
// OpenProcess: success means the PID exists (access-denied counts as gone; the
// health probe covers the truly-busy case).
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if pid == os.Getpid() {
		return true
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer func() {
		if rerr := p.Release(); rerr != nil {
			return
		}
	}()
	return true
}
