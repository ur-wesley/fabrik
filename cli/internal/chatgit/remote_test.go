package chatgit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// remoteFixture is one bare remote with an origin and a peer clone.
type remoteFixture struct {
	bare   string
	origin *testRepo
	peer   *testRepo
}

// newBareRemote creates an empty bare repository with a fixed identity.
func newBareRemote(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	gitInDir(t, dir, "-c", "init.defaultBranch=main", "init", "--bare", "-q")
	return dir
}

// cloneRepo clones bare into a fresh directory with a fixed identity.
func cloneRepo(t *testing.T, bare string) *testRepo {
	t.Helper()
	parent := t.TempDir()
	dir := filepath.Join(parent, "clone")
	gitInDir(t, parent, "clone", "-q", bare, dir)
	repo := &testRepo{t: t, dir: dir}
	repo.git("config", "user.name", "Test User")
	repo.git("config", "user.email", "test@localhost")
	repo.git("config", "commit.gpgsign", "false")
	repo.git("config", "core.autocrlf", "false")
	repo.git("config", "core.filemode", "false")
	return repo
}

// newRemoteFixture seeds the bare remote with one commit and clones it twice.
func newRemoteFixture(t *testing.T) *remoteFixture {
	t.Helper()
	bare := newBareRemote(t)
	origin := cloneRepo(t, bare)
	origin.commitBase(map[string]string{"a.txt": "a\n"})
	origin.git("push", "-q", "-u", "origin", "main")
	peer := cloneRepo(t, bare)
	return &remoteFixture{bare: bare, origin: origin, peer: peer}
}

