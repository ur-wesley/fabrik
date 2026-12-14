package trim2

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// tokenizer carries reusable scratch buffers so tokenizing one line does not
// allocate a lowercase copy or a []rune per token. A zero tokenizer is ready
// to use; a tokenizer is never safe for concurrent use.
type tokenizer struct {
	intern tokenInterner // canonical lowercased token strings
	lower  []byte        // lowercased ASCII token scratch
	parts  []string      // splitIdent parts scratch
	words  []string      // word scratch for callers that discard the word list
}

// internLimit caps the token interning table, so a context with a huge unique
// vocabulary cannot pin an unbounded map.
const internLimit = 1 << 16

// tokenInterner hands out one string per distinct lowercased token, so a
// context reuses its vocabulary's strings instead of allocating a fresh
// lowercased copy of every upper-case token on every line. Lookups take a byte
// slice, which the compiler converts without allocating; only a brand-new
// vocabulary entry allocates.
type tokenInterner struct {
	seen map[string]string
}

// intern returns the canonical string for b.
func (ti *tokenInterner) intern(b []byte) string {
	if s, ok := ti.seen[string(b)]; ok {
		return s
	}
	s := string(b)
	if ti.seen == nil {
		ti.seen = make(map[string]string, 64)
	}
	if len(ti.seen) < internLimit {
		ti.seen[s] = s
	}
	return s
}

// Shared stopword table for word tokens.
//
//nolint:gochecknoglobals // read-only stopword table, intentionally package-level.
var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "for": true, "from": true, "how": true, "in": true,
	"is": true, "it": true, "of": true, "on": true, "or": true, "that": true,
	"the": true, "this": true, "to": true, "was": true, "what": true, "when": true,
	"where": true, "which": true, "who": true, "why": true, "with": true,
}

// tokenize splits a line into lowercased words and the extra sub-identifier
// terms they contribute. Both slices are new; retained callers (per-line word
// tables) may keep them.
func tokenize(s string) (words, terms []string) {
	var tk tokenizer
	return tk.tokenize(s, nil, nil)
}

// tokenize is tokenize with caller-owned output and scratch buffers.
func (tk *tokenizer) tokenize(s string, words, terms []string) ([]string, []string) {
	if isASCII(s) {
		return tk.tokenizeASCII(s, words, terms)
	}
	w, t := tokenizeUnicode(s)
	return append(words, w...), append(terms, t...)
}

// tokenizeScratch tokenizes into a reusable terms buffer; the result is only
// valid until the next call, so callers must consume it immediately.
func (tk *tokenizer) tokenizeScratch(s string, terms []string) (words, termsOut []string) {
	if isASCII(s) {
		words, termsOut = tk.tokenizeASCII(s, tk.words[:0], terms)
		tk.words = words
		return words, termsOut
	}
	words, newTerms := tokenizeUnicode(s)
	return words, append(terms, newTerms...)
}

// tokenizeASCII is the fast path for lines whose bytes are all below 0x80. It
// reproduces tokenizeUnicode exactly: tokens are maximal runs of ASCII letters,
// digits and '_', lowercased, at least two bytes long, with stopwords dropped,
// and every kept word also contributes its camelCase/snake_case parts.
func (tk *tokenizer) tokenizeASCII(s string, words, terms []string) ([]string, []string) {
	if words == nil {
		words = make([]string, 0, tokenCapacity(s))
	}
	if terms == nil {
		terms = make([]string, 0, tokenCapacity(s))
	}
	start := -1
	for i := 0; i < len(s); i++ {
		if isTokenByte(s[i]) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			words, terms = tk.addToken(s[start:i], words, terms)
			start = -1
		}
	}
	if start >= 0 {
		words, terms = tk.addToken(s[start:], words, terms)
	}
	return words, terms
}

// tokenCapacity estimates the token count of a line from its byte length, so
// the word and term slices are built with one allocation instead of growing.
func tokenCapacity(s string) int {
	return len(s)/6 + 2
}

// addToken appends one raw ASCII token (and its sub-identifier parts) when it
// survives the length and stopword filters.
func (tk *tokenizer) addToken(raw string, words, terms []string) ([]string, []string) {
	if len(raw) < 2 {
		return words, terms
	}
	lower, changed := tk.lowerToken(raw)
	if changed {
		if stopwords[string(lower)] {
			return words, terms
		}
	} else if stopwords[raw] {
		return words, terms
	}
	word := raw
	if changed {
		word = tk.intern.intern(lower)
	}
	words = append(words, word)
	terms = append(terms, word)
	if !mayHaveParts(raw) {
		return words, terms
	}
	parts := tk.splitIdentASCII(raw)
	if len(parts) > 1 {
		for _, p := range parts {
			if len(p) >= 2 && !stopwords[p] {
				terms = append(terms, p)
			}
		}
	}
	return words, terms
}

