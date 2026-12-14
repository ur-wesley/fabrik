package canvasapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupHTMLRenderSession(t *testing.T) (context.Context, string) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := context.Background()
	project, err := canvasstore.CreateProject(ctx, "Render", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(ctx, board.ID, "claude", "test", "[]")
	require.NoError(t, err)
	return ctx, sess.ID
}

func TestReadChatHTMLRender(t *testing.T) {
	ctx, sid := setupHTMLRenderSession(t)
	saved, err := canvasstore.InsertChatHTMLRender(ctx, canvasstore.ChatHTMLRender{
		SessionID: sid, TurnID: "turn-1", Title: "Issue counts",
		HTML: "<p>chart</p>", Height: 260,
	})
	require.NoError(t, err)

	got, err := ReadChatHTMLRender(sid, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, saved, got)
}

func TestReadChatHTMLRenderRejectsOtherSession(t *testing.T) {
	ctx, sid := setupHTMLRenderSession(t)
	saved, err := canvasstore.InsertChatHTMLRender(ctx, canvasstore.ChatHTMLRender{
		SessionID: sid, Title: "Issue counts", HTML: "<p>chart</p>", Height: 220,
	})
	require.NoError(t, err)

	_, err = ReadChatHTMLRender("cas-other-thread", saved.ID)
	require.ErrorIs(t, err, canvasstore.ErrNotFound)
}
