package canvasstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLatestQuotaSnapshotsReturnsNewestPerWindow(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	now := time.Now().UTC()

	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 90,
		WindowSeconds: 18000}, now.Add(-2*time.Hour))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 40,
		WindowSeconds: 18000}, now.Add(-time.Minute))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "Weekly",
		PercentLeft: 70, WindowSeconds: 604800}, now.Add(-3*time.Hour))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "Weekly",
		PercentLeft: 65, WindowSeconds: 604800}, now.Add(-time.Hour))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "anthropic", WindowLabel: "5h",
		PercentLeft: 10, WindowSeconds: 18000}, now)

	got, err := LatestQuotaSnapshots(ctx, "openai")
	require.NoError(t, err)
	require.Len(t, got, 2)
	byLabel := map[string]QuotaSnapshot{}
	for _, s := range got {
		byLabel[s.WindowLabel] = s
		assert.Equal(t, "openai", s.ProviderID)
	}
	assert.Equal(t, 40, byLabel["5h"].PercentLeft, "newest 5h row wins")
	assert.Equal(t, 65, byLabel["Weekly"].PercentLeft, "newest weekly row wins")
}

func TestLatestQuotaSnapshotsEmptyProviderAndUnknownProvider(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	got, err := LatestQuotaSnapshots(ctx, "  ")
	require.NoError(t, err)
	assert.Empty(t, got)

	got, err = LatestQuotaSnapshots(ctx, "nobody")
	require.NoError(t, err)
	assert.Empty(t, got)
}
