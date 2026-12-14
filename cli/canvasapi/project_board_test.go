package canvasapi

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupProjectBoardTest(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
}

func TestEnsureProjectBoardForRepoCreatesAndIsIdempotent(t *testing.T) {
	setupProjectBoardTest(t)
	ctx := t.Context()
	repo := t.TempDir()

	proj, board, err := EnsureProjectBoardForRepo(ctx, "  "+repo+"  ")
	require.NoError(t, err)
	require.NotEmpty(t, proj.ID)
	require.NotEmpty(t, board.ID)
	assert.Equal(t, filepath.Base(filepath.Clean(repo)), proj.Title)
	require.NotNil(t, proj.RepoPath)
	assert.Equal(t, filepath.Clean(repo), *proj.RepoPath)
	assert.Equal(t, "Main", board.Title)
	assert.Equal(t, proj.ID, board.ProjectID)

	// A trailing separator resolves to the same repository key and reuses
	// both the project and its Main board.
	proj2, board2, err := EnsureProjectBoardForRepo(ctx, repo+string(filepath.Separator))
	require.NoError(t, err)
	assert.Equal(t, proj.ID, proj2.ID, "second ensure reuses the project")
	assert.Equal(t, board.ID, board2.ID, "second ensure reuses the board")

	projects, err := canvasstore.ListProjects(ctx)
	require.NoError(t, err)
	assert.Len(t, projects, 1)
	boards, err := canvasstore.ListBoards(ctx, proj.ID)
	require.NoError(t, err)
	require.Len(t, boards, 1)
}

func TestEnsureProjectBoardForRepoReusesExistingProjectAndBoard(t *testing.T) {
	setupProjectBoardTest(t)
	ctx := t.Context()
	repo := t.TempDir()

	existing, err := canvasstore.CreateProject(ctx, "Existing Repo", repo)
	require.NoError(t, err)
	custom, err := canvasstore.CreateBoard(ctx, existing.ID, "Custom Board")
	require.NoError(t, err)

	proj, board, err := EnsureProjectBoardForRepo(ctx, repo)
	require.NoError(t, err)
	assert.Equal(t, existing.ID, proj.ID)
	assert.Equal(t, custom.ID, board.ID)
	assert.Equal(t, "Custom Board", board.Title)

	projects, err := canvasstore.ListProjects(ctx)
	require.NoError(t, err)
	assert.Len(t, projects, 1, "no duplicate project is created")
	boards, err := canvasstore.ListBoards(ctx, existing.ID)
	require.NoError(t, err)
	assert.Len(t, boards, 1, "no extra Main board is created when one exists")
}

func TestEnsureProjectBoardForRepoCreatesMainOnExistingProjectWithoutBoards(t *testing.T) {
	setupProjectBoardTest(t)
	ctx := t.Context()
	repo := t.TempDir()

	existing, err := canvasstore.CreateProject(ctx, "Existing Repo", repo)
	require.NoError(t, err)

	proj, board, err := EnsureProjectBoardForRepo(ctx, repo)
	require.NoError(t, err)
	assert.Equal(t, existing.ID, proj.ID)
	assert.Equal(t, "Main", board.Title)
	assert.Equal(t, existing.ID, board.ProjectID)

	boards, err := canvasstore.ListBoards(ctx, existing.ID)
	require.NoError(t, err)
	require.Len(t, boards, 1)
}

func TestEnsureProjectBoardForRepoRejectsInvalidPaths(t *testing.T) {
	setupProjectBoardTest(t)
	ctx := t.Context()

	_, _, err := EnsureProjectBoardForRepo(ctx, "   ")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "required")

	missing := filepath.Join(t.TempDir(), "does-not-exist")
	_, _, err = EnsureProjectBoardForRepo(ctx, missing)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")

	file := filepath.Join(t.TempDir(), "not-a-dir.txt")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	_, _, err = EnsureProjectBoardForRepo(ctx, file)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a directory")

	projects, err := canvasstore.ListProjects(ctx)
	require.NoError(t, err)
	assert.Empty(t, projects, "invalid paths must not create projects")
}

func TestNormalizeRepoKey(t *testing.T) {
	repo := t.TempDir()
	key := normalizeRepoKey(repo)
	require.NotEmpty(t, key)
	assert.Equal(t, key, normalizeRepoKey(repo+string(filepath.Separator)+"."))
	assert.NotContains(t, key, "\\", "key uses forward slashes")
	if runtime.GOOS == "windows" {
		assert.Equal(t, key, normalizeRepoKey(strings.ToUpper(repo)),
			"Windows repository keys are case-insensitive")
	}
}
