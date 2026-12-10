package sqlmigrate

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

func TestApplySQLiteMemoryIdempotent(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	ctx := context.Background()
	if _, err := ApplySQLite(ctx, "memory", dbPath); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplySQLite(ctx, "memory", dbPath); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db)
	var n int
	if scanErr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 4 {
		t.Fatalf("expected 4 migration rows, got %d", n)
	}
}

func TestApplySQLiteMemorySyncMetadata(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	ctx := context.Background()
	if _, err := ApplySQLite(ctx, "memory", dbPath); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db)

	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('observations') WHERE name = 'updated_at'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected observations.updated_at column")
	}
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'sync_state'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected sync_state table")
	}
}

func TestApplySQLiteGraphCreatesTables(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "graph.db")
	ctx := context.Background()
	if _, err := ApplySQLite(ctx, "graph", dbPath); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db)
	var n int
	if scanErr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM graph_files`).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
}

func TestMaxVersionMemory(t *testing.T) {
	v, err := MaxVersion("memory")
	if err != nil {
		t.Fatal(err)
	}
	if v < 1 {
		t.Fatalf("expected >= 1, got %d", v)
	}
}

func TestMaxVersionCanvas(t *testing.T) {
	v, err := MaxVersion("canvas")
	if err != nil {
		t.Fatal(err)
	}
	if v < 28 {
		t.Fatalf("expected canvas max version >= 28, got %d", v)
	}
}

func TestApplySQLiteCanvasConcurrent(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "canvas.db")
	ctx := context.Background()
	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			if _, err := ApplySQLite(ctx, "canvas", dbPath); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db)
	var nMig int
	if scanErr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&nMig); scanErr != nil {
		t.Fatal(scanErr)
	}
	max, err := MaxVersion("canvas")
	if err != nil {
		t.Fatal(err)
	}
	if nMig != max {
		t.Fatalf("expected %d migration rows, got %d", max, nMig)
	}
}

func TestApplySQLiteCanvasMigration002(t *testing.T) {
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
	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'provider_session_id'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected provider_session_id column")
	}
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('canvas_chat_messages') `+
			`WHERE name = 'activity_json'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected activity_json column")
	}
}

func TestApplySQLiteCanvasMigration005(t *testing.T) {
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
	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'thinking_level'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected thinking_level column")
	}
	var dflt string
	if scanErr := db.QueryRowContext(ctx,
		`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'thinking_level'`,
	).Scan(&dflt); scanErr != nil {
		t.Fatal(scanErr)
	}
	if dflt != "''" {
		t.Fatalf("expected thinking_level default '', got %q", dflt)
	}
}

func TestApplySQLiteCanvasMigration006(t *testing.T) {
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
	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'archived_at'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected archived_at column")
	}
	var dflt string
	if scanErr := db.QueryRowContext(ctx,
		`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'archived_at'`,
	).Scan(&dflt); scanErr != nil {
		t.Fatal(scanErr)
	}
	if dflt != "''" {
		t.Fatalf("expected archived_at default '', got %q", dflt)
	}
}

func TestApplySQLiteCanvasMigration007(t *testing.T) {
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
	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'title'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected title column")
	}
	var dflt string
	if scanErr := db.QueryRowContext(ctx,
		`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'title'`,
	).Scan(&dflt); scanErr != nil {
		t.Fatal(scanErr)
	}
	if dflt != "''" {
		t.Fatalf("expected title default '', got %q", dflt)
	}
}

func TestApplySQLiteCanvasMigration008(t *testing.T) {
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
	var notnull int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT "notnull" FROM pragma_table_info('canvas_drop_items') `+
			`WHERE name = 'project_id'`,
	).Scan(&notnull); scanErr != nil {
		t.Fatal(scanErr)
	}
	if notnull != 0 {
		t.Fatalf("expected project_id notnull = 0, got %d", notnull)
	}
}

func TestApplySQLiteCanvasMigration010(t *testing.T) {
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
	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'access_mode'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected access_mode column")
	}
	var dflt string
	if scanErr := db.QueryRowContext(ctx,
		`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') `+
			`WHERE name = 'access_mode'`,
	).Scan(&dflt); scanErr != nil {
		t.Fatal(scanErr)
	}
	if dflt != "''" {
		t.Fatalf("expected access_mode default '', got %q", dflt)
	}
}