// lowerToken returns the lowercased token in scratch, and whether the token
// actually contained an upper-case byte.
func (tk *tokenizer) lowerToken(raw string) (lower []byte, changed bool) {
	firstUpper := -1
	for i := 0; i < len(raw); i++ {
		if isUpperByte(raw[i]) {
			firstUpper = i
			break
		}
	}
	if firstUpper < 0 {
		return nil, false
	}
	buf := tk.lowerBuf(len(raw))
	copy(buf, raw[:firstUpper])
	for i := firstUpper; i < len(buf); i++ {
		buf[i] = lowerASCII(raw[i])
	}
	return buf, true
}

// lowerBuf returns a scratch byte slice of length n.
func (tk *tokenizer) lowerBuf(n int) []byte {
	if cap(tk.lower) < n {
		tk.lower = make([]byte, n)
	}
	tk.lower = tk.lower[:n]
	return tk.lower
}

// splitIdentASCII splits an ASCII identifier on '_', camelCase and digit
// boundaries. The parts are lowercased and only valid until the next call.
func (tk *tokenizer) splitIdentASCII(raw string) []string {
	parts := tk.parts[:0]
	start := 0
	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == '_':
			parts = tk.appendPart(parts, raw, start, i)
			start = i + 1
		case i == start || i == 0:
			// The first byte of a part never cuts.
		case isLowerByte(raw[i-1]) && isUpperByte(raw[i]):
			parts = tk.appendPart(parts, raw, start, i)
			start = i
		case isUpperByte(raw[i-1]) && isUpperByte(raw[i]) && i+1 < len(raw) && isLowerByte(raw[i+1]):
			parts = tk.appendPart(parts, raw, start, i)
			start = i
		case isDigitByte(raw[i-1]) != isDigitByte(raw[i]) && raw[i-1] != '_':
			parts = tk.appendPart(parts, raw, start, i)
			start = i
		}
	}
	parts = tk.appendPart(parts, raw, start, len(raw))
	tk.parts = parts
	return parts
}

// appendPart appends the lowercased raw[start:end] when the range is non-empty.
func (tk *tokenizer) appendPart(parts []string, raw string, start, end int) []string {
	if end <= start {
		return parts
	}
	part := raw[start:end]
	for i := 0; i < len(part); i++ {
		if isUpperByte(part[i]) {
			buf := tk.lowerBuf(len(part))
			copy(buf, part[:i])
			for k := i; k < len(buf); k++ {
				buf[k] = lowerASCII(part[k])
			}
			return append(parts, tk.intern.intern(buf))
		}
	}
	return append(parts, part)
}

func tokenizeUnicode(s string) (words, terms []string) {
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

// mayHaveParts reports whether a word can contain camelCase, snake_case or
// digit-separated sub-identifiers worth splitting.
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

// splitIdent splits a rune identifier on '_', camelCase and digit boundaries.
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

// dedupe drops repeated strings, keeping first-occurrence order.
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

// ngrams builds the query's word bigram and trigram sets. Array keys keep the
// lookups allocation-free and exactly as discriminating as the previous
// space-joined strings (a token never contains a space).
func ngrams(words []string) (bi map[[2]string]bool, tri map[[3]string]bool) {
	bi, tri = map[[2]string]bool{}, map[[3]string]bool{}
	for j := 0; j+1 < len(words); j++ {
		bi[[2]string{words[j], words[j+1]}] = true
		if j+2 < len(words) {
			tri[[3]string{words[j], words[j+1], words[j+2]}] = true
		}
	}
	return bi, tri
}

// compoundTerms collects structured query tokens (paths, dotted names,
// camelCase) that are worth matching as a unit.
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

// countFields counts whitespace-separated fields exactly like
// len(strings.Fields(s)) without allocating a slice.
func countFields(s string) int {
	if isASCII(s) || !hasNonASCIIWhitespace(s) {
		return countFieldsASCII(s)
	}
	return len(strings.Fields(s))
}

// hasNonASCIIWhitespace reports whether s holds a rune that unicode.IsSpace
// accepts but the ASCII scanner does not split on (U+00A0, U+2000..U+200A,
// U+2028, U+2029, U+202F, U+205F, U+3000, ...). When it is false, splitting on
// the ASCII space bytes yields exactly the same fields as strings.Fields.
func hasNonASCIIWhitespace(s string) bool {
	if isASCII(s) {
		return false
	}
	for _, r := range s {
		if r >= utf8.RuneSelf && unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

// countFieldsASCII counts ASCII whitespace runs (the bytes unicode.IsSpace
// accepts below 0x80).
func countFieldsASCII(s string) int {
	count, inField := 0, false
	for i := 0; i < len(s); i++ {
		if isSpaceByte(s[i]) {
			inField = false
			continue
		}
		if !inField {
			count++
			inField = true
		}
	}
	return count
}

// isSpaceByte matches unicode.IsSpace for ASCII bytes.
func isSpaceByte(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

func isTokenByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func isUpperByte(c byte) bool { return c >= 'A' && c <= 'Z' }

func isLowerByte(c byte) bool { return c >= 'a' && c <= 'z' }
