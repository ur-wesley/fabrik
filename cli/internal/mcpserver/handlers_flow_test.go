package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func TestMCPFlowAuthoringAndRunLifecycle(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MCP_TOOLS", "flow_catalog,flow_validate,flow_save,flow_list,flow_get,"+
		"flow_sync,flow_run,flow_runs,flow_delete")

	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))

	srv := NewServer()
	cs := connectTestClient(t, srv)
	ctx := context.Background()

	catRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flow_catalog",
		Arguments: map[string]any{"project_path": repo},
	})
	require.NoError(t, err)
	require.False(t, catRes.IsError)
	require.Contains(t, toolResultJSON(t, catRes), "subagent.builder")

	badVal, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "flow_validate",
		Arguments: map[string]any{
			"definition": map[string]any{
				"slug":  "bad",
				"title": "Bad",
				"nodes": []any{
					map[string]any{"id": "n1", "kind": "subagent.subagent.builder", "title": "Bad",
						"position": map[string]any{"x": 0, "y": 0}},
				},
				"edges": []any{},
			},
		},
	})
	require.NoError(t, err)
	require.Contains(t, toolResultJSON(t, badVal), "double_subagent_prefix")

	goodDef := map[string]any{
		"id":          "flow-mcp-echo",
		"slug":        "mcp-echo",
		"title":       "MCP Echo Flow",
		"description": "Runs a quick notify step",
		"nodes": []any{
			map[string]any{"id": "n_t", "kind": "trigger.manual", "title": "Start",
				"position": map[string]any{"x": 80, "y": 160}},
			map[string]any{"id": "n_b", "kind": "subagent.builder", "title": "Dry Builder",
				"position": map[string]any{"x": 360, "y": 160}},
			map[string]any{"id": "n_n", "kind": "connector.notify", "title": "Done",
				"position": map[string]any{"x": 640, "y": 160},
				"config":   map[string]any{"title": "OK", "message": "Done"}},
		},
		"edges": []any{
			map[string]any{"id": "e1", "from": "n_t", "from_port": "out", "to": "n_b", "to_port": "in"},
			map[string]any{"id": "e2", "from": "n_b", "from_port": "out", "to": "n_n", "to_port": "in"},
		},
	}
	saveRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "flow_save",
		Arguments: map[string]any{
			"project_path": repo,
			"scope":        "repo",
			"definition":   goodDef,
		},
	})
	require.NoError(t, err)
	require.False(t, saveRes.IsError)
	require.FileExists(t, filepath.Join(repo, ".fabrik", "flows", "mcp-echo.yaml"))

	runRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "flow_run",
		Arguments: map[string]any{
			"slug":         "mcp-echo",
			"project_path": repo,
			"dry_run":      true,
		},
	})
	require.NoError(t, err)
	require.False(t, runRes.IsError)
	var runOut map[string]any
	require.NoError(t, json.Unmarshal([]byte(toolResultJSON(t, runRes)), &runOut))
	require.Equal(t, true, runOut["ok"])

	runsRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flow_runs",
		Arguments: map[string]any{"slug": "mcp-echo"},
	})
	require.NoError(t, err)
	require.False(t, runsRes.IsError)
	require.Contains(t, toolResultJSON(t, runsRes), "passed")

	delRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flow_delete",
		Arguments: map[string]any{"slug_or_id": "mcp-echo"},
	})
	require.NoError(t, err)
	require.False(t, delRes.IsError)
	require.Contains(t, toolResultJSON(t, delRes), `"deleted":true`)
}
