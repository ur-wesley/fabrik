package hostplugin

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	return home
}

func TestInstallCursorOnly(t *testing.T) {
	home := testHome(t)
	repo := t.TempDir()
	var out bytes.Buffer
	require.NoError(t, Install(context.Background(), []string{"cursor"}, repo, false, &out))

	cursorPublish := filepath.Join(home, ".cursor", "plugins", "local", "fabrik")
	assert.FileExists(t, filepath.Join(cursorPublish, ".cursor-plugin", "plugin.json"))
	assert.FileExists(t, filepath.Join(cursorPublish, "mcp.json"))
	assert.FileExists(t, filepath.Join(cursorPublish, "hooks", "hooks.json"))
	assert.FileExists(t, filepath.Join(cursorPublish, "skills", "tdd", "SKILL.md"))
	assert.FileExists(t, filepath.Join(cursorPublish, "agents", "plan.md"))
	body, err := os.ReadFile(filepath.Join(cursorPublish, "skills", "tdd", "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(body), "# TDD Protocol")
	assert.NotContains(t, string(body), "fabrik show skill")
}

func TestInstallAntigravityPublishesBothPaths(t *testing.T) {
	home := testHome(t)
	repo := t.TempDir()
	var out bytes.Buffer
	require.NoError(t, Install(context.Background(), []string{"antigravity"}, repo, false, &out))

	for _, p := range []string{
		filepath.Join(home, ".gemini", "antigravity-cli", "plugins", "fabrik", "hooks.json"),
		filepath.Join(home, ".gemini", "config", "plugins", "fabrik", "hooks.json"),
	} {
		assert.FileExists(t, p)
	}
	data, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "plugins", "fabrik", "plugin.json"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "displayName")
	cliPlugin, err := os.ReadFile(filepath.Join(home, ".gemini", "antigravity-cli", "plugins", "fabrik", "plugin.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(cliPlugin), "displayName")
}

func TestInstallDryRunListsPublishPaths(t *testing.T) {
	home := testHome(t)
	repo := t.TempDir()
	var out bytes.Buffer
	require.NoError(t, Install(context.Background(), []string{"cursor", "pi"}, repo, true, &out))
	text := out.String()
	assert.Contains(t, text, filepath.Join(home, ".cursor", "plugins", "local", "fabrik"))
	assert.Contains(t, text, "dry-run: publish")
}

func TestAntigravityPluginJSONStrict(t *testing.T) {
	var root map[string]any
	require.NoError(t, json.Unmarshal([]byte(antigravityPluginJSON()), &root))
	assert.Equal(t, "fabrik", root["name"])
	_, hasDisplay := root["displayName"]
	assert.False(t, hasDisplay)
}

func TestAntigravityHooksNamedContainer(t *testing.T) {
	var root map[string]any
	require.NoError(t, json.Unmarshal([]byte(antigravityHooksJSON()), &root))
	_, hasTopHooks := root["hooks"]
	assert.False(t, hasTopHooks)
	container, ok := root["fabrik-usage"].(map[string]any)
	require.True(t, ok)
	post, ok := container["PostToolUse"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, post)
}

func TestOpenCodePluginTSHasDefine(t *testing.T) {
	ts := openCodePluginTS()
	assert.Contains(t, ts, "Plugin.define")
	assert.NotContains(t, ts, "enabled: true")
}

func TestPiPackageHasPrompts(t *testing.T) {
	var root map[string]any
	require.NoError(t, json.Unmarshal([]byte(piPackageJSON()), &root))
	pi, ok := root["pi"].(map[string]any)
	require.True(t, ok)
	_, ok = pi["prompts"]
	assert.True(t, ok)
}

func TestPiPackageSkillsArray(t *testing.T) {
	var root map[string]any
	require.NoError(t, json.Unmarshal([]byte(piPackageJSON()), &root))
	pi, ok := root["pi"].(map[string]any)
	require.True(t, ok)
	skills, ok := pi["skills"].([]any)
	require.True(t, ok, "pi.skills must be a JSON array")
	require.Len(t, skills, 1)
	assert.Equal(t, "./skills", skills[0])
}

func TestInstallPiWritesAgentMCP(t *testing.T) {
	home := testHome(t)
	repo := t.TempDir()
	var out bytes.Buffer
	require.NoError(t, Install(context.Background(), []string{"pi"}, repo, false, &out))
	mcpPath := filepath.Join(home, ".pi", "agent", "mcp.json")
	assert.FileExists(t, mcpPath)
	data, err := os.ReadFile(mcpPath)
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, json.Unmarshal(data, &root))
	servers, ok := root["mcpServers"].(map[string]any)
	require.True(t, ok)
	_, ok = servers["fabrik"]
	assert.True(t, ok)
	assert.NoFileExists(t, filepath.Join(home, ".pi", "mcp.json"))
}

func TestMergeOpenCodePluginUsesStringPath(t *testing.T) {
	repo := t.TempDir()
	staging := filepath.Join(repo, "staging")
	var out bytes.Buffer
	require.NoError(t, MergeOpenCodePlugin(repo, staging, false, &out))
	data, err := os.ReadFile(filepath.Join(repo, "opencode.json"))
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, json.Unmarshal(data, &root))
	plugin, ok := root["plugin"].([]any)
	require.True(t, ok)
	require.Len(t, plugin, 1)
	s, ok := plugin[0].(string)
	require.True(t, ok)
	assert.Equal(t, staging, s)
	_, hasPlugins := root["plugins"]
	assert.False(t, hasPlugins)
}

func TestMergeOpenCodePluginMigratesPluginsKey(t *testing.T) {
	repo := t.TempDir()
	staging := filepath.Join(repo, "staging")
	legacy := filepath.Join(repo, "legacy-plugin")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "opencode.json"), []byte(`{
  "plugins": ["`+strings.ReplaceAll(legacy, `\`, `\\`)+`"]
}`), 0o644))
	var out bytes.Buffer
	require.NoError(t, MergeOpenCodePlugin(repo, staging, false, &out))
	data, err := os.ReadFile(filepath.Join(repo, "opencode.json"))
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, json.Unmarshal(data, &root))
	plugin, ok := root["plugin"].([]any)
	require.True(t, ok)
	require.Len(t, plugin, 2)
	assert.Equal(t, legacy, plugin[0])
	assert.Equal(t, staging, plugin[1])
	_, hasPlugins := root["plugins"]
	assert.False(t, hasPlugins)
}

func TestParseSkillFrontmatterFoldedDescription(t *testing.T) {
	body := "---\nname: folded\ndescription: >\n  Folded description\n" +
		"  continues here.\n---\nBody"
	name, desc := parseSkillFrontmatter(body, "fallback")
	require.Equal(t, "folded", name)
	require.Equal(t, "Folded description continues here.", desc)
}

func TestParseSkillFrontmatterCRLFFrontmatter(t *testing.T) {
	body := "---\r\nname: crlf\r\ndescription: Carriage returns are fine.\r\n---\r\nBody"
	name, desc := parseSkillFrontmatter(body, "fallback")
	require.Equal(t, "crlf", name)
	require.Equal(t, "Carriage returns are fine.", desc)
}

func TestParseSkillFrontmatterFallbacks(t *testing.T) {
	name, desc := parseSkillFrontmatter("# No frontmatter\n\nBody.\n", "my-skill")
	require.Equal(t, "my-skill", name)
	require.Equal(t, "Fabrik skill my-skill", desc)
}

func TestOpenCodeSkillManifestDescriptionsAreFull(t *testing.T) {
	manifest, err := openCodeSkillManifest(t.TempDir())
	require.NoError(t, err)
	require.NotEmpty(t, manifest.Skills)
	for _, s := range manifest.Skills {
		require.NotEmpty(t, s.Description, s.ID)
		for _, indicator := range []string{">", ">-", ">+", "|", "|-", "|+"} {
			assert.NotEqual(t, indicator, s.Description, s.ID)
		}
	}
}

func TestInstallOpenCodeAgents(t *testing.T) {
	home := testHome(t)
	repo := t.TempDir()
	var out bytes.Buffer
	require.NoError(t, Install(context.Background(), []string{"opencode"}, repo, false, &out))
	agentPath := filepath.Join(home, ".config", "opencode", "agents", "plan.md")
	assert.FileExists(t, agentPath)
	body, err := os.ReadFile(agentPath)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(body), "---\n"))
}
