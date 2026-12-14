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

// TestChatQueueGitWriteCeilingSurvivesMovePopAndEdit: the per-send Git ceiling is stored with the queued row, so it
// survives a move and a pop, and an edit can only keep or lower it. The old entry points remain trusted (enabled)
// for local messages.
func TestChatQueueGitWriteCeilingSurvivesMovePopAndEdit(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	trusted, err := EnqueueChatMessage(ctx, sid, "trusted", "")
	require.NoError(t, err)
	assert.True(t, trusted.GitWrite, "the old local enqueue defaults the ceiling to enabled")

	denied, _, err := EnqueueChatMessageWithGitAccess(ctx, sid, "denied", "", "user", "", false)
	require.NoError(t, err)
	assert.False(t, denied.GitWrite)

	require.NoError(t, MoveChatQueueItemToFront(ctx, denied.ID))
	head, ok, err := PopChatQueue(ctx, sid)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, denied.ID, head.ID)
	assert.False(t, head.GitWrite, "a pop keeps the denial the row was enqueued with")

	edited, err := UpdateChatQueueItemWithGitAccess(ctx, trusted.ID, "trusted edit", true)
	require.NoError(t, err)
	assert.True(t, edited.GitWrite, "an edit may keep an existing grant")

	edited, err = UpdateChatQueueItemWithGitAccess(ctx, trusted.ID, "narrowed", false)
	require.NoError(t, err)
	assert.False(t, edited.GitWrite, "an edit may lower the ceiling")

	edited, err = UpdateChatQueueItemWithGitAccess(ctx, trusted.ID, "raised again", true)
	require.NoError(t, err)
	assert.False(t, edited.GitWrite, "an edit must never raise the stored ceiling")

	edited, err = UpdateChatQueueItem(ctx, trusted.ID, "old edit")
	require.NoError(t, err)
	assert.False(t, edited.GitWrite, "the old edit keeps the stored ceiling")
}

// TestChatQueueGitWriteDedupeKeepsFirstCeiling: a repeat dedupe enqueue returns the existing row untouched, so it
// cannot raise the ceiling of the row that already owns the dedupe key.
func TestChatQueueGitWriteDedupeKeepsFirstCeiling(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	first, inserted, err := EnqueueChatMessageWithGitAccess(ctx, sid, "work", "", "continuation", "dedupe-1", false)
	require.NoError(t, err)
	require.True(t, inserted)
	require.False(t, first.GitWrite)

	again, inserted, err := EnqueueChatMessageWithGitAccess(ctx, sid, "work", "", "continuation", "dedupe-1", true)
	require.NoError(t, err)
	assert.False(t, inserted)
	assert.Equal(t, first.ID, again.ID)
	assert.False(t, again.GitWrite, "the deduped row keeps its original denial")

	list, err := ListChatQueue(ctx, sid)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.False(t, list[0].GitWrite)
}

// TestChatQueueLegacyRowDeniesGitWrite: a row that predates the git_write column (or was written without provenance)
// is denied by the schema default rather than inheriting trust.
func TestChatQueueLegacyRowDeniesGitWrite(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	db, err := ensureDB(ctx)
	require.NoError(t, err)
	defer releaseDB(db)
	_, err = db.ExecContext(ctx, `
		INSERT INTO canvas_chat_queue
			(id, session_id, body, attachments_json, position, created_at, source, dedupe_key)
		VALUES ('ccq-legacy', ?, 'legacy', '', 1, ?, 'user', '')`,
		sess.ID, nowRFC3339())
	require.NoError(t, err)

	items, err := ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.False(t, items[0].GitWrite, "an unknown-provenance row defaults to deny")
}

func TestGetChatQueueItemReadsSingleRowAndReportsMissing(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	queued, err := EnqueueChatMessage(ctx, sess.ID, "hello", "")
	require.NoError(t, err)

	got, err := GetChatQueueItem(ctx, queued.ID)
	require.NoError(t, err)
	assert.Equal(t, queued.ID, got.ID)
	assert.Equal(t, "hello", got.Body)
	assert.Equal(t, queued.Position, got.Position)

	_, err = GetChatQueueItem(ctx, "ccq-missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestReorderChatQueueItemMovesUpDownAndToEnd(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	a, err := EnqueueChatMessage(ctx, sid, "a", "")
	require.NoError(t, err)
	b, err := EnqueueChatMessage(ctx, sid, "b", "")
	require.NoError(t, err)
	c, err := EnqueueChatMessage(ctx, sid, "c", "")
	require.NoError(t, err)

	// Move up: c before b.
	require.NoError(t, ReorderChatQueueItem(ctx, sid, c.ID, b.ID))
	assert.Equal(t, []string{"a", "c", "b"}, chatQueueBodies(t, ctx, sid))

	// Move down: a before b moves past c.
	require.NoError(t, ReorderChatQueueItem(ctx, sid, a.ID, b.ID))
	assert.Equal(t, []string{"c", "a", "b"}, chatQueueBodies(t, ctx, sid))

	// Move to end when beforeQueueID is empty.
	require.NoError(t, ReorderChatQueueItem(ctx, sid, c.ID, ""))
	assert.Equal(t, []string{"a", "b", "c"}, chatQueueBodies(t, ctx, sid))

	// Reordering before itself is a clean no-op.
	require.NoError(t, ReorderChatQueueItem(ctx, sid, a.ID, a.ID))
	assert.Equal(t, []string{"a", "b", "c"}, chatQueueBodies(t, ctx, sid))

	list, err := ListChatQueue(ctx, sid)
	require.NoError(t, err)
	for i, it := range list {
		assert.Equal(t, i+1, it.Position)
	}
	assert.Equal(t, []string{a.ID, b.ID, c.ID}, []string{list[0].ID, list[1].ID, list[2].ID})
}

func TestReorderChatQueueItemRejectsForeignAndMissingIDs(t *testing.T) {
	ctx, board := setupBoard(t)
	owner, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	other, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	mine, err := EnqueueChatMessage(ctx, owner.ID, "mine", "")
	require.NoError(t, err)
	theirs, err := EnqueueChatMessage(ctx, other.ID, "theirs", "")
	require.NoError(t, err)

	err = ReorderChatQueueItem(ctx, owner.ID, "ccq-missing", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in session")

	err = ReorderChatQueueItem(ctx, owner.ID, mine.ID, "ccq-missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in session")

	err = ReorderChatQueueItem(ctx, other.ID, mine.ID, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in session")

	err = ReorderChatQueueItem(ctx, owner.ID, mine.ID, theirs.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in session")
}

func TestReorderChatQueueItemProtectsAutomaticLane(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	sid := sess.ID

	a, err := EnqueueChatMessage(ctx, sid, "a", "")
	require.NoError(t, err)
	auto, _, err := EnqueueChatMessageWithOptions(ctx, sid, "auto", "", "continuation", "")
	require.NoError(t, err)
	b, err := EnqueueChatMessage(ctx, sid, "b", "")
	require.NoError(t, err)

	err = ReorderChatQueueItem(ctx, sid, auto.ID, a.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "automatic queue items cannot be reordered")

	err = ReorderChatQueueItem(ctx, sid, b.ID, auto.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot reorder ahead of automatic queue items")

	// User items stay in their lane behind automatic items even when moved.
	require.NoError(t, ReorderChatQueueItem(ctx, sid, b.ID, a.ID))
	assert.Equal(t, []string{"auto", "b", "a"}, chatQueueBodies(t, ctx, sid))
}