func TestApplySQLiteCanvasMigration017(t *testing.T) {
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

	wantCols := []struct {
		name string
		typ  string
		dflt string
	}{
		{"depends_on_job_ids_json", "TEXT", "'[]'"},
		{"wave", "INTEGER", "0"},
		{"fail_policy", "TEXT", "'dag'"},
		{"isolation", "TEXT", "'shared'"},
		{"worktree_path", "TEXT", "''"},
		{"blocked_by_job_id", "TEXT", "''"},
	}
	for _, want := range wantCols {
		var typ string
		var notnull int
		var dflt sql.NullString
		scanErr := db.QueryRowContext(ctx,
			`SELECT type, "notnull", dflt_value FROM pragma_table_info('canvas_queue_jobs') WHERE name = ?`,
			want.name,
		).Scan(&typ, &notnull, &dflt)
		if scanErr != nil {
			t.Fatalf("column %s: %v", want.name, scanErr)
		}
		if typ != want.typ {
			t.Fatalf("column %s type: got %q, want %q", want.name, typ, want.typ)
		}
		if notnull != 1 {
			t.Fatalf("column %s notnull: got %d, want 1", want.name, notnull)
		}
		if !dflt.Valid || dflt.String != want.dflt {
			t.Fatalf("column %s default: got %+v, want %q", want.name, dflt, want.dflt)
		}
	}

	for _, idxName := range []string{"canvas_queue_jobs_lane_status", "canvas_queue_jobs_wave"} {
		var n int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pragma_index_list('canvas_queue_jobs') WHERE name = ?`,
			idxName,
		).Scan(&n); scanErr != nil {
			t.Fatal(scanErr)
		}
		if n != 1 {
			t.Fatalf("expected index %s to exist, count=%d", idxName, n)
		}
	}
}

func applyLegacy017Base(t *testing.T, ctx context.Context, db *sql.DB, files []migrationFile) {
	t.Helper()
	for _, f := range files {
		if f.Version > 16 {
			continue
		}
		if _, applyErr := applyOneSQLite(ctx, db, f); applyErr != nil {
			closeQuiet(db)
			t.Fatalf("apply v%d (%s): %v", f.Version, f.Filename, applyErr)
		}
	}
}

func insertLegacy017Fixtures(t *testing.T, ctx context.Context, db *sql.DB, ts string) {
	t.Helper()
	if _, execErr := db.ExecContext(ctx,
		`INSERT INTO canvas_projects (id, title, repo_path, last_opened_at, created_at) VALUES ('cp-1', 'Legacy', '', ?, ?)`,
		ts, ts,
	); execErr != nil {
		closeQuiet(db)
		t.Fatal(execErr)
	}
	if _, execErr := db.ExecContext(ctx,
		`INSERT INTO canvas_boards (id, project_id, title, created_at, updated_at) VALUES ('cb-1', 'cp-1', 'Board', ?, ?)`,
		ts, ts,
	); execErr != nil {
		closeQuiet(db)
		t.Fatal(execErr)
	}
	if _, execErr := db.ExecContext(ctx, `
		INSERT INTO canvas_queue_jobs
		  (id, board_id, repo_path, title, kind, lane, status, position, run_id,
		   depends_on_job_id, step_index, created_at, updated_at)
		VALUES
		  ('cq-parent', 'cb-1', '', 'Parent', 'build', 'sequential', 'done', 0, '', '', 0, ?, ?),
		  ('cq-child', 'cb-1', '', 'Verify', 'verify', 'sequential', 'queued', 1, 'cqr-1', ' cq-parent ', 1, ?, ?)`,
		ts, ts, ts, ts,
	); execErr != nil {
		closeQuiet(db)
		t.Fatal(execErr)
	}
}

type legacy017Row struct {
	depsJSON   string
	depScalar  string
	runID      string
	failPolicy string
	isolation  string
	wtPath     string
	blockedBy  string
	title      string
	status     string
	stepIdx    int
	wave       int
}

func scanLegacy017Row(t *testing.T, ctx context.Context, db *sql.DB, id string) legacy017Row {
	t.Helper()
	var r legacy017Row
	if err := db.QueryRowContext(ctx, `
		SELECT depends_on_job_ids_json, depends_on_job_id, run_id, step_index,
		       wave, fail_policy, isolation, worktree_path, blocked_by_job_id, title, status
		FROM canvas_queue_jobs WHERE id = ?`, id).Scan(
		&r.depsJSON, &r.depScalar, &r.runID, &r.stepIdx,
		&r.wave, &r.failPolicy, &r.isolation, &r.wtPath, &r.blockedBy, &r.title, &r.status,
	); err != nil {
		t.Fatalf("query %s: %v", id, err)
	}
	return r
}

func checkLegacy017Parent(t *testing.T, p legacy017Row) {
	t.Helper()
	if p.depsJSON != "[]" || p.wave != 0 || p.failPolicy != "dag" || p.isolation != "shared" ||
		p.wtPath != "" || p.blockedBy != "" || p.title != "Parent" || p.status != "done" {
		t.Fatalf("unexpected parent row after migration 017: %+v", p)
	}
}

func checkLegacy017Child(t *testing.T, c legacy017Row) {
	t.Helper()
	if c.depsJSON != `["cq-parent"]` || c.depScalar != " cq-parent " || c.runID != "cqr-1" ||
		c.stepIdx != 1 || c.wave != 0 || c.failPolicy != "dag" || c.isolation != "shared" ||
		c.wtPath != "" || c.blockedBy != "" || c.title != "Verify" || c.status != "queued" {
		t.Fatalf("unexpected child row after migration 017: %+v", c)
	}
}

func TestApplySQLiteCanvasMigration017LegacyBackfill(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "canvas_legacy.db")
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
	applyLegacy017Base(t, ctx, db, files)

	const ts = "2026-01-01T00:00:00Z"
	insertLegacy017Fixtures(t, ctx, db, ts)
	// Close handle before ApplySQLite so Windows WAL checkpoint/backup has no lock.
	if closeErr := db.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}

	changed, err := ApplySQLite(ctx, "canvas", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected ApplySQLite to apply migration 017")
	}

	changed2, err := ApplySQLite(ctx, "canvas", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if changed2 {
		t.Fatal("expected second ApplySQLite to be a no-op")
	}

	db2, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db2)

	ver, err := CurrentVersion(ctx, db2)
	if err != nil {
		t.Fatal(err)
	}
	if ver < 17 {
		t.Fatalf("expected version >= 17, got %d", ver)
	}

	checkLegacy017Parent(t, scanLegacy017Row(t, ctx, db2, "cq-parent"))
	checkLegacy017Child(t, scanLegacy017Row(t, ctx, db2, "cq-child"))
}

func TestMaxVersionIssues(t *testing.T) {
	v, err := MaxVersion("issues")
	if err != nil {
		t.Fatal(err)
	}
	if v != 5 {
		t.Fatalf("expected 5, got %d", v)
	}
}

func TestApplySQLiteIssuesCreatesTables(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "issues.db")
	ctx := context.Background()
	if _, err := ApplySQLite(ctx, "issues", dbPath); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplySQLite(ctx, "issues", dbPath); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db)
	for _, table := range []string{"issues", "issue_deps", "issue_notes", "meta", "sync_state"} {
		var n int
		if scanErr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); scanErr != nil {
			t.Fatalf("table %s: %v", table, scanErr)
		}
	}
	var ver string
	if scanErr := db.QueryRowContext(
		ctx, `SELECT value FROM meta WHERE name = 'schema_version'`,
	).Scan(&ver); scanErr != nil {
		t.Fatal(scanErr)
	}
	if ver != "5" {
		t.Fatalf("expected schema_version 5, got %q", ver)
	}
}

func TestErrSchemaNewer(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	ctx := context.Background()
	if _, err := ApplySQLite(ctx, "memory", dbPath); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuiet(db)
	_, execErr := db.ExecContext(
		ctx,
		`INSERT INTO schema_migrations (version, filename, applied_at) `+
			`VALUES (999, '999_fake.sql', '2026-01-01T00:00:00Z')`,
	)
	if execErr != nil {
		t.Fatal(execErr)
	}
	_, applyErr := ApplySQLite(ctx, "memory", dbPath)
	if applyErr == nil {
		t.Fatal("expected error")
	}
	if target, ok := unwrapNewer(applyErr); !ok || target == nil {
		t.Fatalf("expected ErrSchemaNewer, got %T %v", applyErr, applyErr)
	}
}

func unwrapNewer(err error) (*ErrSchemaNewer, bool) {
	var target *ErrSchemaNewer
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

func TestApplySQLiteCanvasMigration021(t *testing.T) {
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

	var count int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master `+
			`WHERE type = 'table' AND name = 'canvas_notifications'`,
	).Scan(&count); scanErr != nil {
		t.Fatal(scanErr)
	}
	if count != 1 {
		t.Fatalf("expected canvas_notifications table, got count=%d", count)
	}

	for _, idxName := range []string{
		"canvas_notifications_created",
		"canvas_notifications_dedupe",
		"canvas_notifications_unread",
	} {
		var idxCount int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pragma_index_list('canvas_notifications') `+
				`WHERE name = ?`,
			idxName,
		).Scan(&idxCount); scanErr != nil {
			t.Fatal(scanErr)
		}
		if idxCount != 1 {
			t.Fatalf("expected index %s on canvas_notifications", idxName)
		}
	}
}

func TestApplySQLiteCanvasMigration027(t *testing.T) {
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

	mustColumn := func(table, column string) {
		t.Helper()
		var n int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column,
		).Scan(&n); scanErr != nil {
			t.Fatalf("%s.%s: %v", table, column, scanErr)
		}
		if n != 1 {
			t.Fatalf("expected column %s.%s", table, column)
		}
	}

	mustColumn("canvas_projects", "project_key")
	for _, table := range []string{
		"canvas_boards", "canvas_branches", "canvas_thoughts", "canvas_edges",
		"canvas_drop_items", "canvas_outcomes", "canvas_improve_items",
	} {
		mustColumn(table, "deleted_at")
	}
	mustColumn("canvas_decisions", "updated_at")
	mustColumn("canvas_layout", "updated_at")

	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'canvas_sync_state'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected canvas_sync_state table")
	}
}

func TestApplySQLiteCanvasMigration028(t *testing.T) {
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

	for _, column := range []string{
		"id", "session_id", "message_id", "kind", "title", "summary",
		"path", "abs_path", "scope", "mime_type", "request_feedback",
		"revision", "created_at", "updated_at",
	} {
		var n int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pragma_table_info('canvas_chat_artifacts') WHERE name = ?`,
			column,
		).Scan(&n); scanErr != nil {
			t.Fatalf("canvas_chat_artifacts.%s: %v", column, scanErr)
		}
		if n != 1 {
			t.Fatalf("expected column canvas_chat_artifacts.%s", column)
		}
	}

	var n int
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_index_list('canvas_chat_artifacts') WHERE "unique" = 1`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n < 1 {
		t.Fatal("expected unique index on canvas_chat_artifacts(session_id, path)")
	}
	if scanErr := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_index_list('canvas_chat_artifacts') WHERE name = 'idx_chat_artifacts_session'`,
	).Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 1 {
		t.Fatal("expected index idx_chat_artifacts_session")
	}
}

