package canvasacp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNormalizeTurnPolicy pins the host contract: only "read", "tools" and
// "agent" restrict a turn and only "" is regular. An unknown value must never
// grant the regular permissions, so it resolves to the most restrictive policy.
func TestNormalizeTurnPolicy(t *testing.T) {
	cases := map[string]string{
		"":              TurnPolicyRegular,
		"   ":           TurnPolicyRegular,
		"read":          TurnPolicyRead,
		" READ ":        TurnPolicyRead,
		"tools":         TurnPolicyTools,
		"TOOLS":         TurnPolicyTools,
		"agent":         TurnPolicyAgent,
		"  Agent ":      TurnPolicyAgent,
		"write":         TurnPolicyRead,
		"full":          TurnPolicyRead,
		"implement":     TurnPolicyRead,
		"read-only-exp": TurnPolicyRead,
	}
	for raw, want := range cases {
		assert.Equal(t, want, normalizeTurnPolicy(raw), "raw %q", raw)
	}

	assert.False(t, SessionHandle{}.turnRestricted(), "an unset policy is a regular turn")
	assert.True(t, SessionHandle{TurnPolicy: TurnPolicyRead}.turnRestricted())
	assert.True(t, SessionHandle{TurnPolicy: TurnPolicyTools}.turnRestricted())
	assert.True(t, SessionHandle{TurnPolicy: TurnPolicyAgent}.turnRestricted(),
		"an agent turn keeps the restricted native envelope")
	assert.True(t, SessionHandle{TurnPolicy: "unknown"}.turnRestricted(), "unknown policies deny by default")
	assert.False(t, SessionHandle{TurnPolicy: TurnPolicyRead}.turnAgent())
	assert.True(t, SessionHandle{TurnPolicy: TurnPolicyAgent}.turnAgent())
}

// TestRestrictedPermissionDeniesByDefault proves the restricted tool policy is
// a deny-by-default envelope: bounded native reads plus the Fabrik discovery
// pair, with every mutating, command, task, external and web surface denied.
func TestRestrictedPermissionDeniesByDefault(t *testing.T) {
	perm := openCodeRestrictedPermission()

	assert.Equal(t, "deny", perm["*"], "the wildcard must deny, not allow")
	for _, name := range []string{"edit", "write", "patch", "bash", "webfetch", "external_directory"} {
		assert.Equal(t, "deny", perm[name], name)
	}
	assert.Equal(t, map[string]any{"*": "deny"}, perm["task"], "no delegation on a restricted turn")
	for _, name := range []string{"glob", "grep", "list"} {
		assert.Equal(t, "allow", perm[name], name)
	}
	read, ok := perm["read"].(map[string]any)
	require.True(t, ok, "read keeps the bounded secret-file policy")
	assert.Equal(t, "allow", read["*"])
	assert.Equal(t, "ask", read["*.env"])
	assert.Equal(t, "allow", perm["fabrik_search"])
	assert.Equal(t, "allow", perm["fabrik_call"])
	assert.NotContains(t, perm, "fabrik*", "keep unrelated project tools outside the discovery pair")

	// The provider session carries the same envelope for a restricted turn and
	// nothing for a regular full-access turn.
	restricted := openCodeSessionPermission(SessionHandle{AccessMode: "full", TurnPolicy: TurnPolicyRead})
	assert.Equal(t, "deny", restricted["*"])
	assert.Equal(t, "deny", restricted["bash"])
	assert.NotContains(t, restricted, "fabrik*")
	assert.Equal(t, "deny", restricted["task"])
	assert.Equal(t, "allow", restricted["read"])
	assert.Nil(t, openCodeSessionPermission(SessionHandle{AccessMode: "full"}))
}

// TestRestrictedTurnUsesRestrictedAgent covers both OpenCode transports: the
// agent name decides the provider permissions, so a restricted turn must never
// resolve to the session's own role agent.
func TestRestrictedTurnUsesRestrictedAgent(t *testing.T) {
	for _, agent := range []string{"general", "build", "canvas", "dispatch", "queue-build"} {
		h := SessionHandle{Agent: agent, AccessMode: "full", TurnPolicy: TurnPolicyRead}
		assert.Equal(t, openCodeRestrictedAgent, resolveOpenCodeTurnAgent(h), agent)
		assert.Equal(t, openCodeRestrictedAgent, openCodeRunArgsWithOptions(h, AdapterOptions{}, "q")[3], agent)
	}

	// A regular turn keeps the role mapping unchanged.
	regular := SessionHandle{Agent: "build", AccessMode: "full"}
	assert.Equal(t, "build", resolveOpenCodeTurnAgent(regular))
	assert.Equal(t, "build", openCodeRunArgsWithOptions(regular, AdapterOptions{}, "go")[3])
}

