package remoteclient

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// approvalRecorder is an Approver that reports each request and its end on channels. The test decides.
type approvalRecorder struct {
	requested chan remoteserver.PairApprovalRequest
	closed    chan string
}

func newApprovalRecorder() *approvalRecorder {
	return &approvalRecorder{
		requested: make(chan remoteserver.PairApprovalRequest, 16),
		closed:    make(chan string, 16),
	}
}

func (a *approvalRecorder) PairRequested(req remoteserver.PairApprovalRequest) {
	a.requested <- req
}

func (a *approvalRecorder) PairRequestClosed(id string) { a.closed <- id }

// newApprovalServer serves a remoteserver with approver and returns it with its address.
func newApprovalServer(t *testing.T, approver remoteserver.Approver) (*remoteserver.Server, string) {
	t.Helper()
	ln := listenLoopback(t)
	addr := ln.Addr().String()
	srv := serveOnWith(t, t.TempDir(), t.TempDir(), ln, nil, "2.1.0", approver)
	return srv, addr
}

func recvPairRequest(t *testing.T, a *approvalRecorder) remoteserver.PairApprovalRequest {
	t.Helper()
	select {
	case req := <-a.requested:
		return req
	case <-time.After(5 * time.Second):
		t.Fatal("approver was never asked")
		return remoteserver.PairApprovalRequest{}
	}
}

func approveOrDeny(t *testing.T, srv *remoteserver.Server, req remoteserver.PairApprovalRequest, allow bool) {
	t.Helper()
	perms, err := remoteserver.PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.DecidePairRequest(req.ID, allow, perms); err != nil {
		t.Fatalf("DecidePairRequest: %v", err)
	}
}

func approvalTestCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestApprovalHappyPath(t *testing.T) {
	appr := newApprovalRecorder()
	srv, addr := newApprovalServer(t, appr)
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, "https://"+addr, "Laptop", "dev-approve-1")
	if err != nil {
		t.Fatalf("StartApproval: %v", err)
	}
	req := recvPairRequest(t, appr)
	if pending.Code() != req.Code {
		t.Fatalf("client code %q != approver code %q", pending.Code(), req.Code)
	}
	if pending.Fingerprint() != srv.Fingerprint() {
		t.Fatalf("fingerprint %q, want server fingerprint", pending.Fingerprint())
	}
	if pending.ID() != req.ID {
		t.Fatalf("ID %q != %q", pending.ID(), req.ID)
	}

	approveOrDeny(t, srv, req, true)
	res, err := pending.Wait(ctx)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if !strings.HasPrefix(res.Token, "fbt_") || res.ServerID == "" {
		t.Fatalf("result = %+v", res)
	}
}

func TestApprovalDenied(t *testing.T) {
	appr := newApprovalRecorder()
	srv, addr := newApprovalServer(t, appr)
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, "https://"+addr, "Laptop", "dev-deny-1")
	if err != nil {
		t.Fatalf("StartApproval: %v", err)
	}
	approveOrDeny(t, srv, recvPairRequest(t, appr), false)
	if _, err := pending.Wait(ctx); !errors.Is(err, ErrApprovalDenied) {
		t.Fatalf("Wait err = %v, want ErrApprovalDenied", err)
	}
}

func TestApprovalUnavailableWithoutApprover(t *testing.T) {
	_, addr := newApprovalServer(t, nil)
	ctx := approvalTestCtx(t)

	_, err := StartApproval(ctx, "https://"+addr, "Laptop", "dev-unavail-1")
	if !errors.Is(err, ErrApprovalUnavailable) {
		t.Fatalf("StartApproval err = %v, want ErrApprovalUnavailable", err)
	}
}

