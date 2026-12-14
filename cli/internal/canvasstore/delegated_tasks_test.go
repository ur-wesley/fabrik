package canvasstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDelegatedTasksCRUD(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	child, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	created, err := CreateDelegatedTask(ctx, DelegatedTaskInput{
		ParentSessionID: sess.ID, ParentTurnID: "turn-1", ChildSessionID: child.ID,
		BoardID: board.ID, Agent: "build", Provider: "opencode", Model: "m",
		Isolation: "shared",
	})
	require.NoError(t, err)
	assert.Equal(t, DelegatedStatusRunning, created.Status)

	got, err := GetDelegatedTask(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, sess.ID, got.ParentSessionID)
	assert.Equal(t, child.ID, got.ChildSessionID)

	byParent, err := ListDelegatedTasksByParent(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, byParent, 1)

	running, err := ListRunningDelegatedTasks(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, running)

	updated, err := UpdateDelegatedTask(ctx, created.ID, "done", "all good", "", 3)
	require.NoError(t, err)
	assert.Equal(t, DelegatedStatusDone, updated.Status)
	assert.Equal(t, "all good", updated.Summary)
	assert.Equal(t, 3, updated.DeliveredGeneration)

	running, err = ListRunningDelegatedTasks(ctx)
	require.NoError(t, err)
	for _, r := range running {
		assert.NotEqual(t, created.ID, r.ID)
	}

	_, err = GetDelegatedTask(ctx, "missing")
	require.Error(t, err)
	_, err = UpdateDelegatedTask(ctx, created.ID, "bogus", "", "", 0)
	require.Error(t, err)
}

func TestListDelegatedTasksByBoard(t *testing.T) {
	ctx, board := setupBoard(t)
	otherBoard, err := CreateBoard(ctx, board.ProjectID, "Other Board")
	require.NoError(t, err)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	child, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	otherChild, err := CreateACPSession(ctx, otherBoard.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	first, err := CreateDelegatedTask(ctx, DelegatedTaskInput{
		ParentSessionID: sess.ID, ChildSessionID: child.ID, BoardID: board.ID,
		Agent: "build", Provider: "opencode", Model: "m",
	})
	require.NoError(t, err)
	time.Sleep(time.Millisecond)
	second, err := CreateDelegatedTask(ctx, DelegatedTaskInput{
		ParentSessionID: sess.ID, ChildSessionID: child.ID, BoardID: board.ID,
		Agent: "build", Provider: "opencode", Model: "m",
	})
	require.NoError(t, err)
	_, err = CreateDelegatedTask(ctx, DelegatedTaskInput{
		ParentSessionID: sess.ID, ChildSessionID: otherChild.ID, BoardID: otherBoard.ID,
		Agent: "build", Provider: "opencode", Model: "m",
	})
	require.NoError(t, err)

	got, err := ListDelegatedTasksByBoard(ctx, board.ID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, second.ID, got[0].ID, "newest task first")
	assert.Equal(t, first.ID, got[1].ID)

	emptyBoard, err := CreateBoard(ctx, board.ProjectID, "Empty Board")
	require.NoError(t, err)
	empty, err := ListDelegatedTasksByBoard(ctx, emptyBoard.ID)
	require.NoError(t, err)
	assert.NotNil(t, empty)
	assert.Empty(t, empty)

	_, err = ListDelegatedTasksByBoard(ctx, "   ")
	require.Error(t, err)
}

func TestDelegatedTasksValidation(t *testing.T) {
	ctx, board := setupBoard(t)
	_, err := CreateDelegatedTask(ctx, DelegatedTaskInput{BoardID: board.ID})
	require.Error(t, err)
	_, err = CreateDelegatedTask(ctx, DelegatedTaskInput{
		ParentSessionID: "p", ChildSessionID: "c", BoardID: board.ID,
		Agent: "build", Provider: "bogus", Model: "m",
	})
	require.Error(t, err)
}

func TestACPSessionWorktreeHelpers(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	updated, err := SetACPSessionWorktree(ctx, sess.ID, "/repo/.fabrik/worktrees/chat-x", "fabrik/chat-x", "main")
	require.NoError(t, err)
	assert.Equal(t, "/repo/.fabrik/worktrees/chat-x", updated.WorktreePath)
	assert.Equal(t, "fabrik/chat-x", updated.WorktreeBranch)
	assert.Equal(t, "main", updated.BaseBranch)

	got, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "/repo/.fabrik/worktrees/chat-x", got.WorktreePath)

	active, err := ListActiveWorktreeSessions(ctx, "/repo/.fabrik/worktrees/chat-x")
	require.NoError(t, err)
	require.Len(t, active, 1)

	require.NoError(t, SetACPSessionAutoContinue(ctx, sess.ID, false))
	got, err = GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.False(t, got.AutoContinue)

	require.NoError(t, IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	require.NoError(t, IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	got, err = GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, got.AutoContinueCount)

	require.NoError(t, ResetACPSessionAutoContinueCount(ctx, sess.ID))
	got, err = GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, got.AutoContinueCount)

	_, err = SetACPSessionWorktree(ctx, "missing", "a", "b", "c")
	require.Error(t, err)
}

func TestEnqueueChatMessageWithOptionsDedupe(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	first, inserted, err := EnqueueChatMessageWithOptions(ctx, sess.ID, "hello", "", "continuation", "cont:run-1:0")
	require.NoError(t, err)
	assert.True(t, inserted)
	assert.Equal(t, "continuation", first.Source)
	assert.Equal(t, "cont:run-1:0", first.DedupeKey)

	second, inserted, err := EnqueueChatMessageWithOptions(ctx, sess.ID, "hello again", "", "continuation", "cont:run-1:0")
	require.NoError(t, err)
	assert.False(t, inserted)
	assert.Equal(t, first.ID, second.ID, "duplicate dedupe_key is a clean no-op")

	items, err := ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1)

	third, inserted, err := EnqueueChatMessageWithOptions(ctx, sess.ID, "other", "", "user", "")
	require.NoError(t, err)
	assert.True(t, inserted)
	assert.Equal(t, "user", third.Source)
}

func TestQueueJobOriginFields(t *testing.T) {
	ctx, board := setupBoard(t)
	job, err := CreateQueueJob(ctx, board.ID, QueueJobInput{
		Title: "j", Kind: "build", OriginSessionID: "cas-1", OriginTurnID: "turn-1",
	})
	require.NoError(t, err)
	assert.Equal(t, "cas-1", job.OriginSessionID)
	assert.Equal(t, "turn-1", job.OriginTurnID)

	got, err := GetQueueJob(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, "cas-1", got.OriginSessionID)
}
