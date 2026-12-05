package mcpserver

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvashandoff"
	"github.com/ur-wesley/fabrik/cli/internal/canvaslink"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

type canvasThinkIn struct {
	Action         string `json:"action"`
	ThoughtID      string `json:"thought_id,omitempty"`
	BoardID        string `json:"board_id,omitempty"`
	Parts          any    `json:"parts,omitempty"`
	Mode           string `json:"mode,omitempty"`
	BranchAID      string `json:"branch_a_id,omitempty"`
	BranchBID      string `json:"branch_b_id,omitempty"`
	WinnerID       string `json:"winner_id,omitempty"`
	LoserID        string `json:"loser_id,omitempty"`
	Rationale      string `json:"rationale,omitempty"`
	ParentBranchID string `json:"parent_branch_id,omitempty"`
	Name           string `json:"name,omitempty"`
}

type canvasThinkSplitOut struct {
	Children []canvasstore.Thought `json:"children"`
	Edges    []canvasstore.Edge    `json:"edges"`
}

type canvasThinkClusterOut struct {
	Clusters  []canvasthink.Cluster  `json:"clusters"`
	Positions []canvasstore.Position `json:"positions"`
}

// CanvasThink runs local-only think ops (split|cluster|sort|compare|merge|branch_create).
func CanvasThink(ctx context.Context, in canvasThinkIn) (any, error) {
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "split":
		return thinkSplit(ctx, in)
	case "cluster":
		return thinkCluster(ctx, in)
	case "sort":
		return thinkSort(ctx, in)
	case "compare":
		return thinkCompare(ctx, in)
	case "merge":
		return thinkMerge(ctx, in)
	case "branch_create":
		return thinkBranchCreate(ctx, in)
	default:
		return nil, fmt.Errorf("fabrik: invalid think action %q "+
			"(want split|cluster|sort|compare|merge|branch_create)", in.Action)
	}
}

// thinkSplit splits a thought into parts.
func thinkSplit(ctx context.Context, in canvasThinkIn) (any, error) {
	thID := strings.TrimSpace(in.ThoughtID)
	if thID == "" {
		return nil, fmt.Errorf("fabrik: think split needs thought_id")
	}
	parts, err := decodeSplitParts(in.Parts)
	if err != nil {
		return nil, err
	}
	children, edges, err := canvasthink.SplitThought(ctx, thID, parts)
	if err != nil {
		return nil, err
	}
	if children == nil {
		children = []canvasstore.Thought{}
	}
	if edges == nil {
		edges = []canvasstore.Edge{}
	}
	return canvasThinkSplitOut{Children: children, Edges: edges}, nil
}

// thinkCluster clusters a board's thoughts.
func thinkCluster(ctx context.Context, in canvasThinkIn) (any, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: think cluster needs board_id")
	}
	clusters, patch, err := canvasthink.ClusterThoughts(ctx, boardID)
	if err != nil {
		return nil, err
	}
	if clusters == nil {
		clusters = []canvasthink.Cluster{}
	}
	if patch == nil {
		patch = []canvasstore.Position{}
	}
	return canvasThinkClusterOut{Clusters: clusters, Positions: patch}, nil
}

// thinkSort sorts a board's layout.
func thinkSort(ctx context.Context, in canvasThinkIn) (any, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: think sort needs board_id")
	}
	patch, err := canvasthink.SortBoard(ctx, boardID, in.Mode)
	if err != nil {
		return nil, err
	}
	if patch == nil {
		patch = []canvasstore.Position{}
	}
	return patch, nil
}

// thinkCompare compares two branches.
func thinkCompare(ctx context.Context, in canvasThinkIn) (any, error) {
	a, b := strings.TrimSpace(in.BranchAID), strings.TrimSpace(in.BranchBID)
	if a == "" || b == "" {
		return nil, fmt.Errorf("fabrik: think compare needs branch_a_id and branch_b_id")
	}
	return canvasthink.CompareBranches(ctx, a, b)
}

