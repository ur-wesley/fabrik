package wiki

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

// incSynth is a fake synthesizer for update-mode tests. It tells full writes from edits (CurrentBody set)
// and records every request.
type incSynth struct {
	name        string
	plan        *OutlinePlan
	extendPlan  *OutlinePlan
	garbageEdit map[string]bool // slugs whose edit answer is unusable

	mu         sync.Mutex
	planCalls  int
	uncovered  [][]Subsystem
	writeCalls int
	editCalls  int
	writeSlugs []string
	edits      []PageSynthesisRequest
}

func (f *incSynth) Name() string {
	if f.name != "" {
		return f.name
	}
	return "acp:fake/test-model"
}
func (f *incSynth) Available(context.Context) bool { return true }
func (f *incSynth) PlanOutline(_ context.Context, req OutlinePlanRequest) (*OutlinePlan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.planCalls++
	if len(req.Uncovered) > 0 {
		f.uncovered = append(f.uncovered, req.Uncovered)
		if f.extendPlan == nil {
			return nil, fmt.Errorf("no extension plan")
		}
		return f.extendPlan, nil
	}
	return f.plan, nil
}
func (f *incSynth) SynthesizePage(_ context.Context, req PageSynthesisRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if req.CurrentBody != "" {
		f.editCalls++
		f.edits = append(f.edits, req)
		if f.garbageEdit[req.Page.Slug] {
			return "sorry, no.", nil
		}
		return strings.TrimRight(req.CurrentBody, "\n") + "\n\nA short note about the latest change.\n", nil
	}
	f.writeCalls++
	f.writeSlugs = append(f.writeSlugs, req.Page.Slug)
	return "# " + req.Page.Title + "\n\nAI enriched overview for " + req.Page.Slug + ".\n\n" + goodPageBody(req.Page.Title, req.Page.SourceFiles[0]), nil
}
func (f *incSynth) AnswerQuestion(context.Context, AskRequest) (string, error) { return "", nil }

func (f *incSynth) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.planCalls, f.writeCalls, f.editCalls = 0, 0, 0
	f.writeSlugs, f.edits, f.uncovered = nil, nil, nil
}

var incSlugs = []string{"index", "architecture", "alpha", "beta", "gamma", "delta", "epsilon", "development"}

func incFile(i int) string { return fmt.Sprintf("pkg/core/f%d.go", i) }

// incRepo is a test repo with eight 14-line source files, one per planned page.
func incRepo(t *testing.T) string {
	t.Helper()
	repo := setupTestRepo(t)
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "pkg", "core"), 0o755))
	for i := range incSlugs {
		writeIncFile(t, repo, i, nil)
	}
	return repo
}

func incLines(i int) []string {
	lines := []string{"package core"}
	for j := 2; j <= 14; j++ {
		lines = append(lines, fmt.Sprintf("// f%d line %d", i, j))
	}
	return lines
}

func writeIncFile(t *testing.T, repo string, i int, mutate func([]string) []string) {
	t.Helper()
	lines := incLines(i)
	if mutate != nil {
		lines = mutate(lines)
	}
	require.NoError(t, os.WriteFile(filepath.Join(repo, filepath.FromSlash(incFile(i))), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

func editLine5(lines []string) []string {
	out := append([]string(nil), lines...)
	out[4] = "// CHANGED line five"
	return out
}

func prependTwo(lines []string) []string {
	return append([]string{"// header one", "// header two"}, lines...)
}

func incPlan() *OutlinePlan {
	titles := map[string]string{"index": "Overview", "architecture": "Architecture", "alpha": "Alpha", "beta": "Beta", "gamma": "Gamma", "delta": "Delta", "epsilon": "Epsilon", "development": "Development"}
	kinds := map[string]string{"index": "index", "architecture": "architecture", "development": "development"}
	var pages []PlannedPage
	for i, s := range incSlugs {
		k := kinds[s]
		if k == "" {
			k = "topic"
		}
		p := PlannedPage{Slug: s, Title: titles[s], Kind: k, Summary: "About " + s, SourceFiles: []string{incFile(i)}}
		if s == "alpha" || s == "beta" {
			p.ParentSlug = "architecture"
		}
		pages = append(pages, p)
	}
	return &OutlinePlan{RepoSummary: "Incremental demo", Pages: pages}
}

type incRun struct {
	res    BuildResult
	events []BuildProgressEvent
}

func (r incRun) status(slug string) string {
	st := ""
	for _, ev := range r.events {
		if ev.CurrentSlug == slug && ev.PageStatus != "" && ev.PageStatus != "writing" {
			st = ev.PageStatus
		}
	}
	return st
}

func (r incRun) done() BuildProgressEvent {
	for _, ev := range r.events {
		if ev.Stage == "done" {
			return ev
		}
	}
	return BuildProgressEvent{}
}

func runBuild(t *testing.T, repo, mode string, synth Synthesizer, mut func(*BuildOpts)) incRun {
	t.Helper()
	var mu sync.Mutex
	var events []BuildProgressEvent
	opts := BuildOpts{RepoPath: repo, Mode: mode, Progress: func(ev BuildProgressEvent) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, ev)
	}}
	if mut != nil {
		mut(&opts)
	}
	res, err := Build(context.Background(), nil, opts, synth)
	require.NoError(t, err)
	return incRun{res: res, events: events}
}

func readPageFile(t *testing.T, repo, slug string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(ResolveOutDir(repo, ""), slug+".md"))
	require.NoError(t, err)
	return string(raw)
}

