package trim2

import (
	"math"
	"slices"
	"sort"
	"strings"
)

// computeOutlierThreshold sets the numeric outlier threshold from the median.
func (st *lineFeatureState) computeOutlierThreshold() {
	st.numOutlierThresh = math.Inf(1)
	allNums := st.allNums
	if len(allNums) < 6 {
		return
	}
	slices.Sort(allNums)
	med := allNums[len(allNums)/2]
	p90 := allNums[len(allNums)*9/10]
	if med > 0 && p90 > med*2.5 {
		st.numOutlierThresh = max(med*3.0, p90)
	} else if med >= 0 {
		st.numOutlierThresh = max(med*5.0, 400.0)
	}
}

// computeTemplateRuns records contiguous template run lengths.
func (st *lineFeatureState) computeTemplateRuns() {
	n := st.n
	st.tmplRunLen = make([]int, n)
	for i := 0; i < n; {
		j := i + 1
		for j < n && st.tmplKeys[j] == st.tmplKeys[i] {
			j++
		}
		runLen := j - i
		for k := i; k < j; k++ {
			st.tmplRunLen[k] = runLen
		}
		i = j
	}
}

// writePositionFeatures writes the position/shape/size row features.
func (st *lineFeatureState) writePositionFeatures(i int, line string) {
	r := st.rows[i]
	n := st.n
	lineNoCR := strings.TrimSuffix(line, "\r")
	if n > 1 {
		r[fPosRel] = f(float64(i) / float64(n-1))
	}
	r[fPosHead] = f(math.Log1p(float64(i)))
	r[fPosTail] = f(math.Log1p(float64(n - 1 - i)))
	r[fNLines] = f(math.Log1p(float64(n)))
	r[fCtxChars] = f(math.Log1p(float64(st.normCtxLen)))
	r[fLenChars] = f(math.Log1p(float64(len(lineNoCR))))
	r[fLenWords] = f(math.Log1p(float64(countFields(lineNoCR))))
	r[fCtxLenRatio] = f(float64(len(lineNoCR)) / (st.meanLineLen + 1.0))

	alnum, upper, digit, punct, total := charMixFull(st.trimmedLines[i])
	if total > 0 {
		r[fAlnumFrac] = f(alnum / total)
		r[fUpperFrac] = f(upper / total)
		r[fDigitFrac] = f(digit / total)
		r[fLinePunctFrac] = f(punct / total)
	}
	r[fIndent] = f(math.Log1p(float64(st.indent[i])))
	if p := st.prevNB[i]; p >= 0 && !st.blank[i] {
		r[fIndentDelta] = f(float64(st.indent[i] - st.indent[p]))
	}
	if nx := st.nextNB[i]; nx >= 0 && !st.blank[i] && st.indent[nx] > st.indent[i] {
		r[fBlockStart] = 1
	}
	r[fQWords] = f(math.Log1p(float64(len(st.qWords))))
	r[fQTerms] = f(math.Log1p(float64(len(st.qTerms))))
	r[fQFound] = f(ratio(float64(st.found), float64(len(st.qTerms))))
	r[fCtxBm25Max] = f(st.bmMax)

	r[fTailCompoundHits] = f(st.tailHitsOf(i))
	r[fExactCaseHits] = f(st.caseHitsOf(i))
	r[fPathBasenameHit] = f(st.baseHitOf(i))
	r[fIdentDensity] = f(identifierDensity(line))
	r[fRareTermCnt] = f(math.Log1p(st.rareCntOf(i)))
}

// tailHitsOf counts tail compound hits on line i.
func (st *lineFeatureState) tailHitsOf(i int) float64 {
	var tailHits float64
	for _, c := range st.tailCompounds {
		if strings.Contains(st.lowerLines[i], c) {
			tailHits++
		}
	}
	return tailHits
}

// caseHitsOf counts exact-case symbol hits on line i.
func (st *lineFeatureState) caseHitsOf(i int) float64 {
	var caseHits float64
	for _, s := range st.caseSyms {
		if strings.Contains(st.lines[i], s) {
			caseHits++
		}
	}
	return caseHits
}

// baseHitOf reports whether a query basename occurs on line i.
func (st *lineFeatureState) baseHitOf(i int) float64 {
	for _, bn := range st.qBasenames {
		if strings.Contains(st.lowerLines[i], bn) {
			return 1
		}
	}
	return 0
}

// rareCntOf counts rare indexed terms on line i.
func (st *lineFeatureState) rareCntOf(i int) float64 {
	var rareCnt float64
	for _, id := range st.lineTerms[i] {
		if st.df[id] <= 2 {
			rareCnt++
		}
	}
	return rareCnt
}

