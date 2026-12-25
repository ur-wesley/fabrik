//go:build !server && !headless

package chatgate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/ur-wesley/fabrik/gui/internal/embedserver"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// ---------------------------------------------------------------------------
// fake engine

type fakeEngine struct {
	mu           sync.Mutex
	status       t3engine.EngineStatus
	endpoint     t3engine.Endpoint
	hasEndpoint  bool
	ensureTarget t3engine.Endpoint
	ensureCalls  int
	issueCalls   int
	issueErr     error
	ensureErr    error
	tokenTTL     time.Duration
	lastScopes   []string
	lastLabel    string
	lastSubject  string
	lastTTL      string
	issuedTokens []string
	onIssue      func()
}

func newFakeEngine(origin string) *fakeEngine {
	ep := t3engine.Endpoint{Origin: origin}
	return &fakeEngine{
		status:       t3engine.EngineStatus{State: t3engine.StateRunning, Version: "0.1.17"},
		endpoint:     ep,
		hasEndpoint:  true,
		ensureTarget: ep,
		tokenTTL:     time.Hour,
	}
}

func (f *fakeEngine) Status() t3engine.EngineStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeEngine) CurrentEndpoint() (t3engine.Endpoint, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.endpoint, f.hasEndpoint
}

func (f *fakeEngine) EnsureRunning(context.Context) (t3engine.Endpoint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensureCalls++
	if f.ensureErr != nil {
		return t3engine.Endpoint{}, f.ensureErr
	}
	if f.ensureTarget.Origin != "" {
		f.endpoint = f.ensureTarget
		f.hasEndpoint = true
		f.status.State = t3engine.StateRunning
	}
	return f.endpoint, nil
}

func (f *fakeEngine) IssueSessionToken(_ context.Context, opts t3engine.SessionIssueOptions) (t3engine.IssuedSessionToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.issueCalls++
	if f.issueErr != nil {
		return t3engine.IssuedSessionToken{}, f.issueErr
	}
	tok := fmt.Sprintf("t3-secret-token-%d", f.issueCalls)
	f.issuedTokens = append(f.issuedTokens, tok)
	f.lastScopes = append([]string(nil), opts.Scopes...)
	f.lastLabel = opts.Label
	f.lastSubject = opts.Subject
	f.lastTTL = opts.TTL
	exp := time.Now().Add(f.tokenTTL)
	if f.onIssue != nil {
		f.onIssue()
	}
	return t3engine.IssuedSessionToken{SessionID: "s", Token: tok, ExpiresAt: exp, Scopes: opts.Scopes}, nil
}

func (f *fakeEngine) setStatus(st t3engine.EngineStatus) {
	f.mu.Lock()
	f.status = st
	f.mu.Unlock()
}

func (f *fakeEngine) setEndpoint(origin string) {
	f.mu.Lock()
	f.endpoint = t3engine.Endpoint{Origin: origin}
	f.hasEndpoint = true
	f.mu.Unlock()
}

func (f *fakeEngine) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.issueCalls
}

// ---------------------------------------------------------------------------
// helpers

const testParentOrigin = "http://127.0.0.1:4567"

func writeTestWeb(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".well-known"), 0o755); err != nil {
		t.Fatal(err)
	}
	html := `<!doctype html><html><head><meta charset="utf-8"><title>T3</title></head><body><div id="root">hi</div></body></html>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app-abc12345.js"), []byte("console.log('ok');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "favicon.ico"), []byte{0x00, 0x01, 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.webmanifest"), []byte(`{"name":"T3"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".well-known", "apple-app-site-association.json"), []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newGate(t *testing.T, engine Engine, webDir string, tweak func(*Options)) *Gate {
	t.Helper()
	if webDir == "" {
		webDir = t.TempDir()
		writeTestWeb(t, webDir)
	}
	opts := Options{
		Dir:           t.TempDir(),
		WebDir:        func() string { return webDir },
		ParentOrigins: []string{testParentOrigin},
		Engine:        engine,
	}
	if tweak != nil {
		tweak(&opts)
	}
	gate, err := New(opts)
	if err != nil {
		t.Fatalf("chatgate.New: %v", err)
	}
	if err := gate.Start(); err != nil {
		t.Fatalf("chatgate.Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = gate.Shutdown(ctx)
	})
	return gate
}

func noRedirect() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func login(t *testing.T, gate *Gate) *http.Cookie {
	t.Helper()
	resp, err := noRedirect().Get(gate.LoginURL())
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login status = %d, want 303", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == SessionCookieName {
			return c
		}
	}
	t.Fatal("login set no chat session cookie")
	return nil
}

type gateResult struct {
	status int
	body   string
	header http.Header
}

func gateReq(t *testing.T, gate *Gate, cookie *http.Cookie, method, path, body string, headers map[string]string) gateResult {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, gate.Origin()+path, rdr)
	if err != nil {
		t.Fatalf("NewRequest %s: %v", path, err)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := noRedirect().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return gateResult{status: resp.StatusCode, body: string(b), header: resp.Header.Clone()}
}

// ---------------------------------------------------------------------------
// allowlist

