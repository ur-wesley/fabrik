//go:build !headless

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// cliChatTestRig starts one fake-canvas App with a temp repo and a focus counter.
type cliChatTestRig struct {
	app  *App
	rec  *recordEmitter
	repo string
	mu   sync.Mutex
	foc  int
}

func (r *cliChatTestRig) focusCalls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.foc
}

func newCLIChatTestRig(t *testing.T) *cliChatTestRig {
	t.Helper()
	useTempCanvasDir(t)
	rec := &recordEmitter{}
	app := NewApp(rec)
	t.Cleanup(func() {
		app.waitCLIChatTurns()
		app.Chat.waitQueueDrains()
	})
	rig := &cliChatTestRig{app: app, rec: rec}
	rig.repo = filepath.Join(t.TempDir(), "cli-repo")
	if err := os.MkdirAll(rig.repo, 0o750); err != nil {
		t.Fatalf("MkdirAll repo: %v", err)
	}
	if app.openChats != nil {
		app.openChats.setFocus(func() {
			rig.mu.Lock()
			rig.foc++
			rig.mu.Unlock()
		})
	}
	return rig
}

func cliChatBody(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal request body: %v", err)
	}
	return raw
}

// cliChatResult flattens any response to a JSON object and requires ok:true.
func cliChatResult(t *testing.T, status int, resp any) map[string]any {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200; response = %#v", status, resp)
	}
	out := cliChatResponseMap(t, resp)
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("response ok = %#v, want true; response = %#v", out["ok"], out)
	}
	return out
}

func cliChatResponseMap(t *testing.T, resp any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return out
}

func cliChatErrorResult(t *testing.T, status int, resp any, wantStatus int) map[string]any {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("status = %d, want %d; response = %#v", status, wantStatus, resp)
	}
	out := cliChatResponseMap(t, resp)
	if ok, _ := out["ok"].(bool); ok {
		t.Fatalf("error response ok = true, want false; response = %#v", out)
	}
	if msg, _ := out["error"].(string); strings.TrimSpace(msg) == "" {
		t.Fatalf("error response has no message: %#v", out)
	}
	return out
}

// setCLIChatProviderModels swaps the provider's model allowlist in stored Canvas config.
func setCLIChatProviderModels(t *testing.T, provider string, models ...string) {
	t.Helper()
	cfg, err := canvasapi.GetCanvasConfigFull()
	if err != nil {
		t.Fatalf("GetCanvasConfigFull: %v", err)
	}
	pc := cfg.ACP.Providers[provider]
	pc.Enabled = true
	pc.ModelAccess = "allowlist"
	pc.EnabledModels = append([]string(nil), models...)
	cfg.ACP.Providers[provider] = pc
	if _, err := canvasapi.SaveCanvasConfig(canvasapi.SaveCanvasConfigRequest{Config: cfg}); err != nil {
		t.Fatalf("SaveCanvasConfig: %v", err)
	}
}

// TestOpenChatQueueQueuedThenLiveNeverDoubleDelivered covers the open-chat queue state machine:
// queued before PendingOpenChats, emitted live after, and never both.
func TestOpenChatQueueQueuedThenLiveNeverDoubleDelivered(t *testing.T) {
	rec := &recordEmitter{}
	q := newOpenChatQueue()
	a := &App{openChats: q, emit: events.NewHub(rec)}
	svc := &DesktopService{openChats: q}

	first := OpenChatPayload{RepoPath: "/repo/one", BoardID: "board-1", SessionID: "sess-1"}
	second := OpenChatPayload{
		RepoPath: "/repo/two", BoardID: "board-2", DraftPrompt: "draft",
		DraftProvider: "opencode", DraftModel: "fake-default", DraftAgent: "architect",
	}
	a.handleOpenChat(first)
	a.handleOpenChat(second)
	if n := rec.count(desktopOpenChatEvent); n != 0 {
		t.Fatalf("emits before ready = %d, want 0 (queue only)", n)
	}

	pending := svc.PendingOpenChats()
	if len(pending) != 2 || pending[0] != first || pending[1] != second {
		t.Fatalf("PendingOpenChats = %#v, want the two queued payloads in order", pending)
	}
	if again := svc.PendingOpenChats(); len(again) != 0 {
		t.Fatalf("second PendingOpenChats = %#v, want empty", again)
	}

	live := OpenChatPayload{RepoPath: "/repo/three", BoardID: "board-3", SessionID: "sess-3", Focus: true}
	a.handleOpenChat(live)
	if n := rec.count(desktopOpenChatEvent); n != 1 {
		t.Fatalf("emits after ready = %d, want 1", n)
	}
	data, ok := rec.last(desktopOpenChatEvent)
	if !ok {
		t.Fatal("no desktop:open-chat emitted")
	}
	if payload, ok := data.(OpenChatPayload); !ok || payload != live {
		t.Fatalf("desktop:open-chat payload = %#v, want %#v", data, live)
	}
	if again := svc.PendingOpenChats(); len(again) != 0 {
		t.Fatalf("PendingOpenChats after live delivery = %#v, want empty (no double delivery)", again)
	}
}

func TestOpenChatQueueFocusCallbackRunsForFocusPayload(t *testing.T) {
	rec := &recordEmitter{}
	q := newOpenChatQueue()
	a := &App{openChats: q, emit: events.NewHub(rec)}
	focused := 0
	q.setFocus(func() { focused++ })

	a.handleOpenChat(OpenChatPayload{RepoPath: "/r", BoardID: "b", Focus: false})
	if focused != 0 {
		t.Fatalf("focus calls for Focus=false = %d, want 0", focused)
	}
	a.handleOpenChat(OpenChatPayload{RepoPath: "/r", BoardID: "b", Focus: true})
	if focused != 1 {
		t.Fatalf("focus calls for Focus=true = %d, want 1", focused)
	}
}

func TestOpenChatPendingFocusAppliedOnBindRuntime(t *testing.T) {
	rec := &recordEmitter{}
	q := newOpenChatQueue()
	a := &App{openChats: q, deepLinks: newDeepLinkQueue(), emit: events.NewHub(rec)}

	a.handleOpenChat(OpenChatPayload{RepoPath: "/r", BoardID: "b", Focus: true})
	if !a.pendingFocus.Load() {
		t.Fatal("a focus request before BindRuntime wired the window must set pendingFocus")
	}
	if n := rec.count(desktopOpenChatEvent); n != 0 {
		t.Fatalf("emits before frontend ready = %d, want 0", n)
	}

	// Mirrors BindRuntime wiring: install the window focus callback, then flush the pending request.
	focused := 0
	focusWin := func() { focused++ }
	a.deepLinks.setFocus(focusWin)
	a.openChats.setFocus(focusWin)
	a.applyPendingFocus(focusWin)
	if focused != 1 {
		t.Fatalf("focus calls after applyPendingFocus = %d, want 1", focused)
	}
	if a.pendingFocus.Load() {
		t.Fatal("pendingFocus must be cleared after it is applied")
	}
	a.applyPendingFocus(focusWin)
	if focused != 1 {
		t.Fatalf("focus calls after second applyPendingFocus = %d, want 1", focused)
	}

	// Once the window is wired, a live focus request calls the focus callback immediately.
	a.handleOpenChat(OpenChatPayload{RepoPath: "/r", BoardID: "b", Focus: true})
	if focused != 2 {
		t.Fatalf("focus calls after live focus request = %d, want 2", focused)
	}
	if a.pendingFocus.Load() {
		t.Fatal("a live focus request must not set pendingFocus")
	}
}

