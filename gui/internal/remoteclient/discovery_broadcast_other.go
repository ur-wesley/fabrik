//go:build !linux && !darwin && !windows

package remoteclient

import "errors"

// setBroadcast is unsupported here, so discovery probes unicast targets only.
func setBroadcast(uintptr) error {
	return errors.New("SO_BROADCAST is not supported on this platform")
}
