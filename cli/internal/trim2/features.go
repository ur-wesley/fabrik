package trim2

import (
	"runtime"
	"strings"
	"sync"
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
func LineFeaturesWithAux(context, query string) ([]string, [][]float32, *Stage2Aux) {
	lines, rows, aux, _ := lineFeaturesWithAux(context, query, false)
	return lines, rows, aux
}

// rowFlatPool recycles the Stage-1 and Stage-2 feature matrices between calls.
// They are filled once and only read until the score pass finishes, so a pooled
// arena removes roughly 5 MB of per-call allocation on a 50k-token context.
//
//nolint:gochecknoglobals // buffer pool like sync.Pool users in stdlib.
var rowFlatPool = sync.Pool{New: func() any { return new([]float32) }}

// acquireRowFlat returns a pool handle and a zeroed slice of length and
// capacity n. The matrix leaves some columns unwritten per row, so a reused
// buffer must be zeroed to look exactly like a fresh allocation.
func acquireRowFlat(n int) (*[]float32, []float32) {
	p := rowFlatPool.Get().(*[]float32)
	if cap(*p) < n {
		*p = make([]float32, n)
	} else {
		*p = (*p)[:n]
		clear(*p)
	}
	return p, *p
}

// releaseRowFlat returns an arena to the pool.
func releaseRowFlat(p *[]float32) {
	if p == nil {
		return
	}
	*p = (*p)[:0]
	rowFlatPool.Put(p)
}

// lineFeaturesWithAux is the shared body of LineFeaturesWithAux. When pooled is
// true the caller must call release before dropping rows.
func lineFeaturesWithAux(
	context, query string, pooled bool,
) (lines []string, rows [][]float32, aux *Stage2Aux, release func()) {
	st := &lineFeatureState{context: context, query: query}
	st.trimQuery()
	st.allocRows(pooled)
	st.initQuery()
	tailDiffers := st.tail != strings.TrimSpace(st.query)
	var ta *bm25Query
	if tailDiffers {
		ta = newBM25Query(st.tail)
	}
	st.fuseLines(newBM25Query(st.query), ta, tailDiffers)
	st.markQueryTerms()
	st.computeSubBM25()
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
	aux = &Stage2Aux{
		LineTerms: st.lineTerms,
		DF:        st.df,
		IDF:       st.idf,
		InQuery:   st.inQuery,
		TmplKeys:  st.tmplKeys,
		SecID:     st.secID,
		Headers:   st.headers,
		Blank:     st.blank,
	}
	if pooled {
		release = func() { releaseRowFlat(st.rowFlat) }
	}
	return st.lines, st.rows, aux, release
}

// lineFeatureState carries the intermediate state for lineFeaturesWithAux.
type lineFeatureState struct {
	tok              tokenizer
	ids              map[string]int32
	tmplLastIdx      map[string]int
	tmplCount        map[string]int
	dupCount         map[string]int
	trigrams         map[[3]string]bool
	bigrams          map[[2]string]bool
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
	rowFlat          *[]float32
	secLast          []int
	lines            []string
	trimmedLines     []string
	lowerLines       []string
	bodyLines        []string
	lineBiHits       []float64
	lineTriHits      []float64
	idArena          []int32
	tfArena          []termTF
	fuseOffsets      []int32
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
	crlfStripped     int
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

// allocRows splits the context and allocates one feature row per line. A
// pooled arena backs the rows when the caller scores and discards them.
func (st *lineFeatureState) allocRows(pooled bool) {
	st.lines = strings.Split(st.context, "\n")
	st.n = len(st.lines)
	st.rows = make([][]float32, st.n)
	size := st.n * nFeatures
	var flat []float32
	if pooled {
		st.rowFlat, flat = acquireRowFlat(size)
	} else {
		flat = make([]float32, size)
	}
	for i := range st.rows {
		st.rows[i] = flat[i*nFeatures : (i+1)*nFeatures]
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

// processLines computes every per-line feature row. Rows are written over
// disjoint index ranges in parallel; the only shared accumulators are integer
// tallies (merged in range order) and the float sums, which are folded
// sequentially in line order so every score stays bit-identical.
func (st *lineFeatureState) processLines() {
	firstTmpl, firstDup := st.firstOccurrences()
	n := len(st.lines)
	workers := min(runtime.GOMAXPROCS(0), n/64)
	if workers <= 1 {
		var tallies lineKindTallies
		for i := range n {
			st.processLine(i, firstTmpl, firstDup, &tallies)
		}
		st.tallies = tallies
	} else {
		locals := make([]lineKindTallies, workers)
		var wg sync.WaitGroup
		chunk := (n + workers - 1) / workers
		for w := range workers {
			lo := w * chunk
			hi := min(lo+chunk, n)
			if lo >= hi {
				break
			}
			wg.Add(1)
			go func(lo, hi int, tallies *lineKindTallies) {
				defer wg.Done()
				for i := lo; i < hi; i++ {
					st.processLine(i, firstTmpl, firstDup, tallies)
				}
			}(lo, hi, &locals[w])
		}
		wg.Wait()
		var merged lineKindTallies
		for i := range locals {
			merged.add(locals[i])
		}
		st.tallies = merged
	}
	for i := range n {
		st.accumulateLineSums(i)
	}
}

// processLine writes one line's retrieval, kind, template and position rows.
func (st *lineFeatureState) processLine(i int, firstTmpl, firstDup []bool, tallies *lineKindTallies) {
	line := st.lines[i]
	lc := st.lineCoverageOf(i)
	st.cover[i] = ratio(lc.covIDF, st.qIDFSum)
	st.compound[i] = lc.hits
	st.writeRetrievalFeatures(i, line, lc)
	st.writeKindFeatures(i, lc, tallies)
	st.writeTemplateFeatures(i, firstTmpl, firstDup)
	st.writePositionFeatures(i, line)
}

// firstOccurrences precomputes which line first shows each template and dup key,
// replacing the two seen-maps the sequential pass used to carry.
func (st *lineFeatureState) firstOccurrences() (firstTmpl, firstDup []bool) {
	firstTmpl = make([]bool, st.n)
	firstDup = make([]bool, st.n)
	tmplSeen := make(map[string]bool, len(st.tmplCount))
	dupSeen := make(map[string]bool, len(st.dupCount))
	for i := range st.n {
		if !tmplSeen[st.tmplKeys[i]] {
			tmplSeen[st.tmplKeys[i]] = true
			firstTmpl[i] = true
		}
		if !dupSeen[st.trimmedLines[i]] {
			dupSeen[st.trimmedLines[i]] = true
			firstDup[i] = true
		}
	}
	return firstTmpl, firstDup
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

// f turns a feature value into the row's float32 column type.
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
