package graph

import (
	"context"
	"sort"
	"time"
)

// Trace implements `graph trace <from> <to> [--via]` (spec 4.4, replaces
// path): shortest directed path over calls/references/member (+contains
// only when both endpoints share a file). --via repeats excluding the
// first path (k=2). No path -> {found:false, nearest} with the nearest
// reachable node + distance, never an error.
func (d *DB) Trace(ctx context.Context, from, to, via string, opts ReadOpts) (TraceResult, error) {
	start := time.Now()
	budget, _ := NormReadOpts(opts.Budget, opts.Nodes)
	if err := d.requireIndexed(ctx); err != nil {
		return TraceResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return TraceResult{}, err
	}
	fromID, toID, viaID, err := d.resolveTraceEndpoints(ctx, from, to, via)
	if err != nil {
		return TraceResult{}, err
	}
	chainIDs, chainEdges, found := d.directedPath(ctx, fromID, toID, viaID, nil)
	altIDs, altEdges := d.traceAltPath(ctx, fromID, toID, via, found, chainIDs)
	extra, outNodes := d.assembleTrace(ctx, chainIDs, altIDs, chainEdges, altEdges, fromID, toID, found)
	var envEdges []Edge
	if found {
		envEdges = append(envEdges, chainEdges...)
		envEdges = append(envEdges, altEdges...)
	}
	res := TraceResult{
		Nodes:  outNodes,
		Edges:  edgeTuples(envEdges),
		Extra:  extra,
		Budget: TrimBudget{Asked: budget, UsedEst: len(outNodes) * 16, Trimmed: false},
	}
	d.logRead(ctx, "trace", from+" -> "+to, sinceMS(start), len(outNodes))
	return res, nil
}

func (d *DB) resolveTraceEndpoints(ctx context.Context, from, to, via string) (string, string, string, error) {
	fromID, err := d.resolveSymbolBest(ctx, from)
	if err != nil {
		return "", "", "", err
	}
	toID, err := d.resolveSymbolBest(ctx, to)
	if err != nil {
		return "", "", "", err
	}
	viaID := ""
	if via != "" {
		viaID, err = d.resolveSymbolBest(ctx, via)
		if err != nil {
			return "", "", "", err
		}
	}
	return fromID, toID, viaID, nil
}

func (d *DB) traceAltPath(
	ctx context.Context, fromID, toID, via string, found bool, chainIDs []string,
) ([]string, []Edge) {
	if !found || via != "" {
		return nil, nil
	}
	// k=2: exclude first-path interior edges, find an alternative.
	excl := map[string]bool{}
	for i := 0; i+1 < len(chainIDs); i++ {
		excl[chainIDs[i]+"|"+chainIDs[i+1]] = true
	}
	altIDs, altEdges, _ := d.directedPath(ctx, fromID, toID, "", excl)
	return altIDs, altEdges
}

func (d *DB) assembleTrace(
	ctx context.Context, chainIDs, altIDs []string, chainEdges, altEdges []Edge,
	fromID, toID string, found bool,
) (TraceExtra, []CompactNode) {
	extra := TraceExtra{Found: found, StaleWarn: d.staleFlag(ctx)}
	collector := newTraceCollector(ctx, d)
	if found {
		extra.Chain = d.traceSteps(ctx, chainIDs, chainEdges)
		collector.addAll(chainIDs)
		if len(altIDs) > 0 {
			extra.Alt = d.traceSteps(ctx, altIDs, altEdges)
			collector.addAll(altIDs)
		}
	} else {
		collector.addNearest(&extra, fromID, toID)
	}
	return extra, collector.nodes()
}

type traceCollector struct {
	ctx  context.Context
	d    *DB
	seen map[string]bool
	out  []CompactNode
}

func newTraceCollector(ctx context.Context, d *DB) *traceCollector {
	return &traceCollector{ctx: ctx, d: d, seen: map[string]bool{}}
}

