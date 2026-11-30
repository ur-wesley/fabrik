package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
)

type mcpDiscoverIn struct {
	RepoPath *string `json:"repo_path,omitempty"`
	Query    *string `json:"query,omitempty"`
}

type mcpServerSummary struct {
	Name       string `json:"name"`
	Source     string `json:"source"`
	Transport  string `json:"transport"`
	CommandBin string `json:"command_bin,omitempty"`
	Enabled    bool   `json:"enabled"`
	HasURL     bool   `json:"has_url,omitempty"`
}

type mcpDiscoverOut struct {
	Servers []mcpServerSummary `json:"servers"`
	Count   int                `json:"count"`
}

type mcpListToolsIn struct {
	RepoPath *string `json:"repo_path,omitempty"`
	Query    *string `json:"query,omitempty"`
	Limit    *int    `json:"limit,omitempty"`
	Server   string  `json:"server"`
}

type mcpToolView struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	ResourceURI string          `json:"resource_uri,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
	ReadOnly    bool            `json:"read_only"`
	Destructive bool            `json:"destructive"`
}

type mcpListToolsOut struct {
	Server string        `json:"server"`
	Tools  []mcpToolView `json:"tools"`
	Total  int           `json:"total"`
	Count  int           `json:"count"`
}

type mcpCallToolIn struct {
	Arguments map[string]any `json:"arguments,omitempty"`
	RepoPath  *string        `json:"repo_path,omitempty"`
	Server    string         `json:"server"`
	Tool      string         `json:"tool"`
}

type mcpCallToolOut struct {
	StructuredContent any                     `json:"structured_content,omitempty"`
	Server            string                  `json:"server"`
	Tool              string                  `json:"tool"`
	Content           []connectors.MCPContent `json:"content"`
	IsError           bool                    `json:"is_error"`
}

func resolveConnectorRepo(repoPath *string) string {
	if repoPath != nil && strings.TrimSpace(*repoPath) != "" {
		return connectors.FabrikRepoRoot(strings.TrimSpace(*repoPath))
	}
	return connectors.FabrikRepoRoot("")
}

// matchesServerQuery reports whether a discovered server matches a query substring.
func matchesServerQuery(s connectors.DiscoveredServer, query string) bool {
	return strings.Contains(strings.ToLower(s.Name), query) ||
		strings.Contains(strings.ToLower(s.Source), query)
}

func handleMCPDiscover(_ context.Context,
	_ *mcp.CallToolRequest, in mcpDiscoverIn) (*mcp.CallToolResult, mcpDiscoverOut, error) {
	//nolint:contextcheck // connectors.DiscoverMCP shells out to git via store.RepoRoot; no context API exists upstream.
	servers, err := connectors.DiscoverMCP(resolveConnectorRepo(in.RepoPath))
	if err != nil {
		return nil, mcpDiscoverOut{}, err
	}
	query := ""
	if in.Query != nil {
		query = strings.ToLower(strings.TrimSpace(*in.Query))
	}
	summaries := make([]mcpServerSummary, 0, len(servers))
	for _, s := range servers {
		if query == "" || matchesServerQuery(s, query) {
			var bin string
			if len(s.Command) > 0 {
				bin = filepath.Base(s.Command[0])
			}
			summaries = append(summaries, mcpServerSummary{
				Name:       s.Name,
				Source:     s.Source,
				Transport:  s.Transport,
				Enabled:    s.Enabled,
				CommandBin: bin,
				HasURL:     strings.TrimSpace(s.URL) != "",
			})
		}
	}
	return nil, mcpDiscoverOut{Servers: summaries, Count: len(summaries)}, nil
}

func handleMCPListTools(ctx context.Context,
	_ *mcp.CallToolRequest, in mcpListToolsIn) (*mcp.CallToolResult, mcpListToolsOut, error) {
	//nolint:contextcheck // connectors.FindServer shells out to git via store.RepoRoot; no context API exists upstream.
	srv, err := connectors.FindServer(resolveConnectorRepo(in.RepoPath), in.Server)
	if err != nil {
		return nil, mcpListToolsOut{}, err
	}
	tools, err := connectors.ListTools(ctx, srv)
	if err != nil {
		return nil, mcpListToolsOut{}, err
	}
	query := ""
	if in.Query != nil {
		query = strings.ToLower(strings.TrimSpace(*in.Query))
	}
	limit := 50
	if in.Limit != nil && *in.Limit > 0 {
		limit = *in.Limit
	}
	if limit > 200 {
		limit = 200
	}
	filtered := make([]mcpToolView, 0, len(tools))
	for _, t := range tools {
		if query != "" {
			hay := strings.ToLower(t.Name + " " + t.Title + " " + t.Description)
			if !strings.Contains(hay, query) {
				continue
			}
		}
		ro := isReadOnlyConnectorTool(t.Name, t.ReadOnly)
		filtered = append(filtered, mcpToolView{
			Name:        t.Name,
			Title:       t.Title,
			Description: t.Description,
			InputSchema: t.InputSchema,
			ReadOnly:    ro,
			Destructive: !ro && t.Destructive,
			ResourceURI: t.ResourceURI,
		})
	}
	total := len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return nil, mcpListToolsOut{
		Server: srv.Name,
		Total:  total,
		Count:  len(filtered),
		Tools:  filtered,
	}, nil
}

func handleMCPCallTool(ctx context.Context,
	_ *mcp.CallToolRequest, in mcpCallToolIn) (*mcp.CallToolResult, mcpCallToolOut, error) {
	toolName := strings.TrimSpace(in.Tool)
	if toolName == "" {
		return nil, mcpCallToolOut{}, fmt.Errorf("fabrik: tool name is required")
	}
	//nolint:contextcheck // connectors.FindServer shells out to git via store.RepoRoot; no context API exists upstream.
	srv, err := connectors.FindServer(resolveConnectorRepo(in.RepoPath), in.Server)
	if err != nil {
		return nil, mcpCallToolOut{}, err
	}
	tools, err := connectors.ListTools(ctx, srv)
	if err != nil {
		return nil, mcpCallToolOut{}, err
	}
	var matched *connectors.MCPTool
	for i := range tools {
		if tools[i].Name == toolName {
			matched = &tools[i]
			break
		}
	}
	if matched == nil {
		return nil, mcpCallToolOut{}, fmt.Errorf("fabrik: tool %q not found on MCP server %q", toolName, srv.Name)
	}
	if !isReadOnlyConnectorTool(matched.Name, matched.ReadOnly) {
		return nil, mcpCallToolOut{}, fmt.Errorf("fabrik: refusing mutating tool %s/%s during synthesis; "+
			"wire mutating actions to a window.fabrik.callTool button in a fabrik-widget so the user can confirm in the UI",
			srv.Name, toolName)
	}
	args := in.Arguments
	if args == nil {
		args = map[string]any{}
	}
	res, err := connectors.CallTool(ctx, srv, toolName, args)
	if err != nil {
		return nil, mcpCallToolOut{}, err
	}
	return nil, mcpCallToolOut{
		Server:            srv.Name,
		Tool:              toolName,
		IsError:           res.IsError,
		Content:           res.Content,
		StructuredContent: res.StructuredContent,
	}, nil
}

// mutatingToolVerbs are matched against tool names to detect mutating tools.
var mutatingToolVerbs = []string{ //nolint:gochecknoglobals // read-only verb table, intentionally package-level.
	"delete", "remove", "drop", "kill", "stop", "start", "restart", "redeploy", "deploy", "create",
	"update", "save", "write", "exec", "prune", "clean", "cancel", "clear", "mark", "toggle",
	"assign", "invite", "revoke", "activate", "deactivate", "setup", "reset", "rebuild", "rollback",
	"move", "import", "test",
}

// readOnlyToolPrefixes mark name segments that indicate read-only tools.
var readOnlyToolPrefixes = []string{ //nolint:gochecknoglobals // read-only prefix table, intentionally package-level.
	"get", "list", "read", "search", "find", "show", "status", "logs", "health", "overview",
	"preview", "inspect", "check", "count", "all", "one", "info", "stats", "metrics",
}

func isReadOnlyConnectorTool(name string, annotatedReadOnly bool) bool {
	if annotatedReadOnly {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	for _, bad := range mutatingToolVerbs {
		if strings.Contains(lower, bad) {
			return false
		}
	}
	// Check both full name and hyphen/underscore segment after prefix
	// (e.g. application-readLogs, project-all, docker-getContainers).
	segments := strings.FieldsFunc(lower, func(r rune) bool {
		return r == '-' || r == '_' || r == '/' || r == '.'
	})
	for _, seg := range segments {
		for _, prefix := range readOnlyToolPrefixes {
			if strings.HasPrefix(seg, prefix) {
				return true
			}
		}
	}
	return false
}