func TestDesktopOpenChatEventIsHostLocal(t *testing.T) {
	scope := remoteEventScope(newAccessResolver(nil))
	if _, _, err := scope(desktopOpenChatEvent, []byte(`{"repo_path":"/repo","board_id":"b"}`)); err == nil {
		t.Fatal("desktop:open-chat reached remote scope")
	}
	if !localOnlyEvent(desktopOpenChatEvent) {
		t.Fatal("desktop:open-chat must reach the local frontend while a remote environment is active")
	}
}

func TestCLIChatOpenUsesDefaultProviderAndModel(t *testing.T) {
	rig := newCLIChatTestRig(t)
	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path": rig.repo,
		"prompt":    "hello default",
	}))
	got := cliChatResult(t, status, resp)

	if got["provider"] != "opencode" || got["model"] != "fake-default" {
		t.Fatalf("provider/model = %v/%v, want opencode/fake-default", got["provider"], got["model"])
	}
	sid, _ := got["session_id"].(string)
	if sid == "" {
		t.Fatal("session_id is empty, want a new session")
	}
	if got["board_id"] == "" || got["project_id"] == "" {
		t.Fatalf("board/project missing from response: %v", got)
	}
	if normalizeCLIRepoPath(got["repo_path"].(string)) != normalizeCLIRepoPath(rig.repo) {
		t.Fatalf("repo_path = %q, want repo %q", got["repo_path"], rig.repo)
	}
	if got["started"] != true || got["queued"] != false || got["focused"] != true || got["draft"] != false {
		t.Fatalf("started/queued/focused/draft = %v/%v/%v/%v, want true/false/true/false",
			got["started"], got["queued"], got["focused"], got["draft"])
	}
	sess, err := canvasapi.GetACPSession(sid)
	if err != nil {
		t.Fatalf("GetACPSession: %v", err)
	}
	if sess.Provider != "opencode" || sess.Model != "fake-default" {
		t.Fatalf("stored session provider/model = %q/%q, want opencode/fake-default", sess.Provider, sess.Model)
	}
	if rig.focusCalls() != 1 {
		t.Fatalf("focus calls = %d, want 1", rig.focusCalls())
	}
	if rig.rec.count(CanvasEventChatSessionCreated) == 0 {
		t.Fatal("new session must emit " + CanvasEventChatSessionCreated)
	}

	pending := rig.app.Desktop.PendingOpenChats()
	if len(pending) != 1 {
		t.Fatalf("PendingOpenChats = %#v, want one payload", pending)
	}
	p := pending[0]
	if p.RepoPath != got["repo_path"] || p.BoardID != got["board_id"] || p.SessionID != sid || !p.Focus {
		t.Fatalf("open chat payload = %#v, want repo %v board %v session %s focus true",
			p, got["repo_path"], got["board_id"], sid)
	}
}

func TestCLIChatOpenExplicitProviderAndModel(t *testing.T) {
	rig := newCLIChatTestRig(t)
	const slashModel = "opencode-go/deepseek-v4.1-flash#high"
	cfg, err := canvasapi.GetCanvasConfigFull()
	if err != nil {
		t.Fatalf("GetCanvasConfigFull: %v", err)
	}
	op := cfg.ACP.Providers["opencode"]
	op.Enabled = true
	op.ModelAccess = "allowlist"
	op.EnabledModels = []string{"fake-default", slashModel}
	cfg.ACP.Providers["opencode"] = op
	cl := cfg.ACP.Providers["claude"]
	cl.Enabled = true
	cl.ModelAccess = "allowlist"
	cl.EnabledModels = []string{"sonnet"}
	cfg.ACP.Providers["claude"] = cl
	if _, err := canvasapi.SaveCanvasConfig(canvasapi.SaveCanvasConfigRequest{Config: cfg}); err != nil {
		t.Fatalf("SaveCanvasConfig: %v", err)
	}

	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path": rig.repo,
		"prompt":    "slash model",
		"provider":  "opencode",
		"model":     slashModel,
	}))
	got := cliChatResult(t, status, resp)
	if got["provider"] != "opencode" || got["model"] != slashModel {
		t.Fatalf("slash model response = %v/%v, want opencode/%s", got["provider"], got["model"], slashModel)
	}
	sess, err := canvasapi.GetACPSession(got["session_id"].(string))
	if err != nil {
		t.Fatalf("GetACPSession slash: %v", err)
	}
	if sess.Provider != "opencode" || sess.Model != slashModel {
		t.Fatalf("stored slash session = %q/%q, want opencode/%s", sess.Provider, sess.Model, slashModel)
	}

	status, resp = rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path": rig.repo,
		"provider":  "claude",
		"model":     "sonnet",
	}))
	got = cliChatResult(t, status, resp)
	if got["provider"] != "claude" || got["model"] != "sonnet" {
		t.Fatalf("explicit provider response = %v/%v, want claude/sonnet", got["provider"], got["model"])
	}
	sess, err = canvasapi.GetACPSession(got["session_id"].(string))
	if err != nil {
		t.Fatalf("GetACPSession claude: %v", err)
	}
	if sess.Provider != "claude" || sess.Model != "sonnet" {
		t.Fatalf("stored claude session = %q/%q, want claude/sonnet", sess.Provider, sess.Model)
	}
}

func TestCLIChatOpenContinueLastReusesLatestNonArchivedSession(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	first, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start first: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	second, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start second: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	third, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start third: %v", err)
	}
	if _, err := rig.app.Chat.Archive(third.ID, true); err != nil {
		t.Fatalf("Archive third: %v", err)
	}

	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path":     rig.repo,
		"continue_last": true,
		"prompt":        "continue please",
	}))
	got := cliChatResult(t, status, resp)
	if got["session_id"] != second.ID {
		t.Fatalf("continue_last session = %v, want latest non-archived %s (first %s, archived %s)",
			got["session_id"], second.ID, first.ID, third.ID)
	}
	if got["board_id"] != board.ID {
		t.Fatalf("continue_last board = %v, want %s", got["board_id"], board.ID)
	}
	if got["started"] != true {
		t.Fatalf("continue_last started = %v, want true", got["started"])
	}
	sessions, err := canvasapi.ListACPSessions(board.ID)
	if err != nil {
		t.Fatalf("ListACPSessions: %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("continue_last must reuse the session, got %d sessions", len(sessions))
	}
}

