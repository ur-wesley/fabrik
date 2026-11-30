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
	fromID, err := d.resolveSymbolBest(ctx, from)
	if err != nil {
		return TraceResult{}, err
	}
	toID, err := d.resolveSymbolBest(ctx, to)
	if err != nil {
		return TraceResult{}, err
	}

	viaID := ""
	if via != "" {
		viaID, err = d.resolveSymbolBest(ctx, via)
		if err != nil {
			return TraceResult{}, err
		}
	}

	chainIDs, chainEdges, found := d.directedPath(ctx, fromID, toID, viaID, nil)
	var altIDs []string
	var altEdges []Edge
	if found && via == "" {
		// k=2: exclude first-path interior edges, find an alternative.
		excl := map[string]bool{}
		for i := 0; i+1 < len(chainIDs); i++ {
			excl[chainIDs[i]+"|"+chainIDs[i+1]] = true
		}
		altIDs, altEdges, _ = d.directedPath(ctx, fromID, toID, "", excl)
	}

	extra := TraceExtra{Found: found, StaleWarn: d.staleFlag(ctx)}
	var outNodes []CompactNode
	seen := map[string]bool{}
	addNode := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if n, err := d.loadNode(ctx, id); err == nil {
			outNodes = append(outNodes, compactNode(n))
		}
	}
	if found {
		extra.Chain = d.traceSteps(ctx, chainIDs, chainEdges)
		for _, id := range chainIDs {
			addNode(id)
		}
		if len(altIDs) > 0 {
			extra.Alt = d.traceSteps(ctx, altIDs, altEdges)
			for _, id := range altIDs {
				addNode(id)
			}
		}
	} else {
		nearID, dist := d.nearestReachable(ctx, fromID, toID)
		if nearID != "" {
			addNode(nearID)
			var nn CompactNode
			for _, n := range outNodes {
				if n.ID == nearID {
					nn = n
				}
			}
			extra.Nearest = &TraceNearest{Node: nn, Distance: dist}
		}
	}
	if outNodes == nil {
		outNodes = []CompactNode{}
	}
	var envEdges []Edge
	if found {
		envEdges = append(envEdges, chainEdges...)
		envEdges = append(envEdges, altEdges...)
	}

	res := TraceResult{
		Nodes: outNodes,
		Edges: edgeTuples(envEdges),
		Extra: extra,
		Budget: TrimBudget{Asked: budget, UsedEst: len(outNodes) * 16, Trimmed: false},
	}
	d.logRead(ctx, "trace", from+" -> "+to, sinceMS(start), len(outNodes))
	return res, nil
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
	type state struct {
		id   string
		path []string
	}
	prev := map[string]Edge{}
	edgeTo := map[string]Edge{}
	visited := map[string]bool{src: true}
	queue := []string{src}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		var curPath, curFile string
		if n, err := d.loadNode(ctx, cur); err == nil {
			curPath = n.Path
			_ = curFile
		}
		_ = curPath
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
				rows.Close()
				return nil, nil, false
			}
			edges = append(edges, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, false
		}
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
		_ = state{}
	}
	return nil, nil, false
}

func (d *DB) rebuildDirPath(src, dst string, prev map[string]Edge, edgeTo map[string]Edge) ([]string, []Edge, bool) {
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
	_ = edgeTo
	return ids, edges, true
}

// nearestReachable BFSes forward from src over trace edges and returns the
// reachable node minimizing undirected distance to dst (0 = dst itself is
// reachable, which cannot happen here since found=false).
func (d *DB) nearestReachable(ctx context.Context, src, dst string) (string, int) {
	// Forward reachable set from src.
	reach := map[string]int{src: 0}
	q := []string{src}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		rows, err := d.sql.QueryContext(ctx, `
			SELECT dst FROM edges WHERE src = ? AND kind IN ('calls','references','member')`, cur)
		if err != nil {
			return "", -1
		}
		for rows.Next() {
			var nxt string
			if err := rows.Scan(&nxt); err != nil {
				rows.Close()
				return "", -1
			}
			if _, ok := reach[nxt]; !ok {
				reach[nxt] = reach[cur] + 1
				q = append(q, nxt)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return "", -1
		}
		if len(reach) > 2000 {
			break
		}
	}
	// Undirected distance from each reachable node to dst.
	type nd struct {
		id string
		d  int
	}
	seen := map[string]bool{dst: true}
	queue := []nd{{dst, 0}}
	best, bestD := "", -1
	if _, ok := reach[dst]; ok {
		return dst, reach[dst]
	}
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
		rows, err := d.sql.QueryContext(ctx, `
			SELECT src, dst FROM edges
			WHERE (src = ? OR dst = ?) AND kind IN ('calls','references','member')`, cur.id, cur.id)
		if err != nil {
			break
		}
		for rows.Next() {
			var s, t string
			if err := rows.Scan(&s, &t); err != nil {
				rows.Close()
				break
			}
			nxt := s
			if nxt == cur.id {
				nxt = t
			}
			if nxt == "" || seen[nxt] {
				continue
			}
			seen[nxt] = true
			queue = append(queue, nd{nxt, cur.d + 1})
		}
		rows.Close()
	}
	return best, bestD
}

func (d *DB) traceSteps(ctx context.Context, ids []string, edges []Edge) []TraceStep {
	byPair := map[string]Edge{}
	for _, e := range edges {
		byPair[e.Src+"|"+e.Dst] = e
	}
	var out []TraceStep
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
