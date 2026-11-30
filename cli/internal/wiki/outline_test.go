package wiki

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

type outlineReply struct {
	plan *OutlinePlan
	err  error
}

// scriptedOutlineSynth answers PlanOutline from a script; the last reply repeats once the script runs out.
type scriptedOutlineSynth struct {
	replies  []outlineReply
	requests []OutlinePlanRequest
}

func (s *scriptedOutlineSynth) Name() string                   { return "acp:fake/scripted" }
func (s *scriptedOutlineSynth) Available(context.Context) bool { return true }
func (s *scriptedOutlineSynth) PlanOutline(_ context.Context, req OutlinePlanRequest) (*OutlinePlan, error) {
	s.requests = append(s.requests, req)
	i := len(s.requests) - 1
	if i >= len(s.replies) {
		i = len(s.replies) - 1
	}
	return s.replies[i].plan, s.replies[i].err
}
func (s *scriptedOutlineSynth) SynthesizePage(context.Context, PageSynthesisRequest) (string, error) {
	return "# Page\n\nBody.\n", nil
}
func (s *scriptedOutlineSynth) AnswerQuestion(context.Context, AskRequest) (string, error) {
	return "", nil
}

func validOutlinePlan(n int) *OutlinePlan {
	plan := &OutlinePlan{RepoSummary: "Planned"}
	plan.Pages = append(plan.Pages, PlannedPage{Slug: "index", Title: "Overview", Kind: "index",
		SourceFiles: []string{"README.md"}})
	for i := 1; i < n; i++ {
		plan.Pages = append(plan.Pages, PlannedPage{Slug: fmt.Sprintf("part-%d", i), Title: fmt.Sprintf("Part %d", i),
			SourceFiles: []string{"pkg/auth/service.go"}})
	}
	return plan
}

func TestValidateOutlineDropsUnknownFilesAndRepairsParents(t *testing.T) {
	known := map[string]bool{"a/x.go": true, "b/y.go": true}
	plan := &OutlinePlan{Pages: []PlannedPage{
		{Slug: "b", Title: "B", Summary: "s", SourceFiles: []string{"b/y.go", "ghost.go"}},
		{Slug: "a", ParentSlug: "ghost", Title: "A", SourceFiles: []string{"a/x.go"}},
		{Slug: "c", ParentSlug: "c", Title: "C", Kind: "bogus", SourceFiles: []string{"a/x.go"}},
		{Slug: "a", Title: "A again", SourceFiles: []string{"a/x.go"}},
		{Slug: "d", Title: "D", SourceFiles: []string{"nope.go"}},
		{Slug: "index", Title: "Overview", Kind: "index", SourceFiles: []string{"a/x.go"}},
	}}

	specs, issues := ValidateOutline(plan, mapKnown(known))

	var slugs []string
	for _, sp := range specs {
		slugs = append(slugs, sp.Slug)
	}
	assert.Equal(t, []string{"index", "b", "a", "c"}, slugs, "index moves first, duplicate and fileless pages drop")
	byslug := map[string]PageSpec{}
	for i, sp := range specs {
		assert.Equal(t, i, sp.Order)
		assert.Equal(t, sp.Slug+".md", sp.RelPath)
		byslug[sp.Slug] = sp
	}
	assert.Equal(t, []string{"b/y.go"}, byslug["b"].SourceFiles)
	assert.Equal(t, "", byslug["a"].ParentSlug, "unknown parent becomes top level")
	assert.Equal(t, "", byslug["c"].ParentSlug, "self parent becomes top level")
	assert.Equal(t, "topic", byslug["c"].Kind, "unknown kind becomes topic")

	joined := strings.Join(issues, "\n")
	assert.Contains(t, joined, "ghost.go")
	assert.Contains(t, joined, "duplicate")
	assert.Contains(t, joined, "nope.go")
	assert.Contains(t, joined, "ghost")
}

func TestValidateOutlineCapsDepthAndCount(t *testing.T) {
	known := map[string]bool{"f.go": true}
	plan := &OutlinePlan{Pages: []PlannedPage{
		{Slug: "a", Title: "A", SourceFiles: []string{"f.go"}},
		{Slug: "a/b", ParentSlug: "a", Title: "AB", SourceFiles: []string{"f.go"}},
		{Slug: "a/b/c", ParentSlug: "a/b", Title: "ABC", SourceFiles: []string{"f.go"}},
		{Slug: "x", ParentSlug: "a/b/c", Title: "X", SourceFiles: []string{"f.go"}},
	}}
	specs, issues := ValidateOutline(plan, mapKnown(known))
	byslug := map[string]PageSpec{}
	for _, sp := range specs {
		byslug[sp.Slug] = sp
	}
	assert.Equal(t, "a/b", byslug["a/b/c"].ParentSlug, "three levels are kept")
	assert.Equal(t, "", byslug["x"].ParentSlug, "a fourth level is flattened to top level")
	assert.Contains(t, strings.Join(issues, "\n"), "depth")

	var many []PlannedPage
	for i := 0; i < 60; i++ {
		many = append(many, PlannedPage{Slug: fmt.Sprintf("p%02d", i), Title: "P", SourceFiles: []string{"f.go"}})
	}
	capped, capIssues := ValidateOutline(&OutlinePlan{Pages: many}, mapKnown(known))
	assert.Len(t, capped, 45)
	assert.Contains(t, strings.Join(capIssues, "\n"), "45")
}

