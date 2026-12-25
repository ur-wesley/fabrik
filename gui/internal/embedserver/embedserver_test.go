package embedserver

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"

	"github.com/coder/websocket"
)

func newTestGate(t *testing.T, upstream http.Handler) *Server {
	t.Helper()
	us := httptest.NewServer(upstream)
	t.Cleanup(us.Close)
	hdr, tok, err := NewInnerCredentials()
	if err != nil {
		t.Fatalf("NewInnerCredentials: %v", err)
	}
	s, err := New(Options{
		Dir:         t.TempDir(),
		Upstream:    strings.TrimPrefix(us.URL, "http://"),
		InnerHeader: hdr,
		InnerToken:  tok,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	return s
}

func noRedirectClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func doReq(t *testing.T, method, rawURL string, body string, headers map[string]string) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, rawURL, rdr)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(b)
}

func loginCookie(t *testing.T, s *Server) *http.Cookie {
	t.Helper()
	resp := doReq(t, http.MethodGet, s.LoginURL(), "", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login status = %d, want 303 (body %q)", resp.StatusCode, readBody(t, resp))
	}
	for _, c := range resp.Cookies() {
		if c.Name == SessionCookieName {
			return c
		}
	}
	t.Fatalf("login response has no %s cookie", SessionCookieName)
	return nil
}

func gateRequest(t *testing.T, s *Server, cookie *http.Cookie, method, path, body string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, s.Origin()+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestLoginTokenMissingWrongValid(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "upstream")
	}))

	// Secret file: 32 random bytes, hex encoded.
	raw, err := os.ReadFile(filepath.Join(s.dir, SecretFile))
	if err != nil {
		t.Fatalf("read secret file: %v", err)
	}
	decoded, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(decoded) != 32 {
		t.Fatalf("secret file is not 32 random bytes hex: len=%d err=%v", len(decoded), err)
	}

	for _, target := range []string{
		s.Origin() + "/embed/login",
		s.Origin() + "/embed/login?token=",
		s.Origin() + "/embed/login?token=deadbeef",
		s.Origin() + "/embed/login?next=%2F&token=wrong",
	} {
		resp := doReq(t, http.MethodGet, target, "", nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("GET %s = %d, want 401", target, resp.StatusCode)
		}
		if got := resp.Header.Get("Set-Cookie"); got != "" {
			t.Fatalf("failed login set a cookie: %q", got)
		}
	}

	resp := doReq(t, http.MethodGet, s.LoginURL(), "", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid login = %d, want 303", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "/" {
		t.Fatalf("default Location = %q, want /", loc)
	}
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == SessionCookieName {
			session = c
		}
	}
	if session == nil {
		t.Fatal("valid login set no session cookie")
	}
	if session.Value == "" || session.Value == s.secret {
		t.Fatalf("session cookie value must be a random session id, not the secret")
	}
	if !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteNoneMode || !session.Partitioned || session.Path != "/" {
		t.Fatalf("cookie attrs wrong: HttpOnly=%v Secure=%v SameSite=%v Partitioned=%v Path=%q",
			session.HttpOnly, session.Secure, session.SameSite, session.Partitioned, session.Path)
	}

	ok := gateRequest(t, s, session, http.MethodGet, "/embed/config.js", "", nil)
	if ok.StatusCode != http.StatusOK {
		t.Fatalf("authenticated config.js = %d, want 200", ok.StatusCode)
	}
}

func TestSecretAndPortPersistAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	hdr, tok, err := NewInnerCredentials()
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Dir: dir, Upstream: "127.0.0.1:1", InnerHeader: hdr, InnerToken: tok}
	first, err := New(opts)
	if err != nil {
		t.Fatalf("first New: %v", err)
	}
	secret, port := first.secret, first.Port()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	_ = first.Shutdown(ctx)
	cancel()

	second, err := New(opts)
	if err != nil {
		t.Fatalf("second New: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = second.Shutdown(ctx)
		cancel()
	}()
	if second.secret != secret {
		t.Fatal("secret changed across restart")
	}
	if second.Port() != port {
		t.Fatalf("port changed across restart: %d -> %d", port, second.Port())
	}

	// A corrupt secret file must not be silently regenerated.
	corruptDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(corruptDir, SecretFile), []byte("not-hex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Dir: corruptDir, Upstream: "127.0.0.1:1", InnerHeader: hdr, InnerToken: tok}); err == nil {
		t.Fatal("New accepted a corrupt secret file")
	}
}