func TestAllowlistAllowsOnlyWebAppRoutes(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path)
		mu.Unlock()
		_, _ = io.WriteString(w, "upstream")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	gate := newGate(t, engine, "", nil)
	cookie := login(t, gate)
	origin := map[string]string{"Origin": gate.Origin()}

	allowedCases := []struct{ method, path string }{
		{"GET", "/.well-known/t3/environment"},
		{"GET", "/api/auth/session"},
		{"GET", "/api/projects"},
		{"POST", "/api/projects/mutate"},
		{"GET", "/api/orchestration/shell?x=1"},
		{"GET", "/api/orchestration/threads/t1"},
		{"GET", "/api/orchestration/threads/t1/bounded?deferWork=1"},
		{"GET", "/api/orchestration/threads/t1/history?cursor=1"},
		{"GET", "/api/orchestration/threads/t1/transcript"},
		{"POST", "/api/observability/v1/traces"},
		{"POST", "/api/pull-requests/diff"},
		{"POST", "/api/preview/open"},
		{"GET", "/api/preview/tunnel"},
		{"GET", "/api/preview-stream/download?id=1"},
		{"POST", "/api/preview-stream/upload"},
		{"GET", "/api/assets/abc123/a/b.png"},
		{"HEAD", "/api/assets/abc123/a/b.png"},
		{"POST", "/api/attachments/upload/sig.token"},
		{"GET", "/api/voice/status"},
		{"POST", "/api/voice/transcribe"},
		{"GET", "/ws"},
		{"GET", "/ws/voice"},
	}
	for _, tc := range allowedCases {
		res := gateReq(t, gate, cookie, tc.method, tc.path, "", origin)
		wantBody := "upstream"
		if tc.method == "HEAD" {
			wantBody = ""
		}
		if res.status != http.StatusOK || res.body != wantBody {
			t.Fatalf("allowed %s %s = %d %q, want 200 %q", tc.method, tc.path, res.status, res.body, wantBody)
		}
	}
	allowedCount := len(seen)

	deniedCases := []struct{ method, path string }{
		{"POST", "/api/auth/pairing-token"},
		{"GET", "/api/auth/pairing-token"},
		{"POST", "/api/auth/websocket-ticket"},
		{"POST", "/api/auth/websocket-ticket/media"},
		{"POST", "/api/auth/browser-session"},
		{"POST", "/api/auth/clients/revoke"},
		{"POST", "/api/auth/clients/revoke-others"},
		{"POST", "/api/auth/connect-devices/approve"},
		{"POST", "/api/auth/pairing-links/revoke"},
		{"POST", "/oauth/token"},
		{"GET", "/oauth/mcp/authorize"},
		{"POST", "/oauth/mcp/token"},
		{"GET", "/mcp"},
		{"POST", "/mcp"},
		{"GET", "/api/connect/link-state"},
		{"GET", "/api/t3-connect/health"},
		{"POST", "/api/guest/redeem"},
		{"GET", "/api/links/thread/x"},
		{"POST", "/api/hooks/a/b"},
		{"GET", "/api/device-hub/foo"},
		{"GET", "/api/unknown"},
		{"POST", "/api/auth/session"},
		{"GET", "/api/assets"},
		{"GET", "/api/assets/"},
		{"GET", "/api/attachments/upload/sig"},
		{"DELETE", "/api/projects"},
		{"GET", "/api/orchestration/threads/"},
		{"POST", "/api/orchestration/shell"},
	}
	for _, tc := range deniedCases {
		res := gateReq(t, gate, cookie, tc.method, tc.path, "", origin)
		if res.status != http.StatusNotFound || res.body != "not found\n" {
			t.Fatalf("denied %s %s = %d %q, want 404 not found", tc.method, tc.path, res.status, res.body)
		}
	}
	mu.Lock()
	got := len(seen)
	mu.Unlock()
	if got != allowedCount {
		t.Fatalf("denied paths reached upstream: %v", seen)
	}

	// Traversal tricks must never reach the origin.
	for _, p := range []string{
		"/api/auth/session/../pairing-token",
		"/api/auth/../auth/pairing-token",
		"/api/auth/%2e%2e/auth/pairing-token",
		"/api/assets/%2e%2e/%2e%2e/secret.txt",
	} {
		req, err := http.NewRequest("GET", gate.Origin()+p, nil)
		if err != nil {
			continue
		}
		req.AddCookie(cookie)
		resp, err := noRedirect().Do(req)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK || strings.Contains(string(b), "upstream") {
			t.Fatalf("traversal %s = %d %q, want denial", p, resp.StatusCode, string(b))
		}
	}
	mu.Lock()
	if len(seen) != allowedCount {
		t.Fatalf("traversal reached upstream: %v", seen)
	}
	mu.Unlock()
}

// ---------------------------------------------------------------------------
// credential stripping, no token leak

