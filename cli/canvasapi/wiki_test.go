package canvasapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

func TestParseWikiOutlineJSONStripsFences(t *testing.T) {
	raw := "Sure, here is the plan:\n```json\n" +
		`{"repo_summary":"Demo","pages":[{"slug":"index","title":"Home"}]}` + "\n```\n"
	plan, err := parseWikiOutlineJSON(raw)
	require.NoError(t, err)
	assert.Equal(t, "Demo", plan.RepoSummary)
	require.Len(t, plan.Pages, 1)
	assert.Equal(t, "index", plan.Pages[0].Slug)
}

func TestParseWikiOutlineJSONWrapsParseSentinel(t *testing.T) {
	_, err := parseWikiOutlineJSON("not json")
	require.Error(t, err)
	assert.True(t, errors.Is(err, wiki.ErrOutlineParse))
}

func TestOutlinePromptIncludesRepairHintAndSubsystems(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "README.md"), []byte("# Demo\n\nA demo service for tests.\n"), 0o644,
	))
	req := wiki.OutlinePlanRequest{
		RepoPath:   dir,
		RepoName:   "demo",
		RepairHint: "parse outline JSON: invalid character 'o'",
		Facts: &wiki.RepoFacts{
			KeyFiles:     []string{"go.mod"},
			Capabilities: []wiki.Capability{{Name: "fabrik build", Category: "cli", Description: "Build the CLI"}},
			Subsystems: []wiki.Subsystem{{
				ID:         "cli/wiki-engine",
				Title:      "Wiki Engine",
				Files:      []string{"cli/internal/wiki/build.go", "cli/internal/wiki/render.go"},
				KeySymbols: []wiki.SymbolRef{{Name: "Build"}, {Name: "DefaultOutline"}},
				DocComment: "Builds the repository wiki.\nSecond line.",
				DependsOn:  []string{"cli/graph"},
			}},
		},
	}

	prompt := buildWikiOutlinePrompt(req)

	assert.Contains(t, prompt,
		"Your previous answer was rejected: parse outline JSON: invalid character 'o'. Return corrected JSON.")
	assert.Contains(t, prompt, "cli/wiki-engine")
	assert.Contains(t, prompt, "Wiki Engine")
	assert.Contains(t, prompt, "Builds the repository wiki.")
	assert.Contains(t, prompt, "You are planning a code wiki for `demo`: a numbered tree of topics")
	assert.Contains(t, prompt, "user-facing topic pages")
	assert.Contains(t, prompt, "Using the Thinking Canvas")
	assert.Contains(t, prompt, "Generating a Wiki")
	assert.NotContains(t, prompt, "DeepWiki")
	assert.NotContains(t, prompt, "deepwiki")
	assert.Contains(t, prompt, "Produce 15–40 pages in total: 6–10 top-level topics, each with 2–6 child pages.")
	assert.Contains(t, prompt,
		"Order: Overview → Architecture → the major systems in order of importance → Development last.")
	assert.Contains(t, prompt, "Topics are cross-cutting systems and features, which may span folders")
	assert.Contains(t, prompt, "Do not mirror the directory tree.")
	assert.Contains(t, prompt, "Titles are 1–5 words, specific, and unique across the whole wiki.")
	assert.Contains(t, prompt, "Never use a bare folder name as a title")
	assert.Contains(t, prompt,
		"never make pages for container folders (internal, lib, src, pkg, types, utils, components, common, shared)")
	assert.Contains(t, prompt, "Every page lists 3–15 real `source_files` from the digest; never invent paths.")
	assert.Contains(t, prompt, "`summary` = one sentence on what the reader learns.")
	assert.Contains(t, prompt, "Output JSON only.")
	assert.Contains(t, prompt, "\"slug\": \"canvas-boards\"")
	assert.Contains(t, prompt, "\"slug\": \"canvas-boards/patch-protocol\"")
	assert.Contains(t, prompt, "\"parent_slug\": \"canvas-boards\"")
	assert.NotContains(t, prompt, "Produce 12–40")
	assert.NotContains(t, prompt, "\"slug\": \"cli/wiki-engine\"")
	assert.Contains(t, prompt, "A demo service for tests.")
	assert.NotContains(t, strings.ToLower(prompt), "communi"+"t")
}

