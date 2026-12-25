package t3engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type fakeShellSource struct {
	mu sync.Mutex
	ep Endpoint
	ok bool
}

func (f *fakeShellSource) CurrentEndpoint() (Endpoint, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ep, f.ok
}

func (f *fakeShellSource) set(origin string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ep = Endpoint{Origin: origin, WSURL: strings.Replace(origin, "http://", "ws://", 1) + "/ws", Token: "tok"}
	f.ok = true
}

type recordedShellEvent struct {
	at time.Time
	ev ShellChangedEvent
}

type shellEventRecorder struct {
	mu     sync.Mutex
	events []recordedShellEvent
}

func (r *shellEventRecorder) Emit(name string, data any) {
	if name != EventShellChanged {
		return
	}
	ev, ok := data.(ShellChangedEvent)
	if !ok {
		return
	}
	r.mu.Lock()
	r.events = append(r.events, recordedShellEvent{at: time.Now(), ev: ev})
	r.mu.Unlock()
}

func (r *shellEventRecorder) snapshot() []recordedShellEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedShellEvent(nil), r.events...)
}

func (r *shellEventRecorder) waitFor(t *testing.T, timeout time.Duration, pred func(ShellChangedEvent) bool) ShellChangedEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, rec := range r.snapshot() {
			if pred(rec.ev) {
				return rec.ev
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for shell event; got %+v", r.snapshot())
	return ShellChangedEvent{}
}

func testShellSnapshot(projects []ProjectShell, threadIDs ...string) ShellSnapshot {
	threads := make([]ThreadShell, 0, len(threadIDs))
	for _, id := range threadIDs {
		threads = append(threads, ThreadShell{ID: id})
	}
	return ShellSnapshot{
		SchemaVersion:    1,
		SnapshotSequence: 1,
		Projects:         projects,
		Threads:          threads,
	}
}

type watchFakeServer struct {
	t         *testing.T
	srv       *httptest.Server
	snapshots []ShellSnapshot

	mu      sync.Mutex
	conn    *websocket.Conn
	reqID   string
	conns   int
	created chan int
}

func newWatchFakeServer(t *testing.T, snapshots ...ShellSnapshot) *watchFakeServer {
	t.Helper()
	s := &watchFakeServer{
		t:         t,
		snapshots: snapshots,
		created:   make(chan int, 16),
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(func() {
		s.drop()
		s.srv.Close()
	})
	return s
}

func (s *watchFakeServer) handle(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	ctx := r.Context()
	_, data, err := conn.Read(ctx)
	if err != nil {
		_ = conn.CloseNow()
		return
	}
	var req struct {
		Tag string `json:"_tag"`
		ID  string `json:"id"`
	}
	_ = json.Unmarshal(data, &req)
	s.mu.Lock()
	idx := s.conns
	s.conns++
	snap := s.snapshots[len(s.snapshots)-1]
	if idx < len(s.snapshots) {
		snap = s.snapshots[idx]
	}
	s.conn = conn
	s.reqID = req.ID
	s.mu.Unlock()
	s.created <- idx

	frame := map[string]any{
		"_tag":      "Chunk",
		"requestId": req.ID,
		"values":    []any{map[string]any{"kind": "snapshot", "snapshot": snap}},
	}
	if err := conn.Write(ctx, websocket.MessageText, mustJSON(s.t, frame)); err != nil {
		return
	}
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
	}
}

func (s *watchFakeServer) push(item any) {
	s.mu.Lock()
	conn, reqID := s.conn, s.reqID
	s.mu.Unlock()
	if conn == nil {
		s.t.Fatal("push without a live connection")
	}
	frame := map[string]any{
		"_tag":      "Chunk",
		"requestId": reqID,
		"values":    []any{item},
	}
	if err := conn.Write(context.Background(), websocket.MessageText, mustJSON(s.t, frame)); err != nil {
		s.t.Fatalf("push: %v", err)
	}
}

func (s *watchFakeServer) drop() {
	s.mu.Lock()
	conn := s.conn
	s.conn = nil
	s.mu.Unlock()
	if conn != nil {
		_ = conn.CloseNow()
	}
}

func (s *watchFakeServer) waitConnections(t *testing.T, n int, timeout time.Duration) {
	t.Helper()
	deadline := time.After(timeout)
	for {
		s.mu.Lock()
		got := s.conns
		s.mu.Unlock()
		if got >= n {
			return
		}
		select {
		case <-s.created:
		case <-deadline:
			t.Fatalf("timed out waiting for %d connections, got %d", n, got)
		}
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestShellWatcherDoesNotStartAndAttachesWhenUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := newWatchFakeServer(t, testShellSnapshot(
		[]ProjectShell{{ID: "p1", Title: "One", WorkspaceRoot: "/one"}}, "t1"))
	source := &fakeShellSource{}
	rec := &shellEventRecorder{}
	NewShellWatcher(source, rec).Start(ctx)

	time.Sleep(400 * time.Millisecond)
	if events := rec.snapshot(); len(events) != 0 {
		t.Fatalf("watcher emitted while T3 was down: %+v", events)
	}

	source.set(server.srv.URL)
	ev := rec.waitFor(t, 3*time.Second, func(ev ShellChangedEvent) bool {
		return len(ev.ThreadIDs) == 1 && ev.ThreadIDs[0] == "t1"
	})
	if len(ev.Projects) != 1 || ev.Projects[0].ID != "p1" || ev.Projects[0].Path != "/one" {
		t.Fatalf("snapshot projects = %+v", ev.Projects)
	}
}

func TestShellWatcherCoalescesAndResyncsAfterReconnect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server1 := newWatchFakeServer(t, testShellSnapshot(
		[]ProjectShell{{ID: "p1", Title: "One", WorkspaceRoot: "/one"}}, "t1"))
	source := &fakeShellSource{}
	source.set(server1.srv.URL)
	rec := &shellEventRecorder{}
	NewShellWatcher(source, rec).Start(ctx)
	rec.waitFor(t, 3*time.Second, func(ev ShellChangedEvent) bool { return len(ev.ThreadIDs) == 1 })
	server1.waitConnections(t, 1, time.Second)

	before := len(rec.snapshot())
	start := time.Now()
	for i := 0; i < 20; i++ {
		server1.push(map[string]any{
			"kind":     "thread.patched",
			"sequence": i + 2,
			"threadId": []string{"t2", "t3", "t2", "t4"}[i%4],
			"patch":    map[string]any{"title": "changed"},
		})
	}
	// Wait for the coalesced event that carries the burst.
	rec.waitFor(t, 2*time.Second, func(ev ShellChangedEvent) bool {
		has := map[string]bool{}
		for _, id := range ev.ThreadIDs {
			has[id] = true
		}
		return has["t2"] && has["t3"]
	})
	burst := rec.snapshot()[before:]
	if len(burst) > 4 {
		t.Fatalf("burst produced %d events in %v, want coalesced (about 4/s)", len(burst), time.Since(start))
	}
	for i := 1; i < len(burst); i++ {
		if gap := burst[i].at.Sub(burst[i-1].at); gap < 180*time.Millisecond {
			t.Fatalf("events %d and %d only %v apart, want coalesced", i-1, i, gap)
		}
	}

	// Restart T3 on a new port with a new snapshot: the watcher must follow and
	// emit the full state.
	server2 := newWatchFakeServer(t, testShellSnapshot(
		[]ProjectShell{
			{ID: "p1", Title: "One", WorkspaceRoot: "/one"},
			{ID: "p2", Title: "Two", WorkspaceRoot: "/two"},
		}, "t1", "t2"))
	source.set(server2.srv.URL)
	server1.drop()
	full := rec.waitFor(t, 4*time.Second, func(ev ShellChangedEvent) bool {
		return len(ev.Projects) == 2 && len(ev.ThreadIDs) == 2 && ev.ThreadIDs[0] == "t1" && ev.ThreadIDs[1] == "t2"
	})
	if full.Projects[0].Title != "One" || full.Projects[1].Title != "Two" {
		t.Fatalf("reconnect projects = %+v", full.Projects)
	}
	server2.waitConnections(t, 1, 2*time.Second)
}
