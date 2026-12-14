package canvasapi

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func boolPtr(v bool) *bool { return &v }

func isolateCanvasProjectEnv(t *testing.T) (context.Context, string) {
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
	ResetForTest()
	t.Cleanup(ResetForTest)
	return context.Background(), home
}

func TestDefaultProjectsDirUsesExistingRecentReposParent(t *testing.T) {
	ctx, home := isolateCanvasProjectEnv(t)
	base := t.TempDir()
	repo := filepath.Join(base, "repo-a")
	require.NoError(t, os.MkdirAll(repo, 0o750))
	raw := `{"context":{"recents":["` + filepath.ToSlash(filepath.Join(base, "missing")) + `","` +
		filepath.ToSlash(repo) + `"]}}`
	require.NoError(t, canvasstore.SetGUIState(ctx, "fabrik.workspace.v1", raw))
	assert.Equal(t, base, DefaultProjectsDir(ctx))

	require.NoError(t, canvasstore.SetGUIState(ctx, "fabrik.workspace.v1", `{"recents":[]}`))
	got := DefaultProjectsDir(ctx)
	cleanGot, err := filepath.Abs(got)
	require.NoError(t, err)
	require.NotEmpty(t, home)
	assert.Equal(t, filepath.Clean(home), filepath.Clean(cleanGot))
}

func TestCreateWorkspaceProjectRegistersProjectBoardAndEmitsEvent(t *testing.T) {
	ctx, _ := isolateCanvasProjectEnv(t)
	type event struct {
		name, boardID, sessionID string
		payload                  map[string]any
	}
	var events []event
	SetControlPlaneHooks(func(name, boardID, sessionID string, payload map[string]any) {
		events = append(events, event{name: name, boardID: boardID, sessionID: sessionID, payload: payload})
	}, nil)
	parent := t.TempDir()

	res, err := CreateWorkspaceProject(ctx, CreateWorkspaceProjectInput{
		Name:       "fresh-project",
		ParentDir:  parent,
		Title:      "Fresh Project",
		GitInit:    boolPtr(false),
		FabrikInit: boolPtr(false),
	})
	require.NoError(t, err)
	assert.Equal(t, "Fresh Project", res.Title)
	assert.Equal(t, filepath.Join(parent, "fresh-project"), res.Path)
	assert.False(t, res.GitInitialized)
	assert.False(t, res.FabrikInitialized)
	assert.DirExists(t, res.Path)
	assert.NotEmpty(t, res.ProjectID)
	assert.NotEmpty(t, res.BoardID)

	proj, err := canvasstore.GetProject(ctx, res.ProjectID)
	require.NoError(t, err)
	require.NotNil(t, proj.RepoPath)
	assert.Equal(t, res.Path, *proj.RepoPath)
	boards, err := canvasstore.ListBoards(ctx, proj.ID)
	require.NoError(t, err)
	require.Len(t, boards, 1)
	assert.Equal(t, res.BoardID, boards[0].ID)

	require.Len(t, events, 1)
	assert.Equal(t, CanvasEventWorkspaceProjectAdded, events[0].name)
	assert.Equal(t, res.BoardID, events[0].boardID)
	assert.Empty(t, events[0].sessionID)
	assert.Equal(t, res.Path, events[0].payload["repo_path"])
	assert.Equal(t, res.ProjectID, events[0].payload["project_id"])
	assert.Equal(t, res.BoardID, events[0].payload["board_id"])
	assert.Equal(t, "Fresh Project", events[0].payload["title"])
	assert.Equal(t, true, events[0].payload["open_tab"])
	assert.Equal(t, true, events[0].payload["switch_to"], "nil switch_to defaults to true")
}

func TestCreateWorkspaceProjectHomeAPIEmitsWorkspaceProjectAdded(t *testing.T) {
	ctx, _ := isolateCanvasProjectEnv(t)
	var events []struct {
		name    string
		boardID string
		payload map[string]any
	}
	SetControlPlaneHooks(func(name, boardID, _ string, payload map[string]any) {
		events = append(events, struct {
			name    string
			boardID string
			payload map[string]any
		}{name: name, boardID: boardID, payload: payload})
	}, nil)
	parent := t.TempDir()
	script := `return fabrik.projects.create({name:'home-hooked', parent_dir:'` +
		filepath.ToSlash(parent) + `', title:'Home Hooked', git_init:false, fabrik_init:false})`
	res := homeapi.Exec(ctx, homeapi.Default(), script, homeapi.ExecOptions{})
	require.True(t, res.OK, "projects.create failed: %s", res.Error)
	require.Len(t, events, 1, "homeapi project creation must emit workspace-project-added")
	assert.Equal(t, CanvasEventWorkspaceProjectAdded, events[0].name)
	require.NotEmpty(t, events[0].boardID)
	assert.Equal(t, filepath.Join(parent, "home-hooked"), events[0].payload["repo_path"])
	assert.Equal(t, true, events[0].payload["open_tab"])
	assert.Equal(t, true, events[0].payload["switch_to"])
}

