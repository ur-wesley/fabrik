//go:build chatlive && !server && !headless

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/chatgate"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// TestChatGateLiveProof drives an isolated T3 server + the real chat gate +
// headless Chrome. It is opt-in via `-tags chatlive`, uses only isolated
// directories under .spike/chat/gateproof and never touches the user's T3.
func TestChatGateLiveProof(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(filepath.Join(cwd, ".."))
	if err != nil {
		t.Fatal(err)
	}
	webDir := filepath.Join(root, ".spike", "chat", "web")
	if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
		t.Fatalf("web build missing at %s: %v", webDir, err)
	}
	node := filepath.Join(root, ".spike", "chat", "localappdata", "mise", "installs", "node", "26.15.1", "node.exe")
	if _, err := os.Stat(node); err != nil {
		t.Fatalf("isolated node missing at %s: %v", node, err)
	}
	t3bin := "C:/arbeit/t3code-fabrik/apps/server/src/bin.ts"
	if _, err := os.Stat(t3bin); err != nil {
		t.Fatalf("T3 source binary missing: %v", err)
	}
	gateproofDir := filepath.Join(root, ".spike", "chat", "gateproof")
	runDir := filepath.Join(gateproofDir, "run-"+fmt.Sprint(time.Now().Unix()))
	shotDir := filepath.Join(runDir, "shots")
	homeDir := filepath.Join(runDir, "home")
	appdata := filepath.Join(runDir, "appdata")
	localappdata := filepath.Join(runDir, "localappdata")
	t3home := filepath.Join(runDir, "t3home")
	for _, d := range []string{runDir, shotDir, homeDir, appdata, localappdata, t3home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("run dir: %s", runDir)

	// Seed the isolated T3 home with the free devReplay ACP agent (the source
	// server seeds it only with --dev-url, which t3engine does not pass).
	userdata := filepath.Join(t3home, "userdata")
	if err := os.MkdirAll(userdata, 0o755); err != nil {
		t.Fatal(err)
	}
	devReplayAgent := "C:/arbeit/t3code-fabrik/apps/server/scripts/dev-replay-agent.ts"
	if _, err := os.Stat(devReplayAgent); err != nil {
		t.Fatalf("dev replay agent missing: %v", err)
	}
	seedSettings, _ := json.MarshalIndent(map[string]any{
		"providerDisplayNamesMigrated": true,
		"providerInstances": map[string]any{
			"devReplay": map[string]any{
				"driver":      "acpRegistry",
				"displayName": "Replay (dev)",
				"config": map[string]any{
					"source":      "local",
					"commandPath": node,
					"commandArgs": []string{devReplayAgent},
				},
			},
		},
	}, "", "  ")
	if err := os.WriteFile(filepath.Join(userdata, "settings.json"), seedSettings, 0o644); err != nil {
		t.Fatal(err)
	}

	// Build the tiny wrapper that makes the T3 source CLI/server look like a t3 binary.
	wrapper := filepath.Join(runDir, "t3wrap.exe")
	build := exec.Command("go", "build", "-o", wrapper, "t3wrap.go")
	build.Dir = gateproofDir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build t3wrap: %v\n%s", err, out)
	}

	// Chrome's crashpad needs the real OS profile env, not the isolated T3 one.
	chromeEnv := make([]string, 0, 8)
	for _, k := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		chromeEnv = append(chromeEnv, "CHROME_"+k+"="+os.Getenv(k))
	}
	// Isolated env for T3, its CLI and any child processes.
	for k, v := range map[string]string{
		"HOME":          homeDir,
		"USERPROFILE":   homeDir,
		"APPDATA":       appdata,
		"LOCALAPPDATA":  localappdata,
		"T3CODE_HOME":   t3home,
		"T3WRAP_NODE":   node,
		"T3WRAP_BIN":    t3bin,
		"FABRIK_T3_BIN": wrapper,
	} {
		t.Setenv(k, v)
	}

	// Host page origin (the iframe parent). Its origin is the only allowed parent
	// for this proof run; production uses the Wails origins from chatgate.WindowOrigins.
	hostLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hostOrigin := "http://" + hostLn.Addr().String()
	var hostHTML atomic.Value
	hostHTML.Store("<!doctype html><html><body>waiting</body></html>")
	hostSrv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, hostHTML.Load().(string))
	})}
	go func() { _ = hostSrv.Serve(hostLn) }()
	defer func() { _ = hostSrv.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	sup := t3engine.New(t3engine.Config{
		BinaryPath:   wrapper,
		BaseDir:      t3home,
		StartTimeout: 60 * time.Second,
		Emitter:      events.Nop(),
	})
	backend := t3engine.NewBackend(t3engine.BackendConfig{Supervisor: sup, Emitter: events.Nop()})
	defer func() { _ = backend.Close() }()

	gateDir := filepath.Join(runDir, "chatgate")
	svc := &ChatGateService{
		ctx:           ctx,
		backend:       backend,
		engine:        t3BackendEngine{backend: backend},
		webDir:        func() string { return webDir },
		parentOrigins: func() []string { return []string{hostOrigin} },
		gateDir:       func() (string, error) { return gateDir, nil },
	}
	defer func() {
		svc.mu.Lock()
		gate := svc.gate
		svc.mu.Unlock()
		if gate != nil {
			sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer scancel()
			_ = gate.Shutdown(sctx)
		}
	}()

	statusBefore := svc.Status()
	if statusBefore.State != chatgate.StateT3Stopped {
		t.Fatalf("Status before FrameURL = %+v, want t3-stopped (must not start T3)", statusBefore)
	}
	if _, ok := sup.CurrentEndpoint(); ok {
		t.Fatal("T3 was already running before FrameURL")
	}
	for _, name := range []string{chatgate.SecretFile, chatgate.PortFile} {
		if _, err := os.Stat(filepath.Join(gateDir, name)); err != nil {
			t.Fatalf("gate file %s missing after Status: %v", name, err)
		}
	}

	frameURL, err := svc.FrameURL()
	if err != nil {
		t.Fatalf("FrameURL: %v", err)
	}
	if strings.Contains(frameURL, "t3-secret-token") {
		t.Fatal("FrameURL contains a T3 token")
	}
	parsedFrame, err := url.Parse(frameURL)
	if err != nil {
		t.Fatal(err)
	}
	gateOrigin := parsedFrame.Scheme + "://" + parsedFrame.Host
	statusAfter := svc.Status()
	if statusAfter.State != chatgate.StateReady && statusAfter.State != chatgate.StateVersionMismatch {
		t.Fatalf("Status after FrameURL = %+v", statusAfter)
	}
	if statusAfter.T3Version == "" || statusAfter.WebVersion == "" {
		t.Fatalf("versions not reported: %+v", statusAfter)
	}
	t.Logf("status after FrameURL: %+v (t3Version=%s webVersion=%s)", statusAfter, statusAfter.T3Version, statusAfter.WebVersion)

	// D) T3Projects + idempotent EnsureT3Project, never deletes.
	proofProjectDir := filepath.Join(runDir, "service-project")
	if err := os.MkdirAll(proofProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p1, err := svc.EnsureT3Project(proofProjectDir)
	if err != nil {
		t.Fatalf("EnsureT3Project: %v", err)
	}
	p2, err := svc.EnsureT3Project(proofProjectDir)
	if err != nil {
		t.Fatalf("EnsureT3Project (again): %v", err)
	}
	if p1.ID == "" || p1.ID != p2.ID {
		t.Fatalf("EnsureT3Project not idempotent: %+v vs %+v", p1, p2)
	}
	projects, err := svc.T3Projects()
	if err != nil {
		t.Fatalf("T3Projects: %v", err)
	}
	foundProof := false
	for _, p := range projects {
		if p.ID == p1.ID {
			foundProof = true
		}
	}
	if !foundProof {
		t.Fatalf("T3Projects missing ensured project %s: %+v", p1.ID, projects)
	}

	// Host page frames the gate's login URL (secret stays in memory, never logged).
	hostHTML.Store("<!doctype html><html><head><meta charset=\"utf-8\"><title>Fabrik proof host</title>" +
		"<style>html,body{height:100%;margin:0}iframe{width:100vw;height:100vh;border:0;display:block}</style></head><body>" +
		"<iframe id=\"t3\" src=\"" + frameURL + "\" allow=\"clipboard-read; clipboard-write\"></iframe></body></html>")

	// Drive headless Chrome from the adapted spike script.
	script := filepath.Join(gateproofDir, "gateproof.mjs")
	cmd := exec.Command(node, script)
	cmd.Dir = gateproofDir
	cmd.Env = append(os.Environ(),
		chromeEnv...,
	)
	cmd.Env = append(cmd.Env,
		"HOST_URL="+hostOrigin+"/",
		"GATE_ORIGIN="+gateOrigin,
		"PARENT_ORIGIN="+hostOrigin,
		"RUN_DIR="+runDir,
		"SHOT_DIR="+shotDir,
		"T3WRAP="+wrapper,
		"T3HOME="+t3home,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gateproof.mjs failed: %v\n%s", err, out)
	}
	t.Logf("node output:\n%s", out)

	rawEvidence, err := os.ReadFile(filepath.Join(runDir, "evidence.json"))
	if err != nil {
		t.Fatalf("evidence.json: %v", err)
	}
	var ev map[string]any
	if err := json.Unmarshal(rawEvidence, &ev); err != nil {
		t.Fatalf("decode evidence: %v", err)
	}
	if e, ok := ev["error"].(string); ok && e != "" {
		t.Fatalf("browser proof error: %s", e)
	}

	must := func(cond bool, format string, args ...any) {
		t.Helper()
		if !cond {
			t.Fatalf(format, args...)
		}
	}
	getMap := func(keys ...string) map[string]any {
		var cur any = ev
		for _, k := range keys {
			m, ok := cur.(map[string]any)
			if !ok {
				t.Fatalf("evidence missing %v", keys)
			}
			cur = m[k]
		}
		m, _ := cur.(map[string]any)
		return m
	}
	boot := getMap("boot")
	must(boot["modeOk"] == true, "frame config parentOrigins wrong: %v", boot["modeOk"])
	must(ev["authenticated"] == true, "session not authenticated")
	must(boot["pairingInput"] == false, "pairing input shown")
	must(boot["servedHeadOk"] == true, "served HTML did not start <head> with config script: %v", boot["servedHead"])
	href := fmt.Sprint(boot["href"])
	must(strings.HasPrefix(href, gateOrigin+"/"), "iframe href = %v, want prefix %s/", href, gateOrigin)
	must(!strings.Contains(href, "token=") && !strings.Contains(href, "t3-secret"), "iframe href leaked a credential: %v", href)

	if v, ok := ev["threadAppearMs"].(float64); !ok || v < 0 {
		t.Fatalf("CLI thread did not appear live: %v", ev["threadAppearMs"])
	}
	must(ev["markerAfterCli"] == ev["markerFinal"] && strings.HasPrefix(fmt.Sprint(ev["markerFinal"]), "alive-"), "iframe reloaded (marker changed)")

	ui := getMap("uiStream")
	must(ui["distinctLens"].(float64) >= 3, "UI send did not stream: %v", ui)
	must(ui["maxLen"].(float64) > ui["beforeLen"].(float64), "UI send produced no growth: %v", ui)
	live := getMap("liveStream")
	must(live["distinctLens"].(float64) >= 2 && live["lastLen"].(float64) > live["firstLen"].(float64), "other-client stream did not grow: %v", live)

	probes := getMap("probes")
	denied := getMap("probes", "denied")
	for _, name := range []string{"pairingPost", "pairingGet", "ticketPost", "oauthPost", "mcpGet", "mcpPost", "clientsRevoke"} {
		d, ok := denied[name].(map[string]any)
		must(ok && d["status"].(float64) == 404, "denied %s = %v, want 404", name, denied[name])
		must(strings.Contains(fmt.Sprint(d["body"]), "not found"), "denied %s body = %v", name, d["body"])
	}
	guestErr := fmt.Sprint(probes["guestShareError"])
	must(strings.Contains(guestErr, "access:write") || strings.Contains(guestErr, "missing required scope") || strings.Contains(guestErr, "authorization"), "guestShare.create not scope-refused: %q", guestErr)
	pairErr := fmt.Sprint(probes["peerPairError"])
	must(strings.Contains(pairErr, "access:write") || strings.Contains(pairErr, "missing required scope") || strings.Contains(pairErr, "authorization"), "peerLinks.pairClient not scope-refused: %q", pairErr)
	must(probes["configOk"] == true, "server.getConfig RPC failed: %v", probes["configError"])
	must(probes["uploadStatus"].(float64) == 204, "attachment upload status = %v body=%v err=%v", probes["uploadStatus"], probes["uploadBody"], probes["uploadError"])
	upURL := getMap("probes", "uploadUrl")
	must(strings.HasPrefix(fmt.Sprint(upURL["relativeUrl"]), "/api/attachments/upload/"), "upload url = %v", upURL["relativeUrl"])
	must(probes["assetBogusStatus"].(float64) == 404, "bogus asset status = %v", probes["assetBogusStatus"])
	must(fmt.Sprint(probes["assetBogusBody"]) != "not found\n", "asset route was blocked by the gate instead of reaching T3: %q", probes["assetBogusBody"])

	checks := getMap("browserChecks")
	if arr, ok := checks["authHeadersFromPage"].([]any); ok {
		must(len(arr) == 0, "page sent Authorization headers: %v", arr)
	}
	if arr, ok := checks["ticketUrls"].([]any); ok {
		must(len(arr) == 0, "page used wsTicket/dpop URLs: %v", arr)
	}
	if cookies, ok := ev["cookies"].([]any); ok {
		for _, c := range cookies {
			cm, _ := c.(map[string]any)
			name := fmt.Sprint(cm["name"])
			must(!strings.HasPrefix(name, "t3_session"), "T3 session cookie present in browser: %s", name)
			must(name != "fabrik_chat_session" || cm["httpOnly"] == true, "gate cookie not HttpOnly: %v", cm)
		}
	}
	if ws, ok := checks["wsUrls"].([]any); ok {
		for _, u := range ws {
			s := fmt.Sprint(u)
			must(!strings.Contains(s, "wsTicket=") && !strings.Contains(s, "dpop="), "WS URL carried credential query: %s", s)
		}
	}
	must(!strings.Contains(fmt.Sprint(ev["documentCookie"]), "t3_session"), "T3 cookie visible to page: %v", ev["documentCookie"])

	// ---- Go-side scope proof directly against T3 with a chat-scoped token ----
	ep, ok := sup.CurrentEndpoint()
	must(ok, "no running T3 endpoint after proof")
	issued, err := sup.IssueSessionToken(ctx, t3engine.SessionIssueOptions{
		Label:   "fabrik-chat-proof",
		Subject: "fabrik-host",
		TTL:     "30m",
		Scopes:  chatgate.ChatScopes,
	})
	if err != nil {
		t.Fatalf("IssueSessionToken: %v", err)
	}
	tokenScopes := decodeTokenScopes(issued.Token)
	for _, forbidden := range []string{"access:write", "relay:write", "relay:configure"} {
		must(!containsString(tokenScopes, forbidden), "issued chat token carries forbidden scope %s: %v", forbidden, tokenScopes)
	}

	httpBody, httpStatus := directPairingHTTP(t, ep.Origin, issued.Token)
	must(httpStatus == http.StatusForbidden, "direct T3 POST /api/auth/pairing-token = %d %q, want 403", httpStatus, httpBody)
	must(strings.Contains(httpBody, "access:write") || strings.Contains(httpBody, "insufficient_scope"), "pairing HTTP refusal body = %q", httpBody)

	wsResult := directPairingWS(t, ep.WSURL, issued.Token, fmt.Sprint(ev["threadId"]))
	must(strings.Contains(wsResult, "access:write") || strings.Contains(wsResult, "missing required scope") || strings.Contains(wsResult, "authorization"), "direct T3 /ws pairing refusal = %q", wsResult)

	// Consolidate evidence (no secret, no token, no frame URL).
	final := map[string]any{
		"statusBefore":        statusBefore,
		"statusAfter":         statusAfter,
		"gateOrigin":          gateOrigin,
		"parentOrigin":        hostOrigin,
		"t3Projects":          projects,
		"ensuredProject":      p1,
		"ensuredProjectAgain": p2,
		"tokenScopes":         tokenScopes,
		"directHttpPairing":   map[string]any{"status": httpStatus, "body": httpBody},
		"directWsPairing":     wsResult,
		"browser":             ev,
	}
	finalRaw, _ := json.MarshalIndent(final, "", "  ")
	if err := os.WriteFile(filepath.Join(root, ".spike", "chat", "gateproof-evidence.json"), finalRaw, 0o644); err != nil {
		t.Fatalf("write consolidated evidence: %v", err)
	}
	t.Logf("live proof passed; evidence at .spike/chat/gateproof-evidence.json")
}

func decodeTokenScopes(token string) []string {
	parts := strings.Split(token, ".")
	if len(parts) == 0 {
		return nil
	}
	part := parts[0]
	if len(parts) >= 3 {
		part = parts[1]
	}
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return nil
	}
	var payload struct {
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	return payload.Scopes
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func directPairingHTTP(t *testing.T, origin, token string) (string, int) {
	t.Helper()
	req, err := http.NewRequest("POST", origin+"/api/auth/pairing-token", bytes.NewReader([]byte(`{"label":"gateproof"}`)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("direct pairing HTTP: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	snippet := string(b)
	if len(snippet) > 300 {
		snippet = snippet[:300]
	}
	return snippet, resp.StatusCode
}

func directPairingWS(t *testing.T, wsURL, token, threadID string) string {
	t.Helper()
	if threadID == "" {
		threadID = "00000000-0000-0000-0000-000000000000"
	}
	client := t3engine.NewRPCClient()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := client.Connect(ctx, wsURL, token); err != nil {
		t.Fatalf("direct WS connect: %v", err)
	}
	defer func() { _ = client.Close() }()
	var out any
	err := client.Call(ctx, "guestShare.create", map[string]any{"threadId": threadID}, &out)
	if err == nil {
		t.Fatalf("guestShare.create succeeded with chat scopes: %v", out)
	}
	var rpcErr *t3engine.RPCError
	if errors.As(err, &rpcErr) {
		return rpcErr.Error()
	}
	return err.Error()
}
