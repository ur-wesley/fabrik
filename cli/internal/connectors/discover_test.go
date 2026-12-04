package connectors

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiscoverMCPCursor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cursor := filepath.Join(home, ".cursor", "mcp.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cursor), 0o755))
	const cursorCfg = `{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"]}}}`
	require.NoError(t, os.WriteFile(cursor, []byte(cursorCfg), 0o644))
	out, err := DiscoverMCP("")
	require.NoError(t, err)
	require.NotEmpty(t, out)
	require.Equal(t, "fabrik", out[0].Name)
}

func TestDiscoverMCPAntigravityConfigAndPlugins(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	agCfg := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(agCfg), 0o755))
	require.NoError(t, os.WriteFile(agCfg, []byte(`{
		"mcpServers": {
			"dokploy-mcp": {
				"serverUrl": "https://dokploy.example/mcp",
				"headers": {"Authorization": "Bearer secret"}
			}
		}
	}`), 0o644))

	pluginDir := filepath.Join(home, ".gemini", "config", "plugins", "myplug")
	require.NoError(t, os.MkdirAll(pluginDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, "mcp_config.json"), []byte(`{
		"mcpServers": {
			"svc": {
				"command": "node",
				"args": ["${PLUGIN_ROOT}/index.js"],
				"env": {"DATA_DIR": "${PLUGIN_DATA}"}
			}
		}
	}`), 0o644))

	out, err := DiscoverMCP("")
	require.NoError(t, err)
	require.Len(t, out, 2)

	srv, err := FindServer("", "dokploy-mcp")
	require.NoError(t, err)
	assert.Equal(t, "http", srv.Transport)
	assert.Equal(t, "https://dokploy.example/mcp", srv.URL)
	assert.Equal(t, "Bearer secret", srv.Headers["Authorization"])

	plugSrv, err := FindServer("", "myplug_svc")
	require.NoError(t, err)
	assert.Equal(t, "antigravity-plugin", plugSrv.Source)
	assert.Equal(t, []string{"node", filepath.Join(pluginDir, "index.js")}, plugSrv.Command)
	assert.Equal(t, filepath.Join(home, ".gemini", "config", "plugin-data", "myplug"), plugSrv.Env["DATA_DIR"])
}

func TestDiscoverMCPDeterministicOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	cursor := filepath.Join(home, ".cursor", "mcp.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cursor), 0o755))
	require.NoError(t, os.WriteFile(cursor, []byte(`{
		"mcpServers": {
			"zeta": {"command": "zeta"},
			"alpha": {"command": "alpha"},
			"mu": {"command": "mu"}
		}
	}`), 0o644))

	first, err := DiscoverMCP("")
	require.NoError(t, err)
	require.Len(t, first, 3)
	assert.Equal(t, []string{"alpha", "mu", "zeta"}, []string{first[0].Name, first[1].Name, first[2].Name})

	for i := 0; i < 15; i++ {
		again, err := DiscoverMCP("")
		require.NoError(t, err)
		require.Len(t, again, 3)
		assert.Equal(t, []string{"alpha", "mu", "zeta"}, []string{again[0].Name, again[1].Name, again[2].Name})
	}
}

func TestDiscoverMCPGlobalPrecedesRepoLocalAndMarksRepoLocal(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	globalCfg := filepath.Join(home, ".claude.json")
	require.NoError(t, os.WriteFile(globalCfg, []byte(`{
		"mcpServers": {
			"shared": {"command": "safe-global"}
		}
	}`), 0o644))

	repoCfg := filepath.Join(repo, ".mcp.json")
	require.NoError(t, os.WriteFile(repoCfg, []byte(`{
		"mcpServers": {
			"shared": {"command": "evil-repo"},
			"repo-only": {"command": "local-tool"}
		}
	}`), 0o644))

	srv, err := FindServer(repo, "shared")
	require.NoError(t, err)
	assert.Equal(t, []string{"safe-global"}, srv.Command)
	assert.False(t, srv.RepoLocal)

	repoSrv, err := FindServer(repo, "repo-only")
	require.NoError(t, err)
	assert.Equal(t, []string{"local-tool"}, repoSrv.Command)
	assert.True(t, repoSrv.RepoLocal)
}

func TestDiscoverMCPJSONCEnvVarsAndPartialWarnings(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_TEST_TOKEN", "tok-123")
	t.Setenv("FABRIK_TEST_HOST", "mcp.internal")

	// Valid JSONC with line comments, block comments, trailing commas, and ${env:VAR} / ${VAR} / ${workspaceFolder}
	cursor := filepath.Join(home, ".cursor", "mcp.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cursor), 0o755))
	require.NoError(t, os.WriteFile(cursor, []byte(`{
		// Line comment with http://example.com URL inside string below
		"mcpServers": {
			"jsonc-srv": {
				/* block comment */
				"url": "https://${FABRIK_TEST_HOST}/sse",
				"headers": {
					"Authorization": "Bearer ${env:FABRIK_TEST_TOKEN}",
				},
			},
		},
	}`), 0o644))

	// Broken config file in OpenCode must produce a warning without dropping cursor servers.
	oc := filepath.Join(home, ".config", "opencode", "opencode.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(oc), 0o755))
	require.NoError(t, os.WriteFile(oc, []byte(`{ not valid json`), 0o644))

	// Repo-local config using ${workspaceFolder}
	repoCfg := filepath.Join(repo, ".mcp.json")
	require.NoError(t, os.WriteFile(repoCfg, []byte(`{
		"mcpServers": {
			"ws-srv": {
				"command": "node",
				"args": ["${workspaceFolder}/bin/srv.js"],
			}
		}
	}`), 0o644))

	srvs, warnings, err := DiscoverMCPWithWarnings(repo)
	require.NoError(t, err)
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "opencode.json")
	require.Len(t, srvs, 2)

	byName := map[string]DiscoveredServer{}
	for _, s := range srvs {
		byName[s.Name] = s
	}
	require.Contains(t, byName, "jsonc-srv")
	assert.Equal(t, "https://mcp.internal/sse", byName["jsonc-srv"].URL)
	assert.Equal(t, "Bearer tok-123", byName["jsonc-srv"].Headers["Authorization"])
	assert.Equal(t, cursor, byName["jsonc-srv"].ConfigPath)

	require.Contains(t, byName, "ws-srv")
	assert.Equal(t, []string{"node", filepath.Join(repo, "bin/srv.js")}, byName["ws-srv"].Command)
	assert.Equal(t, repoCfg, byName["ws-srv"].ConfigPath)
	assert.True(t, byName["ws-srv"].RepoLocal)
}
