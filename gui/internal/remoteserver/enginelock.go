package remoteserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// engineLockFile is the name of the lock file inside the server directory.
const engineLockFile = "engine.lock"

// ErrEngineLocked is returned by AcquireEngineLock when another process
// already holds the engine lock.
var ErrEngineLocked = errors.New("another fabrik engine is already running")

// LockInfo describes the process that holds the engine lock. It is written
// into engine.lock after a successful acquire.
type LockInfo struct {
	PID   int       `json:"pid"`
	Host  string    `json:"host"`
	Kind  string    `json:"kind"` // "gui" or "server"
	Since time.Time `json:"since"`
}

// AcquireEngineLock takes the exclusive engine lock in dir (<dir>/engine.lock).
// The lock is an OS-level lock that is released automatically when the
// process exits, so a crash never leaves a stale lock behind.
//
// On success it writes LockInfo into the file and returns a release function.
// release is idempotent. If another process holds the lock, it returns
// ErrEngineLocked along with the holder read from the file.
func AcquireEngineLock(dir, kind string) (release func(), holder LockInfo, err error) {
	if kind != "gui" && kind != "server" {
		return nil, LockInfo{}, fmt.Errorf("engine lock: invalid kind %q", kind)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, LockInfo{}, fmt.Errorf("engine lock: create dir: %w", err)
	}

	path := filepath.Join(dir, engineLockFile)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, LockInfo{}, fmt.Errorf("engine lock: open: %w", err)
	}

	if err := lockEngineFile(f); err != nil {
		_ = f.Close()
		if isEngineLockBusy(err) {
			return nil, readEngineHolder(path), ErrEngineLocked
		}
		return nil, LockInfo{}, fmt.Errorf("engine lock: lock: %w", err)
	}

	info := LockInfo{PID: os.Getpid(), Kind: kind, Since: time.Now().UTC()}
	info.Host, _ = os.Hostname()
	if err := writeEngineHolder(f, info); err != nil {
		_ = unlockEngineFile(f)
		_ = f.Close()
		return nil, LockInfo{}, err
	}

	done := false
	release = func() {
		if done {
			return
		}
		done = true
		_ = unlockEngineFile(f)
		_ = f.Close()
	}
	return release, info, nil
}

// writeEngineHolder replaces the file contents with info and fsyncs it.
func writeEngineHolder(f *os.File, info LockInfo) error {
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("engine lock: encode holder: %w", err)
	}
	if err := f.Truncate(0); err != nil {
		return fmt.Errorf("engine lock: truncate: %w", err)
	}
	if _, err := f.WriteAt(data, 0); err != nil {
		return fmt.Errorf("engine lock: write holder: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("engine lock: sync: %w", err)
	}
	return nil
}

// readEngineHolder returns the holder recorded in path, or a zero LockInfo if
// the file is missing or unreadable. It does not take any lock, so it works
// while the lock is held.
func readEngineHolder(path string) LockInfo {
	var info LockInfo
	data, err := os.ReadFile(path)
	if err != nil {
		return info
	}
	_ = json.Unmarshal(data, &info)
	return info
}