func manifestOf(t *testing.T, repo string) Manifest {
	t.Helper()
	m, err := LoadManifest(ResolveOutDir(repo, ""))
	require.NoError(t, err)
	return m
}

func firstAIBuild(t *testing.T) (string, *incSynth) {
	t.Helper()
	repo := incRepo(t)
	synth := &incSynth{plan: incPlan()}
	r := runBuild(t, repo, "ai", synth, nil)
	require.Equal(t, len(incSlugs), r.res.PagesTotal)
	require.Equal(t, len(incSlugs), r.res.PagesWritten)
	synth.reset()
	return repo, synth
}

func TestUpdateBuildReusesOutline(t *testing.T) {
	repo, synth := firstAIBuild(t)
	before := manifestOf(t, repo)
	r := runBuild(t, repo, "ai", synth, nil)
	assert.Zero(t, synth.planCalls)
	assert.Zero(t, synth.writeCalls+synth.editCalls)
	after := manifestOf(t, repo)
	require.Len(t, after.Pages, len(before.Pages))
	for i := range before.Pages {
		assert.Equal(t, before.Pages[i].Slug, after.Pages[i].Slug)
		assert.Equal(t, before.Pages[i].Path, after.Pages[i].Path)
		assert.Equal(t, before.Pages[i].ParentSlug, after.Pages[i].ParentSlug)
	}
	assert.Equal(t, len(incSlugs), r.res.PagesSkipped)
	assert.Zero(t, r.res.PagesWritten)
}

func TestUpdateBuildEditsOnlyAffectedPage(t *testing.T) {
	repo, synth := firstAIBuild(t)
	writeIncFile(t, repo, 2, editLine5) // alpha
	r := runBuild(t, repo, "ai", synth, nil)
	require.Equal(t, 1, synth.editCalls)
	assert.Zero(t, synth.writeCalls)
	assert.Equal(t, "alpha", synth.edits[0].Page.Slug)
	require.NotEmpty(t, synth.edits[0].Changes)
	assert.Equal(t, incFile(2), synth.edits[0].Changes[0].Path)
	assert.NotEmpty(t, synth.edits[0].Changes[0].Diff)
	assert.Contains(t, synth.edits[0].CurrentBody, "AI enriched overview for alpha")
	for _, s := range incSlugs {
		want := "cached"
		if s == "alpha" {
			want = "updated"
		}
		assert.Equal(t, want, r.status(s), s)
	}
	assert.Contains(t, readPageFile(t, repo, "alpha"), "A short note about the latest change.")
	// Counters agree between the done event and the result.
	d := r.done()
	assert.Equal(t, 1, r.res.PagesUpdated)
	assert.Equal(t, r.res.PagesUpdated, d.PagesUpdated)
	assert.Equal(t, r.res.PagesReanchored, d.PagesReanchored)
	assert.Equal(t, r.res.PagesKept, d.PagesKept)
	assert.Equal(t, r.res.PagesWritten, d.PagesWritten)
	assert.Equal(t, r.res.PagesSkipped, d.PagesCached)
	assert.Equal(t, len(incSlugs)-1, r.res.PagesSkipped)
	m := manifestOf(t, repo)
	assert.Equal(t, BodyHash(readPageFile(t, repo, "alpha")), findPageRecord(t, m, "alpha").BodyHash)
	// The activity text of an edited page.
	var acts []string
	for _, ev := range r.events {
		if ev.CurrentSlug == "alpha" {
			acts = append(acts, ev.Activity)
		}
	}
	assert.Contains(t, acts, "Updating Alpha…")
	assert.Contains(t, acts, "Updated")
}

