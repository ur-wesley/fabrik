package wiki

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Readability floors for AI-written pages. They are checked deterministically on the prose only.
const (
	maxParagraphWords   = 90
	maxSentenceWords    = 35
	maxLongSentences    = 2
	maxAvgSentenceWords = 22
	maxEmDashes         = 3
)

// bannedPhrases are filler and marketing words that add nothing to a technical page. Read-only after init.
//
//nolint:gochecknoglobals // read-only phrase table, intentionally package-level.
var bannedPhrases = []string{
	"seamless", "robust", "leverage", "comprehensive", "powerful", "delve", "crucial",
	"it's worth noting", "it is worth noting", "in summary", "in conclusion", "plays a key role",
	"under the hood", "at its core", "a wide range of", "cutting-edge", "game-changer",
}

//nolint:gochecknoglobals // read-only compiled patterns derived from bannedPhrases, intentionally package-level.
var bannedPatterns = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(bannedPhrases))
	for i, p := range bannedPhrases {
		out[i] = regexp.MustCompile(`(?i)(?:^|[^\pL\pN_])` + regexp.QuoteMeta(p) + `(?:$|[^\pL\pN_])`)
	}
	return out
}()

var (
	linkTargetPattern  = regexp.MustCompile(`\]\([^)\s]*\)`)
	sentenceEndPattern = regexp.MustCompile(`[.!?]+(?:["')\]]*)(?:\s+|$)`)
	listItemPattern    = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s`)
	abbrevPattern      = regexp.MustCompile(`(?i:\b(?:e\.g|i\.e|vs|cf|approx)\.)|\betc\.[ \t]+[a-z]`)
	codeSpanPattern    = regexp.MustCompile("`[^`\n]+`")
	delimiterPattern   = regexp.MustCompile(`^[\s:|-]*-[\s:|-]*$`)
	pipeSepPattern     = regexp.MustCompile(` \| .* \| `)
)

// ReadabilityIssues returns deterministic, ordered readability problems of a page body: over-long
// paragraphs and sentences, a high average sentence length, too many em dashes and banned filler phrases.
// Headings, list items, table rows, block quotes, HTML blocks, fenced blocks and `Sources:` lines are not
// prose. Em dashes and banned phrases are matched in prose only, with inline code spans removed.
//
// Sentence checks skip paragraphs that are mostly CJK: they have no spaces and use different terminators,
// so word and sentence counts would be meaningless.
func ReadabilityIssues(md string) []string {
	paragraphs := proseParagraphs(md)

	var issues []string
	var sentences []int
	var prose []string
	for _, p := range paragraphs {
		text := linkTargetPattern.ReplaceAllString(p.text, "]")
		if n := len(strings.Fields(text)); n > maxParagraphWords {
			issues = append(issues, fmt.Sprintf(
				"%s, the paragraph starting %q has %d words (max %d): split it or turn the list into bullets",
				p.location(), p.start(text), n, maxParagraphWords))
		}
		if !mostlyCJK(text) {
			sentences = append(sentences, sentenceWordCounts(text)...)
		}
		prose = append(prose, codeSpanPattern.ReplaceAllString(text, " "))
	}

	long, total := 0, 0
	first := -1
	for i, n := range sentences {
		total += n
		if n > maxSentenceWords {
			long++
			if first < 0 {
				first = i + 1
			}
		}
	}
	if long > maxLongSentences {
		issues = append(issues, fmt.Sprintf(
			"%d sentences have more than %d words (max %d such sentences, first is sentence %d): use shorter sentences",
			long, maxSentenceWords, maxLongSentences, first))
	}
	if len(sentences) > 0 {
		if avg := float64(total) / float64(len(sentences)); avg > maxAvgSentenceWords {
			issues = append(issues, fmt.Sprintf(
				"average sentence length is %.0f words (max %d): use shorter sentences", avg, maxAvgSentenceWords))
		}
	}
	plain := strings.Join(prose, "\n")
	if n := strings.Count(plain, "—"); n > maxEmDashes {
		issues = append(issues, fmt.Sprintf("%d em dashes (max %d): use periods, commas or colons", n, maxEmDashes))
	}
	lower := strings.ReplaceAll(plain, "’", "'")
	for i, re := range bannedPatterns {
		if re.MatchString(lower) {
			issues = append(issues, fmt.Sprintf("banned phrase %q: remove it", bannedPhrases[i]))
		}
	}
	return issues
}

// proseParagraph is one run of prose lines and the heading it sits under.
type proseParagraph struct {
	text    string
	heading string
}

func (p proseParagraph) location() string {
	if p.heading == "" {
		return "Before the first heading"
	}
	return fmt.Sprintf("In %q", p.heading)
}

// start returns the first words of the paragraph, for naming it in feedback.
func (p proseParagraph) start(text string) string {
	f := strings.Fields(text)
	if len(f) > 6 {
		return strings.Join(f[:6], " ") + "…"
	}
	return strings.Join(f, " ")
}

// scanFences marks the lines that belong to fenced code blocks (fence lines included). A fence closes on a
// line of the same character with at least the opener's length and nothing else, so a `~~~` line inside a
// backtick fence is plain code. mermaid reports a fence opened with the mermaid info string. unclosedAt is the
// line of an opener that never closes (its code runs to the end of the input), or -1.
func scanFences(lines []string) (mask []bool, mermaid bool, unclosedAt int) {
	mask = make([]bool, len(lines))
	var ch byte
	size, openAt := 0, -1
	for i, line := range lines {
		t := strings.TrimSpace(line)
		c, n, rest := fenceRun(t)
		if openAt >= 0 {
			mask[i] = true
			if n >= size && c == ch && strings.TrimSpace(rest) == "" {
				openAt = -1
			}
			continue
		}
		if n < 3 || (c == '`' && strings.Contains(rest, "`")) {
			continue
		}
		mask[i] = true
		ch, size, openAt = c, n, i
		if strings.HasPrefix(strings.TrimSpace(rest), "mermaid") {
			mermaid = true
		}
	}
	return mask, mermaid, openAt
}

// fenceRun returns the leading run of backticks or tildes in t: its char, length and the remainder.
func fenceRun(t string) (byte, int, string) {
	if t == "" || (t[0] != '`' && t[0] != '~') {
		return 0, 0, t
	}
	n := 0
	for n < len(t) && t[n] == t[0] {
		n++
	}
	return t[0], n, t[n:]
}

// proseParagraphs splits md into prose paragraphs line by line. Fenced code, headings, list items (with their
// indented continuation lines), table rows, block quotes, HTML lines and `Sources:` lines are not prose and end
// the current paragraph; prose directly after them still counts.
func proseParagraphs(md string) []proseParagraph {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	mask, _, unclosedAt := scanFences(lines)
	if unclosedAt >= 0 {
		// An unclosed fence must not hide the rest of the page: only its opener line is code.
		for i := unclosedAt + 1; i < len(mask); i++ {
			mask[i] = false
		}
	}
	var out []proseParagraph
	var cur []string
	heading := ""
	flush := func() {
		if len(cur) > 0 {
			out = append(out, proseParagraph{text: strings.Join(cur, " "), heading: heading})
			cur = nil
		}
	}
	inList, inTable := false, false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case mask[i]:
			flush()
			inList, inTable = false, false
		case t == "":
			flush()
			inTable = false
		case strings.HasPrefix(t, "#"):
			flush()
			heading, inList, inTable = t, false, false
		case isTableLine(t, lines, i, inTable):
			flush()
			inTable = true
		case listItemPattern.MatchString(t):
			flush()
			inList = true
		case inList && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")):
			// continuation of the list item
		case strings.HasPrefix(t, ">"), strings.HasPrefix(t, "<"),
			strings.HasPrefix(t, "Sources:"), strings.HasPrefix(t, "**Sources:"):
			flush()
		default:
			inList = false
			cur = append(cur, t)
		}
	}
	flush()
	return out
}

