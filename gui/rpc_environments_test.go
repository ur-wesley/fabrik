//go:build !headless

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// ---- fakes ---------------------------------------------------------------

type fakeConn struct {
	mu          sync.Mutex
	status      remoteclient.Status
	version     string
	calls       []fakeCall
	result      json.RawMessage
	err         error
	closed      bool
	invokeCtxOK bool
}

type fakeCall struct {
	method string
	args   []json.RawMessage
}

func (c *fakeConn) Invoke(ctx context.Context, method string, args []json.RawMessage) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, fakeCall{method: method, args: args})
	if _, ok := ctx.Deadline(); ok {
		c.invokeCtxOK = true
	}
	return c.result, c.err
}

func (c *fakeConn) Status() remoteclient.Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

func (c *fakeConn) ServerVersion() string { return c.version }

func (c *fakeConn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
}

func (c *fakeConn) methods() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.calls))
	for _, call := range c.calls {
		out = append(out, call.method)
	}
	return out
}

func (c *fakeConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// fakeDialer records every dial and keeps the callbacks so tests can drive
// remote events, status changes and resyncs.
type fakeDialer struct {
	mu        sync.Mutex
	conns     map[string]*fakeConn
	onEvent   map[string]func(remoteserver.EventFrame)
	onStatus  map[string]func(remoteclient.Status, string)
	onResync  map[string]func()
	dialed    []string
	dialToken map[string]string
	// history keeps every dial in order, so tests can drive stale callbacks.
	history []dialRecord
}

type dialRecord struct {
	id       string
	conn     *fakeConn
	onEvent  func(remoteserver.EventFrame)
	onStatus func(remoteclient.Status, string)
	onResync func()
}

func newFakeDialer() *fakeDialer {
	return &fakeDialer{
		conns:     map[string]*fakeConn{},
		onEvent:   map[string]func(remoteserver.EventFrame){},
		onStatus:  map[string]func(remoteclient.Status, string){},
		onResync:  map[string]func(){},
		dialToken: map[string]string{},
	}
}

func (d *fakeDialer) dial(env remoteclient.Environment, token string, onEvent func(remoteserver.EventFrame), onStatus func(remoteclient.Status, string), onResync func()) envConn {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := &fakeConn{status: remoteclient.StatusConnecting, version: "1.2.3"}
	d.conns[env.ID] = c
	d.onEvent[env.ID] = onEvent
	d.onStatus[env.ID] = onStatus
	d.onResync[env.ID] = onResync
	d.dialed = append(d.dialed, env.ID)
	d.dialToken[env.ID] = token
	d.history = append(d.history, dialRecord{id: env.ID, conn: c, onEvent: onEvent, onStatus: onStatus, onResync: onResync})
	return c
}

// dialsFor returns every dial recorded for id, oldest first.
func (d *fakeDialer) dialsFor(id string) []dialRecord {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []dialRecord
	for _, r := range d.history {
		if r.id == id {
			out = append(out, r)
		}
	}
	return out
}

func (d *fakeDialer) conn(id string) *fakeConn {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.conns[id]
}

func (d *fakeDialer) dialCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.dialed)
}

func (d *fakeDialer) emitEvent(id string, frame remoteserver.EventFrame) {
	d.mu.Lock()
	fn := d.onEvent[id]
	d.mu.Unlock()
	fn(frame)
}

func (d *fakeDialer) emitStatus(id string, st remoteclient.Status, detail string) {
	d.mu.Lock()
	fn := d.onStatus[id]
	d.mu.Unlock()
	fn(st, detail)
}

func (d *fakeDialer) emitResync(id string) {
	d.mu.Lock()
	fn := d.onResync[id]
	d.mu.Unlock()
	fn()
}

type emittedEvent struct {
	name string
	data any
}

type recordEmitter struct {
	mu     sync.Mutex
	events []emittedEvent
}

func (r *recordEmitter) Emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, emittedEvent{name: name, data: data})
}

func (r *recordEmitter) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.events))
	for _, e := range r.events {
		out = append(out, e.name)
	}
	return out
}

func (r *recordEmitter) count(name string) int {
	n := 0
	for _, got := range r.names() {
		if got == name {
			n++
		}
	}
	return n
}

func (r *recordEmitter) last(name string) (any, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.events) - 1; i >= 0; i-- {
		if r.events[i].name == name {
			return r.events[i].data, true
		}
	}
	return nil, false
}

type recordNotifier struct {
	mu   sync.Mutex
	reqs []desktop.NotificationRequest
}

func (r *recordNotifier) notify(req desktop.NotificationRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reqs = append(r.reqs, req)
}

func (r *recordNotifier) all() []desktop.NotificationRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]desktop.NotificationRequest(nil), r.reqs...)
}

// failingTokens wraps a TokenStore and can fail Set.
type failingTokens struct {
	remoteclient.TokenStore
	setErr error
}

func (f *failingTokens) Set(envID, token string) error {
	if f.setErr != nil {
		return f.setErr
	}
	return f.TokenStore.Set(envID, token)
}

type envRig struct {
	t       *testing.T
	dir     string
	store   *remoteclient.EnvStore
	tokens  remoteclient.TokenStore
	dialer  *fakeDialer
	ui      *recordEmitter
	notes   *recordNotifier
	svc     *EnvironmentService
	probe   remoteclient.DiscoveryOptions
	ownID   string
	pairErr error
	pairTok string
	pairSrv string
	pairs   int
	ids     int

	codeRes        remoteclient.PairResult
	codeFP         string
	codeErr        error
	codeCalls      int
	approval       *fakePending
	approvalBase   string
	approvalDevice string
	approvalCalls  int
	// now is the injected clock for pair request deadlines.
	now time.Time
}

