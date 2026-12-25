package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// clearSessionEnv removes the process-global FABRIK_* values the session config
// is meant to replace, so each test proves isolation through SessionConfig.
func clearSessionEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"FABRIK_MCP_TOOLS", "FABRIK_TRIM2_MODE", "FABRIK_MEMORY_DIR", "FABRIK_CANVAS_DIR",
		"FABRIK_MCP_AGENT", "FABRIK_HOST_TOKEN", "FABRIK_BOARD_ID", "FABRIK_SESSION_ID",
		"FABRIK_TURN_ID", "FABRIK_REPO_PATH", "FABRIK_PARENT_PROVIDER", "FABRIK_PARENT_AGENT",
		"FABRIK_ACCESS_MODE", "FABRIK_ALLOWED_SUBAGENTS", "FABRIK_SUBAGENT_MODELS",
		"FABRIK_FAST_SUBAGENT_MODEL", "FABRIK_SUBAGENT_DEPTH",
	} {
		t.Setenv(name, "")
	}
}

// initSessionRepo creates a temp git repo with a Fabrik issue store holding one
// ready issue.
func initSessionRepo(t *testing.T, title string) string {
	t.Helper()
	repo := t.TempDir()
	cmd := osexec.CommandContext(t.Context(), "git", "init", repo)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("git unavailable for session isolation test: %v (%s)", err, string(out))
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

// normPath canonicalizes a repo path so the value a handler resolves compares
// equal to the temp dir the test created: EvalSymlinks resolves /var to
// /private/var on macOS and 8.3 short names (RUNNER~1) to their long form on
// Windows, then separators and drive casing are normalized.
func normPath(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return strings.ToLower(filepath.ToSlash(filepath.Clean(p)))
}

// samePath reports whether want and got name the same location on this OS.
func samePath(want, got string) bool {
	return normPath(want) == normPath(got)
}

// callSessionTool calls one tool on cs and returns its JSON result body.
func callSessionTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.False(t, res.IsError, "%s: %s", name, toolResultJSON(t, res))
	return toolResultJSON(t, res)
}

// newSessionClient connects an independent client session to srv.
func newSessionClient(ctx context.Context, srv *mcp.Server) (*mcp.ClientSession, error) {
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "session-isolation-client", Version: "1"}, nil)
	cs, err := c.Connect(ctx, ct, nil)
	if err != nil {
		closeQuiet(ss)
		return nil, err
	}
	return cs, nil
}

func TestParseToolsSpec(t *testing.T) {
	assert.Equal(t, append([]string(nil), defaultTools...), ParseToolsSpec(""))
	assert.Equal(t, allTools(), ParseToolsSpec("all"))
	assert.Equal(t, allTools(), ParseToolsSpec(" ALL "))
	assert.Equal(t, []string{"mem_save", "issue_ready"}, ParseToolsSpec("mem_save, not_a_tool,issue_ready,"))
	assert.Empty(t, ParseToolsSpec("not_a_tool"))
}

