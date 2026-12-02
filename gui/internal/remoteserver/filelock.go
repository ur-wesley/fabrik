package remoteserver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const (
	fileLockRetry        = 20 * time.Millisecond
	fileLockStaleAge     = 10 * time.Second
	fileLockReleaseTries = 5
	fileLockReleaseWait  = 10 * time.Millisecond
)

// acquireFileLock takes an exclusive lock on path by creating it with
// O_EXCL. It retries every 20ms until timeout. A lock file older than 10s is
// treated as left behind by a crashed process and is removed. The returned
// release function removes the lock file. The lock is advisory and only
// coordinates processes that use this function.
//
// On Windows, creating a file whose previous lock is still delete-pending
// fails with ERROR_ACCESS_DENIED rather than EEXIST. That error also counts as
// "held" and the call retries.
func acquireFileLock(path string, timeout time.Duration) (func(), error) {
	base := filepath.Base(path)
	deadline := time.Now().Add(timeout)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			return func() { removeLockFile(path) }, nil
		}
		if !lockHeldError(err) {
			return nil, fmt.Errorf("create lock %s: %w", base, err)
		}
		info, statErr := os.Stat(path)
		switch {
		case statErr == nil:
			if time.Since(info.ModTime()) > fileLockStaleAge {
				// A failed remove is not fatal. The retry loop decides.
				_ = os.Remove(path)
			}
		case errors.Is(statErr, fs.ErrNotExist), errors.Is(statErr, fs.ErrPermission):
			// The holder released it, or it is delete-pending. Retry.
		default:
			return nil, fmt.Errorf("stat lock %s: %w", base, statErr)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out waiting for lock %s", base)
		}
		time.Sleep(fileLockRetry)
	}
}

// lockHeldError reports whether an O_EXCL create failure means the lock is held.
func lockHeldError(err error) bool {
	if os.IsExist(err) {
		return true
	}
	return runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission)
}

// removeLockFile removes a lock file, retrying briefly on Windows where a
// handle may still be closing. It gives up silently. A lock left behind is
// broken as stale after fileLockStaleAge.
func removeLockFile(path string) {
	for i := 0; i < fileLockReleaseTries; i++ {
		err := os.Remove(path)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return
		}
		time.Sleep(fileLockReleaseWait)
	}
}
