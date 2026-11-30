package wiki

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The page quality gate: an AI-written page needs this many words of prose and this many valid source citations.
const (
	minAcceptableWords = 400
	minValidCitations  = 3
	maxListedBroken    = 3
)

// PageCheck reports the quality gate result for one AI-written page body.
type PageCheck struct {
	Issues      []string
	Readability []string
	Words       int
	Citations   int
	Broken      int
	HasMermaid  bool
}

// Acceptable reports whether the page clears the quality gate.
func (c PageCheck) Acceptable() bool {
	return c.Words >= minAcceptableWords && c.Citations-c.Broken >= minValidCitations
}

// refPattern matches inline code spans and markdown links; each match is handled once, so
// replacement output is never re-scanned.
var refPattern = regexp.MustCompile("`[^`\n]+`|\\[[^\\]\n]*\\]\\([^)\\s]+\\)")

// codeRefPattern matches the `path:12` or `path:12-48` inline citation form.
var codeRefPattern = regexp.MustCompile(`^(.+):(\d+)(?:-(\d+))?$`)

// lineFragmentPattern matches the `#L12`, `#L12-L48` and `#L12-48` link fragment forms.
var lineFragmentPattern = regexp.MustCompile(`^L(\d+)(?:-L?(\d+))?$`)

// feedback joins the hard gate issues and the readability issues into the retry feedback text.
func (c PageCheck) feedback() string {
	return strings.Join(append(append([]string{}, c.Issues...), c.Readability...), "; ")
}

// synthesizeGatedPage asks the synthesizer for a page body and runs the quality gate on it. A body with hard
// issues (words, citations) or readability issues is retried once with the issues as RetryFeedback. It returns
// the repaired body, or a non-empty reason when the page must fall back to the deterministic body.
// Readability issues alone never cause a fallback: the attempt with fewer of them is kept.
// Synthesizer errors are not retried.
func synthesizeGatedPage(
	ctx context.Context, synth Synthesizer, req PageSynthesisRequest, root string, onRetry func(feedback string),
) (string, string) {
	body, err := synth.SynthesizePage(ctx, req)
	if err != nil {
		return "", err.Error()
	}
	body = ExtractPageMarkdown(body, req.Page.Title)
	if strings.TrimSpace(body) == "" {
		return "", "empty response"
	}
	first, firstChk := CheckPage(body, root)
	firstOK := firstChk.Acceptable()
	if firstOK && len(firstChk.Readability) == 0 {
		return first, ""
	}
	feedback := firstChk.feedback()
	onRetry(feedback)
	req.RetryFeedback = feedback
	retry, err := synth.SynthesizePage(ctx, req)
	if err != nil {
		if firstOK {
			return first, ""
		}
		return "", fmt.Sprintf("retry failed: %v (first attempt: %s)", err, feedback)
	}
	retry = ExtractPageMarkdown(retry, req.Page.Title)
	if strings.TrimSpace(retry) == "" {
		if firstOK {
			return first, ""
		}
		return "", "retry returned empty response (first attempt: " + feedback + ")"
	}
	fixed, chk := CheckPage(retry, root)
	return pickAttempt(first, firstChk, fixed, chk)
}

// pickAttempt chooses between the first and the retried body. A body that clears the hard gate beats one that
// does not; between two that do, the one with fewer readability issues wins (the first on a tie).
func pickAttempt(first string, firstChk PageCheck, retry string, retryChk PageCheck) (string, string) {
	switch {
	case retryChk.Acceptable() && firstChk.Acceptable():
		if len(retryChk.Readability) < len(firstChk.Readability) {
			return retry, ""
		}
		return first, ""
	case retryChk.Acceptable():
		return retry, ""
	case firstChk.Acceptable():
		return first, ""
	}
	return "", "rejected after retry: " + strings.Join(retryChk.Issues, "; ")
}