func newEnvRig(t *testing.T) *envRig {
	t.Helper()
	dir := t.TempDir()
	store, err := remoteclient.OpenEnvStore(filepath.Join(dir, "environments.json"))
	if err != nil {
		t.Fatalf("OpenEnvStore: %v", err)
	}
	rig := &envRig{
		t:       t,
		dir:     dir,
		store:   store,
		tokens:  remoteclient.NewMemoryTokenStore(),
		dialer:  newFakeDialer(),
		ui:      &recordEmitter{},
		notes:   &recordNotifier{},
		pairTok: "fbt_testtoken",
		pairSrv: "srv-1",
		now:     time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC),
	}
	rig.svc = rig.build(rig.tokens)
	return rig
}

// build constructs a service over the rig's store and the given token store.
func (r *envRig) build(tokens remoteclient.TokenStore) *EnvironmentService {
	r.t.Helper()
	svc, err := newEnvironmentService(environmentDeps{
		store:      r.store,
		tokens:     tokens,
		dataDir:    r.dir,
		appVersion: "1.0.0",
		pair: func(ctx context.Context, link remoteclient.PairLink, name, id string) (string, string, error) {
			r.pairs++
			if r.pairErr != nil {
				return "", "", r.pairErr
			}
			return r.pairTok, r.pairSrv, nil
		},
		pairCode: func(ctx context.Context, baseURL, code, name, id string) (remoteclient.PairResult, string, error) {
			r.codeCalls++
			if r.codeErr != nil {
				return remoteclient.PairResult{}, "", r.codeErr
			}
			return r.codeRes, r.codeFP, nil
		},
		startApproval: func(ctx context.Context, baseURL, name, id string) (pendingPair, error) {
			r.approvalCalls++
			r.approvalBase, r.approvalDevice = baseURL, id
			if r.approval == nil {
				return nil, errors.New("no approval configured")
			}
			return r.approval, nil
		},
		dial:        r.dialer.dial,
		ui:          r.ui,
		notify:      r.notes.notify,
		now:         func() time.Time { return r.now },
		probe:       r.probe,
		ownServerID: func() string { return r.ownID },
		newID: func() string {
			r.ids++
			return "env-id-" + string(rune('a'+r.ids-1))
		},
	})
	if err != nil {
		r.t.Fatalf("newEnvironmentService: %v", err)
	}
	return svc
}

// seed stores an environment and its token without going through Add.
func (r *envRig) seed(id, name string) {
	r.t.Helper()
	if err := r.store.Put(remoteclient.Environment{
		ID: id, Name: name, URL: "wss://100.64.0.7:7420", Fingerprint: strings.Repeat("a", 64),
	}); err != nil {
		r.t.Fatalf("Put: %v", err)
	}
	if err := r.tokens.Set(id, "fbt_"+id); err != nil {
		r.t.Fatalf("tokens.Set: %v", err)
	}
}

func (r *envRig) activate(id string) {
	r.t.Helper()
	if err := r.store.SetActive(id); err != nil {
		r.t.Fatalf("SetActive(%s): %v", id, err)
	}
}

const testPairLink = "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa"

func rawFrame(name string, data string) remoteserver.EventFrame {
	return remoteserver.EventFrame{Type: "event", Seq: 1, Name: name, Data: json.RawMessage(data)}
}

// ---- List / SetActive / Status --------------------------------------------

func TestEnvironmentListLocalFirst(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-b", "Beta")
	rig.seed("srv-a", "Alpha")

	views := rig.svc.List()
	if len(views) != 3 {
		t.Fatalf("List len = %d, want 3", len(views))
	}
	if views[0].ID != remoteclient.LocalEnvID || !views[0].Local || !views[0].Active {
		t.Fatalf("first view = %+v, want active local", views[0])
	}
	for _, v := range views[1:] {
		if v.Local {
			t.Fatalf("remote view marked Local: %+v", v)
		}
	}
}

func TestEnvironmentSetActiveUnknownIsError(t *testing.T) {
	rig := newEnvRig(t)
	if err := rig.svc.SetActive("missing"); err == nil {
		t.Fatal("SetActive(unknown) returned nil error")
	}
	if got := rig.svc.Active(); got != remoteclient.LocalEnvID {
		t.Fatalf("Active() = %q, want local", got)
	}
}

func TestEnvironmentSetActivePersists(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	if err := rig.svc.SetActive("srv-a"); err != nil {
		t.Fatalf("SetActive: %v", err)
	}
	reopened, err := remoteclient.OpenEnvStore(filepath.Join(rig.dir, "environments.json"))
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened.Active() != "srv-a" {
		t.Fatalf("persisted active = %q, want srv-a", reopened.Active())
	}
}

// ---- Start / missing credentials / Shutdown -------------------------------

func TestEnvironmentStartMissingTokenIsRevoked(t *testing.T) {
	rig := newEnvRig(t)
	if err := rig.store.Put(remoteclient.Environment{ID: "srv-a", Name: "Alpha", URL: "wss://100.64.0.7:7420"}); err != nil {
		t.Fatal(err)
	}
	rig.svc.start()

	if rig.dialer.dialCount() != 0 {
		t.Fatalf("dialed %d envs without a token", rig.dialer.dialCount())
	}
	view, err := rig.svc.Status("srv-a")
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if view.Status != "revoked" || view.StatusDetail != "missing credentials; forget and re-pair" {
		t.Fatalf("status = %q / %q", view.Status, view.StatusDetail)
	}
	if rig.ui.count("env:status") == 0 {
		t.Fatal("no env:status emitted for revoked env")
	}
}

