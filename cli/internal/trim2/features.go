package trim2

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// intToInt32 converts n to int32, saturating at the int32 bounds. Term and
// line counts always fit in practice, but the saturation keeps gosec G115
// quiet without sprinkling bounds checks at every conversion site.
func intToInt32(n int) int32 {
	switch {
	case n > 1<<31-1:
		return 1<<31 - 1
	case n < -(1 << 31):
		return -(1 << 31)
	default:
		return int32(n)
	}
}

// lineKindTallies accumulates per-line kind counts for context fingerprints.
type lineKindTallies struct {
	dup, code, diff, json, err, grep int
}

// tally folds one non-blank line's kind flags into the running counts and
// marks error/frame lines for proximity features.
func (k *lineKindTallies) tally(
	r []float32, bodyLower, trimmed string, dupCount map[string]int,
	diffAdd, diffDel, retCtrl, impDecl, closePunct bool, isErrOrFrame []bool, i int,
) {
	if dupCount[trimmed] > 1 {
		k.dup++
	}
	if r[fKSignature] == 1 || retCtrl || impDecl || closePunct || strings.ContainsAny(bodyLower, "{};") {
		k.code++
	}
	if r[fKDiff] == 1 || diffAdd || diffDel {
		k.diff++
	}
	if r[fKJsonkey] == 1 {
		k.json++
	}
	if r[fKError] == 1 || r[fKFrame] == 1 {
		k.err++
		isErrOrFrame[i] = true
	}
	if r[fKPathline] == 1 {
		k.grep++
	}
}

// FeatureNames lists the per-line features in the order LineFeatures writes
// them. The embedded model expects this exact column order. Read-only after init.
//
//nolint:gochecknoglobals // read-only model column table, intentionally package-level.
var FeatureNames = []string{
	// Original 67 trim-1 features
	"bm25", "bm25_norm", "bm25_rank", "bm25_win_sum", "cover_win_sum", "bm25_tail_norm",
	"cover", "cover_idf", "cover_n", "cover_maxidf", "cover_rank", "cover_tail",
	"compound_hits", "compound_maxlen", "bigram_hits", "trigram_hits",
	"idf_mean", "idf_max", "uniq_frac",
	"k_error", "k_test", "k_path", "k_pathline", "k_heading", "k_diff", "k_section",
	"k_signature", "k_jsonkey", "k_separator", "k_frame", "k_kv", "k_bullet",
	"dup", "tmpl", "tmpl_first",
	"pos_rel", "pos_head", "pos_tail", "n_lines", "ctx_chars",
	"len_chars", "len_words", "alnum_frac", "upper_frac", "digit_frac",
	"indent", "indent_delta", "block_start", "header_dist", "header_bm25", "header_cover",
	"nb_bm25_max", "nb_bm25_mean", "nb_cover_max", "nb_compound_max", "prev_bm25", "next_bm25",
	"prev_blank", "next_blank",
	"q_words", "q_terms", "q_found", "ctx_bm25_max",
	"para_cover_max", "sec_cover", "prf_cover", "prf_compound",
	// trim-2 Group A: Context-level fingerprints (12)
	"ctx_dup_frac", "ctx_tmpl_ratio", "ctx_code_frac", "ctx_diff_frac",
	"ctx_json_frac", "ctx_error_frac", "ctx_has_gutter", "ctx_mean_len",
	"ctx_bm25_std", "ctx_bm25_gini", "ctx_cover_max", "ctx_len_ratio",
	// trim-2 Group B: Coding-agent semantic & anomaly line kinds (10)
	"k_diff_add", "k_diff_del", "k_return_ctrl", "k_import_decl",
	"k_comment", "k_noise_log", "k_close_punct", "k_url_sha",
	"k_num_outlier", "k_ansi_ctrl",
	// trim-2 Group C: Template & repetition dynamics (4)
	"tmpl_rarity", "tmpl_last", "dup_first", "tmpl_run_len",
	// trim-2 Group D: High-precision query, tool-call & symbol matching (8)
	"bm25_zscore", "cover_zscore", "tail_compound_hits", "exact_case_hits",
	"path_basename_hit", "ident_density", "rare_term_cnt", "line_punct_frac",
	// trim-2 Group E: Multi-scale spatial, block & error-anchored 2-hop proximity (10)
	"dist_to_error", "dist_to_top_bm25", "dist_to_diff_chg", "block_bm25_max",
	"block_error_any", "sec_bm25_max", "nb5_bm25_mean", "nb5_error_cnt",
	"prf_error_cover", "prf_bm25_cover",
	// trim-2 v3 Group F: Sub-identifier (camelCase/snake_case) BM25 channel (8)
	"sub_bm25", "sub_bm25_norm", "sub_bm25_rank", "sub_bm25_zscore",
	"sub_bm25_tail_norm", "sub_header_bm25", "sub_nb_bm25_max", "sub_block_bm25_max",
	// trim-2 v3 Group G: Structural scope, byte economy & fuzzy stem matching (9)
	"line_byte_share", "block_size_rel", "sec_size_rel", "pos_in_block",
	"pos_in_sec", "indent_depth", "has_query_path_dir", "q_trigram_sim", "ctx_sub_bm25_gini",
	// trim-2 v4 Group H: Sole-witness protection, control-flow guards & waste detection (6)
	"q_witness_sum", "q_witness_max", "k_waste", "k_ctrl_guard", "k_ts_log", "ctx_grep_frac",
}

// Feature indexes, in FeatureNames order.
const (
	fBm25 = iota
	fBm25Norm
	fBm25Rank
	fBm25WinSum
	fCoverWinSum
	fBm25TailNorm
	fCover
	fCoverIdf
	fCoverN
	fCoverMaxidf
	fCoverRank
	fCoverTail
	fCompoundHits
	fCompoundMaxlen
	fBigramHits
	fTrigramHits
	fIdfMean
	fIdfMax
	fUniqFrac
	fKError
	fKTest
	fKPath
	fKPathline
	fKHeading
	fKDiff
	fKSection
	fKSignature
	fKJsonkey
	fKSeparator
	fKFrame
	fKKv
	fKBullet
	fDup
	fTmpl
	fTmplFirst
	fPosRel
	fPosHead
	fPosTail
	fNLines
	fCtxChars
	fLenChars
	fLenWords
	fAlnumFrac
	fUpperFrac
	fDigitFrac
	fIndent
	fIndentDelta
	fBlockStart
	fHeaderDist
	fHeaderBm25
	fHeaderCover
	fNbBm25Max
	fNbBm25Mean
	fNbCoverMax
	fNbCompoundMax
	fPrevBm25
	fNextBm25
	fPrevBlank
	fNextBlank
	fQWords
	fQTerms
	fQFound
	fCtxBm25Max
	fParaCoverMax
	fSecCover
	fPrfCover
	fPrfCompound
	// trim-2 Group A
	fCtxDupFrac
	fCtxTmplRatio
	fCtxCodeFrac
	fCtxDiffFrac
	fCtxJsonFrac
	fCtxErrorFrac
	fCtxHasGutter
	fCtxMeanLen
	fCtxBm25Std
	fCtxBm25Gini
	fCtxCoverMax
	fCtxLenRatio
	// trim-2 Group B
	fKDiffAdd
	fKDiffDel
	fKReturnCtrl
	fKImportDecl
	fKComment
	fKNoiseLog
	fKClosePunct
	fKUrlSha
	fKNumOutlier
	fKAnsiCtrl
	// trim-2 Group C
	fTmplRarity
	fTmplLast
	fDupFirst
	fTmplRunLen
	// trim-2 Group D
	fBm25Zscore
	fCoverZscore
	fTailCompoundHits
	fExactCaseHits
	fPathBasenameHit
	fIdentDensity
	fRareTermCnt
	fLinePunctFrac
	// trim-2 Group E
	fDistToError
	fDistToTopBm25
	fDistToDiffChg
	fBlockBm25Max
	fBlockErrorAny
	fSecBm25Max
	fNb5Bm25Mean
	fNb5ErrorCnt
	fPrfErrorCover
	fPrfBm25Cover
	// trim-2 v3 Group F
	fSubBm25
	fSubBm25Norm
	fSubBm25Rank
	fSubBm25Zscore
	fSubBm25TailNorm
	fSubHeaderBm25
	fSubNbBm25Max
	fSubBlockBm25Max
	// trim-2 v3 Group G
	fLineByteShare
	fBlockSizeRel
	fSecSizeRel
	fPosInBlock
	fPosInSec
	fIndentDepth
	fHasQueryPathDir
	fQTrigramSim
	fCtxSubBm25Gini
	// trim-2 v4 Group H
	fQWitnessSum
	fQWitnessMax
	fKWaste
	fKCtrlGuard
	fKTsLog
	fCtxGrepFrac
	nFeatures
)

