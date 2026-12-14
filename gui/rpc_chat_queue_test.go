//go:build !headless

package main

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// chatQueueRecorder records the chat events a window would receive.
type chatQueueRecorder struct {
	mu     sync.Mutex
	queues []CanvasChatQueueEvent
	dones  int
	errs   []CanvasChatErrorEvent
}

func (r *chatQueueRecorder) emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch name {
	case CanvasEventChatQueue:
		ev, ok := data.(CanvasChatQueueEvent)
		if !ok {
			return
		}
		r.queues = append(r.queues, ev)
	case CanvasEventChatDone:
		r.dones++
	case CanvasEventChatError:
		if ev, ok := data.(CanvasChatErrorEvent); ok {
			r.errs = append(r.errs, ev)
		}
	}
}

func (r *chatQueueRecorder) emitter() events.Emitter { return events.Func(r.emit) }

func (r *chatQueueRecorder) startedIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.queues))
	for _, ev := range r.queues {
		if ev.StartedID != "" {
			out = append(out, ev.StartedID)
		}
	}
	return out
}

func (r *chatQueueRecorder) doneCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dones
}

func (r *chatQueueRecorder) errorCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.errs)
}

// lastQueue returns the most recent queue event a window would have received.
func (r *chatQueueRecorder) lastQueue() (CanvasChatQueueEvent, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.queues) == 0 {
		return CanvasChatQueueEvent{}, false
	}
	return r.queues[len(r.queues)-1], true
}

// TestQueuedMessageRunsAfterTurnAndEmitsStartedID: a queued message starts on its own, the drain announces the item
// it started, and every queued message still runs as a turn of its own, in queue order.
func TestQueuedMessageRunsAfterTurnAndEmitsStartedID(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)
	p, err := app.Canvas.CreateProject("Queue", "")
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

	first, err := app.Chat.Enqueue(context.Background(), sess.ID, "first", "")
	if err != nil {
		t.Fatalf("Chat.Enqueue first: %v", err)
	}
	if first == nil || first.ID == "" {
		t.Fatalf("Chat.Enqueue first returned %+v, want a queued item", first)
	}
	waitFor(t, 5*time.Second, func() bool {
		for _, id := range rec.startedIDs() {
			if id == first.ID {
				return true
			}
		}
		return false
	}, "the drain must emit "+CanvasEventChatQueue+" with started_id "+first.ID)

	second, err := app.Chat.Enqueue(context.Background(), sess.ID, "second", "")
	if err != nil {
		t.Fatalf("Chat.Enqueue second: %v", err)
	}
	if second == nil || second.ID == "" {
		t.Fatalf("Chat.Enqueue second returned %+v, want a queued item", second)
	}
	waitFor(t, 5*time.Second, func() bool { return rec.doneCount() >= 2 },
		"both queued messages must run as their own turn")

	hist, err := app.Chat.History(sess.ID, 100)
	if err != nil {
		t.Fatalf("Chat.History: %v", err)
	}
	var bodies []string
	for _, m := range hist {
		if m.Role == "user" {
			bodies = append(bodies, m.Body)
		}
	}
	if len(bodies) != 2 || bodies[0] != "first" || bodies[1] != "second" {
		t.Fatalf("user history = %v, want [first second]", bodies)
	}
}

