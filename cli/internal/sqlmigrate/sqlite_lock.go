package sqlmigrate

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var (
	applyMu   sync.Mutex                 //nolint:gochecknoglobals // guards applyLock map, process-wide by design.
	applyLock = map[string]*sync.Mutex{} //nolint:gochecknoglobals // per-path locks, guarded by applyMu.
)

func lockForDBPath(dbPath string) *sync.Mutex {
	key := filepath.Clean(dbPath)
	applyMu.Lock()
	defer applyMu.Unlock()
	m, ok := applyLock[key]
	if !ok {
		m = &sync.Mutex{}
		applyLock[key] = m
	}
	return m
}

// acquireDBMigrationLock takes the cross-process lock that serializes schema
// migration, backup and restore for dbPath. The lock file lives under the
// user's cache directory (store.LockFilePath(dbPath)) so two processes (or two
// instances of the CLI) cannot migrate or swap the same live database
// concurrently without dirtying the repository.
func acquireDBMigrationLock(ctx context.Context, dbPath string) (func(), error) {
	return store.AcquireFileLock(ctx, store.LockFilePath(dbPath))
}
