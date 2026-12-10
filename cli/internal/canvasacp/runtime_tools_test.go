package canvasacp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaterializeRuntimeWithProfileSkillsAndMCP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)

	profile := RuntimeProfile{
		EnabledSkills:  []string{"tdd", "custom-skill"},
		DisabledSkills: []string{"ponytail"},
		SkillBodies: map[string]string{
			"tdd":          "# TDD\nRed green refactor.",
			"custom-skill": "# Custom\nKeep it minimal.",
		},
		MCPOverrides: map[string]bool{
			"fabrik": true,
			"github": false,
			"linear": true,
		},
		MCPServers: []RuntimeMCPServer{
			{Name: "github", Transport: "stdio", Command: []string{"npx", "mcp-github"}, Enabled: true},
			{Name: "linear", Transport: "http", URL: "https://mcp.linear.app/sse", Enabled: false},
		},
	}

	// OpenCode runtime materializes skills and compact MCP overrides.
	ocDir, cleanup, err := MaterializeRuntimeWithProfile(context.Background(), ProviderOpenCode, "board-1", "", profile)
	require.NoError(t, err)
	t.Cleanup(cleanup)

	assert.FileExists(t, filepath.Join(ocDir, ".opencode", "skills", "tdd.md"))
	assert.FileExists(t, filepath.Join(ocDir, ".opencode", "skills", "custom-skill.md"))
	assert.NoFileExists(t, filepath.Join(ocDir, ".opencode", "skills", "ponytail.md"))

	ovRaw, err := os.ReadFile(filepath.Join(ocDir, "override.json"))
	require.NoError(t, err)
	assert.Less(t, len(ovRaw), 10*1024)
	var ov struct {
		MCP map[string]map[string]any `json:"mcp"`
	}
	require.NoError(t, json.Unmarshal(ovRaw, &ov))
	assert.Equal(t, true, ov.MCP["fabrik"]["enabled"])
	assert.Equal(t, false, ov.MCP["github"]["enabled"])
	assert.Equal(t, true, ov.MCP["linear"]["enabled"])

	// Claude runtime materializes SKILL.md bundles and enabled mcpServers only.
	clDir, cleanupCl, err := MaterializeRuntimeWithProfile(context.Background(), ProviderClaude, "board-1", "", profile)
	require.NoError(t, err)
	t.Cleanup(cleanupCl)
	assert.FileExists(t, filepath.Join(clDir, "skills", "tdd", "SKILL.md"))
	mcpRaw, err := os.ReadFile(filepath.Join(clDir, "mcp.json"))
	require.NoError(t, err)
	var clMCP struct {
		MCPServers map[string]any `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal(mcpRaw, &clMCP))
	assert.Contains(t, clMCP.MCPServers, "fabrik")
	assert.Contains(t, clMCP.MCPServers, "linear")
	assert.NotContains(t, clMCP.MCPServers, "github")

	args := claudeRunArgs(SessionHandle{
		ID:           "c1",
		Provider:     ProviderClaude,
		BoardID:      "board-1",
		Model:        "sonnet",
		MCPOverrides: map[string]bool{"github": false},
	}, "hi", clDir, false)
	assert.Contains(t, args, "mcp__github__*")
}

func TestStreamMetricsCapturesCacheWriteReasoningAndCost(t *testing.T) {
	raw := []byte(`{"type":"result","result":"ok","total_cost_usd":0.042,` +
		`"usage":{"input_tokens":1000,"output_tokens":200,"reasoning_tokens":50,` +
		`"cache_read_input_tokens":400,"cache_creation_input_tokens":300}}`)
	evs := parseStdoutLines(string(raw))
	require.Len(t, evs, 1)
	assert.Equal(t, 1700, evs[0].TokensIn)
	assert.Equal(t, 1700, evs[0].ContextTokens)
	assert.Equal(t, 250, evs[0].TokensOut)
	assert.Equal(t, 50, evs[0].ReasoningTokens)
	assert.Equal(t, 400, evs[0].CacheReadTokens)
	assert.Equal(t, 300, evs[0].CacheWriteTokens)
	assert.InDelta(t, 0.042, evs[0].CostUSD, 1e-9)
}

func TestAppendSessionToolsDirectiveSkipsFabrikFabrikAndSorts(t *testing.T) {
	// fabrik_fabrik (any case) is skipped defensively and output is sorted.
	var sb strings.Builder
	appendSessionToolsDirective(&sb, SessionHandle{MCPOverrides: map[string]bool{
		"zeta": false, "alpha": false, "FABRIK_FABRIK": false, "fabrik": true,
	}})
	out := sb.String()
	assert.Contains(t, out,
		"Disabled MCP servers for this session (do not invoke): alpha, zeta.")
	assert.Contains(t, out, "subagent_run for cross-provider subagents")
	assert.NotContains(t, out, "fabrik_fabrik")
	assert.NotContains(t, out, "FABRIK_FABRIK")
	assert.NotContains(t, out, "third-party")
	assert.Less(t, strings.Index(out, "alpha"), strings.Index(out, "zeta"))

	// A lone fabrik_fabrik override emits nothing.
	var lone strings.Builder
	appendSessionToolsDirective(&lone, SessionHandle{MCPOverrides: map[string]bool{"fabrik_fabrik": false}})
	assert.Empty(t, lone.String())

	// Disabling fabrik itself keeps the plain wording and drops the carve-out.
	var legacy strings.Builder
	appendSessionToolsDirective(&legacy, SessionHandle{MCPOverrides: map[string]bool{"fabrik": false}})
	assert.Contains(t, legacy.String(), "Disabled MCP servers for this session (do not invoke): fabrik.")
	assert.NotContains(t, legacy.String(), "subagent_run")
	assert.NotContains(t, legacy.String(), "third-party")
}
