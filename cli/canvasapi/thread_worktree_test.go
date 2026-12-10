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

func gitForTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, string(out))
	return string(out)
}

func setupWorktreeRepo(t *testing.T) (boardID string, sess ACPSession, repo string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	repo = t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	project, err := canvasstore.CreateProject(background(), "WT", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(background(), project.ID, "Board")
	require.NoError(t, err)
	sess, err = canvasstore.CreateACPSession(background(), board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return board.ID, sess, repo
}

func TestCreateAndStatusAndCleanRemove(t *testing.T) {
	boardID, sess, _ := setupWorktreeRepo(t)
	ctx := background()
	info, err := CreateThreadWorktree(ctx, boardID, sess.ID, "feature thing")
	require.NoError(t, err)
	assert.Contains(t, info.Branch, "fabrik/chat-")
	assert.DirExists(t, info.Path)
	got, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, info.Path, got.WorktreePath)
	assert.Equal(t, info.Branch, got.WorktreeBranch)
	st, err := GetThreadWorktreeStatus(ctx, boardID, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, info.Branch, st.Branch)
	assert.False(t, st.Dirty)
	require.NoError(t, RemoveThreadWorktree(ctx, boardID, sess.ID, false))
	cleared, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, cleared.WorktreePath)
}

func TestRemoveRefusesDirtyUnlessForced(t *testing.T) {
	boardID, sess, _ := setupWorktreeRepo(t)
	ctx := background()
	info, err := CreateThreadWorktree(ctx, boardID, sess.ID, "dirty")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(info.Path, "new.txt"), []byte("x\n"), 0o644))
	st, err := GetThreadWorktreeStatus(ctx, boardID, sess.ID)
	require.NoError(t, err)
	assert.True(t, st.Dirty)
	require.Error(t, RemoveThreadWorktree(ctx, boardID, sess.ID, false))
	require.NoError(t, RemoveThreadWorktree(ctx, boardID, sess.ID, true))
}

func TestForkClearsWorktree(t *testing.T) {
	boardID, sess, _ := setupWorktreeRepo(t)
	ctx := background()
	_, err := CreateThreadWorktree(ctx, boardID, sess.ID, "forkme")
	require.NoError(t, err)
	msg, err := canvasstore.AppendChatMessage(ctx, sess.ID, "user", "hello", "", "")
	require.NoError(t, err)
	fork, err := ForkChat(sess.ID, msg.ID)
	require.NoError(t, err)
	assert.Empty(t, fork.WorktreePath, "forks must never alias the parent worktree (E10)")
	assert.Empty(t, fork.WorktreeBranch)
	assert.Empty(t, fork.BaseBranch)
}

func TestHomeBoardRefusesWorktree(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	project, err := canvasstore.CreateProject(background(), "Home", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(background(), project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(background(), board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	_, err = CreateThreadWorktree(background(), board.ID, sess.ID, "slug")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Link a repository")
}

func TestWorktreeReleaseHookRuns(t *testing.T) {
	boardID, sess, _ := setupWorktreeRepo(t)
	ctx := background()
	_, err := CreateThreadWorktree(ctx, boardID, sess.ID, "hooks")
	require.NoError(t, err)
	var saw []string
	RegisterWorktreeReleaseHook(func(p string) { saw = append(saw, p) })
	require.NoError(t, RemoveThreadWorktree(ctx, boardID, sess.ID, true))
	assert.NotEmpty(t, saw)
}
