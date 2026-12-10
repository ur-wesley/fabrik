package canvasapi

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	usageInsightsRetentionDays = 92
	usageInsightsDefaultHours  = 168
	usageInsightsPruneInterval = time.Hour
)

// UsageInsights is the time-series usage payload returned to the GUI.
type UsageInsights = canvasstore.UsageInsights

//nolint:gochecknoglobals // prune throttle is intentionally process-wide and mutex-guarded.
var usageInsightsPrune struct {
	lastAt time.Time
	mu     sync.Mutex
}

// normalizeUsageInsightsRange maps any requested hours onto a supported range.
// Non-positive values select the 7-day default; other values snap to the nearest
// supported range (ties go to the longer window so history is not hidden).
func normalizeUsageInsightsRange(rangeHours int) int {
	if rangeHours <= 0 {
		return usageInsightsDefaultHours
	}
	// Supported windows in hours: 24h, 7d, 30d, 90d.
	ranges := [...]int{24, 168, 720, 2160}
	best := ranges[0]
	for _, r := range ranges[1:] {
		dBest, dNew := absInt(rangeHours-best), absInt(rangeHours-r)
		if dNew < dBest || (dNew == dBest && r > best) {
			best = r
		}
	}
	return best
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// pruneUsageInsightsThrottled deletes events older than the retention window at most
// once per usageInsightsPruneInterval. Failures are logged only.
func pruneUsageInsightsThrottled(ctx context.Context, now time.Time) {
	usageInsightsPrune.mu.Lock()
	if !usageInsightsPrune.lastAt.IsZero() && now.Sub(usageInsightsPrune.lastAt) < usageInsightsPruneInterval {
		usageInsightsPrune.mu.Unlock()
		return
	}
	usageInsightsPrune.lastAt = now
	usageInsightsPrune.mu.Unlock()

	cutoff := now.Add(-usageInsightsRetentionDays * 24 * time.Hour)
	if _, err := canvasstore.PruneTokenUsageEvents(ctx, cutoff); err != nil {
		log.Printf("usage insights: prune failed: %v", err)
	}
}

// GetUsageInsights returns per-day, per-provider, per-model and per-source token usage
// for the last rangeHours (clamped to 24, 168, 720 or 2160). History starts when this
// version first records usage events; there is no backfill.
func GetUsageInsights(ctx context.Context, rangeHours int) (UsageInsights, error) {
	hours := normalizeUsageInsightsRange(rangeHours)
	now := time.Now().UTC()
	pruneUsageInsightsThrottled(ctx, now)
	return canvasstore.QueryUsageInsights(ctx, now.Add(-time.Duration(hours)*time.Hour))
}
