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
