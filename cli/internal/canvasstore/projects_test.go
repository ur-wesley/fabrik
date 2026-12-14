package canvasstore

import (
	"bytes"
	"context"
	"log"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func useTempCanvas(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	return dir
}

func TestFreshOpenCreatesAllNineTables(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	releaseDB(db)

	for _, table := range []string{
		"canvas_projects",
		"canvas_boards",
		"canvas_branches",
		"canvas_thoughts",
		"canvas_layout",
		"canvas_edges",
		"canvas_decisions",
		"canvas_acp_sessions",
		"canvas_chat_messages",
		"canvas_config",
	} {
		ok, err := TableExists(ctx, table)
		require.NoError(t, err)
		assert.True(t, ok, "table %s should exist", table)
	}
}

func TestCanvasDBPathHonorsEnv(t *testing.T) {
	dir := useTempCanvas(t)
	got, err := DBPath()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "canvas.db"), got)
}

func TestProjectsCRUDRoundtrip(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	// Virtual project (no repo) + linked project.
	v, err := CreateProject(ctx, "Brainstorm", "")
	require.NoError(t, err)
	assert.Nil(t, v.RepoPath)
	assert.True(t, len(v.ID) > 3 && v.ID[:3] == "cp-")

	l, err := CreateProject(ctx, "Fabrik", `C:\Arbeit\fabrik`)
	require.NoError(t, err)
	require.NotNil(t, l.RepoPath)
	assert.Equal(t, `C:\Arbeit\fabrik`, *l.RepoPath)

	got, err := GetProject(ctx, v.ID)
	require.NoError(t, err)
	assert.Equal(t, "Brainstorm", got.Title)

	// Most-recent ordering: touch virtual last, it must sort first.
	time.Sleep(10 * time.Millisecond)
	_, err = TouchProject(ctx, v.ID)
	require.NoError(t, err)

	list, err := ListProjects(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, v.ID, list[0].ID, "touched project sorts first")

	most, err := MostRecentProject(ctx)
	require.NoError(t, err)
	require.NotNil(t, most)
	assert.Equal(t, v.ID, most.ID)

	renamed, err := RenameProject(ctx, l.ID, "Fabrik v2")
	require.NoError(t, err)
	assert.Equal(t, "Fabrik v2", renamed.Title)

	require.NoError(t, DeleteProject(ctx, l.ID))
	_, err = GetProject(ctx, l.ID)
	require.Error(t, err)

	rest, err := ListProjects(ctx)
	require.NoError(t, err)
	require.Len(t, rest, 1)
}

func TestCreateProjectValidation(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, err := CreateProject(ctx, "  ", "")
	require.Error(t, err)
	_, err = GetProject(ctx, "missing")
	require.Error(t, err)
	require.Error(t, DeleteProject(ctx, "missing"))
}

func TestCanvasDBNeverInsideRepo(t *testing.T) {
	useTempCanvas(t)
	got, err := DBPath()
	require.NoError(t, err)
	assert.NotContains(t, got, ".fabrik/issues.db")
	assert.Contains(t, got, "canvas.db")
}

func TestEnsureProjectBoardForRepoCreatesAndReuses(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := t.TempDir()

	proj, board, err := EnsureProjectBoardForRepo(ctx, "", repo)
	require.NoError(t, err)
	assert.Equal(t, filepath.Base(repo), proj.Title)
	require.NotNil(t, proj.RepoPath)
	assert.Equal(t, repo, *proj.RepoPath)
	assert.Equal(t, "Main", board.Title)
	assert.Equal(t, proj.ID, board.ProjectID)

	againProj, againBoard, err := EnsureProjectBoardForRepo(ctx, "Ignored", repo)
	require.NoError(t, err)
	assert.Equal(t, proj.ID, againProj.ID)
	assert.Equal(t, board.ID, againBoard.ID)
	projects, err := ListProjects(ctx)
	require.NoError(t, err)
	assert.Len(t, projects, 1)

	otherRepo := t.TempDir()
	otherProj, otherBoard, err := EnsureProjectBoardForRepo(ctx, "Custom Title", otherRepo)
	require.NoError(t, err)
	assert.Equal(t, "Custom Title", otherProj.Title)
	assert.Equal(t, "Main", otherBoard.Title)
	assert.NotEqual(t, proj.ID, otherProj.ID)
}

func TestEnsureProjectBoardForRepoReusesExistingProjectWithoutBoard(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := t.TempDir()
	existing, err := CreateProject(ctx, "Existing", repo)
	require.NoError(t, err)

	proj, board, err := EnsureProjectBoardForRepo(ctx, "Another", repo)
	require.NoError(t, err)
	assert.Equal(t, existing.ID, proj.ID)
	assert.Equal(t, "Main", board.Title)
	boards, err := ListBoards(ctx, proj.ID)
	require.NoError(t, err)
	assert.Len(t, boards, 1)
}

func TestCommitWriteTxEmitsNoRollbackNoiseAndSharedPoolRetriesErrors(t *testing.T) {
	useTempCanvas(t)

	var buf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(origOut) })

	EnableSharedPool(true)

	// Transient canceled context error during init must not latch permanently.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ensureDB(canceled)
	require.Error(t, err)

	db, err := ensureDB(context.Background())
	require.NoError(t, err)

	tx, cleanup, err := beginWriteTx(context.Background(), db)
	require.NoError(t, err)
	require.NoError(t, commitWriteTx(tx, cleanup))
	assert.NotContains(t, buf.String(), "rollback")
}
