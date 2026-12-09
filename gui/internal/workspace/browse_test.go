package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

func TestBrowseDirectoriesListsSubdirectories(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "zeta"))
	mustMkdir(t, filepath.Join(root, "Alpha", ".git"))
	mustMkdir(t, filepath.Join(root, "beta", ".fabrik"))
	mustMkdir(t, filepath.Join(root, ".hidden"))
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService(clirunner.New())
	res, err := svc.BrowseDirectories(root, false)
	if err != nil {
		t.Fatalf("BrowseDirectories: %v", err)
	}
	cleanRoot := repopath.CleanAbs(root)
	if res.CurrentDir != cleanRoot {
		t.Fatalf("CurrentDir = %q, want %q", res.CurrentDir, cleanRoot)
	}
	if res.ParentDir != filepath.Dir(cleanRoot) {
		t.Fatalf("ParentDir = %q, want %q", res.ParentDir, filepath.Dir(cleanRoot))
	}
	if res.HomeDir == "" {
		t.Fatal("HomeDir is empty, want the user home folder")
	}
	if res.IsFabrik || res.IsGit {
		t.Fatalf("CurrentDir flags = fabrik:%v git:%v, want both false", res.IsFabrik, res.IsGit)
	}

	names := browseEntryNames(res.Entries)
	if !slices.Equal(names, []string{"Alpha", "beta", "zeta"}) {
		t.Fatalf("entry names = %v, want [Alpha beta zeta]", names)
	}
	if !res.Entries[0].IsGit {
		t.Fatalf("Alpha = %+v, want is_git", res.Entries[0])
	}
	if !res.Entries[1].IsFabrik {
		t.Fatalf("beta = %+v, want is_fabrik", res.Entries[1])
	}
	if res.Entries[2].Path != repopath.CleanAbs(filepath.Join(root, "zeta")) {
		t.Fatalf("zeta path = %q, want the cleaned absolute path", res.Entries[2].Path)
	}
}

func TestBrowseDirectoriesShowHidden(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "visible"))
	mustMkdir(t, filepath.Join(root, ".config"))

	svc := NewService(clirunner.New())
	hidden, err := svc.BrowseDirectories(root, true)
	if err != nil {
		t.Fatalf("BrowseDirectories(showHidden): %v", err)
	}
	if names := browseEntryNames(hidden.Entries); !slices.Equal(names, []string{".config", "visible"}) {
		t.Fatalf("showHidden names = %v, want [.config visible]", names)
	}

	plain, err := svc.BrowseDirectories(root, false)
	if err != nil {
		t.Fatalf("BrowseDirectories: %v", err)
	}
	if names := browseEntryNames(plain.Entries); !slices.Equal(names, []string{"visible"}) {
		t.Fatalf("names = %v, want [visible]", names)
	}
}

func TestBrowseDirectoriesQuickPlacesAreUnique(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "child"))

	svc := NewService(clirunner.New())
	res, err := svc.BrowseDirectories(root, false)
	if err != nil {
		t.Fatalf("BrowseDirectories: %v", err)
	}
	if len(res.QuickPlaces) == 0 {
		t.Fatal("QuickPlaces is empty, want at least the home folder")
	}
	seen := make(map[string]bool, len(res.QuickPlaces))
	for i, place := range res.QuickPlaces {
		if place.ID == "" || place.Label == "" || place.Path == "" {
			t.Fatalf("QuickPlaces[%d] = %+v, want id, label, and path", i, place)
		}
		switch place.Icon {
		case "home", "folder", "root":
		default:
			t.Fatalf("QuickPlaces[%d].Icon = %q, want home, folder, or root", i, place.Icon)
		}
		key := repopath.NormalizeKey(place.Path)
		if seen[key] {
			t.Fatalf("QuickPlaces contains %q twice", place.Path)
		}
		seen[key] = true
	}
	if home := res.QuickPlaces[0]; home.ID != "home" || home.Icon != "home" {
		t.Fatalf("QuickPlaces[0] = %+v, want the home folder first", home)
	}
}

