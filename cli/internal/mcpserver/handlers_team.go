package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

type agentListIn struct {
	IncludeArchived *bool `json:"include_archived,omitempty"`
}

type agentListOut struct {
	Agents []canvasstore.AgentProfile `json:"agents"`
	Count  int                       `json:"count"`
}

type squadListIn struct {
	IncludeArchived *bool `json:"include_archived,omitempty"`
}

type squadListOut struct {
	Squads []canvasstore.Squad `json:"squads"`
	Count  int                 `json:"count"`
}

type squadBriefsIn struct {
	SquadID string `json:"squad_id"`
}

type squadActivityIn struct {
	SquadID string  `json:"squad_id"`
	Verdict *string `json:"verdict,omitempty"`
	Reason  *string `json:"reason,omitempty"`
	RunID   *string `json:"run_id,omitempty"`
	IssueID *string `json:"issue_id,omitempty"`
}

func handleAgentList(ctx context.Context, _ *mcp.CallToolRequest, in agentListIn) (*mcp.CallToolResult, agentListOut, error) {
	include := false
	if in.IncludeArchived != nil {
		include = *in.IncludeArchived
	}
	agents, err := canvasapi.ListTeamAgents(ctx, include)
	if err != nil {
		return nil, agentListOut{}, err
	}
	if agents == nil {
		agents = []canvasstore.AgentProfile{}
	}
	return nil, agentListOut{Agents: agents, Count: len(agents)}, nil
}

func handleSquadList(ctx context.Context, _ *mcp.CallToolRequest, in squadListIn) (*mcp.CallToolResult, squadListOut, error) {
	include := false
	if in.IncludeArchived != nil {
		include = *in.IncludeArchived
	}
	squads, err := canvasapi.ListTeamSquads(ctx, include)
	if err != nil {
		return nil, squadListOut{}, err
	}
	if squads == nil {
		squads = []canvasstore.Squad{}
	}
	return nil, squadListOut{Squads: squads, Count: len(squads)}, nil
}

func handleSquadBriefs(ctx context.Context, _ *mcp.CallToolRequest, in squadBriefsIn) (*mcp.CallToolResult, scheduler.SquadBriefPreview, error) {
	prev, err := canvasapi.PreviewTeamSquadBriefs(ctx, in.SquadID)
	if err != nil {
		return nil, scheduler.SquadBriefPreview{}, err
	}
	return nil, prev, nil
}

func handleSquadActivity(ctx context.Context, _ *mcp.CallToolRequest, in squadActivityIn) (*mcp.CallToolResult, any, error) {
	if in.Verdict != nil && *in.Verdict != "" {
		sq, err := canvasapi.GetTeamSquad(ctx, in.SquadID)
		if err != nil {
			return nil, nil, err
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		runID := ""
		if in.RunID != nil {
			runID = *in.RunID
		}
		issueID := ""
		if in.IssueID != nil {
			issueID = *in.IssueID
		}
		a, err := canvasapi.RecordTeamSquadActivity(ctx, canvasstore.SquadActivityInput{
			SquadID: sq.ID, Verdict: *in.Verdict, Reason: reason, RunID: runID, IssueID: issueID,
		})
		if err != nil {
			return nil, nil, err
		}
		return nil, a, nil
	}
	acts, err := canvasapi.ListTeamSquadActivity(ctx, in.SquadID)
	if err != nil {
		return nil, nil, err
	}
	if acts == nil {
		acts = []canvasstore.SquadActivity{}
	}
	return nil, map[string]any{"activities": acts, "count": len(acts)}, nil
}

func registerTeamTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "agent_list") {
		addTool(s, cfg, "agent_list", "List teammate agents", handleAgentList)
	}
	if toolEnabled(enabled, "squad_list") {
		addTool(s, cfg, "squad_list", "List squads", handleSquadList)
	}
	if toolEnabled(enabled, "squad_briefs") {
		addTool(s, cfg, "squad_briefs", "Preview squad leader + member briefs", handleSquadBriefs)
	}
	if toolEnabled(enabled, "squad_activity") {
		addTool(s, cfg, "squad_activity", "List or record squad activity", handleSquadActivity)
	}
}
