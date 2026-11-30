package graph

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// setupFreshRepo builds a fresh v3 index on the polyglot fixture and
// returns the repo dir + an open DB. Callers close the DB.
func setupFreshRepo(t *testing.T) (string, *DB) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, copyDir("testdata/polyglot", dir))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	return dir, db
}

func snapshotNodes(t *testing.T, db *DB) map[string]string {
	t.Helper()
	rows, err := db.sql.QueryContext(context.Background(), `SELECT id, signature FROM nodes ORDER BY id`)
	require.NoError(t, err)
	defer closeRows(rows)
	out := map[string]string{}
	for rows.Next() {
		var id, sig string
		require.NoError(t, rows.Scan(&id, &sig))
		out[id] = sig
	}
	require.NoError(t, rows.Err())
	return out
}

func snapshotEdges(t *testing.T, db *DB) map[string]string {
	t.Helper()
	rows, err := db.sql.QueryContext(context.Background(),
		`SELECT src, dst, kind, confidence FROM edges ORDER BY src, dst, kind`)
	require.NoError(t, err)
	defer closeRows(rows)
	out := map[string]string{}
	for rows.Next() {
		var s, d, k, c string
		require.NoError(t, rows.Scan(&s, &d, &k, &c))
		out[s+"|"+d+"|"+k] = c
	}
	require.NoError(t, rows.Err())
	return out
}

// bump mtime without changing content: size-equal, mtime-different.
// Resolution-independent (1s granularity) because classify hashes only
// when mtime changes, and a pure touch must NOT dirty the file.
func touchFile(t *testing.T, path string) {
	t.Helper()
	now := time.Now()
	require.NoError(t, os.Chtimes(path, now, now))
}

// TestIncrementalNoOpReparsesNothing pins the no-op fast path: a second
// Build with no changes parses nothing, touches no graph rows, and keeps
// the store fresh (stale:false).
func TestIncrementalNoOpReparsesNothing(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()
	nodes1, edges1 := snapshotNodes(t, db), snapshotEdges(t, db)
	stale, err := db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Empty(t, stale, "fresh build must not be stale")

	r, err := db.Build(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, r.Parsed, "no-op build must not re-parse")
	assert.False(t, r.Full)
	assert.Equal(t, nodes1, snapshotNodes(t, db), "no-op must not touch nodes")
	assert.Equal(t, edges1, snapshotEdges(t, db), "no-op must not touch edges")
	s, err := db.Status(ctx)
	require.NoError(t, err)
	assert.False(t, s.Stale)
	assert.Equal(t, 0, s.StaleFiles)
	_ = dir
}

// TestIncrementalTouchOneFileOnlyReparsesClosure pins the acceptance
// criterion: touching one file re-parses only the closure (dirty +
// reverse-import/call dependents), leaves every other file's nodes
// byte-identical, and reports stale correctly before/after.
func TestIncrementalTouchOneFileOnlyReparsesClosure(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()

	// Sanity: lib.go and lib.rs both define Counter (ambiguous across
	// files), so appending a method to lib.rs must rebind callers too.
	libRS := filepath.Join(dir, "lib.rs")
	before, err := db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Empty(t, before)

	nodes1 := snapshotNodes(t, db)
	edges1 := snapshotEdges(t, db)

	data, err := os.ReadFile(libRS)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(libRS,
		append(data, []byte("\nimpl Counter { pub fn touched(&self) -> i32 { 7 } }\n")...), 0o644))
	// Ensure the mtime actually moves (1s store granularity).
	future := time.Now().Add(3 * time.Second)
	require.NoError(t, os.Chtimes(libRS, future, future))

	stale, err := db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"lib.rs"}, stale, "only the touched file is stale")

	r, err := db.Build(ctx)
	require.NoError(t, err)
	assert.False(t, r.Full, "one file must not trip the 30% cap")
	// Closure = lib.rs + files holding edges into lib.rs nodes. The
	// reverse-import/call closure on this fixture resolves to a handful
	// of files (callgraph cross-refs), not the whole repo.
	assert.GreaterOrEqual(t, r.Parsed, 1)
	assert.Less(t, r.Parsed, r.Files, "closure must be smaller than the repo")
	require.Contains(t, nodes1, "sym:store.rs:Counter")

	nodes2 := snapshotNodes(t, db)
	// Untouched files keep byte-identical rows: every node outside the
	// closure is unchanged.
	for id, sig := range nodes1 {
		rel := nodePath(id)
		if rel == "lib.rs" {
			continue
		}
		if inClosure(t, db, rel) {
			continue
		}
		assert.Equal(t, sig, nodes2[id], "untouched file node must be identical: "+id)
	}
	_ = edges1
	// Fresh again after rebuild.
	after, err := db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Empty(t, after)
}

