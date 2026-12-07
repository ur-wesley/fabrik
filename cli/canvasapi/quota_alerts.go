package canvasapi

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Quota alert thresholds (percent left). A window notifies once per threshold per reset cycle.
const (
	quotaAlertWarningPercent  = 20
	quotaAlertCriticalPercent = 5
)

// raiseQuotaAlerts creates in-app notifications for low quota windows and expired quota
// credentials. Alerts are on unless canvas config sets quota_alerts_disabled. Best-effort:
// failures are logged and never affect the usage report.
func raiseQuotaAlerts(ctx context.Context, providers []QuotaProvider, now time.Time) {
	if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil && cfg.ACP.QuotaAlertsDisabled {
		return
	}
	day := now.UTC().Format("2006-01-02")
	for _, p := range providers {
		if p.AuthExpired {
			raiseQuotaAuthExpiredAlert(ctx, p, day)
			continue
		}
		if !p.Supported || p.Stale {
			continue
		}
		for _, w := range p.Windows {
			if w.ValueLabel != "" || w.WindowSeconds <= 0 {
				continue
			}
			level, threshold := quotaAlertLevel(w.PercentLeft)
			if threshold == 0 {
				continue
			}
			raiseQuotaWindowAlert(ctx, p, w, level, threshold)
		}
	}
}

// quotaAlertLevel returns the most severe threshold crossed, or 0 when none is.
func quotaAlertLevel(percentLeft int) (string, int) {
	switch {
	case percentLeft <= quotaAlertCriticalPercent:
		return "critical", quotaAlertCriticalPercent
	case percentLeft <= quotaAlertWarningPercent:
		return "warning", quotaAlertWarningPercent
	default:
		return "", 0
	}
}

func raiseQuotaWindowAlert(ctx context.Context, p QuotaProvider, w QuotaWindow, level string, threshold int) {
	resets := strings.TrimSpace(w.ResetsAt)
	title := fmt.Sprintf("%s: %s at %d%% left", p.Name, w.Label, w.PercentLeft)
	body := "Quota is running low."
	if resets != "" {
		body = "Resets at " + resets + "."
	}
	if level == "critical" {
		title = "Critical quota: " + title
	} else {
		title = "Low quota: " + title
	}
	writeQuotaNotification(ctx, canvasstore.NotificationInput{
		DedupeKey: fmt.Sprintf("quota-alert:%s:%s:%d:%s", p.ID, w.Label, threshold, resets),
		Kind:      canvasstore.NotificationKindQuota,
		Source:    canvasstore.NotificationSourceChat,
		Title:     title,
		Subtitle:  p.Name,
		Body:      body,
	})
}

func raiseQuotaAuthExpiredAlert(ctx context.Context, p QuotaProvider, day string) {
	body := strings.TrimSpace(p.Note)
	if body == "" {
		body = "Stored credentials expired. Sign in again to resume quota reporting."
	}
	writeQuotaNotification(ctx, canvasstore.NotificationInput{
		DedupeKey: fmt.Sprintf("quota-auth-expired:%s:%s", p.ID, day),
		Kind:      canvasstore.NotificationKindQuota,
		Source:    canvasstore.NotificationSourceChat,
		Title:     p.Name + ": quota credentials expired",
		Subtitle:  p.Name,
		Body:      body,
	})
}

func writeQuotaNotification(ctx context.Context, in canvasstore.NotificationInput) {
	if _, err := canvasstore.CreateNotification(ctx, in); err != nil {
		log.Printf("quota alerts: create notification %q failed: %v", in.DedupeKey, err)
	}
}