func TestEnvironmentStartDialsEveryStoredEnvWithToken(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	if rig.dialer.dialCount() != 2 {
		t.Fatalf("dialCount = %d, want 2", rig.dialer.dialCount())
	}
	if rig.dialer.dialToken["srv-a"] != "fbt_srv-a" {
		t.Fatalf("dial token for srv-a = %q", rig.dialer.dialToken["srv-a"])
	}
}

func TestEnvironmentShutdownClosesAllConns(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.svc.shutdown()
	for _, id := range []string{"srv-a", "srv-b"} {
		if !rig.dialer.conn(id).isClosed() {
			t.Fatalf("conn %s not closed by Shutdown", id)
		}
	}
}

// ---- Routing rules ---------------------------------------------------------

func TestEnvironmentRemoteEventFromActiveEnvReachesUIDirectly(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.activate("srv-a")

	rig.dialer.emitEvent("srv-a", rawFrame("canvas:thought", `{"id":"t1"}`))

	data, ok := rig.ui.last("canvas:thought")
	if !ok {
		t.Fatal("active env event not emitted to ui")
	}
	if raw, isRaw := data.(json.RawMessage); !isRaw || string(raw) != `{"id":"t1"}` {
		t.Fatalf("emitted data = %#v, want raw json", data)
	}
}

func TestEnvironmentRemoteEventFromInactiveEnvIsDropped(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.activate("srv-a")

	rig.dialer.emitEvent("srv-b", rawFrame("canvas:thought", `{"id":"x"}`))

	if rig.ui.count("canvas:thought") != 0 {
		t.Fatal("inactive env event reached ui")
	}
}