// TestOpenCodeRunArgsRestrictedTurn keeps the CLI transport honest: a
// restricted turn runs the restricted agent, never auto-approves, and never
// resumes the regular provider session.
func TestOpenCodeRunArgsRestrictedTurn(t *testing.T) {
	h := SessionHandle{
		Agent: "build", AccessMode: "full", Model: "anthropic/claude-sonnet-4",
		ProviderSessionID: "ses-regular", TurnPolicy: TurnPolicyRead,
	}
	args := openCodeRunArgsWithOptions(h, AdapterOptions{}, "Would a Flutter web build be possible?")
	joined := strings.Join(args, " ")

	assert.Contains(t, joined, "--agent restricted")
	assert.NotContains(t, joined, "--auto")
	assert.NotContains(t, joined, "ses-regular", "a restricted turn starts a fresh provider session")
	assert.NotContains(t, joined, "--alert")
	assert.Contains(t, joined, restrictedTurnGuard)
	assert.NotContains(t, joined, "## Delegation rules")

	// A regular full-access turn keeps auto-approval and resume.
	regular := h
	regular.TurnPolicy = ""
	regularArgs := openCodeRunArgsWithOptions(regular, AdapterOptions{}, "Build it")
	assert.Contains(t, regularArgs, "--auto")
	assert.Contains(t, regularArgs, "-s")
	assert.Contains(t, regularArgs, "ses-regular")
	assert.NotContains(t, strings.Join(regularArgs, " "), restrictedTurnGuard)

	// A stray auto-approval flag in the user configuration never reaches a
	// restricted turn.
	opts := AdapterOptions{ExtraArgs: []string{"--auto", "--log-level", "info"}}
	assert.Equal(t, []string{"--log-level", "info"}, openCodeExtraArgs(h, opts))
	assert.Equal(t, []string{"--auto", "--log-level", "info"}, openCodeExtraArgs(regular, opts))
	override := AdapterOptions{ExtraArgs: []string{"--agent", "build", "--auto=true", "-s", "ses-regular", "--log-level", "debug"}}
	assert.Equal(t, []string{"--log-level", "debug"}, openCodeExtraArgs(h, override))
	assert.NotContains(t, accessGuardText(SessionHandle{TurnPolicy: TurnPolicyTools}), "restricted to answering")
}

// TestRestrictedPromptOmitsDelegation proves a restricted prompt never invites
// work it will deny, even on a session with a cross-provider pool.
func TestRestrictedPromptOmitsDelegation(t *testing.T) {
	h := SessionHandle{
		Agent: "build", AccessMode: "full", TurnPolicy: TurnPolicyRead,
		HostSessionID: "sess-1", SubagentModels: map[string]string{"builder": "cursor:composer-1"},
		NativeSubagentsBlocked: true, HasAllowedSubagents: true,
		AllowedSubagents: []string{"builder"},
	}
	for _, prompt := range []string{buildOpenCodePrompt(h, "q"), buildResumePrompt(h, "q")} {
		assert.Contains(t, prompt, restrictedTurnGuard)
		assert.NotContains(t, prompt, "## Delegation rules")
		assert.NotContains(t, prompt, "subagent_run")
	}
}

// Each interactive turn needs a fresh MCP registration, even when resuming.
func TestTurnPolicyScopesRuntimeProfile(t *testing.T) {
	base := SessionHandle{HostSessionID: "sess-1", HostTurnID: "turn-1", Agent: "build", AccessMode: "full"}
	regular := runtimeProfileFromHandle(base)

	read1 := runtimeProfileFromHandle(withTurn(base, TurnPolicyRead, "turn-1"))
	read2 := runtimeProfileFromHandle(withTurn(base, TurnPolicyRead, "turn-2"))
	require.NotEqual(t, profileKey(regular), profileKey(read1), "a restricted turn is isolated")
	assert.NotEqual(t, profileKey(read1), profileKey(read2), "a restricted profile is pinned to its turn")

	regular2 := runtimeProfileFromHandle(withTurn(base, TurnPolicyRegular, "turn-2"))
	assert.NotEqual(t, profileKey(regular), profileKey(regular2),
		"a second implementation turn must not inherit the previous MCP registration")

	// A restricted turn keeps the narrow Fabrik surface even for a board role,
	// and never loads skill instructions.
	board := runtimeProfileFromHandle(withTurn(SessionHandle{
		HostSessionID: "sess-1", Agent: "canvas", AccessMode: "full",
		EnabledSkills: []string{"deploy"}, SkillBodies: map[string]string{"deploy": "run it"},
	}, TurnPolicyRead, "turn-1"))
	assert.Equal(t, "chat", board.toolSpec())
	assert.Empty(t, board.EnabledSkills)
	assert.Empty(t, board.SkillBodies)
	assert.Equal(t, TurnPolicyRead, board.turnPolicy())

	// A regular board session keeps its own tool surface.
	assert.Equal(t, "all", runtimeProfileFromHandle(SessionHandle{
		HostSessionID: "sess-1", Agent: "canvas",
	}).toolSpec())
}

