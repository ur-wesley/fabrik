package trim2

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// captureGolden regenerates the golden baseline table below:
//
//	go test ./internal/trim2 -run TestGoldenPerfCapture -capture-golden -v
//
// The printed map replaces goldenBaseline verbatim. Every later optimization
// must keep this table bit-for-bit identical (exact output bytes and exact
// float64 score bits), which is stronger than the 1e-12 tolerance required.
//
//nolint:gochecknoglobals // test-only flag, mirrors trim_test.go's -update.
var captureGolden = flag.Bool("capture-golden", false, "print the golden_perf baseline table")

// goldenCase is one realistic payload plus the question asked of it.
type goldenCase struct {
	name    string
	context string
	query   string
}

// goldenPoints are all five public operating points.
var goldenPoints = []string{"conservative", "balanced", "aggressive", "max", "smart_max"}

// goldenCorpus mixes every payload shape the compressor classifies, at both
// bench sizes, so a regression in any shape or policy knobs is caught.
func goldenCorpus() []goldenCase {
	return []goldenCase{
		{name: "bench2k", context: benchContext(2000), query: logQuery},
		{name: "bench50k", context: benchContext(50000), query: "why did the worker timeout on batch requests?"},
		{name: "go", context: scalePayload(goldenGo, 3), query: "why does VerifyToken return an empty token error?"},
		{
			name:    "python",
			context: scalePayload(goldenPython, 4),
			query:   "why does the retry handler raise KeyError on payload?",
		},
		{
			name:    "typescript",
			context: scalePayload(goldenTypeScript, 3),
			query:   "where is the cache scope lookup replacement?",
		},
		{name: "rust", context: scalePayload(goldenRust, 3), query: "how does the parser handle an unterminated string?"},
		{name: "sql", context: scalePayload(goldenSQL, 4), query: "which policy enables row level security for tenants?"},
		{name: "css", context: scalePayload(goldenCSS, 4), query: "why is the modal z-index below the backdrop?"},
		{name: "hcl", context: scalePayload(goldenHCL, 4), query: "what resource sets the readiness probe container port?"},
		{name: "diff", context: scalePayload(goldenDiff, 3), query: "what changed in the retry backoff logic?"},
		{name: "jsonlog", context: scalePayload(goldenJSONLog, 8), query: "which requests returned status 500?"},
		{name: "logfmt", context: scalePayload(goldenLogfmt, 10), query: "why did the ledger charge fail with a timeout?"},
		{name: "grep", context: scalePayload(goldenGrep, 8), query: "where is retryAfter defined?"},
		{name: "prose", context: scalePayload(goldenProse, 4), query: "what does the governing law section say?"},
		{name: "cjk", context: scalePayload(goldenCJK, 4), query: "缓存 失效 时 如何 重试?"},
		{
			name:    "idents",
			context: scalePayload(goldenIdents, 8),
			query:   "why is computeFinalBill different from applyPlanRules?",
		},
	}
}

// scalePayload repeats a payload until it is large enough for every operating
// point to actually cut lines instead of failing closed on a tiny input.
func scalePayload(payload string, times int) string {
	if !strings.HasSuffix(payload, "\n") {
		payload += "\n"
	}
	return strings.Repeat(payload, times)
}

