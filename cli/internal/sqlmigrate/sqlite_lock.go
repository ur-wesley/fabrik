package sqlmigrate

import (
	"path/filepath"
	"sync"
)

var (
	applyMu   sync.Mutex
	applyLock = map[string]*sync.Mutex{}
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