// TestRestrictedRuntimeEnvCarriesTurn keeps the per-turn identity on the child
// environment: the restricted turn's spec, session and turn reach the provider
// and the Fabrik MCP it spawns.
func TestRestrictedRuntimeEnvCarriesTurn(t *testing.T) {
	h := SessionHandle{
		HostSessionID: "sess-1", HostTurnID: "turn-7", HostToken: "tok",
		Agent: "canvas", AccessMode: "full", TurnPolicy: TurnPolicyRead,
	}
	env := runtimeEnvFor(ProviderOpenCode, t.TempDir(), "", runtimeProfileFromHandle(h))
	joined := strings.Join(env, "\n")
	assert.Contains(t, joined, "FABRIK_MCP_TOOLS=chat")
	assert.Contains(t, joined, "FABRIK_SESSION_ID=sess-1")
	assert.Contains(t, joined, "FABRIK_TURN_ID=turn-7")
	assert.Contains(t, joined, "FABRIK_HOST_TOKEN=tok")

	// A regular turn keeps the session-stable env with its own turn.
	regular := h
	regular.TurnPolicy = ""
	assert.Contains(t, strings.Join(runtimeEnvFor(ProviderOpenCode, t.TempDir(), "",
		runtimeProfileFromHandle(regular)), "\n"), "FABRIK_TURN_ID=turn-7")
}

