package mcpserver

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestChatCatalogAndScopedCalls(t *testing.T) {
	repo := initSessionRepo(t, "Ticket from this project")
	cfg := SessionConfig{RawTools: "chat", Cwd: repo, AccessMode: "read-only"}
	cs := connectTestClient(t, NewServerWithConfig(cfg))
	require.Equal(t, []string{"chat_render_html", "fabrik_call", "fabrik_search"}, listToolNames(t, cs))
	require.NotContains(t, cs.InitializeResult().Instructions, "issue_claim")
	result := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "ticket"})
	require.Contains(t, result, "issue_show")
	require.NotContains(t, result, "issue_create")
	result = callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "issue_show"})
	require.Contains(t, result, "input_schema")
	require.NotContains(t, result, "canvas_")
	result = callSessionTool(t, cs, "fabrik_call", map[string]any{"tool": "issue_list"})
	require.Contains(t, result, "Ticket from this project")
	for _, name := range []string{"issue_create", "canvas_patch", "fabrik_call", "fabrik_exec", "git_ship", "missing"} {
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{"tool": name, "arguments": map[string]string{"title": "should not exist"}}})
		require.NoError(t, err)
		require.True(t, res.IsError, name)
	}
}

func TestChatTurnCapabilitiesAndRetries(t *testing.T) {
	ctx := t.Context()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	repo := initSessionRepo(t, "existing")
	project, err := canvasstore.CreateProject(ctx, "demo", repo)
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, project.ID, "Demo")
	require.NoError(t, err)
	s, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "test", "[]")
	require.NoError(t, err)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{RawTools: "chat", Cwd: repo, SessionID: s.ID, BoardID: b.ID}))
	turn := func(text string) {
		_, e := canvasstore.AppendChatMessage(ctx, s.ID, "user", text, "", "")
		require.NoError(t, e)
	}
	catalog := func() string { return callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "board"}) }
	turn("What is a mutex?")
	require.NotContains(t, catalog(), "canvas_state")
	turn("Explain how the board renderer works. Don't change anything.")
	require.NotContains(t, catalog(), "canvas_patch")
	turn("Show the selected card")
	require.Contains(t, catalog(), "canvas_state")
	require.NotContains(t, catalog(), "canvas_patch")
	turn("Add a child card")
	require.Contains(t, catalog(), "canvas_patch")
	turn("Track steps one and two")
	for _, title := range []string{"First", "Second", "First", "Second"} {
		res := callSessionTool(t, cs, "fabrik_call", map[string]any{"tool": "issue_create", "arguments": map[string]any{"title": title}})
		require.Contains(t, res, title)
	}
	saved, err := canvasstore.GetACPSession(ctx, s.ID)
	require.NoError(t, err)
	var data map[string][]string
	require.NoError(t, json.Unmarshal([]byte(saved.ToolsConfigJSON), &data))
	require.Len(t, data["linked_issues"], 2)
	_, err = canvasstore.SetACPSessionToolsConfig(ctx, s.ID, `{"mcp":{"fabrik":false}}`)
	require.NoError(t, err)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_search", Arguments: map[string]string{"query": "ticket"}})
	require.NoError(t, err)
	require.True(t, res.IsError)
}

// TestChatInstructionsMentionRenderHTML: every provider reads the display tool
// contract from the MCP server instructions, so no turn has to learn it from an
// agent template or a slash command.
func TestChatInstructionsMentionRenderHTML(t *testing.T) {
	repo := initSessionRepo(t, "chart")
	cfg := SessionConfig{RawTools: "chat", Cwd: repo, AccessMode: "read-only"}
	cs := connectTestClient(t, NewServerWithConfig(cfg))
	instructions := cs.InitializeResult().Instructions
	require.Contains(t, instructions, "chat_render_html")
	require.Contains(t, instructions, "mermaid")
	require.NotContains(t, instructions, "fabrik-widget")
	require.NotContains(t, instructions, "visualize")
}
