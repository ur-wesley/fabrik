package wiki

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func setupTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Demo Project\n\n"+
		"A sample service that manages authentication workflows and billing routes.\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"demo-proj",`+
		`"version":"1.4.2","scripts":{"test":"bun test","build":"vite build"}}`), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pkg", "auth"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg", "auth", "service.go"), []byte(`package auth

// ValidateToken verifies incoming JWT tokens and refreshes sessions.
func ValidateToken(token string) bool {
	return checkSignature(token)
}

func checkSignature(token string) bool {
	return len(token) > 0
}
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.23\n"), 0o644))

	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	if exec.CommandContext(context.Background(), "git", "--version").Run() == nil {
		runGit := func(args ...string) {
			c := exec.CommandContext(context.Background(), "git", args...)
			c.Dir = dir
			require.NoError(t, c.Run())
		}
		runGit("init")
		runGit("config", "user.email", "test@example.com")
		runGit("config", "user.name", "Test")
		runGit("add", ".")
		runGit("commit", "-m", "init")
	}

	db, err := graph.Open(context.Background(), dir)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	require.NoError(t, db.Close())

	return dir
}

type fakeSynth struct {
	plan      *OutlinePlan
	failSlugs map[string]bool
	slugCalls map[string]int
	name      string
	planCalls int
	calls     int
	mu        sync.Mutex
	available bool
}

func (f *fakeSynth) Name() string {
	if f.name != "" {
		return f.name
	}
	return "acp:fake/test-model"
}
func (f *fakeSynth) Available(context.Context) bool {
	return f.available
}
func (f *fakeSynth) PlanOutline(_ context.Context, req OutlinePlanRequest) (*OutlinePlan, error) {
	f.planCalls++
	if f.plan != nil {
		return f.plan, nil
	}
	return nil, nil
}
func (f *fakeSynth) SynthesizePage(_ context.Context, req PageSynthesisRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.slugCalls == nil {
		f.slugCalls = map[string]int{}
	}
	f.slugCalls[req.Page.Slug]++
	if f.failSlugs[req.Page.Slug] {
		return "", fmt.Errorf("synthetic failure for %s", req.Page.Slug)
	}
	return "---\nversion: hallucinated\n---\n\n# " + req.Page.Title + "\n\nAI enriched overview for " +
		req.Page.Slug + ".\n\n" + goodPageBody(req.Page.Title, "pkg/auth/service.go"), nil
}
func (f *fakeSynth) AnswerQuestion(_ context.Context, req AskRequest) (string, error) {
	return "AI Answer for: " + req.Question, nil
}

// goodPageBody returns page prose that clears the AI page quality gate (minAcceptableWords words and
// minValidCitations valid citations) with a margin. citePath must exist in the test repo with at least 9 lines.
func goodPageBody(title, citePath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The %s page covers how the service behaves in practice.\n\n", title)
	for i := 0; i < minAcceptableWords/12+10; i++ {
		b.WriteString("This section explains how the service validates tokens and refreshes sessions " +
			"for callers in the repository.")
		if i%3 == 2 {
			b.WriteString("\n\n")
		} else {
			b.WriteString(" ")
		}
	}
	fmt.Fprintf(&b, "\n\nDetails are in [service.go](%s#L3-L9), `%s:1-4` and `%s:2`.\n", citePath, citePath, citePath)
	return b.String()
}

func TestBuildDeterministicAndProvenanceAndSiteAndFuzzySearch(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	addAuthSubsystemFiles(t, repo)

	res, err := Build(ctx, nil, BuildOpts{
		RepoPath: repo,
		Mode:     "deterministic",
		Site:     true,
		SiteSet:  true,
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, "deterministic", res.ModeUsed)
	assert.GreaterOrEqual(t, res.PagesTotal, 4)
	assert.Equal(t, res.PagesTotal, res.PagesWritten)
	assert.Greater(t, res.Capabilities, 0)
	assert.Greater(t, res.IndexedChunks, 0)
	assert.Equal(t, "v1.4.2", res.Provenance.Version)
	assert.NotEmpty(t, res.Provenance.GeneratedAt)

	// Verify machine outputs exist
	llmsRaw, err := os.ReadFile(filepath.Join(res.OutDir, "llms.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(llmsRaw), "v1.4.2")
	assert.Contains(t, string(llmsRaw), "bun run test")

	_, err = os.Stat(filepath.Join(res.OutDir, "llms-full.txt"))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(res.OutDir, "manifest.json"))
	require.NoError(t, err)

	// Verify GitBook static site bundle & search-index.json
	indexHTML, err := os.ReadFile(filepath.Join(res.SiteDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexHTML), "Search wiki (fuzzy)")
	assert.Contains(t, string(indexHTML), "v1.4.2")

	searchIdxRaw, err := os.ReadFile(filepath.Join(res.SiteDir, "search-index.json"))
	require.NoError(t, err)
	var staticEntries []StaticSearchEntry
	require.NoError(t, json.Unmarshal(searchIdxRaw, &staticEntries))
	assert.NotEmpty(t, staticEntries)

	// Status should be fresh (not stale) immediately after build
	st, err := CheckStatus(ctx, nil, repo, "")
	require.NoError(t, err)
	assert.True(t, st.Exists)
	assert.False(t, st.Stale)
	assert.True(t, st.SiteExists)

	// FTS5 search exact/stemming
	sr, err := Search(ctx, repo, "", "ValidateToken", 10)
	require.NoError(t, err)
	assert.NotEmpty(t, sr.Hits)

	// Fuzzy typo search ("authentcation" -> matches "authentication")
	fuzzyRes, err := Search(ctx, repo, "", "authentcation", 10)
	require.NoError(t, err)
	assert.NotEmpty(t, fuzzyRes.Hits)

	// Incremental rebuild with no changes should skip all pages
	res2, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "deterministic"}, nil)
	require.NoError(t, err)
	assert.Equal(t, 0, res2.PagesWritten)
	assert.Equal(t, res2.PagesTotal, res2.PagesSkipped)

	// Mutate source file -> CheckStatus must flag stale
	require.NoError(t, os.WriteFile(filepath.Join(repo, "pkg", "auth", "service.go"), []byte(`package auth
func ValidateToken(token string) bool { return len(token) > 3 }
`), 0o644))
	st2, err := CheckStatus(ctx, nil, repo, "")
	require.NoError(t, err)
	assert.True(t, st2.Stale)
	assert.Contains(t, st2.StaleFiles, "pkg/auth/service.go")

	// HTTP server routes work cleanly
	handler, _, err := NewSiteHandler(ServeOpts{RepoPath: repo})
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(),
		http.MethodGet, "/api/search?q=authentcation", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"hits"`)

	recAsk := httptest.NewRecorder()
	reqAsk := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/ask",
		strings.NewReader(`{"question":"How does ValidateToken work?"}`))
	reqAsk.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recAsk, reqAsk)
	assert.Equal(t, http.StatusOK, recAsk.Code)
	assert.Contains(t, recAsk.Body.String(), "ValidateToken")
}