func (c *traceCollector) add(id string) {
	if c.seen[id] {
		return
	}
	c.seen[id] = true
	if n, err := c.d.loadNode(c.ctx, id); err == nil {
		c.out = append(c.out, compactNode(n))
	}
}

func (c *traceCollector) addAll(ids []string) {
	for _, id := range ids {
		c.add(id)
	}
}

func (c *traceCollector) addNearest(extra *TraceExtra, fromID, toID string) {
	nearID, dist := c.d.nearestReachable(c.ctx, fromID, toID)
	if nearID == "" {
		return
	}
	c.add(nearID)
	for _, n := range c.out {
		if n.ID == nearID {
			extra.Nearest = &TraceNearest{Node: n, Distance: dist}
		}
	}
}

func (c *traceCollector) nodes() []CompactNode {
	if c.out == nil {
		return []CompactNode{}
	}
	return c.out
}

// directedPath runs BFS over directed calls/references/member edges from
// src; contains hops are allowed only between same-file endpoints (spec
// 4.4). excl skips directed pairs from a first path (k=2 alt). via forces
// the path through a midpoint (concatenated legs).
func (d *DB) directedPath(ctx context.Context, src, dst, via string, excl map[string]bool) ([]string, []Edge, bool) {
	if via != "" && via != src && via != dst {
		leg1, e1, ok1 := d.directedPath(ctx, src, via, "", excl)
		if !ok1 {
			return nil, nil, false
		}
		leg2, e2, ok2 := d.directedPath(ctx, via, dst, "", excl)
		if !ok2 {
			return nil, nil, false
		}
		return append(leg1, leg2[1:]...), append(e1, e2...), true
	}
	if src == dst {
		return []string{src}, nil, true
	}
	prev := map[string]Edge{}
	edgeTo := map[string]Edge{}
	visited := map[string]bool{src: true}
	queue := []string{src}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		rows, err := d.sql.QueryContext(ctx, `
			SELECT src, dst, kind, confidence, weight, candidates, line FROM edges
			WHERE src = ? AND kind IN ('calls','references','member','contains')`, cur)
		if err != nil {
			return nil, nil, false
		}
		var edges []Edge
		for rows.Next() {
			var e Edge
			if err := rows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Confidence, &e.Weight, &e.Candidates, &e.Line); err != nil {
				closeRows(rows)
				return nil, nil, false
			}
			edges = append(edges, e)
		}
		if err := rows.Err(); err != nil {
			closeRows(rows)
			return nil, nil, false
		}
		closeRows(rows)
		sort.Slice(edges, func(i, j int) bool {
			if edges[i].Dst != edges[j].Dst {
				return edges[i].Dst < edges[j].Dst
			}
			return edges[i].Kind < edges[j].Kind
		})
		for _, e := range edges {
			if e.Dst == "" || visited[e.Dst] {
				continue
			}
			if e.Kind == "contains" {
				// Same-file only: compare file paths of both endpoints.
				a, aerr := d.loadNode(ctx, e.Src)
				b, berr := d.loadNode(ctx, e.Dst)
				if aerr != nil || berr != nil || a.Path != b.Path {
					continue
				}
			}
			if excl[e.Src+"|"+e.Dst] {
				continue
			}
			visited[e.Dst] = true
			prev[e.Dst] = e
			edgeTo[e.Dst] = e
			if e.Dst == dst {
				return d.rebuildDirPath(src, dst, prev, edgeTo)
			}
			queue = append(queue, e.Dst)
		}
	}
	return nil, nil, false
}

func (d *DB) rebuildDirPath(src, dst string, prev map[string]Edge, _ map[string]Edge) ([]string, []Edge, bool) {
	var ids []string
	var edges []Edge
	cur := dst
	for cur != src {
		ids = append([]string{cur}, ids...)
		e, ok := prev[cur]
		if !ok {
			return nil, nil, false
		}
		edges = append([]Edge{e}, edges...)
		cur = e.Src
	}
	ids = append([]string{src}, ids...)
	return ids, edges, true
}