// gitInDir runs git in dir and fails on error, returning trimmed output.
func gitInDir(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// commitFile writes a file, stages everything and commits it.
func (r *testRepo) commitFile(rel, body, message string) {
	r.t.Helper()
	r.write(rel, body)
	r.git("add", "-A")
	r.git("commit", "-q", "-m", message)
}

func TestFetchUpdatesRemoteRefsAndReportsBehind(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.peer.commitFile("b.txt", "b\n", "peer: add b")
	fx.peer.git("push", "-q")
	fx.origin.commitFile("c.txt", "c\n", "origin: add c")

	res, err := Fetch(context.Background(), fx.origin.dir, "")
	require.NoError(t, err)
	assert.Equal(t, "main", res.Branch)
	assert.Equal(t, "origin/main", res.Upstream)
	assert.Equal(t, "origin", res.Remote)
	assert.Equal(t, 1, res.Ahead)
	assert.Equal(t, 1, res.Behind)
	assert.False(t, res.Detached)

	explicit, err := Fetch(context.Background(), fx.origin.dir, "origin")
	require.NoError(t, err)
	assert.Equal(t, "origin", explicit.Remote)
	assert.Equal(t, 1, explicit.Ahead)
	assert.Equal(t, 1, explicit.Behind)

	marker := filepath.Join(t.TempDir(), "pwned")
	_, err = Fetch(context.Background(), fx.origin.dir, "--upload-pack=touch "+marker)
	requireKind(t, err, KindNoRemote)
	_, statErr := os.Stat(marker)
	assert.ErrorIs(t, statErr, os.ErrNotExist)

	solo := newTestRepo(t)
	solo.commitBase(map[string]string{"a.txt": "a\n"})
	_, err = Fetch(context.Background(), solo.dir, "")
	requireKind(t, err, KindNoRemote)
}

func TestPullFastForwardSuccess(t *testing.T) {
	fx := newRemoteFixture(t)
	oldHead := fx.origin.head()
	fx.peer.commitFile("b.txt", "b\n", "peer: add b")
	newHead := fx.peer.head()
	fx.peer.git("push", "-q")

	res, err := Pull(context.Background(), fx.origin.dir)
	require.NoError(t, err)
	assert.Equal(t, "main", res.Branch)
	assert.Equal(t, "origin/main", res.Upstream)
	assert.Equal(t, oldHead, res.OldHead)
	assert.Equal(t, newHead, res.NewHead)
	assert.True(t, res.Updated)
	require.Len(t, res.Commits, 1)
	assert.Equal(t, newHead, res.Commits[0].SHA)
	assert.Equal(t, "peer: add b", res.Commits[0].Subject)
	assert.Equal(t, 0, res.Ahead)
	assert.Equal(t, 0, res.Behind)
	assert.Equal(t, newHead, fx.origin.head())
	assert.Equal(t, "b\n", fx.origin.read("b.txt"))
}

func TestPullAlreadyUpToDate(t *testing.T) {
	fx := newRemoteFixture(t)
	head := fx.origin.head()

	res, err := Pull(context.Background(), fx.origin.dir)
	require.NoError(t, err)
	assert.Equal(t, "main", res.Branch)
	assert.Equal(t, "origin/main", res.Upstream)
	assert.Equal(t, head, res.OldHead)
	assert.Equal(t, head, res.NewHead)
	assert.False(t, res.Updated)
	require.NotNil(t, res.Commits)
	assert.Empty(t, res.Commits)
	assert.Equal(t, 0, res.Ahead)
	assert.Equal(t, 0, res.Behind)
}

func TestPullDivergedRefused(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.peer.commitFile("b.txt", "b\n", "peer: add b")
	fx.peer.git("push", "-q")
	fx.origin.commitFile("c.txt", "c\n", "origin: add c")
	localHead := fx.origin.head()

	_, err := Pull(context.Background(), fx.origin.dir)
	requireKind(t, err, KindDiverged)
	assert.Contains(t, err.Error(), "1 ahead, 1 behind")
	assert.Equal(t, localHead, fx.origin.head())
	assert.Equal(t, "0", fx.origin.git("rev-list", "--merges", "--count", "HEAD"))
	_, statErr := os.Stat(filepath.Join(fx.origin.dir, "b.txt"))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestPullDirtyConflictRefused(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.peer.commitFile("a.txt", "peer\n", "peer: change a")
	fx.peer.git("push", "-q")
	fx.origin.write("a.txt", "local\n")
	head := fx.origin.head()

	_, err := Pull(context.Background(), fx.origin.dir)
	requireKind(t, err, KindDirtyTree)
	assert.Equal(t, "local\n", fx.origin.read("a.txt"))
	assert.Equal(t, head, fx.origin.head())
}

func TestPullDetachedHeadAndNoUpstreamRefused(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.origin.git("checkout", "-q", "--detach")
	_, err := Pull(context.Background(), fx.origin.dir)
	requireKind(t, err, KindDetachedHead)

	solo := newTestRepo(t)
	solo.commitBase(map[string]string{"a.txt": "a\n"})
	_, err = Pull(context.Background(), solo.dir)
	requireKind(t, err, KindNoUpstream)
}

func TestPushSuccess(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.origin.commitFile("b.txt", "b\n", "origin: add b")
	head := fx.origin.head()

	res, err := Push(context.Background(), fx.origin.dir, false)
	require.NoError(t, err)
	assert.Equal(t, "main", res.Branch)
	assert.Equal(t, "origin", res.Remote)
	assert.Equal(t, "origin/main", res.Upstream)
	assert.Equal(t, head, res.Head)
	assert.False(t, res.UpToDate)
	assert.False(t, res.SetUpstream)
	assert.Equal(t, head, gitInDir(t, fx.bare, "rev-parse", "refs/heads/main"))
}

func TestPushUpToDate(t *testing.T) {
	fx := newRemoteFixture(t)
	head := fx.origin.head()

	res, err := Push(context.Background(), fx.origin.dir, false)
	require.NoError(t, err)
	assert.Equal(t, "main", res.Branch)
	assert.Equal(t, "origin/main", res.Upstream)
	assert.Equal(t, head, res.Head)
	assert.True(t, res.UpToDate)
	assert.False(t, res.SetUpstream)
}

func TestPushSetUpstreamNewBranch(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.origin.git("checkout", "-q", "-b", "feature")
	fx.origin.commitFile("feature.txt", "f\n", "feature: add")
	head := fx.origin.head()

	res, err := Push(context.Background(), fx.origin.dir, true)
	require.NoError(t, err)
	assert.Equal(t, "feature", res.Branch)
	assert.Equal(t, "origin", res.Remote)
	assert.Equal(t, "origin/feature", res.Upstream)
	assert.Equal(t, head, res.Head)
	assert.False(t, res.UpToDate)
	assert.True(t, res.SetUpstream)
	assert.Equal(t, head, gitInDir(t, fx.bare, "rev-parse", "refs/heads/feature"))
	assert.Equal(t, "origin", fx.origin.git("config", "--get", "branch.feature.remote"))
	assert.Equal(t, "refs/heads/feature", fx.origin.git("config", "--get", "branch.feature.merge"))
}

func TestPushRejectedWhenRemoteAhead(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.peer.commitFile("b.txt", "b\n", "peer: add b")
	fx.peer.git("push", "-q")
	remoteHead := fx.peer.head()
	fx.origin.commitFile("c.txt", "c\n", "origin: add c")
	localHead := fx.origin.head()

	_, err := Push(context.Background(), fx.origin.dir, false)
	requireKind(t, err, KindDiverged)
	assert.Equal(t, remoteHead, gitInDir(t, fx.bare, "rev-parse", "refs/heads/main"))
	assert.Equal(t, localHead, fx.origin.head())
}
