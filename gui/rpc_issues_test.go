//go:build !headless

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/issues"
)

// issueChatCLI returns the repository CLI used to build an isolated issue store.
func issueChatCLI(t *testing.T) string {
	t.Helper()
	bin, err := filepath.Abs(filepath.Join("..", "cli", clirunner.BinBaseName()))
	if err != nil {
		t.Fatalf("resolve fabrik CLI: %v", err)
	}
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("fabrik CLI not built at %s: %v", bin, err)
	}
	return bin
}

// issueChatRepo initializes a throwaway repo-local issue store with the CLI. The
// GUI test process never imports cli/internal; the subprocess owns the fixture.
func issueChatRepo(t *testing.T, bin string) string {
	t.Helper()
	repo := t.TempDir()
	home := t.TempDir()
	cmd := exec.CommandContext(t.Context(), bin, "init", "--yes", "--skip-checks", "--apps", "cursor")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fabrik init: %v\n%s", err, out)
	}
	return repo
}

// issueChatRecorder captures the two event families OpenOrCreateIssueChat emits.
type issueChatRecorder struct {
	mu      sync.Mutex
	created []CanvasChatSessionCreatedEvent
	updated []map[string]any
}

func (r *issueChatRecorder) emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch name {
	case CanvasEventChatSessionCreated:
		if ev, ok := data.(CanvasChatSessionCreatedEvent); ok {
			r.created = append(r.created, ev)
		}
	case "issue-updated":
		if payload, ok := data.(map[string]any); ok {
			r.updated = append(r.updated, payload)
		}
	}
}

func (r *issueChatRecorder) createdEvents() []CanvasChatSessionCreatedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]CanvasChatSessionCreatedEvent(nil), r.created...)
}

func (r *issueChatRecorder) updatedEvents() []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]map[string]any(nil), r.updated...)
}

func newIssueChatService(t *testing.T, bin string, emit events.Emitter) *IssueService {
	t.Helper()
	t.Setenv("FABRIK_BIN", bin)
	return &IssueService{client: issues.NewClient(clirunner.New()), ctx: t.Context(), emit: emit}
}

// TestIssueChatOpenOrCreateReusesOneSession drives the GUI RPC end to end: a
// real issue in a temporary store, two opens, one real cas- chat on a cb- board,
// one session-created event, and the issue-updated notifications the UI needs.
func TestIssueChatOpenOrCreateReusesOneSession(t *testing.T) {
	useTempCanvasDir(t)
	bin := issueChatCLI(t)
	repo := issueChatRepo(t, bin)
	rec := &issueChatRecorder{}
	svc := newIssueChatService(t, bin, events.Func(rec.emit))

	ticket, err := svc.CreateTicket(repo, issues.CreateInput{Title: "Chat anchor", Kind: "task", Priority: 2})
	if err != nil {
		t.Fatalf("CreateTicket: %v", err)
	}

	first, err := svc.OpenOrCreateIssueChat(repo, ticket.ID, "builder")
	if err != nil {
		t.Fatalf("OpenOrCreateIssueChat first: %v", err)
	}
	sessionID, _ := first["session_id"].(string)
	boardID, _ := first["board_id"].(string)
	if !strings.HasPrefix(sessionID, "cas-") {
		t.Fatalf("session_id = %q, want a cas- chat id", sessionID)
	}
	if !strings.HasPrefix(boardID, "cb-") {
		t.Fatalf("board_id = %q, want a cb- board id", boardID)
	}
	if created, _ := first["created"].(bool); !created {
		t.Fatalf("first open created = %v, want true", first["created"])
	}
	if got := first["issue_id"]; got != ticket.ID {
		t.Fatalf("issue_id = %v, want %s", got, ticket.ID)
	}
	if got := first["assignee"]; got != "builder" {
		t.Fatalf("assignee = %v, want builder", got)
	}
	if got := first["repo_path"]; got != repo {
		t.Fatalf("repo_path = %v, want %s", got, repo)
	}

	created := rec.createdEvents()
	if len(created) != 1 {
		t.Fatalf("session-created events = %d, want exactly one", len(created))
	}
	ev := created[0]
	if ev.SessionID != sessionID || ev.BoardID != boardID || ev.RepoPath != repo {
		t.Fatalf("session-created payload = %+v, want session %s board %s repo %s", ev, sessionID, boardID, repo)
	}
	if ev.Title != ticket.Title || strings.TrimSpace(ev.Provider) == "" {
		t.Fatalf("session-created title/provider = %q/%q, want %q and a provider", ev.Title, ev.Provider, ticket.Title)
	}

	second, err := svc.OpenOrCreateIssueChat(repo, ticket.ID, "tester")
	if err != nil {
		t.Fatalf("OpenOrCreateIssueChat second: %v", err)
	}
	if second["session_id"] != sessionID || second["board_id"] != boardID {
		t.Fatalf("second open session/board = %v/%v, want %s/%s", second["session_id"], second["board_id"], sessionID, boardID)
	}
	if created, _ := second["created"].(bool); created {
		t.Fatal("second open recreated the chat, want the same thread")
	}
	if got := len(rec.createdEvents()); got != 1 {
		t.Fatalf("session-created events after second open = %d, want one", got)
	}

	updated := rec.updatedEvents()
	if len(updated) < 2 {
		t.Fatalf("issue-updated events = %d, want one per open", len(updated))
	}
	last := updated[len(updated)-1]
	if last["issue_id"] != ticket.ID || last["chat_opened"] != true {
		t.Fatalf("last issue-updated payload = %v, want chat_opened for %s", last, ticket.ID)
	}
}

