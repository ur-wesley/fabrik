// Package trim is query-aware context compression: given a context and the
// current ask it returns a verbatim subset of the context's lines, in their
// original order, with one short marker line where lines were removed. It
// never rewrites a line.
//
// Each line is scored by a small embedded two-stage gradient-boosted tree
// model over lexical, structural, positional and contextual features; an
// operating point turns the scores into a selection (via exact O(N) Viterbi
// token-knapsack DP with payload-shape calibration, or legacy thresholding).
// Pure Go, deterministic, no network and no files at runtime. It fails closed:
// an unknown operating point, an unusable model, a blank or vague query, a
// small or oversized input, a line that reads as a marker or a cut too small
// to matter returns the context unchanged.
package trim2

import (
	"fmt"
	"math"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

const (
	maxContextBytes = 8 << 20
	maxContextLines = 200_000
	maxQueryBytes   = 8 << 10
)

const MaxContextBytes = maxContextBytes

// Payload shape classes detected in O(N) from line structure (zero oracle labels).
const (
	ShapeCode       = "code"
	ShapeDiff       = "diff"
	ShapeLog        = "log"
	ShapeGrep       = "grep"
	ShapeStructured = "structured"
	ShapeProse      = "prose"
)

// Policy turns line scores into a selection.
type Policy struct {
	ShapeScale      map[string]float64 `json:"shape_scale,omitempty"`
	Context         int                `json:"context,omitempty"`
	MinChars        int                `json:"min_chars,omitempty"`
	Lambda          float64            `json:"lambda,omitempty"`
	ProbPower       float64            `json:"prob_power,omitempty"`
	TokenBeta       float64            `json:"token_beta,omitempty"`
	MarkerTokens    float64            `json:"marker_tokens,omitempty"`
	Cohesion        float64            `json:"cohesion,omitempty"`
	RelMix          float64            `json:"rel_mix,omitempty"`
	MeanScale       float64            `json:"mean_scale,omitempty"`
	AbsFloor        float64            `json:"abs_floor,omitempty"`
	TopK            int                `json:"top_k,omitempty"`
	Floor           float64            `json:"floor,omitempty"`
	Mass            float64            `json:"mass,omitempty"`
	CodePadMinShare float64            `json:"code_pad_min_share,omitempty"`
	PadMinShare     float64            `json:"pad_min_share,omitempty"`
	Headers         int                `json:"headers,omitempty"`
	CodeHeaders     int                `json:"code_headers,omitempty"`
	KeepHead        int                `json:"keep_head,omitempty"`
	KeepTail        int                `json:"keep_tail,omitempty"`
	Gap             int                `json:"gap,omitempty"`
	MaxGapBytes     int                `json:"max_gap_bytes,omitempty"`
	CodeContext     int                `json:"code_context,omitempty"`
	MinCodeChars    int                `json:"min_code_chars,omitempty"`
	MinQueryTerms   int                `json:"min_query_terms,omitempty"`
	MinCut          float64            `json:"min_cut,omitempty"`
}

// Points are the named operating points, from conservative to maximum compression. Read-only after init.
//
//nolint:gochecknoglobals // read-only policy table, intentionally package-level.
var Points = map[string]Policy{
	"conservative": {
		Lambda: 0.0060, ProbPower: 1.15, TokenBeta: 0.50, MarkerTokens: 5.5, Cohesion: 0.02, MeanScale: 0.85,
		ShapeScale: map[string]float64{
			ShapeCode: 0.90, ShapeDiff: 1.05, ShapeGrep: 1.25, ShapeStructured: 1.20, ShapeLog: 1.50,
			ShapeProse: 1.25,
		},
		TopK: 3, Headers: 1, CodeHeaders: 3, CodeContext: 1, CodePadMinShare: 0,
		Gap: 1, MaxGapBytes: 40, MinChars: 512, MinCodeChars: 1200, MinQueryTerms: 2, MinCut: 0.05,
	},
	"balanced": {
		Lambda: 0.0130, ProbPower: 1.0, TokenBeta: 0.50, MarkerTokens: 5.5, Cohesion: 0.02, MeanScale: 0.40,
		ShapeScale: map[string]float64{
			ShapeCode: 0.85, ShapeDiff: 1.00, ShapeGrep: 1.20, ShapeStructured: 1.15, ShapeLog: 1.45,
			ShapeProse: 1.05,
		},
		TopK: 3, Headers: 1, CodeHeaders: 3, CodeContext: 1, CodePadMinShare: 0,
		Gap: 1, MaxGapBytes: 40, MinChars: 512, MinCodeChars: 900, MinQueryTerms: 2, MinCut: 0.05,
	},
	"aggressive": {
		Lambda: 0.0155, ProbPower: 1.05, TokenBeta: 0.50, MarkerTokens: 5.5, Cohesion: 0.02, MeanScale: 0.40,
		ShapeScale: map[string]float64{
			ShapeCode: 0.95, ShapeDiff: 1.05, ShapeGrep: 1.25, ShapeStructured: 1.20, ShapeLog: 1.50,
			ShapeProse: 1.15,
		},
		TopK: 3, Headers: 1, CodeHeaders: 2,
		Gap: 1, MaxGapBytes: 40, MinChars: 512, MinCodeChars: 512, MinQueryTerms: 1, MinCut: 0.05,
	},
	"max": {
		Lambda: 0.0190, ProbPower: 1.15, TokenBeta: 0.50, MarkerTokens: 5.5, Cohesion: 0.02, MeanScale: 0.40,
		ShapeScale: map[string]float64{
			ShapeCode: 1.00, ShapeDiff: 1.05, ShapeGrep: 1.25, ShapeStructured: 1.20, ShapeLog: 1.45,
			ShapeProse: 1.15,
		},
		TopK: 3, Headers: 1, CodeHeaders: 2,
		Gap: 1, MaxGapBytes: 40, MinChars: 512, MinCodeChars: 512, MinQueryTerms: 1, MinCut: 0.05,
	},
	// smart_max pairs Edit-safe balanced pruning on source code and diffs with
	// max pruning on high-volume non-code outputs (logs, search, prose, dumps).
	// Shape dispatch happens deterministically from context bytes inside Compress.
	"smart_max": {
		Lambda: 0.0190, ProbPower: 1.15, TokenBeta: 0.50, MarkerTokens: 5.5, Cohesion: 0.02, MeanScale: 0.40,
		TopK: 3, Headers: 1, CodeHeaders: 3, CodeContext: 1, CodePadMinShare: 0,
		Gap: 1, MaxGapBytes: 40, MinChars: 512, MinCodeChars: 900, MinQueryTerms: 2, MinCut: 0.05,
	},
}

// DefaultPoint is used when Options.Point is empty.
const DefaultPoint = "balanced"

// Options selects how much to keep.
type Options struct {
	Policy          *Policy
	Forest          *Forest
	Point           string
	AnnotateOmitted bool
}

// Result is the outcome of one Compress call.
type Result struct {
	Output       string
	Point        string
	Reason       string
	Policy       Policy
	KeptLines    int
	RemovedLines int
	Unchanged    bool
}

// Compress keeps the lines of context that the query needs. A blank query is
// no query: the context comes back unchanged.
func Compress(context, query string, opts Options) Result {
	name, policy, ok := resolveCompressPolicy(opts)
	if !ok {
		return unchanged(context, name, policy, "unknown operating point")
	}
	nLines := lineCount(context)
	if out, stop := guardCompressSize(context, query, name, policy, nLines); stop {
		return out
	}
	splitLines := strings.Split(context, "\n")
	shape := ClassifyShape(splitLines)
	if opts.Policy == nil && name == "smart_max" {
		policy = smartMaxPolicy(policy, shape)
	}
	if out, stop := guardCompressQuery(context, query, name, policy, shape); stop {
		return out
	}
	return scoreAndCut(context, query, opts, name, policy, shape, nLines)
}

// resolveCompressPolicy selects the operating point and policy. ok is false
// when the named point does not exist.
func resolveCompressPolicy(opts Options) (name string, policy Policy, ok bool) {
	if opts.Policy != nil {
		return "custom", *opts.Policy, true
	}
	name = opts.Point
	if name == "" {
		name = DefaultPoint
	}
	p, found := Points[name]
	if !found {
		return name, Policy{}, false
	}
	return name, p, true
}

// guardCompressSize rejects inputs that must pass through unchanged for size
// or shape reasons. stop is true when the build must return out.
func guardCompressSize(context, query, name string, policy Policy, nLines int) (out Result, stop bool) {
	switch {
	case strings.TrimSpace(query) == "":
		return unchanged(context, name, policy, "no query"), true
	case len(context) < policy.MinChars:
		return unchanged(context, name, policy, "context below the minimum size"), true
	case len(context) > maxContextBytes:
		return unchanged(context, name, policy, "context over 8 MiB"), true
	case nLines > maxContextLines:
		return unchanged(context, name, policy, "context over 200,000 lines"), true
	case nLines <= max(3, policy.TopK):
		return unchanged(context, name, policy, "cut below the minimum"), true
	case strings.Contains(context, "…") && hasMarkerLine(context):
		return unchanged(context, name, policy, "context has a line that reads as an elision marker"), true
	}
	return Result{}, false
}

// smartMaxPolicy adapts the smart_max point to the payload shape, keeping the
// caller's minimum query terms.
func smartMaxPolicy(policy Policy, shape string) Policy {
	minTerms := policy.MinQueryTerms
	if shape == ShapeCode || shape == ShapeDiff {
		policy = Points["balanced"]
	} else {
		policy = Points["max"]
	}
	if minTerms > policy.MinQueryTerms {
		policy.MinQueryTerms = minTerms
	}
	return policy
}

// guardCompressQuery rejects vague or exhaustive queries and small active
// code files. stop is true when the build must return out.
func guardCompressQuery(context, query, name string, policy Policy, shape string) (out Result, stop bool) {
	switch {
	case policy.MinQueryTerms > 0 && isExhaustiveQuery(query):
		return unchanged(context, name, policy, "exhaustive query"), true
	case policy.MinQueryTerms > 0 && isVagueQuery(query, policy.MinQueryTerms):
		return unchanged(context, name, policy, "vague query"), true
	case policy.MinCodeChars > policy.MinChars && len(context) < policy.MinCodeChars && shape == ShapeCode:
		return unchanged(context, name, policy, "small active code file"), true
	}
	return Result{}, false
}

// scoreAndCut scores the context lines and applies the policy cut.
func scoreAndCut(context, query string, opts Options, name string, policy Policy, shape string, nLines int) Result {
	var (
		lines  []string
		scores []float64
		err    error
	)
	if opts.Forest != nil {
		lines, scores = ScoreWith(opts.Forest, context, query)
	} else {
		lines, scores, err = Score(context, query)
		if err != nil {
			return unchanged(context, name, policy, err.Error())
		}
	}
	aux := buildSelectionAux(lines)
	scores = refineScoresWith(lines, scores, query, shape, aux)
	out, kept := policy.applyPrepared(lines, scores, opts.AnnotateOmitted, shape, aux)
	if float64(normByteLen(out)) > float64(normByteLen(context))*(1-policy.MinCut) {
		return unchanged(context, name, policy, "cut below the minimum")
	}
	return Result{Output: out, KeptLines: kept, RemovedLines: nLines - kept, Point: name, Policy: policy}
}

func normByteLen(s string) int {
	return len(s) - strings.Count(s, "\r\n")
}

func refineScoresForSelection(lines []string, scores []float64, query, shape string) []float64 {
	n := len(lines)
	if n == 0 || len(scores) != n {
		return scores
	}
	aux := buildSelectionAux(lines)
	return refineScoresWith(lines, scores, query, shape, aux)
}

// selectionAux is the per-line blank/indent/section state both score
// refinement and policy application need. Building it once in ScoreAndCut
// replaces the three full line scans Compress used to run after scoring.
type selectionAux struct {
	// blank is this line blank after trimming the whole line (what the policy
	// selector and section scan use).
	blank []bool
	// refBlank is blank after trimming the line-number body (what the score
	// refinement uses). It differs only for a gutter whose body is empty.
	refBlank []bool
	indent   []int
	section  []int
}

// buildSelectionAux scans the lines once and records every per-line field the
// refinement and the policy application read.
func buildSelectionAux(lines []string) *selectionAux {
	n := len(lines)
	aux := &selectionAux{
		blank:    make([]bool, n),
		refBlank: make([]bool, n),
		indent:   make([]int, n),
		section:  make([]int, n),
	}
	open := -1
	for i, line := range lines {
		lineNoCR := strings.TrimSuffix(line, "\r")
		aux.blank[i] = strings.TrimSpace(lineNoCR) == ""
		aux.indent[i] = indentOf(lineNoCR)
		aux.section[i] = open
		body, _ := stripLineNumberInfo(lineNoCR)
		tb := strings.TrimSpace(body)
		aux.refBlank[i] = tb == ""
		if hasAnyPrefix(tb, sectionPrefixes) || len(tb) < 120 && strings.HasPrefix(tb, "[") && strings.HasSuffix(tb, "]") {
			open = i
		}
	}
	return aux
}

// refineScoresWith applies the semantic, decoy, and unit-pooling adjustments
// using aux's precomputed blank/indent state.
func refineScoresWith(lines []string, scores []float64, query, shape string, aux *selectionAux) []float64 {
	blank := aux.refBlank
	indent := aux.indent
	refined := applySemanticAndDecoyAdjustments(lines, scores, blank, query, shape)
	switch shape {
	case ShapeCode:
		refined = applyCodeUnitPooling(lines, refined, blank, indent, query)
	case ShapeDiff:
		refined = applyDiffUnitPooling(lines, refined, blank, query)
	case ShapeProse:
		refined = applyProseSectionPooling(lines, refined, blank, query)
	}
	return refined
}

// Score splits context at "\n" and returns its lines with each line's keep
// probability for the query; blank lines score 0. Fails closed on oversized
// inputs matching Compress's safety caps.
func Score(context, query string) ([]string, []float64, error) {
	if len(context) > maxContextBytes {
		return nil, nil, fmt.Errorf("context over 8 MiB")
	}
	if lineCount(context) > maxContextLines {
		return nil, nil, fmt.Errorf("context over 200,000 lines")
	}
	m, err := model()
	if err != nil {
		return nil, nil, err
	}
	lines, scores := ScoreWith(m, context, query)
	return lines, scores, nil
}

// ScoreWith scores context with an explicit Forest (supports both single-stage
// KEEP v1 and two-stage contextual stacked KEEP v2 models). On contexts of 256
// lines or more each independent scoring pass is split across workers; every
// index is written by exactly one worker, so results stay bit-identical.
func ScoreWith(m *Forest, context, query string) ([]string, []float64) {
	lines, rows, aux, release := lineFeaturesWithAux(context, query, true)
	scores := make([]float64, len(lines))
	if m.stage2 == nil {
		scoreRows(scores, rows, aux.Blank, m, true)
		if release != nil {
			release()
		}
		return lines, scores
	}
	raw1 := make([]float64, len(lines))
	scoreRows(raw1, rows, aux.Blank, m, false)
	rows2, release2 := buildStage2RowsPooled(lines, rows, raw1, aux)
	// Stage-1 rows are dead once the Stage-2 matrix is built.
	if release != nil {
		release()
	}
	scoreRows(scores, rows2, aux.Blank, m.stage2, true)
	if release2 != nil {
		release2()
	}
	return lines, scores
}

// scoreRows writes the forest's score for every non-blank row i into out[i].
// Ranges are disjoint per worker, so the writes are race-free and every score
// stays bit-identical to the one it would get scored alone. The forest is
// specialised once against the whole row set, then shared by every worker.
func scoreRows(out []float64, rows [][]float32, blank []bool, m *forest, sigmoid bool) {
	n := len(out)
	cf := m.prepare(rows, blank)
	workers := min(runtime.GOMAXPROCS(0), n/16)
	if workers <= 1 {
		m.evalRows(cf, rows, blank, out, sigmoid)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	chunk = (chunk + evalTile - 1) / evalTile * evalTile
	for lo := 0; lo < n; lo += chunk {
		hi := min(lo+chunk, n)
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			m.evalRows(cf, rows[lo:hi], blank[lo:hi], out[lo:hi], sigmoid)
		}(lo, hi)
	}
	wg.Wait()
}

// sampleShapeIndices picks up to 90 non-blank line indices spread across head,
// middle, and tail so long file docstrings or git-show commit messages never
// blind shape detection.
func sampleShapeIndices(lines []string) []int {
	nonBlank := make([]int, 0, min(len(lines), 256))
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			nonBlank = append(nonBlank, i)
		}
	}
	if len(nonBlank) <= 90 {
		return nonBlank
	}
	out := make([]int, 0, 90)
	// First 45 non-blank lines
	out = append(out, nonBlank[:45]...)
	// Middle 25 non-blank lines
	midStart := (len(nonBlank) - 25) / 2
	if midStart < 45 {
		midStart = 45
	}
	midEnd := min(len(nonBlank)-20, midStart+25)
	if midEnd > midStart {
		out = append(out, nonBlank[midStart:midEnd]...)
	}
	// Last 20 non-blank lines
	out = append(out, nonBlank[len(nonBlank)-20:]...)
	return out
}

