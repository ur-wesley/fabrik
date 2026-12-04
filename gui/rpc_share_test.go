//go:build !headless

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// shareEmitter keeps every emitted event so tests can assert on share:state.
type shareEmitter struct {
	mu     sync.Mutex
	events []string
}

func (r *shareEmitter) Emit(name string, _ any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, name)
}

func (r *shareEmitter) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

// fakeShareHandle records calls made through the shareHandle seam.
type fakeShareHandle struct {
	addr        string
	url         string
	fp          string
	revoked     []string
	devices     []remoteserver.PublicDevice
	permChanges []string
	decisions   []string
	// discoveryCalls records each SetDiscovery call. discoveryActive is what DiscoveryActive reports.
	discoveryCalls  []bool
	discoveryActive bool
	// connMu guards connFn and connected, which the ShareService hook reads from other goroutines.
	connMu    sync.Mutex
	connFn    func()
	connected []remoteserver.ConnectedDevice
}

func (f *fakeShareHandle) ConnectedDevices() []remoteserver.ConnectedDevice {
	f.connMu.Lock()
	defer f.connMu.Unlock()
	return append([]remoteserver.ConnectedDevice{}, f.connected...)
}

func (f *fakeShareHandle) OnConnectionsChanged(fn func()) {
	f.connMu.Lock()
	defer f.connMu.Unlock()
	f.connFn = fn
}

// setConnected replaces the connected list and fires the hook, as the real server does after a change.
func (f *fakeShareHandle) setConnected(devs []remoteserver.ConnectedDevice) {
	f.connMu.Lock()
	f.connected = devs
	fn := f.connFn
	f.connMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (f *fakeShareHandle) SetDiscovery(on bool) {
	f.discoveryCalls = append(f.discoveryCalls, on)
	f.discoveryActive = on
}

func (f *fakeShareHandle) DiscoveryActive() bool { return f.discoveryActive }

func (f *fakeShareHandle) DecidePairRequest(id string, allow bool, perms remoteserver.Permissions) error {
	f.decisions = append(f.decisions, fmt.Sprintf("%s:%t:%s", id, allow, perms.Preset))
	return nil
}

func (f *fakeShareHandle) Addr() string        { return f.addr }
func (f *fakeShareHandle) URL() string         { return f.url }
func (f *fakeShareHandle) Fingerprint() string { return f.fp }
func (f *fakeShareHandle) CreatePairCode() (string, time.Time, error) {
	return "fbk-testcode", time.Unix(1_900_000_000, 0), nil
}
func (f *fakeShareHandle) PairLink(code string) string {
	return "fabrik://pair?c=" + code
}
func (f *fakeShareHandle) Devices() []remoteserver.PublicDevice { return f.devices }
func (f *fakeShareHandle) RevokeDevice(id string) error {
	f.revoked = append(f.revoked, id)
	return nil
}
func (f *fakeShareHandle) SetDevicePermissions(id string, p remoteserver.Permissions) (remoteserver.PublicDevice, error) {
	f.permChanges = append(f.permChanges, id)
	return remoteserver.PublicDevice{ID: id, Permissions: p}, nil
}

// fakeStarter stands in for startRemoteServer and counts starts and closes.
// Its fields are guarded by mu because retry goroutines call start concurrently.
type fakeStarter struct {
	mu      sync.Mutex
	err     error
	starts  []remoteserver.Config
	handles []*fakeShareHandle
	closes  int
}

func (f *fakeStarter) start(cfg remoteserver.Config) (shareHandle, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, nil, f.err
	}
	// A bare IP gets a fake random port, as the real server does.
	addr := cfg.Addr
	if host, _, persist, err := remoteserver.ResolveListenAddr(addr); err == nil && persist {
		addr = net.JoinHostPort(host, strconv.Itoa(40000+len(f.starts)))
	}
	h := &fakeShareHandle{addr: addr, url: "wss://" + addr, fp: strings.Repeat("a", 64), discoveryActive: cfg.DiscoveryEnabled()}
	f.starts = append(f.starts, cfg)
	f.handles = append(f.handles, h)
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.closes++
		})
	}
	return h, cleanup, nil
}

func (f *fakeStarter) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

// counts returns the number of starts and closes seen so far.
func (f *fakeStarter) counts() (starts, closes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.starts), f.closes
}

// lastStart returns the config of the most recent successful start.
func (f *fakeStarter) lastStart() remoteserver.Config {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts[len(f.starts)-1]
}

func fixedSuggest(addrs ...string) func(context.Context) []string {
	return func(context.Context) []string { return addrs }
}

type shareFixture struct {
	svc     *ShareService
	starter *fakeStarter
	ui      *shareEmitter
	dir     string
}

func newShareFixture(t *testing.T, conflict func() *remoteserver.LockInfo) shareFixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "server")
	// A saved config with one shared folder, so sharing can start. Tests that need the
	// no-config state remove config.yaml themselves.
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Terminal: true, Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	starter := &fakeStarter{}
	ui := &shareEmitter{}
	svc := newShareService(shareDeps{
		appVersion:     "test",
		dir:            dir,
		ui:             ui,
		engineConflict: conflict,
		start:          starter.start,
		suggest:        fixedSuggest("192.168.1.10"),
		retryDelays:    []time.Duration{5 * time.Millisecond},
	})
	t.Cleanup(svc.shutdown)
	return shareFixture{svc: svc, starter: starter, ui: ui, dir: dir}
}

func TestShareSetSharingRejectsUnspecifiedAddr(t *testing.T) {
	fx := newShareFixture(t, nil)
	st, err := fx.svc.SetSharing(true, "0.0.0.0:7420")
	if err == nil {
		t.Fatal("expected 0.0.0.0 to be refused")
	}
	if st.Running || len(fx.starter.starts) != 0 {
		t.Fatalf("server must not start: running=%v starts=%d", st.Running, len(fx.starter.starts))
	}
}

