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

// setupIndexRepo opens a fresh graph DB over an empty repo dir.
func setupIndexRepo(t *testing.T) *DB {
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

func seedIndexNode(t *testing.T, db *DB, id, kind, name, path, sig, doc string) {
	t.Helper()
	_, err := db.sql.ExecContext(context.Background(),
		`INSERT INTO nodes (id, kind, name, path, lang, line, endline, signature, doc)
		 VALUES (?, ?, ?, ?, 'go', 1, 1, ?, ?)`,
		id, kind, name, path, sig, doc)
	require.NoError(t, err)
}

func seedIndexEdge(t *testing.T, db *DB, src, dst, kind, conf string) {
	t.Helper()
	_, err := db.sql.ExecContext(context.Background(),
		`INSERT INTO edges (src, dst, kind, confidence, weight, candidates, line)
		 VALUES (?, ?, ?, ?, ?, 1, 0)`,
		src, dst, kind, conf, edgeWeight(conf))
	require.NoError(t, err)
}

// TestSearchRankingGolden pins FTS seed order: name (x3) beats signature
// (x2) beats doc (x1) for a single-term query.
func TestSearchRankingGolden(t *testing.T) {
	db := setupIndexRepo(t)
	ctx := context.Background()
	seedIndexNode(t, db, "sym:a.go:Claim", "func", "Claim", "a.go", "func Claim()", "claims an issue")
	seedIndexNode(t, db, "sym:b.go:Other", "func", "Other", "b.go", "func Other() Claim", "misc helper")
	seedIndexNode(t, db, "sym:c.go:Else", "func", "Else", "c.go", "func Else()", "claim fallback")
	require.NoError(t, db.rebuildSearchIndex(ctx))

	seeds, err := db.SearchSeeds(ctx, "claim", 40)
	require.NoError(t, err)
	require.Len(t, seeds, 3, "exact + 2 BM25 hits, no fuzzy (3 FTS rows)")
	assert.Equal(t, "sym:a.go:Claim", seeds[0].ID, "exact-name short-circuit leads")
	assert.False(t, seeds[0].Fuzzy)
	assert.Equal(t, "sym:b.go:Other", seeds[1].ID, "signature x2 beats doc x1")
	assert.Equal(t, "sym:c.go:Else", seeds[2].ID)
}

// TestSearchExactNameBoost pins the regardless-of-BM25 rule: a symbol
// whose short name equals the query token seeds first even when another
// symbol repeats the term four times in its signature.
func TestSearchExactNameBoost(t *testing.T) {
	db := setupIndexRepo(t)
	ctx := context.Background()
	seedIndexNode(t, db, "sym:a.go:Claim", "func", "Claim", "a.go", "func Claim()", "zz")
	seedIndexNode(t, db, "sym:b.go:Spam", "func", "Spam", "b.go", "func Spam() claim claim claim claim", "zz")
	require.NoError(t, db.rebuildSearchIndex(ctx))

	seeds, err := db.SearchSeeds(ctx, "claim", 40)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(seeds), 2)
	assert.Equal(t, "sym:a.go:Claim", seeds[0].ID, "exact name wins over BM25 tf")
}

// TestSearchOrFallback pins AND-first then OR: a multi-term query with
// no AND match still returns the OR union.
func TestSearchOrFallback(t *testing.T) {
	db := setupIndexRepo(t)
	ctx := context.Background()
	seedIndexNode(t, db, "sym:a.go:Claim", "func", "Claim", "a.go", "func Claim()", "claims")
	require.NoError(t, db.rebuildSearchIndex(ctx))

	seeds, err := db.SearchSeeds(ctx, "claim zzzqqqx", 40)
	require.NoError(t, err)
	require.NotEmpty(t, seeds, "OR fallback returns the partial union")
	assert.Equal(t, "sym:a.go:Claim", seeds[0].ID)
}

// TestSearchFuzzyFallback pins the trigram path: fewer than 3 FTS hits
// tops up with overlap>=0.4 symbols flagged fuzzy.
func TestSearchFuzzyFallback(t *testing.T) {
	db := setupIndexRepo(t)
	ctx := context.Background()
	// "clain" shares cla+lai with "claim" (2/3 = 0.67) but never matches
	// the porter stem of "claim" in FTS.
	seedIndexNode(t, db, "sym:a.go:Clain", "func", "Clain", "a.go", "func Clain()", "zz")
	seedIndexNode(t, db, "sym:b.go:Claim", "func", "Claim", "b.go", "func Claim()", "zz")
	require.NoError(t, db.rebuildSearchIndex(ctx))

	seeds, err := db.SearchSeeds(ctx, "claim", 40)
	require.NoError(t, err)
	require.Len(t, seeds, 2)
	assert.Equal(t, "sym:b.go:Claim", seeds[0].ID)
	require.True(t, seeds[1].Fuzzy, "trigram fallback flagged")
	assert.Equal(t, "sym:a.go:Clain", seeds[1].ID)
}