func TestACPWikiFakeBuildKeepsOnlyTextAndEmitsProgress(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# FakeRepo\n\nSummary.\n"), 0o644))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := graph.Open(context.Background(), dir)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	require.NoError(t, db.Close())

	var stages []string
	res, err := WikiBuild(context.Background(), WikiBuildOpts{
		RepoPath: dir,
		Mode:     "ai",
		Provider: string(canvasacp.ProviderOpenCode),
		Model:    canvasacp.DefaultFakeModels[0].ID,
		Progress: func(ev wiki.BuildProgressEvent) {
			stages = append(stages, ev.Stage)
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "ai", res.ModeUsed)
	for _, w := range res.Warnings {
		assert.NotContains(t, w, "board id is required")
		assert.NotContains(t, w, "empty response")
	}
	assert.Contains(t, stages, "planning")
	assert.Contains(t, stages, "writing")
	assert.Contains(t, stages, "done")

	page, err := WikiRead(dir, "", "index")
	require.NoError(t, err)
	assert.NotContains(t, page.Body, "[tool_start]")
	assert.NotContains(t, page.Body, "[thinking]")
	assert.Contains(t, page.Provenance.Generator, "acp:opencode")
}

func TestSynthesisPromptContainsGroundingContract(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "cli", "wiki"), 0o755))
	body := strings.Repeat("line\n", 59) + "last\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "cli", "wiki", "build.go"), []byte(body), 0o644))

	page := wiki.PageSpec{
		Slug: "cli/wiki", Title: "Wiki Engine", Kind: "subsystem", RelPath: "cli/wiki.md",
		ParentSlug: "cli", Summary: "How the wiki is built.",
		SourceFiles: []string{"cli/wiki/build.go", "cli/wiki/missing.go"},
	}
	outline := []wiki.PageSpec{
		{Slug: "index", Title: "Overview", Kind: "index", RelPath: "index.md"},
		{Slug: "cli", Title: "CLI", Kind: "section", RelPath: "cli/cli.md"},
		{Slug: "cli/wiki", Title: "Wiki Engine", Kind: "subsystem", RelPath: "cli/wiki.md", ParentSlug: "cli"},
		{Slug: "cli/sibling", Title: "Sibling Page", Kind: "subsystem", RelPath: "cli/sibling.md", ParentSlug: "cli"},
		{Slug: "cli/wiki/child", Title: "Child Page", Kind: "topic", RelPath: "cli/wiki/child.md", ParentSlug: "cli/wiki"},
	}
	req := wiki.PageSynthesisRequest{
		RepoPath: dir,
		RepoName: "fabrik",
		Page:     page,
		Outline:  outline,
		Symbols:  []wiki.SymbolRef{{Name: "Build", Kind: "function", Path: "cli/wiki/build.go", Line: 12, EndLine: 48}},
	}

	prompt := buildWikiSynthesisPrompt(req)

	assert.Contains(t, prompt, "Write one page of a code wiki for `fabrik`.")
	assert.NotContains(t, prompt, "DeepWiki")
	assert.NotContains(t, prompt, "Devin")
	assert.Contains(t, prompt, "## Overview")
	assert.Contains(t, prompt, "## How it works")
	assert.Contains(t, prompt, "purpose & scope")
	assert.Contains(t, prompt, "For X, see [Y](link)")
	assert.Contains(t, prompt, "700")
	assert.Contains(t, prompt, "1,800")
	assert.NotContains(t, prompt, "3,000")
	assertStyleContract(t, prompt)
	assert.Contains(t, prompt, "user-facing")
	assert.Contains(t, prompt, "sign-off")
	assert.Contains(t, prompt, "Done:")
	assert.Contains(t, prompt, "CLI commands")
	assert.Contains(t, prompt, "config keys")
	assert.Contains(t, prompt, "Read every file below with your file tools before writing")
	assert.Contains(t, prompt, "`cli/wiki/build.go`")
	assert.Contains(t, prompt, "(60 lines)")
	assert.Contains(t, prompt, "cli/wiki/missing.go")
	assert.Contains(t, prompt, "cli/wiki/build.go:12-48")
	assert.Contains(t, prompt, "[CLI](cli.md)")
	assert.Contains(t, prompt, "[Sibling Page](sibling.md)")
	assert.Contains(t, prompt, "[Child Page](wiki/child.md)")
	assert.Contains(t, prompt, "Sources:")
	assert.Contains(t, prompt, "mermaid")
	assert.NotContains(t, prompt, "## Snapshot Metadata")
	assert.NotContains(t, prompt, "Grounded Structural Draft")
	assert.NotContains(t, prompt, "Your previous attempt was rejected")

	// The page context comes before the format contract.
	assert.Less(t, strings.Index(prompt, "Page context"), strings.Index(prompt, "Format contract"))

	req.RetryFeedback = "missing Sources line in section 2"
	retry := buildWikiSynthesisPrompt(req)
	assert.Contains(t, retry, "Your previous attempt was rejected: missing Sources line in section 2. Fix that.")
}