const (
	neighbourSpan = 3
	wideSpan      = 5
	compoundSpan  = 5
	maxCompounds  = 64
)

// Stage2Aux carries precomputed per-context structures from Stage-1 featurization
// so Stage-2 contextual & 2-hop anchor-symbol features run with zero redundant tokenization.
type Stage2Aux struct {
	LineTerms [][]int32
	DF        []int32
	IDF       []float64
	InQuery   []bool
	TmplKeys  []string
	SecID     []int
	Headers   []int
	Blank     []bool
}

type termTF struct {
	id int32
	tf int32
}

// LineFeatures splits context at "\n" and returns its lines with one feature
// row per line, nFeatures wide. Only the query's last maxQueryBytes count.
// The result depends only on the inputs: map lookups never decide an order and
// every float sum runs in line order.
func LineFeatures(context, query string) ([]string, [][]float32) {
	lines, rows, _ := LineFeaturesWithAux(context, query)
	return lines, rows
}

// LineFeaturesWithAux computes Stage-1 features and returns auxiliary context
// state reused by Stage-2 contextual feature extraction.
// lineFeatureState carries the intermediate state for LineFeaturesWithAux.
type lineFeatureState struct {
	ids              map[string]int32
	tmplLastIdx      map[string]int
	tmplCount        map[string]int
	dupCount         map[string]int
	trigrams         map[string]bool
	bigrams          map[string]bool
	query            string
	tail             string
	context          string
	qBasenames       []string
	tmplKeys         []string
	df               []int32
	lineTerms        [][]int32
	lineTFs          [][]termTF
	lineSubLen       []int
	secID            []int
	allNums          []float64
	idf              []float64
	qWords           []string
	qTerms           []string
	inQuery          []bool
	indentDepth      []int
	blockLast        []int
	inTail           []bool
	blockCnt         []int
	subBM            []float64
	subBMTail        []float64
	secCnt           []int
	blockErr         []bool
	bmTail           []float64
	bm               []float64
	compounds        []string
	tailCompounds    []string
	caseSyms         []string
	paraMax          []float64
	qPathDirs        []string
	qCharTris        []string
	blank            []bool
	indent           []int
	hasGutter        []bool
	secBM            []float64
	rows             [][]float32
	secLast          []int
	lines            []string
	trimmedLines     []string
	lowerLines       []string
	bodyLines        []string
	lineWords        [][]string
	blockSubBMMax    []float64
	blockBMMax       []float64
	distDiff         []float64
	lineMaxNum       []float64
	distTopBM        []float64
	tmplRunLen       []int
	prevNB           []int
	nextNB           []int
	headers          []int
	cover            []float64
	compound         []float64
	distErr          []float64
	hops             []string
	fbErr            []bool
	byCover          []int
	isErrOrFrame     []bool
	isDiffChg        []bool
	isTopBM          []bool
	fbBM             []bool
	feedback         []bool
	byBM             []int
	tallies          lineKindTallies
	subBMMax         float64
	covMaxAll        float64
	bmMean           float64
	bmStd            float64
	subBmMean        float64
	subBmStd         float64
	ctxSubBmGini     float64
	covMean          float64
	covStd           float64
	ctxDupFrac       float64
	ctxTmplRatio     float64
	ctxCodeFrac      float64
	ctxDiffFrac      float64
	ctxJsonFrac      float64
	ctxErrorFrac     float64
	ctxGrepFrac      float64
	ctxHasGutter     float64
	ctxMeanLen       float64
	ctxBm25Gini      float64
	covSqSum         float64
	covSum           float64
	subBmSqSum       float64
	subBmSum         float64
	fbSum            float64
	bmSqSum          float64
	fbBMSum          float64
	bmSum            float64
	meanLineLen      float64
	fbErrSum         float64
	ctxBytesF        float64
	normCtxLen       int
	numOutlierThresh float64
	gutterCount      int
	sumLineLen       float64
	nonBlankCount    int
	subBMTailMax     float64
	tailIDFSum       float64
	found            int
	qIDFSum          float64
	totalSubLen      int
	tailMax          float64
	bmMax            float64
	n                int
}

// trimQuery drops a leading oversized query prefix at a rune boundary.
func (st *lineFeatureState) trimQuery() {
	if cut := len(st.query) - maxQueryBytes; cut > 0 {
		for cut < len(st.query) && !utf8.RuneStart(st.query[cut]) {
			cut++
		}
		st.query = st.query[cut:]
	}
}

// allocRows splits the context and allocates one feature row per line.
func (st *lineFeatureState) allocRows() {
	st.lines = strings.Split(st.context, "\n")
	st.n = len(st.lines)
	st.rows = make([][]float32, st.n)
	flat := make([]float32, st.n*nFeatures)
	for i := range st.rows {
		st.rows[i] = flat[i*nFeatures : (i+1)*nFeatures]
	}
}

// computeBM25 scores whole-query and tail BM25 per line.
func (st *lineFeatureState) computeBM25() {
	st.tail = queryTail(st.query)
	st.bm = bm25(st.query, st.lines)
	st.bmTail = st.bm
	if st.tail != strings.TrimSpace(st.query) {
		st.bmTail = bm25(st.tail, st.lines)
	}
	st.bmMax, st.tailMax = maxOf(st.bm), maxOf(st.bmTail)
}

// buildTermIndex indexes each line's distinct sub-identifier terms.
func (st *lineFeatureState) buildTermIndex() {
	n := st.n
	st.ids = map[string]int32{}
	var df []int32
	st.lineTerms = make([][]int32, n)
	st.lineTFs = make([][]termTF, n)
	st.lineSubLen = make([]int, n)
	totalSubLen := 0
	for i, line := range st.lines {
		_, terms := tokenize(line)
		rawIDs := make([]int32, 0, len(terms))
		for _, t := range terms {
			id, ok := st.ids[t]
			if !ok {
				id = intToInt32(len(df))
				st.ids[t] = id
				df = append(df, 0)
			}
			rawIDs = append(rawIDs, id)
		}
		slices.Sort(rawIDs)
		set := make([]int32, 0, len(rawIDs))
		tfs := make([]termTF, 0, len(rawIDs))
		for k := 0; k < len(rawIDs); {
			id := rawIDs[k]
			j := k + 1
			for j < len(rawIDs) && rawIDs[j] == id {
				j++
			}
			set = append(set, id)
			tfs = append(tfs, termTF{id: id, tf: intToInt32(j - k)})
			df[id]++
			k = j
		}
		st.lineTerms[i] = set
		st.lineTFs[i] = tfs
		st.lineSubLen[i] = len(rawIDs)
		totalSubLen += len(rawIDs)
	}
	st.df = df
	st.idf = make([]float64, len(df))
	for id, d := range df {
		st.idf[id] = math.Log(1 + (float64(n)-float64(d)+0.5)/(float64(d)+0.5))
	}
	st.totalSubLen = totalSubLen
}

