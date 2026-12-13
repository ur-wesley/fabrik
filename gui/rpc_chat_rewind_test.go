//go:build !headless

package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// rewindTestApp starts one idle chat session on a temp canvas dir and returns the app with an event recorder.
func rewindTestApp(t *testing.T) (*App, *chatQueueRecorder, *CanvasACPSession) {
	t.Helper()
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	p, err := app.Canvas.CreateProject("Rewind", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	return app, rec, sess
}

// homeChangeRecorder counts the home-changed events a window would receive.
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

// watchHomeChanges points the app's chat service at a recorder for home-changed events.
func watchHomeChanges(app *App) *homeChangeRecorder {
	rec := &homeChangeRecorder{}
	app.Chat.emit = events.Func(rec.emit)
	return rec
}

// TestChatServiceRewindRoundTrip: a rewind through ChatService drops the targeted user message and everything after
// it, hands the removed body back for the composer, and leaves files alone when restoreFiles is off.
func TestChatServiceRewindRoundTrip(t *testing.T) {
	app, _, sess := rewindTestApp(t)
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

	res, err := app.Chat.Rewind(sess.ID, target.ID, false)
	if err != nil {
		t.Fatalf("Chat.Rewind: %v", err)
	}
	if res == nil {
		t.Fatal("Chat.Rewind returned no result")
	}
	if res.Body != "second" {
		t.Fatalf("rewind body = %q, want %q", res.Body, "second")
	}
	if res.Session.ID != sess.ID {
		t.Fatalf("rewind session = %+v, want session %s", res.Session, sess.ID)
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

	// A turn without a checkpoint (no git repository here) reports no changes instead of failing.
	changes, err := app.Chat.TurnChanges(sess.ID, after[0].ID)
	if err != nil {
		t.Fatalf("Chat.TurnChanges: %v", err)
	}
	if changes == nil {
		t.Fatal("Chat.TurnChanges returned no result")
	}
	if changes.Available {
		t.Fatalf("Chat.TurnChanges available = true, want false without a checkpoint")
	}
	if len(changes.Files) != 0 {
		t.Fatalf("Chat.TurnChanges files = %+v, want none without a checkpoint", changes.Files)
	}
}

// TestChatServiceRewindWithFilesEmitsHomeChanged: a rewind that restores files tells every window, so open file views
// refresh instead of showing content the rewind just replaced.
func TestChatServiceRewindWithFilesEmitsHomeChanged(t *testing.T) {
	app, _, sess := rewindTestApp(t)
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

// TestChatServiceForkAndSetProvider: forking copies the transcript into a new replaying session, and switching the
// provider marks the session for a replay instead of leaving the stale provider conversation in place.
func TestChatServiceForkAndSetProvider(t *testing.T) {
	app, _, sess := rewindTestApp(t)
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
	if !fork.ReplayPending {
		t.Fatalf("fork = %+v, want replay_pending so its first turn replays the copied transcript", fork)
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
	if !switched.ReplayPending {
		t.Fatalf("switched session = %+v, want replay_pending", switched)
	}
	if switched.ProviderSessionID != "" {
		t.Fatalf("switched session provider_session_id = %q, want it cleared", switched.ProviderSessionID)
	}
}

// TestChatServiceUndoTurnRejectsBadPathsJSON: a malformed path selection fails before any file is touched.
func TestChatServiceUndoTurnRejectsBadPathsJSON(t *testing.T) {
	app, _, sess := rewindTestApp(t)
	watchHomeChanges(app)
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
}

// TestCanvasTurnChangesCarriesRepoRoot: the mapping into the Wails payload keeps the checkpoint repository root, so the
// review dialog can apply a hunk to the right repository.
func TestCanvasTurnChangesCarriesRepoRoot(t *testing.T) {
	out := newCanvasTurnChanges(canvasapi.TurnChanges{
		Available: true,
		RepoRoot:  "/repo/root",
		Diff:      "diff --git a/a.txt b/a.txt",
		Truncated: true,
	})
	if out.RepoRoot != "/repo/root" {
		t.Fatalf("repo_root = %q, want the checkpoint repository root", out.RepoRoot)
	}
	if !out.Available || !out.Truncated || out.Diff == "" {
		t.Fatalf("turn changes = %+v, want the checkpoint's fields mapped through", out)
	}
	if empty := newCanvasTurnChanges(canvasapi.TurnChanges{}); empty.RepoRoot != "" || empty.Available {
		t.Fatalf("a turn without a checkpoint = %+v, want an empty repo root", empty)
	}
}

// sessionEventRecorder records the session-created events a window would receive.
type sessionEventRecorder struct {
	mu     sync.Mutex
	events []CanvasChatSessionCreatedEvent
}

func (r *sessionEventRecorder) emit(name string, data any) {
	if name != CanvasEventChatSessionCreated {
		return
	}
	ev, ok := data.(CanvasChatSessionCreatedEvent)
	if !ok {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
}

func (r *sessionEventRecorder) sessionIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.events))
	for _, ev := range r.events {
		out = append(out, ev.SessionID)
	}
	return out
}

func (r *sessionEventRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = nil
}

// TestRewindAndProviderSwitchAnnounceSession: a rewind and a provider switch change a session other windows already
// show, so each must announce it the way Fork does instead of leaving those windows stale.
func TestRewindAndProviderSwitchAnnounceSession(t *testing.T) {
	useTempCanvasDir(t)
	rec := &sessionEventRecorder{}
	app := NewApp(events.Func(rec.emit))
	p, err := app.Canvas.CreateProject("Rewind", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	if _, err := app.Chat.Send(context.Background(), sess.ID, "turn"); err != nil {
		t.Fatalf("Chat.Send: %v", err)
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) < 2 {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}

	rec.reset()
	if _, err := app.Chat.Rewind(sess.ID, hist[0].ID, false); err != nil {
		t.Fatalf("Chat.Rewind: %v", err)
	}
	if ids := rec.sessionIDs(); len(ids) != 1 || ids[0] != sess.ID {
		t.Fatalf("rewind announced %v, want exactly one event for %s", ids, sess.ID)
	}

	rec.reset()
	if _, err := app.Chat.SetProvider(sess.ID, "opencode", "fake-reasoner"); err != nil {
		t.Fatalf("Chat.SetProvider: %v", err)
	}
	if ids := rec.sessionIDs(); len(ids) != 1 || ids[0] != sess.ID {
		t.Fatalf("provider switch announced %v, want exactly one event for %s", ids, sess.ID)
	}
}

// TestRewindPausesQueuedMessage: a queued message parked behind the turn a rewind cuts stays queued instead of
// running afterwards, and the rewind announces the pause so the chips show it.
func TestRewindPausesQueuedMessage(t *testing.T) {
	app, rec, sess := chatQueueTestApp(t)
	if _, err := app.Chat.Send(context.Background(), sess.ID, "first"); err != nil {
		t.Fatalf("Chat.Send: %v", err)
	}
	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) < 2 {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}
	// Enqueued through canvasapi so no drain starts: the message waits parked for the rewind to pause.
	parked, _, err := canvasapi.EnqueueChat(sess.ID, "queued", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat: %v", err)
	}

	if _, err := app.Chat.Rewind(sess.ID, hist[0].ID, false); err != nil {
		t.Fatalf("Chat.Rewind: %v", err)
	}

	// The queue must be paused with the parked message still in it.
	queue, err := app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue: %v", err)
	}
	if !queue.Paused {
		t.Fatalf("queue = %+v, want paused after rewind", queue)
	}
	if len(queue.Items) != 1 || queue.Items[0].ID != parked.ID {
		t.Fatalf("queue items = %+v, want the parked item %s", queue.Items, parked.ID)
	}

	// The rewind must emit the paused queue so the chips show it.
	ev, ok := rec.lastQueue()
	if !ok {
		t.Fatal("a rewind with a parked message must emit " + CanvasEventChatQueue)
	}
	if !ev.Paused {
		t.Fatalf("queue event = %+v, want paused=true after rewind", ev)
	}
	if len(ev.Items) != 1 || ev.Items[0].ID != parked.ID {
		t.Fatalf("queue event items = %+v, want the parked item %s", ev.Items, parked.ID)
	}

	// The parked message must NOT have run: no drain may start on rewind.
	time.Sleep(300 * time.Millisecond)
	if n := rec.doneCount(); n != 0 {
		t.Fatalf("done events = %d, want none: a rewind must not auto-send the queued message", n)
	}
	if ids := rec.startedIDs(); len(ids) != 0 {
		t.Fatalf("started ids = %v, want none: a rewind must not drain the queue", ids)
	}
	bodies := chatUserBodies(t, app, sess.ID)
	for _, b := range bodies {
		if b == "queued" {
			t.Fatalf("user history = %v, queued message must stay queued after rewind", bodies)
		}
	}
}

// rewindEventRecorder records the artifact, history-changed, session-created,
// queue and home-changed events a window would receive.
type rewindEventRecorder struct {
	mu        sync.Mutex
	artifacts []CanvasChatArtifactsChangedEvent
	histories []CanvasChatHistoryChangedEvent
	sessions  []CanvasChatSessionCreatedEvent
	queues    []CanvasChatQueueEvent
	home      int
}

func (r *rewindEventRecorder) emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch name {
	case CanvasEventChatArtifactsChanged:
		if ev, ok := data.(CanvasChatArtifactsChangedEvent); ok {
			r.artifacts = append(r.artifacts, ev)
		}
	case CanvasEventChatHistoryChanged:
		if ev, ok := data.(CanvasChatHistoryChangedEvent); ok {
			r.histories = append(r.histories, ev)
		}
	case CanvasEventChatSessionCreated:
		if ev, ok := data.(CanvasChatSessionCreatedEvent); ok {
			r.sessions = append(r.sessions, ev)
		}
	case CanvasEventChatQueue:
		if ev, ok := data.(CanvasChatQueueEvent); ok {
			r.queues = append(r.queues, ev)
		}
	case HomeEventChanged:
		r.home++
	}
}

