package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// fakeQuotaGuard returns a guard with injected clock, config and snapshots.
// Notifications go to the real canvas store, so the test must call useTempCanvas when it
// relies on dedupe; otherwise pass a noop notify.
func fakeQuotaGuard(now time.Time, minPct int, snaps []canvasstore.QuotaSnapshot) (*quotaGuard, *atomic.Int32) {
	calls := &atomic.Int32{}
	g := &quotaGuard{
		now:        func() time.Time { return now },
		resolve:    func(_ context.Context, p, m string) (string, string) { return p, m },
		minPercent: func(context.Context, string) int { return minPct },
		snapshots: func(_ context.Context, _ string) ([]canvasstore.QuotaSnapshot, error) {
			calls.Add(1)
			return snaps, nil
		},
		notify:       func(context.Context, canvasstore.NotificationInput) error { return nil },
		pending:      map[string]bool{},
		recheckEvery: time.Minute,
	}
	return g, calls
}

func snapFor(now time.Time, percent int, resets string, capturedAgo time.Duration) canvasstore.QuotaSnapshot {
	return canvasstore.QuotaSnapshot{
		ProviderID:    "anthropic",
		WindowLabel:   "5h",
		PercentLeft:   percent,
		ResetsAt:      resets,
		WindowSeconds: 5 * 3600,
		CapturedAt:    now.Add(-capturedAgo).UTC().Format("2006-01-02T15:04:05.000Z07:00"),
	}
}

func TestQuotaGuardBlocksOnlyBelowMinimum(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour).Format(time.RFC3339)
	job := canvasstore.QueueJob{Provider: "claude", Model: "sonnet"}

	tests := []struct {
		name        string
		minPct      int
		percentLeft int
		wantBlocked bool
	}{
		{name: "below minimum blocks", minPct: 10, percentLeft: 9, wantBlocked: true},
		{name: "exactly at minimum allows", minPct: 10, percentLeft: 10, wantBlocked: false},
		{name: "above minimum allows", minPct: 10, percentLeft: 60, wantBlocked: false},
		{name: "guard off allows", minPct: 0, percentLeft: 0, wantBlocked: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, _ := fakeQuotaGuard(now, tt.minPct, []canvasstore.QuotaSnapshot{snapFor(now, tt.percentLeft,
				future, time.Minute)})
			blocks, err := g.blocksFor(context.Background(), job)
			require.NoError(t, err)
			assert.Equal(t, tt.wantBlocked, len(blocks) > 0)
		})
	}
}

func TestQuotaGuardFailsOpenOnMissingOrStaleData(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour).Format(time.RFC3339)
	job := canvasstore.QueueJob{Provider: "claude"}

	tests := []struct {
		name  string
		snaps []canvasstore.QuotaSnapshot
	}{
		{name: "no snapshot", snaps: nil},
		{name: "snapshot older than 30 minutes", snaps: []canvasstore.QuotaSnapshot{snapFor(now, 1, future, 31*time.Minute)}},
		{name: "unparsable captured_at", snaps: []canvasstore.QuotaSnapshot{{ProviderID: "anthropic",
			WindowLabel: "5h", PercentLeft: 1, WindowSeconds: 18000, CapturedAt: "yesterday"}}},
		{name: "unparsable resets_at", snaps: []canvasstore.QuotaSnapshot{snapFor(now, 1, "soon", time.Minute)}},
		{name: "window length unknown", snaps: []canvasstore.QuotaSnapshot{{ProviderID: "anthropic",
			WindowLabel: "credits", PercentLeft: 1, WindowSeconds: 0,
			CapturedAt: now.UTC().Format("2006-01-02T15:04:05.000Z07:00")}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, _ := fakeQuotaGuard(now, 10, tt.snaps)
			blocks, err := g.blocksFor(context.Background(), job)
			require.NoError(t, err)
			assert.Empty(t, blocks)
		})
	}
}

func TestQuotaGuardIgnoresPastResetAndBlocksEmptyReset(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	job := canvasstore.QueueJob{Provider: "claude"}

	past := now.Add(-time.Minute).Format(time.RFC3339)
	g, _ := fakeQuotaGuard(now, 10, []canvasstore.QuotaSnapshot{snapFor(now, 1, past, time.Minute)})
	blocks, err := g.blocksFor(context.Background(), job)
	require.NoError(t, err)
	assert.Empty(t, blocks, "a reset in the past means the window already refreshed")

	g, _ = fakeQuotaGuard(now, 10, []canvasstore.QuotaSnapshot{snapFor(now, 1, "", time.Minute)})
	blocks, err = g.blocksFor(context.Background(), job)
	require.NoError(t, err)
	assert.Len(t, blocks, 1, "empty resets_at keeps the block until a newer snapshot arrives")
}