// markQueryTerms flags indexed terms present in the query and its tail.
func (st *lineFeatureState) markQueryTerms() {
	st.qWords, st.qTerms = tokenize(st.query)
	st.qTerms = dedupe(st.qTerms)
	st.inQuery = make([]bool, len(st.df))
	for _, t := range st.qTerms {
		if id, ok := st.ids[t]; ok {
			st.inQuery[id] = true
			st.qIDFSum += st.idf[id]
			st.found++
		}
	}
	_, tailTerms := tokenize(st.tail)
	st.inTail = make([]bool, len(st.df))
	for _, t := range dedupe(tailTerms) {
		if id, ok := st.ids[t]; ok {
			st.inTail[id] = true
			st.tailIDFSum += st.idf[id]
		}
	}
}

// computeSubBM25 scores sub-identifier Okapi BM25 per line.
func (st *lineFeatureState) computeSubBM25() {
	n := st.n
	avgSubDL := 1.0
	if st.totalSubLen > 0 && n > 0 {
		avgSubDL = float64(st.totalSubLen) / float64(n)
	}
	st.subBM = make([]float64, n)
	st.subBMTail = make([]float64, n)
	for i := range n {
		if len(st.lineTFs[i]) == 0 {
			continue
		}
		dlNorm := bm25K1 * (1 - bm25B + bm25B*float64(st.lineSubLen[i])/avgSubDL)
		var sAll, sTail float64
		for _, pair := range st.lineTFs[i] {
			inQ := st.inQuery[pair.id]
			inT := st.inTail[pair.id]
			if !inQ && !inT {
				continue
			}
			tf := float64(pair.tf)
			contrib := st.idf[pair.id] * (tf * (bm25K1 + 1)) / (tf + dlNorm)
			if inQ {
				sAll += contrib
			}
			if inT {
				sTail += contrib
			}
		}
		st.subBM[i] = sAll
		st.subBMTail[i] = sTail
	}
	st.subBMMax, st.subBMTailMax = maxOf(st.subBM), maxOf(st.subBMTail)
}

// collectQueryVocab gathers the query-side n-grams, compounds, and symbols.
func (st *lineFeatureState) collectQueryVocab() {
	st.bigrams, st.trigrams = ngrams(st.qWords)
	st.compounds = compoundTerms(st.query)
	st.tailCompounds = compoundTerms(st.tail)
	st.caseSyms = exactCaseSymbols(st.query)
	st.qBasenames = queryBasenames(st.query)
	st.qPathDirs = queryPathDirs(st.query)
	st.qCharTris = queryCharTrigrams(st.qWords)
}

// scanLineSurfaces records per-line blanks, indents, templates, and numbers.
func (st *lineFeatureState) scanLineSurfaces() {
	n := st.n
	st.blank = make([]bool, n)
	st.indent = make([]int, n)
	st.hasGutter = make([]bool, n)
	st.tmplKeys = make([]string, n)
	st.dupCount = map[string]int{}
	st.tmplCount = map[string]int{}
	st.tmplLastIdx = map[string]int{}
	st.trimmedLines = make([]string, n)
	st.lowerLines = make([]string, n)
	st.bodyLines = make([]string, n)
	st.lineWords = make([][]string, n)
	st.lineMaxNum = make([]float64, n)
	var allNums []float64
	crlfStrippedBytes := 0
	for i, line := range st.lines {
		words, _ := tokenize(line)
		st.lineWords[i] = words
		lineNoCR := strings.TrimSuffix(line, "\r")
		if len(lineNoCR) < len(line) {
			crlfStrippedBytes++
		}
		trimmed := strings.TrimSpace(lineNoCR)
		st.trimmedLines[i] = trimmed
		lower := strings.ToLower(trimmed)
		st.lowerLines[i] = lower
		st.blank[i] = trimmed == ""
		body, g := stripLineNumberInfo(lineNoCR)
		st.bodyLines[i] = strings.ToLower(strings.TrimSpace(body))
		st.hasGutter[i] = g
		if g {
			st.gutterCount++
		}
		st.indent[i] = indentOf(lineNoCR)
		if st.blank[i] {
			st.dupCount[""]++
			st.tmplKeys[i] = ""
			st.tmplCount[""]++
			continue
		}
		st.nonBlankCount++
		st.sumLineLen += float64(len(lineNoCR))
		st.dupCount[trimmed]++
		tk := template(strings.TrimSpace(body))
		st.tmplKeys[i] = tk
		st.tmplCount[tk]++
		st.tmplLastIdx[tk] = i
		if mx, ok := maxNumberInLine(body); ok {
			st.lineMaxNum[i] = mx
			allNums = append(allNums, mx)
		}
	}
	st.normCtxLen = len(st.context) - crlfStrippedBytes
	st.ctxBytesF = float64(max(1, st.normCtxLen))
	st.allNums = allNums
}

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

// initLineRelations builds neighbour links, block headers, and aggregates state.
func (st *lineFeatureState) initLineRelations() {
	st.prevNB, st.nextNB = nonBlankNeighbours(st.blank)
	st.headers = blockHeaders(st.indent, st.blank)
	st.cover = make([]float64, st.n)
	st.compound = make([]float64, st.n)
	st.tallies = lineKindTallies{}
	st.isErrOrFrame = make([]bool, st.n)
	st.isDiffChg = make([]bool, st.n)
	st.meanLineLen = 1.0
	if st.nonBlankCount > 0 {
		st.meanLineLen = st.sumLineLen / float64(st.nonBlankCount)
	}
}

// lineCoverage carries one line's query-coverage measurements.
type lineCoverage struct {
	cov      float64
	covIDF   float64
	covMax   float64
	idfSum   float64
	idfMax   float64
	uniq     float64
	rareCnt  float64
	tailIDF  float64
	witSum   float64
	witMax   float64
	hits     float64
	longest  float64
	tailHits float64
	caseHits float64
	baseHit  float64
	bi       float64
	tri      float64
}

// lineCoverageOf measures one line's coverage of the query vocabulary.
func (st *lineFeatureState) lineCoverageOf(i int) lineCoverage {
	var lc lineCoverage
	lower := st.lowerLines[i]
	line := st.lines[i]
	for _, id := range st.lineTerms[i] {
		if st.inTail[id] {
			lc.tailIDF += st.idf[id]
		}
		lc.idfSum += st.idf[id]
		lc.idfMax = max(lc.idfMax, st.idf[id])
		if st.df[id] == 1 {
			lc.uniq++
		}
		if st.df[id] <= 2 {
			lc.rareCnt++
		}
		if st.inQuery[id] {
			lc.cov++
			lc.covIDF += st.idf[id]
			lc.covMax = max(lc.covMax, st.idf[id])
			if st.df[id] > 0 {
				w1 := 1.0 / float64(st.df[id])
				lc.witSum += w1
				if w1 > lc.witMax {
					lc.witMax = w1
				}
			}
		}
	}
	for _, c := range st.compounds {
		if strings.Contains(lower, c) {
			lc.hits++
			lc.longest = max(lc.longest, float64(len(c)))
		}
	}
	for _, c := range st.tailCompounds {
		if strings.Contains(lower, c) {
			lc.tailHits++
		}
	}
	for _, s := range st.caseSyms {
		if strings.Contains(line, s) {
			lc.caseHits++
		}
	}
	for _, bn := range st.qBasenames {
		if strings.Contains(lower, bn) {
			lc.baseHit = 1
			break
		}
	}
	w := st.lineWords[i]
	for j := 0; j+1 < len(w); j++ {
		if st.bigrams[w[j]+" "+w[j+1]] {
			lc.bi++
		}
		if j+2 < len(w) && st.trigrams[w[j]+" "+w[j+1]+" "+w[j+2]] {
			lc.tri++
		}
	}
	return lc
}

