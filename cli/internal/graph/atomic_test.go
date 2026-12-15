package graph

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFullRebuildFailurePreservesLiveGraph(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()
	before := snapGraph(t, db)

	// Dirty every file so Build takes the >30% full-rebuild path.
	files, err := walkSourceFiles(dir)
	require.NoError(t, err)
	future := time.Now().Add(5 * time.Second)
	for _, rel := range files {
		abs := filepath.Join(dir, rel)
		data, readErr := os.ReadFile(abs)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(abs, append(data, '\n'), 0o644))
		require.NoError(t, os.Chtimes(abs, future, future))
	}

	stageErr := errors.New("injected full rebuild failure")
	db.buildHook = func(phase string) error {
		if phase == "after-reset" {
			return stageErr
		}
		return nil
	}
	_, err = db.Build(ctx)
	require.ErrorIs(t, err, stageErr)

	assert.Equal(t, before, snapGraph(t, db), "failed full rebuild must not modify the live graph")
	matches, globErr := filepath.Glob(filepath.Join(dir, ".fabrik", "graph.db.staging.*"))
	require.NoError(t, globErr)
	assert.Empty(t, matches, "staging files must be cleaned up")

	db.buildHook = nil
	res, err := db.Build(ctx)
	require.NoError(t, err)
	assert.True(t, res.Full)
	assert.NotEqual(t, before, snapGraph(t, db))
}