// blockedCLIChatTurn holds a real active turn inside its first emitter callback, so a test can
// observe or steer while GetActiveChatTurn(sessionID).Active is true.
type blockedCLIChatTurn struct {
	release     chan struct{}
	startOnce   sync.Once
	releaseOnce sync.Once
	done        chan struct{}
}

func startBlockedCLIChatTurn(t *testing.T, sessionID string) *blockedCLIChatTurn {
	t.Helper()
	b := &blockedCLIChatTurn{release: make(chan struct{}), done: make(chan struct{})}
	started := make(chan struct{})
	go func() {
		defer close(b.done)
		_, _ = canvasapi.StreamChatWithAttachments(sessionID, "blocked turn", "",
			func(_ canvasapi.PatchEvent, index int, _ string) {
				if index != 0 {
					return
				}
				b.startOnce.Do(func() { close(started) })
				<-b.release
			})
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for blocked turn to start")
	}
	waitFor(t, 5*time.Second, func() bool {
		return canvasapi.GetActiveChatTurn(sessionID).Active
	}, "blocked turn must be the active turn")
	t.Cleanup(func() {
		b.releaseTurn()
		select {
		case <-b.done:
		case <-time.After(5 * time.Second):
			t.Errorf("blocked turn did not finish after release")
		}
	})
	return b
}

func (b *blockedCLIChatTurn) releaseTurn() {
	b.releaseOnce.Do(func() { close(b.release) })
}

func TestCLIChatOpenBusySessionEnqueues(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	startBlockedCLIChatTurn(t, sess.ID)

	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path":  rig.repo,
		"session_id": sess.ID,
		"prompt":     "queued while busy",
	}))
	got := cliChatResult(t, status, resp)
	if got["session_id"] != sess.ID {
		t.Fatalf("session_id = %v, want %s", got["session_id"], sess.ID)
	}
	if got["queued"] != true || got["started"] != false {
		t.Fatalf("busy session queued/started = %v/%v, want true/false", got["queued"], got["started"])
	}
	items, err := canvasapi.ListChatQueue(sess.ID)
	if err != nil {
		t.Fatalf("ListChatQueue: %v", err)
	}
	if len(items) != 1 || items[0].Body != "queued while busy" {
		t.Fatalf("queue = %#v, want one item with the busy prompt", items)
	}
}

func TestCLIChatOpenBusySessionSteerUsesSteerDirect(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	startBlockedCLIChatTurn(t, sess.ID)

	orig := steerDirectWithGitAccess
	t.Cleanup(func() { steerDirectWithGitAccess = orig })
	var mu sync.Mutex
	var gotSID, gotMessage string
	steerDirectWithGitAccess = func(
		_ context.Context, sid, message, attachmentsJSON string, gitWrite bool,
	) (canvasapi.SteerOutcome, error) {
		mu.Lock()
		gotSID, gotMessage = sid, message
		mu.Unlock()
		return canvasapi.SteerOutcome{Mode: "live_injected", StartNow: false}, nil
	}

	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path":  rig.repo,
		"session_id": sess.ID,
		"prompt":     "steer now",
		"steer":      true,
	}))
	got := cliChatResult(t, status, resp)
	if got["started"] != true || got["queued"] != false {
		t.Fatalf("steer busy started/queued = %v/%v, want true/false", got["started"], got["queued"])
	}
	mu.Lock()
	sid, msg := gotSID, gotMessage
	mu.Unlock()
	if sid != sess.ID || msg != "steer now" {
		t.Fatalf("SteerDirect args = %q/%q, want %q/steer now", sid, msg, sess.ID)
	}
	items, err := canvasapi.ListChatQueue(sess.ID)
	if err != nil {
		t.Fatalf("ListChatQueue: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("steer must not fall back to Enqueue, queue = %#v", items)
	}
}

func TestCLIChatOpenDraftOpensBoardWithoutSession(t *testing.T) {
	rig := newCLIChatTestRig(t)
	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path": rig.repo,
		"draft":     true,
		"prompt":    "draft prompt",
		"provider":  "claude",
		"model":     "sonnet",
		"agent":     "architect",
	}))
	got := cliChatResult(t, status, resp)
	if got["draft"] != true || got["session_id"] != "" || got["started"] != false || got["queued"] != false {
		t.Fatalf("draft response = %v, want draft true, no session, not started/queued", got)
	}
	if got["provider"] != "claude" || got["model"] != "sonnet" || got["agent"] != "architect" {
		t.Fatalf("draft provider/model/agent = %v/%v/%v, want claude/sonnet/architect",
			got["provider"], got["model"], got["agent"])
	}
	boardID, _ := got["board_id"].(string)
	if boardID == "" {
		t.Fatal("draft response has no board_id")
	}
	sessions, err := canvasapi.ListACPSessions(boardID)
	if err != nil {
		t.Fatalf("ListACPSessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("draft must not create a session, got %d", len(sessions))
	}
	pending := rig.app.Desktop.PendingOpenChats()
	if len(pending) != 1 {
		t.Fatalf("PendingOpenChats = %#v, want one draft payload", pending)
	}
	p := pending[0]
	if p.SessionID != "" || p.BoardID != boardID || p.DraftPrompt != "draft prompt" ||
		p.DraftProvider != "claude" || p.DraftModel != "sonnet" || p.DraftAgent != "architect" || !p.Focus {
		t.Fatalf("draft open-chat payload = %#v", p)
	}
}

func TestCLIChatOpenBackgroundSkipsFocusAndOpenChat(t *testing.T) {
	rig := newCLIChatTestRig(t)
	rig.app.backgroundMode.Store(true)
	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path":  rig.repo,
		"prompt":     "background work",
		"background": true,
	}))
	got := cliChatResult(t, status, resp)
	if got["focused"] != false {
		t.Fatalf("background focused = %v, want false", got["focused"])
	}
	sid, _ := got["session_id"].(string)
	if sid == "" {
		t.Fatal("background open must still start a session")
	}
	if _, err := canvasapi.GetACPSession(sid); err != nil {
		t.Fatalf("background session not stored: %v", err)
	}
	if n := rig.focusCalls(); n != 0 {
		t.Fatalf("background focus calls = %d, want 0", n)
	}
	if !rig.app.backgroundMode.Load() {
		t.Fatal("background open must keep background mode active")
	}
	if n := rig.rec.count(desktopOpenChatEvent); n != 0 {
		t.Fatalf("background desktop:open-chat emits = %d, want 0", n)
	}
	if pending := rig.app.Desktop.PendingOpenChats(); len(pending) != 0 {
		t.Fatalf("background PendingOpenChats = %#v, want none", pending)
	}
}