func isDelimitedTableRow(s string, sep byte) int {
	n := strings.Count(s, string(sep))
	if n < 2 {
		return 0
	}
	if sep == ',' {
		// Prose sentences like "A, B, and C." put a space after every comma and end
		// with punctuation; real CSV rows rarely have ", " on every comma.
		if strings.Count(s, ", ") == n && (strings.HasSuffix(s, ".") || strings.HasSuffix(s, ";") ||
			strings.Contains(s, " and ")) {
			return 0
		}
	}
	return n + 1
}

var (
	//nolint:gochecknoglobals // read-only keyword table, intentionally package-level.
	codeExtraPrefixes = []string{
		"#!/", "set -", "export ", "echo ", "rsync ", "systemctl ", "chmod ", "mkdir ",
		"create table ", "create policy ", "create or replace ", "create index ", "create function ", "create view ",
		"select ", "insert into ", "alter table ", "drop table ", "update ", "delete from ", "with check ",
		"resource \"", "data \"", "module \"", "variable \"", "output \"", "provider \"", "terraform {",
		"from ", "workdir ", "copy ", "run ", "env ", "expose ", "cmd ", "entrypoint ", "arg ",
		".phony:", "elif ", "else:", "except ", "finally:", "try:", "with ", "yield ", "raise ",
	}
	logfmtLevelRe = regexp.MustCompile(`(?i)(?:\blevel=(?:info|debug|trace|warn|warning|error|fatal|panic)\b` +
		`|"level"\s*:\s*"(?:info|debug|trace|warn|warning|error|fatal|panic)"` +
		`|\[(?:info|debug|trace|warn|warning|error|fatal|crit)\])`)
)