// isTableLine reports whether t is a table row or delimiter line, with or without leading pipes.
func isTableLine(t string, lines []string, i int, inTable bool) bool {
	switch {
	case strings.HasPrefix(t, "|"):
		return true
	case !strings.Contains(t, "|"):
		return false
	case delimiterPattern.MatchString(t), inTable, pipeSepPattern.MatchString(t):
		return true
	}
	return i+1 < len(lines) && strings.Contains(lines[i+1], "|") && delimiterPattern.MatchString(lines[i+1])
}

// mostlyCJK reports whether most letters of s are Han, kana or Hangul.
func mostlyCJK(s string) bool {
	cjk, letters := 0, 0
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r), unicode.Is(unicode.Hiragana, r),
			unicode.Is(unicode.Katakana, r), unicode.Is(unicode.Hangul, r):
			cjk++
			letters++
		case unicode.IsLetter(r):
			letters++
		}
	}
	return letters > 0 && cjk*2 > letters
}

// sentenceWordCounts splits one paragraph into sentences and returns each one's word count. Inline code
// spans and common abbreviations (e.g., i.e., etc., vs., cf., approx.) are kept intact so their dots never
// end a sentence.
func sentenceWordCounts(p string) []int {
	dots := strings.NewReplacer(".", "·", "!", "·", "?", "·")
	masked := refPattern.ReplaceAllStringFunc(p, dots.Replace)
	masked = abbrevPattern.ReplaceAllStringFunc(masked, dots.Replace)
	var counts []int
	start := 0
	for _, loc := range sentenceEndPattern.FindAllStringIndex(masked, -1) {
		if n := len(strings.Fields(masked[start:loc[1]])); n > 0 {
			counts = append(counts, n)
		}
		start = loc[1]
	}
	if n := len(strings.Fields(masked[start:])); n > 0 {
		counts = append(counts, n)
	}
	return counts
}
