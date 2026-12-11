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
		"Cross-Provider Subagents (MUST invoke via Fabrik MCP subagent_run, "+
			"NOT native task/Agent): builder=cursor:composer-1")
}

// TestBuildOrchestrationPoolMode guards Task 10 review round 1: in pool mode
// the orchestration block must not advertise native subagent tools that are
// denied at the enforcement layer. Native entries render pool-routed via
// subagent_run instead of an "Enabled Subagents" native list.
func TestBuildOrchestrationPoolMode(t *testing.T) {
	h := SessionHandle{
		Provider:               ProviderOpenCode,
		Agent:                  "orchestrator",
		BoardID:                "board-1",
		AllowedSubagents:       []string{"explore", "builder"},
		HasAllowedSubagents:    true,
		NativeSubagentsBlocked: true,
	}
	p := buildOpenCodePrompt(h, "coordinate the work")
	assert.Contains(t, p, "Enabled Subagents: none (native disabled; delegate via subagent_run)")
	assert.NotContains(t, p, "Enabled Subagents: explore")
	assert.NotContains(t, p, "Enabled Subagents: explore, builder")
	assert.Contains(t, p, "subagent_run")
	assert.Contains(t, p, "explore")
	assert.Contains(t, p, "builder")

	// The build agent path filters to scouts but renders the same pool line.
	build := h
	build.Agent = "build"
	bp := buildOpenCodePrompt(build, "implement the task")
	assert.Contains(t, bp, "Enabled Subagents: none (native disabled; delegate via subagent_run)")
	assert.NotContains(t, bp, "Enabled Subagents: explore")

	// Without the flag the native list stays.
	plain := h
	plain.NativeSubagentsBlocked = false
	assert.Contains(t, buildOpenCodePrompt(plain, "coordinate the work"), "Enabled Subagents: explore")

	// A disabled Fabrik MCP leaves no pool route, so the native list stays
	// even with the flag set.
	off := h
	off.MCPOverrides = map[string]bool{"fabrik": false}
	assert.Contains(t, buildOpenCodePrompt(off, "coordinate the work"), "Enabled Subagents: explore")
}

