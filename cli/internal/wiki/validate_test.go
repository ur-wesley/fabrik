package wiki

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeNumberedFile writes a file with n lines ("line 1" ... "line n") under root.
func writeNumberedFile(t *testing.T, root, rel string, n int) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	require.NoError(t, os.WriteFile(full, []byte(b.String()), 0o644))
}

func TestCheckPageUnwrapsBrokenCitations(t *testing.T) {
	root := t.TempDir()
	md := "# Title\n\nSee [the handler](missing.go#L1-L5) for details.\n"

	fixed, chk := CheckPage(md, root)

	assert.Contains(t, fixed, "See `missing.go:1-5` for details.")
	assert.NotContains(t, fixed, "](missing.go")
	assert.Equal(t, 1, chk.Citations)
	assert.Equal(t, 1, chk.Broken)
}

func TestCheckPageRejectsOutOfRangeLines(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 10)
	md := "The loop lives at [a.go](pkg/a.go#L50) and `pkg/a.go:4` is fine.\n"

	fixed, chk := CheckPage(md, root)

	assert.Equal(t, 2, chk.Citations)
	assert.Equal(t, 1, chk.Broken, "a citation past the end of the file is broken")
	assert.Contains(t, fixed, "`pkg/a.go:50`", "broken markdown link is unwrapped to code text")
	assert.Contains(t, fixed, "`pkg/a.go:4`", "in-range inline citation is kept")
}

func TestCheckPageLeavesFencedCodeAlone(t *testing.T) {
	root := t.TempDir()
	md := "Intro.\n\n```mermaid\nflowchart TB\n  A[see](missing.go#L1-L5) --> B\n```\n"

	fixed, chk := CheckPage(md, root)

	assert.Equal(t, md, fixed, "fenced content must not be rewritten")
	assert.True(t, chk.HasMermaid)
	assert.Zero(t, chk.Citations, "links inside fences are not citations")
}

func TestCheckPageAcceptsGroundedPage(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 10)
	md := "# Grounded\n\n" + strings.Repeat("word ", 650) + "\n" +
		"See [a.go](pkg/a.go#L1-L4), `pkg/a.go:7-9` and `pkg/a.go:2`.\n\n" +
		"```mermaid\nflowchart TB\n  A --> B\n```\n"

	_, chk := CheckPage(md, root)

	assert.True(t, chk.HasMermaid)
	assert.Equal(t, 3, chk.Citations)
	assert.Zero(t, chk.Broken)
	assert.Empty(t, chk.Issues)
	assert.True(t, chk.Acceptable(), "issues: %v", chk.Issues)
}

// retryProbeSynth answers the first request for each slug with a thin draft and any later request with a grounded page.
type retryProbeSynth struct {
	*fakeSynth
	calls    map[string]int
	feedback map[string][]string
	probeMu  sync.Mutex
}

func (s *retryProbeSynth) SynthesizePage(_ context.Context, req PageSynthesisRequest) (string, error) {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	s.calls[req.Page.Slug]++
	s.feedback[req.Page.Slug] = append(s.feedback[req.Page.Slug], req.RetryFeedback)
	if s.calls[req.Page.Slug] == 1 {
		return "Thin draft about the auth service.", nil
	}
	return "# " + req.Page.Title + "\n\n" + goodPageBody(req.Page.Title, "pkg/auth/service.go"), nil
}

func TestBuildRetriesThinPageOnceWithFeedback(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	synth := &retryProbeSynth{
		fakeSynth: &fakeSynth{available: true, plan: outlineTestPlan()},
		calls:     map[string]int{},
		feedback:  map[string][]string{},
	}

	var mu sync.Mutex
	var activities []string
	res, err := Build(ctx, nil, BuildOpts{
		RepoPath: repo,
		Mode:     "ai",
		Progress: func(ev BuildProgressEvent) {
			mu.Lock()
			defer mu.Unlock()
			if ev.CurrentSlug == "auth-deep-dive" && strings.HasPrefix(ev.Activity, "Retrying") {
				activities = append(activities, ev.Activity)
			}
		},
	}, synth)
	require.NoError(t, err)

	assert.Equal(t, 2, synth.calls["auth-deep-dive"], "thin page is retried exactly once")
	require.Len(t, synth.feedback["auth-deep-dive"], 2)
	assert.Empty(t, synth.feedback["auth-deep-dive"][0])
	assert.NotEmpty(t, synth.feedback["auth-deep-dive"][1], "retry carries the rejection reasons")
	assert.Len(t, activities, 1)
	assert.Zero(t, res.PagesFailed, "the accepted retry is not a failure")
}

