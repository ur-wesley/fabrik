package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	fileLockStaleAfter   = 2 * time.Minute
	fileLockPollInterval = 25 * time.Millisecond
)

// AcquireFileLock takes an exclusive cross-process lock file at lockPath.
// It uses an atomic O_CREATE|O_EXCL create so it works identically on Windows
// and Unix without platform-specific syscalls. The lock file records the
// owner PID and creation time; a lock older than fileLockStaleAfter is treated
// as abandoned (crashed process) and reclaimed. The returned release function
// removes the lock file only when it still carries this acquisition's token.
func AcquireFileLock(ctx context.Context, lockPath string) (func(), error) {
	clean := filepath.Clean(lockPath)
	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil {
		return nil, err
	}
	token, err := newLockToken()
	if err != nil {
		return nil, err
	}
	content := fmt.Sprintf("pid=%d\ncreated=%d\ntoken=%s\n",
		os.Getpid(), time.Now().UnixNano(), token)

	for {
		f, openErr := os.OpenFile(clean, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if openErr == nil {
			if _, werr := f.WriteString(content); werr != nil {
				_ = f.Close()        //nolint:errcheck // preserve write error
				_ = os.Remove(clean) //nolint:errcheck // best-effort cleanup
				return nil, werr
			}
			if cerr := f.Close(); cerr != nil {
				_ = os.Remove(clean) //nolint:errcheck // best-effort cleanup
				return nil, cerr
			}
			return func() { releaseFileLock(clean, token) }, nil
		}
		if !errors.Is(openErr, fs.ErrExist) {
			return nil, openErr
		}
		stale, staleErr := fileLockIsStale(clean)
		if staleErr == nil && stale {
			if rmErr := os.Remove(clean); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				return nil, fmt.Errorf("fabrik: remove stale lock %s: %w", clean, rmErr)
			}
			continue
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("fabrik: waiting for lock %s: %w", clean, ctx.Err())
		case <-time.After(fileLockPollInterval):
		}
	}
}

func newLockToken() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func fileLockIsStale(lockPath string) (bool, error) {
	raw, err := os.ReadFile(filepath.Clean(lockPath))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	created := lockCreatedTime(raw)
	if created.IsZero() {
		info, statErr := os.Stat(filepath.Clean(lockPath))
		if statErr != nil {
			if errors.Is(statErr, fs.ErrNotExist) {
				return true, nil
			}
			return false, statErr
		}
		created = info.ModTime()
	}
	return time.Since(created) > fileLockStaleAfter, nil
}

func lockCreatedTime(raw []byte) time.Time {
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || key != "created" {
			continue
		}
		if nanos, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil && nanos > 0 {
			return time.Unix(0, nanos)
		}
	}
	return time.Time{}
}

func releaseFileLock(lockPath, token string) {
	raw, err := os.ReadFile(filepath.Clean(lockPath))
	if err != nil {
		return
	}
	if !strings.Contains(string(raw), "token="+token) {
		return
	}
	_ = os.Remove(filepath.Clean(lockPath)) //nolint:errcheck // best-effort unlock
}
