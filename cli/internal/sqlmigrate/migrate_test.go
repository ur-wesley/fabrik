package sqlmigrate

import (
	"context"
	"database/sql"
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
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("expected 3 migration rows, got %d", n)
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
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM graph_files`).Scan(&n); err != nil {
		t.Fatal(err)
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
	if v < 17 {
		t.Fatalf("expected canvas max version >= 17, got %d", v)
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
	defer db.Close()
	var nMig int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&nMig); err != nil {
		t.Fatal(err)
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
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'provider_session_id'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("expected provider_session_id column")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('canvas_chat_messages') WHERE name = 'activity_json'`).Scan(&n); err != nil {
		t.Fatal(err)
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
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'thinking_level'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("expected thinking_level column")
	}
	var dflt string
	if err := db.QueryRow(`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'thinking_level'`).Scan(&dflt); err != nil {
		t.Fatal(err)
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
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'archived_at'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("expected archived_at column")
	}
	var dflt string
	if err := db.QueryRow(`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'archived_at'`).Scan(&dflt); err != nil {
		t.Fatal(err)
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
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'title'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("expected title column")
	}
	var dflt string
	if err := db.QueryRow(`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'title'`).Scan(&dflt); err != nil {
		t.Fatal(err)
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
	defer db.Close()
	var notnull int
	if err := db.QueryRow(`SELECT "notnull" FROM pragma_table_info('canvas_drop_items') WHERE name = 'project_id'`).Scan(&notnull); err != nil {
		t.Fatal(err)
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
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'access_mode'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("expected access_mode column")
	}
	var dflt string
	if err := db.QueryRow(`SELECT dflt_value FROM pragma_table_info('canvas_acp_sessions') WHERE name = 'access_mode'`).Scan(&dflt); err != nil {
		t.Fatal(err)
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
	defer db.Close()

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
		err := db.QueryRow(
			`SELECT type, "notnull", dflt_value FROM pragma_table_info('canvas_queue_jobs') WHERE name = ?`,
			want.name,
		).Scan(&typ, &notnull, &dflt)
		if err != nil {
			t.Fatalf("column %s: %v", want.name, err)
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
		if err := db.QueryRow(
			`SELECT COUNT(*) FROM pragma_index_list('canvas_queue_jobs') WHERE name = ?`,
			idxName,
		).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("expected index %s to exist, count=%d", idxName, n)
		}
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
	for _, f := range files {
		if f.Version <= 16 {
			if _, err := applyOneSQLite(ctx, db, f); err != nil {
				_ = db.Close()
				t.Fatalf("apply v%d (%s): %v", f.Version, f.Filename, err)
			}
		}
	}

	const ts = "2026-01-01T00:00:00Z"
	if _, err := db.ExecContext(ctx,
		`INSERT INTO canvas_projects (id, title, repo_path, last_opened_at, created_at) VALUES ('cp-1', 'Legacy', '', ?, ?)`,
		ts, ts,
	); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO canvas_boards (id, project_id, title, created_at, updated_at) VALUES ('cb-1', 'cp-1', 'Board', ?, ?)`,
		ts, ts,
	); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_queue_jobs
		  (id, board_id, repo_path, title, kind, lane, status, position, run_id, depends_on_job_id, step_index, created_at, updated_at)
		VALUES
		  ('cq-parent', 'cb-1', '', 'Parent', 'build', 'sequential', 'done', 0, '', '', 0, ?, ?),
		  ('cq-child', 'cb-1', '', 'Verify', 'verify', 'sequential', 'queued', 1, 'cqr-1', ' cq-parent ', 1, ?, ?)`,
		ts, ts, ts, ts,
	); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	// Close handle before ApplySQLite so Windows WAL checkpoint/backup has no lock.
	if err := db.Close(); err != nil {
		t.Fatal(err)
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
	defer db2.Close()

	ver, err := CurrentVersion(ctx, db2)
	if err != nil {
		t.Fatal(err)
	}
	if ver < 17 {
		t.Fatalf("expected version >= 17, got %d", ver)
	}

	type row struct {
		depsJSON   string
		depScalar  string
		runID      string
		stepIdx    int
		wave       int
		failPolicy string
		isolation  string
		wtPath     string
		blockedBy  string
		title      string
		status     string
	}
	scanRow := func(id string) row {
		var r row
		if err := db2.QueryRowContext(ctx, `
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

	p := scanRow("cq-parent")
	if p.depsJSON != "[]" || p.wave != 0 || p.failPolicy != "dag" || p.isolation != "shared" ||
		p.wtPath != "" || p.blockedBy != "" || p.title != "Parent" || p.status != "done" {
		t.Fatalf("unexpected parent row after migration 017: %+v", p)
	}

	c := scanRow("cq-child")
	if c.depsJSON != `["cq-parent"]` || c.depScalar != " cq-parent " || c.runID != "cqr-1" ||
		c.stepIdx != 1 || c.wave != 0 || c.failPolicy != "dag" || c.isolation != "shared" ||
		c.wtPath != "" || c.blockedBy != "" || c.title != "Verify" || c.status != "queued" {
		t.Fatalf("unexpected child row after migration 017: %+v", c)
	}
}

func TestMaxVersionIssues(t *testing.T) {
	v, err := MaxVersion("issues")
	if err != nil {
		t.Fatal(err)
	}
	if v != 3 {
		t.Fatalf("expected 3, got %d", v)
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
	defer db.Close()
	for _, table := range []string{"issues", "issue_deps", "issue_notes", "meta"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
			t.Fatalf("table %s: %v", table, err)
		}
	}
	var ver string
	if err := db.QueryRow(`SELECT value FROM meta WHERE name = 'schema_version'`).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != "3" {
		t.Fatalf("expected schema_version 3, got %q", ver)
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
	defer db.Close()
	_, err = db.Exec(`INSERT INTO schema_migrations (version, filename, applied_at) VALUES (999, '999_fake.sql', '2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ApplySQLite(ctx, "memory", dbPath)
	if err == nil {
		t.Fatal("expected error")
	}
	var newer *ErrSchemaNewer
	if _, ok := err.(*ErrSchemaNewer); !ok {
		if e, ok := unwrapNewer(err); ok {
			newer = e
		}
	}
	if newer == nil {
		if e, ok := err.(*ErrSchemaNewer); ok {
			newer = e
		}
	}
	if newer == nil {
		t.Fatalf("expected ErrSchemaNewer, got %T %v", err, err)
	}
}

func unwrapNewer(err error) (*ErrSchemaNewer, bool) {
	e, ok := err.(*ErrSchemaNewer)
	return e, ok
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
	defer db.Close()

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'canvas_notifications'`).Scan(&count); err != nil {
		t.Fatal(err)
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
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_index_list('canvas_notifications') WHERE name = ?`, idxName).Scan(&idxCount); err != nil {
			t.Fatal(err)
		}
		if idxCount != 1 {
			t.Fatalf("expected index %s on canvas_notifications", idxName)
		}
	}
}
