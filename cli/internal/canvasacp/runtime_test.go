package canvasacp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestMaterializeRuntimeOpenCode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	dir, cleanup, err := MaterializeRuntime(context.Background(), ProviderOpenCode, "board-1", "")
	require.NoError(t, err)
	require.NotNil(t, cleanup)
	t.Cleanup(cleanup)
	cfg := filepath.Join(dir, "opencode.json")
	require.FileExists(t, cfg)
	raw, err := os.ReadFile(cfg)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"default_agent": "general"`)
	assert.Contains(t, string(raw), `"canvas-writer"`)
	assert.Contains(t, string(raw), `"FABRIK_MCP_TOOLS": "all"`)
	assert.Contains(t, string(raw), `"FABRIK_MCP_AGENT": "1"`)
	assert.Contains(t, string(raw), `"external_directory": "allow"`)
	allCanvasAgents := []string{
		"general", "canvas", "discuss", "architect", "dispatch",
		"canvas-planner", "canvas-tasks", "canvas-fabrik", "canvas-writer", "canvas-context", "canvas-queue",
	}
	for _, id := range allCanvasAgents {
		assert.Contains(t, string(raw), `"`+id+`"`, id)
	}
	var parsed struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
			Mode       string         `json:"mode"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(raw, &parsed))
	for _, primary := range CanvasPrimaryAgents {
		assert.Equal(t, "primary", parsed.Agent[primary].Mode, primary)
		assert.Equal(t, "allow", parsed.Agent[primary].Permission["external_directory"], primary)
		if primary == "build" || primary == "general" {
			// Build and general are the code-executing primary agents, so edit/bash are allowed.
			assert.Equal(t, "allow", parsed.Agent[primary].Permission["edit"], primary)
			assert.Equal(t, "allow", parsed.Agent[primary].Permission["bash"], primary)
			continue
		}
		assert.Equal(t, "deny", parsed.Agent[primary].Permission["edit"], primary)
		assert.Equal(t, "deny", parsed.Agent[primary].Permission["bash"], primary)
	}
	for _, sub := range CanvasSubagents {
		assert.Equal(t, "subagent", parsed.Agent[sub].Mode, sub)
		assert.Equal(t, "deny", parsed.Agent[sub].Permission["edit"], sub)
		assert.Equal(t, "deny", parsed.Agent[sub].Permission["bash"], sub)
	}

	overridePath := filepath.Join(dir, "override.json")
	require.FileExists(t, overridePath)
	ovRaw, err := os.ReadFile(overridePath)
	require.NoError(t, err)
	assert.Less(t, len(ovRaw), 10*1024, "compact override must stay well under Windows 32KB env limit")
	assert.Contains(t, string(ovRaw), `"default_agent":"general"`)
	for _, primary := range CanvasPrimaryAgents {
		assert.Contains(t, string(ovRaw), `"`+primary+`"`)
	}
	assert.Contains(t, string(ovRaw), `"mcp"`)
	assert.Contains(t, string(ovRaw), `"fabrik"`)

	for _, name := range allCanvasAgents {
		path := filepath.Join(dir, ".opencode", "agents", name+".md")
		assert.FileExists(t, path)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(raw), "description: \"")
	}
}

func TestResolveFabrikMCPBinHonorsEnv(t *testing.T) {
	fake := filepath.Join(t.TempDir(), "fabrik.exe")
	require.NoError(t, os.WriteFile(fake, []byte("stub"), 0o755))
	t.Setenv("FABRIK_BIN", fake)
	got := resolveFabrikMCPBin("")
	assert.Equal(t, fake, got)
}

func TestWriteFileIfChangedSkipsUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, writeFileIfChanged(path, []byte("hello"), 0o644))
	oldTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(path, oldTime, oldTime))
	require.NoError(t, writeFileIfChanged(path, []byte("hello"), 0o644))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(oldTime), "identical content should not rewrite file")

	require.NoError(t, writeFileIfChanged(path, []byte("world"), 0o644))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "world", string(got))
}

