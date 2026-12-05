package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// setupParityRepo copies the callgraph fixture into a temp repo, inits a
// git repo (for detect-changes), and builds the v3 graph index.
func setupParityRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "graph", "testdata", "callgraph")
	entries, err := os.ReadDir(src)
	require.NoError(t, err)
	require.NotEmpty(t, entries, "callgraph fixture must not be empty")
	var copy func(s, d string)
	copy = func(s, d string) {
		ents, rerr := os.ReadDir(s)
		require.NoError(t, rerr)
		require.NoError(t, os.MkdirAll(d, 0o755))
		for _, e := range ents {
			sp, dp := filepath.Join(s, e.Name()), filepath.Join(d, e.Name())
			if e.IsDir() {
				copy(sp, dp)
				continue
			}
			data, derr := os.ReadFile(sp)
			require.NoError(t, derr)
			require.NoError(t, os.WriteFile(dp, data, 0o644))
		}
	}
	copy(src, dir)
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	if cerr := exec.CommandContext(t.Context(), "git", "init", dir).Run(); cerr != nil {
		t.Skip("git unavailable for detect-changes parity")
	}
	db, err := graph.Open(context.Background(), dir)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return dir
}

// mcpJSON marshals an MCP handler output through the ONE shared encode
// path (spec 4.10) so handler bytes compare directly against CLI bytes.
func mcpJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := graph.MarshalJSON(v)
	require.NoError(t, err)
	return string(bytes.TrimSpace(b))
}

// cliJSON encodes a DB result exactly the way CLI --json printers do.
func cliJSON(t *testing.T, v any) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, graph.EncodeJSON(&buf, v))
	return string(bytes.TrimSpace(buf.Bytes()))
}