// processLines computes every per-line feature row.
func (st *lineFeatureState) processLines() {
	tmplSeen := map[string]bool{}
	dupSeen := map[string]bool{}
	for i, line := range st.lines {
		lc := st.lineCoverageOf(i)
		st.cover[i] = ratio(lc.covIDF, st.qIDFSum)
		st.compound[i] = lc.hits
		st.accumulateLineSums(i)
		st.writeRetrievalFeatures(i, line, lc)
		st.writeKindFeatures(i, lc)
		st.writeTemplateFeatures(i, tmplSeen, dupSeen)
		st.writePositionFeatures(i, line)
	}
}

// accumulateLineSums folds one line into the context aggregates.
func (st *lineFeatureState) accumulateLineSums(i int) {
	if st.blank[i] {
		return
	}
	st.bmSum += st.bm[i]
	st.bmSqSum += st.bm[i] * st.bm[i]
	st.subBmSum += st.subBM[i]
	st.subBmSqSum += st.subBM[i] * st.subBM[i]
	st.covSum += st.cover[i]
	st.covSqSum += st.cover[i] * st.cover[i]
	st.covMaxAll = max(st.covMaxAll, st.cover[i])
}

// writeRetrievalFeatures writes the BM25/coverage/overlap row features.
func (st *lineFeatureState) writeRetrievalFeatures(i int, line string, lc lineCoverage) {
	r := st.rows[i]
	trimmed := st.trimmedLines[i]
	lower := st.lowerLines[i]
	r[fBm25] = f(st.bm[i])
	r[fBm25Norm] = f(ratio(st.bm[i], st.bmMax))
	r[fSubBm25] = f(st.subBM[i])
	r[fSubBm25Norm] = f(ratio(st.subBM[i], st.subBMMax))
	r[fSubBm25TailNorm] = f(ratio(st.subBMTail[i], st.subBMTailMax))
	r[fLineByteShare] = f(float64(len(strings.TrimSuffix(line, "\r"))+1) / st.ctxBytesF)
	r[fQWitnessSum] = f(min(3.0, lc.witSum) / 3.0)
	r[fQWitnessMax] = f(lc.witMax)
	if isWasteLine(trimmed, lower) {
		r[fKWaste] = 1
	}
	if isCtrlGuardLine(st.bodyLines[i]) {
		r[fKCtrlGuard] = 1
	}
	if isTimestampLogLine(trimmed) {
		r[fKTsLog] = 1
	}
	for _, pd := range st.qPathDirs {
		if strings.Contains(lower, pd) {
			r[fHasQueryPathDir] = 1
			break
		}
	}
	if len(st.qCharTris) > 0 && len(lower) >= 3 {
		triHits := 0
		for _, tg := range st.qCharTris {
			if strings.Contains(lower, tg) {
				triHits++
			}
		}
		r[fQTrigramSim] = f(float64(triHits) / float64(len(st.qCharTris)))
	}
	r[fCoverTail] = f(ratio(lc.tailIDF, st.tailIDFSum))
	r[fBm25TailNorm] = f(ratio(st.bmTail[i], st.tailMax))
	r[fCover] = f(ratio(lc.cov, float64(st.found)))
	r[fCoverIdf] = f(st.cover[i])
	r[fCoverN] = f(lc.cov)
	r[fCoverMaxidf] = f(lc.covMax)
	r[fCompoundHits] = f(lc.hits)
	r[fCompoundMaxlen] = f(math.Log1p(lc.longest))
	r[fBigramHits] = f(lc.bi)
	r[fTrigramHits] = f(lc.tri)
	if len(st.lineTerms[i]) > 0 {
		r[fIdfMean] = f(lc.idfSum / float64(len(st.lineTerms[i])))
		r[fUniqFrac] = f(lc.uniq / float64(len(st.lineTerms[i])))
	}
	r[fIdfMax] = f(lc.idfMax)
}

// writeKindFeatures writes the line-kind and Group B row features.
func (st *lineFeatureState) writeKindFeatures(i int, lc lineCoverage) {
	_ = lc
	r := st.rows[i]
	trimmed := st.trimmedLines[i]
	lower := st.lowerLines[i]
	bodyLower := st.bodyLines[i]
	lineNoCR := strings.TrimSuffix(st.lines[i], "\r")
	kinds := lineKinds(trimmed, lower, bodyLower)
	copy(r[fKError:fKBullet+1], kinds[:])

	// trim-2 Group B kinds
	diffAdd := strings.HasPrefix(bodyLower, "+") && !strings.HasPrefix(bodyLower, "+++")
	diffDel := strings.HasPrefix(bodyLower, "-") && !strings.HasPrefix(bodyLower, "---") &&
		!strings.HasPrefix(bodyLower, "- ")
	retCtrl := isReturnControl(bodyLower)
	impDecl := isImportDecl(bodyLower)
	comment := isCommentLine(bodyLower)
	noiseLog := isNoiseLogLine(trimmed, lower, bodyLower)
	closePunct := isClosingPunct(bodyLower)
	urlSha := hasURLOrSHA(trimmed)
	numOut := st.lineMaxNum[i] >= st.numOutlierThresh && st.lineMaxNum[i] > 0
	ansiCtrl := strings.Contains(lineNoCR, "\x1b[") || strings.Contains(lineNoCR, "\r")

	if diffAdd {
		r[fKDiffAdd] = 1
		st.isDiffChg[i] = true
	}
	if diffDel {
		r[fKDiffDel] = 1
		st.isDiffChg[i] = true
	}
	if retCtrl {
		r[fKReturnCtrl] = 1
	}
	if impDecl {
		r[fKImportDecl] = 1
	}
	if comment {
		r[fKComment] = 1
	}
	if noiseLog {
		r[fKNoiseLog] = 1
	}
	if closePunct {
		r[fKClosePunct] = 1
	}
	if urlSha {
		r[fKUrlSha] = 1
	}
	if numOut {
		r[fKNumOutlier] = 1
	}
	if ansiCtrl {
		r[fKAnsiCtrl] = 1
	}

	if !st.blank[i] {
		st.tallies.tally(r, bodyLower, trimmed, st.dupCount, diffAdd, diffDel,
			retCtrl, impDecl, closePunct, st.isErrOrFrame, i)
	}
}

