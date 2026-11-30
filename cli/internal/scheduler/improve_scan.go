package scheduler

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

// ImproveFinding is one candidate improvement detected by static/graph/AI analysis.
type ImproveFinding struct {
	Category  string
	Title     string
	Rationale string
	File      string
	Snippet   string
	LineStart int
	LineEnd   int
	Score     int
}

const (
	improveMaxWalkFiles  = 2000
	improveMaxScanFiles  = 250
	improveMaxFileBytes  = 512 * 1024
	improveMaxTotalItems = 24
	improveMaxPerCat     = 6
	improveSnippetChars  = 600
)

var (
	secretAssignRe = regexp.MustCompile(`(?i)\b(?:password|passwd|secret|api_?key|access_?token|private_?key)\b` +
		`\s*[:=]\s*["']([^"'\s]{3,})["']`)
	insecureTLSRe    = regexp.MustCompile(`InsecureSkipVerify\s*:\s*true`)
	rawHTMLRe        = regexp.MustCompile(`dangerouslySetInnerHTML|\.innerHTML\s*=`)
	dynamicEvalRe    = regexp.MustCompile(`\b(?:eval|new\s+Function)\s*\(`)
	shellExecRe      = regexp.MustCompile(`exec\.Command(?:Context)?\([^)]*(?:"sh"|"bash"|"cmd"|"powershell")`)
	debtMarkerRe     = regexp.MustCompile(`(?i)(?://|#|/\*|\*)\s*\b(TODO|FIXME|XXX|HACK)\b[:\s-]*(.*)$`)
	goSleepRe        = regexp.MustCompile(`\btime\.Sleep\s*\(`)
	goRegexpCompRe   = regexp.MustCompile(`\bregexp\.(?:Must)?Compile\s*\(`)
	goHTTPDefaultRe  = regexp.MustCompile(`\bhttp\.(?:Get|Post|PostForm|Head)\s*\(`)
	jsSyncIORe       = regexp.MustCompile(`\b(?:readFileSync|writeFileSync|execSync|execFileSync)\s*\(`)
	secretDummyWords = []string{ //nolint:gochecknoglobals // read-only table.
		"changeme", "example", "placeholder", "your_", "dummy", "xxx", "<", "${",
	}
)

type candidateFile struct {
	rel  string
	dir  string
	ext  string
	size int64
}

type sourceWalkResult struct {
	goTestDirs map[string]bool
	testStems  map[string]bool
	testDirs   map[string]bool
	candidates []candidateFile
}

// ExtractCodeSnippet extracts a bounded 1-based line window around matchLine.
func ExtractCodeSnippet(lines []string, matchLine, radius int) (int, int, string) {
	if len(lines) == 0 {
		return 0, 0, ""
	}
	if matchLine < 1 {
		matchLine = 1
	}
	if matchLine > len(lines) {
		matchLine = len(lines)
	}
	if radius < 0 {
		radius = 0
	}
	start := max(1, matchLine-radius)
	end := min(len(lines), matchLine+radius)
	return extractLineRange(lines, start, end)
}

// ExtractCodeRange extracts a bounded 1-based line range [start, end] (capped at 10 lines).
func ExtractCodeRange(lines []string, start, end int) (int, int, string) {
	if len(lines) == 0 {
		return 0, 0, ""
	}
	if start < 1 {
		start = 1
	}
	if end < start {
		end = start
	}
	if end-start > 9 {
		end = start + 9
	}
	return extractLineRange(lines, start, end)
}

