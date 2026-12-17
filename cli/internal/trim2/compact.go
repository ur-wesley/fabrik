package trim2

import (
	"math"
	"slices"
	"sync"
)

// compactNode is one split of a context-specialised forest. It packs a split
// into 16 bytes so a tree walk touches four nodes per cache line:
//
//   - child[0] is taken when row[feature] <= threshold (the model's left),
//   - child[1] is taken when row[feature] > threshold (the model's right).
//
// A terminal node (a collapsed leaf) carries terminalFeature, points child[0]
// at itself, sets threshold to +Inf so the walk always takes child[0], and
// stores the index of its leaf value in child[1].
type compactNode struct {
	child     [2]int32
	threshold float32
	feature   uint8
}

// terminalFeature marks a collapsed-leaf node. Model feature indexes are far
// below it (nStage2Features is well under 200), and specialisation refuses a
// forest whose widest feature could reach it.
const terminalFeature = 255

// compactTree is one rooted tree inside a compactForest. depth is the number of
// split decisions every row takes; rows that reach a leaf earlier spin on that
// leaf's terminal node, so the inner loop has a fixed, branch-free trip count.
type compactTree struct {
	root  int32
	depth int32
}

// compactForest is a forest specialised against one call's context-constant
// features. Splits on a feature that is identical for every scored row are
// resolved once at build time, which collapses most of the ensemble; leaves
// stay in m.roots order so the per-row sum is bit-identical to raw.
type compactForest struct {
	trees  []compactTree
	nodes  []compactNode
	leaves []float64
}

const (
	// rowSlots is the padded width of one packed evaluation row. It is a power
	// of two above nStage2Features, so a uint8 feature index is provably in
	// range and the compiler drops every row bounds check in the tree walk.
	rowSlots = 256
	// compactTile is how many rows one pass over a tree keeps packed and hot.
	// 16 rows of 256 float32 fit one 16 KiB tile, small enough to stay in L1d
	// next to the nodes of the tree being walked.
	compactTile = 16
	// compactCacheWays is how many specialised forests one Forest keeps for
	// repeated contexts (multi-turn tool-result history, re-scored payloads).
	compactCacheWays = 2
)

// compactPool recycles the packed-row scratch buffer; a tree pass over a tile
// reads the rows many times, so they are copied once into a flat, padded
// buffer instead of following one indirection per node visit.
//
//nolint:gochecknoglobals // buffer pool like sync.Pool users in stdlib.
var compactPool = sync.Pool{New: func() any { return new([compactTile * rowSlots]float32) }}

// compactEntry is one cached specialisation: the exact constant vector it was
// built from, plus the collapsed forest. The vector fully determines the
// collapse, so an equal vector always yields the same forest.
type compactEntry struct {
	consts []float32
	mask   []bool
	cf     *compactForest
}

// constantFeatures finds the feature columns that carry the same float32 value
// on every row that will actually be walked (non-blank and wide enough for the
// forest's widest feature). It returns ok=false when no such column exists, so
// the caller can skip specialisation.
func (m *forest) constantFeatures(rows [][]float32, blank []bool) (consts []float32, isConst []bool, ok bool) {
	cand := m.cand
	if len(cand) == 0 {
		return nil, nil, false
	}
	maxFeature := int(m.maxFeature)
	consts = make([]float32, m.width)
	isConst = make([]bool, m.width)
	first := -1
	alive := 0
	for i := range rows {
		if blank[i] || len(rows[i]) <= maxFeature {
			continue
		}
		row := rows[i]
		if first < 0 {
			first = i
			alive = len(cand)
			for _, f := range cand {
				consts[f] = row[f]
				isConst[f] = true
			}
			continue
		}
		for _, f := range cand {
			if isConst[f] && row[f] != consts[f] {
				isConst[f] = false
				alive--
			}
		}
		if alive == 0 {
			return consts, isConst, false
		}
	}
	if first < 0 {
		return nil, nil, false
	}
	return consts, isConst, true
}

// prepare specialises m against the context-constant columns of rows. It
// returns nil when the generic walk should be used instead: a feature index
// that does not fit the packed row, no trees, no constant column, or a collapse
// too shallow to repay the build.
func (m *forest) prepare(rows [][]float32, blank []bool) *compactForest {
	if int(m.maxFeature) >= terminalFeature || len(m.roots) == 0 || len(rows) < 16 {
		return nil
	}
	consts, isConst, ok := m.constantFeatures(rows, blank)
	if !ok {
		return nil
	}
	if cf := m.cached(consts, isConst); cf != nil {
		return cf
	}
	cf := m.compact(consts, isConst)
	// A collapse that strips less than a quarter of the nodes does not repay
	// the build, so keep the plain walker for that payload.
	if len(cf.nodes)*4 > len(m.nodes)*3 {
		return nil
	}
	m.remember(consts, isConst, cf)
	return cf
}

