package graph

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Seed is one hybrid-search seed (spec 3.1-3.2): an exact-name
// short-circuit, an FTS5 BM25 hit, or a trigram fuzzy fallback
// (Fuzzy=true). Rank is the bm25() value (lower is better) for FTS hits
// and the trigram overlap ratio (higher is better) for fuzzy hits.
type Seed struct {
	ID    string
	Fuzzy bool
	Rank  float64
}

// Seed caps (spec 3.1: top 40 BM25; spec 3.2: top 10 fuzzy).
const (
	ftsSeedLimit   = 40
	fuzzySeedLimit = 10
	// fuzzyMinOverlap is the trigram overlap/len floor (spec 3.2: 0.4).
	fuzzyMinOverlap = 0.4
)

// SearchSeeds runs the hybrid seed pipeline: exact-name short-circuit
// first (any symbol short name equal to a query token, case-insensitive,
// regardless of BM25), then FTS5 BM25 (column weights name x3, signature
// x2, doc x1, path x0.5; multi-term AND first, OR fallback when AND
// yields zero rows), then trigram fuzzy top-up when FTS yields fewer
// than 3 rows. Output is deduplicated with exact matches leading in id
// order, then BM25 order, then fuzzy order, capped at limit (<=0 means
// uncapped).
func (d *DB) SearchSeeds(ctx context.Context, text string, limit int) ([]Seed, error) {
	tokens := queryTokens(text)
	if len(tokens) == 0 {
		return nil, nil
	}
	known := map[string]bool{}
	var out []Seed
	exact, err := d.exactNameSeeds(ctx, tokens)
	if err != nil {
		return nil, err
	}
	for _, id := range exact {
		known[id] = true
		out = append(out, Seed{ID: id})
	}
	fts, err := d.ftsSeeds(ctx, tokens)
	if err != nil {
		return nil, err
	}
	for _, s := range fts {
		if known[s.ID] {
			continue
		}
		known[s.ID] = true
		out = append(out, s)
	}
	if len(fts) < 3 {
		fuzzy, err := d.fuzzySeeds(ctx, tokens, known)
		if err != nil {
			return nil, err
		}
		for _, s := range fuzzy {
			if known[s.ID] {
				continue
			}
			known[s.ID] = true
			out = append(out, s)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// queryTokens splits query text into lowercase identifier tokens
// (shared with the issue-seed path so both rank the same way).
func queryTokens(text string) []string {
	var out []string
	for _, t := range identifierTokens(text) {
		if t = strings.ToLower(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// identifierTokens splits text into letter/digit/underscore runs of
// length >= 2 (shared by search seeds and issue-seed paths).
func identifierTokens(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() >= 2 {
			out = append(out, cur.String())
		}
		cur.Reset()
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

// exactNameSeeds returns symbol ids whose short name equals a query
// token (case-insensitive), in id order.
func (d *DB) exactNameSeeds(ctx context.Context, tokens []string) ([]string, error) {
	ph := strings.Repeat("?,", len(tokens))
	ph = strings.TrimSuffix(ph, ",")
	args := make([]any, 0, len(tokens))
	for _, t := range tokens {
		args = append(args, t)
	}
	//nolint:gosec // G202: ph is a generated placeholder list.
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id FROM nodes WHERE kind != 'file' AND lower(name) IN (`+ph+`) ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ftsSeeds runs the BM25 query path: implicit AND first, OR fallback
// when AND yields zero rows (spec 3.1).
func (d *DB) ftsSeeds(ctx context.Context, tokens []string) ([]Seed, error) {
	quoted := make([]string, 0, len(tokens))
	for _, t := range tokens {
		quoted = append(quoted, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
	}
	seeds, err := d.ftsMatch(ctx, strings.Join(quoted, " "))
	if err != nil {
		return nil, err
	}
	if len(seeds) == 0 && len(quoted) > 1 {
		seeds, err = d.ftsMatch(ctx, strings.Join(quoted, " OR "))
		if err != nil {
			return nil, err
		}
	}
	return seeds, nil
}

// ftsMatch runs one FTS5 MATCH with bm25() column weights (name x3,
// signature x2, doc x1, path x0.5; node_id UNINDEXED carries weight 0).
func (d *DB) ftsMatch(ctx context.Context, q string) ([]Seed, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT node_id, bm25(fts_symbols, 3.0, 2.0, 1.0, 0.5, 0.0) AS r
		FROM fts_symbols WHERE fts_symbols MATCH ? ORDER BY r LIMIT ?`, q, ftsSeedLimit)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	var out []Seed
	for rows.Next() {
		var s Seed
		if err := rows.Scan(&s.ID, &s.Rank); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// fuzzySeeds tops up from the trigram index when FTS yields fewer than
// 3 rows: count query-trigram overlap per symbol, keep overlap/len >=
// 0.4, top 10 by overlap (spec 3.2).
func (d *DB) fuzzySeeds(
	ctx context.Context, tokens []string, known map[string]bool,
) ([]Seed, error) {
	seen := map[string]bool{}
	var qtris []string
	for _, t := range tokens {
		for _, tri := range trigramsOf(t) {
			if !seen[tri] {
				seen[tri] = true
				qtris = append(qtris, tri)
			}
		}
	}
	if len(qtris) == 0 {
		return nil, nil
	}
	ph := strings.Repeat("?,", len(qtris))
	ph = strings.TrimSuffix(ph, ",")
	args := make([]any, 0, len(qtris))
	for _, tri := range qtris {
		args = append(args, tri)
	}
	//nolint:gosec // G202: ph is a generated placeholder list.
	rows, err := d.sql.QueryContext(ctx, `
		SELECT symbol_id FROM trigrams WHERE trigram IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	counts := map[string]int{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		// (symbol_id, trigram) is the PK, so each pair counts once.
		counts[id]++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	type cand struct {
		id      string
		overlap int
	}
	var cands []cand
	for id, n := range counts {
		if known[id] {
			continue
		}
		if float64(n)/float64(len(qtris)) >= fuzzyMinOverlap {
			cands = append(cands, cand{id, n})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].overlap != cands[j].overlap {
			return cands[i].overlap > cands[j].overlap
		}
		return cands[i].id < cands[j].id
	})
	var out []Seed
	for i, c := range cands {
		if i >= fuzzySeedLimit {
			break
		}
		out = append(out, Seed{ID: c.id, Fuzzy: true, Rank: float64(c.overlap) / float64(len(qtris))})
	}
	return out, nil
}

// logQuery appends a diagnostics row, pruning the log to the newest
// 1000 rows (spec 1.4). Best-effort: write failures never fail queries.
func (d *DB) logQuery(ctx context.Context, tool, query string, ms int64, hits int) {
	if _, err := d.sql.ExecContext(ctx,
		`INSERT INTO query_log (ts, query, tool, ms, hits) VALUES (?, ?, ?, ?, ?)`,
		time.Now().UTC().Unix(), query, tool, ms, hits); err != nil {
		return
	}
	if _, err := d.sql.ExecContext(ctx, `
		DELETE FROM query_log WHERE rowid NOT IN (
			SELECT rowid FROM query_log ORDER BY ts DESC, rowid DESC LIMIT 1000)`); err != nil {
		return
	}
}