// TestOpenCodeRuntimeShipsRestrictedAgent proves the restricted agent exists in
// every materialized OpenCode runtime, including the compact override that
// travels in the provider environment.
func TestOpenCodeRuntimeShipsRestrictedAgent(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	dir, _, err := MaterializeRuntimeWithProfile(
		context.Background(), ProviderOpenCode, "board-1", "", runtimeProfileFromHandle(SessionHandle{
			HostSessionID: "sess-1", HostTurnID: "turn-1", Agent: "build", TurnPolicy: TurnPolicyRead,
		}),
	)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	require.NoError(t, err)
	var cfg struct {
		Agent map[string]struct {
			Mode       string         `json:"mode"`
			Prompt     string         `json:"prompt"`
			Permission map[string]any `json:"permission"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(raw, &cfg))
	restricted, ok := cfg.Agent[openCodeRestrictedAgent]
	require.True(t, ok, "the restricted agent must be in the provider config")
	assert.Equal(t, "primary", restricted.Mode)
	assert.Equal(t, "deny", restricted.Permission["*"])
	assert.Equal(t, "deny", restricted.Permission["edit"])
	assert.Equal(t, "deny", restricted.Permission["bash"])
	assert.Equal(t, "allow", restricted.Permission["read"].(map[string]any)["*"])
	assert.Contains(t, restricted.Prompt, "may not edit or create files")

	overrideRaw, err := os.ReadFile(filepath.Join(dir, "override.json"))
	require.NoError(t, err)
	assert.Contains(t, string(overrideRaw), `"`+openCodeRestrictedAgent+`"`)
	var override struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(overrideRaw, &override))
	assert.Equal(t, "deny", override.Agent[openCodeRestrictedAgent].Permission["*"])

	agentFile, err := os.ReadFile(filepath.Join(dir, ".opencode", "agents", openCodeRestrictedAgent+".md"))
	require.NoError(t, err)
	assert.Contains(t, string(agentFile), "mode: primary")
}

// TestOpenCodeSendViaServerRestrictedTurn covers the server transport: a
// restricted turn creates a fresh deny-by-default provider session, never
// reuses or overwrites the session's own provider session, and streams on the
// restricted session.
func TestOpenCodeSendViaServerRestrictedTurn(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	var mu sync.Mutex
	var created []map[string]any
	var agentPosts int
	var promptedSession string
	var promptText string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/session":
			var body map[string]any
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			mu.Lock()
			created = append(created, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"oc-restricted-1"}}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/agent"):
			mu.Lock()
			agentPosts++
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			writeStubResponse(t, w,
				"data: {\"type\":\"session.text.delta\",\"data\":{\"sessionID\":\"oc-restricted-1\",\"delta\":\"ok\"}}\n\n")
			writeStubResponse(t, w,
				"data: {\"type\":\"session.execution.succeeded\",\"data\":{\"sessionID\":\"oc-restricted-1\"}}\n\n")
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/prompt"):
			var body struct {
				Text string `json:"text"`
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			mu.Lock()
			promptedSession = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/session/"), "/prompt")
			promptText = body.Text
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"m1"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	adapter := NewOpenCodeAdapter(nil)
	h, err := adapter.StartSession(ctx, "board-1", "anthropic/claude-sonnet-4", nil)
	require.NoError(t, err)
	h.Agent = "build"
	h.AccessMode = "full"
	h.ProviderSessionID = "oc-regular"

	workDir := t.TempDir()
	adapter.mu.Lock()
	stored := adapter.sessions[h.ID]
	stored.ProviderSessionID = "oc-regular"
	adapter.sessions[h.ID] = stored
	adapter.servers[workDir] = newOpenCodeServerClient(srv.URL, "")
	adapter.mu.Unlock()

	h.TurnPolicy = TurnPolicyRead
	require.NoError(t, adapter.sendViaServer(ctx, openCodeServerSendRequest{
		handle: h, cfgDir: t.TempDir(), workDir: workDir,
		userMsg: "Would it be possible?", emit: func(PatchEvent) error { return nil },
	}))

	mu.Lock()
	require.Len(t, created, 1, "a restricted turn creates exactly one provider session")
	assert.Equal(t, openCodeRestrictedAgent, created[0]["agent"])
	perm, ok := created[0]["permission"].(map[string]any)
	require.True(t, ok, "the session must carry the restricted permission map")
	assert.Equal(t, "deny", perm["*"])
	assert.Equal(t, "deny", perm["bash"])
	assert.Equal(t, "deny", perm["task"])
	assert.Equal(t, "allow", perm["read"])
	assert.Equal(t, 0, agentPosts, "a restricted turn must not resume the regular provider session")
	assert.Equal(t, "oc-restricted-1", promptedSession, "the prompt goes to the restricted session")
	assert.Contains(t, promptText, restrictedTurnGuard)
	assert.NotContains(t, promptText, "## Delegation rules")
	mu.Unlock()

	adapter.mu.Lock()
	assert.Equal(t, "oc-regular", adapter.sessions[h.ID].ProviderSessionID,
		"the restricted session must never become the resumable session id")
	assert.Equal(t, "oc-restricted-1", adapter.turnProvider[h.ID],
		"the restricted turn remembers its own provider session for interrupts")
	assert.Empty(t, adapter.sessionState[h.ID].lastAgent,
		"a restricted turn writes no resume bookkeeping for the session")
	adapter.mu.Unlock()
}

// TestOpenCodeSendViaServerAgentTurn covers the server transport: an agent turn
// creates a fresh deny-by-default provider session with the agent-policy agent,
// never resumes the regular session, and streams on its own private session.
func TestOpenCodeSendViaServerAgentTurn(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	var mu sync.Mutex
	var created []map[string]any
	var agentPosts int
	var promptedSession, promptText string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/session":
			var body map[string]any
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			mu.Lock()
			created = append(created, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"oc-agent-1"}}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/agent"):
			mu.Lock()
			agentPosts++
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			writeStubResponse(t, w,
				"data: {\"type\":\"session.text.delta\",\"data\":{\"sessionID\":\"oc-agent-1\",\"delta\":\"ok\"}}\n\n")
			writeStubResponse(t, w,
				"data: {\"type\":\"session.execution.succeeded\",\"data\":{\"sessionID\":\"oc-agent-1\"}}\n\n")
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/prompt"):
			var body struct {
				Text string `json:"text"`
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			mu.Lock()
			promptedSession = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/session/"), "/prompt")
			promptText = body.Text
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"m1"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	adapter := NewOpenCodeAdapter(nil)
	h, err := adapter.StartSession(ctx, "board-1", "anthropic/claude-sonnet-4", nil)
	require.NoError(t, err)
	h.Agent = "build"
	h.AccessMode = "full"

	workDir := t.TempDir()
	adapter.mu.Lock()
	stored := adapter.sessions[h.ID]
	stored.ProviderSessionID = "oc-regular"
	adapter.sessions[h.ID] = stored
	adapter.servers[workDir] = newOpenCodeServerClient(srv.URL, "")
	adapter.mu.Unlock()

	h.ProviderSessionID = "oc-regular"
	h.TurnPolicy = TurnPolicyAgent
	require.NoError(t, adapter.sendViaServer(ctx, openCodeServerSendRequest{
		handle: h, cfgDir: t.TempDir(), workDir: workDir,
		userMsg: "git commit everything grouped logically and by change", emit: func(PatchEvent) error { return nil },
	}))

	mu.Lock()
	require.Len(t, created, 1, "an agent turn creates exactly one provider session")
	assert.Equal(t, openCodeAgentTurnAgent, created[0]["agent"])
	perm, ok := created[0]["permission"].(map[string]any)
	require.True(t, ok, "the session must carry the deny-by-default permission map")
	assert.Equal(t, "deny", perm["*"])
	assert.Equal(t, "deny", perm["bash"])
	assert.Equal(t, "deny", perm["task"])
	assert.Equal(t, "allow", perm["read"])
	assert.Equal(t, 0, agentPosts, "an agent turn must not resume the regular provider session")
	assert.Equal(t, "oc-agent-1", promptedSession, "the prompt goes to the private agent session")
	assert.Contains(t, promptText, agentTurnGuard)
	assert.NotContains(t, promptText, restrictedTurnGuard)
	assert.NotContains(t, promptText, "## Delegation rules")
	mu.Unlock()

	adapter.mu.Lock()
	assert.Equal(t, "oc-regular", adapter.sessions[h.ID].ProviderSessionID,
		"the private agent session must never become the resumable session id")
	assert.Equal(t, "oc-agent-1", adapter.turnProvider[h.ID],
		"the agent turn remembers its own provider session for interrupts")
	assert.Empty(t, adapter.sessionState[h.ID].lastAgent,
		"an agent turn writes no resume bookkeeping for the session")
	adapter.mu.Unlock()
}

// TestOpenCodeSendViaServerRecoversReapedSession proves a resumed turn survives
// a reaped provider server: a missing session falls back to a fresh session
// instead of failing the turn.
func TestOpenCodeSendViaServerRecoversReapedSession(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	var mu sync.Mutex
	var created int
	var promptedSession string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/session":
			mu.Lock()
			created++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"oc-fresh"}}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/agent"):
			http.NotFound(w, r)
		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			writeStubResponse(t, w,
				"data: {\"type\":\"session.execution.succeeded\",\"data\":{\"sessionID\":\"oc-fresh\"}}\n\n")
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/prompt"):
			mu.Lock()
			promptedSession = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/session/"), "/prompt")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"m1"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	adapter := NewOpenCodeAdapter(nil)
	h, err := adapter.StartSession(ctx, "board-1", "anthropic/claude-sonnet-4", nil)
	require.NoError(t, err)
	h.Agent = "build"
	h.ProviderSessionID = "oc-reaped"

	workDir := t.TempDir()
	adapter.mu.Lock()
	adapter.servers[workDir] = newOpenCodeServerClient(srv.URL, "")
	adapter.mu.Unlock()

	require.NoError(t, adapter.sendViaServer(ctx, openCodeServerSendRequest{
		handle: h, cfgDir: t.TempDir(), workDir: workDir,
		userMsg: "continue", emit: func(PatchEvent) error { return nil },
	}))

	mu.Lock()
	assert.Equal(t, 1, created, "a missing provider session falls back to a fresh one")
	assert.Equal(t, "oc-fresh", promptedSession)
	mu.Unlock()
	adapter.mu.Lock()
	assert.Equal(t, "oc-fresh", adapter.sessions[h.ID].ProviderSessionID)
	adapter.mu.Unlock()
}

// TestRestrictedDaemonSessionPinsTurn proves the Fabrik MCP registration a
// restricted turn materializes answers for that turn only: the daemon session
// carries the narrow chat surface and the host turn id.
func TestRestrictedDaemonSessionPinsTurn(t *testing.T) {
	daemon := startFakeDaemon(t)
	repo := t.TempDir()
	profile := runtimeProfileFromHandle(SessionHandle{
		HostSessionID: "sess-1", HostTurnID: "turn-7", HostToken: "tok",
		Agent: "canvas", AccessMode: "full", TurnPolicy: TurnPolicyRead,
	})

	entry := fabrikMCPEntryWithProfile(repo, profile, true)
	assert.Equal(t, "remote", entry["type"], "a current daemon serves the restricted turn")

	pinned, ok := daemon.lastSession()
	require.True(t, ok)
	assert.Equal(t, "chat", pinned.RawTools)
	assert.Equal(t, "turn-7", pinned.TurnID)
	assert.Equal(t, "sess-1", pinned.SessionID)
	assert.Equal(t, "tok", pinned.HostToken)

	// A second restricted turn registers its own session instead of reusing the
	// first one's registration.
	next := runtimeProfileFromHandle(withTurn(SessionHandle{
		HostSessionID: "sess-1", HostToken: "tok", Agent: "canvas", AccessMode: "full",
	}, TurnPolicyRead, "turn-8"))
	require.NotEqual(t, profileKey(profile), profileKey(next))
	_ = fabrikMCPEntryWithProfile(repo, next, true)
	fresh, ok := daemon.lastSession()
	require.True(t, ok)
	assert.Equal(t, "turn-8", fresh.TurnID)
	assert.Equal(t, 2, daemon.sessionCount())
}

// TestReleaseRestrictedRuntimeDropsServer keeps the server cache honest: the
// isolated server of a finished restricted turn is closed instead of aging out
// of the LRU in front of a warm regular session.
func TestReleaseRestrictedRuntimeDropsServer(t *testing.T) {
	adapter := NewOpenCodeAdapter(nil)
	workDir := t.TempDir()
	key := openCodeServerKey(workDir, filepath.Join(workDir, "restricted"))
	client := newOpenCodeServerClient("http://127.0.0.1:1", "")

	adapter.mu.Lock()
	adapter.servers[key] = client
	adapter.sessionWork["opencode-sess-1"] = key
	adapter.runtime["opencode-sess-1"] = runtimeSlot{dir: key}
	adapter.turnProvider["opencode-sess-1"] = "oc-restricted"
	adapter.mu.Unlock()

	adapter.releaseRestrictedRuntime("opencode-sess-1")

	adapter.mu.Lock()
	_, hasServer := adapter.servers[key]
	_, hasWork := adapter.sessionWork["opencode-sess-1"]
	_, hasRuntime := adapter.runtime["opencode-sess-1"]
	_, hasTurn := adapter.turnProvider["opencode-sess-1"]
	adapter.mu.Unlock()
	assert.False(t, hasServer, "the isolated server is dropped from the cache")
	assert.False(t, hasWork)
	assert.False(t, hasRuntime)
	assert.False(t, hasTurn)
	assert.False(t, client.alive(), "the isolated server process is stopped")
}

// TestPruneRuntimeProfilesBoundsGrowth keeps the runtime root from growing by
// one directory per question turn.
func TestPruneRuntimeProfilesBoundsGrowth(t *testing.T) {
	root := filepath.Join(t.TempDir(), "opencode-profiles")
	current := filepath.Join(root, "current")
	require.NoError(t, os.MkdirAll(current, 0o750))
	stale := time.Now().Add(-48 * time.Hour)
	for i := 0; i < maxRuntimeProfiles+4; i++ {
		dir := filepath.Join(root, fmt.Sprintf("%012x", i))
		require.NoError(t, os.MkdirAll(dir, 0o750))
		stamp := filepath.Join(dir, "stamp")
		require.NoError(t, os.WriteFile(stamp, []byte("x"), 0o600))
		require.NoError(t, os.Chtimes(dir, stale, stale))
	}

	pruneRuntimeProfiles(root, current)

	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(entries), maxRuntimeProfiles, "old profile dirs must stay bounded")
	assert.DirExists(t, current, "the profile materialized by this turn is never pruned")
}

func TestRuntimeNeverPrunesACPWorkspaceSiblings(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	require.NoError(t, os.Mkdir(project, 0750))
	for i := 0; i < maxRuntimeProfiles+5; i++ {
		require.NoError(t, os.Mkdir(filepath.Join(root, fmt.Sprintf("%012x", i)), 0750))
	}
	dir, err := materializeProviderRuntime(t.TempDir(), "custom", ProviderACP, "board", project, RuntimeProfile{})
	require.NoError(t, err)
	require.Equal(t, project, dir)
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	require.Len(t, entries, maxRuntimeProfiles+6)
}

// TestAgentTurnUsesDistinctAgent proves the agent policy resolves to its own
// provider primary agent on every role, never to the read-only restricted agent
// and never to the session's own role agent.
func TestAgentTurnUsesDistinctAgent(t *testing.T) {
	for _, agent := range []string{"general", "build", "canvas", "discuss", "architect", "dispatch"} {
		h := SessionHandle{
			Agent: agent, AccessMode: "full", Model: "anthropic/claude-sonnet-4",
			TurnPolicy: TurnPolicyAgent,
		}
		resolved := resolveOpenCodeTurnAgent(h)
		assert.Equal(t, openCodeAgentTurnAgent, resolved, agent)
		assert.NotEqual(t, openCodeRestrictedAgent, resolved, agent)
		assert.NotEqual(t, resolveOpenCodeAgent(agent, ""), resolved, agent)
		assert.Equal(t, openCodeAgentTurnAgent, openCodeRunArgsWithOptions(h, AdapterOptions{}, "q")[3], agent)
	}

	// A regular turn keeps the role mapping: the new agent id never leaks there.
	regular := SessionHandle{Agent: "build", AccessMode: "full"}
	assert.Equal(t, "build", resolveOpenCodeTurnAgent(regular))
	assert.Equal(t, "build", openCodeRunArgsWithOptions(regular, AdapterOptions{}, "go")[3])
}

// TestAgentTurnPermissionMatchesRestrictedEnvelope keeps the native envelope of
// an agent turn identical to read/tools: bounded reads plus the Fabrik discovery
// pair, with every command, edit, task and external surface denied.
func TestAgentTurnPermissionMatchesRestrictedEnvelope(t *testing.T) {
	var spec *openCodeAgentSpec
	specs := openCodeCanvasAgentSpecs("board-1", ProviderOpenCode, RuntimeProfile{})
	for i := range specs {
		if specs[i].name == openCodeAgentTurnAgent {
			spec = &specs[i]
		}
	}
	require.NotNil(t, spec, "the agent-policy agent must be materialized with the OpenCode runtime")
	assert.Equal(t, "primary", spec.mode)
	assert.Equal(t, openCodeRestrictedPermission(), spec.perm)

	h := SessionHandle{AccessMode: "full", TurnPolicy: TurnPolicyAgent}
	sessionPerm := openCodeSessionPermission(h)
	assert.Equal(t, "deny", sessionPerm["*"], "the per-turn session denies by default")
	for _, name := range []string{"edit", "write", "patch", "bash", "webfetch", "external_directory", "task"} {
		assert.Equal(t, "deny", sessionPerm[name], name)
	}
	for _, name := range []string{"read", "glob", "grep", "list", "fabrik_search", "fabrik_call"} {
		assert.Equal(t, "allow", sessionPerm[name], name)
	}
}

// TestOpenCodeRunArgsAgentTurn covers the CLI transport: the agent policy runs
// the distinct agent, never auto-approves, starts a fresh provider session and
// carries its own guard instead of the read-only one.
func TestOpenCodeRunArgsAgentTurn(t *testing.T) {
	h := SessionHandle{
		Agent: "build", AccessMode: "full", Model: "anthropic/claude-sonnet-4",
		ProviderSessionID: "ses-regular", TurnPolicy: TurnPolicyAgent,
	}
	args := openCodeRunArgsWithOptions(h, AdapterOptions{}, "git commit everything grouped logically")
	joined := strings.Join(args, " ")

	assert.Contains(t, joined, "--agent "+openCodeAgentTurnAgent)
	assert.NotContains(t, joined, "--agent "+openCodeRestrictedAgent)
	assert.NotContains(t, joined, "--auto")
	assert.NotContains(t, joined, "ses-regular", "an agent turn starts a fresh provider session")
	assert.Contains(t, joined, agentTurnGuard)
	assert.NotContains(t, joined, restrictedTurnGuard)
	assert.NotContains(t, joined, "Prepare the change and build locally")
	assert.NotContains(t, joined, "## Delegation rules")

	// A stray auto-approval or session flag never reaches an agent turn.
	opts := AdapterOptions{ExtraArgs: []string{"--auto", "--agent", "build", "-s", "ses-regular", "--log-level", "info"}}
	assert.Equal(t, []string{"--log-level", "info"}, openCodeExtraArgs(h, opts))
}

// TestAgentTurnPromptIsTailoredAndNotReadOnly proves the agent turn's prompt
// reads the request in context, names the Fabrik operations in its tailored
// system prompt, and never frames the turn as a read-only answer, delegation or
// mandatory next step.
func TestAgentTurnPromptIsTailoredAndNotReadOnly(t *testing.T) {
	h := SessionHandle{
		Agent: "build", AccessMode: "read-only", TurnPolicy: TurnPolicyAgent,
		HostSessionID: "sess-1", SubagentModels: map[string]string{"builder": "cursor:composer-1"},
		NativeSubagentsBlocked: true, HasAllowedSubagents: true, AllowedSubagents: []string{"builder"},
	}
	for _, prompt := range []string{
		buildOpenCodePrompt(h, "commit everything"),
		buildResumePrompt(h, "commit everything", true),
	} {
		assert.Contains(t, prompt, agentTurnGuard)
		assert.NotContains(t, prompt, restrictedTurnGuard)
		assert.NotContains(t, prompt, "Access is read-only for this session",
			"a read-only session setting never reframes the agent turn")
		assert.NotContains(t, prompt, "## Delegation rules")
		assert.NotContains(t, prompt, "subagent_run")
		assert.NotContains(t, prompt, "Prepare the change and build locally")
		assert.True(t, strings.HasSuffix(prompt, "commit everything"))
	}

	first := buildOpenCodePrompt(h, "commit everything")
	assert.NotContains(t, first, "Follow your Build agent instructions",
		"the role instructions must not replace the tailored agent-turn framing")

	// The tailored system prompt of the materialized agent names every operation
	// the turn may request, so the prompt text itself stays short.
	for _, operation := range []string{"git_inspect", "git_commit", "git_fetch", "git_pull", "git_push", "local_build", "implement"} {
		assert.Contains(t, openCodeAgentTurnPrompt, operation,
			"the agent must know the operation it may request")
	}
	assert.Contains(t, openCodeAgentTurnPrompt, "Evidence is an exact quote from the user's latest message")
	assert.NotContains(t, openCodeAgentTurnPrompt, "restricted to answering")
	assert.Contains(t, openCodeAgentTurnPrompt, "do not propose a child agent")

	// The restricted prompt no longer demands a next-step suggestion.
	assert.NotContains(t, restrictedTurnGuard+openCodeRestrictedPrompt, "Prepare the change and build locally")
	assert.Contains(t, openCodeRestrictedPrompt, "reply without a suggested next action")
}

// TestAgentTurnProfileIsPerTurn keeps the agent turn isolated: its own runtime
// profile, the chat discovery surface, no skill bodies, and a per-turn MCP
// binding carrying the host session and turn.
func TestAgentTurnProfileIsPerTurn(t *testing.T) {
	base := SessionHandle{
		HostSessionID: "sess-1", HostTurnID: "turn-1", Agent: "build", AccessMode: "full",
		EnabledSkills: []string{"deploy"}, SkillBodies: map[string]string{"deploy": "run it"},
	}
	regular := runtimeProfileFromHandle(base)
	agentTurn := runtimeProfileFromHandle(withTurn(base, TurnPolicyAgent, "turn-1"))
	readTurn := runtimeProfileFromHandle(withTurn(base, TurnPolicyRead, "turn-1"))
	nextTurn := runtimeProfileFromHandle(withTurn(base, TurnPolicyAgent, "turn-2"))

	require.NotEqual(t, profileKey(regular), profileKey(agentTurn), "an agent turn is isolated")
	require.NotEqual(t, profileKey(readTurn), profileKey(agentTurn), "agent and read policies differ")
	require.NotEqual(t, profileKey(agentTurn), profileKey(nextTurn),
		"a second agent turn must not inherit the previous MCP registration")

	assert.Equal(t, "chat", agentTurn.toolSpec())
	assert.Equal(t, TurnPolicyAgent, agentTurn.turnPolicy())
	assert.Empty(t, agentTurn.EnabledSkills, "an agent turn never loads skill instructions")
	assert.Empty(t, agentTurn.SkillBodies)

	env := strings.Join(runtimeEnvFor(ProviderOpenCode, t.TempDir(), "", agentTurn), "\n")
	assert.Contains(t, env, "FABRIK_MCP_TOOLS=chat")
	assert.Contains(t, env, "FABRIK_SESSION_ID=sess-1")
	assert.Contains(t, env, "FABRIK_TURN_ID=turn-1")
}

// TestOpenCodeRuntimeShipsAgentTurnAgent proves both materialized OpenCode
// configs carry the agent-policy agent next to the restricted one.
func TestOpenCodeRuntimeShipsAgentTurnAgent(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	dir, _, err := MaterializeRuntimeWithProfile(
		context.Background(), ProviderOpenCode, "board-1", "", runtimeProfileFromHandle(SessionHandle{
			HostSessionID: "sess-1", HostTurnID: "turn-1", Agent: "build", TurnPolicy: TurnPolicyAgent,
		}),
	)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	require.NoError(t, err)
	var cfg struct {
		Agent map[string]struct {
			Mode       string         `json:"mode"`
			Prompt     string         `json:"prompt"`
			Permission map[string]any `json:"permission"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(raw, &cfg))
	agentTurn, ok := cfg.Agent[openCodeAgentTurnAgent]
	require.True(t, ok, "the agent-policy agent must be in the provider config")
	assert.Equal(t, "primary", agentTurn.Mode)
	assert.Equal(t, "deny", agentTurn.Permission["*"])
	assert.Equal(t, "deny", agentTurn.Permission["bash"])
	assert.Equal(t, "deny", agentTurn.Permission["edit"])
	assert.Equal(t, map[string]any{"*": "deny"}, agentTurn.Permission["task"])
	assert.Equal(t, "allow", agentTurn.Permission["read"].(map[string]any)["*"])
	assert.Contains(t, agentTurn.Prompt, "fabrik_call")
	assert.Contains(t, agentTurn.Prompt, "git_commit")
	assert.NotContains(t, agentTurn.Prompt, "restricted to answering")

	_, stillRestricted := cfg.Agent[openCodeRestrictedAgent]
	require.True(t, stillRestricted, "the read-only turn agent must stay available")

	overrideRaw, err := os.ReadFile(filepath.Join(dir, "override.json"))
	require.NoError(t, err)
	assert.Contains(t, string(overrideRaw), `"`+openCodeAgentTurnAgent+`"`)
	var override struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
			Prompt     string         `json:"prompt"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(overrideRaw, &override))
	assert.Equal(t, "deny", override.Agent[openCodeAgentTurnAgent].Permission["*"])
	assert.Contains(t, override.Agent[openCodeAgentTurnAgent].Prompt, "fabrik_call",
		"the compact override carries the inline prompt of the agent turn")

	agentFile, err := os.ReadFile(filepath.Join(dir, ".opencode", "agents", openCodeAgentTurnAgent+".md"))
	require.NoError(t, err)
	assert.Contains(t, string(agentFile), "mode: primary")
}

// TestAgentTurnIgnoresOldStraySettings keeps host settings from widening an
// agent turn: an explicit subagent allowlist, skill or fast-model setting never
// re-enables native delegation or skill instructions.
func TestAgentTurnIgnoresOldStraySettings(t *testing.T) {
	h := SessionHandle{
		Agent: "build", AccessMode: "full", TurnPolicy: TurnPolicyAgent,
		AllowedSubagents: []string{"explore", "builder"}, HasAllowedSubagents: true,
		EnabledSkills: []string{"deploy"}, SkillBodies: map[string]string{"deploy": "run it"},
		FastModel: "fast-1", SubagentDepth: 1,
	}
	profile := runtimeProfileFromHandle(h)
	assert.True(t, profile.restricted(), "an agent turn keeps the restricted profile shape")
	assert.Equal(t, "chat", profile.toolSpec())
	assert.Empty(t, profile.EnabledSkills)

	prompt := buildOpenCodePrompt(h, "ship it")
	assert.NotContains(t, prompt, "## Delegation rules")
	assert.NotContains(t, prompt, "deploy")
}

// withTurn returns a copy of h with the per-turn policy and turn id set.
func withTurn(h SessionHandle, policy, turnID string) SessionHandle {
	h.TurnPolicy = policy
	h.HostTurnID = turnID
	return h
}

// TestOpenCodeRestrictedPermissionAllowsRenderHTML keeps the display tool on
// both restricted permission payloads: the agent envelope and the flat session
// payload, under the provider's server-prefixed name. It is one allow among a
// still deny-by-default map.
func TestOpenCodeRestrictedPermissionAllowsRenderHTML(t *testing.T) {
	for name, perm := range map[string]map[string]any{
		"agent":   openCodeRestrictedPermission(),
		"session": openCodeRestrictedSessionPermission(),
	} {
		assert.Equal(t, "allow", perm["fabrik_chat_render_html"], name)
		assert.Equal(t, "allow", perm["chat_render_html"], name)
		assert.Equal(t, "deny", perm["*"], "%s keeps the deny-by-default wildcard", name)
		assert.Equal(t, "deny", perm["edit"], name)
		assert.Equal(t, "deny", perm["bash"], name)
	}
	assert.Contains(t, restrictedToolNames, "fabrik_chat_render_html")
	assert.Contains(t, restrictedToolNames, "chat_render_html")
}

// TestRestrictedTurnGuardMentionsDisplayTool keeps the prompt honest: the guard
// still forbids native work while naming the one tool a restricted turn keeps.
func TestRestrictedTurnGuardMentionsDisplayTool(t *testing.T) {
	assert.Contains(t, restrictedTurnGuard, "chat_render_html")
	assert.Contains(t, restrictedTurnGuard, "This turn is restricted to answering")
}