func TestQuotaGuardNotifiesOncePerWindowCycle(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	now := time.Now().UTC()
	resets := now.Add(time.Hour).Format(time.RFC3339)

	q := NewSequentialQueue(nil, func(context.Context, canvasstore.QueueJob) (string, string, error) {
		return "ok", "", nil
	})
	g := q.quota
	g.recheck = nil // no timer in this test
	g.minPercent = func(context.Context, string) int { return 10 }
	g.snapshots = func(context.Context, string) ([]canvasstore.QuotaSnapshot, error) {
		return []canvasstore.QuotaSnapshot{snapFor(now, 3, resets, time.Minute)}, nil
	}
	g.now = func() time.Time { return now }

	job := canvasstore.QueueJob{ID: "j1", BoardID: "b1", Provider: "claude"}
	for range 3 {
		_, _, _ = q.filterQuotaGuarded(ctx, "b1", []canvasstore.QueueJob{job}, nil)
	}

	got, err := canvasstore.ListNotifications(ctx, 50)
	require.NoError(t, err)
	var guardRows []canvasstore.Notification
	for _, n := range got {
		if n.Kind == canvasstore.NotificationKindQuota {
			guardRows = append(guardRows, n)
		}
	}
	require.Len(t, guardRows, 1, "same provider, window and reset yields a single notification")
	assert.Equal(t, "quota-guard:anthropic:5h:"+resets, guardRows[0].DedupeKey)
}

func TestSequentialQueueDefersBlockedJobWithoutClaimingOrSpinning(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	// Config: opencode guard at 50% for openai-backed models.
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	pc := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	pc.QuotaGuardMinPercent = 50
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = pc
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	resets := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	require.NoError(t, canvasstore.RecordQuotaSnapshots(ctx, []canvasstore.QuotaSnapshot{
		{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 80, ResetsAt: resets, WindowSeconds: 18000},
	}))

	var ran atomic.Int32
	q := NewSequentialQueue(nil, func(context.Context, canvasstore.QueueJob) (string, string, error) {
		ran.Add(1)
		return "ok", "", nil
	})
	q.quota.recheckEvery = time.Hour // keep the armed timer from firing during the test

	job, err := canvasstore.CreateQueueJob(ctx, b.ID, canvasstore.QueueJobInput{
		Kind: "build", Lane: "sequential", Status: "queued", Provider: "opencode", Model: "openai/gpt-5",
	})
	require.NoError(t, err)

	// Current reading is 10% left: the job must stay queued.
	require.NoError(t, canvasstore.RecordQuotaSnapshots(ctx, []canvasstore.QuotaSnapshot{
		{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 10, ResetsAt: resets, WindowSeconds: 18000},
	}))
	start := time.Now()
	require.NoError(t, q.ProcessBoard(ctx, b.ID))
	assert.Less(t, time.Since(start), 5*time.Second, "deferred board returns instead of spinning")
	assert.Zero(t, ran.Load())
	q.quota.mu.Lock()
	assert.True(t, q.quota.pending[b.ID], "a recheck timer is armed for the deferred board")
	q.quota.mu.Unlock()
	stored, err := canvasstore.GetQueueJob(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.QueueStatusQueued, stored.Status, "err=%s", stored.ErrorText)

	// Usage recovers: a newer reading above the guard releases the job.
	require.NoError(t, canvasstore.RecordQuotaSnapshots(ctx, []canvasstore.QuotaSnapshot{
		{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 90, ResetsAt: resets, WindowSeconds: 18000},
	}))
	require.NoError(t, q.ProcessBoard(ctx, b.ID))
	assert.Equal(t, int32(1), ran.Load())
}

func TestSequentialQueueRecheckTimerReleasesDeferredJob(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	pc := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	pc.QuotaGuardMinPercent = 50
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = pc
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	resets := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	require.NoError(t, canvasstore.RecordQuotaSnapshots(ctx, []canvasstore.QuotaSnapshot{
		{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 10, ResetsAt: resets, WindowSeconds: 18000},
	}))

	var ran atomic.Int32
	q := NewSequentialQueue(nil, func(context.Context, canvasstore.QueueJob) (string, string, error) {
		ran.Add(1)
		return "ok", "", nil
	})
	q.quota.recheckEvery = 20 * time.Millisecond // default recheck wiring: timer calls ProcessBoard

	job, err := canvasstore.CreateQueueJob(ctx, b.ID, canvasstore.QueueJobInput{
		Kind: "build", Lane: "sequential", Status: "queued", Provider: "opencode", Model: "openai/gpt-5",
	})
	require.NoError(t, err)
	require.NoError(t, q.ProcessBoard(ctx, b.ID))
	assert.Zero(t, ran.Load())

	require.NoError(t, canvasstore.RecordQuotaSnapshots(ctx, []canvasstore.QuotaSnapshot{
		{ProviderID: "openai", WindowLabel: "5h", PercentLeft: 90, ResetsAt: resets, WindowSeconds: 18000},
	}))
	assert.Eventually(t, func() bool {
		stored, err := canvasstore.GetQueueJob(ctx, job.ID)
		return err == nil && stored.Status == canvasstore.QueueStatusDone
	}, 10*time.Second, 20*time.Millisecond, "timer re-run should claim the job once quota recovers")
	assert.Equal(t, int32(1), ran.Load())
}
