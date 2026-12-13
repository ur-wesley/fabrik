package sqlmigrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

// TestApplySQLiteCanvasMigration037AgentTurn upgrades a pre-037 canvas database:
// the turn policy row keeps its 'tools' policy, gains a disabled agent grant and
// the persistent action table appears.
func TestApplySQLiteCanvasMigration037AgentTurn(t *testing.T) {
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
		if f.Version > 36 {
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
		INSERT INTO canvas_chat_turn_policy (session_id, turn_id, message_id, policy)
		VALUES ('cas-1', 'turn-1', 'ccm-1', 'tools')`); execErr != nil {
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
		t.Fatal("expected ApplySQLite to apply migration 037")
	}

	db2, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db2)

	var turnID, messageID, policy string
	var agentTurn, gitWrite int
	if err := db2.QueryRowContext(ctx, `
		SELECT turn_id, message_id, policy, agent_turn, git_write
		FROM canvas_chat_turn_policy WHERE session_id='cas-1'`).
		Scan(&turnID, &messageID, &policy, &agentTurn, &gitWrite); err != nil {
		t.Fatal(err)
	}
	if turnID != "turn-1" || messageID != "ccm-1" || policy != "tools" {
		t.Fatalf("existing turn changed: turn=%q message=%q policy=%q", turnID, messageID, policy)
	}
	if agentTurn != 0 || gitWrite != 0 {
		t.Fatalf("expected no inherited grant, got agent_turn=%d git_write=%d", agentTurn, gitWrite)
	}

	var actions int
	if err := db2.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sqlite_master
		WHERE type='table' AND name='canvas_agent_actions'`).Scan(&actions); err != nil {
		t.Fatal(err)
	}
	if actions != 1 {
		t.Fatalf("expected canvas_agent_actions table, got count=%d", actions)
	}
}