func TestAIModeStampsAuthoritativeProvenanceAndIncrementallySkips(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	synth := &fakeSynth{available: true, plan: outlineTestPlan()}

	var stages []string
	res, err := Build(ctx, nil, BuildOpts{
		RunID:    "run-1",
		RepoPath: repo,
		Mode:     "ai",
		Site:     true,
		SiteSet:  true,
		Progress: func(ev BuildProgressEvent) {
			stages = append(stages, ev.Stage)
		},
	}, synth)
	require.NoError(t, err)
	assert.Equal(t, "ai", res.ModeUsed)
	assert.Equal(t, 1, synth.planCalls)
	assert.Equal(t, res.PagesTotal, synth.calls)
	assert.Contains(t, stages, "graph")
	assert.Contains(t, stages, "planning")
	assert.Contains(t, stages, "writing")
	assert.Contains(t, stages, "done")

	page, err := ReadPage(ctx, nil, repo, "", "auth-deep-dive")
	require.NoError(t, err)
	assert.Contains(t, page.Markdown, "version: v1.4.2")
	assert.NotContains(t, page.Markdown, "hallucinated")
	assert.Contains(t, page.Body, "AI enriched overview for auth-deep-dive")
	assert.Equal(t, []string{"pkg/auth/service.go"}, page.SourceFiles)

	// Verify hierarchical child nav class in exported GitBook HTML
	htmlBytes, err := os.ReadFile(filepath.Join(res.SiteDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(htmlBytes), `<details`)

	// Switching models must not rewrite pages whose sources did not change.
	synth2 := &fakeSynth{name: "acp:fake/stronger-model", available: true, plan: synth.plan}
	res2, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "ai"}, synth2)
	require.NoError(t, err)
	assert.Equal(t, 0, synth2.calls)
	assert.Equal(t, 0, res2.PagesWritten)
	assert.Equal(t, res2.PagesTotal, res2.PagesSkipped)
}