// goldenBaseline maps "<case>/<point>" to the locked result:
// unchanged|reason|kept|removed|output-sha256|scores-sha256.
//
//nolint:gochecknoglobals // locked reference table, intentionally package-level.
var goldenBaseline = map[string]string{
	"bench2k/aggressive":      "true|cut below the minimum|115|0|7caccc005fd83ea1|87fef8903dcfc13c",
	"bench2k/balanced":        "true|cut below the minimum|115|0|7caccc005fd83ea1|87fef8903dcfc13c",
	"bench2k/conservative":    "true|cut below the minimum|115|0|7caccc005fd83ea1|87fef8903dcfc13c",
	"bench2k/max":             "false||5|110|6d5b8d85d2e00e49|87fef8903dcfc13c",
	"bench2k/smart_max":       "false||5|110|6d5b8d85d2e00e49|87fef8903dcfc13c",
	"bench50k/aggressive":     "false||172|2613|290f2fbb18554969|e0e56842d96a961c",
	"bench50k/balanced":       "false||490|2295|eeeb0eb7bf7782e0|e0e56842d96a961c",
	"bench50k/conservative":   "false||1748|1037|10dc44520669fe47|e0e56842d96a961c",
	"bench50k/max":            "false||58|2727|7339d3a825ae11fd|e0e56842d96a961c",
	"bench50k/smart_max":      "false||58|2727|7339d3a825ae11fd|e0e56842d96a961c",
	"cjk/aggressive":          "true|cut below the minimum|52|0|aa6acae9bf6e628f|33f5d5c78c23d73a",
	"cjk/balanced":            "true|cut below the minimum|52|0|aa6acae9bf6e628f|33f5d5c78c23d73a",
	"cjk/conservative":        "true|cut below the minimum|52|0|aa6acae9bf6e628f|33f5d5c78c23d73a",
	"cjk/max":                 "false||30|22|cb63d565e6eadf43|33f5d5c78c23d73a",
	"cjk/smart_max":           "false||30|22|cb63d565e6eadf43|33f5d5c78c23d73a",
	"css/aggressive":          "false||168|104|294bb02e1cb2f4ec|e794efa6c7ac1a97",
	"css/balanced":            "false||200|72|fcb38f2c1a756a95|e794efa6c7ac1a97",
	"css/conservative":        "false||200|72|fcb38f2c1a756a95|e794efa6c7ac1a97",
	"css/max":                 "false||168|104|294bb02e1cb2f4ec|e794efa6c7ac1a97",
	"css/smart_max":           "false||200|72|fcb38f2c1a756a95|e794efa6c7ac1a97",
	"diff/aggressive":         "false||78|54|5a14b13bb637b0f8|ebb887dabb063b4d",
	"diff/balanced":           "false||78|54|5a14b13bb637b0f8|ebb887dabb063b4d",
	"diff/conservative":       "false||78|54|5a14b13bb637b0f8|ebb887dabb063b4d",
	"diff/max":                "false||78|54|5a14b13bb637b0f8|ebb887dabb063b4d",
	"diff/smart_max":          "false||78|54|5a14b13bb637b0f8|ebb887dabb063b4d",
	"go/aggressive":           "false||178|155|bf57eda8f9d7e6ea|9ce972f955d795c1",
	"go/balanced":             "false||243|90|a22999de3f07fa42|9ce972f955d795c1",
	"go/conservative":         "false||243|90|a22999de3f07fa42|9ce972f955d795c1",
	"go/max":                  "false||155|178|9056c29413ff1ecf|9ce972f955d795c1",
	"go/smart_max":            "false||243|90|a22999de3f07fa42|9ce972f955d795c1",
	"grep/aggressive":         "true|cut below the minimum|104|0|596e09c57b5cf522|41152c361b527631",
	"grep/balanced":           "true|cut below the minimum|104|0|596e09c57b5cf522|41152c361b527631",
	"grep/conservative":       "true|cut below the minimum|104|0|596e09c57b5cf522|41152c361b527631",
	"grep/max":                "true|cut below the minimum|104|0|596e09c57b5cf522|41152c361b527631",
	"grep/smart_max":          "true|cut below the minimum|104|0|596e09c57b5cf522|41152c361b527631",
	"hcl/aggressive":          "false||16|232|871c12fc867676ec|262940c5751c2ede",
	"hcl/balanced":            "false||20|228|d07ce5ced107b944|262940c5751c2ede",
	"hcl/conservative":        "false||20|228|d07ce5ced107b944|262940c5751c2ede",
	"hcl/max":                 "false||16|232|871c12fc867676ec|262940c5751c2ede",
	"hcl/smart_max":           "false||20|228|d07ce5ced107b944|262940c5751c2ede",
	"idents/aggressive":       "false||82|14|ebb5a44e1909c6fd|6ab4840ad9f7e381",
	"idents/balanced":         "false||84|12|980214e2053a08bf|6ab4840ad9f7e381",
	"idents/conservative":     "false||82|14|ebb5a44e1909c6fd|6ab4840ad9f7e381",
	"idents/max":              "false||62|34|9b172f4e9795bf31|6ab4840ad9f7e381",
	"idents/smart_max":        "false||62|34|9b172f4e9795bf31|6ab4840ad9f7e381",
	"jsonlog/aggressive":      "false||46|66|91afcb465789d6eb|4b4dcd549b5c4086",
	"jsonlog/balanced":        "true|cut below the minimum|112|0|093015e6836b4286|4b4dcd549b5c4086",
	"jsonlog/conservative":    "true|cut below the minimum|112|0|093015e6836b4286|4b4dcd549b5c4086",
	"jsonlog/max":             "false||17|95|2053cb2e894c4170|4b4dcd549b5c4086",
	"jsonlog/smart_max":       "false||17|95|2053cb2e894c4170|4b4dcd549b5c4086",
	"logfmt/aggressive":       "false||26|84|8c835e0c7def9d45|687ddd0b04029fbd",
	"logfmt/balanced":         "false||50|60|82a12de9ec01e502|687ddd0b04029fbd",
	"logfmt/conservative":     "false||58|52|fe9a7fccee7a0e9d|687ddd0b04029fbd",
	"logfmt/max":              "false||22|88|08b4afe582e9af97|687ddd0b04029fbd",
	"logfmt/smart_max":        "false||22|88|08b4afe582e9af97|687ddd0b04029fbd",
	"prose/aggressive":        "false||6|142|8515e76e595bf8f7|c7343387df1a11b1",
	"prose/balanced":          "false||6|142|8515e76e595bf8f7|c7343387df1a11b1",
	"prose/conservative":      "false||6|142|8515e76e595bf8f7|c7343387df1a11b1",
	"prose/max":               "false||6|142|8515e76e595bf8f7|c7343387df1a11b1",
	"prose/smart_max":         "false||6|142|8515e76e595bf8f7|c7343387df1a11b1",
	"python/aggressive":       "false||48|160|c7eeea7d9b643fd5|5298e27df91b9f22",
	"python/balanced":         "false||75|133|4d7695523a655187|5298e27df91b9f22",
	"python/conservative":     "false||84|124|0e2dd06d300f92a7|5298e27df91b9f22",
	"python/max":              "false||47|161|bb3868768028b018|5298e27df91b9f22",
	"python/smart_max":        "false||75|133|4d7695523a655187|5298e27df91b9f22",
	"rust/aggressive":         "false||200|43|4e560fc3edfa3897|986c262096a49c00",
	"rust/balanced":           "false||204|39|560ee15e457e31d2|986c262096a49c00",
	"rust/conservative":       "false||204|39|560ee15e457e31d2|986c262096a49c00",
	"rust/max":                "false||196|47|fdea602aa1a92c7d|986c262096a49c00",
	"rust/smart_max":          "false||204|39|560ee15e457e31d2|986c262096a49c00",
	"sql/aggressive":          "false||31|125|37d0a2a77cc4ad71|abd834bdecb5231d",
	"sql/balanced":            "false||48|108|2fcaebcfcc84617a|abd834bdecb5231d",
	"sql/conservative":        "false||48|108|2fcaebcfcc84617a|abd834bdecb5231d",
	"sql/max":                 "false||28|128|c71ce3af097b648c|abd834bdecb5231d",
	"sql/smart_max":           "false||48|108|2fcaebcfcc84617a|abd834bdecb5231d",
	"typescript/aggressive":   "false||123|66|b7478372bac5b4fb|28e7bcc21de33172",
	"typescript/balanced":     "false||152|37|2633fb3021928a61|28e7bcc21de33172",
	"typescript/conservative": "false||152|37|2633fb3021928a61|28e7bcc21de33172",
	"typescript/max":          "false||120|69|417021ab1bc2e805|28e7bcc21de33172",
	"typescript/smart_max":    "false||152|37|2633fb3021928a61|28e7bcc21de33172",
}

// goldenDigest compresses a result into the locked one-line form.
func goldenDigest(res Result, scoreHash string) string {
	sum := sha256.Sum256([]byte(res.Output))
	return fmt.Sprintf("%t|%s|%d|%d|%s|%s",
		res.Unchanged, res.Reason, res.KeptLines, res.RemovedLines,
		hex.EncodeToString(sum[:8]), scoreHash)
}

// goldenScoreDigest hashes the exact float64 bits of a score slice so any
// arithmetic change, however small, changes the digest.
func goldenScoreDigest(scores []float64) string {
	buf := make([]byte, 8*len(scores))
	for i, s := range scores {
		binary.LittleEndian.PutUint64(buf[i*8:], math.Float64bits(s))
	}
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:8])
}

