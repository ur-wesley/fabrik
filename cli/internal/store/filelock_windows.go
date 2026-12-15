//go:build windows

package store

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockByteOffsetHigh locks a byte range past the diagnostic metadata content
// so mandatory Windows locking never blocks readers of the PID/token lines.
const lockByteOffsetHigh = 1 << 8

func lockOverlapped() *windows.Overlapped {
	return &windows.Overlapped{OffsetHigh: lockByteOffsetHigh}
}

func tryLockFile(f *os.File) (bool, error) {
	err := windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0,
		lockOverlapped(),
	)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return false, err
}

func unlockFile(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, lockOverlapped())
}
