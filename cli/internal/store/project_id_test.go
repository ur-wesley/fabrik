package store

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeGitRemote(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "  ", ""},
		{"https credentials and dotgit", "https://user:secret@github.com/Owner/Repo.git", "github.com/Owner/Repo"},
		{"https trailing slash", "https://github.com/Owner/Repo/", "github.com/Owner/Repo"},
		{"https no dotgit", "https://github.com/Owner/Repo", "github.com/Owner/Repo"},
		{"scp style", "git@github.com:Owner/Repo.git", "github.com/Owner/Repo"},
		{"scp style with user", "deploy@example.com:org/repo.git", "example.com/org/repo"},
		{"ssh url", "ssh://git@github.com/Owner/Repo.git", "github.com/Owner/Repo"},
		{"nested group", "git@gitlab.com:group/sub/repo.git", "gitlab.com/group/sub/repo"},
		{"host only", "https://github.com", "github.com"},
		{"local relative", "repo.git", "repo"},
		{"file url", "file:///srv/git/repo.git", "/srv/git/repo"},
		{"uppercase host", "https://GitHub.COM/Owner/Repo.git", "github.com/Owner/Repo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, NormalizeGitRemote(tc.in))
		})
	}
}

func TestResolveProjectIdentityWithoutGit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cool-repo")
	require.NoError(t, os.MkdirAll(root, 0o755))

	identity := ResolveProjectIdentity(context.Background(), root)
	abs, err := filepath.Abs(root)
	require.NoError(t, err)
	require.Equal(t, "cool-repo", identity.Slug)
	require.Equal(t, filepath.Clean(abs), identity.LocalPath)
	require.Empty(t, identity.Remote)
}

func TestResolveProjectIdentityWithGitRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := filepath.Join(t.TempDir(), "sample-repo")
	require.NoError(t, os.MkdirAll(root, 0o755))
	initCmd := exec.CommandContext(t.Context(), "git", "init", root)
	if err := initCmd.Run(); err != nil {
		t.Skipf("git init failed: %v", err)
	}
	remoteCmd := exec.CommandContext(t.Context(), "git", "-C", root, "remote", "add", "origin",
		"https://user:secret@github.com/Acme/Sample.git")
	require.NoError(t, remoteCmd.Run())

	identity := ResolveProjectIdentity(context.Background(), root)
	require.Equal(t, "github.com/Acme/Sample", identity.Remote)
	require.Equal(t, "sample-repo", identity.Slug)
	require.NotEmpty(t, identity.LocalPath)
}

func TestProjectRegistryRegisterAndLookup(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())

	first := ProjectIdentity{
		Remote:    "https://user:secret@github.com/Acme/Repo.git",
		Slug:      "repo",
		LocalPath: filepath.Join(t.TempDir(), "repo"),
	}
	require.NoError(t, RegisterLocalProject(first))

	got, ok, err := LookupLocalProject("git@github.com:Acme/Repo.git", "repo")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "github.com/Acme/Repo", got.Remote)
	require.Equal(t, "repo", got.Slug)
	require.Equal(t, first.LocalPath, got.LocalPath)

	missing, ok, err := LookupLocalProject("github.com/Acme/Repo", "other")
	require.NoError(t, err)
	require.False(t, ok)
	require.Empty(t, missing)
}

func TestProjectRegistryReplacesSameIdentity(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())

	first := ProjectIdentity{
		Remote:    "git@github.com:Acme/Repo.git",
		Slug:      "repo",
		LocalPath: filepath.Join(t.TempDir(), "a"),
	}
	second := ProjectIdentity{
		Remote:    "https://github.com/Acme/Repo",
		Slug:      "repo",
		LocalPath: filepath.Join(t.TempDir(), "b"),
	}
	require.NoError(t, RegisterLocalProject(first))
	require.NoError(t, RegisterLocalProject(second))

	got, ok, err := LookupLocalProject("github.com/Acme/Repo", "repo")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, second.LocalPath, got.LocalPath)

	raw, err := os.ReadFile(filepath.Join(os.Getenv("FABRIK_MEMORY_DIR"), projectRegistryName))
	require.NoError(t, err)
	var doc projectRegistryDocument
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.Len(t, doc.Projects, 1)
	require.Equal(t, projectRegistryVersion, doc.Version)
}

func TestProjectRegistryKeepsDistinctSlugs(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())

	require.NoError(t, RegisterLocalProject(ProjectIdentity{
		Remote: "github.com/Acme/One", Slug: "one", LocalPath: filepath.Join(t.TempDir(), "one"),
	}))
	require.NoError(t, RegisterLocalProject(ProjectIdentity{
		Remote: "github.com/Acme/Two", Slug: "two", LocalPath: filepath.Join(t.TempDir(), "two"),
	}))

	if _, ok, err := LookupLocalProject("github.com/Acme/One", "one"); err != nil || !ok {
		t.Fatalf("lookup one: ok=%v err=%v", ok, err)
	}
	if _, ok, err := LookupLocalProject("github.com/Acme/Two", "two"); err != nil || !ok {
		t.Fatalf("lookup two: ok=%v err=%v", ok, err)
	}
}

func TestProjectRegistryEmptySlugRejected(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	require.Error(t, RegisterLocalProject(ProjectIdentity{}))
}

func TestProjectRegistryCorruptFileReportsError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, projectRegistryName), []byte("{not-json"), 0o600))

	_, _, err := LookupLocalProject("github.com/Acme/Repo", "repo")
	require.Error(t, err)
	require.Error(t, RegisterLocalProject(ProjectIdentity{Slug: "repo", LocalPath: dir}))
}
