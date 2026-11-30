package canvasapi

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

type canvasAppIn struct {
	Service string `json:"service"`
}

type canvasAppOut struct {
	OK bool `json:"ok"`
}

func TestCanvasMCPAppsRPCs(t *testing.T) {
	t.Cleanup(connectors.ClosePooledSessions)

	srv := mcp.NewServer(&mcp.Implementation{Name: "dokploy-canvas-test", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "application-readLogs",
		Description: "Read logs",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in canvasAppIn) (*mcp.CallToolResult, canvasAppOut, error) {
		return nil, canvasAppOut{OK: in.Service == "api"}, nil
	})
	srv.AddResource(&mcp.Resource{
		URI:      "ui://dokploy/app.html",
		Name:     "App",
		MIMEType: "text/html;profile=mcp-app",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: req.Params.URI, MIMEType: "text/html;profile=mcp-app", Text: "<b>ok</b>"}},
		}, nil
	})

	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true}))
	defer ts.Close()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(home)

	cfg := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cfg), 0o755))
	require.NoError(t, os.WriteFile(cfg, []byte(`{"mcpServers":{"dokploy-mcp":{"serverUrl":"`+ts.URL+`"}}}`), 0o644))

	tools, err := CanvasListMCPTools("", "dokploy-mcp")
	require.NoError(t, err)
	require.Len(t, tools, 1)
	assert.True(t, tools[0].ReadOnly)

	res, err := CanvasCallMCPTool("", "dokploy-mcp", "application-readLogs", `{"service":"api"}`)
	require.NoError(t, err)
	assert.False(t, res.IsError)
	assert.NotNil(t, res.StructuredContent)

	rc, err := CanvasReadMCPResource("", "dokploy-mcp", "ui://dokploy/app.html")
	require.NoError(t, err)
	assert.Equal(t, "<b>ok</b>", rc.Text)
}
