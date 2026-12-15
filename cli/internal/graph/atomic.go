package graph

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

//nolint:gochecknoglobals // unique staging file suffix counter.
var stagingSeq atomic.Uint64

func newStagingPath(dbPath string) string {
	return fmt.Sprintf("%s.staging.%d.%d.%d",
		dbPath, os.Getpid(), time.Now().UnixNano(), stagingSeq.Add(1))
}

func removeGraphFileSet(path string) {
	for _, p := range []string{path, path + "-wal", path + "-shm", path + "-journal"} {
		removeFileQuietly(p)
	}
}

// openStagedGraphDB creates a fresh v3 schema in stagePath and opens it with
// the same pragmas as a live graph store.
func openStagedGraphDB(ctx context.Context, repoRoot, stagePath string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(stagePath), fileutil.DirPerm); err != nil {
		return nil, err
	}
	if err := EnsureV3(ctx, stagePath); err != nil {
		return nil, err
	}
	sqlDB, err := sql.Open("sqlite", sqliteutil.DSN(stagePath))
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(4)
	if err := sqlDB.PingContext(ctx); err != nil {
		closeSQLDB(sqlDB)
		return nil, err
	}
	if err := setPragmas(ctx, sqlDB); err != nil {
		closeSQLDB(sqlDB)
		return nil, err
	}
	return &DB{Repo: repoRoot, sql: sqlDB, dbPath: stagePath}, nil
}

// sealAndCloseStagedGraphDB folds the staging WAL into the main file and
// closes the handle cleanly. Critical on Windows: the file must have no open
// handles before it can be renamed over the live graph.db.
func sealAndCloseStagedGraphDB(db *DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := db.sql.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		closeSQLDB(db.sql)
		return err
	}
	if _, err := db.sql.ExecContext(ctx, `PRAGMA journal_mode=DELETE`); err != nil {
		closeSQLDB(db.sql)
		return err
	}
	return db.sql.Close()
}

// swapStagedGraphDB replaces dbPath with the finished staging database under
// a cross-process lock. Stale live -wal/-shm/-journal files are moved aside
// first and restored if the atomic rename itself fails.
func swapStagedGraphDB(ctx context.Context, dbPath, stagePath string) error {
	unlock, err := store.AcquireFileLock(ctx, dbPath+".lock")
	if err != nil {
		return err
	}
	defer unlock()

	type movedSidecar struct{ from, to string }
	var moved []movedSidecar
	restore := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			_ = os.Rename(moved[i].to, moved[i].from) //nolint:errcheck // best-effort restore
		}
	}
	for _, suf := range []string{"-wal", "-shm", "-journal"} {
		src := dbPath + suf
		if _, statErr := os.Stat(src); statErr != nil {
			continue
		}
		backup := stagePath + ".old" + suf
		if renameErr := os.Rename(src, backup); renameErr != nil {
			restore()
			return renameErr
		}
		moved = append(moved, movedSidecar{from: src, to: backup})
	}
	if renameErr := os.Rename(stagePath, dbPath); renameErr != nil {
		restore()
		return renameErr
	}
	for _, m := range moved {
		removeFileQuietly(m.to)
	}
	ddlReady.Delete(dbPath)
	return nil
}

func (d *DB) runBuildHook(phase string) error {
	if d.buildHook == nil {
		return nil
	}
	return d.buildHook(phase)
}

func (d *DB) closeForSwap() error {
	if d.sql == nil {
		return nil
	}
	if d.shared {
		invalidatePath(d.dbPath)
		d.sql = nil
		return nil
	}
	if err := d.sql.Close(); err != nil {
		return err
	}
	d.sql = nil
	return nil
}

func (d *DB) reopenAfterSwap(ctx context.Context) error {
	sqlDB, shared, err := acquireDB(ctx, d.dbPath)
	if err != nil {
		return err
	}
	d.sql = sqlDB
	d.shared = shared
	return nil
}

