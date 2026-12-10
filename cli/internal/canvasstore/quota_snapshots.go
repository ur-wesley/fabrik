package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"
)

const quotaSnapshotThrottle = 5 * time.Minute

// quotaSnapshotTimeLayout is fixed-width UTC so captured_at sorts lexically.
const quotaSnapshotTimeLayout = "2006-01-02T15:04:05.000Z07:00"

// QuotaSnapshot is one persisted observation of a quota window.
type QuotaSnapshot struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	ID            int64  `json:"id"`
	ProviderID    string `json:"provider_id"`
	WindowLabel   string `json:"window_label"`
	PercentLeft   int    `json:"percent_left"`
	ResetsAt      string `json:"resets_at"`
	WindowSeconds int64  `json:"window_seconds"`
	CapturedAt    string `json:"captured_at"`
}

// RecordQuotaSnapshots appends snapshots in one transaction. A row is skipped when the
// latest stored row for the same provider and window was captured less than five minutes
// ago and has the same percent_left and resets_at.
func RecordQuotaSnapshots(ctx context.Context, snaps []QuotaSnapshot) error {
	if len(snaps) == 0 {
		return nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	now := time.Now().UTC()
	for _, s := range snaps {
		providerID := strings.TrimSpace(s.ProviderID)
		windowLabel := strings.TrimSpace(s.WindowLabel)
		if providerID == "" || windowLabel == "" {
			continue
		}
		resetsAt := strings.TrimSpace(s.ResetsAt)

		skip, err := shouldSkipQuotaSnapshot(ctx, tx, providerID, windowLabel, s.PercentLeft, resetsAt, now)
		if err != nil {
			return err
		}
		if skip {
			continue
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO canvas_quota_snapshots (
				provider_id, window_label, percent_left, resets_at, window_seconds, captured_at
			) VALUES (?, ?, ?, ?, ?, ?)`,
			providerID, windowLabel, s.PercentLeft, nullIfEmpty(resetsAt), s.WindowSeconds,
			now.Format(quotaSnapshotTimeLayout),
		); err != nil {
			return err
		}
	}
	return commitWriteTx(tx, cleanup)
}

func shouldSkipQuotaSnapshot(ctx context.Context, tx *sql.Tx, providerID, windowLabel string,
	percentLeft int, resetsAt string, now time.Time) (bool, error) {
	var (
		lastPercent  int
		lastResets   sql.NullString
		lastCaptured string
	)
	err := tx.QueryRowContext(ctx, `
		SELECT percent_left, resets_at, captured_at FROM canvas_quota_snapshots
		WHERE provider_id = ? AND window_label = ?
		ORDER BY captured_at DESC, id DESC LIMIT 1`,
		providerID, windowLabel,
	).Scan(&lastPercent, &lastResets, &lastCaptured)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	capturedAt, err := time.Parse(quotaSnapshotTimeLayout, lastCaptured)
	if err != nil {
		// An unreadable timestamp cannot prove a recent capture, so nothing is throttled.
		return false, nil //nolint:nilerr // no usable throttle window is not a failure.
	}
	if now.Sub(capturedAt) >= quotaSnapshotThrottle {
		return false, nil
	}
	return lastPercent == percentLeft && lastResets.String == resetsAt, nil
}

// ListQuotaSnapshots returns snapshots captured at or after since, oldest first.
// An empty providerID returns snapshots for all providers.
func ListQuotaSnapshots(ctx context.Context, providerID string, since time.Time) ([]QuotaSnapshot, error) {
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []QuotaSnapshot{}, nil
	}
	defer releaseDB(db)

	query := `SELECT id, provider_id, window_label, percent_left, COALESCE(resets_at, ''), window_seconds, captured_at
		FROM canvas_quota_snapshots WHERE captured_at >= ?`
	args := []any{since.UTC().Format(quotaSnapshotTimeLayout)}
	if pid := strings.TrimSpace(providerID); pid != "" {
		query += ` AND provider_id = ?`
		args = append(args, pid)
	}
	query += ` ORDER BY captured_at ASC, id ASC`

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)

	out := []QuotaSnapshot{}
	for rows.Next() {
		var s QuotaSnapshot
		if err := rows.Scan(&s.ID, &s.ProviderID, &s.WindowLabel, &s.PercentLeft, &s.ResetsAt,
			&s.WindowSeconds, &s.CapturedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// PruneQuotaSnapshots deletes snapshots captured before olderThan and returns the row count removed.
func PruneQuotaSnapshots(ctx context.Context, olderThan time.Time) (int64, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return 0, err
	}
	defer cleanup()

	res, err := tx.ExecContext(ctx,
		`DELETE FROM canvas_quota_snapshots WHERE captured_at < ?`,
		olderThan.UTC().Format(quotaSnapshotTimeLayout),
	)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, commitWriteTx(tx, cleanup)
}

// LatestQuotaSnapshots returns the newest snapshot per window_label for providerID,
// ordered by window_label. An empty providerID returns an empty slice.
func LatestQuotaSnapshots(ctx context.Context, providerID string) ([]QuotaSnapshot, error) {
	pid := strings.TrimSpace(providerID)
	if pid == "" {
		return []QuotaSnapshot{}, nil
	}
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []QuotaSnapshot{}, nil
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT id, provider_id, window_label, percent_left, COALESCE(resets_at, ''), window_seconds, captured_at
		FROM canvas_quota_snapshots WHERE provider_id = ?
		ORDER BY captured_at DESC, id DESC`, pid)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)

	seen := map[string]bool{}
	out := []QuotaSnapshot{}
	for rows.Next() {
		var s QuotaSnapshot
		if err := rows.Scan(&s.ID, &s.ProviderID, &s.WindowLabel, &s.PercentLeft, &s.ResetsAt,
			&s.WindowSeconds, &s.CapturedAt); err != nil {
			return nil, err
		}
		if seen[s.WindowLabel] {
			continue
		}
		seen[s.WindowLabel] = true
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, k int) bool { return out[i].WindowLabel < out[k].WindowLabel })
	return out, nil
}

// ParseQuotaSnapshotTime parses a captured_at value written by RecordQuotaSnapshots.
func ParseQuotaSnapshotTime(raw string) (time.Time, bool) {
	t, err := time.Parse(quotaSnapshotTimeLayout, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
