package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type compactTestProvider struct {
	*scriptedChatProvider
	compactErr   error
	compactCalls int
	lastHandle   SessionHandle
}

func (p *compactTestProvider) Compact(_ context.Context, handle SessionHandle) error {
	p.compactCalls++
	p.lastHandle = handle
	return p.compactErr
}

func compactMarkerMessages(t *testing.T, sid string) []canvasstore.ChatMessage {
	t.Helper()
	msgs, err := canvasstore.ListChatMessages(context.Background(), sid)
	require.NoError(t, err)
	return msgs
}

func TestCompactChatRejectsBlankSessionID(t *testing.T) {
	_, err := CompactChat("   ")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "session id is required")
}

func TestCompactChatRejectsInFlightTurn(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	running, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, running) })

	_, err = CompactChat(sess.ID)
	require.ErrorIs(t, err, ErrTurnInFlight)
}

func TestCompactChatFallbackResetsProviderSession(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	// FakeProvider does not implement CompactProvider, so CompactChat must
	// take the replay fallback: clear provider_session_id, set replay_pending.
	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-fallback-1"))
	sess, err = canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	require.Equal(t, "ps-fallback-1", sess.ProviderSessionID)

	updated, err := CompactChat(sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "", updated.ProviderSessionID)
	assert.True(t, updated.ReplayPending)

	msgs := compactMarkerMessages(t, sess.ID)
	require.NotEmpty(t, msgs)
	last := msgs[len(msgs)-1]
	assert.Equal(t, "assistant", last.Role)
	assert.Equal(t, "", last.Body)
	require.NotNil(t, last.ActivityJSON)
	var activity []PatchEvent
	require.NoError(t, json.Unmarshal([]byte(*last.ActivityJSON), &activity))
	require.Len(t, activity, 1)
	assert.Equal(t, canvasacp.EventKindCompaction, activity[0].Kind)
	assert.Equal(t, "Context compacted", activity[0].Title)
	assert.Equal(t, "done", activity[0].Status)
}

func TestCompactChatSuccessKeepsProviderSession(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-live-1"))
	sess, err = canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)

	prov := &compactTestProvider{scriptedChatProvider: &scriptedChatProvider{}}
	handle := SessionHandle{
		ID:                "h-compact-1",
		Provider:          canvasacp.ProviderOpenCode,
		BoardID:           b.ID,
		Model:             "fake-default",
		ProviderSessionID: "ps-live-1",
	}
	defaultChatStore.set(sess.ID, chatEntry{provider: prov, handle: handle})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	updated, err := CompactChat(sess.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, prov.compactCalls)
	assert.Equal(t, "ps-live-1", prov.lastHandle.ProviderSessionID)
	assert.Equal(t, "ps-live-1", updated.ProviderSessionID, "successful compact must keep the provider session")
	assert.False(t, updated.ReplayPending)

	msgs := compactMarkerMessages(t, sess.ID)
	require.NotEmpty(t, msgs)
	last := msgs[len(msgs)-1]
	require.NotNil(t, last.ActivityJSON)
	var activity []PatchEvent
	require.NoError(t, json.Unmarshal([]byte(*last.ActivityJSON), &activity))
	require.Len(t, activity, 1)
	assert.Equal(t, canvasacp.EventKindCompaction, activity[0].Kind)
}

func TestCompactChatProviderErrorFallsBackToReplay(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-live-2"))

	prov := &compactTestProvider{
		scriptedChatProvider: &scriptedChatProvider{},
		compactErr:           errors.New("no live server"),
	}
	handle := SessionHandle{
		ID:                "h-compact-2",
		Provider:          canvasacp.ProviderOpenCode,
		BoardID:           b.ID,
		Model:             "fake-default",
		ProviderSessionID: "ps-live-2",
	}
	defaultChatStore.set(sess.ID, chatEntry{provider: prov, handle: handle})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	updated, err := CompactChat(sess.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, prov.compactCalls)
	assert.Equal(t, "", updated.ProviderSessionID)
	assert.True(t, updated.ReplayPending)
}