func TestFreshBuildFailurePreservesLiveGraph(t *testing.T) {
	dir, db := setupFreshRepo(t)
	ctx := context.Background()
	before := snapGraph(t, db)

	stageErr := errors.New("injected fresh build failure")
	_, err := freshBuildWithHook(ctx, dir, func(phase string) error {
		if phase == "after-reset" {
			return stageErr
		}
		return nil
	})
	require.ErrorIs(t, err, stageErr)
	assert.Equal(t, before, snapGraph(t, db), "failed fresh build must not wipe the live graph")
	require.NoError(t, db.Close())

	matches, globErr := filepath.Glob(filepath.Join(dir, ".fabrik", "graph.db.staging.*"))
	require.NoError(t, globErr)
	assert.Empty(t, matches)

	res, err := FreshBuild(ctx, dir)
	require.NoError(t, err)
	assert.True(t, res.Fresh)
	reopened, err := Open(ctx, dir)
	require.NoError(t, err)
	defer closeGraphDB(reopened)
	var nodes int
	require.NoError(t, reopened.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes`).Scan(&nodes))
	assert.Positive(t, nodes)
}

func TestFreshBuildRemovesStaleSidecars(t *testing.T) {
	dir, db := setupFreshRepo(t)
	require.NoError(t, db.Close())
	dbPath := filepath.Join(dir, ".fabrik", "graph.db")
	require.NoError(t, os.WriteFile(dbPath+"-wal", []byte("stale-wal-junk"), 0o600))
	require.NoError(t, os.WriteFile(dbPath+"-shm", []byte("stale-shm-junk"), 0o600))

	_, err := FreshBuild(context.Background(), dir)
	require.NoError(t, err)
	if body, readErr := os.ReadFile(dbPath + "-wal"); readErr == nil {
		assert.NotEqual(t, "stale-wal-junk", string(body), "stale -wal must not survive swap")
	}
	reopened, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(reopened)
	stale, err := reopened.CheckStale(context.Background())
	require.NoError(t, err)
	assert.Empty(t, stale)
}

func TestStructEdgePersistsSourceLine(t *testing.T) {
	_, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()
	var line int
	err := db.sql.QueryRowContext(ctx, `
		SELECT line FROM edges
		WHERE kind = 'member' AND src LIKE 'sym:store.go:%'
		LIMIT 1`).Scan(&line)
	require.NoError(t, err, "expected a persisted member struct edge from store.go")
	assert.Greater(t, line, 1, "struct edge line must be the source line, not the literal candidates value 1")
}

func TestFullRebuildFailureDoesNotPurgeRemovedLiveFilesBeforeDecision(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()
	before := snapGraph(t, db)

	// Delete one file and dirty every remaining file so the build takes the
	// full-rebuild path. The removed file's live rows must survive a failure.
	removedRel := "sibling.py"
	require.NoError(t, os.Remove(filepath.Join(dir, filepath.FromSlash(removedRel))))
	files, err := walkSourceFiles(dir)
	require.NoError(t, err)
	future := time.Now().Add(5 * time.Second)
	for _, rel := range files {
		abs := filepath.Join(dir, rel)
		data, readErr := os.ReadFile(abs)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(abs, append(data, '\n'), 0o644))
		require.NoError(t, os.Chtimes(abs, future, future))
	}

	stageErr := errors.New("injected full rebuild failure with removed file")
	db.buildHook = func(phase string) error {
		if phase == "after-reset" {
			return stageErr
		}
		return nil
	}
	_, err = db.Build(ctx)
	require.ErrorIs(t, err, stageErr)
	assert.Equal(t, before, snapGraph(t, db),
		"live store must not purge removed files before the full rebuild is decided and succeeds")
}

func TestSharedPoolFullBuildSwapRevalidatesPooledHandle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	EnableSharedPool(true)
	t.Cleanup(ResetSharedPoolForTest)
	seedRepo(t, dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"), 0o644))

	db1, err := Open(ctx, dir)
	require.NoError(t, err)
	oldHandle := db1.sql
	db2, err := Open(ctx, dir)
	require.NoError(t, err)
	assert.Same(t, oldHandle, db2.sql)
	dbPath := filepath.Join(dir, ".fabrik", "graph.db")

	res, err := db1.Build(ctx)
	require.NoError(t, err)
	assert.True(t, res.Full)
	assert.NotSame(t, oldHandle, db1.sql, "swap must reopen a fresh pooled handle")
	if _, execErr := oldHandle.ExecContext(ctx, `SELECT 1`); execErr == nil {
		t.Fatal("pre-swap pooled handle must be invalidated")
	}
	poolMu.Lock()
	pooled := poolDBs[dbPath]
	poolMu.Unlock()
	assert.Same(t, db1.sql, pooled, "pool must hold the post-swap handle")
	var nodes int
	require.NoError(t, db1.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes`).Scan(&nodes))
	assert.Positive(t, nodes)
	db3, err := Open(ctx, dir)
	require.NoError(t, err)
	assert.Same(t, db1.sql, db3.sql)
}

func TestIncrementalFailureDoesNotStampFilesClean(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()

	rel := "main.go"
	abs := filepath.Join(dir, rel)
	var oldHash string
	require.NoError(t, db.sql.QueryRowContext(ctx,
		`SELECT hash FROM files WHERE path = ?`, rel).Scan(&oldHash))

	data, err := os.ReadFile(abs)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(abs,
		append(data, []byte("\nfunc addedAfterFailure() {}\n")...), 0o644))
	future := time.Now().Add(5 * time.Second)
	require.NoError(t, os.Chtimes(abs, future, future))

	stageErr := errors.New("injected incremental failure")
	db.buildHook = func(phase string) error {
		if phase == "after-dirty-persist" {
			return stageErr
		}
		return nil
	}
	_, err = db.Build(ctx)
	require.ErrorIs(t, err, stageErr)

	var hashAfter string
	require.NoError(t, db.sql.QueryRowContext(ctx,
		`SELECT hash FROM files WHERE path = ?`, rel).Scan(&hashAfter))
	assert.Equal(t, oldHash, hashAfter, "failed incremental build must leave the file row stale")
	stale, err := db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Contains(t, stale, rel)

	db.buildHook = nil
	_, err = db.Build(ctx)
	require.NoError(t, err)
	stale, err = db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Empty(t, stale)
}