// TestDrainStopsWhenPaused: a queued message whose turn fails stops the drain and pauses the queue, so the message
// behind it stays queued instead of running.
func TestDrainStopsWhenPaused(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)
	p, err := app.Canvas.CreateProject("Queue", "")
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

	// The fake provider rejects an empty prompt, so an attachments-only message fails its turn. A failed turn pauses
	// the queue, which is what must keep the message behind it queued.
	boom, err := app.Chat.Enqueue(context.Background(), sess.ID, "", `[{"name":"boom.txt","mime_type":"text/plain","kind":"file"}]`)
	if err != nil {
		t.Fatalf("Chat.Enqueue boom: %v", err)
	}
	after, err := app.Chat.Enqueue(context.Background(), sess.ID, "after", "")
	if err != nil {
		t.Fatalf("Chat.Enqueue after: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool { return rec.errorCount() >= 1 },
		"the failing turn must emit "+CanvasEventChatError)

	queue, err := app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue: %v", err)
	}
	if !queue.Paused {
		t.Fatalf("queue = %+v, want paused after a failed turn", queue)
	}
	if len(queue.Items) != 1 || queue.Items[0].ID != after.ID || queue.Items[0].Body != "after" {
		t.Fatalf("queue items = %+v, want only %s after the failure", queue.Items, after.ID)
	}
	if queue.StartedID != "" {
		t.Fatalf("ListQueue started_id = %q, want empty", queue.StartedID)
	}

	hist, err := app.Chat.History(sess.ID, 100)
	if err != nil {
		t.Fatalf("Chat.History: %v", err)
	}
	for _, m := range hist {
		if m.Role == "user" && m.Body == "after" {
			t.Fatal("the message behind the failed turn must not have run")
		}
	}
	if ids := rec.startedIDs(); len(ids) != 1 || ids[0] != boom.ID {
		t.Fatalf("started ids = %v, want only the failed item %s", ids, boom.ID)
	}

	// A drain-initiated send that fails pauses the queue in canvasapi; the drain must announce that pause, otherwise
	// a window keeps showing the queue as running.
	waitFor(t, 5*time.Second, func() bool {
		ev, ok := rec.lastQueue()
		return ok && ev.Paused && ev.StartedID == "" && len(ev.Items) == 1 && ev.Items[0].ID == after.ID
	}, "the failed send must emit "+CanvasEventChatQueue+" with paused=true and the remaining item")
}

// TestDrainRequeuesItemWhenTurnIsInFlight: a direct send can grab the turn between the drain's pop and its send, so
// the send fails with ErrTurnInFlight and the queued message never ran. It must go back to the head of the queue, the
// drain must stop, and no chat error may be broadcast for a message that never ran.
func TestDrainRequeuesItemWhenTurnIsInFlight(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)
	p, err := app.Canvas.CreateProject("Queue", "")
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

	// Enqueue through canvasapi so no real drain races this test's drain.
	const attachments = `[{"name":"a.txt","mime_type":"text/plain","kind":"file"}]`
	first, startNow, err := canvasapi.EnqueueChat(sess.ID, "first", attachments)
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat first: %v", err)
	}
	if !startNow {
		t.Fatal("an idle session must signal a start")
	}
	second, _, err := canvasapi.EnqueueChat(sess.ID, "second", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat second: %v", err)
	}

	sends := 0
	app.Chat.drainQueueWith(sess.ID, func(_, _, _ string, _ bool) error {
		sends++
		return fmt.Errorf("fabrik: send: %w", canvasapi.ErrTurnInFlight)
	})
	if sends != 1 {
		t.Fatalf("send calls = %d, want exactly 1 before the drain stops", sends)
	}

	queue, err := app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue: %v", err)
	}
	if len(queue.Items) != 2 {
		t.Fatalf("queue items = %+v, want both messages back in the queue", queue.Items)
	}
	head := queue.Items[0]
	if head.Body != first.Body || head.AttachmentsJSON != first.AttachmentsJSON {
		t.Fatalf("queue head = %+v, want the popped message %+v back at the head", head, first)
	}
	if queue.Items[1].ID != second.ID {
		t.Fatalf("queue tail = %+v, want %s second", queue.Items[1], second.ID)
	}
	if n := rec.errorCount(); n != 0 {
		t.Fatalf("chat errors = %d, want none for a message that never ran", n)
	}

	ev, ok := rec.lastQueue()
	if !ok {
		t.Fatal("the re-queue must emit " + CanvasEventChatQueue)
	}
	if ev.StartedID != "" || ev.Paused || len(ev.Items) != 2 || ev.Items[0].ID != head.ID {
		t.Fatalf("queue event = %+v, want the full list with no started item and not paused", ev)
	}
}

// waitFor polls cond until it holds or timeout expires.
func waitFor(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s", msg)
}

