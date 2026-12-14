package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func offlineProjectTestEnv(t *testing.T, accessMode string) (context.Context, canvasstore.ACPSession) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	require.NoError(t, os.MkdirAll(home, 0o750))
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(root, "canvas"))
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Setenv("FABRIK_HOME_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("FABRIK_HOST_TOKEN", "")
	canvasapi.ResetForTest()
	t.Cleanup(canvasapi.ResetForTest)

	ctx := context.Background()
	project, err := canvasstore.CreateProject(ctx, "Home chats", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Main")
	require.NoError(t, err)
	var opts canvasstore.CreateACPSessionOptions
	if accessMode != "" {
		opts.AccessMode = accessMode
	}
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "test-model", `{}`, opts)
	require.NoError(t, err)
	t.Setenv("FABRIK_SESSION_ID", sess.ID)
	t.Setenv("FABRIK_BOARD_ID", board.ID)
	t.Setenv("FABRIK_TURN_ID", "turn-1")
	return ctx, sess
}

func TestProjectCreateOfflineFallbackCreatesAndMovesHomeChat(t *testing.T) {
	ctx, sess := offlineProjectTestEnv(t, "")
	parent := t.TempDir()
	gitInit := false
	fabrikInit := false
	out, err := ProjectCreate(ctx, projectCreateIn{
		Name: "offline-app", ParentDir: parent, Title: "Offline App",
		GitInit: &gitInit, FabrikInit: &fabrikInit,
	})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok, "offline result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
	assert.NotNil(t, m["fallback"])
	path, _ := m["path"].(string)
	assert.Equal(t, filepath.Join(parent, "offline-app"), path)
	assert.DirExists(t, path)
	boardID, _ := m["board_id"].(string)
	require.NotEmpty(t, boardID)
	projectID, _ := m["project_id"].(string)
	require.NotEmpty(t, projectID)
	proj, err := canvasstore.GetProject(ctx, projectID)
	require.NoError(t, err)
	require.NotNil(t, proj.RepoPath)
	assert.Equal(t, path, *proj.RepoPath)

	moved, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, boardID, moved.BoardID, "Home chat moves into the new project by default")
	assert.True(t, moved.ReplayPending)
}

func TestProjectCreateOfflineRefusesReadOnlySession(t *testing.T) {
	ctx, _ := offlineProjectTestEnv(t, canvasstore.AccessModeReadOnly)
	parent := t.TempDir()
	gitInit := false
	fabrikInit := false
	_, err := ProjectCreate(ctx, projectCreateIn{
		Name: "ro-app", ParentDir: parent, GitInit: &gitInit, FabrikInit: &fabrikInit,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read-only")
	_, statErr := os.Stat(filepath.Join(parent, "ro-app"))
	assert.True(t, os.IsNotExist(statErr), "read-only refusal must not create a folder")
}

func TestSessionMoveProjectOfflineFallbackMovesChat(t *testing.T) {
	ctx, sess := offlineProjectTestEnv(t, "")
	repo := t.TempDir()
	project, err := canvasstore.CreateProject(ctx, "Existing", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Main")
	require.NoError(t, err)

	out, err := SessionMoveProject(ctx, sessionMoveProjectIn{ProjectID: project.ID})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok, "offline result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
	assert.NotNil(t, m["fallback"])
	assert.Equal(t, board.ID, m["board_id"])

	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, board.ID, stored.BoardID)
	assert.True(t, stored.ReplayPending)
}

func TestSessionMoveProjectOfflineRefusesReadOnlySession(t *testing.T) {
	ctx, _ := offlineProjectTestEnv(t, canvasstore.AccessModeReadOnly)
	repo := t.TempDir()
	project, err := canvasstore.CreateProject(ctx, "Existing", repo)
	require.NoError(t, err)
	_, err = SessionMoveProject(ctx, sessionMoveProjectIn{ProjectID: project.ID})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read-only")
}

func TestProjectToolsSearchAliasesAndChatPolicy(t *testing.T) {
	assert.True(t, chatToolMatches("project", "project_create"))
	assert.True(t, chatToolMatches("project", "session_move_project"))
	assert.True(t, chatToolMatches("projects", "project_create"))
	assert.True(t, chatToolMatches("scaffold", "project_create"))
	assert.True(t, chatToolMatches("new", "project_create"))
	assert.True(t, chatToolMatches("move", "session_move_project"))

	interactive := chatPolicy{}
	assert.True(t, interactive.allows("project_create"))
	assert.True(t, interactive.allows("session_move_project"))

	readOnly := chatPolicy{readOnly: true}
	assert.False(t, readOnly.allows("project_create"))
	assert.False(t, readOnly.allows("session_move_project"))

	readPolicy := chatPolicy{turnPolicy: "read"}
	assert.False(t, readPolicy.allows("project_create"))
	assert.False(t, readPolicy.allows("session_move_project"))

	toolsPolicy := chatPolicy{turnPolicy: "tools"}
	assert.True(t, toolsPolicy.allows("project_create"))
	assert.True(t, toolsPolicy.allows("session_move_project"))

	toolsReadOnly := chatPolicy{turnPolicy: "tools", readOnly: true}
	assert.False(t, toolsReadOnly.allows("project_create"))
	assert.False(t, toolsReadOnly.allows("session_move_project"))
}
