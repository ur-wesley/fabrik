package canvasstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func syncUseCanvas(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
}

func syncHashFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

type syncFixture struct {
	project Project
	board   Board
	thought Thought
	other   Thought
	edge    Edge
	drop    DropItem
	outcome Outcome
	improve ImproveItem
}

func buildSyncFixture(t *testing.T, ctx context.Context, repoPath string) syncFixture {
	t.Helper()
	project, err := CreateProject(ctx, "Sync project", repoPath)
	require.NoError(t, err)
	board, err := CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	thought, err := CreateThought(ctx, board.ID, ThoughtInput{
		Kind: "idea", Title: "Portable thought", Body: "body",
	})
	require.NoError(t, err)
	other, err := CreateThought(ctx, board.ID, ThoughtInput{
		Kind: "note", Title: "Other thought", Body: "other",
	})
	require.NoError(t, err)
	_, err = LinkThoughtIssue(ctx, thought.ID, "f-12345678", repoPath)
	require.NoError(t, err)
	_, err = SetPosition(ctx, thought.ID, 12.5, 34.5)
	require.NoError(t, err)
	_, err = UpsertDecision(ctx, thought.ID, DecisionInput{
		Reversibility: "easy", InfoConfidence: 70, WorkingBackwardsJSON: `{"why":"now"}`,
	})
	require.NoError(t, err)
	edge, err := CreateEdge(ctx, board.ID, thought.ID, other.ID, "relates", false, 0.9)
	require.NoError(t, err)
	drop, err := CreateDropItem(ctx, project.ID, DropItemInput{Body: "drop body", BoardID: board.ID})
	require.NoError(t, err)
	outcome, err := CreateOutcome(ctx, board.ID, OutcomeInput{Summary: "outcome summary"})
	require.NoError(t, err)
	improve, err := CreateImproveItem(ctx, board.ID, ImproveItemInput{
		Title: "Improve it", RepoPath: repoPath, FilePath: "main.go",
	})
	require.NoError(t, err)
	return syncFixture{
		project: project, board: board, thought: thought, other: other,
		edge: edge, drop: drop, outcome: outcome, improve: improve,
	}
}

