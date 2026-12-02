//go:build windows

package remoteclient

import "syscall"

// setBroadcast enables SO_BROADCAST on the probe socket.
func setBroadcast(fd uintptr) error {
	return syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
}
