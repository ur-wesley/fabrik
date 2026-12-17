package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/guiinstall"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

const testSessionID = "sess-1"

type fakeGUI struct {
	dir    string
	server *hostipc.Server
	client *hostipc.Client

	mu         sync.Mutex
	openReqs   []map[string]any
	listReqs   []map[string]any
	statusReqs []map[string]any
	cancelReqs []map[string]any
	logsReqs   []map[string]any
	modelsReqs []map[string]any
	streamReqs []map[string]any
	windowReqs []map[string]any
	launchOpts []guiinstall.LaunchOptions

	openResponse   func(req map[string]any) map[string]any
	listResponse   func(req map[string]any) map[string]any
	statusResponse func(req map[string]any) map[string]any
	cancelResponse func(req map[string]any) map[string]any
	logsResponse   func(req map[string]any) map[string]any
	modelsResponse func(req map[string]any) map[string]any
	windowResponse func(req map[string]any) map[string]any
	streamHandler  func(w http.ResponseWriter, r *http.Request, body []byte)
}

func decodeJSONMap(body []byte) map[string]any {
	m := map[string]any{}
	if len(body) > 0 {
		_ = json.Unmarshal(body, &m)
	}
	return m
}

func newFakeGUI(t *testing.T) *fakeGUI {
	t.Helper()
	fg := &fakeGUI{dir: t.TempDir()}
	t.Setenv("FABRIK_CANVAS_DIR", fg.dir)
	h := &hostipc.Handlers{
		CLIChatOpen:   fg.handleOpen,
		CLIChatList:   fg.handleList,
		CLIChatStatus: fg.handleStatus,
		CLIChatCancel: fg.handleCancel,
		CLIChatLogs:   fg.handleLogs,
		CLIChatModels: fg.handleModels,
		CLIChatStream: fg.handleStream,
		CLIGUIWindow:  fg.handleWindow,
	}
	srv, err := hostipc.NewServerWithOptions(fg.dir, hostipc.ServerOptions{
		HostKind: "gui",
		ExePath:  "fabrik-gui",
	}, h)
	require.NoError(t, err)
	fg.server = srv
	t.Cleanup(func() { _ = srv.Close() })
	base, err := hostipc.LoadClient(fg.dir)
	require.NoError(t, err)
	tok, err := base.MintAdmin()
	require.NoError(t, err)
	fg.client = base.WithToken(tok)
	fg.installSeams(t)
	return fg
}

func (fg *fakeGUI) installSeams(t *testing.T) {
	t.Helper()
	oldDetect := detectGUI
	oldEnsure := ensureGUIRunning
	oldLoad := loadHostClient
	oldCatalog := listChatCatalog
	oldConflict := checkEngineConflict
	oldNotify := notifyInterruptContext
	detectGUI = func(context.Context) (guiinstall.InstallInfo, error) {
		return guiinstall.InstallInfo{
			Installed: true, Running: true, PID: os.Getpid(), Source: "test", ExePath: "fabrik-gui",
		}, nil
	}
	ensureGUIRunning = func(_ context.Context, opts guiinstall.LaunchOptions) (*hostipc.Client, guiinstall.InstallInfo, error) {
		fg.mu.Lock()
		fg.launchOpts = append(fg.launchOpts, opts)
		fg.mu.Unlock()
		return fg.client, guiinstall.InstallInfo{
			Installed: true, Running: true, PID: os.Getpid(), ExePath: "fabrik-gui",
		}, nil
	}
	loadHostClient = func(dir string) (*hostipc.Client, error) {
		if strings.TrimSpace(dir) == "" {
			return hostipc.LoadClient(fg.dir)
		}
		return hostipc.LoadClient(dir)
	}
	listChatCatalog = func(context.Context, string) (canvasapi.CLIChatCatalog, error) {
		return canvasapi.CLIChatCatalog{
			DefaultProvider: "opencode",
			DefaultModel:    "m1",
			Providers: []canvasapi.CLIChatProviderOption{{
				ID: "opencode", Name: "OpenCode", Enabled: true, IsDefault: true, DefaultModel: "m1",
				Models: []canvasapi.CLIChatModelOption{
					{ID: "m1", Name: "Model One"},
					{ID: "m2", Name: "Model Two"},
				},
			}},
		}, nil
	}
	checkEngineConflict = func(string) error { return nil }
	t.Cleanup(func() {
		detectGUI = oldDetect
		ensureGUIRunning = oldEnsure
		loadHostClient = oldLoad
		listChatCatalog = oldCatalog
		checkEngineConflict = oldConflict
		notifyInterruptContext = oldNotify
	})
}

func installNoGUISeams(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	oldDetect := detectGUI
	oldEnsure := ensureGUIRunning
	oldConflict := checkEngineConflict
	detectGUI = func(context.Context) (guiinstall.InstallInfo, error) {
		return guiinstall.InstallInfo{}, guiinstall.ErrGUINotInstalled
	}
	ensureGUIRunning = func(context.Context, guiinstall.LaunchOptions) (*hostipc.Client, guiinstall.InstallInfo, error) {
		return nil, guiinstall.InstallInfo{}, guiinstall.ErrGUINotInstalled
	}
	checkEngineConflict = func(string) error { return nil }
	t.Cleanup(func() {
		detectGUI = oldDetect
		ensureGUIRunning = oldEnsure
		checkEngineConflict = oldConflict
	})
}

func (fg *fakeGUI) respondOr(
	req map[string]any,
	fn func(map[string]any) map[string]any,
	fallback map[string]any,
) (int, any) {
	if fn != nil {
		return http.StatusOK, fn(req)
	}
	return http.StatusOK, fallback
}

