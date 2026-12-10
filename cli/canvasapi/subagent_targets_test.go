package canvasapi

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// saveSubagentTargetsConfig persists cfg so the runner resolves it from the
// shared canvas store.
func saveSubagentTargetsConfig(t *testing.T, cfg canvasstore.CanvasConfig) {
	t.Helper()
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
}

// TestRunSubagentTargetResolvesInstanceDefaultModel: a bare instance target
// resolves to that instance and its default model, and the announced start
// activity names the instance the agent asked for.
func TestRunSubagentTargetResolvesInstanceDefaultModel(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")

	var started []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent:    "explore",
		Prompt:   "scan the workspace",
		RepoPath: t.TempDir(),
		Target:   "vibe",
		OnEvent: func(ev canvasacp.PatchEvent) {
			started = append(started, ev)
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "done", out.Status)
	assert.Equal(t, "vibe", out.Provider, "the target id, not the driver, names the run")
	assert.Equal(t, DefaultVibeModel, out.Model, "a target without a model uses the instance default")
	require.NotEmpty(t, started)
	assert.Equal(t, "vibe · "+DefaultVibeModel, started[0].Title)
}

// TestRunSubagentTargetBeatsProviderAndModel: an explicit target wins over the
// sibling provider/model arguments, and nothing else is substituted.
func TestRunSubagentTargetBeatsProviderAndModel(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent:    "explore",
		Prompt:   "scan",
		RepoPath: t.TempDir(),
		Target:   "vibe:devstral-2",
		Provider: "opencode",
		Model:    "fake-default",
	})
	require.NoError(t, err)
	assert.Equal(t, "vibe", out.Provider)
	assert.Equal(t, "devstral-2", out.Model)
}

// TestRunSubagentUnknownTargetSuggests: a misspelled target fails before any
// session starts, with a typed not_found error and a close instance suggestion.
func TestRunSubagentUnknownTargetSuggests(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", Target: "vibee",
	})
	require.Error(t, err)
	assert.Equal(t, "failed", out.Status)
	assert.Equal(t, SubagentErrorNotFound, out.ErrorCode)
	assert.Contains(t, out.Suggestions, "vibe")
	assert.Empty(t, out.Provider, "an unknown target never starts a session")
	assert.Empty(t, out.Model)

	var serr *SubagentError
	require.True(t, errors.As(err, &serr), "the runner returns a typed error")
	assert.Equal(t, SubagentErrorNotFound, serr.Code)
	assert.Equal(t, out.Error, serr.Message)
}

// TestRunSubagentTargetModelTypoFails: a model outside the target's declared
// list is rejected with the closest known models instead of failing late.
func TestRunSubagentTargetModelTypoFails(t *testing.T) {
	setupSubagentTest(t)

	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"work": {
			ID: "work", Driver: "claude", Command: []string{"claude"},
			Models: []string{"sonnet", "opus"}, DefaultModel: "sonnet", Enabled: true,
		},
	}
	saveSubagentTargetsConfig(t, cfg)

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", Target: "work:snoet",
	})
	require.Error(t, err)
	assert.Equal(t, SubagentErrorNotFound, out.ErrorCode)
	assert.Contains(t, out.Suggestions, "sonnet")
	assert.Empty(t, out.Provider, "a rejected model never starts a session")

	// A known model of the same target runs.
	ok, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(), Target: "work:opus",
	})
	require.NoError(t, err)
	assert.Equal(t, "work", ok.Provider)
	assert.Equal(t, "opus", ok.Model)
}

// TestRunSubagentExplicitModelTypoAgainstKnownProviderList: an explicit
// provider with a cached model list rejects an unknown model with a suggestion.
func TestRunSubagentExplicitModelTypoAgainstKnownProviderList(t *testing.T) {
	setupSubagentTest(t)
	cfg, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	pc := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	defaultModelCache.set(subagentModelCacheKey(canvasacp.ProviderOpenCode, pc), []canvasacp.ModelInfo{
		{ID: "openai/gpt-5", Label: "openai/gpt-5"},
		{ID: "anthropic/claude-sonnet-4", Label: "anthropic/claude-sonnet-4"},
	})
	t.Cleanup(clearModelCache)

	out, runErr := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", Provider: "opencode", Model: "openai/gpt-6",
	})
	require.Error(t, runErr)
	assert.Equal(t, SubagentErrorNotFound, out.ErrorCode)
	assert.Contains(t, out.Suggestions, "openai/gpt-5")
	assert.Empty(t, out.Provider)
}