// CheckPage counts words, finds links/`path:N(-M)` refs, verifies each path exists under root and lines ≤ file length,
// and returns md with broken citation links unwrapped to plain `code` text. Fenced code blocks are left untouched.
func CheckPage(md, root string) (fixed string, chk PageCheck) {
	c := &pageChecker{root: root, lineCounts: map[string]lineCount{}}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	// An unclosed fence is code until the end of the input.
	inFence, mermaid, _ := scanFences(lines)
	c.hasMermaid = mermaid
	for i, line := range lines {
		if inFence[i] {
			out = append(out, line)
			continue
		}
		rewritten := refPattern.ReplaceAllStringFunc(line, c.rewriteRef)
		c.words += len(strings.Fields(rewritten))
		out = append(out, rewritten)
	}
	fixed = strings.Join(out, "\n")

	chk = PageCheck{
		Words:       c.words,
		Citations:   c.citations,
		Broken:      len(c.broken),
		HasMermaid:  c.hasMermaid,
		Issues:      c.issues(),
		Readability: ReadabilityIssues(fixed),
	}
	return fixed, chk
}

type lineCount struct {
	lines int
	ok    bool
}

type pageChecker struct {
	lineCounts map[string]lineCount
	root       string
	broken     []string
	words      int
	citations  int
	hasMermaid bool
}

// rewriteRef handles one inline code span or markdown link and returns its replacement.
func (c *pageChecker) rewriteRef(m string) string {
	if strings.HasPrefix(m, "`") {
		return c.inlineRef(m)
	}
	return c.linkRef(m)
}

// inlineRef checks a `path:N(-M)` code span. Broken spans stay as text but count as broken.
func (c *pageChecker) inlineRef(m string) string {
	groups := codeRefPattern.FindStringSubmatch(m[1 : len(m)-1])
	if groups == nil || !isPathLike(groups[1]) {
		return m
	}
	lo, hi := parseLineRange(groups[2], groups[3])
	c.citations++
	if !c.validCitation(groups[1], lo, hi) {
		c.broken = append(c.broken, citationText(groups[1], lo, hi))
	}
	return m
}

// linkRef checks a `[text](path#Lx-Ly)` link. Broken links are unwrapped to `path:x-y` code text.
func (c *pageChecker) linkRef(m string) string {
	sep := strings.Index(m, "](")
	target := m[sep+2 : len(m)-1]
	if strings.Contains(target, "://") || strings.HasPrefix(target, "#") {
		return m
	}
	p, frag, _ := strings.Cut(target, "#")
	if p == "" || strings.HasSuffix(strings.ToLower(p), ".md") || !isPathLike(p) {
		return m
	}
	lo, hi := 0, 0
	if g := lineFragmentPattern.FindStringSubmatch(frag); g != nil {
		lo, hi = parseLineRange(g[1], g[2])
	}
	c.citations++
	if c.validCitation(p, lo, hi) {
		return m
	}
	c.broken = append(c.broken, citationText(p, lo, hi))
	return "`" + citationText(p, lo, hi) + "`"
}

// validCitation reports whether p is a file under root and every cited line (lo..hi) exists.
// lo == 0 means the citation names a file without lines.
func (c *pageChecker) validCitation(p string, lo, hi int) bool {
	n, ok := c.fileLines(p)
	if !ok {
		return false
	}
	if lo == 0 {
		return true
	}
	return lo >= 1 && hi >= lo && hi <= n
}

// fileLines returns the line count of a repo-relative file, cached per CheckPage call.
func (c *pageChecker) fileLines(p string) (int, bool) {
	if cached, ok := c.lineCounts[p]; ok {
		return cached.lines, cached.ok
	}
	res := lineCount{}
	if !hasEscape(p) {
		if data, err := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(p))); err == nil {
			n := bytes.Count(data, []byte("\n"))
			if len(data) > 0 && data[len(data)-1] != '\n' {
				n++
			}
			res = lineCount{lines: n, ok: true}
		}
	}
	c.lineCounts[p] = res
	return res.lines, res.ok
}