func TestUpdateBuildReanchorsWithoutAI(t *testing.T) {
	repo, synth := firstAIBuild(t)
	writeIncFile(t, repo, 2, prependTwo)
	r := runBuild(t, repo, "ai", synth, nil)
	assert.Zero(t, synth.writeCalls+synth.editCalls)
	assert.Equal(t, "reanchored", r.status("alpha"))
	assert.Equal(t, 1, r.res.PagesReanchored)
	assert.Equal(t, 1, r.done().PagesReanchored)
	page := readPageFile(t, repo, "alpha")
	assert.Contains(t, page, incFile(2)+":3-6")
	assert.Contains(t, page, incFile(2)+"#L5-L11")
	assert.Contains(t, page, "AI enriched overview for alpha")
	rec := findPageRecord(t, manifestOf(t, repo), "alpha")
	assert.Equal(t, BodyHash(page), rec.BodyHash)
	assert.False(t, rec.Stale)
	// Another update with no new changes is a pure cache hit.
	runBuild(t, repo, "ai", synth, nil)
	assert.Zero(t, synth.writeCalls+synth.editCalls)
}

func TestUpdateBuildKeepsPageWhenEditFails(t *testing.T) {
	repo, synth := firstAIBuild(t)
	synth.garbageEdit = map[string]bool{"alpha": true}
	prevRaw := readPageFile(t, repo, "alpha")
	prevRec := findPageRecord(t, manifestOf(t, repo), "alpha")
	prev := StripFrontmatterAndBanner(readPageFile(t, repo, "alpha"))
	writeIncFile(t, repo, 2, editLine5)
	r := runBuild(t, repo, "ai", synth, nil)
	assert.Equal(t, "kept", r.status("alpha"))
	assert.Equal(t, 1, r.res.PagesKept)
	assert.Equal(t, 1, r.done().PagesKept)
	assert.Zero(t, synth.writeCalls)
	assert.Equal(t, strings.TrimSpace(prev), strings.TrimSpace(StripFrontmatterAndBanner(readPageFile(t, repo, "alpha"))))
	var warned bool
	for _, w := range r.res.Warnings {
		if strings.HasPrefix(w, "Alpha: update failed, kept previous version (") {
			warned = true
		}
	}
	assert.True(t, warned, "warnings: %v", r.res.Warnings)
	var activity string
	for _, ev := range r.events {
		if ev.CurrentSlug == "alpha" && ev.PageStatus == "kept" {
			activity = ev.Activity
		}
	}
	assert.Equal(t, "Kept previous version", activity)
	// A kept page keeps its previous bytes and hashes, so the next update retries the same edit.
	assert.Equal(t, prevRaw, readPageFile(t, repo, "alpha"))
	rec := findPageRecord(t, manifestOf(t, repo), "alpha")
	assert.Equal(t, prevRec.SourceHashes, rec.SourceHashes)
	assert.Equal(t, prevRec.BodyHash, rec.BodyHash)
	assert.True(t, rec.Stale)
	require.Len(t, rec.StaleReasons, 1)
	assert.True(t, strings.HasPrefix(rec.StaleReasons[0], "update failed: "), rec.StaleReasons[0])
	st, err := CheckStatus(context.Background(), nil, repo, "")
	require.NoError(t, err)
	var alphaStale bool
	for _, p := range st.Pages {
		if p.Slug == "alpha" {
			alphaStale = p.Stale
		}
	}
	assert.True(t, alphaStale, "CheckStatus must report the kept page as stale")
	firstChanges := synth.edits[0].Changes
	synth.reset()
	r2 := runBuild(t, repo, "ai", synth, nil)
	assert.Equal(t, "kept", r2.status("alpha"))
	require.NotZero(t, synth.editCalls)
	assert.Equal(t, firstChanges, synth.edits[0].Changes)
}

