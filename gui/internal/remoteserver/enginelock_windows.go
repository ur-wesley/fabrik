//go:build windows

package remoteserver

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// engineLockOffsetHigh places the locked byte range at offset 1<<40, far
// beyond any real content of engine.lock. LockFileEx is mandatory on Windows,
// so a lock on bytes 0..1 would block other processes from reading the holder
// JSON. A range past EOF does not.
const engineLockOffsetHigh = 1 << 8

func engineLockOverlapped() *windows.Overlapped {
	return &windows.Overlapped{OffsetHigh: engineLockOffsetHigh}
}

// lockEngineFile takes a non-blocking exclusive lock on one byte of f.
func lockEngineFile(f *os.File) error {
	return windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0,
		engineLockOverlapped(),
	)
}

func unlockEngineFile(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, engineLockOverlapped())
}

func isEngineLockBusy(err error) bool {
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
