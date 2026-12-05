package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// setupGraphJSONRepo builds a v3 index on the callgraph fixture and
// points the CLI at it via -C.
func setupGraphJSONRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "..", "internal", "graph", "testdata", "callgraph")
	ents, err := os.ReadDir(src)
	require.NoError(t, err)
	require.NotEmpty(t, ents)
	var copy func(s, d string)
	copy = func(s, d string) {
		innerEnts, innerErr := os.ReadDir(s)
		require.NoError(t, innerErr)
		require.NoError(t, os.MkdirAll(d, 0o755))
		for _, e := range innerEnts {
			sp, dp := filepath.Join(s, e.Name()), filepath.Join(d, e.Name())
			if e.IsDir() {
				copy(sp, dp)
				continue
			}
			data, readErr := os.ReadFile(sp)
			require.NoError(t, readErr)
			require.NoError(t, os.WriteFile(dp, data, 0o644))
		}
	}
	copy(src, dir)
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := graph.Open(context.Background(), dir)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return dir
}

func runGraph(t *testing.T, repo string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", repo, "graph"}, args...)
	out, err := run(t, full...)
	require.NoError(t, err)
	return out
}

// TestGraphJSONGolden pins spec 4.10 at the CLI layer: every --json
// command emits exactly EncodeJSON of the DB result the command ran,
// so the CLI bytes the parity test compares are authoritative.
func TestGraphJSONGolden(t *testing.T) {
	repo := setupGraphJSONRepo(t)
	ctx := context.Background()
	db, err := graph.Open(ctx, repo)
	require.NoError(t, err)
	defer closeQuiet(db)

	enc := func(v any) string {
		var buf bytes.Buffer
		require.NoError(t, graph.EncodeJSON(&buf, v))
		return strings.TrimSpace(buf.String())
	}

	smart, err := db.Smart(ctx, "Helper", graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(smart), strings.TrimSpace(runGraph(t, repo,
		"smart", "Helper", "--budget", "200", "--json")))

	c360, err := db.Context360(ctx, "Helper", graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(c360), strings.TrimSpace(runGraph(t, repo,
		"context360", "Helper", "--budget", "200", "--json")))

	impact, err := db.Impact(ctx, "Helper", 2, graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(impact), strings.TrimSpace(runGraph(t, repo,
		"impact", "Helper", "--depth", "2", "--budget", "200", "--json")))

	trace, err := db.Trace(ctx, "Helper", "Helper", "", graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(trace), strings.TrimSpace(runGraph(t, repo,
		"trace", "Helper", "Helper", "--budget", "200", "--json")))

	rename, err := db.Rename(ctx, "Helper", false, graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(rename), strings.TrimSpace(runGraph(t, repo,
		"rename", "Helper", "--budget", "200", "--json")))

	routes, err := db.RouteMap(ctx, "", graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(routes), strings.TrimSpace(runGraph(t, repo,
		"route-map", "--budget", "200", "--json")))

	cypher, err := db.Cypher(ctx, `MATCH (a {name:"Helper"}) RETURN a LIMIT 10`, 50,
		graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(cypher), strings.TrimSpace(runGraph(t, repo,
		"cypher", `MATCH (a {name:"Helper"}) RETURN a LIMIT 10`, "--budget", "200", "--json")))

	gods, err := db.Gods(ctx, 20, graph.ReadOpts{Budget: 200, Nodes: 40})
	require.NoError(t, err)
	assert.Equal(t, enc(gods), strings.TrimSpace(runGraph(t, repo,
		"god-nodes", "--budget", "200", "--json")))

	status, err := db.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, enc(status), strings.TrimSpace(runGraph(t, repo, "status", "--json")))
}

// TestGraphHumanOneLinePerNode pins the human-text rule: no line wider
// than 100 cols (spec 4 output rules).
func TestGraphHumanOneLinePerNode(t *testing.T) {
	repo := setupGraphJSONRepo(t)
	for _, args := range [][]string{
		{"smart", "Helper"},
		{"context360", "Helper"},
		{"impact", "Helper"},
		{"trace", "Helper", "Helper"},
		{"rename", "Helper"},
		{"route-map"},
		{"cypher", `MATCH (a {name:"Helper"}) RETURN a LIMIT 10`},
		{"god-nodes"},
		{"status"},
	} {
		out := runGraph(t, repo, args...)
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			assert.LessOrEqual(t, len(line), 100, "human line width: %q", line)
		}
	}
}
