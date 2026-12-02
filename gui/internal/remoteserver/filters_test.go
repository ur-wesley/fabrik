package remoteserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// listService is a filtered fake: Listing returns the repo paths a test stores in repos.
type listService struct {
	repos []string
}

func (s *listService) Listing() []string { return s.repos }

// listAccess classifies List.Listing as a filtered method, read-only.
var listAccess = AccessTable{
	"List.Listing": {Cap: CapView, Scope: ScopeFiltered},
}

// keepAllowedStrings is the test ResultFilter for a []string result. It keeps the entries allow accepts.
func keepAllowedStrings(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	var in []string
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	out := []string{}
	for _, r := range in {
		if allow(r) {
			out = append(out, r)
		}
	}
	return json.Marshal(out)
}

// testScoper attributes events for the tests. "bad." names fail, "unscoped." names have no project,
// a top-level repo_path attributes to that repo, and every other event is global.
func testScoper(name string, data json.RawMessage) (string, bool, error) {
	switch {
	case strings.HasPrefix(name, "bad."):
		return "", false, errors.New("cannot attribute")
	case strings.HasPrefix(name, "unscoped."):
		return "", false, nil
	}
	var p struct {
		RepoPath string `json:"repo_path"`
	}
	if json.Unmarshal(data, &p) == nil && p.RepoPath != "" {
		return p.RepoPath, false, nil
	}
	return "", true, nil
}

// startFilterServer starts a server whose List.Listing is filtered. The repos are A and B inside the shared
// root and an outside folder that is not shared.
func startFilterServer(t *testing.T, mutate func(*Deps)) (*testServer, [3]string) {
	t.Helper()
	return startFilterServerTerminal(t, true, mutate)
}

// startFilterServerTerminal is startFilterServer with the server-wide Terminal setting given.
func startFilterServerTerminal(t *testing.T, terminal bool, mutate func(*Deps)) (*testServer, [3]string) {
	t.Helper()
	svc := &listService{}
	deps := Deps{
		Dispatcher:    NewDispatcher(map[string]any{"List": svc}, nil),
		Broadcaster:   NewBroadcaster(5000, 10*time.Minute),
		AppVersion:    "2.1.0",
		Access:        listAccess,
		Resolver:      pathResolver{},
		ResultFilters: map[string]ResultFilter{"List.Listing": keepAllowedStrings},
		EventScoper:   testScoper,
	}
	if mutate != nil {
		mutate(&deps)
	}
	ts := startTestServerConfig(t, deps.Broadcaster, deps, terminal)
	repoA := filepath.Join(ts.root, "a")
	repoB := filepath.Join(ts.root, "b")
	outside := filepath.Join(filepath.Dir(ts.root), "private")
	for _, d := range []string{repoA, repoB, outside} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	svc.repos = []string{repoA, repoB, outside}
	return ts, [3]string{repoA, repoB, outside}
}

// pairScoped pairs a device and then sets its permissions to p.
func (ts *testServer) pairScoped(name, deviceID string, p Permissions) string {
	ts.t.Helper()
	token := ts.pair(name, deviceID)
	if _, err := ts.srv.devices.SetPermissions(deviceID, p); err != nil {
		ts.t.Fatalf("SetPermissions: %v", err)
	}
	return token
}

// scopedTo is the permission set of a device that may use only the given projects.
func scopedTo(t *testing.T, projects ...string) Permissions {
	t.Helper()
	p, err := PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	p.AllProjects = false
	p.Projects = projects
	return p
}

