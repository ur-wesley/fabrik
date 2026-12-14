package trim2

import (
	"regexp"
	"strings"
	"unicode"
)

// codeUnit represents one top-level structural span in a source file (function,
// method, class, type/struct/interface block) or one hunk in a unified diff.
// Promoting relevance at unit granularity keeps target function bodies, control
// guards, and diff hunks intact for Edit/apply_patch instead of Swiss-cheesing
// the middle of a matched function.
type codeUnit struct {
	name    string
	start   int
	end     int
	fileHdr int
	isDiff  bool
}

var (
	goFuncNameRe = regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[|\()`)
	pyDefNameRe  = regexp.MustCompile(`^(?:async\s+)?(?:def|class)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	jsFnNameRe   = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:async\s+)?` +
		`(?:function|class|interface|type)\s+([A-Za-z_$][A-Za-z0-9_$]*)`)
	jsConstNameRe = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:const|let|var)\s+` +
		`([A-Za-z_$][A-Za-z0-9_$]*)\s*(?::[^=]+)?=\s*(?:async\s*)?(?:\(|[A-Za-z_$][A-Za-z0-9_$]*\s*=>` +
		`|function\b|React\.|forwardRef\b|memo\b)`)
	rustFnNameRe = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?` +
		`(?:fn|struct|enum|trait|impl)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	goTypeNameRe  = regexp.MustCompile(`^(?:type|var|const)\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	cssRuleNameRe = regexp.MustCompile(`^((?:\.|#|::?)[A-Za-z_-][A-Za-z0-9_-]*` +
		`|@(?:media|keyframes|supports)\s+[^{]+)\s*\{`)
	sqlDeclNameRe = regexp.MustCompile(`(?i)^(?:CREATE\s+(?:OR\s+REPLACE\s+)?(?:TABLE|POLICY|FUNCTION|VIEW` +
		`|INDEX|TRIGGER)\s+(?:IF\s+NOT\s+EXISTS\s+)?|ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?)` +
		`([A-Za-z_][A-Za-z0-9_."$]*)`)
	hclBlockRe = regexp.MustCompile(`^(?:resource|data)\s+"[^"]+"\s+"([^"]+)"\s*\{` +
		`|^(?:module|variable|output|provider)\s+"([^"]+)"\s*\{`)
)

func extractDeclName(tb string) (string, bool) {
	if !mayBeDecl(tb) {
		return "", false
	}
	if m := hclBlockRe.FindStringSubmatch(tb); len(m) == 3 {
		if m[1] != "" {
			return m[1], true
		}
		if m[2] != "" {
			return m[2], true
		}
	}
	for _, re := range []*regexp.Regexp{
		goFuncNameRe, pyDefNameRe, jsFnNameRe, jsConstNameRe, rustFnNameRe, goTypeNameRe, cssRuleNameRe, sqlDeclNameRe,
	} {
		if m := re.FindStringSubmatch(tb); len(m) == 2 {
			return strings.TrimSpace(m[1]), true
		}
	}
	return "", false
}

// mayBeDecl reports whether tb can begin any declaration form extractDeclName
// recognizes, so the regex chain never runs on ordinary lines.
func mayBeDecl(tb string) bool {
	if tb == "" {
		return false
	}
	switch tb[0] {
	case '.', '#', ':', '@':
		return true
	}
	switch firstWordLower(tb) {
	case "func", "async", "def", "class", "export", "default", "function", "interface",
		"type", "const", "let", "var", "pub", "fn", "struct", "enum", "trait", "impl",
		"resource", "data", "module", "variable", "output", "provider", "create", "alter":
		return true
	}
	return false
}

// firstWordLower lowercases the leading ASCII word of s without allocating.
func firstWordLower(s string) string {
	end := 0
	for end < len(s) && isWordByte(s[end]) {
		end++
	}
	for i := 0; i < end; i++ {
		if isUpperByte(s[i]) {
			return strings.ToLower(s[:end])
		}
	}
	return s[:end]
}

func isSQLDeclHeader(tb string) bool {
	word := firstWordLower(tb)
	if word != "create" && word != "alter" {
		return false
	}
	return sqlDeclNameRe.MatchString(tb)
}

// segmentCodeUnits partitions source code into top-level functions/classes/types
// in O(N) using declaration headers + indentation/brace depth, handling Claude
// Code `N→` gutters and multi-line signatures cleanly.
func segmentCodeUnits(lines []string, blank []bool, indent []int) []codeUnit {
	starts := scanDeclStarts(lines, blank, indent)
	if len(starts) == 0 {
		return nil
	}
	units := make([]codeUnit, 0, len(starts))
	n := len(lines)
	for k, st := range starts {
		limit := n - 1
		if k+1 < len(starts) {
			limit = starts[k+1].line - 1
		}
		end := codeUnitEnd(lines, blank, indent, st, limit)
		for end > st.line && blank[end] {
			end--
		}
		units = append(units, codeUnit{start: st.line, end: end, name: st.name, fileHdr: -1})
	}
	return units
}

// declStart is a declaration line that opens a code unit.
type declStart struct {
	name string
	line int
	base int
}

// scanDeclStarts finds declaration lines at top-level or class-method indent
// (<= 4 spaces / 1 tab).
func scanDeclStarts(lines []string, blank []bool, indent []int) []declStart {
	var starts []declStart
	for i := range lines {
		if blank[i] {
			continue
		}
		lineNoCR := strings.TrimSuffix(lines[i], "\r")
		body, _ := stripLineNumberInfo(lineNoCR)
		tb := strings.TrimSpace(body)
		// Only start units at top-level or class-method indent (<= 4 spaces / 1 tab)
		if indent[i] > 4 {
			continue
		}
		if name, ok := extractDeclName(tb); ok {
			starts = append(starts, declStart{line: i, name: name, base: indent[i]})
		}
	}
	return starts
}

// codeUnitEnd finds the last line of the unit starting at st, bounded by limit.
func codeUnitEnd(lines []string, blank []bool, indent []int, st declStart, limit int) int {
	end := limit
	braceDepth := 0
	sawOpenBrace := false
	headBody, _ := stripLineNumberInfo(strings.TrimSuffix(lines[st.line], "\r"))
	isSQL := isSQLDeclHeader(strings.TrimSpace(headBody))
	for j := st.line; j <= limit; j++ {
		if blank[j] {
			continue
		}
		lineNoCR := strings.TrimSuffix(lines[j], "\r")
		body, _ := stripLineNumberInfo(lineNoCR)
		tb := strings.TrimSpace(body)
		if isSQL {
			if strings.HasSuffix(tb, ";") {
				return j
			}
			continue
		}
		for _, r := range tb {
			if r == '{' {
				braceDepth++
				sawOpenBrace = true
			} else if r == '}' && braceDepth > 0 {
				braceDepth--
			}
		}
		if sawOpenBrace && braceDepth == 0 && j > st.line {
			return j
		}
		// Python/indent-based languages: stop if a non-blank line returns to <= baseIndent
		// after the signature header (ignoring multi-line signature closing `):`).
		if !sawOpenBrace && j > st.line && indent[j] <= st.base && isDedentEnd(tb) {
			return j - 1
		}
	}
	return end
}

// isDedentEnd reports whether a dedented line ends an indent-based unit.
func isDedentEnd(tb string) bool {
	return !strings.HasPrefix(tb, ")") && !strings.HasPrefix(tb, "]") &&
		!strings.HasPrefix(tb, "}") && !strings.HasPrefix(tb, "elif ") &&
		!strings.HasPrefix(tb, "else:") && !strings.HasPrefix(tb, "except") &&
		!strings.HasPrefix(tb, "finally:") && !strings.HasPrefix(tb, "@")
}

// segmentDiffHunks partitions a unified diff into `@@` hunks linked to their
// enclosing `diff --git` file header.
func segmentDiffHunks(lines []string) []codeUnit {
	n := len(lines)
	var units []codeUnit
	curFile := -1
	curHunk := -1
	for i := 0; i < n; i++ {
		tb := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
		if strings.HasPrefix(tb, "diff --git ") {
			if curHunk >= 0 {
				units = append(units, codeUnit{start: curHunk, end: i - 1, isDiff: true, fileHdr: curFile})
				curHunk = -1
			}
			curFile = i
			continue
		}
		if strings.HasPrefix(tb, "@@ ") || strings.HasPrefix(tb, "@@-") {
			if curHunk >= 0 {
				units = append(units, codeUnit{start: curHunk, end: i - 1, isDiff: true, fileHdr: curFile})
			}
			curHunk = i
		}
	}
	if curHunk >= 0 {
		units = append(units, codeUnit{start: curHunk, end: n - 1, isDiff: true, fileHdr: curFile})
	}
	return units
}

// buildWithinFileCallGraph maps each unit index to other unit indices defined in
// the same file that it calls or references by symbol name, enabling 2-hop
// relevance flow (e.g. ComputeFinalBill -> applyPlanRules -> lookupMultiplier,
// VerifyCredentials -> stampLastSeen, isDiffExtendedHeaderLine -> diffExtendedHeaderPrefixes).
func buildWithinFileCallGraph(lines []string, units []codeUnit) [][]int {
	if len(units) < 2 {
		return nil
	}
	nameToIdx := make(map[string][]int, len(units))
	isFuncDecl := make([]bool, len(units))
	for ui, u := range units {
		if len(u.name) >= 4 {
			nameToIdx[u.name] = append(nameToIdx[u.name], ui)
		}
		tb := strings.TrimSpace(strings.TrimSuffix(lines[u.start], "\r"))
		body, _ := stripLineNumberInfo(tb)
		bt := strings.TrimSpace(body)
		isFuncDecl[ui] = isFuncDeclLine(bt)
	}
	adj := make([][]int, len(units))
	for ui, u := range units {
		seen := map[int]bool{ui: true}
		for i := u.start; i <= u.end; i++ {
			lineNoCR := strings.TrimSuffix(lines[i], "\r")
			body, _ := stripLineNumberInfo(lineNoCR)
			for pos := 0; ; {
				name, end, isCall, ok := nextIdent(body, pos)
				if !ok {
					break
				}
				pos = end
				if !isCall && len(name) < 5 {
					continue
				}
				for _, target := range nameToIdx[name] {
					if seen[target] || !isCall && isFuncDecl[target] {
						continue
					}
					seen[target] = true
					adj[ui] = append(adj[ui], target)
				}
			}
		}
	}
	return adj
}

// nextIdent finds the next identifier at a word boundary in s[pos:]. It reports
// the identifier, the index just past it, and whether a call parenthesis
// follows after optional regex whitespace. Matching is identical to the former
// identCallRe / identWordRe pair, without running a regex.
func nextIdent(s string, pos int) (name string, end int, isCall, ok bool) {
	for i := pos; i < len(s); i++ {
		c := s[i]
		if !isIdentStartByte(c) {
			continue
		}
		if i > 0 && isWordByte(s[i-1]) {
			continue
		}
		j := i + 1
		for j < len(s) && isWordByte(s[j]) {
			j++
		}
		k := j
		for k < len(s) && isRegexSpace(s[k]) {
			k++
		}
		return s[i:j], j, k < len(s) && s[k] == '(', true
	}
	return "", len(s), false, false
}

func isIdentStartByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

func isWordByte(c byte) bool {
	return isIdentStartByte(c) || c >= '0' && c <= '9'
}

// isRegexSpace matches the regexp \s class for ASCII bytes.
func isRegexSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

// isFuncDeclLine reports whether tb declares a callable unit. The prefix guard
// keeps the four declaration regexes off non-declaration lines.
func isFuncDeclLine(tb string) bool {
	if !mayBeDecl(tb) {
		return false
	}
	return goFuncNameRe.MatchString(tb) || pyDefNameRe.MatchString(tb) ||
		jsFnNameRe.MatchString(tb) || rustFnNameRe.MatchString(tb)
}

// normalizeUnitTemplate maps a code unit or diff hunk into a canonical
// structural signature (stripping line-number gutters, replacing the unit's own
// name with <SELF>, and collapsing digit runs to #) so structurally identical
// boilerplate families (routine handlers, UI cards, CSS tiles, SQL migrations,
// mechanical diff hunks) are detected cleanly without grouping units whose
// control flow, operators, or clauses differ.
func normalizeUnitTemplate(unitLines []string, selfName string) string {
	var b strings.Builder
	b.Grow(256)
	for _, raw := range unitLines {
		body, _ := stripLineNumberInfo(strings.TrimSuffix(raw, "\r"))
		tb := strings.TrimSpace(body)
		if tb == "" {
			continue
		}
		if selfName != "" && len(selfName) >= 3 {
			tb = strings.ReplaceAll(tb, selfName, "<SELF>")
		}
		inDigits := false
		for _, r := range tb {
			if r >= '0' && r <= '9' {
				if !inDigits {
					b.WriteByte('#')
					inDigits = true
				}
				continue
			}
			inDigits = false
			b.WriteRune(r)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// unitHasRarePin reports whether any line of the unit mentions a query
// symbol/compound that is rare across units (at most 3 units), so unique
// target units are never mistaken for repetitive boilerplate.
func unitHasRarePin(
	lines []string, blank []bool, u codeUnit, qSyms, qComps []string, symUnitFreq, compUnitFreq map[string]int,
) bool {
	const rareCap = 3
	for i := u.start; i <= u.end; i++ {
		if blank[i] {
			continue
		}
		ln := lines[i]
		for _, s := range qSyms {
			if symUnitFreq[s] <= rareCap && strings.Contains(ln, s) {
				return true
			}
		}
		if len(qComps) > 0 {
			low := strings.ToLower(ln)
			for _, c := range qComps {
				if compUnitFreq[c] <= rareCap && strings.Contains(low, c) {
					return true
				}
			}
		}
	}
	return false
}

// propagateCallGraph runs 2-hop within-file call/reference propagation from
// hot units, then promotes concise reached helpers verbatim.
func propagateCallGraph(
	units []codeUnit, adj [][]int, unitPeak, propagated []float64, globalMax float64, blank []bool, out []float64,
) {
	hotThresh := max(0.08, 0.58*globalMax)
	for hop := range 2 {
		decay := 0.74
		if hop == 1 {
			decay = 0.60
		}
		// Snapshot prior-hop scores so declaration order never changes propagation.
		prev := make([]float64, len(units))
		for ui := range units {
			prev[ui] = max(unitPeak[ui], propagated[ui])
		}
		for ui, callees := range adj {
			src := prev[ui]
			if src < hotThresh {
				continue
			}
			for _, ci := range callees {
				cand := src * decay
				if cand > propagated[ci] {
					propagated[ci] = cand
				}
			}
		}
	}
	for ui, bonus := range propagated {
		if bonus <= 0 {
			continue
		}
		u := units[ui]
		uLen := u.end - u.start + 1
		if uLen > 65 {
			continue // only promote concise helper functions/tables verbatim
		}
		for i := u.start; i <= u.end; i++ {
			if blank[i] {
				continue
			}
			floor := bonus * 0.55
			if i == u.start {
				floor = bonus * 0.72
			}
			if floor > out[i] {
				out[i] = floor
			}
		}
		if bonus > unitPeak[ui] {
			unitPeak[ui] = bonus
		}
	}
}

// poolCompactUnit lifts a compact hot unit body proportionally to its peak
// so internal bug/formula/guard lines stay intact.
func poolCompactUnit(out []float64, blank []bool, u codeUnit, strength float64) {
	uLen := u.end - u.start + 1
	scale := 0.52
	if uLen > 55 {
		scale = 0.45
	}
	bodyFloor := min(0.55, scale*strength)
	sigFloor := min(0.75, 0.72*strength)
	for i := u.start; i <= u.end; i++ {
		if blank[i] {
			continue
		}
		target := bodyFloor
		if i == u.start {
			target = sigFloor
		}
		if target > out[i] {
			out[i] = target
		}
	}
}

// applyCodeUnitPooling boosts lines inside high-relevance functions/methods/types,
// propagates relevance along 2-hop within-file call/reference edges, folds
// repetitive boilerplate unit clusters, and gently folds clearly cold unrelated
// units so token budget concentrates on the units that actually answer the query.
func applyCodeUnitPooling(lines []string, scores []float64, blank []bool, indent []int, query string) []float64 {
	units := segmentCodeUnits(lines, blank, indent)
	if len(units) == 0 {
		return scores
	}
	n := len(scores)
	out := make([]float64, n)
	copy(out, scores)
	st := newCodePoolState(lines, blank, query, units, out)
	st.markDirectlyNamed()
	st.computeTemplateFrequencies()
	st.markPinsAndFoldBoilerplate()
	if !st.computeUnitPeaks() {
		return st.out
	}
	st.propagateCalls()
	st.poolHotUnits()
	st.foldColdUnits()
	return st.out
}

// codePoolState carries the mutable pooling state for one applyCodeUnitPooling call.
type codePoolState struct {
	compFreq map[string]int
	symFreq  map[string]int
	tmplFreq map[string]int
	qWordSet map[string]bool
	qLower   string
	tmpl     []string
	boiler   []bool
	qSyms    []string
	units    []codeUnit
	named    []bool
	lines    []string
	out      []float64
	hot      []bool
	blank    []bool
	hasPin   []bool
	qComps   []string
	peak     []float64
	mean     []float64
	reached  []float64
	global   float64
	n        int
}

// newCodePoolState collects the query vocabulary for the segmented units.
func newCodePoolState(
	lines []string, blank []bool, query string, units []codeUnit, out []float64,
) *codePoolState {
	qSyms := exactCaseSymbols(query)
	qComps := compoundTerms(query)
	qWords, _ := tokenize(query)
	qWordSet := make(map[string]bool, len(qWords))
	for _, w := range qWords {
		if len(w) >= 4 {
			qWordSet[w] = true
		}
	}
	return &codePoolState{
		lines: lines, blank: blank, n: len(out), out: out, units: units,
		qSyms: qSyms, qComps: qComps, qLower: strings.ToLower(query), qWordSet: qWordSet,
		named: make([]bool, len(units)),
	}
}

// markDirectlyNamed flags units the query names outright.
func (st *codePoolState) markDirectlyNamed() {
	for ui, u := range st.units {
		cleanName := strings.TrimLeft(u.name, ".#:")
		if len(cleanName) < 4 {
			if strings.HasPrefix(u.name, ":root") && (strings.Contains(st.qLower, "var(--") ||
				strings.Contains(st.qLower, ":root") || strings.Contains(st.qLower, "token")) {
				st.named[ui] = true
			}
			continue
		}
		lowName := strings.ToLower(cleanName)
		if st.qWordSet[lowName] || strings.Contains(st.qLower, strings.ToLower(u.name)) {
			st.named[ui] = true
			continue
		}
		for _, s := range st.qSyms {
			if s == u.name || s == cleanName {
				st.named[ui] = true
				break
			}
		}
	}
}

// computeTemplateFrequencies clusters unit templates and counts per-symbol
// document frequency so file-wide domain words never pin boilerplate units.
func (st *codePoolState) computeTemplateFrequencies() {
	st.tmpl = make([]string, len(st.units))
	st.tmplFreq = make(map[string]int, len(st.units))
	st.symFreq = make(map[string]int, len(st.qSyms))
	st.compFreq = make(map[string]int, len(st.qComps))
	for ui, u := range st.units {
		st.tmpl[ui] = normalizeUnitTemplate(st.lines[u.start:u.end+1], u.name)
		if st.tmpl[ui] != "" {
			st.tmplFreq[st.tmpl[ui]]++
		}
		seenS := map[string]bool{}
		seenC := map[string]bool{}
		for i := u.start; i <= u.end; i++ {
			if st.blank[i] {
				continue
			}
			ln := st.lines[i]
			for _, s := range st.qSyms {
				if !seenS[s] && strings.Contains(ln, s) {
					seenS[s] = true
					st.symFreq[s]++
				}
			}
			if len(st.qComps) > 0 {
				low := strings.ToLower(ln)
				for _, c := range st.qComps {
					if !seenC[c] && strings.Contains(low, c) {
						seenC[c] = true
						st.compFreq[c]++
					}
				}
			}
		}
	}
}

// markPinsAndFoldBoilerplate flags pinned units and attenuates unpinned
// repetitive boilerplate clusters.
func (st *codePoolState) markPinsAndFoldBoilerplate() {
	st.hasPin = make([]bool, len(st.units))
	st.boiler = make([]bool, len(st.units))
	for ui, u := range st.units {
		st.hasPin[ui] = st.named[ui] ||
			unitHasRarePin(st.lines, st.blank, u, st.qSyms, st.qComps, st.symFreq, st.compFreq)
		if len(st.units) >= 6 && st.tmplFreq[st.tmpl[ui]] >= 4 && !st.hasPin[ui] {
			st.boiler[ui] = true
		}
	}
	for ui, u := range st.units {
		if !st.boiler[ui] {
			continue
		}
		for i := u.start; i <= u.end; i++ {
			if !st.blank[i] {
				st.out[i] = min(st.out[i]*0.04, 0.008)
			}
		}
	}
}

// computeUnitPeaks measures per-unit peak and mean scores plus the global
// peak. It reports false when no usable signal remains.
func (st *codePoolState) computeUnitPeaks() bool {
	st.global = 0.0
	for i := range st.n {
		if !st.blank[i] && st.out[i] > st.global {
			st.global = st.out[i]
		}
	}
	if st.global <= 0.05 {
		return false
	}
	st.peak = make([]float64, len(st.units))
	st.mean = make([]float64, len(st.units))
	for ui, u := range st.units {
		docStart := codeUnitDocStart(st.lines, st.blank, u)
		mx, sum, cnt := st.unitSpanPeak(u, docStart)
		if st.named[ui] && mx < 0.78*st.global {
			mx = 0.78 * st.global
		}
		st.peak[ui] = mx
		if cnt > 0 {
			st.mean[ui] = sum / float64(cnt)
		}
	}
	return true
}

// codeUnitDocStart extends the unit span upward over contiguous doc comments.
func codeUnitDocStart(lines []string, blank []bool, u codeUnit) int {
	docStart := u.start
	for d := u.start - 1; d >= 0 && u.start-d <= 8; d-- {
		if blank[d] {
			break
		}
		body, _ := stripLineNumberInfo(strings.TrimSuffix(lines[d], "\r"))
		tb := strings.TrimSpace(body)
		if strings.HasPrefix(tb, "//") || strings.HasPrefix(tb, "#") || strings.HasPrefix(tb, "/*") ||
			strings.HasPrefix(tb, "*") || strings.HasPrefix(tb, "--") {
			docStart = d
		} else {
			break
		}
	}
	return docStart
}

// unitSpanPeak measures the peak and mean score over the doc span and unit body.
func (st *codePoolState) unitSpanPeak(u codeUnit, docStart int) (mx, sum float64, cnt int) {
	for i := docStart; i < u.start; i++ {
		if !st.blank[i] && st.out[i] > mx {
			mx = st.out[i]
		}
	}
	for i := u.start; i <= u.end; i++ {
		if st.blank[i] {
			continue
		}
		if st.out[i] > mx {
			mx = st.out[i]
		}
		sum += st.out[i]
		cnt++
	}
	return mx, sum, cnt
}

// propagateCalls runs 2-hop within-file call-graph propagation.
func (st *codePoolState) propagateCalls() {
	adj := buildWithinFileCallGraph(st.lines, st.units)
	st.reached = make([]float64, len(st.units))
	if len(adj) > 0 {
		propagateCallGraph(st.units, adj, st.peak, st.reached, st.global, st.blank, st.out)
	}
}

// poolHotUnits lifts hot compact and medium units.
func (st *codePoolState) poolHotUnits() {
	hotUnitThresh := max(0.08, 0.62*st.global)
	st.hot = make([]bool, len(st.units))
	for ui, u := range st.units {
		if st.boiler[ui] && st.reached[ui] <= 0 {
			continue
		}
		uLen := u.end - u.start + 1
		if !st.named[ui] && st.peak[ui] < hotUnitThresh {
			continue
		}
		strength := st.peak[ui]
		if !st.named[ui] && st.mean[ui] < 0.15*st.global && strength < 0.72*st.global {
			continue
		}
		st.hot[ui] = true
		if uLen <= 85 {
			poolCompactUnit(st.out, st.blank, u, strength)
		} else if uLen <= 160 {
			poolMediumUnit(st.out, st.blank, u, strength)
		}
	}
}

// poolMediumUnit lifts the signature and ±3 line windows around matched lines.
func poolMediumUnit(out []float64, blank []bool, u codeUnit, strength float64) {
	if sigFloor := min(0.75, 0.68*strength); sigFloor > out[u.start] {
		out[u.start] = sigFloor
	}
	winFloor := min(0.48, 0.42*strength)
	subThresh := 0.30 * strength
	var anchors []int
	for i := u.start; i <= u.end; i++ {
		if !blank[i] && out[i] >= subThresh {
			anchors = append(anchors, i)
		}
	}
	for _, a := range anchors {
		for j := max(u.start, a-3); j <= min(u.end, a+3); j++ {
			if !blank[j] && winFloor > out[j] {
				out[j] = winFloor
			}
		}
	}
}

// foldColdUnits attenuates clearly cold unrelated units in multi-unit files.
func (st *codePoolState) foldColdUnits() {
	if len(st.units) < 6 || st.global < 0.12 {
		return
	}
	coldCutoff := 0.42 * st.global
	for ui, u := range st.units {
		if st.boiler[ui] || st.hot[ui] || st.reached[ui] > 0 || st.hasPin[ui] || st.peak[ui] >= coldCutoff {
			continue
		}
		for i := u.start; i <= u.end; i++ {
			if st.blank[i] {
				continue
			}
			st.out[i] *= 0.22
		}
	}
}

// foldDiffHunk attenuates a repetitive or cold diff hunk so mechanical or
// unrelated hunks never crowd out the matched hot hunks.
func foldDiffHunk(out []float64, blank []bool, n int, hk codeUnit, isRepetitive bool) {
	lo := hk.start
	if hk.fileHdr >= 0 && hk.fileHdr < lo {
		lo = hk.fileHdr
	}
	for i := lo; i <= hk.end && i < n; i++ {
		if !blank[i] {
			if isRepetitive {
				out[i] = min(out[i]*0.04, 0.008)
			} else {
				out[i] *= 0.12
			}
		}
	}
}

// liftHotDiffHunk pins a compact hot hunk verbatim (plus its file header) so
// security/bug review never loses surrounding changed lines.
func liftHotDiffHunk(
	out []float64, blank []bool, n int, hk codeUnit, hunkFileNamed []bool, hunkPeak []float64, hi int, hotThresh float64,
) {
	hkLen := hk.end - hk.start + 1
	if hkLen > 80 {
		return
	}
	floor := min(0.60, max(0.35, 0.55*hunkPeak[hi]))
	for i := hk.start; i <= hk.end && i < n; i++ {
		if !blank[i] && out[i] < floor {
			out[i] = floor
		}
	}
	if hk.fileHdr >= 0 && hk.fileHdr < n && out[hk.fileHdr] < 0.65 {
		out[hk.fileHdr] = 0.65
	}
}

// applyDiffUnitPooling pools relevance at unified-diff hunk granularity,
// ignoring generic `diff --git` / `---` / `+++` metadata lines when measuring
// hunk peaks (so `Bash command=git diff` never turns unrelated files into hot
// matches) and folding repetitive mechanical diff hunks cleanly.
func applyDiffUnitPooling(lines []string, scores []float64, blank []bool, query string) []float64 {
	hunks := segmentDiffHunks(lines)
	if len(hunks) < 2 {
		return scores
	}
	n := len(scores)
	out := make([]float64, n)
	copy(out, scores)

	st := scanDiffHunks(lines, out, blank, n, hunks, query)
	if st.globalMax <= 0.05 {
		return out
	}
	poolDiffHunks(out, blank, n, hunks, st)
	return out
}

// diffHunkScan carries the per-hunk measurements for diff pooling.
type diffHunkScan struct {
	tmpl      []string
	tmplFreq  map[string]int
	peak      []float64
	fileNamed []bool
	globalMax float64
}

// scanDiffHunks measures each hunk's template, file-name match, and content peak.
func scanDiffHunks(
	lines []string, out []float64, blank []bool, n int, hunks []codeUnit, query string,
) diffHunkScan {
	st := diffHunkScan{
		tmpl:      make([]string, len(hunks)),
		tmplFreq:  make(map[string]int, len(hunks)),
		peak:      make([]float64, len(hunks)),
		fileNamed: make([]bool, len(hunks)),
	}
	qLower := strings.ToLower(query)
	for hi, hk := range hunks {
		st.tmpl[hi] = normalizeUnitTemplate(lines[hk.start:hk.end+1], "")
		if st.tmpl[hi] != "" {
			st.tmplFreq[st.tmpl[hi]]++
		}
		if hk.fileHdr >= 0 && hk.fileHdr < n {
			st.fileNamed[hi] = diffHunkFileNamed(lines[hk.fileHdr], qLower)
		}
		mx := 0.0
		for i := hk.start; i <= hk.end && i < n; i++ {
			if blank[i] {
				continue
			}
			tb := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
			// Skip bare git diff headers when computing hunk content peak.
			if strings.HasPrefix(tb, "diff --git ") || strings.HasPrefix(tb, "--- ") ||
				strings.HasPrefix(tb, "+++ ") || strings.HasPrefix(tb, "index ") {
				continue
			}
			if out[i] > mx {
				mx = out[i]
			}
		}
		st.peak[hi] = mx
		if mx > st.globalMax {
			st.globalMax = mx
		}
	}
	return st
}

// diffHunkFileNamed reports whether the hunk's file header names a query term.
func diffHunkFileNamed(hdr, qLower string) bool {
	hdr = strings.ToLower(hdr)
	idx := strings.LastIndexByte(hdr, '/')
	if idx < 0 {
		return false
	}
	base := strings.Fields(hdr[idx+1:])[0]
	return len(base) >= 4 && strings.Contains(qLower, base)
}

// poolDiffHunks folds repetitive and cold hunks while lifting hot hunks intact.
func poolDiffHunks(out []float64, blank []bool, n int, hunks []codeUnit, st diffHunkScan) {
	hotThresh := max(0.10, 0.55*st.globalMax)
	coldCutoff := 0.42 * st.globalMax
	for hi, hk := range hunks {
		isRepetitive := len(hunks) >= 4 && st.tmplFreq[st.tmpl[hi]] >= 3 &&
			!st.fileNamed[hi] && st.peak[hi] < 0.70*st.globalMax
		isCold := !st.fileNamed[hi] && st.peak[hi] < coldCutoff
		if isRepetitive || isCold {
			foldDiffHunk(out, blank, n, hk, isRepetitive)
			continue
		}
		if st.fileNamed[hi] || st.peak[hi] >= hotThresh {
			liftHotDiffHunk(out, blank, n, hk, st.fileNamed, st.peak, hi, hotThresh)
		}
	}
}

// applyProseSectionPooling pools relevance at Markdown heading-section
// granularity on ShapeProse documents (legal agreements, RFCs, PRDs, roadmaps,
// support ticket exports, runbooks):
//   - Folds repetitive boilerplate paragraphs (>= 5 identical templates) and
//     repetitive boilerplate sections (>= 4 identical section templates).
//   - Keeps the lead substantive clause / bullet block directly underneath any
//     matched heading (e.g. `## Section 20. Governing Law` -> `20.1 ... Delaware`)
//     or any unique non-boilerplate section in a boilerplate-dominated document
//     (e.g. 1 P0 incident card among 84 routine P3 tickets).
func applyProseSectionPooling(lines []string, scores []float64, blank []bool, query string) []float64 {
	n := len(lines)
	if n < 8 {
		return scores
	}
	secs := segmentProseSections(lines, blank, n)
	if len(secs) < 2 {
		return scores
	}
	out := make([]float64, n)
	copy(out, scores)
	st := &prosePoolState{lines: lines, blank: blank, n: n, out: out, query: query, secs: secs}
	st.foldRepetitiveLines()
	st.detectBoilerplateSections()
	st.liftMatchedSections()
	return st.out
}

// proseSec is one Markdown heading section.
type proseSec struct {
	start int
	end   int
	level int
}

// prosePoolState carries the mutable pooling state for one prose pass.
type prosePoolState struct {
	secTmplFreq map[string]int
	query       string
	lines       []string
	blank       []bool
	out         []float64
	secs        []proseSec
	repLine     []bool
	secTmpl     []string
	boilerSec   []bool
	n           int
	contentCnt  int
	boilerCnt   int
}

// segmentProseSections splits the document into Markdown heading sections.
func segmentProseSections(lines []string, blank []bool, n int) []proseSec {
	var starts []int
	for i := 0; i < n; i++ {
		if blank[i] {
			continue
		}
		body, _ := stripLineNumberInfo(strings.TrimSuffix(lines[i], "\r"))
		tb := strings.TrimSpace(body)
		if strings.HasPrefix(tb, "#") && strings.HasPrefix(strings.TrimLeft(tb, "#"), " ") {
			starts = append(starts, i)
		}
	}
	secs := make([]proseSec, 0, len(starts))
	for k, s := range starts {
		end := n - 1
		if k+1 < len(starts) {
			end = starts[k+1] - 1
		}
		for end > s && blank[end] {
			end--
		}
		body, _ := stripLineNumberInfo(strings.TrimSuffix(lines[s], "\r"))
		tb := strings.TrimSpace(body)
		lvl := len(tb) - len(strings.TrimLeft(tb, "#"))
		secs = append(secs, proseSec{start: s, end: end, level: lvl})
	}
	return secs
}

// foldRepetitiveLines attenuates long repetitive boilerplate prose paragraphs.
func (st *prosePoolState) foldRepetitiveLines() {
	lineTmpl := make([]string, st.n)
	lineTmplFreq := make(map[string]int, st.n)
	var tc tmplCache
	for i := 0; i < st.n; i++ {
		if st.blank[i] {
			continue
		}
		body, _ := stripLineNumberInfo(strings.TrimSuffix(st.lines[i], "\r"))
		tb := strings.TrimSpace(body)
		if len(tb) < 70 || strings.HasPrefix(tb, "#") || strings.HasPrefix(tb, "- ") || strings.HasPrefix(tb, "* ") {
			continue
		}
		tk := tc.template(tb)
		lineTmpl[i] = tk
		lineTmplFreq[tk]++
	}
	st.repLine = make([]bool, st.n)
	for i := 0; i < st.n; i++ {
		if lineTmpl[i] != "" && lineTmplFreq[lineTmpl[i]] >= 5 {
			st.repLine[i] = true
			st.out[i] = min(st.out[i]*0.08, 0.009)
		}
	}
}

// detectBoilerplateSections marks repetitive boilerplate sections without
// rare query pins and attenuates them.
func (st *prosePoolState) detectBoilerplateSections() {
	qSyms := exactCaseSymbols(st.query)
	qComps := compoundTerms(st.query)
	st.secTmpl = make([]string, len(st.secs))
	st.secTmplFreq = make(map[string]int, len(st.secs))
	for si, s := range st.secs {
		if proseTitleSection(s) {
			continue // document title line
		}
		t := normalizeUnitTemplate(st.lines[s.start:s.end+1], "")
		st.secTmpl[si] = t
		if t != "" {
			st.secTmplFreq[t]++
		}
	}
	symFreq, compFreq := sectionTermFrequencies(st.lines, st.blank, st.secs, qSyms, qComps)
	st.boilerSec = make([]bool, len(st.secs))
	for si, s := range st.secs {
		if proseTitleSection(s) {
			continue
		}
		st.contentCnt++
		if sectionHasRarePin(st.lines, st.blank, s, qSyms, qComps, symFreq, compFreq) {
			continue
		}
		if st.secTmpl[si] != "" && st.secTmplFreq[st.secTmpl[si]] >= 4 {
			st.boilerSec[si] = true
			st.boilerCnt++
			for i := s.start; i <= s.end; i++ {
				if !st.blank[i] {
					st.out[i] = min(st.out[i]*0.04, 0.008)
				}
			}
		}
	}
}

// proseTitleSection reports whether the section is a lone level-1 title line.
func proseTitleSection(s proseSec) bool {
	return s.level == 1 && s.end == s.start
}

// sectionTermFrequencies counts per-section symbol/compound document frequency.
func sectionTermFrequencies(
	lines []string, blank []bool, secs []proseSec, qSyms, qComps []string,
) (symFreq, compFreq map[string]int) {
	symFreq, compFreq = map[string]int{}, map[string]int{}
	for _, s := range secs {
		seenS, seenC := map[string]bool{}, map[string]bool{}
		for i := s.start; i <= s.end; i++ {
			if blank[i] {
				continue
			}
			ln := lines[i]
			for _, sym := range qSyms {
				if !seenS[sym] && strings.Contains(ln, sym) {
					seenS[sym] = true
					symFreq[sym]++
				}
			}
			low := strings.ToLower(ln)
			for _, c := range qComps {
				if !seenC[c] && strings.Contains(low, c) {
					seenC[c] = true
					compFreq[c]++
				}
			}
		}
	}
	return symFreq, compFreq
}

// sectionHasRarePin reports whether the section mentions a rare query term.
func sectionHasRarePin(
	lines []string, blank []bool, s proseSec, qSyms, qComps []string, symFreq, compFreq map[string]int,
) bool {
	for i := s.start; i <= s.end; i++ {
		if blank[i] {
			continue
		}
		ln := lines[i]
		for _, sym := range qSyms {
			if symFreq[sym] <= 3 && strings.Contains(ln, sym) {
				return true
			}
		}
		if len(qComps) > 0 {
			low := strings.ToLower(ln)
			for _, c := range qComps {
				if compFreq[c] <= 3 && strings.Contains(low, c) {
					return true
				}
			}
		}
	}
	return false
}

// liftMatchedSections lifts the lead lines beneath matched headings and
// unique anomaly sections.
func (st *prosePoolState) liftMatchedSections() {
	qInfoWords := proseQueryInfoWords(st.query)
	hdrTokens, hdrWordDocFreq := proseHeadingTokens(st.lines, st.secs)
	hdrRareCap := max(2, len(st.secs)/5)

	globalMax := 0.0
	for i := range st.n {
		if !st.blank[i] && st.out[i] > globalMax {
			globalMax = st.out[i]
		}
	}
	if globalMax <= 0.04 {
		return
	}

	mostlyBoilerplate := st.contentCnt >= 6 && st.boilerCnt*2 >= st.contentCnt
	for si, s := range st.secs {
		if st.boilerSec[si] || proseTitleSection(s) {
			continue
		}
		liftProseSection(st, si, s, qInfoWords, hdrTokens, hdrWordDocFreq, hdrRareCap, globalMax, mostlyBoilerplate)
	}
}

// liftProseSection lifts one hot or anomalous section's heading and lead lines.
func liftProseSection(
	st *prosePoolState, si int, s proseSec, qInfoWords map[string]bool, hdrTokens [][]string,
	hdrWordDocFreq map[string]int, hdrRareCap int, globalMax float64, mostlyBoilerplate bool,
) {
	hdrScore := st.out[s.start]
	secPeak := hdrScore
	for i := s.start; i <= s.end; i++ {
		if !st.blank[i] && st.out[i] > secPeak {
			secPeak = st.out[i]
		}
	}
	rareHdrHits := 0
	seenHit := map[string]bool{}
	for _, w := range hdrTokens[si] {
		if qInfoWords[w] && !seenHit[w] && hdrWordDocFreq[w] <= hdrRareCap {
			seenHit[w] = true
			rareHdrHits++
		}
	}
	isUniqueAnomaly := mostlyBoilerplate && st.secTmpl[si] != "" &&
		st.secTmplFreq[st.secTmpl[si]] == 1 && (s.end-s.start+1) <= 18
	isHotSec := hdrScore >= 0.30*globalMax || secPeak >= 0.45*globalMax || rareHdrHits >= 2
	if !isHotSec && !isUniqueAnomaly {
		return
	}
	strength := max(secPeak, 0.58*globalMax)
	if hdrFloor := min(0.75, max(0.42, 0.72*strength)); hdrFloor > st.out[s.start] {
		st.out[s.start] = hdrFloor
	}
	// Lift up to 10 non-blank, non-boilerplate lead lines directly beneath the
	// matched heading (e.g. clause N.1, bullet lists, ticket/initiative card fields).
	bodyFloor := min(0.55, max(0.34, 0.52*strength))
	lifted := 0
	for i := s.start + 1; i <= s.end && lifted < 10; i++ {
		if st.blank[i] || st.repLine[i] {
			continue
		}
		if st.out[i] < bodyFloor {
			st.out[i] = bodyFloor
		}
		lifted++
	}
}

// proseQueryInfoWords collects informative query words for heading matching.
func proseQueryInfoWords(query string) map[string]bool {
	qWords, _ := tokenize(query)
	qInfoWords := make(map[string]bool, len(qWords))
	addInfoWord := func(w string) {
		if len(w) >= 3 && !vagueFillerWords[w] {
			qInfoWords[w] = true
		}
	}
	for _, w := range qWords {
		addInfoWord(w)
		if strings.ContainsAny(w, "_-") {
			for _, part := range strings.FieldsFunc(w, func(r rune) bool { return r == '_' || r == '-' }) {
				addInfoWord(part)
			}
		}
	}
	return qInfoWords
}

// proseHeadingTokens tokenizes section headings and counts heading word frequency.
func proseHeadingTokens(lines []string, secs []proseSec) ([][]string, map[string]int) {
	hdrWordDocFreq := map[string]int{}
	hdrTokens := make([][]string, len(secs))
	for si, s := range secs {
		body, _ := stripLineNumberInfo(strings.TrimSuffix(lines[s.start], "\r"))
		ws, _ := tokenize(body)
		hdrTokens[si] = ws
		seen := map[string]bool{}
		for _, w := range ws {
			if !seen[w] {
				seen[w] = true
				hdrWordDocFreq[w]++
			}
		}
	}
	return hdrTokens, hdrWordDocFreq
}

// isLeadingTabularHeader reports whether line 0 looks like a CSV/TSV/pipe header
// row (text column names, no purely numeric cells) so structured tables never
// lose their column schema when trimmed.
func isLeadingTabularHeader(lines []string) bool {
	if len(lines) < 3 {
		return false
	}
	h := strings.TrimSpace(strings.TrimSuffix(lines[0], "\r"))
	if h == "" {
		return false
	}
	for _, sep := range []byte{',', '\t', '|'} {
		cols := isDelimitedTableRow(h, sep)
		if cols < 3 {
			continue
		}
		row1 := strings.TrimSpace(strings.TrimSuffix(lines[1], "\r"))
		if isDelimitedTableRow(row1, sep) != cols {
			continue
		}
		// Header cells should mostly contain letters (column identifiers)
		parts := strings.Split(h, string(sep))
		letterCols := 0
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" && strings.IndexFunc(p, unicode.IsLetter) >= 0 {
				letterCols++
			}
		}
		if letterCols*2 >= len(parts) {
			return true
		}
	}
	return false
}
