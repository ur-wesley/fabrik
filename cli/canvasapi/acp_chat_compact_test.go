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
	compactErr error
	*scriptedChatProvider
	lastHandle   SessionHandle
	compactCalls int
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

func TestCompactChatFallbackClearsStaleCompactionState(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-fallback-stale"))
	_, err = canvasstore.RecordACPSessionUsage(ctx, sess.ID, canvasstore.ACPSessionTurnUsage{
		LastContextTokens:    40_000,
		LastOutputTokens:     120,
		LastReasoning:        15,
		PromptCacheExpiresAt: "2026-12-14T12:00:00Z",
		PromptCacheTTLMS:     300_000,
	})
	require.NoError(t, err)
	_, err = canvasstore.SetACPSessionCompactionDismissed(ctx, sess.ID, true)
	require.NoError(t, err)

	updated, err := CompactChat(sess.ID)
	require.NoError(t, err)
	assert.True(t, updated.ReplayPending)
	assert.Equal(t, "", updated.ProviderSessionID)
	assert.Equal(t, 0, updated.LastContextTokens)
	assert.Equal(t, 0, updated.LastOutputTokens)
	assert.Equal(t, 0, updated.LastReasoningTokens)
	assert.Empty(t, updated.PromptCacheExpiresAt)
	assert.Equal(t, 0, updated.PromptCacheTTLMS)
	assert.NotEmpty(t, updated.LastCompactedAt)
	assert.False(t, updated.CompactionDismissed)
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

type instructionsCompactTestProvider struct {
	*compactTestProvider
	instrCalls int
	lastInstr  string
}

func (p *instructionsCompactTestProvider) CompactWithInstructions(
	_ context.Context, handle SessionHandle, instructions string,
) error {
	p.instrCalls++
	p.lastInstr = instructions
	p.lastHandle = handle
	return p.compactErr
}

type nativeCompactProviderWithStart struct {
	*compactTestProvider
	startCalls int
}

func (p *nativeCompactProviderWithStart) StartSession(
	_ context.Context, boardID, model string, scope []string,
) (SessionHandle, error) {
	p.startCalls++
	return SessionHandle{
		ID:       "h-restarted",
		Provider: canvasacp.ProviderOpenCode,
		BoardID:  boardID,
		Model:    model,
		Scope:    scope,
	}, nil
}

func TestCompactChatWithInstructionsUsesInstructionsProvider(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-instr-1"))
	sess, err = canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)

	base := &compactTestProvider{scriptedChatProvider: &scriptedChatProvider{}}
	prov := &instructionsCompactTestProvider{compactTestProvider: base}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-instr-1",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-instr-1",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	updated, err := CompactChatWithOptions(sess.ID, CompactChatOptions{
		Instructions:        " keep the API design ",
		AllowReplayFallback: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, prov.instrCalls)
	assert.Equal(t, "keep the API design", prov.lastInstr)
	assert.Equal(t, 0, base.compactCalls, "plain Compact must not be used when instructions are given")
	assert.Equal(t, "ps-instr-1", updated.ProviderSessionID)
	assert.False(t, updated.ReplayPending)
}

func TestCompactChatWithInstructionsRejectsProviderWithoutInstructionSupport(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-instr-2"))
	sess, err = canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)

	prov := &compactTestProvider{scriptedChatProvider: &scriptedChatProvider{}}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-instr-2",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-instr-2",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	_, err = CompactChatWithOptions(sess.ID, CompactChatOptions{
		Instructions:        "focus on auth",
		AllowReplayFallback: false,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider does not support native /compact")
	assert.Equal(t, 0, prov.compactCalls, "instructions must not be silently dropped")
}

func TestCompactChatWithOptionsRejectsFallbackWhenDisabled(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-nofallback"))
	sess, err = canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)

	_, err = CompactChatWithOptions(sess.ID, CompactChatOptions{AllowReplayFallback: false})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider does not support native /compact")

	loaded, gerr := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, gerr)
	assert.Equal(t, "ps-nofallback", loaded.ProviderSessionID, "failed non-fallback compact must not reset the provider session")
	assert.False(t, loaded.ReplayPending)
}