func outlineTestPlan() *OutlinePlan {
	return &OutlinePlan{
		RepoSummary: "Planned summary for demo repo",
		Pages: []PlannedPage{
			{Slug: "index", Title: "Demo Overview", Kind: "index", Summary: "Home", SourceFiles: []string{"README.md"}},
			{Slug: "architecture", Title: "Architecture", Kind: "architecture", Summary: "System design",
				SourceFiles: []string{"pkg/auth/service.go"}},
			{Slug: "auth-deep-dive", ParentSlug: "architecture", Title: "Auth Deep Dive", Kind: "topic",
				Summary: "JWT validation", SourceFiles: []string{"pkg/auth/service.go"},
				FocusQuestions: []string{"How are tokens verified?"}},
			{Slug: "auth-tokens", ParentSlug: "architecture", Title: "Auth Tokens", Kind: "topic",
				Summary: "Token lifecycle", SourceFiles: []string{"pkg/auth/service.go"}},
			{Slug: "auth-sessions", ParentSlug: "architecture", Title: "Auth Sessions", Kind: "topic",
				Summary: "Session refresh", SourceFiles: []string{"pkg/auth/service.go"}},
			{Slug: "billing", Title: "Billing", Kind: "section", Summary: "Billing routes", SourceFiles: []string{"README.md"}},
			{Slug: "routes", Title: "Routes", Kind: "topic", Summary: "HTTP routes", SourceFiles: []string{"README.md"}},
			{Slug: "development", Title: "Development", Kind: "development", Summary: "Build and test",
				SourceFiles: []string{"package.json"}},
		},
	}
}

func findPageRecord(t *testing.T, m Manifest, slug string) PageRecord {
	t.Helper()
	for _, p := range m.Pages {
		if p.Slug == slug {
			return p
		}
	}
	t.Fatalf("manifest has no page %q", slug)
	return PageRecord{}
}

func TestFallbackPagesAreNotCachedAsAI(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	synth := &fakeSynth{available: true, plan: outlineTestPlan(), failSlugs: map[string]bool{"auth-deep-dive": true}}

	_, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "ai"}, synth)
	require.NoError(t, err)
	m, err := LoadManifest(ResolveOutDir(repo, ""))
	require.NoError(t, err)
	assert.Equal(t, "deterministic", findPageRecord(t, m, "auth-deep-dive").Generator,
		"failed AI page must be stamped with the fallback generator")
	assert.Equal(t, synth.Name(), findPageRecord(t, m, "index").Generator)

	// Second AI build: the failed page must be re-synthesized, the healthy pages must stay cached.
	synth.slugCalls = map[string]int{}
	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "ai"}, synth)
	require.NoError(t, err)
	assert.Equal(t, 1, synth.slugCalls["auth-deep-dive"])
	for slug, n := range synth.slugCalls {
		if slug != "auth-deep-dive" {
			assert.Zero(t, n, "healthy page %s should have been served from cache", slug)
		}
	}
}

