package sqlmigrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

// TestApplySQLiteCanvasMigration038ChatQueueGitWrite upgrades a pre-038 canvas database: queued messages that already
// existed gain git_write with the deny default, so an unknown-provenance row never inherits Git write trust.
func TestApplySQLiteCanvasMigration038ChatQueueGitWrite(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "canvas.db")
	ctx := context.Background()

	files, err := listMigrations("canvas")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for _, f := range files {
		if f.Version > 37 {
			continue
		}
		if _, applyErr := applyOneSQLite(ctx, db, f); applyErr != nil {
			t.Fatalf("apply v%d (%s): %v", f.Version, f.Filename, applyErr)
		}
	}

	const ts = "2026-12-13T00:00:00Z"
	if _, execErr := db.ExecContext(ctx,
		`INSERT INTO canvas_projects (id, title, repo_path, last_opened_at, created_at) VALUES ('cp-1', 'Legacy', '', ?, ?)`,
		ts, ts); execErr != nil {
		t.Fatal(execErr)
	}
	if _, execErr := db.ExecContext(ctx,
		`INSERT INTO canvas_boards (id, project_id, title, created_at, updated_at) VALUES ('cb-1', 'cp-1', 'Board', ?, ?)`,
		ts, ts); execErr != nil {
		t.Fatal(execErr)
	}
	if _, execErr := db.ExecContext(ctx, `
		INSERT INTO canvas_acp_sessions (id, board_id, provider, model, scope_json, created_at)
		VALUES ('cas-1', 'cb-1', 'opencode', 'm', '{}', ?)`, ts); execErr != nil {
		t.Fatal(execErr)
	}
	if _, execErr := db.ExecContext(ctx, `
		INSERT INTO canvas_chat_queue (id, session_id, body, attachments_json, position, created_at, source, dedupe_key)
		VALUES ('ccq-1', 'cas-1', 'queued before 038', '', 1, ?, 'user', '')`, ts); execErr != nil {
		t.Fatal(execErr)
	}
	// Close the handle before ApplySQLite so the Windows WAL backup has no lock.
	if closeErr := db.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}

	changed, err := ApplySQLite(ctx, "canvas", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected ApplySQLite to apply migration 038")
	}

	db2, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db2)

	var body string
	var gitWrite int
	if err := db2.QueryRowContext(ctx, `
		SELECT body, git_write FROM canvas_chat_queue WHERE id='ccq-1'`).
		Scan(&body, &gitWrite); err != nil {
		t.Fatal(err)
	}
	if body != "queued before 038" {
		t.Fatalf("existing row changed: body=%q", body)
	}
	if gitWrite != 0 {
		t.Fatalf("expected a pre-038 row to deny Git write, got git_write=%d", gitWrite)
	}
}