// ClassifyShape detects the payload shape deterministically in O(1) over up to
// 90 non-blank lines sampled from head, middle, and tail (zero oracle labels).
func ClassifyShape(lines []string) string {
	idxs := sampleShapeIndices(lines)
	if len(idxs) == 0 {
		return ShapeProse
	}
	st, tmpls := tallyShapeLines(lines, idxs)
	if st.sampled == 0 {
		return ShapeProse
	}
	return decideShape(lines, idxs, st, tmpls)
}

// tallyShapeLines samples and tallies the indexed lines, returning the tally
// and the template clusters.
func tallyShapeLines(lines []string, idxs []int) (*shapeTally, map[string]struct{}) {
	st := newShapeTally()
	tmpls := map[string]struct{}{}
	var tc tmplCache
	for _, idx := range idxs {
		line := strings.TrimSuffix(lines[idx], "\r")
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		st.sampled++
		st.totalLen += len(t)
		tmpls[tc.template(st.tallyLine(line, t))] = struct{}{}
	}
	return st, tmpls
}

// decideShape applies the shape rules in precedence order.
func decideShape(lines []string, idxs []int, st *shapeTally, tmpls map[string]struct{}) string {
	f := float64(st.sampled)
	// 1. Explicit git diffs (head/middle/tail sampling catches git show and -U20).
	if isDiffShape(st, f) {
		return ShapeDiff
	}
	// 2. Explicit stack traces and test-runner logs.
	if isTraceShape(st) {
		return ShapeLog
	}
	// 3. Timestamped, logfmt, NDJSON, or noisy logs take precedence over Read
	// arrow gutters, kvHits, and codeHits so logs opened via Claude Code Read
	// still receive log-shape scoring, decoy dampening, and verified invariants.
	if isTimestampedLogShape(st, f) {
		return ShapeLog
	}
	// 4. Consistent delimited tables (CSV / TSV / pipe) take precedence over
	// Read arrow gutters, numeric gutters, and log fallback.
	if isDelimitedTableShape(st, f) {
		return ShapeStructured
	}
	// 5. Grep output (`path/file.ext:line: ...` or single-file `rg -n` with
	// jumping line numbers), including when read from a saved file via Read.
	if isGrepShape(st, f) {
		return ShapeGrep
	}
	// 6. JSON (objects or arrays of strings) and pure YAML/TOML key-value configs
	// (guarded against CSS/Python/source code and Markdown documents with ## headings).
	if isJSONConfigShape(st, f) {
		return ShapeStructured
	}
	// 7. Markdown prose with headings (guarded against Python `# comment` code).
	if isMarkdownShape(st, f) {
		return ShapeProse
	}
	// 8. Explicit Read-tool arrow gutters ("   42→...") on non-log/non-grep/non-markdown
	// files are source code (Go, Python, JS/TS/TSX, Rust, CSS, SQL, Bash).
	if isArrowGutterCodeShape(st, f) {
		return ShapeCode
	}
	// 9. Source code (with or without line-number gutters, including Python/Bash/SQL/Dockerfile/Makefile,
	// and Python files with long leading triple-quoted docstrings).
	if isSourceCodeShape(st, f, lines, idxs) {
		return ShapeCode
	}
	return decideFallbackShape(st, f, tmpls)
}

// decideFallbackShape applies the trailing numeric-gutter and log/prose fallbacks.
func decideFallbackShape(st *shapeTally, f float64, tmpls map[string]struct{}) string {
	// Single-file `rg -n` (`42:matching line`) has numeric `:` gutters without arrow gutters.
	if float64(st.numGutterHits)/f >= 0.30 && float64(st.arrowGutterHits)/f < 0.10 {
		return ShapeGrep
	}
	tmplRatio := float64(len(tmpls)) / f
	if st.sampled >= 8 && (tmplRatio <= 0.55 || float64(st.errHits)/f >= 0.08) {
		return ShapeLog
	}
	if float64(st.totalLen)/f < 90 && tmplRatio <= 0.72 && st.mdFlagHits == 0 {
		return ShapeLog
	}
	return ShapeProse
}

// isDiffShape reports explicit git diffs.
func isDiffShape(st *shapeTally, f float64) bool {
	return st.diffHdrHits >= 2 ||
		(st.diffHdrHits >= 1 && float64(st.diffHits)/f >= 0.04) ||
		(float64(st.diffHits)/f >= 0.14 && st.mdFlagHits == 0)
}