func TestCredentialStrippingAndNoTokenLeak(t *testing.T) {
	var mu sync.Mutex
	var gotAuth, gotCookie, gotDpop, gotQuery, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		gotCookie = r.Header.Get("Cookie")
		gotDpop = r.Header.Get("DPoP") + r.Header.Get("Dpop")
		gotQuery = r.URL.RawQuery
		gotBody = string(b)
		mu.Unlock()
		w.Header().Set("Set-Cookie", "t3_session=upstream-cookie; Path=/")
		w.Header().Set("X-Upstream", "ok")
		_, _ = io.WriteString(w, "upstream-ok")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	gate := newGate(t, engine, "", nil)
	cookie := login(t, gate)

	req, err := http.NewRequest("POST", gate.Origin()+"/api/projects/mutate?wsTicket=client-ticket&dpop=client-proof&keep=1", strings.NewReader(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	req.AddCookie(&http.Cookie{Name: "t3_session", Value: "evil-t3-cookie"})
	req.Header.Set("Authorization", "Bearer client-supplied-token")
	req.Header.Set("DPoP", "client-dpop-proof")
	req.Header.Set("Origin", gate.Origin())
	resp, err := noRedirect().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(bodyBytes) != "upstream-ok" {
		t.Fatalf("proxy response = %d %q", resp.StatusCode, string(bodyBytes))
	}
	if resp.Header.Get("Set-Cookie") != "" || len(resp.Header.Values("Set-Cookie")) != 0 {
		t.Fatalf("upstream Set-Cookie leaked: %v", resp.Header.Values("Set-Cookie"))
	}
	mu.Lock()
	if gotAuth != "Bearer t3-secret-token-1" {
		t.Fatalf("upstream Authorization = %q, want gate bearer token", gotAuth)
	}
	if gotCookie != "" {
		t.Fatalf("upstream Cookie = %q, want empty", gotCookie)
	}
	if gotDpop != "" {
		t.Fatalf("upstream DPoP = %q, want empty", gotDpop)
	}
	if gotQuery != "keep=1" {
		t.Fatalf("upstream query = %q, want keep=1 (wsTicket/dpop stripped)", gotQuery)
	}
	if gotBody != `{"x":1}` {
		t.Fatalf("upstream body = %q", gotBody)
	}
	mu.Unlock()

	token := "t3-secret-token-1"
	for _, leak := range []string{token, "client-supplied-token", "client-dpop-proof", "upstream-cookie"} {
		if strings.Contains(string(bodyBytes), leak) {
			t.Fatalf("response body leaked %q", leak)
		}
		for k, vals := range resp.Header {
			for _, v := range vals {
				if strings.Contains(v, leak) {
					t.Fatalf("response header %s leaked %q: %q", k, leak, v)
				}
			}
		}
	}
	// Static responses and config.js must not carry the T3 token either.
	for _, p := range []string{"/", "/fabrik/config.js", "/api/auth/pairing-token"} {
		res := gateReq(t, gate, cookie, "GET", p, "", nil)
		for _, leak := range []string{token, "client-supplied-token"} {
			if strings.Contains(res.body, leak) {
				t.Fatalf("%s leaked %q", p, leak)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// static serving, injection, traversal, symlinks, missing build

func TestStaticServingInjectionCacheAndTraversal(t *testing.T) {
	root := t.TempDir()
	writeTestWeb(t, root)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("TOPSECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	symlinked := false
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "escape.txt")); err == nil {
		symlinked = true
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape-dir")); err == nil {
		_ = symlinked
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "upstream")
	}))
	defer upstream.Close()
	gate := newGate(t, newFakeEngine(upstream.URL), root, nil)
	cookie := login(t, gate)

	index := gateReq(t, gate, cookie, "GET", "/", "", nil)
	if index.status != http.StatusOK {
		t.Fatalf("GET / = %d %q", index.status, index.body)
	}
	if strings.Count(index.body, ConfigScriptTag) != 1 {
		t.Fatalf("injected tag count = %d", strings.Count(index.body, ConfigScriptTag))
	}
	if !strings.Contains(index.body, "<head>"+ConfigScriptTag) {
		t.Fatalf("tag is not the first element in <head>: %s", index.body[:120])
	}
	wantCSP := "frame-ancestors " + testParentOrigin
	if got := index.header.Get("Content-Security-Policy"); got != wantCSP {
		t.Fatalf("CSP = %q, want %q", got, wantCSP)
	}
	if got := index.header.Get("X-Frame-Options"); got != "" {
		t.Fatalf("X-Frame-Options = %q, want absent", got)
	}
	if got := index.header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("index Cache-Control = %q, want no-cache", got)
	}
	if got := index.header.Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("index Content-Type = %q", got)
	}

	spa := gateReq(t, gate, cookie, "GET", "/threads/abc/def", "", nil)
	if spa.status != http.StatusOK || !strings.Contains(spa.body, ConfigScriptTag) {
		t.Fatalf("SPA fallback = %d", spa.status)
	}

	asset := gateReq(t, gate, cookie, "GET", "/assets/app-abc12345.js", "", nil)
	if asset.status != http.StatusOK || asset.body != "console.log('ok');\n" {
		t.Fatalf("asset = %d %q", asset.status, asset.body)
	}
	if got := asset.header.Get("Content-Type"); got != "text/javascript; charset=utf-8" {
		t.Fatalf("asset Content-Type = %q", got)
	}
	if got := asset.header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("asset Cache-Control = %q", got)
	}
	if strings.Contains(asset.body, ConfigScriptTag) {
		t.Fatal("tag injected into JS asset")
	}

	if res := gateReq(t, gate, cookie, "GET", "/assets/missing.js", "", nil); res.status != http.StatusNotFound {
		t.Fatalf("missing asset = %d, want 404", res.status)
	} else if strings.Contains(res.body, ConfigScriptTag) {
		t.Fatal("missing asset fell back to index.html")
	}
	if res := gateReq(t, gate, cookie, "GET", "/.well-known/apple-app-site-association.json", "", nil); res.status != http.StatusOK {
		t.Fatalf("well-known static = %d", res.status)
	}
	if res := gateReq(t, gate, cookie, "GET", "/.well-known/missing.json", "", nil); res.status != http.StatusNotFound {
		t.Fatalf("missing well-known = %d, want 404", res.status)
	}

	fav := gateReq(t, gate, cookie, "GET", "/favicon.ico", "", nil)
	if fav.status != http.StatusOK || fav.header.Get("Content-Type") != "image/x-icon" {
		t.Fatalf("favicon = %d %q", fav.status, fav.header.Get("Content-Type"))
	}
	mani := gateReq(t, gate, cookie, "GET", "/manifest.webmanifest", "", nil)
	if mani.status != http.StatusOK || mani.header.Get("Content-Type") != "application/manifest+json; charset=utf-8" {
		t.Fatalf("manifest = %d %q", mani.status, mani.header.Get("Content-Type"))
	}

	head := gateReq(t, gate, cookie, "HEAD", "/", "", nil)
	if head.status != http.StatusOK || head.body != "" {
		t.Fatalf("HEAD / = %d body %q", head.status, head.body)
	}
	if head.header.Get("Content-Length") != fmt.Sprint(len(index.body)) {
		t.Fatalf("HEAD Content-Length = %q, want %d", head.header.Get("Content-Length"), len(index.body))
	}

	for _, p := range []string{"/../secret.txt", "/%2e%2e/secret.txt", "/assets/%2e%2e/%2e%2e/secret.txt", "/..%5csecret.txt"} {
		req, err := http.NewRequest("GET", gate.Origin()+p, nil)
		if err != nil {
			continue
		}
		req.AddCookie(cookie)
		resp, err := noRedirect().Do(req)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK || strings.Contains(string(b), "TOPSECRET") {
			t.Fatalf("traversal %s = %d %q", p, resp.StatusCode, string(b))
		}
	}
	if symlinked {
		for _, p := range []string{"/escape.txt", "/escape-dir/secret.txt"} {
			res := gateReq(t, gate, cookie, "GET", p, "", nil)
			if res.status == http.StatusOK || strings.Contains(res.body, "TOPSECRET") {
				t.Fatalf("symlink escape %s = %d", p, res.status)
			}
		}
	}

	cfg := gateReq(t, gate, cookie, "GET", "/fabrik/config.js", "", nil)
	wantConfig := `window.__T3_FABRIK_MODE__ = { v: 1, parentOrigins: ["` + testParentOrigin + `"] };` + "\n"
	if cfg.status != http.StatusOK || cfg.body != wantConfig {
		t.Fatalf("config.js = %d %q, want %q", cfg.status, cfg.body, wantConfig)
	}
	if cfg.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("config.js Cache-Control = %q", cfg.header.Get("Cache-Control"))
	}
}

