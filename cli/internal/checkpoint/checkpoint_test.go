package checkpoint

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	beforeRef = "refs/fabrik/checkpoints/s/m/before"
	afterRef  = "refs/fabrik/checkpoints/s/m/after"
)

func runGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	out, err := gitCmd(context.Background(), repo, args...).CombinedOutput()
	require.NoErrorf(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, repo, name, content string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func readFile(t *testing.T, repo, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(name)))
	require.NoError(t, err)
	return string(data)
}

// initRepo creates a throw-away git repo with one commit holding a.txt="1".
func initRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	runGit(t, repo, "-c", "init.defaultBranch=main", "init", "-q")
	runGit(t, repo, "config", "user.name", "Test User")
	runGit(t, repo, "config", "user.email", "test@localhost")
	runGit(t, repo, "config", "commit.gpgsign", "false")
	runGit(t, repo, "config", "core.autocrlf", "false")
	writeFile(t, repo, "a.txt", "1\n")
	runGit(t, repo, "add", "--", "a.txt")
	runGit(t, repo, "commit", "-q", "-m", "init")
	return repo
}

func TestAvailableOnRepoAndTempDir(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()
	assert.True(t, Available(ctx, repo))
	assert.False(t, Available(ctx, t.TempDir()))
	assert.False(t, Available(ctx, ""))
}

func TestRootResolvesGitTopLevel(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	sub := filepath.Join(repo, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))

	root, err := Root(ctx, sub)
	require.NoError(t, err)
	wantRepo, evalErr := filepath.EvalSymlinks(repo)
	require.NoError(t, evalErr)
	assert.Equal(t, filepath.Clean(wantRepo), root, "a subdirectory resolves to the work-tree top level")

	_, err = Root(ctx, t.TempDir())
	require.ErrorIs(t, err, ErrNotGit)
}

func TestSnapshotNonGitReturnsErrNotGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	sha, err := Snapshot(context.Background(), t.TempDir(), beforeRef)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNotGit), "want ErrNotGit, got %v", err)
	assert.Empty(t, sha)
}

func TestSnapshotLeavesIndexAndHeadUntouched(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	writeFile(t, repo, "a.txt", "2\n")
	runGit(t, repo, "add", "--", "a.txt")
	headBefore := runGit(t, repo, "rev-parse", "HEAD")
	cachedBefore := runGit(t, repo, "diff", "--cached")

	sha, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)
	require.NotEmpty(t, sha)

	assert.Equal(t, headBefore, runGit(t, repo, "rev-parse", "HEAD"), "HEAD must not move")
	assert.Equal(t, cachedBefore, runGit(t, repo, "diff", "--cached"), "user index must not change")
	assert.Equal(t, sha, runGit(t, repo, "rev-parse", beforeRef))
	assert.Equal(t, "fabrik checkpoint s m before", runGit(t, repo, "log", "-1", "--format=%s", beforeRef))
	assert.Equal(t, "fabrik", runGit(t, repo, "log", "-1", "--format=%an", beforeRef))
	assert.Equal(t, "fabrik@localhost", runGit(t, repo, "log", "-1", "--format=%ae", beforeRef))
	assert.Equal(t, "fabrik", runGit(t, repo, "log", "-1", "--format=%cn", beforeRef))
	assert.Equal(t, "fabrik@localhost", runGit(t, repo, "log", "-1", "--format=%ce", beforeRef))
}

func TestChangesAndDiffBetweenSnapshots(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "b.txt", "hello\n")

	after, err := Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)
	require.NotEqual(t, before, after)

	changed, err := Changes(ctx, repo, before, after)
	require.NoError(t, err)
	assert.Equal(t, []ChangedFile{
		{Path: "a.txt", Status: "M", Adds: 1, Dels: 1},
		{Path: "b.txt", Status: "A", Adds: 1, Dels: 0},
	}, changed)

	diff, err := Diff(ctx, repo, before, after, []string{"b.txt"})
	require.NoError(t, err)
	assert.Contains(t, diff, "+++ b/b.txt")
	assert.NotContains(t, diff, "a.txt")

	whole, err := Diff(ctx, repo, before, after, nil)
	require.NoError(t, err)
	assert.Contains(t, whole, "+++ b/b.txt")
	assert.Contains(t, whole, "a.txt")
}

func TestChangesReportsDeletedFile(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(repo, "a.txt")))
	after, err := Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	changed, err := Changes(ctx, repo, before, after)
	require.NoError(t, err)
	assert.Equal(t, []ChangedFile{{Path: "a.txt", Status: "D", Adds: 0, Dels: 1}}, changed)
}