func TestCLIChatListFiltersOrdersAndLimitsSessions(t *testing.T) {
	rig := newCLIChatTestRig(t)
	proj, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	older, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start older: %v", err)
	}
	if _, err := rig.app.Chat.Rename(older.ID, "Older"); err != nil {
		t.Fatalf("Rename older: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	newer, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start newer: %v", err)
	}
	if _, err := rig.app.Chat.Rename(newer.ID, "Newer"); err != nil {
		t.Fatalf("Rename newer: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	active, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start active: %v", err)
	}
	startBlockedCLIChatTurn(t, active.ID)
	archived, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start archived: %v", err)
	}
	if _, err := rig.app.Chat.Archive(archived.ID, true); err != nil {
		t.Fatalf("Archive: %v", err)
	}

	otherRepo := filepath.Join(t.TempDir(), "other-repo")
	if err := os.MkdirAll(otherRepo, 0o750); err != nil {
		t.Fatalf("MkdirAll other repo: %v", err)
	}
	_, otherBoard, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), otherRepo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo other: %v", err)
	}
	otherSess, err := rig.app.Chat.Start(otherBoard.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start other: %v", err)
	}

	readList := func(req map[string]any) []cliChatSessionInfo {
		t.Helper()
		status, resp := rig.app.cliChatList(cliChatBody(t, req))
		if status != http.StatusOK {
			t.Fatalf("cliChatList status = %d, response = %#v", status, resp)
		}
		out, ok := resp.(map[string]any)
		if !ok {
			t.Fatalf("cliChatList response type = %T", resp)
		}
		if okVal, _ := out["ok"].(bool); !okVal {
			t.Fatalf("cliChatList ok = %v, response = %#v", out["ok"], out)
		}
		list, ok := out["sessions"].([]cliChatSessionInfo)
		if !ok {
			t.Fatalf("sessions type = %T, want []cliChatSessionInfo", out["sessions"])
		}
		return list
	}

	list := readList(map[string]any{"repo_path": rig.repo})
	wantOrder := []string{active.ID, newer.ID, older.ID}
	if len(list) != len(wantOrder) {
		t.Fatalf("repo sessions = %#v, want %d (%v)", list, len(wantOrder), wantOrder)
	}
	for i, id := range wantOrder {
		if list[i].SessionID != id {
			t.Fatalf("sessions[%d] = %s, want %s (full order %v)", i, list[i].SessionID, id, wantOrder)
		}
	}
	if list[0].Status != "active" || !list[0].Active || list[0].TurnID == "" {
		t.Fatalf("active session info = %+v, want status active with turn id", list[0])
	}
	if list[1].Status != "idle" || list[1].Active {
		t.Fatalf("idle session info = %+v, want idle/inactive", list[1])
	}
	if list[1].Title != "Newer" || list[1].Provider != "opencode" || list[1].Model != "fake-default" ||
		list[1].BoardID != board.ID || list[1].ProjectID != proj.ID {
		t.Fatalf("newer session info = %+v", list[1])
	}
	if normalizeCLIRepoPath(list[0].RepoPath) != normalizeCLIRepoPath(rig.repo) {
		t.Fatalf("session repo = %q, want %q", list[0].RepoPath, rig.repo)
	}

	all := readList(map[string]any{"all": true})
	if len(all) != 4 {
		t.Fatalf("all sessions = %d, want 4 (including other repo, excluding archived)", len(all))
	}
	foundOther := false
	for _, s := range all {
		if s.SessionID == otherSess.ID {
			foundOther = true
		}
		if s.SessionID == archived.ID {
			t.Fatalf("archived session %s must not be listed", archived.ID)
		}
	}
	if !foundOther {
		t.Fatal("all=true must include the other repo's session")
	}

	limited := readList(map[string]any{"repo_path": rig.repo, "limit": 2})
	if len(limited) != 2 || limited[0].SessionID != active.ID || limited[1].SessionID != newer.ID {
		t.Fatalf("limit=2 sessions = %#v, want [%s %s]", limited, active.ID, newer.ID)
	}
	activeOnly := readList(map[string]any{"repo_path": rig.repo, "active_only": true})
	if len(activeOnly) != 1 || activeOnly[0].SessionID != active.ID {
		t.Fatalf("active_only sessions = %#v, want only %s", activeOnly, active.ID)
	}

	status, resp := rig.app.cliChatList(cliChatBody(t, map[string]any{}))
	cliChatErrorResult(t, status, resp, http.StatusBadRequest)
}

func TestCLIChatStatusReportsSessionAndLastMessage(t *testing.T) {
	rig := newCLIChatTestRig(t)
	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path": rig.repo,
		"prompt":    "status check",
	}))
	opened := cliChatResult(t, status, resp)
	sid := opened["session_id"].(string)
	rig.app.waitCLIChatTurns()

	status, resp = rig.app.cliChatStatus(cliChatBody(t, map[string]any{"session_id": sid}))
	res := cliChatResult(t, status, resp)
	st, ok := res["session"].(map[string]any)
	if !ok {
		t.Fatalf("status response missing session object: %#v", res)
	}
	if st["session_id"] != sid || st["board_id"] != opened["board_id"] || st["project_id"] != opened["project_id"] {
		t.Fatalf("status identity = %v", st)
	}
	if normalizeCLIRepoPath(st["repo_path"].(string)) != normalizeCLIRepoPath(rig.repo) {
		t.Fatalf("status repo_path = %v, want %q", st["repo_path"], rig.repo)
	}
	if st["provider"] != "opencode" || st["model"] != "fake-default" {
		t.Fatalf("status provider/model = %v/%v", st["provider"], st["model"])
	}
	if st["status"] != "idle" || st["active"] != false {
		t.Fatalf("status/active = %v/%v, want idle/false", st["status"], st["active"])
	}
	if st["last_message_role"] != "assistant" {
		t.Fatalf("last_message_role = %v, want assistant", st["last_message_role"])
	}
	if preview, _ := st["last_message_preview"].(string); !strings.Contains(preview, "fake reply to: status check") {
		t.Fatalf("last_message_preview = %q, want the fake assistant reply", preview)
	}
	if q, ok := st["pending_questions"].([]any); !ok || len(q) != 0 {
		t.Fatalf("pending_questions = %#v, want empty array", st["pending_questions"])
	}
	if p, ok := st["pending_permissions"].([]any); !ok || len(p) != 0 {
		t.Fatalf("pending_permissions = %#v, want empty array", st["pending_permissions"])
	}

	status, resp = rig.app.cliChatStatus(cliChatBody(t, map[string]any{"repo_path": rig.repo}))
	byRepoRes := cliChatResult(t, status, resp)
	byRepo, ok := byRepoRes["session"].(map[string]any)
	if !ok {
		t.Fatalf("status by repo missing session object: %#v", byRepoRes)
	}
	if byRepo["session_id"] != sid {
		t.Fatalf("status by repo session_id = %v, want latest %s", byRepo["session_id"], sid)
	}

	status, resp = rig.app.cliChatStatus(cliChatBody(t, map[string]any{}))
	cliChatErrorResult(t, status, resp, http.StatusBadRequest)
	status, resp = rig.app.cliChatStatus(cliChatBody(t, map[string]any{"session_id": "cas-missing"}))
	cliChatErrorResult(t, status, resp, http.StatusNotFound)
}