func TestSessionConfigFromEnvReadsFABRIK(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "mem_save,issue_ready")
	t.Setenv("FABRIK_TRIM2_MODE", "balanced")
	t.Setenv("FABRIK_MEMORY_DIR", "/memory")
	t.Setenv("FABRIK_CANVAS_DIR", "/canvas")
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "host-token")
	t.Setenv("FABRIK_BOARD_ID", "board-1")
	t.Setenv("FABRIK_SESSION_ID", "session-1")
	t.Setenv("FABRIK_TURN_ID", "turn-1")
	t.Setenv("FABRIK_REPO_PATH", "/repo")
	t.Setenv("FABRIK_PARENT_PROVIDER", "opencode")
	t.Setenv("FABRIK_PARENT_AGENT", "chat")
	t.Setenv("FABRIK_ACCESS_MODE", "read-only")
	t.Setenv("FABRIK_ALLOWED_SUBAGENTS", "explore, Tester")
	t.Setenv("FABRIK_SUBAGENT_MODELS", `{"builder":"cursor:composer-2"}`)
	t.Setenv("FABRIK_FAST_SUBAGENT_MODEL", "claude:haiku")
	t.Setenv("FABRIK_SUBAGENT_DEPTH", "1")

	cfg := SessionConfigFromEnv()
	wd, err := os.Getwd()
	require.NoError(t, err)
	assert.Equal(t, wd, cfg.Cwd)
	assert.Equal(t, "mem_save,issue_ready", cfg.RawTools)
	assert.Equal(t, []string{"mem_save", "issue_ready"}, enabledToolNamesForConfig(cfg))
	assert.Equal(t, "balanced", cfg.Trim2Mode)
	assert.Equal(t, "/memory", cfg.MemoryDir)
	assert.Equal(t, "/canvas", cfg.CanvasDir)
	assert.True(t, cfg.IsMCPAgent)
	assert.Equal(t, "host-token", cfg.HostToken)
	assert.Equal(t, "board-1", cfg.BoardID)
	assert.Equal(t, "session-1", cfg.SessionID)
	assert.Equal(t, "turn-1", cfg.TurnID)
	assert.Equal(t, "/repo", cfg.RepoPath)
	assert.Equal(t, "opencode", cfg.ParentProvider)
	assert.Equal(t, "chat", cfg.ParentAgent)
	assert.Equal(t, "read-only", cfg.AccessMode)
	assert.True(t, cfg.HasAllowedSubagents)
	assert.Equal(t, []string{"explore", "tester"}, cfg.AllowedSubagents)
	assert.Equal(t, map[string]string{"builder": "cursor:composer-2"}, cfg.SubagentModels)
	assert.Equal(t, "claude:haiku", cfg.FastModel)
	assert.True(t, cfg.HasSubagentDepth)
	assert.Equal(t, 1, cfg.SubagentDepth)
}

func TestEnabledToolNamesForConfig(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "mem_save")

	// An explicit Tools slice wins over RawTools and the environment.
	cfg := SessionConfig{Tools: []string{"issue_ready"}, RawTools: "all"}
	assert.Equal(t, []string{"issue_ready"}, enabledToolNamesForConfig(cfg))
	// RawTools wins over the environment.
	assert.Equal(t, []string{"mem_save", "issue_ready"},
		enabledToolNamesForConfig(SessionConfig{RawTools: "mem_save,issue_ready"}))
	// Nothing set falls back to the process environment, so NewServer() is unchanged.
	assert.Equal(t, []string{"mem_save"}, enabledToolNamesForConfig(SessionConfig{}))
}

func TestSessionCwdFallsBackThroughConfig(t *testing.T) {
	wd, err := os.Getwd()
	require.NoError(t, err)

	got, err := sessionCwd(WithSessionConfig(context.Background(), SessionConfig{Cwd: "  /repo-a  ", RepoPath: "/repo-b"}))
	require.NoError(t, err)
	assert.Equal(t, "/repo-a", got)

	got, err = sessionCwd(WithSessionConfig(context.Background(), SessionConfig{RepoPath: "/repo-b"}))
	require.NoError(t, err)
	assert.Equal(t, "/repo-b", got)

	got, err = sessionCwd(WithSessionConfig(context.Background(), SessionConfig{}))
	require.NoError(t, err)
	assert.Equal(t, wd, got)

	got, err = sessionCwd(context.Background())
	require.NoError(t, err)
	assert.Equal(t, wd, got)
}

func TestSessionConfigFromContext(t *testing.T) {
	_, ok := SessionConfigFromContext(context.Background())
	assert.False(t, ok)

	//nolint:staticcheck // a nil context is a documented no-op, not an error.
	_, ok = SessionConfigFromContext(nil)
	assert.False(t, ok)

	cfg, ok := SessionConfigFromContext(WithSessionConfig(context.Background(), SessionConfig{Cwd: "/repo"}))
	require.True(t, ok)
	assert.Equal(t, "/repo", cfg.Cwd)
}

func TestSessionCwdRejectsUnsafeBoundPaths(t *testing.T) {
	for _, cwd := range []string{"/repo/../escape", "/repo\ncontrol", "/repo\x00nul"} {
		_, err := sessionCwd(WithSessionConfig(context.Background(), SessionConfig{Cwd: cwd}))
		require.Error(t, err, "cwd %q", cwd)
	}
	_, err := sessionCwd(WithSessionConfig(context.Background(), SessionConfig{RepoPath: "/repo/../escape"}))
	require.Error(t, err)

	// A path component that merely contains ".." as a substring is valid.
	got, err := sessionCwd(WithSessionConfig(context.Background(),
		SessionConfig{Cwd: `C:\Users\dev\foo..bar`}))
	require.NoError(t, err)
	assert.Equal(t, `C:\Users\dev\foo..bar`, got)
}