func TestMissingWebBuildGivesClearStatusNotCrash(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "upstream")
	}))
	defer upstream.Close()

	missing := filepath.Join(t.TempDir(), "nope")
	gate := newGate(t, newFakeEngine(upstream.URL), missing, nil)
	cookie := login(t, gate)
	res := gateReq(t, gate, cookie, "GET", "/", "", nil)
	if res.status != http.StatusServiceUnavailable || !strings.Contains(res.body, "not found") {
		t.Fatalf("missing web dir = %d %q", res.status, res.body)
	}
	if got := res.header.Get("Content-Security-Policy"); got != "frame-ancestors "+testParentOrigin {
		t.Fatalf("error CSP = %q", got)
	}

	empty := t.TempDir()
	gate2 := newGate(t, newFakeEngine(upstream.URL), empty, nil)
	cookie2 := login(t, gate2)
	res2 := gateReq(t, gate2, cookie2, "GET", "/threads/x", "", nil)
	if res2.status != http.StatusServiceUnavailable || !strings.Contains(res2.body, "index.html") {
		t.Fatalf("missing index = %d %q", res2.status, res2.body)
	}
}

// ---------------------------------------------------------------------------
// two gates in one browser (cookies are not separated by port)

func TestTwoGatesWithBothCookiesInOneBrowser(t *testing.T) {
	embedUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "embed-ok")
	}))
	defer embedUpstream.Close()
	hdr, tok, err := embedserver.NewInnerCredentials()
	if err != nil {
		t.Fatal(err)
	}
	embedGate, err := embedserver.New(embedserver.Options{
		Dir:         t.TempDir(),
		Upstream:    strings.TrimPrefix(embedUpstream.URL, "http://"),
		InnerHeader: hdr,
		InnerToken:  tok,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := embedGate.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = embedGate.Shutdown(ctx)
	})

	chatUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "chat-ok")
	}))
	defer chatUpstream.Close()
	chatGate := newGate(t, newFakeEngine(chatUpstream.URL), "", nil)
	if SessionCookieName == "fabrik_embed_session" {
		t.Fatal("chat gate cookie name must differ from the embed gate cookie")
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	for _, u := range []string{embedGate.LoginURL(), chatGate.LoginURL()} {
		resp, err := client.Get(u)
		if err != nil {
			t.Fatalf("login %s: %v", u, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login follow %s = %d", u, resp.StatusCode)
		}
	}

	embedURL, _ := url.Parse(embedGate.Origin())
	chatURL, _ := url.Parse(chatGate.Origin())
	embedCookies := jar.Cookies(embedURL)
	chatCookies := jar.Cookies(chatURL)
	byName := make(map[string]string)
	for _, c := range append(append([]*http.Cookie(nil), embedCookies...), chatCookies...) {
		byName[c.Name] = c.Value
	}
	if len(byName) != 2 {
		t.Fatalf("jar cookies embed=%v chat=%v, want two distinct cookie names", embedCookies, chatCookies)
	}
	if byName["fabrik_embed_session"] == "" || byName[SessionCookieName] == "" {
		t.Fatalf("missing gate cookie in jar: %v", byName)
	}
	if byName["fabrik_embed_session"] == byName[SessionCookieName] {
		t.Fatal("both gates share a cookie value")
	}

	// Same jar serves both gates: each gate reads only its own cookie.
	resp, err := client.Get(embedGate.Origin() + "/")
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(b1) != "embed-ok" {
		t.Fatalf("embed gate with both cookies = %d %q", resp.StatusCode, string(b1))
	}
	resp2, err := client.Get(chatGate.Origin() + "/api/projects")
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || string(b2) != "chat-ok" {
		t.Fatalf("chat gate with both cookies = %d %q", resp2.StatusCode, string(b2))
	}
}

// ---------------------------------------------------------------------------
// host/origin/session policy

func TestGateHostOriginSessionPolicy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "upstream")
	}))
	defer upstream.Close()
	gate := newGate(t, newFakeEngine(upstream.URL), "", nil)

	for _, p := range []string{"/", "/fabrik/config.js", "/api/projects"} {
		if res := gateReq(t, gate, nil, "GET", p, "", nil); res.status != http.StatusUnauthorized {
			t.Fatalf("no session GET %s = %d, want 401", p, res.status)
		}
	}
	wrong := gateReq(t, gate, nil, "GET", "/chat/login?token=wrong", "", nil)
	if wrong.status != http.StatusUnauthorized {
		t.Fatalf("wrong login token = %d, want 401", wrong.status)
	}
	if wrong.header.Get("Set-Cookie") != "" {
		t.Fatal("wrong login set a cookie")
	}
	badNext := gateReq(t, gate, nil, "GET", "/chat/login?token="+url.QueryEscape(gate.core.Secret())+"&next=%2F%2Fevil.example", "", nil)
	if badNext.status != http.StatusBadRequest {
		t.Fatalf("bad next = %d, want 400", badNext.status)
	}

	resp, err := noRedirect().Get(gate.LoginURL())
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == SessionCookieName {
			cookie = c
		}
	}
	resp.Body.Close()
	if cookie == nil {
		t.Fatal("login set no cookie")
	}
	if cookie.Value == "" || cookie.Value == gate.core.Secret() {
		t.Fatal("cookie must be a random session id, not the secret")
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteNoneMode || !cookie.Partitioned || cookie.Path != "/" {
		t.Fatalf("cookie attrs wrong: %+v", cookie)
	}

	// Wrong Host is rejected even with a valid cookie.
	req, _ := http.NewRequest("GET", gate.Origin()+"/", nil)
	req.Host = "evil.example:" + fmt.Sprint(gate.Port())
	req.AddCookie(cookie)
	r2, err := noRedirect().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong Host = %d, want 403", r2.StatusCode)
	}
	// Other 127.0.0.1 port in Host is rejected too.
	req, _ = http.NewRequest("GET", gate.Origin()+"/", nil)
	req.Host = fmt.Sprintf("127.0.0.1:%d", gate.Port()+1)
	req.AddCookie(cookie)
	r3, err := noRedirect().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r3.Body.Close()
	if r3.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong Host port = %d, want 403", r3.StatusCode)
	}

	// Unsafe methods need Origin == gate origin (or no browser cross-site).
	post := func(headers map[string]string) int {
		return gateReq(t, gate, cookie, "POST", "/api/projects/mutate", "{}", headers).status
	}
	if code := post(map[string]string{"Origin": "http://evil.example"}); code != http.StatusForbidden {
		t.Fatalf("foreign Origin POST = %d, want 403", code)
	}
	if code := post(map[string]string{"Origin": "https://" + strings.TrimPrefix(gate.Origin(), "http://")}); code != http.StatusForbidden {
		t.Fatalf("https Origin POST = %d, want 403", code)
	}
	if code := post(map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
		t.Fatalf("cross-site POST = %d, want 403", code)
	}
	if code := post(nil); code != http.StatusOK {
		t.Fatalf("non-browser POST = %d, want 200", code)
	}
	if code := post(map[string]string{"Origin": gate.Origin()}); code != http.StatusOK {
		t.Fatalf("same-origin POST = %d, want 200", code)
	}
}