func TestPortTakenFailsClearly(t *testing.T) {
	dir := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if err := os.WriteFile(filepath.Join(dir, PortFile), []byte(strconv.Itoa(port)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hdr, tok, _ := NewInnerCredentials()
	_, err = New(Options{Dir: dir, Upstream: "127.0.0.1:1", InnerHeader: hdr, InnerToken: tok})
	if err == nil {
		t.Fatal("New succeeded on an occupied saved port")
	}
	msg := err.Error()
	if !strings.Contains(msg, strconv.Itoa(port)) || !strings.Contains(strings.ToLower(msg), "not available") {
		t.Fatalf("port conflict error is unclear: %q", msg)
	}
}

func TestLoopbackOnlyBind(t *testing.T) {
	dir := t.TempDir()
	hdr, tok, _ := NewInnerCredentials()
	s, err := New(Options{Dir: dir, Upstream: "127.0.0.1:1", InnerHeader: hdr, InnerToken: tok})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = s.Shutdown(ctx)
		cancel()
	}()
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	host, port, err := net.SplitHostPort(s.Addr())
	if err != nil {
		t.Fatalf("Addr %q: %v", s.Addr(), err)
	}
	if host != "127.0.0.1" {
		t.Fatalf("bind host = %q, want 127.0.0.1", host)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		t.Fatalf("bind host is not loopback: %q", host)
	}
	if port != strconv.Itoa(s.Port()) {
		t.Fatalf("Addr port %q != Port() %d", port, s.Port())
	}
	persisted, err := os.ReadFile(filepath.Join(dir, PortFile))
	if err != nil || strings.TrimSpace(string(persisted)) != port {
		t.Fatalf("persisted port = %q (err %v), want %q", strings.TrimSpace(string(persisted)), err, port)
	}
	ln, err := net.Listen("tcp", s.Addr())
	if err == nil {
		ln.Close()
		t.Fatal("port was not actually bound by the gate")
	}
}

func TestBadNextRejected(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	bad := []string{
		"//evil.example",
		"///evil.example",
		"https://evil.example",
		"http://evil.example",
		"/\\evil.example",
		"\\evil.example",
		"evil.example",
		"javascript:alert(1)",
		"/ok\r\nX-Injected: 1",
	}
	for _, next := range bad {
		target := s.Origin() + "/embed/login?token=" + url.QueryEscape(s.secret) + "&next=" + url.QueryEscape(next)
		resp := doReq(t, http.MethodGet, target, "", nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("next %q = %d, want 400", next, resp.StatusCode)
		}
		if got := resp.Header.Get("Set-Cookie"); got != "" {
			t.Fatalf("bad next %q set a cookie: %q", next, got)
		}
	}
	// Encoded slashes decode to // and must be rejected too.
	resp := doReq(t, http.MethodGet, s.Origin()+"/embed/login?token="+url.QueryEscape(s.secret)+"&next=/%2Fevil.example", "", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("encoded // next = %d, want 400", resp.StatusCode)
	}
	// A local path with a query is fine and preserved exactly.
	resp = doReq(t, http.MethodGet, s.Origin()+"/embed/login?token="+url.QueryEscape(s.secret)+"&next="+url.QueryEscape("/settings?tab=cli"), "", nil)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/settings?tab=cli" {
		t.Fatalf("valid next: status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestHostAndOriginPolicy(t *testing.T) {
	var upstreamCalls atomic.Int32
	var gotInner atomic.Value
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		gotInner.Store([]string{r.Header.Get("X-Test-Inner"), r.Host})
		io.WriteString(w, "upstream-ok")
	})
	us := httptest.NewServer(upstream)
	defer us.Close()
	const hdr = "X-Test-Inner"
	_, tok, err := NewInnerCredentials()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{
		Dir:         t.TempDir(),
		Upstream:    strings.TrimPrefix(us.URL, "http://"),
		InnerHeader: hdr,
		InnerToken:  tok,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.Shutdown(ctx)
		cancel()
	}()
	cookie := loginCookie(t, s)
	port := s.Port()
	origin := s.Origin()

	// Host header must be 127.0.0.1 or localhost with the gate's port.
	for _, host := range []string{"evil.example:" + strconv.Itoa(port), "127.0.0.1:" + strconv.Itoa(port+1), "localhost:" + strconv.Itoa(port+1), "127.0.0.1"} {
		req, _ := http.NewRequest(http.MethodGet, origin+"/", nil)
		req.Host = host
		req.AddCookie(cookie)
		resp, err := noRedirectClient().Do(req)
		if err != nil {
			t.Fatalf("host %q: %v", host, err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("Host %q = %d, want 403", host, resp.StatusCode)
		}
	}
	if upstreamCalls.Load() != 0 {
		t.Fatal("foreign Host reached upstream")
	}
	if s.gate.HostAllowed("") || s.gate.HostAllowed("[::1]:"+strconv.Itoa(port)) {
		t.Fatal("empty or IPv6 Host must not be accepted")
	}
	// localhost with the right port is allowed.
	req, _ := http.NewRequest(http.MethodGet, origin+"/", nil)
	req.Host = "localhost:" + strconv.Itoa(port)
	req.AddCookie(cookie)
	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Host localhost:%d = %d, want 200", port, resp.StatusCode)
	}

	post := func(headers map[string]string) int {
		req, _ := http.NewRequest(http.MethodPost, origin+"/wails/runtime", strings.NewReader(`{}`))
		req.AddCookie(cookie)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := noRedirectClient().Do(req)
		if err != nil {
			t.Fatalf("POST: %v", err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(map[string]string{"Origin": "http://evil.example"}); code != http.StatusForbidden {
		t.Fatalf("foreign Origin POST = %d, want 403", code)
	}
	if code := post(map[string]string{"Origin": "https://" + strings.TrimPrefix(origin, "http://")}); code != http.StatusForbidden {
		t.Fatalf("https same-host Origin POST = %d, want 403", code)
	}
	if code := post(map[string]string{"Origin": "http://localhost:" + strconv.Itoa(port)}); code != http.StatusForbidden {
		t.Fatalf("mismatched host Origin POST = %d, want 403", code)
	}
	if code := post(map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
		t.Fatalf("missing Origin + cross-site POST = %d, want 403", code)
	}
	if code := post(map[string]string{"Sec-Fetch-Site": "same-site"}); code != http.StatusForbidden {
		t.Fatalf("missing Origin + same-site POST = %d, want 403", code)
	}
	before := upstreamCalls.Load()
	if code := post(map[string]string{"Sec-Fetch-Site": "same-origin"}); code != http.StatusOK {
		t.Fatalf("missing Origin + same-origin POST = %d, want 200", code)
	}
	if code := post(nil); code != http.StatusOK {
		t.Fatalf("non-browser POST = %d, want 200", code)
	}
	if code := post(map[string]string{"Origin": origin}); code != http.StatusOK {
		t.Fatalf("same-origin POST = %d, want 200", code)
	}
	if upstreamCalls.Load() <= before {
		t.Fatal("allowed POSTs did not reach upstream")
	}
	v := gotInner.Load().([]string)
	if v[0] != tok {
		t.Fatalf("upstream inner header = %q, want token", v[0])
	}
	if v[1] != "127.0.0.1:"+strconv.Itoa(port) {
		t.Fatalf("upstream Host = %q, want gate host preserved", v[1])
	}
}

func TestEveryRouteRequiresASessionAndSecurityHeaders(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/"},
		{http.MethodGet, "/health"},
		{http.MethodGet, "/embed/config.js"},
		{http.MethodGet, "/wails/custom.js"},
		{http.MethodGet, "/wails/events"},
		{http.MethodPost, "/wails/runtime"},
		{http.MethodPost, "/wails/stream/ws"},
	} {
		resp := gateRequest(t, s, nil, tc.method, tc.path, "{}", map[string]string{"Origin": s.Origin()})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s without session = %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Security-Policy"); got != "frame-ancestors 'self' t3code:" {
			t.Fatalf("%s %s CSP = %q", tc.method, tc.path, got)
		}
		if got := resp.Header.Get("Referrer-Policy"); got != "no-referrer" {
			t.Fatalf("%s %s Referrer-Policy = %q", tc.method, tc.path, got)
		}
		if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("%s %s X-Content-Type-Options = %q", tc.method, tc.path, got)
		}
	}
	cookie := loginCookie(t, s)
	cfg := gateRequest(t, s, cookie, http.MethodGet, "/embed/config.js", "", nil)
	if cfg.StatusCode != http.StatusOK {
		t.Fatalf("config.js = %d", cfg.StatusCode)
	}
	if body := readBody(t, cfg); body != ConfigJS {
		t.Fatalf("config.js = %q, want %q", body, ConfigJS)
	}
	if ConfigJS != "window.__FABRIK_EMBED__ = { host: \"t3\", v: 1, parentOrigins: [\"t3code://app\"] };\n" {
		t.Fatalf("ConfigJS drifted from the shared contract: %q", ConfigJS)
	}
	custom := gateRequest(t, s, cookie, http.MethodGet, "/wails/custom.js", "", nil)
	cbody := readBody(t, custom)
	for _, want := range []string{"/wails/events", "dispatchWailsEvent", "onclose", "setTimeout"} {
		if !strings.Contains(cbody, want) {
			t.Fatalf("custom.js missing %q:\n%s", want, cbody)
		}
	}
	for _, name := range []string{"Content-Security-Policy", "Referrer-Policy", "X-Content-Type-Options"} {
		if cfg.Header.Get(name) == "" {
			t.Fatalf("config.js missing %s", name)
		}
	}
}

