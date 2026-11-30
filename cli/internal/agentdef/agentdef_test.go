package agentdef_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/deps"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func TestRosterValid(t *testing.T) {
	pins, err := deps.Load()
	require.NoError(t, err)

	roster, err := agentdef.Roster(pins.Subagents)
	require.NoError(t, err)
	require.NotEmpty(t, roster)

	for _, d := range roster {
		assert.GreaterOrEqual(t, len(d.Description), 60, "%s description too short", d.Name)
		assert.Contains(t, d.Description, "Use", "%s description should state when to use", d.Name)
		assert.Contains(t, []string{"primary", "subagent"}, d.Role, d.Name)
		assert.Contains(t, []string{"fast", "inherit"}, d.Model, d.Name)
		if !d.Primary() {
			p := d.Prompt()
			assert.Contains(t, p, "## Handoff contract", d.Name)
			assert.Contains(t, p, "Done/Next", d.Name)
		}
	}
}

func TestAgentPromptLoadable(t *testing.T) {
	pins, err := deps.Load()
	require.NoError(t, err)
	roster, err := agentdef.Roster(pins.Subagents)
	require.NoError(t, err)

	for _, d := range roster {
		for _, rendered := range []string{d.Cursor(), d.Antigravity(), d.Pi()} {
			assert.NotContains(t, rendered, "Run: fabrik show agent ", d.Name)
			assert.Contains(t, rendered, agentdef.ManagedMarker, d.Name)
			assert.Greater(t, len(rendered), 250, "%s rendered file too short", d.Name)
		}
		oc := d.OpenCode()
		prompt, ok := oc["prompt"].(string)
		require.True(t, ok, "%s opencode prompt must be a string", d.Name)
		assert.NotContains(t, prompt, "Run: fabrik show agent ", d.Name)
		assert.Greater(t, len(prompt), 150, "%s opencode prompt too short", d.Name)
	}
}

func TestAntigravityRolesAndPiFrontmatter(t *testing.T) {
	pins, err := deps.Load()
	require.NoError(t, err)
	roster, err := agentdef.Roster(pins.Subagents)
	require.NoError(t, err)

	for _, d := range roster {
		ag := d.Antigravity()
		switch d.Name {
		case "plan", "build", "orchestrator":
			assert.Contains(t, ag, "mainAgent: true", d.Name)
		default:
			assert.Contains(t, ag, "mainAgent: false", d.Name)
		}
		pi := d.Pi()
		assert.True(t, strings.HasPrefix(pi, "---\nname: "+d.Name+"\ndescription:"), d.Name)
	}
}

func TestOpenCodeJSONMatchesGenerated(t *testing.T) {
	pins, err := deps.Load()
	require.NoError(t, err)
	want, err := agentdef.OpenCodeConfig(pins.Subagents)
	require.NoError(t, err)

	if os.Getenv("UPDATE_GOLDEN") == "1" {
		raw, marshalErr := json.MarshalIndent(want, "", "  ")
		require.NoError(t, marshalErr)
		body := string(raw) + "\n"
		root := repoRoot(t)
		for _, rel := range []string{
			"opencode.json",
			filepath.Join("cli", "opencode.json"),
			filepath.Join("cli", "internal", "tmpl", "opencode.json"),
			filepath.Join("install", "templates", "opencode.json"),
		} {
			require.NoError(t, os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644))
		}
	}

	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "cli", "internal", "tmpl", "opencode.json"))
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))

	wantBytes, err := json.Marshal(want)
	require.NoError(t, err)
	gotBytes, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, string(wantBytes), string(gotBytes))
}

func TestOrchestratorDefUpgradedAndOptions(t *testing.T) {
	orch, err := agentdef.Load("orchestrator")
	require.NoError(t, err)
	assert.True(t, orch.Primary())
	assert.False(t, orch.Edit)
	assert.Equal(t, 45, orch.Steps)
	assert.Contains(t, orch.Bash, "git status --short*")
	assert.Contains(t, orch.Bash, "git diff --stat*")
	assert.Contains(t, orch.Bash, "git diff --name-only*")
	assert.Contains(t, orch.Body, "Headless Build Queue")
	assert.Contains(t, orch.Body, "Wave State Ledger")

	custom := orch.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{
		AllowedDelegates:  []string{"explore", "builder"},
		ExternalDirectory: true,
	})
	perm, ok := custom["permission"].(map[string]any)
	require.True(t, ok, "permission must be a map")
	assert.Equal(t, "allow", perm["external_directory"])
	task, ok := perm["task"].(map[string]any)
	require.True(t, ok, "task must be a map")
	assert.Equal(t, "deny", task["*"])
	assert.Equal(t, "allow", task["explore"])
	assert.Equal(t, "allow", task["builder"])
	assert.NotContains(t, task, "reviewer")

	deniedAll := orch.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{
		AllowedDelegates: []string{},
	})
	deniedPerm, ok := deniedAll["permission"].(map[string]any)
	require.True(t, ok, "permission must be a map")
	deniedTask, ok := deniedPerm["task"].(map[string]any)
	require.True(t, ok, "task must be a map")
	assert.Equal(t, map[string]any{"*": "deny"}, deniedTask)

	exp, err := agentdef.Load("explore")
	require.NoError(t, err)
	expRendered := exp.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{FastModel: "fast-model-1"})
	assert.Equal(t, "fast-model-1", expRendered["model"])
	expPin := exp.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{
		FastModel:     "fast-model-1",
		ModelOverride: "google/gemini-2.5-flash",
	})
	assert.Equal(t, "google/gemini-2.5-flash", expPin["model"])
	expInherit := exp.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{
		FastModel:     "fast-model-1",
		ModelOverride: agentdef.SubagentModelInherit,
	})
	assert.NotContains(t, expInherit, "model")

	bldr, err := agentdef.Load("builder")
	require.NoError(t, err)
	bldrRendered := bldr.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{FastModel: "fast-model-1"})
	assert.NotContains(t, bldrRendered, "model")
	bldrFast := bldr.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{
		FastModel:     "fast-model-1",
		ModelOverride: agentdef.SubagentModelFast,
	})
	assert.Equal(t, "fast-model-1", bldrFast["model"])
	bldrPin := bldr.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{ModelOverride: "anthropic/claude-sonnet-4-5"})
	assert.Equal(t, "anthropic/claude-sonnet-4-5", bldrPin["model"])

	assert.Contains(t, bldr.CursorWithModel("composer-1", "fast-1"), "model: composer-1")
	assert.Contains(t, exp.CursorWithModel(agentdef.SubagentModelInherit, "fast-1"), "model: inherit")
	assert.Contains(t, exp.AntigravityWithModel("", "gemini-2.5-flash"), `model: "gemini-2.5-flash"`)
	assert.NotContains(t, bldr.AntigravityWithModel("", "gemini-2.5-flash"), "model:")
	assert.True(t, agentdef.IsBuildSubagent("explore"))
	assert.False(t, agentdef.IsBuildSubagent("orchestrator"))
}
