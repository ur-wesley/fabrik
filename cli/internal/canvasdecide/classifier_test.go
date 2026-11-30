package canvasdecide

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

func mkThought(title, body, fileRefs string) canvasstore.Thought {
	return canvasstore.Thought{Kind: "decision", Title: title, Body: body, FileRefsJSON: fileRefs}
}

type graphNode struct {
	id   string
	path string
	god  int
	pr   float64
	comm int
}

type graphEdge struct {
	src, dst, kind string
}

type graphRoute struct {
	pattern, method, handler, framework string
}

// mkGraphRepo creates a temp repo dir with a minimal .fabrik/graph.db carrying
// the v3 tables the classifier reads (nodes/edges/routes).
func mkGraphRepo(t *testing.T, nodes []graphNode, edges []graphEdge, routes []graphRoute) string {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".fabrik"), 0o755))
	dbPath := filepath.Join(dir, ".fabrik", "graph.db")
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	require.NoError(t, err)
	defer func() {
		require.NoError(t, db.Close())
	}()
	_, err = db.ExecContext(ctx, `
		CREATE TABLE nodes (id TEXT PRIMARY KEY, godnode INTEGER NOT NULL DEFAULT 0,
			pagerank REAL NOT NULL DEFAULT 0, path TEXT NOT NULL DEFAULT '', community INTEGER);
		CREATE TABLE edges (src TEXT NOT NULL, dst TEXT NOT NULL, kind TEXT NOT NULL,
			PRIMARY KEY(src,dst,kind));
		CREATE TABLE routes (path_pattern TEXT NOT NULL, method TEXT NOT NULL DEFAULT '',
			handler_id TEXT NOT NULL DEFAULT '', framework TEXT NOT NULL DEFAULT '',
			PRIMARY KEY(path_pattern, method));`)
	require.NoError(t, err)
	for _, n := range nodes {
		_, err = db.ExecContext(ctx, `INSERT INTO nodes (id, godnode, pagerank, path, community) VALUES (?, ?, ?, ?, ?)`,
			n.id, n.god, n.pr, n.path, n.comm)
		require.NoError(t, err)
	}
	for _, e := range edges {
		_, err = db.ExecContext(ctx, `INSERT INTO edges (src, dst, kind) VALUES (?, ?, ?)`, e.src, e.dst, e.kind)
		require.NoError(t, err)
	}
	for _, r := range routes {
		_, err = db.ExecContext(ctx, `INSERT INTO routes (path_pattern, method, handler_id, framework) VALUES (?, ?, ?, ?)`,
			r.pattern, r.method, r.handler, r.framework)
		require.NoError(t, err)
	}
	return dir
}

// signalBool reads a boolean classifier signal, failing the test when the
// signal is missing or not a bool.
func signalBool(t *testing.T, signals map[string]any, key string) bool {
	t.Helper()
	v, ok := signals[key].(bool)
	require.True(t, ok, "signal %q missing or not a bool", key)
	return v
}

func TestVirtualHeuristicType1Keywords(t *testing.T) {
	for _, tc := range []struct {
		name  string
		title string
		body  string
	}{
		{"schema", "Change user schema", "add column to users table"},
		{"migration", "Database migration plan", "add migration for orders"},
		{"auth", "Rework auth flow", "touch login sessions"},
		{"api-breaking", "Public API v2", "api-breaking change to endpoints"},
		{"sql", "Tune report query", "edit report.sql for finance"},
	} {
		th := mkThought(tc.title, tc.body, `[]`)
		rev, conf, reasons := ClassifyThought(context.Background(), th, "")
		assert.Equal(t, Type1, rev, tc.name)
		assert.GreaterOrEqual(t, conf, 70, tc.name)
		assert.NotEmpty(t, reasons, tc.name)
		c := ClassifyDetailed(context.Background(), th, "")
		assert.Equal(t, Type1, c.Reversibility, tc.name)
		assert.False(t, signalBool(t, c.Signals, "grounded"), "virtual must not ground")
		assert.True(t, signalBool(t, c.Signals, "virtual"))
	}
}

func TestVirtualHeuristicType2UIRefactor(t *testing.T) {
	th := mkThought("Refactor settings page layout", "update button colors and CSS", `[]`)
	rev, conf, reasons := ClassifyThought(context.Background(), th, "")
	assert.Equal(t, Type2, rev)
	assert.GreaterOrEqual(t, conf, 60)
	assert.NotEmpty(t, reasons)
	c := ClassifyDetailed(context.Background(), th, "")
	assert.Equal(t, Type2, c.Reversibility)
	assert.True(t, signalBool(t, c.Signals, "virtual"))
}

