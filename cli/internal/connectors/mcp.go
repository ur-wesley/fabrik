package connectors

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxMCPPages = 20

// ListTools connects to an MCP server (reusing pooled sessions) and returns paginated tool metadata.
func ListTools(ctx context.Context, srv DiscoveredServer) ([]MCPTool, error) {
	var out []MCPTool
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		var cursor string
		for page := 0; page < maxMCPPages; page++ {
			var params *mcp.ListToolsParams
			if cursor != "" {
				params = &mcp.ListToolsParams{Cursor: cursor}
			}
			res, err := cs.ListTools(callCtx, params)
			if err != nil {
				return err
			}
			for _, tool := range res.Tools {
				schema, merr := json.Marshal(tool.InputSchema)
				if merr != nil {
					return merr
				}
				item := MCPTool{
					Name:        tool.Name,
					Title:       toolTitle(tool),
					Description: tool.Description,
					InputSchema: schema,
					ResourceURI: metaResourceURI(tool.Meta),
				}
				if tool.Annotations != nil {
					item.ReadOnly = tool.Annotations.ReadOnlyHint
					if tool.Annotations.DestructiveHint != nil {
						item.Destructive = *tool.Annotations.DestructiveHint
					} else {
						item.Destructive = !item.ReadOnly
					}
				}
				out = append(out, item)
			}
			if res.NextCursor == "" {
				break
			}
			cursor = res.NextCursor
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CallTool invokes one MCP tool with JSON arguments and returns all content types, structured output, and _meta.
func CallTool(ctx context.Context, srv DiscoveredServer, toolName string, args map[string]any) (MCPToolResult, error) {
	var out MCPToolResult
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		res, err := cs.CallTool(callCtx, &mcp.CallToolParams{Name: toolName, Arguments: args})
		if err != nil {
			return err
		}
		out = convertCallToolResult(res)
		return nil
	})
	if err != nil {
		return MCPToolResult{}, err
	}
	return out, nil
}

func convertCallToolResult(res *mcp.CallToolResult) MCPToolResult {
	out := MCPToolResult{
		IsError:           res.IsError,
		StructuredContent: res.StructuredContent,
	}
	if len(res.Meta) > 0 {
		out.Meta = map[string]any(res.Meta)
		out.ResourceURI = metaResourceURI(res.Meta)
	}
	for _, c := range res.Content {
		switch typed := c.(type) {
		case *mcp.TextContent:
			out.Content = append(out.Content, MCPContent{Type: "text", Text: typed.Text})
		case *mcp.ImageContent:
			out.Content = append(out.Content, MCPContent{
				Type:     "image",
				MIMEType: typed.MIMEType,
				Data:     base64.StdEncoding.EncodeToString(typed.Data),
			})
		case *mcp.AudioContent:
			out.Content = append(out.Content, MCPContent{
				Type:     "audio",
				MIMEType: typed.MIMEType,
				Data:     base64.StdEncoding.EncodeToString(typed.Data),
			})
		case *mcp.ResourceLink:
			out.Content = append(out.Content, MCPContent{
				Type:     "resource_link",
				Text:     typed.URI,
				URI:      typed.URI,
				MIMEType: typed.MIMEType,
			})
			if out.ResourceURI == "" && strings.HasPrefix(typed.URI, "ui://") {
				out.ResourceURI = typed.URI
			}
		case *mcp.EmbeddedResource:
			if typed.Resource == nil {
				continue
			}
			rc := &MCPResourceContent{
				URI:      typed.Resource.URI,
				MIMEType: typed.Resource.MIMEType,
				Text:     typed.Resource.Text,
			}
			if len(typed.Resource.Blob) > 0 {
				rc.BlobBase64 = base64.StdEncoding.EncodeToString(typed.Resource.Blob)
			}
			out.Content = append(out.Content, MCPContent{
				Type:     "embedded_resource",
				URI:      typed.Resource.URI,
				MIMEType: typed.Resource.MIMEType,
				Resource: rc,
			})
			if out.ResourceURI == "" && strings.HasPrefix(typed.Resource.URI, "ui://") {
				out.ResourceURI = typed.Resource.URI
			}
		}
	}
	return out
}

