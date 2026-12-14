package graph

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Cypher implements `graph cypher <query>` (spec 4.8): read-only cypher-lite
// subset.
func (d *DB) Cypher(ctx context.Context, query string, limit int, opts ReadOpts) (CypherResult, error) {
	start := time.Now()
	budget, _ := NormReadOpts(opts.Budget, opts.Nodes)
	if err := d.requireIndexed(ctx); err != nil {
		return CypherResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return CypherResult{}, err
	}
	parsed, err := parseCypherLite(query, limit)
	if err != nil {
		return CypherResult{}, err
	}
	rows, nodes, edges, err := d.execCypher(ctx, parsed)
	if err != nil {
		return CypherResult{}, err
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	if nodes == nil {
		nodes = []CompactNode{}
	}
	if edges == nil {
		edges = []EdgeTuple{}
	}
	res := CypherResult{
		Nodes:  nodes,
		Edges:  edges,
		Extra:  CypherExtra{Query: query, Rows: rows, Limit: parsed.limit, StaleWarn: d.staleFlag(ctx)},
		Budget: TrimBudget{Asked: budget, UsedEst: len(rows) * 16, Trimmed: false},
	}
	d.logRead(ctx, "cypher", query, sinceMS(start), len(rows))
	return res, nil
}

type cypherPair struct {
	e *Edge
	a string
	b string
}

// execCypher binds (a) rows, joins (b) over the edge pattern, applies the
// trivial WHERE prefix filter, and projects RETURN vars.
func (d *DB) execCypher(ctx context.Context, p cypherParsed) ([]map[string]any, []CompactNode, []EdgeTuple, error) {
	pairs, err := d.matchCypherPairs(ctx, p)
	if err != nil {
		return nil, nil, nil, err
	}
	out, nodeSet, edgeList, err := projectCypherRows(p, pairs)
	if err != nil {
		return nil, nil, nil, err
	}
	ids := make([]string, 0, len(nodeSet))
	for id := range nodeSet {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var nodes []CompactNode
	for _, id := range ids {
		if n, err := d.loadNode(ctx, id); err == nil {
			nodes = append(nodes, compactNode(n))
		}
	}
	return out, nodes, edgeTuples(edgeList), nil
}

func (d *DB) matchCypherPairs(ctx context.Context, p cypherParsed) ([]cypherPair, error) {
	aIDs, err := d.cypherMatchNodes(ctx, p.a)
	if err != nil {
		return nil, err
	}
	if !p.hasB {
		pairs := make([]cypherPair, len(aIDs))
		for i, a := range aIDs {
			pairs[i] = cypherPair{a: a}
		}
		return pairs, nil
	}
	bIDs, err := d.cypherMatchNodes(ctx, p.b)
	if err != nil {
		return nil, err
	}
	bSet := make(map[string]bool, len(bIDs))
	for _, b := range bIDs {
		bSet[b] = true
	}
	if p.edge == "" {
		// Cartesian fallback only when both sides are tiny.
		if len(aIDs)*len(bIDs) > 400 {
			return nil, nil
		}
		var pairs []cypherPair
		for _, a := range aIDs {
			for _, b := range bIDs {
				pairs = append(pairs, cypherPair{a: a, b: b})
			}
		}
		return pairs, nil
	}
	return d.joinCypherEdgePairs(ctx, aIDs, bSet, p.edge, cypherJoinLimit(p))
}

// cypherJoinLimit bounds the SQL edge fetch when the projection cannot drop
// rows (no WHERE filter); -1 means unbounded.
func cypherJoinLimit(p cypherParsed) int {
	if p.where != "" || p.limit <= 0 {
		return -1
	}
	return p.limit
}

// joinCypherEdgePairs batches the edge lookup in chunks of source ids
// instead of one SELECT per matched node.
func (d *DB) joinCypherEdgePairs(
	ctx context.Context, aIDs []string, bSet map[string]bool, edgeKind string, limit int,
) ([]cypherPair, error) {
	const joinChunk = 500
	var pairs []cypherPair
	for _, batch := range chunkStrings(aIDs, joinChunk) {
		ph, args := inClauseArgs(batch)
		//nolint:gosec // G202: ph is a generated placeholder list.
		query := `
			SELECT src, dst, kind, confidence, weight, candidates, line FROM edges
			WHERE src IN (` + ph + `) AND dst != ''`
		if edgeKind != "*" {
			query += ` AND kind = ?`
			args = append(args, edgeKind)
		}
		query += ` ORDER BY src, dst, kind`
		if limit > 0 {
			query += ` LIMIT ?`
			args = append(args, limit)
		}
		//nolint:gosec // G202: ph is a generated placeholder list.
		rows, err := d.sql.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var e Edge
			if serr := rows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Confidence, &e.Weight, &e.Candidates, &e.Line); serr != nil {
				closeRows(rows)
				return nil, serr
			}
			if !bSet[e.Dst] {
				continue
			}
			ec := e
			pairs = append(pairs, cypherPair{a: e.Src, b: e.Dst, e: &ec})
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			closeRows(rows)
			return nil, rowsErr
		}
		closeRows(rows)
		if limit > 0 && len(pairs) >= limit {
			break
		}
	}
	return pairs, nil
}

