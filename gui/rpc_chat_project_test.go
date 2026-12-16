package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

func TestChatEnsureProjectBoardAndListProjectSessions(t *testing.T) {
	useTempCanvasDir(t)
	chat := &ChatService{ctx: context.Background()}

	repo := t.TempDir()
	board, err := chat.EnsureProjectBoard(repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoard: %v", err)
	}
	if board == nil || board.ID == "" || board.ProjectID == "" {
		t.Fatalf("EnsureProjectBoard = %+v, want board with id and project id", board)
	}
	if board.Title != "Main" {
		t.Fatalf("EnsureProjectBoard title = %q, want Main", board.Title)
	}
	again, err := chat.EnsureProjectBoard(repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoard second call: %v", err)
	}
	if again.ID != board.ID || again.ProjectID != board.ProjectID {
		t.Fatalf("EnsureProjectBoard not idempotent: %s/%s vs %s/%s", again.ID, again.ProjectID, board.ID, board.ProjectID)
	}
	if _, err := chat.EnsureProjectBoard(""); err == nil {
		t.Fatal("EnsureProjectBoard(\"\") should fail")
	}

	secondBoard, err := canvasapi.CreateBoard(board.ProjectID, "Second")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	older, err := canvasapi.StartChat(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("StartChat older: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	newer, err := canvasapi.StartChat(secondBoard.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("StartChat newer: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	archived, err := canvasapi.StartChat(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("StartChat archived: %v", err)
	}
	if _, err := canvasapi.ArchiveChat(archived.ID, true); err != nil {
		t.Fatalf("ArchiveChat: %v", err)
	}

	// A session in another repository must never appear in this repo's list.
	otherRepo := t.TempDir()
	otherBoard, err := chat.EnsureProjectBoard(otherRepo)
	if err != nil {
		t.Fatalf("EnsureProjectBoard other: %v", err)
	}
	if _, err := canvasapi.StartChat(otherBoard.ID, "opencode", "fake-default", "[]"); err != nil {
		t.Fatalf("StartChat other: %v", err)
	}

	sessions, err := chat.ListProjectSessions(repo)
	if err != nil {
		t.Fatalf("ListProjectSessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("ListProjectSessions returned %d sessions, want 2 (newer + older, no archived/other repo)", len(sessions))
	}
	if sessions[0].ID != newer.ID || sessions[1].ID != older.ID {
		t.Fatalf("ListProjectSessions order = [%s, %s], want newest first [%s, %s]",
			sessions[0].ID, sessions[1].ID, newer.ID, older.ID)
	}

	// A trailing separator or symlink-normalized spelling still matches the project.
	slashed, err := chat.ListProjectSessions(repo + string(filepath.Separator))
	if err != nil {
		t.Fatalf("ListProjectSessions with trailing separator: %v", err)
	}
	if len(slashed) != 2 {
		t.Fatalf("ListProjectSessions with trailing separator returned %d sessions, want 2", len(slashed))
	}

	// An empty repo path or a directory with no project returns an empty non-nil slice.
	empty := []canvasapi.ACPSession{}
	for _, input := range []string{"", t.TempDir()} {
		got, lerr := chat.ListProjectSessions(input)
		if lerr != nil {
			t.Fatalf("ListProjectSessions(%q): %v", input, lerr)
		}
		if got == nil || !reflect.DeepEqual(got, empty) {
			t.Fatalf("ListProjectSessions(%q) = %#v, want empty non-nil slice", input, got)
		}
	}
}

func TestChatProjectRPCsRemoteAccessMetadata(t *testing.T) {
	d := remoteserver.NewDispatcher(map[string]any{"ChatService": &ChatService{}}, nil)
	for _, method := range []string{"ChatService.EnsureProjectBoard", "ChatService.ListProjectSessions"} {
		if !d.Has(method) {
			t.Fatalf("%s is not dispatchable", method)
		}
	}
	cases := map[string]remoteserver.MethodAccess{
		"ChatService.EnsureProjectBoard": {
			Cap:       remoteserver.CapChat,
			Scope:     remoteserver.ScopeResource,
			Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}},
		},
		"ChatService.ListProjectSessions": {
			Cap:       remoteserver.CapView,
			Scope:     remoteserver.ScopeResource,
			Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}},
		},
	}
	for method, want := range cases {
		got, ok := remoteAccess[method]
		if !ok {
			t.Fatalf("%s has no remoteAccess entry", method)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s remoteAccess = %+v, want %+v", method, got, want)
		}
	}
}