func TestBrowseQuickPlacesDedupesRecentParents(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "people", "me")
	work := filepath.Join(base, "work")
	first := filepath.Join(work, "first")
	second := filepath.Join(work, "second")
	for _, dir := range []string{home, first, second} {
		mustMkdir(t, dir)
	}

	places := browseQuickPlaces([]RecentRepo{{Path: first}, {Path: second}}, home)
	if len(places) != 3 {
		t.Fatalf("places = %+v, want home, one shared recent parent, and the folder above home", places)
	}
	if places[0].ID != "home" || places[0].Path != home || places[0].Label != "Home" {
		t.Fatalf("places[0] = %+v, want the home folder", places[0])
	}
	if places[1].ID != "place-recent-0" || places[1].Path != work || places[1].Label != "work" {
		t.Fatalf("places[1] = %+v, want the deduplicated recent parent %q", places[1], work)
	}
	if places[2].ID != "users" || places[2].Path != filepath.Dir(home) {
		t.Fatalf("places[2] = %+v, want the folder above home", places[2])
	}
}

func TestBrowseQuickPlacesSkipsParentOfHome(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	repo := filepath.Join(base, "repo")
	mustMkdir(t, repo)

	places := browseQuickPlaces([]RecentRepo{{Path: repo}}, home)
	aboveHome := 0
	for _, place := range places {
		if place.ID == "place-recent-0" {
			t.Fatalf("places = %+v, want no recent place for the folder above home", places)
		}
		if repopath.NormalizeKey(place.Path) == repopath.NormalizeKey(filepath.Dir(home)) {
			aboveHome++
		}
	}
	if aboveHome != 1 {
		t.Fatalf("places = %+v, want exactly one shortcut for the folder above home", places)
	}
}

func TestDefaultBrowseDir(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	mustMkdir(t, repo)

	if got := defaultBrowseDir([]RecentRepo{{Path: filepath.Join(root, "gone")}, {Path: repo}}); got != root {
		t.Fatalf("defaultBrowseDir = %q, want the parent of the first existing recent repo %q", got, root)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no user home folder")
	}
	if got := defaultBrowseDir(nil); repopath.NormalizeKey(got) != repopath.NormalizeKey(home) {
		t.Fatalf("defaultBrowseDir(nil) = %q, want home %q", got, home)
	}
}

func TestBrowseDirectoriesRejectsMissingAndFilePaths(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService(clirunner.New())
	if _, err := svc.BrowseDirectories(filepath.Join(root, "missing"), false); err == nil {
		t.Fatal("BrowseDirectories of a missing folder succeeded, want error")
	}
	if _, err := svc.BrowseDirectories(file, false); err == nil {
		t.Fatal("BrowseDirectories of a file succeeded, want error")
	}
}

func TestBrowseDirectoriesCapsEntries(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < browseMaxEntries+5; i++ {
		mustMkdir(t, filepath.Join(root, fmt.Sprintf("dir-%03d", i)))
	}

	svc := NewService(clirunner.New())
	res, err := svc.BrowseDirectories(root, false)
	if err != nil {
		t.Fatalf("BrowseDirectories: %v", err)
	}
	if len(res.Entries) != browseMaxEntries {
		t.Fatalf("entries = %d, want the %d entry cap", len(res.Entries), browseMaxEntries)
	}
}

