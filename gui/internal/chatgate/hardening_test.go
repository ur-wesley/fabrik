//go:build !server && !headless

package chatgate

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestProxyDropsCORSHeadersAndKeepsEscapedPath(t *testing.T) {
	var gotPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.Header().Set("Access-Control-Allow-Origin", "http://evil.example")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	gate := newGate(t, newFakeEngine(upstream.URL), "", nil)
	cookie := login(t, gate)

	const signed = "/api/assets/sig/a%2Fb%20c.png"
	res := gateReq(t, gate, cookie, http.MethodGet, signed, "", nil)
	if res.status != http.StatusOK {
		t.Fatalf("status = %d", res.status)
	}
	if gotPath != signed {
		t.Fatalf("upstream path = %q, want the signed path %q unchanged", gotPath, signed)
	}
	for k := range res.header {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Fatalf("CORS header %s reached the browser", k)
		}
	}
	if res := gateReq(t, gate, cookie, http.MethodGet, "/api/assets/%2e%2e/auth/pairing-token", "", nil); res.status != http.StatusBadRequest {
		t.Fatalf("encoded traversal status = %d, want 400", res.status)
	}
}

func TestOpenWebSocketKeepsSessionAliveAndForwardsCloseCode(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		<-release
		_ = conn.Close(websocket.StatusCode(4001), "restart")
	}))
	defer upstream.Close()
	const ttl = 400 * time.Millisecond
	gate := newGate(t, newFakeEngine(upstream.URL), "", func(o *Options) { o.SessionTTL = ttl })
	cookie := login(t, gate)
	headers := http.Header{}
	headers.Set("Cookie", SessionCookieName+"="+cookie.Value)
	headers.Set("Origin", gate.Origin())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, strings.Replace(gate.Origin(), "http://", "ws://", 1)+"/ws",
		&websocket.DialOptions{HTTPHeader: headers})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	time.Sleep(3 * ttl)
	if res := gateReq(t, gate, cookie, http.MethodGet, "/", "", nil); res.status != http.StatusOK {
		t.Fatalf("session lapsed while its WebSocket was open: %d", res.status)
	}
	close(release)
	_, _, err = conn.Read(ctx)
	if got := websocket.CloseStatus(err); got != 4001 {
		t.Fatalf("close status = %d (%v), want upstream's 4001", got, err)
	}
}
