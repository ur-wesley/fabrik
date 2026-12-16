package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSuggestDirectoriesListsChildrenOnTrailingSeparator(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "fabrik", ".fabrik"))
	mustMkdir(t, filepath.Join(root, "calplan", ".git"))
	mustMkdir(t, filepath.Join(root, "notes"))
	mustMkdir(t, filepath.Join(root, ".hidden"))
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService(clirunner.New())
	input := filepath.ToSlash(root) + "/"
	res, err := svc.SuggestDirectories(input, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if !res.ExactExists || res.ExactEntry == nil {
		t.Fatalf("expected ExactExists for %q, got %+v", input, res)
	}
	if res.ExactEntry.Path != repopath.CleanAbs(root) {
		t.Fatalf("want normalized ExactEntry path %q, got %q", repopath.CleanAbs(root), res.ExactEntry.Path)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("want 3 non-hidden dirs (fabrik, calplan, notes), got %d: %+v", len(res.Entries), res.Entries)
	}
	// Fabrik repo should rank first, then git repo, then plain directory.
	if res.Entries[0].Name != "fabrik" || !res.Entries[0].IsFabrik {
		t.Fatalf("expected fabrik repo first, got %+v", res.Entries[0])
	}
	if res.Entries[1].Name != "calplan" || !res.Entries[1].IsGit {
		t.Fatalf("expected calplan git repo second, got %+v", res.Entries[1])
	}
	if res.Entries[2].Name != "notes" {
		t.Fatalf("expected notes third, got %+v", res.Entries[2])
	}
}

func TestSuggestDirectoriesFiltersByPrefixCaseInsensitive(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "FabrikCore"))
	mustMkdir(t, filepath.Join(root, "fabrik-docs"))
	mustMkdir(t, filepath.Join(root, "other"))

	svc := NewService(clirunner.New())
	res, err := svc.SuggestDirectories(filepath.ToSlash(root)+"/fab", "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if res.ExactExists {
		t.Fatalf("did not expect ExactExists for partial prefix")
	}
	if len(res.Entries) != 2 {
		t.Fatalf("want 2 matching entries, got %d: %+v", len(res.Entries), res.Entries)
	}
}

func TestSuggestDirectoriesSearchesSiblingsForPlainQuery(t *testing.T) {
	root := t.TempDir()
	current := filepath.Join(root, "fabrik")
	sibling := filepath.Join(root, "calplan")
	mustMkdir(t, current)
	mustMkdir(t, filepath.Join(sibling, ".fabrik"))

	svc := NewService(clirunner.New())
	res, err := svc.SuggestDirectories("cal", current, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Name != "calplan" || !res.Entries[0].IsFabrik {
		t.Fatalf("expected sibling calplan match, got %+v", res.Entries)
	}
}

func TestSuggestDirectoriesRevealsDotDirsOnlyWhenPrefixedWithDot(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".config"))
	mustMkdir(t, filepath.Join(root, "visible"))

	svc := NewService(clirunner.New())
	res, err := svc.SuggestDirectories(filepath.ToSlash(root)+"/.con", "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Name != ".config" {
		t.Fatalf("expected .config when prefix starts with dot, got %+v", res.Entries)
	}
}

func TestResolveInitialDialogDirFallsBackToExistingParent(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "arbeit")
	mustMkdir(t, existing)

	if got := ResolveInitialDialogDir(filepath.ToSlash(existing) + "/missing-child"); got != repopath.CleanAbs(existing) {
		t.Fatalf("want parent %q, got %q", repopath.CleanAbs(existing), got)
	}
	if got := ResolveInitialDialogDir(existing); got != repopath.CleanAbs(existing) {
		t.Fatalf("want exact %q, got %q", repopath.CleanAbs(existing), got)
	}
}

func TestInitProjectValidatesDirectory(t *testing.T) {
	svc := NewService(clirunner.New())
	if _, err := svc.InitProject("", nil); err == nil {
		t.Fatal("expected error for empty repo path")
	}
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := svc.InitProject(missing, []string{"cursor"}); err == nil {
		t.Fatalf("expected error for missing directory %q", missing)
	}
}

