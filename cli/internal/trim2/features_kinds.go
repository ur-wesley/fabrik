package trim2

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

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

// add folds another tally set into k; integer counts stay exact.
func (k *lineKindTallies) add(other lineKindTallies) {
	k.dup += other.dup
	k.code += other.code
	k.diff += other.diff
	k.json += other.json
	k.err += other.err
	k.grep += other.grep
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

// tmplCacheLimit caps the interning table so a pathological context with
// millions of distinct lines cannot pin an unbounded map. Past the cap new
// templates are still produced, just not remembered.
const tmplCacheLimit = 1 << 16

// tmplCache turns a line into its template shape (digit and long-hex runs
// collapsed to "0", ASCII-lowercased) while interning the result, so a context
// that repeats one log shape allocates a template string once instead of once
// per line. The zero value is ready to use; a tmplCache is never safe for
// concurrent use.
type tmplCache struct {
	seen map[string]string
	buf  []byte
}

// template returns the interned template of s. Interning is keyed on the
// template bytes, so a context that repeats one log shape allocates one string
// for all of its lines.
func (tc *tmplCache) template(s string) string {
	tc.buf = appendTemplate(tc.buf[:0], s)
	if tk, ok := tc.seen[string(tc.buf)]; ok {
		return tk
	}
	tk := string(tc.buf)
	if tc.seen == nil {
		tc.seen = make(map[string]string, 32)
	}
	if len(tc.seen) < tmplCacheLimit {
		tc.seen[tk] = tk
	}
	return tk
}

// appendTemplate appends the template of s: every digit run (which may continue
// over hex letters, '.' and ':') becomes one '0', every run of eight or more hex
// characters becomes one '0', and every other byte is ASCII-lowercased. It is
// byte-for-byte what the previous Builder-based template produced.
func appendTemplate(dst []byte, s string) []byte {
	for i := 0; i < len(s); {
		c := s[i]
		if c >= '0' && c <= '9' {
			for i < len(s) && (isHex(s[i]) || s[i] == '.' || s[i] == ':') {
				i++
			}
			dst = append(dst, '0')
			continue
		}
		if isHex(c) {
			j := i
			for j < len(s) && isHex(s[j]) {
				j++
			}
			if j-i >= 8 {
				dst = append(dst, '0')
				i = j
				continue
			}
		}
		dst = append(dst, lowerASCII(c))
		i++
	}
	return dst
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
	//nolint:gochecknoglobals // read-only first-byte indexes over the keyword tables, shared by every line.
	errorWordIdx = newNeedleIndex(errorWords)
	//nolint:gochecknoglobals // read-only first-byte index over the test keyword table.
	testWordIdx = newNeedleIndex(testWords)
	//nolint:gochecknoglobals // read-only first-byte index over the noise-log keyword table.
	noiseLogWordIdx = newNeedleIndex(noiseLogWords)
	//nolint:gochecknoglobals // read-only first-byte index over the waste substring table.
	wasteWordIdx = newNeedleIndex(wasteSubstrings)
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
	set(fKError, errorWordIdx.contains(lower))
	set(fKTest, testWordIdx.contains(body) || hasAnyPrefix(body, testPrefixes))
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
	if wasteWordIdx.contains(lower) {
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
	if errorWordIdx.contains(lower) {
		return false
	}
	return noiseLogWordIdx.contains(lower) || strings.HasPrefix(body, "ok\t") || strings.HasPrefix(body, "pass ")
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

// needleIndex answers "does s contain any of these fixed substrings" in one
// pass over s plus a couple of compares per byte, instead of one full memchr
// scan per needle. It is exact: every needle is still compared byte for byte.
type needleIndex struct {
	byByte [256][]string
	minLen int
}

// newNeedleIndex buckets the needles by their first byte.
func newNeedleIndex(words []string) *needleIndex {
	ni := &needleIndex{minLen: -1}
	for _, w := range words {
		if w == "" {
			continue
		}
		ni.byByte[w[0]] = append(ni.byByte[w[0]], w)
		if ni.minLen < 0 || len(w) < ni.minLen {
			ni.minLen = len(w)
		}
	}
	return ni
}

// contains reports whether s holds any of the indexed needles.
func (ni *needleIndex) contains(s string) bool {
	if ni.minLen < 0 || len(s) < ni.minLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		for _, w := range ni.byByte[s[i]] {
			if len(s)-i >= len(w) && s[i:i+len(w)] == w {
				return true
			}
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
	if hasNonASCIIWhitespace(s) {
		for _, fld := range strings.Fields(s) {
			if pathLikeField(fld) {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(s); {
		for i < len(s) && isSpaceByte(s[i]) {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) && !isSpaceByte(s[i]) {
			i++
		}
		if pathLikeField(s[start:i]) {
			return true
		}
	}
	return false
}

// pathLikeField reports whether one whitespace-delimited field reads as a file
// path: a slash with a '.' after it and a letter somewhere.
func pathLikeField(fld string) bool {
	fld = strings.Trim(fld, "\"'`(),;:[]")
	slash := strings.LastIndexAny(fld, "/\\")
	return slash >= 0 && slash < len(fld)-1 && strings.Contains(fld[slash:], ".") &&
		strings.IndexFunc(fld, unicode.IsLetter) >= 0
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
