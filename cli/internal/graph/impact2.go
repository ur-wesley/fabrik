package graph

import (
	"context"
	"sort"
	"time"
)

type impactVisit struct {
	via   string
	depth int
	amb   bool
}

// Impact implements `graph impact <symbol> [--depth 3]` (spec 4.3):
// reverse-call BFS grouped by depth.
func (d *DB) Impact(ctx context.Context, symbol string, depth int, opts ReadOpts) (ImpactResult, error) {
	start := time.Now()
	budget, maxNodes := NormReadOpts(opts.Budget, opts.Nodes)
	if depth <= 0 {
		depth = 3
	}
	if depth > 10 {
		depth = 10
	}
	if err := d.requireIndexed(ctx); err != nil {
		return ImpactResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return ImpactResult{}, err
	}
	sid, err := d.resolveSymbolID(ctx, symbol)
	if err != nil {
		return ImpactResult{}, err
	}
	seen, byDepth, err := d.impactReverseBFS(ctx, sid, depth)
	if err != nil {
		return ImpactResult{}, err
	}
	depthBlocks, viaHub, trimCands, outNodes := d.buildImpactBlocks(ctx, sid, seen, byDepth)
	keptNodes, trimBudget, recount := trimImpactBlocks(depthBlocks, trimCands, outNodes, budget, maxNodes)
	edgeList, err := d.edgesAmong(ctx, impactEdgeNodeIDs(sid, keptNodes))
	if err != nil {
		return ImpactResult{}, err
	}
	res := ImpactResult{
		Symbol: sid,
		Total:  recount,
		Nodes:  keptNodes,
		Edges:  edgeTuples(edgeList),
		Extra:  ImpactExtra{Depths: depthBlocks, ViaHub: viaHub, StaleWarn: d.staleFlag(ctx)},
		Budget: trimBudget,
	}
	d.logRead(ctx, "impact", symbol, sinceMS(start), recount)
	return res, nil
}

func (d *DB) impactReverseBFS(
	ctx context.Context, sid string, depth int,
) (map[string]*impactVisit, map[int][]string, error) {
	seen := map[string]*impactVisit{sid: {depth: 0}}
	byDepth := map[int][]string{}
	frontier := []string{sid}
	for dep := 1; dep <= depth; dep++ {
		var next []string
		for _, id := range frontier {
			rows, err := d.sql.QueryContext(ctx, `
				SELECT src, kind, confidence FROM edges
				WHERE dst = ? AND kind IN ('calls','references','member')`, id)
			if err != nil {
				return nil, nil, err
			}
			for rows.Next() {
				var src, kind, conf string
				if err := rows.Scan(&src, &kind, &conf); err != nil {
					closeRows(rows)
					return nil, nil, err
				}
				if src == "" {
					continue
				}
				amb := conf == "ambiguous" || seen[id].amb
				if v, ok := seen[src]; ok {
					if dep < v.depth {
						v.depth, v.amb = dep, amb
						byDepth[dep] = append(byDepth[dep], src)
						next = append(next, src)
					} else if v.amb && !amb && dep == v.depth {
						v.amb = false
					}
					continue
				}
				seen[src] = &impactVisit{depth: dep, amb: amb, via: kind}
				byDepth[dep] = append(byDepth[dep], src)
				next = append(next, src)
			}
			if err := rows.Err(); err != nil {
				closeRows(rows)
				return nil, nil, err
			}
			closeRows(rows)
		}
		frontier = next
		if len(frontier) == 0 {
			break
		}
	}
	return seen, byDepth, nil
}

func (d *DB) buildImpactBlocks(
	ctx context.Context, sid string, seen map[string]*impactVisit, byDepth map[int][]string,
) ([]ImpactDepth, []ImpactNode, []TrimNode, []CompactNode) {
	_, rootGod, _ := d.nodePR(ctx, sid)
	depths := make([]int, 0, len(byDepth))
	for dep := range byDepth {
		depths = append(depths, dep)
	}
	sort.Ints(depths)
	depthBlocks := make([]ImpactDepth, 0, len(depths))
	viaHub := []ImpactNode{}
	var outNodes []CompactNode
	var trimCands []TrimNode
	for _, dep := range depths {
		ids := byDepth[dep]
		sort.Strings(ids)
		var block []ImpactNode
		for _, id := range ids {
			n, err := d.loadNode(ctx, id)
			if err != nil {
				continue
			}
			pr, god, _ := d.nodePR(ctx, id)
			in := ImpactNode{ID: n.ID, Kind: n.Kind, Path: n.Path, Line: n.Line, Sig: truncSig(n.Signature), PR: round3(pr)}
			if seen[id].amb {
				in.Amb = 1
			}
			if god == 1 && rootGod != 1 {
				viaHub = append(viaHub, in)
				continue
			}
			block = append(block, in)
			trimCands = append(trimCands, TrimNode{ID: id, Bytes: len(n.Signature) + 64, Score: pr, Depth: dep})
			outNodes = append(outNodes, compactNode(n))
		}
		depthBlocks = append(depthBlocks, ImpactDepth{Depth: dep, Nodes: block})
	}
	sort.Slice(viaHub, func(i, j int) bool { return viaHub[i].ID < viaHub[j].ID })
	return depthBlocks, viaHub, trimCands, outNodes
}

func trimImpactBlocks(
	depthBlocks []ImpactDepth, trimCands []TrimNode, outNodes []CompactNode, budget, maxNodes int,
) ([]CompactNode, TrimBudget, int) {
	kept, trimBudget := TrimNodes(trimCands, budget, maxNodes)
	keep := make(map[string]bool, len(kept))
	for _, k := range kept {
		keep[k.ID] = true
	}
	var keptNodes []CompactNode
	for _, n := range outNodes {
		if keep[n.ID] {
			keptNodes = append(keptNodes, n)
		}
	}
	recount := 0
	for i := range depthBlocks {
		nb := []ImpactNode{}
		for _, n := range depthBlocks[i].Nodes {
			if keep[n.ID] {
				nb = append(nb, n)
			}
		}
		depthBlocks[i].Nodes = nb
		depthBlocks[i].Count = len(nb)
		recount += len(nb)
	}
	return keptNodes, trimBudget, recount
}

func impactEdgeNodeIDs(sid string, keptNodes []CompactNode) []string {
	keepSet := map[string]bool{sid: true}
	for _, n := range keptNodes {
		keepSet[n.ID] = true
	}
	ids := make([]string, 0, len(keepSet))
	for id := range keepSet {
		ids = append(ids, id)
	}
	return ids
}
