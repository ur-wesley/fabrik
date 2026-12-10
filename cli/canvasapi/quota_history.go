package canvasapi

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	quotaHistoryRetentionDays = 92
	quotaHistoryMaxSinceHours = quotaHistoryRetentionDays * 24
	quotaHistoryDefaultHours  = 168
	quotaHistoryPruneInterval = time.Hour
)

// CanvasQuotaSnapshot is one persisted quota window observation.
type CanvasQuotaSnapshot = canvasstore.QuotaSnapshot

//nolint:gochecknoglobals // prune throttle is intentionally process-wide and mutex-guarded.
var quotaHistoryPrune struct {
	lastAt time.Time
	mu     sync.Mutex
}

// recordQuotaHistory persists the live quota windows of a fresh probe. It is best-effort:
// failures are logged and never affect the usage report.
func recordQuotaHistory(ctx context.Context, providers []QuotaProvider, now time.Time) {
	var snaps []canvasstore.QuotaSnapshot
	for _, p := range providers {
		if !p.Supported || p.Stale || p.AuthExpired {
			continue
		}
		for _, w := range p.Windows {
			if w.ValueLabel != "" {
				continue
			}
			snaps = append(snaps, canvasstore.QuotaSnapshot{
				ProviderID:    p.ID,
				WindowLabel:   w.Label,
				PercentLeft:   w.PercentLeft,
				ResetsAt:      w.ResetsAt,
				WindowSeconds: w.WindowSeconds,
			})
		}
	}
	if len(snaps) > 0 {
		if err := canvasstore.RecordQuotaSnapshots(ctx, snaps); err != nil {
			log.Printf("quota history: record snapshots failed: %v", err)
		}
	}
	raiseQuotaAlerts(ctx, providers, now)
	pruneQuotaHistoryThrottled(ctx, now)
}

func pruneQuotaHistoryThrottled(ctx context.Context, now time.Time) {
	quotaHistoryPrune.mu.Lock()
	if !quotaHistoryPrune.lastAt.IsZero() && now.Sub(quotaHistoryPrune.lastAt) < quotaHistoryPruneInterval {
		quotaHistoryPrune.mu.Unlock()
		return
	}
	quotaHistoryPrune.lastAt = now
	quotaHistoryPrune.mu.Unlock()

	cutoff := now.Add(-quotaHistoryRetentionDays * 24 * time.Hour)
	if _, err := canvasstore.PruneQuotaSnapshots(ctx, cutoff); err != nil {
		log.Printf("quota history: prune failed: %v", err)
	}
}

// GetQuotaHistory returns persisted quota snapshots for providerID ("" = all) captured
// within the last sinceHours. sinceHours is clamped to 1..2208 (92 days); <=0 means 168 (7 days).
func GetQuotaHistory(ctx context.Context, providerID string, sinceHours int) ([]CanvasQuotaSnapshot, error) {
	switch {
	case sinceHours <= 0:
		sinceHours = quotaHistoryDefaultHours
	case sinceHours > quotaHistoryMaxSinceHours:
		sinceHours = quotaHistoryMaxSinceHours
	}
	since := time.Now().UTC().Add(-time.Duration(sinceHours) * time.Hour)
	return canvasstore.ListQuotaSnapshots(ctx, providerID, since)
}