// ---------------------------------------------------------------------------
// token lifecycle and scope proof

func TestScopesLabelAndExcludedPrivileges(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	gate := newGate(t, engine, "", nil)
	cookie := login(t, gate)
	if res := gateReq(t, gate, cookie, "GET", "/api/projects", "", nil); res.status != http.StatusOK {
		t.Fatalf("request = %d", res.status)
	}
	engine.mu.Lock()
	scopes := append([]string(nil), engine.lastScopes...)
	label, subject, ttl := engine.lastLabel, engine.lastSubject, engine.lastTTL
	engine.mu.Unlock()
	forbidden := map[string]bool{"access:write": true, "relay:write": true, "relay:configure": true, "environment:maintain": true}
	for _, s := range scopes {
		if forbidden[s] {
			t.Fatalf("chat token scope %q must be excluded", s)
		}
	}
	if strings.Join(scopes, ",") != strings.Join(ChatScopes, ",") {
		t.Fatalf("chat token scopes = %v, want exact ChatScopes %v", scopes, ChatScopes)
	}
	for _, want := range []string{"orchestration:read", "orchestration:operate", "filesystem:read", "preview:operate"} {
		if !containsStr(scopes, want) {
			t.Fatalf("chat token missing scope %q (%v)", want, scopes)
		}
	}
	if label != "fabrik-chat" || subject != "fabrik-host" || ttl != "1h" {
		t.Fatalf("token label/subject/ttl = %q %q %q", label, subject, ttl)
	}
	if SecretFile == embedserver.SecretFile || PortFile == embedserver.PortFile {
		t.Fatalf("chat gate must use its own secret/port files: %s %s", SecretFile, PortFile)
	}
}