func TestBuildFallsBackWhenRetryStillThin(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	synth := &fakeSynth{available: true, plan: outlineTestPlan()}
	thin := &alwaysThinSynth{fakeSynth: synth}

	var warning string
	res, err := Build(ctx, nil, BuildOpts{
		RepoPath: repo,
		Mode:     "ai",
		Progress: func(ev BuildProgressEvent) {
			if ev.CurrentSlug == "auth-deep-dive" && ev.PageStatus == "failed" {
				warning = ev.Warning
			}
		},
	}, thin)
	require.NoError(t, err)

	assert.Equal(t, 2, thin.callsFor("auth-deep-dive"))
	assert.Equal(t, res.PagesTotal, res.PagesFailed, "every page stays thin, so every page falls back")
	assert.Contains(t, warning, "Auth Deep Dive: written without AI")
	assert.Contains(t, warning, "words")
}

// alwaysThinSynth returns a short draft for every page, so the gate always rejects it.
type alwaysThinSynth struct {
	*fakeSynth
	calls map[string]int
	mu    sync.Mutex
}

func (s *alwaysThinSynth) SynthesizePage(_ context.Context, req PageSynthesisRequest) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.calls == nil {
		s.calls = map[string]int{}
	}
	s.calls[req.Page.Slug]++
	return "Too short.", nil
}

func (s *alwaysThinSynth) callsFor(slug string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[slug]
}

func TestExtractPageMarkdown(t *testing.T) {
	cases := []struct {
		name, raw, want string
	}{
		{
			name: "preamble before the H1 is dropped",
			raw:  "I'll read the files first.\n\nDone reading.\n\n# Title\n\nBody text.\n",
			want: "# Title\n\nBody text.",
		},
		{
			name: "outer markdown fence is unwrapped",
			raw:  "```markdown\n# Title\n\nBody.\n```",
			want: "# Title\n\nBody.",
		},
		{
			name: "md fence after a preamble yields the page inside it",
			raw:  "Here is the page.\n```md\n# Title\n\nBody.\n```\n",
			want: "# Title\n\nBody.",
		},
		{
			name: "preamble then a markdown page fence with an inner mermaid block yields the page",
			raw: "Here is the page:\n```markdown\n# Title\n\nText.\n\n```mermaid\ngraph TD\nA-->B\n```\n\nMore.\n```\n" +
				"Let me know if you want changes.",
			want: "# Title\n\nText.\n\n```mermaid\ngraph TD\nA-->B\n```\n\nMore.",
		},
		{
			name: "preamble then a bash fence with no H1 returns the trimmed input",
			raw:  "Here is it:\n```bash\n# comment\nnpm i\n```",
			want: "Here is it:\n```bash\n# comment\nnpm i\n```",
		},
		{
			name: "outer plain fence is unwrapped",
			raw:  "```\n# Title\n\nBody.\n```",
			want: "# Title\n\nBody.",
		},
		{
			name: "no H1 returns the trimmed input",
			raw:  "  Just some prose.\nMore prose.  \n",
			want: "Just some prose.\nMore prose.",
		},
		{
			name: "inner mermaid fence is kept",
			raw:  "# Title\n\n```mermaid\ngraph TD\nA-->B\n```\n\nText.",
			want: "# Title\n\n```mermaid\ngraph TD\nA-->B\n```\n\nText.",
		},
		{
			name: "outer fence around a page with an inner mermaid fence",
			raw:  "```markdown\n# Title\n\n```mermaid\ngraph TD\nA-->B\n```\n```",
			want: "# Title\n\n```mermaid\ngraph TD\nA-->B\n```",
		},
		{
			name: "inner plain fence after the H1 is not mistaken for an outer fence",
			raw:  "Preamble.\n# Title\n\n```mermaid\nA-->B\n```\n\nBody.\n\n```bash\nls\n```",
			want: "# Title\n\n```mermaid\nA-->B\n```\n\nBody.\n\n```bash\nls\n```",
		},
		{
			name: "page starting with an H1 and ending with a markdown example fence keeps everything",
			raw:  "# T\n\nIntro.\n\n```markdown\n# Example\n```\n",
			want: "# T\n\nIntro.\n\n```markdown\n# Example\n```",
		},
		{
			name: "bash fence with a # comment before the real H1 is skipped",
			raw:  "Let me check first.\n```bash\n# comment\nnpm i\n```\n\n# T\n\nBody.\n\n```go\nx := 1\n```",
			want: "# T\n\nBody.\n\n```go\nx := 1\n```",
		},
		{
			name: "wrapper runs to the last ``` line, so an inner block that closes early is kept",
			raw:  "```markdown\n# A\n```\n\nSome text\n\n```bash\nls\n```",
			want: "# A\n```\n\nSome text\n\n```bash\nls",
		},
		{
			name: "wrapper page with an unlabeled inner block keeps the whole page",
			raw:  "```markdown\n# T\n\nText\n\n```\ncode\n```\n\nMore\n```",
			want: "# T\n\nText\n\n```\ncode\n```\n\nMore",
		},
		{
			name: "wrapper page with a labeled inner block keeps the whole page",
			raw:  "```markdown\n# T\n\n```go\nx := 1\n```\n\nMore\n```",
			want: "# T\n\n```go\nx := 1\n```\n\nMore",
		},
		{
			name: "trailing chatter after the wrapper is dropped",
			raw:  "```markdown\n# T\n\nBody.\n```\n\nLet me know if you want changes.",
			want: "# T\n\nBody.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extractPageMarkdown(tc.raw))
		})
	}
}