// isTraceShape reports explicit stack traces and test-runner logs.
func isTraceShape(st *shapeTally) bool {
	return st.traceHits >= 2 || st.testRunnerHits >= 2
}

// isTimestampedLogShape reports timestamped, logfmt, NDJSON, or noisy logs.
func isTimestampedLogShape(st *shapeTally, f float64) bool {
	return st.sampled >= 6 && (float64(st.tsHits)/f >= 0.25 || float64(st.ndjsonHits)/f >= 0.35 ||
		(float64(st.noiseHits)/f >= 0.18 && float64(st.strongCodeHits)/f < 0.15 && st.mdHeadingHits == 0 &&
			st.mdFlagHits == 0))
}

// isDelimitedTableShape reports consistent delimited tables.
func isDelimitedTableShape(st *shapeTally, f float64) bool {
	return st.sampled >= 5 && (float64(maxModeInt(st.csvCols))/f >= 0.55 || float64(maxModeInt(st.tsvCols))/f >= 0.55 ||
		float64(maxModeInt(st.pipeCols))/f >= 0.55) && float64(st.strongCodeHits)/f < 0.15
}

// isGrepShape reports grep output with jumping line numbers.
func isGrepShape(st *shapeTally, f float64) bool {
	return (float64(st.grepHits)/f >= 0.25 && float64(st.strongCodeHits)/f < 0.15) ||
		(float64(st.colonGutterHits)/f >= 0.40 && st.colonJumpHits >= 3)
}

// isJSONConfigShape reports JSON and pure YAML/TOML key-value configs.
func isJSONConfigShape(st *shapeTally, f float64) bool {
	return float64(st.jsonHits)/f >= 0.20 ||
		(st.sampled >= 6 && float64(st.jsonHits+st.jsonElemHits)/f >= 0.65) ||
		(st.sampled >= 6 && float64(st.kvHits)/f >= 0.45 && st.mdSubHeadHits < 2 &&
			float64(st.strongCodeHits)/f < 0.12 && float64(st.codeHits)/f < 0.20 &&
			float64(st.noiseHits)/f < 0.10)
}

// isMarkdownShape reports Markdown prose with headings.
func isMarkdownShape(st *shapeTally, f float64) bool {
	return (st.mdSubHeadHits >= 2 && float64(st.strongCodeHits)/f < 0.12) ||
		(st.mdHeadingHits >= 1 && float64(st.strongCodeHits)/f < 0.15 && float64(st.numGutterHits)/f < 0.30) ||
		(st.mdHeadingHits >= 2 && float64(st.strongCodeHits)/f < 0.08 && float64(st.codeHits)/f < 0.15)
}

// isArrowGutterCodeShape reports source files with Read-tool arrow gutters.
func isArrowGutterCodeShape(st *shapeTally, f float64) bool {
	return float64(st.arrowGutterHits)/f >= 0.30
}

// isSourceCodeShape reports source code with or without line-number gutters.
func isSourceCodeShape(st *shapeTally, f float64, lines []string, idxs []int) bool {
	return float64(st.strongCodeHits)/f >= 0.16 || (float64(st.codeHits)/f >= 0.24 && float64(st.noiseHits)/f < 0.18) ||
		(st.strongCodeHits >= 2 && strings.Contains(lines[idxs[0]], `"""`))
}

// maxModeInt returns the largest bucket count in a column histogram.
func maxModeInt(m map[int]int) int {
	best := 0
	for _, cnt := range m {
		if cnt > best {
			best = cnt
		}
	}
	return best
}

// shapeTally accumulates per-line sampling counters for ClassifyShape.
type shapeTally struct {
	csvCols          map[int]int
	pipeCols         map[int]int
	tsvCols          map[int]int
	strongCodeHits   int
	mdSubHeadHits    int
	ndjsonHits       int
	kvHits           int
	grepHits         int
	arrowGutterHits  int
	numGutterHits    int
	colonGutterHits  int
	codeHits         int
	sampled          int
	mdHeadingHits    int
	jsonElemHits     int
	mdFlagHits       int
	errHits          int
	noiseHits        int
	tsHits           int
	traceHits        int
	testRunnerHits   int
	totalLen         int
	jsonHits         int
	diffHits         int
	diffHdrHits      int
	prevColonLineNum int
	colonJumpHits    int
}

func newShapeTally() *shapeTally {
	return &shapeTally{
		prevColonLineNum: -1,
		csvCols:          map[int]int{}, tsvCols: map[int]int{}, pipeCols: map[int]int{},
	}
}

// tallyLine folds one sampled line into the counters and returns its trimmed
// body for template clustering.
func (st *shapeTally) tallyLine(line, t string) string {
	body, hasG, isArrow := stripLineNumberDetailed(line)
	tb := strings.TrimSpace(body)
	bo := strings.ToLower(tb)
	st.tallyGutter(t, isArrow, hasG)
	st.tallyDiffAndJSON(tb, bo)
	st.tallyLogAndTest(tb, bo)
	st.tallyCodeAndTables(body, tb, bo)
	return tb
}

// tallyGutter counts Read-tool arrow gutters and single-file `rg -n`
// numeric gutters with jumping line numbers.
func (st *shapeTally) tallyGutter(t string, isArrow, hasG bool) {
	if isArrow {
		st.arrowGutterHits++
	}
	if !hasG || isArrow {
		return
	}
	st.numGutterHits++
	// Detect single-file `rg -n` (`42:match`) with non-consecutive line numbers.
	colonIdx := strings.IndexByte(t, ':')
	if colonIdx <= 0 || colonIdx > 7 {
		return
	}
	allDig := true
	num := 0
	for k := 0; k < colonIdx; k++ {
		if t[k] < '0' || t[k] > '9' {
			allDig = false
			break
		}
		num = num*10 + int(t[k]-'0')
	}
	if !allDig {
		return
	}
	st.colonGutterHits++
	if st.prevColonLineNum >= 0 && num-st.prevColonLineNum > 1 {
		st.colonJumpHits++
	}
	st.prevColonLineNum = num
}

// tallyDiffAndJSON counts diff headers/hunks, JSON/NDJSON shapes, and
// `--flag` config markers.
func (st *shapeTally) tallyDiffAndJSON(tb, bo string) {
	if strings.HasPrefix(bo, "diff --git") || strings.HasPrefix(bo, "@@ ") || strings.HasPrefix(bo, "@@-") ||
		strings.HasPrefix(bo, "+++ ") || strings.HasPrefix(bo, "--- a/") {
		st.diffHdrHits++
		st.diffHits++
		return
	}
	if (strings.HasPrefix(bo, "+") && !strings.HasPrefix(bo, "+++")) ||
		(strings.HasPrefix(bo, "-") && !strings.HasPrefix(bo, "---") && !strings.HasPrefix(bo, "- ") &&
			!strings.HasPrefix(bo, "--")) {
		st.diffHits++
	}
	st.tallyJSON(tb, bo)
}

// tallyJSON counts JSON/NDJSON shapes and `--flag` config markers.
func (st *shapeTally) tallyJSON(tb, bo string) {
	if strings.HasPrefix(bo, "--") && len(bo) > 2 && bo[2] >= 'a' && bo[2] <= 'z' {
		st.mdFlagHits++
	}
	if strings.HasPrefix(tb, "{") && strings.HasSuffix(tb, "}") && strings.Contains(tb, `":`) {
		st.ndjsonHits++
	}
	if strings.HasPrefix(bo, `"`) && strings.Contains(bo, `":`) {
		st.jsonHits++
	} else if (strings.HasPrefix(bo, `"`) && (strings.HasSuffix(bo, `",`) || strings.HasSuffix(bo, `"`))) ||
		bo == "[" || bo == "]" || bo == "{" || bo == "}" || bo == "}," {
		st.jsonElemHits++
	}
}