func TestGroundedGodNodeTouched(t *testing.T) {
	repo := mkGraphRepo(t,
		[]graphNode{
			{id: "sym:pkg/a.go:Hub", path: "pkg/a.go", god: 1, pr: 9.5, comm: 1},
			{id: "sym:pkg/a.go:Leaf", path: "pkg/a.go", god: 0, pr: 1.0, comm: 1},
		},
		[]graphEdge{{src: "sym:pkg/a.go:Hub", dst: "sym:pkg/a.go:Leaf", kind: "calls"}},
		nil)
	// Path ref hits the god node in the same file.
	th := mkThought("Tweak helper", "small behavior change", `["pkg/a.go"]`)
	rev, conf, reasons := ClassifyThought(context.Background(), th, repo)
	assert.Equal(t, Type1, rev)
	assert.GreaterOrEqual(t, conf, 85)
	assert.NotEmpty(t, reasons)
	c := ClassifyDetailed(context.Background(), th, repo)
	assert.True(t, signalBool(t, c.Signals, "grounded"))
	assert.True(t, signalBool(t, c.Signals, "touches_god_node"))
}

func TestGroundedGodNodeViaSymbol(t *testing.T) {
	repo := mkGraphRepo(t,
		[]graphNode{
			{id: "sym:pkg/a.go:Hub", path: "pkg/a.go", god: 1, pr: 9.5, comm: 1},
		},
		nil, nil)
	th := mkThought("Tweak helper", "small behavior change", `["sym:pkg/a.go:Hub"]`)
	rev, _, _ := ClassifyThought(context.Background(), th, repo)
	assert.Equal(t, Type1, rev, "seed that IS a god node must be type-1")
}

func TestGroundedThreeCommunitiesCrossed(t *testing.T) {
	repo := mkGraphRepo(t,
		[]graphNode{
			{id: "sym:a/a.go:A", path: "a/a.go", pr: 1, comm: 1},
			{id: "sym:b/b.go:B", path: "b/b.go", pr: 1, comm: 2},
			{id: "sym:c/c.go:C", path: "c/c.go", pr: 1, comm: 3},
		},
		nil, nil)
	th := mkThought("Cross-cutting tweak", "touch three areas", `["a/a.go", "b/b.go", "c/c.go"]`)
	c := ClassifyDetailed(context.Background(), th, repo)
	assert.Equal(t, Type1, c.Reversibility)
	assert.Equal(t, 3, c.Signals["communities_crossed"])
}

func TestGroundedPublicRouteTouched(t *testing.T) {
	repo := mkGraphRepo(t,
		[]graphNode{
			{id: "sym:web/h.go:HandleUsers", path: "web/h.go", pr: 2, comm: 1},
		},
		nil,
		[]graphRoute{{pattern: "/users", method: "GET", handler: "sym:web/h.go:HandleUsers", framework: "http"}})
	th := mkThought("Adjust handler", "change response shape", `["web/h.go"]`)
	c := ClassifyDetailed(context.Background(), th, repo)
	assert.Equal(t, Type1, c.Reversibility)
	assert.True(t, signalBool(t, c.Signals, "touches_public_route"))
}

func TestGroundedMigrationFileTouched(t *testing.T) {
	repo := mkGraphRepo(t,
		[]graphNode{
			{id: "sym:db/m.go:Migrate", path: "db/migrate/001_init.sql", pr: 1, comm: 1},
		},
		nil, nil)
	th := mkThought("Backfill orders", "small data fix", `["db/migrate/001_init.sql"]`)
	c := ClassifyDetailed(context.Background(), th, repo)
	assert.Equal(t, Type1, c.Reversibility)
	assert.True(t, signalBool(t, c.Signals, "touches_migration"))
}

func TestGroundedType2QuietChange(t *testing.T) {
	repo := mkGraphRepo(t,
		[]graphNode{
			{id: "sym:ui/p.go:Render", path: "ui/p.go", pr: 1, comm: 4},
		},
		nil, nil)
	th := mkThought("Refactor settings button layout", "update CSS colors", `["ui/p.go"]`)
	rev, conf, reasons := ClassifyThought(context.Background(), th, repo)
	assert.Equal(t, Type2, rev)
	assert.GreaterOrEqual(t, conf, 70)
	assert.NotEmpty(t, reasons)
	c := ClassifyDetailed(context.Background(), th, repo)
	assert.True(t, signalBool(t, c.Signals, "grounded"))
	assert.False(t, signalBool(t, c.Signals, "touches_god_node"))
}

func TestLinkedWithoutGraphDBFallsBackToHeuristic(t *testing.T) {
	dir := t.TempDir() // no .fabrik/graph.db
	th := mkThought("Change user schema", "add column", `[]`)
	rev, _, reasons := ClassifyThought(context.Background(), th, dir)
	assert.Equal(t, Type1, rev)
	assert.NotEmpty(t, reasons)

	th2 := mkThought("Refactor button layout", "CSS tweak", `[]`)
	rev2, _, _ := ClassifyThought(context.Background(), th2, dir)
	assert.Equal(t, Type2, rev2)
}

func TestFileRefObjectShape(t *testing.T) {
	repo := mkGraphRepo(t,
		[]graphNode{
			{id: "sym:pkg/a.go:Hub", path: "pkg/a.go", god: 1, pr: 9.5, comm: 1},
		},
		nil, nil)
	th := mkThought("Tweak", "change", `[{"path": "pkg/a.go", "symbol_id": "sym:pkg/a.go:Hub"}]`)
	rev, _, _ := ClassifyThought(context.Background(), th, repo)
	assert.Equal(t, Type1, rev)
}
