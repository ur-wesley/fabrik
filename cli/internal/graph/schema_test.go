package graph

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// seedLegacyV1 writes a v1-shaped store (sqlmigrate generation 1, old
// graph_* tables, no meta) the way binaries before v3 left it behind.
func seedLegacyV1(t *testing.T, dir string) {
	t.Helper()
	dbPath := store.GraphDBPath(dir)
	require.NoError(t, os.MkdirAll(filepath.Dir(dbPath), 0o755))
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	require.NoError(t, err)
	defer closeSQLDB(db)
	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, filename TEXT NOT NULL, applied_at TEXT NOT NULL);
		INSERT INTO schema_migrations (version, filename, applied_at) VALUES (1, '001_init.sql', '2026-10-01T00:00:00Z');
		CREATE TABLE graph_nodes (id TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL,
			path TEXT NOT NULL DEFAULT '', line INTEGER NOT NULL DEFAULT 0, lang TEXT NOT NULL DEFAULT '');
		CREATE TABLE graph_edges (src TEXT NOT NULL, dst TEXT NOT NULL DEFAULT '', kind TEXT NOT NULL,
			label TEXT NOT NULL DEFAULT '', confidence TEXT NOT NULL DEFAULT 'extracted');
		CREATE TABLE graph_files (path TEXT PRIMARY KEY, mtime TEXT NOT NULL,
			lang TEXT NOT NULL DEFAULT '', ok INTEGER NOT NULL DEFAULT 1);
		INSERT INTO graph_nodes (id, kind, name, path, line, lang) VALUES ('sym:a.go:Old', 'symbol', 'Old', 'a.go', 1, 'go');
	`)
	require.NoError(t, err)
}

func TestOpenRefusesLegacyV1(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	seedLegacyV1(t, dir)

	_, err = Open(context.Background(), dir)
	require.Error(t, err)
	assert.Equal(t, "graph schema v1 unsupported, run: fabrik graph build --fresh", err.Error())
}

func TestRepoStatusNeedsFreshLegacyV1(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	seedLegacyV1(t, dir)

	ctx := context.Background()
	r, err := RepoStatus(ctx, dir)
	require.NoError(t, err)
	assert.False(t, r.Indexed)
	assert.True(t, r.NeedsFresh)
	assert.Equal(t, 1, r.SchemaVersion)
}

func TestFreshBuildRepairsLegacyV1(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	seedLegacyV1(t, dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"), 0o644))

	res, err := FreshBuild(context.Background(), dir)
	require.NoError(t, err)
	assert.True(t, res.Fresh)

	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	var schema string
	require.NoError(t, db.sql.QueryRowContext(context.Background(), 
		`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&schema))
	assert.Equal(t, "3", schema)
}

func TestGreenfieldCreatesV3Tables(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)

	for _, table := range []string{
		"meta", "nodes", "edges", "edge_candidates", "files",
		"file_imports", "fts_symbols", "trigrams", "communities", "processes",
		"process_members", "routes", "query_log",
	} {
		var n int
		require.NoError(t, db.sql.QueryRowContext(context.Background(), 
			`SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, table).Scan(&n),
			"table %s must exist", table)
		assert.Equal(t, 1, n, "table %s must exist", table)
	}

	var journal, sync string
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `PRAGMA journal_mode`).Scan(&journal))
	assert.Equal(t, "wal", journal)
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `PRAGMA synchronous`).Scan(&sync))
	assert.Equal(t, "1", sync, "synchronous=NORMAL")

	cols := map[string]bool{}
	rows, err := db.sql.QueryContext(context.Background(), `PRAGMA table_info(nodes)`)
	require.NoError(t, err)
	defer closeRows(rows)
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		require.NoError(t, rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk))
		cols[name] = true
	}
	require.NoError(t, rows.Err())
	for _, c := range []string{
		"id", "kind", "path", "name", "signature", "lang", "line",
		"endline", "doc", "community", "pagerank", "godnode",
	} {
		assert.True(t, cols[c], "nodes must carry %s", c)
	}

	ecols := map[string]bool{}
	erows, err := db.sql.QueryContext(context.Background(), `PRAGMA table_info(edges)`)
	require.NoError(t, err)
	defer closeRows(erows)
	for erows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		require.NoError(t, erows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk))
		ecols[name] = true
	}
	require.NoError(t, erows.Err())
	for _, c := range []string{"src", "dst", "kind", "confidence", "weight", "candidates", "line"} {
		assert.True(t, ecols[c], "edges must carry %s", c)
	}
}

func TestStatusReportsV3Fields(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"), 0o644))

	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	_, err = db.Build(context.Background())
	require.NoError(t, err)

	s, err := db.Status(context.Background())
	require.NoError(t, err)
	assert.True(t, s.Indexed)
	assert.Equal(t, 3, s.SchemaVersion)
	assert.Equal(t, 1, s.Files)
	assert.Equal(t, 1, s.Symbols)
	assert.GreaterOrEqual(t, s.Edges, 1, "file->symbol contains edge")
	assert.True(t, s.FTSOk, "fts_symbols must mirror symbol nodes after build")
	assert.False(t, s.Stale)
	assert.Equal(t, 0, s.StaleFiles)
	assert.NotEmpty(t, s.LastBuildAt)
	// Orphan symbol attaches to its file community via contains.
	assert.Equal(t, 1, s.Communities)
	assert.Equal(t, 0, s.Processes, "lone main() has no 2-step flow")
}