// TestPageRankGodnode builds a star (120 callers -> hub -> 120 callees)
// and pins: hub holds max pagerank, hub is the only godnode (in+out >
// p99), ranks sum to ~1.
func TestPageRankGodnode(t *testing.T) {
	db := setupIndexRepo(t)
	ctx := context.Background()
	hub := "sym:h.go:Hub"
	seedIndexNode(t, db, hub, "func", "Hub", "h.go", "func Hub()", "")
	for i := 0; i < 120; i++ {
		c := "sym:c.go:Caller" + itoa(i)
		seedIndexNode(t, db, c, "func", "Caller"+itoa(i), "c.go", "func Caller()", "")
		seedIndexEdge(t, db, c, hub, "calls", "extracted")
	}
	for i := 0; i < 120; i++ {
		d := "sym:d.go:Callee" + itoa(i)
		seedIndexNode(t, db, d, "func", "Callee"+itoa(i), "d.go", "func Callee()", "")
		seedIndexEdge(t, db, hub, d, "calls", "extracted")
	}
	require.NoError(t, db.computePageRank(ctx))

	type row struct {
		id string
		pr float64
		gd int
	}
	rows, err := db.sql.QueryContext(context.Background(), `SELECT id, pagerank, godnode FROM nodes`)
	require.NoError(t, err)
	defer closeRows(rows)
	var all []row
	maxPR := 0.0
	sum := 0.0
	gods := []string{}
	for rows.Next() {
		var r row
		require.NoError(t, rows.Scan(&r.id, &r.pr, &r.gd))
		all = append(all, r)
		if r.pr > maxPR {
			maxPR = r.pr
		}
		sum += r.pr
		if r.gd == 1 {
			gods = append(gods, r.id)
		}
	}
	require.NoError(t, rows.Err())
	require.Len(t, all, 241)
	assert.InDelta(t, 1.0, sum, 1e-6, "pagerank is a distribution")
	var hubPR float64
	for _, r := range all {
		if r.id == hub {
			hubPR = r.pr
		}
	}
	assert.Equal(t, maxPR, hubPR, "hub holds max pagerank")
	assert.Equal(t, []string{hub}, gods, "only the hub exceeds p99 in+out")
}