// TestInterruptEmitsPausedQueueEvent: pressing Stop pauses the session's queue, so the window has to learn that from a
// queue event. Without one, the chips keep showing a queue that will never drain and never offer Resume.
func TestInterruptEmitsPausedQueueEvent(t *testing.T) {
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)
	p, err := app.Canvas.CreateProject("Queue", "")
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
	// Enqueued through canvasapi so no drain starts: the message stays parked for the interrupt to report.
	parked, _, err := canvasapi.EnqueueChat(sess.ID, "parked", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat: %v", err)
	}

	if err := app.Chat.Interrupt(sess.ID); err != nil {
		t.Fatalf("Chat.Interrupt: %v", err)
	}

	ev, ok := rec.lastQueue()
	if !ok {
		t.Fatal("Interrupt must emit " + CanvasEventChatQueue)
	}
	if !ev.Paused {
		t.Fatalf("queue event = %+v, want paused after Interrupt", ev)
	}
	if len(ev.Items) != 1 || ev.Items[0].ID != parked.ID {
		t.Fatalf("queue event items = %+v, want the parked item %s", ev.Items, parked.ID)
	}
}

// chatQueueTestApp starts one idle chat session on a temp canvas dir and returns the app with its recorder.
func chatQueueTestApp(t *testing.T) (*App, *chatQueueRecorder, *CanvasACPSession) {
	t.Helper()
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	waitQueueDrainsOnCleanup(t, app)
	p, err := app.Canvas.CreateProject("Queue", "")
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

// waitQueueDrainsOnCleanup blocks test teardown until the app's background queue drains finished. A drain still reading
// the temp canvas store while it is removed fails the test's TempDir cleanup on Windows with a non-empty directory.
func waitQueueDrainsOnCleanup(t *testing.T, app *App) {
	t.Helper()
	t.Cleanup(app.Chat.waitQueueDrains)
}

// chatUserBodies lists the user messages of a session, in order.
func chatUserBodies(t *testing.T, app *App, sessionID string) []string {
	t.Helper()
	hist, err := app.Chat.History(sessionID, 100)
	if err != nil {
		t.Fatalf("Chat.History: %v", err)
	}
	bodies := make([]string, 0, len(hist))
	for _, m := range hist {
		if m.Role == "user" {
			bodies = append(bodies, m.Body)
		}
	}
	return bodies
}

// TestSteerRunsSteeredItemNext: Send now on an idle session runs the steered message first and then carries on with the
// rest of the queue.
func TestSteerRunsSteeredItemNext(t *testing.T) {
	app, rec, sess := chatQueueTestApp(t)
	_, _, err := canvasapi.EnqueueChat(sess.ID, "first", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat first: %v", err)
	}
	second, _, err := canvasapi.EnqueueChat(sess.ID, "second", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat second: %v", err)
	}

	if err := app.Chat.Steer(context.Background(), sess.ID, second.ID); err != nil {
		t.Fatalf("Chat.Steer: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool { return rec.doneCount() >= 2 },
		"Send now must start the steered message and then the rest of the queue")

	bodies := chatUserBodies(t, app, sess.ID)
	if len(bodies) != 2 || bodies[0] != "second" || bodies[1] != "first" {
		t.Fatalf("user history = %v, want [second first]", bodies)
	}
}

// TestResumeStartsDrain: Resume clears the pause and starts the drain of an idle session, so the messages parked behind
// a Stop run again.
func TestResumeStartsDrain(t *testing.T) {
	app, rec, sess := chatQueueTestApp(t)
	parked, _, err := canvasapi.EnqueueChat(sess.ID, "after resume", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat: %v", err)
	}
	// The startup pause (spec R1.5) leaves exactly the state Resume has to clear: a paused queue with a message in it,
	// and a live session behind it.
	if _, err := canvasapi.PauseQueuedSessionsOnStartup(); err != nil {
		t.Fatalf("canvasapi.PauseQueuedSessionsOnStartup: %v", err)
	}

	if err := app.Chat.ResumeQueue(context.Background(), sess.ID); err != nil {
		t.Fatalf("Chat.ResumeQueue: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool { return rec.doneCount() >= 1 },
		"resuming an idle session must start the drain")

	bodies := chatUserBodies(t, app, sess.ID)
	if len(bodies) != 1 || bodies[0] != parked.Body {
		t.Fatalf("user history = %v, want [%s]", bodies, parked.Body)
	}
}

// gitSeamCall is one turn the Git-ceiling seam observed: the message it started and the ceiling it was handed.
type gitSeamCall struct {
	body     string
	gitWrite bool
}

// gitCeilingSeam replaces streamChatWithGitAccess with a fake turn starter that records the Git ceiling of every turn
// it is asked to start, so a test can prove which permission a queued message really ran with.
type gitCeilingSeam struct {
	mu    sync.Mutex
	calls []gitSeamCall
	err   error
}

// installGitCeilingSeam swaps the stream seam for a recorder. err, when set, is the outcome of every faked turn.
func installGitCeilingSeam(t *testing.T, err error) *gitCeilingSeam {
	t.Helper()
	seam := &gitCeilingSeam{err: err}
	orig := streamChatWithGitAccess
	t.Cleanup(func() { streamChatWithGitAccess = orig })
	streamChatWithGitAccess = func(
		_, body, _ string, _ func(canvasapi.PatchEvent, int, string), gitWrite bool,
	) (canvasapi.ChatSendOut, error) {
		seam.mu.Lock()
		seam.calls = append(seam.calls, gitSeamCall{body: body, gitWrite: gitWrite})
		err := seam.err
		seam.mu.Unlock()
		return canvasapi.ChatSendOut{}, err
	}
	return seam
}

// setErr changes the outcome of the faked turns and drops the calls recorded so far.
func (s *gitCeilingSeam) setErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
	s.calls = nil
}

// snapshot returns the turns recorded so far.
func (s *gitCeilingSeam) snapshot() []gitSeamCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]gitSeamCall(nil), s.calls...)
}