// nearestReachable BFSes forward from src over trace edges and returns the
// reachable node minimizing undirected distance to dst (0 = dst itself is
// reachable, which cannot happen here since found=false).
func (d *DB) nearestReachable(ctx context.Context, src, dst string) (string, int) {
	reach, ok := d.forwardReachable(ctx, src)
	if !ok {
		return "", -1
	}
	if _, ok := reach[dst]; ok {
		return dst, reach[dst]
	}
	return d.undirectedNearest(ctx, reach, dst)
}

func (d *DB) forwardReachable(ctx context.Context, src string) (map[string]int, bool) {
	reach := map[string]int{src: 0}
	q := []string{src}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		nxts, ok := d.traceSuccessors(ctx, cur, reach)
		if !ok {
			return nil, false
		}
		for _, nxt := range nxts {
			reach[nxt] = reach[cur] + 1
			q = append(q, nxt)
		}
		if len(reach) > 2000 {
			break
		}
	}
	return reach, true
}

func (d *DB) traceSuccessors(
	ctx context.Context, cur string, reach map[string]int,
) ([]string, bool) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT dst FROM edges WHERE src = ? AND kind IN ('calls','references','member')`, cur)
	if err != nil {
		return nil, false
	}
	defer closeRows(rows)
	var out []string
	for rows.Next() {
		var nxt string
		if scanErr := rows.Scan(&nxt); scanErr != nil {
			return nil, false
		}
		if _, ok := reach[nxt]; !ok {
			out = append(out, nxt)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false
	}
	return out, true
}

type traceDist struct {
	id string
	d  int
}

func (d *DB) undirectedNearest(ctx context.Context, reach map[string]int, dst string) (string, int) {
	seen := map[string]bool{dst: true}
	queue := []traceDist{{dst, 0}}
	best, bestD := "", -1
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if dd, ok := reach[cur.id]; ok {
			if best == "" || cur.d < bestD || (cur.d == bestD && cur.id < best) {
				best, bestD = cur.id, dd
			}
			if cur.d > 0 && bestD >= 0 && cur.d > bestD+2 {
				continue
			}
		}
		if cur.d >= 6 {
			continue
		}
		queue = append(queue, d.undirectedNeighbors(ctx, cur.id, seen, cur.d)...)
	}
	return best, bestD
}

func (d *DB) undirectedNeighbors(
	ctx context.Context, id string, seen map[string]bool, dist int,
) []traceDist {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst FROM edges
		WHERE (src = ? OR dst = ?) AND kind IN ('calls','references','member')`, id, id)
	if err != nil {
		return nil
	}
	defer closeRows(rows)
	var out []traceDist
	for rows.Next() {
		var s, t string
		if scanErr := rows.Scan(&s, &t); scanErr != nil {
			break
		}
		nxt := undirectedOther(s, t, id)
		if nxt == "" || seen[nxt] {
			continue
		}
		seen[nxt] = true
		out = append(out, traceDist{nxt, dist + 1})
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	return out
}

func undirectedOther(s, t, cur string) string {
	if s == cur {
		return t
	}
	return s
}

func (d *DB) traceSteps(ctx context.Context, ids []string, edges []Edge) []TraceStep {
	byPair := map[string]Edge{}
	for _, e := range edges {
		byPair[e.Src+"|"+e.Dst] = e
	}
	out := make([]TraceStep, 0, len(ids))
	for i, id := range ids {
		var cn CompactNode
		if n, err := d.loadNode(ctx, id); err == nil {
			cn = compactNode(n)
		} else {
			cn = CompactNode{ID: id}
		}
		st := TraceStep{Node: cn}
		if i > 0 {
			if e, ok := byPair[ids[i-1]+"|"+id]; ok {
				st.Via = &TraceHop{Kind: e.Kind, Conf: e.Confidence}
			}
		}
		out = append(out, st)
	}
	return out
}