// cached returns a specialisation built from the same constant vector, if one
// is still resident.
func (m *forest) cached(consts []float32, mask []bool) *compactForest {
	m.cacheMu.RLock()
	defer m.cacheMu.RUnlock()
	for i := range m.cache {
		e := &m.cache[i]
		if e.cf != nil && slices.Equal(e.consts, consts) && slices.Equal(e.mask, mask) {
			return e.cf
		}
	}
	return nil
}

// remember stores a specialisation in the small ring cache.
func (m *forest) remember(consts []float32, mask []bool, cf *compactForest) {
	m.cacheMu.Lock()
	defer m.cacheMu.Unlock()
	e := &m.cache[m.cacheNext]
	m.cacheNext = (m.cacheNext + 1) % compactCacheWays
	e.consts = consts
	e.mask = mask
	e.cf = cf
}

// compact builds the specialised forest. Every original node is visited once;
// nodes whose split feature is context-constant are resolved immediately and
// never enter the specialised tree.
func (m *forest) compact(consts []float32, isConst []bool) *compactForest {
	cf := &compactForest{
		trees:  make([]compactTree, len(m.roots)),
		nodes:  make([]compactNode, 0, len(m.nodes)),
		leaves: make([]float64, 0, len(m.leaf)),
	}
	for t, root := range m.roots {
		r, d := cf.buildTree(m, root, consts, isConst)
		cf.trees[t] = compactTree{root: r, depth: d}
	}
	return cf
}

// buildTree appends the specialised form of one original subtree and returns
// its compact node index and split depth.
//
//nolint:gosec // G115: forest node/leaf/feature counts are bounded before compacting.
func (cf *compactForest) buildTree(m *forest, orig int32, consts []float32, isConst []bool) (int32, int32) {
	if orig < 0 {
		idx := int32(len(cf.nodes))
		leafIdx := int32(len(cf.leaves))
		cf.leaves = append(cf.leaves, m.leaf[^orig])
		cf.nodes = append(cf.nodes, compactNode{
			child:     [2]int32{idx, leafIdx},
			threshold: float32(math.Inf(1)),
			feature:   terminalFeature,
		})
		return idx, 0
	}
	nd := &m.nodes[orig]
	if isConst[nd.feature] {
		// The column is identical for every row this call scores, so the
		// split decides the same way for all of them: resolve it once.
		if consts[nd.feature] <= nd.threshold {
			return cf.buildTree(m, nd.left, consts, isConst)
		}
		return cf.buildTree(m, nd.right, consts, isConst)
	}
	idx := int32(len(cf.nodes))
	cf.nodes = append(cf.nodes, compactNode{})
	l, dl := cf.buildTree(m, nd.left, consts, isConst)
	r, dr := cf.buildTree(m, nd.right, consts, isConst)
	cf.nodes[idx] = compactNode{child: [2]int32{l, r}, threshold: nd.threshold, feature: uint8(nd.feature)}
	return idx, 1 + max(dl, dr)
}

// evalRows scores rows with cf when specialisation succeeded, else with the
// generic walker.
func (m *forest) evalRows(cf *compactForest, rows [][]float32, blank []bool, out []float64, sigmoid bool) {
	if cf != nil {
		m.evalCompact(cf, rows, blank, out, sigmoid)
		return
	}
	m.evalGeneric(rows, blank, out, sigmoid)
}

// evalCompact writes the score of every scorable row in rows into out using the
// specialised forest. Rows are copied once per tile into a padded scratch
// buffer, then every tree walks the tile's rows eight at a time so the eight
// independent decision chains keep the dependent node loads of one row
// overlapping with the next row's. Leaves still accumulate in m.roots order, so
// out is bit-identical to raw.
func (m *forest) evalCompact(cf *compactForest, rows [][]float32, blank []bool, out []float64, sigmoid bool) {
	n := len(out)
	if n == 0 {
		return
	}
	maxFeature := int(m.maxFeature)
	buf := compactPool.Get().(*[compactTile * rowSlots]float32)
	defer compactPool.Put(buf)
	packed := buf[:]
	nodes, trees, leaves := cf.nodes, cf.trees, cf.leaves
	var (
		idx  [compactTile]int
		sums [compactTile]float64
	)
	for base := 0; base < n; base += compactTile {
		end := min(base+compactTile, n)
		cnt := 0
		for i := base; i < end; i++ {
			if blank[i] {
				continue
			}
			row := rows[i]
			if len(row) <= maxFeature {
				out[i] = 0
				continue
			}
			idx[cnt] = i
			copy(packed[cnt*rowSlots:(cnt+1)*rowSlots], row)
			sums[cnt] = 0
			cnt++
		}
		if cnt == 0 {
			continue
		}
		evalCoverTree(nodes, trees, leaves, packed, cnt, sums[:])
		for k := 0; k < cnt; k++ {
			i := idx[k]
			if sigmoid {
				out[i] = 1 / (1 + exp(-sums[k]))
			} else {
				out[i] = sums[k]
			}
		}
	}
}

