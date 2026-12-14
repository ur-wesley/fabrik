package trim2

import (
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Stage2FeatureNames are the 40 sequence-, block-, template-, budget-, and
// 2-hop anchor-aware contextual features computed from Stage-1 forest scores
// across the entire context. They enable Stage-2 to propagate relevance across
// code blocks, bridge multi-hop entities/symbols, crush repetitive templates,
// and calibrate probabilities against the document's byte & probability budget. Read-only after init.
//
//nolint:gochecknoglobals // read-only model column table, intentionally package-level.
var Stage2FeatureNames = []string{
	// Core 18 Stage-2 features
	"s1_prob", "s1_raw", "s1_rel_max", "s1_rank", "s1_zscore", "s1_mass_share",
	"s1_ctx_mean", "s1_ctx_max", "s1_ctx_std", "s1_ctx_p90",
	"s1_prev1", "s1_next1", "s1_prev2", "s1_next2",
	"s1_nb3_max", "s1_nb3_mean", "s1_hdr_prob", "s1_block_max",
	// v3 Distribution & budget-quantile features (8)
	"s1_cum_mass_above", "s1_cum_bytes_above", "s1_entropy", "s1_top3_mean",
	"s1_top10_ratio", "s1_p50", "s1_rel_p90", "s1_delta_nbr",
	// v3 Multi-scale spatial & peak proximity features (5)
	"s1_nb7_max", "s1_nb7_mean", "s1_nb15_mean", "s1_dist_to_peak", "s1_dist_to_hot",
	// v3 Hierarchical scope & template-cluster outlier features (5)
	"s1_sec_max", "s1_sec_mean", "s1_block_mean", "s1_tmpl_max", "s1_tmpl_rel_max",
	// v3 2-hop Stage-1 anchor-symbol propagation features (4)
	"s2_hop2_idf_sum", "s2_hop2_norm", "s2_hop2_hits", "s2_hop2_nb3_max",
}

const nStage2Extra = 40
const nStage2Features = nFeatures + nStage2Extra

// BuildStage2Rows augments baseRows with 40 contextual Stage-2 features.
// Prefer BuildStage2RowsWithAux when Stage2Aux from LineFeaturesWithAux is available.
func BuildStage2Rows(lines []string, baseRows [][]float32, raw1 []float64) [][]float32 {
	return BuildStage2RowsWithAux(lines, baseRows, raw1, nil)
}

// stage2AuxData reuses Stage-1's tokenized context when available, otherwise
// derives blank lines, block headers, section ids, and template keys inline.
func stage2AuxData(
	lines []string, baseRows [][]float32, aux *Stage2Aux,
) (blank []bool, headers []int, secID []int, tmplKeys []string) {
	n := len(lines)
	if aux != nil {
		return aux.Blank, aux.Headers, aux.SecID, aux.TmplKeys
	}
	blank = make([]bool, n)
	indent := make([]int, n)
	tmplKeys = make([]string, n)
	secID = make([]int, n)
	curSec := -1
	var tc tmplCache
	for i, line := range lines {
		t := strings.TrimSpace(line)
		blank[i] = t == ""
		indent[i] = indentOf(line)
		body, _ := stripLineNumberInfo(line)
		tb := strings.TrimSpace(body)
		if !blank[i] {
			tmplKeys[i] = tc.template(tb)
		}
		if sectionRow(baseRows, i, tb) {
			curSec = i
		}
		secID[i] = curSec
	}
	headers = blockHeaders(indent, blank)
	return blank, headers, secID, tmplKeys
}

// sectionRow reports whether a row opens a section: from Stage-1 heading
// flags when the base row exists, else from section-prefix/heading heuristics.
func sectionRow(baseRows [][]float32, i int, tb string) bool {
	if i < len(baseRows) && len(baseRows[i]) > fKSection {
		return baseRows[i][fKHeading] == 1 || baseRows[i][fKDiff] == 1 || baseRows[i][fKSection] == 1
	}
	return hasAnyPrefix(tb, sectionPrefixes) || len(tb) < 120 && strings.HasPrefix(tb, "[") && strings.HasSuffix(tb, "]")
}

// computeHop2 propagates Stage-1 anchor-symbol weights two hops: it weights
// rare terms from top-probability lines, then scores every line by overlap.
func computeHop2(
	aux *Stage2Aux, nbOrder []int, n int, p1 []float64, maxP float64, blank []bool,
) (hop2Sum, hop2Hits []float64, hop2Max float64) {
	hop2Sum = make([]float64, n)
	hop2Hits = make([]float64, n)
	if aux == nil || len(aux.DF) == 0 || len(nbOrder) == 0 {
		return hop2Sum, hop2Hits, 0
	}
	anchorK := min(8, max(3, n/25))
	anchorK = min(anchorK, len(nbOrder))
	anchorMinP := 0.15 * maxP
	maxDF := max(3, intToInt32(n/10))
	anchorW := make([]float64, len(aux.DF))
	hasAnchorTerm := false
	for k := range anchorK {
		ai := nbOrder[k]
		if p1[ai] < anchorMinP {
			break
		}
		for _, id := range aux.LineTerms[ai] {
			if !aux.InQuery[id] && aux.DF[id] >= 2 && aux.DF[id] <= maxDF {
				w := p1[ai] * aux.IDF[id]
				if w > anchorW[id] {
					anchorW[id] = w
					hasAnchorTerm = true
				}
			}
		}
	}
	if !hasAnchorTerm {
		return hop2Sum, hop2Hits, 0
	}
	for i := range n {
		if blank[i] {
			continue
		}
		var s, hits float64
		for _, id := range aux.LineTerms[i] {
			if anchorW[id] > 0 {
				s += anchorW[id]
				hits++
			}
		}
		hop2Sum[i] = s
		hop2Hits[i] = hits
		if s > hop2Max {
			hop2Max = s
		}
	}
	return hop2Sum, hop2Hits, hop2Max
}

// BuildStage2RowsWithAux augments baseRows with 40 contextual Stage-2 features
// reusing Stage-1's tokenized terms, templates, sections, and block headers.
func BuildStage2RowsWithAux(lines []string, baseRows [][]float32, raw1 []float64, aux *Stage2Aux) [][]float32 {
	rows, _ := buildStage2Rows(lines, baseRows, raw1, aux, false)
	return rows
}

// buildStage2RowsPooled is BuildStage2RowsWithAux with a pooled row arena, for
// callers that score the matrix and drop it.
func buildStage2RowsPooled(
	lines []string, baseRows [][]float32, raw1 []float64, aux *Stage2Aux,
) ([][]float32, func()) {
	return buildStage2Rows(lines, baseRows, raw1, aux, true)
}

// buildStage2Rows builds the Stage-2 feature matrix. When pooled is true the
// returned release must be called after the matrix is no longer read.
func buildStage2Rows(
	lines []string, baseRows [][]float32, raw1 []float64, aux *Stage2Aux, pooled bool,
) (out [][]float32, release func()) {
	n := len(lines)
	blank, headers, secID, tmplKeys := stage2AuxData(lines, baseRows, aux)
	st := stage2Probabilities(lines, raw1, blank)
	q := stage2Distribution(st.p1, st.nbOrder, lines, st.sumP, st.totBytes)
	ranks := rankFrac(st.p1)
	hotThresh := max(0.25, 0.40*st.maxP)
	ag := stage2BlockAggregates(n, blank, st.p1, headers, secID, tmplKeys, hotThresh)

	// 2-hop Stage-1 anchor-symbol propagation (pure Go O(N), zero extra tokenization!)
	hop2Sum, hop2Hits, hop2Max := computeHop2(aux, st.nbOrder, n, st.p1, st.maxP, blank)
	hop2Norm := make([]float64, n)
	if hop2Max > 0 {
		for i := range n {
			hop2Norm[i] = hop2Sum[i] / hop2Max
		}
	}

	// Prefix sums for O(1) wide-window means (±7, ±15)
	prefP := make([]float64, n+1)
	for i := range n {
		prefP[i+1] = prefP[i] + st.p1[i]
	}

	rctx := &stage2RowCtx{
		n: n, p1: st.p1, ranks: ranks, meanP: st.meanP, stdP: st.stdP, maxP: st.maxP, sumP: st.sumP,
		raw1: raw1, peakIdx: st.peakIdx, headers: headers, secID: secID, tmplKeys: tmplKeys,
		cumMassAbove: q.cumMassAbove, cumBytesAbove: q.cumBytesAbove,
		p90: q.p90, p50: q.p50, top3Mean: q.top3Mean, top10Val: q.top10Val, entropy: q.entropy,
		blockMax: ag.blockMax, blockSum: ag.blockSum, blockCnt: ag.blockCnt,
		secMax: ag.secMax, secSum: ag.secSum, secCnt: ag.secCnt,
		tmplMax: ag.tmplMax, distHot: ag.distHot,
		hop2Sum: hop2Sum, hop2Hits: hop2Hits, hop2Norm: hop2Norm, prefP: prefP,
	}
	var flat []float32
	var handle *[]float32
	out = make([][]float32, n)
	if pooled {
		handle, flat = acquireRowFlat(n * nStage2Features)
	} else {
		flat = make([]float32, n*nStage2Features)
	}
	fillStage2Rows(out, flat, baseRows, rctx, n)
	if pooled {
		release = func() { releaseRowFlat(handle) }
	}
	return out, release
}

// stage2MinRowsPerWorker is the smallest row range worth a worker of its own.
const stage2MinRowsPerWorker = 128

// fillStage2Rows writes the Stage-2 matrix. Every row reads only the shared,
// frozen row context and writes only its own row, so long contexts split over
// workers without changing a single feature value.
func fillStage2Rows(out [][]float32, flat []float32, baseRows [][]float32, rctx *stage2RowCtx, n int) {
	fillRange := func(lo, hi int) {
		for i := lo; i < hi; i++ {
			r := flat[i*nStage2Features : (i+1)*nStage2Features]
			copy(r[:nFeatures], baseRows[i])
			fillStage2Row(r[nFeatures:], i, rctx)
			out[i] = r
		}
	}
	workers := min(runtime.GOMAXPROCS(0), n/stage2MinRowsPerWorker)
	if workers <= 1 {
		fillRange(0, n)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for w := range workers {
		lo := w * chunk
		if lo >= n {
			break
		}
		hi := min(lo+chunk, n)
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			fillRange(lo, hi)
		}(lo, hi)
	}
	wg.Wait()
}

// stage2Stats carries Stage-1 probability statistics.
type stage2Stats struct {
	p1       []float64
	nbOrder  []int
	meanP    float64
	stdP     float64
	maxP     float64
	sumP     float64
	totBytes float64
	peakIdx  int
}

// stage2Probabilities converts raw Stage-1 scores to keep probabilities.
func stage2Probabilities(lines []string, raw1 []float64, blank []bool) stage2Stats {
	n := len(lines)
	var st stage2Stats
	st.p1 = make([]float64, n)
	st.peakIdx = -1
	st.nbOrder = make([]int, 0, n)
	var sumP, sqP, maxP float64
	nbCnt := 0
	for i, line := range lines {
		if blank[i] {
			continue
		}
		pr := 1.0 / (1.0 + exp(-raw1[i]))
		st.p1[i] = pr
		sumP += pr
		sqP += pr * pr
		if pr > maxP || st.peakIdx < 0 {
			maxP = pr
			st.peakIdx = i
		}
		nbCnt++
		st.totBytes += float64(len(strings.TrimSuffix(line, "\r")) + 1)
		st.nbOrder = append(st.nbOrder, i)
	}
	st.sumP = sumP
	st.maxP = maxP
	st.meanP = sumP / float64(max(1, nbCnt))
	st.stdP = math.Sqrt(max(0.0, sqP/float64(max(1, nbCnt))-st.meanP*st.meanP))
	// Sort non-blank lines descending by p1 (deterministic tie-break by index)
	sort.SliceStable(st.nbOrder, func(a, b int) bool { return st.p1[st.nbOrder[a]] > st.p1[st.nbOrder[b]] })
	return st
}

// stage2Quantiles carries distribution quantiles and cumulative shares.
type stage2Quantiles struct {
	cumMassAbove  []float64
	cumBytesAbove []float64
	p90           float64
	p50           float64
	top3Mean      float64
	top10Val      float64
	entropy       float64
}

// stage2Distribution computes quantiles, cumulative shares, and entropy.
func stage2Distribution(
	p1 []float64, nbOrder []int, lines []string, sumP, totBytes float64,
) stage2Quantiles {
	n := len(p1)
	var q stage2Quantiles
	q.cumMassAbove = make([]float64, n)
	q.cumBytesAbove = make([]float64, n)
	if len(nbOrder) == 0 {
		return q
	}
	// nbOrder is descending: index 0 is max, len-1 is min
	m := len(nbOrder)
	q.p90 = p1[nbOrder[int(float64(m-1)*0.10)]]
	q.p50 = p1[nbOrder[m/2]]
	k3 := min(3, m)
	for k := range k3 {
		q.top3Mean += p1[nbOrder[k]]
	}
	q.top3Mean /= float64(k3)
	q.top10Val = p1[nbOrder[min(9, m-1)]]

	// Cumulative probability mass & byte share strictly above each line, plus normalized entropy
	runMass := 0.0
	runBytes := 0.0
	var ent float64
	for k, idx := range nbOrder {
		if k > 0 && p1[idx] == p1[nbOrder[k-1]] {
			q.cumMassAbove[idx] = q.cumMassAbove[nbOrder[k-1]]
			q.cumBytesAbove[idx] = q.cumBytesAbove[nbOrder[k-1]]
		} else {
			q.cumMassAbove[idx] = ratio(runMass, sumP)
			q.cumBytesAbove[idx] = ratio(runBytes, totBytes)
		}
		runMass += p1[idx]
		runBytes += float64(len(strings.TrimSuffix(lines[idx], "\r")) + 1)
		if sumP > 0 && p1[idx] > 0 {
			qq := p1[idx] / sumP
			ent -= qq * math.Log(qq)
		}
	}
	if m > 1 {
		q.entropy = ent / math.Log(float64(m))
	}
	return q
}

// stage2Aggregates carries block/section/template aggregations and hot proximity.
type stage2Aggregates struct {
	blockMax []float64
	blockSum []float64
	blockCnt []int
	secMax   []float64
	secSum   []float64
	secCnt   []int
	tmplMax  map[string]float64
	distHot  []float64
}

// stage2BlockAggregates aggregates Stage-1 probabilities per block, section,
// and template cluster, and measures hot-anchor proximity.
func stage2BlockAggregates(
	n int, blank []bool, p1 []float64, headers, secID []int, tmplKeys []string, hotThresh float64,
) stage2Aggregates {
	var ag stage2Aggregates
	ag.blockMax = make([]float64, n)
	ag.blockSum = make([]float64, n)
	ag.blockCnt = make([]int, n)
	ag.secMax = make([]float64, n)
	ag.secSum = make([]float64, n)
	ag.secCnt = make([]int, n)
	ag.tmplMax = map[string]float64{}
	for i := range n {
		if blank[i] {
			continue
		}
		pr := p1[i]
		if h := headers[i]; h >= 0 {
			if pr > ag.blockMax[h] {
				ag.blockMax[h] = pr
			}
			ag.blockSum[h] += pr
			ag.blockCnt[h]++
		}
		if s := secID[i]; s >= 0 {
			if pr > ag.secMax[s] {
				ag.secMax[s] = pr
			}
			ag.secSum[s] += pr
			ag.secCnt[s]++
		}
		if tk := tmplKeys[i]; tk != "" && pr > ag.tmplMax[tk] {
			ag.tmplMax[tk] = pr
		}
	}
	isHot := make([]bool, n)
	for i := range n {
		if !blank[i] && p1[i] >= hotThresh {
			isHot[i] = true
		}
	}
	ag.distHot = nearestProximity(isHot)
	return ag
}

// stage2RowCtx bundles the per-row inputs for fillStage2Row.
type stage2RowCtx struct {
	tmplMax       map[string]float64
	secID         []int
	tmplKeys      []string
	prefP         []float64
	blockSum      []float64
	hop2Hits      []float64
	hop2Sum       []float64
	p1            []float64
	distHot       []float64
	raw1          []float64
	headers       []int
	hop2Norm      []float64
	cumMassAbove  []float64
	cumBytesAbove []float64
	ranks         []float64
	secCnt        []int
	secSum        []float64
	secMax        []float64
	blockCnt      []int
	blockMax      []float64
	peakIdx       int
	entropy       float64
	top10Val      float64
	top3Mean      float64
	p50           float64
	p90           float64
	n             int
	sumP          float64
	maxP          float64
	stdP          float64
	meanP         float64
}

// fillStage2Row writes the 40 Stage-2 contextual features for line i.
func fillStage2Row(s []float32, i int, c *stage2RowCtx) {
	pr := c.p1[i]
	// Core 18
	s[0] = f(pr)
	s[1] = f(c.raw1[i])
	s[2] = f(ratio(pr, c.maxP))
	s[3] = f(c.ranks[i])
	s[4] = f((pr - c.meanP) / (c.stdP + 0.01))
	s[5] = f(ratio(pr, c.sumP))
	s[6] = f(c.meanP)
	s[7] = f(c.maxP)
	s[8] = f(c.stdP)
	s[9] = f(c.p90)
	var prev1, next1 float64
	if i >= 1 {
		prev1 = c.p1[i-1]
		s[10] = f(prev1)
	}
	if i+1 < c.n {
		next1 = c.p1[i+1]
		s[11] = f(next1)
	}
	if i >= 2 {
		s[12] = f(c.p1[i-2])
	}
	if i+2 < c.n {
		s[13] = f(c.p1[i+2])
	}
	nb3Max, nb3Sum, hop2Nb3Max, cnt3 := stage2Neighborhood(i, c)
	s[14] = f(nb3Max)
	if cnt3 > 0 {
		s[15] = f(nb3Sum / float64(cnt3))
	}
	if h := c.headers[i]; h >= 0 {
		s[16] = f(c.p1[h])
		s[17] = f(c.blockMax[h])
	} else {
		s[17] = f(c.blockMax[i])
	}

	// v3 Distribution & budget-quantile (8: indices 18..25)
	s[18] = f(c.cumMassAbove[i])
	s[19] = f(c.cumBytesAbove[i])
	s[20] = f(c.entropy)
	s[21] = f(c.top3Mean)
	s[22] = f(pr / (c.top10Val + 1e-4))
	s[23] = f(c.p50)
	s[24] = f(pr / (c.p90 + 1e-4))
	s[25] = f(pr - 0.5*(prev1+next1))

	// v3 Multi-scale spatial & peak proximity (5: indices 26..30)
	fillStage2Spatial(s, i, c, pr)

	// v3 Hierarchical scope & template-cluster outlier (5: indices 31..35)
	fillStage2Scope(s, i, c, pr)

	// v3 2-hop Stage-1 anchor-symbol propagation (4: indices 36..39)
	s[36] = f(math.Log1p(c.hop2Sum[i]))
	s[37] = f(c.hop2Norm[i])
	s[38] = f(math.Log1p(c.hop2Hits[i]))
	s[39] = f(hop2Nb3Max)
}

// fillStage2Scope writes the hierarchical scope and template-cluster features.
func fillStage2Scope(s []float32, i int, c *stage2RowCtx, pr float64) {
	if sc := c.secID[i]; sc >= 0 {
		s[31] = f(c.secMax[sc])
		if c.secCnt[sc] > 0 {
			s[32] = f(c.secSum[sc] / float64(c.secCnt[sc]))
		}
	}
	if h := c.headers[i]; h >= 0 && c.blockCnt[h] > 0 {
		s[33] = f(c.blockSum[h] / float64(c.blockCnt[h]))
	} else if c.blockCnt[i] > 0 {
		s[33] = f(c.blockSum[i] / float64(c.blockCnt[i]))
	}
	if tk := c.tmplKeys[i]; tk != "" {
		tm := c.tmplMax[tk]
		s[34] = f(tm)
		s[35] = f(pr / (tm + 1e-4))
	}
}

// stage2Neighborhood measures the ±3 line neighborhood of line i.
func stage2Neighborhood(i int, c *stage2RowCtx) (nb3Max, nb3Sum, hop2Nb3Max float64, cnt3 int) {
	for j := max(0, i-3); j <= min(c.n-1, i+3); j++ {
		if j == i {
			continue
		}
		if c.p1[j] > nb3Max {
			nb3Max = c.p1[j]
		}
		nb3Sum += c.p1[j]
		if c.hop2Norm[j] > hop2Nb3Max {
			hop2Nb3Max = c.hop2Norm[j]
		}
		cnt3++
	}
	return nb3Max, nb3Sum, hop2Nb3Max, cnt3
}

// fillStage2Spatial writes the multi-scale spatial and peak proximity features.
func fillStage2Spatial(s []float32, i int, c *stage2RowCtx, pr float64) {
	lo7, hi7 := max(0, i-7), min(c.n-1, i+7)
	var nb7Max float64
	for j := lo7; j <= hi7; j++ {
		if j != i && c.p1[j] > nb7Max {
			nb7Max = c.p1[j]
		}
	}
	s[26] = f(nb7Max)
	cnt7 := hi7 - lo7
	if cnt7 > 0 {
		s[27] = f((c.prefP[hi7+1] - c.prefP[lo7] - pr) / float64(cnt7))
	}
	lo15, hi15 := max(0, i-15), min(c.n-1, i+15)
	cnt15 := hi15 - lo15
	if cnt15 > 0 {
		s[28] = f((c.prefP[hi15+1] - c.prefP[lo15] - pr) / float64(cnt15))
	}
	if c.peakIdx >= 0 {
		d := i - c.peakIdx
		if d < 0 {
			d = -d
		}
		s[29] = f(1.0 / (1.0 + float64(d)))
	}
	s[30] = f(c.distHot[i])
}