func TestCLIChatLogsReturnsMessages(t *testing.T) {
	rig := newCLIChatTestRig(t)
	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path": rig.repo,
		"prompt":    "logs check",
	}))
	opened := cliChatResult(t, status, resp)
	sid := opened["session_id"].(string)
	rig.app.waitCLIChatTurns()

	readLogs := func(req map[string]any) map[string]any {
		t.Helper()
		status, resp := rig.app.cliChatLogs(cliChatBody(t, req))
		return cliChatResult(t, status, resp)
	}

	out := readLogs(map[string]any{"session_id": sid})
	if out["session_id"] != sid {
		t.Fatalf("logs session_id = %v, want %s", out["session_id"], sid)
	}
	msgs, ok := out["messages"].([]any)
	if !ok || len(msgs) < 2 {
		t.Fatalf("messages = %#v, want at least user+assistant", out["messages"])
	}
	logs, ok := out["logs"].([]any)
	if !ok || len(logs) != len(msgs) {
		t.Fatalf("logs = %#v, want same messages as messages", out["logs"])
	}
	last, _ := msgs[len(msgs)-1].(map[string]any)
	if last["role"] != "assistant" {
		t.Fatalf("last message role = %v, want assistant", last["role"])
	}
	if body, _ := last["body"].(string); !strings.Contains(body, "fake reply to: logs check") {
		t.Fatalf("last message body = %q, want fake reply", body)
	}

	byRepo := readLogs(map[string]any{"repo_path": rig.repo})
	if byRepo["session_id"] != sid {
		t.Fatalf("logs by repo session_id = %v, want latest %s", byRepo["session_id"], sid)
	}
	limited := readLogs(map[string]any{"session_id": sid, "limit": 1})
	one, _ := limited["messages"].([]any)
	if len(one) != 1 {
		t.Fatalf("limit=1 messages = %#v, want one", limited["messages"])
	}
	if lastOne, _ := one[0].(map[string]any); lastOne["role"] != "assistant" {
		t.Fatalf("limit=1 message role = %v, want assistant", lastOne["role"])
	}

	status, resp = rig.app.cliChatLogs(cliChatBody(t, map[string]any{}))
	cliChatErrorResult(t, status, resp, http.StatusBadRequest)
	status, resp = rig.app.cliChatLogs(cliChatBody(t, map[string]any{"session_id": "cas-missing"}))
	cliChatErrorResult(t, status, resp, http.StatusNotFound)
}

func TestCLIChatCancelInterruptsOrCancels(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	soft, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start soft: %v", err)
	}
	hard, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start hard: %v", err)
	}

	status, resp := rig.app.cliChatCancel(cliChatBody(t, map[string]any{"session_id": soft.ID}))
	got := cliChatResult(t, status, resp)
	if got["session_id"] != soft.ID || got["hard"] != false {
		t.Fatalf("soft cancel response = %v, want session %s hard false", got, soft.ID)
	}
	status, resp = rig.app.cliChatCancel(cliChatBody(t, map[string]any{"session_id": hard.ID, "hard": true}))
	got = cliChatResult(t, status, resp)
	if got["session_id"] != hard.ID || got["hard"] != true {
		t.Fatalf("hard cancel response = %v, want session %s hard true", got, hard.ID)
	}

	status, resp = rig.app.cliChatCancel(cliChatBody(t, map[string]any{}))
	cliChatErrorResult(t, status, resp, http.StatusBadRequest)
	status, resp = rig.app.cliChatCancel(cliChatBody(t, map[string]any{"session_id": "cas-missing"}))
	cliChatErrorResult(t, status, resp, http.StatusNotFound)
	status, resp = rig.app.cliChatCancel(cliChatBody(t, map[string]any{"session_id": "cas-missing", "hard": true}))
	cliChatErrorResult(t, status, resp, http.StatusNotFound)
}

func TestCLIChatModelsReturnsCatalog(t *testing.T) {
	rig := newCLIChatTestRig(t)
	status, resp := rig.app.cliChatModels(cliChatBody(t, map[string]any{}))
	got := cliChatResult(t, status, resp)
	if got["default_provider"] != "opencode" || got["default_model"] != "fake-default" {
		t.Fatalf("models defaults = %v/%v, want opencode/fake-default", got["default_provider"], got["default_model"])
	}
	providers, ok := got["providers"].([]any)
	if !ok || len(providers) == 0 {
		t.Fatalf("providers = %#v, want non-empty list", got["providers"])
	}
	foundOpenCode := false
	for _, p := range providers {
		m, ok := p.(map[string]any)
		if !ok {
			continue
		}
		if m["id"] == "opencode" {
			foundOpenCode = true
			if m["enabled"] != true || m["is_default"] != true {
				t.Fatalf("opencode provider = %#v, want enabled/default", m)
			}
		}
	}
	if !foundOpenCode {
		t.Fatalf("providers = %#v, want opencode", providers)
	}
	catalog, ok := got["catalog"].(map[string]any)
	if !ok || catalog["default_provider"] != "opencode" || catalog["default_model"] != "fake-default" {
		t.Fatalf("catalog = %#v, want default opencode/fake-default", got["catalog"])
	}

	status, resp = rig.app.cliChatModels(cliChatBody(t, map[string]any{"provider": "opencode"}))
	filtered := cliChatResult(t, status, resp)
	filteredProviders, _ := filtered["providers"].([]any)
	if len(filteredProviders) != 1 {
		t.Fatalf("filtered providers = %#v, want only opencode", filtered["providers"])
	}
	if p, _ := filteredProviders[0].(map[string]any); p["id"] != "opencode" {
		t.Fatalf("filtered provider = %#v, want opencode", filteredProviders[0])
	}

	status, resp = rig.app.cliChatModels([]byte(`{"provider":`))
	cliChatErrorResult(t, status, resp, http.StatusBadRequest)
}