func TestDiscoverOpenCodeProjects(t *testing.T) {
	base := t.TempDir()
	gitRepo := filepath.Join(base, "gitrepo")
	mustMkdir(t, filepath.Join(gitRepo, ".git"))
	fabrikRepo := filepath.Join(base, "fabrikrepo")
	mustMkdir(t, filepath.Join(fabrikRepo, ".fabrik"))
	sessionOnly := filepath.Join(base, "sessiononly")
	mustMkdir(t, sessionOnly)
	deleted := filepath.Join(base, "deleted")

	dbPath := filepath.Join(base, "opencode.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE project (worktree TEXT, vcs TEXT, time_updated INTEGER)`,
		`CREATE TABLE session (directory TEXT, time_updated INTEGER)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	for _, row := range []struct {
		stmt  string
		value string
	}{
		{`INSERT INTO project (worktree, vcs, time_updated) VALUES (?, 'git', 100)`, gitRepo},
		{`INSERT INTO project (worktree, vcs, time_updated) VALUES (?, 'git', 50)`, deleted},
		{`INSERT INTO session (directory, time_updated) VALUES (?, 900)`, gitRepo},
		{`INSERT INTO session (directory, time_updated) VALUES (?, 500)`, sessionOnly},
	} {
		if _, err := db.Exec(row.stmt, row.value); err != nil {
			t.Fatalf("insert row: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close test db: %v", err)
	}

	storageDir := filepath.Join(base, "storage", "project")
	mustMkdir(t, storageDir)
	writeOpenCodeProject(t, filepath.Join(storageDir, "prj_fabrik.json"), fabrikRepo, "", 300)
	writeOpenCodeProject(t, filepath.Join(storageDir, "prj_deleted.json"), deleted, "", 800)

	t.Setenv(openCodeDBFileEnv, dbPath)
	t.Setenv(openCodeStorageDirEnv, storageDir)

	svc := NewService(clirunner.New())
	projects, err := svc.DiscoverOpenCodeProjects()
	if err != nil {
		t.Fatalf("DiscoverOpenCodeProjects: %v", err)
	}
	if len(projects) != 3 {
		t.Fatalf("projects = %+v, want the three existing folders", projects)
	}
	wantOrder := []string{gitRepo, sessionOnly, fabrikRepo}
	for i, want := range wantOrder {
		if projects[i].Path != repopath.CleanAbs(want) {
			t.Fatalf("projects[%d].Path = %q, want %q (order by newest update first)", i, projects[i].Path, want)
		}
		if projects[i].Name != filepath.Base(want) || projects[i].Parent != repopath.CleanAbs(base) {
			t.Fatalf("projects[%d] = %+v, want name and parent of %q", i, projects[i], want)
		}
	}
	if projects[0].UpdatedAt != 900 || projects[0].VCS != "git" || !projects[0].IsGit || projects[0].IsFabrik {
		t.Fatalf("projects[0] = %+v, want the merged session timestamp, git vcs, and git flag", projects[0])
	}
	if projects[1].VCS != "" || projects[1].UpdatedAt != 500 {
		t.Fatalf("projects[1] = %+v, want no vcs and the session timestamp", projects[1])
	}
	if !projects[2].IsFabrik || projects[2].UpdatedAt != 300 {
		t.Fatalf("projects[2] = %+v, want the fabrik flag and the storage timestamp", projects[2])
	}
}

func TestDiscoverOpenCodeProjectsWithoutSources(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(openCodeDBFileEnv, filepath.Join(dir, "missing.db"))
	t.Setenv(openCodeStorageDirEnv, filepath.Join(dir, "missing-storage"))

	svc := NewService(clirunner.New())
	projects, err := svc.DiscoverOpenCodeProjects()
	if err != nil {
		t.Fatalf("DiscoverOpenCodeProjects: %v", err)
	}
	if len(projects) != 0 {
		t.Fatalf("projects = %+v, want none", projects)
	}
}

func TestDiscoverOpenCodeProjectsIgnoresMissingTables(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "opencode.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE credential (id TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close test db: %v", err)
	}
	t.Setenv(openCodeDBFileEnv, dbPath)
	t.Setenv(openCodeStorageDirEnv, filepath.Join(dir, "storage"))

	svc := NewService(clirunner.New())
	projects, err := svc.DiscoverOpenCodeProjects()
	if err != nil {
		t.Fatalf("DiscoverOpenCodeProjects: %v", err)
	}
	if len(projects) != 0 {
		t.Fatalf("projects = %+v, want none from a database without project or session tables", projects)
	}
}

func TestCloneRepoValidation(t *testing.T) {
	base := t.TempDir()
	mustMkdir(t, filepath.Join(base, "exists"))
	file := filepath.Join(base, "notes.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		url       string
		parentDir string
		repoName  string
	}{
		{"empty url", "", base, "repo"},
		{"file scheme", "file:///tmp/repo", base, "repo"},
		{"ext helper", "ext::sh -c touch% /tmp/pwned", base, "repo"},
		{"leading dash url", "-uplink=evil", base, "repo"},
		{"whitespace in url", "https://example.com/r .git", base, "repo"},
		{"control char in url", "https://example.com/r\n.git", base, "repo"},
		{"scp leading dash host", "user@-host:repo.git", base, "repo"},
		{"empty name", "https://example.com/r.git", base, ""},
		{"leading dash name", "https://example.com/r.git", base, "-x"},
		{"dotdot name", "https://example.com/r.git", base, "../x"},
		{"nested name", "https://example.com/r.git", base, "a/b"},
		{"missing parent", "https://example.com/r.git", "", "repo"},
		{"parent is a file", "https://example.com/r.git", file, "repo"},
		{"parent does not exist", "https://example.com/r.git", filepath.Join(base, "nope"), "repo"},
		{"existing dest", "https://example.com/r.git", base, "exists"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := CloneRepo(context.Background(), tt.url, tt.parentDir, tt.repoName); err == nil {
				t.Fatalf("CloneRepo(%q, %q, %q) succeeded, want error", tt.url, tt.parentDir, tt.repoName)
			}
		})
	}
}

func TestValidateCloneURLForms(t *testing.T) {
	for _, u := range []string{
		"https://example.com/org/repo.git",
		"ssh://git@example.com/org/repo.git",
		"git@example.com:org/repo.git",
	} {
		if err := ValidateCloneURL(u); err != nil {
			t.Errorf("ValidateCloneURL(%q) = %v, want nil", u, err)
		}
	}
	for _, u := range []string{"http://example.com/r.git", "git://example.com/r.git", "file:///x", "ext::sh", "-x", ""} {
		if err := ValidateCloneURL(u); err == nil {
			t.Errorf("ValidateCloneURL(%q) accepted, want error", u)
		}
	}
}

func TestValidateCloneNameForms(t *testing.T) {
	for _, name := range []string{"repo", "my-repo_2", "UPPER"} {
		if err := ValidateCloneName(name); err != nil {
			t.Errorf("ValidateCloneName(%q) = %v, want nil", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "-x", "a/b", "a\\b", "with space"} {
		if err := ValidateCloneName(name); err == nil {
			t.Errorf("ValidateCloneName(%q) accepted, want error", name)
		}
	}
}

func TestCloneRepoLocalBare(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	work := filepath.Join(base, "work")
	runGitInTest(t, base, "init", "--bare", bare)
	runGitInTest(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
	runGitInTest(t, base, "init", work)
	mustWriteFile(t, filepath.Join(work, "README.md"), "hi\n")
	runGitInTest(t, work, "add", "README.md")
	runGitInTest(t, work, "-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "init")
	runGitInTest(t, work, "push", bare, "HEAD:refs/heads/main")

	parent := filepath.Join(base, "parent")
	mustMkdir(t, parent)
	AllowLocalCloneForTest(true)
	t.Cleanup(func() { AllowLocalCloneForTest(false) })

	dest, err := CloneRepo(context.Background(), bare, parent, "cloned")
	if err != nil {
		t.Fatalf("CloneRepo: %v", err)
	}
	if want := filepath.Join(parent, "cloned"); dest != want {
		t.Fatalf("CloneRepo dest = %q, want %q", dest, want)
	}
	if _, err := os.Stat(filepath.Join(dest, "README.md")); err != nil {
		t.Fatalf("clone missing README.md: %v", err)
	}
}

func TestCloneRepoFailureLeavesNoTempFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	parent := t.TempDir()
	AllowLocalCloneForTest(true)
	t.Cleanup(func() { AllowLocalCloneForTest(false) })

	missing := filepath.Join(t.TempDir(), "no-such-repo")
	if _, err := CloneRepo(context.Background(), missing, parent, "broken"); err == nil {
		t.Fatal("CloneRepo of a missing source succeeded, want error")
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed clone left %d entries in the parent folder, want none", len(entries))
	}
}

// browseEntryNames returns the entry names of a browsing result.
func browseEntryNames(entries []DirectoryEntry) []string {
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name
	}
	return names
}

// writeOpenCodeProject writes one legacy storage/project JSON file.
func writeOpenCodeProject(t *testing.T, path, worktree, vcs string, updated int64) {
	t.Helper()
	payload := map[string]any{
		"worktree": worktree,
		"vcs":      vcs,
		"time":     map[string]int64{"updated": updated},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// runGitInTest runs one git command in dir and fails the test on error.
func runGitInTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
