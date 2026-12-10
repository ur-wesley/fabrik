package canvasacp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstanceRegistryResolve(t *testing.T) {
	reg := NewInstanceRegistry(map[string]ProviderInstanceConfig{
		"claude":      {Driver: "claude", DisplayName: "Claude", Enabled: true},
		"claude:work": {Driver: "claude", DisplayName: "Work", Enabled: true},
		"cursor:off":  {Driver: "cursor", Enabled: false},
	})
	got, err := reg.Resolve("claude:work")
	require.NoError(t, err)
	assert.Equal(t, "claude", got.Driver)
	assert.Equal(t, "Work", got.DisplayName)

	got, err = reg.Resolve("claude")
	require.NoError(t, err)
	assert.Equal(t, "claude", got.Driver)

	got, err = reg.Resolve("opencode")
	require.NoError(t, err, "a bare driver with no instances resolves to its default")
	assert.Equal(t, "opencode", got.Driver)
	assert.True(t, got.Enabled)

	_, err = reg.Resolve("cursor:off")
	require.Error(t, err, "disabled instances fail closed")
	assert.Contains(t, err.Error(), "disabled")

	_, err = reg.Resolve("nope:missing")
	require.Error(t, err)
	var missingErr *ProviderSetupError
	require.ErrorAs(t, err, &missingErr)
	assert.Equal(t, "nope:missing", missingErr.Provider)
	assert.NotEmpty(t, missingErr.Hint)

	_, err = reg.Resolve("  ")
	require.Error(t, err)
}

func TestInstanceRegistryListAndPresentation(t *testing.T) {
	reg := NewInstanceRegistry(map[string]ProviderInstanceConfig{
		"b:two": {Driver: "b", Enabled: true},
		"a:one": {Driver: "a", Enabled: true},
	})
	listed := reg.List()
	require.Len(t, listed, 2)
	assert.Equal(t, "a:one", listed[0].ID)
	assert.Equal(t, "b:two", listed[1].ID)

	require.NoError(t, reg.UpdatePresentation("a:one", "Pretty", "#ff0000"))
	got, err := reg.Resolve("a:one")
	require.NoError(t, err)
	assert.Equal(t, "Pretty", got.DisplayName)
	assert.Equal(t, "#ff0000", got.AccentColor)

	require.Error(t, reg.UpdatePresentation("missing", "x", "y"))
}

func TestProviderInstanceConfigValidate(t *testing.T) {
	ok := ProviderInstanceConfig{
		ID: "vibe", Driver: "exec", Enabled: true,
		Command: []string{"vibe", "--prompt-file", "{prompt_file}"}, Output: "jsonl", PromptMode: "file",
		TimeoutSec: 120,
	}
	require.NoError(t, ok.Validate())

	// A driver that launches an ACP binary needs no command template.
	require.NoError(t, ProviderInstanceConfig{ID: "x", Driver: "acp", BinaryPath: "vibe-acp"}.Validate())

	err := ProviderInstanceConfig{ID: "x", Driver: "exec"}.Validate()
	require.Error(t, err, "exec requires a command template")
	assert.Contains(t, err.Error(), "command")

	err = ProviderInstanceConfig{ID: "x", Driver: "nope", Command: []string{"x"}}.Validate()
	require.Error(t, err, "an unknown driver fails closed")
	assert.Contains(t, err.Error(), "driver")

	err = ProviderInstanceConfig{ID: "x", Driver: "exec", Command: []string{"vibe"}, Output: "yaml"}.Validate()
	require.Error(t, err)

	err = ProviderInstanceConfig{ID: "x", Driver: "exec", Command: []string{"vibe"}, PromptMode: "gopher"}.Validate()
	require.Error(t, err)

	err = ProviderInstanceConfig{ID: "x", Driver: "exec", Command: []string{"vibe"}, TimeoutSec: -1}.Validate()
	require.Error(t, err)

	err = ProviderInstanceConfig{ID: "x", Driver: "exec", Command: []string{""}}.Validate()
	require.Error(t, err, "an empty command element is rejected")
}