func defaultOpenResponse(req map[string]any) map[string]any {
	sid, _ := req["session_id"].(string)
	if strings.TrimSpace(sid) == "" {
		sid = testSessionID
	}
	draft, _ := req["draft"].(bool)
	return map[string]any{
		"ok": true, "session_id": sid, "board_id": "board-1", "project_id": "proj-1",
		"repo_path": req["repo_path"], "title": "Chat title",
		"provider": req["provider"], "model": req["model"], "agent": req["agent"],
		"worktree_path": "", "worktree_branch": "",
		"started": !draft, "queued": false, "draft": draft, "focused": false, "error": "",
	}
}

func defaultStatusResponse(req map[string]any) map[string]any {
	sid, _ := req["session_id"].(string)
	if strings.TrimSpace(sid) == "" {
		sid = testSessionID
	}
	return map[string]any{
		"ok": true,
		"session": map[string]any{
			"session_id": sid, "board_id": "board-1", "project_id": "proj-1",
			"repo_path": req["repo_path"], "title": "Fix tests",
			"provider": "opencode", "model": "m1", "agent": "builder",
			"status": "active", "active": true, "turn_id": "turn-1",
			"queued_count": 0, "queue_paused": false, "waiting_input": false,
			"worktree_branch": "", "created_at": "2026-12-14T10:00:00Z",
			"updated_at":        "2026-12-14T10:05:00Z",
			"last_message_role": "assistant", "last_message_preview": "Almost done",
			"pending_questions": []any{}, "pending_permissions": 0,
		},
		"error": "",
	}
}

func (fg *fakeGUI) handleOpen(_, _ string, _ bool, body []byte) (int, any) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.openReqs = append(fg.openReqs, req)
	fn := fg.openResponse
	fg.mu.Unlock()
	return fg.respondOr(req, fn, defaultOpenResponse(req))
}

func (fg *fakeGUI) handleList(_, _ string, _ bool, body []byte) (int, any) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.listReqs = append(fg.listReqs, req)
	fn := fg.listResponse
	fg.mu.Unlock()
	return fg.respondOr(req, fn, map[string]any{"ok": true, "sessions": []any{}, "error": ""})
}

func (fg *fakeGUI) handleStatus(_, _ string, _ bool, body []byte) (int, any) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.statusReqs = append(fg.statusReqs, req)
	fn := fg.statusResponse
	fg.mu.Unlock()
	return fg.respondOr(req, fn, defaultStatusResponse(req))
}

func (fg *fakeGUI) handleCancel(_, _ string, _ bool, body []byte) (int, any) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.cancelReqs = append(fg.cancelReqs, req)
	fn := fg.cancelResponse
	fg.mu.Unlock()
	return fg.respondOr(req, fn, map[string]any{
		"ok": true, "session_id": req["session_id"], "hard": req["hard"], "error": "",
	})
}

func (fg *fakeGUI) handleLogs(_, _ string, _ bool, body []byte) (int, any) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.logsReqs = append(fg.logsReqs, req)
	fn := fg.logsResponse
	fg.mu.Unlock()
	return fg.respondOr(req, fn, map[string]any{
		"ok": true, "session_id": req["session_id"], "messages": []any{}, "error": "",
	})
}

func (fg *fakeGUI) handleModels(_, _ string, _ bool, body []byte) (int, any) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.modelsReqs = append(fg.modelsReqs, req)
	fn := fg.modelsResponse
	fg.mu.Unlock()
	return fg.respondOr(req, fn, map[string]any{
		"ok": true, "default_provider": "opencode", "default_model": "m1",
		"providers": []any{}, "error": "",
	})
}

func defaultStreamHandler(w http.ResponseWriter, _ *http.Request, body []byte) {
	req := decodeJSONMap(body)
	sid, _ := req["session_id"].(string)
	if sid == "" {
		sid = testSessionID
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	flusher, _ := w.(http.Flusher)
	lines := []string{
		fmt.Sprintf(`{"type":"patch","session_id":%q,"turn_id":"turn-1","index":0,"event":{"kind":"text","reply":"hello "}}`, sid),
		fmt.Sprintf(`{"type":"patch","session_id":%q,"turn_id":"turn-1","index":1,"event":{"kind":"tool_start","tool":"bash"}}`, sid),
		fmt.Sprintf(`{"type":"patch","session_id":%q,"turn_id":"turn-1","index":2,"event":{"kind":"text","reply":"world"}}`, sid),
		fmt.Sprintf(`{"type":"done","session_id":%q,"turn_id":"turn-1","replies":["hello world"]}`, sid),
	}
	for _, line := range lines {
		fmt.Fprintln(w, line)
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func (fg *fakeGUI) handleStream(w http.ResponseWriter, r *http.Request, body []byte) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.streamReqs = append(fg.streamReqs, req)
	fn := fg.streamHandler
	fg.mu.Unlock()
	if fn != nil {
		fn(w, r, body)
		return
	}
	defaultStreamHandler(w, r, body)
}

func (fg *fakeGUI) handleWindow(_, _ string, _ bool, body []byte) (int, any) {
	req := decodeJSONMap(body)
	fg.mu.Lock()
	fg.windowReqs = append(fg.windowReqs, req)
	fn := fg.windowResponse
	fg.mu.Unlock()
	return fg.respondOr(req, fn, map[string]any{
		"ok": true, "visible": true, "focused": true, "background_mode": false,
		"version": "1.0.0", "pid": 4242, "error": "",
	})
}

func (fg *fakeGUI) lastOpenReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.openReqs, "expected a /v1/cli/chat/open request")
	return fg.openReqs[len(fg.openReqs)-1]
}

func (fg *fakeGUI) lastListReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.listReqs, "expected a /v1/cli/chat/list request")
	return fg.listReqs[len(fg.listReqs)-1]
}

func (fg *fakeGUI) lastStatusReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.statusReqs, "expected a /v1/cli/chat/status request")
	return fg.statusReqs[len(fg.statusReqs)-1]
}