// ListResources enumerates available resources on an MCP server across paginated pages.
func ListResources(ctx context.Context, srv DiscoveredServer) ([]MCPResource, error) {
	var out []MCPResource
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		var cursor string
		for page := 0; page < maxMCPPages; page++ {
			var params *mcp.ListResourcesParams
			if cursor != "" {
				params = &mcp.ListResourcesParams{Cursor: cursor}
			}
			res, err := cs.ListResources(callCtx, params)
			if err != nil {
				return err
			}
			for _, r := range res.Resources {
				out = append(out, MCPResource{
					URI:         r.URI,
					Name:        r.Name,
					Title:       r.Title,
					Description: r.Description,
					MIMEType:    r.MIMEType,
				})
			}
			if res.NextCursor == "" {
				break
			}
			cursor = res.NextCursor
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReadResource reads a resource (such as a ui:// MCP App document) from an MCP server.
func ReadResource(ctx context.Context, srv DiscoveredServer, uri string) (MCPResourceContent, error) {
	var out MCPResourceContent
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		res, err := cs.ReadResource(callCtx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			return err
		}
		for _, item := range res.Contents {
			if item == nil {
				continue
			}
			out = MCPResourceContent{
				URI:      item.URI,
				MIMEType: item.MIMEType,
				Text:     item.Text,
			}
			if len(item.Blob) > 0 {
				out.BlobBase64 = base64.StdEncoding.EncodeToString(item.Blob)
			}
			return nil
		}
		return fmt.Errorf("fabrik: resource %q returned empty contents", uri)
	})
	if err != nil {
		return MCPResourceContent{}, err
	}
	return out, nil
}

// ValidateServer checks that an MCP server configuration has a reachable target
// (valid HTTP/SSE URL or resolvable command binary) without executing the server.
func ValidateServer(srv DiscoveredServer) error {
	rawURL := strings.TrimSpace(srv.URL)
	if rawURL != "" {
		if strings.Contains(rawURL, "${") {
			return fmt.Errorf("unresolved template placeholder in URL")
		}
		parsed, err := url.ParseRequestURI(rawURL)
		if err != nil || parsed.Host == "" {
			return fmt.Errorf("invalid URL %q", rawURL)
		}
		scheme := strings.ToLower(parsed.Scheme)
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
		}
		return nil
	}
	if len(srv.Command) == 0 || strings.TrimSpace(srv.Command[0]) == "" {
		return fmt.Errorf("no command or URL configured")
	}
	bin := strings.TrimSpace(srv.Command[0])
	if strings.Contains(bin, "${") {
		return fmt.Errorf("unresolved template placeholder in command")
	}
	if strings.ContainsAny(bin, `/\`) {
		info, err := os.Stat(bin)
		if err != nil || info.IsDir() {
			return fmt.Errorf("command not found: %s", bin)
		}
		return nil
	}
	if _, err := exec.LookPath(bin); err != nil {
		return fmt.Errorf("command not found: %s", bin)
	}
	return nil
}

// ProbeServer validates and dials an ephemeral MCP session to verify the server initializes cleanly.
func ProbeServer(ctx context.Context, srv DiscoveredServer) error {
	if err := ValidateServer(srv); err != nil {
		return err
	}
	if ctx == nil {
		return fmt.Errorf("fabrik: MCP probe requires a context")
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultProbeTimeout)
		defer cancel()
	}
	cs, err := dialEphemeral(ctx, srv)
	if err != nil {
		return err
	}
	defer closeQuiet(cs)
	initRes := cs.InitializeResult()
	if initRes == nil || initRes.Capabilities == nil || initRes.Capabilities.Tools != nil {
		if _, err := cs.ListTools(ctx, nil); err != nil {
			return err
		}
	}
	return nil
}

func toolTitle(tool *mcp.Tool) string {
	if tool == nil {
		return ""
	}
	if strings.TrimSpace(tool.Title) != "" {
		return strings.TrimSpace(tool.Title)
	}
	if tool.Annotations != nil && strings.TrimSpace(tool.Annotations.Title) != "" {
		return strings.TrimSpace(tool.Annotations.Title)
	}
	return ""
}

func metaResourceURI(meta mcp.Meta) string {
	if len(meta) == 0 {
		return ""
	}
	if ui, ok := meta["ui"].(map[string]any); ok {
		if uri, ok := ui["resourceUri"].(string); ok && strings.HasPrefix(uri, "ui://") {
			return uri
		}
	}
	if uri, ok := meta["ui/resourceUri"].(string); ok && strings.HasPrefix(uri, "ui://") {
		return uri
	}
	return ""
}