func TestTokenRenewedProactivelyBeforeExpiry(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	engine.tokenTTL = 300 * time.Millisecond
	gate := newGate(t, engine, "", func(o *Options) {
		o.TokenTTL = 300 * time.Millisecond
		o.TokenRenewBefore = 150 * time.Millisecond
		o.RenewInterval = 15 * time.Millisecond
	})
	cookie := login(t, gate)
	if res := gateReq(t, gate, cookie, "GET", "/api/projects", "", nil); res.status != http.StatusOK {
		t.Fatalf("first request = %d", res.status)
	}
	firstCalls := engine.calls()
	deadline := time.Now().Add(2 * time.Second)
	for engine.calls() <= firstCalls && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if engine.calls() <= firstCalls {
		t.Fatalf("token was not renewed before expiry (issue calls stayed %d)", firstCalls)
	}
	engine.mu.Lock()
	tokens := append([]string(nil), engine.issuedTokens...)
	engine.mu.Unlock()
	if len(tokens) < 2 || tokens[0] == tokens[len(tokens)-1] {
		t.Fatalf("expected a fresh token, got %v", tokens)
	}
	if res := gateReq(t, gate, cookie, "GET", "/api/projects", "", nil); res.status != http.StatusOK {
		t.Fatalf("request after renewal = %d", res.status)
	}
}

func TestTokenRenewedAfter401WithoutUserAction(t *testing.T) {
	var mu sync.Mutex
	var seenAuth []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		mu.Lock()
		seenAuth = append(seenAuth, auth)
		mu.Unlock()
		if auth == "Bearer t3-secret-token-1" {
			http.Error(w, "expired", http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, "ok-after-renewal")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	gate := newGate(t, engine, "", nil)
	cookie := login(t, gate)
	res := gateReq(t, gate, cookie, "GET", "/api/projects", "", nil)
	if res.status != http.StatusOK || res.body != "ok-after-renewal" {
		t.Fatalf("401 retry = %d %q", res.status, res.body)
	}
	if engine.calls() != 2 {
		t.Fatalf("issue calls = %d, want 2", engine.calls())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seenAuth) != 2 || seenAuth[0] != "Bearer t3-secret-token-1" || seenAuth[1] != "Bearer t3-secret-token-2" {
		t.Fatalf("upstream auth sequence = %v", seenAuth)
	}
	if strings.Contains(res.body, "t3-secret-token") {
		t.Fatal("response leaked T3 token")
	}
}

// ---------------------------------------------------------------------------
// T3 restart on another port

func TestFollowsT3RestartOnAnotherPort(t *testing.T) {
	upstream1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "one")
	}))
	upstream2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "two")
	}))
	defer upstream2.Close()
	engine := newFakeEngine(upstream1.URL)
	gate := newGate(t, engine, "", nil)
	cookie := login(t, gate)
	originBefore := gate.Origin()

	if res := gateReq(t, gate, cookie, "GET", "/api/projects", "", nil); res.status != http.StatusOK || res.body != "one" {
		t.Fatalf("before restart = %d %q", res.status, res.body)
	}
	engine.setEndpoint(upstream2.URL)
	if res := gateReq(t, gate, cookie, "GET", "/api/projects", "", nil); res.status != http.StatusOK || res.body != "two" {
		t.Fatalf("after restart = %d %q", res.status, res.body)
	}

	// Stale endpoint: current endpoint is the closed first server, EnsureRunning
	// resolves the restarted server. The proxy must retry on the new port.
	upstream1.Close()
	engine.mu.Lock()
	engine.endpoint = t3engine.Endpoint{Origin: upstream1.URL}
	engine.ensureTarget = t3engine.Endpoint{Origin: upstream2.URL}
	engine.mu.Unlock()
	if res := gateReq(t, gate, cookie, "GET", "/api/projects", "", nil); res.status != http.StatusOK || res.body != "two" {
		t.Fatalf("stale endpoint retry = %d %q", res.status, res.body)
	}
	if gate.Origin() != originBefore {
		t.Fatalf("gate origin changed: %s -> %s", originBefore, gate.Origin())
	}
}

