package chatgit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// tenLines is the base fixture content: every line is unique.
const tenLines = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"

// testRepo is one disposable repository in a temporary directory.
type testRepo struct {
	t   *testing.T
	dir string
}

// newTestRepo creates an empty repository with a fixed identity.
func newTestRepo(t *testing.T) *testRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := &testRepo{t: t, dir: t.TempDir()}
	repo.git("-c", "init.defaultBranch=main", "init", "-q")
	repo.git("config", "user.name", "Test User")
	repo.git("config", "user.email", "test@localhost")
	repo.git("config", "commit.gpgsign", "false")
	repo.git("config", "core.autocrlf", "false")
	repo.git("config", "core.filemode", "false")
	return repo
}

// git runs git in the repository and returns its trimmed combined output.
func (r *testRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", r.dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	require.NoErrorf(r.t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// gitRaw runs git and returns its combined output without trimming.
func (r *testRepo) gitRaw(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", r.dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	require.NoErrorf(r.t, err, "git %v: %s", args, out)
	return string(out)
}

// write writes a file below the repository root.
func (r *testRepo) write(rel, body string) {
	r.t.Helper()
	path := filepath.Join(r.dir, filepath.FromSlash(rel))
	require.NoError(r.t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(r.t, os.WriteFile(path, []byte(body), 0o644))
}

// read reads a file below the repository root.
func (r *testRepo) read(rel string) string {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(rel)))
	require.NoError(r.t, err)
	return string(data)
}

// remove deletes a file below the repository root.
func (r *testRepo) remove(rel string) {
	r.t.Helper()
	require.NoError(r.t, os.Remove(filepath.Join(r.dir, filepath.FromSlash(rel))))
}

// rename moves a file inside the repository without staging the move.
func (r *testRepo) rename(from, to string) {
	r.t.Helper()
	err := os.Rename(filepath.Join(r.dir, filepath.FromSlash(from)), filepath.Join(r.dir, filepath.FromSlash(to)))
	require.NoError(r.t, err)
}

// head returns the full HEAD SHA.
func (r *testRepo) head() string { return r.git("rev-parse", "HEAD") }

// commitBase writes the files, adds them and creates the initial commit.
func (r *testRepo) commitBase(files map[string]string) {
	r.t.Helper()
	for name, body := range files {
		r.write(name, body)
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "test: base")
}

// treeFiles returns the content of every blob in a commit, keyed by path.
func (r *testRepo) treeFiles(sha string) map[string]string {
	r.t.Helper()
	files := make(map[string]string, 8)
	for _, record := range strings.Split(r.git("ls-tree", "-r", "-z", sha), "\x00") {
		meta, path, ok := strings.Cut(record, "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta)
		require.Len(r.t, fields, 3, "unexpected ls-tree record %q", record)
		if fields[1] != "blob" {
			files[path] = "<" + fields[1] + ">"
			continue
		}
		files[path] = r.git("cat-file", "blob", fields[2])
	}
	return files
}

// stagedPaths lists the paths the real index holds as staged changes.
func (r *testRepo) stagedPaths() []string {
	r.t.Helper()
	raw := r.git("diff", "--cached", "--name-only", "-z")
	paths := make([]string, 0, 4)
	for _, path := range strings.Split(raw, "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// status lists the working-tree status in a short, readable form.
func (r *testRepo) status() string { return r.git("status", "--porcelain") }

// mustInspect inspects the repository and fails on error.
func (r *testRepo) mustInspect() Snapshot {
	r.t.Helper()
	snapshot, err := Inspect(context.Background(), r.dir)
	require.NoError(r.t, err)
	return snapshot
}

// changeByID returns the change with the given ID.
func (r *testRepo) changeByID(snapshot Snapshot, id string) Change {
	r.t.Helper()
	for _, change := range snapshot.Changes {
		if change.ID == id {
			return change
		}
	}
	r.t.Fatalf("change %q not found in %v", id, changeIDs(snapshot))
	return Change{}
}

// findChanges filters changes by a predicate.
func findChanges(snapshot Snapshot, predicate func(Change) bool) []Change {
	found := make([]Change, 0, 4)
	for _, change := range snapshot.Changes {
		if predicate(change) {
			found = append(found, change)
		}
	}
	return found
}

// changeIDs lists a snapshot's change IDs.
func changeIDs(snapshot Snapshot) []string {
	ids := make([]string, 0, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		ids = append(ids, change.ID)
	}
	return ids
}

// tenLinesWith replaces whole lines of tenLines with new content.
func tenLinesWith(pairs ...string) string {
	text := tenLines
	for i := 0; i+1 < len(pairs); i += 2 {
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return text
}

// requireKind asserts a typed failure of the wanted kind.
func requireKind(t *testing.T, err error, kind FailureKind) {
	t.Helper()
	require.Error(t, err)
	require.Equal(t, kind, KindOf(err), err.Error())
}

// requireTypedKind asserts a typed failure and returns it.
func requireTypedKind(t *testing.T, err error, kind FailureKind) *Error {
	t.Helper()
	requireKind(t, err, kind)
	var target *Error
	require.ErrorAs(t, err, &target)
	return target
}

// requireCommitError asserts a chatgit error and that Remaining is never nil.
func requireCommitError(t *testing.T, result Result, err error, kind FailureKind) {
	t.Helper()
	requireKind(t, err, kind)
	require.NotNil(t, result.Remaining, "Result.Remaining must never be nil")
}

// writeHook installs a failing pre-commit hook.
func (r *testRepo) writeHook(name, body string) {
	r.t.Helper()
	path := filepath.Join(r.dir, ".git", "hooks", name)
	require.NoError(r.t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(r.t, os.WriteFile(path, []byte(body), 0o755))
}

// removeHook deletes an installed hook.
func (r *testRepo) removeHook(name string) {
	r.t.Helper()
	err := os.Remove(filepath.Join(r.dir, ".git", "hooks", name))
	require.NoError(r.t, err)
}

// execGit runs git and returns only the error, for commands expected to fail.
func execGit(t *testing.T, dir string, args ...string) error {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return cmd.Run()
}

// insideRepository reports whether dir already belongs to a git worktree.
func insideRepository(t *testing.T, dir string) bool {
	t.Helper()
	return execGit(t, dir, "rev-parse", "--show-toplevel") == nil
}