func TestApplySQLiteCanvasMigration029(t *testing.T) {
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

	mustColumn := func(table, column string) {
		t.Helper()
		var n int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pragma_table_info('`+table+`') WHERE name = ?`,
			column,
		).Scan(&n); scanErr != nil {
			t.Fatalf("%s.%s: %v", table, column, scanErr)
		}
		if n != 1 {
			t.Fatalf("expected column %s.%s", table, column)
		}
	}

	mustColumn("canvas_queue_jobs", "origin_session_id")
	mustColumn("canvas_queue_jobs", "origin_turn_id")
	mustColumn("canvas_acp_sessions", "worktree_path")
	mustColumn("canvas_acp_sessions", "worktree_branch")
	mustColumn("canvas_acp_sessions", "base_branch")
	mustColumn("canvas_acp_sessions", "auto_continue")
	mustColumn("canvas_acp_sessions", "auto_continue_count")
	mustColumn("canvas_chat_queue", "source")
	mustColumn("canvas_chat_queue", "dedupe_key")
	mustColumn("canvas_changes", "seq")
	mustColumn("canvas_delegated_tasks", "parent_session_id")

	for _, idxName := range []string{
		"idx_canvas_changes_board_seq", "idx_canvas_delegated_parent",
		"idx_canvas_chat_queue_dedupe",
	} {
		var n int
		if scanErr := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`,
			idxName,
		).Scan(&n); scanErr != nil {
			t.Fatal(scanErr)
		}
		if n != 1 {
			t.Fatalf("expected index %s", idxName)
		}
	}
}
