//go:build !headless

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// TestChatStartEmitsSessionCreatedForEveryVariant: every Start variant announces the new session, so windows that
// did not start it refresh their chat list. The payload carries the repo, so remote attribution can scope it.
func TestChatStartEmitsSessionCreatedForEveryVariant(t *testing.T) {
	useTempCanvasDir(t)
	var mu sync.Mutex
	var created []map[string]any
	emitter := events.Func(func(name string, data any) {
		if name != CanvasEventChatSessionCreated {
			return
		}
		raw, _ := json.Marshal(data)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		mu.Lock()
		created = append(created, m)
		mu.Unlock()
	})
	app := NewApp(emitter)
	repo := filepath.Join(t.TempDir(), "created")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	p, err := app.Canvas.CreateProject("Created", repo)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}

	starts := map[string]func() (*CanvasACPSession, error){
		"Start": func() (*CanvasACPSession, error) {
			return app.Chat.Start(b.ID, "opencode", "fake-default", "[]")
		},
		"StartWithOptions": func() (*CanvasACPSession, error) {
			return app.Chat.StartWithOptions(b.ID, "opencode", "fake-default", "[]", "", "", "")
		},
		"StartWithToolsOptions": func() (*CanvasACPSession, error) {
			return app.Chat.StartWithToolsOptions(b.ID, "opencode", "fake-default", "[]", "", "", "", "{}")
		},
	}
	for _, name := range []string{"Start", "StartWithOptions", "StartWithToolsOptions"} {
		sess, err := starts[name]()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		mu.Lock()
		if len(created) == 0 {
			mu.Unlock()
			t.Fatalf("%s: no %s event emitted", name, CanvasEventChatSessionCreated)
		}
		got := created[len(created)-1]
		mu.Unlock()
		if got["session_id"] != sess.ID || got["board_id"] != b.ID || got["repo_path"] != repo ||
			got["provider"] != "opencode" {
			t.Fatalf("%s: session-created payload = %v, want session %s board %s repo %s", name, got, sess.ID, b.ID, repo)
		}
	}
}

// TestChatSessionCreatedAttributedToItsRepo: the session-created event names its repo, so the remote scoper
// attributes it to that repo. A device scoped to another project does not receive it.
func TestChatSessionCreatedAttributedToItsRepo(t *testing.T) {
	useTempCanvasDir(t)
	core := newResolverCore(t)
	scope := remoteEventScope(newAccessResolver(core))

	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	for _, d := range []string{repoA, repoB} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	pB, err := core.Canvas.CreateProject("Scope B", repoB)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	bB, err := core.Canvas.CreateBoard(pB.ID, "board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	data := json.RawMessage(`{"session_id":"sess-b","board_id":"` + bB.ID + `","repo_path":"` +
		jsonEscape(repoB) + `","title":"t","provider":"opencode"}`)
	gotRepo, gotGlobal, err := scope(CanvasEventChatSessionCreated, data)
	if err != nil || gotGlobal || gotRepo != repoB {
		t.Fatalf("session-created for B: repo %q global %v err %v, want repo %q", gotRepo, gotGlobal, err, repoB)
	}
	if allowed := repoAllowedBy(gotRepo, allowOnly(repoA)); allowed {
		t.Fatal("device scoped to A must not receive a session created in B")
	}
}

// TestChatErrorPayloadMarksRejectedSends: an error before any patch of a send carries no turn id and is marked
// rejected, so it does not read as the end of a running turn. An error mid-turn carries the turn's id.
func TestChatErrorPayloadMarksRejectedSends(t *testing.T) {
	rejected := chatErrorPayload("sess-1", "board-1", "/repo", "t", "", "a send is already running")
	if !rejected.Rejected || rejected.TurnID != "" {
		t.Fatalf("id-less error = %+v, want rejected with no turn id", rejected)
	}
	midTurn := chatErrorPayload("sess-1", "board-1", "/repo", "t", "2026-12-02T10:00:00Z", "boom")
	if midTurn.Rejected || midTurn.TurnID != "2026-12-02T10:00:00Z" {
		t.Fatalf("mid-turn error = %+v, want its turn id and not rejected", midTurn)
	}
}

// TestSendErrorTurnIDNamesOnlyTurnErrors: a failure after the send began its turn is stamped with that turn and is
// not rejected, so the window following it ends the turn. A send that found the session busy names no turn and is
// rejected, so it cannot end the running one (ruling R32).
func TestSendErrorTurnIDNamesOnlyTurnErrors(t *testing.T) {
	turnErr := &canvasapi.TurnError{TurnID: "2026-12-02T10:00:00Z", Err: errors.New("disk full")}
	if got := sendErrorTurnID(fmt.Errorf("send: %w", turnErr), ""); got != turnErr.TurnID {
		t.Fatalf("turn error id = %q, want %q", got, turnErr.TurnID)
	}
	failed := chatErrorPayload("sess-1", "board-1", "/repo", "t", sendErrorTurnID(turnErr, ""), turnErr.Error())
	if failed.Rejected || failed.TurnID != turnErr.TurnID {
		t.Fatalf("append failure = %+v, want its turn id and not rejected", failed)
	}

	busy := canvasapi.ErrTurnInFlight
	if got := sendErrorTurnID(busy, ""); got != "" {
		t.Fatalf("in-flight conflict named turn %q, want none", got)
	}
	refused := chatErrorPayload("sess-1", "board-1", "/repo", "t", sendErrorTurnID(busy, ""), busy.Error())
	if !refused.Rejected || refused.TurnID != "" {
		t.Fatalf("in-flight conflict = %+v, want rejected with no turn id", refused)
	}
}