func (fg *fakeGUI) lastCancelReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.cancelReqs, "expected a /v1/cli/chat/cancel request")
	return fg.cancelReqs[len(fg.cancelReqs)-1]
}

func (fg *fakeGUI) lastLogsReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.logsReqs, "expected a /v1/cli/chat/logs request")
	return fg.logsReqs[len(fg.logsReqs)-1]
}

func (fg *fakeGUI) lastModelsReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.modelsReqs, "expected a /v1/cli/chat/models request")
	return fg.modelsReqs[len(fg.modelsReqs)-1]
}

func (fg *fakeGUI) lastStreamReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.streamReqs, "expected a /v1/cli/chat/stream request")
	return fg.streamReqs[len(fg.streamReqs)-1]
}

func (fg *fakeGUI) lastWindowReq(t *testing.T) map[string]any {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.windowReqs, "expected a /v1/cli/gui/window request")
	return fg.windowReqs[len(fg.windowReqs)-1]
}

func (fg *fakeGUI) lastLaunchOpts(t *testing.T) guiinstall.LaunchOptions {
	t.Helper()
	fg.mu.Lock()
	defer fg.mu.Unlock()
	require.NotEmpty(t, fg.launchOpts, "expected a GUI launch")
	return fg.launchOpts[len(fg.launchOpts)-1]
}

func (fg *fakeGUI) openCount() int {
	fg.mu.Lock()
	defer fg.mu.Unlock()
	return len(fg.openReqs)
}

func (fg *fakeGUI) streamCount() int {
	fg.mu.Lock()
	defer fg.mu.Unlock()
	return len(fg.streamReqs)
}

func runPromptCmd(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	oldRepoDir := repoDirFlag
	repoDirFlag = ""
	defer func() { repoDirFlag = oldRepoDir }()
	cmd := newRootCmd()
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(args)
	err := cmd.Execute()
	return outBuf.String(), errBuf.String(), err
}

func requireUsageError(t *testing.T, err error, contains ...string) {
	t.Helper()
	require.Error(t, err)
	var u *clierr.UsageError
	require.True(t, errors.As(err, &u), "expected UsageError, got %T: %v", err, err)
	for _, c := range contains {
		assert.Contains(t, err.Error(), c)
	}
}

func chdirRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0o755))
	t.Chdir(repo)
	abs, err := filepath.Abs(repo)
	require.NoError(t, err)
	return filepath.Clean(abs)
}

func TestEditDistanceAndClosestSubcommand(t *testing.T) {
	assert.Equal(t, 0, editDistance("Issue", "issue"))
	assert.Equal(t, 1, editDistance("isssue", "issue"))
	assert.Equal(t, 2, editDistance("verison", "version")) //nolint:misspell // intentional typo fixture
	assert.Equal(t, 3, editDistance("kitten", "sitting"))

	root := newRootCmd()
	best, dist := closestSubcommand(root, "isssue")
	assert.Equal(t, "issue", best)
	assert.LessOrEqual(t, dist, 2)

	best, dist = closestSubcommand(root, "ISSSUE")
	assert.Equal(t, "issue", best)
	assert.Equal(t, 1, dist)

	best, dist = closestSubcommand(root, "chta")
	assert.Equal(t, "chat", best)
	assert.Equal(t, 2, dist)
}

func TestRootNoArgsHelpExitZero(t *testing.T) {
	out, _, err := runPromptCmd(t, "")
	require.NoError(t, err)
	assert.Contains(t, out, "Usage:")
	assert.Contains(t, out, "chat")
}

func TestPromptWithoutGUI(t *testing.T) {
	installNoGUISeams(t)
	t.Chdir(t.TempDir())

	_, _, err := runPromptCmd(t, "", "hello")
	requireUsageError(t, err,
		`unknown command "hello" for "fabrik"`,
		"Direct prompt mode requires the Fabrik Desktop GUI to be installed")

	_, _, err = runPromptCmd(t, "", "isssue")
	requireUsageError(t, err,
		`unknown command "isssue"`,
		`Did you mean "fabrik issue"?`,
		"Direct prompt mode requires the Fabrik Desktop GUI to be installed")

	for _, args := range [][]string{
		{"-d", "hello"},
		{"--draft", "idea"},
		{"-s", "sess-1", "hello"},
		{"-w", "hello"},
		{"--steer", "hello"},
		{"--cancel-on-interrupt", "hello"},
		{"--json", "hello"},
		{"--timeout", "5s", "hello"},
	} {
		_, _, err = runPromptCmd(t, "", args...)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "GUI chat requires the Fabrik Desktop GUI")
	}

	_, _, err = runPromptCmd(t, "", "chat", "hello")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "GUI chat requires the Fabrik Desktop GUI")
}

func TestRootPromptSendsOpen(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)

	out, _, err := runPromptCmd(t, "", "fix tests")
	require.NoError(t, err)
	req := fg.lastOpenReq(t)
	assert.Equal(t, repo, req["repo_path"])
	assert.Equal(t, "fix tests", req["prompt"])
	assert.Equal(t, false, req["background"])
	assert.Equal(t, false, req["draft"])
	assert.Contains(t, out, testSessionID)
	assert.False(t, fg.lastLaunchOpts(t).Background)

	out, _, err = runPromptCmd(t, "", "fix", "tests")
	require.NoError(t, err)
	req = fg.lastOpenReq(t)
	assert.Equal(t, "fix tests", req["prompt"])
	assert.Contains(t, out, testSessionID)
}

