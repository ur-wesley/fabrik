package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type subagentRunIn struct {
	Agent       string `json:"agent"`
	Prompt      string `json:"prompt"`
	Description string `json:"description,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	RepoPath    string `json:"repo_path,omitempty"`
	BoardID     string `json:"board_id,omitempty"`
}

// SubagentRun delegates one task to a Fabrik subagent on a (possibly
// cross-provider) target. It shares the canvasapi runner with the queue and
// workflow paths so recursion/permission/env rules stay identical.
func SubagentRun(ctx context.Context, in subagentRunIn) (canvasapi.SubagentRunOut, error) {
	return canvasapi.RunSubagent(ctx, canvasapi.SubagentRunInput{
		Agent:       in.Agent,
		Prompt:      in.Prompt,
		Description: in.Description,
		Provider:    in.Provider,
		Model:       in.Model,
		RepoPath:    in.RepoPath,
		BoardID:     in.BoardID,
	})
}

func handleSubagentRun(ctx context.Context,
	_ *mcp.CallToolRequest, in subagentRunIn) (*mcp.CallToolResult, canvasapi.SubagentRunOut, error) {
	out, err := SubagentRun(ctx, in)
	if err != nil {
		return nil, out, err
	}
	return nil, out, nil
}
