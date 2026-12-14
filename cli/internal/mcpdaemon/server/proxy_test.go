package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

const (
	initializeFrame = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` +
		`"protocolVersion":"2025-06-18","capabilities":{},` +
		`"clientInfo":{"name":"proxy-test","version":"1"}}}`
	initializedFrame    = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	memProjectCallFrame = `{"jsonrpc":"2.0","id":2,"method":"tools/call",` +
		`"params":{"name":"mem_current_project","arguments":{}}}`
)

// initTestRepo creates a temp git repo with a Fabrik issue store holding one
// ready issue.
func initTestRepo(t *testing.T, title string) string {
	t.Helper()
	repo := t.TempDir()
	if out, err := osexec.CommandContext(t.Context(), "git", "init", repo).CombinedOutput(); err != nil {
		t.Skipf("git unavailable: %v (%s)", err, string(out))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	st, err := issuestore.Open(t.Context(), repo)
	require.NoError(t, err)
	_, err = st.Create(t.Context(), issuestore.CreateInput{
		Title: title, Body: "body of " + title, Kind: "task", Status: "open",
	})
	require.NoError(t, err)
	require.NoError(t, st.Close())
	return repo
}

func TestStreamableHTTPIsolatesConcurrentClients(t *testing.T) {
	isolateEnv(t)
	repoA := initTestRepo(t, "daemon repo-a ready issue")
	repoB := initTestRepo(t, "daemon repo-b ready issue")
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()

	targets := []struct{ repo, title, other string }{
		{repoA, "daemon repo-a ready issue", "daemon repo-b ready issue"},
		{repoB, "daemon repo-b ready issue", "daemon repo-a ready issue"},
	}
	var wg sync.WaitGroup
	errCh := make(chan error, len(targets))
	for _, target := range targets {
		wg.Add(1)
		go func(repo, title, other string) {
			defer wg.Done()
			if err := assertRemoteSession(t.Context(), info, repo, title, other); err != nil {
				errCh <- err
			}
		}(target.repo, target.title, target.other)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

// assertRemoteSession drives one Streamable HTTP MCP client against /mcp and
// checks that its ?cwd= session resolves that repository's issues.
func assertRemoteSession(ctx context.Context, info mcpdaemon.DaemonInfo, repo, title, other string) error {
	endpoint := info.BaseURL + mcpdaemon.MCPPath +
		"?cwd=" + url.QueryEscape(repo) + "&token=" + url.QueryEscape(info.Token)
	client := mcp.NewClient(&mcp.Implementation{Name: "daemon-e2e", Version: "1"}, nil)
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint}, nil)
	if err != nil {
		return fmt.Errorf("%s: connect: %w", repo, err)
	}
	defer func() {
		if cerr := cs.Close(); cerr != nil {
			return
		}
	}()

	project, err := callRemote(ctx, cs, "mem_current_project")
	if err != nil {
		return fmt.Errorf("%s: %w", repo, err)
	}
	if !jsonContains(project, repo) {
		return fmt.Errorf("%s: project resolved elsewhere: %s", repo, project)
	}
	ready, err := callRemote(ctx, cs, "issue_ready")
	if err != nil {
		return fmt.Errorf("%s: %w", repo, err)
	}
	if !jsonContains(ready, title) {
		return fmt.Errorf("%s: ready issues missing %q: %s", repo, title, ready)
	}
	if jsonContains(ready, other) {
		return fmt.Errorf("%s: leaked the other repo's issue: %s", repo, ready)
	}
	return nil
}

func callRemote(ctx context.Context, cs *mcp.ClientSession, name string) (string, error) {
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name})
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if res.IsError {
		return "", fmt.Errorf("%s: tool error: %s", name, toolText(res))
	}
	return toolText(res), nil
}

func toolText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func TestChatToolDiscoveryThroughDaemon(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()
	cfg := mcpsession.SessionConfig{RawTools: "chat"}
	const list = `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
	stdin := strings.NewReader(strings.Join([]string{initializeFrame, initializedFrame, list}, "\n") + "\n")
	var stdout bytes.Buffer
	require.NoError(t, mcpdaemon.ConnectStdioProxy(t.Context(), info, cfg, stdin, &stdout))
	responses := responsesByID(t, stdout.String())
	require.Contains(t, responses, "2")
	raw := mustJSON(t, responses["2"])
	require.Contains(t, raw, "fabrik_search")
	require.Contains(t, raw, "fabrik_call")
	// The display tool rides the same chat surface, so an interactive chat turn
	// and every restricted turn can render inline on this daemon.
	require.Contains(t, raw, "chat_render_html")
	require.NotContains(t, raw, "canvas_patch")

	// Older daemons at the same release and issue schema silently return zero
	// tools for the chat spec. Model their discovery record with no capability.
	legacy := mcpdaemon.DaemonInfo{BaseURL: info.BaseURL, Token: info.Token, Version: info.Version, SchemaVersion: info.SchemaVersion}
	_, err := mcpdaemon.RegisterSession(t.Context(), legacy, cfg)
	require.ErrorContains(t, err, "chat tools")
	// The current daemon advertises what an ordinary agent-led chat turn needs:
	// the deferred discovery surface and the per-turn policy that gates every
	// requested chat action.
	require.True(t, info.ChatTools)
	require.True(t, info.ChatTurnPolicy)
	legacy.ChatTools = true
	cfg.SessionID, cfg.TurnID = "session", "turn"
	_, err = mcpdaemon.RegisterSession(t.Context(), legacy, cfg)
	require.ErrorContains(t, err, "per-turn chat permissions")
	require.Zero(t, srv.sessionCount())

	// Once both capabilities are present the same agent chat session registers.
	legacy.ChatTurnPolicy = true
	reg, err := mcpdaemon.RegisterSession(t.Context(), legacy, cfg)
	require.NoError(t, err)
	require.NotEmpty(t, reg.SessionToken)
	require.Equal(t, 1, srv.sessionCount())
}