// writeTemplateFeatures writes the duplication/template row features.
func (st *lineFeatureState) writeTemplateFeatures(i int, tmplSeen, dupSeen map[string]bool) {
	r := st.rows[i]
	trimmed := st.trimmedLines[i]
	r[fDup] = f(math.Log1p(float64(st.dupCount[trimmed] - 1)))
	tc := st.tmplCount[st.tmplKeys[i]]
	r[fTmpl] = f(math.Log1p(float64(max(0, tc-1))))
	if !tmplSeen[st.tmplKeys[i]] {
		tmplSeen[st.tmplKeys[i]] = true
		r[fTmplFirst] = 1
	}
	if tc > 0 {
		r[fTmplRarity] = f(1.0 / float64(tc))
	}
	if !st.blank[i] && st.tmplLastIdx[st.tmplKeys[i]] == i {
		r[fTmplLast] = 1
	}
	if !dupSeen[trimmed] {
		dupSeen[trimmed] = true
		r[fDupFirst] = 1
	}
	r[fTmplRunLen] = f(math.Log1p(float64(st.tmplRunLen[i])))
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
	r[fLenWords] = f(math.Log1p(float64(len(strings.Fields(lineNoCR)))))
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

// buildCoverFeedback collects rare terms from the top-3 cover lines.
func (st *lineFeatureState) buildCoverFeedback() {
	st.feedback = make([]bool, len(st.df))
	for _, i := range st.byCover[:min(3, st.n)] {
		if st.cover[i] == 0 {
			break
		}
		for _, id := range st.lineTerms[i] {
			if !st.inQuery[id] && !st.feedback[id] && st.df[id] <= max(2, intToInt32(st.n/50)) {
				st.feedback[id] = true
				st.fbSum += st.idf[id]
			}
		}
	}
}

// buildBMFeedback collects rare terms from the top-5 BM25 lines.
func (st *lineFeatureState) buildBMFeedback() {
	st.fbBM = make([]bool, len(st.df))
	st.isTopBM = make([]bool, st.n)
	for k, i := range st.byBM[:min(5, st.n)] {
		if st.bm[i] <= 0 {
			break
		}
		if k < 3 {
			st.isTopBM[i] = true
		}
		for _, id := range st.lineTerms[i] {
			if !st.inQuery[id] && !st.fbBM[id] && st.df[id] <= max(2, intToInt32(st.n/40)) {
				st.fbBM[id] = true
				st.fbBMSum += st.idf[id]
			}
		}
	}
}

// buildErrorFeedback collects rare identifiers from error/stack-frame lines.
func (st *lineFeatureState) buildErrorFeedback() {
	st.fbErr = make([]bool, len(st.df))
	errPicked := 0
	for i := range st.n {
		if !st.isErrOrFrame[i] {
			continue
		}
		errPicked++
		if errPicked > 8 {
			break
		}
		for _, id := range st.lineTerms[i] {
			if !st.fbErr[id] && st.df[id] >= 2 && st.df[id] <= max(3, intToInt32(st.n/30)) {
				st.fbErr[id] = true
				st.fbErrSum += st.idf[id]
			}
		}
	}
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

// finalizeFeedback writes PRF and compound-hop features.
func (st *lineFeatureState) finalizeFeedback() {
	for i := range st.lines {
		r := st.rows[i]
		fb, fbbm, fberr := 0.0, 0.0, 0.0
		for _, id := range st.lineTerms[i] {
			if st.feedback[id] {
				fb += st.idf[id]
			}
			if st.fbBM[id] {
				fbbm += st.idf[id]
			}
			if st.fbErr[id] {
				fberr += st.idf[id]
			}
		}
		r[fPrfCover] = f(ratio(fb, st.fbSum))
		r[fPrfBm25Cover] = f(ratio(fbbm, st.fbBMSum))
		r[fPrfErrorCover] = f(ratio(fberr, st.fbErrSum))

		if len(st.hops) > 0 {
			lower := st.lowerLines[i]
			hits := 0
			for _, c := range st.hops {
				if strings.Contains(lower, c) {
					hits++
				}
			}
			r[fPrfCompound] = f(float64(hits))
		}

		r[fDistToError] = f(st.distErr[i])
		r[fDistToTopBm25] = f(st.distTopBM[i])
		r[fDistToDiffChg] = f(st.distDiff[i])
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

func LineFeaturesWithAux(context, query string) ([]string, [][]float32, *Stage2Aux) {
	st := &lineFeatureState{context: context, query: query}
	st.trimQuery()
	st.allocRows()
	st.computeBM25()
	st.buildTermIndex()
	st.markQueryTerms()
	st.computeSubBM25()
	st.collectQueryVocab()
	st.scanLineSurfaces()
	st.computeOutlierThreshold()
	st.computeTemplateRuns()
	st.initLineRelations()
	st.processLines()
	st.computeContextScalars()
	st.buildParagraphMax()
	st.rankLines()
	st.buildCoverFeedback()
	st.buildBMFeedback()
	st.buildErrorFeedback()
	st.buildCompoundHops()
	st.buildDistances()
	st.aggregateBlocks()
	st.aggregateSections()
	st.finalizeFingerprints()
	st.finalizeFeedback()
	st.finalizeScope()
	st.finalizeNeighborhood()
	aux := &Stage2Aux{
		LineTerms: st.lineTerms,
		DF:        st.df,
		IDF:       st.idf,
		InQuery:   st.inQuery,
		TmplKeys:  st.tmplKeys,
		SecID:     st.secID,
		Headers:   st.headers,
		Blank:     st.blank,
	}
	return st.lines, st.rows, aux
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

func f(x float64) float32 { return float32(x) }

func ratio(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return a / b
}

func maxOf(v []float64) float64 {
	m := 0.0
	for _, x := range v {
		m = max(m, x)
	}
	return m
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

func queryTail(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < 3; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			tail = append(tail, t)
		}
	}
	slices.Reverse(tail)
	return strings.Join(tail, "\n")
}

//nolint:gochecknoglobals // read-only stopword table, intentionally package-level.
var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "for": true, "from": true, "how": true, "in": true,
	"is": true, "it": true, "of": true, "on": true, "or": true, "that": true,
	"the": true, "this": true, "to": true, "was": true, "what": true, "when": true,
	"where": true, "which": true, "who": true, "why": true, "with": true,
}

func tokenize(s string) (words, terms []string) {
	start := -1
	var cjkRun []rune
	flush := func(end int) {
		if start < 0 {
			return
		}
		raw := s[start:end]
		start = -1
		word := strings.ToLower(raw)
		if len(word) < 2 || stopwords[word] {
			return
		}
		words = append(words, word)
		terms = append(terms, word)
		if !mayHaveParts(raw) {
			return
		}
		if parts := splitIdent([]rune(raw)); len(parts) > 1 {
			for _, p := range parts {
				if len(p) >= 2 && !stopwords[p] {
					terms = append(terms, p)
				}
			}
		}
	}
	flushCJK := func() {
		if len(cjkRun) == 0 {
			return
		}
		if len(cjkRun) >= 2 {
			for j := 0; j+1 < len(cjkRun); j++ {
				bg := string(cjkRun[j : j+2])
				words = append(words, bg)
				terms = append(terms, bg)
			}
		}
		cjkRun = cjkRun[:0]
	}
	for i, r := range s {
		if isCJK(r) {
			flush(i)
			cjkRun = append(cjkRun, r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			flushCJK()
			if start < 0 {
				start = i
			}
		} else {
			flush(i)
			flushCJK()
		}
	}
	flush(len(s))
	flushCJK()
	return words, terms
}

func mayHaveParts(w string) bool {
	digits, others := false, false
	for i := 0; i < len(w); i++ {
		c := w[i]
		switch {
		case c >= 0x80 || c == '_' || c >= 'A' && c <= 'Z':
			return true
		case c >= '0' && c <= '9':
			digits = true
		default:
			others = true
		}
	}
	return digits && others
}

func splitIdent(w []rune) []string {
	var parts []string
	start := 0
	cut := func(end int) {
		if end > start {
			parts = append(parts, strings.ToLower(string(w[start:end])))
		}
		start = end
	}
	for i := 0; i < len(w); i++ {
		if w[i] == '_' {
			cut(i)
			start = i + 1
			continue
		}
		if i == start || i == 0 {
			continue
		}
		prev, r := w[i-1], w[i]
		switch {
		case unicode.IsLower(prev) && unicode.IsUpper(r):
			cut(i)
		case unicode.IsUpper(prev) && unicode.IsUpper(r) && i+1 < len(w) && unicode.IsLower(w[i+1]):
			cut(i)
		case unicode.IsDigit(prev) != unicode.IsDigit(r) && prev != '_':
			cut(i)
		}
	}
	cut(len(w))
	return parts
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	out := s[:0:0]
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func ngrams(words []string) (bi, tri map[string]bool) {
	bi, tri = map[string]bool{}, map[string]bool{}
	for j := 0; j+1 < len(words); j++ {
		bi[words[j]+" "+words[j+1]] = true
		if j+2 < len(words) {
			tri[words[j]+" "+words[j+1]+" "+words[j+2]] = true
		}
	}
	return bi, tri
}

func compoundTerms(query string) []string {
	fields := strings.FieldsFunc(query, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("\"'`()[]{}<>,;=|", r)
	})
	var out []string
	seen := map[string]bool{}
	for _, fld := range fields {
		fld = strings.Trim(fld, ".:!?*#")
		if len(fld) < 4 || seen[fld] {
			continue
		}
		structured := strings.ContainsAny(fld, "._/:-\\")
		for i := 1; i < len(fld) && !structured; i++ {
			structured = fld[i-1] >= 'a' && fld[i-1] <= 'z' && fld[i] >= 'A' && fld[i] <= 'Z'
		}
		if !structured {
			continue
		}
		seen[fld] = true
		out = append(out, strings.ToLower(fld))
		if len(out) == maxCompounds {
			break
		}
	}
	return out
}

func exactCaseSymbols(query string) []string {
	fields := strings.FieldsFunc(query, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
	})
	var out []string
	seen := map[string]bool{}
	for _, fld := range fields {
		if len(fld) < 5 || seen[fld] {
			continue
		}
		hasUpper, hasLower, hasUnder := false, false, false
		for _, r := range fld {
			if unicode.IsUpper(r) {
				hasUpper = true
			} else if unicode.IsLower(r) {
				hasLower = true
			} else if r == '_' {
				hasUnder = true
			}
		}
		// Keep camelCase, PascalCase (with internal caps), snake_case, or ALL_CAPS constants
		// (excluding shouted conversational filler/stopwords like PLEASE, THANKS, CONTINUE).
		_, firstSize := utf8.DecodeRuneInString(fld)
		isCamel := hasUpper && hasLower && firstSize < len(fld) && strings.IndexFunc(fld[firstSize:], unicode.IsUpper) >= 0
		low := strings.ToLower(fld)
		isAllCaps := hasUpper && !hasLower && len(fld) >= 5 && !vagueFillerWords[low] && !stopwords[low]
		if isCamel || isAllCaps || (hasUnder && len(fld) >= 6) {
			seen[fld] = true
			out = append(out, fld)
			if len(out) >= 32 {
				break
			}
		}
	}
	return out
}

func queryBasenames(query string) []string {
	fields := strings.FieldsFunc(query, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("\"'`()[]{}<>,;=|:", r)
	})
	var out []string
	seen := map[string]bool{}
	for _, fld := range fields {
		fld = strings.Trim(fld, ".,!?*#")
		if len(fld) < 4 {
			continue
		}
		base := fld
		if idx := strings.LastIndexAny(fld, "/\\"); idx >= 0 {
			base = fld[idx+1:]
		}
		dot := strings.LastIndexByte(base, '.')
		if dot > 0 && dot < len(base)-1 && len(base)-dot <= 6 {
			low := strings.ToLower(base)
			if !seen[low] {
				seen[low] = true
				out = append(out, low)
				if len(out) >= 16 {
					break
				}
			}
		}
	}
	return out
}

func queryPathDirs(query string) []string {
	fields := strings.FieldsFunc(query, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("\"'`()[]{}<>,;=|:", r)
	})
	var out []string
	seen := map[string]bool{}
	for _, fld := range fields {
		fld = strings.Trim(fld, ".,!?*#")
		if len(fld) < 5 || !strings.Contains(fld, "/") {
			continue
		}
		parts := strings.Split(strings.ToLower(fld), "/")
		// Collect parent dir/file pairs like "engine/proxy" or "auth/token"
		for i := 0; i+1 < len(parts); i++ {
			if len(parts[i]) >= 2 && len(parts[i+1]) >= 2 {
				seg := parts[i] + "/" + parts[i+1]
				if len(seg) >= 5 && !seen[seg] {
					seen[seg] = true
					out = append(out, seg)
					if len(out) >= 16 {
						return out
					}
				}
			}
		}
	}
	return out
}

func queryCharTrigrams(qWords []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range qWords {
		runes := []rune(w)
		if len(runes) < 4 {
			continue
		}
		// Sample prefix + middle + suffix trigrams on rune boundaries to catch stems/plurals cheaply
		starts := []int{0}
		if len(runes) >= 6 {
			starts = append(starts, (len(runes)-3)/2)
		}
		if len(runes) >= 5 {
			starts = append(starts, len(runes)-3)
		}
		for _, s := range starts {
			tg := string(runes[s : s+3])
			if !seen[tg] {
				seen[tg] = true
				out = append(out, tg)
				if len(out) >= 48 {
					return out
				}
			}
		}
	}
	return out
}

func identifierDensity(line string) float64 {
	flds := strings.Fields(line)
	if len(flds) == 0 {
		return 0
	}
	idCnt := 0
	for _, fld := range flds {
		fld = strings.Trim(fld, "\"'`()[]{}<>,.;:")
		if len(fld) < 4 {
			continue
		}
		if strings.ContainsAny(fld, "_/.") {
			idCnt++
			continue
		}
		for i := 1; i < len(fld); i++ {
			if fld[i-1] >= 'a' && fld[i-1] <= 'z' && fld[i] >= 'A' && fld[i] <= 'Z' {
				idCnt++
				break
			}
		}
	}
	return float64(idCnt) / float64(len(flds))
}

func maxNumberInLine(s string) (float64, bool) {
	best := 0.0
	found := false
	for i := 0; i < len(s); {
		next, v, ok := scanNumberToken(s, i)
		if ok && (!found || v > best) {
			best, found = v, true
		}
		i = next
	}
	return best, found
}

// scanNumberToken parses the number token at or after i, skipping embedded
// identifier digits. It returns the next index and the parsed value.
func scanNumberToken(s string, i int) (next int, v float64, ok bool) {
	if i >= len(s) {
		return i, 0, false
	}
	if s[i] < '0' || s[i] > '9' {
		return i + 1, 0, false
	}
	// Skip numbers embedded in identifiers/hashes
	if i > 0 && (isAlphaNumOrUnder(s[i-1]) || s[i-1] == '-') {
		for i < len(s) && isAlphaNumOrUnder(s[i]) {
			i++
		}
		return i, 0, false
	}
	j := i
	dots := 0
	for j < len(s) && ((s[j] >= '0' && s[j] <= '9') || (s[j] == '.' && dots == 0)) {
		if s[j] == '.' {
			dots++
		}
		j++
	}
	if hasLongUnitSuffix(s, j) {
		return j, 0, false
	}
	if j-i < 2 || j-i > 12 {
		return j, 0, false
	}
	v, err := strconv.ParseFloat(s[i:j], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return j, 0, false
	}
	return j, v, true
}

// hasLongUnitSuffix reports whether the token ending at j carries a long
// alphabetic suffix (so "v2beta" is not a number, but "10ms" is allowed).
func hasLongUnitSuffix(s string, j int) bool {
	if j >= len(s) {
		return false
	}
	if (s[j] < 'a' || s[j] > 'z') && (s[j] < 'A' || s[j] > 'Z') && s[j] != '_' {
		return false
	}
	return j+2 < len(s) && isAlphaNumOrUnder(s[j+2])
}

func isAlphaNumOrUnder(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func template(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c >= '0' && c <= '9' {
			for i < len(s) && (isHex(s[i]) || s[i] == '.' || s[i] == ':') {
				i++
			}
			b.WriteByte('0')
			continue
		}
		if isHex(c) {
			j := i
			for j < len(s) && isHex(s[j]) {
				j++
			}
			if j-i >= 8 {
				b.WriteByte('0')
				i = j
				continue
			}
		}
		b.WriteByte(lowerASCII(c))
		i++
	}
	return b.String()
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// stripLineNumberInfo strips leading line-number gutters such as:
// "   42→code" (Claude Code Read), "42\tcode" (cat -n), "42|code", "42:code".
// Returns the un-trimmed code body after the gutter so true indentation is preserved!
// Avoids mistaking HH:MM:SS timestamps (e.g. "03:04:31 INFO ...") for gutters.
func stripLineNumberInfo(line string) (string, bool) {
	body, ok, _ := stripLineNumberDetailed(line)
	return body, ok
}

func stripLineNumberDetailed(line string) (body string, hasGutter bool, isArrow bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	dStart := i
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == dStart || i-dStart > 7 || i >= len(line) {
		return line, false, false
	}
	// Check UTF-8 arrow '→' (\xe2\x86\x92)
	if strings.HasPrefix(line[i:], "→") {
		return line[i+len("→"):], true, true
	}
	if line[i] == ':' {
		// Reject HH:MM:SS timestamps such as "03:04:31 INFO ..."
		if i-dStart == 2 && i+3 < len(line) &&
			line[i+1] >= '0' && line[i+1] <= '9' &&
			line[i+2] >= '0' && line[i+2] <= '9' &&
			line[i+3] == ':' {
			return line, false, false
		}
		return line[i+1:], true, false
	}
	if line[i] == '\t' || line[i] == '|' {
		return line[i+1:], true, false
	}
	return line, false, false
}

// indentOf computes visual indentation of a line AFTER stripping any line-number gutter.
func indentOf(line string) int {
	body, _ := stripLineNumberInfo(line)
	n := 0
	for _, r := range body {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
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

func charMixFull(s string) (alnum, upper, digit, punct, total float64) {
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			alnum++
		} else {
			punct++
		}
		if unicode.IsUpper(r) {
			upper++
		}
		if unicode.IsDigit(r) {
			digit++
		}
	}
	return
}

var (
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	errorWords = []string{
		"error", "exception", "traceback", "fatal", "panic", "fail", "assert", "warning", "denied",
		"refused", "not found", "cannot", "unable to", "invalid", "segmentation", "undefined",
		"unexpected", "errno", "critical", "timeout", "timed out", "mismatch",
	}
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	testWords = []string{" passed", " failed", " skipped", "xfail", "test session", "test summary", "failures:"}
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	testPrefixes = []string{"ok ", "fail", "pass", "=== run", "--- pass", "--- fail", "ran "}
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	sigWords = []string{
		"def ", "async def ", "class ", "func ", "function ", "fn ", "pub ", "struct ", "interface ",
		"type ", "impl ", "public ", "private ", "protected ", "static ", "export ", "module ",
		"package ", "import ", "from ", "#include", "const ", "var ", "let ", "@",
	}
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	retCtrlWords = []string{
		"return ", "return\t", "throw ", "raise ", "panic(", "exit ", "fmt.errorf", "errors.new",
		"yield ", "break;", "continue;",
	}
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	importWords = []string{"import ", "from ", "#include", "require(", "using ", "use "}
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	noiseLogWords = []string{
		" info ", " debug ", " trace ",
		"level=info", "level=debug", "level=trace",
		`"level":"info"`, `"level":"debug"`, `"level":"trace"`,
		`"level": "info"`, `"level": "debug"`, `"level": "trace"`,
		"[info]", "[debug]", "[trace]",
		"downloading ", "compiling ", "installing ", "resolving ", "unpacking ", "fetched ", "reusing cached",
	}
)

func lineKinds(trimmed, lower, body string) [fKBullet - fKError + 1]float32 {
	var k [fKBullet - fKError + 1]float32
	set := func(i int, ok bool) {
		if ok {
			k[i-fKError] = 1
		}
	}
	if trimmed == "" {
		return k
	}
	set(fKError, containsAny(lower, errorWords))
	set(fKTest, containsAny(body, testWords) || hasAnyPrefix(body, testPrefixes))
	set(fKPath, hasPath(trimmed))
	set(fKPathline, hasPathLine(trimmed))
	set(fKHeading, strings.HasPrefix(body, "#") && strings.HasPrefix(strings.TrimLeft(body, "#"), " "))
	set(fKDiff, strings.HasPrefix(body, "diff --git") || strings.HasPrefix(body, "@@") ||
		strings.HasPrefix(body, "+++ ") || strings.HasPrefix(body, "--- a/") || strings.HasPrefix(body, "index "))
	set(fKSection, isSection(body, trimmed))
	set(fKSignature, hasAnyPrefix(body, sigWords))
	set(fKJsonkey, strings.HasPrefix(body, `"`) && strings.Contains(body, `":`))
	set(fKSeparator, len(body) >= 3 && strings.IndexFunc(body, func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}) < 0)
	set(fKFrame, strings.Contains(lower, `file "`) && strings.Contains(lower, ", line ") ||
		strings.HasPrefix(body, "at ") && strings.Contains(body, "(") || strings.HasPrefix(body, "goroutine "))
	set(fKKv, isKeyValue(body))
	set(fKBullet, hasAnyPrefix(body, []string{"- ", "* ", "• ", "+ "}) || numbered(body))
	return k
}

func isReturnControl(body string) bool {
	return body == "return" || hasAnyPrefix(body, retCtrlWords)
}

var (
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	ctrlGuardPrefixes = []string{
		"if ", "if(", "elif ", "else:", "else {", "} else", "for ", "for(",
		"while ", "while(", "switch ", "switch(", "case ", "try:", "try {",
		"except ", "except:", "catch ", "catch(", "match ", "with ", "guard ", "defer ",
	}
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	wasteSubstrings = []string{
		"__pycache__", ".egg-info", "node_modules/", ".min.js",
		"package-lock.json", "yarn.lock", "pnpm-lock.yaml", ".ds_store",
	}
)

func isCtrlGuardLine(body string) bool {
	return body == "else" || body == "try" || body == "finally:" || hasAnyPrefix(body, ctrlGuardPrefixes)
}

func isWasteLine(trimmed, lower string) bool {
	if containsAny(lower, wasteSubstrings) {
		return true
	}
	return hasWasteHexBlob(trimmed) || hasWasteB64Blob(trimmed)
}

// hasWasteHexBlob reports a long hex run (>=32 chars with digits and letters):
// opaque hashes, never normal paths or env assignments.
func hasWasteHexBlob(trimmed string) bool {
	hexRun, hexDig, hexLet := 0, 0, 0
	for i := 0; i <= len(trimmed); i++ {
		var c byte
		if i < len(trimmed) {
			c = trimmed[i]
		}
		if i < len(trimmed) && isHex(c) {
			hexRun++
			if c >= '0' && c <= '9' {
				hexDig++
			} else {
				hexLet++
			}
			continue
		}
		if hexRun >= 32 && hexDig >= 4 && hexLet >= 4 {
			return true
		}
		hexRun, hexDig, hexLet = 0, 0, 0
	}
	return false
}

// hasWasteB64Blob reports a long base64-like run (>=48 chars, mixed case +
// digits, low slash density) while avoiding Unix paths, API routes, and
// SCREAMING_SNAKE_CASE=value environment variables.
func hasWasteB64Blob(trimmed string) bool {
	b64Run, b64Upper, b64Lower, b64Dig, b64Slash := 0, 0, 0, 0, 0
	for i := 0; i <= len(trimmed); i++ {
		var c byte
		if i < len(trimmed) {
			c = trimmed[i]
		}
		isB64 := i < len(trimmed) && ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '+' || c == '/' || c == '=')
		if !isB64 {
			if wasteB64Complete(trimmed, i, c, b64Run, b64Upper, b64Lower, b64Dig, b64Slash) {
				return true
			}
			b64Run, b64Upper, b64Lower, b64Dig, b64Slash = 0, 0, 0, 0, 0
			continue
		}
		b64Run++
		switch {
		case c >= 'A' && c <= 'Z':
			b64Upper++
		case c >= 'a' && c <= 'z':
			b64Lower++
		case c >= '0' && c <= '9':
			b64Dig++
		case c == '/':
			b64Slash++
		}
	}
	return false
}