// TestApprovalCodeLoggedHeadless checks that a headless server's 202 with code_logged is a normal success: the
// handle reports CodeLogged and StartApproval returns no error, so the UI never logs an error on this path. An
// older server's 501 with code_logged maps the same way, and a plain 501 still means approval_unavailable.
func TestApprovalCodeLoggedHeadless(t *testing.T) {
	base := startFakeTLSServer(t, &tls.Config{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"code_logged":true}`))
	}))
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, base, "Laptop", "dev-code-logged-1")
	if err != nil {
		t.Fatalf("StartApproval err = %v, want nil", err)
	}
	if pending == nil || !pending.CodeLogged() {
		t.Fatalf("pending = %v, want CodeLogged", pending)
	}
	if pending.Fingerprint() == "" {
		t.Fatal("CodeLogged handle lost the server fingerprint")
	}
	if _, err := pending.Wait(ctx); !errors.Is(err, ErrApprovalCodeLogged) {
		t.Fatalf("Wait err = %v, want ErrApprovalCodeLogged", err)
	}
	pending.Close()
	pending.Close() // idempotent

	legacy := startFakeTLSServer(t, &tls.Config{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = w.Write([]byte(`{"error":"approval_unavailable","code_logged":true}`))
	}))
	legacyPending, err := StartApproval(ctx, legacy, "Laptop", "dev-code-logged-2")
	if err != nil || legacyPending == nil || !legacyPending.CodeLogged() {
		t.Fatalf("legacy 501 code_logged = %v, %v; want a CodeLogged handle and nil", legacyPending, err)
	}
	legacyPending.Close()

	unavailable := startFakeTLSServer(t, &tls.Config{}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = w.Write([]byte(`{"error":"approval_unavailable"}`))
	}))
	_, err = StartApproval(ctx, unavailable, "Laptop", "dev-code-logged-3")
	if !errors.Is(err, ErrApprovalUnavailable) {
		t.Fatalf("plain 501 err = %v, want ErrApprovalUnavailable", err)
	}
}

// TestApprovalMITMCodesDiffer puts a TLS relay with its own certificate between client and server. The
// client pins the relay, so its code is computed over the relay's fingerprint and cannot match the code
// the server shows the user.
func TestApprovalMITMCodesDiffer(t *testing.T) {
	appr := newApprovalRecorder()
	srv, addr := newApprovalServer(t, appr)
	relayAddr, relayFP := startMITMRelay(t, addr)
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, "https://"+relayAddr, "Laptop", "dev-mitm-1")
	if err != nil {
		t.Fatalf("StartApproval through relay: %v", err)
	}
	req := recvPairRequest(t, appr)
	if pending.Code() == req.Code {
		t.Fatalf("client code %q matches the server code; relay went unnoticed", pending.Code())
	}
	if pending.Fingerprint() != relayFP || relayFP == srv.Fingerprint() {
		t.Fatalf("client fingerprint %q, relay %q, server %q", pending.Fingerprint(), relayFP, srv.Fingerprint())
	}
	// The user sees two different codes and denies.
	approveOrDeny(t, srv, req, false)
	if _, err := pending.Wait(ctx); !errors.Is(err, ErrApprovalDenied) {
		t.Fatalf("Wait err = %v, want ErrApprovalDenied", err)
	}
}

func TestPairWithCodeHappy(t *testing.T) {
	ln := listenLoopback(t)
	srv := serveOn(t, t.TempDir(), t.TempDir(), ln, nil, "2.1.0")
	code, _, err := srv.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	ctx := approvalTestCtx(t)

	res, fp, err := PairWithCode(ctx, "https://"+ln.Addr().String(), code, "Laptop", "dev-code-1")
	if err != nil {
		t.Fatalf("PairWithCode: %v", err)
	}
	if fp != srv.Fingerprint() {
		t.Fatalf("fingerprint seen %q, want server fingerprint", fp)
	}
	if !strings.HasPrefix(res.Token, "fbt_") || res.ServerID == "" {
		t.Fatalf("result = %+v", res)
	}
}

// TestPairWithCodeThroughRelayFails checks that a code proof bound to the relay's fingerprint is refused by the
// real server, which knows only its own fingerprint.
func TestPairWithCodeThroughRelayFails(t *testing.T) {
	ln := listenLoopback(t)
	srv := serveOn(t, t.TempDir(), t.TempDir(), ln, nil, "2.1.0")
	code, _, err := srv.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	relayAddr, _ := startMITMRelay(t, ln.Addr().String())
	ctx := approvalTestCtx(t)

	_, _, err = PairWithCode(ctx, "https://"+relayAddr, code, "Laptop", "dev-relay-1")
	if !errors.Is(err, ErrPairCodeInvalid) {
		t.Fatalf("PairWithCode through relay err = %v, want ErrPairCodeInvalid", err)
	}
}

func TestPairWithCodeRejectsBadInput(t *testing.T) {
	ctx := approvalTestCtx(t)
	if _, _, err := PairWithCode(ctx, "http://127.0.0.1:7420", "fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa", "L", "d"); err == nil {
		t.Fatal("http:// base URL accepted")
	}
	if _, _, err := PairWithCode(ctx, "https://127.0.0.1:7420", "not-a-code", "L", "d"); err == nil {
		t.Fatal("malformed code accepted")
	}
}

func TestNormalizeServerURL(t *testing.T) {
	cases := map[string]string{
		"https://100.64.0.7:7420": "https://100.64.0.7:7420",
		"100.64.0.7:7420":         "https://100.64.0.7:7420",
		"  https://host.local:9 ": "https://host.local:9",
	}
	for in, want := range cases {
		got, err := NormalizeServerURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeServerURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"http://100.64.0.7:7420", "wss://100.64.0.7:7420", "100.64.0.7", "https://h:7420/path", "", "https://user@h:7420"} {
		if _, err := NormalizeServerURL(bad); err == nil {
			t.Errorf("NormalizeServerURL(%q) accepted", bad)
		}
	}
}

// startMITMRelay listens on loopback with its own self-signed certificate and forwards every connection to
// target over a fresh TLS connection. It returns the relay address and the relay certificate's fingerprint.
func startMITMRelay(t *testing.T, target string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "relay"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go relayTo(conn, target)
		}
	}()
	return ln.Addr().String(), remoteserver.Fingerprint(der)
}

// relayTo forwards bytes between the client connection and a new TLS connection to target.
func relayTo(client net.Conn, target string) {
	defer client.Close()
	raw, err := baseDialContext(context.Background(), "tcp", target)
	if err != nil {
		return
	}
	up := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13}) // #nosec G402 -- test relay
	if err := up.Handshake(); err != nil {
		_ = raw.Close()
		return
	}
	defer up.Close()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, client); done <- struct{}{} }()
	go func() { _, _ = io.Copy(client, up); done <- struct{}{} }()
	<-done
}

// selfSignedCert returns a fresh self-signed certificate for a fake server and its fingerprint.
func selfSignedCert(t *testing.T) (tls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "fake"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, remoteserver.Fingerprint(der)
}

// fakeApprovalMux answers POST /v1/pair/request with a fixed reply and sends GET /v1/pair/request/fake-req to
// poll. onPost, if set, runs before the POST reply is written.
func fakeApprovalMux(poll http.HandlerFunc, onPost func(w http.ResponseWriter)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/pair/request", func(w http.ResponseWriter, r *http.Request) {
		if onPost != nil {
			onPost(w)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"request_id":   "fake-req",
			"server_nonce": strings.Repeat("ab", 32),
		})
	})
	mux.HandleFunc("/v1/pair/request/fake-req", poll)
	return mux
}

// startFakeTLSServer serves handler over TLS 1.3 with cfg and returns its https:// base URL.
func startFakeTLSServer(t *testing.T, cfg *tls.Config, handler http.Handler) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(handler)
	cfg.MinVersion = tls.VersionTLS13
	srv.TLS = cfg
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv.URL
}

func writeApproved(w http.ResponseWriter, token string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "approved", "token": token, "server_id": "srv-fake"})
}

// TestApprovalPollSurvivesLongerThanPairTimeout holds one poll for longer than pairTimeout (15 s), which the
// old client timeout cut. The poll must still deliver the token, and the poll client must carry no timeout.
func TestApprovalPollSurvivesLongerThanPairTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("holds a poll for longer than pairTimeout")
	}
	hold := pairTimeout + time.Second
	base := startFakeTLSServer(t, &tls.Config{}, fakeApprovalMux(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(hold):
		case <-r.Context().Done():
			return
		}
		writeApproved(w, "fbt_slow")
	}, nil))
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, base, "Laptop", "dev-slow-1")
	if err != nil {
		t.Fatalf("StartApproval: %v", err)
	}
	if pending.client.Timeout != 0 {
		t.Fatalf("poll client timeout = %v, want none", pending.client.Timeout)
	}
	start := time.Now()
	res, err := pending.Wait(ctx)
	if err != nil {
		t.Fatalf("Wait cut short after %v: %v", time.Since(start), err)
	}
	if res.Token != "fbt_slow" || time.Since(start) < hold {
		t.Fatalf("result %+v after %v", res, time.Since(start))
	}
}

func TestApprovalCloseCancelsWaitAndIsIdempotent(t *testing.T) {
	polled := make(chan struct{}, 1)
	cancelled := make(chan struct{}, 1)
	base := startFakeTLSServer(t, &tls.Config{}, fakeApprovalMux(func(w http.ResponseWriter, r *http.Request) {
		polled <- struct{}{}
		<-r.Context().Done()
		cancelled <- struct{}{}
	}, nil))
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, base, "Laptop", "dev-close-1")
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() {
		_, err := pending.Wait(ctx)
		errCh <- err
	}()
	<-polled
	pending.Close()
	pending.Close()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Wait err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return after Close")
	}
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("in-flight poll was not cancelled by Close")
	}
}

// TestApprovalPendingRepliesArePaced checks that two fast pending replies are spaced by approvalPendingPace.
func TestApprovalPendingRepliesArePaced(t *testing.T) {
	// The handler runs on the server's goroutines, so the poll count and times are guarded by mu.
	var mu sync.Mutex
	var polls int
	var times []time.Time
	base := startFakeTLSServer(t, &tls.Config{}, fakeApprovalMux(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		polls++
		n := polls
		times = append(times, time.Now())
		mu.Unlock()
		if n < 3 {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"pending"}`))
			return
		}
		writeApproved(w, "fbt_paced")
	}, nil))
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, base, "Laptop", "dev-pace-1")
	if err != nil {
		t.Fatal(err)
	}
	res, err := pending.Wait(ctx)
	if err != nil || res.Token != "fbt_paced" {
		t.Fatalf("Wait = %+v, %v", res, err)
	}
	mu.Lock()
	got := append([]time.Time(nil), times...)
	mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("polls = %d, want 3", len(got))
	}
	for i := 1; i < len(got); i++ {
		if gap := got[i].Sub(got[i-1]); gap < approvalPendingPace {
			t.Fatalf("gap %d = %v, want >= %v", i, gap, approvalPendingPace)
		}
	}
}

