package mcpserver

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWikiToolsAndResources(t *testing.T) {
	dir := setupParityRepo(t)
	t.Setenv("FABRIK_MCP_TOOLS", "all")

	srv := NewServer()
	cs := connectTestClient(t, srv)
	ctx := context.Background()

	// Build deterministic wiki via MCP tool
	buildRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "wiki_build",
		Arguments: map[string]any{
			"project_path": dir,
			"mode":         "deterministic",
			"site":         true,
		},
	})
	require.NoError(t, err)
	require.False(t, buildRes.IsError, toolResultJSON(t, buildRes))
	assert.Contains(t, toolResultJSON(t, buildRes), `"pages_total"`)

	// Status should report exists=true, stale=false
	stRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "wiki_status",
		Arguments: map[string]any{"project_path": dir},
	})
	require.NoError(t, err)
	require.False(t, stRes.IsError)
	stJSON := toolResultJSON(t, stRes)
	assert.Contains(t, stJSON, `"exists":true`)
	assert.Contains(t, stJSON, `"stale":false`)

	// List & Read
	listRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "wiki_list",
		Arguments: map[string]any{"project_path": dir},
	})
	require.NoError(t, err)
	require.False(t, listRes.IsError)
	assert.Contains(t, toolResultJSON(t, listRes), `"index"`)

	readRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "wiki_read",
		Arguments: map[string]any{"project_path": dir, "slug": "llms"},
	})
	require.NoError(t, err)
	require.False(t, readRes.IsError)
	assert.Contains(t, toolResultJSON(t, readRes), "Wiki Pages")

	// Fuzzy search
	searchRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "wiki_search",
		Arguments: map[string]any{"project_path": dir, "query": "architecture"},
	})
	require.NoError(t, err)
	require.False(t, searchRes.IsError)
	assert.Contains(t, toolResultJSON(t, searchRes), `"hits"`)

	// Ask
	askRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "wiki_ask",
		Arguments: map[string]any{"project_path": dir, "question": "What architecture modules exist?"},
	})
	require.NoError(t, err)
	require.False(t, askRes.IsError)
	assert.Contains(t, toolResultJSON(t, askRes), `"answer"`)
}
