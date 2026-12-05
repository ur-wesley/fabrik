package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type flowGateIn struct {
	BoardID           string `json:"board_id"`
	RootID            string `json:"root_id"`
	Gate              string `json:"gate"`
	PendingPatches    int    `json:"pending_patches,omitempty"`
	VerifySkipped     bool   `json:"verify_skipped,omitempty"`
	Type2Threshold    int    `json:"type2_threshold,omitempty"`
	AutoBuildMaxTasks int    `json:"auto_build_max_tasks,omitempty"`
}

// toFlowGateInput maps the tool input to the canvasapi input. Zero thresholds mean the defaults.
func toFlowGateInput(in flowGateIn) canvasapi.FlowGateInput {
	return canvasapi.FlowGateInput{
		BoardID:           in.BoardID,
		RootID:            in.RootID,
		Gate:              in.Gate,
		PendingPatches:    in.PendingPatches,
		VerifySkipped:     in.VerifySkipped,
		Type2Threshold:    in.Type2Threshold,
		AutoBuildMaxTasks: in.AutoBuildMaxTasks,
	}
}

// flowGate evaluates a build-flow gate for a plan subtree.
func flowGate(in flowGateIn) (canvasapi.FlowVerdict, error) {
	//nolint:contextcheck // canvasapi.FlowEvaluateGate has no context parameter; gate evaluation is in-process.
	return canvasapi.FlowEvaluateGate(toFlowGateInput(in))
}

func handleFlowGate(_ context.Context, _ *mcp.CallToolRequest,
	in flowGateIn) (*mcp.CallToolResult, canvasapi.FlowVerdict, error) {
	//nolint:contextcheck // flowGate wraps canvasapi.FlowEvaluateGate, which has no context parameter.
	out, err := flowGate(in)
	if err != nil {
		return nil, canvasapi.FlowVerdict{}, err
	}
	return nil, out, nil
}