func TestProgressEmitsOutlineAndPerPageStatus(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	synth := &fakeSynth{available: true, plan: outlineTestPlan(), failSlugs: map[string]bool{"auth-deep-dive": true}}

	var mu sync.Mutex
	var events []BuildProgressEvent
	collect := func(ev BuildProgressEvent) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, ev)
	}
	res, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "ai", Progress: collect}, synth)
	require.NoError(t, err)
	m, err := LoadManifest(ResolveOutDir(repo, ""))
	require.NoError(t, err)

	var outlines []BuildProgressEvent
	var done BuildProgressEvent
	statuses := map[string]string{}
	var failedWarning string
	for _, ev := range events {
		switch ev.Stage {
		case "outline":
			outlines = append(outlines, ev)
		case "done":
			done = ev
		}
		switch ev.PageStatus {
		case "done", "cached", "failed":
			statuses[ev.CurrentSlug] = ev.PageStatus
			if ev.PageStatus == "failed" {
				failedWarning = ev.Warning
			}
		}
	}

	require.Len(t, outlines, 1)
	assert.Len(t, outlines[0].Pages, len(m.Pages))
	for _, p := range m.Pages {
		assert.Contains(t, []string{"done", "cached", "failed"}, statuses[p.Slug], "page %s needs a terminal status", p.Slug)
	}
	assert.Equal(t, "failed", statuses["auth-deep-dive"])
	assert.Contains(t, failedWarning, "auth-deep-dive")
	assert.Equal(t, "done", done.Stage)
	assert.Equal(t, res.PagesTotal, done.PagesWritten+done.PagesCached+done.PagesFailed)
	assert.Equal(t, 1, done.PagesFailed)
	assert.Equal(t, 1, res.PagesFailed)

	// Rebuild with the same failing synth: healthy pages report cached, the failed one stays failed.
	events = nil
	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "ai", Progress: collect}, synth)
	require.NoError(t, err)
	statuses = map[string]string{}
	for _, ev := range events {
		if ev.Stage == "done" {
			done = ev
		}
		if ev.PageStatus != "" {
			statuses[ev.CurrentSlug] = ev.PageStatus
		}
	}
	assert.Equal(t, "failed", statuses["auth-deep-dive"])
	assert.Equal(t, res.PagesTotal-1, done.PagesCached)
	assert.Equal(t, 1, done.PagesFailed)
	assert.Equal(t, res.PagesTotal, done.PagesWritten+done.PagesCached+done.PagesFailed)
}