// fullTo is the permission set of a full-access device.
func fullTo(t *testing.T) Permissions {
	t.Helper()
	p, err := PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// eventRepo decodes the repo_path of an event frame's data.
func eventRepo(t *testing.T, ev EventFrame) string {
	t.Helper()
	var p struct {
		RepoPath string `json:"repo_path"`
	}
	if err := json.Unmarshal(ev.Data, &p); err != nil {
		t.Fatalf("event data %s: %v", ev.Data, err)
	}
	return p.RepoPath
}

func TestFilteredCallKeepsOnlyAllowedRepos(t *testing.T) {
	ts, repos := startFilterServer(t, nil)

	scoped := ts.connect(ts.pairScoped("Laptop", "dev-list", scopedTo(t, repos[0])))
	send(t, scoped, callFrame(t, "c1", "List.Listing"))
	var got []string
	r := awaitResult(t, scoped, "c1")
	if !r.OK {
		t.Fatalf("scoped call refused: %+v", r)
	}
	if err := json.Unmarshal(r.Value, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != repos[0] {
		t.Fatalf("scoped result = %v, want only %s", got, repos[0])
	}

	full := ts.connect(ts.pairScoped("Desktop", "dev-full", fullTo(t)))
	send(t, full, callFrame(t, "c2", "List.Listing"))
	r = awaitResult(t, full, "c2")
	if !r.OK {
		t.Fatalf("full call refused: %+v", r)
	}
	got = nil
	if err := json.Unmarshal(r.Value, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != repos[0] || got[1] != repos[1] {
		t.Fatalf("full result = %v, want the two shared repos (outside folder dropped)", got)
	}
}

func TestFilterErrorRejectsCall(t *testing.T) {
	ts, _ := startFilterServer(t, func(d *Deps) {
		d.ResultFilters = map[string]ResultFilter{
			"List.Listing": func(json.RawMessage, func(string) bool) (json.RawMessage, error) {
				return nil, errors.New("malformed result")
			},
		}
	})
	c := ts.connect(ts.pairScoped("Laptop", "dev-err", fullTo(t)))
	send(t, c, callFrame(t, "e1", "List.Listing"))
	r := awaitResult(t, c, "e1")
	if r.OK || len(r.Value) != 0 {
		t.Fatalf("filter error must reject the call, got %+v", r)
	}
}

func TestFilteredMethodWithoutFilterIsDenied(t *testing.T) {
	ts, _ := startFilterServer(t, func(d *Deps) {
		d.ResultFilters = nil
	})
	c := ts.connect(ts.pairScoped("Laptop", "dev-nofilter", fullTo(t)))
	send(t, c, callFrame(t, "n1", "List.Listing"))
	r := awaitResult(t, c, "n1")
	if r.OK || !strings.HasPrefix(r.Error, "permission_denied") {
		t.Fatalf("filtered method without a filter must be denied, got %+v", r)
	}
}

func TestEventFilteredByRepo(t *testing.T) {
	ts, repos := startFilterServer(t, nil)
	c := ts.connect(ts.pairScoped("Laptop", "dev-ev-scope", scopedTo(t, repos[0])))
	send(t, c, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, c, "sync")

	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[1]})
	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[0]})
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Seq != 2 || eventRepo(t, ev) != repos[0] {
		t.Fatalf("first delivered event = seq %d repo %q, want seq 2 for the allowed repo", ev.Seq, eventRepo(t, ev))
	}
}

func TestEventUnattributableDroppedForScoped(t *testing.T) {
	ts, repos := startFilterServer(t, nil)
	c := ts.connect(ts.pairScoped("Laptop", "dev-unattr", scopedTo(t, repos[0])))
	send(t, c, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, c, "sync")

	ts.bc.Emit("unscoped.item", map[string]int{"n": 1})
	ts.bc.Emit("global.marker", map[string]int{"n": 2})
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Name != "global.marker" {
		t.Fatalf("scoped device got %q, want only the global marker", ev.Name)
	}
}

func TestEventUnattributableDeliveredToFull(t *testing.T) {
	ts, _ := startFilterServer(t, nil)
	c := ts.connect(ts.pairScoped("Desktop", "dev-unattr-full", fullTo(t)))
	send(t, c, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, c, "sync")

	ts.bc.Emit("unscoped.item", map[string]int{"n": 1})
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Name != "unscoped.item" {
		t.Fatalf("full device got %q, want unscoped.item", ev.Name)
	}
}

