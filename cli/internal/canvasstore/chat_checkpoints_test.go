package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkpointTestSession(t *testing.T) (context.Context, string) {
	t.Helper()
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return ctx, sess.ID
}

func TestCheckpointBeforeAfterRoundTrip(t *testing.T) {
	ctx, sid := checkpointTestSession(t)
	require.NoError(t, PutChatCheckpointBefore(ctx, sid, "ccm-u1", "/repo", "b1"))

	cp, ok, err := GetChatCheckpoint(ctx, sid, "ccm-u1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, sid, cp.SessionID)
	assert.Equal(t, "ccm-u1", cp.UserMessageID)
	assert.Equal(t, "/repo", cp.RepoPath)
	assert.Equal(t, "b1", cp.BeforeSHA)
	assert.Equal(t, "", cp.AfterSHA)
	assert.NotEmpty(t, cp.CreatedAt)

	require.NoError(t, SetChatCheckpointAfter(ctx, sid, "ccm-u1", "b2"))
	cp, ok, err = GetChatCheckpoint(ctx, sid, "ccm-u1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "b1", cp.BeforeSHA)
	assert.Equal(t, "b2", cp.AfterSHA)

	_, ok, err = GetChatCheckpoint(ctx, sid, "ccm-missing")
	require.NoError(t, err)
	assert.False(t, ok)

	all, err := ListChatCheckpoints(ctx, sid)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "ccm-u1", all[0].UserMessageID)
}

func TestDeleteChatMessagesFromCutsTail(t *testing.T) {
	ctx, sid := checkpointTestSession(t)
	u1, err := AppendChatMessage(ctx, sid, "user", "u1", "", "")
	require.NoError(t, err)
	a1, err := AppendChatMessage(ctx, sid, "assistant", "a1", "", "")
	require.NoError(t, err)
	u2, err := AppendChatMessage(ctx, sid, "user", "u2", "", "")
	require.NoError(t, err)
	_, err = AppendChatMessage(ctx, sid, "assistant", "a2", "", "")
	require.NoError(t, err)

	require.NoError(t, PutChatCheckpointBefore(ctx, sid, u1.ID, "/repo", "b1"))
	require.NoError(t, PutChatCheckpointBefore(ctx, sid, u2.ID, "/repo", "b2"))

	n, err := DeleteChatMessagesFrom(ctx, sid, u2.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	msgs, err := ListChatMessages(ctx, sid)
	require.NoError(t, err)
	ids := make([]string, 0, len(msgs))
	for _, m := range msgs {
		ids = append(ids, m.ID)
	}
	assert.Equal(t, []string{u1.ID, a1.ID}, ids)

	_, ok, err := GetChatCheckpoint(ctx, sid, u2.ID)
	require.NoError(t, err)
	assert.False(t, ok)

	kept, ok, err := GetChatCheckpoint(ctx, sid, u1.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "b1", kept.BeforeSHA)
}

func TestCopyChatMessagesUpToIncludesFollowingReply(t *testing.T) {
	ctx, board := setupBoard(t)
	from, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	to, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	u1, err := AppendChatMessage(ctx, from.ID, "user", "u1", "", "")
	require.NoError(t, err)
	a1, err := AppendChatMessage(ctx, from.ID, "assistant", "a1", "", "")
	require.NoError(t, err)
	_, err = AppendChatMessage(ctx, from.ID, "user", "u2", "", "")
	require.NoError(t, err)

	n, err := CopyChatMessagesUpTo(ctx, from.ID, to.ID, u1.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	copied, err := ListChatMessages(ctx, to.ID)
	require.NoError(t, err)
	require.Len(t, copied, 2)
	assert.Equal(t, []string{"u1", "a1"}, []string{copied[0].Body, copied[1].Body})
	assert.Equal(t, []string{"user", "assistant"}, []string{copied[0].Role, copied[1].Role})
	assert.Equal(t, to.ID, copied[0].SessionID)
	assert.NotEqual(t, u1.ID, copied[0].ID)
	assert.NotEqual(t, a1.ID, copied[1].ID)
	assert.NotEqual(t, copied[0].ID, copied[1].ID)

	source, err := ListChatMessages(ctx, from.ID)
	require.NoError(t, err)
	assert.Len(t, source, 3)
}

func TestSetACPSessionProviderClearsProviderSession(t *testing.T) {
	ctx, sid := checkpointTestSession(t)
	require.NoError(t, UpdateACPSessionProviderID(ctx, sid, "p-1"))

	updated, err := SetACPSessionProvider(ctx, sid, "claude", "sonnet")
	require.NoError(t, err)
	assert.Equal(t, "", updated.ProviderSessionID)
	assert.Equal(t, "claude", updated.Provider)
	assert.Equal(t, "sonnet", updated.Model)

	got, err := GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.Equal(t, "", got.ProviderSessionID)
	assert.Equal(t, "claude", got.Provider)
	assert.Equal(t, "sonnet", got.Model)
}

func TestReplayPendingRoundTrip(t *testing.T) {
	ctx, sid := checkpointTestSession(t)

	got, err := GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.False(t, got.ReplayPending)

	require.NoError(t, SetACPSessionReplayPending(ctx, sid, true))
	got, err = GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.True(t, got.ReplayPending)

	require.NoError(t, SetACPSessionReplayPending(ctx, sid, false))
	got, err = GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.False(t, got.ReplayPending)
}
