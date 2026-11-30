package graph

import (
	"sort"
	"strconv"
)

// communityMaxPasses bounds Louvain sweeps (spec 3.4: max 50 passes,
// deterministic node order).
const communityMaxPasses = 50

type communityGraph struct {
	adj  map[string]map[string]float64
	loop map[string]float64
	deg  map[string]float64
	ids  []string
	m    float64
}

func newCommunityGraph(ids []string) communityGraph {
	return communityGraph{
		ids:  ids,
		adj:  map[string]map[string]float64{},
		loop: map[string]float64{},
		deg:  map[string]float64{},
	}
}

func (g *communityGraph) addEdge(u, v string, w float64) {
	if u == v {
		g.loop[u] += w
		g.deg[u] += 2 * w
		g.m += w
		return
	}
	if g.adj[u] == nil {
		g.adj[u] = map[string]float64{}
	}
	if g.adj[v] == nil {
		g.adj[v] = map[string]float64{}
	}
	g.adj[u][v] += w
	g.adj[v][u] += w
	g.deg[u] += w
	g.deg[v] += w
	g.m += w
}

type louvainState struct {
	part map[string]int
	in   map[int]float64
	tot  map[int]float64
	cg   communityGraph
	m2   float64
}

func (ls *louvainState) kinTo(id string, c int) float64 {
	s := 0.0
	for v, w := range ls.cg.adj[id] {
		if ls.part[v] == c {
			s += w
		}
	}
	return s
}

// louvainPartition runs deterministic single-level Louvain (Blondel form).
func louvainPartition(cg communityGraph) map[string]int {
	part := make(map[string]int, len(cg.ids))
	for i, id := range cg.ids {
		part[id] = i
	}
	if cg.m <= 0 {
		return part
	}
	tot := map[int]float64{}
	in := map[int]float64{}
	for i, id := range cg.ids {
		tot[i] = cg.deg[id]
		in[i] = cg.loop[id]
	}
	ls := &louvainState{cg: cg, part: part, in: in, tot: tot, m2: 2 * cg.m}
	for pass := 0; pass < communityMaxPasses; pass++ {
		if !ls.sweep() {
			break
		}
	}
	return part
}

func (ls *louvainState) sweep() bool {
	moved := false
	for _, id := range ls.cg.ids {
		cur := ls.part[id]
		ki := ls.cg.deg[id]
		kinCur := ls.kinTo(id, cur)
		ls.in[cur] -= kinCur + ls.cg.loop[id]
		ls.tot[cur] -= ki
		best := ls.bestMove(id, cur, ki, kinCur)
		ls.part[id] = best
		if best == cur {
			ls.in[cur] += kinCur + ls.cg.loop[id]
		} else {
			ls.in[best] += ls.kinTo(id, best) + ls.cg.loop[id]
			moved = true
		}
		ls.tot[best] += ki
	}
	return moved
}

func (ls *louvainState) bestMove(id string, cur int, ki, kinCur float64) int {
	candSet := map[int]bool{cur: true}
	for v := range ls.cg.adj[id] {
		candSet[ls.part[v]] = true
	}
	cands := make([]int, 0, len(candSet))
	for c := range candSet {
		cands = append(cands, c)
	}
	sort.Ints(cands)
	best := cur
	bestGain := insertGain(kinCur, ls.in[cur], ls.tot[cur], ki, ls.m2)
	for _, c := range cands {
		if c == cur {
			continue
		}
		if g := insertGain(ls.kinTo(id, c), ls.in[c], ls.tot[c], ki, ls.m2); g > bestGain {
			bestGain = g
			best = c
		}
	}
	return best
}

// insertGain is the modularity delta of inserting an isolated node.
func insertGain(kin, inC, totC, ki, m2 float64) float64 {
	return (inC+kin)/m2 - (totC+ki)*(totC+ki)/(m2*m2) -
		(inC/m2 - totC*totC/(m2*m2) - ki*ki/(m2*m2))
}

// splitOversize re-runs Louvain on the induced subgraph of any community
// holding more than 25% of all symbols.
func splitOversize(part map[string]int, cg communityGraph, isSymbol map[string]bool, totalSymbols int) map[string]int {
	if totalSymbols <= 0 {
		return part
	}
	order, next := sortedCommunityGroups(part)
	out := make(map[string]int, len(part))
	for id, c := range part {
		out[id] = c
	}
	for _, members := range order {
		if !exceedsSplitCap(members, isSymbol, totalSymbols) {
			continue
		}
		subCG := inducedCommunityGraph(members, cg)
		sub := louvainPartition(subCG)
		subGroups := map[int][]string{}
		for _, u := range members {
			subGroups[sub[u]] = append(subGroups[sub[u]], u)
		}
		if len(subGroups) < 2 {
			continue
		}
		next = adoptSubGroups(out, subGroups, next)
	}
	return out
}

