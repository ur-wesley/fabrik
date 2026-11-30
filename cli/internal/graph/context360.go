package graph

import (
	"context"
	"sort"
	"time"
)

// Context360 implements `graph context360 <symbol>` (spec 4.2, replaces
// context/explain): the symbol row + file siblings + callers/callees top-10 +
// file imports + community + processes + routes. Depth-1 only.
func (d *DB) Context360(ctx context.Context, symbol string, opts ReadOpts) (C360Result, error) {
	start := time.Now()
	budget, maxNodes := NormReadOpts(opts.Budget, opts.Nodes)
	if err := d.requireIndexed(ctx); err != nil {
		return C360Result{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return C360Result{}, err
	}
	sid, err := d.resolveSymbolID(ctx, symbol)
	if err != nil {
		return C360Result{}, err
	}
	node, err := d.loadNode(ctx, sid)
	if err != nil {
		return C360Result{}, err
	}
	extra, allEdges, err := d.loadContext360Extra(ctx, sid, node)
	if err != nil {
		return C360Result{}, err
	}
	outNodes, trimBudget := d.trimContext360Nodes(ctx, sid, node, extra, budget, maxNodes)
	outEdges := filterContext360Edges(allEdges, outNodes)
	if opts.Snip {
		extra.Snippets = d.collectSnippets(ctx, outNodes)
	}
	extra.StaleWarn = d.staleFlag(ctx)
	res := C360Result{
		Symbol: node,
		Nodes:  outNodes,
		Edges:  edgeTuples(outEdges),
		Extra:  extra,
		Budget: trimBudget,
	}
	d.logRead(ctx, "context360", symbol, sinceMS(start), len(outNodes))
	return res, nil
}

func (d *DB) loadContext360Extra(ctx context.Context, sid string, node Node) (C360Extra, []Edge, error) {
	extra := C360Extra{Processes: []C360Process{}, Routes: []C360Route{}}
	sibs, err := d.loadContext360Siblings(ctx, sid, node.Path)
	if err != nil {
		return extra, nil, err
	}
	extra.File = sibs
	callers, callees, allEdges, err := d.loadContext360Adj(ctx, sid)
	if err != nil {
		return extra, nil, err
	}
	extra.Callers = callers
	extra.Callees = callees
	extra.Imports = d.loadContext360Imports(ctx, node.Path)
	extra.Community = d.communityInfo(ctx, node.Community)
	extra.Processes = append(extra.Processes, d.procsForNode(ctx, sid)...)
	extra.Routes = d.loadContext360Routes(ctx, sid)
	return extra, allEdges, nil
}

func (d *DB) loadContext360Siblings(ctx context.Context, sid, path string) ([]CompactNode, error) {
	srows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, path, line, signature FROM nodes
		WHERE path = ? AND kind != 'file' ORDER BY id`, path)
	if err != nil {
		return nil, err
	}
	defer closeRows(srows)
	sibs := []CompactNode{}
	for srows.Next() {
		var cn CompactNode
		var sig string
		if err := srows.Scan(&cn.ID, &cn.Kind, &cn.Path, &cn.Line, &sig); err != nil {
			return nil, err
		}
		cn.Sig = truncSig(sig)
		if cn.ID != sid {
			sibs = append(sibs, cn)
		}
	}
	return sibs, srows.Err()
}

type context360Adj struct {
	e  Edge
	pr float64
}

func (d *DB) loadContext360Adj(
	ctx context.Context, sid string,
) (callers, callees []CompactNode, allEdges []Edge, err error) {
	erows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence, weight, candidates, line FROM edges
		WHERE src = ? OR dst = ?`, sid, sid)
	if err != nil {
		return nil, nil, nil, err
	}
	defer closeRows(erows)
	var callerAdj, calleeAdj []context360Adj
	for erows.Next() {
		var e Edge
		if err := erows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Confidence, &e.Weight, &e.Candidates, &e.Line); err != nil {
			return nil, nil, nil, err
		}
		allEdges = append(allEdges, e)
		other := context360OtherNode(sid, e)
		if other == "" {
			continue
		}
		pr, _, _ := d.nodePR(ctx, other)
		if e.Dst == sid {
			callerAdj = append(callerAdj, context360Adj{e, pr})
		} else {
			calleeAdj = append(calleeAdj, context360Adj{e, pr})
		}
	}
	if err := erows.Err(); err != nil {
		return nil, nil, nil, err
	}
	sortContext360Adj(callerAdj, true)
	sortContext360Adj(calleeAdj, false)
	return d.compactAdjNodes(ctx, callerAdj, true), d.compactAdjNodes(ctx, calleeAdj, false), allEdges, nil
}

func context360OtherNode(sid string, e Edge) string {
	if e.Dst == sid && e.Src != "" {
		return e.Src
	}
	if e.Src == sid && e.Dst != "" {
		switch e.Kind {
		case "calls", "references", "member":
			return e.Dst
		}
	}
	return ""
}