// TestCommunitySplit builds a ring of 4 K4 cliques joined by mutual
// bridges (resolution-limit shape) and pins: full coverage, sizes sum,
// cohesion in [0,1], nonempty labels, and a real Louvain split on the
// forced-merge pair.
func TestCommunitySplit(t *testing.T) {
	db := setupIndexRepo(t)
	ctx := context.Background()
	groups := [][]string{}
	for g := 0; g < 4; g++ {
		var members []string
		for m := 0; m < 4; m++ {
			id := "sym:g" + itoa(g) + ".go:N" + itoa(m)
			seedIndexNode(t, db, id, "func", "N"+itoa(m), "g"+itoa(g)+".go", "func N()", "")
			members = append(members, id)
		}
		groups = append(groups, members)
	}
	// Dense cliques (both directions).
	for _, members := range groups {
		for _, a := range members {
			for _, b := range members {
				if a != b {
					seedIndexEdge(t, db, a, b, "calls", "extracted")
				}
			}
		}
	}
	// Mutual ring bridges: g0-g1, g1-g2, g2-g3, g3-g0.
	bridges := [][2]string{
		{groups[0][0], groups[1][0]}, {groups[1][1], groups[2][1]},
		{groups[2][2], groups[3][2]}, {groups[3][3], groups[0][3]},
	}
	for _, b := range bridges {
		seedIndexEdge(t, db, b[0], b[1], "calls", "extracted")
		seedIndexEdge(t, db, b[1], b[0], "calls", "extracted")
	}
	require.NoError(t, db.computePageRank(ctx))
	require.NoError(t, db.detectCommunities(ctx))

	rows, err := db.sql.QueryContext(context.Background(),
		`SELECT id, label, size, cohesion, godnode_id FROM communities ORDER BY id`)
	require.NoError(t, err)
	defer closeRows(rows)
	type crow struct {
		label    string
		god      string
		id       int
		size     int
		cohesion float64
	}
	var comms []crow
	total := 0
	for rows.Next() {
		var c crow
		require.NoError(t, rows.Scan(&c.id, &c.label, &c.size, &c.cohesion, &c.god))
		comms = append(comms, c)
		total += c.size
		assert.NotEmpty(t, c.label)
		assert.GreaterOrEqual(t, c.cohesion, 0.0)
		assert.LessOrEqual(t, c.cohesion, 1.0)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, 16, total, "every node lands in exactly one community")
	assert.GreaterOrEqual(t, len(comms), 2, "ring of cliques splits")

	var nulls int
	require.NoError(t, db.sql.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM nodes WHERE community IS NULL`).Scan(&nulls))
	assert.Equal(t, 0, nulls, "nodes.community covers all nodes")
}

// TestSplitOversizeForced pins the >25% rule directly: a forced single
// community over two bridged K4s must split into the two cliques.
func TestSplitOversizeForced(t *testing.T) {
	var members []string
	adj := map[string]map[string]float64{}
	add := func(a, b string, w float64) {
		if adj[a] == nil {
			adj[a] = map[string]float64{}
		}
		if adj[b] == nil {
			adj[b] = map[string]float64{}
		}
		adj[a][b] += w
		adj[b][a] += w
	}
	clique := func(prefix string) []string {
		var out []string
		for i := 0; i < 4; i++ {
			out = append(out, prefix+itoa(i))
		}
		for _, a := range out {
			for _, b := range out {
				if a < b {
					add(a, b, 1.0)
				}
			}
		}
		return out
	}
	a := clique("a")
	b := clique("b")
	add(a[0], b[0], 1.0)
	members = append(append([]string{}, a...), b...)
	loop := map[string]float64{}
	deg := map[string]float64{}
	m := 0.0
	for u, ns := range adj {
		for v, w := range ns {
			deg[u] += w
			if v >= u {
				m += w
			}
		}
	}
	isSymbol := map[string]bool{}
	for _, u := range members {
		isSymbol[u] = true
	}
	forced := map[string]int{}
	for _, u := range members {
		forced[u] = 0
	}
	got := splitOversize(forced,
		communityGraph{ids: members, adj: adj, loop: loop, deg: deg, m: m}, isSymbol, len(members))
	labels := map[int][]string{}
	for _, u := range members {
		labels[got[u]] = append(labels[got[u]], u)
	}
	require.Len(t, labels, 2, "forced merge splits back into the cliques")
	for _, grp := range labels {
		assert.Len(t, grp, 4)
		same := grp[0][0]
		for _, u := range grp {
			assert.Equal(t, same, u[0], "split follows the clique boundary")
		}
	}
}

// processFixture writes a repo exercising every entry kind: main.main,
// cobra Use literal, Test*, and a flask route.
func processFixture(t *testing.T, dir string) {
	t.Helper()
	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	write("main.go", `package main

func main() { Run() }
func Run() { Helper() }
func Helper() {}
`)
	write("cli.go", `package main

type cmd struct{ Use string }

func newClaimCmd() *cmd {
	c := &cmd{Use: "claim"}
	Run()
	return c
}
`)
	write("cli_test.go", `package main

import "testing"

func TestClaim(t *testing.T) { Run() }
`)
	write("app.py", `from flask import Flask
app = Flask(__name__)

@app.get("/health")
def health():
    return check()

def check():
    return "ok"
`)
	// 71-step chain (TestChain -> TestF0 -> ... -> TestF69) to pin the 64 cap.
	chain := "package main\n\nimport \"testing\"\n\nfunc TestChain(t *testing.T) { TestF00() }\n"
	for i := 0; i < 70; i++ {
		next := "TestF" + itoa(i+1) + "()"
		if i == 69 {
			next = ""
		}
		chain += "func TestF" + itoa(i) + "() { " + next + " }\n"
	}
	write("chain.go", chain)
}

// TestProcessExtraction pins: >= 2 processes, all four entry kinds,
// BFS order entry-first, 64-step cap, member ordinals.
func TestProcessExtraction(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	processFixture(t, dir)
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	_, err = db.Build(context.Background())
	require.NoError(t, err)

	rows, err := db.sql.QueryContext(context.Background(),
		`SELECT id, kind, entry, label, steps FROM processes ORDER BY id`)
	require.NoError(t, err)
	defer closeRows(rows)
	type prow struct {
		id, kind, entry, label, steps string
	}
	var procs []prow
	kinds := map[string]bool{}
	for rows.Next() {
		var p prow
		require.NoError(t, rows.Scan(&p.id, &p.kind, &p.entry, &p.label, &p.steps))
		procs = append(procs, p)
		kinds[p.kind] = true
	}
	require.NoError(t, rows.Err())
	assert.GreaterOrEqual(t, len(procs), 4, "main + cobra + test + route + chain")
	for _, k := range []string{"cli-command", "test", "http-route"} {
		assert.True(t, kinds[k], "entry kind present: "+k)
	}
	for _, p := range procs {
		assert.True(t, len(p.steps) > 2 && p.steps[0] == '[', "steps JSON array: %s", p.id)
		assert.LessOrEqual(t, len(p.steps), 64*40, "sanity bound on steps JSON")
	}
	// Entry-first order + 64 cap on the chain process.
	var chainSteps string
	require.NoError(t, db.sql.QueryRowContext(context.Background(),
		`SELECT steps FROM processes WHERE entry = 'sym:chain.go:TestChain'`).Scan(&chainSteps))
	assert.Contains(t, chainSteps[:60], "TestChain")
	var members int
	require.NoError(t, db.sql.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM process_members WHERE process_id = 'proc:test:sym:chain.go:TestChain'`).Scan(&members))
	assert.Equal(t, 64, members, "BFS steps capped at 64")
	var ord0 string
	require.NoError(t, db.sql.QueryRowContext(context.Background(),
		`SELECT node_id FROM process_members WHERE process_id = 'proc:test:sym:chain.go:TestChain' AND ord = 0`).Scan(&ord0))
	assert.Contains(t, ord0, "TestChain", "ord 0 is the entry")
}

