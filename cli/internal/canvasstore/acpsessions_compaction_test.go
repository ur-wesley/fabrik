package canvasstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetACPSessionProviderSessionID(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "anthropic/claude-sonnet-4", `{}`)
	require.NoError(t, err)

	updated, err := SetACPSessionProviderSessionID(ctx, sess.ID, " prov-123 ")
	require.NoError(t, err)
	assert.Equal(t, "prov-123", updated.ProviderSessionID)

	loaded, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "prov-123", loaded.ProviderSessionID)

	_, err = SetACPSessionProviderSessionID(ctx, "missing", "x")
	require.Error(t, err)
}

func TestRecordACPSessionUsagePromptCacheAndCompactionSettings(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "anthropic/claude-sonnet-4", `{}`)
	require.NoError(t, err)

	updated, err := RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		LastContextTokens:    1200,
		LastInputTokens:      1000,
		PromptCacheExpiresAt: "2026-12-14T12:00:00Z",
		PromptCacheTTLMS:     300000,
		AutoCompactThreshold: 180000,
	})
	require.NoError(t, err)
	assert.Equal(t, "2026-12-14T12:00:00Z", updated.PromptCacheExpiresAt)
	assert.Equal(t, 300000, updated.PromptCacheTTLMS)
	assert.Equal(t, 180000, updated.AutoCompactThreshold)
	assert.Empty(t, updated.LastCompactedAt)

	listed, err := ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "2026-12-14T12:00:00Z", listed[0].PromptCacheExpiresAt)
	assert.Equal(t, 300000, listed[0].PromptCacheTTLMS)
	assert.Equal(t, 180000, listed[0].AutoCompactThreshold)
	assert.False(t, listed[0].CompactionDismissed)

	// A later turn without cache/compaction hints preserves prior metadata.
	same, err := RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		LastContextTokens: 1500,
		LastInputTokens:   1200,
	})
	require.NoError(t, err)
	assert.Equal(t, "2026-12-14T12:00:00Z", same.PromptCacheExpiresAt)
	assert.Equal(t, 300000, same.PromptCacheTTLMS)
	assert.Equal(t, 180000, same.AutoCompactThreshold)
	assert.Equal(t, 1500, same.LastContextTokens)
}

func TestRecordACPSessionUsageCompactedInTurnClearsExpiryAndAllowsZeroContext(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "anthropic/claude-sonnet-4", `{}`)
	require.NoError(t, err)

	_, err = RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		LastContextTokens:    5000,
		PromptCacheExpiresAt: "2026-12-14T12:00:00Z",
	})
	require.NoError(t, err)

	compacted, err := RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		CompactedInTurn:   true,
		LastContextTokens: 0,
	})
	require.NoError(t, err)
	assert.Empty(t, compacted.PromptCacheExpiresAt, "compaction with no new expiry clears it")
	assert.NotEmpty(t, compacted.LastCompactedAt)
	assert.Equal(t, 0, compacted.LastContextTokens, "compaction may shrink context to zero")

	// A later normal turn preserves last_compacted_at and does not overwrite context with 0.
	after, err := RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		LastContextTokens: 0,
	})
	require.NoError(t, err)
	assert.Equal(t, compacted.LastCompactedAt, after.LastCompactedAt)
	assert.Equal(t, 0, after.LastContextTokens)
}

func TestRecordACPSessionCompacted(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "anthropic/claude-sonnet-4", `{}`)
	require.NoError(t, err)

	_, err = RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		TokensIn:             4000,
		TokensOut:            300,
		CacheReadTokens:      2000,
		CacheWriteTokens:     400,
		LastContextTokens:    4000,
		LastInputTokens:      4000,
		LastOutputTokens:     300,
		LastReasoning:        25,
		LastCacheRead:        2000,
		LastCacheWrite:       400,
		PromptCacheExpiresAt: "2026-12-14T12:00:00Z",
		PromptCacheTTLMS:     300000,
	})
	require.NoError(t, err)
	_, err = SetACPSessionCompactionDismissed(ctx, sess.ID, true)
	require.NoError(t, err)

	compacted, err := RecordACPSessionCompacted(ctx, sess.ID, 750)
	require.NoError(t, err)
	assert.NotEmpty(t, compacted.LastCompactedAt)
	assert.Equal(t, 750, compacted.LastContextTokens)
	assert.Equal(t, 750, compacted.LastInputTokens)
	assert.Equal(t, 0, compacted.LastOutputTokens)
	assert.Equal(t, 0, compacted.LastReasoningTokens)
	assert.Equal(t, 0, compacted.LastCacheReadTokens)
	assert.Equal(t, 0, compacted.LastCacheWriteTokens)
	assert.Empty(t, compacted.PromptCacheExpiresAt)
	assert.Equal(t, 0, compacted.PromptCacheTTLMS)
	assert.False(t, compacted.CompactionDismissed)
	// Cumulative counters are untouched.
	assert.Equal(t, 4000, compacted.TokensIn)
	assert.Equal(t, 300, compacted.TokensOut)

	// Negative after-context clamps to zero.
	again, err := RecordACPSessionCompacted(ctx, sess.ID, -10)
	require.NoError(t, err)
	assert.Equal(t, 0, again.LastContextTokens)
	assert.Equal(t, 0, again.LastInputTokens)

	_, err = RecordACPSessionCompacted(ctx, "missing", 10)
	require.Error(t, err)
}

func TestSetACPSessionCompactionDismissed(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "anthropic/claude-sonnet-4", `{}`)
	require.NoError(t, err)

	dismissed, err := SetACPSessionCompactionDismissed(ctx, sess.ID, true)
	require.NoError(t, err)
	assert.True(t, dismissed.CompactionDismissed)

	loaded, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.True(t, loaded.CompactionDismissed)

	cleared, err := SetACPSessionCompactionDismissed(ctx, sess.ID, false)
	require.NoError(t, err)
	assert.False(t, cleared.CompactionDismissed)

	_, err = SetACPSessionCompactionDismissed(ctx, "missing", true)
	require.Error(t, err)
}