func sortContext360Adj(items []context360Adj, isCaller bool) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].pr != items[j].pr {
			return items[i].pr > items[j].pr
		}
		if isCaller {
			return items[i].e.Src < items[j].e.Src
		}
		return items[i].e.Dst < items[j].e.Dst
	})
}

func (d *DB) compactAdjNodes(ctx context.Context, adj []context360Adj, isCaller bool) []CompactNode {
	if len(adj) > 10 {
		adj = adj[:10]
	}
	out := []CompactNode{}
	for _, a := range adj {
		id := a.e.Dst
		if isCaller {
			id = a.e.Src
		}
		if n, err := d.loadNode(ctx, id); err == nil {
			out = append(out, compactNode(n))
		}
	}
	return out
}

func (d *DB) loadContext360Imports(ctx context.Context, path string) []string {
	imports := []string{}
	irows, err := d.sql.QueryContext(ctx, `
		SELECT dst FROM edges WHERE src = ? AND kind = 'imports' ORDER BY dst`, "file:"+path)
	if err != nil {
		return imports
	}
	defer closeRows(irows)
	for irows.Next() {
		var dst string
		if err := irows.Scan(&dst); err != nil {
			break
		}
		imports = append(imports, dst)
	}
	if err := irows.Err(); err != nil {
		return imports
	}
	return imports
}

func (d *DB) loadContext360Routes(ctx context.Context, sid string) []C360Route {
	routes := []C360Route{}
	rrows, err := d.sql.QueryContext(ctx, `
		SELECT method, path_pattern, framework FROM routes WHERE handler_id = ?
		ORDER BY path_pattern, method`, sid)
	if err != nil {
		return routes
	}
	defer closeRows(rrows)
	for rrows.Next() {
		var r C360Route
		if err := rrows.Scan(&r.Method, &r.Pattern, &r.Framework); err != nil {
			break
		}
		routes = append(routes, r)
	}
	if err := rrows.Err(); err != nil {
		return routes
	}
	return routes
}

func (d *DB) trimContext360Nodes(
	ctx context.Context, sid string, node Node, extra C360Extra, budget, maxNodes int,
) ([]CompactNode, TrimBudget) {
	type candRow struct {
		n     CompactNode
		score float64
		depth int
	}
	prOf := func(id string) float64 {
		pr, _, _ := d.nodePR(ctx, id)
		return pr
	}
	rows := []candRow{{compactNode(node), 1e18, 0}}
	for _, group := range [][]CompactNode{extra.File, extra.Callers, extra.Callees} {
		for _, cn := range group {
			rows = append(rows, candRow{cn, prOf(cn.ID), 1})
		}
	}
	tn := make([]TrimNode, len(rows))
	for i, r := range rows {
		tn[i] = TrimNode{ID: r.n.ID, Bytes: len(r.n.Sig) + 64, Score: r.score, Depth: r.depth}
	}
	kept, trimBudget := TrimNodes(tn, budget, maxNodes)
	keep := map[string]bool{sid: true}
	for _, k := range kept {
		keep[k.ID] = true
	}
	seen := map[string]bool{}
	var outNodes []CompactNode
	for _, r := range rows {
		if keep[r.n.ID] && !seen[r.n.ID] {
			seen[r.n.ID] = true
			outNodes = append(outNodes, r.n)
		}
	}
	sort.Slice(outNodes, func(i, j int) bool {
		if outNodes[i].ID == sid {
			return true
		}
		if outNodes[j].ID == sid {
			return false
		}
		return outNodes[i].ID < outNodes[j].ID
	})
	return outNodes, trimBudget
}

func filterContext360Edges(allEdges []Edge, outNodes []CompactNode) []Edge {
	keepSet := make(map[string]bool, len(outNodes))
	for _, n := range outNodes {
		keepSet[n.ID] = true
	}
	var outEdges []Edge
	for _, e := range allEdges {
		if keepSet[e.Src] && (e.Dst == "" || keepSet[e.Dst]) {
			outEdges = append(outEdges, e)
		}
	}
	sort.Slice(outEdges, func(i, j int) bool {
		if outEdges[i].Src != outEdges[j].Src {
			return outEdges[i].Src < outEdges[j].Src
		}
		if outEdges[i].Dst != outEdges[j].Dst {
			return outEdges[i].Dst < outEdges[j].Dst
		}
		return outEdges[i].Kind < outEdges[j].Kind
	})
	return outEdges
}

func (d *DB) collectSnippets(ctx context.Context, outNodes []CompactNode) map[string]string {
	snips := map[string]string{}
	for _, n := range outNodes {
		if s := d.snippetForNode(ctx, n.ID); s != "" {
			snips[n.ID] = s
		}
	}
	return snips
}
