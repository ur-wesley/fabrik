package canvasapi

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupHomeChatTest(t *testing.T) (context.Context, string) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	homeDir := filepath.Join(t.TempDir(), "home")
	t.Setenv("FABRIK_HOME_DIR", homeDir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	return context.Background(), homeDir
}

func TestHydrateHandleNoRepoUsesHome(t *testing.T) {
	ctx, homeDir := setupHomeChatTest(t)

	proj, err := canvasstore.CreateProject(ctx, "Home chats", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)

	sess := canvasstore.ACPSession{BoardID: board.ID}
	got := hydrateHandle(ctx, sess, SessionHandle{})

	want, err := homeapi.ScratchDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(homeDir, "scratch"), want)
	assert.Equal(t, want, got.RepoPath)
	assert.DirExists(t, want)
	assert.Equal(t, homeapi.Primer(), got.ScopeContext)
	assert.True(t, strings.HasPrefix(got.ScopeContext, homeapi.Primer()))
}

func TestHydrateHandleNoRepoPrimerSurvivesRehydrate(t *testing.T) {
	ctx, _ := setupHomeChatTest(t)

	proj, err := canvasstore.CreateProject(ctx, "Home chats", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)

	sess := canvasstore.ACPSession{BoardID: board.ID}
	h := hydrateHandle(ctx, sess, hydrateHandle(ctx, sess, SessionHandle{}))
	assert.True(t, strings.HasPrefix(h.ScopeContext, homeapi.Primer()))
	assert.Equal(t, filepath.Base(h.RepoPath), "scratch")
}

func TestHydrateHandleNoRepoPrimerJoinsScopeContext(t *testing.T) {
	ctx, _ := setupHomeChatTest(t)

	proj, err := canvasstore.CreateProject(ctx, "Home chats", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)
	idea, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindIdea,
		Title: "Scoped idea",
	})
	require.NoError(t, err)

	sess := canvasstore.ACPSession{BoardID: board.ID, ScopeJSON: `["` + idea.ID + `"]`}
	got := hydrateHandle(ctx, sess, SessionHandle{})

	require.NotEmpty(t, got.ScopeContext)
	assert.True(t, strings.HasPrefix(got.ScopeContext, homeapi.Primer()+"\n\n"))
	assert.Contains(t, got.ScopeContext, "Scoped idea")
}

func TestHydrateHandleRepoUnchanged(t *testing.T) {
	ctx, _ := setupHomeChatTest(t)
	repo := t.TempDir()

	proj, err := canvasstore.CreateProject(ctx, "Repo chats", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)

	sess := canvasstore.ACPSession{BoardID: board.ID}
	got := hydrateHandle(ctx, sess, SessionHandle{})

	assert.Equal(t, repo, got.RepoPath)
	assert.Empty(t, got.ScopeContext)
	assert.NotContains(t, got.ScopeContext, homeapi.Primer())
}

func TestHydrateHandleLookupFailureKeepsRepoPath(t *testing.T) {
	ctx, _ := setupHomeChatTest(t)

	sess := canvasstore.ACPSession{BoardID: "bd-does-not-exist"}
	_, err := canvasstore.GetBoard(ctx, sess.BoardID)
	require.Error(t, err)

	got := hydrateHandle(ctx, sess, SessionHandle{RepoPath: "/some/repo"})
	assert.Equal(t, "/some/repo", got.RepoPath)
	assert.False(t, strings.HasPrefix(got.ScopeContext, homeapi.Primer()))
}
