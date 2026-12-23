//go:build !headless

package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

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

func (r *chatQueueRecorder) doneCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dones
}

func (r *chatQueueRecorder) queueCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.queues)
}

func (r *chatQueueRecorder) lastQueue() (CanvasChatQueueEvent, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.queues) == 0 {
		return CanvasChatQueueEvent{}, false
	}
	return r.queues[len(r.queues)-1], true
}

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

func chatQueueTestApp(t *testing.T) (*App, *chatQueueRecorder, *CanvasACPSession, *t3TestFakeT3) {
	t.Helper()
	useTempCanvasDir(t)
	rec := &chatQueueRecorder{}
	app := NewApp(rec.emitter())
	fake, _ := attachTestT3App(t, app)
	p, err := app.Canvas.CreateProject("Queue", "")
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

func TestChatQueueT3EnqueueEditReorderRemoveAndResume(t *testing.T) {
	app, rec, sess, _ := chatQueueTestApp(t)
	ctx := context.Background()

	first, err := app.Chat.Enqueue(ctx, sess.ID, "first", "")
	if err != nil || first == nil || first.ID == "" {
		t.Fatalf("Enqueue first: %+v, err=%v", first, err)
	}
	second, err := app.Chat.Enqueue(ctx, sess.ID, "second", "")
	if err != nil || second == nil || second.ID == "" {
		t.Fatalf("Enqueue second: %+v, err=%v", second, err)
	}
	third, err := app.Chat.Enqueue(ctx, sess.ID, "third", "")
	if err != nil || third == nil || third.ID == "" {
		t.Fatalf("Enqueue third: %+v, err=%v", third, err)
	}

	edited, err := app.Chat.EditQueued(ctx, sess.ID, second.ID, "second-edited")
	if err != nil || edited == nil || edited.Body != "second-edited" {
		t.Fatalf("EditQueued: %+v, err=%v", edited, err)
	}

	if err := app.Chat.ReorderQueued(sess.ID, third.ID, second.ID); err != nil {
		t.Fatalf("ReorderQueued: %v", err)
	}
	queue, err := app.Chat.ListQueue(sess.ID)
	if err != nil {
		t.Fatalf("ListQueue: %v", err)
	}
	if !queue.CanSteer {
		t.Fatalf("ListQueue CanSteer = false, want true")
	}
	wantOrder := []string{first.ID, third.ID, second.ID}
	if len(queue.Items) != len(wantOrder) {
		t.Fatalf("queue items = %+v, want %v", queue.Items, wantOrder)
	}
	for i, id := range wantOrder {
		if queue.Items[i].ID != id {
			t.Fatalf("queue items[%d] = %s, want %s (full: %+v)", i, queue.Items[i].ID, id, queue.Items)
		}
	}
	if queue.Items[2].Body != "second-edited" {
		t.Fatalf("edited item body = %q, want second-edited", queue.Items[2].Body)
	}

	if err := app.Chat.RemoveQueued(sess.ID, first.ID); err != nil {
		t.Fatalf("RemoveQueued: %v", err)
	}
	queue, err = app.Chat.ListQueue(sess.ID)
	if err != nil || len(queue.Items) != 2 {
		t.Fatalf("ListQueue after remove = %+v, err=%v", queue, err)
	}

	if err := app.Chat.ResumeQueue(ctx, sess.ID); err != nil {
		t.Fatalf("ResumeQueue: %v", err)
	}
	ev, ok := rec.lastQueue()
	if !ok || !ev.CanSteer || ev.SessionID != sess.ID {
		t.Fatalf("lastQueue = %+v, ok=%v", ev, ok)
	}
}

func TestChatQueueT3SteerAndSteerDirect(t *testing.T) {
	app, rec, sess, fake := chatQueueTestApp(t)
	ctx := context.Background()

	item, err := app.Chat.Enqueue(ctx, sess.ID, "steer me", "")
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if err := app.Chat.Steer(ctx, sess.ID, item.ID); err != nil {
		t.Fatalf("Steer: %v", err)
	}

	// Idle SteerDirect starts a turn and emits a queue update.
	beforeQueueCount := rec.queueCount()
	out, err := app.Chat.SteerDirect(ctx, sess.ID, "direct idle", "")
	if err != nil {
		t.Fatalf("SteerDirect idle: %v", err)
	}
	if out == nil || out.Mode != "started" || !out.StartNow {
		t.Fatalf("SteerDirect idle = %+v, want started/StartNow", out)
	}
	if rec.queueCount() <= beforeQueueCount {
		t.Fatal("SteerDirect idle should emit queue event")
	}

	// Active-turn SteerDirect injects live without emitting a queue event.
	fake.mu.Lock()
	fake.threads[sess.ID].shell.ActiveRunID = "run-live"
	fake.mu.Unlock()
	beforeLiveCount := rec.queueCount()
	liveOut, err := app.Chat.SteerDirect(ctx, sess.ID, "direct live", "")
	if err != nil {
		t.Fatalf("SteerDirect live: %v", err)
	}
	if liveOut == nil || liveOut.Mode != "live_injected" || liveOut.StartNow {
		t.Fatalf("SteerDirect live = %+v, want live_injected/!StartNow", liveOut)
	}
	if rec.queueCount() != beforeLiveCount {
		t.Fatal("live_injected SteerDirect must not emit a queue event")
	}

	// Unconfigured service fails with errT3EngineNotConfigured.
	unconfigured := &ChatService{}
	if _, err := unconfigured.ListQueue(sess.ID); !errors.Is(err, errT3EngineNotConfigured) {
		t.Fatalf("unconfigured ListQueue err = %v, want %v", err, errT3EngineNotConfigured)
	}
}
