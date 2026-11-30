package canvasapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/connectors"
)

type (
	MCPToolInfo        = connectors.MCPTool
	MCPToolCallResult  = connectors.MCPToolResult
	MCPResourceContent = connectors.MCPResourceContent
)

// CanvasListMCPTools inspects tools exposed by a discovered MCP server.
func CanvasListMCPTools(repoPath, serverName string) ([]MCPToolInfo, error) {
	srv, err := connectors.FindServer(connectors.FabrikRepoRoot(repoPath), serverName)
	if err != nil {
		return nil, err
	}
	return connectors.ListTools(background(), srv)
}

// CanvasCallMCPTool invokes a tool on a discovered MCP server using JSON arguments.
func CanvasCallMCPTool(repoPath, serverName, toolName, argsJSON string) (MCPToolCallResult, error) {
	tool := strings.TrimSpace(toolName)
	if tool == "" {
		return MCPToolCallResult{}, fmt.Errorf("fabrik: tool name is required")
	}
	srv, err := connectors.FindServer(connectors.FabrikRepoRoot(repoPath), serverName)
	if err != nil {
		return MCPToolCallResult{}, err
	}
	args := map[string]any{}
	if trimmed := strings.TrimSpace(argsJSON); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &args); err != nil {
			return MCPToolCallResult{}, fmt.Errorf("fabrik: invalid MCP tool arguments JSON: %w", err)
		}
	}
	return connectors.CallTool(background(), srv, tool, args)
}

// CanvasReadMCPResource reads a resource (such as ui://) from a discovered MCP server.
func CanvasReadMCPResource(repoPath, serverName, uri string) (MCPResourceContent, error) {
	cleanURI := strings.TrimSpace(uri)
	if cleanURI == "" {
		return MCPResourceContent{}, fmt.Errorf("fabrik: resource URI is required")
	}
	srv, err := connectors.FindServer(connectors.FabrikRepoRoot(repoPath), serverName)
	if err != nil {
		return MCPResourceContent{}, err
	}
	return connectors.ReadResource(background(), srv, cleanURI)
}