func TestEnvironmentFlowNotifyFromInactiveEnvNotifiesOnly(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.activate("srv-a")

	rig.dialer.emitEvent("srv-b", rawFrame("flow-notify", `{"title":"Done","message":"Run ok","level":"info","run_id":"r9","node_id":"n1"}`))

	if rig.ui.count("flow-notify") != 0 {
		t.Fatal("inactive env flow-notify reached ui")
	}
	reqs := rig.notes.all()
	if len(reqs) != 1 {
		t.Fatalf("notify calls = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.ID != "env-srv-b-r9" {
		t.Fatalf("ID = %q, want env-srv-b-r9", req.ID)
	}
	if req.Title != "Done" || req.Body != "Run ok" {
		t.Fatalf("title/body = %q/%q", req.Title, req.Body)
	}
	if req.Subtitle != "Beta · Flows" {
		t.Fatalf("Subtitle = %q, want \"Beta · Flows\"", req.Subtitle)
	}
	if req.Source != "flow" || req.Screen != "flows" {
		t.Fatalf("source/screen = %q/%q", req.Source, req.Screen)
	}
	if !req.Silent {
		t.Fatal("info level should be Silent=true")
	}
}

func TestEnvironmentFlowNotifyErrorLevelIsNotSilent(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	rig.activate("srv-a")

	rig.dialer.emitEvent("srv-a", rawFrame("flow-notify", `{"title":"Boom","message":"x","level":"error","node_id":"n4"}`))

	reqs := rig.notes.all()
	if len(reqs) != 1 {
		t.Fatalf("notify calls = %d, want 1", len(reqs))
	}
	if reqs[0].Silent {
		t.Fatal("error level must not be silent")
	}
	if reqs[0].ID != "env-srv-a-n4" {
		t.Fatalf("ID = %q, want env-srv-a-n4 (falls back to node_id)", reqs[0].ID)
	}
}

func TestEnvironmentFlowNotifyFromActiveEnvAlsoForwardsToUI(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	rig.activate("srv-a")

	rig.dialer.emitEvent("srv-a", rawFrame("flow-notify", `{"title":"T","message":"M","run_id":"r1"}`))

	if rig.ui.count("flow-notify") != 1 {
		t.Fatal("active env flow-notify not forwarded to ui")
	}
	if len(rig.notes.all()) != 1 {
		t.Fatal("active env flow-notify not notified")
	}
}

func TestEnvironmentResyncOnlyForActiveEnv(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.activate("srv-a")

	rig.dialer.emitResync("srv-b")
	if rig.ui.count("env:resync") != 0 {
		t.Fatal("inactive resync emitted env:resync")
	}

	rig.dialer.emitResync("srv-a")
	data, ok := rig.ui.last("env:resync")
	if !ok {
		t.Fatal("active resync did not emit env:resync")
	}
	if m, _ := data.(map[string]any); m["id"] != "srv-a" {
		t.Fatalf("env:resync data = %#v", data)
	}
}

func TestEnvironmentStatusEmittedForEveryEnv(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.activate("srv-a")

	rig.dialer.emitStatus("srv-b", remoteclient.StatusReconnecting, "dial timeout")

	data, ok := rig.ui.last("env:status")
	if !ok {
		t.Fatal("no env:status emitted")
	}
	m, _ := data.(map[string]any)
	if m["id"] != "srv-b" || m["status"] != "reconnecting" || m["detail"] != "dial timeout" {
		t.Fatalf("env:status = %#v", data)
	}
	view, _ := rig.svc.Status("srv-b")
	if view.Status != "reconnecting" || view.StatusDetail != "dial timeout" {
		t.Fatalf("Status view = %+v", view)
	}
}

// ---- Invoke ----------------------------------------------------------------

func TestEnvironmentInvokeLocalRefused(t *testing.T) {
	rig := newEnvRig(t)
	if _, err := rig.svc.Invoke("local", "x.Method", "[]"); err == nil {
		t.Fatal("Invoke(local) returned nil error")
	}
}

func TestEnvironmentInvokeUnknownEnvRefused(t *testing.T) {
	rig := newEnvRig(t)
	if _, err := rig.svc.Invoke("nope", "x.Method", "[]"); err == nil {
		t.Fatal("Invoke(unknown) returned nil error")
	}
}

func TestEnvironmentInvokePassesArgsAndReturnsRaw(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	c := rig.dialer.conn("srv-a")
	c.result = json.RawMessage(`{"ok":true}`)

	out, err := rig.svc.Invoke("srv-a", "canvas.List", `[1,"two"]`)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if out != `{"ok":true}` {
		t.Fatalf("out = %q", out)
	}
	if len(c.calls) != 1 || c.calls[0].method != "canvas.List" || len(c.calls[0].args) != 2 {
		t.Fatalf("calls = %+v", c.calls)
	}
	if !c.invokeCtxOK {
		t.Fatal("Invoke context has no deadline (10 minute timeout expected)")
	}
}

func TestEnvironmentInvokeEmptyResultIsNull(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	rig.dialer.conn("srv-a").result = nil

	out, err := rig.svc.Invoke("srv-a", "m", "null")
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if out != "null" {
		t.Fatalf("out = %q, want null", out)
	}
}

func TestEnvironmentInvokeBadArgsJSON(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	if _, err := rig.svc.Invoke("srv-a", "m", `{"not":"array"}`); err == nil {
		t.Fatal("non-array args accepted")
	}
}

// ---- Add -------------------------------------------------------------------

func TestEnvironmentAddSuccess(t *testing.T) {
	rig := newEnvRig(t)
	view, err := rig.svc.Add(testPairLink, "  Office box  ")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if view.ID != "env-id-a" || view.Name != "Office box" || view.Local {
		t.Fatalf("view = %+v", view)
	}
	if view.URL != "wss://100.64.0.7:7420" {
		t.Fatalf("URL = %q", view.URL)
	}
	if tok, err := rig.tokens.Get("env-id-a"); err != nil || tok != rig.pairTok {
		t.Fatalf("token = %q, %v", tok, err)
	}
	env, ok := rig.store.Get("env-id-a")
	if !ok || env.ServerID != rig.pairSrv || env.DeviceID == "" {
		t.Fatalf("stored env = %+v ok=%v", env, ok)
	}
	if _, err := os.Stat(filepath.Join(rig.dir, "device-id")); err != nil {
		t.Fatalf("device-id not created: %v", err)
	}
	if rig.dialer.dialCount() != 1 {
		t.Fatalf("dialCount = %d, want 1", rig.dialer.dialCount())
	}
}

func TestEnvironmentAddDefaultsNameToHostname(t *testing.T) {
	rig := newEnvRig(t)
	view, err := rig.svc.Add(testPairLink, "   ")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if view.Name != "100.64.0.7" {
		t.Fatalf("Name = %q, want hostname 100.64.0.7", view.Name)
	}
}

func TestEnvironmentAddTruncatesName(t *testing.T) {
	rig := newEnvRig(t)
	view, err := rig.svc.Add(testPairLink, strings.Repeat("n", 100))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if len([]rune(view.Name)) != 64 {
		t.Fatalf("name len = %d, want 64", len([]rune(view.Name)))
	}
}

func TestEnvironmentAddRollsBackOnPairFailure(t *testing.T) {
	rig := newEnvRig(t)
	rig.pairErr = errors.New("pair code expired")

	if _, err := rig.svc.Add(testPairLink, "x"); err == nil {
		t.Fatal("Add succeeded despite pair failure")
	}
	if len(rig.store.List()) != 0 {
		t.Fatalf("stored envs after failed pair: %+v", rig.store.List())
	}
	if rig.dialer.dialCount() != 0 {
		t.Fatal("dialed after failed pair")
	}
}

func TestEnvironmentAddRejectsBadLinkBeforePairing(t *testing.T) {
	rig := newEnvRig(t)
	if _, err := rig.svc.Add("https://example.com", "x"); err == nil {
		t.Fatal("bad link accepted")
	}
	if rig.pairs != 0 {
		t.Fatalf("pair called %d times for a bad link", rig.pairs)
	}
}

func TestEnvironmentAddRollsBackOnTokenSetFailure(t *testing.T) {
	rig := newEnvRig(t)
	failing := &failingTokens{TokenStore: remoteclient.NewMemoryTokenStore(), setErr: errors.New("keychain locked")}
	rig.svc = rig.build(failing)

	if _, err := rig.svc.Add(testPairLink, "x"); err == nil {
		t.Fatal("Add succeeded despite token Set failure")
	}
	if len(rig.store.List()) != 0 {
		t.Fatalf("stored envs after token failure: %+v", rig.store.List())
	}
	if _, err := failing.Get("env-id-a"); err == nil {
		t.Fatal("token left behind after rollback")
	}
	if rig.dialer.dialCount() != 0 {
		t.Fatal("dialed after token failure")
	}
}

// ---- Rename / Forget -------------------------------------------------------

func TestEnvironmentRename(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	if err := rig.svc.Rename("srv-a", "Renamed"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	env, _ := rig.store.Get("srv-a")
	if env.Name != "Renamed" {
		t.Fatalf("Name = %q", env.Name)
	}
	if err := rig.svc.Rename("missing", "x"); err == nil {
		t.Fatal("Rename(missing) returned nil error")
	}
}

func TestEnvironmentForgetActiveCallsRevokeAndResetsToLocal(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.activate("srv-a")
	c := rig.dialer.conn("srv-a")
	c.status = remoteclient.StatusConnected

	if err := rig.svc.Forget("srv-a"); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	if got := rig.svc.Active(); got != remoteclient.LocalEnvID {
		t.Fatalf("Active after forget = %q, want local", got)
	}
	methods := c.methods()
	if len(methods) != 1 || methods[0] != "$server.RevokeSelf" {
		t.Fatalf("calls on forgotten conn = %v, want [$server.RevokeSelf]", methods)
	}
	if !c.isClosed() {
		t.Fatal("forgotten conn not closed")
	}
	if _, err := rig.tokens.Get("srv-a"); err == nil {
		t.Fatal("token survived Forget")
	}
	if _, ok := rig.store.Get("srv-a"); ok {
		t.Fatal("env survived Forget")
	}
	if _, ok := rig.store.Get("srv-b"); !ok {
		t.Fatal("unrelated env removed by Forget")
	}
}

func TestEnvironmentForgetDisconnectedSkipsRevoke(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	c := rig.dialer.conn("srv-a")
	c.status = remoteclient.StatusOffline

	if err := rig.svc.Forget("srv-a"); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	if len(c.methods()) != 0 {
		t.Fatalf("RevokeSelf called while offline: %v", c.methods())
	}
	if _, ok := rig.store.Get("srv-a"); ok {
		t.Fatal("env survived Forget while offline")
	}
}

// ---- envRouter -------------------------------------------------------------

func TestEnvRouterLocalActiveForwardsEverything(t *testing.T) {
	rig := newEnvRig(t)
	ui := &recordEmitter{}
	router := &envRouter{active: rig.svc.Active, ui: ui, notify: rig.notes.notify}

	router.Emit("canvas:thought", map[string]int{"n": 1})
	router.Emit("flow-notify", map[string]string{"title": "T"})

	if ui.count("canvas:thought") != 1 || ui.count("flow-notify") != 1 {
		t.Fatalf("ui events = %v", ui.names())
	}
	if len(rig.notes.all()) != 0 {
		t.Fatal("local active flow-notify must not use the remote notify path")
	}
}

func TestEnvRouterRemoteActiveForwardsOnlyLocalOnly(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.activate("srv-a")
	ui := &recordEmitter{}
	router := &envRouter{active: rig.svc.Active, ui: ui, notify: rig.notes.notify}

	router.Emit("canvas:thought", map[string]int{"n": 1})
	router.Emit("desktop:files-dropped", map[string]int{"n": 2})
	router.Emit("env:status", map[string]int{"n": 3})

	got := ui.names()
	if len(got) != 2 || got[0] != "desktop:files-dropped" || got[1] != "env:status" {
		t.Fatalf("ui events = %v, want desktop:files-dropped and env:status", got)
	}
}

func TestEnvRouterRemoteActiveLocalFlowNotifyNotifiesThisMachine(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.activate("srv-a")
	ui := &recordEmitter{}
	router := &envRouter{active: rig.svc.Active, ui: ui, notify: rig.notes.notify}

	router.Emit("flow-notify", struct {
		RunID    string `json:"run_id"`
		NodeID   string `json:"node_id"`
		Title    string `json:"title"`
		Message  string `json:"message"`
		Level    string `json:"level,omitempty"`
		RepoPath string `json:"repo_path,omitempty"`
	}{RunID: "loc-1", NodeID: "n2", Title: "Local", Message: "done", Level: "info", RepoPath: `C:\repo`})

	if ui.count("flow-notify") != 0 {
		t.Fatal("local flow-notify reached ui while remote active")
	}
	reqs := rig.notes.all()
	if len(reqs) != 1 {
		t.Fatalf("notify calls = %d, want 1", len(reqs))
	}
	if reqs[0].Subtitle != "This machine · Flows" || reqs[0].Title != "Local" || reqs[0].Body != "done" {
		t.Fatalf("request = %+v", reqs[0])
	}
	if reqs[0].RunID != "loc-1" || reqs[0].RepoPath != `C:\repo` {
		t.Fatalf("local run/repo not carried: %+v", reqs[0])
	}
}

func TestLocalOnly(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"desktop:files-dropped", true},
		{"desktop:window-focus", true},
		{"launcher:status", true},
		{"quickreach:result", true},
		{"env:status", true},
		{"env:resync", true},
		{"share:client", true},
		{"gui:state", true},
		{"rtk-status-changed", true},
		{"fabrik-notification-clicked", true},
		{"canvas:thought", false},
		{"flow-notify", false},
		{"environment:x", false},
		{"rtk-status-changed-extra", false},
		{"fabrik-notification-clicked-x", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := localOnlyEvent(tc.name); got != tc.want {
			t.Errorf("localOnlyEvent(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// ---- Fix round 1 ------------------------------------------------------------

func TestEnvironmentStartTwiceDialsOncePerEnvAndDeliversOnce(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.seed("srv-b", "Beta")
	rig.svc.start()
	rig.svc.start()

	if got := len(rig.dialer.dialsFor("srv-a")); got != 1 {
		t.Fatalf("dials for srv-a = %d, want 1", got)
	}
	if got := len(rig.dialer.dialsFor("srv-b")); got != 1 {
		t.Fatalf("dials for srv-b = %d, want 1", got)
	}
	rig.activate("srv-a")
	rig.dialer.emitEvent("srv-a", rawFrame("canvas:thought", `{"id":"once"}`))
	if got := rig.ui.count("canvas:thought"); got != 1 {
		t.Fatalf("remote event delivered %d times, want 1", got)
	}
}

func TestEnvironmentRedialClosesOldConnAndIgnoresStaleCallbacks(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	rig.activate("srv-a")

	env, _ := rig.store.Get("srv-a")
	rig.svc.connect(env, "fbt_new")

	dials := rig.dialer.dialsFor("srv-a")
	if len(dials) != 2 {
		t.Fatalf("dials = %d, want 2", len(dials))
	}
	old := dials[0]
	if !old.conn.isClosed() {
		t.Fatal("old conn not closed on re-dial")
	}

	old.onEvent(rawFrame("flow-notify", `{"title":"stale","run_id":"r1"}`))
	old.onEvent(rawFrame("canvas:thought", `{"id":"stale"}`))
	old.onStatus(remoteclient.StatusOffline, "stale")
	old.onResync()
	if n := len(rig.notes.all()); n != 0 {
		t.Fatalf("stale flow-notify notified %d times", n)
	}
	if rig.ui.count("canvas:thought") != 0 || rig.ui.count("env:resync") != 0 {
		t.Fatalf("stale callbacks reached ui: %v", rig.ui.names())
	}
	for _, e := range rig.ui.events {
		if e.name == "env:status" {
			if m, _ := e.data.(map[string]any); m["detail"] == "stale" {
				t.Fatal("stale status reached ui")
			}
		}
	}

	dials[1].onEvent(rawFrame("canvas:thought", `{"id":"live"}`))
	if rig.ui.count("canvas:thought") != 1 {
		t.Fatal("live callback from current conn not delivered")
	}
}

func TestEnvironmentForgetIgnoresLateCallbacks(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()
	rig.activate("srv-a")
	dial := rig.dialer.dialsFor("srv-a")[0]
	dial.conn.status = remoteclient.StatusOffline

	if err := rig.svc.Forget("srv-a"); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	beforeEvents := len(rig.ui.names())

	dial.onEvent(rawFrame("flow-notify", `{"title":"late","run_id":"r9"}`))
	dial.onStatus(remoteclient.StatusReconnecting, "late")
	dial.onResync()

	if n := len(rig.notes.all()); n != 0 {
		t.Fatalf("late flow-notify after Forget notified %d times", n)
	}
	if got := len(rig.ui.names()); got != beforeEvents {
		t.Fatalf("late callbacks emitted %d ui events after Forget", got-beforeEvents)
	}
}

func TestEnvironmentFlowNotifyWithoutIDsGetsUniqueIDs(t *testing.T) {
	rig := newEnvRig(t)
	rig.seed("srv-a", "Alpha")
	rig.svc.start()

	rig.dialer.emitEvent("srv-a", rawFrame("flow-notify", `{"title":"one"}`))
	rig.dialer.emitEvent("srv-a", rawFrame("flow-notify", `{"title":"two"}`))

	reqs := rig.notes.all()
	if len(reqs) != 2 {
		t.Fatalf("notify calls = %d, want 2", len(reqs))
	}
	if reqs[0].ID == reqs[1].ID {
		t.Fatalf("IDs collide: %q", reqs[0].ID)
	}
	if !strings.HasPrefix(reqs[0].ID, "env-srv-a-") {
		t.Fatalf("ID = %q, want env-srv-a- prefix", reqs[0].ID)
	}
}

func TestEnvironmentDisplayNameFallsBackToRemote(t *testing.T) {
	if got := displayName("  ", ""); got != "Remote" {
		t.Fatalf("displayName(empty, empty) = %q, want Remote", got)
	}
}

func TestEnsureDeviceIDCreatesOnceWithStableValue(t *testing.T) {
	dir := t.TempDir()
	first, err := ensureDeviceID(dir)
	if err != nil || first == "" {
		t.Fatalf("ensureDeviceID: %q, %v", first, err)
	}
	second, err := ensureDeviceID(dir)
	if err != nil || second != first {
		t.Fatalf("second call = %q, %v; want %q", second, err, first)
	}
}

// Compile-time guard: the router is an events.Emitter.
var _ events.Emitter = (*envRouter)(nil)

// fakePending is a pending pair approval the test releases by hand.
type fakePending struct {
	id         string
	code       string
	fp         string
	codeLogged bool
	result     remoteclient.PairResult
	err        error
	release    chan struct{}
	closes     atomic.Int32
}

// Close records that the service released this request.
func (f *fakePending) Close() { f.closes.Add(1) }

func newFakePending(id, code, fp string) *fakePending {
	return &fakePending{id: id, code: code, fp: fp, release: make(chan struct{})}
}

func (f *fakePending) ID() string          { return f.id }
func (f *fakePending) Code() string        { return f.code }
func (f *fakePending) Fingerprint() string { return f.fp }
func (f *fakePending) CodeLogged() bool    { return f.codeLogged }
func (f *fakePending) Wait(ctx context.Context) (remoteclient.PairResult, error) {
	if f.codeLogged {
		return remoteclient.PairResult{}, remoteclient.ErrApprovalCodeLogged
	}
	select {
	case <-f.release:
		return f.result, f.err
	case <-ctx.Done():
		return remoteclient.PairResult{}, ctx.Err()
	}
}

const testServerBase = "https://100.64.0.7:7420"
const testFingerprint = "3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40"

func TestEnvironmentStartPairRequestReturnsCodeAndFingerprint(t *testing.T) {
	rig := newEnvRig(t)
	rig.approval = newFakePending("req-1", "482 913", testFingerprint)

	view, err := rig.svc.StartPairRequest(testServerBase, "Office")
	if err != nil {
		t.Fatalf("StartPairRequest: %v", err)
	}
	want := PairRequestView{RequestID: "req-1", Code: "482 913", Fingerprint: testFingerprint}
	if view != want {
		t.Fatalf("view = %+v, want %+v", view, want)
	}
	if rig.approvalBase != testServerBase || rig.approvalDevice == "" {
		t.Fatalf("startApproval got base %q device %q", rig.approvalBase, rig.approvalDevice)
	}
}

func TestEnvironmentStartPairRequestCodeLoggedIsSuccess(t *testing.T) {
	rig := newEnvRig(t)
	pending := newFakePending("", "", testFingerprint)
	pending.codeLogged = true
	rig.approval = pending

	view, err := rig.svc.StartPairRequest(testServerBase, "Office")
	if err != nil {
		t.Fatalf("StartPairRequest: %v", err)
	}
	want := PairRequestView{Fingerprint: testFingerprint, CodeLogged: true}
	if view != want {
		t.Fatalf("view = %+v, want %+v", view, want)
	}
	if got := pending.closes.Load(); got != 1 {
		t.Fatalf("Close calls = %d, want 1", got)
	}
	if len(rig.svc.pairs) != 0 {
		t.Fatalf("pairs = %d, want none stored for a console-logged code", len(rig.svc.pairs))
	}
	if _, err := rig.svc.AwaitPairRequest(""); err == nil {
		t.Fatal("awaiting a console-logged request succeeded")
	}
}

func TestEnvironmentStartPairRequestRejectsHTTP(t *testing.T) {
	rig := newEnvRig(t)
	rig.approval = newFakePending("req-1", "482 913", testFingerprint)
	if _, err := rig.svc.StartPairRequest("http://100.64.0.7:7420", "Office"); err == nil {
		t.Fatal("http:// accepted")
	}
	if rig.approvalCalls != 0 {
		t.Fatalf("startApproval called %d times for a bad address", rig.approvalCalls)
	}
}

func TestEnvironmentAwaitPairRequestStoresAndConnects(t *testing.T) {
	rig := newEnvRig(t)
	pending := newFakePending("req-1", "482 913", testFingerprint)
	pending.result = remoteclient.PairResult{Token: "fbt_approved", ServerID: "srv-9"}
	rig.approval = pending
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
		t.Fatal(err)
	}
	close(pending.release)

	view, err := rig.svc.AwaitPairRequest("req-1")
	if err != nil {
		t.Fatalf("AwaitPairRequest: %v", err)
	}
	if view.ID != "env-id-a" || view.Name != "Office" || view.URL != "wss://100.64.0.7:7420" || view.Fingerprint != testFingerprint {
		t.Fatalf("view = %+v", view)
	}
	if tok, err := rig.tokens.Get("env-id-a"); err != nil || tok != "fbt_approved" {
		t.Fatalf("token = %q, %v", tok, err)
	}
	env, ok := rig.store.Get("env-id-a")
	if !ok || env.ServerID != "srv-9" || env.DeviceID == "" || env.Fingerprint != testFingerprint {
		t.Fatalf("stored env = %+v ok=%v", env, ok)
	}
	if rig.dialer.dialCount() != 1 {
		t.Fatalf("dialCount = %d, want 1", rig.dialer.dialCount())
	}
	if _, err := rig.svc.AwaitPairRequest("req-1"); err == nil {
		t.Fatal("second await of a finished request succeeded")
	}
}

func TestEnvironmentAwaitPairRequestErrorsAreDistinguishable(t *testing.T) {
	cases := []error{remoteclient.ErrApprovalDenied, remoteclient.ErrApprovalExpired, remoteclient.ErrApprovalUnavailable}
	want := []string{"approval_denied", "approval_expired", "approval_unavailable"}
	for i, cause := range cases {
		rig := newEnvRig(t)
		pending := newFakePending("req-x", "482 913", testFingerprint)
		pending.err = cause
		rig.approval = pending
		if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
			t.Fatal(err)
		}
		close(pending.release)
		_, err := rig.svc.AwaitPairRequest("req-x")
		if err == nil || err.Error() != want[i] {
			t.Fatalf("AwaitPairRequest err = %v, want %q", err, want[i])
		}
		if len(rig.store.List()) != 0 || rig.dialer.dialCount() != 0 {
			t.Fatalf("environment stored or dialed after %q", want[i])
		}
	}
}

func TestEnvironmentCancelPairRequestEndsWait(t *testing.T) {
	rig := newEnvRig(t)
	rig.approval = newFakePending("req-c", "482 913", testFingerprint)
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() {
		_, err := rig.svc.AwaitPairRequest("req-c")
		errCh <- err
	}()
	if err := rig.svc.CancelPairRequest("req-c"); err != nil {
		t.Fatalf("CancelPairRequest: %v", err)
	}
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("canceled await succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AwaitPairRequest did not return after cancel")
	}
	if len(rig.store.List()) != 0 {
		t.Fatal("environment stored after cancel")
	}
	if _, err := rig.svc.AwaitPairRequest("req-c"); err == nil {
		t.Fatal("canceled request still known")
	}
}

func TestEnvironmentAwaitUnknownPairRequest(t *testing.T) {
	rig := newEnvRig(t)
	if _, err := rig.svc.AwaitPairRequest("nope"); err == nil {
		t.Fatal("unknown request accepted")
	}
}

func TestEnvironmentAddWithCode(t *testing.T) {
	rig := newEnvRig(t)
	rig.codeRes = remoteclient.PairResult{Token: "fbt_code", ServerID: "srv-c"}
	rig.codeFP = testFingerprint

	view, err := rig.svc.AddWithCode("100.64.0.7:7420", "fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa", "  Code box ")
	if err != nil {
		t.Fatalf("AddWithCode: %v", err)
	}
	if view.Name != "Code box" || view.URL != "wss://100.64.0.7:7420" || view.Fingerprint != testFingerprint {
		t.Fatalf("view = %+v", view)
	}
	if tok, err := rig.tokens.Get(view.ID); err != nil || tok != "fbt_code" {
		t.Fatalf("token = %q, %v", tok, err)
	}
	if rig.dialer.dialCount() != 1 {
		t.Fatalf("dialCount = %d, want 1", rig.dialer.dialCount())
	}
}

func TestEnvironmentAddWithCodeRejectsHTTPBeforePairing(t *testing.T) {
	rig := newEnvRig(t)
	if _, err := rig.svc.AddWithCode("http://100.64.0.7:7420", "fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa", "x"); err == nil {
		t.Fatal("http:// accepted")
	}
	if rig.codeCalls != 0 {
		t.Fatalf("pairCode called %d times for a bad address", rig.codeCalls)
	}
}

func TestEnvironmentAddWithCodeFailureStoresNothing(t *testing.T) {
	rig := newEnvRig(t)
	rig.codeErr = remoteclient.ErrPairCodeInvalid
	if _, err := rig.svc.AddWithCode("100.64.0.7:7420", "fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa", "x"); !errors.Is(err, remoteclient.ErrPairCodeInvalid) {
		t.Fatalf("err = %v, want ErrPairCodeInvalid", err)
	}
	if len(rig.store.List()) != 0 {
		t.Fatal("environment stored after failed pairing")
	}
}

func TestEnvironmentCancelBeforeAwaitReleasesEntryAndConnections(t *testing.T) {
	rig := newEnvRig(t)
	pending := newFakePending("req-cb", "482 913", testFingerprint)
	rig.approval = pending
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
		t.Fatal(err)
	}
	if err := rig.svc.CancelPairRequest("req-cb"); err != nil {
		t.Fatalf("CancelPairRequest: %v", err)
	}
	if n := pending.closes.Load(); n != 1 {
		t.Fatalf("Close called %d times on cancel, want 1", n)
	}
	if _, err := rig.svc.AwaitPairRequest("req-cb"); err == nil {
		t.Fatal("await after cancel found the entry")
	}
}

func TestEnvironmentAwaitFinishedRequestReleasesConnections(t *testing.T) {
	rig := newEnvRig(t)
	pending := newFakePending("req-af", "482 913", testFingerprint)
	pending.result = remoteclient.PairResult{Token: "fbt_af", ServerID: "srv-af"}
	rig.approval = pending
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
		t.Fatal(err)
	}
	close(pending.release)
	if _, err := rig.svc.AwaitPairRequest("req-af"); err != nil {
		t.Fatalf("AwaitPairRequest: %v", err)
	}
	if n := pending.closes.Load(); n != 1 {
		t.Fatalf("Close called %d times after await, want 1", n)
	}
}