func TestChatProjectRPCsRemoteAuthorizationE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping remote end-to-end test in short mode")
	}
	approver := &e2eApprover{}
	host := startE2EHost(t, approver)
	repo := filepath.Join(host.root, "mobile-project")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}

	// Work device: can ensure the project board and list sessions.
	owner := pairE2ESession(t, host.srv, host.root)
	raw, err := invokeE2E(t, owner.conn, "ChatService.EnsureProjectBoard", repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoard via RPC: %v", err)
	}
	var board struct {
		ID        string `json:"id"`
		ProjectID string `json:"project_id"`
		Title     string `json:"title"`
	}
	if err := json.Unmarshal(raw, &board); err != nil || board.ID == "" || board.ProjectID == "" || board.Title != "Main" {
		t.Fatalf("EnsureProjectBoard result %s: %v", raw, err)
	}
	raw, err = invokeE2E(t, owner.conn, "ChatService.EnsureProjectBoard", repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoard idempotent via RPC: %v", err)
	}
	var again struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &again); err != nil || again.ID != board.ID {
		t.Fatalf("EnsureProjectBoard second result %s: %v, want board %s", raw, err, board.ID)
	}

	sessID := startChatE2E(t, owner.conn, board.ID)
	raw, err = invokeE2E(t, owner.conn, "ChatService.ListProjectSessions", repo)
	if err != nil {
		t.Fatalf("ListProjectSessions via RPC: %v", err)
	}
	var sessions []canvasapi.ACPSession
	if err := json.Unmarshal(raw, &sessions); err != nil || len(sessions) != 1 || sessions[0].ID != sessID {
		t.Fatalf("ListProjectSessions result %s: %v, want session %s", raw, err, sessID)
	}

	// View device: can list sessions in the shared root, but cannot ensure a board
	// (chat capability), cannot escape the root, and an empty repo path is denied.
	viewPerms, err := remoteserver.PresetPermissions("view")
	if err != nil {
		t.Fatalf("PresetPermissions(view): %v", err)
	}
	approver.bind(host.srv, viewPerms)
	env, token := approveDeviceE2E(t, host.srv, approver)
	rec := &e2eRecorder{}
	guest := dialE2E(t, env, token, rec)
	waitConnectedE2E(t, guest)

	raw, err = invokeE2E(t, guest, "ChatService.ListProjectSessions", repo)
	if err != nil {
		t.Fatalf("view ListProjectSessions inside root: %v", err)
	}
	if !strings.Contains(string(raw), sessID) {
		t.Fatalf("view ListProjectSessions result %s does not include session %s", raw, sessID)
	}
	if _, err := invokeE2E(t, guest, "ChatService.EnsureProjectBoard", repo); err == nil ||
		!strings.Contains(err.Error(), "permission_denied: capability chat") {
		t.Fatalf("view EnsureProjectBoard error = %v, want permission_denied: capability chat", err)
	}
	outside := t.TempDir()
	if _, err := invokeE2E(t, guest, "ChatService.ListProjectSessions", outside); err == nil ||
		!strings.Contains(err.Error(), "permission_denied: project not permitted") {
		t.Fatalf("ListProjectSessions(outside root) error = %v, want permission_denied: project not permitted", err)
	}
	if _, err := invokeE2E(t, guest, "ChatService.ListProjectSessions", ""); err == nil ||
		!strings.Contains(err.Error(), "permission_denied: project <none>") {
		t.Fatalf("ListProjectSessions(empty repo) error = %v, want permission_denied: project <none>", err)
	}
}

// chatPatchEventFixture decodes one canonical patch event payload through the real
// CanvasPatchEvent type, so nested question/permission/todo shapes are checked by Go.
func chatPatchEventFixture(t *testing.T, raw string) CanvasPatchEvent {
	t.Helper()
	var ev CanvasPatchEvent
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("decode patch event fixture %s: %v", raw, err)
	}
	return ev
}