func TestValidateOutlineRenamesDuplicateTitles(t *testing.T) {
	known := map[string]bool{"f.go": true}
	plan := &OutlinePlan{Pages: []PlannedPage{
		{Slug: "index", Title: "Overview", Kind: "index", SourceFiles: []string{"f.go"}},
		{Slug: "gui", Title: "GUI", SourceFiles: []string{"f.go"}},
		{Slug: "gui/overview", ParentSlug: "gui", Title: "Overview", SourceFiles: []string{"f.go"}},
		{Slug: "cli", Title: "CLI", SourceFiles: []string{"f.go"}},
		{Slug: "cli/graph", ParentSlug: "cli", Title: "Graph", SourceFiles: []string{"f.go"}},
		{Slug: "gui/graph", ParentSlug: "gui", Title: "graph", SourceFiles: []string{"f.go"}},
		{Slug: "misc/a", Title: "Notes", SourceFiles: []string{"f.go"}},
		{Slug: "misc/b", Title: "NOTES", SourceFiles: []string{"f.go"}},
	}}
	specs, issues := ValidateOutline(plan, mapKnown(known))

	titles := map[string]string{}
	for _, sp := range specs {
		titles[sp.Slug] = sp.Title
	}
	assert.Equal(t, "Overview", titles["index"], "index keeps the reserved title")
	assert.Equal(t, "Overview (GUI)", titles["gui/overview"], "duplicate with a parent gets the parent title")
	assert.Equal(t, "Graph", titles["cli/graph"])
	assert.Equal(t, "graph (GUI)", titles["gui/graph"], "case-insensitive duplicate gets the parent title")
	assert.Equal(t, "Notes", titles["misc/a"])
	assert.Equal(t, "NOTES (2)", titles["misc/b"], "duplicate without a parent gets a numeric suffix")
	joined := strings.Join(issues, "\n")
	assert.Contains(t, joined, "Overview (GUI)")
	assert.Contains(t, joined, "NOTES (2)")
	seen := map[string]bool{}
	for _, sp := range specs {
		key := strings.ToLower(sp.Title)
		assert.False(t, seen[key], "title %q repeated", sp.Title)
		seen[key] = true
	}
}

func TestSanitizePlannedSlugAllowsThreeSegments(t *testing.T) {
	assert.Equal(t, "a/b/c", sanitizePlannedSlug("a/b/c/d"))
	assert.Equal(t, "cli/wiki-engine", sanitizePlannedSlug("CLI/Wiki Engine.md"))
}

func TestPlanOutlineRetriesOnceWithRepairHint(t *testing.T) {
	synth := &scriptedOutlineSynth{replies: []outlineReply{
		{err: fmt.Errorf("%w: invalid character 'o' in literal null", ErrOutlineParse)},
		{plan: validOutlinePlan(8)},
	}}
	known := map[string]bool{"README.md": true, "pkg/auth/service.go": true}

	out, err := planOutlineWithRepair(context.Background(), synth, OutlinePlanRequest{RepoName: "demo"}, mapKnown(known))
	require.NoError(t, err)
	require.Len(t, synth.requests, 2)
	assert.Empty(t, synth.requests[0].RepairHint)
	assert.Contains(t, synth.requests[1].RepairHint, "invalid character 'o'")
	assert.GreaterOrEqual(t, len(out.specs), MinOutlinePages)
}

func TestPlanOutlineDoesNotRetryTransportErrors(t *testing.T) {
	repo := setupTestRepo(t)
	synth := &scriptedOutlineSynth{replies: []outlineReply{
		{err: errors.New("provider transport timeout")},
	}}

	res, err := Build(context.Background(), nil, BuildOpts{RepoPath: repo, Mode: "ai"}, synth)
	require.NoError(t, err)
	assert.Len(t, synth.requests, 1, "transport errors must not trigger the repair retry")

	var warn string
	for _, w := range res.Warnings {
		if strings.Contains(w, "outline") {
			warn = w
		}
	}
	assert.Contains(t, warn, "outline")
	assert.Contains(t, warn, "provider transport timeout")

	facts, _, err := GatherFacts(context.Background(), repo)
	require.NoError(t, err)
	m, err := LoadManifest(ResolveOutDir(repo, ""))
	require.NoError(t, err)
	want := DefaultOutline(facts)
	require.Len(t, m.Pages, len(want))
	for i, sp := range want {
		assert.Equal(t, sp.Slug, m.Pages[i].Slug)
	}
}

