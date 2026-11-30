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

	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var (
	sharedPool   bool
	sharedDB     *sql.DB
	sharedDBOnce sync.Once
	sharedDBErr  error

	migratedMu    sync.Mutex
	migratedPaths = map[string]bool{}
	writeTxMu     sync.Mutex
)

// EnableSharedPool toggles the single-connection shared pool (used by long-lived hosts).
func EnableSharedPool(v bool) {
	sharedPool = v
}

// ResetSharedPoolForTest drops the shared handle so tests can point at temp dirs.
func ResetSharedPoolForTest() {
	if sharedDB != nil {
		_ = sharedDB.Close()
	}
	sharedDB = nil
	sharedDBOnce = sync.Once{}
	sharedDBErr = nil
	sharedPool = false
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
// concurrent goroutines in WAL mode never hit SQLITE_BUSY on read->write upgrade.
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
			_ = tx.Rollback()
			writeTxMu.Unlock()
		}
	}
	return tx, cleanup, nil
}

func commitWriteTx(tx *sql.Tx, cleanup func()) error {
	err := tx.Commit()
	if err == nil {
		// Release lock without rolling back after successful commit.
		// cleanup still unlocks because Commit succeeded.
	}
	cleanup()
	return err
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
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return nil, path, nil
		} else if err != nil {
			return nil, "", err
		}
	}
	if sharedPool {
		sharedDBOnce.Do(func() {
			if sharedDBErr = ensureMigrated(ctx, path); sharedDBErr != nil {
				return
			}
			sharedDB, sharedDBErr = sql.Open("sqlite", sqliteutil.DSN(path))
			if sharedDBErr == nil {
				sharedDB.SetMaxOpenConns(1)
				sharedDBErr = sharedDB.PingContext(ctx)
			}
		})
		if sharedDBErr != nil {
			return nil, "", sharedDBErr
		}
		return sharedDB, path, nil
	}
	if err := ensureMigrated(ctx, path); err != nil {
		return nil, "", err
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(path))
	if err != nil {
		return nil, "", err
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, "", err
	}
	return db, path, nil
}

func ensureDB(ctx context.Context) (*sql.DB, error) {
	db, _, err := openDB(ctx, true)
	return db, err
}

func releaseDB(db *sql.DB) {
	if sharedPool || db == nil || db == sharedDB {
		return
	}
	_ = db.Close()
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