func TestCompactChatNativeSuccessClearsReplayPendingAndEmitsEvent(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-live-3"))
	require.NoError(t, canvasstore.SetACPSessionReplayPending(ctx, sess.ID, true))
	sess, err = canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)

	prov := &compactTestProvider{scriptedChatProvider: &scriptedChatProvider{}}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-compact-3",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-live-3",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	type emitted struct {
		name, boardID, sessionID string
		payload                  map[string]any
	}
	var got []emitted
	SetControlPlaneHooks(func(name, boardID, sessionID string, payload map[string]any) {
		got = append(got, emitted{name: name, boardID: boardID, sessionID: sessionID, payload: payload})
	}, nil)
	t.Cleanup(func() { SetControlPlaneHooks(nil, nil) })

	updated, err := CompactChatWithOptions(sess.ID, CompactChatOptions{
		AllowReplayFallback: true,
		Trigger:             "manual-test",
	})
	require.NoError(t, err)
	assert.False(t, updated.ReplayPending)
	assert.Equal(t, "ps-live-3", updated.ProviderSessionID)
	assert.NotEmpty(t, updated.LastCompactedAt)
	require.Len(t, got, 1)
	assert.Equal(t, CanvasEventChatCompacted, got[0].name)
	assert.Equal(t, b.ID, got[0].boardID)
	assert.Equal(t, sess.ID, got[0].sessionID)
	assert.Equal(t, "manual-test", got[0].payload["trigger"])
}

func TestCompactChatResolvesRestartedSessionProvider(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-restarted"))
	sess, err = canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)

	// Simulate an app restart: no cached live entry, only the persisted session.
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	prov := &nativeCompactProviderWithStart{
		compactTestProvider: &compactTestProvider{scriptedChatProvider: &scriptedChatProvider{}},
	}
	prev := liveProviderFor
	liveProviderFor = func(context.Context, string, string) (canvasacp.ACPProvider, error) {
		return prov, nil
	}
	t.Cleanup(func() { liveProviderFor = prev })

	updated, err := CompactChatWithOptions(sess.ID, CompactChatOptions{AllowReplayFallback: false})
	require.NoError(t, err)
	assert.Equal(t, 1, prov.startCalls)
	assert.Equal(t, 1, prov.compactCalls)
	assert.Equal(t, "ps-restarted", prov.lastHandle.ProviderSessionID)
	assert.Equal(t, "ps-restarted", updated.ProviderSessionID)
}

func TestDismissChatCompactionPrompt(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	_, err = DismissChatCompactionPrompt("   ", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "session id is required")

	dismissed, err := DismissChatCompactionPrompt(sess.ID, true)
	require.NoError(t, err)
	assert.True(t, dismissed.CompactionDismissed)

	loaded, err := canvasstore.GetACPSession(context.Background(), sess.ID)
	require.NoError(t, err)
	assert.True(t, loaded.CompactionDismissed)

	cleared, err := DismissChatCompactionPrompt(sess.ID, false)
	require.NoError(t, err)
	assert.False(t, cleared.CompactionDismissed)
}