// computeContextScalars folds the per-line sums into context fingerprints.
func (st *lineFeatureState) computeContextScalars() {
	nbF := float64(max(1, st.nonBlankCount))
	st.bmMean = st.bmSum / nbF
	bmVar := max(0.0, st.bmSqSum/nbF-st.bmMean*st.bmMean)
	st.bmStd = math.Sqrt(bmVar)
	st.subBmMean = st.subBmSum / nbF
	subBmVar := max(0.0, st.subBmSqSum/nbF-st.subBmMean*st.subBmMean)
	st.subBmStd = math.Sqrt(subBmVar)
	st.ctxSubBmGini = st.subBMMax / (st.subBmMean + 0.1)
	st.covMean = st.covSum / nbF
	covVar := max(0.0, st.covSqSum/nbF-st.covMean*st.covMean)
	st.covStd = math.Sqrt(covVar)

	st.ctxDupFrac = float64(st.tallies.dup) / nbF
	st.ctxTmplRatio = float64(len(st.tmplCount)) / nbF
	st.ctxCodeFrac = float64(st.tallies.code) / nbF
	st.ctxDiffFrac = float64(st.tallies.diff) / nbF
	st.ctxJsonFrac = float64(st.tallies.json) / nbF
	st.ctxErrorFrac = float64(st.tallies.err) / nbF
	st.ctxGrepFrac = float64(st.tallies.grep) / nbF
	st.ctxHasGutter = float64(st.gutterCount) / nbF
	st.ctxMeanLen = math.Log1p(st.meanLineLen)
	st.ctxBm25Gini = st.bmMax / (st.bmMean + 0.1)
}

// buildParagraphMax records each paragraph's peak cover score per line.
func (st *lineFeatureState) buildParagraphMax() {
	n := st.n
	st.paraMax = make([]float64, n)
	for i := 0; i < n; {
		j := i
		best := 0.0
		for j < n && !st.blank[j] {
			best = max(best, st.cover[j])
			j++
		}
		for k := i; k < j; k++ {
			st.paraMax[k] = best
		}
		i = max(j, i+1)
	}
}

// rankLines sorts line indices by cover and BM25.
func (st *lineFeatureState) rankLines() {
	n := st.n
	st.byCover = make([]int, n)
	st.byBM = make([]int, n)
	for i := range n {
		st.byCover[i] = i
		st.byBM[i] = i
	}
	sort.SliceStable(st.byCover, func(a, b int) bool { return st.cover[st.byCover[a]] > st.cover[st.byCover[b]] })
	sort.SliceStable(st.byBM, func(a, b int) bool { return st.bm[st.byBM[a]] > st.bm[st.byBM[b]] })
}

// buildCompoundHops collects second-hop compounds from the top-3 cover lines.
func (st *lineFeatureState) buildCompoundHops() {
	inCompounds := map[string]bool{}
	for _, c := range st.compounds {
		inCompounds[c] = true
	}
	for _, i := range st.byCover[:min(3, st.n)] {
		if st.cover[i] == 0 {
			break
		}
		for _, c := range compoundTerms(st.lines[i]) {
			if !inCompounds[c] && len(st.hops) < maxCompounds {
				inCompounds[c] = true
				st.hops = append(st.hops, c)
			}
		}
	}
}

// buildDistances measures proximity to error, top-BM25, and diff lines.
func (st *lineFeatureState) buildDistances() {
	st.distErr = nearestProximity(st.isErrOrFrame)
	st.distTopBM = nearestProximity(st.isTopBM)
	st.distDiff = nearestProximity(st.isDiffChg)
}

// aggregateBlocks groups lines by enclosing header.
func (st *lineFeatureState) aggregateBlocks() {
	n := st.n
	st.blockBMMax = make([]float64, n)
	st.blockSubBMMax = make([]float64, n)
	st.blockErr = make([]bool, n)
	st.blockCnt = make([]int, n)
	st.blockLast = make([]int, n)
	st.indentDepth = make([]int, n)
	for i := range n {
		st.blockLast[i] = i
		if h := st.headers[i]; h >= 0 {
			st.indentDepth[i] = st.indentDepth[h] + 1
			st.blockCnt[h]++
			st.blockLast[h] = i
			v := ratio(st.bm[i], st.bmMax)
			if v > st.blockBMMax[h] {
				st.blockBMMax[h] = v
			}
			sv := ratio(st.subBM[i], st.subBMMax)
			if sv > st.blockSubBMMax[h] {
				st.blockSubBMMax[h] = sv
			}
			if st.isErrOrFrame[i] {
				st.blockErr[h] = true
			}
		}
	}
}

