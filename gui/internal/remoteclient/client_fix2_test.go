package remoteclient

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// While the dispatcher is stuck in one callback, readLoop must keep reading:
// an Invoke from another goroutine still gets its result, and no event is lost
// even when far more events arrive than any fixed-size queue could hold.
func TestBlockedCallbackDoesNotStallReadLoopOrDropEvents(t *testing.T) {
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-blocked-cb")

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	got := make(chan uint64, 20000)
	rec := newRecorder()
	c := Dial(env, token, "2.1.0", func(ev remoteserver.EventFrame) {
		if ev.Name == "block" {
			entered <- struct{}{}
			<-release
		}
		got <- ev.Seq
	}, rec.onStatus, rec.onResync)
	t.Cleanup(c.Close)
	waitStatus(t, rec, StatusConnected)

	r.bc.Emit("block", 0)
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("callback never entered")
	}

	// Emit in batches and wait for readLoop to catch up, so the server's
	// per-subscriber buffer never overflows and drops the socket.
	const n = 10000
	const batch = 500
	for i := 1; i <= n; i++ {
		r.bc.Emit("tick", i)
		if i%batch == 0 {
			deadline := time.Now().Add(20 * time.Second)
			for c.LastSeq() < uint64(i+1) {
				if time.Now().After(deadline) {
					t.Fatalf("readLoop stalled at seq %d", c.LastSeq())
				}
				time.Sleep(time.Millisecond)
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// A timeout here means readLoop was blocked behind the stuck callback.
	out, err := c.Invoke(ctx, "Fake.Echo", []json.RawMessage{json.RawMessage(`"alive"`)})
	if err != nil || string(out) != `"alive"` {
		t.Fatalf("Invoke while callback blocked = %s, %v; want \"alive\"", out, err)
	}

	close(release)
	for want := uint64(1); want <= n+1; want++ {
		select {
		case seq := <-got:
			if seq != want {
				t.Fatalf("event seq = %d, want %d (out of order or lost)", seq, want)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("timed out after %d of %d events", want-1, n+1)
		}
	}
}

// A server that sends bye shutdown on the first connection must read as
// reconnecting, not offline, because the server is restarting.
func TestByeShutdownBeforeFirstConnectIsReconnecting(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 50*time.Millisecond)
	cert, fp, err := remoteserver.LoadOrCreateCert(t.TempDir(), []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if _, _, err := ws.Read(ctx); err != nil { // the client's hello
			return
		}
		b, _ := json.Marshal(remoteserver.Bye{Type: remoteserver.FrameBye, Reason: remoteserver.ByeShutdown})
		_ = ws.Write(ctx, websocket.MessageText, b)
		_ = ws.Close(websocket.StatusGoingAway, "shutdown")
	})
	hs := &http.Server{Handler: mux, TLSConfig: remoteserver.ServerTLSConfig(cert)}
	go func() { _ = hs.Serve(tls.NewListener(ln, remoteserver.ServerTLSConfig(cert))) }()
	t.Cleanup(func() { _ = hs.Close() })

	env := Environment{
		ID:          "bye-env",
		URL:         fmt.Sprintf("wss://%s", ln.Addr().String()),
		Fingerprint: fp,
	}
	rec := newRecorder()
	newClient(t, env, "fbt_bye", "2.1.0", rec)

	select {
	case sc := <-rec.statuses:
		if sc.status != StatusReconnecting {
			t.Fatalf("first status after bye shutdown = %q (%s), want reconnecting", sc.status, sc.detail)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no status after bye shutdown")
	}
}