func TestRecentReposFromGUIStateMergesSelectedTabOpenTabsAndRecents(t *testing.T) {
	base := t.TempDir()
	fabrik := filepath.Join(base, "fabrik")
	calplan := filepath.Join(base, "calplan")
	notes := filepath.Join(base, "notes")
	raw, err := json.Marshal(map[string]any{
		"context": map[string]any{
			"selectedTab": fabrik,
			"openTabs":    []string{fabrik, calplan},
			"recents":     []string{calplan, notes, fabrik},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := recentReposFromGUIState(string(raw))
	want := []string{
		repopath.NormalizeKey(fabrik),
		repopath.NormalizeKey(calplan),
		repopath.NormalizeKey(notes),
	}
	if len(got) != len(want) {
		t.Fatalf("want %d repos, got %d: %+v", len(want), len(got), got)
	}
	for i := range want {
		if repopath.NormalizeKey(got[i].Path) != want[i] {
			t.Fatalf("repo %d: want %q, got %q", i, want[i], got[i].Path)
		}
	}
}

func TestNormalizeInitOutput(t *testing.T) {
	strict := []byte("{\"repo\":\"/tmp/x\",\"created\":true}\n")
	got, err := normalizeInitOutput(strict)
	if err != nil {
		t.Fatalf("strict JSON: %v", err)
	}
	if got != `{"repo":"/tmp/x","created":true}` {
		t.Fatalf("unexpected strict output: %q", got)
	}

	legacy := []byte("Not a git repository\nCreated AGENTS.md\n{\"repo\":\"/tmp/x\",\"created\":true}\n")
	gotLegacy, err := normalizeInitOutput(legacy)
	if err != nil {
		t.Fatalf("legacy prefixed JSON: %v", err)
	}
	if gotLegacy != `{"repo":"/tmp/x","created":true}` {
		t.Fatalf("unexpected legacy output: %q", gotLegacy)
	}

	if _, err := normalizeInitOutput([]byte("plain text error")); err == nil {
		t.Fatal("expected error for non-JSON output")
	}
}

// isolateWorkspaceCanvas points canvas.db at a fresh temp dir so RecentRepos
// never reads or writes the real user workspace state.
func isolateWorkspaceCanvas(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasapi.ResetForTest()
	t.Cleanup(canvasapi.ResetForTest)
}

// recentRepoNames returns the repo names of a RecentRepos result.
func recentRepoNames(repos []RecentRepo) []string {
	names := make([]string, len(repos))
	for i, r := range repos {
		names[i] = r.Name
	}
	return names
}

func assertRecentRepoKeys(t *testing.T, got []RecentRepo, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("want %d repos %v, got %d: %+v", len(want), want, len(got), got)
	}
	for i := range want {
		if repopath.NormalizeKey(got[i].Path) != repopath.NormalizeKey(want[i]) {
			t.Fatalf("repo %d: want path %q, got %q", i, want[i], got[i].Path)
		}
	}
}

func TestRecentReposExpandsContainerToGitChild(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	child := filepath.Join(root, "my-app")
	mustMkdir(t, filepath.Join(child, ".git"))
	mustMkdir(t, filepath.Join(root, ".hidden", ".git"))
	mustMkdir(t, filepath.Join(root, "node_modules"))
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{child})
	if got[0].Name != "my-app" {
		t.Fatalf("want Name my-app, got %q", got[0].Name)
	}
	if repopath.NormalizeKey(got[0].Parent) != repopath.NormalizeKey(repopath.CleanAbs(root)) {
		t.Fatalf("want Parent %q, got %q", repopath.CleanAbs(root), got[0].Parent)
	}
}

func TestRecentReposExpandsContainerToFabrikChild(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	fabrikChild := filepath.Join(root, "fabrik-app")
	mustMkdir(t, filepath.Join(fabrikChild, ".fabrik"))
	mustMkdir(t, filepath.Join(root, "notes"))
	mustMkdir(t, filepath.Join(root, "node_modules"))
	mustMkdir(t, filepath.Join(root, ".hidden"))
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{fabrikChild})
	if got[0].Name != "fabrik-app" {
		t.Fatalf("want Name fabrik-app, got %q", got[0].Name)
	}
}

func TestRecentReposExpandsContainerToPlainChildrenSorted(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	mustMkdir(t, alpha)
	mustMkdir(t, beta)
	for _, noise := range []string{"node_modules", "dist", "build", "target", "vendor", "__pycache__", "tmp", ".cache"} {
		mustMkdir(t, filepath.Join(root, noise))
	}
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{alpha, beta})
	if names := recentRepoNames(got); names[0] != "alpha" || names[1] != "beta" {
		t.Fatalf("want sorted names [alpha beta], got %v", names)
	}
}

func TestRecentReposPrefersProjectChildrenOverPlainChildren(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	zeta := filepath.Join(root, "zeta")
	alpha := filepath.Join(root, "alpha")
	mustMkdir(t, filepath.Join(zeta, ".git"))
	mustMkdir(t, filepath.Join(alpha, ".fabrik"))
	mustMkdir(t, filepath.Join(root, "beta"))
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{alpha, zeta})
}

func TestRecentReposKeepsDirectGitRepo(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	mustMkdir(t, filepath.Join(root, "child", ".git"))
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{root})
}

func TestRecentReposKeepsDirectFabrikRepo(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".fabrik"))
	mustMkdir(t, filepath.Join(root, "child", ".git"))
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{root})
}

func TestRecentReposEmptyCwdReturnsCwd(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{root})
}

func TestRecentReposContainerWithOnlyNoiseReturnsCwd(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "node_modules", "pkg"))
	mustMkdir(t, filepath.Join(root, "dist"))
	mustMkdir(t, filepath.Join(root, ".hidden"))
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{root})
}

func TestRecentReposExpandsContainerThroughSymlinkedChildDir(t *testing.T) {
	isolateWorkspaceCanvas(t)
	base := t.TempDir()
	root := filepath.Join(base, "workspace")
	mustMkdir(t, root)
	target := filepath.Join(base, "real-app")
	mustMkdir(t, filepath.Join(target, ".git"))
	if err := os.Symlink(target, filepath.Join(root, "linked-app")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	if len(got) != 1 || got[0].Name != "linked-app" {
		t.Fatalf("want [linked-app], got %+v", got)
	}
	if repopath.NormalizeKey(got[0].Path) != repopath.NormalizeKey(filepath.Join(root, "linked-app")) {
		t.Fatalf("want linked path %q, got %q", filepath.Join(root, "linked-app"), got[0].Path)
	}
}

func TestRecentReposPrefersGUIStateOverContainerExpansion(t *testing.T) {
	isolateWorkspaceCanvas(t)
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "child", ".git"))
	saved := filepath.Join(root, "saved-project")
	mustMkdir(t, saved)
	raw, err := json.Marshal(map[string]any{
		"context": map[string]any{"recents": []string{saved}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := canvasapi.SetGUIState("fabrik.workspace.v1", string(raw)); err != nil {
		t.Fatalf("SetGUIState: %v", err)
	}
	t.Chdir(root)

	svc := NewService(clirunner.New())
	got := svc.RecentRepos()
	assertRecentRepoKeys(t, got, []string{saved})
}