// preambleSynth returns the same raw answer on every call.
type preambleSynth struct {
	answer string
	scriptedOutlineSynth
}

func (s *preambleSynth) SynthesizePage(context.Context, PageSynthesisRequest) (string, error) {
	return s.answer, nil
}

func TestSynthesizeGatedPageStripsAgentChatter(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "a.go", 5)
	page := "# Title\n\n" + strings.Repeat("word ", 650) + "`a.go:2` `a.go:3` `a.go:4`\n"
	synth := &preambleSynth{answer: "I'll read the files first.\n" + page}

	body, reason := synthesizeGatedPage(context.Background(), synth, PageSynthesisRequest{}, root, func(string) {})
	require.Empty(t, reason)
	assert.True(t, strings.HasPrefix(body, "# Title"),
		"preamble and fence must be gone, got %q", body[:min(len(body), 40)])
	assert.NotContains(t, body, "I'll read")
	assert.NotContains(t, body, "```markdown")
}

const gluedPreamblePage = "I'll read all the required source files first, then write the page. " +
	"Starting with the first batch.First batch read. " +
	"Continuing with the next batch.Now the two large files plus the remaining ones. " +
	"Final files.# Architecture\n\n" +
	"`fabrik` is built as two cooperating tiers: a Go CLI and a desktop GUI.\n\n" +
	"## How it works\n\nBody text.\n\nSources: [cli/a.go:L1-L5](cli/a.go#L1-L5)\n"

func TestExtractPageMarkdownFindsGluedTitleHeading(t *testing.T) {
	got := ExtractPageMarkdown(gluedPreamblePage, "Architecture")
	assert.True(t, strings.HasPrefix(got, "# Architecture\n\n`fabrik` is built"), got)
	assert.NotContains(t, got, "I'll read")
	assert.Contains(t, got, "## How it works")

	// Without a title the fallback cannot guess; the text stays untouched.
	assert.Contains(t, ExtractPageMarkdown(gluedPreamblePage, ""), "I'll read")

	// A title that only appears inside a fence or a different heading is not a match.
	other := "Chatter.\n\n```md\nx # Architecture\n```\n\nMore chatter."
	assert.Equal(t, strings.TrimSpace(other), ExtractPageMarkdown(other, "Architecture"))

	// A line-start H1 still wins over the glued fallback.
	clean := "Preamble.\n# Architecture\n\nBody."
	assert.Equal(t, "# Architecture\n\nBody.", ExtractPageMarkdown(clean, "Architecture"))
}

func TestExtractPageMarkdownStripsSignOffFooter(t *testing.T) {
	cases := map[string]string{
		"done and next": "# T\n\nBody.\n\nDone: answered in two sentences.\n" +
			"Next: Want me to dig into a specific component ...?",
		"done only":        "# T\n\nBody.\n\nDone: wrote the page.",
		"bold labels":      "# T\n\nBody.\n\n**Done:** wrote the page.\n**Next:** anything else?",
		"done slash next":  "# T\n\nBody.\n\nDone/Next: more.",
		"let me know line": "# T\n\nBody.\n\nLet me know if you want changes.",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, "# T\n\nBody.", ExtractPageMarkdown(raw, "T"))
		})
	}
	// "Next:" inside the body or a table is content, not a footer.
	keep := "# T\n\nBody.\n\nNext: steps are listed below.\n\n## More\n\nText."
	assert.Equal(t, keep, ExtractPageMarkdown(keep, "T"))
}