func TestMaterializeRuntimeCursor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	dir, cleanup, err := MaterializeRuntime(context.Background(), ProviderCursor, "board-2", "")
	require.NoError(t, err)
	t.Cleanup(cleanup)
	assert.FileExists(t, filepath.Join(dir, "mcp.json"))
	assert.FileExists(t, filepath.Join(dir, ".cursor-plugin", "plugin.json"))
	allCanvasAgents := append(append([]string(nil), CanvasPrimaryAgents...), CanvasSubagents...)
	for _, name := range allCanvasAgents {
		p := filepath.Join(dir, "agents", name+".md")
		assert.FileExists(t, p)
		raw, err := os.ReadFile(p)
		require.NoError(t, err)
		if name == "build" {
			// Build is the code-executing primary agent, so it is not readonly.
			assert.Contains(t, string(raw), "readonly: false", name)
			continue
		}
		if name == "general" {
			// General is full-capability: the readonly marker is omitted.
			assert.NotContains(t, string(raw), "readonly", name)
			continue
		}
		assert.Contains(t, string(raw), "readonly: true", name)
	}
	workspace := filepath.Join(filepath.Dir(dir), "cursor-workspace")
	assert.DirExists(t, workspace)
}

func TestMaterializeRuntimeAntigravity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	dir, cleanup, err := MaterializeRuntime(context.Background(), ProviderAntigravity, "board-3", "")
	require.NoError(t, err)
	t.Cleanup(cleanup)
	mcpCfg := filepath.Join(dir, ".agents", "mcp_config.json")
	assert.FileExists(t, mcpCfg)
	mcpRaw, err := os.ReadFile(mcpCfg)
	require.NoError(t, err)
	assert.Contains(t, string(mcpRaw), `"FABRIK_MCP_TOOLS": "all"`)
	assert.Contains(t, string(mcpRaw), `"FABRIK_MCP_AGENT": "1"`)
	for _, name := range CanvasPrimaryAgents {
		p := filepath.Join(dir, ".agents", "agents", name+".md")
		assert.FileExists(t, p)
		raw, err := os.ReadFile(p)
		require.NoError(t, err)
		assert.Contains(t, string(raw), "mainAgent: true", name)
	}
	for _, name := range CanvasSubagents {
		p := filepath.Join(dir, ".agents", "agents", name+".md")
		assert.FileExists(t, p)
		raw, err := os.ReadFile(p)
		require.NoError(t, err)
		assert.Contains(t, string(raw), "mainAgent: false", name)
	}
	workspace := filepath.Join(filepath.Dir(dir), "antigravity-workspace")
	assert.DirExists(t, workspace)
}

func TestOpenCodeSendUsesEnvStreamer(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	probe := NewOpenCodeAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "board-env", "m1", nil)
	require.NoError(t, err)

	var envSeen []string
	fr := &envFake{
		onEnv: func(env []string) {
			envSeen = append([]string(nil), env...)
		},
	}
	fr.Path = map[string]bool{"opencode": true}
	args := openCodeRunArgs(handle, "ping")
	fr.Outputs = map[string]string{fakeCmdKey("opencode", args): `{"reply":"pong"}`}

	a := NewOpenCodeAdapter(fr)
	a.sessions[handle.ID] = handle
	ch, err := a.Send(ctx, handle, "ping")
	require.NoError(t, err)
	for range ch {
	}
	foundMCP, foundAgent, foundOC, foundContent := false, false, false, false
	for _, e := range envSeen {
		if e == "FABRIK_MCP_TOOLS=all" {
			foundMCP = true
		}
		if e == "FABRIK_MCP_AGENT=1" {
			foundAgent = true
		}
		if strings.HasPrefix(e, "OPENCODE_CONFIG=") {
			foundOC = true
		}
		if strings.HasPrefix(e, "OPENCODE_CONFIG_CONTENT=") {
			foundContent = true
			assert.Contains(t, e, `"default_agent":"general"`)
			assert.Less(t, len(e), 12*1024)
		}
	}
	assert.True(t, foundMCP)
	assert.True(t, foundAgent)
	assert.True(t, foundOC)
	assert.True(t, foundContent)
}

type envFake struct {
	onEnv func([]string)
	exec.Fake
}

func (f *envFake) RunStreamEnv(
	ctx context.Context, dir string, env []string, name string, onChunk func(string) error, args ...string,
) (string, error) {
	if f.onEnv != nil {
		f.onEnv(env)
	}
	return f.Fake.RunStreamEnv(ctx, dir, env, name, onChunk, args...)
}