func TestRootTypoGuardWithGUI(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)

	_, _, err := runPromptCmd(t, "", "isssue")
	requireUsageError(t, err,
		`did you mean "issue"?`,
		"fabrik chat \"isssue\"",
		"fabrik -- isssue")
	assert.Equal(t, 0, fg.openCount())

	out, _, err := runPromptCmd(t, "", "--", "isssue")
	require.NoError(t, err)
	assert.Equal(t, "isssue", fg.lastOpenReq(t)["prompt"])
	assert.Contains(t, out, testSessionID)

	out, _, err = runPromptCmd(t, "", "chat", "isssue")
	require.NoError(t, err)
	assert.Equal(t, "isssue", fg.lastOpenReq(t)["prompt"])
	assert.Contains(t, out, testSessionID)
}

func TestRootPromptDetachedAliases(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)

	out, _, err := runPromptCmd(t, "", "-d", "audit")
	require.NoError(t, err)
	req := fg.lastOpenReq(t)
	assert.Equal(t, true, req["background"])
	assert.Equal(t, "audit", req["prompt"])
	assert.Contains(t, out, testSessionID)
	assert.True(t, fg.lastLaunchOpts(t).Background)

	for _, flag := range []string{"--detach", "--background", "--no-focus"} {
		_, _, err = runPromptCmd(t, "", flag, "audit")
		require.NoError(t, err, flag)
		assert.Equal(t, true, fg.lastOpenReq(t)["background"], flag)
	}
}

func TestRootPromptWaitAndFollowStream(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)

	out, errOut, err := runPromptCmd(t, "", "-w", "explain")
	require.NoError(t, err)
	assert.Contains(t, out, "hello world")
	assert.Contains(t, errOut, "tool: bash")
	streamReq := fg.lastStreamReq(t)
	assert.Equal(t, testSessionID, streamReq["session_id"])
	assert.Equal(t, false, streamReq["follow"])

	out, _, err = runPromptCmd(t, "", "--follow", "explain")
	require.NoError(t, err)
	assert.Contains(t, out, "hello world")
	assert.Equal(t, true, fg.lastStreamReq(t)["follow"])
}

func TestRootPromptDraftValidation(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)

	out, _, err := runPromptCmd(t, "", "--draft", "idea")
	require.NoError(t, err)
	req := fg.lastOpenReq(t)
	assert.Equal(t, true, req["draft"])
	assert.Equal(t, false, req["background"])
	assert.Contains(t, out, testSessionID)
	assert.Equal(t, 0, fg.streamCount())

	before := fg.openCount()
	for _, args := range [][]string{
		{"--draft", "-d", "idea"},
		{"--draft", "--background", "idea"},
		{"--draft", "--no-focus", "idea"},
		{"--draft", "-w", "idea"},
		{"--draft", "--follow", "idea"},
	} {
		_, _, err = runPromptCmd(t, "", args...)
		requireUsageError(t, err, "--draft")
	}
	assert.Equal(t, before, fg.openCount())
}

func TestRootPromptProviderModelAndFlags(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)

	_, _, err := runPromptCmd(t, "",
		"-p", "opencode", "-m", "opencode-go/deepseek-v4.1-flash#high", "hi")
	require.NoError(t, err)
	req := fg.lastOpenReq(t)
	assert.Equal(t, "opencode", req["provider"])
	assert.Equal(t, "opencode-go/deepseek-v4.1-flash#high", req["model"])
	assert.Equal(t, "hi", req["prompt"])

	_, _, err = runPromptCmd(t, "",
		"--steer", "-s", "sess-9", "-p", "p", "-m", "m", "--agent", "ag",
		"--thinking", "high", "--access", "tools", "--worktree", "--branch", "slug",
		"--title", "My title", "do it")
	require.NoError(t, err)
	req = fg.lastOpenReq(t)
	assert.Equal(t, "sess-9", req["session_id"])
	assert.Equal(t, true, req["steer"])
	assert.Equal(t, "p", req["provider"])
	assert.Equal(t, "m", req["model"])
	assert.Equal(t, "ag", req["agent"])
	assert.Equal(t, "high", req["thinking_level"])
	assert.Equal(t, "tools", req["access_mode"])
	assert.Equal(t, true, req["worktree"])
	assert.Equal(t, "slug", req["branch_slug"])
	assert.Equal(t, "My title", req["title"])
	assert.Equal(t, false, req["continue_last"])

	_, _, err = runPromptCmd(t, "", "--continue")
	require.NoError(t, err)
	req = fg.lastOpenReq(t)
	assert.Equal(t, true, req["continue_last"])
	assert.Equal(t, "", req["prompt"])

	_, _, err = runPromptCmd(t, "", "chat", "hello")
	require.NoError(t, err)
	assert.Equal(t, "hello", fg.lastOpenReq(t)["prompt"])
}

func TestRootPromptCwdFlag(t *testing.T) {
	fg := newFakeGUI(t)
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".git"), 0o755))
	sub := filepath.Join(root, "nested")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	t.Chdir(sub)
	absRoot, err := filepath.Abs(root)
	require.NoError(t, err)
	absSub, err := filepath.Abs(sub)
	require.NoError(t, err)

	_, _, err = runPromptCmd(t, "", "hi")
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(absRoot), fg.lastOpenReq(t)["repo_path"])

	_, _, err = runPromptCmd(t, "", "--cwd", "hi")
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(absSub), fg.lastOpenReq(t)["repo_path"])
}

func TestPromptStdinModes(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)

	_, _, err := runPromptCmd(t, "piped body", "--stdin", "extra")
	require.NoError(t, err)
	prompt, _ := fg.lastOpenReq(t)["prompt"].(string)
	assert.Contains(t, prompt, "extra")
	assert.Contains(t, prompt, "piped body")

	_, _, err = runPromptCmd(t, "from stdin", "-")
	require.NoError(t, err)
	assert.Equal(t, "from stdin", fg.lastOpenReq(t)["prompt"])

	_, _, err = runPromptCmd(t, "piped content", "summarize this")
	require.NoError(t, err)
	prompt, _ = fg.lastOpenReq(t)["prompt"].(string)
	assert.Contains(t, prompt, "summarize this")
	assert.Contains(t, prompt, "piped content")

	before := fg.openCount()
	out, _, err := runPromptCmd(t, "should not be read")
	require.NoError(t, err)
	assert.Contains(t, out, "Usage:")
	assert.Equal(t, before, fg.openCount())
}