func extractLineRange(lines []string, start, end int) (int, int, string) {
	if len(lines) == 0 {
		return 0, 0, ""
	}
	start = max(1, min(start, len(lines)))
	end = max(start, min(end, len(lines)))
	var b strings.Builder
	actualEnd := start - 1
	for ln := start; ln <= end; ln++ {
		line := strings.TrimRight(strings.TrimSuffix(lines[ln-1], "\r"), " \t")
		if b.Len() > 0 && b.Len()+1+len(line) > improveSnippetChars {
			break
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		if len(line) > improveSnippetChars {
			line = line[:improveSnippetChars-3] + "..."
		}
		b.WriteString(line)
		actualEnd = ln
	}
	if actualEnd < start {
		actualEnd = start
	}
	return start, actualEnd, b.String()
}

func collectRepoImproveFindings(ctx context.Context, repoPath string) []ImproveFinding {
	fi, err := os.Stat(repoPath)
	if err != nil || !fi.IsDir() {
		return nil
	}
	changed := gitChangedFiles(ctx, repoPath)
	walk := walkCandidateSourceFiles(repoPath, changed)

	var findings []ImproveFinding
	seen := map[string]bool{}
	add := func(f ImproveFinding) {
		f.File = filepath.ToSlash(strings.TrimSpace(f.File))
		if f.LineEnd < f.LineStart {
			f.LineEnd = f.LineStart
		}
		key := normalizeImproveKey(f.Category, f.File, f.Title)
		if seen[key] {
			return
		}
		seen[key] = true
		if changed[f.File] {
			f.Score += 20
		}
		findings = append(findings, f)
	}

	limit := min(len(walk.candidates), improveMaxScanFiles)
	for _, c := range walk.candidates[:limit] {
		scanSourceFileForImprovements(repoPath, c, walk, add)
	}
	for _, gf := range collectGraphGodNodeFindings(ctx, repoPath) {
		add(gf)
	}
	return selectBalancedFindings(findings, improveMaxTotalItems, improveMaxPerCat)
}

func selectBalancedFindings(findings []ImproveFinding, maxTotal, maxPerCat int) []ImproveFinding {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Score != findings[j].Score {
			return findings[i].Score > findings[j].Score
		}
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		if findings[i].LineStart != findings[j].LineStart {
			return findings[i].LineStart < findings[j].LineStart
		}
		return findings[i].Title < findings[j].Title
	})
	perCat := map[string]int{}
	var out []ImproveFinding
	for _, f := range findings {
		if len(out) >= maxTotal {
			break
		}
		if perCat[f.Category] >= maxPerCat {
			continue
		}
		perCat[f.Category]++
		out = append(out, f)
	}
	return out
}

func walkCandidateSourceFiles(repoPath string, changed map[string]bool) sourceWalkResult {
	res := sourceWalkResult{
		goTestDirs: map[string]bool{},
		testStems:  map[string]bool{},
		testDirs:   map[string]bool{},
	}
	// The callback swallows per-entry errors by design, so WalkDir only fails
	// on whole-tree errors; partial results are still usable.
	if werr := filepath.WalkDir(repoPath, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // best-effort scan: skip unreadable entries.
		}
		name := d.Name()
		if d.IsDir() {
			if name == "__tests__" {
				relDir, rErr := filepath.Rel(repoPath, filepath.Dir(p))
				if rErr == nil {
					res.testDirs[filepath.ToSlash(relDir)] = true
				}
				return filepath.SkipDir
			}
			if shouldSkipImproveDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		relRaw, rErr := filepath.Rel(repoPath, p)
		if rErr != nil {
			return nil //nolint:nilerr // best-effort scan: skip unresolvable paths.
		}
		rel := filepath.ToSlash(relRaw)
		dir := filepath.ToSlash(filepath.Dir(relRaw))
		if recordTestMarker(rel, dir, &res) {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if !isSupportedImproveExt(ext) || isGeneratedFileName(name) || len(res.candidates) >= improveMaxWalkFiles {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return nil //nolint:nilerr // best-effort scan: skip unreadable entries.
		}
		res.candidates = append(res.candidates, candidateFile{
			rel:  rel,
			dir:  dir,
			ext:  ext,
			size: info.Size(),
		})
		return nil
	}); werr != nil {
		return res
	}
	sort.SliceStable(res.candidates, func(i, j int) bool {
		ci, cj := changed[res.candidates[i].rel], changed[res.candidates[j].rel]
		if ci != cj {
			return ci
		}
		if res.candidates[i].size != res.candidates[j].size {
			return res.candidates[i].size > res.candidates[j].size
		}
		return res.candidates[i].rel < res.candidates[j].rel
	})
	return res
}

func shouldSkipImproveDir(name string) bool {
	switch name {
	case ".git", "node_modules", "vendor", "dist", "build", ".fabrik",
		"target", "__pycache__", ".next", ".turbo", "coverage", "bindings", "wailsjs", "testdata":
		return true
	}
	return false
}

func isSupportedImproveExt(ext string) bool {
	switch ext {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs":
		return true
	}
	return false
}

func isGeneratedFileName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".pb.go") ||
		strings.HasSuffix(lower, ".d.ts") ||
		strings.HasSuffix(lower, ".min.js")
}