func sortedCommunityGroups(part map[string]int) ([][]string, int) {
	groups := map[int][]string{}
	next := 0
	for id, c := range part {
		groups[c] = append(groups[c], id)
		if c >= next {
			next = c + 1
		}
	}
	order := make([][]string, 0, len(groups))
	for _, members := range groups {
		sort.Strings(members)
		order = append(order, members)
	}
	sort.Slice(order, func(i, j int) bool { return order[i][0] < order[j][0] })
	return order, next
}

func exceedsSplitCap(members []string, isSymbol map[string]bool, totalSymbols int) bool {
	if len(members) < 2 {
		return false
	}
	syms := 0
	for _, u := range members {
		if isSymbol[u] {
			syms++
		}
	}
	return syms*4 > totalSymbols
}

func inducedCommunityGraph(members []string, cg communityGraph) communityGraph {
	inSet := make(map[string]bool, len(members))
	for _, u := range members {
		inSet[u] = true
	}
	sub := newCommunityGraph(members)
	for _, u := range members {
		if cg.loop[u] > 0 {
			sub.addEdge(u, u, cg.loop[u])
		}
		for v, w := range cg.adj[u] {
			if !inSet[v] || v <= u {
				continue
			}
			sub.addEdge(u, v, w)
		}
	}
	return sub
}

func adoptSubGroups(out map[string]int, subGroups map[int][]string, next int) int {
	keys := make([]int, 0, len(subGroups))
	for k := range subGroups {
		sort.Strings(subGroups[k])
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return subGroups[keys[i]][0] < subGroups[keys[j]][0]
	})
	for _, k := range keys {
		for _, u := range subGroups[k] {
			out[u] = next
		}
		next++
	}
	return next
}

func louvainMultilevel(cg communityGraph) map[string]int {
	part := louvainPartition(cg)
	if cg.m <= 0 {
		return part
	}
	for round := 0; round < 6; round++ {
		before := len(distinctCommunities(part))
		part = louvainCoarsenOnce(cg, part)
		after := len(distinctCommunities(part))
		if after >= before {
			break
		}
	}
	return part
}

func distinctCommunities(part map[string]int) map[int]bool {
	out := map[int]bool{}
	for _, c := range part {
		out[c] = true
	}
	return out
}

func louvainCoarsenOnce(cg communityGraph, part map[string]int) map[string]int {
	groups := map[int][]string{}
	for _, id := range cg.ids {
		groups[part[id]] = append(groups[part[id]], id)
	}
	commIDs := make([]int, 0, len(groups))
	for c := range groups {
		commIDs = append(commIDs, c)
	}
	sort.Ints(commIDs)
	if len(commIDs) < 2 {
		return part
	}
	superIDs := make([]string, len(commIDs))
	for i, c := range commIDs {
		superIDs[i] = fmtComm(c)
	}
	super := newCommunityGraph(superIDs)
	for ci, members := range groups {
		su := fmtComm(ci)
		for _, u := range members {
			if cg.loop[u] > 0 {
				super.addEdge(su, su, cg.loop[u])
			}
			for v, w := range cg.adj[u] {
				cv := part[v]
				if cv <= ci {
					if cv == ci && v > u {
						super.addEdge(su, su, w)
					}
					continue
				}
				super.addEdge(su, fmtComm(cv), w)
			}
		}
	}
	superPart := louvainPartition(super)
	out := make(map[string]int, len(part))
	for _, id := range cg.ids {
		out[id] = superPart[fmtComm(part[id])]
	}
	return renumberPart(out)
}

func fmtComm(c int) string {
	return "comm:" + strconv.Itoa(c)
}

func renumberPart(part map[string]int) map[string]int {
	var keys []int
	seen := map[int]bool{}
	for _, c := range part {
		if !seen[c] {
			seen[c] = true
			keys = append(keys, c)
		}
	}
	sort.Ints(keys)
	remap := map[int]int{}
	for i, c := range keys {
		remap[c] = i
	}
	out := make(map[string]int, len(part))
	for id, c := range part {
		out[id] = remap[c]
	}
	return out
}
