package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// sessionSwitchAgentIn is the session_switch_agent input: the primary agent the
// next turn must run as, why the caller switches, and an optional prompt to
// continue with so the user does not have to retype it.
type sessionSwitchAgentIn struct { //nolint:govet // fieldalignment: JSON shape mirrors the tool input.
	Agent          string `json:"agent"`
	Reason         string `json:"reason,omitempty"`
	ContinuePrompt string `json:"continue_prompt,omitempty"`
}

// SessionSwitchAgent switches the calling chat session's primary agent for the
// next turn, in the same session, through the live host (the same code path the
// chat UI uses). An invalid agent name, a read-only session that forbids a
// writing agent, and an offline host all fail with an explicit error.
func SessionSwitchAgent(ctx context.Context, in sessionSwitchAgentIn) (any, error) {
	agent := strings.TrimSpace(in.Agent)
	if agent == "" {
		return nil, fmt.Errorf("fabrik: session_switch_agent needs an agent " +
			"(plan|build|discuss|canvas|architect|dispatch|general)")
	}
	return callHostThread(ctx, "/v1/queue/dispatch", map[string]any{
		"action":          "session.switch_agent",
		"agent":           agent,
		"reason":          strings.TrimSpace(in.Reason),
		"continue_prompt": strings.TrimSpace(in.ContinuePrompt),
	})
}

func handleSessionSwitchAgent(ctx context.Context,
	_ *mcp.CallToolRequest, in sessionSwitchAgentIn) (*mcp.CallToolResult, any, error) {
	out, err := SessionSwitchAgent(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}