func (r *rewindEventRecorder) emitter() events.Emitter { return events.Func(r.emit) }

// TestChatServiceRewindPreviewCountsTurns: previewing a rewind reports how many
// turns would be cut, with a non-nil file list the dialog can range over.
func TestChatServiceRewindPreviewCountsTurns(t *testing.T) {
	useTempCanvasDir(t)
	rec := &rewindEventRecorder{}
	app := NewApp(rec.emitter())
	p, err := app.Canvas.CreateProject("Rewind", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "[]")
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
		t.Fatal("preview files must be non-nil, even with no checkpoint")
	}
	if len(prev.Files) != 0 {
		t.Fatalf("preview files = %+v, want none without a checkpoint", prev.Files)
	}
	if prev.HasCheckpoint {
		t.Fatalf("preview = %+v, want has_checkpoint=false without a git repository", prev)
	}

	// Previewing the first turn cuts both turns.
	first, err := app.Chat.RewindPreview(sess.ID, hist[0].ID)
	if err != nil {
		t.Fatalf("Chat.RewindPreview first: %v", err)
	}
	if first.DroppedTurns != 2 {
		t.Fatalf("dropped_turns = %d, want 2 for the first turn", first.DroppedTurns)
	}
	if first.Files == nil {
		t.Fatal("preview files must be non-nil")
	}

	// A preview never touches history.
	if after, err := app.Chat.History(sess.ID, -1); err != nil || len(after) != len(hist) {
		t.Fatalf("history after preview has %d messages, err = %v, want %d", len(after), err, len(hist))
	}
}