// tallyLogAndTest counts timestamp/logfmt traces, test-runner markers,
// key-value lines, and path lines.
func (st *shapeTally) tallyLogAndTest(tb, bo string) {
	if isTimestampLogLine(tb) {
		st.tsHits++
	}
	if strings.HasPrefix(bo, "traceback (most recent call last)") ||
		strings.HasPrefix(bo, "goroutine ") ||
		(strings.HasPrefix(bo, "panic:") && !strings.Contains(bo, "(")) ||
		(strings.Contains(bo, `file "`) && strings.Contains(bo, ", line ")) {
		st.traceHits++
	}
	if strings.HasPrefix(bo, "=== run") || strings.HasPrefix(bo, "--- pass:") ||
		strings.HasPrefix(bo, "--- fail:") || strings.HasPrefix(bo, "=== test session starts") ||
		strings.HasPrefix(bo, "failed ") || strings.HasPrefix(bo, "fail\t") {
		st.testRunnerHits++
	}
	if isKeyValue(bo) && !isTimestampLogLine(tb) {
		st.kvHits++
	}
	if hasPathLine(tb) {
		st.grepHits++
	}
}

// tallyCodeAndTables counts markdown headings, code/signature lines, error
// keywords, noise lines, and delimited-table columns.
func (st *shapeTally) tallyCodeAndTables(body, tb, bo string) {
	// Markdown headings ("# Title", "## Overview") have a space and title text.
	isMDHead := strings.HasPrefix(tb, "#") && strings.HasPrefix(strings.TrimLeft(tb, "#"), " ") &&
		!strings.HasPrefix(bo, "#include") && !strings.HasPrefix(bo, "#!/")
	if isMDHead {
		st.mdHeadingHits++
		if strings.HasPrefix(tb, "##") {
			st.mdSubHeadHits++
		}
	}
	st.tallyCode(body, tb, bo, isMDHead)
	if errorWordIdx.contains(bo) {
		st.errHits++
	}
	if isNoiseLogLine(tb, bo, bo) || mayLogfmtLevel(tb) && logfmtLevelRe.MatchString(tb) {
		st.noiseHits++
	}
	if c := isDelimitedTableRow(tb, ','); c >= 3 {
		st.csvCols[c]++
	}
	if c := isDelimitedTableRow(tb, '\t'); c >= 3 {
		st.tsvCols[c]++
	}
	if c := isDelimitedTableRow(tb, '|'); c >= 3 {
		st.pipeCols[c]++
	}
}

// tallyCode counts code/signature lines: sig words, returns, imports,
// closers, comments, code-extra prefixes, and brace-heavy lines.
func (st *shapeTally) tallyCode(body, tb, bo string, isMDHead bool) {
	isPyAssign := strings.Contains(bo, " = ") && !strings.HasPrefix(bo, `"`)
	isCodeLine := hasAnyPrefix(bo, sigWords) || isReturnControl(bo) || isImportDecl(bo) ||
		isClosingPunct(bo) || (isCommentLine(bo) && !isMDHead) || hasAnyPrefix(bo, codeExtraPrefixes) ||
		(strings.ContainsAny(bo, "{};") && st.ndjsonHits == 0 && !strings.HasPrefix(bo, `"`) &&
			!strings.HasPrefix(tb, "{")) || isPyAssign || strings.HasPrefix(body, "\t")
	if isCodeLine {
		st.codeHits++
	}
	if hasAnyPrefix(bo, sigWords) || isReturnControl(bo) || isImportDecl(bo) ||
		hasAnyPrefix(bo, codeExtraPrefixes) || isClosingPunct(bo) {
		st.strongCodeHits++
	}
}

var wholeContentExhaustiveRe = regexp.MustCompile(
	`(?i)(?:` +
		`\b(?:review|audit|check|read|inspect|summarize|explain)\s+(?:the\s+|this\s+)?(?:whole|entire|full|complete|all)\b` +
		`|\b(?:count|list|find|check|verify|enumerate|show|give|extract|compare|sum|total|dump|print)` +
		`\s+(?:me\s+)?(?:all|every)\b` +
		`|\bhow\s+many\b` +
		`|\b(?:count|sum|enumerate)\s+(?:the\s+)?\w+\b` +
		`|\bwhat\s+are\s+all\b` +
		`|\bwhich\s+files\b` +
		`|\blist\s+(?:the\s+)?(?:endpoints|routes|functions|methods|keys|vars|variables|env|environment` +
		`|errors|tests|files|items|rows|records|imports|dependencies|fields|options|flags)\b` +
		`|\bevery\s+(?:single\s+)?(?:line|file|occurrence|match|instance|item|test|error|function` +
		`|method|route|endpoint|field|key|row|record|entry|warning|import|config|case|branch|call|note)\b` +
		`|\bline\s+by\s+line\b` +
		`|(?:逐行|整个文件|所有函数|全部文件|列出所有|统计所有|todo\s+el\s+archivo|l[ií]nea\s+por\s+l[ií]nea)` +
		`)`,
)

var bareContinuationRe = regexp.MustCompile(
	`(?i)^\s*(?:fix\s+it|continue|proceed|go\s+ahead|yes|ok|okay|do\s+it|looks?\s+good|lgtm|ship\s+it)[\s.,!?]*$`,
)

var criticalErrPinRe = regexp.MustCompile(
	`(?i)(?:` +
		`\berror:|(?-i:\bERROR\s+\S)|\blevel=(?:error|fatal|panic)\b` +
		`|"level"\s*:\s*"(?:error|fatal|panic)"|\[(?:error|fatal|crit)\]` +
		`|exception:|traceback\b|panic:|fatal:` +
		`|\b(?:assertionerror|typeerror|syntaxerror|referenceerror|keyerror|valueerror` +
		`|runtimeerror|attributeerror|importerror|modulenotfounderror|nullpointerexception)\b` +
		`|\b(?:oomkilled|econnrefused|etimedout|sigsegv|segfault)\b` +
		`|\bstatus[=:]\s*5\d\d\b` +
		`|---\s+fail:|^\s*fail\t|^\s*failed\s+\S|(?-i:^\s*FAIL\s+\S)` +
		`)`,
)

// isCriticalErrLine reports whether line is an explicit error/traceback/panic/
// failure line that must never be elided. hasCriticalRoot rejects ordinary
// lines with one cheap pass, so the regex only runs on plausible matches.
func isCriticalErrLine(line string) bool {
	if !hasCriticalRoot(line) {
		return false
	}
	return criticalErrPinRe.MatchString(line)
}

// criticalRootNeedles groups the substrings that every criticalErrPinRe branch
// requires by their lowercased first byte, so hasCriticalRoot pays one table
// lookup per candidate byte instead of a nine-way switch.
//
//nolint:gochecknoglobals // read-only needle table, intentionally package-level.
var criticalRootNeedles = [128][]string{
	'-': {"---"},
	'c': {"crit"},
	'e': {"error", "exception", "econnrefused", "etimedout"},
	'f': {"fatal", "fail"},
	'l': {"level"},
	'o': {"oomkilled"},
	'p': {"panic"},
	's': {"status", "sigsegv", "segfault"},
	't': {"traceback"},
}

// hasCriticalRoot reports whether line contains one of the substrings that
// every criticalErrPinRe branch requires, ignoring ASCII case.
func hasCriticalRoot(line string) bool {
	for i := 0; i < len(line); i++ {
		b := line[i]
		if b >= 128 {
			continue
		}
		for _, needle := range criticalRootNeedles[lowerASCII(b)] {
			if hasPrefixFold(line[i:], needle) {
				return true
			}
		}
	}
	return false
}

