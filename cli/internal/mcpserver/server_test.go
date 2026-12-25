package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/usage"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func connectTestClient(t *testing.T, srv *mcp.Server) *mcp.ClientSession {
	t.Helper()
	t.Cleanup(export.CancelPendingForTest)
	flushUsageOnCleanup(t)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(t.Context(), st, nil)
	require.NoError(t, err)
	t.Cleanup(func() { closeQuiet(ss) })
	c := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	cs, err := c.Connect(t.Context(), ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { closeQuiet(cs) })
	return cs
}

// flushUsageOnCleanup waits for the background usage writer before the test's
// temp dirs are removed. Call it after creating them: cleanups run in reverse.
func flushUsageOnCleanup(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		require.NoError(t, usage.FlushMCPUsage(ctx))
	})
}

func listToolNames(t *testing.T, cs *mcp.ClientSession) []string {
	res, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

func TestDefaultToolNames(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "")
	want := slices.Sorted(slices.Values(defaultTools))
	got := slices.Sorted(slices.Values(EnabledToolNames()))
	assert.Equal(t, want, got)

	srv := NewServer()
	cs := connectTestClient(t, srv)
	assert.Equal(t, want, listToolNames(t, cs))
}

func TestAllToolsIncludesExtras(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	names := EnabledToolNames()
	for _, extra := range extraTools {
		assert.Contains(t, names, extra)
	}
	srv := NewServer()
	cs := connectTestClient(t, srv)
	listed := listToolNames(t, cs)
	for _, extra := range extraTools {
		assert.Contains(t, listed, extra)
	}
}

func TestMemSaveAndSearch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	t.Setenv("FABRIK_MCP_TOOLS", "mem_save,mem_search")

	srv := NewServer()
	cs := connectTestClient(t, srv)
	ctx := context.Background()

	saveRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "mem_save",
		Arguments: map[string]any{
			"title":   "mcp test",
			"content": "unique mcp token xyzzy",
			"kind":    "discovery",
		},
	})
	require.NoError(t, err)
	require.False(t, saveRes.IsError)

	searchRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "mem_search",
		Arguments: map[string]any{"query": "xyzzy"},
	})
	require.NoError(t, err)
	require.False(t, searchRes.IsError)
	body := toolResultJSON(t, searchRes)
	assert.Contains(t, body, "xyzzy")
}

func TestGraphSmartNotIndexed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MCP_TOOLS", "graph_smart")
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	prev, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() {
		if cerr := os.Chdir(prev); cerr != nil {
			t.Logf("restore working directory: %v", cerr)
		}
	})

	srv := NewServer()
	cs := connectTestClient(t, srv)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "graph_smart",
		Arguments: map[string]any{"query": "main"},
	})
	require.NoError(t, err)
	require.True(t, res.IsError, "unindexed repo must fail naming graph build, got: %s", toolResultJSON(t, res))
	assert.Contains(t, toolResultJSON(t, res), "graph build")
}

func toolResultJSON(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res.StructuredContent != nil {
		b, err := json.Marshal(res.StructuredContent)
		require.NoError(t, err)
		return string(b)
	}
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			return tc.Text
		}
	}
	t.Fatal("no tool result content")
	return ""
}

func TestCanvasQueueMCPTool(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Setenv("FABRIK_MCP_TOOLS", "canvas_queue")
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)

	ctx := context.Background()
	proj, err := canvasstore.CreateProject(ctx, "Queue project", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Queue board")
	require.NoError(t, err)
	thought, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  "task",
		Title: "Implement auth token check",
		Body:  "Acceptance: tests pass",
	})
	require.NoError(t, err)

	srv := NewServer()
	cs := connectTestClient(t, srv)

	enqRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "canvas_queue",
		Arguments: map[string]any{
			"action":     "enqueue",
			"board_id":   board.ID,
			"thought_id": thought.ID,
			"kind":       "build",
		},
	})
	require.NoError(t, err)
	require.False(t, enqRes.IsError, toolResultJSON(t, enqRes))
	assert.Contains(t, toolResultJSON(t, enqRes), `"kind":"build"`)

	listRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "canvas_queue",
		Arguments: map[string]any{
			"action":   "list",
			"board_id": board.ID,
		},
	})
	require.NoError(t, err)
	require.False(t, listRes.IsError)
	assert.Contains(t, toolResultJSON(t, listRes), `"status":"queued"`)

	procRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "canvas_queue",
		Arguments: map[string]any{
			"action":   "process",
			"board_id": board.ID,
		},
	})
	require.NoError(t, err)
	require.False(t, procRes.IsError)
	assert.Contains(t, toolResultJSON(t, procRes), `"status":"done"`)
}

func TestIssueTransitionAndUpdateMCPTools(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	t.Setenv("FABRIK_MCP_TOOLS", "all")
	srv := NewServer()
	cs := connectTestClient(t, srv)
	ctx := context.Background()

	createRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "issue_create",
		Arguments: map[string]any{
			"title":        "Epic ticket",
			"kind":         "epic",
			"status":       "backlog",
			"labels":       []string{"ui", "workflow"},
			"project_path": dir,
		},
	})
	require.NoError(t, err)
	require.False(t, createRes.IsError, toolResultJSON(t, createRes))
	var epic issuestore.Issue
	require.NoError(t, json.Unmarshal([]byte(toolResultJSON(t, createRes)), &epic))

	taskRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "issue_create",
		Arguments: map[string]any{
			"title":        "Child task",
			"kind":         "task",
			"parent_id":    epic.ID,
			"project_path": dir,
		},
	})
	require.NoError(t, err)
	require.False(t, taskRes.IsError, toolResultJSON(t, taskRes))
	var task issuestore.Issue
	require.NoError(t, json.Unmarshal([]byte(toolResultJSON(t, taskRes)), &task))

	transRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "issue_transition",
		Arguments: map[string]any{
			"id":           task.ID,
			"status":       "in_review",
			"note":         "ready for review",
			"project_path": dir,
		},
	})
	require.NoError(t, err)
	require.False(t, transRes.IsError, toolResultJSON(t, transRes))
	assert.Contains(t, toolResultJSON(t, transRes), `"status":"in_review"`)

	updRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "issue_update",
		Arguments: map[string]any{
			"id":           task.ID,
			"status":       "needs_testing",
			"labels":       []string{"qa"},
			"project_path": dir,
		},
	})
	require.NoError(t, err)
	require.False(t, updRes.IsError, toolResultJSON(t, updRes))
	assert.Contains(t, toolResultJSON(t, updRes), `"status":"needs_testing"`)
	assert.Contains(t, toolResultJSON(t, updRes), `"qa"`)
}
