package graph

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// openPerfDB opens a greenfield graph store inside a temp repo.
func openPerfDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	t.Cleanup(func() { closeGraphDB(db) })
	return db
}

// queryPlan returns the flattened EXPLAIN QUERY PLAN detail strings.
func queryPlan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	//nolint:gosec // G202: query is a test-local literal.
	rows, err := db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, args...)
	require.NoError(t, err)
	defer closeRows(rows)
	var parts []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &notused, &detail))
		parts = append(parts, detail)
	}
	require.NoError(t, rows.Err())
	return strings.Join(parts, " | ")
}

// TestHotPathIndexesExist pins the three indexes added for the hot read and
// purge paths. Existing v3 stores get them on Open via ensureV3Indexes.
func TestHotPathIndexesExist(t *testing.T) {
	db := openPerfDB(t)
	for _, name := range []string{
		"idx_edge_candidates_dst",
		"idx_process_members_node",
		"idx_nodes_name_lower",
	} {
		var n int
		require.NoError(t, db.sql.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, name).Scan(&n))
		assert.Equal(t, 1, n, "index %s must exist", name)
	}
}

// TestHotPathIndexesUsed pins that the planners actually pick the indexes:
// a regression to a table scan shows up here, not just in wall-clock time.
func TestHotPathIndexesUsed(t *testing.T) {
	db := openPerfDB(t)
	ctx := context.Background()

	// Seed enough rows that a scan would be obviously wrong.
	tx, err := db.sql.BeginTx(ctx, nil)
	require.NoError(t, err)
	nodeStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO nodes (id, kind, name, path) VALUES (?, 'func', ?, ?)`)
	require.NoError(t, err)
	for i := 0; i < 50; i++ {
		_, err = nodeStmt.ExecContext(ctx, "sym:f.go:F"+itoa(i), "F"+itoa(i), "f.go")
		require.NoError(t, err)
	}
	require.NoError(t, nodeStmt.Close())
	procStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO process_members (process_id, node_id, ord) VALUES (?, ?, ?)`)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `INSERT INTO processes (id, kind, entry) VALUES ('proc:test:x', 'test', 'sym:f.go:F0')`)
	require.NoError(t, err)
	for i := 0; i < 50; i++ {
		_, err = procStmt.ExecContext(ctx, "proc:test:x", "sym:f.go:F"+itoa(i), i)
		require.NoError(t, err)
	}
	require.NoError(t, procStmt.Close())
	require.NoError(t, tx.Commit())

	namePlan := queryPlan(t, db.sql,
		`SELECT id FROM nodes WHERE kind != 'file' AND lower(name) = lower(?)`, "F1")
	assert.Contains(t, namePlan, "idx_nodes_name_lower",
		"lower(name) probe must use idx_nodes_name_lower, plan: %s", namePlan)

	procPlan := queryPlan(t, db.sql,
		`SELECT m.node_id, p.id FROM process_members m JOIN processes p ON p.id = m.process_id
		 WHERE m.node_id IN (?, ?) ORDER BY m.node_id, p.id`, "sym:f.go:F1", "sym:f.go:F2")
	assert.Contains(t, procPlan, "idx_process_members_node",
		"batched process_members fetch must use idx_process_members_node, plan: %s", procPlan)

	purgePlan := queryPlan(t, db.sql, `
		DELETE FROM edge_candidates
		WHERE src IN (SELECT id FROM nodes WHERE path = ?)
		   OR dst IN (SELECT id FROM nodes WHERE path = ?)`, "f.go", "f.go")
	assert.Contains(t, purgePlan, "idx_edge_candidates_dst",
		"path purge must reach edge_candidates by dst index, plan: %s", purgePlan)
}

// TestFirstProcIDsBatches pins the smart process lookup: every kept node gets
// its lexicographically first owning process id from one batched query.
func TestFirstProcIDsBatches(t *testing.T) {
	db := openPerfDB(t)
	ctx := context.Background()
	_, err := db.sql.ExecContext(ctx, `
		INSERT INTO processes (id, kind, entry) VALUES
			('proc:b', 'test', 'sym:a.go:A'), ('proc:a', 'test', 'sym:a.go:A');
		INSERT INTO process_members (process_id, node_id, ord) VALUES
			('proc:b', 'sym:a.go:A', 0), ('proc:a', 'sym:a.go:A', 0), ('proc:a', 'sym:b.go:B', 0);
	`)
	require.NoError(t, err)

	got := db.firstProcIDs(ctx, []string{"sym:a.go:A", "sym:b.go:B", "sym:c.go:C"})
	assert.Equal(t, map[string]string{
		"sym:a.go:A": "proc:a",
		"sym:b.go:B": "proc:a",
	}, got)
}

// TestLouvainDenseDeterministic pins that the flattened O(deg) sweep keeps
// the two-clique partition stable across runs (map iteration order varies
// per run, the result must not).
func TestLouvainDenseDeterministic(t *testing.T) {
	ids := []string{"a1", "a2", "a3", "b1", "b2", "b3"}
	newGraph := func() communityGraph {
		cg := newCommunityGraph(ids)
		for _, e := range [][2]string{
			{"a1", "a2"}, {"a2", "a3"}, {"a1", "a3"},
			{"b1", "b2"}, {"b2", "b3"}, {"b1", "b3"},
			{"a1", "b1"},
		} {
			cg.addEdge(e[0], e[1], 1.0)
		}
		return cg
	}

	want := louvainPartition(newGraph())
	assert.NotEqual(t, want["a1"], want["b1"], "bridge must not merge the cliques")
	for _, a := range []string{"a1", "a2", "a3"} {
		assert.Equal(t, want["a1"], want[a], "clique A must stay together")
	}
	for _, b := range []string{"b1", "b2", "b3"} {
		assert.Equal(t, want["b1"], want[b], "clique B must stay together")
	}
	for run := 0; run < 20; run++ {
		got := louvainPartition(newGraph())
		assert.Equal(t, want, got, "run %d must reproduce the same partition", run)
	}
}

// BenchmarkLouvainPartition measures the dense sweep over 8 cliques of 250
// nodes (2k nodes, ~16k edges).
func BenchmarkLouvainPartition(b *testing.B) {
	ids := make([]string, 0, 2000)
	edges := make([][2]string, 0, 16000)
	for c := 0; c < 8; c++ {
		base := c * 250
		for i := 0; i < 250; i++ {
			id := "n" + itoa(base+i)
			ids = append(ids, id)
			for j := 0; j < 8; j++ {
				edges = append(edges, [2]string{id, "n" + itoa(base+((i+j*7+1)%250))})
			}
		}
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		cg := newCommunityGraph(ids)
		for _, e := range edges {
			cg.addEdge(e[0], e[1], 1.0)
		}
		_ = louvainPartition(cg)
	}
}