// hasPrefixFold reports whether s starts with lit, ignoring ASCII case.
func hasPrefixFold(s, lit string) bool {
	if len(s) < len(lit) {
		return false
	}
	for i := 0; i < len(lit); i++ {
		if lowerASCII(s[i]) != lit[i] {
			return false
		}
	}
	return true
}

// IsWholeContentQuery reports whether query explicitly asks to inspect, count,
// enumerate, or review the entire payload (so even structural body-elision
// should fail closed verbatim).
func IsWholeContentQuery(query string) bool {
	q := strings.TrimSpace(query)
	if len(q) == 0 {
		return false
	}
	if len(q) <= maxQueryBytes {
		return wholeContentExhaustiveRe.MatchString(q)
	}
	head := q[:maxQueryBytes/2]
	tail := q[len(q)-maxQueryBytes/2:]
	return wholeContentExhaustiveRe.MatchString(head) || wholeContentExhaustiveRe.MatchString(tail)
}

func isExhaustiveQuery(query string) bool {
	q := strings.TrimSpace(query)
	if len(q) == 0 {
		return false
	}
	if IsWholeContentQuery(q) {
		return true
	}
	return bareContinuationRe.MatchString(q)
}

// ShouldRefuseQuery reports whether a human query should fail closed verbatim
// under the named operating point (blank, exhaustive whole-file/count-all ask,
// or vague filler-only query). Callers that enrich the scoring query with tool
// metadata should check the bare human query with ShouldRefuseQuery first so
// tool paths cannot bypass vague/exhaustive refusal.
func ShouldRefuseQuery(query, point string) bool {
	if strings.TrimSpace(query) == "" {
		return true
	}
	if point == "" {
		point = DefaultPoint
	}
	p, ok := Points[point]
	if !ok {
		return true
	}
	if p.MinQueryTerms <= 0 {
		return false
	}
	return isExhaustiveQuery(query) || isVagueQuery(query, p.MinQueryTerms)
}

//nolint:gochecknoglobals // read-only stopword table, intentionally package-level.
var vagueFillerWords = map[string]bool{
	"ok": true, "okay": true, "yes": true, "yep": true, "sure": true, "thanks": true,
	"continue": true, "go": true, "proceed": true, "done": true, "next": true,
	"please": true, "fix": true, "check": true, "look": true, "help": true,
	"this": true, "that": true, "now": true, "try": true, "again": true, "run": true,
	"do": true, "did": true, "does": true, "can": true, "could": true, "would": true,
	"should": true, "will": true, "have": true, "has": true, "had": true, "just": true,
	"make": true, "work": true, "working": true, "not": true, "still": true,
	"broken": true, "wrong": true, "issue": true, "problem": true, "bug": true,
	"stuff": true, "thing": true, "here": true, "there": true, "you": true,
	"we": true, "me": true, "my": true, "your": true, "same": true, "also": true,
	"yet": true, "lgtm": true, "ship": true, "ahead": true, "good": true,
	"继续": true, "好的": true, "谢谢": true,
}

func isVagueQuery(query string, minTerms int) bool {
	if len(compoundTerms(query)) > 0 || len(exactCaseSymbols(query)) > 0 || len(queryBasenames(query)) > 0 {
		return false
	}
	words, _ := tokenize(query)
	info := 0
	for _, w := range words {
		if len(w) >= 2 && !vagueFillerWords[w] {
			info++
			if info >= minTerms {
				return false
			}
		}
	}
	return true
}

// Apply selects lines by score and renders them: kept lines verbatim, one
// marker line per removed run. Fails closed on mismatched slices and sanitizes
// non-finite scores so callers can never trigger panics or NaN propagation.
func (p Policy) Apply(lines []string, scores []float64) (string, int) {
	return p.applyWithOptions(lines, scores, false)
}

func (p Policy) applyWithOptions(lines []string, scores []float64, annotate bool) (string, int) {
	if len(lines) == 0 {
		return "", 0
	}
	return p.applyPrepared(lines, scores, annotate, ClassifyShape(lines), buildSelectionAux(lines))
}

// applyPrepared is applyWithOptions with the shape and the per-line
// blank/indent/section state that Compress already computed.
func (p Policy) applyPrepared(
	lines []string, scores []float64, annotate bool, shape string, aux *selectionAux,
) (string, int) {
	if len(lines) == 0 {
		return "", 0
	}
	if len(lines) != len(scores) {
		return strings.Join(lines, "\n"), len(lines)
	}
	final := len(lines) > 1 && lines[len(lines)-1] == ""
	if final {
		n := len(lines) - 1
		lines, scores = lines[:n], scores[:n]
	}
	cleanScores := make([]float64, len(scores))
	for i, s := range scores {
		if math.IsNaN(s) || math.IsInf(s, -1) || s < 0 {
			cleanScores[i] = 0
		} else if math.IsInf(s, 1) || s > 1 {
			cleanScores[i] = 1
		} else {
			cleanScores[i] = s
		}
	}
	n := len(lines)
	blank := aux.blank[:n]
	indent := aux.indent[:n]
	section := aux.section[:n]
	out, kept := renderWithOptions(
		lines, selectLines(lines, cleanScores, blank, indent, section, shape, p), final, shape, annotate)
	if final {
		out += "\n"
	}
	return out, kept
}

func unchanged(context, name string, policy Policy, reason string) Result {
	return Result{
		Output: context, KeptLines: lineCount(context), Point: name, Policy: policy,
		Unchanged: true, Reason: reason,
	}
}

func lineCount(context string) int {
	return strings.Count(strings.TrimSuffix(context, "\n"), "\n") + 1
}

// mayLogfmtLevel reports whether s can match logfmtLevelRe: every branch needs
// a "level" word or a bracketed level tag.
func mayLogfmtLevel(s string) bool {
	if strings.IndexByte(s, '[') >= 0 {
		return true
	}
	for i := 0; i < len(s); i++ {
		if lowerASCII(s[i]) == 'l' && hasPrefixFold(s[i:], "level") {
			return true
		}
	}
	return false
}

// hasMarkerLine reports whether any line of s reads as an elision marker. The
// hand parser is byte-for-byte equivalent to the marker grammar
// (`^[ \t]*… \d+ lines?(?: \([^\n]{1,140}\))? …[ \t\r]*$` per line) and never
// allocates or backtracks.
func hasMarkerLine(s string) bool {
	for start := 0; start <= len(s); {
		end := strings.IndexByte(s[start:], '\n')
		if end < 0 {
			end = len(s)
		} else {
			end += start
		}
		if isMarkerLine(s[start:end]) {
			return true
		}
		if end == len(s) {
			return false
		}
		start = end + 1
	}
	return false
}

// isMarkerLine matches one "… N lines (note) …" line without its newline.
func isMarkerLine(line string) bool {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if !strings.HasPrefix(line[i:], "… ") {
		return false
	}
	i += len("… ")
	digits := i
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == digits || !strings.HasPrefix(line[i:], " line") {
		return false
	}
	i += len(" line")
	if i < len(line) && line[i] == 's' {
		i++
	}
	if isMarkerTail(line[i:]) {
		return true
	}
	if i >= len(line) || line[i] != ' ' || i+1 >= len(line) || line[i+1] != '(' {
		return false
	}
	for close := i + 4; close <= i+143 && close <= len(line); close++ {
		if line[close-1] == ')' && isMarkerTail(line[close:]) {
			return true
		}
	}
	return false
}

// isMarkerTail reports whether s is " …" followed only by spaces, tabs or CRs.
func isMarkerTail(s string) bool {
	if !strings.HasPrefix(s, " …") {
		return false
	}
	for i := len(" …"); i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' {
			return false
		}
	}
	return true
}