func TestCreateWorkspaceProjectRejectsInvalidName(t *testing.T) {
	ctx, _ := isolateCanvasProjectEnv(t)
	_, err := CreateWorkspaceProject(ctx, CreateWorkspaceProjectInput{
		Name: "bad/name", ParentDir: t.TempDir(), GitInit: boolPtr(false), FabrikInit: boolPtr(false),
	})
	require.Error(t, err)
	assert.True(t, strings.Contains(strings.ToLower(err.Error()), "single folder name"))
}

func TestHostDispatchProjectCreateFromHomeMovesCurrentChat(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	var events []struct {
		name      string
		boardID   string
		sessionID string
		payload   map[string]any
	}
	SetControlPlaneHooks(func(name, evBoardID, evSessionID string, payload map[string]any) {
		events = append(events, struct {
			name      string
			boardID   string
			sessionID string
			payload   map[string]any
		}{name: name, boardID: evBoardID, sessionID: evSessionID, payload: payload})
	}, nil)
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	parent := t.TempDir()

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "project.create", map[string]any{
		"name":            "host-proj",
		"parent_dir":      parent,
		"title":           "Host Project",
		"git_init":        false,
		"fabrik_init":     false,
		"continue_prompt": "build the feature",
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	path, _ := decoded["path"].(string)
	assert.Equal(t, filepath.Join(parent, "host-proj"), path)
	assert.DirExists(t, path)
	boardIDTarget, _ := decoded["board_id"].(string)
	require.NotEmpty(t, boardIDTarget)
	sessionMap, ok := decoded["session"].(map[string]any)
	require.True(t, ok, "response carries the moved session: %v", decoded)
	assert.Equal(t, boardIDTarget, sessionMap["board_id"])
	assert.Equal(t, true, decoded["queued"])

	stored, err := canvasstore.GetACPSession(background(), sessionID)
	require.NoError(t, err)
	assert.Equal(t, boardIDTarget, stored.BoardID)
	queue, err := ListChatQueue(sessionID)
	require.NoError(t, err)
	require.Len(t, queue, 1)
	assert.Equal(t, "build the feature", queue[0].Body)

	var addedSwitchTo any
	var movedSwitchTo any
	for _, ev := range events {
		if ev.name == CanvasEventWorkspaceProjectAdded {
			addedSwitchTo = ev.payload["switch_to"]
		}
		if ev.name == CanvasEventChatSessionMoved {
			movedSwitchTo = ev.payload["switch_to"]
		}
	}
	assert.Equal(t, false, addedSwitchTo, "live session project.create must not switch tabs via workspace-project-added")
	assert.Equal(t, true, movedSwitchTo, "move should emit canvas-chat-session-moved with switch_to=true")
}

func TestHostDispatchProjectCreateReadOnlyHomeRefused(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", canvasstore.AccessModeReadOnly)
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	parent := t.TempDir()

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "project.create", map[string]any{
		"name": "denied", "parent_dir": parent, "git_init": false, "fabrik_init": false,
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["ok"])
	assert.Contains(t, errorField(t, decoded), "read-only")
	_, statErr := os.Stat(filepath.Join(parent, "denied"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestHostDispatchSessionMoveProjectMovesChat(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	ctx := background()
	targetProj, err := canvasstore.CreateProject(ctx, "Target", t.TempDir())
	require.NoError(t, err)
	targetBoard, err := canvasstore.CreateBoard(ctx, targetProj.ID, "Main")
	require.NoError(t, err)
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "session.move_project", map[string]any{
		"project_id": targetProj.ID,
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, targetBoard.ID, decoded["board_id"])
	assert.Equal(t, targetProj.ID, decoded["project_id"])
	stored, err := canvasstore.GetACPSession(ctx, sessionID)
	require.NoError(t, err)
	assert.Equal(t, targetBoard.ID, stored.BoardID)
	assert.True(t, stored.ReplayPending)
}