func TestPlanOutlineRetriesWhenTooFewValidPages(t *testing.T) {
	synth := &scriptedOutlineSynth{replies: []outlineReply{
		{plan: validOutlinePlan(3)},
		{plan: validOutlinePlan(9)},
	}}
	known := map[string]bool{"README.md": true, "pkg/auth/service.go": true}

	_, err := planOutlineWithRepair(context.Background(), synth, OutlinePlanRequest{RepoName: "demo"}, mapKnown(known))
	require.NoError(t, err)
	require.Len(t, synth.requests, 2)
	assert.Contains(t, synth.requests[1].RepairHint, "Need at least 8 valid pages")
}

func TestBuildFallsBackToDefaultOutlineAfterFailedRepair(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	synth := &scriptedOutlineSynth{replies: []outlineReply{
		{err: fmt.Errorf("%w: nope", ErrOutlineParse)},
	}}

	res, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "ai"}, synth)
	require.NoError(t, err)
	require.Len(t, synth.requests, 2, "exactly one repair retry")

	var outlineWarn bool
	for _, w := range res.Warnings {
		if strings.Contains(w, "outline") {
			outlineWarn = true
		}
	}
	assert.True(t, outlineWarn, "warnings: %v", res.Warnings)

	facts, _, err := GatherFacts(ctx, repo)
	require.NoError(t, err)
	want := DefaultOutline(facts)
	m, err := LoadManifest(ResolveOutDir(repo, ""))
	require.NoError(t, err)
	require.Len(t, m.Pages, len(want))
	for i, sp := range want {
		assert.Equal(t, sp.Slug, m.Pages[i].Slug)
	}
}

func TestValidateOutlineSuffixUsesRenamedParentTitle(t *testing.T) {
	known := map[string]bool{"f.go": true}
	plan := &OutlinePlan{Pages: []PlannedPage{
		{Slug: "index", Title: "Overview", Kind: "index", SourceFiles: []string{"f.go"}},
		{Slug: "gui", Title: "GUI", SourceFiles: []string{"f.go"}},
		{Slug: "tools", Title: "GUI", SourceFiles: []string{"f.go"}},
		{Slug: "tools/gui-graph", ParentSlug: "tools", Title: "GUI", SourceFiles: []string{"f.go"}},
	}}
	specs, _ := ValidateOutline(plan, mapKnown(known))
	titles := map[string]string{}
	for _, sp := range specs {
		titles[sp.Slug] = sp.Title
	}
	assert.Equal(t, "GUI (2)", titles["tools"])
	assert.Equal(t, "GUI (GUI (2))", titles["tools/gui-graph"], "the suffix uses the parent's final title")
}

// mapKnown adapts a fixed file set to the predicate ValidateOutline takes.
func mapKnown(m map[string]bool) func(string) bool {
	return func(p string) bool { return m[p] }
}

func TestKnownOutlineFilesChecksTheDisk(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"README.md":                 "# R\n",
		"package.json":              "{}\n",
		"mise.toml":                 "[tools]\n",
		".fabrik/config.yaml":       "a: b\n",
		"cli/main.go":               "package main\n",
		"vendor/lib/x.go":           "package x\n",
		"node_modules/pkg/index.js": "x\n",
		"gui/frontend/dist/app.js":  "x\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(body), 0o644))
	}
	outside := filepath.Join(filepath.Dir(root), "outside-secret.txt")
	require.NoError(t, os.WriteFile(outside, []byte("x"), 0o644))
	t.Cleanup(func() { removeQuiet(outside) })

	facts := &RepoFacts{RepoRoot: root}
	facts.Graph.Files = append(facts.Graph.Files, graph.WikiFileRow{Path: "indexed/only/in/graph.go"})
	known := knownOutlineFiles(facts)

	for _, ok := range []string{
		"README.md", "package.json", "mise.toml", ".fabrik/config.yaml", "cli/main.go", `cli\main.go`,
	} {
		assert.True(t, known(ok), ok)
	}
	assert.True(t, known("indexed/only/in/graph.go"), "graph files are accepted without a stat")

	for _, bad := range []string{
		"", "cli", "cli/", "missing.go", "../outside-secret.txt", "cli/../../outside-secret.txt",
		"vendor/lib/x.go", "node_modules/pkg/index.js", "gui/frontend/dist/app.js", filepath.ToSlash(outside),
	} {
		assert.False(t, known(bad), "%q must be rejected", bad)
	}
	assert.False(t, knownOutlineFiles(nil)("README.md"))
}

func TestValidateOutlineKeepsRealFilesOutsideTheGraph(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md"), []byte("# R\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "mise.toml"), []byte("x\n"), 0o644))
	known := knownOutlineFiles(&RepoFacts{RepoRoot: root})

	specs, issues := ValidateOutline(&OutlinePlan{Pages: []PlannedPage{
		{Slug: "index", Title: "Overview", SourceFiles: []string{"README.md", "mise.toml"}},
		{Slug: "tooling", Title: "Tooling", SourceFiles: []string{"mise.toml", "ghost.go"}},
	}}, known)

	require.Len(t, specs, 2)
	assert.Equal(t, []string{"mise.toml"}, specs[1].SourceFiles)
	assert.Len(t, issues, 1)
	assert.Contains(t, issues[0], "ghost.go")
}
