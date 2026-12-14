package trim2

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// markQueryTerms flags indexed terms present in the query and its tail.
func (st *lineFeatureState) markQueryTerms() {
	st.inQuery = make([]bool, len(st.df))
	for _, t := range st.qTerms {
		if id, ok := st.ids[t]; ok {
			st.inQuery[id] = true
			st.qIDFSum += st.idf[id]
			st.found++
		}
	}
	_, tailTerms := st.tok.tokenize(st.tail, nil, nil)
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

// initSurfaceBuffers allocates the per-line slice and map surfaces the scan
// fills, so fuseLines stays a single pass over the lines.
func (st *lineFeatureState) initSurfaceBuffers(n int) {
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
	st.lineBiHits = make([]float64, n)
	st.lineTriHits = make([]float64, n)
	st.lineMaxNum = make([]float64, n)
}

// ngramHits counts one line's query word bigram and trigram hits. Counted here,
// while the tokenizer's word scratch is still live, so no per-line word slice
// has to be retained.
func (st *lineFeatureState) ngramHits(words []string) (bi, tri float64) {
	for j := 0; j+1 < len(words); j++ {
		if st.bigrams[[2]string{words[j], words[j+1]}] {
			bi++
		}
		if j+2 < len(words) && st.trigrams[[3]string{words[j], words[j+1], words[j+2]}] {
			tri++
		}
	}
	return bi, tri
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
	lc.bi = st.lineBiHits[i]
	lc.tri = st.lineTriHits[i]
	return lc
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
func (st *lineFeatureState) writeKindFeatures(i int, lc lineCoverage, tallies *lineKindTallies) {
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
		tallies.tally(r, bodyLower, trimmed, st.dupCount, diffAdd, diffDel,
			retCtrl, impDecl, closePunct, st.isErrOrFrame, i)
	}
}

// writeTemplateFeatures writes the duplication/template row features.
func (st *lineFeatureState) writeTemplateFeatures(i int, firstTmpl, firstDup []bool) {
	r := st.rows[i]
	trimmed := st.trimmedLines[i]
	r[fDup] = f(math.Log1p(float64(st.dupCount[trimmed] - 1)))
	tc := st.tmplCount[st.tmplKeys[i]]
	r[fTmpl] = f(math.Log1p(float64(max(0, tc-1))))
	if firstTmpl[i] {
		r[fTmplFirst] = 1
	}
	if tc > 0 {
		r[fTmplRarity] = f(1.0 / float64(tc))
	}
	if !st.blank[i] && st.tmplLastIdx[st.tmplKeys[i]] == i {
		r[fTmplLast] = 1
	}
	if firstDup[i] {
		r[fDupFirst] = 1
	}
	r[fTmplRunLen] = f(math.Log1p(float64(st.tmplRunLen[i])))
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
	if hasNonASCIIWhitespace(line) {
		return identifierDensityOf(strings.Fields(line))
	}
	total, idCnt := 0, 0
	for i := 0; i < len(line); {
		for i < len(line) && isSpaceByte(line[i]) {
			i++
		}
		if i >= len(line) {
			break
		}
		start := i
		for i < len(line) && !isSpaceByte(line[i]) {
			i++
		}
		total++
		if isIdentifierField(trimASCIICutset(line[start:i], identTrimCutset)) {
			idCnt++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(idCnt) / float64(total)
}

// identifierDensityOf is the allocation-permitting form for non-ASCII lines.
func identifierDensityOf(flds []string) float64 {
	if len(flds) == 0 {
		return 0
	}
	idCnt := 0
	for _, fld := range flds {
		if isIdentifierField(strings.Trim(fld, identTrimCutset)) {
			idCnt++
		}
	}
	return float64(idCnt) / float64(len(flds))
}

// identTrimCutset is the punctuation identifierDensity strips around fields.
const identTrimCutset = "\"'`()[]{}<>,.;:"

// isIdentifierField reports whether a field looks like a code identifier.
func isIdentifierField(fld string) bool {
	if len(fld) < 4 {
		return false
	}
	if strings.ContainsAny(fld, "_/.") {
		return true
	}
	for i := 1; i < len(fld); i++ {
		if fld[i-1] >= 'a' && fld[i-1] <= 'z' && fld[i] >= 'A' && fld[i] <= 'Z' {
			return true
		}
	}
	return false
}

// trimASCIICutset trims bytes from both ends that occur in the ASCII cutset,
// exactly like strings.Trim for that cutset.
func trimASCIICutset(s, cutset string) string {
	start, end := 0, len(s)
	for start < end && strings.IndexByte(cutset, s[start]) >= 0 {
		start++
	}
	for end > start && strings.IndexByte(cutset, s[end-1]) >= 0 {
		end--
	}
	return s[start:end]
}