// aggregateSections groups lines by heading/diff/section markers.
func (st *lineFeatureState) aggregateSections() {
	n := st.n
	st.secID = make([]int, n)
	st.secBM = make([]float64, n)
	st.secCnt = make([]int, n)
	st.secLast = make([]int, n)
	curSec := -1
	for i := range n {
		if st.rows[i][fKHeading] == 1 || st.rows[i][fKDiff] == 1 || st.rows[i][fKSection] == 1 {
			curSec = i
		}
		st.secID[i] = curSec
		if curSec >= 0 {
			st.secCnt[curSec]++
			st.secLast[curSec] = i
			v := ratio(st.bm[i], st.bmMax)
			if v > st.secBM[curSec] {
				st.secBM[curSec] = v
			}
		}
	}
}

// finalizeFingerprints writes context fingerprint and section features.
func (st *lineFeatureState) finalizeFingerprints() {
	heading := -1
	for i := range st.lines {
		r := st.rows[i]
		// Context fingerprints
		r[fCtxDupFrac] = f(st.ctxDupFrac)
		r[fCtxTmplRatio] = f(st.ctxTmplRatio)
		r[fCtxCodeFrac] = f(st.ctxCodeFrac)
		r[fCtxDiffFrac] = f(st.ctxDiffFrac)
		r[fCtxJsonFrac] = f(st.ctxJsonFrac)
		r[fCtxErrorFrac] = f(st.ctxErrorFrac)
		r[fCtxGrepFrac] = f(st.ctxGrepFrac)
		r[fCtxHasGutter] = f(st.ctxHasGutter)
		r[fCtxMeanLen] = f(st.ctxMeanLen)
		r[fCtxBm25Std] = f(st.bmStd)
		r[fCtxBm25Gini] = f(st.ctxBm25Gini)
		r[fCtxCoverMax] = f(st.covMaxAll)

		// Within-context z-scores & v3 sub-BM25 / structural scope
		r[fBm25Zscore] = f((st.bm[i] - st.bmMean) / (st.bmStd + 0.01))
		r[fSubBm25Zscore] = f((st.subBM[i] - st.subBmMean) / (st.subBmStd + 0.01))
		r[fCtxSubBm25Gini] = f(st.ctxSubBmGini)
		r[fCoverZscore] = f((st.cover[i] - st.covMean) / (st.covStd + 0.01))
		r[fIndentDepth] = f(math.Log1p(float64(st.indentDepth[i])))

		r[fParaCoverMax] = f(st.paraMax[i])
		if heading >= 0 {
			r[fSecCover] = f(st.cover[heading])
		}
		if st.rows[i][fKHeading] == 1 {
			heading = i
		}
	}
}

// finalizeScope writes block and section scope features.
func (st *lineFeatureState) finalizeScope() {
	for i := range st.lines {
		r := st.rows[i]
		if h := st.headers[i]; h >= 0 {
			r[fBlockBm25Max] = f(st.blockBMMax[h])
			r[fSubBlockBm25Max] = f(st.blockSubBMMax[h])
			r[fBlockSizeRel] = f(float64(st.blockCnt[h]) / float64(max(1, st.n)))
			if span := st.blockLast[h] - h; span > 0 {
				r[fPosInBlock] = f(float64(i-h) / float64(span))
			}
			if st.blockErr[h] {
				r[fBlockErrorAny] = 1
			}
		} else {
			r[fBlockBm25Max] = f(st.blockBMMax[i])
			r[fSubBlockBm25Max] = f(st.blockSubBMMax[i])
			r[fBlockSizeRel] = f(float64(st.blockCnt[i]) / float64(max(1, st.n)))
			if st.blockErr[i] {
				r[fBlockErrorAny] = 1
			}
		}
		if s := st.secID[i]; s >= 0 {
			r[fSecBm25Max] = f(st.secBM[s])
			r[fSecSizeRel] = f(float64(st.secCnt[s]) / float64(max(1, st.n)))
			if span := st.secLast[s] - s; span > 0 {
				r[fPosInSec] = f(float64(i-s) / float64(span))
			}
		}
	}
}