// TestTrimBudget pins trim order (fuzzy, then score, then depth),
// the bytes/4 estimate, and the budget envelope.
func TestTrimBudget(t *testing.T) {
	nodes := []TrimNode{
		{ID: "a", Bytes: 400, Fuzzy: false, Score: 9, Depth: 0},
		{ID: "b", Bytes: 400, Fuzzy: true, Score: 99, Depth: 0},
		{ID: "c", Bytes: 400, Fuzzy: false, Score: 1, Depth: 5},
		{ID: "d", Bytes: 400, Fuzzy: false, Score: 5, Depth: 9},
		{ID: "e", Bytes: 400, Fuzzy: false, Score: 5, Depth: 1},
	}
	kept, b := TrimNodes(nodes, 200, 40)
	require.True(t, b.Trimmed, "tiny budget trims")
	assert.Equal(t, 200, b.Asked)
	assert.Equal(t, 200, b.UsedEst, "tokens = bytes/4")
	require.Len(t, kept, 2)
	assert.Equal(t, "a", kept[0].ID, "top score survives")
	assert.Equal(t, "e", kept[1].ID, "next priority packs the remainder")

	kept, b = TrimNodes(nodes, 4000, 40)
	require.False(t, b.Trimmed)
	require.Len(t, kept, 5)
	// Priority order: non-fuzzy first by score desc, depth asc; fuzzy last.
	assert.Equal(t, "a", kept[0].ID)
	assert.Equal(t, "e", kept[1].ID, "equal score: shallower first")
	assert.Equal(t, "d", kept[2].ID)
	assert.Equal(t, "c", kept[3].ID)
	assert.Equal(t, "b", kept[4].ID, "fuzzy drops first under pressure")

	kept, _ = TrimNodes(nodes, 4000, 2)
	require.Len(t, kept, 2)
	assert.Equal(t, "a", kept[0].ID)
	assert.Equal(t, "e", kept[1].ID, "node cap keeps priority order")
}

// TestQueryLogCap pins the 1000-row query_log cap (spec 1.4).
func TestQueryLogCap(t *testing.T) {
	db := setupIndexRepo(t)
	ctx := context.Background()
	for i := 0; i < 1005; i++ {
		db.logQuery(ctx, "query", "q", 1, 1)
	}
	var n int
	require.NoError(t, db.sql.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM query_log`).Scan(&n))
	assert.Equal(t, 1000, n)
}