func TestUpdateBuildRespectsHandEdits(t *testing.T) {
	repo, synth := firstAIBuild(t)
	pagePath := filepath.Join(ResolveOutDir(repo, ""), "alpha.md")
	raw := readPageFile(t, repo, "alpha")
	require.NoError(t, os.WriteFile(pagePath, []byte(raw+"\nMy own hand-written paragraph about alpha.\n"), 0o644))
	// Hand edit alone, sources unchanged: untouched.
	r := runBuild(t, repo, "ai", synth, nil)
	assert.Zero(t, synth.writeCalls+synth.editCalls)
	assert.Equal(t, "cached", r.status("alpha"))
	// Now the sources change as well.
	writeIncFile(t, repo, 2, editLine5)
	runBuild(t, repo, "ai", synth, nil)
	assert.Zero(t, synth.writeCalls)
	require.Equal(t, 1, synth.editCalls)
	assert.Contains(t, synth.edits[0].CurrentBody, "My own hand-written paragraph about alpha.")
	assert.Contains(t, readPageFile(t, repo, "alpha"), "My own hand-written paragraph about alpha.")
}

func TestUpdateBuildWithoutSnapshotsUsesRereadEdit(t *testing.T) {
	repo, synth := firstAIBuild(t)
	require.NoError(t, os.RemoveAll(filepath.Join(ResolveOutDir(repo, ""), ".sources")))
	writeIncFile(t, repo, 2, editLine5)
	r := runBuild(t, repo, "ai", synth, nil)
	assert.Zero(t, synth.writeCalls)
	require.Equal(t, 1, synth.editCalls)
	require.NotEmpty(t, synth.edits[0].Changes)
	assert.Equal(t, incFile(2), synth.edits[0].Changes[0].Path)
	assert.Empty(t, synth.edits[0].Changes[0].Diff)
	assert.Equal(t, "updated", r.status("alpha"))
	// Snapshots are written again after the build.
	_, ok := SnapshotPath(ResolveOutDir(repo, ""), HashFile(repo, incFile(2)))
	assert.True(t, ok)
}

func TestUpdateBuildExtendsOutlineForUncoveredSubsystem(t *testing.T) {
	repo, synth := firstAIBuild(t)
	before := manifestOf(t, repo)
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "pkg", "billing"), 0o755))
	var files []string
	for _, n := range []string{"invoice", "ledger", "payment"} {
		rel := "pkg/billing/" + n + ".go"
		files = append(files, rel)
		var b strings.Builder
		b.WriteString("package billing\n")
		for j := 2; j <= 14; j++ {
			fmt.Fprintf(&b, "// %s line %d\n", n, j)
		}
		require.NoError(t, os.WriteFile(filepath.Join(repo, filepath.FromSlash(rel)), []byte(b.String()), 0o644))
	}
	db, err := graph.Open(context.Background(), repo)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	require.NoError(t, db.Close())
	synth.extendPlan = &OutlinePlan{Pages: []PlannedPage{
		{Slug: "billing", ParentSlug: "architecture", Title: "Billing", Kind: "topic", Summary: "Billing", SourceFiles: files},
	}}

	runBuild(t, repo, "ai", synth, nil)
	assert.Equal(t, 1, synth.planCalls)
	require.Len(t, synth.uncovered, 1)
	assert.NotEmpty(t, synth.uncovered[0])
	assert.Equal(t, []string{"billing"}, synth.writeSlugs)
	after := manifestOf(t, repo)
	require.Len(t, after.Pages, len(before.Pages)+1)
	for _, p := range before.Pages {
		got := findPageRecord(t, after, p.Slug)
		assert.Equal(t, p.Path, got.Path)
		assert.Equal(t, p.ParentSlug, got.ParentSlug)
	}
	assert.Equal(t, "architecture", findPageRecord(t, after, "billing").ParentSlug)
}

func TestUpdateBuildKeepsPageWhenSourceRenamed(t *testing.T) {
	repo, synth := firstAIBuild(t)
	require.NoError(t, os.Rename(filepath.Join(repo, filepath.FromSlash(incFile(2))), filepath.Join(repo, "pkg", "core", "renamed.go")))
	r := runBuild(t, repo, "ai", synth, nil)
	assert.Zero(t, synth.writeCalls+synth.editCalls)
	assert.Equal(t, len(incSlugs), r.res.PagesTotal)
	rec := findPageRecord(t, manifestOf(t, repo), "alpha")
	assert.True(t, rec.Stale)
	assert.Equal(t, []string{"source files missing"}, rec.StaleReasons)
	assert.Contains(t, readPageFile(t, repo, "alpha"), "AI enriched overview for alpha")
}