// thinkMerge merges the loser branch into the winner.
func thinkMerge(ctx context.Context, in canvasThinkIn) (any, error) {
	winner := strings.TrimSpace(in.WinnerID)
	loser := strings.TrimSpace(in.LoserID)
	rationale := strings.TrimSpace(in.Rationale)
	if winner == "" || loser == "" || rationale == "" {
		return nil, fmt.Errorf("fabrik: think merge needs winner_id, loser_id, and rationale")
	}
	return canvasthink.MergeBranch(ctx, winner, loser, rationale)
}

// thinkBranchCreate creates a branch from a parent.
func thinkBranchCreate(ctx context.Context, in canvasThinkIn) (any, error) {
	boardID, name := strings.TrimSpace(in.BoardID), strings.TrimSpace(in.Name)
	if boardID == "" || name == "" {
		return nil, fmt.Errorf("fabrik: think branch_create needs board_id and name")
	}
	return canvasthink.CreateBranch(ctx, boardID, strings.TrimSpace(in.ParentBranchID), name)
}

func handleCanvasThink(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasThinkIn) (*mcp.CallToolResult, any, error) {
	out, err := CanvasThink(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type canvasHandoffIn struct {
	ThoughtID string `json:"thought_id"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	DryRun    bool   `json:"dry_run,omitempty"`
	Execute   bool   `json:"execute,omitempty"`
}

func CanvasHandoff(ctx context.Context, in canvasHandoffIn) (any, error) {
	if in.Execute {
		return canvashandoff.ExecuteHandoff(ctx, in.ThoughtID, in.Provider, in.Model, in.DryRun)
	}
	md, pkt, err := canvashandoff.CompileContextPacket(ctx, in.ThoughtID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"markdown": md, "packet": pkt}, nil
}

func handleCanvasHandoff(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasHandoffIn) (*mcp.CallToolResult, any, error) {
	out, err := CanvasHandoff(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type canvasSyncStatusIn struct {
	BoardID string `json:"board_id"`
}

func CanvasSyncStatus(ctx context.Context, in canvasSyncStatusIn) (canvashandoff.SyncStatusResult, error) {
	return canvashandoff.SyncBoardIssueStatusDetail(ctx, in.BoardID)
}

func handleCanvasSyncStatus(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasSyncStatusIn) (*mcp.CallToolResult, canvashandoff.SyncStatusResult, error) {
	out, err := CanvasSyncStatus(ctx, in)
	if err != nil {
		return nil, canvashandoff.SyncStatusResult{}, err
	}
	return nil, out, nil
}

type canvasAutolinkIn struct {
	DryRun  *bool  `json:"dry_run,omitempty"`
	BoardID string `json:"board_id"`
}

func CanvasAutoLink(ctx context.Context, in canvasAutolinkIn) (canvaslink.Result, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return canvaslink.Result{}, fmt.Errorf("fabrik: board id is required")
	}
	dryRun := false
	if in.DryRun != nil {
		dryRun = *in.DryRun
	}
	return canvaslink.AutoLinkBoard(ctx, boardID, dryRun)
}

func handleCanvasAutolink(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasAutolinkIn) (*mcp.CallToolResult, canvaslink.Result, error) {
	out, err := CanvasAutoLink(ctx, in)
	if err != nil {
		return nil, canvaslink.Result{}, err
	}
	return nil, out, nil
}

type canvasQueueIn struct {
	Action    string `json:"action"`
	BoardID   string `json:"board_id,omitempty"`
	JobID     string `json:"job_id,omitempty"`
	ThoughtID string `json:"thought_id,omitempty"`
	IssueID   string `json:"issue_id,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
}

// CanvasQueueOut is the result shape for canvas_queue (list|enqueue|cancel|process).
type CanvasQueueOut struct {
	Action string                 `json:"action"`
	Job    *canvasstore.QueueJob  `json:"job,omitempty"`
	Jobs   []canvasstore.QueueJob `json:"jobs,omitempty"`
}

// CanvasQueue manages the sequential build/verify queue for a Canvas board.
func CanvasQueue(ctx context.Context, in canvasQueueIn) (CanvasQueueOut, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	boardID := strings.TrimSpace(in.BoardID)
	switch action {
	case "list":
		return canvasQueueList(ctx, boardID, "list")
	case "enqueue":
		return canvasQueueEnqueue(ctx, boardID, in)
	case "cancel":
		jobID := strings.TrimSpace(in.JobID)
		if jobID == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue cancel needs job_id")
		}
		job, err := canvasstore.UpdateQueueJob(ctx, jobID, canvasstore.QueueJobUpdate{
			Status: canvasstore.QueueStatusCancelled,
		})
		if err != nil {
			return CanvasQueueOut{}, err
		}
		return CanvasQueueOut{Action: "cancel", Job: &job}, nil
	case "process":
		if strings.TrimSpace(os.Getenv("FABRIK_MCP_AGENT")) == "1" {
			return CanvasQueueOut{}, fmt.Errorf(`fabrik: canvas_queue process is disabled for agents; ` +
				`the Fabrik app runs the queue. Enqueue jobs, then ask the user to press "Build it" ` +
				`(or offer the build_subtree action chip)`)
		}
		if boardID == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue process needs board_id")
		}
		if err := scheduler.NewSequentialQueue(nil,
			canvasapi.SchedulerQueueExecutor()).ProcessBoard(ctx, boardID); err != nil {
			return CanvasQueueOut{}, err
		}
		return canvasQueueList(ctx, boardID, "process")
	default:
		return CanvasQueueOut{}, fmt.Errorf("fabrik: invalid queue action %q (want list|enqueue|cancel|process)", in.Action)
	}
}

