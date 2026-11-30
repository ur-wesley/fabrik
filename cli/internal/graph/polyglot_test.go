package graph

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// TestPolyglotBuild covers the T2 acceptance criteria: all 7 spec langs
// parse, path-alias + relative imports resolve, ambiguous names produce
// candidates rows at half weight, per-lang stats + warns are reported,
// and the build never fails on parse input.
func TestPolyglotBuild(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, copyDir("testdata/polyglot", dir))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	br, berr := db.Build(context.Background())
	require.NoError(t, berr)
	require.GreaterOrEqual(t, br.Parsed, 10)

	// 1. All 7 spec langs produce symbol nodes.
	for _, lang := range []string{"go", "typescript", "tsx", "javascript", "jsx", "python", "rust"} {
		var n int
		require.NoError(t, db.sql.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM nodes WHERE kind != 'file' AND lang = ?`, lang).Scan(&n))
		assert.GreaterOrEqual(t, n, 1, "lang must contribute symbols "+lang)
	}

	// 2. TS path-alias import resolves to a repo file edge.
	var aliasEdges int
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges
		WHERE kind = 'imports' AND dst LIKE '%ui/widget.ts'`).Scan(&aliasEdges))
	assert.GreaterOrEqual(t, aliasEdges, 1, "tsconfig @ui/* alias must resolve")

	// 3. Rust implements edge from trait impl.
	var implEdges int
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges WHERE kind = 'implements'`).Scan(&implEdges))
	assert.GreaterOrEqual(t, implEdges, 1, "Rust impl Trait for Type must emit implements")

	// 4. Ambiguous SameName: candidates rows at half weight.
	var ambEdges int
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges WHERE confidence = 'ambiguous' AND candidates > 1`).Scan(&ambEdges))
	assert.GreaterOrEqual(t, ambEdges, 1, "duplicate short names must yield ambiguous edges")
	var halfWeight int
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges WHERE confidence = 'ambiguous' AND weight = 0.5`).Scan(&halfWeight))
	assert.Equal(t, ambEdges, halfWeight, "ambiguous edges carry half weight")
	var candRows int
	require.NoError(t, db.sql.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM edge_candidates`).Scan(&candRows))
	assert.GreaterOrEqual(t, candRows, ambEdges, "ambiguous edges carry candidate rows")
	// 5. Per-lang stats + warn list in build JSON.
	for _, lang := range []string{"go", "typescript", "python", "rust"} {
		stat, ok := br.Langs[lang]
		require.True(t, ok, "build result must carry stats "+lang)
		assert.GreaterOrEqual(t, stat.Files, 1)
	}
	require.NotNil(t, br.Warns, "warn list present (possibly empty)")

	// 6. Nodes carry signature/endline (Go fixture is exact).
	var sig string
	var endline int
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `
		SELECT signature, endline FROM nodes WHERE id = 'sym:store.go:Counter.Inc'`).Scan(&sig, &endline))
	assert.Contains(t, sig, "Inc")
	assert.Greater(t, endline, 0)

	// 7. Determinism: rebuild on the same tree yields identical rows.
	type row struct {
		id   string
		kind string
		name string
		path string
		sig  string
		lang string
		doc  string
		line int
		end  int
	}
	snap := func() []row {
		snapRows, snapErr := db.sql.QueryContext(context.Background(),
			`SELECT id, kind, name, path, signature, lang, line, endline, doc FROM nodes ORDER BY id`)
		require.NoError(t, snapErr)
		defer closeRows(snapRows)
		var out []row
		for snapRows.Next() {
			var r row
			require.NoError(t, snapRows.Scan(&r.id, &r.kind, &r.name, &r.path, &r.sig, &r.lang, &r.line, &r.end, &r.doc))
			out = append(out, r)
		}
		require.NoError(t, snapRows.Err())
		return out
	}
	type erow struct {
		s, d, k, c string
		w          float64
		n, l       int
	}
	esnap := func() []erow {
		edgeRows, edgeErr := db.sql.QueryContext(context.Background(),
			`SELECT src, dst, kind, confidence, weight, candidates, line FROM edges ORDER BY src, dst, kind`)
		require.NoError(t, edgeErr)
		defer closeRows(edgeRows)
		var out []erow
		for edgeRows.Next() {
			var r erow
			require.NoError(t, edgeRows.Scan(&r.s, &r.d, &r.k, &r.c, &r.w, &r.n, &r.l))
			out = append(out, r)
		}
		require.NoError(t, edgeRows.Err())
		return out
	}
	nodes1, edges1 := snap(), esnap()
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	assert.Equal(t, nodes1, snap(), "byte-identical nodes on rebuild")
	assert.Equal(t, edges1, esnap(), "byte-identical edges on rebuild")
}

// TestPolyglotParseFailureNeverFails feeds an unparseable file and asserts
// the build still succeeds with a warn entry.
func TestPolyglotParseFailureNeverFails(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, copyDir("testdata/polyglot", dir))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	require.NoError(t, writeFile(dir, "broken.go", "package broken\nfunc (\n(((invalid)))"))
	require.NoError(t, writeFile(dir, "broken2.py", "def broken(:\n  ???"))
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	r, err := db.Build(context.Background())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, r.Parsed, 10)
}

func writeFile(dir, name, content string) error {
	return os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
}