func TestComputeChatTurnUsageTracksCompactionAndPostCompactionContext(t *testing.T) {
	usage := computeChatTurnUsage("hello", "world", []PatchEvent{
		{
			Kind:                 canvasacp.EventKindActivity,
			Status:               "finish",
			TokensIn:             50_000,
			TokensOut:            100,
			ContextTokens:        50_000,
			ReasoningTokens:      20,
			CacheReadTokens:      10_000,
			CacheWriteTokens:     1_000,
			PromptCacheTTLMS:     300_000,
			PromptCacheExpiresAt: "2026-12-14T12:00:00Z",
			AutoCompactThreshold: 167_000,
		},
		{
			Kind:                 canvasacp.EventKindCompaction,
			Status:               "compacted",
			PreCompactTokens:     50_000,
			PostCompactTokens:    12_000,
			AutoCompactThreshold: 167_000,
		},
		{
			Kind:                 canvasacp.EventKindActivity,
			Status:               "finish",
			TokensIn:             13_000,
			TokensOut:            50,
			ContextTokens:        13_000,
			CacheReadTokens:      0,
			CacheWriteTokens:     512,
			PromptCacheTTLMS:     3_600_000,
			PromptCacheExpiresAt: "2026-12-14T13:00:00Z",
			AutoCompactThreshold: 168_000,
		},
	})
	assert.Equal(t, 63_000, usage.TokensIn)
	assert.Equal(t, 150, usage.TokensOut)
	assert.True(t, usage.CompactedInTurn)
	assert.Equal(t, 13_000, usage.LastContextTokens, "post-compaction usage must win over the pre-compaction peak")
	assert.Equal(t, 12_488, usage.LastInputTokens)
	assert.Equal(t, 50, usage.LastOutputTokens)
	assert.Equal(t, 0, usage.LastCacheRead)
	assert.Equal(t, 512, usage.LastCacheWrite)
	assert.Equal(t, "2026-12-14T13:00:00Z", usage.PromptCacheExpiresAt)
	assert.Equal(t, 3_600_000, usage.PromptCacheTTLMS)
	assert.Equal(t, 168_000, usage.AutoCompactThreshold)
}

func TestComputeChatTurnUsageUsesPostCompactTokensWhenNoLaterUsage(t *testing.T) {
	usage := computeChatTurnUsage("hello", "world", []PatchEvent{
		{
			Kind:                 canvasacp.EventKindActivity,
			Status:               "finish",
			TokensIn:             50_000,
			TokensOut:            100,
			ContextTokens:        50_000,
			CacheReadTokens:      10_000,
			CacheWriteTokens:     1_000,
			PromptCacheTTLMS:     300_000,
			PromptCacheExpiresAt: "2026-12-14T12:00:00Z",
		},
		{
			Kind:              canvasacp.EventKindCompaction,
			Status:            "done",
			PostCompactTokens: 12_000,
		},
	})
	assert.True(t, usage.CompactedInTurn)
	assert.Equal(t, 12_000, usage.LastContextTokens)
	assert.Equal(t, 0, usage.LastOutputTokens)
	assert.Equal(t, 0, usage.LastCacheRead)
	assert.Equal(t, 0, usage.LastCacheWrite)
	assert.Empty(t, usage.PromptCacheExpiresAt, "compaction leaves no warm prompt cache")
	assert.Zero(t, usage.PromptCacheTTLMS)
}

func TestComputeChatTurnUsageCompactionWithNoPostTokensResetsContext(t *testing.T) {
	usage := computeChatTurnUsage("hello", "world", []PatchEvent{
		{
			Kind:             canvasacp.EventKindActivity,
			Status:           "finish",
			TokensIn:         50_000,
			TokensOut:        100,
			ContextTokens:    50_000,
			CacheReadTokens:  10_000,
			CacheWriteTokens: 1_000,
		},
		{
			Kind:   canvasacp.EventKindCompaction,
			Status: "compacted",
		},
	})
	assert.True(t, usage.CompactedInTurn)
	assert.Equal(t, 0, usage.LastContextTokens)
	assert.Equal(t, 0, usage.LastOutputTokens)
	assert.Equal(t, 0, usage.LastCacheRead)
	assert.Equal(t, 0, usage.LastCacheWrite)
}

func TestComputeChatTurnUsageIgnoresUnfinishedCompaction(t *testing.T) {
	usage := computeChatTurnUsage("hello", "world", []PatchEvent{
		{
			Kind:             canvasacp.EventKindActivity,
			Status:           "finish",
			TokensIn:         50_000,
			TokensOut:        100,
			ContextTokens:    50_000,
			CacheReadTokens:  10_000,
			CacheWriteTokens: 1_000,
		},
		{
			Kind:   canvasacp.EventKindCompaction,
			Status: "running",
			Title:  "Compacting context…",
		},
	})
	assert.False(t, usage.CompactedInTurn)
	assert.Equal(t, 50_000, usage.LastContextTokens)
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
