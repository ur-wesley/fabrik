package sqlmigrate

import (
	"path/filepath"
	"sync"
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