// ---------------------------------------------------------------------------
// WebSocket auth, origin and upstream token

func TestWebSocketAuthOriginAndProxy(t *testing.T) {
	var mu sync.Mutex
	var upAuth, upCookie, upQuery, upOrigin string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		upAuth = r.Header.Get("Authorization")
		upCookie = r.Header.Get("Cookie")
		upQuery = r.URL.RawQuery
		upOrigin = r.Header.Get("Origin")
		mu.Unlock()
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		typ, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		_ = conn.Write(r.Context(), typ, append([]byte("up:"), data...))
		_ = conn.Close(websocket.StatusNormalClosure, "done")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	gate := newGate(t, engine, "", nil)
	cookie := login(t, gate)
	wsURL := strings.Replace(gate.Origin(), "http://", "ws://", 1) + "/ws?orchestrationProtocol=2&frameParts=1&wsTicket=client-ticket&dpop=client-proof&keep=1"

	dialWS := func(headers http.Header) (*websocket.Conn, *http.Response, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: headers})
	}

	if _, resp, err := dialWS(nil); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("WS without session = %v status %v, want 401", err, resp)
	}
	h := http.Header{}
	h.Set("Cookie", SessionCookieName+"="+cookie.Value)
	if _, resp, err := dialWS(h); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("WS without Origin = %v status %v, want 403", err, resp)
	}
	h.Set("Origin", "http://evil.example")
	if _, resp, err := dialWS(h); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("WS foreign Origin = %v status %v, want 403", err, resp)
	}

	h.Set("Origin", gate.Origin())
	h.Set("Authorization", "Bearer client-token")
	h.Set("DPoP", "client-proof")
	h.Set("dpop", "client-proof")
	conn, resp, err := dialWS(h)
	if err != nil {
		t.Fatalf("WS with session+origin: %v (resp %v)", err, resp)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "up:hi" {
		t.Fatalf("WS echo = %q, want up:hi", data)
	}
	mu.Lock()
	defer mu.Unlock()
	if upAuth != "Bearer t3-secret-token-1" {
		t.Fatalf("upstream WS Authorization = %q", upAuth)
	}
	if upCookie != "" {
		t.Fatalf("upstream WS Cookie = %q", upCookie)
	}
	if upQuery != "keep=1&orchestrationProtocol=2&frameParts=1" && upQuery != "frameParts=1&keep=1&orchestrationProtocol=2" && strings.Contains(upQuery, "wsTicket") || strings.Contains(upQuery, "dpop") {
		t.Fatalf("upstream WS query = %q, wsTicket/dpop not stripped", upQuery)
	}
	if !strings.Contains(upQuery, "keep=1") || !strings.Contains(upQuery, "orchestrationProtocol=2") {
		t.Fatalf("upstream WS query lost parameters: %q", upQuery)
	}
	if upOrigin != gate.Origin() {
		t.Fatalf("upstream WS Origin = %q, want gate origin", upOrigin)
	}

	// WebSocket upgrade to a denied path is 404 and never dials upstream.
	deniedURL := strings.Replace(gate.Origin(), "http://", "ws://", 1) + "/api/auth/pairing-token"
	hd := http.Header{}
	hd.Set("Cookie", SessionCookieName+"="+cookie.Value)
	hd.Set("Origin", gate.Origin())
	dctx, dcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dcancel()
	if _, resp, err := websocket.Dial(dctx, deniedURL, &websocket.DialOptions{HTTPHeader: hd}); err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("WS to denied path = %v status %v, want 404", err, resp)
	}
}