func TestConnectStdioProxyScopedSessionRoundTrip(t *testing.T) {
	isolateEnv(t)
	repo := initTestRepo(t, "proxy ready issue")
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()

	cfg := mcpsession.SessionConfig{Cwd: repo, Tools: []string{"mem_current_project", "issue_ready"}}
	reg, err := mcpdaemon.RegisterSession(t.Context(), info, cfg)
	require.NoError(t, err)
	require.NotEmpty(t, reg.SessionToken)
	assert.Contains(t, reg.MCPURL, mcpdaemon.SessionQueryParam+"="+reg.SessionToken)
	assert.Contains(t, reg.SSEURL, mcpdaemon.SSEPath)

	// Piped single-shot input: initialize + initialized + tools/call + EOF. The
	// proxy registers its own scoped session for cfg and must still answer both
	// requests before it returns.
	stdin := strings.NewReader(strings.Join(
		[]string{initializeFrame, initializedFrame, memProjectCallFrame}, "\n") + "\n")
	var stdout bytes.Buffer
	require.NoError(t, mcpdaemon.ConnectStdioProxy(t.Context(), info, cfg, stdin, &stdout))

	responses := responsesByID(t, stdout.String())
	require.Contains(t, responses, "1", "initialize answered before EOF: %s", stdout.String())
	require.Contains(t, responses, "2", "tools/call answered before EOF: %s", stdout.String())
	initRaw := mustJSON(t, responses["1"])
	assert.Contains(t, initRaw, "serverInfo")
	callRaw := mustJSON(t, responses["2"])
	assert.True(t, jsonContains(callRaw, repo), "session cwd must reach the daemon: %s", callRaw)

	// The proxy deletes its session on exit; only the explicit registration stays.
	assert.Equal(t, 1, srv.sessionCount())
}

func TestConnectStdioProxyQuerySessionNeedsNoRegistration(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()

	stdin := strings.NewReader(strings.Join(
		[]string{initializeFrame, initializedFrame, memProjectCallFrame}, "\n") + "\n")
	var stdout bytes.Buffer
	require.NoError(t, mcpdaemon.ConnectStdioProxy(t.Context(), info, mcpsession.SessionConfig{}, stdin, &stdout))

	responses := responsesByID(t, stdout.String())
	require.Contains(t, responses, "1")
	require.Contains(t, responses, "2")
	assert.Equal(t, 0, srv.sessionCount(), "the query-parameter path registers no session")
}

func TestSessionDeleteForgetsScopedSession(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()

	reg, err := mcpdaemon.RegisterSession(t.Context(), info, mcpsession.SessionConfig{})
	require.NoError(t, err)
	assert.Equal(t, 1, srv.sessionCount())

	_, status, err := mcpdaemon.DoJSON(t.Context(), info, "DELETE", mcpdaemon.SessionsPath+"/"+reg.SessionToken, nil)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, 0, srv.sessionCount())

	_, status, err = mcpdaemon.DoJSON(t.Context(), info, "DELETE", mcpdaemon.SessionsPath+"/"+reg.SessionToken, nil)
	require.NoError(t, err)
	assert.Equal(t, 404, status)
}