func TestCLIChatWindowReportsStateAndControlsWindow(t *testing.T) {
	rig := newCLIChatTestRig(t)
	app := rig.app
	visible := false
	hideCalls := 0
	app.windowVisible = func() bool { return visible }
	app.windowHide = func() { hideCalls++ }

	expectCommon := func(got map[string]any, action string) {
		t.Helper()
		if got["ok"] != true || got["action"] != action {
			t.Fatalf("window response = %v, want ok true action %s", got, action)
		}
		if got["version"] != GetAppVersion() {
			t.Fatalf("version = %v, want %s", got["version"], GetAppVersion())
		}
		if pid, ok := got["pid"].(float64); !ok || int(pid) != os.Getpid() {
			t.Fatalf("pid = %#v, want %d", got["pid"], os.Getpid())
		}
		if _, exists := got["background"]; exists {
			t.Fatalf("response must use background_mode, got legacy key: %v", got)
		}
	}

	status, resp := app.cliChatWindow(nil)
	got := cliChatResult(t, status, resp)
	expectCommon(got, "status")
	if got["focused"] != true || got["visible"] != false || got["background_mode"] != false {
		t.Fatalf("default window response = %v", got)
	}

	app.backgroundMode.Store(true)
	visible = true
	status, resp = app.cliChatWindow(cliChatBody(t, map[string]any{"action": "hide"}))
	got = cliChatResult(t, status, resp)
	expectCommon(got, "hide")
	if hideCalls != 1 {
		t.Fatalf("hide calls = %d, want 1", hideCalls)
	}
	if got["visible"] != true || got["background_mode"] != true {
		t.Fatalf("hide response = %v, want visible true background_mode true", got)
	}

	beforeFocus := rig.focusCalls()
	status, resp = app.cliChatWindow(cliChatBody(t, map[string]any{"action": "focus", "repo_path": rig.repo}))
	got = cliChatResult(t, status, resp)
	expectCommon(got, "focus")
	if got["background_mode"] != false {
		t.Fatalf("focus background_mode = %v, want false", got["background_mode"])
	}
	if rig.focusCalls() <= beforeFocus {
		t.Fatalf("focus callback calls = %d, want more than %d", rig.focusCalls(), beforeFocus)
	}
	pending := app.Desktop.PendingOpenChats()
	if len(pending) != 1 || pending[0].BoardID == "" || normalizeCLIRepoPath(pending[0].RepoPath) != normalizeCLIRepoPath(rig.repo) || !pending[0].Focus {
		t.Fatalf("focus open-chat payload = %#v", pending)
	}

	status, resp = app.cliChatWindow(cliChatBody(t, map[string]any{"action": "show"}))
	got = cliChatResult(t, status, resp)
	expectCommon(got, "show")

	app.Desktop.setWindowFocused(false)
	status, resp = app.cliChatWindow(cliChatBody(t, map[string]any{"action": "status"}))
	got = cliChatResult(t, status, resp)
	expectCommon(got, "status")
	if got["focused"] != false {
		t.Fatalf("status focused = %v, want false", got["focused"])
	}

	status, resp = app.cliChatWindow(cliChatBody(t, map[string]any{"action": "bogus"}))
	cliChatErrorResult(t, status, resp, http.StatusBadRequest)
}

// cliChatStreamRecorder captures NDJSON stream responses.
type cliChatStreamRecorder struct {
	mu      sync.Mutex
	header  http.Header
	buf     bytes.Buffer
	status  int
	flushes int
}

func newCLIChatStreamRecorder() *cliChatStreamRecorder {
	return &cliChatStreamRecorder{header: make(http.Header)}
}

func (w *cliChatStreamRecorder) Header() http.Header { return w.header }

func (w *cliChatStreamRecorder) WriteHeader(status int) {
	w.mu.Lock()
	w.status = status
	w.mu.Unlock()
}

func (w *cliChatStreamRecorder) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *cliChatStreamRecorder) Flush() {
	w.mu.Lock()
	w.flushes++
	w.mu.Unlock()
}

func (w *cliChatStreamRecorder) lineCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Count(w.buf.String(), "\n")
}

func (w *cliChatStreamRecorder) lines(t *testing.T) []map[string]any {
	t.Helper()
	w.mu.Lock()
	raw := w.buf.String()
	w.mu.Unlock()
	var out []map[string]any
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("stream line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestCLIChatStreamSnapshotAndLiveDedupe(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	startBlockedCLIChatTurn(t, sess.ID)
	turn := canvasapi.GetActiveChatTurn(sess.ID)
	if !turn.Active || len(turn.Events) == 0 {
		t.Fatalf("blocked turn snapshot = %+v, want active with its start event", turn)
	}

	w := newCLIChatStreamRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil).WithContext(ctx)
	body := cliChatBody(t, map[string]any{"session_id": sess.ID, "follow": false})
	done := make(chan struct{})
	go func() {
		defer close(done)
		rig.app.cliChatStream(w, req, body)
	}()

	waitFor(t, 5*time.Second, func() bool {
		return w.lineCount() >= len(turn.Events)
	}, "stream must write the active-turn snapshot")

	// A live event already in the snapshot is dropped by cutoff/seen.
	rig.app.emit.Emit(CanvasEventChatPatch, CanvasChatPatchEvent{
		SessionID: sess.ID,
		TurnID:    turn.TurnID,
		Index:     turn.LastIndex,
		Event:     canvasapi.PatchEvent{Kind: "text", Reply: "duplicate snapshot"},
	})
	// A new live event is written once; its duplicate is dropped by the seen set.
	live := CanvasChatPatchEvent{
		SessionID: sess.ID,
		TurnID:    turn.TurnID,
		Index:     turn.LastIndex + 1,
		Event:     canvasapi.PatchEvent{Kind: "text", Reply: "live text"},
	}
	rig.app.emit.Emit(CanvasEventChatPatch, live)
	rig.app.emit.Emit(CanvasEventChatPatch, live)
	rig.app.emit.Emit(CanvasEventChatDone, CanvasChatDoneEvent{
		SessionID: sess.ID,
		TurnID:    turn.TurnID,
		Replies:   []string{"done reply"},
	})

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not finish after the done event")
	}

	lines := w.lines(t)
	patchCount := 0
	doneCount := 0
	seenIdx := map[int]bool{}
	for _, line := range lines {
		if line["session_id"] != sess.ID {
			t.Fatalf("stream line session_id = %v, want %s", line["session_id"], sess.ID)
		}
		switch line["type"] {
		case "patch":
			patchCount++
			idx, _ := line["index"].(float64)
			key := int(idx)
			if seenIdx[key] {
				t.Fatalf("duplicate patch index %d in stream: %#v", key, lines)
			}
			seenIdx[key] = true
		case "done":
			doneCount++
			replies, _ := line["replies"].([]any)
			if len(replies) != 1 || replies[0] != "done reply" {
				t.Fatalf("done replies = %#v, want [done reply]", line["replies"])
			}
		default:
			t.Fatalf("unexpected stream line: %#v", line)
		}
	}
	if patchCount != len(turn.Events)+1 {
		t.Fatalf("patch lines = %d, want snapshot %d + one live", patchCount, len(turn.Events))
	}
	if doneCount != 1 {
		t.Fatalf("done lines = %d, want 1", doneCount)
	}
	if !seenIdx[turn.LastIndex+1] {
		t.Fatalf("live patch index %d missing from stream: %#v", turn.LastIndex+1, lines)
	}
}