// waitForCalls waits until want turns were started and returns them.
func (s *gitCeilingSeam) waitForCalls(t *testing.T, want int) []gitSeamCall {
	t.Helper()
	waitFor(t, 5*time.Second, func() bool { return len(s.snapshot()) >= want },
		fmt.Sprintf("want %d queued turns started", want))
	return s.snapshot()
}

// parkQueued appends a message straight to the queue with an explicit Git ceiling and no drain, so a test controls when
// the queue runs.
func parkQueued(t *testing.T, sessionID, body string, gitWrite bool) canvasapi.ChatQueueItem {
	t.Helper()
	item, _, err := canvasapi.EnqueueChatWithGitAccess(sessionID, body, "", gitWrite)
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChatWithGitAccess %q: %v", body, err)
	}
	return item
}

// TestDrainUsesEachItemsOwnGitCeiling: a drain started by one local request runs a mixed queue, and every message keeps
// the ceiling it was queued with instead of inheriting the drain trigger's permission.
func TestDrainUsesEachItemsOwnGitCeiling(t *testing.T) {
	app, _, sess := chatQueueTestApp(t)
	seam := installGitCeilingSeam(t, nil)
	parkQueued(t, sess.ID, "local-1", true)
	parkQueued(t, sess.ID, "remote-1", false)
	parkQueued(t, sess.ID, "local-2", true)

	if err := app.Chat.ResumeQueue(context.Background(), sess.ID); err != nil {
		t.Fatalf("Chat.ResumeQueue: %v", err)
	}
	calls := seam.waitForCalls(t, 3)
	want := []gitSeamCall{
		{body: "local-1", gitWrite: true},
		{body: "remote-1", gitWrite: false},
		{body: "local-2", gitWrite: true},
	}
	if len(calls) != len(want) {
		t.Fatalf("drained turns = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("drained turns = %v, want %v", calls, want)
		}
	}
}

// TestLocalResumeRunsDeniedItemWithoutGitWrite: a denied message stays denied when a trusted local request starts the
// drain, so a denial cannot be laundered through another sender's permission.
func TestLocalResumeRunsDeniedItemWithoutGitWrite(t *testing.T) {
	app, _, sess := chatQueueTestApp(t)
	seam := installGitCeilingSeam(t, nil)
	parkQueued(t, sess.ID, "denied", false)

	if err := app.Chat.ResumeQueue(context.Background(), sess.ID); err != nil {
		t.Fatalf("Chat.ResumeQueue: %v", err)
	}
	calls := seam.waitForCalls(t, 1)
	if len(calls) != 1 || calls[0].gitWrite {
		t.Fatalf("drained turns = %v, want the denied item without Git writes", calls)
	}
}