func TestExportRepoCanvasDeterministicAndPortable(t *testing.T) {
	ctx := context.Background()
	canvasA := t.TempDir()
	repoA := t.TempDir()
	repoB := t.TempDir()
	syncUseCanvas(t, canvasA)
	fx := buildSyncFixture(t, ctx, repoA)

	// Runtime/chat rows must never leak into the snapshot.
	session, err := CreateACPSession(ctx, fx.board.ID, "opencode", "test-model", "{}")
	require.NoError(t, err)
	_, err = AppendChatMessage(ctx, session.ID, "user", "SECRET-CHAT-TOKEN", "", "")
	require.NoError(t, err)

	first, err := ExportRepoCanvas(ctx, repoA)
	require.NoError(t, err)
	firstPath := filepath.Join(repoA, ".fabrik", "export", "canvas.jsonl")
	firstHash := syncHashFile(t, firstPath)
	second, err := ExportRepoCanvas(ctx, repoA)
	require.NoError(t, err)
	assert.Equal(t, firstHash, syncHashFile(t, firstPath), "repeated exports must be byte-identical")
	assert.Equal(t, first, second)

	body, err := os.ReadFile(filepath.Clean(firstPath))
	require.NoError(t, err)
	text := string(body)
	assert.NotContains(t, text, repoA)
	assert.NotContains(t, text, "SECRET-CHAT-TOKEN")
	for _, forbidden := range []string{
		"canvas_acp_sessions", "canvas_chat_messages", "canvas_queue_jobs",
		"canvas_changes", "canvas_delegated_tasks",
		"canvas_workflow_runs", "canvas_workflow_step_runs", "canvas_workflow_trigger_events",
		"canvas_notifications", "canvas_gui_state", "canvas_mcp_connectors",
		"canvas_config", "quick-reach.db",
	} {
		assert.NotContains(t, text, forbidden)
	}
	assert.Contains(t, text, `"project_key":"repo"`)
	assert.Contains(t, text, `"issue_repo":"repo"`)

	// Import into a second clone's canvas DB.
	canvasB := t.TempDir()
	repoB = filepath.Clean(repoB)
	syncUseCanvas(t, canvasB)
	_, err = ImportRepoCanvas(ctx, firstPath, repoB)
	require.NoError(t, err)

	project, err := GetProject(ctx, fx.project.ID)
	require.NoError(t, err)
	require.NotNil(t, project.RepoPath)
	assert.Equal(t, repoB, *project.RepoPath)
	var projectKey string
	db, err := DB(ctx)
	require.NoError(t, err)
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT project_key FROM canvas_projects WHERE id = ?`, fx.project.ID).Scan(&projectKey))
	assert.Equal(t, "repo", projectKey)
	CloseDB(db)

	thought, err := GetThought(ctx, fx.thought.ID)
	require.NoError(t, err)
	require.NotNil(t, thought.IssueRepo)
	assert.Equal(t, repoB, *thought.IssueRepo)
	pos, err := GetPosition(ctx, fx.thought.ID)
	require.NoError(t, err)
	assert.Equal(t, 12.5, pos.X)
	decision, err := GetDecision(ctx, fx.thought.ID)
	require.NoError(t, err)
	assert.Equal(t, "easy", decision.Reversibility)
	edges, err := ListEdges(ctx, fx.board.ID)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	assert.Equal(t, fx.edge.ID, edges[0].ID)
	drop, err := GetDropItem(ctx, fx.drop.ID)
	require.NoError(t, err)
	assert.Equal(t, "drop body", drop.Body)
	outcome, err := GetOutcome(ctx, fx.outcome.ID)
	require.NoError(t, err)
	assert.Equal(t, "outcome summary", outcome.Summary)
	improve, err := GetImproveItem(ctx, fx.improve.ID)
	require.NoError(t, err)
	assert.Equal(t, repoB, improve.RepoPath)
}

func TestImportRepoCanvasLWWTombstoneAndEdgeUnion(t *testing.T) {
	ctx := context.Background()
	canvasA := t.TempDir()
	repoA := t.TempDir()
	repoB := t.TempDir()
	syncUseCanvas(t, canvasA)
	fx := buildSyncFixture(t, ctx, repoA)
	path := filepath.Join(repoA, ".fabrik", "export", "canvas.jsonl")
	_, err := ExportRepoCanvas(ctx, repoA)
	require.NoError(t, err)

	canvasB := t.TempDir()
	syncUseCanvas(t, canvasB)
	_, err = ImportRepoCanvas(ctx, path, repoB)
	require.NoError(t, err)

	// Clone B diverges: newer thought title plus a local-only edge.
	dbB, err := DB(ctx)
	require.NoError(t, err)
	_, err = dbB.ExecContext(ctx, `
		UPDATE canvas_thoughts SET title = 'B newer', updated_at = '2999-01-01T00:00:00Z'
		WHERE id = ?`, fx.thought.ID)
	require.NoError(t, err)
	CloseDB(dbB)
	third, err := CreateThought(ctx, fx.board.ID, ThoughtInput{Kind: "note", Title: "Only in B"})
	require.NoError(t, err)
	localEdge, err := CreateEdge(ctx, fx.board.ID, fx.other.ID, third.ID, "relates", false, 0.5)
	require.NoError(t, err)

	// Re-import A's snapshot: B's newer title wins, both edges survive.
	_, err = ImportRepoCanvas(ctx, path, repoB)
	require.NoError(t, err)
	thought, err := GetThought(ctx, fx.thought.ID)
	require.NoError(t, err)
	assert.Equal(t, "B newer", thought.Title)
	edges, err := ListEdges(ctx, fx.board.ID)
	require.NoError(t, err)
	ids := map[string]bool{}
	for _, e := range edges {
		ids[e.ID] = true
	}
	assert.True(t, ids[fx.edge.ID])
	assert.True(t, ids[localEdge.ID])

	// Clone A tombstones the thought; its delete wins over B's older content.
	syncUseCanvas(t, canvasA)
	dbA, err := DB(ctx)
	require.NoError(t, err)
	_, err = dbA.ExecContext(ctx, `
		UPDATE canvas_thoughts SET deleted_at = '2999-01-01T00:00:01Z',
		  updated_at = '2999-01-01T00:00:01Z' WHERE id = ?`, fx.thought.ID)
	require.NoError(t, err)
	CloseDB(dbA)
	_, err = ExportRepoCanvas(ctx, repoA)
	require.NoError(t, err)

	syncUseCanvas(t, canvasB)
	_, err = ImportRepoCanvas(ctx, path, repoB)
	require.NoError(t, err)
	dbB, err = DB(ctx)
	require.NoError(t, err)
	var deletedAt string
	require.NoError(t, dbB.QueryRowContext(ctx,
		`SELECT COALESCE(deleted_at, '') FROM canvas_thoughts WHERE id = ?`, fx.thought.ID,
	).Scan(&deletedAt))
	CloseDB(dbB)
	assert.Equal(t, "2999-01-01T00:00:01Z", deletedAt)
}

func TestGlobalCanvasExportIncludesVirtualProjects(t *testing.T) {
	ctx := context.Background()
	syncUseCanvas(t, t.TempDir())
	project, err := CreateProject(ctx, "Virtual ideas", "")
	require.NoError(t, err)
	board, err := CreateBoard(ctx, project.ID, "Virtual board")
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "canvas-global.jsonl")
	n, err := ExportGlobalCanvas(ctx, path)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, 1)
	body, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(body), board.ID))

	syncUseCanvas(t, t.TempDir())
	_, err = ImportGlobalCanvas(ctx, path)
	require.NoError(t, err)
	got, err := GetProject(ctx, project.ID)
	require.NoError(t, err)
	assert.Equal(t, "Virtual ideas", got.Title)
	assert.Nil(t, got.RepoPath)
}

func TestCanvasSyncHashRoundTrip(t *testing.T) {
	ctx := context.Background()
	syncUseCanvas(t, t.TempDir())

	sum, err := GetCanvasSyncHash(ctx, "repo/.fabrik/export/canvas.jsonl")
	require.NoError(t, err)
	assert.Empty(t, sum)
	require.NoError(t, SetCanvasSyncHash(ctx, "repo/.fabrik/export/canvas.jsonl", "abc"))
	sum, err = GetCanvasSyncHash(ctx, "repo/.fabrik/export/canvas.jsonl")
	require.NoError(t, err)
	assert.Equal(t, "abc", sum)
}
