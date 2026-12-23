//go:build !headless

package main

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

func rewindTestApp(t *testing.T) (*App, *chatQueueRecorder, *CanvasACPSession, *t3TestFakeT3) {
	t.Helper()
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	fake, _ := attachTestT3App(t, app)
	p, err := app.Canvas.CreateProject("Rewind", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "{}")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	return app, rec, sess, fake
}

type homeChangeRecorder struct {
	mu      sync.Mutex
	changes int
}

func (r *homeChangeRecorder) emit(name string, data any) {
	if name != HomeEventChanged {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.changes++
}

func (r *homeChangeRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changes
}

func watchHomeChanges(app *App) *homeChangeRecorder {
	rec := &homeChangeRecorder{}
	app.Chat.emit = events.Func(rec.emit)
	return rec
}

func TestChatServiceRewindRoundTrip(t *testing.T) {
	app, _, sess, fake := rewindTestApp(t)
	home := watchHomeChanges(app)

	for _, body := range []string{"first", "second"} {
		if _, err := app.Chat.Send(context.Background(), sess.ID, body); err != nil {
			t.Fatalf("Chat.Send %q: %v", body, err)
		}
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil {
		t.Fatalf("Chat.History: %v", err)
	}
	if len(hist) != 4 {
		t.Fatalf("history = %+v, want two turns with four messages", hist)
	}
	target := hist[2]
	if target.Role != "user" || target.Body != "second" {
		t.Fatalf("history[2] = %+v, want the second user message", target)
	}

	fake.mu.Lock()
	fake.turnDiffRepo = "/repo/root"
	fake.turnDiffText = "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-old\n+new\n"
	fake.mu.Unlock()

	changes, err := app.Chat.TurnChanges(sess.ID, hist[0].ID)
	if err != nil {
		t.Fatalf("Chat.TurnChanges: %v", err)
	}
	if changes == nil || !changes.Available || changes.RepoRoot != "/repo/root" || len(changes.Files) != 1 {
		t.Fatalf("Chat.TurnChanges = %+v", changes)
	}

	res, err := app.Chat.Rewind(sess.ID, target.ID, false)
	if err != nil {
		t.Fatalf("Chat.Rewind: %v", err)
	}
	if res == nil || res.Session.ID != sess.ID || res.RestoredPaths == nil {
		t.Fatalf("Chat.Rewind = %+v", res)
	}
	after, err := app.Chat.History(sess.ID, -1)
	if err != nil {
		t.Fatalf("Chat.History after rewind: %v", err)
	}
	if len(after) != len(hist)-2 {
		t.Fatalf("history after rewind has %d messages, want %d", len(after), len(hist)-2)
	}
	if got := home.count(); got != 0 {
		t.Fatalf("home-changed events = %d, want none for a rewind that restores no files", got)
	}
}

func TestChatServiceRewindWithFilesEmitsHomeChanged(t *testing.T) {
	app, _, sess, _ := rewindTestApp(t)
	home := watchHomeChanges(app)

	if _, err := app.Chat.Send(context.Background(), sess.ID, "only turn"); err != nil {
		t.Fatalf("Chat.Send: %v", err)
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil {
		t.Fatalf("Chat.History: %v", err)
	}
	if len(hist) != 2 || hist[0].Role != "user" {
		t.Fatalf("history = %+v, want one turn", hist)
	}

	if _, err := app.Chat.Rewind(sess.ID, hist[0].ID, true); err != nil {
		t.Fatalf("Chat.Rewind: %v", err)
	}
	if got := home.count(); got == 0 {
		t.Fatal("a rewind with restoreFiles must emit " + HomeEventChanged)
	}
	if after, err := app.Chat.History(sess.ID, -1); err != nil || len(after) != 0 {
		t.Fatalf("history after rewind = %+v, err = %v, want empty", after, err)
	}
}

func TestChatServiceForkAndSetProvider(t *testing.T) {
	app, _, sess, _ := rewindTestApp(t)
	if _, err := app.Chat.Send(context.Background(), sess.ID, "fork me"); err != nil {
		t.Fatalf("Chat.Send: %v", err)
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) < 2 {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}

	fork, err := app.Chat.Fork(sess.ID, hist[1].ID)
	if err != nil {
		t.Fatalf("Chat.Fork: %v", err)
	}
	if fork == nil || fork.ID == "" || fork.ID == sess.ID {
		t.Fatalf("Chat.Fork returned %+v, want a new session", fork)
	}
	if copied, err := app.Chat.History(fork.ID, -1); err != nil || len(copied) != 2 {
		t.Fatalf("fork history = %+v, err = %v, want the copied turn", copied, err)
	}

	switched, err := app.Chat.SetProvider(sess.ID, "opencode", "fake-reasoner")
	if err != nil {
		t.Fatalf("Chat.SetProvider: %v", err)
	}
	if switched == nil || switched.Model != "fake-reasoner" {
		t.Fatalf("SetProvider returned %+v, want model fake-reasoner", switched)
	}
}

func TestChatServiceUndoTurnRejectsBadPathsJSONAndPartialPaths(t *testing.T) {
	app, _, sess, _ := rewindTestApp(t)
	home := watchHomeChanges(app)
	if _, err := app.Chat.Send(context.Background(), sess.ID, "turn"); err != nil {
		t.Fatalf("Chat.Send: %v", err)
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) == 0 {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}
	if _, err := app.Chat.UndoTurn(sess.ID, hist[0].ID, "{not json"); err == nil {
		t.Fatal("UndoTurn must reject a malformed paths json")
	}
	if _, err := app.Chat.UndoTurn(sess.ID, hist[0].ID, `["a.txt"]`); err == nil ||
		!strings.Contains(err.Error(), "per-file partial undo is not supported") {
		t.Fatalf("UndoTurn partial paths err = %v, want explicit unsupported error", err)
	}
	restored, err := app.Chat.UndoTurn(sess.ID, hist[0].ID, "[]")
	if err != nil {
		t.Fatalf("UndoTurn full turn: %v", err)
	}
	if restored == nil {
		t.Fatal("UndoTurn must return non-nil slice")
	}
	if home.count() == 0 {
		t.Fatal("UndoTurn must emit HomeEventChanged")
	}
}

type rewindEventRecorder struct {
	mu        sync.Mutex
	histories []CanvasChatHistoryChangedEvent
	sessions  []CanvasChatSessionCreatedEvent
	home      int
}

func (r *rewindEventRecorder) emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch name {
	case CanvasEventChatHistoryChanged:
		if ev, ok := data.(CanvasChatHistoryChangedEvent); ok {
			r.histories = append(r.histories, ev)
		}
	case CanvasEventChatSessionCreated:
		if ev, ok := data.(CanvasChatSessionCreatedEvent); ok {
			r.sessions = append(r.sessions, ev)
		}
	case HomeEventChanged:
		r.home++
	}
}

func (r *rewindEventRecorder) emitter() events.Emitter { return events.Func(r.emit) }

func TestChatServiceRewindPreviewCountsTurns(t *testing.T) {
	useTempCanvasDir(t)
	rec := &rewindEventRecorder{}
	app := NewApp(rec.emitter())
	attachTestT3App(t, app)
	p, err := app.Canvas.CreateProject("Rewind", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "{}")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	for _, body := range []string{"first", "second"} {
		if _, err := app.Chat.Send(context.Background(), sess.ID, body); err != nil {
			t.Fatalf("Chat.Send %q: %v", body, err)
		}
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) != 4 {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}
	target := hist[2]
	if target.Role != "user" || target.Body != "second" {
		t.Fatalf("history[2] = %+v, want the second user message", target)
	}

	prev, err := app.Chat.RewindPreview(sess.ID, target.ID)
	if err != nil {
		t.Fatalf("Chat.RewindPreview: %v", err)
	}
	if prev == nil {
		t.Fatal("Chat.RewindPreview returned no result")
	}
	if prev.DroppedTurns != 1 {
		t.Fatalf("dropped_turns = %d, want 1 for the second turn", prev.DroppedTurns)
	}
	if prev.Files == nil {
		t.Fatal("preview files must be non-nil")
	}
	if !prev.HasCheckpoint {
		t.Fatalf("preview = %+v, want has_checkpoint=true", prev)
	}

	first, err := app.Chat.RewindPreview(sess.ID, hist[0].ID)
	if err != nil {
		t.Fatalf("Chat.RewindPreview first: %v", err)
	}
	if first.DroppedTurns != 2 {
		t.Fatalf("dropped_turns = %d, want 2 for the first turn", first.DroppedTurns)
	}

	if after, err := app.Chat.History(sess.ID, -1); err != nil || len(after) != len(hist) {
		t.Fatalf("history after preview has %d messages, err = %v, want %d", len(after), err, len(hist))
	}
}

func TestChatServiceRestoreFilesFromEmitsHomeChanged(t *testing.T) {
	app, _, sess, _ := rewindTestApp(t)
	home := watchHomeChanges(app)

	if _, err := app.Chat.Send(context.Background(), sess.ID, "only turn"); err != nil {
		t.Fatalf("Chat.Send: %v", err)
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) != 2 {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}

	restored, err := app.Chat.RestoreFilesFrom(sess.ID, hist[0].ID)
	if err != nil {
		t.Fatalf("Chat.RestoreFilesFrom: %v", err)
	}
	if restored == nil {
		t.Fatal("restored paths must be non-nil")
	}
	if got := home.count(); got == 0 {
		t.Fatalf("home-changed events = %d, want >= 1", got)
	}
}

func TestChatServiceRewindAndProviderSwitchEvents(t *testing.T) {
	useTempCanvasDir(t)
	rec := &rewindEventRecorder{}
	app := NewApp(rec.emitter())
	attachTestT3App(t, app)
	p, err := app.Canvas.CreateProject("Rewind", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "{}")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	for _, body := range []string{"first", "second"} {
		if _, err := app.Chat.Send(context.Background(), sess.ID, body); err != nil {
			t.Fatalf("Chat.Send %q: %v", body, err)
		}
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) != 4 {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}

	res, err := app.Chat.Rewind(sess.ID, hist[0].ID, false)
	if err != nil {
		t.Fatalf("Chat.Rewind: %v", err)
	}
	if res == nil || res.RestoredPaths == nil {
		t.Fatalf("Chat.Rewind = %+v", res)
	}

	rec.mu.Lock()
	histLen := len(rec.histories)
	var lastHist CanvasChatHistoryChangedEvent
	if histLen > 0 {
		lastHist = rec.histories[histLen-1]
	}
	sessBefore := len(rec.sessions)
	rec.mu.Unlock()

	if histLen == 0 || lastHist.SessionID != sess.ID || lastHist.BoardID != b.ID || lastHist.Reason != "rewind" {
		t.Fatalf("history event = %+v (len=%d), want session %s board %s reason rewind", lastHist, histLen, sess.ID, b.ID)
	}

	if _, err := app.Chat.SetProvider(sess.ID, "opencode", "fake-reasoner"); err != nil {
		t.Fatalf("Chat.SetProvider: %v", err)
	}
	rec.mu.Lock()
	sessAfter := len(rec.sessions)
	rec.mu.Unlock()
	if sessAfter <= sessBefore {
		t.Fatal("SetProvider must announce session via CanvasEventChatSessionCreated")
	}
}
