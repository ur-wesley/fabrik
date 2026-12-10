package sqlmigrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestApplySQLiteCanvasMigration031TokenUsageEvents(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "canvas.db")
	ctx := context.Background()
	if _, err := ApplySQLite(ctx, "canvas", dbPath); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db)

	for _, column := range []string{"provider", "model", "source", "session_id", "tokens_in",
		"tokens_out", "cache_read", "cache_write", "cost_usd", "created_at"} {
		var n int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pragma_table_info('canvas_token_usage_events') WHERE name = ?`,
			column,
		).Scan(&n); scanErr != nil {
			t.Fatalf("canvas_token_usage_events.%s: %v", column, scanErr)
		}
		if n != 1 {
			t.Fatalf("expected column canvas_token_usage_events.%s", column)
		}
	}

	for _, index := range []string{
		"canvas_token_usage_events_created_at", "canvas_token_usage_events_provider_created_at",
	} {
		var n int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, index,
		).Scan(&n); scanErr != nil {
			t.Fatal(scanErr)
		}
		if n != 1 {
			t.Fatalf("expected index %s", index)
		}
	}

	if _, insErr := db.ExecContext(ctx, `
		INSERT INTO canvas_token_usage_events (provider, source, created_at)
		VALUES ('claude', 'other', '2026-12-06T00:00:00.000Z')`,
	); insErr == nil {
		t.Fatal("expected source CHECK constraint to reject unknown source")
	}
}