// TestSteerDoesNotApplyTriggerGitCeiling: steering only reorders the queue. The steered message runs with the ceiling it
// was queued with, not the permission of the request that pressed Send now.
func TestSteerDoesNotApplyTriggerGitCeiling(t *testing.T) {
	app, _, sess := chatQueueTestApp(t)
	seam := installGitCeilingSeam(t, nil)
	item := parkQueued(t, sess.ID, "steered", true)

	remoteCtx := remoteserver.WithRemoteGitWrite(context.Background(), false)
	if err := app.Chat.Steer(remoteCtx, sess.ID, item.ID); err != nil {
		t.Fatalf("Chat.Steer: %v", err)
	}
	calls := seam.waitForCalls(t, 1)
	if len(calls) != 1 || calls[0].body != "steered" || !calls[0].gitWrite {
		t.Fatalf("drained turns = %v, want the steered item with its own Git write ability", calls)
	}
}

// TestEditQueuedGitCeilingOnlyNarrows: an edit can keep or lower a queued message's ceiling, never raise it. A remote
// edit without CapGitWrite narrows a local message; a local or Git-allowed remote edit leaves a denied message denied.
func TestEditQueuedGitCeilingOnlyNarrows(t *testing.T) {
	app, _, sess := chatQueueTestApp(t)
	seam := installGitCeilingSeam(t, nil)

	local := parkQueued(t, sess.ID, "local", true)
	remoteDenied := remoteserver.WithRemoteGitWrite(context.Background(), false)
	edited, err := app.Chat.EditQueued(remoteDenied, sess.ID, local.ID, "local edited")
	if err != nil {
		t.Fatalf("Chat.EditQueued remote: %v", err)
	}
	if edited.GitWrite {
		t.Fatal("a remote edit without CapGitWrite must narrow the stored ceiling")
	}

	denied := parkQueued(t, sess.ID, "denied", false)
	kept, err := app.Chat.EditQueued(context.Background(), sess.ID, denied.ID, "denied edited")
	if err != nil {
		t.Fatalf("Chat.EditQueued local: %v", err)
	}
	if kept.GitWrite {
		t.Fatal("a local edit must not raise a denied ceiling")
	}
	widened, err := app.Chat.EditQueued(
		remoteserver.WithRemoteGitWrite(context.Background(), true), sess.ID, denied.ID, "denied again")
	if err != nil {
		t.Fatalf("Chat.EditQueued remote with git_write: %v", err)
	}
	if widened.GitWrite {
		t.Fatal("a remote edit with Git access must not raise a denied ceiling")
	}

	if err := app.Chat.ResumeQueue(context.Background(), sess.ID); err != nil {
		t.Fatalf("Chat.ResumeQueue: %v", err)
	}
	calls := seam.waitForCalls(t, 2)
	want := []gitSeamCall{
		{body: "local edited", gitWrite: false},
		{body: "denied again", gitWrite: false},
	}
	if len(calls) != len(want) {
		t.Fatalf("drained turns = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("drained turns = %v, want %v", calls, want)
		}
	}
}

