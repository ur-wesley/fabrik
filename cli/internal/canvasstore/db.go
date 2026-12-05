// Package canvasstore opens the GLOBAL canvas sidecar DB
// (~/.fabrik/canvas.db, FABRIK_CANVAS_DIR override).
// Canvas state is never written inside a repo.
package canvasstore

import (
	"context"
	"database/sql"
	"os"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var (
	//nolint:gochecknoglobals // process-wide shared pool state, intentionally package-level.
	sharedPool    bool
	sharedDB      *sql.DB             //nolint:gochecknoglobals // process-wide shared handle, guarded by sharedDBMu.
	sharedDBMu    sync.Mutex          //nolint:gochecknoglobals // guards sharedPool/sharedDB initialization and teardown.
	migratedMu    sync.Mutex          //nolint:gochecknoglobals // guards migratedPaths, process-wide by design.
	migratedPaths = map[string]bool{} //nolint:gochecknoglobals // migrated-path cache, guarded by migratedMu.
	writeTxMu     sync.Mutex          //nolint:gochecknoglobals // serializes write transactions process-wide.
)

// EnableSharedPool toggles the single-connection shared pool (used by long-lived hosts).
func EnableSharedPool(v bool) {
	sharedDBMu.Lock()
	sharedPool = v
	sharedDBMu.Unlock()
}

// ResetSharedPoolForTest drops the shared handle so tests can point at temp dirs.
func ResetSharedPoolForTest() {
	sharedDBMu.Lock()
	if sharedDB != nil {
		closeQuiet(sharedDB)
	}
	sharedDB = nil
	sharedPool = false
	sharedDBMu.Unlock()
	migratedMu.Lock()
	migratedPaths = map[string]bool{}
	migratedMu.Unlock()
}

func ensureMigrated(ctx context.Context, path string) error {
	migratedMu.Lock()
	defer migratedMu.Unlock()
	if migratedPaths[path] {
		return nil
	}
	if _, err := sqlmigrate.ApplySQLite(ctx, "canvas", path); err != nil {
		return err
	}
	migratedPaths[path] = true
	return nil
}

// beginWriteTx serializes read-modify-write SQLite transactions in-process so
// concurrent goroutines never hit SQLITE_BUSY on read->write upgrade. The DSN
// requests _txlock=immediate, so the transaction takes its RESERVED lock up
// front (with busy_timeout waiting) instead of upgrading a DEFERRED read lock.
func beginWriteTx(ctx context.Context, db *sql.DB) (*sql.Tx, func(), error) {
	writeTxMu.Lock()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		writeTxMu.Unlock()
		return nil, func() {}, err
	}
	released := false
	cleanup := func() {
		if !released {
			released = true
			rollbackQuiet(tx)
			writeTxMu.Unlock()
		}
	}
	return tx, cleanup, nil
}

func commitWriteTx(tx *sql.Tx, cleanup func()) error {
	err := tx.Commit()
	// cleanup rolls back (no-op after a successful commit) and releases the lock.
	cleanup()
	return err
}

// execWrite serializes single-statement SQLite writes process-wide so they
// never race a beginWriteTx transaction (or each other) on a separate *sql.DB
// handle. Reads stay unlocked; only writers take writeTxMu.
func execWrite(ctx context.Context, db *sql.DB, query string, args ...any) (sql.Result, error) {
	writeTxMu.Lock()
	defer writeTxMu.Unlock()
	return db.ExecContext(ctx, query, args...)
}

// DBPath returns the global canvas.db path. It never resolves inside a repo.
func DBPath() (string, error) {
	return store.CanvasDBPath()
}

func openDB(ctx context.Context, create bool) (*sql.DB, string, error) {
	path, err := store.CanvasDBPath()
	if err != nil {
		return nil, "", err
	}
	if !create {
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			return nil, path, nil
		} else if statErr != nil {
			return nil, "", statErr
		}
	}
	sharedDBMu.Lock()
	useShared := sharedPool
	sharedDBMu.Unlock()
	if useShared {
		sharedDBMu.Lock()
		defer sharedDBMu.Unlock()
		if sharedDB != nil {
			return sharedDB, path, nil
		}
		if merr := ensureMigrated(ctx, path); merr != nil {
			return nil, "", merr
		}
		db, oerr := sql.Open("sqlite", sqliteutil.DSN(path))
		if oerr != nil {
			return nil, "", oerr
		}
		db.SetMaxOpenConns(1)
		if perr := db.PingContext(ctx); perr != nil {
			closeQuiet(db)
			return nil, "", perr
		}
		sharedDB = db
		return sharedDB, path, nil
	}
	if merr := ensureMigrated(ctx, path); merr != nil {
		return nil, "", merr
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

// DB opens (creating + migrating) the global canvas DB.
func DB(ctx context.Context) (*sql.DB, error) {
	return ensureDB(ctx)
}

// CloseDB releases a handle unless it is the shared pool.
func CloseDB(db *sql.DB) {
	releaseDB(db)
}

// OpenReadOnly opens the canvas DB only if it already exists.
func OpenReadOnly(ctx context.Context) (*sql.DB, error) {
	db, _, err := openDB(ctx, false)
	if err != nil || db == nil {
		return nil, err
	}
	return db, nil
}
