package canvasapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// TestDiscoverACPCarriesCapabilities: every discovery card reports the
// provider's capability matrix so the UI gates modes without hardcoding names.
func TestDiscoverACPCarriesCapabilities(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	out := DiscoverACP()
	require.Len(t, out, 5)
	byProvider := make(map[string]ACPDiscovery, len(out))
	for _, d := range out {
		byProvider[d.Provider] = d
	}
	for _, want := range []canvasacp.Provider{
		canvasacp.ProviderOpenCode, canvasacp.ProviderCursor,
		canvasacp.ProviderAntigravity, canvasacp.ProviderClaude,
		canvasacp.ProviderACP,
	} {
		got, ok := byProvider[string(want)]
		require.True(t, ok, "discovery covers %s", want)
		assert.Equal(t, canvasacp.CapabilitiesForProvider(want), got.Capabilities,
			"discovery capabilities match the matrix for %s", want)
	}

	assert.True(t, byProvider["opencode"].Capabilities.Compact)
	assert.True(t, byProvider["opencode"].Capabilities.InteractiveAsk)
	assert.False(t, byProvider["cursor"].Capabilities.InteractiveAsk)
	assert.False(t, byProvider["antigravity"].Capabilities.InteractiveQuestions)
	assert.True(t, byProvider["cursor"].Capabilities.NonCodeToolBoundary)
	assert.True(t, byProvider["claude"].Capabilities.ResumeSession)
}

// TestACPInstancesBackwardsCompatible: configs without Instances keep working,
// and configs with Instances round-trip through save/load.
func TestACPInstancesBackwardsCompatible(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()

	legacy := canvasstore.DefaultCanvasConfig()
	assert.Nil(t, legacy.ACP.Instances, "factory defaults carry no instances")
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: legacy})
	require.NoError(t, err)
	loaded, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	require.NotNil(t, loaded.ACP.Providers)
	assert.Contains(t, loaded.ACP.Providers, "claude", "Providers keep working without Instances")

	withInstances := canvasstore.DefaultCanvasConfig()
	withInstances.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"claude:work": {
			ID: "claude:work", Driver: "claude", DisplayName: "Work",
			BinaryPath: "/usr/bin/claude", DefaultModel: "sonnet", Enabled: true,
		},
	}
	_, err = canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: withInstances})
	require.NoError(t, err)
	loaded, err = canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	require.Contains(t, loaded.ACP.Instances, "claude:work")
	got := loaded.ACP.Instances["claude:work"]
	assert.Equal(t, "claude", got.Driver)
	assert.Equal(t, "Work", got.DisplayName)
	assert.True(t, got.Enabled)
	assert.Contains(t, loaded.ACP.Providers, "opencode", "Instances never displace Providers")
}

// TestACPAdapterOptionsResolvesNonPathCandidate: adapter options must resolve a
// fallback-installed binary (e.g. %LOCALAPPDATA%\agy\bin\agy.exe) even when it
// is missing from PATH, so listing and chat spawn the real binary.
func TestACPAdapterOptionsResolvesNonPathCandidate(t *testing.T) {
	localApp := t.TempDir()
	candidate := filepath.Join(localApp, "agy", "bin", "agy.exe")
	require.NoError(t, os.MkdirAll(filepath.Dir(candidate), 0o755))
	require.NoError(t, os.WriteFile(candidate, []byte("stub"), 0o755))

	// Stub runner misses "agy" on PATH; only the filesystem candidate exists.
	runner := &stubVersionRunner{}
	deps := providerVersionDeps{
		Runner:       runner,
		Stat:         os.Stat,
		GOOS:         "windows",
		HomeDir:      t.TempDir(),
		LocalAppData: localApp,
	}
	cfg := canvasstore.DefaultCanvasConfig()

	for _, tc := range []struct {
		name       string
		binaryPath string
	}{
		{name: "default name", binaryPath: "agy"},
		{name: "empty uses default name", binaryPath: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := acpAdapterOptionsWithDeps(
				canvasacp.ProviderAntigravity,
				cfg,
				canvasstore.ACPProviderConfig{BinaryPath: tc.binaryPath},
				runner,
				deps,
			)
			assert.Equal(t, candidate, opts.Binary)
		})
	}

	t.Run("explicit custom path is preserved", func(t *testing.T) {
		custom := filepath.Join(t.TempDir(), "custom-agy.exe")
		opts := acpAdapterOptionsWithDeps(
			canvasacp.ProviderAntigravity,
			cfg,
			canvasstore.ACPProviderConfig{BinaryPath: custom},
			runner,
			deps,
		)
		assert.Equal(t, custom, opts.Binary,
			"an explicit custom path must not be overridden by the fallback candidate")
	})

	t.Run("generic ACP passes binary through unchanged", func(t *testing.T) {
		opts := acpAdapterOptionsWithDeps(
			canvasacp.ProviderACP,
			cfg,
			canvasstore.ACPProviderConfig{BinaryPath: "agy"},
			runner,
			deps,
		)
		assert.Equal(t, "agy", opts.Binary)
	})
}
