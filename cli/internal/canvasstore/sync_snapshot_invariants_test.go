package canvasstore

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shareableCanvasTables are the tables a canvas snapshot carries, with the
// column used to order their rows.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var shareableCanvasTables = []struct {
	table string
	order string
}{
	{"canvas_boards", "id"},
	{"canvas_branches", "id"},
	{"canvas_thoughts", "id"},
	{"canvas_edges", "id"},
	{"canvas_layout", "thought_id"},
	{"canvas_decisions", "thought_id"},
	{"canvas_drop_items", "id"},
	{"canvas_outcomes", "id"},
	{"canvas_improve_items", "id"},
}

// runtimeCanvasTables must never appear in a snapshot and must stay empty in a
// clone that only received one.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var runtimeCanvasTables = []string{
	"canvas_acp_sessions",
	"canvas_chat_messages",
	"canvas_queue_jobs",
	"canvas_changes",
	"canvas_delegated_tasks",
	"canvas_workflow_runs",
	"canvas_workflow_step_runs",
	"canvas_notifications",
	"canvas_mcp_connectors",
}

// canvasRowCount returns COUNT(*) for one table.
func canvasRowCount(t *testing.T, ctx context.Context, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// canvasRowKeys returns the ordered key values of one table.
func canvasRowKeys(t *testing.T, ctx context.Context, db *sql.DB, table, order string) []string {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SELECT `+order+` FROM `+table+` ORDER BY `+order)
	if err != nil {
		t.Fatalf("keys of %s: %v", table, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			t.Fatalf("scan %s.%s: %v", table, order, scanErr)
		}
		out = append(out, id)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		t.Fatalf("keys of %s: %v", table, rowsErr)
	}
	return out
}

// canvasTableCounts returns the row count of every shareable table.
func canvasTableCounts(t *testing.T, ctx context.Context) map[string]int {
	t.Helper()
	db, err := DB(ctx)
	require.NoError(t, err)
	defer CloseDB(db)
	out := make(map[string]int, len(shareableCanvasTables))
	for _, entry := range shareableCanvasTables {
		out[entry.table] = canvasRowCount(t, ctx, db, entry.table)
	}
	return out
}

// canvasTableKeys returns the key values of every shareable table.
func canvasTableKeys(t *testing.T, ctx context.Context) map[string][]string {
	t.Helper()
	db, err := DB(ctx)
	require.NoError(t, err)
	defer CloseDB(db)
	out := make(map[string][]string, len(shareableCanvasTables))
	for _, entry := range shareableCanvasTables {
		out[entry.table] = canvasRowKeys(t, ctx, db, entry.table, entry.order)
	}
	return out
}

func readSnapshot(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	return body
}

// TestCanvasSnapshotRoundTripIsFixedPoint is the export/import invariant: a
// snapshot exported from a populated store, imported into a fresh store and
// re-exported is byte-identical to the first snapshot, and both stores hold the
// same shareable rows. Runtime rows (sessions, chat, queue, notifications) stay
// out of the snapshot and out of the clone.
func TestCanvasSnapshotRoundTripIsFixedPoint(t *testing.T) {
	ctx := context.Background()
	canvasA := t.TempDir()
	repoA := t.TempDir()
	syncUseCanvas(t, canvasA)
	fx := buildSyncFixture(t, ctx, repoA)

	// Runtime rows must never be exported.
	session, err := CreateACPSession(ctx, fx.board.ID, "opencode", "test-model", "{}")
	require.NoError(t, err)
	_, err = AppendChatMessage(ctx, session.ID, "user", "SECRET-CHAT-TOKEN", "", "")
	require.NoError(t, err)

	snapshotA := filepath.Join(t.TempDir(), "canvas-a.jsonl")
	exported, err := ExportRepoCanvasTo(ctx, repoA, snapshotA)
	require.NoError(t, err)
	require.Positive(t, exported, "the fixture must export records")

	firstBody := readSnapshot(t, snapshotA)
	assert.NotContains(t, string(firstBody), repoA, "a repo-scoped snapshot is portable")
	assert.NotContains(t, string(firstBody), "SECRET-CHAT-TOKEN", "chat content must never be exported")
	for _, table := range runtimeCanvasTables {
		assert.NotContains(t, string(firstBody), `"`+table+`"`, "%s must never be exported", table)
	}

	countsA := canvasTableCounts(t, ctx)
	keysA := canvasTableKeys(t, ctx)

	// Import into a fresh clone of a different repo path.
	canvasB := t.TempDir()
	repoB := t.TempDir()
	syncUseCanvas(t, canvasB)
	imported, err := ImportRepoCanvas(ctx, snapshotA, repoB)
	require.NoError(t, err)
	assert.Positive(t, imported, "the import must apply records")

	dbB, err := DB(ctx)
	require.NoError(t, err)
	for _, table := range runtimeCanvasTables {
		assert.Zero(t, canvasRowCount(t, ctx, dbB, table), "%s must stay empty in the clone", table)
	}
	CloseDB(dbB)

	assert.Equal(t, countsA, canvasTableCounts(t, ctx), "the clone holds the same shareable rows")
	assert.Equal(t, keysA, canvasTableKeys(t, ctx), "the clone holds the same row keys")

	// Re-export from the clone: a repo-scoped export is portable in both stores,
	// so the bytes must match the source snapshot exactly.
	snapshotB := filepath.Join(t.TempDir(), "canvas-b.jsonl")
	reexported, err := ExportRepoCanvasTo(ctx, repoB, snapshotB)
	require.NoError(t, err)
	assert.Equal(t, exported, reexported, "re-export record count")
	assert.Equal(t, string(firstBody), string(readSnapshot(t, snapshotB)),
		"re-export must be byte-identical to the imported snapshot")
}

// TestCanvasSnapshotImportIsIdempotent imports the same snapshot three times:
// every import after the first must change nothing (no duplicate rows, no new
// record, no count change) and leave the snapshot bytes stable.
func TestCanvasSnapshotImportIsIdempotent(t *testing.T) {
	ctx := context.Background()
	canvasA := t.TempDir()
	repoA := t.TempDir()
	syncUseCanvas(t, canvasA)
	buildSyncFixture(t, ctx, repoA)

	snapshot := filepath.Join(t.TempDir(), "canvas.jsonl")
	exported, err := ExportRepoCanvasTo(ctx, repoA, snapshot)
	require.NoError(t, err)
	require.Positive(t, exported)
	firstBody := readSnapshot(t, snapshot)

	canvasB := t.TempDir()
	repoB := t.TempDir()
	syncUseCanvas(t, canvasB)

	applied, err := ImportRepoCanvas(ctx, snapshot, repoB)
	require.NoError(t, err)
	assert.Positive(t, applied)
	afterFirst := canvasTableCounts(t, ctx)
	keysFirst := canvasTableKeys(t, ctx)

	for round := 2; round <= 3; round++ {
		again, againErr := ImportRepoCanvas(ctx, snapshot, repoB)
		require.NoError(t, againErr)
		assert.Zero(t, again, "import round %d must apply nothing", round)

		assert.Equal(t, afterFirst, canvasTableCounts(t, ctx), "import round %d changed row counts", round)
		assert.Equal(t, keysFirst, canvasTableKeys(t, ctx), "import round %d changed the row keys", round)

		reexport := filepath.Join(t.TempDir(), "canvas.jsonl")
		_, exportErr := ExportRepoCanvasTo(ctx, repoB, reexport)
		require.NoError(t, exportErr)
		assert.Equal(t, string(firstBody), string(readSnapshot(t, reexport)),
			"import round %d changed the exported snapshot", round)
	}
}

// TestCanvasSnapshotRejectsMalformedRecords proves an import never applies a
// partial snapshot: a record without kind or id, or a broken JSON line, is an
// error and leaves the store untouched.
func TestCanvasSnapshotRejectsMalformedRecords(t *testing.T) {
	ctx := context.Background()
	canvasA := t.TempDir()
	repoA := t.TempDir()
	syncUseCanvas(t, canvasA)
	buildSyncFixture(t, ctx, repoA)

	snapshot := filepath.Join(t.TempDir(), "canvas.jsonl")
	_, err := ExportRepoCanvasTo(ctx, repoA, snapshot)
	require.NoError(t, err)
	body := string(readSnapshot(t, snapshot))

	canvasB := t.TempDir()
	syncUseCanvas(t, canvasB)

	cases := map[string]string{
		"broken json":  body + "{not json}\n",
		"missing kind": body + `{"id":"cp-orphan"}` + "\n",
		"missing id":   body + `{"kind":"board"}` + "\n",
		"empty object": body + "{}\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.jsonl")
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
			_, importErr := ImportRepoCanvas(ctx, path, t.TempDir())
			require.Error(t, importErr, "a malformed snapshot must be refused")

			for table, n := range canvasTableCounts(t, ctx) {
				assert.Zero(t, n, "%s must stay empty after a refused import", table)
			}
		})
	}
}
