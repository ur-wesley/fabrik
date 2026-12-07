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