// wasteB64Complete reports whether the base64 run ending at i is an opaque
// blob: mixed case + digits with low slash density (unlike URL/file paths).
// Runs adjacent to '_' (snake_case) are rejected.
func wasteB64Complete(trimmed string, i int, c byte, b64Run, b64Upper, b64Lower, b64Dig, b64Slash int) bool {
	adjUnder := (i < len(trimmed) && c == '_') || (i-b64Run-1 >= 0 && trimmed[i-b64Run-1] == '_')
	return !adjUnder && b64Run >= 48 && b64Upper >= 4 && b64Lower >= 4 &&
		b64Dig >= 4 && b64Slash <= b64Run/12
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }

func isTimestampLogLine(trimmed string) bool {
	if len(trimmed) < 8 {
		return false
	}
	// ISO date YYYY-MM-DD or Go stdlib YYYY/MM/DD (optionally bracketed)
	s := trimmed
	if s[0] == '[' && len(s) >= 10 {
		s = s[1:]
	}
	return isISODatePrefix(s) || isClockPrefix(s) || isSyslogPrefix(trimmed)
}

// isISODatePrefix matches a leading YYYY-MM-DD or YYYY/MM/DD date.
func isISODatePrefix(s string) bool {
	return len(s) >= 10 &&
		(s[0] == '1' || s[0] == '2') && isDigitByte(s[1]) && isDigitByte(s[2]) && isDigitByte(s[3]) &&
		((s[4] == '-' && s[7] == '-') || (s[4] == '/' && s[7] == '/')) &&
		isDigitByte(s[5]) && isDigitByte(s[6]) && isDigitByte(s[8]) && isDigitByte(s[9])
}