func TestIndexInjectionPlainAndGzip(t *testing.T) {
	html := "<!doctype html><html><head><meta charset=\"utf-8\"><title>Fabrik</title></head><body>x</body></html>"
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html":
			body := []byte(html)
			if r.URL.Query().Get("gz") == "1" || r.Header.Get("X-Test-Gzip") == "1" {
				var buf bytes.Buffer
				zw := gzip.NewWriter(&buf)
				zw.Write(body)
				zw.Close()
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
				w.Header().Set("ETag", `"v1"`)
				w.WriteHeader(http.StatusOK)
				w.Write(buf.Bytes())
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.WriteHeader(http.StatusOK)
			w.Write(body)
		case "/assets/app.js":
			w.Header().Set("Content-Type", "application/javascript")
			io.WriteString(w, "console.log(1)")
		default:
			http.NotFound(w, r)
		}
	})
	s := newTestGate(t, upstream)
	cookie := loginCookie(t, s)

	// Plain index at "/".
	resp := gateRequest(t, s, cookie, http.MethodGet, "/", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / = %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	headEnd := strings.Index(body, "<head>") + len("<head>")
	if headEnd < len("<head>") || !strings.HasPrefix(body[headEnd:], ConfigScriptTag) {
		t.Fatalf("config script is not the first element in <head>: %q", body)
	}
	if got, want := resp.Header.Get("Content-Length"), strconv.Itoa(len(body)); got != want {
		t.Fatalf("plain Content-Length = %q, want %d", got, len(body))
	}
	if resp.Header.Get("Content-Encoding") != "" {
		t.Fatalf("plain response has Content-Encoding %q", resp.Header.Get("Content-Encoding"))
	}

	// Same at /index.html.
	resp = gateRequest(t, s, cookie, http.MethodGet, "/index.html", "", nil)
	if body := readBody(t, resp); !strings.Contains(body, "<head>"+ConfigScriptTag) {
		t.Fatalf("/index.html not injected: %q", body)
	}

	// Gzip upstream response: the gate must decode, inject and fix headers.
	req, _ := http.NewRequest(http.MethodGet, s.Origin()+"/", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-Test-Gzip", "1")
	req.Header.Set("Accept-Encoding", "gzip")
	gzResp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer gzResp.Body.Close()
	if gzResp.StatusCode != http.StatusOK {
		t.Fatalf("gzip GET / = %d", gzResp.StatusCode)
	}
	gzBody := readBody(t, gzResp)
	if !strings.Contains(gzBody, "<head>"+ConfigScriptTag) {
		t.Fatalf("gzip index not injected: %q", gzBody)
	}
	if gzResp.Header.Get("Content-Encoding") != "" {
		t.Fatalf("gzip Content-Encoding still %q", gzResp.Header.Get("Content-Encoding"))
	}
	if gzResp.Header.Get("Content-Length") != strconv.Itoa(len(gzBody)) {
		t.Fatalf("gzip Content-Length = %q, want %d", gzResp.Header.Get("Content-Length"), len(gzBody))
	}
	if gzResp.Header.Get("ETag") != "" {
		t.Fatalf("stale ETag kept: %q", gzResp.Header.Get("ETag"))
	}

	// Non-HTML assets are not modified.
	asset := gateRequest(t, s, cookie, http.MethodGet, "/assets/app.js", "", nil)
	if got := readBody(t, asset); got != "console.log(1)" {
		t.Fatalf("asset body changed: %q", got)
	}
}

func dialGateWS(t *testing.T, s *Server, path string, headers http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	return websocket.Dial(ctx, "ws://"+s.Addr()+path, &websocket.DialOptions{HTTPHeader: headers})
}

func TestEventsWebSocketRequiresSessionAndOrigin(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	origin := s.Origin()
	// No session -> 401.
	conn, resp, err := dialGateWS(t, s, "/wails/events", http.Header{"Origin": {origin}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		if conn != nil {
			conn.Close(websocket.StatusNormalClosure, "")
		}
		t.Fatalf("WS without session: err=%v resp=%v, want 401", err, resp)
	}
	cookie := loginCookie(t, s)
	base := http.Header{"Cookie": {cookie.Name + "=" + cookie.Value}}
	// Foreign Origin -> 403.
	h := base.Clone()
	h.Set("Origin", "http://evil.example")
	conn, resp, err = dialGateWS(t, s, "/wails/events", h)
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		if conn != nil {
			conn.Close(websocket.StatusNormalClosure, "")
		}
		t.Fatalf("WS foreign Origin: err=%v resp=%v, want 403", err, resp)
	}
	// Missing Origin + cross-site -> 403.
	h = base.Clone()
	h.Set("Sec-Fetch-Site", "cross-site")
	conn, resp, err = dialGateWS(t, s, "/wails/events", h)
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		if conn != nil {
			conn.Close(websocket.StatusNormalClosure, "")
		}
		t.Fatalf("WS missing Origin cross-site: err=%v resp=%v, want 403", err, resp)
	}
	// Missing Origin without cross-site -> accepted (non-browser client).
	conn, _, err = dialGateWS(t, s, "/wails/events", base.Clone())
	if err != nil {
		t.Fatalf("WS missing Origin: %v", err)
	}
	conn.Close(websocket.StatusNormalClosure, "")

	// Same origin + session -> accepted and receives gate events in Wails wire shape.
	h = base.Clone()
	h.Set("Origin", origin)
	conn, _, err = dialGateWS(t, s, "/wails/events", h)
	if err != nil {
		t.Fatalf("WS same origin: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	s.Events().Emit("spike:test", map[string]any{"hello": "world"})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	typ, raw, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read event: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("event frame type = %v, want text", typ)
	}
	var ev struct {
		Name string         `json:"name"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatalf("event JSON %q: %v", raw, err)
	}
	if ev.Name != "spike:test" || ev.Data["hello"] != "world" {
		t.Fatalf("event = %+v, want spike:test/hello=world", ev)
	}
}

func TestSlowEventClientDoesNotBlockEmitter(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	cookie := loginCookie(t, s)
	h := http.Header{
		"Cookie": {cookie.Name + "=" + cookie.Value},
		"Origin": {s.Origin()},
	}
	// Connect and never read: the server write loop will eventually block.
	conn, _, err := dialGateWS(t, s, "/wails/events", h)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	payload := strings.Repeat("x", 1024)
	start := time.Now()
	for i := 0; i < 4000; i++ {
		s.Events().Emit("slow:test", payload)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Emit blocked on a slow client: %v", elapsed)
	}
}

func TestProxyStreamsAndUpgradesWebSocket(t *testing.T) {
	hdr, tok, _ := NewInnerCredentials()
	release := make(chan struct{})
	seenWSHeader := make(chan []string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "one")
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, "two")
	})
	mux.HandleFunc("/wails/stream/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(hdr) != tok {
			http.Error(w, "bad inner header", http.StatusForbidden)
			return
		}
		seenWSHeader <- r.Header.Values(hdr)
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		_, msg, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		conn.Write(r.Context(), websocket.MessageText, append([]byte("echo:"), msg...))
	})
	us := httptest.NewServer(mux)
	defer us.Close()
	s, err := New(Options{Dir: t.TempDir(), Upstream: strings.TrimPrefix(us.URL, "http://"), InnerHeader: hdr, InnerToken: tok})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.Shutdown(ctx)
		cancel()
	}()
	cookie := loginCookie(t, s)

	// Streaming: first chunk arrives before the upstream finishes.
	req, _ := http.NewRequest(http.MethodGet, s.Origin()+"/stream", nil)
	req.AddCookie(cookie)
	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatalf("stream GET: %v", err)
	}
	defer resp.Body.Close()
	first := make([]byte, 3)
	if _, err := io.ReadFull(resp.Body, first); err != nil {
		t.Fatalf("read first chunk: %v", err)
	}
	if string(first) != "one" {
		t.Fatalf("first chunk = %q, want one", first)
	}
	close(release)
	rest, _ := io.ReadAll(resp.Body)
	if string(rest) != "two" {
		t.Fatalf("rest = %q, want two", rest)
	}

	// WebSocket upgrade passes through the gate with the inner header forced.
	h := http.Header{
		"Cookie": {cookie.Name + "=" + cookie.Value},
		"Origin": {s.Origin()},
		hdr:      {"spoofed"},
	}
	conn, _, err := dialGateWS(t, s, "/wails/stream/ws", h)
	if err != nil {
		t.Fatalf("WS proxy dial: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatalf("ws write: %v", err)
	}
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("ws read: %v", err)
	}
	if string(msg) != "echo:ping" {
		t.Fatalf("ws echo = %q", msg)
	}
	vals := <-seenWSHeader
	if len(vals) != 1 || vals[0] != tok {
		t.Fatalf("inner header values = %v, want exactly the gate token", vals)
	}
}

func TestInnerMiddleware(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "ok")
	})
	wrapped := InnerMiddleware("X-Fabrik-Inner-Test", "token-123")(next)
	cases := []struct {
		name   string
		header string
		value  string
		want   int
	}{
		{"missing", "", "", http.StatusForbidden},
		{"empty", "X-Fabrik-Inner-Test", "", http.StatusForbidden},
		{"wrong", "X-Fabrik-Inner-Test", "nope", http.StatusForbidden},
		{"right", "X-Fabrik-Inner-Test", "token-123", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/wails/runtime", strings.NewReader(`{"object":0,"method":0}`))
			if tc.header != "" {
				req.Header.Set(tc.header, tc.value)
			}
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
	// An empty token rejects everything, even an empty header.
	deny := InnerMiddleware("X-Fabrik-Inner-Test", "")(next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	deny.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("empty token middleware status = %d, want 403", rec.Code)
	}
}

func TestReadLoginURL(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadLoginURL(dir); err == nil {
		t.Fatal("ReadLoginURL succeeded with no files")
	}
	hdr, tok, _ := NewInnerCredentials()
	s, err := New(Options{Dir: dir, Upstream: "127.0.0.1:1", InnerHeader: hdr, InnerToken: tok})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = s.Shutdown(ctx)
		cancel()
	}()
	got, err := ReadLoginURL(dir)
	if err != nil {
		t.Fatalf("ReadLoginURL: %v", err)
	}
	if got != s.LoginURL() {
		t.Fatalf("ReadLoginURL = %q, want %q", got, s.LoginURL())
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "http" || u.Host != "127.0.0.1:"+strconv.Itoa(s.Port()) || u.Path != "/embed/login" {
		t.Fatalf("login URL shape wrong: %q", got)
	}
	if u.Query().Get("token") != s.secret {
		t.Fatalf("login URL token mismatch")
	}
}

func TestLoginRateLimit(t *testing.T) {
	hdr, tok, _ := NewInnerCredentials()
	s, err := New(Options{
		Dir:                t.TempDir(),
		Upstream:           "127.0.0.1:1",
		InnerHeader:        hdr,
		InnerToken:         tok,
		LoginFailureLimit:  3,
		LoginFailureWindow: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = s.Shutdown(ctx)
		cancel()
	}()
	for i := 0; i < 3; i++ {
		resp := doReq(t, http.MethodGet, s.Origin()+"/embed/login?token=wrong", "", nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("failure %d = %d, want 401", i, resp.StatusCode)
		}
	}
	// Wrong tokens are rate limited once the window is full.
	resp := doReq(t, http.MethodGet, s.Origin()+"/embed/login?token=wrong", "", nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("4th wrong token = %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("429 missing Retry-After")
	}
	// A correct token must always succeed, even while the failure window is full:
	// every client is 127.0.0.1, so a web page must not be able to lock the user out.
	resp = doReq(t, http.MethodGet, s.LoginURL(), "", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid login while rate-limited = %d, want 303", resp.StatusCode)
	}
	cookie := false
	for _, c := range resp.Cookies() {
		if c.Name == SessionCookieName && c.Value != "" {
			cookie = true
		}
	}
	if !cookie {
		t.Fatal("valid login while rate-limited set no session cookie")
	}
	// Success clears the failure window; wrong tokens are back to 401.
	resp = doReq(t, http.MethodGet, s.Origin()+"/embed/login?token=wrong", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token after success = %d, want 401", resp.StatusCode)
	}
}

func TestSessionExtendsOnValidRequest(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	cookie := loginCookie(t, s)
	key := gatecore.SessionKey(cookie.Value)
	// Put the session near expiry, then make a valid request: it must slide.
	s.mu.Lock()
	s.sessions[key] = time.Now().Add(100 * time.Millisecond)
	s.mu.Unlock()

	resp := gateRequest(t, s, cookie, http.MethodGet, "/embed/config.js", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("request with sliding session = %d, want 200", resp.StatusCode)
	}
	s.mu.Lock()
	exp, ok := s.sessions[key]
	s.mu.Unlock()
	if !ok {
		t.Fatal("session removed by a valid request")
	}
	if remaining := time.Until(exp); remaining < s.SessionTTL()/2 {
		t.Fatalf("session expiry not extended: %v remaining, want about %v", remaining, s.SessionTTL())
	}
}

func TestExpiredSessionsArePruned(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	s.mu.Lock()
	for i := 0; i < 100; i++ {
		s.sessions[gatecore.SessionKey("dead-"+strconv.Itoa(i))] = time.Now().Add(-time.Minute)
	}
	s.mu.Unlock()

	_ = loginCookie(t, s)
	s.mu.Lock()
	n := len(s.sessions)
	s.mu.Unlock()
	if n != 1 {
		t.Fatalf("session map size after login = %d, want 1 (expired sessions pruned)", n)
	}
}

func TestEventHubOverflowDisconnectsSubscriber(t *testing.T) {
	h := newEventHub()
	sub := h.add(nil)
	// Fill the subscriber buffer so the next Emit cannot deliver.
	for i := 0; i < cap(sub.ch); i++ {
		sub.ch <- []byte("filler")
	}
	h.Emit("overflow:test", map[string]string{"x": "1"})

	h.mu.Lock()
	_, still := h.subs[sub]
	h.mu.Unlock()
	if still {
		t.Fatal("full subscriber was not disconnected (still registered in hub)")
	}
}

func TestKickedEventSubscriberIsDisconnected(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	cookie := loginCookie(t, s)
	h := http.Header{
		"Cookie": {cookie.Name + "=" + cookie.Value},
		"Origin": {s.Origin()},
	}
	conn, _, err := dialGateWS(t, s, "/wails/events", h)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()

	var sub *eventSub
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && sub == nil {
		s.hub.mu.Lock()
		for k := range s.hub.subs {
			sub = k
		}
		s.hub.mu.Unlock()
		if sub == nil {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if sub == nil {
		t.Fatal("events subscriber was not registered")
	}
	sub.kick()

	readCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, _, err := conn.Read(readCtx); err == nil {
		t.Fatal("kicked subscriber socket stayed open")
	}
	for time.Now().Before(deadline) {
		s.hub.mu.Lock()
		n := len(s.hub.subs)
		s.hub.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("kicked subscriber still registered in hub")
}

func TestCustomJSResyncsOnReconnect(t *testing.T) {
	for _, want := range []string{"env:resync", "id: 'local'", "dispatchWailsEvent", "onclose", "setTimeout"} {
		if !strings.Contains(customJS, want) {
			t.Fatalf("custom.js missing %q:\n%s", want, customJS)
		}
	}
}

func TestEventsWebSocketKeepsSessionAlive(t *testing.T) {
	hdr, tok, _ := NewInnerCredentials()
	s, err := New(Options{
		Dir:         t.TempDir(),
		Upstream:    "127.0.0.1:1",
		InnerHeader: hdr,
		InnerToken:  tok,
		SessionTTL:  300 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = s.Shutdown(ctx)
		cancel()
	}()
	cookie := loginCookie(t, s)
	h := http.Header{
		"Cookie": {cookie.Name + "=" + cookie.Value},
		"Origin": {s.Origin()},
	}
	conn, _, err := dialGateWS(t, s, "/wails/events", h)
	if err != nil {
		t.Fatalf("dial events WS: %v", err)
	}
	// Wait well past the TTL while the WebSocket stays open.
	time.Sleep(550 * time.Millisecond)
	if resp := gateRequest(t, s, cookie, http.MethodGet, "/embed/config.js", "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("session died under an open events WebSocket: %d, want 200", resp.StatusCode)
	}
	conn.Close(websocket.StatusNormalClosure, "")
	time.Sleep(550 * time.Millisecond)
	if resp := gateRequest(t, s, cookie, http.MethodGet, "/embed/config.js", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session outlived the closed events WebSocket: %d, want 401", resp.StatusCode)
	}
}

func TestLoginMethodNotAllowed(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	resp := doReq(t, http.MethodPost, s.Origin()+"/embed/login?token="+url.QueryEscape(s.secret), "", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST login = %d, want 405", resp.StatusCode)
	}
}

func TestGateServerHasNoFixedTimeouts(t *testing.T) {
	s := newTestGate(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	if s.srv.WriteTimeout != 0 {
		t.Fatalf("gate WriteTimeout = %v, want 0 (no 30s cutoff)", s.srv.WriteTimeout)
	}
	if s.srv.ReadTimeout != 0 {
		t.Fatalf("gate ReadTimeout = %v, want 0", s.srv.ReadTimeout)
	}
}

func TestConfigScriptConstant(t *testing.T) {
	if ConfigScriptTag != `<script src="/embed/config.js"></script>` {
		t.Fatalf("ConfigScriptTag = %q", ConfigScriptTag)
	}
}