func TestRestoreRespectsGitignoreAndUntracked(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	writeFile(t, repo, ".gitignore", "ignored/\n")
	runGit(t, repo, "add", "--", ".gitignore")
	runGit(t, repo, "commit", "-q", "-m", "gitignore")

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "new.txt", "new\n")
	writeFile(t, repo, "ignored/x.txt", "x\n")

	_, err = Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	restored, err := RestorePaths(ctx, repo, before, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt", "new.txt"}, restored)

	assert.Equal(t, "1", strings.TrimSpace(readFile(t, repo, "a.txt")))
	_, statErr := os.Stat(filepath.Join(repo, "new.txt"))
	assert.True(t, os.IsNotExist(statErr), "untracked restored path should be deleted, got %v", statErr)
	assert.Equal(t, "x\n", readFile(t, repo, "ignored/x.txt"), "gitignored files stay untouched")
}

func TestRestoreSinglePath(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "b.txt", "b\n")
	_, err = Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	restored, err := RestorePaths(ctx, repo, before, []string{"a.txt"})
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt"}, restored)
	assert.Equal(t, "1", strings.TrimSpace(readFile(t, repo, "a.txt")))
	assert.Equal(t, "b\n", readFile(t, repo, "b.txt"), "unnamed paths must not change")
}

func TestRestoreRejectsEscapingPaths(t *testing.T) {
	repo := initRepo(t)
	before, err := Snapshot(context.Background(), repo, beforeRef)
	require.NoError(t, err)

	for _, bad := range []string{"../outside.txt", filepath.Join(repo, "a.txt"), ""} {
		_, rerr := RestorePaths(context.Background(), repo, before, []string{bad})
		require.Errorf(t, rerr, "path %q must be rejected", bad)
	}
}

func TestDropRefsRemovesPrefix(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	_, err := Snapshot(ctx, repo, "refs/fabrik/checkpoints/s/m1/before")
	require.NoError(t, err)
	_, err = Snapshot(ctx, repo, "refs/fabrik/checkpoints/s/m2/after")
	require.NoError(t, err)
	_, err = Snapshot(ctx, repo, "refs/fabrik/checkpoints/other/m/after")
	require.NoError(t, err)

	require.NotEmpty(t, runGit(t, repo, "for-each-ref", "refs/fabrik/checkpoints/s/"))

	require.NoError(t, DropRefs(ctx, repo, "refs/fabrik/checkpoints/s/"))

	assert.Empty(t, runGit(t, repo, "for-each-ref", "refs/fabrik/checkpoints/s/"))
	assert.NotEmpty(t, runGit(t, repo, "for-each-ref", "refs/fabrik/checkpoints/other/"))

	require.Error(t, DropRefs(ctx, repo, "heads/"), "prefix outside refs/ must be rejected")
}

// indexPath returns the absolute path of the repository's real index file.
func indexPath(t *testing.T, repo string) string {
	t.Helper()
	out := runGit(t, repo, "rev-parse", "--git-path", "index")
	if filepath.IsAbs(out) {
		return out
	}
	return filepath.Join(repo, filepath.FromSlash(out))
}

func TestChangesAndRestoreNonASCIIAndSpaces(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	writeFile(t, repo, "bär.txt", "1\n")
	writeFile(t, repo, "my file.txt", "1\n")
	runGit(t, repo, "add", "-A", "--", ".")
	runGit(t, repo, "commit", "-q", "-m", "unicode")

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "bär.txt", "2\n")
	writeFile(t, repo, "my file.txt", "2\n")
	writeFile(t, repo, "neu ü.txt", "3\n")
	after, err := Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	changed, err := Changes(ctx, repo, before, after)
	require.NoError(t, err)
	assert.Equal(t, []ChangedFile{
		{Path: "bär.txt", Status: "M", Adds: 1, Dels: 1},
		{Path: "my file.txt", Status: "M", Adds: 1, Dels: 1},
		{Path: "neu ü.txt", Status: "A", Adds: 1, Dels: 0},
	}, changed)

	restored, err := RestorePaths(ctx, repo, before, nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"bär.txt", "my file.txt", "neu ü.txt"}, restored)

	assert.Equal(t, "1\n", readFile(t, repo, "bär.txt"), "non-ASCII path must be restored")
	assert.Equal(t, "1\n", readFile(t, repo, "my file.txt"), "path with a space must be restored")
	_, statErr := os.Stat(filepath.Join(repo, "neu ü.txt"))
	assert.True(t, os.IsNotExist(statErr), "added non-ASCII path must be deleted, got %v", statErr)
}