// compactCanon re-marshals JSON so key order / spacing differences in
// intermediate layers cannot hide real drift.
func compactCanon(t *testing.T, s string) string {
	t.Helper()
	var v any
	require.NoError(t, json.Unmarshal([]byte(s), &v))
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

// TestOldGraphToolsGone pins the 4.10 removal: old MCP tool names for
// query/explore/overview/context/path/explain are gone with no aliases.
func TestOldGraphToolsGone(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	names := EnabledToolNames()
	for _, old := range []string{
		"graph_query", "graph_explore", "graph_overview",
		"graph_context", "graph_path", "graph_explain",
	} {
		assert.NotContains(t, names, old, "old tool must be gone: "+old)
	}
	for _, want := range []string{
		"graph_smart", "graph_context360", "graph_impact", "graph_trace",
		"graph_detect_changes", "graph_rename", "graph_route_map",
		"graph_cypher", "graph_god_nodes", "graph_build", "graph_status",
	} {
		assert.Contains(t, names, want, "4.10 tool must be registered: "+want)
	}
}

// parityCase binds one tool: run the MCP handler, run the DB method the
// CLI command calls, and demand byte-identical JSON via EncodeJSON.
type parityCase struct {
	mcp  func(t *testing.T, dir string) any
	db   func(t *testing.T, dir string) any
	name string
}

func TestGraphCLIvsMCPParity(t *testing.T) {
	dir := setupParityRepo(t)
	ctx := context.Background()
	pp := &dir
	budget, nodes := 200, 40
	cases := []parityCase{
		{
			name: "smart",
			mcp: func(t *testing.T, dir string) any {
				_, out, err := handleGraphSmart(ctx, nil, graphSmartIn{
					Query: "Helper", Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.Smart(ctx, "Helper", graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "context360",
			mcp: func(t *testing.T, dir string) any {
				_, out, err := handleGraphContext360(ctx, nil, graphSymbolIn{
					Symbol: "Helper", Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.Context360(ctx, "Helper", graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "impact",
			mcp: func(t *testing.T, dir string) any {
				depth := 2
				_, out, err := handleGraphImpact(ctx, nil, graphImpactIn{
					Symbol: "Helper", Depth: &depth, Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.Impact(ctx, "Helper", 2, graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			// Trace from Helper to itself: src==dst short-circuits to a
			// length-1 found chain (deterministic on any fixture).
			name: "trace",
			mcp: func(t *testing.T, dir string) any {
				_, out, err := handleGraphTrace(ctx, nil, graphTraceIn{
					From: "Helper", To: "Helper", Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.Trace(ctx, "Helper", "Helper", "", graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "detect-changes",
			mcp: func(t *testing.T, dir string) any {
				ref := "HEAD"
				_, out, err := handleGraphDetectChanges(ctx, nil, graphDetectIn{
					Ref: &ref, Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.DetectChanges(ctx, "HEAD", graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "rename",
			mcp: func(t *testing.T, dir string) any {
				_, out, err := handleGraphRename(ctx, nil, graphRenameIn{
					Symbol: "Helper", Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.Rename(ctx, "Helper", false, graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "route-map",
			mcp: func(t *testing.T, dir string) any {
				_, out, err := handleGraphRouteMap(ctx, nil, graphRouteMapIn{
					Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.RouteMap(ctx, "", graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "cypher",
			mcp: func(t *testing.T, dir string) any {
				_, out, err := handleGraphCypher(ctx, nil, graphCypherIn{
					Query:  `MATCH (a {name:"Helper"}) RETURN a LIMIT 10`,
					Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				// CLI parity: absent --limit flag means 50.
				r, err := db.Cypher(ctx, `MATCH (a {name:"Helper"}) RETURN a LIMIT 10`, 50,
					graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "god-nodes",
			mcp: func(t *testing.T, dir string) any {
				top := 20
				_, out, err := handleGraphGodNodes(ctx, nil, graphGodsIn{
					Top: &top, Budget: &budget, Nodes: &nodes, ProjectPath: pp,
				})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.Gods(ctx, 20, graph.ReadOpts{Budget: budget, Nodes: nodes})
				require.NoError(t, err)
				return r
			},
		},
		{
			name: "status",
			mcp: func(t *testing.T, dir string) any {
				_, out, err := handleGraphStatus(ctx, nil, projectPathIn{ProjectPath: pp})
				require.NoError(t, err)
				return out
			},
			db: func(t *testing.T, dir string) any {
				db, err := graph.Open(ctx, dir)
				require.NoError(t, err)
				defer closeQuiet(db)
				r, err := db.Status(ctx)
				require.NoError(t, err)
				return r
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mcpOut, dbOut := c.mcp(t, dir), c.db(t, dir)
			assert.Equal(t, compactCanon(t, cliJSON(t, dbOut)), compactCanon(t, mcpJSON(t, mcpOut)),
				"CLI --json must equal MCP tool output for "+c.name)
			if c.name == "status" {
				// Status takes no budget flags and carries no budget
				// envelope (spec 3.6 + appendix A: read tools only).
				return
			}
			// Budget envelope present and normalized on every read tool.
			var env struct {
				Budget graph.TrimBudget `json:"budget"`
			}
			require.NoError(t, json.Unmarshal([]byte(mcpJSON(t, mcpOut)), &env))
			assert.Equal(t, budget, env.Budget.Asked, c.name+" budget.asked normalized")
		})
	}
}

// TestBudgetDefaultsParity pins the omitted-budget case: MCP with no
// budget/nodes must report the same asked values as CLI defaults
// (4000/4000 behavior), never raw 0.
func TestBudgetDefaultsParity(t *testing.T) {
	dir := setupParityRepo(t)
	ctx := context.Background()
	pp := &dir
	_, smart, err := handleGraphSmart(ctx, nil, graphSmartIn{Query: "Helper", ProjectPath: pp})
	require.NoError(t, err)
	assert.Equal(t, 4000, smart.Budget.Asked)
	_, trace, err := handleGraphTrace(ctx, nil, graphTraceIn{From: "Helper", To: "Helper", ProjectPath: pp})
	require.NoError(t, err)
	assert.Equal(t, 4000, trace.Budget.Asked)
	_, gods, err := handleGraphGodNodes(ctx, nil, graphGodsIn{ProjectPath: pp})
	require.NoError(t, err)
	assert.Equal(t, 4000, gods.Budget.Asked)
}

// TestSnipGating pins appendix A: snippets appear only with snip, and
// the snipped answer is otherwise identical.
func TestSnipGating(t *testing.T) {
	dir := setupParityRepo(t)
	ctx := context.Background()
	pp := &dir
	snip := true
	_, with, err := handleGraphSmart(ctx, nil, graphSmartIn{Query: "Helper", Snip: &snip, ProjectPath: pp})
	require.NoError(t, err)
	_, without, err := handleGraphSmart(ctx, nil, graphSmartIn{Query: "Helper", ProjectPath: pp})
	require.NoError(t, err)
	assert.NotNil(t, with.Extra.Snippets, "snip=1 carries snippets")
	assert.Nil(t, without.Extra.Snippets, "snippets omitted without snip")
}

// TestReadToolsLogQueries pins spec 1.4: smart/context360/cypher each
// append a query_log row.
func TestReadToolsLogQueries(t *testing.T) {
	dir := setupParityRepo(t)
	ctx := context.Background()
	pp := &dir
	count := func() int {
		db, err := graph.Open(ctx, dir)
		require.NoError(t, err)
		defer closeQuiet(db)
		return db.QueryLogCount(ctx)
	}
	before := count()
	_, _, err := handleGraphSmart(ctx, nil, graphSmartIn{Query: "Helper", ProjectPath: pp})
	require.NoError(t, err)
	_, _, err = handleGraphContext360(ctx, nil, graphSymbolIn{Symbol: "Helper", ProjectPath: pp})
	require.NoError(t, err)
	_, _, err = handleGraphCypher(ctx, nil, graphCypherIn{
		Query: `MATCH (a {name:"Helper"}) RETURN a LIMIT 5`, ProjectPath: pp,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, count()-before, 3, "each read tool logs a query_log row")
}
