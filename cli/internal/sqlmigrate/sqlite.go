package sqlmigrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var backupSeq uint64 //nolint:gochecknoglobals // atomic backup counter, intentionally process-wide.

func newBackupPath(dbPath string) string {
	seq := atomic.AddUint64(&backupSeq, 1)
	return fmt.Sprintf("%s.bak.%d.%d.%d", dbPath, os.Getpid(), time.Now().UnixNano(), seq)
}

// ApplySQLite runs pending migrations for kind (memory or graph) on dbPath.
// The returned bool is true when the database file was created or any migration ran.
func ApplySQLite(ctx context.Context, kind, dbPath string) (bool, error) {
	dbPath = filepath.Clean(dbPath)
	mu := lockForDBPath(dbPath)
	mu.Lock()
	defer mu.Unlock()

	files, listErr := listMigrations(kind)
	if listErr != nil {
		return false, listErr
	}
	maxBin := maxMigrationVersion(files)

	if sqliteUpToDate(ctx, dbPath, maxBin) {
		return false, nil
	}

	if mkdirErr := os.MkdirAll(filepath.Dir(dbPath), fileutil.DirPerm); mkdirErr != nil {
		return false, mkdirErr
	}
	unlock, lockErr := acquireDBMigrationLock(ctx, dbPath)
	if lockErr != nil {
		return false, lockErr
	}
	defer unlock()

	needCreate, statErr := ensureSQLiteParent(dbPath)
	if statErr != nil {
		return false, statErr
	}
	backupPath := newBackupPath(dbPath)

	db, openErr := openSQLite(ctx, dbPath)
	if openErr != nil {
		return false, openErr
	}

	have, versionErr := currentVersion(ctx, db)
	if versionErr != nil {
		closeQuiet(db)
		return false, versionErr
	}
	if have > maxBin {
		closeQuiet(db)
		return false, &ErrSchemaNewer{Store: kind, Have: have, Binary: maxBin}
	}

	pending := pendingMigrations(files, have)
	if len(pending) == 0 {
		closeQuiet(db)
		return false, nil
	}

	if !needCreate {
		reopened, checkpointErr := checkpointBackupReopen(ctx, db, dbPath, backupPath)
		if checkpointErr != nil {
			return false, checkpointErr
		}
		db = reopened
	}

	if applyErr := applyPendingMigrations(ctx, db, pending); applyErr != nil {
		closeQuiet(db)
		if !needCreate {
			if restoreErr := restoreSQLiteFiles(dbPath, backupPath); restoreErr != nil {
				return false, errors.Join(applyErr, fmt.Errorf("sqlmigrate: restore backup: %w", restoreErr))
			}
		}
		return false, applyErr
	}
	closeQuiet(db)
	if !needCreate {
		removeSQLiteBackup(backupPath)
	}
	return true, nil
}

// maxMigrationVersion returns the highest known migration version.
func maxMigrationVersion(files []migrationFile) int {
	if len(files) == 0 {
		return 0
	}
	return files[len(files)-1].Version
}

// ensureSQLiteParent creates the parent directory for a new database file.
// It reports whether the database file is missing and must be created.
func ensureSQLiteParent(dbPath string) (bool, error) {
	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		if mkdirErr := os.MkdirAll(filepath.Dir(dbPath), fileutil.DirPerm); mkdirErr != nil {
			return false, mkdirErr
		}
		return true, nil
	} else if statErr != nil {
		return false, statErr
	}
	return false, nil
}

// openSQLite opens the database pool and verifies connectivity.
func openSQLite(ctx context.Context, dbPath string) (*sql.DB, error) {
	db, openErr := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if openErr != nil {
		return nil, openErr
	}
	db.SetMaxOpenConns(1)
	if pingErr := db.PingContext(ctx); pingErr != nil {
		closeQuiet(db)
		return nil, pingErr
	}
	return db, nil
}

// sqliteUpToDate reports whether dbPath already exists at maxBin while no
// other process holds the migration lock. Callers use it to keep read-only
// opens off the metadata-writing lock path: each migration commits its
// schema_migrations bump in the same transaction as its DDL, so have == maxBin
// means no partial schema is visible, and holding the probe lock across the
// stat/version check confirms no migration or backup/restore swap can start
// while we inspect the file.
func sqliteUpToDate(ctx context.Context, dbPath string, maxBin int) bool {
	if maxBin <= 0 {
		return false
	}
	release, free, probeErr := store.ProbeFileLock(store.LockFilePath(dbPath))
	if probeErr != nil || !free {
		return false
	}
	defer release()
	if _, statErr := os.Stat(dbPath); statErr != nil {
		return false
	}
	have, ok := peekSQLiteVersion(ctx, dbPath)
	return ok && have == maxBin
}