func TestInstanceRegistryResolveTarget(t *testing.T) {
	reg := NewInstanceRegistry(map[string]ProviderInstanceConfig{
		"vibe":        {Driver: "exec", Command: []string{"vibe", "{prompt}"}, DefaultModel: "devstral", Enabled: true},
		"claude:work": {Driver: "claude", DefaultModel: "sonnet", Enabled: true},
	})

	inst, model, err := reg.ResolveTarget("vibe")
	require.NoError(t, err)
	assert.Equal(t, "vibe", inst.ID)
	assert.Equal(t, "devstral", model, "a bare instance carries its default model")

	inst, model, err = reg.ResolveTarget("vibe:devstral-2")
	require.NoError(t, err)
	assert.Equal(t, "vibe", inst.ID)
	assert.Equal(t, "devstral-2", model)

	// A model id that itself contains ":" and "/" survives the split.
	inst, model, err = reg.ResolveTarget("claude:work")
	require.NoError(t, err)
	assert.Equal(t, "claude:work", inst.ID)
	assert.Equal(t, "sonnet", model)

	inst, model, err = reg.ResolveTarget("opencode:opencode-go/deepseek-v4-flash")
	require.NoError(t, err)
	assert.Equal(t, "opencode", inst.Driver)
	assert.Equal(t, "opencode-go/deepseek-v4-flash", model)

	_, _, err = reg.ResolveTarget("nope")
	require.Error(t, err)

	_, _, err = reg.ResolveTarget("nope:model")
	require.Error(t, err, "an unknown prefix is not split into a model")

	_, _, err = reg.ResolveTarget("   ")
	require.Error(t, err)
}

func TestInstanceRegistrySuggest(t *testing.T) {
	reg := NewInstanceRegistry(map[string]ProviderInstanceConfig{
		"vibe":        {Driver: "exec", Command: []string{"vibe", "{prompt}"}, Enabled: true},
		"vibe:review": {Driver: "exec", Command: []string{"vibe", "{prompt}"}, Enabled: true},
		"claude":      {Driver: "claude", Enabled: true},
	})

	suggestions := reg.Suggest("vibee", 2)
	require.NotEmpty(t, suggestions)
	assert.Contains(t, suggestions, "vibe")
	assert.LessOrEqual(t, len(suggestions), 2)

	assert.Empty(t, reg.Suggest("", 3))
	assert.Empty(t, reg.Suggest("vibe", 0))
	assert.Empty(t, reg.Suggest("zzzzzzzzzz", 3), "nothing close enough to suggest")
}

func TestCheckProviderCompatibility(t *testing.T) {
	reg := NewInstanceRegistry(nil)
	ctx := context.Background()

	err := reg.CheckProviderCompatibility(ctx, "", Provider("nope"))
	require.Error(t, err, "a provider without a default binary and no path fails closed")
	var setupErr *ProviderSetupError
	require.ErrorAs(t, err, &setupErr)
	assert.NotEmpty(t, setupErr.Reason)
	assert.NotEmpty(t, setupErr.Hint)

	err = reg.CheckProviderCompatibility(ctx, "definitely-not-a-real-binary-xyz", ProviderClaude)
	require.Error(t, err)
	require.ErrorAs(t, err, &setupErr)
	assert.Equal(t, "claude", setupErr.Provider)
	assert.NotEmpty(t, setupErr.Reason)
	assert.NotEmpty(t, setupErr.Hint)

	// Empty binary falls back to the driver default on PATH (stubbed here).
	prevLookPath := lookPath
	lookPath = func(file string) (string, error) {
		if file == "claude" {
			return string(filepath.Separator) + "bin" + string(filepath.Separator) + "claude", nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { lookPath = prevLookPath })
	prevCheck := checkExecutable
	checkExecutable = func(string) error { return nil }
	t.Cleanup(func() { checkExecutable = prevCheck })
	require.NoError(t, reg.CheckProviderCompatibility(ctx, "", ProviderClaude))

	// A real executable file passes.
	exe := filepath.Join(t.TempDir(), "fake-provider")
	require.NoError(t, os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755))
	require.NoError(t, reg.CheckProviderCompatibility(ctx, exe, ProviderClaude))

	// A non-executable file fails.
	plain := filepath.Join(t.TempDir(), "plain-file")
	require.NoError(t, os.WriteFile(plain, []byte("x"), 0o644))
	if got := reg.CheckProviderCompatibility(ctx, plain, ProviderClaude); got != nil {
		require.ErrorAs(t, got, &setupErr)
	}
}