// isClockPrefix matches a leading HH:MM:SS timestamp.
func isClockPrefix(s string) bool {
	return len(s) >= 8 &&
		isDigitByte(s[0]) && isDigitByte(s[1]) && s[2] == ':' &&
		isDigitByte(s[3]) && isDigitByte(s[4]) && s[5] == ':' &&
		isDigitByte(s[6]) && isDigitByte(s[7])
}

// isSyslogPrefix matches "Jan 02 15:04:05 ..." style syslog timestamps.
func isSyslogPrefix(trimmed string) bool {
	if len(trimmed) < 15 || trimmed[3] != ' ' || trimmed[6] != ' ' || trimmed[9] != ':' || trimmed[12] != ':' ||
		!isDigitByte(trimmed[7]) || !isDigitByte(trimmed[8]) || !isDigitByte(trimmed[10]) || !isDigitByte(trimmed[11]) {
		return false
	}
	switch trimmed[:3] {
	case "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec":
		return true
	}
	return false
}

func isImportDecl(body string) bool {
	return hasAnyPrefix(body, importWords)
}

func isCommentLine(body string) bool {
	return strings.HasPrefix(body, "//") || strings.HasPrefix(body, "/*") ||
		strings.HasPrefix(body, "* ") || strings.HasPrefix(body, "# ") ||
		strings.HasPrefix(body, "-- ") || body == "#" || body == "*" || body == "*/"
}