func blobNames(t *testing.T, outDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(outDir, ".sources"))
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestCancelledUpdateKeepsSnapshots(t *testing.T) {
	repo, synth := firstAIBuild(t)
	outDir := ResolveOutDir(repo, "")
	manifestBefore, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	require.NoError(t, err)
	blobsBefore := blobNames(t, outDir)
	oldHash := HashFile(repo, incFile(2))
	writeIncFile(t, repo, 2, editLine5)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "ai", Concurrency: 1, Progress: func(ev BuildProgressEvent) {
		if ev.PageStatus != "" {
			cancel()
		}
	}}, synth)
	require.ErrorIs(t, err, context.Canceled)
	manifestAfter, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	require.NoError(t, err)
	assert.Equal(t, string(manifestBefore), string(manifestAfter))
	assert.Equal(t, blobsBefore, blobNames(t, outDir))
	_, ok := SnapshotPath(outDir, oldHash)
	assert.True(t, ok)

	// The next update still diffs against the old snapshot.
	synth.reset()
	runBuild(t, repo, "ai", synth, nil)
	require.Equal(t, 1, synth.editCalls)
	assert.Contains(t, synth.edits[0].Changes[0].Diff, "CHANGED line five")
}

func TestDeterministicBuildNeverOverwritesAIPage(t *testing.T) {
	repo, _ := firstAIBuild(t)
	alphaBefore := readPageFile(t, repo, "alpha")
	writeIncFile(t, repo, 2, editLine5)  // alpha: change inside a cited range
	writeIncFile(t, repo, 3, prependTwo) // beta: shift only
	r := runBuild(t, repo, "deterministic", nil, nil)
	assert.Equal(t, alphaBefore, readPageFile(t, repo, "alpha"), "an AI page must not change when its citations cannot be shifted")
	beta := readPageFile(t, repo, "beta")
	assert.Contains(t, beta, "AI enriched overview for beta")
	assert.Contains(t, beta, incFile(3)+":3-6")
	m := manifestOf(t, repo)
	require.Len(t, m.Pages, len(incSlugs))
	for _, s := range []string{"alpha", "beta"} {
		rec := findPageRecord(t, m, s)
		assert.True(t, strings.HasPrefix(rec.Generator, "acp:"), "%s generator %q", s, rec.Generator)
		assert.True(t, rec.Stale, s)
		assert.Contains(t, readPageFile(t, repo, s), "AI enriched overview for "+s)
	}
	assert.Equal(t, "kept", r.status("alpha"))
	assert.Equal(t, "reanchored", r.status("beta"))
	assert.Equal(t, 1, r.res.PagesKept)
	assert.Equal(t, 1, r.res.PagesReanchored)
}

func TestModelChangeDoesNotRewrite(t *testing.T) {
	repo, synth := firstAIBuild(t)
	synth2 := &incSynth{name: "acp:fake/stronger-model", plan: synth.plan}
	r := runBuild(t, repo, "ai", synth2, nil)
	assert.Zero(t, synth2.writeCalls+synth2.editCalls)
	assert.Zero(t, synth2.planCalls)
	assert.Zero(t, r.res.PagesWritten)
	assert.Equal(t, len(incSlugs), r.res.PagesSkipped)
}

func appendHundred(lines []string) []string {
	out := append([]string(nil), lines...)
	for i := 0; i < 100; i++ {
		out = append(out, fmt.Sprintf("// appended line %d", i))
	}
	return out
}

func TestDeterministicBuildLargeChangeNeedsAIUpdate(t *testing.T) {
	repo, synth := firstAIBuild(t)
	before := readPageFile(t, repo, "alpha")
	prevRec := findPageRecord(t, manifestOf(t, repo), "alpha")
	writeIncFile(t, repo, 2, appendHundred) // far from every cited range, but over the 30-line cap
	r := runBuild(t, repo, "deterministic", nil, nil)
	assert.Equal(t, before, readPageFile(t, repo, "alpha"))
	rec := findPageRecord(t, manifestOf(t, repo), "alpha")
	assert.Equal(t, prevRec.SourceHashes, rec.SourceHashes)
	assert.Equal(t, prevRec.BodyHash, rec.BodyHash)
	assert.True(t, rec.Stale)
	assert.Equal(t, []string{"needs AI update"}, rec.StaleReasons)
	assert.Equal(t, "kept", r.status("alpha"))
	// The next AI build edits it.
	runBuild(t, repo, "ai", synth, nil)
	require.Equal(t, 1, synth.editCalls)
	assert.Equal(t, "alpha", synth.edits[0].Page.Slug)
	assert.Zero(t, synth.writeCalls)
}

