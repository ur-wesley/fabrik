package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

const fileLockPollInterval = 25 * time.Millisecond

// AcquireFileLock takes an exclusive cross-process lock at lockPath using the
// OS kernel advisory locking primitive (flock on Unix, LockFileEx on Windows).
// Kernel locks auto-release when the owning process exits or crashes, so there
// is no stale-lock timeout to steal and no delete race. The lock file carries
// diagnostic PID/timestamp/token metadata and is kept on disk across releases
// to avoid inode-replacement races between waiters.
func AcquireFileLock(ctx context.Context, lockPath string) (func(), error) {
	clean := filepath.Clean(lockPath)
	if err := os.MkdirAll(filepath.Dir(clean), fileutil.DirPerm); err != nil {
		return nil, err
	}
	token, err := newLockToken()
	if err != nil {
		return nil, err
	}
	content := fmt.Sprintf("pid=%d\ncreated=%d\ntoken=%s\n",
		os.Getpid(), time.Now().UnixNano(), token)

	for {
		f, openErr := os.OpenFile(clean, os.O_CREATE|os.O_RDWR, 0o600)
		if openErr != nil {
			return nil, openErr
		}
		locked, lockErr := tryLockFile(f)
		if lockErr != nil {
			_ = f.Close() //nolint:errcheck // preserve lock error
			return nil, lockErr
		}
		if locked {
			if writeErr := writeLockMetadata(f, content); writeErr != nil {
				_ = unlockFile(f) //nolint:errcheck // preserve write error
				_ = f.Close()     //nolint:errcheck // preserve write error
				return nil, writeErr
			}
			var once sync.Once
			release := func() {
				once.Do(func() {
					_ = unlockFile(f) //nolint:errcheck // best-effort unlock
					_ = f.Close()     //nolint:errcheck // best-effort close
				})
			}
			return release, nil
		}
		_ = f.Close() //nolint:errcheck // best-effort close before retry
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("fabrik: waiting for lock %s: %w", clean, ctx.Err())
		case <-time.After(fileLockPollInterval):
		}
	}
}

// ProbeFileLock tries to take the exclusive cross-process lock at lockPath
// once, without writing diagnostic metadata. ok reports whether the lock was
// free; when ok is true the caller must call release promptly. It lets hot
// read-only paths confirm no migration/backup swap is in flight without
// paying for a metadata rewrite on every check.
func ProbeFileLock(lockPath string) (release func(), ok bool, err error) {
	clean := filepath.Clean(lockPath)
	if mkdirErr := os.MkdirAll(filepath.Dir(clean), fileutil.DirPerm); mkdirErr != nil {
		return nil, false, mkdirErr
	}
	f, openErr := os.OpenFile(clean, os.O_CREATE|os.O_RDWR, 0o600)
	if openErr != nil {
		return nil, false, openErr
	}
	locked, lockErr := tryLockFile(f)
	if lockErr != nil {
		_ = f.Close() //nolint:errcheck // preserve lock error
		return nil, false, lockErr
	}
	if !locked {
		_ = f.Close() //nolint:errcheck // best-effort close
		return nil, false, nil
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = unlockFile(f) //nolint:errcheck // best-effort unlock
			_ = f.Close()     //nolint:errcheck // best-effort close
		})
	}, true, nil
}

func newLockToken() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func writeLockMetadata(f *os.File, content string) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		return err
	}
	return nil
}

// LockFilePath returns a deterministic cross-process lock path keyed by the
// target's absolute path. Lock files live under the user's cache directory so
// persistent advisory lock files never dirty a repository working tree.
func LockFilePath(target string) string {
	abs, err := filepath.Abs(target)
	if err != nil {
		abs = filepath.Clean(target)
	}
	abs = filepath.Clean(abs)
	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(base, AppDirName, "locks", hex.EncodeToString(sum[:16])+".lock")
}
