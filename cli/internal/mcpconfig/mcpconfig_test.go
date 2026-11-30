package mcpconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterCursorMergesAndRemovesEngram(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := t.TempDir()

	cursorPath := filepath.Join(home, ".cursor", "mcp.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cursorPath), 0o755))
	require.NoError(t, os.WriteFile(cursorPath, []byte(`{"mcpServers":{"engram":{"command":"engram","args":["mcp"]},"beads":{"command":"bd","args":["mcp"]},"bd":{"command":"bd","args":["mcp"]}}}`), 0o644))

	require.NoError(t, Register([]string{"cursor"}, repo))

	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(cursorPath), &root))
	servers := root["mcpServers"].(map[string]any)
	assert.NotContains(t, servers, "engram")
	assert.NotContains(t, servers, "beads")
	assert.NotContains(t, servers, "bd")
	fabrik := servers["fabrik"].(map[string]any)
	assert.Equal(t, "fabrik", fabrik["command"])
	assert.Equal(t, []any{"mcp"}, fabrik["args"])

	projectPath := filepath.Join(repo, ".cursor", "mcp.json")
	assert.FileExists(t, projectPath)
}

func TestRegisterOpenCodeUsesLocalCommandArray(t *testing.T) {
	repo := t.TempDir()
	ocPath := filepath.Join(repo, "opencode.json")
	require.NoError(t, os.WriteFile(ocPath, []byte(`{"mcp":{"engram":{"type":"local","command":["engram","mcp"]}}}`), 0o644))

	require.NoError(t, Register([]string{"opencode"}, repo))

	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(ocPath), &root))
	mcp := root["mcp"].(map[string]any)
	assert.NotContains(t, mcp, "engram")
	fabrik := mcp["fabrik"].(map[string]any)
	assert.Equal(t, "local", fabrik["type"])
	assert.Equal(t, []any{"fabrik", "mcp"}, fabrik["command"])
	assert.Equal(t, true, fabrik["enabled"])
}

func TestRegisterGeminiPatchesSettingsJson(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := t.TempDir()

	require.NoError(t, Register([]string{"gemini"}, repo))

	settingsPath := filepath.Join(home, ".gemini", "settings.json")
	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(settingsPath), &root))
	servers := root["mcpServers"].(map[string]any)
	fabrik := servers["fabrik"].(map[string]any)
	assert.Equal(t, "fabrik", fabrik["command"])
	assert.Equal(t, []any{"mcp"}, fabrik["args"])
}

func TestRegisterPiUsesAgentMCPPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	require.NoError(t, Register([]string{"pi"}, ""))

	mcpPath := PiMCPConfigPath(home)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "mcp.json"), mcpPath)
	assert.FileExists(t, mcpPath)
	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(mcpPath), &root))
	servers := root["mcpServers"].(map[string]any)
	fabrik := servers["fabrik"].(map[string]any)
	assert.Equal(t, "fabrik", fabrik["command"])
}

func TestRegisterDeepSeekPatchesEveryProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")

	profiles := filepath.Join(home, ".dsh", "profiles")
	desktop := filepath.Join(profiles, "desktop")
	web := filepath.Join(profiles, "web")
	require.NoError(t, os.MkdirAll(desktop, 0o755))
	require.NoError(t, os.MkdirAll(web, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(desktop, "package.json"), []byte("{}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(web, "package.json"), []byte("{}"), 0o644))

	emptyPatch := "# Your patch layer for this dsh profile\n# a top-level YAML array\n[]\n"
	desktopPatch := filepath.Join(desktop, "cordis.patch.yml")
	require.NoError(t, os.WriteFile(desktopPatch, []byte(emptyPatch), 0o644))

	webPatch := filepath.Join(web, "cordis.patch.yml")
	existing := "- id: ui-settings\n  name: '@deepseek-ai/dsh-client-ui-settings'\n"
	require.NoError(t, os.WriteFile(webPatch, []byte(existing), 0o644))

	repo := t.TempDir()
	require.NoError(t, Register([]string{"deepseek"}, repo))

	desktopBody := string(mustRead(desktopPatch))
	assert.Contains(t, desktopBody, "# >>> fabrik-mcp")
	assert.Contains(t, desktopBody, "- insert:\n    - id: mcp-fabrik")
	assert.Contains(t, desktopBody, "name: '@deepseek-ai/dsh-mcp-client'")
	assert.Contains(t, desktopBody, "serverName: fabrik")
	assert.Contains(t, desktopBody, "command: fabrik")
	assert.Contains(t, desktopBody, "cwd: '"+repo+"'")
	assert.Contains(t, desktopBody, "# Your patch layer", "profile comments must be preserved")
	assert.NotContains(t, desktopBody, "\n[]", "the empty array literal must be replaced")

	webBody := string(mustRead(webPatch))
	assert.Contains(t, webBody, "id: ui-settings", "existing entries must be preserved")
	assert.Contains(t, webBody, "- insert:\n    - id: mcp-fabrik")
	assert.Equal(t, 1, strings.Count(webBody, "serverName: fabrik"))

	require.NoError(t, Register([]string{"deepseek"}, repo))
	assert.Equal(t, desktopBody, string(mustRead(desktopPatch)), "second register must not duplicate the entry")
	assert.Equal(t, webBody, string(mustRead(webPatch)), "second register must not duplicate the entry")

	other := t.TempDir()
	require.NoError(t, Register([]string{"deepseek"}, other))
	reinit := string(mustRead(desktopPatch))
	assert.Equal(t, 1, strings.Count(reinit, "id: mcp-fabrik"), "re-init must replace, not duplicate")
	assert.Contains(t, reinit, "cwd: '"+other+"'", "re-init in another repo must move the default cwd")
	assert.NotContains(t, reinit, "cwd: '"+repo+"'")
}

func TestRegisterDeepSeekHonorsDSHHome(t *testing.T) {
	home := t.TempDir()
	dshHome := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", dshHome)

	profile := filepath.Join(dshHome, "profiles", "custom")
	require.NoError(t, os.MkdirAll(profile, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(profile, "package.json"), []byte("{}"), 0o644))

	require.NoError(t, Register([]string{"deepseek"}, t.TempDir()))

	assert.FileExists(t, filepath.Join(profile, "cordis.patch.yml"))
	assert.NoDirExists(t, filepath.Join(home, ".dsh"))
}

func TestRegisterDeepSeekWithoutProfilesIsNoop(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")

	require.NoError(t, Register([]string{"deepseek"}, t.TempDir()))
	assert.NoDirExists(t, filepath.Join(home, ".dsh"))
}

func TestDeepSeekMCPBlockIsAnInsertList(t *testing.T) {
	block := deepSeekMCPBlock(`C:\repo\x`)
	assert.True(t, strings.HasPrefix(block, "- insert:\n"))
	assert.Contains(t, block, "    - id: mcp-fabrik")
	assert.Contains(t, block, "name: '@deepseek-ai/dsh-mcp-client'")
	assert.Contains(t, block, "cwd: 'C:\\repo\\x'")
}

func TestPatchDeepSeekProfileCleansLegacyOverride(t *testing.T) {
	dir := t.TempDir()
	patchPath := filepath.Join(dir, "cordis.patch.yml")
	legacy := "# patch\n- insert:\n- id: mcp-fabrik\n  name: '@deepseek-ai/dsh-mcp-client'\n  config:\n    serverName: fabrik\n- id: after\n  name: b\n"
	require.NoError(t, os.WriteFile(patchPath, []byte(legacy), 0o644))

	require.NoError(t, patchDeepSeekProfile(patchPath, `C:\repo\x`))
	updated := string(mustRead(patchPath))
	assert.Contains(t, updated, "# >>> fabrik-mcp")
	assert.Contains(t, updated, "- insert:\n    - id: mcp-fabrik")
	assert.Contains(t, updated, "cwd: 'C:\\repo\\x'")
	assert.Contains(t, updated, "- id: after")
	assert.NotContains(t, updated, "\n- id: mcp-fabrik\n", "the skipped bare override must be removed")
	assert.Equal(t, 1, strings.Count(updated, "id: mcp-fabrik"))
}

func mustRead(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return b
}