func TestChatList(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)
	fg.listResponse = func(req map[string]any) map[string]any {
		return map[string]any{
			"ok": true,
			"sessions": []any{map[string]any{
				"session_id": "sess-1", "board_id": "board-1", "project_id": "proj-1",
				"repo_path": repo, "title": "Fix tests", "provider": "opencode", "model": "m1",
				"agent": "", "status": "active", "active": true, "turn_id": "turn-1",
				"queued_count": 2, "queue_paused": false, "waiting_input": false,
				"worktree_branch": "",
				"created_at":      "2026-12-14T10:00:00Z",
				"updated_at":      time.Now().UTC().Format(time.RFC3339),
			}},
			"error": "",
		}
	}

	out, _, err := runPromptCmd(t, "", "chat", "list", "--all", "--active", "--limit", "5")
	require.NoError(t, err)
	req := fg.lastListReq(t)
	assert.Equal(t, repo, req["repo_path"])
	assert.Equal(t, true, req["all"])
	assert.Equal(t, true, req["active_only"])
	assert.Equal(t, float64(5), req["limit"])
	assert.Contains(t, out, "SESSION")
	assert.Contains(t, out, "STATUS")
	assert.Contains(t, out, "PROVIDER/MODEL")
	assert.Contains(t, out, "AGE")
	assert.Contains(t, out, "TITLE")
	assert.Contains(t, out, "sess-1")
	assert.Contains(t, out, "opencode/m1")
	assert.Contains(t, out, "Fix tests")
	assert.Contains(t, out, "2 queued")

	out, _, err = runPromptCmd(t, "", "chat", "list", "--json")
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &decoded))
	assert.Equal(t, true, decoded["ok"])
	sessions, ok := decoded["sessions"].([]any)
	require.True(t, ok)
	require.Len(t, sessions, 1)
	first := sessions[0].(map[string]any)
	assert.Equal(t, "sess-1", first["session_id"])
}

func TestChatStatus(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)
	fg.statusResponse = func(req map[string]any) map[string]any {
		resp := defaultStatusResponse(req)
		sess := resp["session"].(map[string]any)
		sess["last_message_preview"] = "Almost done"
		sess["pending_questions"] = []any{map[string]any{"id": "q1"}}
		sess["pending_permissions"] = 0
		return resp
	}

	out, _, err := runPromptCmd(t, "", "chat", "status", "sess-1")
	require.NoError(t, err)
	req := fg.lastStatusReq(t)
	assert.Equal(t, "sess-1", req["session_id"])
	assert.Equal(t, repo, req["repo_path"])
	assert.Contains(t, out, "Session: sess-1")
	assert.Contains(t, out, "Status: active")
	assert.Contains(t, out, "Provider/Model: opencode/m1")
	assert.Contains(t, out, "Last assistant: Almost done")
	assert.Contains(t, out, "Pending questions: 1")
	assert.Contains(t, out, "Pending permissions: 0")

	out, _, err = runPromptCmd(t, "", "chat", "status", "sess-1", "--json")
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &decoded))
	assert.Equal(t, true, decoded["ok"])
	sess, ok := decoded["session"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "sess-1", sess["session_id"])
	assert.Equal(t, "Almost done", sess["last_message_preview"])
	assert.Equal(t, "active", sess["status"])
}

func TestChatOpenAndAliases(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)

	out, _, err := runPromptCmd(t, "", "chat", "open", "sess-1")
	require.NoError(t, err)
	req := fg.lastOpenReq(t)
	assert.Equal(t, "sess-1", req["session_id"])
	assert.Equal(t, false, req["continue_last"])
	assert.Equal(t, repo, req["repo_path"])
	assert.Contains(t, out, "sess-1")
	assert.False(t, fg.lastLaunchOpts(t).Background)

	_, _, err = runPromptCmd(t, "", "chat", "open")
	require.NoError(t, err)
	req = fg.lastOpenReq(t)
	assert.Equal(t, "", req["session_id"])
	assert.Equal(t, true, req["continue_last"])

	_, _, err = runPromptCmd(t, "", "chat", "show", "sess-2")
	require.NoError(t, err)
	assert.Equal(t, "sess-2", fg.lastOpenReq(t)["session_id"])

	fg.openResponse = func(map[string]any) map[string]any {
		return map[string]any{"ok": false, "error": "no sessions yet"}
	}
	out, _, err = runPromptCmd(t, "", "chat", "open")
	require.NoError(t, err)
	assert.Contains(t, out, "Focused Fabrik GUI")
	winReq := fg.lastWindowReq(t)
	assert.Equal(t, "focus", winReq["action"])
	assert.Equal(t, repo, winReq["repo_path"])
}

func TestChatAttachResolvesLatestSessionWithoutID(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)
	fg.listResponse = func(req map[string]any) map[string]any {
		return map[string]any{
			"ok": true,
			"sessions": []any{map[string]any{
				"session_id": "sess-latest", "board_id": "board-1", "project_id": "proj-1",
				"repo_path": repo, "title": "Latest", "status": "active", "active": true,
			}},
			"error": "",
		}
	}

	out, _, err := runPromptCmd(t, "", "chat", "attach")
	require.NoError(t, err)
	listReq := fg.lastListReq(t)
	assert.Equal(t, repo, listReq["repo_path"])
	streamReq := fg.lastStreamReq(t)
	assert.Equal(t, "sess-latest", streamReq["session_id"])
	assert.Equal(t, true, streamReq["follow"])
	assert.Contains(t, out, "hello world")
}