// TestApprovalCertChangeMidPollIsPinMismatch makes the server switch certificates after the POST, with the
// connection closed, so the next poll handshakes with a certificate the client never pinned.
func TestApprovalCertChangeMidPollIsPinMismatch(t *testing.T) {
	first, _ := selfSignedCert(t)
	second, _ := selfSignedCert(t)
	var current atomic.Pointer[tls.Certificate]
	current.Store(&first)
	// GetConfigForClient runs on every handshake, whether or not the client sent SNI (an IP host sends none).
	cfg := &tls.Config{
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{*current.Load()}}, nil
		},
	}
	var polled atomic.Bool
	handler := fakeApprovalMux(func(w http.ResponseWriter, r *http.Request) {
		polled.Store(true)
		writeApproved(w, "fbt_swapped")
	}, func(w http.ResponseWriter) {
		w.Header().Set("Connection", "close")
		current.Store(&second)
	})
	base := startFakeTLSServer(t, cfg, handler)
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, base, "Laptop", "dev-swap-1")
	if err != nil {
		t.Fatalf("StartApproval: %v", err)
	}
	res, err := pending.Wait(ctx)
	if !errors.Is(err, remoteserver.ErrPinMismatch) {
		t.Fatalf("Wait = %+v, %v; want ErrPinMismatch", res, err)
	}
	if res.Token != "" || polled.Load() {
		t.Fatalf("token %q delivered after certificate change", res.Token)
	}
}

// TestRelayApprovalNeverYieldsTokenWhenCodesDiffer runs the user's side of the protocol: the user compares the
// two codes, they differ behind the relay, and the user denies. No token may come back from that path.
func TestRelayApprovalNeverYieldsTokenWhenCodesDiffer(t *testing.T) {
	appr := newApprovalRecorder()
	srv, addr := newApprovalServer(t, appr)
	relayAddr, _ := startMITMRelay(t, addr)
	ctx := approvalTestCtx(t)

	pending, err := StartApproval(ctx, "https://"+relayAddr, "Laptop", "dev-relay-appr-1")
	if err != nil {
		t.Fatal(err)
	}
	req := recvPairRequest(t, appr)
	if pending.Code() == req.Code {
		t.Fatal("codes match behind the relay")
	}
	approveOrDeny(t, srv, req, false)
	res, err := pending.Wait(ctx)
	if !errors.Is(err, ErrApprovalDenied) || res.Token != "" {
		t.Fatalf("Wait = %+v, %v; want denial without a token", res, err)
	}
}