// TestOpenCodeAgentTaskKeptWhenFabrikMCPDisabledPoolFlag guards Task 10
// review round 1 (defense in depth): the OpenCode task deny must not apply
// when the session disabled the Fabrik MCP, since subagent_run is gone and
// blocking native task would strand all delegation.
func TestOpenCodeAgentTaskKeptWhenFabrikMCPDisabledPoolFlag(t *testing.T) {
	profile := RuntimeProfile{
		NativeSubagentsBlocked: true,
		MCPOverrides:           map[string]bool{"fabrik": false},
	}
	specs := openCodePrimaryAgentSpecs("board-pool-off", ProviderOpenCode, profile)
	byName := make(map[string]openCodeAgentSpec, len(specs))
	for _, spec := range specs {
		byName[spec.name] = spec
	}
	general, ok := byName["general"]
	require.True(t, ok, "general primary agent must exist")
	task, ok := general.perm["task"].(map[string]any)
	require.True(t, ok, "general task permission must be an object")
	assert.NotEqual(t, map[string]any{"*": "deny"}, task,
		"disabled Fabrik MCP must keep the native task tool even with the pool flag")
	assert.Equal(t, "allow", task["canvas-planner"], "default task targets stay intact")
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

func TestMergeSessionHandleOverridesCopiesHostFields(t *testing.T) {
	stored := SessionHandle{ID: "s1", Provider: ProviderOpenCode, BoardID: "b1", Agent: "general"}
	override := SessionHandle{
		ID:             "s1",
		ParentProvider: "cursor",
		ParentAgent:    "orchestrator",
		HostToken:      "tok-1",
		HostSessionID:  "host-sess-1",
		HostTurnID:     "host-turn-1",
		HostBoardID:    "host-board-1",
		SubagentDepth:  2,
	}
	got := mergeSessionHandleOverrides(stored, override)
	assert.Equal(t, "cursor", got.ParentProvider)
	assert.Equal(t, "orchestrator", got.ParentAgent)
	assert.Equal(t, "tok-1", got.HostToken)
	assert.Equal(t, "host-sess-1", got.HostSessionID)
	assert.Equal(t, "host-turn-1", got.HostTurnID)
	assert.Equal(t, "host-board-1", got.HostBoardID)
	assert.Equal(t, 2, got.SubagentDepth)

	// Empty/zero overrides keep the stored values.
	kept := mergeSessionHandleOverrides(got, SessionHandle{ID: "s1"})
	assert.Equal(t, "cursor", kept.ParentProvider)
	assert.Equal(t, "orchestrator", kept.ParentAgent)
	assert.Equal(t, "tok-1", kept.HostToken)
	assert.Equal(t, "host-sess-1", kept.HostSessionID)
	assert.Equal(t, "host-turn-1", kept.HostTurnID)
	assert.Equal(t, "host-board-1", kept.HostBoardID)
	assert.Equal(t, 2, kept.SubagentDepth)
}

func TestMergeSessionHandleOverridesExplicitFlagsReplace(t *testing.T) {
	stored := SessionHandle{
		ID:             "s1",
		Provider:       ProviderOpenCode,
		BoardID:        "b1",
		Agent:          "general",
		FastModel:      "fast-x",
		SubagentModels: map[string]string{"builder": "cursor:composer-1", "tester": "claude:sonnet"},
	}

	// HasSubagentModels replaces (deleted keys must not linger), HasFastModel clears.
	got := mergeSessionHandleOverrides(stored, SessionHandle{
		HasSubagentModels: true,
		SubagentModels:    map[string]string{"builder": "opencode:anthropic/claude-sonnet-4-5"},
		HasFastModel:      true,
	})
	assert.Equal(t, map[string]string{"builder": "opencode:anthropic/claude-sonnet-4-5"}, got.SubagentModels)
	assert.Empty(t, got.FastModel)

	// An empty override map with the flag set clears stored subagent models.
	cleared := mergeSessionHandleOverrides(got, SessionHandle{HasSubagentModels: true})
	assert.Nil(t, cleared.SubagentModels)

	// The stored copy must not alias the override map.
	ov := SessionHandle{HasSubagentModels: true, SubagentModels: map[string]string{"builder": "cursor:composer-1"}}
	copied := mergeSessionHandleOverrides(SessionHandle{ID: "s2"}, ov)
	ov.SubagentModels["builder"] = "mutated"
	assert.Equal(t, "cursor:composer-1", copied.SubagentModels["builder"])

	// Without the flags the legacy merge behaviour stands.
	merged := mergeSessionHandleOverrides(stored, SessionHandle{
		FastModel:      "fast-y",
		SubagentModels: map[string]string{"reviewer": "cursor:composer-1"},
	})
	assert.Equal(t, "fast-y", merged.FastModel)
	assert.Equal(t, "cursor:composer-1", merged.SubagentModels["builder"])
	assert.Equal(t, "cursor:composer-1", merged.SubagentModels["reviewer"])
}

func TestBuildResumePromptCrossProviderNote(t *testing.T) {
	h := SessionHandle{
		ID:             "s1",
		Provider:       ProviderOpenCode,
		BoardID:        "b1",
		Agent:          "general",
		ParentProvider: "cursor",
		SubagentModels: map[string]string{"builder": "cursor:composer-1"},
	}
	p := buildResumePrompt(h, "next")
	assert.Contains(t, p, "Cross-provider subagents: invoke these with Fabrik MCP subagent_run")
	assert.Contains(t, p, "builder=cursor:composer-1")
	assert.Contains(t, p, "not native task/Agent")
	assert.True(t, strings.HasSuffix(p, "next"))

	// No overrides -> only the shared delegation contract, no cross-provider note.
	clean := SessionHandle{ID: "s2", Provider: ProviderOpenCode, BoardID: "b1", Agent: "general"}
	cleanPrompt := buildResumePrompt(clean, "next")
	assert.NotContains(t, cleanPrompt, "Cross-provider subagents: invoke these")
	assert.Contains(t, cleanPrompt, "## Delegation rules")
	assert.True(t, strings.HasSuffix(cleanPrompt, "next"))

	// Same-provider overrides stay native and add no note.
	sameProvider := SessionHandle{
		ID: "s3", Provider: ProviderOpenCode, BoardID: "b1", Agent: "general",
		SubagentModels: map[string]string{"builder": "opencode:anthropic/claude-sonnet-4-5"},
	}
	samePrompt := buildResumePrompt(sameProvider, "next")
	assert.NotContains(t, samePrompt, "Cross-provider subagents: invoke these")
	assert.True(t, strings.HasSuffix(samePrompt, "next"))
}

// TestOpenCodeAgentTaskDisabledWhenPoolActive guards Task 10 (F7/F8): while a
// cross-provider pool is active the generated OpenCode config denies the
// native task tool for every primary agent, so delegation can only go through
// Fabrik MCP subagent_run. The default profile is untouched.
func TestOpenCodeAgentTaskDisabledWhenPoolActive(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	profile := RuntimeProfile{NativeSubagentsBlocked: true}
	dir, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderOpenCode, "board-pool", "", profile)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	require.NoError(t, err)
	var parsed struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(raw, &parsed))
	for _, name := range []string{"general", "canvas", "discuss", "architect", "dispatch", "queue-build", "queue-verify"} {
		spec, ok := parsed.Agent[name]
		require.True(t, ok, "primary agent %q must exist", name)
		task, ok := spec.Permission["task"].(map[string]any)
		require.True(t, ok, "primary agent %q task permission must be an object", name)
		assert.Equal(t, map[string]any{"*": "deny"}, task, "primary agent %q must deny native task in pool mode", name)
	}

	// The override config the server path reads carries the same denial.
	overrideRaw, err := openCodeConfigOverrideContent(dir)
	require.NoError(t, err)
	var override struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(overrideRaw, &override))
	general, ok := override.Agent["general"]
	require.True(t, ok)
	assert.Equal(t, map[string]any{"*": "deny"}, general.Permission["task"])

	// Without the flag the default task allowlists stay intact.
	plain, _, err := MaterializeRuntimeWithProfile(context.Background(), ProviderOpenCode, "board-plain", "", RuntimeProfile{})
	require.NoError(t, err)
	plainRaw, err := os.ReadFile(filepath.Join(plain, "opencode.json"))
	require.NoError(t, err)
	var plainParsed struct {
		Agent map[string]struct {
			Permission map[string]any `json:"permission"`
		} `json:"agent"`
	}
	require.NoError(t, json.Unmarshal(plainRaw, &plainParsed))
	plainTask, ok := plainParsed.Agent["general"].Permission["task"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "allow", plainTask["canvas-planner"], "default profile keeps canvas task targets")
}