// TestEnvironmentExpiredUnclaimedRequestIsReclaimed uses the injected clock: an abandoned request past its
// two-minute deadline is closed and forgotten by the next service call.
func TestEnvironmentExpiredUnclaimedRequestIsReclaimed(t *testing.T) {
	rig := newEnvRig(t)
	abandoned := newFakePending("req-old", "482 913", testFingerprint)
	rig.approval = abandoned
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
		t.Fatal(err)
	}

	rig.now = rig.now.Add(pairLifetime - time.Second)
	if err := rig.svc.CancelPairRequest("unrelated"); err != nil {
		t.Fatal(err)
	}
	if abandoned.closes.Load() != 0 {
		t.Fatal("request reclaimed before its deadline")
	}

	rig.now = rig.now.Add(2 * time.Second)
	rig.approval = newFakePending("req-new", "123 456", testFingerprint)
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
		t.Fatal(err)
	}
	if abandoned.closes.Load() != 1 {
		t.Fatalf("expired request closed %d times, want 1", abandoned.closes.Load())
	}
	if _, err := rig.svc.AwaitPairRequest("req-old"); err == nil {
		t.Fatal("expired request still awaitable")
	}
}

func TestEnvironmentShutdownReleasesPendingAndRefusesNewStart(t *testing.T) {
	rig := newEnvRig(t)
	pending := newFakePending("req-sd", "482 913", testFingerprint)
	rig.approval = pending
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); err != nil {
		t.Fatal(err)
	}
	rig.svc.shutdown()
	if n := pending.closes.Load(); n != 1 {
		t.Fatalf("shutdown closed pending request %d times, want 1", n)
	}
	rig.approval = newFakePending("req-after", "123 456", testFingerprint)
	if _, err := rig.svc.StartPairRequest(testServerBase, "Office"); !errors.Is(err, errServiceClosed) {
		t.Fatalf("StartPairRequest after shutdown err = %v, want errServiceClosed", err)
	}
}