func TestRestoreRejectsGitDirPaths(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	configPath := filepath.Join(repo, ".git", "config")
	orig, err := os.ReadFile(configPath)
	require.NoError(t, err)

	for _, bad := range []string{".git", ".git/config", ".GIT/config", "sub/.git/hooks/pre-commit"} {
		_, rerr := RestorePaths(ctx, repo, before, []string{bad})
		require.Errorf(t, rerr, "path %q must be rejected", bad)
	}

	after, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Equal(t, orig, after, ".git/config must stay untouched")
}

func TestRestoreRejectsWindowsGitAliases(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	configPath := filepath.Join(repo, ".git", "config")
	orig, err := os.ReadFile(configPath)
	require.NoError(t, err)

	// Win32 and the short-name API both fold these onto the git directory.
	for _, bad := range []string{".git./config", ".git /config", "GIT~1/config", "sub/.git./x"} {
		_, rerr := RestorePaths(ctx, repo, before, []string{bad})
		require.Errorf(t, rerr, "path %q must be rejected", bad)
	}

	after, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Equal(t, orig, after, ".git/config must stay untouched")
}

func TestSnapshotWithEmbeddedRepoWithoutCommit(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	runGit(t, repo, "-c", "init.defaultBranch=main", "init", "-q", "sub")
	writeFile(t, repo, "sub/x.txt", "x\n")
	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "b.txt", "b\n")

	sha, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err, "an embedded repository without a commit must not fail the snapshot")
	assert.Equal(t, "2", runGit(t, repo, "show", sha+":a.txt"), "other changes are still captured")
	assert.Equal(t, "b", runGit(t, repo, "show", sha+":b.txt"))
	tree := runGit(t, repo, "ls-tree", "-r", "--name-only", sha)
	assert.NotContains(t, tree, "sub", "the embedded repository stays opaque")
}

func TestSnapshotWithEmbeddedRepoWithCommit(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	sub := filepath.Join(repo, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	runGit(t, sub, "-c", "init.defaultBranch=main", "init", "-q", ".")
	runGit(t, sub, "config", "user.name", "Sub User")
	runGit(t, sub, "config", "user.email", "sub@localhost")
	runGit(t, sub, "config", "commit.gpgsign", "false")
	writeFile(t, repo, "sub/x.txt", "x\n")
	runGit(t, sub, "add", "-A", "--", ".")
	runGit(t, sub, "commit", "-q", "-m", "sub")

	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "b.txt", "b\n")

	sha, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err, "an embedded repository with a commit must not fail the snapshot")
	assert.Equal(t, "2", runGit(t, repo, "show", sha+":a.txt"))
	assert.Equal(t, "b", runGit(t, repo, "show", sha+":b.txt"))
	assert.Empty(t, runGit(t, repo, "ls-tree", "-r", "--name-only", sha, "--", "sub"),
		"the embedded repository is not turned into a gitlink")
}

func TestRestorePartialReportsRestoredAndError(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "b.txt", "b\n")
	_, err = Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	// b.txt became a directory after the snapshot: it can never be deleted as a file,
	// and that per-path failure must not abort the other restores.
	require.NoError(t, os.Remove(filepath.Join(repo, "b.txt")))
	writeFile(t, repo, "b.txt/keep.txt", "keep\n")

	restored, rerr := RestorePaths(ctx, repo, before, []string{"a.txt", "b.txt"})
	require.Error(t, rerr, "a path that is a directory must be reported")
	assert.Equal(t, []string{"a.txt"}, restored, "the other paths are still restored")
	assert.Equal(t, "1", strings.TrimSpace(readFile(t, repo, "a.txt")))
	assert.Equal(t, "keep\n", readFile(t, repo, "b.txt/keep.txt"), "the directory is left alone")
}

func TestDiffIgnoresUserGitConfig(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	writeFile(t, repo, "Größe.txt", "1\n")
	runGit(t, repo, "add", "-A", "--", ".")
	runGit(t, repo, "commit", "-q", "-m", "unicode")

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)
	writeFile(t, repo, "Größe.txt", "2\n")
	after, err := Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	// A user config that would otherwise change the patch the UI shows.
	runGit(t, repo, "config", "diff.noprefix", "true")
	runGit(t, repo, "config", "core.quotePath", "true")

	diff, err := Diff(ctx, repo, before, after, []string{"Größe.txt"})
	require.NoError(t, err)
	assert.Contains(t, diff, "--- a/Größe.txt", "the diff keeps its a/ prefix whatever the user configured")
	assert.Contains(t, diff, "+++ b/Größe.txt")
	assert.NotContains(t, diff, "\\303", "the path is not octal-escaped")
}