// TestChatServiceRestoreFilesFromKeepsHistory: restoring files without cutting
// history leaves the transcript intact and reports a non-nil path list. With a
// checkpoint it restores files and tells every window; without one it restores
// nothing and emits nothing.
func TestChatServiceRestoreFilesFromKeepsHistory(t *testing.T) {
	app, _, sess := rewindTestApp(t)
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
	// No git repository here, so nothing restores and no window is told.
	if len(restored) != 0 {
		t.Fatalf("restored = %v, want none without a checkpoint", restored)
	}
	if got := home.count(); got != 0 {
		t.Fatalf("home-changed events = %d, want none when nothing restored", got)
	}
	if after, err := app.Chat.History(sess.ID, -1); err != nil || len(after) != len(hist) {
		t.Fatalf("history after restore has %d messages, err = %v, want %d intact", len(after), err, len(hist))
	}
}

// TestChatServiceRewindEmitsArtifactsAndHistory: a rewind tells artifact cards
// to drop the cut turns, tells sidebars and remote viewers the history changed,
// and reports how many turns it dropped.
func TestChatServiceRewindEmitsArtifactsAndHistory(t *testing.T) {
	useTempCanvasDir(t)
	rec := &rewindEventRecorder{}
	app := NewApp(rec.emitter())
	p, err := app.Canvas.CreateProject("Rewind", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", "[]")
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
	target := hist[0]

	res, err := app.Chat.Rewind(sess.ID, target.ID, false)
	if err != nil {
		t.Fatalf("Chat.Rewind: %v", err)
	}
	if res == nil {
		t.Fatal("Chat.Rewind returned no result")
	}
	if res.DroppedTurns != 2 {
		t.Fatalf("dropped_turns = %d, want 2 for a rewind from the first turn", res.DroppedTurns)
	}
	if res.RestoredPaths == nil {
		t.Fatal("restored paths must be non-nil")
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.artifacts) == 0 || rec.artifacts[len(rec.artifacts)-1].SessionID != sess.ID {
		t.Fatalf("artifacts events = %+v, want one for session %s", rec.artifacts, sess.ID)
	}
	if len(rec.histories) == 0 {
		t.Fatalf("history events = %+v, want a history-changed event", rec.histories)
	}
	got := rec.histories[len(rec.histories)-1]
	if got.SessionID != sess.ID || got.BoardID != b.ID || got.Reason != "rewind" {
		t.Fatalf("history event = %+v, want session %s board %s reason rewind", got, sess.ID, b.ID)
	}
}
