package graph

import (
	"context"
	"sort"
	"strings"
	"time"
)

// RouteMap implements `graph route-map [--framework x]` (spec 4.7): dumps
// the routes table joined to handler symbols + their processes.
// Empty table -> {routes:[],hint:"no static routes found"}.
func (d *DB) RouteMap(ctx context.Context, framework string, opts ReadOpts) (RouteMapResult, error) {
	start := time.Now()
	budget, _ := NormReadOpts(opts.Budget, opts.Nodes)
	if err := d.requireIndexed(ctx); err != nil {
		return RouteMapResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return RouteMapResult{}, err
	}
	q := `SELECT path_pattern, method, handler_id, framework FROM routes`
	var args []any
	if framework != "" {
		q += ` WHERE framework = ?`
		args = append(args, framework)
	}
	q += ` ORDER BY path_pattern, method`
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return RouteMapResult{}, err
	}
	defer rows.Close()
	var out []RouteRow
	seenHandlers := map[string]bool{}
	for rows.Next() {
		var r RouteRow
		if err := rows.Scan(&r.Pattern, &r.Method, &r.Handler, &r.Framework); err != nil {
			return RouteMapResult{}, err
		}
		for _, p := range d.procsForNode(ctx, r.Handler) {
			r.Process = p.ID
			break
		}
		out = append(out, r)
		seenHandlers[r.Handler] = true
	}
	if err := rows.Err(); err != nil {
		return RouteMapResult{}, err
	}
	var nodes []CompactNode
	for h := range seenHandlers {
		if n, err := d.loadNode(ctx, h); err == nil {
			nodes = append(nodes, compactNode(n))
		}
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	if out == nil {
		out = []RouteRow{}
	}
	if nodes == nil {
		nodes = []CompactNode{}
	}
	extra := RouteExtra{Routes: out, StaleWarn: d.staleFlag(ctx)}
	if len(out) == 0 {
		extra.Hint = "no static routes found"
	}
	_ = strings.TrimSpace
	res := RouteMapResult{
		Nodes:  nodes,
		Edges:  []EdgeTuple{},
		Extra:  extra,
		Budget: TrimBudget{Asked: budget, UsedEst: len(out) * 8, Trimmed: false},
	}
	d.logRead(ctx, "route-map", framework, sinceMS(start), len(out))
	return res, nil
}
