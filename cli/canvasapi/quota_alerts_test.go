package canvasapi

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func useQuotaAlertsCanvas(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

func quotaAlertNotifications(t *testing.T) map[string]canvasstore.Notification {
	t.Helper()
	all, err := canvasstore.ListNotifications(context.Background(), 200)
	require.NoError(t, err)
	out := map[string]canvasstore.Notification{}
	for _, n := range all {
		if n.Kind == canvasstore.NotificationKindQuota {
			out[n.DedupeKey] = n
		}
	}
	return out
}

func TestRaiseQuotaAlertsThresholdsAndDedupe(t *testing.T) {
	useQuotaAlertsCanvas(t)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	resets := "2026-12-06T15:00:00Z"
	providers := []QuotaProvider{{
		ID: "openai", Name: "OpenAI", Supported: true,
		Windows: []QuotaWindow{
			{Label: "5h", PercentLeft: 18, ResetsAt: resets, WindowSeconds: 5 * 3600},
			{Label: "Weekly", PercentLeft: 4, ResetsAt: resets, WindowSeconds: 7 * 86400},
			{Label: "Healthy", PercentLeft: 70, ResetsAt: resets, WindowSeconds: 3600},
			{Label: "Credits", PercentLeft: 1, ValueLabel: "$1.00", WindowSeconds: 3600},
			{Label: "Unknown length", PercentLeft: 1, WindowSeconds: 0},
		},
	}}

	raiseQuotaAlerts(context.Background(), providers, now)
	got := quotaAlertNotifications(t)
	require.Len(t, got, 2)
	assert.Contains(t, got, "quota-alert:openai:5h:20:"+resets)
	assert.Contains(t, got, "quota-alert:openai:Weekly:5:"+resets)
	assert.Equal(t, "Low quota: OpenAI: 5h at 18% left", got["quota-alert:openai:5h:20:"+resets].Title)
	assert.Equal(t, "Critical quota: OpenAI: Weekly at 4% left", got["quota-alert:openai:Weekly:5:"+resets].Title)

	// Same reading again within the same cycle: nothing new.
	raiseQuotaAlerts(context.Background(), providers, now.Add(time.Minute))
	assert.Len(t, quotaAlertNotifications(t), 2)

	// Window drops to critical: the critical threshold fires once for this cycle.
	providers[0].Windows[0].PercentLeft = 3
	raiseQuotaAlerts(context.Background(), providers, now.Add(2*time.Minute))
	raiseQuotaAlerts(context.Background(), providers, now.Add(3*time.Minute))
	got = quotaAlertNotifications(t)
	assert.Len(t, got, 3)
	assert.Contains(t, got, "quota-alert:openai:5h:5:"+resets)
}

func TestRaiseQuotaAlertsSkipsStaleAndUnsupportedProviders(t *testing.T) {
	useQuotaAlertsCanvas(t)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	low := []QuotaWindow{{Label: "5h", PercentLeft: 1, WindowSeconds: 5 * 3600}}
	raiseQuotaAlerts(context.Background(), []QuotaProvider{
		{ID: "stale", Name: "Stale", Supported: true, Stale: true, Windows: low},
		{ID: "unsupported", Name: "Unsupported", Supported: false, Windows: low},
	}, now)
	assert.Empty(t, quotaAlertNotifications(t))
}

func TestRaiseQuotaAlertsAuthExpiredOncePerDay(t *testing.T) {
	useQuotaAlertsCanvas(t)
	ctx := context.Background()
	expired := []QuotaProvider{{ID: "anthropic", Name: "Anthropic", AuthExpired: true, Supported: true,
		Note: "Run claude login again."}}

	day1 := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	raiseQuotaAlerts(ctx, expired, day1)
	raiseQuotaAlerts(ctx, expired, day1.Add(5*time.Hour))
	got := quotaAlertNotifications(t)
	require.Len(t, got, 1)
	n := got["quota-auth-expired:anthropic:2026-12-06"]
	assert.Equal(t, "Run claude login again.", n.Body)

	raiseQuotaAlerts(ctx, expired, day1.Add(24*time.Hour))
	assert.Len(t, quotaAlertNotifications(t), 2, "a new UTC day re-arms the auth notification")
}

func TestRaiseQuotaAlertsHonorsDisabledConfig(t *testing.T) {
	useQuotaAlertsCanvas(t)
	ctx := context.Background()
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.QuotaAlertsDisabled = true
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	raiseQuotaAlerts(ctx, []QuotaProvider{
		{ID: "openai", Name: "OpenAI", Supported: true,
			Windows: []QuotaWindow{{Label: "5h", PercentLeft: 1, WindowSeconds: 18000}}},
		{ID: "anthropic", Name: "Anthropic", AuthExpired: true, Supported: true},
	}, now)
	assert.Empty(t, quotaAlertNotifications(t))
}
