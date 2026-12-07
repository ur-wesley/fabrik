package canvasacp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProfileMCPEnvPropagation(t *testing.T) {
	profile := RuntimeProfile{
		ParentProvider:      "opencode",
		ParentAgent:         "orchestrator",
		AccessMode:          "full",
		FastModel:           "fast-x",
		AllowedSubagents:    []string{"explore", "builder"},
		HasAllowedSubagents: true,
		SubagentModels:      map[string]string{"builder": "cursor:composer-1"},
		SubagentDepth:       2,
	}
	entry := fabrikMCPEntryWithProfile("/repo", profile, true)
	env, ok := entry["environment"].(map[string]string)
	require.True(t, ok, "environment must be a string map")
	assert.Equal(t, "opencode", env["FABRIK_PARENT_PROVIDER"])
	assert.Equal(t, "orchestrator", env["FABRIK_PARENT_AGENT"])
	assert.Equal(t, "full", env["FABRIK_ACCESS_MODE"])
	assert.Equal(t, "/repo", env["FABRIK_REPO_PATH"])
	assert.Equal(t, "explore,builder", env["FABRIK_ALLOWED_SUBAGENTS"])
	assert.Equal(t, "fast-x", env["FABRIK_FAST_SUBAGENT_MODEL"])
	assert.Equal(t, "2", env["FABRIK_SUBAGENT_DEPTH"])
	var models map[string]string
	require.NoError(t, json.Unmarshal([]byte(env["FABRIK_SUBAGENT_MODELS"]), &models))
	assert.Equal(t, map[string]string{"builder": "cursor:composer-1"}, models)

	// buildStandardMCPServersMap must carry the same env for Cursor/Claude.
	servers := buildStandardMCPServersMap("/repo", profile)
	fabrik, ok := servers["fabrik"].(map[string]any)
	require.True(t, ok)
	envAny, ok := fabrik["env"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "cursor:composer-1", mustModelMap(t, envAny["FABRIK_SUBAGENT_MODELS"])["builder"])
}

func mustModelMap(t *testing.T, raw string) map[string]string {
	t.Helper()
	var out map[string]string
	require.NoError(t, json.Unmarshal([]byte(raw), &out))
	return out
}

func TestMaterializeOpenCodeCrossProviderSubagentIsolated(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	profile := RuntimeProfile{
		AllowedSubagents:    []string{"explore", "builder", "tester"},
		HasAllowedSubagents: true,
		SubagentModels: map[string]string{
			"builder": "cursor:composer-1",
			"tester":  "opencode:anthropic/claude-sonnet-4-5",
		},
	}
	dir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderOpenCode, "board-x", "", profile)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	require.NoError(t, err)
	var parsed struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
			Model      string         `json:"model"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(raw, &parsed))

	_, hasBuilder := parsed.Agent["builder"]
	assert.False(t, hasBuilder, "cross-provider builder must be omitted from native agent map")
	assert.NoFileExists(t, filepath.Join(dir, ".opencode", "agents", "builder.md"))
	assert.Equal(t, "anthropic/claude-sonnet-4-5", parsed.Agent["tester"].Model,
		"same-provider prefix must be stripped")

	orchTask, ok := parsed.Agent["orchestrator"].Permission["task"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "deny", orchTask["*"])
	assert.Equal(t, "allow", orchTask["explore"])
	assert.Equal(t, "allow", orchTask["tester"])
	assert.NotContains(t, orchTask, "builder", "cross-provider subagent must not be task-allowlisted")

	testerMD, err := os.ReadFile(filepath.Join(dir, ".opencode", "agents", "tester.md"))
	require.NoError(t, err)
	assert.Contains(t, string(testerMD), `model: "anthropic/claude-sonnet-4-5"`)
}

func TestMaterializeCursorCrossProviderSubagentIsolated(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	profile := RuntimeProfile{
		AllowedSubagents:    []string{"builder", "tester"},
		HasAllowedSubagents: true,
		SubagentModels: map[string]string{
			"builder": "opencode:anthropic/claude-sonnet-4-5",
			"tester":  "cursor:composer-1",
		},
	}
	dir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderCursor, "board-c", "", profile)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(dir, "agents", "builder.md"))
	testerMD, err := os.ReadFile(filepath.Join(dir, "agents", "tester.md"))
	require.NoError(t, err)
	assert.Contains(t, string(testerMD), "model: composer-1")
}

func TestMaterializeClaudeCrossProviderSubagentIsolated(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	profile := RuntimeProfile{
		AllowedSubagents:    []string{"builder", "tester"},
		HasAllowedSubagents: true,
		SubagentModels: map[string]string{
			"builder": "cursor:composer-1",
			"tester":  "claude:sonnet",
		},
	}
	dir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderClaude, "board-cl", "", profile)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(dir, "agents", "builder.md"))
	testerMD, err := os.ReadFile(filepath.Join(dir, "agents", "tester.md"))
	require.NoError(t, err)
	assert.Contains(t, string(testerMD), "model: sonnet")
}

func TestBuildOrchestrationPromptSplitsCrossProvider(t *testing.T) {
	h := SessionHandle{
		Provider:            ProviderOpenCode,
		Agent:               "orchestrator",
		BoardID:             "board-1",
		AllowedSubagents:    []string{"explore", "builder"},
		HasAllowedSubagents: true,
		SubagentModels:      map[string]string{"builder": "cursor:composer-1"},
	}
	p := buildOpenCodePrompt(h, "implement the task")
	assert.Contains(t, p, "Enabled Subagents: explore\n")
	assert.NotContains(t, p, "Enabled Subagents: explore, builder")
	assert.Contains(t, p,
		"Cross-Provider Subagents (MUST invoke via Fabrik MCP subagent_run, NOT native task/Agent): builder=cursor:composer-1")
}

func TestChatPromptNotesCrossProviderSubagents(t *testing.T) {
	h := SessionHandle{
		Provider:       ProviderOpenCode,
		Agent:          "general",
		BoardID:        "board-1",
		SubagentModels: map[string]string{"builder": "cursor:composer-1"},
	}
	p := buildOpenCodePrompt(h, "hello")
	assert.Contains(t, p, "subagent_run")
	assert.Contains(t, p, "builder=cursor:composer-1")
}

func TestResumePromptAgentSwitchDirective(t *testing.T) {
	h := SessionHandle{ID: "x", Provider: ProviderOpenCode, BoardID: "b", Agent: "architect"}
	p := buildResumePrompt(h, "next", true)
	assert.Contains(t, p, "Active primary agent switched to architect for this turn.")
	assert.Contains(t, p, "Be the Architect:")
	assert.Contains(t, p, "next")

	// Unchanged agent keeps the resumed prompt clean.
	clean := buildResumePrompt(h, "next")
	assert.NotContains(t, clean, "Active primary agent switched")
}
