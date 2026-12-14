package canvasstore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderTestSession(t *testing.T) (context.Context, string) {
	t.Helper()
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return ctx, sess.ID
}

func TestChatHTMLRenderRoundTrip(t *testing.T) {
	ctx, sid := renderTestSession(t)
	saved, err := InsertChatHTMLRender(ctx, ChatHTMLRender{
		SessionID: sid, TurnID: "turn-1", Title: "Issue counts",
		HTML: "<p>chart</p>", Height: 320,
	})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(saved.ID, "hr_"), "id %q has hr_ prefix", saved.ID)
	assert.Len(t, strings.TrimPrefix(saved.ID, "hr_"), 12)
	assert.NotEmpty(t, saved.CreatedAt)

	// Close and reopen the store: a render survives a process restart.
	ResetSharedPoolForTest()

	got, err := GetChatHTMLRender(ctx, sid, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, saved, got)

	_, err = GetChatHTMLRender(ctx, "cas-somewhere-else", saved.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestInsertChatHTMLRenderKeepsExplicitID(t *testing.T) {
	ctx, sid := renderTestSession(t)
	saved, err := InsertChatHTMLRender(ctx, ChatHTMLRender{
		ID: "hr-0123456789ab", SessionID: sid, Title: "Mockup", HTML: "<p>hi</p>", Height: 80,
	})
	require.NoError(t, err)
	assert.Equal(t, "hr-0123456789ab", saved.ID)
	assert.Equal(t, 80, saved.Height)
}

func TestInsertChatHTMLRenderNeedsSession(t *testing.T) {
	useTempCanvas(t)
	_, err := InsertChatHTMLRender(context.Background(), ChatHTMLRender{Title: "x", HTML: "<p>x</p>"})
	require.Error(t, err)
}

func TestGetChatHTMLRenderMissingIsNotFound(t *testing.T) {
	ctx, sid := renderTestSession(t)
	_, err := GetChatHTMLRender(ctx, sid, "hr_deadbeef0000")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestListChatHTMLRendersSince(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	other, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	before := "2026-01-01T00:00:00.000000000Z"
	first := "2026-01-02T00:00:01.000000000Z"
	second := "2026-01-02T00:00:02.000000000Z"
	foreign := "2026-01-02T00:00:03.000000000Z"
	_, err = InsertChatHTMLRender(ctx, ChatHTMLRender{
		SessionID: sess.ID, TurnID: "older-turn", Title: "Stale", HTML: "<p>old</p>",
		Height: 120, CreatedAt: before,
	})
	require.NoError(t, err)
	_, err = InsertChatHTMLRender(ctx, ChatHTMLRender{
		ID: "hr_0123456789ab", SessionID: sess.ID, TurnID: "turn-1", Title: "First",
		HTML: "<p>one</p>", Height: 200, CreatedAt: first,
	})
	require.NoError(t, err)
	_, err = InsertChatHTMLRender(ctx, ChatHTMLRender{
		ID: "hr_0123456789ac", SessionID: sess.ID, TurnID: "turn-1", Title: "Second",
		HTML: "<p>two</p>", Height: 260, CreatedAt: second,
	})
	require.NoError(t, err)
	_, err = InsertChatHTMLRender(ctx, ChatHTMLRender{
		SessionID: other.ID, TurnID: "turn-1", Title: "Elsewhere", HTML: "<p>other</p>",
		Height: 300, CreatedAt: foreign,
	})
	require.NoError(t, err)

	since, err := time.Parse(time.RFC3339Nano, "2026-01-02T00:00:00.000000000Z")
	require.NoError(t, err)
	rows, err := ListChatHTMLRendersSince(ctx, sess.ID, since)
	require.NoError(t, err)
	require.Len(t, rows, 2, "only this session's renders at or after the cutoff")
	assert.Equal(t, "hr_0123456789ab", rows[0].ID)
	assert.Equal(t, "hr_0123456789ac", rows[1].ID)
	assert.Equal(t, "First", rows[0].Title)
	assert.Equal(t, 200, rows[0].Height)
	assert.Equal(t, "turn-1", rows[0].TurnID)
	assert.Equal(t, first, rows[0].CreatedAt)
	for _, row := range rows {
		assert.Empty(t, row.HTML, "the sweep reads metadata columns only")
	}
}

func TestDeleteACPSessionDeletesChatHTMLRenders(t *testing.T) {
	ctx, sid := renderTestSession(t)
	_, err := InsertChatHTMLRender(ctx, ChatHTMLRender{
		SessionID: sid, Title: "Chart", HTML: "<p>chart</p>", Height: 200,
	})
	require.NoError(t, err)

	require.NoError(t, DeleteACPSession(ctx, sid))

	rows, err := ListChatHTMLRendersSince(ctx, sid, time.Time{})
	require.NoError(t, err)
	assert.Empty(t, rows, "deleting a session must delete its inline HTML renders")
}

func TestListChatHTMLRendersSinceDropsUnparseableTimestamps(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	_, err = InsertChatHTMLRender(ctx, ChatHTMLRender{
		SessionID: sess.ID, TurnID: "old", Title: "Old", HTML: "<p>old</p>",
		Height: 120, CreatedAt: "2026-01-01 00:00:00",
	})
	require.NoError(t, err)

	since, err := time.Parse(time.RFC3339Nano, "2026-01-02T00:00:00Z")
	require.NoError(t, err)
	rows, err := ListChatHTMLRendersSince(ctx, sess.ID, since)
	require.NoError(t, err)
	assert.Empty(t, rows, "a row whose time cannot be read never leaks into a later turn")
}
