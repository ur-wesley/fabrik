//go:build !headless

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// findFabrikRepoRoot walks up from the working directory to the fabrik checkout that owns this test.
func findFabrikRepoRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if info, statErr := os.Stat(filepath.Join(dir, ".fabrik", "issues.db")); statErr == nil && !info.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// fabrikRepoRoot returns the checkout root or skips when the test runs outside a fabrik repo.
func fabrikRepoRoot(t *testing.T) string {
	t.Helper()
	root, ok := findFabrikRepoRoot()
	if !ok {
		t.Skip("not inside a fabrik checkout (no .fabrik/issues.db above the working directory)")
	}
	return root
}

func requireFabrik(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("fabrik"); err == nil {
		return p
	}
	// A checkout usually has its build at <repo>/cli/fabrik[.exe] even when the CLI
	// is not installed on PATH. The services resolve that same candidate.
	if root, ok := findFabrikRepoRoot(); ok {
		name := "fabrik"
		if runtime.GOOS == "windows" {
			name = "fabrik.exe"
		}
		candidate := filepath.Join(root, "cli", name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	t.Skip("fabrik binary not on PATH or in the repo checkout")
	return ""
}

func assertCompactShape(t *testing.T, name string, nodes []CompactNode, edges []EdgeTuple, budget TrimBudget) {
	t.Helper()
	if nodes == nil {
		t.Errorf("%s: expected nodes non-nil (normalised to [])", name)
	}
	if edges == nil {
		t.Errorf("%s: expected edges non-nil (normalised to [])", name)
	}
	if budget.Asked <= 0 {
		t.Errorf("%s: expected budget.asked > 0, got %d", name, budget.Asked)
	}
	if budget.UsedEst < 0 {
		t.Errorf("%s: expected budget.used_est >= 0, got %d", name, budget.UsedEst)
	}
	if budget.UsedEst > budget.Asked {
		t.Errorf("%s: expected budget.used_est <= asked (%d <= %d)", name, budget.UsedEst, budget.Asked)
	}
}

func TestParityListIssuesParsesRealRepo(t *testing.T) {
	requireFabrik(t)
	app := NewApp(nil)
	issues, err := app.Issues.List(fabrikRepoRoot(t))
	if err != nil {
		t.Fatalf("Issues.List: %v", err)
	}
	if len(issues) == 0 {
		t.Fatal("expected at least one issue")
	}
	if issues[0].Body == "" {
		t.Errorf("expected body field to parse, got %+v", issues[0])
	}
}

func TestParityShowIssueParsesRealRepo(t *testing.T) {
	requireFabrik(t)
	app := NewApp(nil)
	d, err := app.Issues.Show(fabrikRepoRoot(t), "f-aea0dbe6")
	if err != nil {
		t.Fatalf("Issues.Show: %v", err)
	}
	if d.Body == "" {
		t.Error("expected body to parse")
	}
	if d.Acceptance == "" {
		t.Error("expected acceptance to parse")
	}
	if d.Dependencies == nil || d.Dependents == nil || d.Comments == nil || d.Blocking == nil {
		t.Error("expected nil slices normalised to []")
	}
}

func TestParityMemContextParsesRealRepo(t *testing.T) {
	requireFabrik(t)
	app := NewApp(nil)
	ctx, err := app.Memory.GetContext(fabrikRepoRoot(t))
	if err != nil {
		t.Fatalf("Memory.GetContext: %v", err)
	}
	if len(ctx.Observations) == 0 {
		t.Error("expected observations to parse")
	}
	if ctx.TotalCount == 0 {
		t.Error("expected total_count derived from stats")
	}
	if ctx.Stats == nil {
		t.Error("expected stats block to parse")
	}
	if len(ctx.Recent) != len(ctx.Observations) {
		t.Error("expected recent to mirror observations for legacy frontends")
	}
}

// ensureParityGraph rebuilds the repo's code graph when it is missing or from an older schema,
// so the parity checks run against the index shape the current CLI emits.
func ensureParityGraph(t *testing.T, app *App, repo string) {
	t.Helper()
	st, err := app.Graph.Status(repo)
	if err == nil && st.Indexed && st.SchemaVersion >= 3 && st.Symbols > 0 {
		return
	}
	if _, buildErr := app.Graph.Build(repo, true, 0); buildErr != nil {
		t.Fatalf("Graph.Build fresh: %v", buildErr)
	}
}

func TestParityGraphStatusParsesRealRepo(t *testing.T) {
	requireFabrik(t)
	app := NewApp(nil)
	repo := fabrikRepoRoot(t)
	ensureParityGraph(t, app, repo)
	st, err := app.Graph.Status(repo)
	if err != nil {
		t.Fatalf("Graph.Status: %v", err)
	}
	if !st.Indexed {
		t.Error("expected indexed=true for fabrik repo")
	}
	if st.SchemaVersion != 3 {
		t.Errorf("expected schema_version=3, got %d", st.SchemaVersion)
	}
	if st.Symbols == 0 {
		t.Error("expected nonzero symbols counter")
	}
}

// newParityGraphFixture builds an app pointed at the real fabrik checkout for CLI parity checks.
func newParityGraphFixture(t *testing.T) (app *App, repo, sym string) {
	t.Helper()
	requireFabrik(t)
	app = NewApp(nil)
	repo = fabrikRepoRoot(t)
	ensureParityGraph(t, app, repo)
	return app, repo, "sym:cli/internal/graph/db.go:Open"
}

func TestParityGraphV3Smart(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	sm, err := app.Graph.Smart(repo, "Open", 4000, 5, false)
	if err != nil {
		t.Fatalf("Graph.Smart: %v", err)
	}
	if len(sm.Nodes) == 0 || len(sm.Edges) == 0 {
		t.Error("expected smart nodes+edges")
	}
	if len(sm.Extra.Groups) == 0 {
		t.Error("expected smart groups")
	}
}

func TestParityGraphV3Context360(t *testing.T) {
	app, repo, sym := newParityGraphFixture(t)

	c360, err := app.Graph.Context360(repo, sym, 4000, 5, false)
	if err != nil {
		t.Fatalf("Graph.Context360: %v", err)
	}
	assertCompactShape(t, "context360", c360.Nodes, c360.Edges, c360.Budget)
	if c360.Symbol.ID == "" {
		t.Error("expected c360 symbol id")
	}
	if c360.Symbol.Pagerank == 0 {
		t.Error("expected c360 pagerank")
	}
	if len(c360.Extra.Processes) == 0 {
		t.Error("expected c360 processes")
	}
}

func TestParityGraphV3Impact(t *testing.T) {
	app, repo, sym := newParityGraphFixture(t)

	imp, err := app.Graph.Impact(repo, sym, 1, 4000, 5)
	if err != nil {
		t.Fatalf("Graph.Impact: %v", err)
	}
	if len(imp.Extra.Depths) == 0 {
		t.Error("expected impact depths")
	} else if imp.Extra.Depths[0].Depth != 1 {
		t.Errorf("expected depth 1 first, got %d", imp.Extra.Depths[0].Depth)
	}
}

func TestParityGraphV3Trace(t *testing.T) {
	app, repo, sym := newParityGraphFixture(t)

	tr, err := app.Graph.Trace(repo, sym, "sym:cli/internal/apps/apps.go:Contains", "", 4000, 5)
	if err != nil {
		t.Fatalf("Graph.Trace: %v", err)
	}
	if tr.Extra.Nearest == nil && !tr.Extra.Found {
		t.Error("expected found chain or nearest fallback")
	}
}

func TestParityGraphV3DetectChanges(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	// Warm the graph store first: the sequential parity flow runs detect-changes after other reads.
	if _, err := app.Graph.Snapshot(repo, false); err != nil {
		t.Fatalf("Graph.Snapshot warmup: %v", err)
	}

	// Diff against HEAD~1 so this parity check has changed files even on a clean checkout.
	dc, err := app.Graph.DetectChanges(repo, "HEAD~1", 4000, 5)
	if err != nil {
		t.Fatalf("Graph.DetectChanges: %v", err)
	}
	if len(dc.Extra.Files) == 0 {
		t.Error("expected detect files")
	}
	if dc.Extra.Symbols == nil || dc.Extra.Processes == nil || dc.Extra.Communities == nil {
		t.Error("expected detect slices normalised to []")
	}
}

func TestParityGraphV3Snapshot(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	snap, err := app.Graph.Snapshot(repo, false)
	if err != nil {
		t.Fatalf("Graph.Snapshot: %v", err)
	}
	if len(snap.Nodes) == 0 || len(snap.Edges) == 0 {
		t.Fatalf("Graph.Snapshot: expected nodes+edges, got %d/%d", len(snap.Nodes), len(snap.Edges))
	}
	if snap.Stats.Nodes == 0 {
		t.Error("expected snapshot stats")
	}
}

func TestParityGraphV3GodNodes(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	gods, err := app.Graph.GodNodes(repo, 3, 4000, 5)
	if err != nil {
		t.Fatalf("Graph.GodNodes: %v", err)
	}
	if len(gods.Extra.Gods) == 0 {
		t.Error("expected gods entries")
	} else if gods.Extra.Gods[0].Reason == "" {
		t.Error("expected god reason")
	}
}

func TestParityGraphV3RouteMap(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	rm, err := app.Graph.RouteMap(repo, "", 4000, 5)
	if err != nil {
		t.Fatalf("Graph.RouteMap: %v", err)
	}
	if len(rm.Extra.Routes) == 0 {
		t.Error("expected route-map routes")
	}
}

func TestParityGraphV3Rename(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	rn, err := app.Graph.Rename(repo, "sym:cli/internal/apps/apps.go:Contains", false, 4000, 5)
	if err != nil {
		t.Fatalf("Graph.Rename: %v", err)
	}
	if rn.Extra.FilesTouched == 0 && rn.Extra.Refused == "" {
		t.Error("expected refused text or occurrence hits")
	}
	if len(rn.Extra.Occurrences) == 0 && rn.Extra.Refused == "" {
		t.Error("expected occurrences or refused")
	}
}

func TestParityGraphV3Cypher(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	cy, err := app.Graph.Cypher(repo, "MATCH (a:Func) RETURN a LIMIT 3", 3, 4000, 5)
	if err != nil {
		t.Fatalf("Graph.Cypher: %v", err)
	}
	if len(cy.Extra.Rows) == 0 {
		t.Error("expected cypher rows")
	}
	if cy.Extra.Limit != 3 {
		t.Errorf("expected cypher limit 3, got %d", cy.Extra.Limit)
	}
}

func TestParityGraphV3BuildCheck(t *testing.T) {
	app, repo, _ := newParityGraphFixture(t)

	staleRes, staleFlag, err := app.Graph.BuildCheck(repo)
	if err != nil {
		t.Fatalf("Graph.BuildCheck: %v", err)
	}
	if staleFlag != (len(staleRes.Stale) > 0) {
		t.Errorf("expected stale flag to match list, got flag=%v list=%v", staleFlag, staleRes.Stale)
	}
	if staleRes.Stale == nil {
		t.Error("expected stale list normalised to []")
	}

	if _, err := app.Graph.RepairFTS(repo); err != nil {
		t.Fatalf("Graph.RepairFTS: %v", err)
	}
	if _, err := app.Graph.Build(repo, false, 0); err != nil {
		t.Fatalf("Graph.Build: %v", err)
	}
}

func TestParityMemoryEndpointsParseRealRepo(t *testing.T) {
	requireFabrik(t)
	app := NewApp(nil)
	repo := fabrikRepoRoot(t)
	if _, err := app.Memory.Stats(repo); err != nil {
		t.Errorf("Memory.Stats: %v", err)
	}
	if _, err := app.Memory.Check(repo); err != nil {
		t.Errorf("Memory.Check: %v", err)
	}
	if _, err := app.Memory.Diagnostics(repo); err != nil {
		t.Errorf("Memory.Diagnostics: %v", err)
	}
	obs, err := app.Memory.Search(repo, "fabrik", "", 20, 0, "")
	if err != nil {
		t.Fatalf("Memory.Search: %v", err)
	}
	if len(obs) == 0 {
		t.Fatal("expected search hits")
	}
	tl, err := app.Memory.Timeline(repo, obs[0].ID, 1, "")
	if err != nil {
		t.Fatalf("Memory.Timeline: %v", err)
	}
	if tl.Observation == nil {
		t.Error("expected timeline observation")
	}
	got, err := app.Memory.Detail(repo, obs[0].ID)
	if err != nil {
		t.Fatalf("Memory.Detail: %v", err)
	}
	if got.ID != obs[0].ID {
		t.Errorf("Memory.Detail id mismatch: %s vs %s", got.ID, obs[0].ID)
	}
}

func TestParityRepoDiscovery(t *testing.T) {
	parent := t.TempDir()
	repo := filepath.Join(parent, "fabrik")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755); err != nil {
		t.Fatalf("mkdir .fabrik: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".fabrik", "issues.db"), []byte("stub"), 0o644); err != nil {
		t.Fatalf("write issues.db: %v", err)
	}
	emptyDir := t.TempDir()

	app := NewApp(nil)
	if !app.Workspace.IsFabrikRepo(repo) {
		t.Errorf("expected %s to be a fabrik repo", repo)
	}
	if !app.Workspace.IsGitRepo(repo) {
		t.Errorf("expected %s to be a git repo", repo)
	}
	if app.Workspace.IsFabrikRepo(emptyDir) {
		t.Error("did not expect empty temp dir to be a fabrik repo")
	}
	repos, err := app.Workspace.DiscoverRepos(repo)
	if err != nil {
		t.Fatalf("DiscoverRepos: %v", err)
	}
	if len(repos) == 0 {
		t.Fatal("expected at least the root repo")
	}
	if repos[0].Path != repo {
		t.Errorf("expected root first (%s), got %s", repo, repos[0].Path)
	}
	st := app.Workspace.LiveStatus(repo)
	if st.LastOk == "" {
		t.Errorf("expected last_ok from issues.db mtime: %+v", st)
	}
	if st.Error != "" {
		t.Errorf("unexpected live status error: %s", st.Error)
	}
}

func TestParityServiceErrorCarriesBinAndArgs(t *testing.T) {
	app := NewApp(nil)
	_, err := app.Issues.Show(fabrikRepoRoot(t), "f-does-not-exist-xyz")
	if err == nil {
		t.Fatal("expected error for unknown issue")
	}
	se := &ServiceError{}
	if !errors.As(err, &se) {
		t.Fatalf("expected *ServiceError, got %T", err)
	}
	if se.Bin == "" || len(se.Args) == 0 || se.Message == "" {
		t.Errorf("expected bin+args+message, got %+v", se)
	}
}
