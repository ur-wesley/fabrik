package export

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

func gitCmd(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	full := append([]string{"-C", dir}, args...)
	//nolint:gosec // test helper with fixed git binary
	cmd := exec.CommandContext(t.Context(), "git", full...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitCmd(t, dir, args...)
	require.NoError(t, err, "git %v: %s", args, out)
	return out
}

func newTestGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustGit(t, dir, "init")
	mustGit(t, dir, "symbolic-ref", "HEAD", "refs/heads/main")
	mustGit(t, dir, "config", "user.name", "Test")
	mustGit(t, dir, "config", "user.email", "test@example.com")
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"),
		[]byte(".fabrik/*.db\n.fabrik/*.db-*\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("test\n"), 0o644))
	mustGit(t, dir, "add", ".")
	mustGit(t, dir, "commit", "-m", "init")
	return dir
}

func writeSyncConfig(t *testing.T, repo, branch string, issues, mem, canvas, autoImport bool) {
	t.Helper()
	var b strings.Builder
	b.WriteString("[sync]\n")
	b.WriteString("issues = " + boolLiteral(issues) + "\n")
	b.WriteString("memory = " + boolLiteral(mem) + "\n")
	b.WriteString("canvas = " + boolLiteral(canvas) + "\n")
	b.WriteString("auto_import = " + boolLiteral(autoImport) + "\n")
	b.WriteString("auto_export = true\n")
	if branch != "" {
		b.WriteString("branch = \"" + branch + "\"\n")
	}
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.toml"), []byte(b.String()), 0o644))
}

func boolLiteral(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func createExportedIssue(t *testing.T, ctx context.Context, repo, title string) string {
	t.Helper()
	id := createIssueOnly(t, ctx, repo, title)
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	_, err = st.ExportIssues(ctx)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	return id
}

func createIssueOnly(t *testing.T, ctx context.Context, repo, title string) string {
	t.Helper()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	iss, err := st.Create(ctx, issuestore.CreateInput{
		Title: title, Body: "body", Kind: "task", Status: "open",
	})
	require.NoError(t, err)
	require.NoError(t, st.Close())
	return iss.ID
}

func copyFileTo(t *testing.T, src, dst string) {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(src))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
	require.NoError(t, os.WriteFile(filepath.Clean(dst), body, 0o644))
}

func TestImportRepoIfChangedHashGate(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	source := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(source, ".fabrik"), 0o755))
	issueID := createExportedIssue(t, ctx, source, "imported issue")

	target := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(target, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, ".fabrik", "issues.db"), nil, 0o600))
	writeSyncConfig(t, target, "", true, true, false, true)
	copyFileTo(t, filepath.Join(source, ".fabrik", "export", "issues.jsonl"),
		filepath.Join(target, ".fabrik", "export", "issues.jsonl"))

	obs := `{"id":"o-abc12345","project":"repo","kind":"discovery","title":"pulled memory",` +
		`"body":"alpha","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}` + "\n"
	require.NoError(t, os.WriteFile(
		filepath.Join(target, ".fabrik", "export", "observations.jsonl"), []byte(obs), 0o644))

	res, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.Contains(t, res.Imported, "issues")
	assert.Contains(t, res.Imported, "memory")
	assert.Equal(t, 1, res.Observations)
	assert.False(t, res.NoOp)

	st, err := issuestore.Open(ctx, target)
	require.NoError(t, err)
	_, err = st.Get(ctx, issueID)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	list, err := memory.List(ctx, memory.ListOptions{Limit: 10})
	require.NoError(t, err)
	require.Len(t, list.Observations, 1)
	assert.Equal(t, "pulled memory", list.Observations[0].Title)

	again, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.True(t, again.NoOp)
	assert.Contains(t, again.Skipped, "issues:unchanged")
	assert.Contains(t, again.Skipped, "memory:unchanged")

	writeSyncConfig(t, target, "", true, true, false, false)
	disabled, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.True(t, disabled.NoOp)
	assert.Contains(t, disabled.Skipped, "auto_import disabled")

	// Re-enable imports but disable the memory store: a changed observations
	// file must be skipped entirely.
	writeSyncConfig(t, target, "", true, false, false, true)
	obs2 := obs + `{"id":"o-def67890","project":"repo","kind":"discovery","title":"second",` +
		`"body":"beta","created_at":"2026-01-02T00:00:00Z","updated_at":"2026-01-02T00:00:00Z"}` + "\n"
	require.NoError(t, os.WriteFile(
		filepath.Join(target, ".fabrik", "export", "observations.jsonl"), []byte(obs2), 0o644))
	skipped, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.Contains(t, skipped.Skipped, "memory disabled")
	assert.NotContains(t, skipped.Imported, "memory")
	list, err = memory.List(ctx, memory.ListOptions{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, list.Observations, 1, "disabled memory store must not import")
}

