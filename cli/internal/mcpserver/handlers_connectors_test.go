package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/connectors"
)

type echoLogsIn struct {
	App string `json:"app"`
}

type echoLogsOut struct {
	Logs string `json:"logs"`
}

func TestMCPConnectorProxyTools(t *testing.T) {
	t.Cleanup(connectors.ClosePooledSessions)

	srv := mcp.NewServer(&mcp.Implementation{Name: "dokploy-mock", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "application-readLogs",
		Description: "Read application logs",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in echoLogsIn) (*mcp.CallToolResult, echoLogsOut, error) {
		return nil, echoLogsOut{Logs: "line1 " + in.App}, nil
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "application-redeploy",
		Description: "Redeploy application",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in echoLogsIn) (*mcp.CallToolResult, echoLogsOut, error) {
		return nil, echoLogsOut{Logs: "redeployed"}, nil
	})

	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true}))
	defer ts.Close()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	t.Chdir(home)

	agCfg := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(agCfg), 0o755))
	require.NoError(t, os.WriteFile(agCfg, []byte(`{
		"mcpServers": {
			"dokploy-mcp": {
				"serverUrl": "`+ts.URL+`",
				"headers": {"Authorization": "Bearer super-secret-token"}
			}
		}
	}`), 0o644))

	ctx := context.Background()
	_, disc, err := handleMCPDiscover(ctx, nil, mcpDiscoverIn{})
	require.NoError(t, err)
	require.Equal(t, 1, disc.Count)
	assert.Equal(t, "dokploy-mcp", disc.Servers[0].Name)
	assert.True(t, disc.Servers[0].HasURL)

	_, listed, err := handleMCPListTools(ctx, nil, mcpListToolsIn{Server: "dokploy-mcp"})
	require.NoError(t, err)
	assert.Equal(t, 2, listed.Count)

	_, called, err := handleMCPCallTool(ctx, nil, mcpCallToolIn{
		Server:    "dokploy-mcp",
		Tool:      "application-readLogs",
		Arguments: map[string]any{"app": "web"},
	})
	require.NoError(t, err)
	assert.False(t, called.IsError)
	assert.NotEmpty(t, called.Content)

	_, _, err = handleMCPCallTool(ctx, nil, mcpCallToolIn{
		Server:    "dokploy-mcp",
		Tool:      "application-redeploy",
		Arguments: map[string]any{"app": "web"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refusing mutating tool")
}

func TestIsReadOnlyConnectorToolTokenization(t *testing.T) {
	// False-positive substring traps fixed by word-boundary tokenization.
	assert.True(t, isReadOnlyConnectorTool("getBookmarkedTemplates", false))
	assert.True(t, isReadOnlyConnectorTool("getLatestVersion", false))
	assert.True(t, isReadOnlyConnectorTool("application-readLogs", false))
	assert.True(t, isReadOnlyConnectorTool("docker-getContainers", false))
	assert.True(t, isReadOnlyConnectorTool("project-all", false))

	// Previously missed mutating verbs and false-positive read prefixes ("allow" != "all").
	assert.False(t, isReadOnlyConnectorTool("user-setProfile", false))
	assert.False(t, isReadOnlyConnectorTool("mail-send", false))
	assert.False(t, isReadOnlyConnectorTool("issue_claim", false))
	assert.False(t, isReadOnlyConnectorTool("issue_close", false))
	assert.False(t, isReadOnlyConnectorTool("git_commit", false))
	assert.False(t, isReadOnlyConnectorTool("allow_origin", false))
	assert.False(t, isReadOnlyConnectorTool("install_plugin", false))
	assert.False(t, isReadOnlyConnectorTool("application-redeploy", false))
}
