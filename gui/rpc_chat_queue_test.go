//go:build !headless

package main

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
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

	first, err := app.Chat.Enqueue(sess.ID, "first", "")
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

	second, err := app.Chat.Enqueue(sess.ID, "second", "")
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
	boom, err := app.Chat.Enqueue(sess.ID, "", `[{"name":"boom.txt","mime_type":"text/plain","kind":"file"}]`)
	if err != nil {
		t.Fatalf("Chat.Enqueue boom: %v", err)
	}
	after, err := app.Chat.Enqueue(sess.ID, "after", "")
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
	app.Chat.drainQueueWith(sess.ID, func(_, _, _ string) error {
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

	if err := app.Chat.Steer(sess.ID, second.ID); err != nil {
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

	if err := app.Chat.ResumeQueue(sess.ID); err != nil {
		t.Fatalf("Chat.ResumeQueue: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool { return rec.doneCount() >= 1 },
		"resuming an idle session must start the drain")

	bodies := chatUserBodies(t, app, sess.ID)
	if len(bodies) != 1 || bodies[0] != parked.Body {
		t.Fatalf("user history = %v, want [%s]", bodies, parked.Body)
	}
}