func TestWikiStreamCollectorFoldsTextAndForwardsReadableActivity(t *testing.T) {
	var lines []string
	c := newWikiStreamCollector(`C:\arbeit\fabrik`, func(line string) { lines = append(lines, line) })

	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindText, Reply: "# Title\n"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindText, Detail: "legacy detail"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindText, Reply: "body"})
	assert.Equal(t, "# Title\nlegacy detailbody", c.text())

	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindThinking, Detail: "reasoning delta"})
	assert.Empty(t, lines, "thinking deltas must not reach the activity line")

	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, Title: "Read", Detail: "down/rich-markdown.tsx\nextra"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, Title: "Read", Detail: "down/rich-markdown.tsx\nextra"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, Tool: "grep"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, Title: "glob"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolEnd, Title: "Read", Detail: "ok"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindActivity, Title: "  Planning  "})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindActivity, Title: "   "})
	c.add(canvasacp.PatchEvent{
		Kind: canvasacp.EventKindActivity, Title: "Step finished",
		Status: "finish", TokensIn: 10, TokensOut: 5,
	})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Step finished"})
	c.add(canvasacp.PatchEvent{
		Kind: canvasacp.EventKindActivity, Title: "Cancelled",
		Status: "cancelled", Detail: "user stopped",
	})

	assert.Equal(t, []string{
		"Reading down/rich-markdown.tsx",
		"Cancelled",
	}, lines, "only tool starts and cancellation notices reach the activity feed")
}

func TestWikiStreamCollectorTruncatesLongToolDetail(t *testing.T) {
	var lines []string
	c := newWikiStreamCollector(`C:\arbeit\fabrik`, func(line string) { lines = append(lines, line) })
	long := strings.Repeat("ä", 120)
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, Title: "Grep", Detail: long})

	require.Len(t, lines, 1)
	assert.Equal(t, "Grep "+strings.Repeat("ä", 80), lines[0])
}

func TestWikiStreamCollectorSeparatesTurnsSoTheH1StartsALine(t *testing.T) {
	c := newWikiStreamCollector(`C:\arbeit\fabrik`, nil)
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindText, Reply: "I'll read all the required source " +
		"files first, then write the page. Starting with the first batch."})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, Title: "read", Detail: `{"path":"a.go"}`})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolEnd, Title: "read"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindText, Reply: "First batch read. Continuing with the next batch."})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Step finished", Status: "finish"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindText,
		Reply: "# Architecture\n\n`fabrik` is built as two cooperating tiers"})
	c.add(canvasacp.PatchEvent{Kind: canvasacp.EventKindText, Reply: " of code."})

	got := c.text()
	assert.Contains(t, got, "\n\n# Architecture\n\n")
	assert.Contains(t, got, "first batch.\n\nFirst batch read.")
	assert.Contains(t, got, "tiers of code.", "deltas inside one turn stay glued")
	assert.NotContains(t, got, "\n\n\n")
	md := wiki.ExtractPageMarkdown(got, "Architecture")
	assert.True(t, strings.HasPrefix(md, "# Architecture\n"), md)
}

func TestWikiToolActivityLineIsReadable(t *testing.T) {
	root := `C:\arbeit\fabrik`
	line := func(title, detail string) string {
		return wikiToolActivityLine(root,
			canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, Title: title, Detail: detail})
	}
	// Real opencode detail: JSON with escaped Windows separators.
	assert.Equal(t, "Reading cli/canvasapi/acp_chat.go",
		line("read", `{"path":"C:\\arbeit\\fabrik\\cli\\canvasapi\\acp_chat.go"}`))
	assert.Equal(t, "Reading cli/a.go", line("Read", `{"filePath":"C:/arbeit/fabrik/cli/a.go"}`))
	assert.Equal(t, "Reading cli/a.go",
		line("read", `{"path":"c:\\ARBEIT\\fabrik\\cli\\a.go"}`), "root match ignores case")
	assert.Equal(t, `Searching "func Build"`,
		line("grep", `{"pattern":"func Build","path":"C:\\arbeit\\fabrik\\cli"}`))
	assert.Equal(t, "Bash go test ./...", line("bash", `{"command":"go test ./..."}`))
	assert.Equal(t, "Reading README.md", line("read", "README.md"))
	assert.Equal(t, "", line("", ""), "a tool start without detail is dropped")
	assert.Equal(t, "", line("fetch", ""))
	assert.Equal(t, "Thing "+`{"weird":1}`, line("thing", `{"weird":1}`))
}

// assertStyleContract checks the readability contract lines that the page and edit prompts share.
func assertStyleContract(t *testing.T, prompt string) {
	t.Helper()
	for _, want := range []string{
		"plain words and short sentences",
		"at most 35 words per sentence",
		"One idea per paragraph",
		"90 words",
		"Open each `##` section with one plain sentence",
		"3+ commands, options, files, routes or controls in a bullet list or a table",
		"Avoid em dashes (the checker allows at most 3",
		"`Sources:` line is exempt",
		"no marketing words",
		"no restating the heading",
		"Prefer \"you\"",
		"Mermaid only when it clarifies a flow",
	} {
		assert.Contains(t, strings.ToLower(prompt), strings.ToLower(want))
	}
}
