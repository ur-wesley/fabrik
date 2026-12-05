package canvasapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
)

func setTestHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
}

func TestCanvasMCPHostStatusAndRegistration(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	setTestHome(t, home)

	before, err := CanvasGetMCPHostStatus(repo)
	require.NoError(t, err)
	require.Len(t, before, len(apps.All))
	for _, host := range before {
		require.False(t, host.Registered, "expected %s unregistered initially", host.App)
		require.Empty(t, host.Error, "expected no error for missing config on %s", host.App)
	}

	selected := []string{
		apps.Cursor,
		apps.OpenCode,
		apps.Pi,
		apps.Antigravity,
		apps.Gemini,
	}
	after, err := CanvasRegisterFabrikMCP(selected, repo)
	require.NoError(t, err)

	byApp := make(map[string]MCPHostRegistration, len(after))
	for _, host := range after {
		byApp[host.App] = host
	}
	for _, app := range selected {
		reg, ok := byApp[app]
		require.True(t, ok, "missing host status for %s", app)
		require.True(t, reg.Registered, "expected %s to be registered", app)
		require.NotEmpty(t, reg.Command, "expected command populated for %s", app)
		require.NotEmpty(t, reg.ConfigPath, "expected config path populated for %s", app)
	}
	require.False(t, byApp[apps.DeepSeek].Registered)
}

func TestCanvasRegisterFabrikMCPValidation(t *testing.T) {
	home := t.TempDir()
	setTestHome(t, home)

	_, err := CanvasRegisterFabrikMCP(nil, "")
	require.Error(t, err)

	_, err = CanvasRegisterFabrikMCP([]string{"unknown-ide"}, "")
	require.Error(t, err)

	_, err = CanvasRegisterFabrikMCP([]string{apps.OpenCode}, "")
	require.Error(t, err)

	noRepoStatus, err := CanvasGetMCPHostStatus("")
	require.NoError(t, err)
	var openCodeStatus MCPHostRegistration
	for _, item := range noRepoStatus {
		if item.App == apps.OpenCode {
			openCodeStatus = item
		}
	}
	require.False(t, openCodeStatus.Registered)
	require.Contains(t, openCodeStatus.Error, "repository")
}