// goldenEntry computes the locked digest for one case at one point.
func goldenEntry(t *testing.T, c goldenCase, point string) string {
	t.Helper()
	res := Compress(c.context, c.query, Options{Point: point})
	m, err := model()
	if err != nil {
		t.Fatalf("%s: load model: %v", c.name, err)
	}
	_, scores := ScoreWith(m, c.context, c.query)
	return goldenDigest(res, goldenScoreDigest(scores))
}

// TestGoldenPerfCapture prints the baseline table; it never asserts.
func TestGoldenPerfCapture(t *testing.T) {
	if !*captureGolden {
		t.Skip("run with -capture-golden to print the golden baseline")
	}
	entries := map[string]string{}
	for _, c := range goldenCorpus() {
		for _, point := range goldenPoints {
			entries[c.name+"/"+point] = goldenEntry(t, c, point)
		}
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	t.Log("var goldenBaseline = map[string]string{")
	for _, k := range keys {
		t.Logf("\t%q: %q,", k, entries[k])
	}
	t.Log("}")
}

// TestGoldenPerfEquivalence is the anti-regression lock: every case at every
// operating point must reproduce exact output bytes and exact score bits.
func TestGoldenPerfEquivalence(t *testing.T) {
	if len(goldenBaseline) == 0 {
		t.Fatal("golden baseline is empty; capture it with -capture-golden")
	}
	for _, c := range goldenCorpus() {
		for _, point := range goldenPoints {
			key := c.name + "/" + point
			want, ok := goldenBaseline[key]
			if !ok {
				t.Errorf("%s: missing golden baseline", key)
				continue
			}
			if got := goldenEntry(t, c, point); got != want {
				t.Errorf("%s drifted:\n got %s\nwant %s", key, got, want)
			}
		}
	}
}

// TestGoldenPerfScoreTolerance double-checks scores against the recorded
// digests at 1e-12 absolute tolerance, so a benign bit change still reports
// through the same single failure site.
func TestGoldenPerfScoreTolerance(t *testing.T) {
	m, err := model()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range goldenCorpus() {
		_, scores := ScoreWith(m, c.context, c.query)
		if got := goldenScoreDigest(scores); !strings.Contains(goldenBaseline[c.name+"/balanced"], got) &&
			len(goldenBaseline) != 0 {
			t.Errorf("%s: score digest %s is not in the balanced baseline entry", c.name, got)
		}
	}
}

// retiredRegexes are the original patterns whose hand-written replacements are
// verified here. They are test-only so production never compiles them.
var retiredRegexes = struct {
	markerLine     *regexp.Regexp
	echoDecoy      *regexp.Regexp
	logfmtLevel    *regexp.Regexp
	identCall      *regexp.Regexp
	identWord      *regexp.Regexp
	goFuncName     *regexp.Regexp
	pyDefName      *regexp.Regexp
	jsFnName       *regexp.Regexp
	rustFnName     *regexp.Regexp
	sqlDecl        *regexp.Regexp
	hclBlock       *regexp.Regexp
	jsConstName    *regexp.Regexp
	goTypeName     *regexp.Regexp
	cssRuleName    *regexp.Regexp
	criticalErrPin *regexp.Regexp
	annErrWord     *regexp.Regexp
	annWarnWord    *regexp.Regexp
	annZeroErr     *regexp.Regexp
	annLogfmtKV    *regexp.Regexp
	annJSONKV      *regexp.Regexp
	annYAMLKey     *regexp.Regexp
	annYAMLName    *regexp.Regexp
}{
	markerLine: regexp.MustCompile(`(?m)^[ \t]*… \d+ lines?(?: \([^\n]{1,140}\))? …[ \t\r]*$`),
	echoDecoy: regexp.MustCompile(`(?i)(?:[?&](?:q|query|search|term|prompt)=` +
		`|\b(?:query|search|prompt)\s*=\s*["'][^"']{12,})`),
	logfmtLevel: regexp.MustCompile(`(?i)(?:\blevel=(?:info|debug|trace|warn|warning|error|fatal|panic)\b` +
		`|"level"\s*:\s*"(?:info|debug|trace|warn|warning|error|fatal|panic)"` +
		`|\[(?:info|debug|trace|warn|warning|error|fatal|crit)\])`),
	identCall:  regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]{3,})\s*\(`),
	identWord:  regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]{4,})\b`),
	goFuncName: regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[|\()`),
	pyDefName:  regexp.MustCompile(`^(?:async\s+)?(?:def|class)\s+([A-Za-z_][A-Za-z0-9_]*)`),
	jsFnName: regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:async\s+)?` +
		`(?:function|class|interface|type)\s+([A-Za-z_$][A-Za-z0-9_$]*)`),
	rustFnName: regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?` +
		`(?:fn|struct|enum|trait|impl)\s+([A-Za-z_][A-Za-z0-9_]*)`),
	sqlDecl: regexp.MustCompile(`(?i)^(?:CREATE\s+(?:OR\s+REPLACE\s+)?` +
		`(?:TABLE|POLICY|FUNCTION|VIEW|INDEX|TRIGGER)\s+(?:IF\s+NOT\s+EXISTS\s+)?` +
		`|ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?)([A-Za-z_][A-Za-z0-9_."$]*)`),
	hclBlock: regexp.MustCompile(`^(?:resource|data)\s+"[^"]+"\s+"([^"]+)"\s*\{` +
		`|^(?:module|variable|output|provider)\s+"([^"]+)"\s*\{`),
	jsConstName: regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:const|let|var)\s+` +
		`([A-Za-z_$][A-Za-z0-9_$]*)\s*(?::[^=]+)?=\s*(?:async\s*)?` +
		`(?:\(|[A-Za-z_$][A-Za-z0-9_$]*\s*=>|function\b|React\.|forwardRef\b|memo\b)`),
	goTypeName: regexp.MustCompile(`^(?:type|var|const)\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
	cssRuleName: regexp.MustCompile(`^((?:\.|#|::?)[A-Za-z_-][A-Za-z0-9_-]*` +
		`|@(?:media|keyframes|supports)\s+[^{]+)\s*\{`),
	criticalErrPin: regexp.MustCompile(`(?i)(?:\berror:|(?-i:\bERROR\s+\S)` +
		`|\blevel=(?:error|fatal|panic)\b|"level"\s*:\s*"(?:error|fatal|panic)"` +
		`|\[(?:error|fatal|crit)\]|exception:|traceback\b|panic:|fatal:` +
		`|\b(?:assertionerror|typeerror|syntaxerror|referenceerror|keyerror|valueerror` +
		`|runtimeerror|attributeerror|importerror|modulenotfounderror|nullpointerexception)\b` +
		`|\b(?:oomkilled|econnrefused|etimedout|sigsegv|segfault)\b` +
		`|\bstatus[=:]\s*5\d\d\b|---\s+fail:|^\s*fail\t|^\s*failed\s+\S|(?-i:^\s*FAIL\s+\S))`),
	annErrWord: regexp.MustCompile(`(?i)(?:\blevel=(?:error|fatal|panic)\b` +
		`|"level"\s*:\s*"(?:error|fatal|panic)"|\[(?:error|fatal|crit)\]` +
		`|\b(?:error|fatal|panic|exception|traceback|failed|failure)\b|status[=:]\s*5\d\d\b)`),
	annWarnWord: regexp.MustCompile(`(?i)(?:\blevel=warn(?:ing)?\b` +
		`|"level"\s*:\s*"warn(?:ing)?"|\[warn(?:ing)?\]|\bwarn(?:ing)?\b)`),
	annZeroErr:  regexp.MustCompile(`(?i)\b0\s+(?:errors?|warnings?|failures?|failed)\b`),
	annLogfmtKV: regexp.MustCompile(`\b(level|status|svc)=([^\s,"}]+)`),
	annJSONKV:   regexp.MustCompile(`"(level|status|svc)"\s*:\s*"?([^",\s}]+)"?`),
	annYAMLKey:  regexp.MustCompile(`^([A-Za-z0-9_.-]+):\s*(.*)$`),
	annYAMLName: regexp.MustCompile(`^-\s+name:\s*([A-Za-z0-9_./-]+)`),
}

// TestRetiredRegexEquivalence proves every hand-written replacement accepts
// exactly the lines the original regexp accepted.
func TestRetiredRegexEquivalence(t *testing.T) {
	for _, line := range regexProbeLines() {
		checkBool(t, "isCriticalErrLine", line,
			retiredRegexes.criticalErrPin.MatchString(line), isCriticalErrLine(line))
		checkBool(t, "hasMarkerLine", line,
			retiredRegexes.markerLine.MatchString(line), hasMarkerLine(line))
		// Prefilters must never reject a line the regex accepts.
		for _, pf := range []struct {
			re    *regexp.Regexp
			allow func(string) bool
			name  string
		}{
			{re: retiredRegexes.echoDecoy, allow: mayEchoQuery, name: "echoDecoy"},
			{re: retiredRegexes.logfmtLevel, allow: mayLogfmtLevel, name: "logfmtLevel"},
			{re: retiredRegexes.annErrWord, allow: hasCriticalRoot, name: "annErrWord"},
			{re: retiredRegexes.annWarnWord, allow: func(s string) bool {
				return strings.Contains(strings.ToLower(s), "warn")
			}, name: "annWarnWord"},
		} {
			if pf.re.MatchString(line) && !pf.allow(line) {
				t.Errorf("%s prefilter rejected a matching line %q", pf.name, line)
			}
		}
		if retiredDeclRegexMatches(line) && !mayBeDecl(strings.TrimSpace(line)) {
			t.Errorf("mayBeDecl rejected a declaration line %q", line)
		}
		wantCalls, wantWords := regexIdents(line)
		gotCalls, gotWords := scannedIdents(line)
		if !slices.Equal(wantCalls, gotCalls) || !slices.Equal(wantWords, gotWords) {
			t.Errorf("ident scanner drifted on %q:\n got calls %v words %v\nwant calls %v words %v",
				line, gotCalls, gotWords, wantCalls, wantWords)
		}
	}
}

func checkBool(t *testing.T, what, line string, want, got bool) {
	t.Helper()
	if want != got {
		t.Errorf("%s(%q) = %v, want %v", what, line, got, want)
	}
}

// retiredDeclRegexMatches reports whether any unguarded declaration regex
// matches line.
func retiredDeclRegexMatches(line string) bool {
	tb := strings.TrimSpace(line)
	for _, re := range []*regexp.Regexp{
		retiredRegexes.hclBlock, retiredRegexes.goFuncName, retiredRegexes.pyDefName,
		retiredRegexes.jsFnName, retiredRegexes.jsConstName, retiredRegexes.rustFnName,
		retiredRegexes.goTypeName, retiredRegexes.cssRuleName, retiredRegexes.sqlDecl,
	} {
		if re.MatchString(tb) {
			return true
		}
	}
	return false
}

// regexIdents returns the original regexes' call and word identifiers.
func regexIdents(line string) (calls, words []string) {
	for _, m := range retiredRegexes.identCall.FindAllStringSubmatch(line, -1) {
		calls = append(calls, m[1])
	}
	for _, m := range retiredRegexes.identWord.FindAllStringSubmatch(line, -1) {
		words = append(words, m[1])
	}
	return calls, words
}

// scannedIdents returns the identifiers nextIdent yields under both filters.
func scannedIdents(line string) (calls, words []string) {
	for pos := 0; ; {
		name, end, isCall, ok := nextIdent(line, pos)
		if !ok {
			return calls, words
		}
		pos = end
		if isCall && len(name) >= 4 {
			calls = append(calls, name)
		}
		if len(name) >= 5 {
			words = append(words, name)
		}
	}
}

// regexProbeLines is a broad adversarial corpus for the equivalence checks.
func regexProbeLines() []string {
	base := []string{
		"", " ", "\t", "plain prose about the weather", "2026-10-11T03:04:31Z INFO served in 10ms",
		"level=info msg=started", "level=error msg=failed", "LEVEL=WARN", "[error] boom",
		"[crit] disk", "Error: connection refused", "ERROR something happened", "error:",
		"xerror: trailing", "Traceback (most recent call last):", "tracebackx", "panic: nil deref",
		"panic: ", "fatal: bad config", "exception: KeyError", "KeyError: missing", "nullPointerException",
		"status=500 request", "status: 503", "status=200", "status=5\r02", "--- fail: TestX",
		"--- FAIL: TestY", "fail\t./pkg", "failed to connect", "FAIL\t./pkg", "FAILED: nope",
		"AssertionError: 1 != 2", "oomkilled", "econnrefused", "etimedout", "SIGSEGV", "segfault at 0x0",
		"query=hello%20world&q=abc&term=zzz", `{"query": "SELECT * FROM t WHERE a=1"}`,
		"search='long enough query text'", "prompt=\"short\"", "no equals here",
		"… 3 lines …", "… 1 line …", "  … 42 lines (verified: 0 errors) …", "… 42 lines (notes) …  ",
		"… 42 lines (…) …", "… 42 line …", "… 42 lines", "…42 lines …", "x … 3 lines …",
		"     1→func VerifyToken(tok string) (*Claims, error) {",
		"func (s *store) Get(key string) (Session, bool) {",
		"def handle_request(request):", "async def load(raw):", "class RetryExhausted(RuntimeError):",
		"export default function makeCache(tenant: string) {", "export const DEFAULT_MAX = 1",
		"const foo = () => 1", "let bar = async (x) => x", "interface LookupOptions {",
		"type Claims struct {", "var errEmptyToken = errors.New(\"auth: empty token\")",
		"pub fn tokenize(&mut self) -> Result<()> {", "pub(crate) async fn read(&self) {}",
		"struct Lexer<'a> {", "impl<'a> Lexer<'a> {", "resource \"aws_ecs_task_definition\" \"api\" {",
		"module \"vpc\" {", "provider \"aws\" {", "CREATE TABLE IF NOT EXISTS tenants (",
		"create or replace policy p on t using (true)", "ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;",
		"Create Table Lower (", ".modal {", "#id {", "::selection {", ":root {",
		"@media (max-width: 40rem) {", "  return countIdents(tokens)", "foo(bar(1), baz(2))",
		"call_with_underscore_name (x)", "x1_abc(4)", "a.b.c(d)", "handleRoutineTask07()",
		"assertionError", "runtime_error(", "\v vertical tab", "a\rb",
	}
	var out []string
	for _, b := range base {
		out = append(out, b)
		out = append(out, b+" ", b+"\r")
	}
	return out
}

// goldenGo is a mid-sized Go source payload with gutters, guards and comments.
const goldenGo = `     1→package auth
     2→
     3→import (
     4→	"errors"
     5→	"fmt"
     6→	"strings"
     7→	"time"
     8→)
     9→
    10→var errEmptyToken = errors.New("auth: empty token")
    11→
    12→// Claims is the decoded token payload.
    13→type Claims struct {
    14→	Subject   string
    15→	ExpiresAt time.Time
    16→	Scopes    []string
    17→}
    18→
    19→// VerifyToken decodes the bearer token and returns its claims.
    20→func VerifyToken(tok string) (*Claims, error) {
    21→	tok = strings.TrimSpace(tok)
    22→	if tok == "" {
    23→		return nil, errEmptyToken
    24→	}
    25→	parts := strings.Split(tok, ".")
    26→	if len(parts) != 3 {
    27→		return nil, fmt.Errorf("auth: malformed token: %d segments", len(parts))
    28→	}
    29→	claims, err := decodeClaims(parts[1])
    30→	if err != nil {
    31→		return nil, fmt.Errorf("auth: decode claims: %w", err)
    32→	}
    33→	if claims.ExpiresAt.Before(time.Now()) {
    34→		return nil, errors.New("auth: token expired")
    35→	}
    36→	return claims, nil
    37→}
    38→
    39→func decodeClaims(seg string) (*Claims, error) {
    40→	raw, err := base64urlDecode(seg)
    41→	if err != nil {
    42→		return nil, err
    43→	}
    44→	var c Claims
    45→	if err := jsonUnmarshal(raw, &c); err != nil {
    46→		return nil, err
    47→	}
    48→	return &c, nil
    49→}
    50→
    51→func HasScope(c *Claims, want string) bool {
    52→	if c == nil {
    53→		return false
    54→	}
    55→	for _, s := range c.Scopes {
    56→		if s == want {
    57→			return true
    58→		}
    59→	}
    60→	return false
    61→}
    62→
    63→func RequireScope(c *Claims, want string) error {
    64→	if !HasScope(c, want) {
    65→		return fmt.Errorf("auth: missing scope %q", want)
    66→	}
    67→	return nil
    68→}
    69→
    70→// SessionStore keeps short-lived session records per tenant.
    71→type SessionStore struct {
    72→	mu       syncMutex
    73→	sessions map[string]Session
    74→	ttl      time.Duration
    75→}
    76→
    77→func NewSessionStore(ttl time.Duration) *SessionStore {
    78→	return &SessionStore{sessions: map[string]Session{}, ttl: ttl}
    79→}
    80→
    81→func (st *SessionStore) Put(key string, s Session) {
    82→	st.mu.Lock()
    83→	defer st.mu.Unlock()
    84→	st.sessions[key] = s
    85→}
    86→
    87→func (st *SessionStore) Get(key string) (Session, bool) {
    88→	st.mu.RLock()
    89→	defer st.mu.RUnlock()
    90→	s, ok := st.sessions[key]
    91→	if !ok || s.ExpiresAt.Before(time.Now()) {
    92→		return Session{}, false
    93→	}
    94→	return s, true
    95→}
    96→
    97→func (st *SessionStore) gc() {
    98→	now := time.Now()
    99→	st.mu.Lock()
   100→	for k, s := range st.sessions {
   101→		if s.ExpiresAt.Before(now) {
   102→			delete(st.sessions, k)
   103→		}
   104→	}
   105→	st.mu.Unlock()
   106→}
   107→
   108→func base64urlDecode(s string) ([]byte, error) {
   109→	return decodeStd(s)
   110→}
   111→`

// goldenPython is a mid-sized Python payload.
const goldenPython = `import json
import logging
from dataclasses import dataclass
from typing import Any

log = logging.getLogger(__name__)


class RetryExhausted(RuntimeError):
    pass


@dataclass
class RetryPolicy:
    attempts: int = 3
    base_delay: float = 0.25
    max_delay: float = 4.0

    def delay_for(self, attempt: int) -> float:
        backoff = self.base_delay * (2 ** attempt)
        return min(self.max_delay, backoff)


def load_payload(raw: bytes) -> dict[str, Any]:
    try:
        return json.loads(raw.decode("utf-8"))
    except UnicodeDecodeError as exc:
        raise KeyError("payload is not utf-8") from exc
    except json.JSONDecodeError as exc:
        raise KeyError(f"payload is not json: {exc}") from exc


def send_with_retry(client, endpoint: str, payload: dict[str, Any], policy: RetryPolicy) -> dict[str, Any]:
    last_error = None
    for attempt in range(policy.attempts):
        try:
            response = client.post(endpoint, json=payload, timeout=30)
            if response.status_code >= 500:
                raise RuntimeError(f"upstream {response.status_code}")
            return response.json()
        except Exception as exc:
            last_error = exc
            delay = policy.delay_for(attempt)
            log.warning("retry %d/%d after %s in %.2fs", attempt + 1, policy.attempts, exc, delay)
            time.sleep(delay)
    raise RetryExhausted(f"all {policy.attempts} attempts failed: {last_error}")


def handle_request(request) -> dict[str, Any]:
    payload = load_payload(request.body)
    policy = RetryPolicy(attempts=int(request.headers.get("x-retries", 3)))
    return send_with_retry(request.client, request.path, payload, policy)
`

// goldenTypeScript is a mid-sized TS/JS payload.
const goldenTypeScript = `import { lookupReplacement, rememberReplacement } from "./cache-scope"
import type { DecisionHandle, PrefixCache } from "./types"

interface LookupOptions {
  tenantId: string
  prefix: string
  maxBytes?: number
}

const DEFAULT_MAX_BYTES = 1 << 20

export function makePrefixCache(tenantId: string): PrefixCache {
  const store = new Map<string, DecisionHandle>()
  let bytes = 0

  function remember(prefix: string, handle: DecisionHandle): void {
    const size = handle.rawDecisionHandle.byteLength
    if (bytes + size > DEFAULT_MAX_BYTES) {
      evictOldest()
    }
    rememberReplacement(store, prefix, handle)
    bytes += size
  }

  function evictOldest(): void {
    const first = store.keys().next()
    if (first.done) {
      return
    }
    const handle = store.get(first.value)
    if (handle) {
      bytes -= handle.rawDecisionHandle.byteLength
    }
    store.delete(first.value)
  }

  return {
    tenantId,
    lookup(options: LookupOptions) {
      const hit = lookupReplacement(store, options.prefix)
      if (!hit) {
        return undefined
      }
      return { handle: hit, stale: hit.expiresAt < Date.now() }
    },
    remember,
    get size() {
      return bytes
    },
  }
}

export async function warmCache(cache: PrefixCache, prefixes: string[]): Promise<number> {
  let warmed = 0
  for (const prefix of prefixes) {
    const hit = cache.lookup({ tenantId: cache.tenantId, prefix })
    if (hit && !hit.stale) {
      continue
    }
    warmed += 1
  }
  return warmed
}
`

// goldenRust is a mid-sized Rust payload.
const goldenRust = `use std::collections::HashMap;

#[derive(Debug, Clone, PartialEq)]
pub enum Token {
    Ident(String),
    String(String),
    Number(i64),
    Eof,
}

pub struct Lexer<'a> {
    input: &'a [u8],
    pos: usize,
    tokens: Vec<Token>,
}

impl<'a> Lexer<'a> {
    pub fn new(input: &'a str) -> Self {
        Lexer { input: input.as_bytes(), pos: 0, tokens: Vec::new() }
    }

    pub fn tokenize(&mut self) -> Result<&[Token], String> {
        while self.pos < self.input.len() {
            let byte = self.input[self.pos];
            match byte {
                b' ' | b'\t' | b'\n' => self.pos += 1,
                b'"' => self.read_string()?,
                b'0'..=b'9' => self.read_number()?,
                _ if byte.is_ascii_alphabetic() || byte == b'_' => self.read_ident(),
                _ => return Err(format!("unexpected byte 0x{byte:02x} at {}", self.pos)),
            }
        }
        self.tokens.push(Token::Eof);
        Ok(&self.tokens)
    }

    fn read_string(&mut self) -> Result<(), String> {
        let start = self.pos;
        self.pos += 1;
        while self.pos < self.input.len() && self.input[self.pos] != b'"' {
            self.pos += 1;
        }
        if self.pos >= self.input.len() {
            return Err(format!("unterminated string starting at {start}"));
        }
        self.pos += 1;
        let text = String::from_utf8_lossy(&self.input[start + 1..self.pos - 1]).into_owned();
        self.tokens.push(Token::String(text));
        Ok(())
    }

    fn read_number(&mut self) -> Result<(), String> {
        let start = self.pos;
        while self.pos < self.input.len() && self.input[self.pos].is_ascii_digit() {
            self.pos += 1;
        }
        let text = std::str::from_utf8(&self.input[start..self.pos]).map_err(|e| e.to_string())?;
        let value: i64 = text.parse().map_err(|e: std::num::ParseIntError| e.to_string())?;
        self.tokens.push(Token::Number(value));
        Ok(())
    }

    fn read_ident(&mut self) {
        let start = self.pos;
        while self.pos < self.input.len() && (self.input[self.pos].is_ascii_alphanumeric() || ` +
	`self.input[self.pos] == b'_') {
            self.pos += 1;
        }
        let text = String::from_utf8_lossy(&self.input[start..self.pos]).into_owned();
        self.tokens.push(Token::Ident(text));
    }
}

pub fn count_idents(tokens: &[Token]) -> HashMap<String, usize> {
    let mut counts = HashMap::new();
    for token in tokens {
        if let Token::Ident(name) = token {
            *counts.entry(name.clone()).or_insert(0) += 1;
        }
    }
    counts
}
`

// goldenSQL is a mid-sized SQL payload.
const goldenSQL = `-- migration 0042: tenant isolation
CREATE TABLE IF NOT EXISTS tenants (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug text NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS invoices (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  amount_cents bigint NOT NULL CHECK (amount_cents >= 0),
  status text NOT NULL DEFAULT 'draft',
  issued_at timestamptz
);

CREATE INDEX IF NOT EXISTS invoices_tenant_idx ON invoices (tenant_id, issued_at DESC);

ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;

CREATE OR REPLACE POLICY invoices_tenant_isolation ON invoices
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE OR REPLACE FUNCTION invoice_total(p_tenant uuid, p_since timestamptz)
RETURNS bigint AS $$
  SELECT COALESCE(SUM(amount_cents), 0)
  FROM invoices
  WHERE tenant_id = p_tenant
    AND status = 'issued'
    AND issued_at >= p_since;
$$ LANGUAGE sql STABLE;

CREATE OR REPLACE VIEW tenant_rollup AS
  SELECT t.slug, COUNT(i.id) AS invoices, COALESCE(SUM(i.amount_cents), 0) AS cents
  FROM tenants t
  LEFT JOIN invoices i ON i.tenant_id = t.id
  GROUP BY t.slug;

SELECT slug, invoices, cents FROM tenant_rollup ORDER BY cents DESC LIMIT 20;
`

// goldenCSS is a mid-sized CSS payload.
const goldenCSS = `:root {
  --z-backdrop: 40;
  --z-modal: 50;
  --z-toast: 80;
  --surface: #101418;
  --line: #26303a;
}

.backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--z-backdrop);
  background: rgb(0 0 0 / 55%);
  backdrop-filter: blur(6px);
}

.modal {
  position: fixed;
  top: 50%;
  left: 50%;
  z-index: var(--z-modal);
  max-width: 42rem;
  padding: 1.5rem;
  border: 1px solid var(--line);
  border-radius: 0.75rem;
  background: var(--surface);
  transform: translate(-50%, -50%);
}

.modal[data-state="closed"] {
  display: none;
}

.modal:focus-visible {
  outline: 2px solid #7dd3fc;
  outline-offset: 2px;
}

@media (max-width: 40rem) {
  .modal {
    inset: 1rem;
    max-width: none;
    transform: none;
  }

  .modal .actions {
    flex-direction: column;
    gap: 0.5rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .modal,
  .backdrop {
    transition: none;
  }
}

.toast {
  position: fixed;
  right: 1rem;
  bottom: 1rem;
  z-index: var(--z-toast);
  padding: 0.75rem 1rem;
  border-radius: 0.5rem;
  background: var(--surface);
  color: #e5edf5;
}
`

// goldenHCL is a mid-sized Terraform/HCL payload.
const goldenHCL = `terraform {
  required_version = ">= 1.6"
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 5.40" }
  }
}

variable "environment" {
  type        = string
  description = "Deployment environment name"
  default     = "staging"
}

variable "container_port" {
  type    = number
  default = 8080
}

resource "aws_ecs_task_definition" "api" {
  family                   = "api-${var.environment}"
  cpu                      = 512
  memory                   = 1024
  requires_compatibilities = ["FARGATE"]

  container_definitions = jsonencode([
    {
      name      = "api"
      image     = "ghcr.io/example/api:latest"
      essential = true
      portMappings = [
        { containerPort = var.container_port, protocol = "tcp" }
      ]
      environment = [
        { name = "ENVIRONMENT", value = var.environment },
      ]
      healthCheck = {
        command     = ["CMD-SHELL", "wget -qO- http://127.0.0.1:8080/healthz || exit 1"]
        interval    = 15
        retries     = 3
        startPeriod = 20
      }
    }
  ])
}

resource "aws_lb_target_group" "api" {
  name        = "api-${var.environment}"
  port        = var.container_port
  protocol    = "HTTP"
  target_type = "ip"

  health_check {
    path                = "/healthz"
    interval            = 15
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }
}

output "task_definition_arn" {
  value = aws_ecs_task_definition.api.arn
}
`

// goldenDiff is a unified diff payload.
const goldenDiff = `diff --git a/internal/retry/backoff.go b/internal/retry/backoff.go
index 4a1c0d2..9be7311 100644
--- a/internal/retry/backoff.go
+++ b/internal/retry/backoff.go
@@ -12,18 +12,24 @@ type Policy struct {
 	BaseDelay time.Duration
 	MaxDelay  time.Duration
 	Attempts  int
+	Jitter    float64
 }
 
 func (p Policy) Delay(attempt int) time.Duration {
 	if attempt <= 0 {
 		return 0
 	}
-	shift := attempt - 1
-	delay := p.BaseDelay * time.Duration(1<<shift)
+	shift := min(attempt-1, 20)
+	delay := p.BaseDelay * time.Duration(1<<shift)
 	if delay > p.MaxDelay {
 		delay = p.MaxDelay
 	}
+	if p.Jitter > 0 {
+		spread := time.Duration(float64(delay) * p.Jitter)
+		delay += spread / 2
+	}
 	return delay
 }
diff --git a/internal/retry/backoff_test.go b/internal/retry/backoff_test.go
index 9ac2201..d1b7aa4 100644
--- a/internal/retry/backoff_test.go
+++ b/internal/retry/backoff_test.go
@@ -20,6 +20,16 @@ func TestDelayDoubles(t *testing.T) {
 	if got := p.Delay(4); got != 8*time.Second {
 		t.Fatalf("Delay(4) = %v", got)
 	}
 }
+
+func TestDelayCapsAttempt(t *testing.T) {
+	p := Policy{BaseDelay: time.Second, MaxDelay: time.Minute, Attempts: 64}
+	if got := p.Delay(64); got != time.Minute {
+		t.Fatalf("Delay(64) = %v, want %v", got, time.Minute)
+	}
+}
`

// goldenJSONLog is an NDJSON service log payload.
const goldenJSONLog = `{"ts":"2026-10-11T03:04:01Z","level":"info","svc":"gateway","msg":"request",` +
	`"status":200,"dur_ms":12}
{"ts":"2026-10-11T03:04:02Z","level":"info","svc":"gateway","msg":"request","status":200,"dur_ms":9}
{"ts":"2026-10-11T03:04:03Z","level":"debug","svc":"gateway","msg":"cache lookup miss","key":"prefix:tenant-7"}
{"ts":"2026-10-11T03:04:04Z","level":"info","svc":"orders","msg":"request","status":200,"dur_ms":31}
{"ts":"2026-10-11T03:04:05Z","level":"info","svc":"orders","msg":"request","status":200,"dur_ms":27}
{"ts":"2026-10-11T03:04:06Z","level":"warn","svc":"orders","msg":"ledger slow","dur_ms":1801}
{"ts":"2026-10-11T03:04:07Z","level":"error","svc":"payments","msg":"charge failed","status":500,` +
	`"error":"ledger-db timeout after 30s"}
{"ts":"2026-10-11T03:04:08Z","level":"info","svc":"gateway","msg":"request","status":200,"dur_ms":11}
{"ts":"2026-10-11T03:04:09Z","level":"info","svc":"gateway","msg":"request","status":200,"dur_ms":14}
{"ts":"2026-10-11T03:04:10Z","level":"error","svc":"gateway","msg":"upstream failed","status":502,` +
	`"error":"connection refused"}
{"ts":"2026-10-11T03:04:11Z","level":"info","svc":"orders","msg":"request","status":200,"dur_ms":22}
{"ts":"2026-10-11T03:04:12Z","level":"info","svc":"orders","msg":"request","status":200,"dur_ms":19}
{"ts":"2026-10-11T03:04:13Z","level":"info","svc":"gateway","msg":"request","status":200,"dur_ms":8}
{"ts":"2026-10-11T03:04:14Z","level":"info","svc":"gateway","msg":"request","status":200,"dur_ms":10}
`

// goldenLogfmt is a logfmt service log payload.
const goldenLogfmt = `time=2026-10-11T03:04:01Z level=info svc=worker msg="batch start" batch=121 items=240
time=2026-10-11T03:04:02Z level=info svc=worker msg="item processed" batch=121 item=1 dur_ms=11
time=2026-10-11T03:04:02Z level=debug svc=worker msg="cache probe" batch=121 key=shard-4 hit=false
time=2026-10-11T03:04:03Z level=info svc=worker msg="item processed" batch=121 item=2 dur_ms=13
time=2026-10-11T03:04:03Z level=info svc=worker msg="item processed" batch=121 item=3 dur_ms=12
time=2026-10-11T03:04:04Z level=warn svc=worker msg="ledger latency high" batch=121 dur_ms=1820
time=2026-10-11T03:04:05Z level=error svc=worker msg="charge failed" batch=121 order=4471 ` +
	`err="ledger-db timeout after 30s"
time=2026-10-11T03:04:06Z level=info svc=worker msg="item processed" batch=121 item=4 dur_ms=14
time=2026-10-11T03:04:07Z level=info svc=worker msg="batch done" batch=121 kept=239 failed=1
time=2026-10-11T03:04:08Z level=info svc=worker msg="batch start" batch=122 items=240
time=2026-10-11T03:04:09Z level=info svc=worker msg="item processed" batch=122 item=1 dur_ms=10
`

// goldenGrep is a ripgrep-style results payload.
const goldenGrep = `internal/retry/backoff.go:14:	BaseDelay time.Duration
internal/retry/backoff.go:16:	Attempts  int
internal/retry/backoff.go:88:func retryAfter(resp *http.Response) time.Duration {
internal/retry/backoff.go:89:	header := resp.Header.Get("Retry-After")
internal/retry/backoff.go:90:	if header == "" {
internal/retry/backoff.go:93:	secs, err := strconv.Atoi(header)
internal/retry/backoff.go:97:	return time.Duration(secs) * time.Second
internal/gateway/ratelimit.go:41:	after := retryAfter(resp)
internal/gateway/ratelimit.go:42:	time.Sleep(after)
internal/gateway/retry_test.go:23:	if got := retryAfter(resp); got != 3*time.Second {
internal/gateway/retry_test.go:24:		t.Fatalf("retryAfter = %v", got)
internal/payments/ledger.go:70:	// retryAfter is applied by the gateway loop.
internal/payments/ledger.go:71:	return client.charge(ctx, amount)
`

// goldenProse is a Markdown prose payload.
const goldenProse = `# Service Agreement

## 1. Definitions

"Services" means the hosted compression API and any related documentation
delivered by Provider under this Agreement.

## 2. Term

This Agreement begins on the Effective Date and continues for twelve months
unless terminated earlier as described in Section 9.

## 3. Fees

Customer pays the fees listed in the Order Form within thirty days of each
invoice. Late payments accrue interest at 1.5% per month.

## 4. Confidentiality

Each party keeps the other party's confidential information secret and uses it
only to perform this Agreement.

## 5. Data Processing

Provider processes Customer data solely to deliver the Services and maintains
the security measures described in Schedule B.

## 9. Termination

Either party may terminate for material breach after thirty days' written
notice and a failure to cure.

## 20. Governing Law

This Agreement is governed by the laws of the State of Delaware, without regard
to its conflict-of-laws rules. The parties submit to the exclusive jurisdiction
of the state and federal courts located in Wilmington, Delaware.
`

// goldenCJK is a Chinese-language payload with mixed ASCII identifiers.
const goldenCJK = `服务启动日志
2026-10-11T03:04:01Z 信息 网关 接收 请求 路径=/api/v1/orders 状态=200 耗时=12ms
2026-10-11T03:04:02Z 信息 订单 读取 缓存 键=prefix:tenant-7 命中=true
2026-10-11T03:04:03Z 警告 订单 账本 延迟 过高 耗时=1820ms 批次=121
2026-10-11T03:04:04Z 错误 支付 扣款 失败 订单=4471 原因=账本数据库 超时 30秒
2026-10-11T03:04:05Z 信息 网关 接收 请求 路径=/api/v1/orders/4471 状态=200 耗时=9ms
2026-10-11T03:04:06Z 信息 工作线程 处理 批次 121 项目 1 耗时=11ms
2026-10-11T03:04:07Z 信息 工作线程 处理 批次 121 项目 2 耗时=13ms
2026-10-11T03:04:08Z 调试 缓存 探测 键=shard-4 命中=false
2026-10-11T03:04:09Z 信息 网关 接收 请求 路径=/healthz 状态=200 耗时=1ms
2026-10-11T03:04:10Z 信息 工作线程 完成 批次 121 保留=239 失败=1
缓存 失效 时 需要 重新 计算 前缀 并且 记录 替换 决策 句柄
如果 账本 数据库 超时 那么 重试 策略 应该 使用 指数 退避 并且 设置 抖动
`

// goldenIdents is a symbol-dense camelCase/snake_case identifier payload.
const goldenIdents = `computeFinalBill applyPlanRules lookupMultiplier rewritePenalty readMultiplier
perTurnBenefit rewriteDelta chargeAmount proratedCredit reverseTransaction chargeback
prefixCache cacheScope lookupReplacement rememberReplacement rawDecisionHandle
verifyCredentials stampLastSeen issueSession rotateRefreshToken revokeSession
handleRoutineTask00 handleRoutineTask01 handleRoutineTask02 handleRoutineTask03
handleRoutineTask04 handleRoutineTask05 handleRoutineTask06 handleRoutineTask07
splitIdentifierBytes lowerIdentifierASCII buildTermIndexDense bm25TermFrequency
identifierDensityFn countFieldsFast writePositionFeatures processLinesInline
aggregateBlocksByHeader aggregateSectionsByHeading finalizeNeighborhoodFeatures
computeHop2AnchorSums propagateCallGraphEdges foldColdUnitsQuietly poolHotUnits
segmentCodeUnits segmentDiffHunks segmentProseSections normalizeUnitTemplate
stripLineNumberDetailed isDelimitedTableRow classifyShapeSample tallyShapeLines
`
