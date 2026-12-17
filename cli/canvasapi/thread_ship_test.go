package canvasapi

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupShipRepo(t *testing.T) (boardID string, sess ACPSession) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	repo := t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	gitForTest(t, repo, "config", "user.name", "Test User")
	gitForTest(t, repo, "config", "user.email", "test@localhost")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	remote := t.TempDir()
	gitForTest(t, remote, "init", "--bare")
	gitForTest(t, repo, "remote", "add", "origin", remote)
	project, err := canvasstore.CreateProject(background(), "Ship", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(background(), project.ID, "Board")
	require.NoError(t, err)
	sess, err = canvasstore.CreateACPSession(background(), board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return board.ID, sess
}

func TestShipCommitAndCapabilities(t *testing.T) {
	boardID, sess := setupShipRepo(t)
	ctx := background()
	_, err := ShipCommit(ctx, boardID, sess.ID, "msg", false)
	require.Error(t, err, "clean tree must refuse commit")
	repo, _, err := shipRepoDir(context.Background(), boardID, sess.ID)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("b\n"), 0o644))
	res, err := ShipCommit(ctx, boardID, sess.ID, "second commit", true)
	require.NoError(t, err)
	assert.NotEmpty(t, res.CommitSHA)
	msgs, err := canvasstore.ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, msgs)
	caps, err := CheckShipCapabilities(ctx, boardID, sess.ID)
	require.NoError(t, err)
	assert.True(t, caps.HasRepo)
	assert.False(t, caps.Dirty)
	assert.Equal(t, "main", caps.Branch)
}

func TestShipPush(t *testing.T) {
	boardID, sess := setupShipRepo(t)
	ctx := background()
	repo, _, err := shipRepoDir(context.Background(), boardID, sess.ID)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("pushme\n"), 0o644))
	_, err = ShipCommit(ctx, boardID, sess.ID, "push commit", true)
	require.NoError(t, err)
	push, err := ShipPush(ctx, boardID, sess.ID, true)
	require.NoError(t, err)
	assert.Equal(t, "main", push.PushedBranch)
}

func TestShipMergeWorktree(t *testing.T) {
	boardID, sess := setupShipRepo(t)
	ctx := background()
	info, err := CreateThreadWorktree(ctx, boardID, sess.ID, "mergeit")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(info.Path, "feat.txt"), []byte("f\n"), 0o644))
	_, err = ShipCommit(ctx, boardID, sess.ID, "feat work", true)
	require.NoError(t, err)
	merge, err := ShipMergeWorktree(ctx, boardID, sess.ID, false)
	require.NoError(t, err)
	assert.True(t, merge.Merged)
	assert.NotEmpty(t, merge.CommitSHA)
}

func TestShipMergeRefusesDirty(t *testing.T) {
	boardID, sess := setupShipRepo(t)
	ctx := background()
	info, err := CreateThreadWorktree(ctx, boardID, sess.ID, "dirtymerge")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(info.Path, "dirty.txt"), []byte("d\n"), 0o644))
	_, err = ShipMergeWorktree(ctx, boardID, sess.ID, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "dirty")
}

func TestShipHomeBoardGuidance(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	project, err := canvasstore.CreateProject(background(), "Home", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(background(), project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(background(), board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	_, err = ShipCommit(background(), board.ID, sess.ID, "x", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Link a repository")
}