func TestStopWithoutDaemonIsNoop(t *testing.T) {
	isolateEnv(t)
	infoPath := filepath.Join(t.TempDir(), mcpdaemon.InfoFileName)
	require.NoError(t, mcpdaemon.Stop(t.Context(), infoPath))

	// A record whose owner is gone is not a daemon: probes fail, mcpdaemon.Stop is quiet.
	stale := mcpdaemon.DaemonInfo{PID: 2147483646, BaseURL: "http://127.0.0.1:1", Token: "stale"}
	require.NoError(t, mcpdaemon.WriteInfo(infoPath, stale))
	_, ok := mcpdaemon.ReadInfo(infoPath)
	assert.False(t, ok)
	require.NoError(t, mcpdaemon.Stop(t.Context(), infoPath))
}

func TestStaleLockIsReclaimed(t *testing.T) {
	isolateEnv(t)
	infoPath := filepath.Join(t.TempDir(), mcpdaemon.InfoFileName)
	require.NoError(t, os.WriteFile(mcpdaemon.LockPathFor(infoPath), []byte("2147483646"), 0o600))
	stale := mcpdaemon.DaemonInfo{PID: 2147483646, BaseURL: "http://127.0.0.1:1", Token: "stale"}
	require.NoError(t, mcpdaemon.WriteInfo(infoPath, stale))

	_, path := startTestDaemon(t, Options{InfoPath: infoPath})
	owner := mcpdaemon.ReadLockPID(mcpdaemon.LockPathFor(path))
	assert.Equal(t, os.Getpid(), owner, "stale lock is reclaimed by the new owner")
	live, ok := mcpdaemon.ReadInfo(path)
	require.True(t, ok)
	assert.NotEqual(t, "stale", live.Token)
}

// responsesByID indexes the JSON-RPC responses on stdout by their stringified id.
func responsesByID(t *testing.T, out string) map[string]map[string]any {
	t.Helper()
	byID := map[string]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var v map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &v), "line: %s", line)
		id, ok := v["id"]
		if !ok {
			continue
		}
		byID[fmt.Sprint(id)] = v
	}
	return byID
}

func mustJSON(t *testing.T, v map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}

// jsonContains reports whether any string value in raw holds want, with path
// separators and case normalized (MCP payloads carry native paths).
func jsonContains(raw, want string) bool {
	needle := normPath(want)
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return strings.Contains(strings.ToLower(raw), strings.ToLower(want))
	}
	var values []string
	collectStrings(v, &values)
	for _, candidate := range values {
		if strings.Contains(normPath(candidate), needle) {
			return true
		}
	}
	return false
}

func collectStrings(v any, out *[]string) {
	switch typed := v.(type) {
	case string:
		*out = append(*out, typed)
	case []any:
		for _, item := range typed {
			collectStrings(item, out)
		}
	case map[string]any:
		for _, item := range typed {
			collectStrings(item, out)
		}
	default:
	}
}

// normPath canonicalizes a path so the daemon's resolved value compares equal to
// the temp dir this test created: EvalSymlinks resolves /var to /private/var on
// macOS and 8.3 short names (RUNNER~1) to their long form on Windows, then the
// separators and drive casing git reports are normalized.
func normPath(p string) string {
	return strings.ToLower(filepath.ToSlash(canonicalPath(p)))
}

// canonicalPath resolves p through the filesystem, falling back to p itself for
// values that are not paths (tool names, issue titles, ...).
func canonicalPath(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(p)
}

// TestCloseSurvivesExpiredGracePeriod holds an SSE stream open past
// mcpdaemon.CloseGrace and checks Close still reports success. A drain that runs
// out of grace is deliberate teardown, not a failure: returning the shutdown
// deadline here is what broke Close on Windows CI.
func TestCloseSurvivesExpiredGracePeriod(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()

	endpoint := info.BaseURL + mcpdaemon.SSEPath + "?token=" + url.QueryEscape(info.Token)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint, nil)
	require.NoError(t, err)
	//nolint:bodyclose // the body is the live SSE stream, closed once the daemon stops.
	stream, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer mcpdaemon.CloseBody(stream.Body)
	require.Equal(t, http.StatusOK, stream.StatusCode, "the SSE stream is open")

	// Close blocks for the whole grace period, then drops the stream.
	require.NoError(t, srv.Close())
	assert.Equal(t, 0, srv.sessionCount())
}
