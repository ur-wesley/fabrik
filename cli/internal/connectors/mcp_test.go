package connectors

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type logArgs struct {
	App string `json:"app"`
}

type logOut struct {
	Lines []string `json:"lines"`
}

func TestStreamableHTTPListCallReadAndPool(t *testing.T) {
	t.Cleanup(ClosePooledSessions)

	srv := mcp.NewServer(&mcp.Implementation{Name: "dokploy-test", Version: "1.0.0"}, nil)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "application-readLogs",
		Description: "Read app logs",
		Annotations: &mcp.ToolAnnotations{
			Title:        "Read Application Logs",
			ReadOnlyHint: true,
		},
		Meta: mcp.Meta{
			"ui": map[string]any{"resourceUri": "ui://dokploy/logs.html"},
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in logArgs) (*mcp.CallToolResult, logOut, error) {
		return nil, logOut{Lines: []string{"started " + in.App, "ready"}}, nil
	})

	srv.AddResource(&mcp.Resource{
		URI:      "ui://dokploy/logs.html",
		Name:     "Logs View",
		MIMEType: "text/html;profile=mcp-app",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{
				{
					URI:      req.Params.URI,
					MIMEType: "text/html;profile=mcp-app",
					Text:     "<div>inline app</div>",
				},
			},
		}, nil
	})

	var sawAuthHeader bool
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		if r.Header.Get("X-Api-Key") == "tok-123" {
			sawAuthHeader = true
		}
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true})

	ts := httptest.NewServer(handler)
	defer ts.Close()

	ds := DiscoveredServer{
		Name:      "dokploy-mcp",
		Transport: "http",
		Source:    "antigravity",
		URL:       ts.URL,
		Headers:   map[string]string{"X-Api-Key": "tok-123"},
		Enabled:   true,
	}

	ctx := context.Background()
	tools, err := ListTools(ctx, ds)
	require.NoError(t, err)
	require.Len(t, tools, 1)
	assert.Equal(t, "application-readLogs", tools[0].Name)
	assert.Equal(t, "Read Application Logs", tools[0].Title)
	assert.True(t, tools[0].ReadOnly)
	assert.False(t, tools[0].Destructive)
	assert.Equal(t, "ui://dokploy/logs.html", tools[0].ResourceURI)
	assert.True(t, sawAuthHeader)

	res, err := CallTool(ctx, ds, "application-readLogs", map[string]any{"app": "api"})
	require.NoError(t, err)
	assert.False(t, res.IsError)
	assert.NotEmpty(t, res.Content)
	assert.NotNil(t, res.StructuredContent)

	resContent, err := ReadResource(ctx, ds, "ui://dokploy/logs.html")
	require.NoError(t, err)
	assert.Equal(t, "<div>inline app</div>", resContent.Text)
	assert.Equal(t, "text/html;profile=mcp-app", resContent.MIMEType)
}

func TestValidateAndProbeServer(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "probe-ok", Version: "1.0.0"}, nil)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true})
	ts := httptest.NewServer(handler)
	defer ts.Close()

	require.NoError(t, ProbeServer(context.Background(), DiscoveredServer{
		Name:      "working-http",
		Transport: "http",
		URL:       ts.URL,
		Enabled:   true,
	}))

	err := ValidateServer(DiscoveredServer{
		Name:    "missing-bin",
		Command: []string{"definitely-does-not-exist-fabrik-mcp-bin"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "command not found")

	err = ProbeServer(context.Background(), DiscoveredServer{
		Name:      "bad-status-http",
		Transport: "http",
		URL:       "http://127.0.0.1:1/closed",
	})
	require.Error(t, err)
}

func TestCallToolRichContentMetaAndUICapability(t *testing.T) {
	t.Cleanup(ClosePooledSessions)

	var seenUIExt bool
	srv := mcp.NewServer(&mcp.Implementation{Name: "rich-mcp", Version: "1.0.0"}, nil)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "rich-output",
		Description: "Returns image, audio, embedded resource, and ui meta",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		if req.Session != nil {
			if initParams := req.Session.InitializeParams(); initParams != nil && initParams.Capabilities != nil {
				if _, ok := initParams.Capabilities.Extensions["io.modelcontextprotocol/ui"]; ok {
					seenUIExt = true
				}
			}
		}
		return &mcp.CallToolResult{
			Meta: mcp.Meta{"ui": map[string]any{"resourceUri": "ui://rich/view.html"}},
			Content: []mcp.Content{
				&mcp.TextContent{Text: "summary"},
				&mcp.ImageContent{Data: []byte("png-bytes"), MIMEType: "image/png"},
				&mcp.AudioContent{Data: []byte("wav-bytes"), MIMEType: "audio/wav"},
				&mcp.EmbeddedResource{Resource: &mcp.ResourceContents{
					URI:      "ui://rich/view.html",
					MIMEType: "text/html;profile=mcp-app",
					Text:     "<div>app</div>",
				}},
			},
		}, nil, nil
	})

	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: false}))
	defer ts.Close()

	ds := DiscoveredServer{
		Name:      "rich-mcp",
		Transport: "http",
		URL:       ts.URL,
		Enabled:   true,
	}
	res, err := CallTool(context.Background(), ds, "rich-output", nil)
	require.NoError(t, err)
	assert.True(t, seenUIExt, "client should advertise io.modelcontextprotocol/ui extension")
	assert.Equal(t, "ui://rich/view.html", res.ResourceURI)
	assert.NotNil(t, res.Meta)
	require.Len(t, res.Content, 4)
	assert.Equal(t, "text", res.Content[0].Type)
	assert.Equal(t, "image", res.Content[1].Type)
	assert.Equal(t, "image/png", res.Content[1].MIMEType)
	assert.NotEmpty(t, res.Content[1].Data)
	assert.Equal(t, "audio", res.Content[2].Type)
	assert.Equal(t, "audio/wav", res.Content[2].MIMEType)
	assert.NotEmpty(t, res.Content[2].Data)
	assert.Equal(t, "embedded_resource", res.Content[3].Type)
	require.NotNil(t, res.Content[3].Resource)
	assert.Equal(t, "ui://rich/view.html", res.Content[3].Resource.URI)
	assert.Equal(t, "<div>app</div>", res.Content[3].Resource.Text)
}
