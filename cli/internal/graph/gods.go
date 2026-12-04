package graph

import (
	"context"
	"sort"
	"time"
)

// Gods implements `graph god-nodes [--top 20]` (spec 4.9): flagged hubs
// with in/out degree, pagerank, community, and the in+out>p99 reason.
// Used for architecture review + rename refusal data.
func (d *DB) Gods(ctx context.Context, top int, opts ReadOpts) (GodsResult, error) {
	start := time.Now()
	budget, _ := NormReadOpts(opts.Budget, opts.Nodes)
	if top <= 0 {
		top = 20
	}
	if top > 200 {
		top = 200
	}
	if err := d.requireIndexed(ctx); err != nil {
		return GodsResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return GodsResult{}, err
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, pagerank, godnode, COALESCE(community, 0) FROM nodes
		WHERE godnode = 1 ORDER BY pagerank DESC, id LIMIT ?`, top)
	if err != nil {
		return GodsResult{}, err
	}
	var gods []GodEntry
	var nodes []CompactNode
	for rows.Next() {
		var g GodEntry
		var god int
		if err := rows.Scan(&g.ID, &g.PR, &god, &g.Community); err != nil {
			closeRows(rows)
			return GodsResult{}, err
		}
		in, out := d.degrees(ctx, g.ID)
		g.In, g.Out = in, out
		g.PR = round3(g.PR)
		if tot := in + out; tot >= 6 {
			g.Reason = "degree>p98"
		} else {
			g.Reason = "pagerank>p99"
		}
		gods = append(gods, g)
		if n, lerr := d.loadNode(ctx, g.ID); lerr == nil {
			nodes = append(nodes, compactNode(n))
		}
	}
	if err := rows.Err(); err != nil {
		closeRows(rows)
		return GodsResult{}, err
	}
	closeRows(rows)
	if gods == nil {
		gods = []GodEntry{}
	}
	if nodes == nil {
		nodes = []CompactNode{}
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	res := GodsResult{
		Nodes:  nodes,
		Edges:  []EdgeTuple{},
		Extra:  GodsExtra{Gods: gods, StaleWarn: d.staleFlag(ctx)},
		Budget: TrimBudget{Asked: budget, UsedEst: len(gods) * 8, Trimmed: false},
	}
	d.logRead(ctx, "god-nodes", "", sinceMS(start), len(gods))
	return res, nil
}

// degrees counts distinct in/out neighbors over rank-flow edges.
func (d *DB) degrees(ctx context.Context, id string) (in, out int) {
	if err := d.sql.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT src) FROM edges WHERE dst = ? AND kind IN ('calls','imports','references','member')`,
		id).Scan(&in); err != nil {
		in = 0
	}
	if err := d.sql.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT dst) FROM edges WHERE src = ? AND kind IN ('calls','imports','references','member')`,
		id).Scan(&out); err != nil {
		out = 0
	}
	return in, out
}