// buildFullAtomic builds the full graph in a same-directory staging database
// and swaps it over graph.db only after the build completes successfully. A
// failure never wipes the live store or leaves file rows stamped clean with
// missing nodes/edges.
func (d *DB) buildFullAtomic(
	ctx context.Context, files []string, jobs int, res BuildResult,
) (BuildResult, error) {
	if d.dbPath == "" {
		return BuildResult{}, fmt.Errorf("fabrik: graph db path is unknown")
	}
	stagePath := newStagingPath(d.dbPath)
	defer removeGraphFileSet(stagePath)
	if err := os.MkdirAll(filepath.Dir(d.dbPath), fileutil.DirPerm); err != nil {
		return BuildResult{}, err
	}
	stage, err := openStagedGraphDB(ctx, d.Repo, stagePath)
	if err != nil {
		return BuildResult{}, err
	}
	stage.buildHook = d.buildHook
	closed := false
	defer func() {
		if !closed {
			closeSQLDB(stage.sql)
		}
	}()
	if hookErr := d.runBuildHook("stage-open"); hookErr != nil {
		return BuildResult{}, hookErr
	}
	built, err := stage.buildFull(ctx, files, nil, jobs, res)
	if err != nil {
		return BuildResult{}, err
	}
	if hookErr := d.runBuildHook("before-seal"); hookErr != nil {
		return BuildResult{}, hookErr
	}
	if sealErr := sealAndCloseStagedGraphDB(stage); sealErr != nil {
		return BuildResult{}, sealErr
	}
	closed = true
	if closeErr := d.closeForSwap(); closeErr != nil {
		return BuildResult{}, closeErr
	}
	swapErr := swapStagedGraphDB(ctx, d.dbPath, stagePath)
	reopenErr := d.reopenAfterSwap(ctx)
	if swapErr != nil {
		return BuildResult{}, swapErr
	}
	if reopenErr != nil {
		return BuildResult{}, reopenErr
	}
	return built, nil
}

// freshBuildWithHook is FreshBuild with an optional test seam.
func freshBuildWithHook(
	ctx context.Context, repoRoot string, hook func(string) error,
) (BuildResult, error) {
	//nolint:contextcheck // RequireRepo has no ctx API.
	root, err := store.RequireRepo(repoRoot)
	if err != nil {
		return BuildResult{}, err
	}
	dbPath := store.GraphDBPath(root)
	if err := os.MkdirAll(filepath.Dir(dbPath), fileutil.DirPerm); err != nil {
		return BuildResult{}, err
	}
	files, err := walkSourceFiles(root)
	if err != nil {
		return BuildResult{}, fmt.Errorf("fabrik: graph: %w", err)
	}
	sort.Strings(files)
	jobs := resolveJobs(0)
	res := BuildResult{Files: len(files), Langs: map[string]*LangStats{}, Warns: []string{}, Jobs: jobs, Fresh: true}

	stagePath := newStagingPath(dbPath)
	defer removeGraphFileSet(stagePath)
	stage, err := openStagedGraphDB(ctx, root, stagePath)
	if err != nil {
		return BuildResult{}, err
	}
	stage.buildHook = hook
	closed := false
	defer func() {
		if !closed {
			closeSQLDB(stage.sql)
		}
	}()
	if hook != nil {
		if hookErr := hook("stage-open"); hookErr != nil {
			return BuildResult{}, hookErr
		}
	}
	built, err := stage.buildFull(ctx, files, nil, jobs, res)
	if err != nil {
		return BuildResult{}, err
	}
	if hook != nil {
		if hookErr := hook("before-seal"); hookErr != nil {
			return BuildResult{}, hookErr
		}
	}
	if sealErr := sealAndCloseStagedGraphDB(stage); sealErr != nil {
		return BuildResult{}, sealErr
	}
	closed = true
	// Close any stale pooled handle before replacing the files so Windows can
	// rename over graph.db and long-lived hosts reopen the new store.
	invalidatePath(dbPath)
	if err := swapStagedGraphDB(ctx, dbPath, stagePath); err != nil {
		return BuildResult{}, err
	}
	built.Fresh = true
	return built, nil
}