func recordTestMarker(rel, dir string, res *sourceWalkResult) bool {
	lower := strings.ToLower(filepath.Base(rel))
	if strings.HasSuffix(lower, "_test.go") {
		res.goTestDirs[dir] = true
		return true
	}
	jsTestPats := []string{
		".test.ts", ".test.tsx", ".spec.ts", ".spec.tsx",
		".test.js", ".spec.js", ".test.jsx", ".spec.jsx",
	}
	for _, pat := range jsTestPats {
		if strings.HasSuffix(lower, pat) {
			stem := strings.TrimSuffix(lower, pat)
			res.testStems[dir+"/"+stem] = true
			return true
		}
	}
	if strings.HasPrefix(lower, "test_") && strings.HasSuffix(lower, ".py") {
		stem := strings.TrimSuffix(strings.TrimPrefix(lower, "test_"), ".py")
		res.testStems[dir+"/"+stem] = true
		return true
	}
	if strings.HasSuffix(lower, "_test.py") {
		stem := strings.TrimSuffix(lower, "_test.py")
		res.testStems[dir+"/"+stem] = true
		return true
	}
	if strings.HasSuffix(lower, "_test.rs") {
		stem := strings.TrimSuffix(lower, "_test.rs")
		res.testStems[dir+"/"+stem] = true
		return true
	}
	return false
}

func scanSourceFileForImprovements(repoPath string, c candidateFile, walk sourceWalkResult, add func(ImproveFinding)) {
	if c.size > improveMaxFileBytes {
		return
	}
	// #nosec G304 -- path is repoRoot-joined with a WalkDir-relative candidate; no user input.
	raw, err := os.ReadFile(filepath.Join(repoPath, filepath.FromSlash(c.rel)))
	if err != nil || len(raw) > improveMaxFileBytes || bytes.IndexByte(raw, 0) >= 0 {
		return
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	scanSecurityLines(c, lines, add)
	scanDebtAndSize(c, lines, add)
	scanPerfLines(c, lines, add)
	scanTestGaps(c, lines, walk, add)
}

func scanSecurityLines(c candidateFile, lines []string, add func(ImproveFinding)) {
	for i, line := range lines {
		ln := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isCommentLine(trimmed) {
			continue
		}
		if m := secretAssignRe.FindStringSubmatch(line); m != nil && !isPlaceholderSecret(line, m[1]) {
			s, e, snip := ExtractCodeSnippet(lines, ln, 2)
			add(ImproveFinding{
				Category:  canvasstore.ImproveCategorySecurity,
				Title:     "Review credential literal in " + c.rel,
				Rationale: "Literal credential assignment found; move secrets to environment or secure configuration.",
				File:      c.rel,
				LineStart: s,
				LineEnd:   e,
				Snippet:   snip,
				Score:     15,
			})
			continue
		}
		if insecureTLSRe.MatchString(line) {
			emitLineFinding(canvasstore.ImproveCategorySecurity, "Disable InsecureSkipVerify in "+c.rel,
				"TLS certificate verification is bypassed (InsecureSkipVerify: true).", c.rel, lines, ln, 16, add)
		} else if rawHTMLRe.MatchString(line) {
			emitLineFinding(canvasstore.ImproveCategorySecurity, "Review raw HTML injection in "+c.rel,
				"Direct HTML injection sink requires sanitization to prevent XSS.", c.rel, lines, ln, 15, add)
		} else if dynamicEvalRe.MatchString(line) {
			emitLineFinding(canvasstore.ImproveCategorySecurity, "Avoid dynamic code evaluation in "+c.rel,
				"Dynamic eval/Function execution increases injection risk.", c.rel, lines, ln, 15, add)
		} else if c.ext == ".go" && shellExecRe.MatchString(line) {
			emitLineFinding(canvasstore.ImproveCategorySecurity, "Review shell command execution in "+c.rel,
				"Spawning a shell interpreter (-c / /C) can expose command injection if arguments vary.", c.rel, lines, ln, 14, add)
		}
	}
}

func scanDebtAndSize(c candidateFile, lines []string, add func(ImproveFinding)) {
	for i, line := range lines {
		ln := i + 1
		if m := debtMarkerRe.FindStringSubmatch(line); m != nil {
			marker := strings.ToUpper(m[1])
			note := strings.TrimSpace(m[2])
			rationale := "Marker comment indicates deferred work."
			if note != "" {
				rationale = fmt.Sprintf("%s: %s", marker, note)
			}
			emitLineFinding(canvasstore.ImproveCategoryTechDebt, fmt.Sprintf("Resolve %s in %s", marker, c.rel),
				rationale, c.rel, lines, ln, 8, add)
			break
		}
	}
	if len(lines) > 500 {
		s, e, snip := extractLineRange(lines, 1, min(5, len(lines)))
		add(ImproveFinding{
			Category:  canvasstore.ImproveCategoryTechDebt,
			Title:     "Split oversized file " + c.rel,
			Rationale: fmt.Sprintf("File has %d lines (>500); decompose into smaller single-purpose modules.", len(lines)),
			File:      c.rel,
			LineStart: s,
			LineEnd:   e,
			Snippet:   snip,
			Score:     7,
		})
	}
}

func scanPerfLines(c candidateFile, lines []string, add func(ImproveFinding)) {
	inGoFunc := false
	for i, line := range lines {
		ln := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isCommentLine(trimmed) {
			continue
		}
		if c.ext == ".go" {
			inGoFunc = scanGoPerfLine(c, lines, line, ln, inGoFunc, add)
			continue
		}
		scanJSSyncPerfLine(c, lines, line, ln, add)
	}
}

// scanGoPerfLine scans one Go line for perf smells; returns updated inGoFunc.
func scanGoPerfLine(c candidateFile, lines []string, line string, ln int,
	inGoFunc bool, add func(ImproveFinding)) bool {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "func ") {
		inGoFunc = true
	} else if !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, " ") && trimmed == "}" {
		inGoFunc = false
	}
	if goSleepRe.MatchString(line) {
		emitLineFinding(canvasstore.ImproveCategoryPerformance, "Review blocking time.Sleep in "+c.rel,
			"Blocking sleep in production code can stall workers or introduce flaky timing.", c.rel, lines, ln, 10, add)
	} else if inGoFunc && goRegexpCompRe.MatchString(line) {
		emitLineFinding(canvasstore.ImproveCategoryPerformance, "Hoist regexp compilation in "+c.rel,
			"Compiling regexp inside a function body allocates on every call; move to package level.", c.rel, lines, ln, 10, add)
	} else if goHTTPDefaultRe.MatchString(line) {
		emitLineFinding(canvasstore.ImproveCategoryPerformance, "Use timeout-scoped HTTP client in "+c.rel,
			"Default http.Get/Post uses http.DefaultClient with no request timeout.", c.rel, lines, ln, 9, add)
	}
	return inGoFunc
}