func TestTwoServersResolveTheirOwnRepo(t *testing.T) {
	clearSessionEnv(t)
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	repoA := initSessionRepo(t, "repo-a ready issue")
	repoB := initSessionRepo(t, "repo-b ready issue")

	tools := []string{"mem_current_project", "issue_ready", "sync_status"}
	srvA := NewServerWithConfig(SessionConfig{Cwd: repoA, Tools: tools})
	srvB := NewServerWithConfig(SessionConfig{Cwd: repoB, Tools: tools})
	csA := connectTestClient(t, srvA)
	csB := connectTestClient(t, srvB)

	for _, tc := range []struct {
		name     string
		cs       *mcp.ClientSession
		repo     string
		title    string
		otherOne string
	}{
		{"repoA", csA, repoA, "repo-a ready issue", "repo-b ready issue"},
		{"repoB", csB, repoB, "repo-b ready issue", "repo-a ready issue"},
	} {
		var proj currentProjectOut
		require.NoError(t, json.Unmarshal([]byte(callSessionTool(t, tc.cs, "mem_current_project", nil)), &proj))
		assert.True(t, samePath(tc.repo, proj.Project), "%s: got %q, want %q", tc.name, proj.Project, tc.repo)

		body := callSessionTool(t, tc.cs, "issue_ready", nil)
		assert.Contains(t, body, tc.title, tc.name)
		assert.NotContains(t, body, tc.otherOne, tc.name)

		var status export.RepoSyncStatus
		require.NoError(t, json.Unmarshal([]byte(callSessionTool(t, tc.cs, "sync_status", nil)), &status))
		assert.True(t, samePath(tc.repo, status.RepoRoot), "%s: got %q, want %q", tc.name, status.RepoRoot, tc.repo)
	}
}

func TestConcurrentSessionsResolveTheirOwnRepo(t *testing.T) {
	clearSessionEnv(t)
	repoA := initSessionRepo(t, "concurrent repo-a issue")
	repoB := initSessionRepo(t, "concurrent repo-b issue")

	tools := []string{"mem_current_project"}
	srvA := NewServerWithConfig(SessionConfig{Cwd: repoA, Tools: tools})
	srvB := NewServerWithConfig(SessionConfig{Cwd: repoB, Tools: tools})

	ctx := t.Context()
	const rounds = 6
	errCh := make(chan error, 2*rounds)
	var wg sync.WaitGroup
	for i := range rounds {
		for _, pair := range []struct {
			srv  *mcp.Server
			repo string
		}{{srvA, repoA}, {srvB, repoB}} {
			wg.Add(1)
			go func(i int, srv *mcp.Server, repo string) {
				defer wg.Done()
				cs, err := newSessionClient(ctx, srv)
				if err != nil {
					errCh <- fmt.Errorf("round %d: connect: %w", i, err)
					return
				}
				defer closeQuiet(cs)
				res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "mem_current_project"})
				if err != nil {
					errCh <- fmt.Errorf("round %d: call: %w", i, err)
					return
				}
				raw, err := json.Marshal(res.StructuredContent)
				if err != nil {
					errCh <- fmt.Errorf("round %d: marshal: %w", i, err)
					return
				}
				var proj currentProjectOut
				if err := json.Unmarshal(raw, &proj); err != nil {
					errCh <- fmt.Errorf("round %d: unmarshal: %w", i, err)
					return
				}
				if !samePath(repo, proj.Project) {
					errCh <- fmt.Errorf("round %d: got project %q, want %q", i, proj.Project, repo)
				}
			}(i, pair.srv, pair.repo)
		}
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

func TestSessionConfigOverridesHostEnv(t *testing.T) {
	clearSessionEnv(t)
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "env-token")
	t.Setenv("FABRIK_BOARD_ID", "env-board")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	// The environment still drives a context without a session config.
	assert.True(t, isMCPAgent(context.Background()))

	ctx := WithSessionConfig(context.Background(), SessionConfig{})
	assert.False(t, isMCPAgent(ctx))

	// No host is reachable in the temp canvas dir, so the token check is the
	// observable difference: the session token (empty) wins over the env one.
	_, err := hostQueueDispatch(ctx, "queue.status", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "FABRIK_HOST_TOKEN is not set")

	sessionCtx := WithSessionConfig(context.Background(), SessionConfig{HostToken: "session-token"})
	_, err = hostQueueDispatch(sessionCtx, "queue.status", nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "FABRIK_HOST_TOKEN is not set")
	assert.Contains(t, err.Error(), "host.json")
}