func TestArchitectureMermaidCapsAndUTF8AndStalenessIgnoresGenerated(t *testing.T) {
	var modules []ModuleSummary
	edges := make([]graph.Edge, 0, 25)
	var syms []graph.Node
	for i := 1; i <= 18; i++ {
		id := "sym-" + string(rune('a'+i-1))
		syms = append(syms, graph.Node{ID: id, Name: "Sym" + string(rune('A'+i-1)), Community: i, Path: "pkg/mod/file.go"})
		modules = append(modules, ModuleSummary{
			Community: graph.WikiCommunityRow{ID: i, Label: "mod/long-name-with-unicode-äöüß-extra-" + string(rune('a'+i-1))},
			Slug:      "mod-" + string(rune('a'+i-1)),
			Title:     `gui\mod\unicode-äöüß-segment-number-` + string(rune('a'+i-1)),
			Files:     []string{"pkg/mod/file.go"},
			Symbols:   []graph.Node{{ID: id, Name: "Sym"}},
		})
		if i > 1 {
			edges = append(edges, graph.Edge{Src: "sym-a", Dst: id, Kind: "calls"})
		}
	}
	facts := &RepoFacts{
		RepoName:   "demo",
		Modules:    modules,
		SymbolByID: map[string]graph.Node{},
		Graph:      graph.WikiGraphData{Edges: edges, Symbols: syms},
	}
	for _, s := range syms {
		facts.SymbolByID[s.ID] = s
	}

	diagram := facts.ArchitectureMermaid()
	assert.True(t, strings.HasPrefix(diagram, "flowchart TB\n"))
	assert.Contains(t, diagram, `c_other["other (6 modules)<br/>6 symbols"]`)
	assert.NotContains(t, diagram, `\`)

	label := mermaidLabel("gui/frontend/src/features/ümlaut-long-module-name")
	assert.LessOrEqual(t, len([]rune(label)), maxMermaidLabelRunes)

	// Staleness ignores generated paths
	assert.True(t, IsGeneratedPath("gui/frontend/bindings/models.ts"))
	assert.True(t, IsGeneratedPath(`gui\frontend\dist\app.js`))
	assert.True(t, IsGeneratedPath("cli/go.sum"))
	assert.False(t, IsGeneratedPath("README.md"))
	assert.False(t, IsGeneratedPath(".fabrik/config.yaml"))
}

func TestQuickBuildPagesAreReadable(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	addAuthSubsystemFiles(t, repo)

	res, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	readPage := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(res.OutDir, filepath.FromSlash(rel)))
		require.NoError(t, err, rel)
		return StripFrontmatterAndBanner(string(raw))
	}

	// Overview: README prose first (after the H1), stats only as the final section.
	index := readPage("index.md")
	rest := strings.TrimLeft(strings.SplitN(index, "\n", 2)[1], "\n")
	assert.True(t, strings.HasPrefix(rest, "A sample service"), "overview must open with README prose, got %q", rest)
	assert.Contains(t, index, "## What's in this wiki")
	heads := ExtractHeadings(index)
	require.NotEmpty(t, heads)
	assert.Equal(t, 2, heads[len(heads)-1].Level)
	assert.Equal(t, "Repository statistics", heads[len(heads)-1].Title)

	// Subsystem: intro, key components table with path:line links, no ranking jargon.
	sub := readPage("pkg/auth.md")
	assert.Contains(t, sub, "## Key components")
	assert.Regexp(t, `\[pkg/auth/service\.go:\d+\]\(pkg/auth/service\.go#L\d+\)`, sub)

	// Getting started and development are distinct pages.
	gs := readPage("getting-started.md")
	assert.Regexp(t, `(?m)^1\. `, gs)
	assert.Contains(t, readPage("development.md"), "Script: build")
	assert.NotEqual(t, gs, readPage("development.md"))

	// No PageRank or cohesion numbers anywhere in prose pages.
	require.NoError(t, filepath.WalkDir(res.OutDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".md" {
			return err
		}
		raw, err := os.ReadFile(p)
		require.NoError(t, err)
		lower := strings.ToLower(string(raw))
		assert.NotContains(t, lower, "pagerank", p)
		assert.NotContains(t, lower, "cohesion", p)
		return nil
	}))
}

// addAuthSubsystemFiles gives pkg/auth three files so it survives subsystem merging (a lone
// one-file dir folds into the root, which no longer gets its own page), then re-indexes the graph.
func addAuthSubsystemFiles(t *testing.T, repo string) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, os.WriteFile(filepath.Join(repo, "pkg", "auth", "token.go"), []byte(
		"package auth\n\n// IssueToken signs a new bearer token for the user.\nfunc IssueToken(user string) string {\n"+
			"\treturn \"tok-\" + user\n}\n"),
		0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "pkg", "auth", "session.go"), []byte(
		"package auth\n\n// RefreshSession extends an existing session lifetime.\nfunc RefreshSession(id string) bool {\n"+
			"\treturn id != \"\"\n}\n"),
		0o644))
	db, err := graph.Open(ctx, repo)
	require.NoError(t, err)
	_, err = db.Build(ctx)
	require.NoError(t, err)
	require.NoError(t, db.Close())
}

func TestQuickPagesFixRoundHelpers(t *testing.T) {
	// Toolchain is detected from nested manifests in the indexed file list, not only root key files.
	facts := &RepoFacts{Graph: graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "cli/go.mod", Lang: "go"},
		{Path: "gui/frontend/package.json", Lang: "json"},
	}}}
	body := RenderDeterministicPage(facts, PageSpec{Kind: "getting-started", Title: "Getting Started"}, Provenance{})
	assert.Contains(t, body, "**Toolchain:** Go, Node.js (npm/bun)")

	// Link targets escape spaces and closing parens; forward slashes are kept.
	assert.Equal(t, "[docs/my file (v2).md:3](docs/my%20file%20(v2%29.md#L3)", codeLink("docs/my file (v2).md", 3))

	// Hints match whole words only: "run" is not "rerun" or "runner".
	caps := []Capability{
		{Name: "Script: rerun", Category: "task"},
		{Name: "Script: runner", Category: "task"},
		{Name: "Script: test", Category: "task"},
		{Name: "Script: run", Category: "task"},
	}
	cmds := quickStartCommands(caps)
	require.NotEmpty(t, cmds)
	assert.Equal(t, "Script: run", cmds[0].Name)
	assert.False(t, hasHintWord("Script: rerun"))
	assert.False(t, hasHintWord("Script: runner"))
	assert.True(t, hasHintWord("Mise task: dev"))
}