func projectCypherRows(p cypherParsed, pairs []cypherPair) ([]map[string]any, map[string]bool, []Edge, error) {
	vars := map[string]bool{p.a.variable: true}
	if p.hasB {
		vars[p.b.variable] = true
	}
	var out []map[string]any
	nodeSet := map[string]bool{}
	var edgeList []Edge
	for _, pr := range pairs {
		row := map[string]any{}
		for _, v := range p.ret {
			if !vars[v] {
				return nil, nil, nil, fmt.Errorf("fabrik: unsupported cypher subset: unknown RETURN var %q", v)
			}
			id := pr.a
			if p.hasB && v == p.b.variable {
				id = pr.b
			}
			row[v] = id
		}
		if p.where != "" && !cypherWhereOK(p.where, row) {
			continue
		}
		out = append(out, row)
		nodeSet[pr.a] = true
		if p.hasB && pr.b != "" {
			nodeSet[pr.b] = true
		}
		if pr.e != nil {
			edgeList = append(edgeList, *pr.e)
		}
		if len(out) >= p.limit {
			break
		}
	}
	return out, nodeSet, edgeList, nil
}

func (d *DB) cypherMatchNodes(ctx context.Context, pat cypherNodePat) ([]string, error) {
	q := `SELECT id FROM nodes WHERE 1=1`
	var args []any
	if !pat.any && pat.kind != "" && !strings.EqualFold(pat.kind, "node") {
		q += ` AND kind = ?`
		args = append(args, strings.ToLower(pat.kind))
	}
	if pat.id != "" {
		q += ` AND id = ?`
		args = append(args, pat.id)
	}
	if pat.name != "" {
		q += ` AND name = ?`
		args = append(args, pat.name)
	}
	q += ` ORDER BY id`
	rows, err := d.sql.QueryContext(ctx, q, args...)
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

// cypherWhereOK supports only conjunctions of `var.prop = "lit"` /
// `var.prop CONTAINS "lit"` over id/name/kind/path.
func cypherWhereOK(where string, row map[string]any) bool {
	for _, cl := range strings.Split(where, "AND") {
		cl = strings.TrimSpace(cl)
		if cl == "" {
			continue
		}
		up := strings.ToUpper(cl)
		if i := strings.Index(up, " CONTAINS "); i >= 0 {
			lhs := strings.TrimSpace(cl[:i])
			lit := strings.Trim(strings.TrimSpace(cl[i+len(" CONTAINS "):]), `"'`)
			if !strings.Contains(cypherProp(row, lhs), lit) {
				return false
			}
			continue
		}
		if i := strings.Index(cl, "="); i >= 0 {
			lhs := strings.TrimSpace(cl[:i])
			lit := strings.Trim(strings.TrimSpace(cl[i+1:]), `"'`)
			if cypherProp(row, lhs) != lit {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func cypherProp(row map[string]any, lhs string) string {
	parts := strings.SplitN(lhs, ".", 2)
	v := strings.TrimSpace(parts[0])
	s, ok := row[v].(string)
	if !ok {
		return ""
	}
	return s
}
