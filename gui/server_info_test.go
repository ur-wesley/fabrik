package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

func newCloneTestService(t *testing.T) (*ServerInfoService, string) {
	t.Helper()
	root := t.TempDir()
	return newServerInfoService([]string{root}, true, false, "test", nil), root
}

func TestCloneRepoValidation(t *testing.T) {
	svc, root := newCloneTestService(t)
	outside := t.TempDir()
	existing := filepath.Join(root, "exists")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		url       string
		parentDir string
		repoName  string
	}{
		{"file scheme", "file:///tmp/repo", root, "repo"},
		{"ext helper", "ext::sh -c touch% /tmp/pwned", root, "repo"},
		{"leading dash url", "-uplink=evil", root, "repo"},
		{"leading dash name", "https://example.com/r.git", root, "-x"},
		{"dotdot name", "https://example.com/r.git", root, "../x"},
		{"nested name", "https://example.com/r.git", root, "a/b"},
		{"parent outside roots", "https://example.com/r.git", outside, "repo"},
		{"existing dest", "https://example.com/r.git", root, "exists"},
		{"whitespace in url", "https://example.com/r .git", root, "repo"},
		{"control char in url", "https://example.com/r\n.git", root, "repo"},
		{"scp leading dash host", "user@-host:repo.git", root, "repo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.CloneRepo(context.Background(), tt.url, tt.parentDir, tt.repoName); err == nil {
				t.Fatalf("CloneRepo(%q, %q, %q) succeeded, want error", tt.url, tt.parentDir, tt.repoName)
			}
		})
	}
}