// scanJSSyncPerfLine flags synchronous I/O in JS/TS sources.
func scanJSSyncPerfLine(c candidateFile, lines []string, line string, ln int, add func(ImproveFinding)) {
	if (c.ext == ".ts" || c.ext == ".tsx" || c.ext == ".js" || c.ext == ".jsx") && jsSyncIORe.MatchString(line) {
		emitLineFinding(canvasstore.ImproveCategoryPerformance, "Avoid synchronous I/O in "+c.rel,
			"Synchronous filesystem or process call blocks the event loop.", c.rel, lines, ln, 10, add)
	}
}

func scanTestGaps(c candidateFile, lines []string, walk sourceWalkResult, add func(ImproveFinding)) {
	base := strings.ToLower(filepath.Base(c.rel))
	stem := strings.TrimSuffix(base, c.ext)
	if c.ext == ".go" {
		if walk.goTestDirs[c.dir] {
			return
		}
		hasFunc := false
		funcLine := 1
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "func ") {
				hasFunc = true
				funcLine = i + 1
				break
			}
		}
		if !hasFunc && isBoilerplateFileStem(stem) {
			return
		}
		s, e, snip := extractLineRange(lines, funcLine, min(len(lines), funcLine+4))
		add(ImproveFinding{
			Category:  canvasstore.ImproveCategoryTests,
			Title:     "Add tests for " + c.rel,
			Rationale: "Package directory has no *_test.go coverage.",
			File:      c.rel,
			LineStart: s,
			LineEnd:   e,
			Snippet:   snip,
			Score:     6,
		})
		return
	}
	if len(lines) <= 80 || isBoilerplateFileStem(stem) || walk.testStems[c.dir+"/"+stem] || walk.testDirs[c.dir] {
		return
	}
	anchor := firstSymbolLine(lines)
	s, e, snip := extractLineRange(lines, anchor, min(len(lines), anchor+4))
	add(ImproveFinding{
		Category:  canvasstore.ImproveCategoryTests,
		Title:     "Add tests for " + c.rel,
		Rationale: fmt.Sprintf("Module has %d lines with no matching unit test file.", len(lines)),
		File:      c.rel,
		LineStart: s,
		LineEnd:   e,
		Snippet:   snip,
		Score:     5,
	})
}