func TestSnapshotDoesNotModifyRealIndexFile(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	writeFile(t, repo, "a.txt", "2\n")
	runGit(t, repo, "add", "--", "a.txt")

	idx := indexPath(t, repo)
	before, err := os.ReadFile(idx)
	require.NoError(t, err)

	_, err = Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	after, err := os.ReadFile(idx)
	require.NoError(t, err)
	assert.Equal(t, before, after, "snapshot must not write the user's index file")
}

func TestSnapshotWorksWithoutRealIndexFile(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	require.NoError(t, os.Remove(indexPath(t, repo)))
	writeFile(t, repo, "b.txt", "b\n")

	sha, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)
	require.NotEmpty(t, sha)

	tree := runGit(t, repo, "ls-tree", "-r", "--name-only", sha)
	assert.Contains(t, tree, "a.txt")
	assert.Contains(t, tree, "b.txt")
}

func TestRestoreFromSubdirectoryArgument(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	sub := filepath.Join(repo, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "sub/x.txt", "x\n")
	_, err = Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	restored, err := RestorePaths(ctx, sub, before, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt", "sub/x.txt"}, restored)

	assert.Equal(t, "1\n", readFile(t, repo, "a.txt"), "changes above the subdirectory must be restored")
	_, statErr := os.Stat(filepath.Join(sub, "x.txt"))
	assert.True(t, os.IsNotExist(statErr), "added file must be deleted, got %v", statErr)
}

func TestSnapshotFromSubdirectoryCoversWholeTree(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	sub := filepath.Join(repo, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))

	writeFile(t, repo, "a.txt", "2\n")
	writeFile(t, repo, "sub/x.txt", "x\n")

	sha, err := Snapshot(ctx, sub, beforeRef)
	require.NoError(t, err)

	assert.Equal(t, "2", runGit(t, repo, "show", sha+":a.txt"),
		"snapshot from a subdirectory must capture files above it")
	assert.Equal(t, "x", runGit(t, repo, "show", sha+":sub/x.txt"))
}

func TestRejectsOptionLikeRevisions(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	for _, bad := range []string{"-n", "--output=x", "HEAD --", "HEAD\t1", "HEAD 1"} {
		_, err := Changes(ctx, repo, bad, before)
		require.Errorf(t, err, "from %q must be rejected", bad)
		_, err = Changes(ctx, repo, before, bad)
		require.Errorf(t, err, "to %q must be rejected", bad)
		_, err = Diff(ctx, repo, bad, before, nil)
		require.Errorf(t, err, "diff from %q must be rejected", bad)
		_, err = RestorePaths(ctx, repo, bad, []string{"a.txt"})
		require.Errorf(t, err, "restore %q must be rejected", bad)
		_, err = Snapshot(ctx, repo, bad)
		require.Errorf(t, err, "ref %q must be rejected", bad)
		require.Error(t, DropRefs(ctx, repo, bad), "prefix %q must be rejected", bad)
	}
}

func TestLiteralPathspecs(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	writeFile(t, repo, "br[1].txt", "1\n")
	writeFile(t, repo, "br1.txt", "1\n")
	runGit(t, repo, "add", "-A", "--", ".")
	runGit(t, repo, "commit", "-q", "-m", "brackets")

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "br[1].txt", "2\n")
	writeFile(t, repo, "br1.txt", "2\n")
	after, err := Snapshot(ctx, repo, afterRef)
	require.NoError(t, err)

	diff, err := Diff(ctx, repo, before, after, []string{"br[1].txt"})
	require.NoError(t, err)
	assert.Contains(t, diff, "+++ b/br[1].txt", "literal path must be diffed")
	assert.NotContains(t, diff, "br1.txt", "bracketed path must not glob to br1.txt")
	assert.True(t, strings.HasSuffix(diff, "\n"), "diff output keeps its trailing newline")

	restored, err := RestorePaths(ctx, repo, before, []string{"br[1].txt"})
	require.NoError(t, err)
	assert.Equal(t, []string{"br[1].txt"}, restored)
	assert.Equal(t, "1\n", readFile(t, repo, "br[1].txt"))
	assert.Equal(t, "2\n", readFile(t, repo, "br1.txt"), "bracketed path must not glob to br1.txt")
}