func TestCloneURLAcceptsSupportedForms(t *testing.T) {
	for _, u := range []string{
		"https://example.com/org/repo.git",
		"ssh://git@example.com/org/repo.git",
		"git@example.com:org/repo.git",
	} {
		if err := validateCloneURL(u); err != nil {
			t.Errorf("validateCloneURL(%q) = %v, want nil", u, err)
		}
	}
	for _, u := range []string{"http://example.com/r.git", "git://example.com/r.git", "file:///x", "ext::sh", "-x"} {
		if err := validateCloneURL(u); err == nil {
			t.Errorf("validateCloneURL(%q) accepted, want error", u)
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
	runGit(t, base, "init", "--bare", bare)
	runGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
	runGit(t, base, "init", work)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, work, "add", "README.md")
	runGit(t, work, "-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "init")
	runGit(t, work, "push", bare, "HEAD:refs/heads/main")

	svc, root := newCloneTestService(t)
	allowLocalCloneForTest = true
	t.Cleanup(func() { allowLocalCloneForTest = false })

	dest, err := svc.CloneRepo(context.Background(), bare, root, "cloned")
	if err != nil {
		t.Fatalf("CloneRepo: %v", err)
	}
	if want := filepath.Join(root, "cloned"); dest != want {
		t.Fatalf("CloneRepo dest = %q, want %q", dest, want)
	}
	if _, err := os.Stat(filepath.Join(dest, "README.md")); err != nil {
		t.Fatalf("clone missing README.md: %v", err)
	}
}

func TestCloneRepoRemovesPartialDestOnFailure(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	svc, root := newCloneTestService(t)
	allowLocalCloneForTest = true
	t.Cleanup(func() { allowLocalCloneForTest = false })

	missing := filepath.Join(t.TempDir(), "no-such-repo")
	if _, err := svc.CloneRepo(context.Background(), missing, root, "broken"); err == nil {
		t.Fatal("CloneRepo of a missing source succeeded, want error")
	}
	if _, err := os.Stat(filepath.Join(root, "broken")); !os.IsNotExist(err) {
		t.Fatalf("partial dest left behind: stat err = %v", err)
	}
}

func TestServerInfoInfo(t *testing.T) {
	svc, root := newCloneTestService(t)
	info := svc.Info()
	if info.OS == "" || info.Arch == "" || info.Hostname == "" {
		t.Fatalf("Info() = %+v, want OS/Arch/Hostname set", info)
	}
	if info.AppVersion != "test" || !info.Terminal {
		t.Fatalf("Info() = %+v, want app_version test and terminal true", info)
	}
	if len(info.Roots) != 1 || info.Roots[0] != root {
		t.Fatalf("Info().Roots = %v, want [%s]", info.Roots, root)
	}
}

func TestServerInfoReportsPortForwardFlag(t *testing.T) {
	if newServerInfoService(nil, false, false, "test", nil).Info().PortForward {
		t.Fatal("Info().PortForward = true, want false")
	}
	if !newServerInfoService(nil, false, true, "test", nil).Info().PortForward {
		t.Fatal("Info().PortForward = false, want true")
	}
}

func TestServerInfoSandboxMetadata(t *testing.T) {
	t.Setenv("FABRIK_SANDBOX", "1")
	t.Setenv("FABRIK_SANDBOX_PROFILE", "dind")
	info := newServerInfoService(nil, false, false, "test", nil).Info()
	if !info.Sandbox {
		t.Fatal("Info().Sandbox = false with FABRIK_SANDBOX=1, want true")
	}
	if info.SandboxProfile != "dind" {
		t.Fatalf("Info().SandboxProfile = %q, want dind", info.SandboxProfile)
	}
}

func TestServerInfoToolsReportsInstalled(t *testing.T) {
	info := newServerInfoService(nil, false, false, "test", nil).Info()
	if _, err := exec.LookPath("go"); err == nil && !slices.Contains(info.Tools, "go") {
		t.Fatalf("Info().Tools = %v, want go", info.Tools)
	}
}

func TestServerInfoListListeningPortsExcludesServerPort(t *testing.T) {
	svc, _ := newCloneTestService(t)
	var got int
	svc.listPorts = func(exclude int) ([]remoteserver.ListeningPort, error) {
		got = exclude
		return nil, nil
	}
	if _, err := svc.ListListeningPorts(); err != nil {
		t.Fatal(err)
	}
	if got != 0 {
		t.Fatalf("exclude port = %d, want 0 when no getter is set", got)
	}
	svc.listenPort = func() int { return 7420 }
	if _, err := svc.ListListeningPorts(); err != nil {
		t.Fatal(err)
	}
	if got != 7420 {
		t.Fatalf("exclude port = %d, want 7420", got)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestCloneEnvSetsNonInteractiveDefaults(t *testing.T) {
	env := cloneEnv([]string{"PATH=/bin"})
	for _, want := range []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=20",
		"GCM_INTERACTIVE=Never",
		"GIT_ASKPASS=",
		"PATH=/bin",
	} {
		if !slices.Contains(env, want) {
			t.Errorf("cloneEnv missing %q in %v", want, env)
		}
	}
}

func TestCloneEnvKeepsOperatorSettings(t *testing.T) {
	env := cloneEnv([]string{"GIT_SSH_COMMAND=ssh -i /keys/deploy", "GIT_ASKPASS=/usr/bin/askpass"})
	if !slices.Contains(env, "GIT_SSH_COMMAND=ssh -i /keys/deploy") {
		t.Errorf("operator GIT_SSH_COMMAND was overridden: %v", env)
	}
	if !slices.Contains(env, "GIT_ASKPASS=/usr/bin/askpass") {
		t.Errorf("operator GIT_ASKPASS was overridden: %v", env)
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, "GIT_SSH_COMMAND=") && kv != "GIT_SSH_COMMAND=ssh -i /keys/deploy" {
			t.Errorf("duplicate GIT_SSH_COMMAND: %v", env)
		}
	}
	if !slices.Contains(env, "GIT_TERMINAL_PROMPT=0") {
		t.Errorf("GIT_TERMINAL_PROMPT=0 must always be set: %v", env)
	}
}

func TestCloneErrorAddsAccessHint(t *testing.T) {
	err := cloneError(
		errors.New("exit status 128"),
		[]byte("git@git.example.com: Permission denied (publickey).\nfatal: Could not read from remote repository."),
		"git@git.example.com:org/repo.git",
	)
	want := "the server needs git access to this host. Run `ssh git.example.com` or configure credentials once on the server"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("access failure message = %q, want hint %q", err, want)
	}

	plain := cloneError(errors.New("exit status 128"), []byte("fatal: destination path already exists"), "https://example.com/r.git")
	if strings.Contains(plain.Error(), "needs git access") {
		t.Fatalf("non-access failure got the access hint: %q", plain)
	}
}

func TestCloneHostExtraction(t *testing.T) {
	cases := map[string]string{
		"git@github.com:org/r.git":        "github.com",
		"https://example.com/a/b.git":     "example.com",
		"https://user@example.com:8443/x": "example.com",
		"ssh://git@host.example:2222/org": "host.example",
		"https://user@-h/x":               "-h",
	}
	for url, want := range cases {
		if got := cloneHost(url); got != want {
			t.Errorf("cloneHost(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestCloneURLRejectsDashHostAfterAt(t *testing.T) {
	for _, u := range []string{"https://user@-host/x", "ssh://git@-evil/r", "git@-evil:r.git"} {
		if err := validateCloneURL(u); err == nil {
			t.Errorf("validateCloneURL(%q) accepted a host starting with '-'", u)
		}
	}
}

func TestCloneFailureLeavesNoTempFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	svc, root := newCloneTestService(t)
	allowLocalCloneForTest = true
	t.Cleanup(func() { allowLocalCloneForTest = false })

	missing := filepath.Join(t.TempDir(), "no-such-repo")
	if _, err := svc.CloneRepo(context.Background(), missing, root, "broken"); err == nil {
		t.Fatal("CloneRepo of a missing source succeeded, want error")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed clone left %d entries in the parent folder, want none", len(entries))
	}
}

// TestServerInfoToolsIncludesSandboxTools guards Component 2: the new sandbox
// tools are probed while every legacy entry stays in place and in order.
func TestServerInfoToolsIncludesSandboxTools(t *testing.T) {
	want := []string{"git", "gh", "go", "node", "bun", "python3", "uv", "playwright", "playwright-mcp", "chromium", "Xvfb", "t3", "docker"}
	if !slices.Equal(serverInfoTools, want) {
		t.Fatalf("serverInfoTools = %v, want %v", serverInfoTools, want)
	}
	for _, legacy := range []string{"git", "gh", "go", "node", "bun", "python3", "uv", "playwright", "docker"} {
		if !slices.Contains(serverInfoTools, legacy) {
			t.Fatalf("serverInfoTools = %v, missing legacy entry %q", serverInfoTools, legacy)
		}
	}
}

// isolateServerCreateProjectEnv isolates the canvas store and user-home files a
// project creation with git/fabrik initialization may touch.
func isolateServerCreateProjectEnv(t *testing.T) {
	t.Helper()
	useTempCanvasDir(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("FABRIK_HOME_DIR", filepath.Join(home, ".fabrik"))
}

// TestServerInfoCreateProjectInsideSharedRoot creates a new project inside a
// server root with git and Fabrik initialization and verifies the canvas
// project/board registration.
func TestServerInfoCreateProjectInsideSharedRoot(t *testing.T) {
	isolateServerCreateProjectEnv(t)
	svc, root := newCloneTestService(t)

	res, err := svc.CreateProject(context.Background(), "new-project", root, "New Project", true, true)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	wantPath := filepath.Join(root, "new-project")
	if res.Path != wantPath {
		t.Fatalf("CreateProject path = %q, want %q", res.Path, wantPath)
	}
	if res.Title != "New Project" {
		t.Fatalf("CreateProject title = %q, want New Project", res.Title)
	}
	if !res.GitInitialized || !res.FabrikInitialized {
		t.Fatalf("CreateProject flags = git:%v fabrik:%v, want both true", res.GitInitialized, res.FabrikInitialized)
	}
	if res.ProjectID == "" || res.BoardID == "" {
		t.Fatalf("CreateProject ids = project:%q board:%q, want both non-empty", res.ProjectID, res.BoardID)
	}
	if _, err := os.Stat(filepath.Join(res.Path, ".git")); err != nil {
		t.Fatalf("new project has no .git: %v", err)
	}
	if _, err := os.Stat(filepath.Join(res.Path, ".fabrik", "issues.db")); err != nil {
		t.Fatalf("new project has no .fabrik/issues.db: %v", err)
	}

	proj, err := canvasapi.GetProject(res.ProjectID)
	if err != nil {
		t.Fatalf("GetProject(%q): %v", res.ProjectID, err)
	}
	if proj.RepoPath == nil || *proj.RepoPath != res.Path {
		t.Fatalf("registered project repo_path = %v, want %q", proj.RepoPath, res.Path)
	}
	boards, err := canvasapi.ListBoards(res.ProjectID)
	if err != nil {
		t.Fatalf("ListBoards(%q): %v", res.ProjectID, err)
	}
	found := false
	for _, b := range boards {
		if b.ID == res.BoardID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("registered boards = %+v, want board %s", boards, res.BoardID)
	}
}

// TestServerInfoCreateProjectRejectsOutsideRoots refuses a parent folder that
// is not inside the server's shared roots.
func TestServerInfoCreateProjectRejectsOutsideRoots(t *testing.T) {
	isolateServerCreateProjectEnv(t)
	svc, _ := newCloneTestService(t)
	outside := t.TempDir()

	if _, err := svc.CreateProject(context.Background(), "escape", outside, "", false, false); err == nil {
		t.Fatal("CreateProject outside the shared roots succeeded, want error")
	}
	if _, err := os.Stat(filepath.Join(outside, "escape")); !os.IsNotExist(err) {
		t.Fatalf("outside folder was created: stat err = %v", err)
	}
}

// TestServerInfoCreateProjectRejectsEmptyParentDir refuses a missing parent
// folder instead of falling back to the host's default projects directory.
func TestServerInfoCreateProjectRejectsEmptyParentDir(t *testing.T) {
	isolateServerCreateProjectEnv(t)
	svc, _ := newCloneTestService(t)

	_, err := svc.CreateProject(context.Background(), "new-project", "", "", false, false)
	if err == nil {
		t.Fatal("CreateProject with empty parentDir succeeded, want error")
	}
	if !strings.Contains(err.Error(), "parent folder is required") {
		t.Fatalf("CreateProject empty parentDir error = %q, want parent folder is required", err)
	}
}

// TestServerInfoCreateProjectRejectsInvalidNames refuses traversal and nested
// names before creating any folder.
func TestServerInfoCreateProjectRejectsInvalidNames(t *testing.T) {
	isolateServerCreateProjectEnv(t)
	svc, root := newCloneTestService(t)

	for _, name := range []string{"../evil", "a/b", ""} {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.CreateProject(context.Background(), name, root, "", false, false); err == nil {
				t.Fatalf("CreateProject name %q succeeded, want error", name)
			}
		})
	}
}

// TestServerInfoCreateProjectRejectsExistingDestination refuses to overwrite an
// existing folder.
func TestServerInfoCreateProjectRejectsExistingDestination(t *testing.T) {
	isolateServerCreateProjectEnv(t)
	svc, root := newCloneTestService(t)
	existing := filepath.Join(root, "existing")
	mustMkdirAll(t, existing)
	marker := filepath.Join(existing, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := svc.CreateProject(context.Background(), "existing", root, "", false, false)
	if err == nil {
		t.Fatal("CreateProject over an existing folder succeeded, want error")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("CreateProject existing destination error = %q, want already exists", err)
	}
	body, readErr := os.ReadFile(marker)
	if readErr != nil || string(body) != "keep" {
		t.Fatalf("existing destination was modified: body=%q err=%v", body, readErr)
	}
}

func TestServerInfoBrowseDirectoriesSingleRoot(t *testing.T) {
	svc, root := newCloneTestService(t)
	resolved := resolveTestRoot(t, root)
	mustMkdirAll(t, filepath.Join(root, "alpha"))
	mustMkdirAll(t, filepath.Join(root, "beta", ".git"))
	mustMkdirAll(t, filepath.Join(root, ".hidden"))
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := svc.BrowseDirectories("", false)
	if err != nil {
		t.Fatalf("BrowseDirectories(\"\"): %v", err)
	}
	if res.CurrentDir != resolved {
		t.Fatalf("CurrentDir = %q, want the single root %q", res.CurrentDir, resolved)
	}
	if res.ParentDir != "" {
		t.Fatalf("ParentDir = %q, want empty for the root listing", res.ParentDir)
	}
	if len(res.Roots) != 1 || res.Roots[0] != resolved {
		t.Fatalf("Roots = %v, want [%s]", res.Roots, resolved)
	}
	if names := serverBrowseNames(res.Entries); !slices.Equal(names, []string{"alpha", "beta"}) {
		t.Fatalf("entries = %v, want [alpha beta]", names)
	}

	res, err = svc.BrowseDirectories(filepath.Join(root, "beta"), false)
	if err != nil {
		t.Fatalf("BrowseDirectories(beta): %v", err)
	}
	if res.CurrentDir != filepath.Join(resolved, "beta") {
		t.Fatalf("CurrentDir = %q, want %q", res.CurrentDir, filepath.Join(resolved, "beta"))
	}
	if res.ParentDir != resolved {
		t.Fatalf("ParentDir = %q, want %q", res.ParentDir, resolved)
	}
	if len(res.Entries) != 0 {
		t.Fatalf("entries = %+v, want none inside beta", res.Entries)
	}

	res, err = svc.BrowseDirectories(root, true)
	if err != nil {
		t.Fatalf("BrowseDirectories(showHidden): %v", err)
	}
	if names := serverBrowseNames(res.Entries); !slices.Equal(names, []string{".hidden", "alpha", "beta"}) {
		t.Fatalf("showHidden entries = %v, want [.hidden alpha beta]", names)
	}

	res, err = svc.BrowseDirectories(resolved, false)
	if err != nil {
		t.Fatalf("BrowseDirectories(root): %v", err)
	}
	if res.ParentDir != "" {
		t.Fatalf("ParentDir = %q, want empty at the root boundary", res.ParentDir)
	}
}

func TestServerInfoBrowseDirectoriesMarksFabrikRepos(t *testing.T) {
	svc, root := newCloneTestService(t)
	resolved := resolveTestRoot(t, root)
	mustMkdirAll(t, filepath.Join(root, "fabrik-only", ".fabrik"))
	mustMkdirAll(t, filepath.Join(root, "both", ".git"))
	mustMkdirAll(t, filepath.Join(root, "both", ".fabrik"))
	mustMkdirAll(t, filepath.Join(root, "plain"))

	res, err := svc.BrowseDirectories("", false)
	if err != nil {
		t.Fatalf("BrowseDirectories(\"\"): %v", err)
	}
	byName := make(map[string]ServerDirEntry, len(res.Entries))
	for _, e := range res.Entries {
		byName[e.Name] = e
	}
	fabrikOnly, ok := byName["fabrik-only"]
	if !ok {
		t.Fatalf("missing fabrik-only entry in %+v", res.Entries)
	}
	if !fabrikOnly.HasFabrik || fabrikOnly.IsGitRepo {
		t.Fatalf("fabrik-only = %+v, want HasFabrik=true IsGitRepo=false", fabrikOnly)
	}
	if fabrikOnly.Path != filepath.Join(resolved, "fabrik-only") {
		t.Fatalf("fabrik-only path = %q, want %q", fabrikOnly.Path, filepath.Join(resolved, "fabrik-only"))
	}
	both, ok := byName["both"]
	if !ok {
		t.Fatalf("missing both entry in %+v", res.Entries)
	}
	if !both.HasFabrik || !both.IsGitRepo {
		t.Fatalf("both = %+v, want HasFabrik=true IsGitRepo=true", both)
	}
	plain, ok := byName["plain"]
	if !ok {
		t.Fatalf("missing plain entry in %+v", res.Entries)
	}
	if plain.HasFabrik || plain.IsGitRepo {
		t.Fatalf("plain = %+v, want HasFabrik=false IsGitRepo=false", plain)
	}

	direct := serverDirEntry(filepath.Join(root, "fabrik-only"), "fabrik-only")
	if !direct.HasFabrik || direct.IsGitRepo {
		t.Fatalf("serverDirEntry(fabrik-only) = %+v, want HasFabrik=true IsGitRepo=false", direct)
	}
	if plainDirect := serverDirEntry(filepath.Join(root, "plain"), "plain"); plainDirect.HasFabrik {
		t.Fatalf("serverDirEntry(plain) = %+v, want HasFabrik=false", plainDirect)
	}
}

func TestServerInfoBrowseDirectoriesAboveRootFallsBack(t *testing.T) {
	svc, root := newCloneTestService(t)
	resolved := resolveTestRoot(t, root)
	mustMkdirAll(t, filepath.Join(root, "alpha"))

	res, err := svc.BrowseDirectories(filepath.Dir(resolved), false)
	if err != nil {
		t.Fatalf("BrowseDirectories(parent of root): %v", err)
	}
	if res.CurrentDir != resolved {
		t.Fatalf("CurrentDir = %q, want the root %q when navigating above it", res.CurrentDir, resolved)
	}
	if res.ParentDir != "" {
		t.Fatalf("ParentDir = %q, want empty", res.ParentDir)
	}
	if names := serverBrowseNames(res.Entries); !slices.Equal(names, []string{"alpha"}) {
		t.Fatalf("entries = %v, want [alpha]", names)
	}
}

func TestServerInfoBrowseDirectoriesRejectsOutsideRoots(t *testing.T) {
	svc, root := newCloneTestService(t)
	mustMkdirAll(t, filepath.Join(root, "inside"))

	outside := t.TempDir()
	if _, err := svc.BrowseDirectories(outside, false); err == nil {
		t.Fatal("BrowseDirectories outside the roots succeeded, want error")
	}
	if _, err := svc.BrowseDirectories(filepath.Join(root, "inside")+string(filepath.Separator)+"..", false); err == nil {
		t.Fatal("BrowseDirectories with '..' succeeded, want error")
	}
	if _, err := svc.BrowseDirectories("relative/folder", false); err == nil {
		t.Fatal("BrowseDirectories of a relative path succeeded, want error")
	}
}

func TestServerInfoBrowseDirectoriesMultipleRoots(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	svc := newServerInfoService([]string{rootA, rootB}, true, false, "test", nil)
	resolvedA := resolveTestRoot(t, rootA)
	resolvedB := resolveTestRoot(t, rootB)
	mustMkdirAll(t, filepath.Join(rootA, "alpha"))

	res, err := svc.BrowseDirectories("", false)
	if err != nil {
		t.Fatalf("BrowseDirectories(\"\"): %v", err)
	}
	if res.CurrentDir != "" || res.ParentDir != "" {
		t.Fatalf("CurrentDir = %q, ParentDir = %q, want both empty for the root picker", res.CurrentDir, res.ParentDir)
	}
	if len(res.Roots) != 2 {
		t.Fatalf("Roots = %v, want both shared folders", res.Roots)
	}
	if names := serverBrowseNames(res.Entries); !slices.Equal(names, rootBaseNames(resolvedA, resolvedB)) {
		t.Fatalf("entries = %v, want the shared folders", names)
	}

	listed, err := svc.BrowseDirectories(resolvedA, false)
	if err != nil {
		t.Fatalf("BrowseDirectories(root A): %v", err)
	}
	if listed.CurrentDir != resolvedA {
		t.Fatalf("CurrentDir = %q, want %q", listed.CurrentDir, resolvedA)
	}
	if names := serverBrowseNames(listed.Entries); !slices.Equal(names, []string{"alpha"}) {
		t.Fatalf("entries = %v, want [alpha]", names)
	}

	above, err := svc.BrowseDirectories(filepath.Dir(resolvedB), false)
	if err != nil {
		t.Fatalf("BrowseDirectories(above root B): %v", err)
	}
	if above.CurrentDir != "" {
		t.Fatalf("CurrentDir = %q, want the root picker when navigating above a root", above.CurrentDir)
	}
	if names := serverBrowseNames(above.Entries); !slices.Equal(names, rootBaseNames(resolvedA, resolvedB)) {
		t.Fatalf("entries = %v, want the shared folders", names)
	}
}

// TestServerInfoBrowseDirectoriesMultiRootParentRoutesToPicker: browsing a root of a multi-root server reports the
// folder above it as the parent, so going up lands on the shared-folder picker instead of trapping the user inside
// the root.
func TestServerInfoBrowseDirectoriesMultiRootParentRoutesToPicker(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	svc := newServerInfoService([]string{rootA, rootB}, true, false, "test", nil)
	resolvedA := resolveTestRoot(t, rootA)
	mustMkdirAll(t, filepath.Join(rootA, "alpha"))

	inside, err := svc.BrowseDirectories(resolvedA, false)
	if err != nil {
		t.Fatalf("BrowseDirectories(root A): %v", err)
	}
	parent := filepath.Dir(resolvedA)
	if inside.ParentDir != parent {
		t.Fatalf("ParentDir = %q, want the folder above the root %q", inside.ParentDir, parent)
	}

	// Going up must show the shared folders again, which is what makes the parent usable.
	up, err := svc.BrowseDirectories(inside.ParentDir, false)
	if err != nil {
		t.Fatalf("BrowseDirectories(parent of root A): %v", err)
	}
	if up.CurrentDir != "" {
		t.Fatalf("CurrentDir = %q, want the shared-folder picker", up.CurrentDir)
	}
	if names := serverBrowseNames(up.Entries); !slices.Equal(names, rootBaseNames(resolvedA, resolveTestRoot(t, rootB))) {
		t.Fatalf("entries = %v, want the shared folders", names)
	}

	// One root inside another still walks up into the containing root.
	nested := newServerInfoService([]string{rootB, filepath.Join(rootB, "inner")}, true, false, "test", nil)
	mustMkdirAll(t, filepath.Join(rootB, "inner"))
	res, err := nested.BrowseDirectories(filepath.Join(resolveTestRoot(t, rootB), "inner"), false)
	if err != nil {
		t.Fatalf("BrowseDirectories(nested root): %v", err)
	}
	if want := resolveTestRoot(t, rootB); res.ParentDir != want {
		t.Fatalf("ParentDir = %q, want the containing root %q", res.ParentDir, want)
	}
}

// TestServerInfoBrowseDirectoriesAboveRootThroughSymlink: the roots are resolved, so the parent of a root reached
// through a symlink must be recognized as the folder above the roots.
func TestServerInfoBrowseDirectoriesAboveRootThroughSymlink(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.MkdirAll(filepath.Join(real, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	svc := newServerInfoService([]string{filepath.Join(real, "work")}, true, false, "test", nil)
	resolved := resolveTestRoot(t, filepath.Join(real, "work"))

	// The unresolved folder above the root is the link target, so it must show the root, not an error.
	res, err := svc.BrowseDirectories(link, false)
	if err != nil {
		t.Fatalf("BrowseDirectories(symlinked parent of root): %v", err)
	}
	if res.CurrentDir != resolved {
		t.Fatalf("CurrentDir = %q, want the root %q", res.CurrentDir, resolved)
	}
}

// TestServerInfoSuggestPartialRootPrefix: a partly typed shared folder is offered instead of answered with nothing,
// because its parent folder lies outside the roots.
func TestServerInfoSuggestPartialRootPrefix(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "workspace")
	mustMkdirAll(t, root)
	svc := newServerInfoService([]string{root}, true, false, "test", nil)
	resolved := resolveTestRoot(t, root)

	for _, typed := range []string{filepath.Join(base, "work"), filepath.Join(base, "WORK")} {
		res, err := svc.SuggestDirectories(typed, 0)
		if err != nil {
			t.Fatalf("SuggestDirectories(%q): %v", typed, err)
		}
		if len(res.Entries) != 1 || res.Entries[0].Path != resolved {
			t.Fatalf("SuggestDirectories(%q) = %+v, want the shared folder %q", typed, res.Entries, resolved)
		}
	}

	// Anything that matches no shared folder stays empty.
	res, err := svc.SuggestDirectories(filepath.Join(base, "nothing-here"), 0)
	if err != nil {
		t.Fatalf("SuggestDirectories(no match): %v", err)
	}
	if len(res.Entries) != 0 {
		t.Fatalf("SuggestDirectories(no match) = %+v, want no entries", res.Entries)
	}
}

// resolveTestRoot returns the symlink-resolved form the path guard uses for root.
func resolveTestRoot(t *testing.T, root string) string {
	t.Helper()
	guard, err := remoteserver.NewPathGuard([]string{root})
	if err != nil {
		t.Fatalf("NewPathGuard(%q): %v", root, err)
	}
	return guard.Roots[0]
}

// mustMkdirAll creates dir and fails the test on error.
func mustMkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// serverBrowseNames returns the entry names of a remote browsing result.
func serverBrowseNames(entries []ServerDirEntry) []string {
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name
	}
	return names
}

// rootBaseNames returns the folder names of roots, in the order the browser sorts them.
func rootBaseNames(roots ...string) []string {
	names := make([]string, len(roots))
	for i, root := range roots {
		names[i] = filepath.Base(root)
	}
	slices.SortFunc(names, func(a, b string) int {
		la, lb := strings.ToLower(a), strings.ToLower(b)
		if la != lb {
			return strings.Compare(la, lb)
		}
		return strings.Compare(a, b)
	})
	return names
}

func TestHasToolT3Fallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("FABRIK_T3_BIN", "")
	if hasTool("t3") {
		t.Fatal("hasTool(\"t3\") = true with empty PATH and no t3 binary, want false")
	}

	// Place t3 in ~/.t3/bin (outside PATH) so exec.LookPath misses and DiscoverBinary finds it.
	t3Dir := filepath.Join(home, ".t3", "bin")
	mustMkdirAll(t, t3Dir)
	t3Bin := filepath.Join(t3Dir, "t3")
	if err := os.WriteFile(t3Bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !hasTool("t3") {
		t.Fatal("hasTool(\"t3\") = false with ~/.t3/bin/t3 present, want true")
	}
}
