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
	require.NoError(t, os.WriteFile(cursor, []byte(`{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"]}}}`), 0o644))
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
