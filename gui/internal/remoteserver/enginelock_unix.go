//go:build !windows

package remoteserver

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// lockEngineFile takes a non-blocking exclusive flock on f. flock is
// whole-file and does not block reads of the file by other processes.
func lockEngineFile(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}

func unlockEngineFile(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_UN)
}

func isEngineLockBusy(err error) bool {
	return errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN)
}