func fastLineTokens(line string) float64 {
	n := len(strings.TrimSpace(line))
	if n == 0 {
		return 0.5
	}
	return max(1.0, float64(n+3)/4.0)
}

// selectViterbi solves the exact O(N) token-knapsack DP over line keep/drop states.
func selectViterbi(lines []string, score []float64, blank []bool, order []int, shape string, p Policy) []bool {
	n := len(score)
	seed := make([]bool, n)
	if n == 0 {
		return seed
	}
	vp := viterbiScales(score, blank, shape, p)
	pPow, tokEff := viterbiLineWeights(lines, score, blank, p, vp)
	dp0, dp1, back0, back1 := viterbiForward(n, pPow, tokEff, p, vp)
	viterbiTraceback(seed, dp0, dp1, back0, back1, order, p.TopK)
	return seed
}

// viterbiParams carries the normalized knapsack knobs for selectViterbi.
type viterbiParams struct {
	lam       float64
	alpha     float64
	beta      float64
	mtEff     float64
	cohWeight float64
	relDenom  float64
}

// viterbiScales normalizes the policy knobs and measures the probability mass.
func viterbiScales(score []float64, blank []bool, shape string, p Policy) viterbiParams {
	var vp viterbiParams
	lam := p.Lambda
	if mult, ok := p.ShapeScale[shape]; ok && mult > 0 {
		lam *= mult
	}
	var maxP, sumP float64
	nbCnt := 0
	for i := range score {
		if blank[i] {
			continue
		}
		pr := min(1.0, max(0.0, score[i]))
		if pr > maxP {
			maxP = pr
		}
		sumP += pr
		nbCnt++
	}
	meanP := sumP / float64(max(1, nbCnt))
	if p.MeanScale != 0 && meanP > 0 {
		lam *= math.Pow(max(0.02, meanP)/0.08, p.MeanScale)
	}
	alpha := p.ProbPower
	if alpha <= 0 {
		alpha = 1.0
	}
	beta := p.TokenBeta
	if beta == 0 {
		beta = 0.50
	}
	markerTok := p.MarkerTokens
	if markerTok <= 0 {
		markerTok = 5.5
	}
	mtEff := math.Pow(markerTok, beta)
	if beta < 0 {
		mtEff = 0.7
	}
	// Scale cohesion proportionally to effLam so low-lambda conservative policies
	// never hit an artificial drop floor.
	cohWeight := p.Cohesion
	if cap := 0.8 * lam; cohWeight > cap {
		cohWeight = cap
	}
	vp.lam = lam
	vp.alpha = alpha
	vp.beta = beta
	vp.mtEff = mtEff
	vp.cohWeight = cohWeight
	vp.relDenom = max(0.05, maxP)
	return vp
}

// viterbiLineWeights computes per-line powered probabilities and token costs.
func viterbiLineWeights(
	lines []string, score []float64, blank []bool, p Policy, vp viterbiParams,
) (pPow, tokEff []float64) {
	n := len(score)
	pPow = make([]float64, n)
	tokEff = make([]float64, n)
	for i := range n {
		if blank[i] {
			tokEff[i] = viterbiBlankCost(vp.beta)
			continue
		}
		pr := min(1.0, max(0.0, score[i]))
		if p.RelMix > 0 {
			pr = (1.0-p.RelMix)*pr + p.RelMix*(pr/vp.relDenom)
		}
		if vp.alpha == 1.0 {
			pPow[i] = pr
		} else {
			pPow[i] = math.Pow(pr, vp.alpha)
		}
		if vp.beta < 0 {
			tokEff[i] = 1.0
		} else {
			tokEff[i] = math.Pow(fastLineTokens(lines[i]), vp.beta)
		}
	}
	return pPow, tokEff
}

// viterbiBlankCost is the token cost of a blank line.
func viterbiBlankCost(beta float64) float64 {
	if beta < 0 {
		return 0.25
	}
	return math.Pow(0.5, beta)
}

// viterbiForward runs the keep/drop dynamic program, returning value and
// backpointer tables.
func viterbiForward(
	n int, pPow, tokEff []float64, p Policy, vp viterbiParams,
) (dp0, dp1 []float64, back0, back1 []uint8) {
	mPen := vp.lam * vp.mtEff
	dp0 = make([]float64, n)
	dp1 = make([]float64, n)
	back0 = make([]uint8, n)
	back1 = make([]uint8, n)

	dp0[0] = -mPen
	dp1[0] = pPow[0] - vp.lam*tokEff[0]

	for i := 1; i < n; i++ {
		viterbiDropStep(i, dp0, dp1, back0, mPen)
		viterbiKeepStep(i, dp0, dp1, back1, pPow, tokEff, p, vp)
	}
	return dp0, dp1, back0, back1
}

// viterbiDropStep updates the drop state for line i.
func viterbiDropStep(i int, dp0, dp1 []float64, back0 []uint8, mPen float64) {
	from0 := dp0[i-1]
	from1 := dp1[i-1] - mPen
	if from0 >= from1 {
		dp0[i] = from0
		back0[i] = 0
	} else {
		dp0[i] = from1
		back0[i] = 1
	}
}

// viterbiKeepStep updates the keep state for line i.
func viterbiKeepStep(
	i int, dp0, dp1 []float64, back1 []uint8, pPow, tokEff []float64, p Policy, vp viterbiParams,
) {
	gain := pPow[i] - vp.lam*tokEff[i]
	from0K := dp0[i-1] + gain
	minP := min(pPow[i], pPow[i-1])
	from1K := dp1[i-1] + gain + vp.cohWeight*minP
	if from1K >= from0K {
		dp1[i] = from1K
		back1[i] = 1
	} else {
		dp1[i] = from0K
		back1[i] = 0
	}
}

// viterbiTraceback recovers the keep set and pins the top-K lines.
func viterbiTraceback(
	seed []bool, dp0, dp1 []float64, back0, back1 []uint8, order []int, topK int,
) {
	n := len(seed)
	st := uint8(0)
	if dp1[n-1] >= dp0[n-1] {
		st = 1
	}
	for i := n - 1; i >= 0; i-- {
		if st == 1 {
			seed[i] = true
			st = back1[i]
		} else {
			st = back0[i]
		}
	}
	for k := 0; k < topK && k < len(order); k++ {
		seed[order[k]] = true
	}
}

// orderByScore returns non-blank line indices sorted by descending score
// plus the total non-blank mass for nucleus selection.
func orderByScore(score []float64, blank []bool) (order []int, totalMass float64) {
	order = make([]int, 0, len(score))
	for i := range score {
		if !blank[i] {
			order = append(order, i)
			totalMass += score[i]
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case score[a] > score[b]:
			return -1
		case score[a] < score[b]:
			return 1
		}
		return 0
	})
	return order, totalMass
}

// keepHeadTail pins the first/last non-blank lines when KeepHead/KeepTail ask.
func keepHeadTail(keep, blank []bool, n, head, tail int) {
	if head > 0 {
		keptH := 0
		for i := 0; i < n && keptH < head; i++ {
			if !blank[i] {
				keep[i] = true
				keptH++
			}
		}
	}
	if tail > 0 {
		keptT := 0
		for i := n - 1; i >= 0 && keptT < tail; i-- {
			if !blank[i] {
				keep[i] = true
				keptT++
			}
		}
	}
}

// effectiveWindows resolves the header/context/pad-share knobs for a shape,
// widening headers on code and structured payloads.
func effectiveWindows(p Policy, shape string) (effHeaders, effCtx int, effPadShare float64) {
	effHeaders, effCtx, effPadShare = p.Headers, p.Context, p.PadMinShare
	if shape == ShapeCode {
		if p.CodeHeaders > effHeaders {
			effHeaders = p.CodeHeaders
		}
		if p.CodeContext > effCtx {
			effCtx = p.CodeContext
			effPadShare = p.CodePadMinShare
		}
	} else if shape == ShapeStructured && effHeaders > 0 && effHeaders < 4 {
		// Walk full parent-key chains in nested YAML/JSON/TOML (e.g. clusters -> production -> database)
		// so leaf values are never misattributed to a sibling environment block.
		effHeaders = 4
	}
	return effHeaders, effCtx, effPadShare
}

