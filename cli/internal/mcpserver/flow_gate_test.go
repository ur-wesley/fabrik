package mcpserver

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestFlowGateHandlerPlanAndApprove(t *testing.T) {
	ctx, boardID, _, root, _ := setupCanvasBoard(t)

	plan, err := flowGate(flowGateIn{BoardID: boardID, RootID: root.ID, Gate: "plan"})
	require.NoError(t, err)
	assert.Equal(t, "plan", plan.Gate)
	assert.Equal(t, "auto", plan.Verdict)

	// The root has no task cards yet, so approve is blocked.
	approve, err := flowGate(flowGateIn{BoardID: boardID, RootID: root.ID, Gate: "approve"})
	require.NoError(t, err)
	assert.Equal(t, "block", approve.Verdict)

	task, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task", Body: "criteria",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, boardID, root.ID, task.ID, "leads_to", false, 1)
	require.NoError(t, err)
	approve, err = flowGate(flowGateIn{BoardID: boardID, RootID: root.ID, Gate: "approve"})
	require.NoError(t, err)
	assert.NotEqual(t, "block", approve.Verdict)
}

func TestFlowGateHandlerRequiresBoard(t *testing.T) {
	_, err := flowGate(flowGateIn{Gate: "plan"})
	require.Error(t, err)
}

func TestFlowGateToolRoundTrip(t *testing.T) {
	ctx, boardID, _, root, _ := setupCanvasBoard(t)
	t.Setenv("FABRIK_MCP_TOOLS", "flow_gate")

	srv := NewServer()
	cs := connectTestClient(t, srv)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flow_gate",
		Arguments: map[string]any{"board_id": boardID, "root_id": root.ID, "gate": "plan"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	raw, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, "plan", got["gate"])
	assert.Equal(t, "auto", got["verdict"])
}

func TestFlowGateInputPassesThresholds(t *testing.T) {
	got := toFlowGateInput(flowGateIn{
		BoardID:           "b1",
		RootID:            "r1",
		Gate:              "build",
		PendingPatches:    2,
		VerifySkipped:     true,
		Type2Threshold:    85,
		AutoBuildMaxTasks: 5,
	})
	assert.Equal(t, 85, got.Type2Threshold)
	assert.Equal(t, 5, got.AutoBuildMaxTasks)
	assert.Equal(t, 2, got.PendingPatches)
	assert.True(t, got.VerifySkipped)
	assert.Equal(t, "build", got.Gate)

	defaults := toFlowGateInput(flowGateIn{BoardID: "b1", RootID: "r1", Gate: "plan"})
	assert.Equal(t, 0, defaults.Type2Threshold, "zero means the canvasflow default")
	assert.Equal(t, 0, defaults.AutoBuildMaxTasks, "zero means the canvasflow default")
}

func TestFlowGateToolAcceptsThresholds(t *testing.T) {
	ctx, boardID, _, root, _ := setupCanvasBoard(t)
	t.Setenv("FABRIK_MCP_TOOLS", "flow_gate")

	srv := NewServer()
	cs := connectTestClient(t, srv)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "flow_gate",
		Arguments: map[string]any{
			"board_id":             boardID,
			"root_id":              root.ID,
			"gate":                 "plan",
			"type2_threshold":      85,
			"auto_build_max_tasks": 5,
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError, "tool must accept the threshold inputs")
	raw, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, "plan", got["gate"])
}
