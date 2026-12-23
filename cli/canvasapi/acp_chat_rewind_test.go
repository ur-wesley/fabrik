package canvasapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestSetChatProviderResetsSession(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sid := startCheckpointSession(t, b,
		func(_ context.Context, _ SessionHandle, userMsg string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "reply to " + userMsg}
		})
	_, err := StreamChat(sid, "first", nil)
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sid, "ps-1"))
	_, live := defaultChatStore.get(sid)
	require.True(t, live, "the test starts with a live handle")

	sess, err := SetChatProvider(sid, "claude", "claude-test-model")
	require.NoError(t, err)
	assert.Equal(t, "claude", sess.Provider)
	assert.Equal(t, "claude-test-model", sess.Model)
	assert.True(t, sess.ReplayPending)
	assert.Empty(t, sess.ProviderSessionID)

	_, live = defaultChatStore.get(sid)
	assert.False(t, live, "a provider switch drops the live handle")

	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	assert.Len(t, msgs, 2, "a provider switch keeps the transcript for the replay")
}