// padKeepContext pads kept seed lines with surrounding context, enclosing
// block headers, and owning sections.
func padKeepContext(
	keep, seed, blank []bool, n int, headers, section []int, score []float64, bestScore float64,
	effHeaders, effCtx int, effPadShare float64,
) {
	for i := range seed {
		if !seed[i] || blank[i] {
			continue
		}
		if effCtx > 0 && (effPadShare <= 0 || score[i] >= effPadShare*bestScore) {
			for j := max(0, i-effCtx); j <= min(n-1, i+effCtx); j++ {
				keep[j] = true
			}
		}
		for h, k := headers[i], 0; h >= 0 && k < effHeaders; h, k = headers[h], k+1 {
			keep[h] = true
		}
		if effHeaders > 0 && section[i] >= 0 {
			keep[section[i]] = true
		}
	}
}

// pinCriticalLines pins explicit error/traceback/panic/failure lines so
// critical failure lines are never dropped (capped at 64 lines).
func pinCriticalLines(lines []string, keep, blank []bool, n int) {
	pinned := 0
	for i := range n {
		if !blank[i] && isCriticalErrLine(lines[i]) {
			keep[i] = true
			pinned++
			if pinned >= 64 {
				break
			}
		}
	}
}

func selectLines(lines []string, score []float64, blank []bool, indent, section []int, shape string, p Policy) []bool {
	n := len(score)
	order, totalMass := orderByScore(score, blank)

	var seed []bool
	if p.Lambda > 0 {
		seed = selectViterbi(lines, score, blank, order, shape, p)
	} else {
		seed = selectThreshold(score, order, shape, p, totalMass)
	}

	keep := slices.Clone(seed)
	keepHeadTail(keep, blank, n, p.KeepHead, p.KeepTail)

	headers := blockHeaders(indent, blank)
	bestScore := 0.0
	if len(order) > 0 {
		bestScore = score[order[0]]
	}
	effHeaders, effCtx, effPadShare := effectiveWindows(p, shape)
	padKeepContext(keep, seed, blank, n, headers, section, score, bestScore, effHeaders, effCtx, effPadShare)

	// Preserve schema headers on delimited tables (CSV/TSV/pipe) whenever any row is kept.
	if shape == ShapeStructured && isLeadingTabularHeader(lines) {
		keep[0] = true
	}

	// Preserve enclosing `diff --git` and `@@` hunk headers whenever any line inside
	// a diff hunk is kept, so diffs never lose file ownership or hunk coordinates.
	if shape == ShapeDiff {
		keepDiffHunkHeaders(lines, keep, n)
	}

	// Unconditionally pin explicit error/traceback/panic/failure lines in logs,
	// diffs, and log-like structured streams so critical failure lines are never
	// dropped even at aggressive/max points (capped at 64 lines to stay bounded).
	if shape == ShapeLog || shape == ShapeDiff || shape == ShapeStructured {
		pinCriticalLines(lines, keep, blank, n)
	}

	// Fill short gaps and gaps of blank lines between kept lines.
	// On active code payloads, allow filling 1-2 line holes (<=120 bytes) so
	// contiguous verbatim Edit / apply_patch anchors survive intact.
	effGap := p.Gap
	effGapBytes := p.MaxGapBytes
	if shape == ShapeCode && effGap > 0 {
		if effGap < 2 {
			effGap = 2
		}
		if effGapBytes > 0 && effGapBytes < 120 {
			effGapBytes = 120
		}
	}
	last := -1
	for i := range keep {
		if !keep[i] {
			continue
		}
		if gap := blank[last+1 : i]; last >= 0 && len(gap) > 0 {
			if shouldFillGap(gap, effGap, effGapBytes, lines, last, i) {
				for j := last + 1; j < i; j++ {
					keep[j] = true
				}
			}
		}
		last = i
	}
	return keep
}

// selectThreshold keeps the TopK/mass/floor/abscut lines without Viterbi DP.
func selectThreshold(score []float64, order []int, shape string, p Policy, totalMass float64) []bool {
	seed := make([]bool, len(score))
	if len(order) == 0 {
		return seed
	}
	best := score[order[0]]
	cumMass := 0.0
	targetMass := p.Mass * totalMass
	effAbs := p.AbsFloor
	if mult, ok := p.ShapeScale[shape]; ok && mult > 0 && effAbs > 0 {
		effAbs *= mult
	}
	for k, i := range order {
		if k < p.TopK {
			seed[i] = true
		} else if p.Mass > 0 {
			inMass := cumMass < targetMass
			aboveFloor := p.Floor <= 0 || score[i] >= p.Floor*best
			aboveAbs := effAbs <= 0 || score[i] >= effAbs
			seed[i] = inMass && aboveFloor && aboveAbs
		} else {
			aboveRel := score[i] >= p.Floor*best
			aboveAbs := effAbs <= 0 || score[i] >= effAbs
			seed[i] = aboveRel && aboveAbs
		}
		cumMass += score[i]
	}
	return seed
}

// keepDiffHunkHeaders pins the `diff --git` and `@@` headers of hunks that
// kept at least one line, so diffs never lose file ownership or coordinates.
func keepDiffHunkHeaders(lines []string, keep []bool, n int) {
	for _, hk := range segmentDiffHunks(lines) {
		anyKept := false
		for j := hk.start; j <= hk.end && j < n; j++ {
			if keep[j] {
				anyKept = true
				break
			}
		}
		if anyKept {
			if hk.start >= 0 && hk.start < n {
				keep[hk.start] = true
			}
			if hk.fileHdr >= 0 && hk.fileHdr < n {
				keep[hk.fileHdr] = true
			}
		}
	}
}

// shouldFillGap reports whether the removed run between two kept lines is
// small enough (in lines and bytes) to fill back in.
func shouldFillGap(gap []bool, effGap, effGapBytes int, lines []string, last, i int) bool {
	if allBlank(gap) {
		return true
	}
	if len(gap) > effGap {
		return false
	}
	if effGapBytes <= 0 {
		return true
	}
	gb := 0
	for j := last + 1; j < i; j++ {
		gb += len(strings.TrimSuffix(lines[j], "\r")) + 1
	}
	return gb <= effGapBytes
}

//nolint:gochecknoglobals // read-only prefix table, intentionally package-level.
var sectionPrefixes = []string{"# ", "## ", "### ", "#### ", "[start of ", "==> ", "diff --git ", "File: "}

func allBlank(b []bool) bool {
	for _, x := range b {
		if !x {
			return false
		}
	}
	return true
}

func renderWithOptions(lines []string, keep []bool, final bool, shape string, annotate bool) (string, int) {
	var b strings.Builder
	kept := 0
	for i := 0; i < len(lines); {
		if i > 0 {
			b.WriteByte('\n')
		}
		if keep[i] {
			b.WriteString(lines[i])
			kept++
			i++
			continue
		}
		j := i
		for j < len(lines) && !keep[j] {
			j++
		}
		b.WriteString(formatOmittedMarker(lines, i, j, shape, annotate))
		// Preserve CRLF on the marker when the omitted run itself ended in CR.
		runCRLF := strings.HasSuffix(lines[j-1], "\r")
		if runCRLF && (j < len(lines) || final) {
			b.WriteByte('\r')
		}
		i = j
	}
	return b.String(), kept
}

func marker(n int) string {
	if n == 1 {
		return "… 1 line …"
	}
	return fmt.Sprintf("… %d lines …", n)
}
