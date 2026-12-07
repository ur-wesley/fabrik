package canvasstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecordTokenUsageEventSkipsZeroEvents(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	require.NoError(t, RecordTokenUsageEvent(ctx, TokenUsageEvent{Provider: "claude", Source: TokenUsageSourceChat}))

	got, err := QueryUsageInsights(ctx, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Empty(t, got.Daily)
	assert.Empty(t, got.Models)
	assert.Empty(t, got.Sources)
}

func TestRecordTokenUsageEventRejectsUnknownSource(t *testing.T) {
	useTempCanvas(t)
	err := RecordTokenUsageEvent(context.Background(), TokenUsageEvent{
		Provider: "claude", Source: "other", TokensIn: 1,
	})
	require.Error(t, err)
}

func TestQueryUsageInsightsAggregatesDailyModelsAndSources(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	day1 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 5, 23, 30, 0, 0, time.UTC)

	events := []TokenUsageEvent{
		{Provider: "Claude", Model: "sonnet", Source: TokenUsageSourceChat, SessionID: "s1",
			TokensIn: 100, TokensOut: 10, CacheRead: 60, CacheWrite: 5, CostUSD: 0.5, CreatedAt: day1},
		{Provider: "claude", Model: "sonnet", Source: TokenUsageSourceQueue,
			TokensIn: 50, TokensOut: 5, CostUSD: 0.25, CreatedAt: day2},
		{Provider: "claude", Model: "opus", Source: TokenUsageSourceChat, SessionID: "s2",
			TokensIn: 200, TokensOut: 20, CostUSD: 2, CreatedAt: day2},
		{Provider: "opencode", Model: "gpt", Source: TokenUsageSourceChat, SessionID: "s3",
			TokensIn: 30, TokensOut: 3, CostUSD: 0.1, CreatedAt: day2},
	}
	for _, ev := range events {
		require.NoError(t, RecordTokenUsageEvent(ctx, ev))
	}

	got, err := QueryUsageInsights(ctx, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	require.Len(t, got.Daily, 3)
	assert.Equal(t, UsageDailyPoint{Day: "2026-12-04", Provider: "claude", TokensIn: 100, TokensOut: 10,
		CacheRead: 60, CacheWrite: 5, CostUSD: 0.5}, got.Daily[0])
	assert.Equal(t, "2026-12-05", got.Daily[1].Day)
	assert.Equal(t, "claude", got.Daily[1].Provider)
	assert.Equal(t, 250, got.Daily[1].TokensIn)
	assert.Equal(t, "opencode", got.Daily[2].Provider)
	assert.Equal(t, "2026-12-05", got.Daily[2].Day)

	require.Len(t, got.Models, 3)
	byKey := map[string]UsageModelStat{}
	for _, m := range got.Models {
		byKey[m.Provider+"/"+m.Model] = m
	}
	assert.Equal(t, 2, byKey["claude/sonnet"].Events)
	assert.Equal(t, 150, byKey["claude/sonnet"].TokensIn)
	assert.Equal(t, 60, byKey["claude/sonnet"].CacheRead)
	assert.Equal(t, 1, byKey["claude/opus"].Events)
	assert.Equal(t, 2.0, byKey["claude/opus"].CostUSD)

	require.Len(t, got.Sources, 3)
	sourceEvents := map[string]int{}
	for _, s := range got.Sources {
		sourceEvents[s.Provider+"/"+s.Source] = s.Events
	}
	assert.Equal(t, 1, sourceEvents["claude/queue"])
	assert.Equal(t, 2, sourceEvents["claude/chat"])
	assert.Equal(t, 1, sourceEvents["opencode/chat"])

	assert.Equal(t, 380, got.Totals.TokensIn)
	assert.Equal(t, 38, got.Totals.TokensOut)
	assert.Equal(t, 60, got.Totals.CacheRead)
	assert.Equal(t, 5, got.Totals.CacheWrite)
	assert.InDelta(t, 2.85, got.Totals.CostUSD, 1e-9)
}

func TestQueryUsageInsightsCacheHitRate(t *testing.T) {
	tests := []struct {
		name string
		ev   []TokenUsageEvent
		want float64
	}{
		{
			name: "cache reads are a share of inclusive tokens_in",
			ev:   []TokenUsageEvent{{Provider: "claude", Source: TokenUsageSourceChat, TokensIn: 100, CacheRead: 40}},
			want: 0.4,
		},
		{
			name: "zero tokens_in yields zero rate",
			ev:   []TokenUsageEvent{{Provider: "claude", Source: TokenUsageSourceQueue, TokensOut: 10}},
			want: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempCanvas(t)
			ctx := context.Background()
			for _, ev := range tt.ev {
				require.NoError(t, RecordTokenUsageEvent(ctx, ev))
			}
			got, err := QueryUsageInsights(ctx, time.Now().Add(-time.Hour))
			require.NoError(t, err)
			assert.InDelta(t, tt.want, got.Totals.CacheHitRate, 1e-9)
		})
	}
}

func TestQueryUsageInsightsFiltersBySince(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	now := time.Now().UTC()

	require.NoError(t, RecordTokenUsageEvent(ctx, TokenUsageEvent{
		Provider: "claude", Source: TokenUsageSourceChat, TokensIn: 10, CreatedAt: now.Add(-48 * time.Hour),
	}))
	require.NoError(t, RecordTokenUsageEvent(ctx, TokenUsageEvent{
		Provider: "claude", Source: TokenUsageSourceChat, TokensIn: 20, CreatedAt: now.Add(-time.Hour),
	}))

	got, err := QueryUsageInsights(ctx, now.Add(-24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, 20, got.Totals.TokensIn)
	require.Len(t, got.Daily, 1)
}

func TestPruneTokenUsageEventsDeletesOnlyOlderRows(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	now := time.Now().UTC()

	require.NoError(t, RecordTokenUsageEvent(ctx, TokenUsageEvent{
		Provider: "claude", Source: TokenUsageSourceChat, TokensIn: 10, CreatedAt: now.Add(-100 * 24 * time.Hour),
	}))
	require.NoError(t, RecordTokenUsageEvent(ctx, TokenUsageEvent{
		Provider: "claude", Source: TokenUsageSourceChat, TokensIn: 20, CreatedAt: now.Add(-time.Hour),
	}))

	removed, err := PruneTokenUsageEvents(ctx, now.Add(-92*24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(1), removed)

	got, err := QueryUsageInsights(ctx, now.Add(-200*24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, 20, got.Totals.TokensIn)
}
