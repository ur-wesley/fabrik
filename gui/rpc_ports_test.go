//go:build !headless

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
)

// portsRig couples an EnvironmentService rig with a local PortForwardService.
type portsRig struct {
	env  *envRig
	svc  *PortForwardService
	mu   sync.Mutex
	urls []string
}

// newPortsRig builds the services and wires teardown exactly as NewApp does.
func newPortsRig(t *testing.T) *portsRig {
	t.Helper()
	env := newEnvRig(t)
	pr := &portsRig{env: env}
	pr.svc = newPortForwardService(env.svc, nil, env.ui)
	pr.svc.openURL = func(rawURL string) error {
		pr.mu.Lock()
		pr.urls = append(pr.urls, rawURL)
		pr.mu.Unlock()
		return nil
	}
	env.svc.setOnEnvTeardown(pr.svc.stopEnv)
	t.Cleanup(pr.svc.shutdown)
	return pr
}

func (p *portsRig) opened() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.urls...)
}

// freeLocalPort returns a loopback port that was just released.
func freeLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestPortForwardServiceForwardListStop(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")
	preferred := freeLocalPort(t)

	f, err := rig.svc.Forward("srv-a", 5173, preferred, "Vite")
	if err != nil {
		t.Fatalf("Forward: %v", err)
	}
	if f.EnvID != "srv-a" || f.RemotePort != 5173 || f.LocalPort != preferred {
		t.Fatalf("forward = %+v", f)
	}
	if f.RemoteHost != "127.0.0.1" || f.LocalURL != fmt.Sprintf("http://127.0.0.1:%d", preferred) {
		t.Fatalf("forward host/url = %q / %q", f.RemoteHost, f.LocalURL)
	}
	if f.Label != "Vite" || f.Auto {
		t.Fatalf("label/auto = %q / %v", f.Label, f.Auto)
	}

	list := rig.svc.List("srv-a")
	if len(list) != 1 || list[0].RemotePort != 5173 {
		t.Fatalf("List = %+v", list)
	}
	if rig.env.ui.count(portsChangedEvent) == 0 {
		t.Fatal("no ports:forwards-changed emitted by Forward")
	}
	payload, ok := rig.env.ui.last(portsChangedEvent)
	if !ok {
		t.Fatal("missing ports:forwards-changed payload")
	}
	body, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload type = %T", payload)
	}
	if body["env_id"] != "srv-a" {
		t.Fatalf("payload env_id = %v", body["env_id"])
	}

	if err := rig.svc.Stop("srv-a", 5173); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if list := rig.svc.List("srv-a"); len(list) != 0 {
		t.Fatalf("List after Stop = %+v", list)
	}
	if err := rig.svc.Stop("srv-a", 5173); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
}

func TestPortForwardServiceRefusesLocalAndUnknown(t *testing.T) {
	rig := newPortsRig(t)
	if _, err := rig.svc.Forward(remoteclient.LocalEnvID, 3000, 0, ""); !errors.Is(err, errEnvLocal) {
		t.Fatalf("Forward(local) err = %v", err)
	}
	if _, err := rig.svc.Forward("missing", 3000, 0, ""); !errors.Is(err, remoteclient.ErrEnvNotFound) {
		t.Fatalf("Forward(unknown) err = %v", err)
	}
	if err := rig.svc.OpenInBrowser(remoteclient.LocalEnvID, 3000); !errors.Is(err, errEnvLocal) {
		t.Fatalf("OpenInBrowser(local) err = %v", err)
	}
	if list := rig.svc.List(remoteclient.LocalEnvID); len(list) != 0 {
		t.Fatalf("List(local) = %+v", list)
	}
}

func TestPortForwardServiceMissingToken(t *testing.T) {
	rig := newPortsRig(t)
	env := remoteclient.Environment{ID: "srv-a", Name: "Alpha", URL: "wss://100.64.0.7:7420"}
	if err := rig.env.store.Put(env); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.svc.Forward("srv-a", 3000, 0, ""); err == nil || err.Error() != envMissingCredsMsg {
		t.Fatalf("Forward without token err = %v", err)
	}
}

