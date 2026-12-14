package graph

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func seedRepo(t *testing.T, dir string) {
	t.Helper()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
}

// TestDDLCacheSkipsRepeatOpen pins the per-path DDL cache: the first Open
// records a fingerprint, a file change invalidates it, and the indexes are
// re-ensured after the invalidation.
func TestDDLCacheSkipsRepeatOpen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	seedRepo(t, dir)
	db, err := Open(ctx, dir)
	require.NoError(t, err)
	dbPath := store.GraphDBPath(dir)
	first, ok := ddlReady.Load(dbPath)
	require.True(t, ok, "first Open must cache the DDL fingerprint")
	require.NoError(t, db.Close())

	// Second Open without file changes must succeed and keep the cache warm.
	db2, err := Open(ctx, dir)
	require.NoError(t, err)
	second, ok := ddlReady.Load(dbPath)
	require.True(t, ok)
	assert.Equal(t, first, second, "unchanged file keeps its cached fingerprint")
	require.NoError(t, db2.Close())

	// Change the DB file behind the cache's back: the fingerprint no longer
	// matches, so the DDL runs again and recreates the dropped index.
	raw, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	require.NoError(t, err)
	_, err = raw.ExecContext(ctx, `DROP INDEX idx_nodes_name_lower`)
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	db3, err := Open(ctx, dir)
	require.NoError(t, err)
	defer closeGraphDB(db3)
	var n int
	require.NoError(t, db3.sql.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE name = 'idx_nodes_name_lower'`).Scan(&n))
	assert.Equal(t, 1, n, "index must be re-ensured after invalidation")
}

// TestSharedPoolReusesHandle pins the pooled-handle path: repeated Opens in
// one process share one *sql.DB, Close leaves it alive, and FreshBuild closes
// the stale handle before rebuilding.
func TestSharedPoolReusesHandle(t *testing.T) {
	EnableSharedPool(true)
	ctx := context.Background()
	dir := t.TempDir()
	// Registered after TempDir so it runs first (LIFO) and releases the
	// pooled handle before the directory is removed.
	t.Cleanup(ResetSharedPoolForTest)
	seedRepo(t, dir)
	db1, err := Open(ctx, dir)
	require.NoError(t, err)
	db2, err := Open(ctx, dir)
	require.NoError(t, err)
	assert.Same(t, db1.sql, db2.sql, "shared pool must return the same handle")

	require.NoError(t, db2.Close())
	if _, execErr := db1.sql.ExecContext(ctx, `SELECT 1`); execErr != nil {
		t.Fatalf("pooled handle must survive Close: %v", execErr)
	}

	_, err = FreshBuild(ctx, dir)
	require.NoError(t, err)
	if _, execErr := db1.sql.ExecContext(ctx, `SELECT 1`); execErr == nil {
		t.Fatal("FreshBuild must close the stale pooled handle")
	}
	db3, err := Open(ctx, dir)
	require.NoError(t, err)
	defer closeGraphDB(db3)
	if _, err := db3.sql.ExecContext(ctx, `SELECT 1`); err != nil {
		t.Fatalf("reopened pooled handle must work: %v", err)
	}
}

// TestStaleFlagShortCircuits pins the boolean stale probe used by read tools:
// unchanged tree -> false, edited file -> true, extra DB row -> true.
func TestStaleFlagShortCircuits(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	seedRepo(t, dir)
	mainGo := filepath.Join(dir, "main.go")
	require.NoError(t, os.WriteFile(mainGo, []byte("package main\n\nfunc main() {}\n"), 0o644))
	db, err := Open(ctx, dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	_, err = db.Build(ctx)
	require.NoError(t, err)
	assert.False(t, db.staleFlag(ctx), "fresh build must not look stale")

	future := time.Now().Add(3 * time.Second)
	require.NoError(t, os.Chtimes(mainGo, future, future))
	assert.True(t, db.staleFlag(ctx), "edited mtime must look stale")

	// Restore freshness, then inject a DB-only file row (extra).
	_, err = db.Build(ctx)
	require.NoError(t, err)
	assert.False(t, db.staleFlag(ctx))
	_, err = db.sql.ExecContext(ctx,
		`INSERT INTO files (path, lang) VALUES ('ghost.go', 'go')`)
	require.NoError(t, err)
	assert.True(t, db.staleFlag(ctx), "DB row without a file must look stale")
}

// TestResolveSymbolIDIndexed pins the index-backed symbol resolution tiers.
func TestResolveSymbolIDIndexed(t *testing.T) {
	db := openPerfDB(t)
	ctx := context.Background()
	_, err := db.sql.ExecContext(ctx, `
		INSERT INTO nodes (id, kind, name, path, qname) VALUES
			('sym:a.go:Run', 'func', 'Run', 'a.go', 'Run'),
			('sym:a.go:Counter.Inc', 'method', 'Inc', 'a.go', 'Counter.Inc'),
			('sym:b.go:Helper', 'func', 'Helper', 'b.go', 'Helper')`)
	require.NoError(t, err)

	id, err := db.resolveSymbolID(ctx, "Counter.Inc")
	require.NoError(t, err)
	assert.Equal(t, "sym:a.go:Counter.Inc", id, "qualified qname probe wins")

	id, err = db.resolveSymbolID(ctx, "helper")
	require.NoError(t, err)
	assert.Equal(t, "sym:b.go:Helper", id, "case-insensitive short name")

	_, err = db.resolveSymbolID(ctx, "missing")
	assert.ErrorContains(t, err, "not found")

	_, err = db.sql.ExecContext(ctx,
		`INSERT INTO nodes (id, kind, name, path, qname) VALUES ('sym:c.go:Run', 'func', 'Run', 'c.go', 'Run')`)
	require.NoError(t, err)
	_, err = db.resolveSymbolID(ctx, "Run")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ambiguous symbol Run")
}

// TestJoinCypherEdgePairsBatched pins the batched edge join: kind filter,
// destination set filter, deterministic order, and the row limit.
func TestJoinCypherEdgePairsBatched(t *testing.T) {
	db := openPerfDB(t)
	ctx := context.Background()
	for _, e := range [][3]string{
		{"sym:a.go:A", "sym:b.go:B", "calls"},
		{"sym:a.go:A", "sym:b.go:B", "references"},
		{"sym:a.go:A", "sym:c.go:C", "calls"},
		{"sym:d.go:D", "sym:b.go:B", "calls"},
	} {
		_, err := db.sql.ExecContext(ctx,
			`INSERT INTO edges (src, dst, kind) VALUES (?, ?, ?)`, e[0], e[1], e[2])
		require.NoError(t, err)
	}

	aIDs := []string{"sym:a.go:A", "sym:d.go:D"}
	bSet := map[string]bool{"sym:b.go:B": true, "sym:c.go:C": true}
	pairs, err := db.joinCypherEdgePairs(ctx, aIDs, bSet, "calls", -1)
	require.NoError(t, err)
	require.Len(t, pairs, 3)
	assert.Equal(t, "sym:a.go:A", pairs[0].a)
	assert.Equal(t, "sym:b.go:B", pairs[0].b)
	assert.Equal(t, "calls", pairs[0].e.Kind)

	limited, err := db.joinCypherEdgePairs(ctx, aIDs, bSet, "calls", 1)
	require.NoError(t, err)
	assert.Len(t, limited, 1, "limit bounds the batched fetch")
}

// TestBuildBatchesFullRebuild pins the chunked persistence: a full rebuild of
// more than one 256-file chunk writes each file exactly once, and an
// incremental rebuild of one dirty file does not duplicate rows.
func TestBuildBatchesFullRebuild(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	seedRepo(t, dir)
	const files = persistChunkSize + 44
	for i := 0; i < files; i++ {
		body := "package gen\n\nfunc F" + itoa(i) + "() {}\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "f"+itoa(i)+".go"), []byte(body), 0o644))
	}
	db, err := Open(ctx, dir)
	require.NoError(t, err)
	defer closeGraphDB(db)

	res, err := db.Build(ctx)
	require.NoError(t, err)
	assert.Equal(t, files, res.Parsed)
	var nodes, edges, fileRows int
	require.NoError(t, db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE kind != 'file'`).Scan(&nodes))
	assert.Equal(t, files, nodes, "one symbol per generated file")
	require.NoError(t, db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges WHERE kind = 'contains'`).Scan(&edges))
	assert.Equal(t, files, edges, "one contains edge per symbol")
	require.NoError(t, db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&fileRows))
	assert.Equal(t, files, fileRows)

	// Incremental: rewrite one file, rebuild, rows stay unique.
	dirtyRel := "f" + itoa(7) + ".go"
	require.NoError(t, os.WriteFile(filepath.Join(dir, dirtyRel),
		[]byte("package gen\n\nfunc F7() {}\nfunc Extra() {}\n"), 0o644))
	_, err = db.Build(ctx)
	require.NoError(t, err)
	require.NoError(t, db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE kind != 'file'`).Scan(&nodes))
	assert.Equal(t, files+1, nodes, "dirty file re-persisted without duplicates")
}

// TestAssignSmartProcesses pins the post-trim batched process assignment.
func TestAssignSmartProcesses(t *testing.T) {
	db := openPerfDB(t)
	ctx := context.Background()
	_, err := db.sql.ExecContext(ctx, `
		INSERT INTO processes (id, kind, entry) VALUES ('proc:a', 'test', 'sym:a.go:A');
		INSERT INTO process_members (process_id, node_id, ord) VALUES ('proc:a', 'sym:a.go:A', 0)`)
	require.NoError(t, err)

	kept := []smartFullNode{
		{n: Node{ID: "sym:a.go:A"}},
		{n: Node{ID: "sym:b.go:B"}},
	}
	db.assignSmartProcesses(ctx, kept)
	assert.Equal(t, "proc:a", kept[0].proc)
	assert.Empty(t, kept[1].proc)
}