func TestWebSocket401RenewsToken(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		mu.Lock()
		seen = append(seen, auth)
		mu.Unlock()
		if auth == "Bearer t3-secret-token-1" {
			http.Error(w, "expired", http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		typ, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		_ = conn.Write(r.Context(), typ, data)
		_ = conn.Close(websocket.StatusNormalClosure, "done")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	gate := newGate(t, engine, "", nil)
	cookie := login(t, gate)
	wsURL := strings.Replace(gate.Origin(), "http://", "ws://", 1) + "/ws"
	headers := http.Header{}
	headers.Set("Cookie", SessionCookieName+"="+cookie.Value)
	headers.Set("Origin", gate.Origin())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: headers})
	if err != nil {
		t.Fatalf("WS after 401 renewal: %v", err)
	}
	defer conn.CloseNow()
	if err := conn.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "ping" {
		t.Fatalf("echo = %q", data)
	}
	if engine.calls() != 2 {
		t.Fatalf("issue calls = %d, want 2", engine.calls())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[1] != "Bearer t3-secret-token-2" {
		t.Fatalf("upstream WS auth sequence = %v", seen)
	}
}

// ---------------------------------------------------------------------------
// status diagnosis and version detection

func TestDiagnoseStatesAndVersionReading(t *testing.T) {
	web := t.TempDir()
	if err := os.MkdirAll(filepath.Join(web, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	index := `<!doctype html><html><head><script type="module" crossorigin src="/assets/index-abc.js"></script></head><body></body></html>`
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	chunk := "var e={APP_VERSION:`0.9.9`,BASE_URL:`/`,DEV:!1,MODE:`production`};"
	if err := os.WriteFile(filepath.Join(web, "assets", "index-abc.js"), []byte(chunk), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DetectWebVersion(web); got != "0.9.9" {
		t.Fatalf("DetectWebVersion = %q, want 0.9.9", got)
	}

	engine := newFakeEngine("http://127.0.0.1:1")
	versionCache.mu.Lock()
	versionCache.m = make(map[string]versionCacheEntry)
	versionCache.mu.Unlock()

	if st := Diagnose(engine, ""); st.State != StateNoWebBuild || st.Message == "" {
		t.Fatalf("no web dir status = %+v", st)
	}
	if st := Diagnose(engine, filepath.Join(t.TempDir(), "missing")); st.State != StateNoWebBuild {
		t.Fatalf("missing web dir status = %+v", st)
	}
	empty := t.TempDir()
	if st := Diagnose(engine, empty); st.State != StateNoWebBuild {
		t.Fatalf("missing index status = %+v", st)
	}
	if st := Diagnose(engine, web); st.State != StateVersionMismatch || st.WebVersion != "0.9.9" || st.T3Version != "0.1.17" || st.Message == "" {
		t.Fatalf("version mismatch status = %+v", st)
	}

	engine.setStatus(t3engine.EngineStatus{State: t3engine.StateNotInstalled})
	if st := Diagnose(engine, web); st.State != StateT3NotInstalled {
		t.Fatalf("not installed status = %+v", st)
	}
	engine.setStatus(t3engine.EngineStatus{State: t3engine.StateStopped})
	if st := Diagnose(engine, web); st.State != StateT3Stopped {
		t.Fatalf("stopped status = %+v", st)
	}
	engine.setStatus(t3engine.EngineStatus{State: t3engine.StateError, LastError: "boom"})
	if st := Diagnose(engine, web); st.State != StateError || st.Message != "boom" {
		t.Fatalf("error status = %+v", st)
	}
	engine.setStatus(t3engine.EngineStatus{State: t3engine.StateRunning, Version: "0.9.9"})
	if st := Diagnose(engine, web); st.State != StateReady || st.T3Version != "0.9.9" || st.WebVersion != "0.9.9" {
		t.Fatalf("ready status = %+v", st)
	}
}

func TestWindowOriginsCoverWailsPlatforms(t *testing.T) {
	prod := WindowOrigins(false, "http://localhost:9245")
	wantProd := []string{"http://wails.localhost", "wails://localhost"}
	if strings.Join(prod, ",") != strings.Join(wantProd, ",") {
		t.Fatalf("production origins = %v, want %v", prod, wantProd)
	}
	dev := WindowOrigins(true, "http://localhost:9245")
	joined := strings.Join(dev, ",")
	for _, want := range []string{"http://wails.localhost", "wails://localhost", "http://wails.localhost:9245", "wails://localhost:9245", "http://localhost:9245"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("dev origins %v missing %q", dev, want)
		}
	}
	if strings.Contains(joined, "wails.localhost:9246") {
		t.Fatalf("dev origins contain unexpected port: %v", dev)
	}
	if _, err := NormalizeOrigins([]string{"http://evil.example/path"}); err == nil {
		t.Fatal("origin with a path accepted")
	}
	if _, err := NormalizeOrigins([]string{"http://evil.example; script-src *"}); err == nil {
		t.Fatal("origin with injection accepted")
	}
}

func TestFrameConfigRoutingErrors(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	engine := newFakeEngine(upstream.URL)
	gate := newGate(t, engine, "", nil)
	// Login path itself needs no session.
	resp, err := noRedirect().Get(gate.LoginURL())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login = %d", resp.StatusCode)
	}
	if strings.Contains(resp.Header.Get("Location"), "token=") {
		t.Fatalf("login Location leaked token: %q", resp.Header.Get("Location"))
	}
	if strings.Contains(resp.Header.Get("Location"), "t3-secret-token") {
		t.Fatal("login Location leaked T3 token")
	}

	// Prepare starts T3, issues the chat token and keeps the frame URL secret.
	if err := gate.Prepare(context.Background()); err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if engine.ensureCalls == 0 {
		t.Fatal("Prepare did not ensure T3 is running")
	}
	if engine.calls() == 0 {
		t.Fatal("Prepare did not issue the chat token")
	}
	frameURL := gate.LoginURL()
	u, err := url.Parse(frameURL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "http" || u.Host != strings.TrimPrefix(gate.Origin(), "http://") || u.Path != LoginPath {
		t.Fatalf("frame URL shape = %q", frameURL)
	}
	if u.Query().Get("token") != gate.core.Secret() {
		t.Fatal("frame URL does not carry the gate secret")
	}
	if strings.Contains(frameURL, "t3-secret-token") {
		t.Fatal("frame URL contains the T3 token")
	}
}

// marshal helper to keep JSON imports honest in case future tests need it.
var _ = json.Marshal

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