func TestPortForwardServiceListRemote(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")
	rig.env.svc.start()

	raw, err := json.Marshal([]RemoteListeningPort{{Port: 3000, Bind: "127.0.0.1", Scheme: "http"}})
	if err != nil {
		t.Fatal(err)
	}
	rig.env.dialer.conn("srv-a").result = raw

	ports, err := rig.svc.ListRemote("srv-a")
	if err != nil {
		t.Fatalf("ListRemote: %v", err)
	}
	if len(ports) != 1 || ports[0].Port != 3000 {
		t.Fatalf("ports = %+v", ports)
	}

	rig.env.dialer.conn("srv-a").result = nil
	empty, err := rig.svc.ListRemote("srv-a")
	if err != nil {
		t.Fatalf("ListRemote empty: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty ListRemote = %#v", empty)
	}

	rig.env.dialer.conn("srv-a").result = json.RawMessage(`"nope"`)
	if _, err := rig.svc.ListRemote("srv-a"); err == nil {
		t.Fatal("ListRemote accepted a non-array result")
	}

	if _, err := rig.svc.ListRemote(remoteclient.LocalEnvID); !errors.Is(err, errEnvLocal) {
		t.Fatalf("ListRemote(local) err = %v", err)
	}
	if _, err := rig.svc.ListRemote("missing"); !errors.Is(err, remoteclient.ErrEnvNotFound) {
		t.Fatalf("ListRemote(unknown) err = %v", err)
	}
}

func TestPortForwardServiceOpenInBrowser(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")
	preferred := freeLocalPort(t)
	f, err := rig.svc.Forward("srv-a", 5173, preferred, "Vite")
	if err != nil {
		t.Fatalf("Forward: %v", err)
	}

	if err := rig.svc.OpenInBrowser("srv-a", 5173); err != nil {
		t.Fatalf("OpenInBrowser: %v", err)
	}
	got := rig.opened()
	if len(got) != 1 || got[0] != f.LocalURL {
		t.Fatalf("opened = %v, want [%s]", got, f.LocalURL)
	}
	if err := rig.svc.OpenInBrowser("srv-a", 9999); !errors.Is(err, remoteclient.ErrForwardNotFound) {
		t.Fatalf("OpenInBrowser(not forwarded) err = %v", err)
	}
}

// TestPortForwardServiceOpenInBrowserNoVNC: a forwarded VNC server opens its web viewer, so the browser shows the
// desktop instead of the bare noVNC port.
func TestPortForwardServiceOpenInBrowserNoVNC(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")
	preferred := freeLocalPort(t)
	f, err := rig.svc.Forward("srv-a", noVNCPort, preferred, "noVNC")
	if err != nil {
		t.Fatalf("Forward: %v", err)
	}
	if err := rig.svc.OpenInBrowser("srv-a", noVNCPort); err != nil {
		t.Fatalf("OpenInBrowser(noVNC): %v", err)
	}
	got := rig.opened()
	if want := fmt.Sprintf("http://127.0.0.1:%d/vnc.html", f.LocalPort); len(got) != 1 || got[0] != want {
		t.Fatalf("opened = %v, want [%s]", got, want)
	}
}