// TestRunSubagentExplicitProviderAndModelArePreserved: the parent provider and
// the queue defaults never overwrite what the caller asked for.
func TestRunSubagentExplicitProviderAndModelArePreserved(t *testing.T) {
	setupSubagentTest(t)

	ctx := WithSubagentEnv(context.Background(), SubagentEnvOverride{ParentProvider: "claude"})
	provider, model := resolveSubagentProviderModelFor(ctx, SubagentEnvOverride{ParentProvider: "claude"}, true,
		"explore", "cursor", "composer-2")
	assert.Equal(t, "cursor", provider, "the parent provider must not replace an explicit provider")
	assert.Equal(t, "composer-2", model)

	out, err := RunSubagent(ctx, SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
		Provider: "cursor", Model: "composer-2",
	})
	require.NoError(t, err)
	assert.Equal(t, "cursor", out.Provider)
	assert.Equal(t, "composer-2", out.Model)
}

// TestRunSubagentTargetUnhealthy: a disabled or unlaunchable target reports
// unhealthy with a fix hint before a session starts.
func TestRunSubagentTargetUnhealthy(t *testing.T) {
	setupSubagentTest(t)

	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"ghost": {ID: "ghost", Driver: "exec", Command: []string{"ghost"}, Enabled: false},
	}
	saveSubagentTargetsConfig(t, cfg)

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", Target: "ghost",
	})
	require.Error(t, err)
	assert.Equal(t, SubagentErrorUnhealthy, out.ErrorCode)
	assert.Contains(t, out.Error, "disabled")
	assert.Contains(t, out.Error, "Canvas config", "the error names the fix")
	assert.Empty(t, out.Provider)

	// A missing binary is unhealthy too, with the install hint.
	stubAgentLookPath(t, "vibe")
	prev := subagentBinaryInstalled
	subagentBinaryInstalled = func(string, canvasacp.Provider) (bool, string) {
		return false, `binary "vibe" is not on PATH`
	}
	t.Cleanup(func() { subagentBinaryInstalled = prev })

	out, err = RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", Target: "vibe",
	})
	require.Error(t, err)
	assert.Equal(t, SubagentErrorUnhealthy, out.ErrorCode)
	assert.Contains(t, out.Error, "not on PATH")
	assert.Empty(t, out.Provider)
}

// TestSubagentPolicyErrorsAreTyped: recursion, role and access rejections carry
// their machine codes so a host can tell them apart.
func TestSubagentPolicyErrorsAreTyped(t *testing.T) {
	setupSubagentTest(t)
	ctx := context.Background()

	out, err := RunSubagent(ctx, SubagentRunInput{Agent: "explore", Prompt: "hi", Env: &SubagentEnvOverride{
		SubagentDepth: 2, HasSubagentDepth: true,
	}})
	require.Error(t, err)
	assert.Equal(t, SubagentErrorDepthLimit, out.ErrorCode)

	out, err = RunSubagent(ctx, SubagentRunInput{Agent: "builder", Prompt: "hi", Env: &SubagentEnvOverride{
		AllowedSubagents: []string{"explore"}, HasAllowedSubagents: true,
	}})
	require.Error(t, err)
	assert.Equal(t, SubagentErrorDeniedByRole, out.ErrorCode)

	out, err = RunSubagent(ctx, SubagentRunInput{Agent: "builder", Prompt: "hi", Env: &SubagentEnvOverride{
		AccessMode: "read-only",
	}})
	require.Error(t, err)
	assert.Equal(t, SubagentErrorDeniedByAccess, out.ErrorCode)
}

// TestSubagentTargetsListsInstancesAndProviders: the listing exposes shipped
// instances and built-in providers with health and model ids.
func TestSubagentTargetsListsInstancesAndProviders(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")

	targets := SubagentTargets(context.Background())
	byID := make(map[string]SubagentTarget, len(targets))
	for _, tgt := range targets {
		byID[tgt.ID] = tgt
	}

	vibe, ok := byID["vibe"]
	require.True(t, ok, "the shipped vibe instance is addressable: %+v", targets)
	assert.Equal(t, "exec", vibe.Driver)
	assert.True(t, vibe.Enabled)
	assert.True(t, vibe.Healthy)
	assert.Equal(t, DefaultVibeModel, vibe.DefaultModel)
	assert.Contains(t, vibe.Models, DefaultVibeModel)
	assert.Equal(t, "Mistral Vibe", vibe.DisplayName)

	oc, ok := byID["opencode"]
	require.True(t, ok, "built-in providers are addressable")
	assert.Equal(t, "opencode", oc.Driver)
	assert.NotEmpty(t, oc.ID)
}

// TestSubagentTargetsSkipsUnlaunchableBinary: a target whose binary is missing
// reports enabled but unhealthy, so an agent can pick another one.
func TestSubagentTargetsSkipsUnlaunchableBinary(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")

	prev := subagentBinaryInstalled
	subagentBinaryInstalled = func(string, canvasacp.Provider) (bool, string) {
		return false, "binary not found"
	}
	t.Cleanup(func() { subagentBinaryInstalled = prev })

	for _, tgt := range SubagentTargets(context.Background()) {
		if tgt.ID == "vibe" {
			assert.True(t, tgt.Enabled)
			assert.False(t, tgt.Healthy)
			return
		}
	}
	t.Fatal("vibe missing from the target listing")
}
