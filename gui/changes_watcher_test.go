package main

import (
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type watcherEvent struct {
	name      string
	boardID   string
	sessionID string
	payload   map[string]any
}

func recordWatcherEvents(mu *sync.Mutex, out *[]watcherEvent) canvasapi.EmitFunc {
	return func(name, boardID, sessionID string, payload map[string]any) {
		mu.Lock()
		defer mu.Unlock()
		*out = append(*out, watcherEvent{name: name, boardID: boardID, sessionID: sessionID, payload: payload})
	}
}

func setupWatcherBoard(t *testing.T) string {
	t.Helper()
	useTempCanvasDir(t)
	project, err := canvasapi.CreateProject("Watcher", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	board, err := canvasapi.CreateBoard(project.ID, "Board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	return board.ID
}

func waitForWatcherEvent(t *testing.T, mu *sync.Mutex, events *[]watcherEvent, wantName string, timeout time.Duration) watcherEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		mu.Lock()
		for _, ev := range *events {
			if ev.name == wantName {
				mu.Unlock()
				return ev
			}
		}
		mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("timed out waiting for %s, got %d events", wantName, len(*events))
	return watcherEvent{}
}

// TestChangesWatcherIgnoresHistory: the watcher seeds lastSeq at startup, so
// rows written before Start never replay.
func TestChangesWatcherIgnoresHistory(t *testing.T) {
	boardID := setupWatcherBoard(t)
	if _, err := canvasapi.AppendChange(boardID, "thought", "th-1", "create", "{}"); err != nil {
		t.Fatalf("AppendChange: %v", err)
	}
	var mu sync.Mutex
	var events []watcherEvent
	w := newChangesWatcher(recordWatcherEvents(&mu, &events))
	w.Start(nil)
	defer w.Stop()
	w.Notify(boardID)
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	for _, ev := range events {
		if ev.name == canvasapi.CanvasEventBoardChanged {
			t.Fatalf("historical change replayed: %+v", ev)
		}
	}
}

// TestChangesWatcherImmediateWakeAndBatch: Notify wakes the watcher at once,
// rapid mutations collapse into one per-board event within the debounce
// window, and kinds/entity_ids batch together.
func TestChangesWatcherImmediateWakeAndBatch(t *testing.T) {
	boardID := setupWatcherBoard(t)
	var mu sync.Mutex
	var events []watcherEvent
	w := newChangesWatcher(recordWatcherEvents(&mu, &events))
	w.Start(nil)
	defer w.Stop()

	if _, err := canvasapi.AppendChange(boardID, "thought", "th-1", "create", "{}"); err != nil {
		t.Fatalf("AppendChange: %v", err)
	}
	if _, err := canvasapi.AppendChange(boardID, "thought", "th-2", "update", "{}"); err != nil {
		t.Fatalf("AppendChange: %v", err)
	}
	if _, err := canvasapi.AppendChange(boardID, "queue_job", "job-1", "queued", "{}"); err != nil {
		t.Fatalf("AppendChange: %v", err)
	}
	before := time.Now()
	w.Notify(boardID)
	ev := waitForWatcherEvent(t, &mu, &events, canvasapi.CanvasEventBoardChanged, 3*time.Second)
	if elapsed := time.Since(before); elapsed > 2*time.Second {
		t.Fatalf("Notify wake took %v, want immediate wake + 50ms batch", elapsed)
	}
	if ev.boardID != boardID {
		t.Fatalf("board_id = %q, want %q", ev.boardID, boardID)
	}
	if ev.payload["board_id"] != boardID {
		t.Fatalf("payload board_id = %v, want %q", ev.payload["board_id"], boardID)
	}
	entityIDs, _ := ev.payload["entity_ids"].([]string)
	if len(entityIDs) != 3 {
		t.Fatalf("entity_ids = %v, want 3 batched ids", ev.payload["entity_ids"])
	}

	// A second burst after the first flush emits again and advances lastSeq.
	mu.Lock()
	events = nil
	mu.Unlock()
	if _, err := canvasapi.AppendChange(boardID, "thought", "th-3", "delete", "{}"); err != nil {
		t.Fatalf("AppendChange: %v", err)
	}
	w.Notify(boardID)
	ev2 := waitForWatcherEvent(t, &mu, &events, canvasapi.CanvasEventBoardChanged, 3*time.Second)
	entityIDs2, _ := ev2.payload["entity_ids"].([]string)
	if len(entityIDs2) != 1 || entityIDs2[0] != "th-3" {
		t.Fatalf("second flush entity_ids = %v, want [th-3] (no replay)", ev2.payload["entity_ids"])
	}
}

// TestChangesWatcherPollFallback: without Notify, the 1s ticker still picks
// up external CLI/MCP writes that bypassed hostipc.
func TestChangesWatcherPollFallback(t *testing.T) {
	boardID := setupWatcherBoard(t)
	var mu sync.Mutex
	var events []watcherEvent
	w := newChangesWatcher(recordWatcherEvents(&mu, &events))
	w.pollEvery = 50 * time.Millisecond
	w.Start(nil)
	defer w.Stop()

	if _, err := canvasapi.AppendChange(boardID, "thought", "th-9", "create", "{}"); err != nil {
		t.Fatalf("AppendChange: %v", err)
	}
	ev := waitForWatcherEvent(t, &mu, &events, canvasapi.CanvasEventBoardChanged, 5*time.Second)
	if ev.boardID != boardID {
		t.Fatalf("board_id = %q, want %q", ev.boardID, boardID)
	}
}

// TestChangesWatcherConcurrentStartStop: concurrent Start and Stop calls must
// never double-close doneCh or leave Stop waiting forever; every interleaving
// ends with the watcher stopped and both calls returning.
func TestChangesWatcherConcurrentStartStop(t *testing.T) {
	useTempCanvasDir(t)
	for i := 0; i < 100; i++ {
		w := newChangesWatcher(nil)
		w.pollEvery = time.Hour
		w.debounce = time.Millisecond
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(3)
		go func() {
			defer wg.Done()
			<-start
			w.Start(nil)
		}()
		go func() {
			defer wg.Done()
			<-start
			w.Start(nil)
		}()
		go func() {
			defer wg.Done()
			<-start
			w.Stop()
			w.Stop()
		}()
		close(start)
		wg.Wait()
		done := make(chan struct{})
		go func() {
			defer close(done)
			w.Start(nil) // after Stop: no-op
			w.Stop()     // idempotent
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("iteration %d: Start/Stop after concurrent shutdown hung", i)
		}
	}
}

// TestChangesWatcherStopBeforeStart: Stop before Start is final; a later
// Start is a no-op and Stop still returns promptly.
func TestChangesWatcherStopBeforeStart(t *testing.T) {
	w := newChangesWatcher(nil)
	w.Stop()
	w.Start(nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Stop()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop hung after Stop-before-Start")
	}
}

// TestChangesWatcherCleanShutdown: Stop returns promptly with no goroutine
// left behind emitting after shutdown.
func TestChangesWatcherCleanShutdown(t *testing.T) {
	boardID := setupWatcherBoard(t)
	var mu sync.Mutex
	var events []watcherEvent
	w := newChangesWatcher(recordWatcherEvents(&mu, &events))
	w.Start(nil)
	w.Stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Stop()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("second Stop hung")
	}
	mu.Lock()
	n := len(events)
	mu.Unlock()
	if _, err := canvasapi.AppendChange(boardID, "thought", "th-x", "create", "{}"); err != nil {
		t.Fatalf("AppendChange: %v", err)
	}
	w.Notify(boardID)
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(events) != n {
		t.Fatalf("watcher emitted %d events after Stop, want %d", len(events), n)
	}
}
