package wiki

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sentenceOf returns one sentence of n words ending in a period.
func sentenceOf(n int) string {
	return strings.TrimSpace(strings.Repeat("word ", n-1)+"end") + "."
}

// readableBody is a short, well-structured page body that the readability gate accepts.
func readableBody() string {
	return "# Title\n\nThis page explains how sessions work. Each step is short.\n\n" +
		"## Flow\n\nYou sign in once. The service stores a token.\n\n" +
		"- `a.go` starts it\n- `b.go` stops it\n\n| Name | Role |\n|---|---|\n" +
		"| a | does a long thing that goes on " + strings.Repeat("and on ", 50) + "|\n\n" +
		"Sources: [a.go:L1-L4](a.go#L1-L4)\n"
}

func TestReadabilityIssuesEvidenceShape(t *testing.T) {
	// One paragraph of 3 sentences x 57 words = 171 words, 4 em dashes, one banned word.
	long := sentenceOf(57)
	para := long + " " + long + " " + strings.Replace(sentenceOf(57), "word word", "seamless — — — —", 1)
	md := "# T\n\n" + para + "\n"

	issues := strings.Join(ReadabilityIssues(md), "\n")

	assert.Contains(t, issues, "(max 90): split it or turn the list into bullets")
	assert.Contains(t, issues, "3 sentences have more than 35 words")
	assert.Contains(t, issues, "average sentence length")
	assert.Contains(t, issues, "4 em dashes (max 3)")
	assert.Contains(t, issues, `banned phrase "seamless"`)
	assert.Len(t, ReadabilityIssues(md), 5, "one issue per kind")
}

func TestReadabilityIssuesCleanPage(t *testing.T) {
	assert.Empty(t, ReadabilityIssues(readableBody()))
}

func TestReadabilityIssuesIgnoresNonProse(t *testing.T) {
	huge := strings.Repeat("word ", 300)
	md := "# " + huge + "\n\n```go\n" + huge + "\n```\n\n- " + huge + "\n\n1. " + huge + "\n\n" +
		"| " + huge + " |\n\n> " + huge + "\n\n" +
		"Sources: " + huge + "\n\nShort prose here.\n"
	assert.Empty(t, ReadabilityIssues(md))
}

func TestReadabilityIssuesBannedPhrases(t *testing.T) {
	md := "# T\n\nIt’s worth noting that this is ROBUST. We leverage it, but leverages is another word.\n"
	issues := strings.Join(ReadabilityIssues(md), "\n")
	assert.Contains(t, issues, `"it's worth noting"`)
	assert.Contains(t, issues, `"robust"`)
	assert.Contains(t, issues, `"leverage"`)

	assert.Empty(t, ReadabilityIssues("# T\n\nThe leverages and a robustness check stay.\n"), "whole words only")
	assert.Empty(t, ReadabilityIssues("# T\n\n```\nseamless — — — —\n```\n"), "fenced text is ignored")
}

func TestReadabilityIssuesSentenceSplitIgnoresCodeDots(t *testing.T) {
	// Two sentences of 20 words each; dots inside code spans and links must not split them.
	s := "Call `pkg.Func.Run()` and read [a.go](pkg/a.go#L1) " + strings.Repeat("word ", 14) + "now."
	md := "# T\n\n" + s + " " + s + "\n"
	assert.Empty(t, ReadabilityIssues(md))
}

func TestReadabilityIssuesAreOrdered(t *testing.T) {
	a := strings.Repeat(sentenceOf(10)+" ", 10)
	md := "# T\n\n" + a + "\n\nok.\n\n" + a + "\n"
	issues := ReadabilityIssues(md)
	require.Len(t, issues, 2)
	assert.Contains(t, issues[0], "the paragraph starting")
	assert.Contains(t, issues[1], "the paragraph starting")
}

func TestCheckPageReportsReadabilitySeparately(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 10)
	md := "# T\n\n" + strings.Repeat("word ", 450) + "\n\nSee `pkg/a.go:1`, `pkg/a.go:2` and `pkg/a.go:3`.\n"

	_, chk := CheckPage(md, root)

	assert.True(t, chk.Acceptable(), "readability is not a hard floor")
	assert.Empty(t, chk.Issues)
	assert.NotEmpty(t, chk.Readability)
}