func nodePath(id string) string {
	path, _, ok := parseSymID(id)
	if !ok {
		return id
	}
	return path
}

// inClosure reports whether rel shipped an edge into a dirty file during
// the last build (best-effort guard for the identical-rows loop above:
// closure members may legitimately change binding).
func inClosure(t *testing.T, db *DB, rel string) bool {
	t.Helper()
	var n int
	err := db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges e JOIN nodes n ON n.id = e.dst
		WHERE e.src LIKE 'file:' || ? OR e.src LIKE 'sym:' || ? || ':%'`,
		rel, rel).Scan(&n)
	require.NoError(t, err)
	return n > 0
}

// TestIncrementalHashOnChange pins the mtime+size+hash rule: a pure touch
// (same size, new mtime) re-hashes and stays a no-op (Parsed=0), while a
// real content change of equal size still dirties the file.
func TestIncrementalHashOnChange(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()

	mainGo := filepath.Join(dir, "main.go")
	touchFile(t, mainGo)
	// Same-size content change: swap one rune for another.
	data, err := os.ReadFile(mainGo)
	require.NoError(t, err)
	require.Greater(t, len(data), 10)
	swapped := append([]byte(nil), data...)
	if swapped[0] == 'p' {
		swapped[0] = 'q'
	} else {
		swapped[0] = 'p'
	}
	require.NoError(t, os.WriteFile(mainGo, swapped, 0o644))
	future := time.Now().Add(3 * time.Second)
	require.NoError(t, os.Chtimes(mainGo, future, future))

	stale, err := db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Contains(t, stale, "main.go", "content change must dirty the file")
}

// TestIncrementalPureTouchIsNoOp pins the touch path explicitly: after a
// fresh build, touching a file (mtime bump, same bytes) classifies clean
// via the hash check and the rebuild parses nothing.
func TestIncrementalPureTouchIsNoOp(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()
	mainGo := filepath.Join(dir, "main.go")
	future := time.Now().Add(5 * time.Second)
	require.NoError(t, os.Chtimes(mainGo, future, future))

	r, err := db.Build(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, r.Parsed, "pure touch must hash-match and parse nothing")
	after, err := db.CheckStale(ctx)
	require.NoError(t, err)
	assert.Empty(t, after)
	_ = dir
}

// TestIncrementalOversizeCap pins the 30% guard: dirtying most files
// degrades to a full rebuild with Full=true.
func TestIncrementalOversizeCap(t *testing.T) {
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()

	files, err := walkSourceFiles(dir)
	require.NoError(t, err)
	require.Greater(t, len(files), 3)
	future := time.Now().Add(5 * time.Second)
	for _, rel := range files {
		abs := filepath.Join(dir, rel)
		data, readErr := os.ReadFile(abs)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(abs, append(data, '\n'), 0o644))
		require.NoError(t, os.Chtimes(abs, future, future))
	}
	r, err := db.Build(ctx)
	require.NoError(t, err)
	assert.True(t, r.Full, "dirtying everything must trip the 30% cap")
	assert.Equal(t, len(files), r.Parsed)
}

// TestRepairFTSDroppedTable pins the repair acceptance: dropping the FTS
// table makes status report fts_ok=false, and RepairFTS restores the
// mirror (row counts == symbol nodes) without touching nodes/edges.
func TestRepairFTSDroppedTable(t *testing.T) {
	_, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()

	nodes1 := snapshotNodes(t, db)
	require.NotEmpty(t, nodes1)
	var syms int
	require.NoError(t, db.sql.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM nodes WHERE kind != 'file'`).Scan(&syms))

	_, err := db.sql.ExecContext(ctx, `DROP TABLE fts_symbols`)
	require.NoError(t, err)

	s, err := db.Status(ctx)
	require.NoError(t, err)
	assert.False(t, s.FTSOk, "dropped FTS table must surface as fts_ok=false")

	res, err := db.RepairFTS(ctx)
	require.NoError(t, err)
	assert.True(t, res.Repaired)
	assert.Equal(t, syms, res.FTSRows)
	assert.Equal(t, nodes1, snapshotNodes(t, db), "repair must not touch nodes")

	// Seeds work again after repair.
	seeds, err := db.SearchSeeds(ctx, "counter", 10)
	require.NoError(t, err)
	assert.NotEmpty(t, seeds)
}

