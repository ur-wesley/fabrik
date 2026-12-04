package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func chatQueueBodies(t *testing.T, ctx context.Context, sessionID string) []string {
	t.Helper()
	items, err := ListChatQueue(ctx, sessionID)
	require.NoError(t, err)
	bodies := make([]string, 0, len(items))
	for _, it := range items {
		bodies = append(bodies, it.Body)
	}
	return bodies
}

func TestChatQueueOrderEditMoveAndPop(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	a, err := EnqueueChatMessage(ctx, sid, "a", "")
	require.NoError(t, err)
	second, err := EnqueueChatMessage(ctx, sid, "b", "")
	require.NoError(t, err)
	c, err := EnqueueChatMessage(ctx, sid, "c", "")
	require.NoError(t, err)
	assert.Equal(t, sid, a.SessionID)
	assert.Equal(t, sid, second.SessionID)
	assert.Equal(t, sid, c.SessionID)
	assert.NotEmpty(t, a.ID)
	assert.NotEqual(t, a.ID, second.ID)
	assert.NotEmpty(t, a.CreatedAt)
	assert.Less(t, a.Position, second.Position)
	assert.Less(t, second.Position, c.Position)

	assert.Equal(t, []string{"a", "b", "c"}, chatQueueBodies(t, ctx, sid))

	updated, err := UpdateChatQueueItem(ctx, second.ID, "b2")
	require.NoError(t, err)
	assert.Equal(t, second.ID, updated.ID)
	assert.Equal(t, "b2", updated.Body)
	assert.Equal(t, second.Position, updated.Position)

	require.NoError(t, MoveChatQueueItemToFront(ctx, c.ID))
	assert.Equal(t, []string{"c", "a", "b2"}, chatQueueBodies(t, ctx, sid))

	head, ok, err := PopChatQueue(ctx, sid)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, c.ID, head.ID)
	assert.Equal(t, "c", head.Body)
	assert.Equal(t, []string{"a", "b2"}, chatQueueBodies(t, ctx, sid))

	head, ok, err = PopChatQueue(ctx, sid)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "a", head.Body)

	head, ok, err = PopChatQueue(ctx, sid)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "b2", head.Body)

	empty, ok, err := PopChatQueue(ctx, sid)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Equal(t, ChatQueueItem{}, empty)

	got, err := ListChatQueue(ctx, sid)
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestChatQueueRejectsEmptyBodyWithoutAttachments(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	_, err = EnqueueChatMessage(ctx, sess.ID, "  ", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "message is required")
}

func TestChatQueueKeepsAttachmentsJSON(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	att := `[{"name":"a.png","mime":"image/png","size":3}]`
	item, err := EnqueueChatMessage(ctx, sess.ID, "", att)
	require.NoError(t, err)
	assert.Equal(t, att, item.AttachmentsJSON)

	popped, ok, err := PopChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, att, popped.AttachmentsJSON)
	assert.Equal(t, "", popped.Body)
}

func TestChatQueueCascadesOnSessionDelete(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	_, err = EnqueueChatMessage(ctx, sid, "one", "")
	require.NoError(t, err)
	_, err = EnqueueChatMessage(ctx, sid, "two", "")
	require.NoError(t, err)

	require.NoError(t, DeleteACPSession(ctx, sid))

	items, err := ListChatQueue(ctx, sid)
	require.NoError(t, err)
	assert.NotNil(t, items)
	assert.Empty(t, items)
}

func TestSetChatQueuePausedRoundTrips(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	got, err := GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.False(t, got.QueuePaused)

	require.NoError(t, SetChatQueuePaused(ctx, sid, true))
	got, err = GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.True(t, got.QueuePaused)

	listed, err := ListACPSessions(ctx, board.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.True(t, listed[0].QueuePaused)

	require.NoError(t, SetChatQueuePaused(ctx, sid, false))
	got, err = GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.False(t, got.QueuePaused)
}

// TestPopLastItemClearsPause: a queue that just handed out its last message is empty, so the pause that a Stop or a
// failed turn left behind is cleared in the same transaction. Otherwise the session stays paused forever.
func TestPopLastItemClearsPause(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	only, err := EnqueueChatMessage(ctx, sid, "only", "")
	require.NoError(t, err)
	require.NoError(t, SetChatQueuePaused(ctx, sid, true))

	popped, ok, err := PopChatQueue(ctx, sid)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, only.ID, popped.ID)

	got, err := GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.False(t, got.QueuePaused, "popping the last item clears the pause")
}

// TestDeleteLastItemClearsPause: removing the last queued message clears the pause too, so a session the user emptied
// by hand does not stay paused.
func TestDeleteLastItemClearsPause(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	only, err := EnqueueChatMessage(ctx, sid, "only", "")
	require.NoError(t, err)
	require.NoError(t, SetChatQueuePaused(ctx, sid, true))

	require.NoError(t, DeleteChatQueueItem(ctx, only.ID))

	got, err := GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.False(t, got.QueuePaused, "deleting the last item clears the pause")
}

// TestDeleteOneOfTwoKeepsPause: a queue that still has a message keeps its pause, so removing one chip does not
// restart a queue the user stopped.
func TestDeleteOneOfTwoKeepsPause(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	first, err := EnqueueChatMessage(ctx, sid, "first", "")
	require.NoError(t, err)
	_, err = EnqueueChatMessage(ctx, sid, "second", "")
	require.NoError(t, err)
	require.NoError(t, SetChatQueuePaused(ctx, sid, true))

	require.NoError(t, DeleteChatQueueItem(ctx, first.ID))

	got, err := GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.True(t, got.QueuePaused, "a queue that still has a message keeps its pause")
}

// TestPauseSessionsWithQueuedItems: a GUI start pauses exactly the sessions that still have queued messages, so
// nothing auto-fires into a freshly opened window and the chips show "N queued · Resume".
func TestPauseSessionsWithQueuedItems(t *testing.T) {
	ctx, board := setupBoard(t)
	withItems, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	empty, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	_, err = EnqueueChatMessage(ctx, withItems.ID, "queued", "")
	require.NoError(t, err)

	paused, err := PauseSessionsWithQueuedItems(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, paused)

	gotWith, err := GetACPSession(ctx, withItems.ID)
	require.NoError(t, err)
	assert.True(t, gotWith.QueuePaused, "a session with queued messages starts paused")
	gotEmpty, err := GetACPSession(ctx, empty.ID)
	require.NoError(t, err)
	assert.False(t, gotEmpty.QueuePaused, "a session with an empty queue is left alone")
}