func TestChatAttachWithoutSessionErrorsWhenNoneExist(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)

	_, _, err := runPromptCmd(t, "", "chat", "attach")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no chat sessions found")
	assert.Equal(t, repo, fg.lastListReq(t)["repo_path"])
	assert.Equal(t, 0, fg.streamCount())
}

func TestChatAttachAndAliases(t *testing.T) {
	fg := newFakeGUI(t)
	for _, use := range []string{"attach", "tail", "watch"} {
		out, errOut, err := runPromptCmd(t, "", "chat", use, "sess-7")
		require.NoError(t, err, use)
		assert.Contains(t, out, "hello world", use)
		assert.Contains(t, errOut, "tool: bash", use)
		streamReq := fg.lastStreamReq(t)
		assert.Equal(t, "sess-7", streamReq["session_id"], use)
		assert.Equal(t, true, streamReq["follow"], use)
	}
}

func TestChatStreamRendersDoneRepliesForFastTurn(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)
	fg.streamHandler = func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		fmt.Fprintln(w, `{"type":"done","session_id":"sess-1","replies":["fast reply"]}`)
		fmt.Fprintln(w, `{"type":"patch","session_id":"sess-1","event":{"kind":"text","reply":"second turn"}}`)
		fmt.Fprintln(w, `{"type":"done","session_id":"sess-1","replies":["second turn"]}`)
	}

	out, _, err := runPromptCmd(t, "", "chat", "attach", "sess-1")
	require.NoError(t, err)
	assert.Equal(t, true, fg.lastStreamReq(t)["follow"])
	assert.Contains(t, out, "fast reply")
	assert.Contains(t, out, "second turn")
	assert.Equal(t, 1, fg.streamCount())

	out, _, err = runPromptCmd(t, "", "chat", "reply", "sess-1", "follow-up", "--wait")
	require.NoError(t, err)
	assert.Equal(t, false, fg.lastStreamReq(t)["follow"])
	assert.Contains(t, out, "fast reply")
	assert.NotContains(t, out, "second turn")
	assert.Equal(t, 2, fg.streamCount())
}

func TestStreamRendererEvents(t *testing.T) {
	fg := newFakeGUI(t)
	fg.streamHandler = func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		lines := []string{
			`{"type":"patch","session_id":"sess-1","event":{"kind":"delta","delta":"chunk"}}`,
			`{"type":"patch","session_id":"sess-1","event":{"kind":"thinking","detail":"pondering"}}`,
			`{"type":"patch","session_id":"sess-1","event":{"kind":"question","question":{"id":"q1"}}}`,
			`{"type":"patch","session_id":"sess-1","event":{"kind":"permission","permission":{"id":"p1"}}}`,
			`{"type":"status","session_id":"sess-1"}`,
			`{"type":"done","session_id":"sess-1","replies":[]}`,
		}
		for _, line := range lines {
			fmt.Fprintln(w, line)
		}
	}
	out, errOut, err := runPromptCmd(t, "", "chat", "attach", "sess-1")
	require.NoError(t, err)
	assert.Contains(t, out, "chunk")
	assert.Contains(t, errOut, "thinking: pondering")
	notices := strings.Count(errOut, "Action required in GUI: run 'fabrik chat open sess-1'")
	assert.Equal(t, 1, notices)

	fg.streamHandler = func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		fmt.Fprintln(w, `{"type":"error","session_id":"sess-1","error":"turn failed"}`)
	}
	_, _, err = runPromptCmd(t, "", "chat", "attach", "sess-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "turn failed")
}

func TestChatLogs(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)
	fg.logsResponse = func(req map[string]any) map[string]any {
		return map[string]any{
			"ok": true, "session_id": req["session_id"],
			"messages": []any{
				map[string]any{"id": "m1", "role": "user", "body": "hello", "created_at": "2026-12-14T10:00:00Z"},
				map[string]any{"id": "m2", "role": "assistant", "body": "hi there", "created_at": "2026-12-14T10:00:05Z"},
			},
			"error": "",
		}
	}
	out, _, err := runPromptCmd(t, "", "chat", "logs", "sess-1", "--limit", "10")
	require.NoError(t, err)
	req := fg.lastLogsReq(t)
	assert.Equal(t, "sess-1", req["session_id"])
	assert.Equal(t, repo, req["repo_path"])
	assert.Equal(t, float64(10), req["limit"])
	assert.Contains(t, out, "[user] hello")
	assert.Contains(t, out, "[assistant] hi there")

	out, _, err = runPromptCmd(t, "", "chat", "logs", "sess-1", "--json")
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &decoded))
	msgs, ok := decoded["messages"].([]any)
	require.True(t, ok)
	assert.Len(t, msgs, 2)
}

func TestChatReply(t *testing.T) {
	fg := newFakeGUI(t)
	chdirRepo(t)

	out, outErr, err := runPromptCmd(t, "", "chat", "reply", "sess-1", "keep", "going", "--steer", "--wait")
	require.NoError(t, err)
	req := fg.lastOpenReq(t)
	assert.Equal(t, "sess-1", req["session_id"])
	assert.Equal(t, "keep going", req["prompt"])
	assert.Equal(t, true, req["steer"])
	assert.Equal(t, false, req["background"])
	assert.Contains(t, out, "sess-1")
	assert.Contains(t, out, "hello world")
	assert.Contains(t, outErr, "tool: bash")
	assert.Equal(t, "sess-1", fg.lastStreamReq(t)["session_id"])

	before := fg.streamCount()
	_, _, err = runPromptCmd(t, "", "chat", "reply", "sess-1", "next", "--detach")
	require.NoError(t, err)
	req = fg.lastOpenReq(t)
	assert.Equal(t, true, req["background"])
	assert.Equal(t, false, req["steer"])
	assert.Equal(t, before, fg.streamCount())

	_, _, err = runPromptCmd(t, "", "chat", "reply", "sess-1")
	requireUsageError(t, err, "fabrik chat reply <session-id> <message...>")
	_, _, err = runPromptCmd(t, "", "chat", "reply")
	requireUsageError(t, err, "fabrik chat reply <session-id> <message...>")
}