func isNoiseLogLine(trimmed, lower, body string) bool {
	if containsAny(lower, errorWords) {
		return false
	}
	return containsAny(lower, noiseLogWords) || strings.HasPrefix(body, "ok\t") || strings.HasPrefix(body, "pass ")
}

func isClosingPunct(body string) bool {
	if len(body) == 0 || len(body) > 6 {
		return false
	}
	if body == "end" || body == "fi" || body == "done" {
		return true
	}
	for _, r := range body {
		if !strings.ContainsRune("{}[]();,", r) {
			return false
		}
	}
	return true
}

func hasURLOrSHA(s string) bool {
	if strings.Contains(s, "http://") || strings.Contains(s, "https://") {
		return true
	}
	// Check for 7-40 char hex commit SHA containing both digits and a-f
	run, hasD, hasA := 0, false, false
	for i := 0; i <= len(s); i++ {
		if i < len(s) && isHex(s[i]) {
			run++
			if s[i] >= '0' && s[i] <= '9' {
				hasD = true
			} else {
				hasA = true
			}
		} else {
			if shaRunComplete(s, i, run, hasD, hasA) {
				return true
			}
			run, hasD, hasA = 0, false, false
		}
	}
	return false
}

// shaRunComplete reports whether the hex run ending at i forms a commit-SHA
// candidate: 7-40 hex chars with both digits and a-f, on word boundaries.
func shaRunComplete(s string, i, run int, hasD, hasA bool) bool {
	if run < 7 || run > 40 || !hasD || !hasA {
		return false
	}
	prevOK := i-run-1 < 0 || !isAlphaNumOrUnder(s[i-run-1])
	nextOK := i >= len(s) || !isAlphaNumOrUnder(s[i])
	return prevOK && nextOK
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func hasPath(s string) bool {
	if !strings.ContainsAny(s, "/\\") {
		return false
	}
	for _, fld := range strings.Fields(s) {
		fld = strings.Trim(fld, "\"'`(),;:[]")
		slash := strings.LastIndexAny(fld, "/\\")
		if slash >= 0 && slash < len(fld)-1 && strings.Contains(fld[slash:], ".") &&
			strings.IndexFunc(fld, unicode.IsLetter) >= 0 {
			return true
		}
	}
	return false
}

func hasPathLine(s string) bool {
	for i := 1; i+1 < len(s); i++ {
		if s[i] != ':' || s[i+1] < '0' || s[i+1] > '9' {
			continue
		}
		j := i
		for j > 0 && i-j < 8 && (s[j-1] >= 'a' && s[j-1] <= 'z' || s[j-1] >= 'A' && s[j-1] <= 'Z') {
			j--
		}
		if j < i && j >= 2 && s[j-1] == '.' && s[j-2] != '.' && s[j-2] != ' ' {
			return true
		}
	}
	return false
}

func isSection(body, trimmed string) bool {
	if strings.HasPrefix(body, "[") && strings.HasSuffix(body, "]") ||
		strings.HasPrefix(body, "==>") || strings.HasPrefix(body, "file:") {
		return true
	}
	if len(body) < 80 && strings.HasSuffix(body, ":") && !strings.ContainsAny(body, "(){}=") {
		return true
	}
	letters, uppers := 0, 0
	for _, r := range trimmed {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				uppers++
			}
		}
	}
	return letters >= 4 && letters == uppers && len(trimmed) < 60
}

func isKeyValue(body string) bool {
	i := 0
	for i < len(body) && (body[i] == '_' || body[i] == '.' || body[i] == '-' ||
		body[i] >= 'a' && body[i] <= 'z' || body[i] >= '0' && body[i] <= '9') {
		i++
	}
	if i == 0 {
		return false
	}
	for i < len(body) && body[i] == ' ' {
		i++
	}
	return i+1 < len(body) && (body[i] == ':' || body[i] == '=') && body[i+1] != '='
}

func numbered(body string) bool {
	i := 0
	for i < len(body) && body[i] >= '0' && body[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(body) && (body[i] == '.' || body[i] == ')') && body[i+1] == ' '
}