func TestSteerReportsOutcomeAndDrainsOnlyWhenStartNow(t *testing.T) {
	app, rec, sess := chatQueueTestApp(t)
	orig := steerChatSmart
	t.Cleanup(func() { steerChatSmart = orig })

	item := parkQueued(t, sess.ID, "steer me", true)

	// Live injection: the queue is refreshed and no drain starts.
	var gotSID, gotQID string
	steerChatSmart = func(_ context.Context, sid, qid string) (canvasapi.SteerOutcome, error) {
		gotSID, gotQID = sid, qid
		return canvasapi.SteerOutcome{Mode: "live_injected", StartNow: false}, nil
	}
	if err := app.Chat.Steer(context.Background(), sess.ID, item.ID); err != nil {
		t.Fatalf("Chat.Steer live: %v", err)
	}
	if gotSID != sess.ID || gotQID != item.ID {
		t.Fatalf("Chat.Steer args = %q/%q, want %q/%q", gotSID, gotQID, sess.ID, item.ID)
	}
	if ev, ok := rec.lastQueue(); !ok || ev.SessionID != sess.ID {
		t.Fatalf("lastQueue = %+v, want queue event for %s", ev, sess.ID)
	}
	time.Sleep(100 * time.Millisecond)
	if rec.doneCount() != 0 {
		t.Fatalf("done count = %d, want 0 for live_injected", rec.doneCount())
	}

	// Fallback interrupt: same StartNow=false contract, no drain.
	steerChatSmart = func(context.Context, string, string) (canvasapi.SteerOutcome, error) {
		return canvasapi.SteerOutcome{Mode: "interrupted", StartNow: false}, nil
	}
	if err := app.Chat.Steer(context.Background(), sess.ID, item.ID); err != nil {
		t.Fatalf("Chat.Steer fallback: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if rec.doneCount() != 0 {
		t.Fatalf("done count = %d, want 0 for interrupted fallback", rec.doneCount())
	}

	// Idle start: StartNow=true starts the drain of the queued item.
	steerChatSmart = func(context.Context, string, string) (canvasapi.SteerOutcome, error) {
		return canvasapi.SteerOutcome{Mode: "started", StartNow: true}, nil
	}
	if err := app.Chat.Steer(context.Background(), sess.ID, item.ID); err != nil {
		t.Fatalf("Chat.Steer start: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool { return rec.doneCount() >= 1 },
		"StartNow=true must start the queue drain")
}

func TestSteerDirectEnqueuesAndRunsWithCallerGitCeiling(t *testing.T) {
	app, _, sess := chatQueueTestApp(t)
	seam := installGitCeilingSeam(t, nil)

	remoteCtx := remoteserver.WithRemoteGitWrite(context.Background(), false)
	outcome, err := app.Chat.SteerDirect(remoteCtx, sess.ID, "direct steer", "")
	if err != nil {
		t.Fatalf("Chat.SteerDirect: %v", err)
	}
	if outcome == nil || outcome.Mode != "started" || !outcome.StartNow {
		t.Fatalf("SteerDirect outcome = %+v, want started/start_now", outcome)
	}
	calls := seam.waitForCalls(t, 1)
	if len(calls) != 1 || calls[0].body != "direct steer" || calls[0].gitWrite {
		t.Fatalf("drained turns = %v, want direct steer without Git writes", calls)
	}
}

func TestSteerDirectLiveInjectionDoesNotEmitQueue(t *testing.T) {
	app, rec, sess := chatQueueTestApp(t)
	orig := steerDirectWithGitAccess
	t.Cleanup(func() { steerDirectWithGitAccess = orig })

	var gotGitWrite bool
	steerDirectWithGitAccess = func(
		_ context.Context, sid, message, attachmentsJSON string, gitWrite bool,
	) (canvasapi.SteerOutcome, error) {
		if sid != sess.ID || message != "live" || attachmentsJSON != "" {
			t.Fatalf("SteerDirect args = %q/%q/%q, want %q/live/empty", sid, message, attachmentsJSON, sess.ID)
		}
		gotGitWrite = gitWrite
		return canvasapi.SteerOutcome{Mode: "live_injected", StartNow: false}, nil
	}
	remoteCtx := remoteserver.WithRemoteGitWrite(context.Background(), false)
	outcome, err := app.Chat.SteerDirect(remoteCtx, sess.ID, "live", "")
	if err != nil {
		t.Fatalf("Chat.SteerDirect: %v", err)
	}
	if outcome == nil || outcome.Mode != "live_injected" {
		t.Fatalf("SteerDirect outcome = %+v, want live_injected", outcome)
	}
	if gotGitWrite {
		t.Fatal("SteerDirect must pass the caller's Git ceiling (remote without CapGitWrite = false)")
	}
	if ev, ok := rec.lastQueue(); ok {
		t.Fatalf("live injection must not emit a queue event, got %+v", ev)
	}
}

func TestReorderQueuedReordersAndEmitsQueue(t *testing.T) {
	app, rec, sess := chatQueueTestApp(t)
	first, _, err := canvasapi.EnqueueChat(sess.ID, "first", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat first: %v", err)
	}
	second, _, err := canvasapi.EnqueueChat(sess.ID, "second", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat second: %v", err)
	}
	third, _, err := canvasapi.EnqueueChat(sess.ID, "third", "")
	if err != nil {
		t.Fatalf("canvasapi.EnqueueChat third: %v", err)
	}

	if err := app.Chat.ReorderQueued(sess.ID, third.ID, second.ID); err != nil {
		t.Fatalf("Chat.ReorderQueued: %v", err)
	}
	queue, err := app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue: %v", err)
	}
	want := []string{first.ID, third.ID, second.ID}
	if len(queue.Items) != len(want) {
		t.Fatalf("queue items = %+v, want %v", queue.Items, want)
	}
	for i, id := range want {
		if queue.Items[i].ID != id {
			t.Fatalf("queue items = %+v, want order %v", queue.Items, want)
		}
	}
	ev, ok := rec.lastQueue()
	if !ok || len(ev.Items) != len(want) || ev.Items[1].ID != third.ID {
		t.Fatalf("lastQueue = %+v, want reordered queue event", ev)
	}

	if err := app.Chat.ReorderQueued(sess.ID, third.ID, ""); err != nil {
		t.Fatalf("Chat.ReorderQueued to end: %v", err)
	}
	queue, err = app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue: %v", err)
	}
	if queue.Items[len(queue.Items)-1].ID != third.ID {
		t.Fatalf("queue items = %+v, want %s last", queue.Items, third.ID)
	}
}