func TestEventScoperErrorDroppedForEveryone(t *testing.T) {
	ts, _ := startFilterServer(t, nil)
	c := ts.connect(ts.pairScoped("Desktop", "dev-bad-full", fullTo(t)))
	send(t, c, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, c, "sync")

	ts.bc.Emit("bad.item", map[string]int{"n": 1})
	ts.bc.Emit("global.marker", map[string]int{"n": 2})
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Name != "global.marker" {
		t.Fatalf("device got %q, want the attribution-error event dropped", ev.Name)
	}
}

func TestReplayFiltered(t *testing.T) {
	ts, repos := startFilterServer(t, nil)
	token := ts.pairScoped("Laptop", "dev-replay", scopedTo(t, repos[0]))
	ts.bc.Emit("global.marker", map[string]int{"n": 1})               // seq 1, not replayed
	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[1]}) // seq 2, other repo
	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[0]}) // seq 3, allowed

	c := ts.connectSince(token, 1)
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Seq != 3 || eventRepo(t, ev) != repos[0] {
		t.Fatalf("replayed event = seq %d repo %q, want seq 3 for the allowed repo", ev.Seq, eventRepo(t, ev))
	}
}

// TestEventScoperRunsOncePerEvent: the attribution of an event is computed once and shared by every connected
// device, not once per device.
func TestEventScoperRunsOncePerEvent(t *testing.T) {
	var calls atomic.Int32
	ts, repos := startFilterServer(t, func(d *Deps) {
		d.EventScoper = func(name string, data json.RawMessage) (string, bool, error) {
			calls.Add(1)
			return testScoper(name, data)
		}
	})
	a := ts.connect(ts.pairScoped("Laptop", "dev-once-a", scopedTo(t, repos[0])))
	b := ts.connect(ts.pairScoped("Desktop", "dev-once-b", fullTo(t)))
	send(t, a, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, a, "sync")
	send(t, b, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, b, "sync")

	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[0]})
	var evA, evB EventFrame
	expectType(t, a, "event", &evA)
	expectType(t, b, "event", &evB)
	if n := calls.Load(); n != 1 {
		t.Fatalf("scoper ran %d times for one event and two devices, want 1", n)
	}
}

// scopedWithCaps is a permission set for the given projects with exactly the given capabilities. view is always on.
func scopedWithCaps(t *testing.T, caps []Capability, projects ...string) Permissions {
	t.Helper()
	p, err := PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	p.AllProjects = false
	p.Projects = projects
	p.Caps = append(p.Caps, caps...)
	return p
}

// TestTerminalEventsNeedTerminalCapability: terminal output reaches only a device that has the terminal
// capability. A view device in scope for the project does not get it, and the terminal device does.
func TestTerminalEventsNeedTerminalCapability(t *testing.T) {
	ts, repos := startFilterServer(t, nil)
	view := ts.connect(ts.pairScoped("Viewer", "dev-term-view", scopedWithCaps(t, nil, repos[0])))
	term := ts.connect(ts.pairScoped("Terminal", "dev-term-on", scopedWithCaps(t, []Capability{CapTerminal}, repos[0])))
	for _, c := range []*websocket.Conn{view, term} {
		send(t, c, callFrame(t, "sync", "List.Listing"))
		awaitResult(t, c, "sync")
	}

	ts.bc.Emit("terminal-output", map[string]string{"repo_path": repos[0], "data": "x"})
	ts.bc.Emit("global.marker", map[string]int{"n": 1})

	var ev EventFrame
	expectType(t, view, "event", &ev)
	if ev.Name != "global.marker" {
		t.Fatalf("view device got %q, want terminal output withheld", ev.Name)
	}
	expectType(t, term, "event", &ev)
	if ev.Name != "terminal-output" || eventRepo(t, ev) != repos[0] {
		t.Fatalf("terminal device got %q, want terminal-output for the project", ev.Name)
	}
}

