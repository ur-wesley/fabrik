package canvasstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecordACPSessionUsageCumulativeAndLastTurn(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSessionWithOptions(
		ctx, b.ID, "opencode", "anthropic/claude-sonnet-4", `{}`,
		CreateACPSessionOptions{
			ToolsConfigJSON: `{"skills":{"tdd":true},"mcp":{"github":false}}`,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, `{"skills":{"tdd":true},"mcp":{"github":false}}`, sess.ToolsConfigJSON)

	// Turn 1: 1000 input, 2000 cache read, 500 cache write, 200 output, 50 reasoning, $0.015.
	s1, err := RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		TokensIn:          3500,
		TokensOut:         250,
		ReasoningTokens:   50,
		CacheReadTokens:   2000,
		CacheWriteTokens:  500,
		CostUSD:           0.015,
		LastContextTokens: 3500,
		LastInputTokens:   1000,
		LastOutputTokens:  200,
		LastReasoning:     50,
		LastCacheRead:     2000,
		LastCacheWrite:    500,
	})
	require.NoError(t, err)
	assert.Equal(t, 3500, s1.TokensIn)
	assert.Equal(t, 250, s1.TokensOut)
	assert.Equal(t, 50, s1.ReasoningTokens)
	assert.Equal(t, 2000, s1.CacheReadTokens)
	assert.Equal(t, 500, s1.CacheWriteTokens)
	assert.InDelta(t, 0.015, s1.CostUSD, 1e-9)
	assert.Equal(t, 3500, s1.LastContextTokens)
	assert.Equal(t, 1000, s1.LastInputTokens)
	assert.Equal(t, 200, s1.LastOutputTokens)
	assert.Equal(t, 50, s1.LastReasoningTokens)
	assert.Equal(t, 2000, s1.LastCacheReadTokens)
	assert.Equal(t, 500, s1.LastCacheWriteTokens)
	assert.NotEmpty(t, s1.LastTurnAt)

	// Turn 2: cumulative sums increase, while last-turn snapshot reflects ONLY turn 2's footprint.
	s2, err := RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		TokensIn:          4200,
		TokensOut:         310,
		ReasoningTokens:   90,
		CacheReadTokens:   3000,
		CacheWriteTokens:  0,
		CostUSD:           0.025,
		LastContextTokens: 4200,
		LastInputTokens:   1200,
		LastOutputTokens:  220,
		LastReasoning:     90,
		LastCacheRead:     3000,
		LastCacheWrite:    0,
	})
	require.NoError(t, err)
	assert.Equal(t, 7700, s2.TokensIn)
	assert.Equal(t, 560, s2.TokensOut)
	assert.Equal(t, 140, s2.ReasoningTokens)
	assert.Equal(t, 5000, s2.CacheReadTokens)
	assert.Equal(t, 500, s2.CacheWriteTokens)
	assert.InDelta(t, 0.040, s2.CostUSD, 1e-9)
	assert.Equal(t, 4200, s2.LastContextTokens)
	assert.Equal(t, 1200, s2.LastInputTokens)
	assert.Equal(t, 220, s2.LastOutputTokens)
	assert.Equal(t, 90, s2.LastReasoningTokens)
	assert.Equal(t, 3000, s2.LastCacheReadTokens)
	assert.Equal(t, 0, s2.LastCacheWriteTokens)

	// ListACPSessions returns the same fields.
	listed, err := ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, s2.LastContextTokens, listed[0].LastContextTokens)
	assert.Equal(t, s2.ToolsConfigJSON, listed[0].ToolsConfigJSON)
}

func TestACPSessionToolsConfigSetAndValidation(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	assert.Equal(t, `{}`, sess.ToolsConfigJSON)

	updated, err := SetACPSessionToolsConfig(ctx, sess.ID, `{"skills":{"ponytail":false},"mcp":{"fabrik":true}}`)
	require.NoError(t, err)
	assert.Equal(t, `{"skills":{"ponytail":false},"mcp":{"fabrik":true}}`, updated.ToolsConfigJSON)

	_, err = SetACPSessionToolsConfig(ctx, sess.ID, `[]`)
	require.Error(t, err)
	_, err = SetACPSessionToolsConfig(ctx, sess.ID, `{bad`)
	require.Error(t, err)
}