func TestListQueueReportsCanSteerByProvider(t *testing.T) {
	app, _, sess := chatQueueTestApp(t)
	opencodeQueue, err := app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue opencode: %v", err)
	}
	if !opencodeQueue.CanSteer {
		t.Fatalf("opencode queue = %+v, want can_steer=true", opencodeQueue)
	}

	cursorSess, err := app.Chat.Start(sess.BoardID, "cursor", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Chat.Start cursor: %v", err)
	}
	cursorQueue, err := app.Chat.ListQueue(cursorSess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue cursor: %v", err)
	}
	if cursorQueue.CanSteer {
		t.Fatalf("cursor queue = %+v, want can_steer=false", cursorQueue)
	}
}

// TestDrainRequeuePreservesDeniedGitCeiling: a denied message that lost the turn to a direct send goes back to the head
// with its denial, and the next local drain still runs it without Git writes.
func TestDrainRequeuePreservesDeniedGitCeiling(t *testing.T) {
	app, rec, sess := chatQueueTestApp(t)
	seam := installGitCeilingSeam(t, fmt.Errorf("fabrik: send: %w", canvasapi.ErrTurnInFlight))
	denied := parkQueued(t, sess.ID, "denied", false)
	rest := parkQueued(t, sess.ID, "rest", true)

	app.Chat.drainQueue(sess.ID)
	calls := seam.snapshot()
	if len(calls) != 1 || calls[0].body != "denied" || calls[0].gitWrite {
		t.Fatalf("drained turns = %v, want the denied item without Git writes", calls)
	}
	if n := rec.errorCount(); n != 0 {
		t.Fatalf("chat errors = %d, want none for a message that never ran", n)
	}

	queue, err := app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ListQueue: %v", err)
	}
	if len(queue.Items) != 2 {
		t.Fatalf("queue items = %+v, want both messages back in the queue", queue.Items)
	}
	head := queue.Items[0]
	if head.Body != denied.Body || head.GitWrite {
		t.Fatalf("queue head = %+v, want %q re-queued with its denial", head, denied.Body)
	}
	if queue.Items[1].ID != rest.ID {
		t.Fatalf("queue tail = %+v, want %s second", queue.Items[1], rest.ID)
	}

	seam.setErr(nil)
	if err := app.Chat.ResumeQueue(context.Background(), sess.ID); err != nil {
		t.Fatalf("Chat.ResumeQueue: %v", err)
	}
	next := seam.waitForCalls(t, 2)
	want := []gitSeamCall{
		{body: "denied", gitWrite: false},
		{body: "rest", gitWrite: true},
	}
	if len(next) != len(want) {
		t.Fatalf("drained turns after resume = %v, want %v", next, want)
	}
	for i := range want {
		if next[i] != want[i] {
			t.Fatalf("drained turns after resume = %v, want %v", next, want)
		}
	}
}