// TestTerminalEventsRespectServerTerminalSetting: the server-wide Terminal setting is a ceiling. With it off,
// even a terminal-capable device gets no terminal events.
func TestTerminalEventsRespectServerTerminalSetting(t *testing.T) {
	ts, repos := startFilterServerTerminal(t, false, nil)
	term := ts.connect(ts.pairScoped("Terminal", "dev-term-ceiling", scopedWithCaps(t, []Capability{CapTerminal}, repos[0])))
	send(t, term, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, term, "sync")

	ts.bc.Emit("terminal-output", map[string]string{"repo_path": repos[0], "data": "x"})
	ts.bc.Emit("global.marker", map[string]int{"n": 1})
	var ev EventFrame
	expectType(t, term, "event", &ev)
	if ev.Name != "global.marker" {
		t.Fatalf("device got %q with the server terminal setting off, want the marker", ev.Name)
	}
}

// TestRepoMemoClearedOnPermissionChange: a repo the device could see is not delivered after the device's
// permissions move away from it. A stale per-connection memo would still deliver it.
func TestRepoMemoClearedOnPermissionChange(t *testing.T) {
	ts, repos := startFilterServer(t, nil)
	c := ts.connect(ts.pairScoped("Laptop", "dev-memo", scopedTo(t, repos[0])))
	send(t, c, callFrame(t, "sync", "List.Listing"))
	awaitResult(t, c, "sync")

	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[0]}) // seq 1: allowed, memoized
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Seq != 1 {
		t.Fatalf("first event seq = %d, want 1", ev.Seq)
	}

	if _, err := ts.srv.devices.SetPermissions("dev-memo", scopedTo(t, repos[1])); err != nil {
		t.Fatal(err)
	}
	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[0]}) // seq 2: no longer allowed
	ts.bc.Emit("work.item", map[string]string{"repo_path": repos[1]}) // seq 3: allowed
	expectType(t, c, "event", &ev)
	if ev.Seq != 3 || eventRepo(t, ev) != repos[1] {
		t.Fatalf("after the change got seq %d repo %q, want seq 3 for %s", ev.Seq, eventRepo(t, ev), repos[1])
	}
}

// memoFixture is a connection with no server behind it beyond a guard, a permission set and a fake clock.
func memoFixture(t *testing.T) (*conn, *PathGuard, Permissions, *time.Time) {
	t.Helper()
	root := t.TempDir()
	guard, err := NewPathGuard([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(1_000_000, 0)
	s := &Server{guard: guard, deps: Deps{Clock: func() time.Time { return clock }}}
	perms, err := PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	return &conn{s: s}, guard, perms, &clock
}

// TestRepoMemoRecomputedAfterTTL: a memoized answer is reused within repoMemoTTL and recomputed after it. The guard
// roots are moved outside the repo, which is what a symlink retargeted out of a shared folder would look like.
func TestRepoMemoRecomputedAfterTTL(t *testing.T) {
	c, guard, perms, clock := memoFixture(t)
	repo := filepath.Join(guard.Roots[0], "a")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if !c.allowedRepo(perms, repo) {
		t.Fatal("repo inside the shared folder must be allowed")
	}

	guard.Roots = []string{t.TempDir()}
	*clock = clock.Add(repoMemoTTL - time.Millisecond)
	if !c.allowedRepo(perms, repo) {
		t.Fatal("memoized answer must be reused within the TTL")
	}
	*clock = clock.Add(time.Millisecond)
	if c.allowedRepo(perms, repo) {
		t.Fatal("answer must be recomputed after the TTL, and the repo is now outside the shared folders")
	}
}

// TestRepoMemoCapped: the memo never holds more than repoMemoCap entries. It is cleared when full.
func TestRepoMemoCapped(t *testing.T) {
	c, guard, perms, _ := memoFixture(t)
	for i := 0; i < repoMemoCap+50; i++ {
		c.allowedRepo(perms, filepath.Join(guard.Roots[0], fmt.Sprintf("r%d", i)))
		if n := len(c.memo.allowed); n > repoMemoCap {
			t.Fatalf("memo holds %d entries after %d inserts, want at most %d", n, i+1, repoMemoCap)
		}
	}
	if n := len(c.memo.allowed); n != 50 {
		t.Fatalf("memo holds %d entries, want 50 (cleared at the cap, then refilled)", n)
	}
}