// finalizeNeighborhood writes rank, header, and window features.
func (st *lineFeatureState) finalizeNeighborhood() {
	n := st.n
	bmRank := rankFrac(st.bm)
	subBmRank := rankFrac(st.subBM)
	covRank := rankFrac(st.cover)
	for i := range st.lines {
		r := st.rows[i]
		r[fBm25Rank] = f(bmRank[i])
		r[fSubBm25Rank] = f(subBmRank[i])
		r[fCoverRank] = f(covRank[i])
		if h := st.headers[i]; h >= 0 {
			r[fHeaderDist] = f(math.Log1p(float64(i - h)))
			r[fHeaderBm25] = f(ratio(st.bm[h], st.bmMax))
			r[fSubHeaderBm25] = f(ratio(st.subBM[h], st.subBMMax))
			r[fHeaderCover] = f(st.cover[h])
		}
		st.writeWindowFeatures(i, r)
		st.writeWideWindowFeatures(i, r)
		if i > 0 {
			r[fPrevBm25] = f(ratio(st.bm[i-1], st.bmMax))
			if st.blank[i-1] {
				r[fPrevBlank] = 1
			}
		}
		if i+1 < n {
			r[fNextBm25] = f(ratio(st.bm[i+1], st.bmMax))
			if st.blank[i+1] {
				r[fNextBlank] = 1
			}
		}
	}
}

// writeWindowFeatures writes the ±2 BM25/cover window sums.
func (st *lineFeatureState) writeWindowFeatures(i int, r []float32) {
	n := st.n
	var winBM, winCov float64
	for j := max(0, i-2); j <= min(n-1, i+2); j++ {
		winBM += ratio(st.bm[j], st.bmMax)
		winCov += st.cover[j]
	}
	r[fBm25WinSum] = f(winBM)
	r[fCoverWinSum] = f(winCov)
	var nbMax, nbSum, subNbMax, covNb, compNb float64
	cnt := 0
	for j := max(0, i-neighbourSpan); j <= min(n-1, i+neighbourSpan); j++ {
		if j == i {
			continue
		}
		v := ratio(st.bm[j], st.bmMax)
		nbMax = max(nbMax, v)
		nbSum += v
		subNbMax = max(subNbMax, ratio(st.subBM[j], st.subBMMax))
		covNb = max(covNb, st.cover[j])
		cnt++
	}
	for j := max(0, i-compoundSpan); j <= min(n-1, i+compoundSpan); j++ {
		if j != i {
			compNb = max(compNb, st.compound[j])
		}
	}
	r[fNbBm25Max] = f(nbMax)
	r[fSubNbBm25Max] = f(subNbMax)
	if cnt > 0 {
		r[fNbBm25Mean] = f(nbSum / float64(cnt))
	}
	r[fNbCoverMax] = f(covNb)
	r[fNbCompoundMax] = f(compNb)
}

// writeWideWindowFeatures writes the ±wideSpan window means and error counts.
func (st *lineFeatureState) writeWideWindowFeatures(i int, r []float32) {
	n := st.n
	var nb5Sum, nb5Err float64
	cnt5 := 0
	for j := max(0, i-wideSpan); j <= min(n-1, i+wideSpan); j++ {
		if j == i {
			continue
		}
		nb5Sum += ratio(st.bm[j], st.bmMax)
		if st.isErrOrFrame[j] {
			nb5Err++
		}
		cnt5++
	}
	if cnt5 > 0 {
		r[fNb5Bm25Mean] = f(nb5Sum / float64(cnt5))
	}
	r[fNb5ErrorCnt] = f(math.Log1p(nb5Err))
}

func nearestProximity(flags []bool) []float64 {
	n := len(flags)
	dist := make([]int, n)
	const inf = 1 << 28
	last := -inf
	for i := range n {
		if flags[i] {
			last = i
		}
		dist[i] = i - last
	}
	last = inf
	for i := n - 1; i >= 0; i-- {
		if flags[i] {
			last = i
		}
		if d := last - i; d < dist[i] {
			dist[i] = d
		}
	}
	out := make([]float64, n)
	for i, d := range dist {
		if d < inf/2 {
			out[i] = 1.0 / (1.0 + float64(d))
		}
	}
	return out
}

func rankFrac(v []float64) []float64 {
	order := make([]int, len(v))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return v[order[a]] > v[order[b]] })
	out := make([]float64, len(v))
	greater := 0
	for k, i := range order {
		if k > 0 && v[i] < v[order[k-1]] {
			greater = k
		}
		out[i] = float64(greater) / float64(max(1, len(v)))
	}
	return out
}

func nonBlankNeighbours(blank []bool) (prev, next []int) {
	prev, next = make([]int, len(blank)), make([]int, len(blank))
	last := -1
	for i := range blank {
		prev[i] = last
		if !blank[i] {
			last = i
		}
	}
	last = -1
	for i := len(blank) - 1; i >= 0; i-- {
		next[i] = last
		if !blank[i] {
			last = i
		}
	}
	return prev, next
}

func blockHeaders(indent []int, blank []bool) []int {
	out := make([]int, len(indent))
	var stack []int
	for i := range indent {
		out[i] = -1
		if blank[i] {
			continue
		}
		for len(stack) > 0 && indent[stack[len(stack)-1]] >= indent[i] {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			out[i] = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	return out
}