func TestSyncBranchWorktreeRoundTripKeepsActiveTreeClean(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	bare := filepath.Join(t.TempDir(), "remote.git")
	mustGit(t, filepath.Dir(bare), "init", "--bare", bare)
	mustGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	repoA := newTestGitRepo(t)
	writeSyncConfig(t, repoA, "fabrik-sync", true, false, false, true)
	mustGit(t, repoA, "add", ".fabrik/config.toml")
	mustGit(t, repoA, "commit", "-m", "sync config")
	mustGit(t, repoA, "remote", "add", "origin", bare)
	mustGit(t, repoA, "push", "origin", "main")

	issueA := createIssueOnly(t, ctx, repoA, "from repo A")
	pushed, err := SyncRepoPush(ctx, repoA)
	require.NoError(t, err)
	assert.True(t, pushed.Pushed)
	assert.Equal(t, "main", mustGit(t, repoA, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Empty(t, mustGit(t, repoA, "status", "--porcelain"),
		"orphan push must not dirty the active working tree")
	_, statErr := os.Stat(filepath.Join(repoA, ".fabrik", "export", "issues.jsonl"))
	assert.True(t, os.IsNotExist(statErr), "orphan push must not write snapshots into the active tree")

	repoB := filepath.Join(t.TempDir(), "repoB")
	mustGit(t, filepath.Dir(repoB), "clone", bare, repoB)
	require.NoError(t, os.WriteFile(filepath.Join(repoB, ".fabrik", "issues.db"), nil, 0o600))

	pulled, err := SyncRepoPull(ctx, repoB)
	require.NoError(t, err)
	assert.True(t, pulled.Pulled)
	assert.Equal(t, "main", mustGit(t, repoB, "rev-parse", "--abbrev-ref", "HEAD"))

	stB, err := issuestore.Open(ctx, repoB)
	require.NoError(t, err)
	_, err = stB.Get(ctx, issueA)
	require.NoError(t, err)
	issueB, err := stB.Create(ctx, issuestore.CreateInput{
		Title: "from repo B", Body: "body", Kind: "task", Status: "open",
	})
	require.NoError(t, err)
	require.NoError(t, stB.Close())

	pushedB, err := SyncRepoPush(ctx, repoB)
	require.NoError(t, err)
	assert.True(t, pushedB.Pushed)
	assert.Empty(t, mustGit(t, repoB, "status", "--porcelain"),
		"repo B active tree must stay clean after orphan push")

	pulledA, err := SyncRepoPull(ctx, repoA)
	require.NoError(t, err)
	assert.True(t, pulledA.Pulled)

	stA, err := issuestore.Open(ctx, repoA)
	require.NoError(t, err)
	_, err = stA.Get(ctx, issueB.ID)
	require.NoError(t, err)
	require.NoError(t, stA.Close())
	assert.Equal(t, "main", mustGit(t, repoA, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Empty(t, mustGit(t, repoA, "status", "--porcelain"))
}

func TestSyncHooksInstallRemoveNonDestructive(t *testing.T) {
	ctx := context.Background()
	repo := newTestGitRepo(t)
	hooksDir := filepath.Join(repo, ".git", "hooks")
	require.NoError(t, os.MkdirAll(hooksDir, 0o755))

	postMerge := filepath.Join(hooksDir, "post-merge")
	require.NoError(t, os.WriteFile(postMerge, []byte("#!/bin/sh\necho user-hook\n"), 0o755))

	installed, err := InstallSyncHooks(ctx, repo)
	require.NoError(t, err)
	assert.Len(t, installed, 3)

	body, err := os.ReadFile(filepath.Clean(postMerge))
	require.NoError(t, err)
	text := string(body)
	assert.Contains(t, text, "echo user-hook")
	assert.Contains(t, text, syncHookBegin)
	assert.Contains(t, text, "fabrik sync import --quiet")

	preCommit := filepath.Join(hooksDir, "pre-commit")
	preBody, err := os.ReadFile(filepath.Clean(preCommit))
	require.NoError(t, err)
	assert.Contains(t, string(preBody), "fabrik sync export --quiet")

	removed, err := RemoveSyncHooks(ctx, repo)
	require.NoError(t, err)
	assert.NotEmpty(t, removed)

	body, err = os.ReadFile(filepath.Clean(postMerge))
	require.NoError(t, err)
	text = string(body)
	assert.Contains(t, text, "echo user-hook")
	assert.NotContains(t, text, syncHookBegin)
	assert.NotContains(t, text, "fabrik sync import")
}