func TestReplanWithFailingPlannerKeepsOutline(t *testing.T) {
	repo, synth := firstAIBuild(t)
	before := manifestOf(t, repo)
	synth.plan = nil // the planner now returns nothing usable
	r := runBuild(t, repo, "ai", synth, func(o *BuildOpts) { o.Replan = true })
	var warned bool
	for _, w := range r.res.Warnings {
		if strings.HasPrefix(w, "replan failed, kept the existing outline: ") {
			warned = true
		}
	}
	assert.True(t, warned, "warnings: %v", r.res.Warnings)
	assert.Zero(t, synth.writeCalls+synth.editCalls)
	after := manifestOf(t, repo)
	require.Len(t, after.Pages, len(before.Pages))
	for i := range before.Pages {
		assert.Equal(t, before.Pages[i].Slug, after.Pages[i].Slug)
		assert.True(t, strings.HasPrefix(after.Pages[i].Generator, "acp:"))
		assert.Contains(t, readPageFile(t, repo, after.Pages[i].Slug), "AI enriched overview")
	}
}

func TestReplanWithoutAIIsIgnored(t *testing.T) {
	repo, _ := firstAIBuild(t)
	before := manifestOf(t, repo)
	r := runBuild(t, repo, "deterministic", nil, func(o *BuildOpts) { o.Replan = true })
	assert.Contains(t, r.res.Warnings, "replan needs AI; kept the existing outline")
	after := manifestOf(t, repo)
	require.Len(t, after.Pages, len(before.Pages))
	for i := range before.Pages {
		assert.Equal(t, before.Pages[i].Slug, after.Pages[i].Slug)
		assert.Contains(t, readPageFile(t, repo, after.Pages[i].Slug), "AI enriched overview")
	}
}

func TestHandEditedDeterministicPageStaysProtected(t *testing.T) {
	repo := incRepo(t)
	runBuild(t, repo, "deterministic", nil, nil)
	m := manifestOf(t, repo)
	slug := ""
	for _, p := range m.Pages {
		for _, f := range p.SourceFiles {
			if f == incFile(2) && slug == "" {
				slug = p.Slug
			}
		}
	}
	require.NotEmpty(t, slug, "no deterministic page cites %s", incFile(2))
	pagePath := filepath.Join(ResolveOutDir(repo, ""), filepath.FromSlash(findPageRecord(t, m, slug).Path))
	raw, err := os.ReadFile(pagePath)
	require.NoError(t, err)
	const mine = "My own hand-written paragraph that must survive."
	require.NoError(t, os.WriteFile(pagePath, []byte(string(raw)+"\n"+mine+"\n"), 0o644))

	writeIncFile(t, repo, 2, prependTwo)
	runBuild(t, repo, "deterministic", nil, nil)
	assert.True(t, findPageRecord(t, manifestOf(t, repo), slug).Edited)
	got, err := os.ReadFile(pagePath)
	require.NoError(t, err)
	assert.Contains(t, string(got), mine)

	writeIncFile(t, repo, 2, func(l []string) []string { return editLine5(prependTwo(l)) })
	runBuild(t, repo, "deterministic", nil, nil)
	got, err = os.ReadFile(pagePath)
	require.NoError(t, err)
	assert.Contains(t, string(got), mine)
	assert.True(t, findPageRecord(t, manifestOf(t, repo), slug).Edited)
}

func TestSnapshotGCKeepsBlobOfKeptPage(t *testing.T) {
	repo, synth := firstAIBuild(t)
	outDir := ResolveOutDir(repo, "")
	oldHash := HashFile(repo, incFile(2))
	synth.garbageEdit = map[string]bool{"alpha": true}
	writeIncFile(t, repo, 2, editLine5)
	runBuild(t, repo, "ai", synth, nil)
	// The source moves on again while the page is still kept.
	writeIncFile(t, repo, 2, func(l []string) []string {
		out := editLine5(l)
		out[5] = "// CHANGED line six"
		return out
	})
	runBuild(t, repo, "ai", synth, nil)
	_, ok := SnapshotPath(outDir, oldHash)
	assert.True(t, ok, "the blob the kept page still references must survive GC")
	synth.garbageEdit = nil
	synth.reset()
	runBuild(t, repo, "ai", synth, nil)
	require.Equal(t, 1, synth.editCalls)
	assert.Contains(t, synth.edits[0].Changes[0].Diff, "-// f2 line 5")
	assert.Contains(t, synth.edits[0].Changes[0].Diff, "+// CHANGED line six")
}