func (c *pageChecker) issues() []string {
	var issues []string
	if c.words < minAcceptableWords {
		issues = append(issues, fmt.Sprintf("only %d words (need ≥%d)", c.words, minAcceptableWords))
	}
	if c.citations-len(c.broken) < minValidCitations {
		issues = append(issues, fmt.Sprintf("only %d valid source citations (need ≥%d)",
			c.citations-len(c.broken), minValidCitations))
	}
	if n := len(c.broken); n > 0 {
		noun := "citations"
		if n == 1 {
			noun = "citation"
		}
		listed := c.broken
		more := ""
		if len(listed) > maxListedBroken {
			listed = listed[:maxListedBroken]
			more = ", …"
		}
		issues = append(issues, fmt.Sprintf("%d broken %s: %s%s", n, noun, strings.Join(listed, ", "), more))
	}
	return issues
}

// sourceExts are the extensions that make a slash-free name read as a file
// citation (`main.go`, `go.mod`). Read-only after init.
//
//nolint:gochecknoglobals // read-only extension table, intentionally package-level.
var sourceExts = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".py": true,
	".rs": true, ".java": true, ".kt": true, ".rb": true, ".php": true, ".c": true, ".h": true, ".cc": true,
	".cpp": true, ".hpp": true, ".cs": true, ".swift": true, ".sh": true, ".ps1": true, ".sql": true,
	".md": true, ".mdx": true, ".json": true, ".yaml": true, ".yml": true, ".toml": true, ".mod": true,
	".sum": true, ".css": true, ".scss": true, ".html": true, ".vue": true, ".svelte": true, ".proto": true,
	".xml": true, ".txt": true, ".lock": true, ".mk": true, ".gradle": true, ".tf": true, ".bat": true,
}

// isPathLike reports whether s looks like a file path citation: no spaces, and either a "/" separator or a
// known source extension. The host part of `host:port` (`127.0.0.1`, `localhost`) is not a path.
func isPathLike(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t") {
		return false
	}
	if strings.Contains(s, "/") {
		return true
	}
	return sourceExts[strings.ToLower(path.Ext(s))]
}

// hasEscape reports whether p is absolute or climbs out of root with "..".
func hasEscape(p string) bool {
	if strings.HasPrefix(p, "/") || filepath.IsAbs(filepath.FromSlash(p)) || strings.Contains(p, ":") {
		return true
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// parseLineRange converts the captured line numbers; an empty or malformed start means no lines (0, 0).
func parseLineRange(startText, endText string) (int, int) {
	lo, err := strconv.Atoi(startText)
	if err != nil {
		return 0, 0
	}
	hi := lo
	if endText != "" {
		if v, err := strconv.Atoi(endText); err == nil {
			hi = v
		}
	}
	return lo, hi
}

// citationText renders a citation the way it appears in unwrapped code text: path, path:12, or path:12-48.
func citationText(p string, lo, hi int) string {
	switch {
	case lo == 0:
		return p
	case hi == lo:
		return fmt.Sprintf("%s:%d", p, lo)
	default:
		return fmt.Sprintf("%s:%d-%d", p, lo, hi)
	}
}

// pageFenceOpeners are the fence lines that can open a page body. Read-only after init.
//
//nolint:gochecknoglobals // read-only fence table, intentionally package-level.
var pageFenceOpeners = map[string]bool{"```": true, "```markdown": true, "```md": true}

// fenceDepths returns the fence nesting depth after each line. A line that starts with ``` or ~~~ and has an
// info string opens a block; a bare fence line closes the innermost open block, or opens one when none is open.
func fenceDepths(lines []string) []int {
	depths := make([]int, len(lines))
	depth := 0
	for i, line := range lines {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			info := strings.TrimSpace(strings.TrimLeft(t, "`~"))
			if info != "" || depth == 0 {
				depth++
			} else {
				depth--
			}
		}
		depths[i] = depth
	}
	return depths
}

// pageFromH1 returns the lines from the first H1 outside any fenced block, trimmed. ok is false when there is none.
func pageFromH1(lines []string) (string, bool) {
	depths := fenceDepths(lines)
	for i, line := range lines {
		if depths[i] == 0 && strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.Join(lines[i:], "\n")), true
		}
	}
	return "", false
}

// extractPageMarkdown is ExtractPageMarkdown for a page whose title is unknown.
func extractPageMarkdown(raw string) string { return ExtractPageMarkdown(raw, "") }

