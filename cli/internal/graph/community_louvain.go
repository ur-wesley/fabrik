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

type louvainState struct { //nolint:govet // fieldalignment: sweep-order grouping reads better than packing.
	cg   communityGraph
	part []int
	in   []float64
	tot  []float64
	nbrs [][]int
	wts  [][]float64
	loop []float64
	deg  []float64
	m2   float64
}

// newLouvainState flattens the string-keyed graph into dense int ids so a
// sweep touches index slices instead of nested maps.
func newLouvainState(cg communityGraph, index map[string]int) *louvainState {
	n := len(cg.ids)
	st := &louvainState{
		cg:   cg,
		part: make([]int, n), in: make([]float64, n), tot: make([]float64, n),
		nbrs: make([][]int, n), wts: make([][]float64, n),
		loop: make([]float64, n), deg: make([]float64, n), m2: 2 * cg.m,
	}
	for i, id := range cg.ids {
		st.part[i] = i
		st.loop[i] = cg.loop[id]
		st.deg[i] = cg.deg[id]
		st.in[i] = cg.loop[id]
		st.tot[i] = cg.deg[id]
	}
	type nbr struct {
		idx int
		w   float64
	}
	for i, id := range cg.ids {
		nb := cg.adj[id]
		if len(nb) == 0 {
			continue
		}
		row := make([]nbr, 0, len(nb))
		for v, w := range nb {
			j, ok := index[v]
			if !ok {
				continue
			}
			row = append(row, nbr{idx: j, w: w})
		}
		sort.Slice(row, func(a, b int) bool { return row[a].idx < row[b].idx })
		st.nbrs[i] = make([]int, len(row))
		st.wts[i] = make([]float64, len(row))
		for k, e := range row {
			st.nbrs[i][k] = e.idx
			st.wts[i][k] = e.w
		}
	}
	return st
}

// louvainPartition runs deterministic single-level Louvain (Blondel form).
func louvainPartition(cg communityGraph) map[string]int {
	part := make(map[string]int, len(cg.ids))
	index := make(map[string]int, len(cg.ids))
	for i, id := range cg.ids {
		part[id] = i
		index[id] = i
	}
	if cg.m <= 0 {
		return part
	}
	st := newLouvainState(cg, index)
	for pass := 0; pass < communityMaxPasses; pass++ {
		if !st.sweep() {
			break
		}
	}
	for i, id := range cg.ids {
		part[id] = st.part[i]
	}
	return part
}

// sweep runs one deterministic pass over ids order. Neighbour community
// weights are accumulated in a single O(deg) adjacency walk (kinByComm)
// instead of a full adjacency scan per candidate community.
func (st *louvainState) sweep() bool {
	moved := false
	kin := make(map[int]float64)
	for i := range st.cg.ids {
		cur := st.part[i]
		ki := st.deg[i]
		for c := range kin {
			delete(kin, c)
		}
		nbrs := st.nbrs[i]
		wts := st.wts[i]
		for k, j := range nbrs {
			kin[st.part[j]] += wts[k]
		}
		kinCur := kin[cur]
		st.in[cur] -= kinCur + st.loop[i]
		st.tot[cur] -= ki
		best := st.bestMove(cur, ki, kin)
		st.part[i] = best
		st.in[best] += kin[best] + st.loop[i]
		st.tot[best] += ki
		if best != cur {
			moved = true
		}
	}
	return moved
}

func (st *louvainState) bestMove(cur int, ki float64, kin map[int]float64) int {
	cands := make([]int, 0, len(kin)+1)
	cands = append(cands, cur)
	for c := range kin {
		if c != cur {
			cands = append(cands, c)
		}
	}
	sort.Ints(cands)
	best := cur
	bestGain := insertGain(kin[cur], st.in[cur], st.tot[cur], ki, st.m2)
	for _, c := range cands {
		if c == cur {
			continue
		}
		if g := insertGain(kin[c], st.in[c], st.tot[c], ki, st.m2); g > bestGain {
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