func TestChatCancel(t *testing.T) {
	fg := newFakeGUI(t)

	out, _, err := runPromptCmd(t, "", "chat", "cancel", "sess-1", "--hard")
	require.NoError(t, err)
	req := fg.lastCancelReq(t)
	assert.Equal(t, "sess-1", req["session_id"])
	assert.Equal(t, true, req["hard"])
	assert.Contains(t, out, "Cancelled session sess-1 (hard)")

	out, _, err = runPromptCmd(t, "", "chat", "cancel", "sess-1", "--json")
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &decoded))
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, false, decoded["hard"])

	_, _, err = runPromptCmd(t, "", "chat", "cancel")
	requireUsageError(t, err, "fabrik chat cancel <session-id>")
}

func TestChatModels(t *testing.T) {
	fg := newFakeGUI(t)
	fg.modelsResponse = func(map[string]any) map[string]any {
		return map[string]any{
			"ok": true, "default_provider": "opencode", "default_model": "m1",
			"providers": []any{map[string]any{
				"id": "opencode", "name": "OpenCode", "enabled": true, "is_default": true,
				"default_model": "m1",
				"models": []any{
					map[string]any{"id": "m1", "name": "Model One"},
					map[string]any{"id": "m2", "name": "Model Two"},
				},
			}},
			"error": "",
		}
	}
	out, _, err := runPromptCmd(t, "", "chat", "models")
	require.NoError(t, err)
	assert.Equal(t, "", fg.lastModelsReq(t)["provider"])
	assert.Contains(t, out, "Default provider: opencode")
	assert.Contains(t, out, "Default model: m1")
	assert.Contains(t, out, "* opencode")
	assert.Contains(t, out, "* m1")
	assert.Contains(t, out, "m2")

	_, _, err = runPromptCmd(t, "", "chat", "models", "--provider", "opencode")
	require.NoError(t, err)
	assert.Equal(t, "opencode", fg.lastModelsReq(t)["provider"])

	out, _, err = runPromptCmd(t, "", "chat", "models", "--json")
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &decoded))
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, "opencode", decoded["default_provider"])
	assert.Equal(t, "m1", decoded["default_model"])
}

func TestChatModelsFallbackCatalog(t *testing.T) {
	_ = newFakeGUI(t)
	loadHostClient = func(string) (*hostipc.Client, error) {
		return nil, errors.New("GUI not running")
	}
	out, _, err := runPromptCmd(t, "", "chat", "models")
	require.NoError(t, err)
	assert.Contains(t, out, "* opencode")
	assert.Contains(t, out, "* m1")
	assert.Contains(t, out, "m2")
}

func TestChatAttachInterruptDetaches(t *testing.T) {
	fg := newFakeGUI(t)
	started := make(chan struct{})
	var once sync.Once
	fg.streamHandler = func(w http.ResponseWriter, r *http.Request, _ []byte) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, _ := w.(http.Flusher)
		fmt.Fprintln(w, `{"type":"patch","session_id":"sess-1","event":{"kind":"text","reply":"partial"}}`)
		if flusher != nil {
			flusher.Flush()
		}
		once.Do(func() { close(started) })
		<-r.Context().Done()
	}
	oldNotify := notifyInterruptContext
	cancelCh := make(chan context.CancelFunc, 1)
	notifyInterruptContext = func(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		cancelCh <- cancel
		return ctx, cancel
	}
	t.Cleanup(func() { notifyInterruptContext = oldNotify })

	done := make(chan struct {
		out, errOut string
		err         error
	}, 1)
	go func() {
		cmd := newRootCmd()
		var outBuf, errBuf bytes.Buffer
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)
		cmd.SetIn(strings.NewReader(""))
		cmd.SetArgs([]string{"chat", "attach", "sess-1"})
		err := cmd.Execute()
		done <- struct {
			out, errOut string
			err         error
		}{outBuf.String(), errBuf.String(), err}
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not start")
	}
	cancel := <-cancelCh
	cancel()
	res := <-done
	require.NoError(t, res.err)
	assert.Equal(t, "sess-1", fg.lastStreamReq(t)["session_id"])
	assert.Contains(t, res.errOut,
		"Detached (session sess-1 continues in GUI). Attach: fabrik chat attach sess-1 | Cancel: fabrik chat cancel sess-1")
}

func TestChatAttachInterruptCancelsWhenRequested(t *testing.T) {
	fg := newFakeGUI(t)
	started := make(chan struct{})
	var once sync.Once
	fg.streamHandler = func(_ http.ResponseWriter, r *http.Request, _ []byte) {
		once.Do(func() { close(started) })
		<-r.Context().Done()
	}
	cancelCalled := make(chan map[string]any, 1)
	fg.cancelResponse = func(req map[string]any) map[string]any {
		cancelCalled <- req
		return map[string]any{"ok": true, "session_id": req["session_id"], "hard": req["hard"], "error": ""}
	}
	oldNotify := notifyInterruptContext
	cancelCh := make(chan context.CancelFunc, 1)
	notifyInterruptContext = func(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		cancelCh <- cancel
		return ctx, cancel
	}
	t.Cleanup(func() { notifyInterruptContext = oldNotify })

	done := make(chan error, 1)
	go func() {
		cmd := newRootCmd()
		var outBuf, errBuf bytes.Buffer
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)
		cmd.SetIn(strings.NewReader(""))
		cmd.SetArgs([]string{"chat", "attach", "sess-2", "--cancel-on-interrupt"})
		done <- cmd.Execute()
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not start")
	}
	cancel := <-cancelCh
	cancel()
	err := <-done
	require.NoError(t, err)
	select {
	case req := <-cancelCalled:
		assert.Equal(t, "sess-2", req["session_id"])
		assert.Equal(t, false, req["hard"])
	case <-time.After(5 * time.Second):
		t.Fatal("cancel endpoint was not called")
	}
}