func TestCheckPageIgnoresHostPortCodeSpans(t *testing.T) {
	root := t.TempDir()
	md := "The server listens on `127.0.0.1:4321`, `localhost:8080`, `0.0.0.0:80` and `host.local:9000`.\n"

	_, chk := CheckPage(md, root)

	assert.Zero(t, chk.Citations, "host:port is not a citation")
	assert.Zero(t, chk.Broken)
}

func TestCheckPageStillCountsExtensionlessPathCitations(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "cmd/tool/Makefile", 5)
	writeNumberedFile(t, root, "main.go", 5)
	md := "See `main.go:2`, `cmd/tool/Makefile:3` and `missing/dir/file:9`.\n"

	_, chk := CheckPage(md, root)

	assert.Equal(t, 3, chk.Citations)
	assert.Equal(t, 1, chk.Broken)
}

func TestPageGateFloors(t *testing.T) {
	assert.Equal(t, 400, minAcceptableWords)
	assert.Equal(t, 3, minValidCitations)

	root := t.TempDir()
	writeNumberedFile(t, root, "pkg/a.go", 20)
	cite3 := "See `pkg/a.go:1`, `pkg/a.go:2` and [a](pkg/a.go#L3-L4).\n"

	short := "# T\n\n" + strings.Repeat("word ", 390) + "\n" + cite3
	_, chk := CheckPage(short, root)
	assert.False(t, chk.Acceptable(), "fewer than the word floor is rejected")
	assert.Contains(t, strings.Join(chk.Issues, ";"), "need ≥400")

	twoCites := "# T\n\n" + strings.Repeat("word ", 650) + "\nSee `pkg/a.go:1` and `pkg/a.go:2`.\n"
	_, chk = CheckPage(twoCites, root)
	assert.False(t, chk.Acceptable(), "fewer than 3 valid citations is rejected")
	assert.Contains(t, strings.Join(chk.Issues, ";"), "need ≥3")

	brokenThird := "# T\n\n" + strings.Repeat("word ", 650) + "\nSee `pkg/a.go:1`, `pkg/a.go:2` and `pkg/a.go:99`.\n"
	_, chk = CheckPage(brokenThird, root)
	assert.False(t, chk.Acceptable(), "a broken citation does not count toward the floor")

	ok := "# T\n\n" + strings.Repeat("word ", 650) + "\n" + cite3
	_, chk = CheckPage(ok, root)
	assert.True(t, chk.Acceptable(), "issues: %v", chk.Issues)
}

func TestSynthesizeGatedPageRecoversGluedPreamble(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "a.go", 20)
	page := "# Architecture\n\n" + strings.Repeat("word ", 650) +
		"\n`a.go:1` `a.go:2` `a.go:3`\n\nDone: wrote it.\nNext: more?"
	synth := &preambleSynth{answer: "Reading files.Final files." + page}

	body, reason := synthesizeGatedPage(context.Background(), synth,
		PageSynthesisRequest{Page: PageSpec{Title: "Architecture"}}, root, func(string) {})

	require.Empty(t, reason)
	assert.True(t, strings.HasPrefix(body, "# Architecture"), body[:40])
	assert.NotContains(t, body, "Done:")
	assert.NotContains(t, body, "Reading files")
}

func TestExtractPageMarkdownKeepsIntroBeforeH2WithMatchingTitle(t *testing.T) {
	raw := "Intro prose for the page.\n\n## Overview\n\nDetails here.\n"
	got := ExtractPageMarkdown(raw, "Overview")
	assert.Contains(t, got, "Intro prose for the page.")
	assert.Contains(t, got, "## Overview")
	assert.Equal(t, -1, gluedTitleStart("Intro.\n### Overview", "Overview"))
	assert.Equal(t, 6, gluedTitleStart("Final.# Overview", "Overview"))
}

func TestStripSignOffOnlyStripsAgentFooter(t *testing.T) {
	body := "# T\n\nBody paragraph.\n"
	assert.Equal(t, "# T\n\nBody paragraph.", stripSignOff(body+"\nDone: x\n\nNext: y\n"))
	assert.Equal(t, "# T\n\nBody paragraph.", stripSignOff(body+"\nLet me know if you want changes.\n"))
	long := "Next: " + strings.Repeat("this explains the migration path in detail. ", 10)
	in := body + "\n" + long + "\n"
	assert.Equal(t, strings.TrimSpace(in), stripSignOff(in))
	in2 := body + "\n## Next steps\n\nNext: run the tests.\n"
	assert.Equal(t, strings.TrimSpace(in2), stripSignOff(in2))
}