func TestShareSetSharingRejectsInvalidAddr(t *testing.T) {
	fx := newShareFixture(t, nil)
	for _, addr := range []string{"example.com:7420", "8.8.8.8:7420", "127.0.0.1:99999"} {
		if _, err := fx.svc.SetSharing(true, addr); err == nil {
			t.Fatalf("SetSharing(%q) should fail", addr)
		}
	}
	if len(fx.starter.starts) != 0 {
		t.Fatalf("no server should start, got %d", len(fx.starter.starts))
	}
}

func TestShareSetSharingStartsAndPersists(t *testing.T) {
	fx := newShareFixture(t, nil)
	st, err := fx.svc.SetSharing(true, "127.0.0.1:7420")
	if err != nil {
		t.Fatalf("SetSharing: %v", err)
	}
	if !st.Running || !st.Enabled {
		t.Fatalf("state = %+v, want running and enabled", st)
	}
	if st.URL != "wss://127.0.0.1:7420" {
		t.Fatalf("URL = %q", st.URL)
	}
	if len(st.Fingerprint) != 64 {
		t.Fatalf("fingerprint length = %d", len(st.Fingerprint))
	}
	cfg, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ShareEnabled || cfg.Addr != "127.0.0.1:7420" {
		t.Fatalf("persisted config = %+v", cfg)
	}
}

func TestShareSetSharingEmptyAddrUsesFirstSuggestion(t *testing.T) {
	fx := newShareFixture(t, nil)
	st, err := fx.svc.SetSharing(true, "")
	if err != nil {
		t.Fatalf("SetSharing: %v", err)
	}
	if got := fx.starter.starts[0].Addr; got != "192.168.1.10" {
		t.Fatalf("started on %q, want the first suggestion", got)
	}
	if len(st.SuggestedAddrs) != 1 || st.SuggestedAddrs[0] != "192.168.1.10" {
		t.Fatalf("SuggestedAddrs = %v", st.SuggestedAddrs)
	}
}

func TestShareSetSharingWithoutAddressFails(t *testing.T) {
	fx := newShareFixture(t, nil)
	fx.svc.suggest = fixedSuggest()
	_, err := fx.svc.SetSharing(true, "")
	if err == nil || err.Error() != "no Tailscale or LAN address found" {
		t.Fatalf("err = %v", err)
	}
}

func TestShareSetSharingRefusedWhenEngineLocked(t *testing.T) {
	conflict := &remoteserver.LockInfo{PID: 42, Kind: "server"}
	fx := newShareFixture(t, func() *remoteserver.LockInfo { return conflict })
	_, err := fx.svc.SetSharing(true, "127.0.0.1:7420")
	if err == nil || !strings.Contains(err.Error(), "another Fabrik engine is running on this machine") {
		t.Fatalf("err = %v", err)
	}
	if len(fx.starter.starts) != 0 {
		t.Fatal("server must not start while another engine holds the lock")
	}
}

func TestShareSetSharingSameAddrIsNoop(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	if len(fx.starter.starts) != 1 || fx.starter.closes != 0 {
		t.Fatalf("starts=%d closes=%d, want 1 and 0", len(fx.starter.starts), fx.starter.closes)
	}
}

func TestShareSetSharingDifferentAddrRestarts(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	st, err := fx.svc.SetSharing(true, "127.0.0.1:7421")
	if err != nil {
		t.Fatal(err)
	}
	if fx.starter.closes != 1 || len(fx.starter.starts) != 2 {
		t.Fatalf("closes=%d starts=%d, want 1 and 2", fx.starter.closes, len(fx.starter.starts))
	}
	if st.URL != "wss://127.0.0.1:7421" {
		t.Fatalf("URL = %q after restart", st.URL)
	}
}