// TestEnvironmentPairingRefusesWithoutDataDir: with no app data directory, every pairing path refuses with
// errNoDataDir before it contacts a server, and no device id is written to the working directory.
func TestEnvironmentPairingRefusesWithoutDataDir(t *testing.T) {
	rig := newEnvRig(t)
	rig.dir = ""
	svc := rig.build(rig.tokens)

	if _, err := svc.Add(testPairLink, "Laptop"); !errors.Is(err, errNoDataDir) {
		t.Fatalf("Add without data dir = %v, want errNoDataDir", err)
	}
	if _, err := svc.AddWithCode("https://100.64.0.7:7420", "482913", "Laptop"); !errors.Is(err, errNoDataDir) {
		t.Fatalf("AddWithCode without data dir = %v, want errNoDataDir", err)
	}
	if _, err := svc.StartPairRequest("https://100.64.0.7:7420", "Laptop"); !errors.Is(err, errNoDataDir) {
		t.Fatalf("StartPairRequest without data dir = %v, want errNoDataDir", err)
	}
	if rig.pairs != 0 || rig.codeCalls != 0 || rig.approvalCalls != 0 {
		t.Fatalf("server contacted without a data dir: pairs=%d codes=%d approvals=%d",
			rig.pairs, rig.codeCalls, rig.approvalCalls)
	}
	if _, err := os.Stat(envDeviceIDFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("device id file written to the working directory (stat err = %v)", err)
	}
}