// readPage builds a page with `paras` prose paragraphs of 100 words (one readability issue each, plus the
// sentence average) that clears the hard floors.
func readPage(paras int, cite string) string {
	var b strings.Builder
	b.WriteString("# Title\n\n")
	for i := 0; i < paras; i++ {
		b.WriteString(strings.Repeat("word ", 99) + "end.\n\n")
	}
	for i := 0; i < 50; i++ {
		b.WriteString("Short words fill the page. Short words fill the page.\n\n")
	}
	b.WriteString(cite + "\n")
	return b.String()
}

func TestSynthesizeGatedPageAcceptsFewerReadabilityIssuesWithoutFallback(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 10)
	cite := "See `pkg/a.go:1`, `pkg/a.go:2` and `pkg/a.go:3`."
	synth := &seqSynth{answers: []string{readPage(3, cite), readPage(1, cite)}}
	var feedback string

	body, reason := synthesizeGatedPage(context.Background(), synth,
		PageSynthesisRequest{Page: PageSpec{Title: "Title"}}, root, func(f string) { feedback = f })

	assert.Empty(t, reason, "readability alone never falls back")
	assert.Equal(t, strings.TrimSpace(readPage(1, cite)), strings.TrimSpace(body), "the better attempt wins")
	assert.Contains(t, feedback, "the paragraph starting")
	require.Len(t, synth.reqs, 2)
	assert.Contains(t, synth.reqs[1].RetryFeedback, "the paragraph starting")
}

func TestSynthesizeGatedPageKeepsFirstWhenRetryIsWorse(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 10)
	cite := "See `pkg/a.go:1`, `pkg/a.go:2` and `pkg/a.go:3`."
	synth := &seqSynth{answers: []string{readPage(1, cite), readPage(4, cite)}}

	body, reason := synthesizeGatedPage(context.Background(), synth,
		PageSynthesisRequest{Page: PageSpec{Title: "Title"}}, root, func(string) {})

	assert.Empty(t, reason)
	assert.Equal(t, strings.TrimSpace(readPage(1, cite)), strings.TrimSpace(body))
}

func TestSynthesizeGatedPageStillRejectsHardFailureAfterRetry(t *testing.T) {
	root := t.TempDir()
	synth := &seqSynth{answers: []string{"# Title\n\nThin."}}

	body, reason := synthesizeGatedPage(context.Background(), synth,
		PageSynthesisRequest{Page: PageSpec{Title: "Title"}}, root, func(string) {})

	assert.Empty(t, body)
	assert.Contains(t, reason, "rejected after retry")
}

func TestEditGatedPageAcceptsFewerReadabilityIssuesWithoutFallback(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 10)
	cite := "See `pkg/a.go:1`, `pkg/a.go:2` and `pkg/a.go:3`."
	worse, better := readPage(3, cite), readPage(1, cite)
	synth := &seqSynth{answers: []string{worse, better}}
	req := PageSynthesisRequest{Page: PageSpec{Title: "Title"}, CurrentBody: worse,
		Changes: []FileChange{{Path: "pkg/a.go", ChangedLines: 3}}}
	var feedback string

	body, reason := editGatedPage(context.Background(), synth, req, root, func(f string) { feedback = f })

	assert.Empty(t, reason)
	assert.Equal(t, strings.TrimSpace(better), strings.TrimSpace(body))
	assert.Contains(t, feedback, "the paragraph starting")
	assert.Len(t, synth.reqs, 2)
}

func TestEditGatedPageStillRejectsRewriteDespiteReadability(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 10)
	cite := "See `pkg/a.go:1`, `pkg/a.go:2` and `pkg/a.go:3`."
	old := readPage(1, cite)
	rewritten := strings.ReplaceAll(old, "word", "other")
	synth := &seqSynth{answers: []string{rewritten}}
	req := PageSynthesisRequest{Page: PageSpec{Title: "Title"}, CurrentBody: old,
		Changes: []FileChange{{Path: "pkg/a.go", ChangedLines: 3}}}

	body, reason := editGatedPage(context.Background(), synth, req, root, func(string) {})

	assert.Empty(t, body)
	assert.Contains(t, reason, "rejected after retry")
}