// TestForwardBrowserURL: only a loopback URL on the forward's own local port is opened. Every other shape is
// refused, so a forward can never send the browser to another host, port or scheme.
func TestForwardBrowserURL(t *testing.T) {
	const local = 5173
	cases := []struct {
		name       string
		localURL   string
		remotePort int
		localPort  int
		want       string
	}{
		{name: "plain loopback", localURL: "http://127.0.0.1:5173", remotePort: 5173, localPort: local, want: "http://127.0.0.1:5173"},
		{name: "https loopback", localURL: "https://127.0.0.1:5173", remotePort: 5173, localPort: local, want: "https://127.0.0.1:5173"},
		{name: "trailing slash", localURL: "http://127.0.0.1:5173/", remotePort: 5173, localPort: local, want: "http://127.0.0.1:5173"},
		{name: "noVNC viewer", localURL: "http://127.0.0.1:5173", remotePort: noVNCPort, localPort: local, want: "http://127.0.0.1:5173/vnc.html"},
		{name: "noVNC viewer path kept", localURL: "http://127.0.0.1:5173/vnc.html", remotePort: noVNCPort, localPort: local, want: "http://127.0.0.1:5173/vnc.html"},
		{name: "other host", localURL: "http://evil.example:5173", remotePort: 5173, localPort: local},
		{name: "other port", localURL: "http://127.0.0.1:9999", remotePort: 5173, localPort: local},
		{name: "userinfo", localURL: "http://user:pass@127.0.0.1:5173", remotePort: 5173, localPort: local},
		{name: "userinfo without password", localURL: "http://user@127.0.0.1:5173", remotePort: 5173, localPort: local},
		{name: "other scheme", localURL: "file://127.0.0.1:5173", remotePort: 5173, localPort: local},
		{name: "query", localURL: "http://127.0.0.1:5173/?a=b", remotePort: 5173, localPort: local},
		{name: "fragment", localURL: "http://127.0.0.1:5173/#x", remotePort: 5173, localPort: local},
		{name: "other path", localURL: "http://127.0.0.1:5173/admin", remotePort: 5173, localPort: local},
		{name: "localhost name", localURL: "http://localhost:5173", remotePort: 5173, localPort: local},
		{name: "bare port", localURL: "127.0.0.1:5173", remotePort: 5173, localPort: local},
		{name: "empty", localURL: "", remotePort: 5173, localPort: local},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := forwardBrowserURL(ForwardedPort{LocalURL: tc.localURL, LocalPort: tc.localPort, RemotePort: tc.remotePort})
			if tc.want == "" {
				if !errors.Is(err, errInvalidForwardURL) {
					t.Fatalf("forwardBrowserURL(%q) = %q, %v; want errInvalidForwardURL", tc.localURL, got, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("forwardBrowserURL(%q): %v", tc.localURL, err)
			}
			if got != tc.want {
				t.Fatalf("forwardBrowserURL(%q) = %q, want %q", tc.localURL, got, tc.want)
			}
		})
	}
}

// TestPortForwardServiceEmitsOneChangePerStateChange: the manager already reports every change to the Ports UI, so
// Forward and Stop must not emit a second event for the same change.
func TestPortForwardServiceEmitsOneChangePerStateChange(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")

	if _, err := rig.svc.Forward("srv-a", 5173, freeLocalPort(t), "Vite"); err != nil {
		t.Fatalf("Forward: %v", err)
	}
	if got := rig.env.ui.count(portsChangedEvent); got != 1 {
		t.Fatalf("Forward emitted %d %s events, want 1", got, portsChangedEvent)
	}
	// A repeated Forward with a new label changes the forward, so it reports once more.
	if _, err := rig.svc.Forward("srv-a", 5173, 0, "Vite dev"); err != nil {
		t.Fatalf("Forward with new label: %v", err)
	}
	if got := rig.env.ui.count(portsChangedEvent); got != 2 {
		t.Fatalf("label change emitted %d %s events in total, want 2", got, portsChangedEvent)
	}
	if err := rig.svc.Stop("srv-a", 5173); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if got := rig.env.ui.count(portsChangedEvent); got != 3 {
		t.Fatalf("Stop emitted %d %s events in total, want 3", got, portsChangedEvent)
	}
}

func TestPortForwardServiceForgetTearsDownForwards(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")
	if _, err := rig.svc.Forward("srv-a", 5173, freeLocalPort(t), "Vite"); err != nil {
		t.Fatalf("Forward: %v", err)
	}

	if err := rig.env.svc.Forget("srv-a"); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	if list := rig.svc.List("srv-a"); len(list) != 0 {
		t.Fatalf("forwards survived Forget: %+v", list)
	}
}

func TestPortForwardServiceStatusRevokedTearsDownForwards(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")
	rig.env.svc.start()
	if _, err := rig.svc.Forward("srv-a", 5173, freeLocalPort(t), "Vite"); err != nil {
		t.Fatalf("Forward: %v", err)
	}

	rig.env.dialer.emitStatus("srv-a", remoteclient.StatusRevoked, "revoked")
	if list := rig.svc.List("srv-a"); len(list) != 0 {
		t.Fatalf("forwards survived StatusRevoked: %+v", list)
	}
}

func TestPortForwardServiceShutdownStopsForwards(t *testing.T) {
	rig := newPortsRig(t)
	rig.env.seed("srv-a", "Alpha")
	if _, err := rig.svc.Forward("srv-a", 5173, freeLocalPort(t), "Vite"); err != nil {
		t.Fatalf("Forward: %v", err)
	}
	rig.svc.shutdown()
	if list := rig.svc.List("srv-a"); len(list) != 0 {
		t.Fatalf("forwards survived shutdown: %+v", list)
	}
	rig.svc.shutdown()
}
