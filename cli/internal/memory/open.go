package memory

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var (
	sharedPool bool       //nolint:gochecknoglobals // process-wide shared pool flag, intentionally package-level.
	sharedDB   *sql.DB    //nolint:gochecknoglobals // process-wide shared handle, guarded by sharedDBMu.
	sharedDBMu sync.Mutex //nolint:gochecknoglobals // guards sharedPool, sharedDB, sharedDBPath lifecycle.
	//nolint:gochecknoglobals // path the shared handle was opened for; guarded by sharedDBMu.
	sharedDBPath string

	migratedMu    sync.Mutex          //nolint:gochecknoglobals // guards migratedPaths, process-wide by design.
	migratedPaths = map[string]bool{} //nolint:gochecknoglobals // migrated-path cache, guarded by migratedMu.
	//nolint:gochecknoglobals // counts prior ApplySQLite calls; read by tests/benchmarks.
	migrationRuns atomic.Int64
)

func EnableSharedPool(v bool) {
	sharedDBMu.Lock()
	sharedPool = v
	sharedDBMu.Unlock()
}

// ResetSharedPoolForTest drops the shared handle and the migration cache so
// tests can point FABRIK_MEMORY_DIR at a fresh temp directory.
func ResetSharedPoolForTest() {
	sharedDBMu.Lock()
	if sharedDB != nil {
		closeQuiet(sharedDB)
	}
	sharedDB = nil
	sharedDBPath = ""
	sharedPool = false
	sharedDBMu.Unlock()
	migratedMu.Lock()
	migratedPaths = map[string]bool{}
	migratedMu.Unlock()
}

// applyMigrationsOnce runs the memory migrations for path at most once per
// process (per path), so warm MCP calls never reopen the database just to read
// schema_migrations. A missing database file invalidates the cache entry: the
// next call must migrate the recreated file.
func applyMigrationsOnce(ctx context.Context, path string) (bool, error) {
	migratedMu.Lock()
	defer migratedMu.Unlock()
	if migratedPaths[path] {
		if _, err := os.Stat(path); err == nil {
			return false, nil
		}
		delete(migratedPaths, path)
	}
	changed, err := sqlmigrate.ApplySQLite(ctx, "memory", path)
	if err != nil {
		return false, err
	}
	migrationRuns.Add(1)
	migratedPaths[path] = true
	return changed, nil
}

// migrationRunsForTest reports how often ApplySQLite ran in this process, so
// tests and benchmarks can prove warm opens skip it.
func migrationRunsForTest() int64 {
	return migrationRuns.Load()
}

func NormalizeActor(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "default"
	}
	return actor
}

func openDB(ctx context.Context, create bool) (*sql.DB, string, error) {
	path, err := store.MemoryDBPath()
	if err != nil {
		return nil, "", err
	}
	path = filepath.Clean(path)
	if !create {
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			return nil, path, nil
		} else if statErr != nil {
			return nil, "", statErr
		}
	}
	sharedDBMu.Lock()
	if sharedPool {
		if sharedDB != nil && sharedDBPath == path {
			// Warm path: the shared handle already points at this file and its
			// migrations ran when it was opened. No open, ping or migration.
			db := sharedDB
			sharedDBMu.Unlock()
			return db, path, nil
		}
		sharedDBMu.Unlock()
		return openSharedDB(ctx, path)
	}
	sharedDBMu.Unlock()
	changed, err := applyMigrationsOnce(ctx, path)
	if err != nil {
		return nil, "", err
	}
	if changed {
		listen.SignalMemory() //nolint:contextcheck // no ctx API.
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(path))
	if err != nil {
		return nil, "", err
	}
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		closeQuiet(db)
		return nil, "", err
	}
	return db, path, nil
}

// openSharedDB opens (or reuses) the process-wide single handle for path.
// The shared flag/path are rechecked under the lock so exactly one connection
// is opened even when callers race on a cold pool.
func openSharedDB(ctx context.Context, path string) (*sql.DB, string, error) {
	sharedDBMu.Lock()
	defer sharedDBMu.Unlock()
	if sharedDB != nil && sharedDBPath == path {
		return sharedDB, path, nil
	}
	changed, merr := applyMigrationsOnce(ctx, path)
	if merr != nil {
		return nil, "", merr
	}
	if changed {
		listen.SignalMemory() //nolint:contextcheck // no ctx API.
	}
	if sharedDB != nil {
		// FABRIK_MEMORY_DIR moved: drop the stale handle instead of leaking it.
		closeQuiet(sharedDB)
		sharedDB = nil
		sharedDBPath = ""
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(path))
	if err != nil {
		return nil, "", err
	}
	db.SetMaxOpenConns(1)
	if perr := db.PingContext(ctx); perr != nil {
		closeQuiet(db)
		return nil, "", perr
	}
	sharedDB, sharedDBPath = db, path
	return db, path, nil
}

func ensureDB(ctx context.Context) (*sql.DB, error) {
	db, _, err := openDB(ctx, true)
	return db, err
}

func releaseDB(db *sql.DB) {
	if db == nil {
		return
	}
	sharedDBMu.Lock()
	isShared := sharedPool || db == sharedDB
	sharedDBMu.Unlock()
	if isShared {
		return
	}
	closeQuiet(db)
}

func OpenReadOnly(ctx context.Context) (*sql.DB, error) {
	db, _, err := openDB(ctx, false)
	if err != nil || db == nil {
		return nil, err
	}
	return db, nil
}

func DB(ctx context.Context) (*sql.DB, error) {
	return ensureDB(ctx)
}

func CloseDB(db *sql.DB) {
	releaseDB(db)
}

func OpenSessionID(ctx context.Context, actor string) (string, error) {
	actor = NormalizeActor(actor)
	db, err := ensureDB(ctx)
	if err != nil {
		return "", err
	}
	defer releaseDB(db)
	var sid string
	err = db.QueryRowContext(ctx, `
		SELECT id FROM sessions
		WHERE ended_at IS NULL AND actor = ?
		ORDER BY started_at DESC LIMIT 1`, actor).Scan(&sid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return sid, err
}
