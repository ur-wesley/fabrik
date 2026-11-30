package graph

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Shared read-tool helpers (spec 3.6 + 4): token-budget envelope,
// stale-flag plumbing, compact node/edge rows, symbol resolution.

// NormReadOpts clamps a caller-supplied budget/nodes pair to spec 3.6
// caps: budget default 4000 max 16000, nodes default 40 max 200.
func NormReadOpts(budget, nodes int) (int, int) {
	if budget <= 0 {
		budget = DefaultTokenBudget
	}
	if budget > MaxTokenBudget {
		budget = MaxTokenBudget
	}
	if nodes <= 0 {
		nodes = DefaultNodeCap
	}
	if nodes > MaxNodeCap {
		nodes = MaxNodeCap
	}
	return budget, nodes
}

// NormBudget returns the normalized asked-budget for a TrimBudget
// envelope (spec 3.6 + appendix A): omitted/zero means the 4000 default,
// values above 16000 clamp. Every read tool records Asked post-
// normalization so CLI --json and MCP outputs agree byte-for-byte.
func NormBudget(budget int) int {
	b, _ := NormReadOpts(budget, 0)
	return b
}

// resolveSymbolID binds a user symbol token to a canonical node id: full
// sym:/file: ids load directly; short or qualified names scan same-file
// then repo-wide; >1 match is an ambiguous error naming the count.
func (d *DB) resolveSymbolID(ctx context.Context, symbol string) (string, error) {
	symbol = strings.TrimSpace(symbol)
	if symbol == "" {
		return "", fmt.Errorf("fabrik: empty symbol")
	}
	if strings.HasPrefix(symbol, "sym:") || strings.HasPrefix(symbol, "file:") {
		if _, err := d.loadNode(ctx, symbol); err != nil {
			return "", err
		}
		return symbol, nil
	}
	short := symbol
	if i := strings.LastIndex(symbol, "."); i >= 0 {
		short = symbol[i+1:]
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, path, name FROM nodes WHERE kind != 'file' ORDER BY id`)
	if err != nil {
		return "", err
	}
	defer closeRows(rows)
	var exact, qual, shrt []string
	for rows.Next() {
		var id, path, name string
		if err := rows.Scan(&id, &path, &name); err != nil {
			return "", err
		}
		_, full, _ := parseSymID(id)
		if full == symbol || name == symbol {
			exact = append(exact, id)
			continue
		}
		if strings.HasSuffix(full, "."+symbol) || strings.HasSuffix(full, "."+short) && short != symbol {
			qual = append(qual, id)
			continue
		}
		if strings.EqualFold(name, short) {
			shrt = append(shrt, id)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	// Deterministic precedence: canonical id > same-file qualified >
	// qualified suffix > short name.
	all := append(append(append([]string{}, exact...), qual...), shrt...)
	if len(all) == 0 {
		return "", fmt.Errorf("fabrik: node %s not found", symbol)
	}
	seen := map[string]bool{}
	var dedup []string
	for _, id := range all {
		if !seen[id] {
			seen[id] = true
			dedup = append(dedup, id)
		}
	}
	if len(dedup) > 1 {
		sort.Strings(dedup)
		return "", fmt.Errorf("fabrik: ambiguous symbol %s (%d matches)", symbol, len(dedup))
	}
	return dedup[0], nil
}

// resolveSymbolBest mirrors resolveSymbolID but returns the deterministic
// best guess on ambiguity (first id in sort order) instead of erroring.
// Used by trace endpoints, which must degrade to nearest instead of failing.
func (d *DB) resolveSymbolBest(ctx context.Context, symbol string) (string, error) {
	id, err := d.resolveSymbolID(ctx, symbol)
	if err == nil {
		return id, nil
	}
	if !strings.Contains(err.Error(), "ambiguous symbol") {
		return "", err
	}
	short := symbol
	if i := strings.LastIndex(symbol, "."); i >= 0 {
		short = symbol[i+1:]
	}
	rows, qerr := d.sql.QueryContext(ctx, `
		SELECT id FROM nodes WHERE kind != 'file' AND (name = ? OR name LIKE ?) ORDER BY id`, symbol, "%."+short)
	if qerr != nil {
		return "", err
	}
	defer closeRows(rows)
	var ids []string
	for rows.Next() {
		var id string
		if serr := rows.Scan(&id); serr != nil {
			return "", serr
		}
		ids = append(ids, id)
	}
	if rerr := rows.Err(); rerr != nil {
		return "", rerr
	}
	if len(ids) == 0 {
		return "", err
	}
	sort.Strings(ids)
	return ids[0], nil
}

func (d *DB) staleFlag(ctx context.Context) bool {
	stale, err := d.countStale(ctx)
	if err != nil {
		return false
	}
	return stale > 0
}

func (d *DB) logRead(ctx context.Context, tool, query string, ms int64, hits int) {
	d.logQuery(ctx, tool, query, ms, hits)
}

// QueryLogCount returns the query_log row count (diagnostics/test hook,
// spec 1.4).
func (d *DB) QueryLogCount(ctx context.Context) int {
	var n int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM query_log`).Scan(&n); err != nil {
		return 0
	}
	return n
}

func compactNode(n Node) CompactNode {
	sig := n.Signature
	if len(sig) > 200 {
		sig = sig[:200]
	}
	return CompactNode{ID: n.ID, Kind: n.Kind, Path: n.Path, Line: n.Line, Sig: sig}
}

func edgeTuples(edges []Edge) []EdgeTuple {
	out := make([]EdgeTuple, 0, len(edges))
	for _, e := range edges {
		out = append(out, EdgeTuple{e.Src, e.Dst, e.Kind})
	}
	if out == nil {
		out = []EdgeTuple{}
	}
	return out
}

