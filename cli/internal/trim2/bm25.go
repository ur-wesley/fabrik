package trim2

import (
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
)

const (
	bm25K1 = 1.5
	bm25B  = 0.75
)

// bm25Query is the query side of BM25: the sorted query terms and their dense
// indices. The embedded model expects this exact term order, so the per-doc
// float sums always run in the same sequence.
//
// Only the query's own terms ever contribute, so the terms are mapped to dense
// indices 0..Q-1 and each doc contributes one flat [doc][term] frequency slice:
// no per-doc map, no document-wide vocabulary, no strings.Builder.
type bm25Query struct {
	terms []string
	qIdx  map[string]int
}

// newBM25Query tokenises the query and fixes its term order.
func newBM25Query(query string) *bm25Query {
	queryTerms := bm25TermFreq(query)
	q := &bm25Query{}
	if len(queryTerms) == 0 {
		return q
	}
	// A fixed term order: float addition is not associative, and callers break
	// score ties with exact equality, so map order must not move a score.
	q.terms = slices.Sorted(maps.Keys(queryTerms))
	q.qIdx = make(map[string]int, len(q.terms))
	for i, term := range q.terms {
		q.qIdx[term] = i
	}
	return q
}

// score turns per-doc term frequencies, document frequencies and doc lengths
// into unnormalized BM25 scores, comparable only within the slice.
func (q *bm25Query) score(tf, df, docLen []int32) []float64 {
	docs := len(docLen)
	out := make([]float64, docs)
	qn := len(q.terms)
	if qn == 0 || docs == 0 {
		return out
	}
	totalLen := 0
	for _, d := range docLen {
		totalLen += int(d)
	}
	avgdl := 1.0
	if totalLen > 0 {
		avgdl = float64(totalLen) / float64(docs)
	}
	for i := range docs {
		docTF := tf[i*qn : (i+1)*qn]
		for k := range q.terms {
			f := float64(docTF[k])
			if f == 0 {
				continue
			}
			idf := math.Log(1 + (float64(docs)-float64(df[k])+0.5)/(float64(df[k])+0.5))
			denom := f + bm25K1*(1-bm25B+bm25B*float64(docLen[i])/avgdl)
			out[i] += idf * (f * (bm25K1 + 1)) / denom
		}
	}
	return out
}

// isBM25Byte reports whether c is a token byte: an ASCII letter, digit or '_',
// exactly matching unicode.IsLetter/IsDigit/'_' for the ASCII range.
func isBM25Byte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// isASCII reports whether every byte of s is below 0x80, so the byte scanner
// tokenizes exactly like the rune scanner.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// foldUnicodeBM25 folds one non-ASCII doc through the exact rune scanner and
// returns its doc length. ASCII docs are counted from the tokenizer's word list
// instead, which is byte-for-byte the same token set.
func foldUnicodeBM25(doc string, qIdx map[string]int, docTF, df []int32) int32 {
	freq := bm25TermFreq(doc)
	docLen := 0
	for term, count := range freq {
		docLen += count
		if idx, ok := qIdx[term]; ok {
			docTF[idx] = intToInt32(count)
			df[idx]++
		}
	}
	return intToInt32(docLen)
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

func bm25TermFreq(text string) map[string]int {
	freq := map[string]int{}
	var current strings.Builder
	var cjkRun []rune
	flush := func() {
		tok := current.String()
		if len(tok) >= 2 && !bm25Stopwords[tok] {
			freq[tok]++
		}
		current.Reset()
	}
	flushCJK := func() {
		if len(cjkRun) == 0 {
			return
		}
		if len(cjkRun) == 1 {
			// Single isolated CJK char: emit only if preceded/followed alone is rarely useful; skip to match len>=2.
			cjkRun = cjkRun[:0]
			return
		}
		for i := 0; i+1 < len(cjkRun); i++ {
			freq[string(cjkRun[i:i+2])]++
		}
		cjkRun = cjkRun[:0]
	}
	for _, r := range strings.ToLower(text) {
		if isCJK(r) {
			flush()
			cjkRun = append(cjkRun, r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			flushCJK()
			current.WriteRune(r)
		} else {
			flush()
			flushCJK()
		}
	}
	flush()
	flushCJK()
	return freq
}

//nolint:gochecknoglobals // read-only stopword table, intentionally package-level.
var bm25Stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "for": true, "from": true, "how": true, "in": true,
	"is": true, "it": true, "of": true, "on": true, "or": true, "that": true,
	"the": true, "this": true, "to": true, "was": true, "what": true, "when": true,
	"where": true, "which": true, "who": true, "why": true, "with": true,
}