func TestGUICommands(t *testing.T) {
	fg := newFakeGUI(t)
	repo := chdirRepo(t)

	out, _, err := runPromptCmd(t, "", "gui", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "GUI: installed")
	assert.Contains(t, out, "Running: yes")
	assert.Contains(t, out, fmt.Sprintf("pid %d", os.Getpid()))

	out, _, err = runPromptCmd(t, "", "gui", "status", "--json")
	require.NoError(t, err)
	var status map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &status))
	assert.Equal(t, true, status["installed"])
	assert.Equal(t, true, status["running"])
	assert.Equal(t, true, status["health_ok"])

	out, _, err = runPromptCmd(t, "", "gui", "open")
	require.NoError(t, err)
	assert.False(t, fg.lastLaunchOpts(t).Background)
	assert.Contains(t, out, "Focused Fabrik GUI")
	winReq := fg.lastWindowReq(t)
	assert.Equal(t, "focus", winReq["action"])
	assert.Equal(t, repo, winReq["repo_path"])

	out, _, err = runPromptCmd(t, "", "gui", "start", "--background", "--timeout", "3s")
	require.NoError(t, err)
	opts := fg.lastLaunchOpts(t)
	assert.True(t, opts.Background)
	assert.Equal(t, 3*time.Second, opts.Timeout)
	assert.Contains(t, out, "started in background")
}

func TestGUIStatusNotInstalled(t *testing.T) {
	installNoGUISeams(t)
	oldLoad := loadHostClient
	loadHostClient = func(string) (*hostipc.Client, error) { return nil, errors.New("no host") }
	t.Cleanup(func() { loadHostClient = oldLoad })

	out, _, err := runPromptCmd(t, "", "gui", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "GUI: not installed")
	assert.Contains(t, out, "Running: no")

	out, _, err = runPromptCmd(t, "", "gui", "status", "--json")
	require.NoError(t, err)
	var status map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &status))
	assert.Equal(t, false, status["installed"])
	assert.Equal(t, false, status["running"])
}

func TestHasExplicitChatFlagCoversAllPromptFlags(t *testing.T) {
	values := map[string]string{
		"steer":               "true",
		"cancel-on-interrupt": "true",
		"json":                "true",
		"timeout":             "1s",
	}
	for _, name := range []string{
		"detach", "background", "no-focus", "wait", "follow", "draft",
		"session", "continue", "provider", "model", "agent", "thinking",
		"access", "worktree", "branch", "title", "cwd", "stdin",
		"steer", "cancel-on-interrupt", "json", "timeout",
	} {
		cmd := newRootCmd()
		value := values[name]
		if value == "" {
			if f := cmd.Flags().Lookup(name); f != nil && f.NoOptDefVal != "" {
				value = f.NoOptDefVal
			} else {
				value = "x"
			}
		}
		require.NoError(t, cmd.Flags().Set(name, value), name)
		opts := &chatPromptOptions{}
		assert.True(t, opts.hasExplicitChatFlag(cmd), "flag %s must count as an explicit chat flag", name)
	}
	assert.False(t, (&chatPromptOptions{}).hasExplicitChatFlag(nil))
	assert.False(t, (&chatPromptOptions{}).hasExplicitChatFlag(newRootCmd()))
}

func TestResolveTargetProjectDir(t *testing.T) {
	oldRepoDir := repoDirFlag
	repoDirFlag = ""
	t.Cleanup(func() { repoDirFlag = oldRepoDir })

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".git"), 0o755))
	sub := filepath.Join(root, "a", "b")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	t.Chdir(sub)
	absRoot, err := filepath.Abs(root)
	require.NoError(t, err)
	absSub, err := filepath.Abs(sub)
	require.NoError(t, err)

	got, err := resolveTargetProjectDir(false)
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(absRoot), got)

	got, err = resolveTargetProjectDir(true)
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(absSub), got)

	withStore := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(withStore, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(withStore, ".fabrik", "issues.db"), nil, 0o600))
	storeSub := filepath.Join(withStore, "nested")
	require.NoError(t, os.MkdirAll(storeSub, 0o755))
	t.Chdir(storeSub)
	absStore, err := filepath.Abs(withStore)
	require.NoError(t, err)
	got, err = resolveTargetProjectDir(false)
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(absStore), got)
}

func TestRenderChatStreamLineFollowResetsBetweenTurns(t *testing.T) {
	var out strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&out)

	wroteText := true
	endsNewline := false
	notified := true

	done, err := renderChatStreamLine(cmd, "cas-1", &cliChatStreamLine{Type: "done"}, true, &wroteText, &endsNewline, &notified)
	require.NoError(t, err)
	assert.False(t, done)
	assert.False(t, wroteText)
	assert.True(t, endsNewline)
	assert.False(t, notified)
	assert.Equal(t, "\n", out.String())

	done, err = renderChatStreamLine(cmd, "cas-1", &cliChatStreamLine{Type: "done", Replies: []string{"turn two"}}, true, &wroteText, &endsNewline, &notified)
	require.NoError(t, err)
	assert.False(t, done)
	assert.Equal(t, "\nturn two\n", out.String())
}