func TestMaterializeRuntimeWithProfileOpenCodeCursorAntigravity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	profile := RuntimeProfile{
		Agent:               "orchestrator",
		AllowedSubagents:    []string{"explore", "builder", "tester"},
		HasAllowedSubagents: true,
		FastModel:           "fast-tier-1",
		SubagentModels: map[string]string{
			"builder": "anthropic/claude-sonnet-4-5",
			"tester":  "fast",
		},
	}

	ocDir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderOpenCode, "board-p", "", profile)
	require.NoError(t, err)
	assert.Contains(t, ocDir, "opencode-profiles")
	ocRaw, err := os.ReadFile(filepath.Join(ocDir, "opencode.json"))
	require.NoError(t, err)
	var ocParsed struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
			Model      string         `json:"model"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(ocRaw, &ocParsed))
	orchTask, ok := ocParsed.Agent["orchestrator"].Permission["task"].(map[string]any)
	require.True(t, ok, "orchestrator task permission should be an object")
	assert.Equal(t, "deny", orchTask["*"])
	assert.Equal(t, "allow", orchTask["explore"])
	assert.Equal(t, "allow", orchTask["builder"])
	assert.Equal(t, "allow", orchTask["tester"])
	assert.NotContains(t, orchTask, "reviewer")
	assert.Equal(t, "fast-tier-1", ocParsed.Agent["explore"].Model)
	assert.Equal(t, "anthropic/claude-sonnet-4-5", ocParsed.Agent["builder"].Model)
	assert.Equal(t, "fast-tier-1", ocParsed.Agent["tester"].Model)
	bldrMD, err := os.ReadFile(filepath.Join(ocDir, ".opencode", "agents", "builder.md"))
	require.NoError(t, err)
	assert.Contains(t, string(bldrMD), `model: "anthropic/claude-sonnet-4-5"`)
	ovRaw, err := os.ReadFile(filepath.Join(ocDir, "override.json"))
	require.NoError(t, err)
	assert.Less(t, len(ovRaw), 10*1024)

	cuDir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderCursor, "board-p", "", profile)
	require.NoError(t, err)
	assert.Contains(t, cuDir, "cursor-profiles")
	assert.FileExists(t, filepath.Join(cuDir, "agents", "orchestrator.md"))
	assert.FileExists(t, filepath.Join(cuDir, "agents", "explore.md"))
	assert.FileExists(t, filepath.Join(cuDir, "agents", "builder.md"))
	cuBldr, err := os.ReadFile(filepath.Join(cuDir, "agents", "builder.md"))
	require.NoError(t, err)
	assert.Contains(t, string(cuBldr), "model: anthropic/claude-sonnet-4-5")
	cuExp, err := os.ReadFile(filepath.Join(cuDir, "agents", "explore.md"))
	require.NoError(t, err)
	assert.Contains(t, string(cuExp), "model: fast-tier-1")
	assert.NoFileExists(t, filepath.Join(cuDir, "agents", "reviewer.md"))
	assert.Equal(t, filepath.Join(home, "canvas-runtime", "cursor-workspace"), cursorWorkspaceDir(cuDir))

	agDir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderAntigravity, "board-p", "", profile)
	require.NoError(t, err)
	assert.Contains(t, agDir, "antigravity-profiles")
	assert.FileExists(t, filepath.Join(agDir, ".agents", "agents", "orchestrator.md"))
	assert.FileExists(t, filepath.Join(agDir, ".agents", "agents", "explore.md"))
	agBldr, err := os.ReadFile(filepath.Join(agDir, ".agents", "agents", "builder.md"))
	require.NoError(t, err)
	assert.Contains(t, string(agBldr), `model: "anthropic/claude-sonnet-4-5"`)
	assert.NoFileExists(t, filepath.Join(agDir, ".agents", "agents", "security.md"))
	assert.Equal(t, filepath.Join(home, "canvas-runtime", "antigravity-workspace"), antigravityWorkspaceDir(agDir))
	assert.NotEqual(t,
		openCodeServerKey("/repo", filepath.Join(home, "canvas-runtime", "opencode")),
		openCodeServerKey("/repo", ocDir))

	clDir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderClaude, "board-p", "", profile)
	require.NoError(t, err)
	assert.Contains(t, clDir, "claude-profiles")
	assert.FileExists(t, filepath.Join(clDir, ".claude-plugin", "plugin.json"))
	assert.FileExists(t, filepath.Join(clDir, "mcp.json"))
	assert.FileExists(t, filepath.Join(clDir, "agents", "orchestrator.md"))
	assert.FileExists(t, filepath.Join(clDir, "agents", "explore.md"))
	clBldr, err := os.ReadFile(filepath.Join(clDir, "agents", "builder.md"))
	require.NoError(t, err)
	assert.Contains(t, string(clBldr), "model: anthropic/claude-sonnet-4-5")
	assert.NoFileExists(t, filepath.Join(clDir, "agents", "security.md"))
	assert.Equal(t, filepath.Join(home, "canvas-runtime", "claude-workspace"), claudeWorkspaceDir(clDir))
}

// General is full-capability: Claude omits disallowedTools on general.md
// while canvas.md keeps its non-code deny-list, and Cursor marks general.md
// as code-editing (readonly omitted).
func TestGeneralAgentRuntimeFilesClaudeCursor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)

	clDir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderClaude, "board-g", "", RuntimeProfile{})
	require.NoError(t, err)
	generalRaw, err := os.ReadFile(filepath.Join(clDir, "agents", "general.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(generalRaw), "disallowedTools", "general.md must allow edits")
	canvasRaw, err := os.ReadFile(filepath.Join(clDir, "agents", "canvas.md"))
	require.NoError(t, err)
	assert.Contains(t, string(canvasRaw), "disallowedTools", "canvas.md keeps its non-code deny-list")
	verifyRaw, err := os.ReadFile(filepath.Join(clDir, "agents", "queue-verify.md"))
	require.NoError(t, err)
	assert.Contains(t, string(verifyRaw), "disallowedTools")

	cuDir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderCursor, "board-g", "", RuntimeProfile{})
	require.NoError(t, err)
	cuGeneral, err := os.ReadFile(filepath.Join(cuDir, "agents", "general.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(cuGeneral), "readonly", "general.md omits the readonly marker")
	cuCanvas, err := os.ReadFile(filepath.Join(cuDir, "agents", "canvas.md"))
	require.NoError(t, err)
	assert.Contains(t, string(cuCanvas), "readonly: true")
}

// TestOrderedFabrikMCPCandidatesIncludesNestedCli covers the `wails3 dev`
// layout: gui/bin/fabrik-gui.exe sits two levels below the repo root, so the
// checkout CLI resolves to <exeDir>/../../cli/fabrik[.exe].
func TestOrderedFabrikMCPCandidatesIncludesNestedCli(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	want := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "..", "cli", fabrikBinBaseName()))
	assert.Contains(t, orderedFabrikMCPCandidates(""), want)
}

func TestFabrikBinEnvOverridesPropagatesResolvedBin(t *testing.T) {
	binDir := t.TempDir()
	bin := filepath.Join(binDir, fabrikBinBaseName())
	require.NoError(t, os.WriteFile(bin, []byte("stub"), 0o755))
	t.Setenv("FABRIK_BIN", bin)
	abs, err := filepath.Abs(bin)
	require.NoError(t, err)
	oldPath := filepath.Join(t.TempDir(), "bin") + string(os.PathListSeparator) + "/usr/bin"
	t.Setenv("PATH", oldPath)

	env := fabrikBinEnvOverrides("")
	assert.Contains(t, env, "FABRIK_BIN="+abs)
	assert.Contains(t, env, "PATH="+filepath.Dir(abs)+string(os.PathListSeparator)+oldPath)

	// Already-first PATH entry must not be duplicated.
	t.Setenv("PATH", filepath.Dir(abs)+string(os.PathListSeparator)+oldPath)
	env = fabrikBinEnvOverrides("")
	assert.Contains(t, env, "FABRIK_BIN="+abs)
	for _, kv := range env {
		assert.False(t, strings.HasPrefix(kv, "PATH="), "PATH must stay untouched when already first: %v", env)
	}
}

func TestRuntimeEnvForPropagatesFabrikBin(t *testing.T) {
	binDir := t.TempDir()
	bin := filepath.Join(binDir, fabrikBinBaseName())
	require.NoError(t, os.WriteFile(bin, []byte("stub"), 0o755))
	t.Setenv("FABRIK_BIN", bin)
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	env := runtimeEnvFor(ProviderClaude, t.TempDir(), "")
	assert.Contains(t, env, "FABRIK_MCP_TOOLS=all")
	assert.Contains(t, env, FabrikMCPAgentEnv+"=1")
	assert.Contains(t, env, "FABRIK_BIN="+bin)
	prefixed := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			prefixed = strings.HasPrefix(kv, "PATH="+binDir+string(os.PathListSeparator))
		}
	}
	assert.True(t, prefixed, "expected PATH to be prefixed with the fabrik CLI dir: %v", env)
}

// TestDisplayMCPConfigOnlyRenderTool pins the shape of the display config a
// restricted Claude turn loads: one stdio Fabrik server whose only tool is the
// chat_render_html display tool. No external server, no shared-daemon URL and
// no other Fabrik surface may ride along.
func TestDisplayMCPConfigOnlyRenderTool(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	dir := t.TempDir()
	profile := runtimeProfileFromHandle(SessionHandle{
		TurnPolicy: TurnPolicyRead, Agent: "build", AccessMode: "full",
		HostSessionID: "chat-1", HostTurnID: "turn-1", HostBoardID: "board-1",
		RepoPath: home,
	})

	path, err := writeDisplayMCPConfig(dir, home, profile)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, displayMCPConfigFile), path)
	require.FileExists(t, path)

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc struct {
		MCPServers map[string]struct {
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.Len(t, doc.MCPServers, 1, "the display config holds exactly one server: %s", raw)
	srv, ok := doc.MCPServers["fabrik"]
	require.True(t, ok, "the one server is fabrik: %s", raw)

	require.Equal(t, "chat_render_html", srv.Env["FABRIK_MCP_TOOLS"], "only the display tool is exposed")
	require.Equal(t, "1", srv.Env[FabrikMCPAgentEnv])
	require.Equal(t, "chat-1", srv.Env["FABRIK_SESSION_ID"], "the display tool stores into this chat session")
	require.Equal(t, "turn-1", srv.Env["FABRIK_TURN_ID"])
	require.NotEmpty(t, srv.Command)
	require.Equal(t, []string{"mcp", "--standalone"}, srv.Args)
	require.Empty(t, srv.URL, "a display server never rides the shared daemon URL")
	require.Empty(t, srv.Headers)
}

// TestDisplayMCPConfigSkippedWhenFabrikDisabled keeps a disabled Fabrik MCP
// disabled: nothing is written and no path is returned.
func TestDisplayMCPConfigSkippedWhenFabrikDisabled(t *testing.T) {
	dir := t.TempDir()
	profile := runtimeProfileFromHandle(SessionHandle{
		TurnPolicy: TurnPolicyRead, MCPOverrides: map[string]bool{"fabrik": false},
	})
	path, err := writeDisplayMCPConfig(dir, "", profile)
	require.NoError(t, err)
	require.Empty(t, path)
	require.NoFileExists(t, filepath.Join(dir, displayMCPConfigFile))
}

// TestClaudeRuntimeWritesDisplayConfig keeps the writer wired into the Claude
// runtime: a restricted profile materializes mcp-display.json next to mcp.json.
func TestClaudeRuntimeWritesDisplayConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	profile := runtimeProfileFromHandle(SessionHandle{
		TurnPolicy: TurnPolicyRead, Agent: "build", AccessMode: "full",
		HostSessionID: "chat-1", HostTurnID: "turn-1", HostBoardID: "board-1",
	})
	dir, cleanup, err := MaterializeRuntimeWithProfile(
		context.Background(), ProviderClaude, "board-1", home, profile,
	)
	require.NoError(t, err)
	t.Cleanup(cleanup)
	require.FileExists(t, filepath.Join(dir, "mcp.json"))
	require.FileExists(t, filepath.Join(dir, displayMCPConfigFile))
}

// TestRuntimeHasNoVisualizeAgent pins the removal of the visualize subagent:
// the allow-list, the OpenCode agent specs and the materialized config carry no
// visualize entry. Visuals go through chat_render_html on the primary agent.
func TestRuntimeHasNoVisualizeAgent(t *testing.T) {
	require.NotContains(t, CanvasSubagents, "visualize")
	for _, spec := range openCodeCanvasAgentSpecs("board-1", ProviderOpenCode, RuntimeProfile{}) {
		require.NotEqual(t, "visualize", spec.name)
	}
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	dir, cleanup, err := MaterializeRuntime(context.Background(), ProviderOpenCode, "board-1", "")
	require.NoError(t, err)
	t.Cleanup(cleanup)
	raw, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	require.NoError(t, err)
	require.NotContains(t, string(raw), "visualize")
}
