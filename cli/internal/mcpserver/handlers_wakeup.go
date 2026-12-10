package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

type issueWakeupIn struct {
	ProjectPath       *string `json:"project_path,omitempty"`
	IssueID           *string `json:"issue_id,omitempty"`
	WakeupID          *string `json:"wakeup_id,omitempty"`
	Kind              *string `json:"kind,omitempty"`
	TriggerConfigJSON *string `json:"trigger_config_json,omitempty"`
	Instruction       *string `json:"instruction,omitempty"`
	AgentID           *string `json:"agent_id,omitempty"`
	SquadID           *string `json:"squad_id,omitempty"`
	Note              *string `json:"note,omitempty"`
	Enabled           *bool   `json:"enabled,omitempty"`
	Action            string  `json:"action"`
}

type issueWakeupOut struct {
	Wakeup  *canvasstore.IssueWakeup     `json:"wakeup,omitempty"`
	Run     *canvasstore.IssueWakeupRun  `json:"run,omitempty"`
	Wakeups []canvasstore.IssueWakeup    `json:"wakeups,omitempty"`
	Runs    []canvasstore.IssueWakeupRun `json:"runs,omitempty"`
	Fired   int                          `json:"fired,omitempty"`
}

type issueWakeupCheckinIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	Note        *string `json:"note,omitempty"`
	WakeupID    string  `json:"wakeup_id"`
}

func handleIssueWakeup(
	ctx context.Context, _ *mcp.CallToolRequest, in issueWakeupIn,
) (*mcp.CallToolResult, issueWakeupOut, error) {
	repo := strVal(in.ProjectPath)
	switch in.Action {
	case "create":
		w, err := scheduler.CreateWakeup(ctx, canvasstore.IssueWakeupInput{
			RepoPath: repo, IssueID: strVal(in.IssueID), Kind: strVal(in.Kind),
			TriggerConfigJSON: strVal(in.TriggerConfigJSON), Instruction: strVal(in.Instruction),
			AgentID: strVal(in.AgentID), SquadID: strVal(in.SquadID),
		})
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		return nil, issueWakeupOut{Wakeup: &w}, nil
	case "list":
		ws, err := canvasstore.ListIssueWakeups(ctx, repo, strVal(in.IssueID))
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		return nil, issueWakeupOut{Wakeups: ws}, nil
	case "get":
		w, err := canvasstore.GetIssueWakeup(ctx, strVal(in.WakeupID))
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		return nil, issueWakeupOut{Wakeup: &w}, nil
	case "runs":
		runs, err := canvasstore.ListWakeupRuns(ctx, strVal(in.WakeupID))
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		return nil, issueWakeupOut{Runs: runs}, nil
	case "disable", "enable":
		enabled := in.Action == "enable"
		if in.Enabled != nil {
			enabled = *in.Enabled
		}
		w, err := canvasstore.ToggleIssueWakeup(ctx, strVal(in.WakeupID), enabled)
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		return nil, issueWakeupOut{Wakeup: &w}, nil
	case "trigger":
		w, err := canvasstore.GetIssueWakeup(ctx, strVal(in.WakeupID))
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		job, err := scheduler.EnqueueWakeupNow(ctx, w)
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		// Best-effort audit record: the wakeup already fired, so a missing run
		// record must not fail the caller.
		//nolint:errcheck // best-effort audit record
		_, _ = canvasstore.RecordWakeupRun(ctx, w.ID, job.ID, "triggered_manual", strVal(in.Note))
		return nil, issueWakeupOut{Fired: 1}, nil
	case "delete":
		if err := canvasstore.DeleteIssueWakeup(ctx, strVal(in.WakeupID)); err != nil {
			return nil, issueWakeupOut{}, err
		}
		return nil, issueWakeupOut{}, nil
	case "checkin":
		r, err := scheduler.RecordWakeupCheckin(ctx, strVal(in.WakeupID), strVal(in.Note))
		if err != nil {
			return nil, issueWakeupOut{}, err
		}
		return nil, issueWakeupOut{Run: &r}, nil
	default:
		return nil, issueWakeupOut{}, fmt.Errorf("fabrik: unknown wakeup action %q", in.Action)
	}
}

func handleIssueWakeupCheckin(
	ctx context.Context, _ *mcp.CallToolRequest, in issueWakeupCheckinIn,
) (*mcp.CallToolResult, canvasstore.IssueWakeupRun, error) {
	r, err := scheduler.RecordWakeupCheckin(ctx, in.WakeupID, strVal(in.Note))
	if err != nil {
		return nil, canvasstore.IssueWakeupRun{}, err
	}
	return nil, r, nil
}
