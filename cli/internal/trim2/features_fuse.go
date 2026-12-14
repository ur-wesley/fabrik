package trim2

import (
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// initQuery fixes everything that depends only on the query: the retrieval
// tail, its words and sub-identifier terms, and the query-side n-grams,
// compounds and symbols. Running it before the line pass lets the pass use the
// n-gram sets immediately instead of tokenizing each line twice.
func (st *lineFeatureState) initQuery() {
	st.tail = queryTail(st.query)
	st.qWords, st.qTerms = st.tok.tokenize(st.query, nil, nil)
	st.qTerms = dedupe(st.qTerms)
	st.bigrams, st.trigrams = ngrams(st.qWords)
	st.compounds = compoundTerms(st.query)
	st.tailCompounds = compoundTerms(st.tail)
	st.caseSyms = exactCaseSymbols(st.query)
	st.qBasenames = queryBasenames(st.query)
	st.qPathDirs = queryPathDirs(st.query)
	st.qCharTris = queryCharTrigrams(st.qWords)
}

// fuseMinLinesPerWorker is the smallest line range worth a worker of its own;
// below it the chunk setup costs more than the scan it would split.
const fuseMinLinesPerWorker = 128

// fuseChunk is one worker's slice of the per-line scan. It owns a chunk-local
// tokenizer, template cache and term interner, so the scan itself needs no
// locks; the merge afterwards replays the chunks in line order and turns the
// chunk-local term ids into the document-wide ids of st.ids/st.df.
type fuseChunk struct {
	lo, hi    int
	tok       tokenizer
	tmpl      tmplCache
	local     map[string]int32
	terms     []string
	ids       []int32
	offs      []int32
	subLen    []int32
	dupCount  map[string]int
	tmplCount map[string]int
	tmplLast  map[string]int
	allNums   []float64
	scratch   []string
	qDF, tDF  []int32
	sumLen    int64
	nonBlank  int
	gutter    int
	crlf      int
}

// fuseLines is the single per-line pass: it tokenizes each line once and fills
// the sub-identifier term index, both BM25 term-frequency tables, the n-gram
// hits, and every surface field (blank, indent, template, numbers).
//
// Long contexts are scanned in parallel chunks with chunk-local tokenizers and
// caches; the per-line surfaces are written to disjoint indices, and every
// document-wide structure (term ids in first-appearance order, df counts,
// template counts, BM25 document frequencies, numbers) is merged afterwards in
// line order. The result is therefore exactly what one sequential pass builds:
// every id, float sum and output byte matches.
func (st *lineFeatureState) fuseLines(qa, ta *bm25Query, tailDiffers bool) {
	n := st.n
	st.initSurfaceBuffers(n)
	st.ids = map[string]int32{}
	st.lineSubLen = make([]int, n)

	q := len(qa.terms)
	var qTF, qDF, qLen []int32
	if q > 0 {
		qTF = make([]int32, n*q)
		qDF = make([]int32, q)
		qLen = make([]int32, n)
	}
	tq := 0
	if tailDiffers {
		tq = len(ta.terms)
	}
	var tTF, tDF, tLen []int32
	if tq > 0 {
		tTF = make([]int32, n*tq)
		tDF = make([]int32, tq)
		tLen = make([]int32, n)
	}

	chunks := st.fuseChunks(qa, ta, q, tq, qTF, qDF, qLen, tTF, tDF, tLen)
	st.mergeFuseChunks(chunks, qDF, tDF)

	st.lineTerms = make([][]int32, n)
	st.lineTFs = make([][]termTF, n)
	for i := range n {
		st.lineTerms[i] = st.idArena[st.fuseOffsets[i]:st.fuseOffsets[i+1]]
		st.lineTFs[i] = st.tfArena[st.fuseOffsets[i]:st.fuseOffsets[i+1]]
	}
	st.idf = make([]float64, len(st.df))
	for id, d := range st.df {
		st.idf[id] = math.Log(1 + (float64(n)-float64(d)+0.5)/(float64(d)+0.5))
	}
	st.normCtxLen = len(st.context) - st.crlfStripped
	st.ctxBytesF = float64(max(1, st.normCtxLen))

	st.bm = qa.score(qTF, qDF, qLen)
	if tailDiffers {
		st.bmTail = ta.score(tTF, tDF, tLen)
	} else {
		st.bmTail = st.bm
	}
	st.bmMax, st.tailMax = maxOf(st.bm), maxOf(st.bmTail)
}

// fuseChunks runs the per-line scan over up to GOMAXPROCS chunks and returns
// them in line order. Every chunk writes only its own line range.
func (st *lineFeatureState) fuseChunks(
	qa, ta *bm25Query, q, tq int, qTF, qDF, qLen, tTF, tDF, tLen []int32,
) []fuseChunk {
	workers := min(runtime.GOMAXPROCS(0), st.n/fuseMinLinesPerWorker)
	if workers < 1 {
		workers = 1
	}
	chunks := make([]fuseChunk, workers)
	active := 0
	chunkLines := (st.n + workers - 1) / workers
	var wg sync.WaitGroup
	for w := range workers {
		lo := w * chunkLines
		if lo >= st.n {
			break
		}
		hi := min(lo+chunkLines, st.n)
		c := &chunks[active]
		c.lo, c.hi = lo, hi
		active++
		wg.Add(1)
		go func(c *fuseChunk) {
			defer wg.Done()
			c.run(st, qa, ta, q, tq, qTF, qDF, qLen, tTF, tDF, tLen)
		}(c)
	}
	wg.Wait()
	return chunks[:active]
}

// run scans lines lo..hi, writing the per-line surfaces straight into st and
// collecting the chunk-local term ids and counts the merge needs.
func (c *fuseChunk) run(
	st *lineFeatureState, qa, ta *bm25Query, q, tq int, qTF, qDF, qLen, tTF, tDF, tLen []int32,
) {
	span := c.hi - c.lo
	c.local = make(map[string]int32, span)
	c.dupCount = make(map[string]int, span/2+1)
	c.tmplCount = make(map[string]int, span/2+1)
	c.tmplLast = make(map[string]int, span/2+1)
	c.ids = make([]int32, 0, span*8)
	c.offs = make([]int32, 1, span+1)
	c.subLen = make([]int32, span)
	if q > 0 {
		c.qDF = make([]int32, q)
	}
	if tq > 0 {
		c.tDF = make([]int32, tq)
	}

	for i := c.lo; i < c.hi; i++ {
		line := st.lines[i]
		words, terms := c.tok.tokenizeScratch(line, c.scratch[:0])
		c.scratch = terms
		st.lineBiHits[i], st.lineTriHits[i] = st.ngramHits(words)

		// BM25 term frequencies: the tokenizer's word list is exactly the BM25
		// token set for ASCII lines, so only non-ASCII lines take the rune
		// scanner that lowercases before segmenting.
		if q > 0 {
			if isASCII(line) {
				docTF := qTF[i*q : (i+1)*q]
				for _, w := range words {
					if idx, ok := qa.qIdx[w]; ok {
						if docTF[idx] == 0 {
							c.qDF[idx]++
						}
						docTF[idx]++
					}
				}
				qLen[i] = intToInt32(len(words))
			} else {
				qLen[i] = foldUnicodeBM25(line, qa.qIdx, qTF[i*q:(i+1)*q], c.qDF)
			}
		}
		if tq > 0 {
			if isASCII(line) {
				docTF := tTF[i*tq : (i+1)*tq]
				for _, w := range words {
					if idx, ok := ta.qIdx[w]; ok {
						if docTF[idx] == 0 {
							c.tDF[idx]++
						}
						docTF[idx]++
					}
				}
				tLen[i] = intToInt32(len(words))
			} else {
				tLen[i] = foldUnicodeBM25(line, ta.qIdx, tTF[i*tq:(i+1)*tq], c.tDF)
			}
		}

		// Sub-identifier term ids, chunk-local here and replayed in line order by
		// the merge, which is what fixes the document-wide first-appearance ids.
		for _, t := range terms {
			id, ok := c.local[t]
			if !ok {
				id = intToInt32(len(c.terms))
				c.local[t] = id
				c.terms = append(c.terms, t)
			}
			c.ids = append(c.ids, id)
		}
		c.offs = append(c.offs, intToInt32(len(c.ids)))
		c.subLen[i-c.lo] = intToInt32(len(terms))

		// Surface fields.
		lineNoCR := strings.TrimSuffix(line, "\r")
		if len(lineNoCR) < len(line) {
			c.crlf++
		}
		trimmed := strings.TrimSpace(lineNoCR)
		st.trimmedLines[i] = trimmed
		lower := strings.ToLower(trimmed)
		st.lowerLines[i] = lower
		st.blank[i] = trimmed == ""
		body, g := stripLineNumberInfo(lineNoCR)
		if g {
			st.bodyLines[i] = strings.ToLower(strings.TrimSpace(body))
		} else {
			// No gutter: body is lineNoCR, so its trimmed lowercase body is
			// exactly the line's lowercase form already computed above.
			st.bodyLines[i] = lower
		}
		st.hasGutter[i] = g
		if g {
			c.gutter++
		}
		st.indent[i] = indentOf(lineNoCR)
		if st.blank[i] {
			c.dupCount[""]++
			st.tmplKeys[i] = ""
			c.tmplCount[""]++
			continue
		}
		c.nonBlank++
		c.sumLen += int64(len(lineNoCR))
		c.dupCount[trimmed]++
		tk := c.tmpl.template(strings.TrimSpace(body))
		st.tmplKeys[i] = tk
		c.tmplCount[tk]++
		c.tmplLast[tk] = i
		if mx, ok := maxNumberInLine(body); ok {
			st.lineMaxNum[i] = mx
			c.allNums = append(c.allNums, mx)
		}
	}
}

// mergeFuseChunks replays the chunks in line order and turns their chunk-local
// term ids into the document-wide ids, exactly as one sequential pass would
// assign them. It also folds every order-insensitive count (df, document
// frequencies, template and duplicate counts, template last index, numbers)
// and the per-line id/tf arenas in line order.
func (st *lineFeatureState) mergeFuseChunks(chunks []fuseChunk, qDF, tDF []int32) {
	n := st.n
	offsets := make([]int32, n+1)
	arenaLen := 0
	for ci := range chunks {
		arenaLen += len(chunks[ci].ids)
	}
	idArena := make([]int32, 0, arenaLen)
	tfArena := make([]termTF, 0, arenaLen)
	var allNums []float64
	var set []int32
	var tfs []termTF
	var global []int32
	totalSubLen := 0
	sumLen := int64(0)
	for ci := range chunks {
		c := &chunks[ci]
		gm := make([]int32, len(c.terms))
		for k := range gm {
			gm[k] = -1
		}
		for i := c.lo; i < c.hi; i++ {
			raw := c.ids[c.offs[i-c.lo]:c.offs[i-c.lo+1]]
			global = global[:0]
			for _, lid := range raw {
				g := gm[lid]
				if g < 0 {
					if existing, ok := st.ids[c.terms[lid]]; ok {
						g = existing
					} else {
						g = intToInt32(len(st.df))
						st.df = append(st.df, 0)
						st.ids[c.terms[lid]] = g
					}
					gm[lid] = g
				}
				global = append(global, g)
			}
			slices.Sort(global)
			set, tfs = set[:0], tfs[:0]
			for k := 0; k < len(global); {
				id := global[k]
				j := k + 1
				for j < len(global) && global[j] == id {
					j++
				}
				set = append(set, id)
				tfs = append(tfs, termTF{id: id, tf: intToInt32(j - k)})
				st.df[id]++
				k = j
			}
			idArena = append(idArena, set...)
			tfArena = append(tfArena, tfs...)
			offsets[i+1] = intToInt32(len(idArena))
			st.lineSubLen[i] = int(c.subLen[i-c.lo])
			totalSubLen += int(c.subLen[i-c.lo])
		}
		// The outlier threshold sorts allNums before reading it, so the numbers
		// can arrive chunk by chunk in line order without moving a quantile.
		allNums = append(allNums, c.allNums...)
		sumLen += c.sumLen
		st.nonBlankCount += c.nonBlank
		st.gutterCount += c.gutter
		st.crlfStripped += c.crlf
		for k, v := range c.dupCount {
			st.dupCount[k] += v
		}
		for k, v := range c.tmplCount {
			st.tmplCount[k] += v
		}
		for k, v := range c.tmplLast {
			if cur, ok := st.tmplLastIdx[k]; !ok || v > cur {
				st.tmplLastIdx[k] = v
			}
		}
		for k := range c.qDF {
			qDF[k] += c.qDF[k]
		}
		for k := range c.tDF {
			tDF[k] += c.tDF[k]
		}
	}
	st.sumLineLen = float64(sumLen)
	st.totalSubLen = totalSubLen
	st.allNums = allNums
	st.idArena = idArena
	st.tfArena = tfArena
	st.fuseOffsets = offsets
}
