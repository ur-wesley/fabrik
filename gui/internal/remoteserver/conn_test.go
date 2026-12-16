package remoteserver

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// startHelloTestServer starts a server with the given app version for handshake tests.
func startHelloTestServer(t *testing.T, appVersion string) *testServer {
	t.Helper()
	deps := testDeps(nil)
	deps.AppVersion = appVersion
	return startTestServerWith(t, nil, deps)
}

// dialHello dials with token, sends hello, and returns the connection and the first frame.
func dialHello(t *testing.T, ts *testServer, token string, hello Hello) (*websocket.Conn, frame) {
	t.Helper()
	c, _, err := ts.dial(token)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	send(t, c, hello)
	return c, recv(t, c, 5*time.Second)
}

func TestHelloMobileAcceptsMinorVersionMismatch(t *testing.T) {
	ts := startHelloTestServer(t, "2.1.0")
	token := ts.pair("Pixel", "dev-mobile-ok")
	c, f := dialHello(t, ts, token, Hello{
		Type:       FrameHello,
		Protocol:   ProtocolVersion,
		AppVersion: "1.4.0",
		ClientKind: ClientKindMobile,
	})
	if f.Type != FrameHello {
		t.Fatalf("expected hello, got %q: %s", f.Type, f.raw)
	}
	var got Hello
	if err := json.Unmarshal(f.raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.AppVersion != "2.1.0" || got.Protocol != ProtocolVersion {
		t.Fatalf("server hello = %+v, want app 2.1.0 protocol 1", got)
	}
	if strings.Contains(string(f.raw), "client_kind") {
		t.Fatalf("server hello must not echo client_kind: %s", f.raw)
	}
	// The connection stays usable after the relaxed handshake.
	send(t, c, callFrame(t, "m1", "Fake.Echo", "mobile"))
	r := awaitResult(t, c, "m1")
	if !r.OK || string(r.Value) != `"mobile"` {
		t.Fatalf("echo result = %+v", r)
	}
}

func TestHelloMobileAcceptsDevServerVersionMismatch(t *testing.T) {
	ts := startHelloTestServer(t, "dev")
	token := ts.pair("Pixel", "dev-mobile-dev")
	_, f := dialHello(t, ts, token, Hello{
		Type:       FrameHello,
		Protocol:   ProtocolVersion,
		AppVersion: "1.4.0",
		ClientKind: ClientKindMobile,
	})
	if f.Type != FrameHello {
		t.Fatalf("expected hello, got %q: %s", f.Type, f.raw)
	}
	var got Hello
	if err := json.Unmarshal(f.raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.AppVersion != "dev" {
		t.Fatalf("server hello app_version = %q, want dev", got.AppVersion)
	}
}

func TestHelloMobileRejectsProtocolMismatch(t *testing.T) {
	ts := startHelloTestServer(t, "2.1.0")
	token := ts.pair("Pixel", "dev-mobile-proto")
	c, f := dialHello(t, ts, token, Hello{
		Type:       FrameHello,
		Protocol:   2,
		AppVersion: "1.4.0",
		ClientKind: ClientKindMobile,
	})
	if f.Type != FrameBye {
		t.Fatalf("expected bye, got %q: %s", f.Type, f.raw)
	}
	var bye Bye
	if err := json.Unmarshal(f.raw, &bye); err != nil {
		t.Fatal(err)
	}
	if bye.Reason != ByeVersionMismatch {
		t.Fatalf("bye reason = %q, want %q", bye.Reason, ByeVersionMismatch)
	}
	if _, err := recvErr(c, 3*time.Second); err == nil {
		t.Fatal("socket should be closed after protocol mismatch")
	}
}

func TestHelloMobileRejectsEmptyAppVersion(t *testing.T) {
	ts := startHelloTestServer(t, "2.1.0")
	token := ts.pair("Pixel", "dev-mobile-empty")
	c, f := dialHello(t, ts, token, Hello{
		Type:       FrameHello,
		Protocol:   ProtocolVersion,
		AppVersion: "",
		ClientKind: ClientKindMobile,
	})
	if f.Type != FrameBye {
		t.Fatalf("expected bye, got %q: %s", f.Type, f.raw)
	}
	var bye Bye
	if err := json.Unmarshal(f.raw, &bye); err != nil {
		t.Fatal(err)
	}
	if bye.Reason != ByeVersionMismatch {
		t.Fatalf("bye reason = %q, want %q", bye.Reason, ByeVersionMismatch)
	}
	if _, err := recvErr(c, 3*time.Second); err == nil {
		t.Fatal("socket should be closed after empty app version")
	}
}

func TestHelloDesktopStrictnessUnchanged(t *testing.T) {
	cases := []struct {
		name   string
		hello  Hello
		reject bool
	}{
		{
			name:   "empty client kind minor mismatch rejected",
			hello:  Hello{Type: FrameHello, Protocol: ProtocolVersion, AppVersion: "1.4.0"},
			reject: true,
		},
		{
			name:   "desktop client kind minor mismatch rejected",
			hello:  Hello{Type: FrameHello, Protocol: ProtocolVersion, AppVersion: "1.4.0", ClientKind: ClientKindDesktop},
			reject: true,
		},
		{
			name:  "desktop matching version accepted",
			hello: Hello{Type: FrameHello, Protocol: ProtocolVersion, AppVersion: "2.1.9", ClientKind: ClientKindDesktop},
		},
		{
			name:   "desktop empty app version rejected",
			hello:  Hello{Type: FrameHello, Protocol: ProtocolVersion, AppVersion: "", ClientKind: ClientKindDesktop},
			reject: true,
		},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := startHelloTestServer(t, "2.1.0")
			token := ts.pair("Laptop", "dev-desktop-"+string(rune('a'+i)))
			_, f := dialHello(t, ts, token, tc.hello)
			if tc.reject {
				if f.Type != FrameBye {
					t.Fatalf("expected bye, got %q: %s", f.Type, f.raw)
				}
				var bye Bye
				if err := json.Unmarshal(f.raw, &bye); err != nil {
					t.Fatal(err)
				}
				if bye.Reason != ByeVersionMismatch {
					t.Fatalf("bye reason = %q, want %q", bye.Reason, ByeVersionMismatch)
				}
				return
			}
			if f.Type != FrameHello {
				t.Fatalf("expected hello, got %q: %s", f.Type, f.raw)
			}
		})
	}
}