func sinceMS(t time.Time) int64 { return time.Since(t).Milliseconds() }

// nodePR loads pagerank + godnode + community for ranking/blast decisions
// without a full node load.
func (d *DB) nodePR(ctx context.Context, id string) (pr float64, god, community int) {
	if err := d.sql.QueryRowContext(ctx,
		`SELECT pagerank, godnode, COALESCE(community, 0) FROM nodes WHERE id = ?`, id).
		Scan(&pr, &god, &community); err != nil {
		return 0, 0, 0
	}
	return pr, god, community
}

// procsForNode returns the process rows containing node (id, kind, label)
// ordered by process id.
func (d *DB) procsForNode(ctx context.Context, id string) []C360Process {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT p.id, p.kind, p.label FROM process_members m
		JOIN processes p ON p.id = m.process_id
		WHERE m.node_id = ? ORDER BY p.id`, id)
	if err != nil {
		return nil
	}
	defer closeRows(rows)
	var out []C360Process
	for rows.Next() {
		var p C360Process
		if err := rows.Scan(&p.ID, &p.Kind, &p.Label); err != nil {
			return out
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return out
	}
	return out
}

func detectProcsForNode(ctx context.Context, d *DB, id string) []DetectProcess {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT p.id, p.kind, p.label FROM process_members m
		JOIN processes p ON p.id = m.process_id
		WHERE m.node_id = ? ORDER BY p.id`, id)
	if err != nil {
		return nil
	}
	defer closeRows(rows)
	var out []DetectProcess
	for rows.Next() {
		var p DetectProcess
		if err := rows.Scan(&p.ID, &p.Kind, &p.Label); err != nil {
			return out
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return out
	}
	return out
}

// communityInfo returns id/label/size/top-5 members for a community.
func (d *DB) communityInfo(ctx context.Context, cid int) *C360Community {
	if cid == 0 {
		return nil
	}
	var c C360Community
	c.ID = cid
	if err := d.sql.QueryRowContext(ctx,
		`SELECT label, size FROM communities WHERE id = ?`, cid).
		Scan(&c.Label, &c.Size); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return nil
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, path, line, signature FROM nodes
		WHERE community = ? ORDER BY pagerank DESC, id LIMIT 5`, cid)
	if err != nil {
		return &c
	}
	defer closeRows(rows)
	for rows.Next() {
		var n CompactNode
		var sig sql.NullString
		if err := rows.Scan(&n.ID, &n.Kind, &n.Path, &n.Line, &sig); err != nil {
			break
		}
		if sig.Valid {
			if len(sig.String) > 200 {
				n.Sig = sig.String[:200]
			} else {
				n.Sig = sig.String
			}
		}
		c.Members = append(c.Members, n)
	}
	if err := rows.Err(); err != nil {
		if c.Members == nil {
			c.Members = []CompactNode{}
		}
		return &c
	}
	if c.Members == nil {
		c.Members = []CompactNode{}
	}
	return &c
}

// snippetForNode returns the source slice lines [line,endline] for --snip
// output (endline falls back to line+40 when unset).
func (d *DB) snippetForNode(ctx context.Context, id string) string {
	var rel string
	var line, endline int
	if err := d.sql.QueryRowContext(ctx,
		`SELECT path, line, endline FROM nodes WHERE id = ?`, id).
		Scan(&rel, &line, &endline); err != nil {
		return ""
	}
	//nolint:gosec // G304: rel is from our node store.
	data, err := os.ReadFile(filepath.Join(d.Repo, rel))
	if err != nil {
		return ""
	}
	return sliceSnippetLines(string(data), line, endline)
}

// sliceSnippetLines returns lines [line,endline] (1-based, inclusive) with
// a 40-line fallback when endline is unset.
func sliceSnippetLines(text string, line, endline int) string {
	if line < 1 {
		line = 1
	}
	if endline < line {
		endline = line + 40
	}
	lines := strings.Split(text, "\n")
	if line > len(lines) {
		return ""
	}
	if endline > len(lines) {
		endline = len(lines)
	}
	return strings.Join(lines[line-1:endline], "\n")
}

// edgesAmong returns deduplicated edges whose endpoints both sit in ids
// (unresolved dst '' edges count when their src is chosen). Sorted by
// confidence then endpoint so output is deterministic across runs.
func (d *DB) edgesAmong(ctx context.Context, ids []string) ([]Edge, error) {
	inSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		inSet[id] = true
	}
	placeholders := strings.Repeat("?,", len(ids))
	placeholders = strings.TrimSuffix(placeholders, ",")
	args := make([]any, 0, 2*len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	for _, id := range ids {
		args = append(args, id)
	}
	//nolint:gosec // G202: placeholders is a generated list.
	rows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence, weight, candidates, line FROM edges
		WHERE src IN (`+placeholders+`) AND (dst = '' OR dst IN (`+placeholders+`))`, args...)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	var out []Edge
	seen := map[string]bool{}
	for rows.Next() {
		var e Edge
		if err := rows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Confidence, &e.Weight, &e.Candidates, &e.Line); err != nil {
			return nil, err
		}
		if !inSet[e.Src] || (e.Dst != "" && !inSet[e.Dst]) {
			continue
		}
		key := e.Src + "|" + e.Dst + "|" + e.Kind
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		ri := edgeConfidenceRank(out[i].Confidence)
		rj := edgeConfidenceRank(out[j].Confidence)
		if ri != rj {
			return ri < rj
		}
		if out[i].Src != out[j].Src {
			return out[i].Src < out[j].Src
		}
		if out[i].Dst != out[j].Dst {
			return out[i].Dst < out[j].Dst
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}

func edgeConfidenceRank(c string) int {
	if c == "extracted" {
		return 0
	}
	return 1
}