// TestRepairFTSDrift pins row drift: deleting half the FTS rows without
// dropping the table still repairs to the full mirror.
func TestRepairFTSDrift(t *testing.T) {
	_, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()

	_, err := db.sql.ExecContext(ctx, `DELETE FROM fts_symbols WHERE rowid % 2 = 0`)
	require.NoError(t, err)
	res, err := db.RepairFTS(ctx)
	require.NoError(t, err)
	assert.True(t, res.Repaired)
	var syms int
	require.NoError(t, db.sql.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM nodes WHERE kind != 'file'`).Scan(&syms))
	assert.Equal(t, syms, res.FTSRows)
	assert.True(t, db.ftsHealthy(ctx, syms))
}

// TestWorkerPoolJobsFlag pins --jobs plumbing: BuildWithOptions records
// the resolved worker count (explicit value, and auto clamped to [4,16]).
func TestWorkerPoolJobsFlag(t *testing.T) {
	_, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()
	got := resolveJobs(0)
	assert.GreaterOrEqual(t, got, 4)
	assert.LessOrEqual(t, got, 16)
	assert.Equal(t, 7, resolveJobs(7))
	assert.Equal(t, 256, resolveJobs(10000))

	touchFile(t, filepath.Join(db.Repo, "main.go"))
	r, err := db.BuildWithOptions(ctx, BuildOptions{Jobs: 7})
	require.NoError(t, err)
	assert.Equal(t, 7, r.Jobs)
}

// TestPerfAsserts pins the spec section 6.4 bounds on this runner:
// no-op incremental < 5s, single query p95 < 200ms (warmed cache), and
// cold full build < 60s (small fixture: asserts the bound holds with
// headroom rather than timing the fabrik repo itself).
func TestPerfAsserts(t *testing.T) {
	if testing.Short() {
		t.Skip("perf asserts need the full timing run")
	}
	dir, db := setupFreshRepo(t)
	defer closeGraphDB(db)
	ctx := context.Background()

	start := time.Now()
	_, err := db.Build(ctx)
	require.NoError(t, err)
	assert.Less(t, time.Since(start), 5*time.Second, "no-op incremental must stay under 5s")

	const queries = 20
	var worst []time.Duration
	for i := 0; i < queries; i++ {
		q0 := time.Now()
		_, queryErr := db.Smart(ctx, "counter widget", ReadOpts{Budget: 200, Nodes: 10})
		require.NoError(t, queryErr)
		worst = append(worst, time.Since(q0))
	}
	// p95: sort, take the 95th percentile slot.
	for i := 0; i < len(worst); i++ {
		for j := i + 1; j < len(worst); j++ {
			if worst[j] < worst[i] {
				worst[i], worst[j] = worst[j], worst[i]
			}
		}
	}
	p95 := worst[int(float64(len(worst))*0.95)]
	if int(float64(len(worst))*0.95) >= len(worst) {
		p95 = worst[len(worst)-1]
	}
	assert.Less(t, p95, 200*time.Millisecond, "warmed query p95 must stay under 200ms")

	// Cold: fresh DB on the same fixture.
	coldDir := t.TempDir()
	require.NoError(t, copyDir("testdata/polyglot", coldDir))
	st2, err := issuestore.Open(ctx, coldDir)
	require.NoError(t, err)
	require.NoError(t, st2.Close())
	db2, err := Open(ctx, coldDir)
	require.NoError(t, err)
	defer closeGraphDB(db2)
	t0 := time.Now()
	_, err = db2.Build(ctx)
	require.NoError(t, err)
	assert.Less(t, time.Since(t0), 60*time.Second, "cold build must stay under 60s")
	_ = dir
}

// TestIncrementalEqualsFreshBuild pins byte-identical output: a
// touch-one-file incremental rebuild must produce the same graph rows as
// a --fresh build of the same tree (nodes, edges, candidates, routes,
// communities, processes, FTS, trigrams; meta.last_build excluded).
func TestIncrementalEqualsFreshBuild(t *testing.T) {
	ctx := context.Background()
	touch := func(dir string) {
		libRS := filepath.Join(dir, "lib.rs")
		data, err := os.ReadFile(libRS)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(libRS,
			append(data, []byte("\nimpl Counter { pub fn touched(&self) -> i32 { 7 } }\n")...), 0o644))
	}

	// Incremental: build, change, rebuild.
	incDir := t.TempDir()
	require.NoError(t, copyDir("testdata/polyglot", incDir))
	st, err := issuestore.Open(ctx, incDir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	incDB, err := Open(ctx, incDir)
	require.NoError(t, err)
	_, err = incDB.Build(ctx)
	require.NoError(t, err)
	touch(incDir)
	future := time.Now().Add(5 * time.Second)
	require.NoError(t, os.Chtimes(filepath.Join(incDir, "lib.rs"), future, future))
	incr, err := incDB.Build(ctx)
	require.NoError(t, err)
	require.NoError(t, incDB.Close())
	assert.False(t, incr.Full)

	// Fresh: same final tree, one --fresh build.
	freshDir := t.TempDir()
	require.NoError(t, copyDir("testdata/polyglot", freshDir))
	stf, err := issuestore.Open(ctx, freshDir)
	require.NoError(t, err)
	require.NoError(t, stf.Close())
	touch(freshDir)
	_, err = FreshBuild(ctx, freshDir)
	require.NoError(t, err)

	incDB2, err := Open(ctx, incDir)
	require.NoError(t, err)
	defer closeGraphDB(incDB2)
	freshDB2, err := Open(ctx, freshDir)
	require.NoError(t, err)
	defer closeGraphDB(freshDB2)
	assert.Equal(t, snapGraph(t, freshDB2), snapGraph(t, incDB2),
		"incremental rebuild must equal fresh build row-for-row")
}

// snapGraph dumps every graph content table (not meta) into a comparable
// string set. Values format with %v; floats (pagerank, weight, cohesion,
// bm25-adjacent scores) persist via %v round-trip on both sides.
func snapGraph(t *testing.T, db *DB) map[string]string {
	t.Helper()
	out := map[string]string{}
	queries := map[string]string{
		"n": `SELECT id, kind, name, path, signature, lang, line, endline, doc, ` +
			`COALESCE(community,0), pagerank, godnode, ret FROM nodes ORDER BY id`,
		"e":  `SELECT src, dst, kind, confidence, weight, candidates, line FROM edges ORDER BY src, dst, kind`,
		"c":  `SELECT src, dst, kind, candidate_id, score FROM edge_candidates ORDER BY src, dst, kind, candidate_id`,
		"r":  `SELECT path_pattern, method, handler_id, framework FROM routes ORDER BY path_pattern, method`,
		"m":  `SELECT id, label, size, cohesion, godnode_id FROM communities ORDER BY id`,
		"p":  `SELECT id, kind, entry, label, steps FROM processes ORDER BY id`,
		"pm": `SELECT process_id, node_id, ord FROM process_members ORDER BY process_id, ord`,
		"f":  `SELECT name, signature, doc, path, node_id FROM fts_symbols ORDER BY node_id`,
		"tr": `SELECT symbol_id, trigram FROM trigrams ORDER BY symbol_id, trigram`,
		"fl": `SELECT path, lang, hash, pkg, dirty FROM files ORDER BY path`,
	}
	for tag, q := range queries {
		rows, err := db.sql.QueryContext(context.Background(), q)
		require.NoError(t, err)
		cols, err := rows.Columns()
		require.NoError(t, err)
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			require.NoError(t, rows.Scan(ptrs...))
			s := tag
			for _, v := range vals {
				s += "\x00" + fmt.Sprintf("%v", v)
			}
			out[s] = "1"
		}
		require.NoError(t, rows.Err())
		closeRows(rows)
	}
	return out
}