// signOffPattern matches the status footers agents append: `Done:`, `Next:`, `Done/Next:` (optionally bold) and
// closing offers such as "Let me know if ...".
var signOffPattern = regexp.MustCompile(`(?i)^(?:\*\*|__)?(?:done|next|done/next)(?:\*\*|__)?\s*:|^let me know\b`)

// stripSignOff removes an agent footer: a trailing block of 1-3 short lines (each at most 300 chars) that start
// with a sign-off marker, optionally separated by blank lines, with nothing after it. The block must follow a
// blank line (or be the whole text). A longer final paragraph, or a block inside a "Next ..." section, is kept.
func stripSignOff(md string) string {
	trimmed := strings.TrimRight(md, " \t\r\n")
	lines := strings.Split(trimmed, "\n")
	end, count, first := len(lines), 0, len(lines)
	for end > 0 {
		l := strings.TrimSpace(lines[end-1])
		if l == "" {
			end--
			continue
		}
		if len(l) > 300 || !signOffPattern.MatchString(l) {
			break
		}
		count++
		end--
		first = end
	}
	if count == 0 || count > 3 {
		return trimmed
	}
	// The line just before the block (ignoring nothing) must be blank, so a mid-paragraph "Next:" stays.
	if first > 0 && strings.TrimSpace(lines[first-1]) != "" {
		return trimmed
	}
	for i := end - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); strings.HasPrefix(t, "#") {
			if signOffSectionPattern.MatchString(t) {
				return trimmed
			}
			break
		}
	}
	return strings.TrimSpace(strings.Join(lines[:end], "\n"))
}

var signOffSectionPattern = regexp.MustCompile(`(?i)^#+\s*next`)

// gluedTitleStart returns the byte offset of `# <title>` inside text when it ends a line mid-line outside a
// fence, as in "Final files.# Architecture". It returns -1 when the title never appears that way.
func gluedTitleStart(text, title string) int {
	title = strings.TrimSpace(title)
	if title == "" {
		return -1
	}
	needle := "# " + title
	lines := strings.Split(text, "\n")
	depths := fenceDepths(lines)
	offset := 0
	for i, line := range lines {
		if depths[i] == 0 {
			if at := strings.Index(line, needle); at > 0 && line[at-1] != '#' && strings.TrimSpace(line[at+len(needle):]) == "" {
				return offset + at
			}
		}
		offset += len(line) + 1
	}
	return -1
}

// ExtractPageMarkdown strips agent chatter around a page body and any trailing sign-off footer. When title is
// non-empty and the text has no line-start H1 but contains a glued `# <title>` (the provider joined the preamble
// and the page without a newline), the page starts there.
//
// The page is the text from its H1 outside any fence.
//   - A whole-text wrapper: when the first non-blank line is a ```markdown, ```md or bare fence opener, its content
//     runs up to the last line that is exactly ``` (so inner labeled and unlabeled blocks survive), and anything
//     after that line is dropped.
//   - Otherwise a page in a ```markdown, ```md or bare fence after a preamble: the first such fence whose content
//     has an H1 outside its own nested fences, running to the last ``` line.
//
// Without an H1 the trimmed input is returned unchanged.
func ExtractPageMarkdown(raw, title string) string {
	return stripSignOff(extractPageBody(raw, title))
}

func extractPageBody(raw, title string) string {
	text := strings.TrimSpace(raw)
	lines := strings.Split(text, "\n")
	closeAt := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) == "```" {
			closeAt = i
			break
		}
	}
	if closeAt > 0 && pageFenceOpeners[strings.TrimSpace(lines[0])] {
		if body, ok := pageFromH1(lines[1:closeAt]); ok {
			return body
		}
		return text
	}
	if body, ok := pageFromH1(lines); ok {
		return body
	}
	if at := gluedTitleStart(text, title); at >= 0 {
		return strings.TrimSpace(text[at:])
	}
	depths := fenceDepths(lines)
	for i, line := range lines {
		if !pageFenceOpeners[strings.TrimSpace(line)] || depths[i] != 1 || (i > 0 && depths[i-1] != 0) {
			continue
		}
		if closeAt > i {
			if body, ok := pageFromH1(lines[i+1 : closeAt]); ok {
				return body
			}
		}
	}
	return text
}
