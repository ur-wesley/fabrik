package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// MarkIdeaAIFailure counts one failed attempt per idea and schedules the next
// try. An idea that reaches ideas.MaxAttempts becomes failed.
func MarkIdeaAIFailure(ctx context.Context, ids []string, nextAt time.Time) error {
	if len(ids) == 0 {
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
	next := ""
	if !nextAt.IsZero() {
		next = formatIdeaTime(nextAt)
	}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, execErr := tx.ExecContext(ctx, `
			UPDATE ideas SET ai_attempts = ai_attempts + 1,
			  ai_status = CASE WHEN ai_attempts + 1 >= ? THEN ? ELSE ai_status END,
			  ai_next_at = ?
			WHERE id = ? AND deleted_at IS NULL AND ai_status = ?`,
			ideas.MaxAttempts, string(ideas.AIFailed), next, id,
			string(ideas.AIPending)); execErr != nil {
			return execErr
		}
	}
	return commitWriteTx(tx, cleanup)
}

// ResetFailedIdeas gives failed ideas another chance after an app restart.
func ResetFailedIdeas(ctx context.Context) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `
		UPDATE ideas SET ai_status = ?, ai_attempts = 0, ai_next_at = ''
		WHERE ai_status = ? AND deleted_at IS NULL`,
		string(ideas.AIPending), string(ideas.AIFailed))
	return err
}

// RecordIdeaAIRun logs one background AI call for the daily limit and the
// last-error line of the settings page. It stores no prompt or answer text.
func RecordIdeaAIRun(ctx context.Context, startedAt time.Time, count int, errMsg string) error {
	started := nowRFC3339()
	if !startedAt.IsZero() {
		started = formatIdeaTime(startedAt)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `
		INSERT INTO idea_ai_runs (started_at, idea_count, error) VALUES (?, ?, ?)`,
		started, count, errMsg)
	return err
}

// CountIdeaAIRuns counts the runs started at or after since.
func CountIdeaAIRuns(ctx context.Context, since time.Time) (int, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `SELECT started_at FROM idea_ai_runs`)
	if err != nil {
		return 0, err
	}
	defer closeQuiet(rows)
	count := 0
	for rows.Next() {
		var raw string
		if scanErr := rows.Scan(&raw); scanErr != nil {
			return 0, scanErr
		}
		at, ok := parseIdeaTime(raw)
		if !ok || at.Before(since) {
			continue
		}
		count++
	}
	return count, rows.Err()
}

// LastIdeaAIError returns the error of the newest AI run, or "" when that run
// succeeded or none ran yet.
func LastIdeaAIError(ctx context.Context) (string, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return "", err
	}
	defer releaseDB(db)
	var msg string
	scanErr := db.QueryRowContext(ctx,
		`SELECT error FROM idea_ai_runs ORDER BY started_at DESC, id DESC LIMIT 1`).Scan(&msg)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return "", nil
	}
	if scanErr != nil {
		return "", scanErr
	}
	return msg, nil
}

func defaultIdeaSettings() ideas.Settings {
	return ideas.Settings{AIEnabled: true, DailyLimit: 100}
}

func clampIdeaDailyLimit(limit int) int {
	if limit < 0 {
		return 0
	}
	if limit > ideaDailyLimitMax {
		return ideaDailyLimitMax
	}
	return limit
}

// GetIdeaSettings returns the background AI choices. The migration creates the
// single settings row; a missing row falls back to the defaults.
func GetIdeaSettings(ctx context.Context) (ideas.Settings, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return ideas.Settings{}, err
	}
	defer releaseDB(db)
	var out ideas.Settings
	var enabled, seen, nudges int
	scanErr := db.QueryRowContext(ctx, `
		SELECT ai_enabled, notice_seen, provider, model, daily_limit, auto_nudges
		FROM idea_settings WHERE id = 1`).
		Scan(&enabled, &seen, &out.Provider, &out.Model, &out.DailyLimit, &nudges)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return defaultIdeaSettings(), nil
	}
	if scanErr != nil {
		return ideas.Settings{}, scanErr
	}
	out.AIEnabled = enabled == 1
	out.NoticeSeen = seen == 1
	out.AutoNudges = nudges == 1
	return out, nil
}

// SaveIdeaSettings stores the background AI choices; DailyLimit is clamped to
// 0..1000.
func SaveIdeaSettings(ctx context.Context, in ideas.Settings) (ideas.Settings, error) {
	out := in
	out.Provider = strings.TrimSpace(in.Provider)
	out.Model = strings.TrimSpace(in.Model)
	out.DailyLimit = clampIdeaDailyLimit(in.DailyLimit)
	db, err := ensureDB(ctx)
	if err != nil {
		return ideas.Settings{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db, `
		INSERT INTO idea_settings (id, ai_enabled, notice_seen, provider, model, daily_limit, auto_nudges)
		VALUES (1, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		  ai_enabled = excluded.ai_enabled, notice_seen = excluded.notice_seen,
		  provider = excluded.provider, model = excluded.model,
		  daily_limit = excluded.daily_limit, auto_nudges = excluded.auto_nudges`,
		boolToInt(out.AIEnabled), boolToInt(out.NoticeSeen), out.Provider,
		out.Model, out.DailyLimit, boolToInt(out.AutoNudges)); err != nil {
		return ideas.Settings{}, err
	}
	return out, nil
}
