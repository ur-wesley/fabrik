package memory

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var (
	sharedPool bool       //nolint:gochecknoglobals // process-wide shared pool flag, intentionally package-level.
	sharedDB   *sql.DB    //nolint:gochecknoglobals // process-wide shared handle, guarded by sharedDBMu.
	sharedDBMu sync.Mutex //nolint:gochecknoglobals // guards sharedPool and sharedDB lifecycle.
)

func EnableSharedPool(v bool) {
	sharedDBMu.Lock()
	sharedPool = v
	sharedDBMu.Unlock()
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
	if !create {
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			return nil, path, nil
		} else if statErr != nil {
			return nil, "", statErr
		}
	}
	changed, err := sqlmigrate.ApplySQLite(ctx, "memory", path)
	if err != nil {
		return nil, "", err
	}
	if changed {
		listen.SignalMemory() //nolint:contextcheck // no ctx API.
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
		SELECT id FROM sessions WHERE ended_at IS NULL AND actor = ? LIMIT 1`, actor).Scan(&sid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return sid, err
}