func TestSessionConfigTrim2Mode(t *testing.T) {
	clearSessionEnv(t)
	longText := strings.Join(linesOf(120), "\n")

	res := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: longText}}}
	t.Setenv("FABRIK_TRIM2_MODE", "max")
	maybeTrimMCPResult(WithSessionConfig(context.Background(), SessionConfig{Trim2Mode: "off"}), "mem_context", res)
	assert.Equal(t, longText, firstTextContent(t, res))

	t.Setenv("FABRIK_TRIM2_MODE", "")
	trimmed := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: longText}}}
	maybeTrimMCPResult(WithSessionConfig(context.Background(), SessionConfig{Trim2Mode: "max"}), "mem_context", trimmed)
	assert.Less(t, len(firstTextContent(t, trimmed)), len(longText))
}

// linesOf returns n distinct source-like lines.
func linesOf(n int) []string {
	lines := make([]string, 0, n)
	for i := range n {
		lines = append(lines, fmt.Sprintf("  %3d | func handler%d(ctx context.Context) error { return nil }", i, i))
	}
	return lines
}

func firstTextContent(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	require.NotEmpty(t, res.Content)
	tc, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	return tc.Text
}

func TestSessionConfigDrivesSubagentPolicy(t *testing.T) {
	clearSessionEnv(t)

	readOnly := WithSessionConfig(context.Background(), SessionConfig{AccessMode: "read-only"})
	_, err := SubagentRun(readOnly, subagentRunIn{Agent: "builder", Prompt: "edit files"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires write access")

	allowlisted := WithSessionConfig(context.Background(), SessionConfig{
		HasAllowedSubagents: true, AllowedSubagents: []string{"explore"},
	})
	_, err = SubagentRun(allowlisted, subagentRunIn{Agent: "builder", Prompt: "edit files"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed")

	deep := WithSessionConfig(context.Background(), SessionConfig{HasSubagentDepth: true, SubagentDepth: 2})
	_, err = SubagentRun(deep, subagentRunIn{Agent: "explore", Prompt: "scan"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "recursion depth")

	// Without a session config the environment still drives the same rules.
	t.Setenv("FABRIK_ACCESS_MODE", "read-only")
	_, err = SubagentRun(context.Background(), subagentRunIn{Agent: "builder", Prompt: "edit files"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires write access")
}

func TestRegisterToolsAndResourcesUseEnvConfig(t *testing.T) {
	clearSessionEnv(t)
	t.Setenv("FABRIK_MCP_TOOLS", "mem_save")

	// registerTools/registerWikiResources stay the environment-scoped entry
	// points for standalone callers.
	srv := mcp.NewServer(&mcp.Implementation{Name: "compat", Version: "1"}, nil)
	registerTools(srv, []string{"mem_current_project"})
	registerWikiResources(srv)
	cs := connectTestClient(t, srv)
	assert.Equal(t, []string{"mem_current_project"}, listToolNames(t, cs))
}

func TestWrapToolInjectsEnvSessionConfig(t *testing.T) {
	clearSessionEnv(t)
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())

	// wrapTool snapshots the env-derived config at registration time, and that
	// config pins the process working directory as the session cwd. Owning the
	// cwd with a temp repo keeps the assertion independent of the checkout the
	// test runs in: store.RepoRoot only resolves a project for a git top level
	// that holds .fabrik/issues.db, which a CI checkout does not have.
	repo := initSessionRepo(t, "wrapped env ready issue")
	flushUsageOnCleanup(t)
	t.Chdir(repo)

	h := wrapTool("mem_current_project", handleMemCurrentProject)
	res, out, err := h(context.Background(), nil, struct{}{})
	require.NoError(t, err)
	assert.False(t, res != nil && res.IsError)
	assert.Equal(t, "cwd", out.Source)
	assert.True(t, samePath(repo, out.Project), "got project %q, want %q", out.Project, repo)
}
