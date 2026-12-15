package flowtrigger

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type WebhookSpec struct {
	WorkflowID   string
	WorkflowSlug string
	NodeID       string
	RepoPath     string
	Path         string
	Secret       string
	Methods      []string
}

type webhookServer struct {
	ln     net.Listener
	srv    *http.Server
	mgr    *Manager
	token  string
	routes []WebhookSpec
	port   int
	mu     sync.RWMutex
}

func newWebhookServer(ctx context.Context, mgr *Manager, port int, token string) (*webhookServer, error) {
	lc := net.ListenConfig{}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close() //nolint:errcheck // listener is unusable; close error is irrelevant.
		return nil, errors.New("fabrik flowtrigger: unexpected non-TCP listener address")
	}
	ws := &webhookServer{
		ln:    ln,
		token: token,
		port:  tcpAddr.Port,
		mgr:   mgr,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/hooks/", ws.handleWebhook)
	mux.HandleFunc("/internal/health", ws.handleHealth)
	mux.HandleFunc("/internal/git-hook", ws.handleInternalGitHook)
	mux.HandleFunc("/internal/event", ws.handleInternalEvent)

	ws.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = ws.srv.Serve(ln) //nolint:errcheck // Serve returns on Shutdown; shutdown errors surface via close.
	}()
	return ws, nil
}

func (ws *webhookServer) setRoutes(specs []WebhookSpec) {
	ws.mu.Lock()
	ws.routes = append([]WebhookSpec(nil), specs...)
	ws.mu.Unlock()
}

func (ws *webhookServer) close() {
	if ws == nil || ws.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = ws.srv.Shutdown(ctx) //nolint:errcheck // best-effort shutdown during Stop cleanup.
}

func (ws *webhookServer) authorizedInternal(r *http.Request) bool {
	got := strings.TrimSpace(r.Header.Get("X-Fabrik-Flow-Token"))
	return got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(ws.token)) == 1
}

func (ws *webhookServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !ws.authorizedInternal(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "port": ws.port})
}

type internalGitHookReq struct {
	RepoPath string   `json:"repo_path"`
	Event    string   `json:"event"`
	Args     []string `json:"args"`
}

func (ws *webhookServer) handleInternalGitHook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !ws.authorizedInternal(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req internalGitHookReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	res, err := ws.mgr.DispatchGitHook(r.Context(), req.RepoPath, req.Event, req.Args, false)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (ws *webhookServer) handleInternalEvent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !ws.authorizedInternal(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var ev FabrikEvent
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&ev); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if err := ws.mgr.DispatchFabrikEvent(r.Context(), ev); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
}

func normalizeWebhookPath(raw, slug string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		p = slug
	}
	p = strings.TrimPrefix(p, "/hooks/")
	p = strings.TrimPrefix(p, "/")
	return "/hooks/" + p
}

func (ws *webhookServer) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if !isSafeLocalWebhookRequest(r) {
		http.Error(w, "unsafe webhook request", http.StatusForbidden)
		return
	}
	reqPath := r.URL.Path
	ws.mu.RLock()
	routes := append([]WebhookSpec(nil), ws.routes...)
	ws.mu.RUnlock()

	var matched []WebhookSpec
	for _, rt := range routes {
		if normalizeWebhookPath(rt.Path, rt.WorkflowSlug) == reqPath {
			matched = append(matched, rt)
		}
	}
	if len(matched) == 0 {
		http.Error(w, "webhook route not found", http.StatusNotFound)
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	var payloadObj any
	if len(strings.TrimSpace(string(rawBody))) > 0 {
		if jerr := json.Unmarshal(rawBody, &payloadObj); jerr != nil {
			payloadObj = string(rawBody)
		}
	}

	type runItem struct {
		WorkflowSlug string `json:"workflow_slug"`
		RunID        string `json:"run_id"`
	}
	var runs []runItem
	methodAllowed := false
	authOK := false

	for _, rt := range matched {
		if !webhookMethodAllowed(rt.Methods, r.Method) {
			continue
		}
		methodAllowed = true
		if !verifyWebhookSecret(rt.Secret, r, rawBody) {
			ws.mgr.recordAudit(r.Context(), rt.WorkflowID, rt.WorkflowSlug, rt.RepoPath,
				"trigger.webhook_event", reqPath, "rejected", "invalid webhook signature or token", "", nil)
			continue
		}
		authOK = true
		trigPayload := map[string]any{
			"path":    reqPath,
			"method":  r.Method,
			"payload": payloadObj,
		}
		runID, runErr := ws.mgr.fireSpec(r.Context(), TriggerLaunchRequest{
			WorkflowID:     rt.WorkflowID,
			WorkflowSlug:   rt.WorkflowSlug,
			NodeID:         rt.NodeID,
			RepoPath:       rt.RepoPath,
			TriggerKind:    "trigger.webhook_event",
			TriggerRef:     reqPath,
			TriggerPayload: trigPayload,
		}, reqPath)
		if runErr == nil && runID != "" {
			runs = append(runs, runItem{WorkflowSlug: rt.WorkflowSlug, RunID: runID})
		}
	}

	if !methodAllowed {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !authOK {
		http.Error(w, "invalid webhook secret", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "runs": runs})
}

// isSafeLocalWebhookRequest rejects DNS-rebinding Host headers, cross-site
// browser requests, non-http(s) Origins, and browser-originated non-JSON
// payloads, so a web page cannot CSRF-trigger unsigned loopback webhooks via
// HTML forms, multipart forms, or text/plain no-cors fetches. Local CLI and
// curl requests without browser metadata keep working.
func isSafeLocalWebhookRequest(r *http.Request) bool {
	if !isLoopbackWebhookHost(r.Host) {
		return false
	}
	mediaType := ""
	if raw := strings.TrimSpace(r.Header.Get("Content-Type")); raw != "" {
		if mt, _, err := mime.ParseMediaType(raw); err == nil {
			mediaType = strings.ToLower(mt)
		}
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" ||
			(!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) ||
			!strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	browserOriginated := origin != "" || strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")) != ""
	if (browserOriginated || mediaType == "text/plain" || mediaType == "multipart/form-data") &&
		mediaType != "application/json" {
		return false
	}
	return true
}

func isLoopbackWebhookHost(hostport string) bool {
	host := strings.TrimSpace(hostport)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func webhookMethodAllowed(methods []string, method string) bool {
	if len(methods) == 0 {
		return strings.EqualFold(method, http.MethodPost)
	}
	for _, m := range methods {
		if strings.EqualFold(strings.TrimSpace(m), method) {
			return true
		}
	}
	return false
}

func verifyWebhookSecret(secret string, r *http.Request, body []byte) bool {
	sec := strings.TrimSpace(secret)
	if sec == "" {
		return true
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			tok := strings.TrimSpace(auth[7:])
			if subtle.ConstantTimeCompare([]byte(tok), []byte(sec)) == 1 {
				return true
			}
		}
	}
	sig := strings.TrimSpace(r.Header.Get("X-Hub-Signature-256"))
	if strings.HasPrefix(sig, "sha256=") {
		mac := hmac.New(sha256.New, []byte(sec))
		_, _ = mac.Write(body)
		expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) == 1 {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) //nolint:errcheck // headers already written; encode failure cannot be reported.
}