// evalCoverTree walks every tree of a specialised forest over one packed tile.
// packed holds cnt rows of rowSlots floats each; sums[k] accumulates the tile's
// k-th row in m.roots order.
func evalCoverTree(
	nodes []compactNode, trees []compactTree, leaves []float64,
	packed []float32, cnt int, sums []float64,
) {
	for t := range trees {
		root, depth := trees[t].root, int(trees[t].depth)
		k := 0
		for ; k+8 <= cnt; k += 8 {
			p := packed[k*rowSlots : (k+8)*rowSlots]
			i0, i1, i2, i3 := root, root, root, root
			i4, i5, i6, i7 := root, root, root, root
			for s := 0; s < depth; s++ {
				n0 := &nodes[i0]
				var g0 int32
				if p[n0.feature] > n0.threshold {
					g0 = 1
				}
				i0 = n0.child[g0]

				n1 := &nodes[i1]
				var g1 int32
				if p[int(n1.feature)+rowSlots] > n1.threshold {
					g1 = 1
				}
				i1 = n1.child[g1]

				n2 := &nodes[i2]
				var g2 int32
				if p[int(n2.feature)+2*rowSlots] > n2.threshold {
					g2 = 1
				}
				i2 = n2.child[g2]

				n3 := &nodes[i3]
				var g3 int32
				if p[int(n3.feature)+3*rowSlots] > n3.threshold {
					g3 = 1
				}
				i3 = n3.child[g3]

				n4 := &nodes[i4]
				var g4 int32
				if p[int(n4.feature)+4*rowSlots] > n4.threshold {
					g4 = 1
				}
				i4 = n4.child[g4]

				n5 := &nodes[i5]
				var g5 int32
				if p[int(n5.feature)+5*rowSlots] > n5.threshold {
					g5 = 1
				}
				i5 = n5.child[g5]

				n6 := &nodes[i6]
				var g6 int32
				if p[int(n6.feature)+6*rowSlots] > n6.threshold {
					g6 = 1
				}
				i6 = n6.child[g6]

				n7 := &nodes[i7]
				var g7 int32
				if p[int(n7.feature)+7*rowSlots] > n7.threshold {
					g7 = 1
				}
				i7 = n7.child[g7]

				// A terminal node always sends its row back to itself, so once
				// all eight rows sit on terminal nodes the rest of the tree's
				// depth cannot change any of them.
				if (n0.feature & n1.feature & n2.feature & n3.feature &
					n4.feature & n5.feature & n6.feature & n7.feature) == terminalFeature {
					break
				}
			}
			sums[k+0] += leaves[nodes[i0].child[1]]
			sums[k+1] += leaves[nodes[i1].child[1]]
			sums[k+2] += leaves[nodes[i2].child[1]]
			sums[k+3] += leaves[nodes[i3].child[1]]
			sums[k+4] += leaves[nodes[i4].child[1]]
			sums[k+5] += leaves[nodes[i5].child[1]]
			sums[k+6] += leaves[nodes[i6].child[1]]
			sums[k+7] += leaves[nodes[i7].child[1]]
		}
		for ; k < cnt; k++ {
			p := packed[k*rowSlots : (k+1)*rowSlots]
			i0 := root
			for s := 0; s < depth; s++ {
				i0 = stepCompact(nodes, p, i0, 0)
			}
			sums[k] += leaves[nodes[i0].child[1]]
		}
	}
}

// stepCompact takes one split decision for a row packed at offset off inside p.
// A terminal node always sends the walk to child[0], which is itself, so a row
// that already reached its leaf simply keeps returning that leaf's node.
func stepCompact(nodes []compactNode, p []float32, i int32, off int) int32 {
	nd := &nodes[i]
	g := 0
	if p[int(nd.feature)+off] > nd.threshold {
		g = 1
	}
	return nd.child[g]
}