func TestCLIChatStreamFallsBackToCompletedTurnAndIdleStatus(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := rig.app.Chat.SendStream(context.Background(), sess.ID, "fast prompt"); err != nil {
		t.Fatalf("SendStream: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool {
		return !canvasapi.GetActiveChatTurn(sess.ID).Active
	}, "fast turn must finish before the stream starts")

	origWait := cliChatStreamActiveWait
	t.Cleanup(func() { cliChatStreamActiveWait = origWait })
	cliChatStreamActiveWait = 60 * time.Millisecond

	w := newCLIChatStreamRecorder()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil).WithContext(ctx)
	rig.app.cliChatStream(w, req, cliChatBody(t, map[string]any{"session_id": sess.ID}))
	lines := w.lines(t)
	if len(lines) != 1 || lines[0]["type"] != "done" {
		t.Fatalf("fast-turn stream lines = %#v, want one done line", lines)
	}
	replies, _ := lines[0]["replies"].([]any)
	if len(replies) != 1 || !strings.Contains(replies[0].(string), "fake reply to: fast prompt") {
		t.Fatalf("fast-turn done replies = %#v, want the completed assistant reply", lines[0]["replies"])
	}

	idle, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start idle: %v", err)
	}
	w2 := newCLIChatStreamRecorder()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel2()
	req2 := httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil).WithContext(ctx2)
	rig.app.cliChatStream(w2, req2, cliChatBody(t, map[string]any{"session_id": idle.ID, "follow": false}))
	lines2 := w2.lines(t)
	if len(lines2) != 1 || lines2[0]["type"] != "status" || lines2[0]["status"] != "idle" {
		t.Fatalf("idle stream lines = %#v, want one idle status line", lines2)
	}
}

func TestCLIChatStreamFollowStaysAttachedOnIdleSessionWithHistory(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := rig.app.Chat.SendStream(context.Background(), sess.ID, "earlier prompt"); err != nil {
		t.Fatalf("SendStream: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool {
		return !canvasapi.GetActiveChatTurn(sess.ID).Active
	}, "earlier turn must finish before follow stream starts")

	origWait := cliChatStreamActiveWait
	t.Cleanup(func() { cliChatStreamActiveWait = origWait })
	cliChatStreamActiveWait = 40 * time.Millisecond

	baseSubs := cliChatFanSubscribers(t, rig.app)
	w := newCLIChatStreamRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil).WithContext(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		rig.app.cliChatStream(w, req, cliChatBody(t, map[string]any{"session_id": sess.ID, "follow": true}))
	}()

	waitFor(t, 5*time.Second, func() bool {
		return cliChatFanSubscribers(t, rig.app) == baseSubs+1
	}, "follow stream must subscribe to the fan")
	time.Sleep(150 * time.Millisecond)
	select {
	case <-done:
		t.Fatalf("follow stream returned on idle session with prior history; lines = %#v", w.lines(t))
	default:
	}
	if got := w.lineCount(); got != 0 {
		t.Fatalf("follow stream lines before new event = %d, want 0 (%#v)", got, w.lines(t))
	}

	rig.app.emit.Emit(CanvasEventChatPatch, CanvasChatPatchEvent{
		SessionID: sess.ID,
		TurnID:    "follow-turn",
		Index:     0,
		Event:     canvasapi.PatchEvent{Kind: "text", Reply: "follow-up reply"},
	})
	rig.app.emit.Emit(CanvasEventChatDone, CanvasChatDoneEvent{
		SessionID: sess.ID,
		TurnID:    "follow-turn",
		Replies:   []string{"follow-up reply"},
	})
	waitFor(t, 5*time.Second, func() bool {
		for _, line := range w.lines(t) {
			if line["type"] == "done" {
				return true
			}
		}
		return false
	}, "follow stream must deliver the new turn")

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("follow stream did not stop after cancel")
	}
}

func TestCLIChatHandlersReturn503WhenChatServiceNil(t *testing.T) {
	app := &App{}
	status, resp := app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path": t.TempDir(),
		"prompt":    "hello",
	}))
	cliChatErrorResult(t, status, resp, http.StatusServiceUnavailable)

	status, resp = app.cliChatCancel(cliChatBody(t, map[string]any{"session_id": "sess-1"}))
	cliChatErrorResult(t, status, resp, http.StatusServiceUnavailable)

	var nilApp *App
	status, resp = nilApp.cliChatOpen(cliChatBody(t, map[string]any{"repo_path": t.TempDir()}))
	cliChatErrorResult(t, status, resp, http.StatusServiceUnavailable)
	status, resp = nilApp.cliChatCancel(cliChatBody(t, map[string]any{"session_id": "sess-1"}))
	cliChatErrorResult(t, status, resp, http.StatusServiceUnavailable)
}

func TestCLIChatStreamClosesPendingStartRace(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	origSend := cliChatSendStream
	t.Cleanup(func() { cliChatSendStream = origSend })
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseTurn := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseTurn)
	cliChatSendStream = func(context.Context, *ChatService, string, string) (*CanvasChatSend, error) {
		close(started)
		<-release
		return &CanvasChatSend{}, nil
	}

	rig.app.startCLIChatTurn(sess.ID, "pending prompt")
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("seeded CLI turn did not start")
	}
	if !cliChatTurnPending(sess.ID) {
		t.Fatal("CLI-started turn must be marked pending before the active turn exists")
	}
	if canvasapi.GetActiveChatTurn(sess.ID).Active {
		t.Fatal("test seam is blocking before SendStream registers the active turn")
	}

	origWait := cliChatStreamActiveWait
	t.Cleanup(func() { cliChatStreamActiveWait = origWait })
	cliChatStreamActiveWait = 30 * time.Millisecond

	baseSubs := cliChatFanSubscribers(t, rig.app)
	w := newCLIChatStreamRecorder()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil).WithContext(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		rig.app.cliChatStream(w, req, cliChatBody(t, map[string]any{"session_id": sess.ID, "follow": false}))
	}()
	waitFor(t, 5*time.Second, func() bool {
		return cliChatFanSubscribers(t, rig.app) == baseSubs+1
	}, "stream must subscribe to the fan")

	time.Sleep(100 * time.Millisecond)
	select {
	case <-done:
		t.Fatalf("stream returned while the CLI turn was still pending; lines = %#v", w.lines(t))
	default:
	}

	rig.app.emit.Emit(CanvasEventChatPatch, CanvasChatPatchEvent{
		SessionID: sess.ID,
		TurnID:    "pending-turn",
		Index:     0,
		Event:     canvasapi.PatchEvent{Kind: "text", Reply: "pending reply"},
	})
	rig.app.emit.Emit(CanvasEventChatDone, CanvasChatDoneEvent{
		SessionID: sess.ID,
		TurnID:    "pending-turn",
		Replies:   []string{"pending reply"},
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not finish after the pending turn completed")
	}
	lines := w.lines(t)
	foundPatch := false
	foundDone := false
	for _, line := range lines {
		switch line["type"] {
		case "patch":
			foundPatch = true
		case "done":
			foundDone = true
		}
	}
	if !foundPatch || !foundDone {
		t.Fatalf("pending-turn stream lines = %#v, want patch and done", lines)
	}

	releaseTurn()
	rig.app.waitCLIChatTurns()
	if cliChatTurnPending(sess.ID) {
		t.Fatal("pending marker must clear once SendStream exits")
	}
}