// peekSQLiteVersion reads the applied schema version without taking the
// cross-process migration lock. ok is false when the database cannot be opened
// or queried, so callers fall through to the locked path and its error
// handling.
func peekSQLiteVersion(ctx context.Context, dbPath string) (int, bool) {
	db, openErr := openSQLite(ctx, dbPath)
	if openErr != nil {
		return 0, false
	}
	defer closeQuiet(db)
	have, versionErr := currentVersion(ctx, db)
	if versionErr != nil {
		return 0, false
	}
	return have, true
}

// pendingMigrations returns the migrations newer than the applied version.
func pendingMigrations(files []migrationFile, have int) []migrationFile {
	var pending []migrationFile
	for _, f := range files {
		if f.Version > have {
			pending = append(pending, f)
		}
	}
	return pending
}

// checkpointBackupReopen checkpoints the WAL, closes the pool, backs up the
// database files, and reopens the pool. On reopen failure the backup is
// restored so the caller can return the error directly.
func checkpointWAL(ctx context.Context, db *sql.DB) error {
	var busy, logFrames, checkpointed int
	if err := db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).
		Scan(&busy, &logFrames, &checkpointed); err != nil {
		return err
	}
	if busy != 0 {
		return fmt.Errorf("sqlmigrate: wal checkpoint busy=%d", busy)
	}
	return nil
}

func checkpointBackupReopen(ctx context.Context, db *sql.DB, dbPath, backupPath string) (*sql.DB, error) {
	// WAL safety: checkpoint so all committed frames are in the main
	// file, then CLOSE the pool before touching files. Copying or
	// renaming a live WAL database copies a moving target and strands
	// -wal/-shm state.
	if checkpointErr := checkpointWAL(ctx, db); checkpointErr != nil {
		closeQuiet(db)
		return nil, checkpointErr
	}
	if closeErr := db.Close(); closeErr != nil {
		return nil, closeErr
	}
	if backupErr := backupSQLiteFiles(dbPath, backupPath); backupErr != nil {
		return nil, backupErr
	}
	reopened, openErr := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if openErr != nil {
		if restoreErr := restoreSQLiteFiles(dbPath, backupPath); restoreErr != nil {
			return nil, errors.Join(openErr, fmt.Errorf("sqlmigrate: restore backup: %w", restoreErr))
		}
		return nil, openErr
	}
	reopened.SetMaxOpenConns(1)
	if pingErr := reopened.PingContext(ctx); pingErr != nil {
		closeQuiet(reopened)
		if restoreErr := restoreSQLiteFiles(dbPath, backupPath); restoreErr != nil {
			return nil, errors.Join(pingErr, fmt.Errorf("sqlmigrate: restore backup: %w", restoreErr))
		}
		return nil, pingErr
	}
	return reopened, nil
}

// applyPendingMigrations runs each pending migration in order.
func applyPendingMigrations(ctx context.Context, db *sql.DB, pending []migrationFile) error {
	for _, f := range pending {
		if _, applyErr := applyOneSQLite(ctx, db, f); applyErr != nil {
			return fmt.Errorf("sqlmigrate: %s: %w", f.Filename, applyErr)
		}
	}
	return nil
}

// CurrentVersion returns the highest applied schema_migrations version on db.
func CurrentVersion(ctx context.Context, db *sql.DB) (int, error) {
	return currentVersion(ctx, db)
}

func currentVersion(ctx context.Context, db *sql.DB) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(version), 0) FROM schema_migrations
	`).Scan(&n)
	if err != nil {
		if stringsTableMissing(err) {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

func stringsTableMissing(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "table not found")
}

func applyOneSQLite(ctx context.Context, db *sql.DB, f migrationFile) (bool, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer closeQuiet(conn)
	if _, berr := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); berr != nil {
		return false, berr
	}
	committed := false
	defer func() {
		if !committed {
			rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if _, rollbackErr := conn.ExecContext(rbCtx, `ROLLBACK`); rollbackErr != nil {
				log.Printf("sqlmigrate: rollback: %v", rollbackErr)
			}
		}
	}()
	var exists int
	err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, f.Version).Scan(&exists)
	if err != nil {
		if !stringsTableMissing(err) {
			return false, err
		}
		exists = 0
	}
	if exists > 0 {
		return false, nil
	}
	if _, err := conn.ExecContext(ctx, f.SQL); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, filename, applied_at) VALUES (?, ?, ?)`,
		f.Version, f.Filename, AppliedAt(),
	); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return false, err
	}
	committed = true
	return true, nil
}