func TestShareStartFailureKeepsSharingOff(t *testing.T) {
	fx := newShareFixture(t, nil)
	fx.starter.err = os.ErrPermission
	st, err := fx.svc.SetSharing(true, "127.0.0.1:7420")
	if err == nil {
		t.Fatal("expected start failure to be returned")
	}
	if st.Running || st.Enabled || st.Error == "" {
		t.Fatalf("state = %+v, want not running, not enabled, with Error set", st)
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if cfg.ShareEnabled {
		t.Fatal("ShareEnabled must stay false after a failed start")
	}
}

func TestShareDefaultRootsEmptyWhenNoConfig(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := os.Remove(filepath.Join(fx.dir, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if st := fx.svc.GetShareState(); len(st.Roots) != 0 {
		t.Fatalf("roots = %v, want none until the user adds a shared folder", st.Roots)
	}
	if _, err := fx.svc.SetSharing(false, ""); err != nil {
		t.Fatal(err)
	}
	cfg, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Roots) != 0 {
		t.Fatalf("persisted roots = %v, want none", cfg.Roots)
	}
}

func TestShareSetRootsValidation(t *testing.T) {
	fx := newShareFixture(t, nil)
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := map[string][]string{
		"empty":     {},
		"relative":  {"projects"},
		"missing":   {filepath.Join(t.TempDir(), "nope")},
		"not a dir": {file},
	}
	for name, roots := range bad {
		if _, err := fx.svc.SetShareRoots(roots); err == nil {
			t.Fatalf("%s: SetShareRoots should fail", name)
		}
	}
}

func TestShareSetRootsRestartsRunningServer(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	newRoot := t.TempDir()
	st, err := fx.svc.SetShareRoots([]string{newRoot})
	if err != nil {
		t.Fatal(err)
	}
	if fx.starter.closes != 1 || len(fx.starter.starts) != 2 {
		t.Fatalf("closes=%d starts=%d, want restart", fx.starter.closes, len(fx.starter.starts))
	}
	if got := fx.starter.starts[1].Roots; len(got) != 1 || got[0] != newRoot {
		t.Fatalf("restarted with roots %v", got)
	}
	if !st.Running || len(st.Roots) != 1 || st.Roots[0] != newRoot {
		t.Fatalf("state = %+v", st)
	}
}

func TestShareSetRootsWhenStoppedOnlySaves(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetShareRoots([]string{t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if len(fx.starter.starts) != 0 {
		t.Fatal("stopped sharing must not start a server")
	}
}

func TestShareSetTerminalRestartsRunningServer(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	st, err := fx.svc.SetShareTerminal(false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Terminal || fx.starter.closes != 1 || len(fx.starter.starts) != 2 {
		t.Fatalf("terminal=%v closes=%d starts=%d", st.Terminal, fx.starter.closes, len(fx.starter.starts))
	}
	if fx.starter.starts[1].Terminal {
		t.Fatal("restarted server still has terminal enabled")
	}
}

func TestShareSetPortForwardRestartsRunningServer(t *testing.T) {
	fx := newShareFixture(t, nil)
	st, err := fx.svc.SetSharing(true, "127.0.0.1:7420")
	if err != nil {
		t.Fatal(err)
	}
	if !st.PortForward {
		t.Fatal("port forwarding should default on in ShareState")
	}
	st, err = fx.svc.SetSharePortForward(false)
	if err != nil {
		t.Fatal(err)
	}
	if st.PortForward || fx.starter.closes != 1 || len(fx.starter.starts) != 2 {
		t.Fatalf("port_forward=%v closes=%d starts=%d", st.PortForward, fx.starter.closes, len(fx.starter.starts))
	}
	if fx.starter.starts[1].PortForwardEnabled() {
		t.Fatal("restarted server still has port forwarding enabled")
	}
}

func TestShareEveryChangeEmitsState(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.svc.SetSharing(false, ""); err != nil {
		t.Fatal(err)
	}
	got := fx.ui.names()
	if len(got) < 2 {
		t.Fatalf("events = %v, want share:state for each change", got)
	}
	for _, name := range got {
		if name != "share:state" {
			t.Fatalf("unexpected event %q", name)
		}
	}
}

func TestShareOnChangeReceivesState(t *testing.T) {
	fx := newShareFixture(t, nil)
	var seen []bool
	fx.svc.onChange(func(st ShareState) { seen = append(seen, st.Running) })
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 || !seen[len(seen)-1] {
		t.Fatalf("onChange saw %v, want a running state last", seen)
	}
}

func TestShareCreatePairCodeRequiresRunningServer(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.CreatePairCode(); err == nil || err.Error() != "sharing is off" {
		t.Fatalf("err = %v, want sharing is off", err)
	}
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	view, err := fx.svc.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	if view.Code != "fbk-testcode" || view.Link != "fabrik://pair?c=fbk-testcode" || view.ExpiresAt.IsZero() {
		t.Fatalf("view = %+v", view)
	}
}

func TestShareRevokeDeviceRoutesToRunningServer(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	if err := fx.svc.RevokeDevice("dev-1"); err != nil {
		t.Fatal(err)
	}
	if got := fx.starter.handles[0].revoked; len(got) != 1 || got[0] != "dev-1" {
		t.Fatalf("server saw revokes %v, want [dev-1]", got)
	}
}

func TestShareRevokeDeviceWhenStoppedUsesStore(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := fx.svc.RevokeDevice("missing"); err == nil {
		t.Fatal("revoking an unknown device should fail")
	}
	if devs := fx.svc.ListDevices(); len(devs) != 0 {
		t.Fatalf("ListDevices = %v, want none", devs)
	}
}

func TestShareAutoStartAndShutdownKeepsEnabled(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.svc.autoStart()
	if !fx.svc.GetShareState().Running {
		t.Fatal("autoStart should start sharing when ShareEnabled is set")
	}
	fx.svc.shutdown()
	if fx.svc.GetShareState().Running {
		t.Fatal("shutdown should stop the server")
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if !cfg.ShareEnabled {
		t.Fatal("shutdown must not clear ShareEnabled")
	}
}

func TestEngineLockFreeAcquiresAndReleases(t *testing.T) {
	a := &App{}
	dir := t.TempDir()
	if !a.acquireEngine(dir) {
		t.Fatal("acquireEngine should succeed on a free dir")
	}
	if a.engineConflict != nil {
		t.Fatalf("engineConflict = %+v, want nil", a.engineConflict)
	}
	if a.engineRelease == nil {
		t.Fatal("engineRelease should be stored")
	}
	a.engineRelease()
}

func TestEngineLockConflictWithServerProcess(t *testing.T) {
	dir := t.TempDir()
	release, _, err := remoteserver.AcquireEngineLock(dir, "server")
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	a := &App{}
	if a.acquireEngine(dir) {
		t.Fatal("acquireEngine must refuse while a server holds the lock")
	}
	if a.engineConflict == nil || a.engineConflict.Kind != "server" {
		t.Fatalf("engineConflict = %+v, want kind server", a.engineConflict)
	}
	svc := newShareService(shareDeps{
		dir:            dir,
		ui:             events.Nop(),
		engineConflict: func() *remoteserver.LockInfo { return a.engineConflict },
	})
	if got := svc.EngineLockConflict(); got == nil || got.Kind != "server" {
		t.Fatalf("EngineLockConflict = %+v, want kind server", got)
	}
}

// TestShareRealServerPairAndInvoke runs the real startRemoteServer in-process:
// pair a client, invoke a call, stop sharing and expect the client to drop.
func TestShareRealServerPairAndInvoke(t *testing.T) {
	isolateEngineState(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fan := events.NewMulti()
	core := newCoreServices(ctx, events.NewHub(fan), "1.0.0")
	defer core.shutdown()

	dir := filepath.Join(t.TempDir(), "server")
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Terminal: true, Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	svc := newShareService(shareDeps{
		ctx:        ctx,
		core:       core,
		fan:        fan,
		appVersion: "1.0.0",
		dir:        dir,
		ui:         events.Nop(),
		suggest:    fixedSuggest(),
	})

	base := 40000 + rand.Intn(9000)
	started := false
	for i := 0; i < 20 && !started; i++ {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(base+i))
		if _, err := svc.SetSharing(true, addr); err == nil {
			started = true
		}
	}
	if !started {
		t.Fatal("could not start sharing on any port in 20 tries")
	}

	view, err := svc.CreatePairCode()
	if err != nil {
		t.Fatalf("CreatePairCode: %v", err)
	}
	link, err := remoteclient.ParsePairLink(view.Link)
	if err != nil {
		t.Fatalf("ParsePairLink: %v", err)
	}
	pairCtx, pairCancel := context.WithTimeout(ctx, 15*time.Second)
	defer pairCancel()
	deviceID := uuid.NewString()
	token, serverID, err := remoteclient.Pair(pairCtx, link, "test-device", deviceID)
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}

	env := remoteclient.Environment{
		ID:          uuid.NewString(),
		Name:        "test",
		URL:         link.URL,
		Fingerprint: link.Fingerprint,
		DeviceID:    deviceID,
		ServerID:    serverID,
	}
	conn := remoteclient.Dial(env, token, "1.0.0", func(remoteserver.EventFrame) {},
		func(remoteclient.Status, string) {}, func() {})
	defer conn.Close()

	deadline := time.Now().Add(15 * time.Second)
	for conn.Status() != remoteclient.StatusConnected && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if conn.Status() != remoteclient.StatusConnected {
		t.Fatalf("client status = %q, want connected", conn.Status())
	}

	invCtx, invCancel := context.WithTimeout(ctx, 10*time.Second)
	defer invCancel()
	raw, err := conn.Invoke(invCtx, "CanvasService.ListProjects", []json.RawMessage{})
	if err != nil {
		t.Fatalf("Invoke ListProjects: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("ListProjects returned an empty result")
	}

	if _, err := svc.SetSharing(false, ""); err != nil {
		t.Fatalf("SetSharing(false): %v", err)
	}
	waitShareCond(t, 5*time.Second, func() bool { return conn.Status() != remoteclient.StatusConnected })
}

func waitShareCond(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestShareAutoStartFailureKeepsEnabledAndRetries(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.starter.setErr(os.ErrPermission)
	fx.svc.autoStart()

	st := fx.svc.GetShareState()
	if st.Running || st.Error == "" {
		t.Fatalf("state = %+v, want not running with Error set", st)
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if !cfg.ShareEnabled {
		t.Fatal("a failed auto-start must keep ShareEnabled true on disk")
	}

	fx.starter.setErr(nil)
	waitShareCond(t, 2*time.Second, func() bool { return fx.svc.GetShareState().Running })
	if st := fx.svc.GetShareState(); st.Error != "" {
		t.Fatalf("Error should clear after a successful retry, got %q", st.Error)
	}
}

func TestShareAutoStartRetryResolvesToSuggestionWhenAddrGone(t *testing.T) {
	fx := newShareFixture(t, nil)
	// 10.200.200.200 is an allowed private address that is not one of this machine's interfaces.
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "10.200.200.200:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.svc.autoStart()
	if got := fx.starter.lastStart().Addr; got != "192.168.1.10" {
		t.Fatalf("started on %q, want the first suggestion", got)
	}
}

func TestShareFailedRestartAfterRootsKeepsEnabled(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	fx.starter.setErr(os.ErrPermission)
	if _, err := fx.svc.SetShareRoots([]string{t.TempDir()}); err == nil {
		t.Fatal("expected the failed restart to be reported")
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if !cfg.ShareEnabled {
		t.Fatal("a failed restart after a settings change must keep ShareEnabled true")
	}
	st := fx.svc.GetShareState()
	if st.Running || st.Error == "" {
		t.Fatalf("state = %+v, want not running with Error set", st)
	}

	fx.starter.setErr(nil)
	waitShareCond(t, 2*time.Second, func() bool { return fx.svc.GetShareState().Running })
}

func TestShareUserStopCancelsRetries(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.starter.setErr(os.ErrPermission)
	fx.svc.autoStart()
	if _, err := fx.svc.SetSharing(false, ""); err != nil {
		t.Fatal(err)
	}
	fx.svc.mu.Lock()
	pending := fx.svc.retryStop != nil
	fx.svc.mu.Unlock()
	if pending {
		t.Fatal("SetSharing(false) must cancel the retry loop")
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if cfg.ShareEnabled {
		t.Fatal("SetSharing(false) must clear ShareEnabled")
	}
}

func TestShareShutdownCancelsRetries(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.starter.setErr(os.ErrPermission)
	fx.svc.autoStart()
	fx.svc.shutdown()
	fx.svc.mu.Lock()
	pending := fx.svc.retryStop != nil
	fx.svc.mu.Unlock()
	if pending {
		t.Fatal("shutdown must cancel the retry loop")
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if !cfg.ShareEnabled {
		t.Fatal("shutdown must not clear ShareEnabled")
	}
}

func TestShareRetryDelaysBackOffAndCap(t *testing.T) {
	svc := newShareService(shareDeps{dir: t.TempDir()})
	want := []time.Duration{15 * time.Second, 30 * time.Second, 60 * time.Second, 60 * time.Second, 60 * time.Second}
	for i, w := range want {
		if got := svc.retryDelay(i); got != w {
			t.Fatalf("retryDelay(%d) = %v, want %v", i, got, w)
		}
	}
}

func TestShareWarmSuggestionsDoNotBlockReads(t *testing.T) {
	fx := newShareFixture(t, nil)
	fx.svc.suggest = func(context.Context) []string {
		time.Sleep(time.Second)
		return []string{"192.168.1.10"}
	}
	fx.svc.GetShareState() // warms the cache; this call pays the 1s

	done := make(chan ShareState, 1)
	go func() { done <- fx.svc.GetShareState() }()
	select {
	case st := <-done:
		if len(st.SuggestedAddrs) != 1 {
			t.Fatalf("SuggestedAddrs = %v", st.SuggestedAddrs)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("GetShareState blocked on a warm suggestion cache")
	}
}

func TestShareRunningNeverWaitsOnMutex(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	fx.svc.mu.Lock()
	defer fx.svc.mu.Unlock()

	got := make(chan bool, 1)
	go func() { got <- fx.svc.running() }()
	select {
	case running := <-got:
		if !running {
			t.Fatal("running() = false while sharing is on")
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("running() waited on the service mutex")
	}
}

func TestShareOnChangeNotifiesEveryListener(t *testing.T) {
	fx := newShareFixture(t, nil)
	var a, b int
	fx.svc.onChange(func(ShareState) { a++ })
	fx.svc.onChange(func(ShareState) { b++ })
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	if a == 0 || b == 0 || a != b {
		t.Fatalf("listeners saw a=%d b=%d, want equal non-zero counts", a, b)
	}
}

func TestShareSetSharingNeedsSharedFolder(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := os.Remove(filepath.Join(fx.dir, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	st, err := fx.svc.SetSharing(true, "127.0.0.1:7420")
	if err == nil || err.Error() != "add at least one shared folder first" {
		t.Fatalf("SetSharing with no roots = %v, want 'add at least one shared folder first'", err)
	}
	if st.Running || len(fx.starter.starts) != 0 {
		t.Fatalf("server must not start: running=%v starts=%d", st.Running, len(fx.starter.starts))
	}
}

func TestShareSetRootsRefusesProtectedFolders(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	t.Setenv("FABRIK_DATA_DIR", data)
	fx := newShareFixture(t, nil)
	before, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := fx.svc.SetShareRoots([]string{filepath.Dir(data)}); err == nil {
		t.Fatal("root containing the Fabrik data dir was accepted")
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if _, err := fx.svc.SetShareRoots([]string{home}); err == nil {
			t.Fatal("home folder was accepted as a shared folder")
		}
	}
	cfg, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Roots, before.Roots) {
		t.Fatalf("refused roots were persisted: %v, want %v", cfg.Roots, before.Roots)
	}
}

func TestShareAutoStartDeterministicRootErrorStopsRetries(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.starter.setErr(fmt.Errorf("%w: shared folder /x would expose /y", errSharedRootsInvalid))
	fx.svc.autoStart()

	fx.svc.mu.Lock()
	retrying := fx.svc.retryStop != nil
	fx.svc.mu.Unlock()
	if retrying {
		t.Fatal("a shared-folder config error must not schedule retries")
	}
	st := fx.svc.GetShareState()
	if st.Running || !strings.HasSuffix(st.Error, " — change the shared folders in Settings → This machine") {
		t.Fatalf("state = %+v, want not running with the Settings hint in Error", st)
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if !cfg.ShareEnabled {
		t.Fatal("a config error must keep ShareEnabled true on disk")
	}
}

func TestValidateSharedRootsWrapsSentinel(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	err = validateSharedRoots([]string{home})
	if !errors.Is(err, errSharedRootsInvalid) {
		t.Fatalf("validateSharedRoots(home) = %v, want errSharedRootsInvalid", err)
	}
}

// pairTestDevice adds a paired device to the server dir without a running server.
func pairTestDevice(t *testing.T, dir, id, name string) {
	t.Helper()
	codes := remoteserver.OpenPairCodes(dir)
	work, err := remoteserver.PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}
	code, _, err := codes.Create(time.Now(), work)
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := codes.Redeem(code, name, id, "127.0.0.1", time.Now(), store); err != nil {
		t.Fatal(err)
	}
}

func TestShareSetDevicePermissionsRoundTrip(t *testing.T) {
	fx := newShareFixture(t, nil)
	pairTestDevice(t, fx.dir, "dev-1", "Laptop")
	view, err := remoteserver.PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	// Sharing is off, so the change goes straight to devices.json.
	got, err := fx.svc.SetDevicePermissions("dev-1", view)
	if err != nil {
		t.Fatalf("SetDevicePermissions: %v", err)
	}
	if got.Permissions.Preset != "view" {
		t.Fatalf("returned preset = %q, want view", got.Permissions.Preset)
	}
	list := fx.svc.ListDevices()
	if len(list) != 1 || list[0].Permissions.Preset != "view" || len(list[0].Permissions.Caps) != 1 {
		t.Fatalf("ListDevices = %+v, want the view preset", list)
	}
	if _, err := fx.svc.SetDevicePermissions("missing", view); !errors.Is(err, remoteserver.ErrUnknownDevice) {
		t.Fatalf("unknown device err = %v, want ErrUnknownDevice", err)
	}
}

func TestShareListShareProjectsFiltersByRootsAndSortsByTitle(t *testing.T) {
	fx := newShareFixture(t, nil)
	cfg, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	root := cfg.Roots[0]
	alpha := filepath.Join(root, "alpha")
	zeta := filepath.Join(root, "zeta")
	outside := t.TempDir()
	for _, p := range []string{alpha, zeta} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	fx.svc.listProjects = func() ([]canvasapi.Project, error) {
		return []canvasapi.Project{
			{ID: "p-zeta", Title: "Zeta", RepoPath: &zeta},
			{ID: "p-out", Title: "Outside", RepoPath: &outside},
			{ID: "p-none", Title: "No repo"},
			{ID: "p-alpha", Title: "Alpha", RepoPath: &alpha},
		}, nil
	}
	got := fx.svc.ListShareProjects()
	if len(got) != 2 || got[0].ID != "p-alpha" || got[1].ID != "p-zeta" {
		t.Fatalf("ListShareProjects = %+v, want Alpha then Zeta", got)
	}
	if got[0].RepoPath != alpha {
		t.Fatalf("repo path = %q, want %q", got[0].RepoPath, alpha)
	}
}

func TestShareSetDevicePermissionsRoutesThroughRunningServer(t *testing.T) {
	fx := newShareFixture(t, nil)
	pairTestDevice(t, fx.dir, "dev-live", "Laptop")
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	view, err := remoteserver.PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	got, err := fx.svc.SetDevicePermissions("dev-live", view)
	if err != nil {
		t.Fatalf("SetDevicePermissions while running: %v", err)
	}
	if got.Permissions.Preset != "view" {
		t.Fatalf("returned preset = %q, want view", got.Permissions.Preset)
	}
	handle := fx.starter.handles[0]
	if len(handle.permChanges) != 1 || handle.permChanges[0] != "dev-live" {
		t.Fatalf("running server got permission changes %v, want [dev-live]", handle.permChanges)
	}
}

// payloadEmitter keeps the name and payload of every emitted event.
type payloadEmitter struct {
	mu     sync.Mutex
	names  []string
	values []any
}

func (r *payloadEmitter) Emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.names = append(r.names, name)
	r.values = append(r.values, data)
}

func TestShareApproverEmitsAndFocuses(t *testing.T) {
	em := &payloadEmitter{}
	focused := 0
	approver := &shareApprover{ui: em, focus: func() { focused++ }}
	expires := time.Unix(1_900_000_000, 0)

	approver.PairRequested(remoteserver.PairApprovalRequest{
		ID: "req-1", DeviceName: "Laptop", DeviceID: "dev-1", IP: "192.168.1.5",
		Code: "482913", ExpiresAt: expires, ReplacesDevice: "Old laptop",
	})
	if focused != 1 {
		t.Fatalf("PairRequested must focus the window once, got %d", focused)
	}
	approver.PairRequestClosed("req-1")
	if focused != 1 {
		t.Fatalf("PairRequestClosed must not focus the window, got %d", focused)
	}

	want := []string{"share:pair-request", "share:pair-request-closed"}
	if !reflect.DeepEqual(em.names, want) {
		t.Fatalf("events = %v, want %v", em.names, want)
	}
	req, ok := em.values[0].(pairRequestEvent)
	if !ok {
		t.Fatalf("payload type %T", em.values[0])
	}
	if req.ID != "req-1" || req.DeviceName != "Laptop" || req.Code != "482913" || req.ReplacesDevice != "Old laptop" ||
		!req.ExpiresAt.Equal(expires) {
		t.Fatalf("payload = %+v", req)
	}
	closed, ok := em.values[1].(pairRequestClosedEvent)
	if !ok || closed.ID != "req-1" {
		t.Fatalf("closed payload = %#v", em.values[1])
	}
}

func TestShareApproverWithoutFocusIsSafe(t *testing.T) {
	em := &payloadEmitter{}
	approver := &shareApprover{ui: em}
	approver.PairRequested(remoteserver.PairApprovalRequest{ID: "req-2"})
	approver.PairRequestClosed("req-2")
	if len(em.names) != 2 {
		t.Fatalf("events = %v", em.names)
	}
}

func TestShareServiceFocusesMainWindowOnRequest(t *testing.T) {
	fx := newShareFixture(t, nil)
	focused := 0
	fx.svc.setFocusWindow(func() { focused++ })
	fx.svc.focusMainWindow()
	if focused != 1 {
		t.Fatalf("focus callback ran %d times, want 1", focused)
	}
	newShareService(shareDeps{start: fx.starter.start}).focusMainWindow() // nil-safe when never set
}

func TestShareDecidePairRequestRoutesToLiveServer(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := fx.svc.DecidePairRequest("req-1", true, remoteserver.Permissions{}); err == nil {
		t.Fatal("DecidePairRequest must fail while sharing is off")
	}
	if _, err := fx.svc.SetSharing(true, "192.168.1.10:7420"); err != nil {
		t.Fatal(err)
	}
	if err := fx.svc.DecidePairRequest("req-1", false, remoteserver.Permissions{Preset: "view"}); err != nil {
		t.Fatal(err)
	}
	fx.starter.mu.Lock()
	h := fx.starter.handles[len(fx.starter.handles)-1]
	fx.starter.mu.Unlock()
	if len(h.decisions) != 1 || h.decisions[0] != "req-1:false:view" {
		t.Fatalf("decisions = %v", h.decisions)
	}
}

func TestShareKeepsSaved7420(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.svc.autoStart()
	if got := fx.starter.lastStart().Addr; got != "127.0.0.1:7420" {
		t.Fatalf("started on %q, want the saved 127.0.0.1:7420", got)
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	if cfg.Addr != "127.0.0.1:7420" {
		t.Fatalf("saved addr = %q, want 127.0.0.1:7420", cfg.Addr)
	}
}

func TestSharePersistsRandomPort(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1"); err != nil {
		t.Fatalf("SetSharing: %v", err)
	}
	cfg, _ := remoteserver.LoadConfig(fx.dir)
	_, first, err := net.SplitHostPort(cfg.Addr)
	if err != nil || first == "" || first == "0" {
		t.Fatalf("persisted addr = %q, want host:<chosen port>", cfg.Addr)
	}
	if _, err := fx.svc.SetSharing(false, ""); err != nil {
		t.Fatal(err)
	}
	st, err := fx.svc.SetSharing(true, "127.0.0.1")
	if err != nil {
		t.Fatalf("second SetSharing: %v", err)
	}
	if !strings.HasSuffix(st.Addr, ":"+first) {
		t.Fatalf("second bring-up addr = %q, want the same port %s", st.Addr, first)
	}
}

func TestSuggestedAddrsBareIPs(t *testing.T) {
	got := shareAddrsFrom("100.94.88.9", []string{"192.168.1.10", "192.168.1.10", "10.0.0.5"})
	want := []string{"100.94.88.9", "192.168.1.10", "10.0.0.5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("shareAddrsFrom = %v, want %v", got, want)
	}
	// No Tailscale IP: the LAN addresses alone, and a malformed entry is dropped.
	got = shareAddrsFrom("", []string{"192.168.1.10:7420", "192.168.1.11"})
	if !reflect.DeepEqual(got, []string{"192.168.1.11"}) {
		t.Fatalf("shareAddrsFrom without Tailscale = %v", got)
	}
}

func TestShareSetDiscoveryRoutesToRunningServerWithoutRestart(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatalf("SetSharing: %v", err)
	}
	startsBefore, _ := fx.starter.counts()

	st, err := fx.svc.SetShareDiscovery(false)
	if err != nil {
		t.Fatalf("SetShareDiscovery: %v", err)
	}
	if st.Discovery {
		t.Fatal("state.Discovery = true after turning discovery off")
	}
	if starts, _ := fx.starter.counts(); starts != startsBefore {
		t.Fatalf("server restarted: starts %d -> %d, want only the responder to change", startsBefore, starts)
	}
	if got := fx.starter.handles[0].discoveryCalls; len(got) != 1 || got[0] {
		t.Fatalf("handle SetDiscovery calls = %v, want [false]", got)
	}
	cfg, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DiscoveryEnabled() {
		t.Fatal("discovery choice was not saved")
	}
	if !st.Running {
		t.Fatal("changing discovery must leave sharing running")
	}
}

func TestShareSetDiscoveryWhenStoppedOnlySaves(t *testing.T) {
	fx := newShareFixture(t, nil)
	st, err := fx.svc.SetShareDiscovery(false)
	if err != nil {
		t.Fatalf("SetShareDiscovery: %v", err)
	}
	if starts, _ := fx.starter.counts(); starts != 0 {
		t.Fatalf("sharing started %d times, want none", starts)
	}
	if st.Discovery || st.DiscoveryActive {
		t.Fatalf("state = %+v, want discovery off and inactive", st)
	}
	cfg, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DiscoveryEnabled() {
		t.Fatal("discovery choice was not saved while sharing is off")
	}
}

func TestShareStateReportsDiscoveryDefaultsAndActive(t *testing.T) {
	fx := newShareFixture(t, nil)
	if st := fx.svc.GetShareState(); !st.Discovery {
		t.Fatal("discovery must be on by default")
	}
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatalf("SetSharing: %v", err)
	}
	if st := fx.svc.GetShareState(); !st.DiscoveryActive {
		t.Fatal("DiscoveryActive = false while the responder runs")
	}
	// The responder could not bind (port in use): discovery stays wanted but is not active.
	fx.starter.handles[0].discoveryActive = false
	st := fx.svc.GetShareState()
	if !st.Discovery || st.DiscoveryActive {
		t.Fatalf("state = discovery %t active %t, want wanted but inactive", st.Discovery, st.DiscoveryActive)
	}
}

// waitShareState reads states until one satisfies want, or fails after a few seconds.
func waitShareState(t *testing.T, states <-chan ShareState, want func(ShareState) bool) ShareState {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case st := <-states:
			if want(st) {
				return st
			}
		case <-timeout:
			t.Fatal("no share:state matched the expected connected devices")
		}
	}
}

func TestShareStatePublishesConnectedDevices(t *testing.T) {
	fx := newShareFixture(t, nil)
	states := make(chan ShareState, 64)
	fx.svc.onChange(func(st ShareState) { states <- st })
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	h := fx.starter.handles[0]
	h.setConnected([]remoteserver.ConnectedDevice{
		{DeviceID: "dev-a", Name: "Laptop", IP: "10.0.0.2", Since: time.Unix(1000, 0)},
		{DeviceID: "dev-b", Name: "Phone", IP: "10.0.0.3", Since: time.Unix(2000, 0)},
	})
	waitShareState(t, states, func(st ShareState) bool { return len(st.Connected) == 2 })
	if got := fx.svc.GetShareState().Connected; len(got) != 2 || got[0].Name != "Laptop" {
		t.Fatalf("GetShareState.Connected = %+v, want Laptop and Phone", got)
	}

	// A revoked or closed device leaves the list at once.
	h.setConnected(nil)
	st := waitShareState(t, states, func(st ShareState) bool { return len(st.Connected) == 0 })
	if !st.Running {
		t.Fatalf("state after disconnect = %+v, want still running", st)
	}
	if got := fx.svc.GetShareState().Connected; got == nil || len(got) != 0 {
		t.Fatalf("GetShareState.Connected after disconnect = %#v, want empty non-nil", got)
	}
}

// connHook returns the hook ShareService installed on the fake, or nil once it was cleared.
func (f *fakeShareHandle) connHook() func() {
	f.connMu.Lock()
	defer f.connMu.Unlock()
	return f.connFn
}

// stateRecorder keeps every share:state payload in emit order. When armed, the next emit signals entered
// and waits for the gate to close before it records, so a test can hold one publish mid-flight.
type stateRecorder struct {
	mu      sync.Mutex
	states  []ShareState
	gate    chan struct{}
	entered chan struct{}
}

func newStateRecorder() *stateRecorder {
	return &stateRecorder{entered: make(chan struct{}, 1)}
}

func (r *stateRecorder) arm(gate chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gate = gate
}

func (r *stateRecorder) Emit(name string, data any) {
	st, ok := data.(ShareState)
	if name != shareEventName || !ok {
		return
	}
	r.mu.Lock()
	gate := r.gate
	r.gate = nil
	r.mu.Unlock()
	if gate != nil {
		r.entered <- struct{}{}
		<-gate
	}
	r.mu.Lock()
	r.states = append(r.states, st)
	r.mu.Unlock()
}

func (r *stateRecorder) snapshot() []ShareState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]ShareState(nil), r.states...)
}

var twoLaptopsAndPhone = []remoteserver.ConnectedDevice{
	{DeviceID: "dev-a", Name: "Laptop", IP: "10.0.0.2", Since: time.Unix(1000, 0)},
	{DeviceID: "dev-b", Name: "Phone", IP: "10.0.0.3", Since: time.Unix(2000, 0)},
}

// A connection publish that is mid-flight must not let a later stop be overwritten by it: the last state
// emitted is the stop, even though the connection publish read its state while sharing was running.
func TestShareConnectionPublishNeverOverwritesStop(t *testing.T) {
	fx := newShareFixture(t, nil)
	rec := newStateRecorder()
	fx.svc.ui = rec
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	h := fx.starter.handles[0]
	gate := make(chan struct{})
	rec.arm(gate)
	h.setConnected(twoLaptopsAndPhone)
	<-rec.entered // the connection publish is inside its emit, holding the publish lock

	stopped := make(chan error, 1)
	go func() {
		_, err := fx.svc.SetSharing(false, "")
		stopped <- err
	}()
	time.Sleep(50 * time.Millisecond) // the stop is now waiting behind the connection publish
	close(gate)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	// The connection publish records after its gate opens; wait for that record before judging the order.
	deadline := time.Now().Add(5 * time.Second)
	for {
		recorded := false
		for _, st := range rec.snapshot() {
			recorded = recorded || (st.Running && len(st.Connected) == 2)
		}
		if recorded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the connection publish never emitted, so the race was not exercised")
		}
		time.Sleep(10 * time.Millisecond)
	}

	states := rec.snapshot()
	if len(states) == 0 {
		t.Fatal("no states emitted")
	}
	last := states[len(states)-1]
	if last.Running || len(last.Connected) != 0 {
		t.Fatalf("last emitted state = running %v with %d devices, want the stopped state", last.Running, len(last.Connected))
	}
	sawRunning := false
	for _, st := range states {
		if st.Running && len(st.Connected) == 2 {
			sawRunning = true
		}
	}
	if !sawRunning {
		t.Fatal("the connection publish never emitted, so the race was not exercised")
	}
}

// After shutdown, a disconnect callback, including one already in flight, emits nothing.
func TestShareDisconnectAfterShutdownEmitsNothing(t *testing.T) {
	fx := newShareFixture(t, nil)
	rec := newStateRecorder()
	fx.svc.ui = rec
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	h := fx.starter.handles[0]
	h.setConnected(twoLaptopsAndPhone)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if states := rec.snapshot(); len(states) > 0 && len(states[len(states)-1].Connected) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the connection publish never reached the recorder")
		}
		time.Sleep(10 * time.Millisecond)
	}
	inFlight := h.connHook()
	if inFlight == nil {
		t.Fatal("the hook was never installed on the running server")
	}

	fx.svc.shutdown()
	before := len(rec.snapshot())
	h.setConnected(nil)
	inFlight()
	time.Sleep(50 * time.Millisecond)
	if after := len(rec.snapshot()); after != before {
		t.Fatalf("emits after shutdown: %d new, want none", after-before)
	}
}

// A config read that fails during a connection publish skips the emit and keeps the last good state.
func TestShareConnectionPublishSkipsOnConfigError(t *testing.T) {
	fx := newShareFixture(t, nil)
	rec := newStateRecorder()
	fx.svc.ui = rec
	if _, err := fx.svc.SetSharing(true, "127.0.0.1:7420"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fx.dir, "config.yaml"), []byte("roots: [unterminated\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := len(rec.snapshot())
	fx.starter.handles[0].setConnected(twoLaptopsAndPhone)
	time.Sleep(100 * time.Millisecond)
	for _, st := range rec.snapshot()[before:] {
		if len(st.Connected) == 0 && st.Running {
			t.Fatalf("emitted a zero-config state while running: %+v", st)
		}
	}
	if got := len(rec.snapshot()); got != before {
		t.Fatalf("connection publish emitted %d states on a config error, want none", got-before)
	}
}

// TestShareNoStartAfterShutdown: once shutdown has run, neither a direct start nor the resume and retry
// path starts a server, and the retry loop ends.
func TestShareNoStartAfterShutdown(t *testing.T) {
	fx := newShareFixture(t, nil)
	if err := remoteserver.SaveConfig(fx.dir, remoteserver.Config{
		Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}, ShareEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	fx.svc.shutdown()

	fx.svc.mu.Lock()
	err := fx.svc.startLocked("127.0.0.1:7420", remoteserver.Config{Roots: []string{t.TempDir()}})
	fx.svc.mu.Unlock()
	if !errors.Is(err, errShareClosed) {
		t.Fatalf("startLocked after shutdown = %v, want errShareClosed", err)
	}

	fx.svc.autoStart()
	if !fx.svc.resumeOnce() {
		t.Fatal("resume after shutdown must report done so no retry is scheduled")
	}
	fx.svc.mu.Lock()
	retrying := fx.svc.retryStop != nil
	fx.svc.mu.Unlock()
	if retrying {
		t.Fatal("no retry loop may be armed after shutdown")
	}
	if starts, _ := fx.starter.counts(); starts != 0 {
		t.Fatalf("server started %d times after shutdown, want 0", starts)
	}
	if fx.svc.running() {
		t.Fatal("service reports running after shutdown")
	}
}

// TestShareDiscoveryChoicePersistsAcrossRestart: the "Let other machines find this one" choice is saved with
// the share config, so a fresh service on the same folder starts with it.
func TestShareDiscoveryChoicePersistsAcrossRestart(t *testing.T) {
	fx := newShareFixture(t, nil)
	if _, err := fx.svc.SetShareDiscovery(false); err != nil {
		t.Fatalf("SetShareDiscovery(false): %v", err)
	}
	fx.svc.shutdown()

	restarted := newShareService(shareDeps{
		appVersion:  "test",
		dir:         fx.dir,
		ui:          fx.ui,
		start:       fx.starter.start,
		suggest:     fixedSuggest("192.168.1.10"),
		retryDelays: []time.Duration{5 * time.Millisecond},
	})
	t.Cleanup(restarted.shutdown)
	if st := restarted.GetShareState(); st.Discovery {
		t.Fatal("discovery off was lost across a restart")
	}
	cfg, err := remoteserver.LoadConfig(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DiscoveryEnabled() {
		t.Fatal("saved config has discovery on after the user turned it off")
	}
}
