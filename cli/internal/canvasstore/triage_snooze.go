package canvasstore

import (
	"context"
	"fmt"
	"strings"
)

// TriageSnooze is one snoozed Next inbox item.
type TriageSnooze struct {
	ItemKey      string `json:"item_key"`
	SnoozedUntil string `json:"snoozed_until"`
	UpdatedAt    string `json:"updated_at"`
}

// SetTriageSnooze snoozes an item until snoozedUntil (RFC3339).
func SetTriageSnooze(ctx context.Context, itemKey, snoozedUntil string) error {
	itemKey = strings.TrimSpace(itemKey)
	if itemKey == "" {
		return fmt.Errorf("fabrik: triage item key is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	_, err = execWrite(ctx, db, `INSERT INTO canvas_triage_snoozes (item_key, snoozed_until, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(item_key) DO UPDATE SET snoozed_until = excluded.snoozed_until, updated_at = excluded.updated_at`,
		itemKey, strings.TrimSpace(snoozedUntil), ts)
	return err
}

// ClearTriageSnooze removes a snooze.
func ClearTriageSnooze(ctx context.Context, itemKey string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `DELETE FROM canvas_triage_snoozes WHERE item_key = ?`, strings.TrimSpace(itemKey))
	return err
}

// ListActiveTriageSnoozes returns snoozes with snoozed_until > now.
func ListActiveTriageSnoozes(ctx context.Context, now string) ([]TriageSnooze, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx,
		`SELECT item_key, snoozed_until, updated_at FROM canvas_triage_snoozes WHERE snoozed_until > ?
				ORDER BY snoozed_until ASC`, now)
	if err != nil {
		// Table may not exist pre-034: return empty.
		if strings.Contains(err.Error(), "no such table") {
			return []TriageSnooze{}, nil
		}
		return nil, err
	}
	defer closeQuiet(rows)
	var out []TriageSnooze
	for rows.Next() {
		var s TriageSnooze
		if serr := rows.Scan(&s.ItemKey, &s.SnoozedUntil, &s.UpdatedAt); serr != nil {
			return nil, serr
		}
		out = append(out, s)
	}
	if out == nil {
		out = []TriageSnooze{}
	}
	return out, rows.Err()
}

// IsTriageSnoozed reports whether itemKey is snoozed past now.
func IsTriageSnoozed(ctx context.Context, itemKey, now string) (bool, error) {
	snoozes, err := ListActiveTriageSnoozes(ctx, now)
	if err != nil {
		return false, err
	}
	for _, s := range snoozes {
		if s.ItemKey == strings.TrimSpace(itemKey) {
			return true, nil
		}
	}
	return false, nil
}