// TestAddDependencyEmitsIssueUpdated: adding a dependency mutates the blocked
// issue's lane, so the GUI must receive the same issue-updated event the other
// issue mutations emit.
func TestAddDependencyEmitsIssueUpdated(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".fabrik", "issues.db"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	rec := &issueChatRecorder{}
	svc := &IssueService{client: issues.NewClient(clirunner.New()), ctx: t.Context(), emit: events.Func(rec.emit)}

	blocked, err := svc.CreateTicket(repo, issues.CreateInput{Title: "Blocked ticket", Kind: "task", Priority: 2})
	if err != nil {
		t.Fatalf("CreateTicket blocked: %v", err)
	}
	blocker, err := svc.CreateTicket(repo, issues.CreateInput{Title: "Blocker ticket", Kind: "task", Priority: 2})
	if err != nil {
		t.Fatalf("CreateTicket blocker: %v", err)
	}

	if err := svc.AddDependency(repo, blocked.ID, blocker.ID, "blocks"); err != nil {
		t.Fatalf("AddDependency: %v", err)
	}
	updated := rec.updatedEvents()
	if len(updated) != 1 {
		t.Fatalf("issue-updated events = %d, want 1", len(updated))
	}
	if updated[0]["issue_id"] != blocked.ID {
		t.Fatalf("issue-updated issue_id = %v, want %s", updated[0]["issue_id"], blocked.ID)
	}
	if updated[0]["repo_path"] != repo {
		t.Fatalf("issue-updated repo_path = %v, want %s", updated[0]["repo_path"], repo)
	}
}

// TestIssueChatOpenOrCreateMissingIssue keeps a bad ticket id from becoming a
// phantom chat: the store lookup fails before any project, board or session is
// created.
func TestIssueChatOpenOrCreateMissingIssue(t *testing.T) {
	useTempCanvasDir(t)
	bin := issueChatCLI(t)
	repo := issueChatRepo(t, bin)
	rec := &issueChatRecorder{}
	svc := newIssueChatService(t, bin, events.Func(rec.emit))

	_, err := svc.OpenOrCreateIssueChat(repo, "f-does-not-exist", "")
	if err == nil {
		t.Fatal("OpenOrCreateIssueChat missing issue: want an error")
	}
	if !strings.Contains(err.Error(), "ticket f-does-not-exist") {
		t.Fatalf("missing issue error = %v, want it to name the ticket", err)
	}
	if got := len(rec.createdEvents()); got != 0 {
		t.Fatalf("session-created events = %d, want none for a missing issue", got)
	}
}

// TestIssueChatCreateRequestKeyIsIdempotent retries the GUI ticket create with
// one request key: identical retries hand back the original issue, while a
// conflicting payload with the same key returns a conflict error.
func TestIssueChatCreateRequestKeyIsIdempotent(t *testing.T) {
	useTempCanvasDir(t)
	bin := issueChatCLI(t)
	repo := issueChatRepo(t, bin)
	svc := newIssueChatService(t, bin, events.Nop())

	in := issues.CreateInput{RequestKey: "issue-chat-request-1", Title: "Chat-created ticket", Kind: "task", Priority: 2}
	first, err := svc.CreateTicket(repo, in)
	if err != nil {
		t.Fatalf("CreateTicket first: %v", err)
	}
	second, err := svc.CreateTicket(repo, in)
	if err != nil {
		t.Fatalf("CreateTicket retry: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("retry id = %s, want original %s", second.ID, first.ID)
	}
	if second.Title != first.Title {
		t.Fatalf("retry title = %q, want original %q", second.Title, first.Title)
	}

	conflict := in
	conflict.Title = "Chat-created ticket (retry)"
	_, err = svc.CreateTicket(repo, conflict)
	if err == nil {
		t.Fatal("CreateTicket conflict: want error for reused request key with different title")
	}
	if !strings.Contains(err.Error(), "conflicts with existing issue") || !strings.Contains(err.Error(), first.ID) {
		t.Fatalf("CreateTicket conflict error = %v, want conflict referencing %s", err, first.ID)
	}

	list, err := svc.List(repo)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != first.ID {
		t.Fatalf("issues = %+v, want exactly the one created request-key issue %s", list, first.ID)
	}
}