func buildChatEventsFixture(t *testing.T) any {
	t.Helper()
	patch := func(kind string, ev CanvasPatchEvent, index int) json.RawMessage {
		raw, err := json.Marshal(CanvasChatPatchEvent{
			SessionID: "sess-1",
			TurnID:    "turn-1",
			BoardID:   "board-1",
			RepoPath:  "/home/user/fabrik",
			Title:     "Fix login",
			Event:     ev,
			Index:     index,
		})
		if err != nil {
			t.Fatalf("marshal %s patch fixture: %v", kind, err)
		}
		return raw
	}
	patchVariants := struct {
		Text       json.RawMessage `json:"text"`
		Thinking   json.RawMessage `json:"thinking"`
		ToolStart  json.RawMessage `json:"tool_start"`
		ToolEnd    json.RawMessage `json:"tool_end"`
		Permission json.RawMessage `json:"permission"`
		Question   json.RawMessage `json:"question"`
		Todos      json.RawMessage `json:"todos"`
		Error      json.RawMessage `json:"error"`
	}{
		Text:       patch("text", chatPatchEventFixture(t, `{"kind":"text","reply":"Hello from the agent"}`), 0),
		Thinking:   patch("thinking", chatPatchEventFixture(t, `{"kind":"thinking","reply":"Inspecting the project files"}`), 1),
		ToolStart:  patch("tool_start", chatPatchEventFixture(t, `{"kind":"tool_start","task_id":"tool-1","tool":"read","tool_kind":"read","title":"Read README.md","status":"running","locations":[{"path":"README.md","start_line":1,"end_line":20}]}`), 2),
		ToolEnd:    patch("tool_end", chatPatchEventFixture(t, `{"kind":"tool_end","task_id":"tool-1","tool":"read","tool_kind":"read","title":"Read README.md","status":"completed","duration_ms":42,"edit":{"path":"README.md","operation":"update","diff":"@@ -1 +1 @@\n-old\n+new","adds":1,"dels":1}}`), 3),
		Permission: patch("permission", chatPatchEventFixture(t, `{"kind":"permission","task_id":"perm-1","title":"Allow command?","status":"pending","permission":{"id":"perm-1","session_id":"sess-1","action":"execute","command":"go test ./...","resources":["main.go"],"message":"Run the test suite?"}}`), 4),
		Question:   patch("question", chatPatchEventFixture(t, `{"kind":"question","task_id":"q-1","title":"Choose environment","status":"pending","question":{"id":"q-1","session_id":"sess-1","title":"Where should I deploy?","fields":[{"key":"env","title":"Environment","type":"select","options":[{"value":"staging","label":"Staging"},{"value":"prod","label":"Production"}],"required":true}]}}`), 5),
		Todos:      patch("todos", chatPatchEventFixture(t, `{"kind":"todos","todos":[{"id":"t1","content":"Add mobile endpoint","active_form":"Adding mobile endpoint","status":"in_progress"},{"id":"t2","content":"Run tests","status":"pending"}]}`), 6),
		Error:      patch("error", chatPatchEventFixture(t, `{"kind":"error","title":"Provider failed","detail":"upstream timeout","status":"failed"}`), 7),
	}

	doc := struct {
		ProtocolVersion int `json:"protocol_version"`
		Events          struct {
			CanvasChatPatch struct {
				Text       json.RawMessage `json:"text"`
				Thinking   json.RawMessage `json:"thinking"`
				ToolStart  json.RawMessage `json:"tool_start"`
				ToolEnd    json.RawMessage `json:"tool_end"`
				Permission json.RawMessage `json:"permission"`
				Question   json.RawMessage `json:"question"`
				Todos      json.RawMessage `json:"todos"`
				Error      json.RawMessage `json:"error"`
			} `json:"canvas-chat-patch"`
			CanvasChatDone           CanvasChatDoneEvent           `json:"canvas-chat-done"`
			CanvasChatError          CanvasChatErrorEvent          `json:"canvas-chat-error"`
			CanvasChatQueue          CanvasChatQueueEvent          `json:"canvas-chat-queue"`
			CanvasChatSessionCreated CanvasChatSessionCreatedEvent `json:"canvas-chat-session-created"`
			CanvasChatHistoryChanged CanvasChatHistoryChangedEvent `json:"canvas-chat-history-changed"`
			ActiveChatTurn           canvasapi.ActiveChatTurn      `json:"active_chat_turn"`
			ChatMessage              canvasapi.ChatMessage         `json:"chat_message"`
		} `json:"events"`
	}{
		ProtocolVersion: 1,
	}
	doc.Events.CanvasChatPatch.Text = patchVariants.Text
	doc.Events.CanvasChatPatch.Thinking = patchVariants.Thinking
	doc.Events.CanvasChatPatch.ToolStart = patchVariants.ToolStart
	doc.Events.CanvasChatPatch.ToolEnd = patchVariants.ToolEnd
	doc.Events.CanvasChatPatch.Permission = patchVariants.Permission
	doc.Events.CanvasChatPatch.Question = patchVariants.Question
	doc.Events.CanvasChatPatch.Todos = patchVariants.Todos
	doc.Events.CanvasChatPatch.Error = patchVariants.Error
	doc.Events.CanvasChatDone = CanvasChatDoneEvent{
		SessionID: "sess-1",
		TurnID:    "turn-1",
		BoardID:   "board-1",
		RepoPath:  "/home/user/fabrik",
		Title:     "Fix login",
		Replies:   []string{"Done.", "All tests pass."},
	}
	doc.Events.CanvasChatError = CanvasChatErrorEvent{
		SessionID: "sess-1",
		TurnID:    "turn-1",
		BoardID:   "board-1",
		RepoPath:  "/home/user/fabrik",
		Title:     "Fix login",
		Error:     "provider failed: upstream timeout",
		Rejected:  false,
	}
	doc.Events.CanvasChatQueue = CanvasChatQueueEvent{
		SessionID: "sess-1",
		Items: []CanvasChatQueueItem{{
			ID:              "q-1",
			SessionID:       "sess-1",
			Body:            "Follow-up question",
			AttachmentsJSON: "[]",
			Source:          "user",
			CreatedAt:       "2026-12-16T10:00:00.000000000Z",
			Position:        0,
		}},
		Paused:    false,
		StartedID: "q-0",
		CanSteer:  true,
	}
	doc.Events.CanvasChatSessionCreated = CanvasChatSessionCreatedEvent{
		SessionID: "sess-1",
		BoardID:   "board-1",
		RepoPath:  "/home/user/fabrik",
		Title:     "Fix login",
		Provider:  "opencode",
	}
	doc.Events.CanvasChatHistoryChanged = CanvasChatHistoryChangedEvent{
		SessionID: "sess-1",
		BoardID:   "board-1",
		Reason:    "rewind",
	}
	doc.Events.ActiveChatTurn = canvasapi.ActiveChatTurn{
		TurnID:    "turn-1",
		StartedAt: "2026-12-16T10:00:00.000000000Z",
		Events:    []canvasapi.PatchEvent{chatPatchEventFixture(t, `{"kind":"text","reply":"Hello from the agent"}`)},
		LastIndex: 0,
		Active:    true,
	}
	doc.Events.ChatMessage = canvasapi.ChatMessage{
		ID:        "msg-1",
		SessionID: "sess-1",
		Role:      "user",
		Body:      "Fix the login flow",
		CreatedAt: "2026-12-16T09:59:00.000000000Z",
	}
	return doc
}

func compactContractJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatalf("compact fixture JSON: %v", err)
	}
	return buf.String()
}

func TestContractFixturesMatchGoImplementation(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(file), "..", "test-fixtures", "remote-v1", "chat_events.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	expected, err := json.Marshal(buildChatEventsFixture(t))
	if err != nil {
		t.Fatalf("marshal expected chat event fixtures: %v", err)
	}
	if got, want := compactContractJSON(t, raw), compactContractJSON(t, expected); got != want {
		t.Fatalf("chat_events.json drifted from Go implementation:\nfixture: %s\nGo:      %s", got, want)
	}

	// Decode the fixture back through the real event types and check each vector is wired.
	var decoded struct {
		Events struct {
			CanvasChatPatch map[string]CanvasChatPatchEvent `json:"canvas-chat-patch"`
		} `json:"events"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode chat_events.json: %v", err)
	}
	wantKinds := map[string]string{
		"text": "text", "thinking": "thinking", "tool_start": "tool_start", "tool_end": "tool_end",
		"permission": "permission", "question": "question", "todos": "todos", "error": "error",
	}
	if len(decoded.Events.CanvasChatPatch) != len(wantKinds) {
		t.Fatalf("chat patch vectors = %d, want %d", len(decoded.Events.CanvasChatPatch), len(wantKinds))
	}
	for name, kind := range wantKinds {
		ev, ok := decoded.Events.CanvasChatPatch[name]
		if !ok {
			t.Fatalf("chat_events.json missing patch vector %q", name)
		}
		if ev.Event.Kind != kind {
			t.Fatalf("patch vector %q kind = %q, want %q", name, ev.Event.Kind, kind)
		}
		if ev.SessionID != "sess-1" || ev.TurnID != "turn-1" {
			t.Fatalf("patch vector %q session/turn = %q/%q", name, ev.SessionID, ev.TurnID)
		}
	}
}