func TestCLIChatOpenEnqueuesWhileCLITurnStartIsPending(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	origSend := cliChatSendStream
	t.Cleanup(func() { cliChatSendStream = origSend })
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseTurn := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseTurn)
	cliChatSendStream = func(context.Context, *ChatService, string, string) (*CanvasChatSend, error) {
		close(started)
		<-release
		return &CanvasChatSend{}, nil
	}

	status, resp := rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path":  rig.repo,
		"session_id": sess.ID,
		"prompt":     "first prompt",
	}))
	first := cliChatResult(t, status, resp)
	if first["started"] != true {
		t.Fatalf("first open started = %v, want true", first["started"])
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first CLI turn did not enter SendStream")
	}

	status, resp = rig.app.cliChatOpen(cliChatBody(t, map[string]any{
		"repo_path":  rig.repo,
		"session_id": sess.ID,
		"prompt":     "second prompt",
	}))
	second := cliChatResult(t, status, resp)
	if second["queued"] != true || second["started"] != false {
		t.Fatalf("second open queued/started = %v/%v, want true/false while first turn is pending",
			second["queued"], second["started"])
	}

	releaseTurn()
	rig.app.waitCLIChatTurns()
}

func TestCLIChatTurnReportsSendFailureAndPanic(t *testing.T) {
	rig := newCLIChatTestRig(t)
	origSend := cliChatSendStream
	t.Cleanup(func() { cliChatSendStream = origSend })

	cliChatSendStream = func(context.Context, *ChatService, string, string) (*CanvasChatSend, error) {
		return nil, errors.New("send exploded")
	}
	rig.app.startCLIChatTurn("cas-error", "hello")
	rig.app.waitCLIChatTurns()
	data, ok := rig.rec.last(CanvasEventChatError)
	if !ok {
		t.Fatal("SendStream failure must emit " + CanvasEventChatError)
	}
	ev, ok := data.(CanvasChatErrorEvent)
	if !ok || !strings.Contains(ev.Error, "send exploded") {
		t.Fatalf("send failure event = %#v, want error containing send exploded", data)
	}
	if cliChatTurnPending("cas-error") {
		t.Fatal("pending marker must clear after a failed turn")
	}

	cliChatSendStream = func(context.Context, *ChatService, string, string) (*CanvasChatSend, error) {
		panic("turn boom")
	}
	rig.app.startCLIChatTurn("cas-panic", "hello")
	rig.app.waitCLIChatTurns()
	data, ok = rig.rec.last(CanvasEventChatError)
	if !ok {
		t.Fatal("SendStream panic must emit " + CanvasEventChatError)
	}
	ev, ok = data.(CanvasChatErrorEvent)
	if !ok || !strings.Contains(ev.Error, "turn boom") {
		t.Fatalf("panic event = %#v, want error containing turn boom", data)
	}
	if cliChatTurnPending("cas-panic") {
		t.Fatal("pending marker must clear after a panicking turn")
	}
}

func TestCLIChatStreamUnsubscribesOnContextCancel(t *testing.T) {
	rig := newCLIChatTestRig(t)
	_, board, err := canvasapi.EnsureProjectBoardForRepo(context.Background(), rig.repo)
	if err != nil {
		t.Fatalf("EnsureProjectBoardForRepo: %v", err)
	}
	sess, err := rig.app.Chat.Start(board.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	startBlockedCLIChatTurn(t, sess.ID)
	base := cliChatFanSubscribers(t, rig.app)

	w := newCLIChatStreamRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil).WithContext(ctx)
	body := cliChatBody(t, map[string]any{"session_id": sess.ID, "follow": true})
	done := make(chan struct{})
	go func() {
		defer close(done)
		rig.app.cliChatStream(w, req, body)
	}()

	// The active turn writes its snapshot after the stream subscribed to the fan.
	waitFor(t, 5*time.Second, func() bool {
		return w.lineCount() >= 1
	}, "stream must subscribe and write the active-turn snapshot")
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stream handler did not return after context cancel")
	}
	if got := cliChatFanSubscribers(t, rig.app); got != base {
		t.Fatalf("fan subscribers after cancel = %d, want %d (clean unsubscribe)", got, base)
	}
}

func cliChatFanSubscribers(t *testing.T, a *App) int {
	t.Helper()
	if a == nil || a.fan == nil {
		return 0
	}
	v := reflect.ValueOf(a.fan)
	if v.Kind() != reflect.Ptr || v.IsNil() {
		t.Fatalf("App.fan = %T, want *events.Multi", a.fan)
	}
	f := v.Elem().FieldByName("emitters")
	if !f.IsValid() || f.Kind() != reflect.Slice {
		t.Fatal("events.Multi has no emitters slice")
	}
	return f.Len()
}

func TestCLIChatStreamValidatesRequest(t *testing.T) {
	rig := newCLIChatTestRig(t)

	w := newCLIChatStreamRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil)
	rig.app.cliChatStream(w, req, []byte(`{"session_id":`))
	if w.status != http.StatusBadRequest {
		t.Fatalf("invalid body status = %d, want 400", w.status)
	}

	w = newCLIChatStreamRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil)
	rig.app.cliChatStream(w, req, []byte(`{}`))
	if w.status != http.StatusBadRequest {
		t.Fatalf("missing session_id status = %d, want 400", w.status)
	}

	w = newCLIChatStreamRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/cli/chat/stream", nil)
	rig.app.cliChatStream(w, req, cliChatBody(t, map[string]any{"session_id": "cas-missing"}))
	if w.status != http.StatusNotFound {
		t.Fatalf("unknown session status = %d, want 404", w.status)
	}
}