func TestPageGateReadabilityConstants(t *testing.T) {
	assert.Equal(t, 90, maxParagraphWords)
	assert.Equal(t, 35, maxSentenceWords)
	assert.Equal(t, 22, maxAvgSentenceWords)
	assert.Equal(t, 3, maxEmDashes)
	assert.Equal(t, 400, minAcceptableWords)
}

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

func TestReadabilityFenceKinds(t *testing.T) {
	huge := words(300)
	assert.Empty(t, ReadabilityIssues("# T\n\n~~~go\n"+huge+"\n~~~\n\nShort.\n"), "tilde fence is code")
	nested := "# T\n\n```md\n~~~\n" + huge + "\n~~~\n```\n\nShort.\n"
	assert.Empty(t, ReadabilityIssues(nested), "a tilde line does not close a backtick fence")
	four := "# T\n\n````md\n```\n" + huge + "\n```\n````\n\nShort.\n"
	assert.Empty(t, ReadabilityIssues(four), "a shorter fence does not close a longer one")
}

func TestReadabilityUnclosedFenceDoesNotHidePage(t *testing.T) {
	md := "# T\n\n```go\ncode\n\n" + words(150) + ".\n"
	assert.NotEmpty(t, ReadabilityIssues(md), "text after an unclosed fence is still scored")
}

func TestCheckPageFenceMatching(t *testing.T) {
	root := t.TempDir()
	_, chk := CheckPage("# T\n\n~~~mermaid\nflowchart TB\n  A --> B\n~~~\n", root)
	assert.True(t, chk.HasMermaid, "tilde mermaid counts")
	_, chk = CheckPage("# T\n\n~~~\n"+words(100)+"\n~~~\n", root)
	assert.Equal(t, 2, chk.Words, "tilde code is not word-counted")
	_, chk = CheckPage("# T\n\n```md\n~~~\n"+words(100)+"\n~~~\n```\n", root)
	assert.Equal(t, 2, chk.Words, "nested tilde line stays inside the backtick fence")
}

func TestReadabilityListAfterColon(t *testing.T) {
	md := "# T\n\nThe commands are:\n- `a` runs a\n- `b` runs b\n- " + words(120) + "\n"
	assert.Empty(t, ReadabilityIssues(md), "list items are not part of the intro paragraph")
}

func TestReadabilityHeadingThenProseIsScored(t *testing.T) {
	md := "# T\n## How it works\n" + words(150) + ".\n"
	issues := strings.Join(ReadabilityIssues(md), "\n")
	assert.Contains(t, issues,
		`In "## How it works", the paragraph starting "word word word word word word…" has 150 words (max 90)`)
}

func TestReadabilityListThenProseIsScored(t *testing.T) {
	md := "# T\n\n- item\n" + words(150) + ".\n"
	assert.NotEmpty(t, ReadabilityIssues(md))
}

func TestReadabilityPipelessTablesAndHTML(t *testing.T) {
	huge := words(300)
	assert.Empty(t, ReadabilityIssues("# T\n\nName | Role\n--|--\na | "+huge+"\nb | c\n"))
	assert.Empty(t, ReadabilityIssues("# T\n\na | b | c\nx | y | "+huge+"\n"))
	assert.Empty(t, ReadabilityIssues("# T\n\n<details>\n<summary>"+huge+"</summary>\n</details>\n"))
}

func TestReadabilityAbbreviationsDoNotSplit(t *testing.T) {
	// 40 words in one sentence with e.g. / i.e. / etc. inside: one sentence, not several short ones.
	s := "Use tools, e.g. a b c d e f g h i j, i.e. k l m n o p q r s t, etc. u v w x y z one two three four."
	assert.Equal(t, []int{len(strings.Fields(s))}, sentenceWordCounts(s))
	assert.Equal(t, 2, len(sentenceWordCounts("It stops, etc. Then it starts.")))
}

func TestReadabilityProseOnlyForBannedAndDashes(t *testing.T) {
	md := "# A robust heading — — — —\n\n| robust | seamless |\n|---|---|\n\nThe `robust` symbol `a — b — c — d` stays.\n"
	assert.Empty(t, ReadabilityIssues(md))
}

func TestReadabilityCJKSkipsSentenceChecks(t *testing.T) {
	cjk := strings.Repeat("这是一个很长的句子没有标点符号", 20)
	md := "# T\n\n" + cjk + "\n"
	assert.Empty(t, ReadabilityIssues(md))
}