// sqliteSidecars lists the WAL sidecar suffixes shadowing a main db file.
//
//nolint:gochecknoglobals // lookup table, intentionally package-level.
var sqliteSidecars = []string{"-wal", "-shm"}

// backupSQLiteFiles copies the main database file plus any -wal/-shm
// sidecars. Call only with no open handle on dbPath (after checkpoint+close)
// so the copy is a consistent snapshot.
func backupSQLiteFiles(dbPath, backupPath string) error {
	if copyErr := fileutil.CopyFile(dbPath, backupPath, fileutil.SecretPerm); copyErr != nil {
		return copyErr
	}
	for _, suf := range sqliteSidecars {
		if _, statErr := os.Stat(dbPath + suf); statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				continue
			}
			return statErr
		}
		if copyErr := fileutil.CopyFile(dbPath+suf, backupPath+suf, fileutil.SecretPerm); copyErr != nil {
			removeSQLiteBackup(backupPath)
			return copyErr
		}
	}
	return nil
}

// restoreSQLiteFiles moves the current live db aside, swaps the backup (main +
// sidecars) into place, then removes the old files. A failure undoes the moves
// so the live database and backup are never lost. Call only with no open
// handle on dbPath and while holding the cross-process migration lock.
type backupSidecar struct {
	suf     string
	present bool
}

func backupSidecars(backupPath string) ([]backupSidecar, error) {
	backupSides := make([]backupSidecar, 0, len(sqliteSidecars))
	for _, suf := range sqliteSidecars {
		_, statErr := os.Stat(backupPath + suf)
		switch {
		case statErr == nil:
			backupSides = append(backupSides, backupSidecar{suf: suf, present: true})
		case errors.Is(statErr, os.ErrNotExist):
			backupSides = append(backupSides, backupSidecar{suf: suf})
		default:
			return nil, statErr
		}
	}
	return backupSides, nil
}

func restoreSQLiteFiles(dbPath, backupPath string) error {
	if _, statErr := os.Stat(backupPath); statErr != nil {
		return fmt.Errorf("backup missing: %w", statErr)
	}
	backupSides, sidesErr := backupSidecars(backupPath)
	if sidesErr != nil {
		return sidesErr
	}

	type movedFile struct{ from, to string }
	asideBase := backupPath + ".restore-old"
	var movedLive []movedFile
	var placedBackup []movedFile
	moveIfExists := func(src, dst string) (bool, error) {
		if _, statErr := os.Stat(src); statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				return false, nil
			}
			return false, statErr
		}
		if err := os.Rename(src, dst); err != nil {
			return false, err
		}
		return true, nil
	}
	undo := func() {
		for i := len(placedBackup) - 1; i >= 0; i-- {
			m := placedBackup[i]
			_ = os.Rename(m.to, m.from) //nolint:errcheck // best-effort undo
		}
		for i := len(movedLive) - 1; i >= 0; i-- {
			m := movedLive[i]
			_ = os.Rename(m.to, m.from) //nolint:errcheck // best-effort undo
		}
	}
	// Move the live main db and sidecars aside (never delete first).
	for _, pair := range []movedFile{
		{from: dbPath, to: asideBase},
		{from: dbPath + sqliteSidecars[0], to: asideBase + sqliteSidecars[0]},
		{from: dbPath + sqliteSidecars[1], to: asideBase + sqliteSidecars[1]},
	} {
		moved, err := moveIfExists(pair.from, pair.to)
		if err != nil {
			undo()
			return err
		}
		if moved {
			movedLive = append(movedLive, pair)
		}
	}
	if err := os.Rename(backupPath, dbPath); err != nil {
		undo()
		return fmt.Errorf("rename backup over db: %w", err)
	}
	placedBackup = append(placedBackup, movedFile{from: backupPath, to: dbPath})
	for _, side := range backupSides {
		if !side.present {
			continue
		}
		if err := os.Rename(backupPath+side.suf, dbPath+side.suf); err != nil {
			undo()
			return fmt.Errorf("rename backup sidecar %s: %w", side.suf, err)
		}
		placedBackup = append(placedBackup, movedFile{from: backupPath + side.suf, to: dbPath + side.suf})
	}
	for _, m := range movedLive {
		_ = os.Remove(filepath.Clean(m.to)) //nolint:errcheck // best-effort cleanup
	}
	return nil
}

func removeSQLiteFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

func removeSQLiteBackup(backupPath string) {
	_ = removeSQLiteFile(backupPath) //nolint:errcheck // best-effort backup cleanup
	for _, suf := range sqliteSidecars {
		_ = removeSQLiteFile(backupPath + suf) //nolint:errcheck // best-effort backup cleanup
	}
}