func collectGraphGodNodeFindings(ctx context.Context, repoPath string) []ImproveFinding {
	if _, err := os.Stat(filepath.Join(repoPath, ".fabrik", "graph.db")); err != nil {
		return nil
	}
	db, err := graph.Open(ctx, repoPath)
	if err != nil {
		return nil
	}
	defer closeQuiet(db)
	res, err := db.Gods(ctx, 10, graph.ReadOpts{})
	if err != nil || len(res.Extra.Gods) == 0 {
		return nil
	}
	byID := make(map[string]graph.CompactNode, len(res.Nodes))
	for _, n := range res.Nodes {
		byID[n.ID] = n
	}
	var out []ImproveFinding
	for _, g := range res.Extra.Gods {
		if g.In+g.Out < 12 && g.Reason != "pagerank>p99" {
			continue
		}
		node, ok := byID[g.ID]
		if !ok || strings.TrimSpace(node.Path) == "" {
			continue
		}
		rel := filepath.ToSlash(node.Path)
		s, e, snip := snippetFromDisk(repoPath, rel, node.Line, 2)
		out = append(out, ImproveFinding{
			Category:  canvasstore.ImproveCategoryTechDebt,
			Title:     fmt.Sprintf("Decouple high-fan hub in %s", rel),
			Rationale: fmt.Sprintf("Code Graph flagged %s (%s: in=%d, out=%d, pr=%.3f).", node.ID, g.Reason, g.In, g.Out, g.PR),
			File:      rel,
			LineStart: s,
			LineEnd:   e,
			Snippet:   snip,
			Score:     12,
		})
		if len(out) >= 4 {
			break
		}
	}
	return out
}

func snippetFromDisk(repoPath, rel string, line, radius int) (int, int, string) {
	// #nosec G304 -- path is repoRoot-joined with a WalkDir/graph-relative path; no user input.
	raw, err := os.ReadFile(filepath.Join(repoPath, filepath.FromSlash(rel)))
	if err != nil || len(raw) > improveMaxFileBytes || bytes.IndexByte(raw, 0) >= 0 {
		return max(1, line), max(1, line), ""
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	return ExtractCodeSnippet(lines, line, radius)
}

func emitLineFinding(category, title, rationale, rel string, lines []string,
	lineNum, score int, add func(ImproveFinding)) {
	s, e, snip := ExtractCodeSnippet(lines, lineNum, 2)
	add(ImproveFinding{
		Category:  category,
		Title:     title,
		Rationale: rationale,
		File:      rel,
		LineStart: s,
		LineEnd:   e,
		Snippet:   snip,
		Score:     score,
	})
}

func isCommentLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "//") ||
		strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(trimmed, "/*") ||
		strings.HasPrefix(trimmed, "*")
}

func isPlaceholderSecret(line, literal string) bool {
	lowerLine := strings.ToLower(line)
	lowerLit := strings.ToLower(literal)
	if strings.Contains(lowerLine, "os.getenv") || strings.Contains(lowerLine, "process.env") {
		return true
	}
	for _, w := range secretDummyWords {
		if strings.Contains(lowerLit, w) {
			return true
		}
	}
	return false
}

func isBoilerplateFileStem(stem string) bool {
	switch stem {
	case "doc", "types", "models", "constants", "index", "mod", "lib", "__init__":
		return true
	}
	return false
}

func firstSymbolLine(lines []string) int {
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "export ") || strings.HasPrefix(t, "function ") ||
			strings.HasPrefix(t, "def ") || strings.HasPrefix(t, "pub fn ") || strings.HasPrefix(t, "fn ") {
			return i + 1
		}
	}
	return 1
}

func gitChangedFiles(ctx context.Context, repo string) map[string]bool {
	out := map[string]bool{}
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return out
	}
	if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if statusOut, err := runGitLines(ctx, repo, "status", "--porcelain"); err == nil {
		for _, line := range statusOut {
			if len(line) < 4 {
				continue
			}
			pathPart := strings.TrimSpace(line[3:])
			if _, after, ok := strings.Cut(pathPart, " -> "); ok {
				pathPart = strings.TrimSpace(after)
			}
			pathPart = strings.Trim(pathPart, `"`)
			if pathPart != "" {
				out[filepath.ToSlash(pathPart)] = true
			}
		}
	}
	if diffOut, err := runGitLines(ctx, repo, "diff", "--name-only", "HEAD~5..HEAD"); err == nil {
		for _, line := range diffOut {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				out[filepath.ToSlash(trimmed)] = true
			}
		}
	}
	return out
}

func runGitLines(ctx context.Context, repo string, args ...string) ([]string, error) {
	// #nosec G204 -- fixed "git" binary; args are internally built status/diff flags, not user input.
	cmd := exec.CommandContext(ctx, "git", args...)
	iexec.HideWindow(cmd)
	cmd.Dir = repo
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n"), nil
}