func canvasQueueList(ctx context.Context, boardID, action string) (CanvasQueueOut, error) {
	if boardID == "" {
		return CanvasQueueOut{}, fmt.Errorf("fabrik: queue %s needs board_id", action)
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return CanvasQueueOut{}, err
	}
	if jobs == nil {
		jobs = []canvasstore.QueueJob{}
	}
	return CanvasQueueOut{Action: action, Jobs: jobs}, nil
}

func canvasQueueEnqueue(ctx context.Context, boardID string, in canvasQueueIn) (CanvasQueueOut, error) {
	if boardID == "" {
		return CanvasQueueOut{}, fmt.Errorf("fabrik: queue enqueue needs board_id")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return CanvasQueueOut{}, err
	}
	repoPath := ""
	if proj, perr := canvasstore.GetProject(ctx, board.ProjectID); perr == nil && proj.RepoPath != nil {
		repoPath = strings.TrimSpace(*proj.RepoPath)
	}
	thoughtID := strings.TrimSpace(in.ThoughtID)
	issueID := strings.TrimSpace(in.IssueID)
	if thoughtID != "" && issueID == "" {
		if th, terr := canvasstore.GetThought(ctx, thoughtID); terr == nil && th.IssueID != nil {
			issueID = strings.TrimSpace(*th.IssueID)
		}
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = canvasstore.QueueKindBuild
	}
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	if cfgErr != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	provider := strings.TrimSpace(in.Provider)
	if provider == "" {
		provider = cfg.ACP.DefaultProvider
	}
	if provider == "" {
		provider = canvasstore.ACPProviderOpenCode
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		if pc, ok := cfg.ACP.Providers[strings.ToLower(provider)]; ok {
			model = strings.TrimSpace(pc.DefaultModel)
		}
	}
	job, err := scheduler.Enqueue(ctx, boardID, canvasstore.QueueJobInput{
		RepoPath: repoPath, ThoughtID: thoughtID, IssueID: issueID,
		Kind: kind, Lane: canvasstore.QueueLaneSequential,
		Provider: provider, Model: model, Status: canvasstore.QueueStatusQueued,
	})
	if err != nil {
		return CanvasQueueOut{}, err
	}
	return CanvasQueueOut{Action: "enqueue", Job: &job}, nil
}

func handleCanvasQueue(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasQueueIn) (*mcp.CallToolResult, CanvasQueueOut, error) {
	out, err := CanvasQueue(ctx, in)
	if err != nil {
		return nil, CanvasQueueOut{}, err
	}
	return nil, out, nil
}
