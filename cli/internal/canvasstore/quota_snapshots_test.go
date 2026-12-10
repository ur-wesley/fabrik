package canvasstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func insertQuotaSnapshotAt(t *testing.T, ctx context.Context, s QuotaSnapshot, capturedAt time.Time) {
	t.Helper()
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	defer releaseDB(db)
	_, err = db.ExecContext(ctx, `
		INSERT INTO canvas_quota_snapshots (provider_id, window_label, percent_left, resets_at, window_seconds, captured_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		s.ProviderID, s.WindowLabel, s.PercentLeft, nullIfEmpty(s.ResetsAt), s.WindowSeconds,
		capturedAt.UTC().Format(quotaSnapshotTimeLayout),
	)
	require.NoError(t, err)
}

func TestRecordQuotaSnapshotsThrottlesUnchangedValues(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	base := QuotaSnapshot{
		ProviderID:    "openai",
		WindowLabel:   "5h",
		PercentLeft:   80,
		ResetsAt:      "2026-12-06T10:00:00Z",
		WindowSeconds: 5 * 3600,
	}

	require.NoError(t, RecordQuotaSnapshots(ctx, []QuotaSnapshot{base}))
	// Same values within the five-minute throttle window: skipped.
	require.NoError(t, RecordQuotaSnapshots(ctx, []QuotaSnapshot{base}))

	rows, err := ListQuotaSnapshots(ctx, "", time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 1)

	// Changed percent_left is always inserted, even inside the throttle window.
	changed := base
	changed.PercentLeft = 75
	require.NoError(t, RecordQuotaSnapshots(ctx, []QuotaSnapshot{changed}))

	// Changed resets_at is always inserted too.
	reset := changed
	reset.ResetsAt = "2026-12-06T15:00:00Z"
	require.NoError(t, RecordQuotaSnapshots(ctx, []QuotaSnapshot{reset}))

	rows, err = ListQuotaSnapshots(ctx, "openai", time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, 80, rows[0].PercentLeft)
	assert.Equal(t, 75, rows[1].PercentLeft)
	assert.Equal(t, "2026-12-06T15:00:00Z", rows[2].ResetsAt)
}

func TestRecordQuotaSnapshotsSkipsBlankKeysAndEmptyInput(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	require.NoError(t, RecordQuotaSnapshots(ctx, nil))
	require.NoError(t, RecordQuotaSnapshots(ctx, []QuotaSnapshot{
		{ProviderID: "", WindowLabel: "5h", PercentLeft: 10},
		{ProviderID: "openai", WindowLabel: "  ", PercentLeft: 10},
	}))

	rows, err := ListQuotaSnapshots(ctx, "", time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestListQuotaSnapshotsFiltersByProviderAndSinceInAscendingOrder(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	now := time.Now().UTC()

	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 10},
		now.Add(-3*time.Hour))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "claude", WindowLabel: "5h", PercentLeft: 50},
		now.Add(-2*time.Hour))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "Weekly",
		PercentLeft: 60, WindowSeconds: 7 * 86400}, now.Add(-time.Hour))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 40},
		now.Add(-30*time.Minute))

	since := now.Add(-150 * time.Minute)

	all, err := ListQuotaSnapshots(ctx, "", since)
	require.NoError(t, err)
	require.Len(t, all, 3, "snapshot older than since must be excluded")
	assert.Equal(t, "claude", all[0].ProviderID)
	assert.Equal(t, "Weekly", all[1].WindowLabel)
	assert.Equal(t, int64(7*86400), all[1].WindowSeconds)
	assert.Equal(t, 40, all[2].PercentLeft)

	openai, err := ListQuotaSnapshots(ctx, "openai", since)
	require.NoError(t, err)
	require.Len(t, openai, 2)
	assert.Equal(t, "openai", openai[0].ProviderID)
	assert.Less(t, openai[0].CapturedAt, openai[1].CapturedAt)

	none, err := ListQuotaSnapshots(ctx, "gemini", since)
	require.NoError(t, err)
	assert.NotNil(t, none)
	assert.Empty(t, none)
}

func TestPruneQuotaSnapshotsDeletesOnlyOlderRows(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	now := time.Now().UTC()

	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 10},
		now.Add(-100*24*time.Hour))
	insertQuotaSnapshotAt(t, ctx, QuotaSnapshot{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 20},
		now.Add(-time.Hour))

	removed, err := PruneQuotaSnapshots(ctx, now.Add(-92*24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(1), removed)

	rows, err := ListQuotaSnapshots(ctx, "", now.Add(-200*24*time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, 20, rows[0].PercentLeft)
}
