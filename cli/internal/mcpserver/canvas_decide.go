package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvaspromote"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type canvasDecideIn struct {
	Model             *string                        `json:"model,omitempty"`
	Reversibility     *string                        `json:"reversibility,omitempty"`
	InfoConfidence    *int                           `json:"info_confidence,omitempty"`
	WorkingBackwards  *canvasdecide.WorkingBackwards `json:"working_backwards,omitempty"`
	SelectedBranchID  *string                        `json:"selected_branch_id,omitempty"`
	DisagreeAndCommit *string                        `json:"disagree_and_commit,omitempty"`
	DecidedBy         *string                        `json:"decided_by,omitempty"`
	DecidedAt         *string                        `json:"decided_at,omitempty"`
	ThoughtID         string                         `json:"thought_id"`
	Criteria          []canvasdecide.Criterion       `json:"criteria,omitempty"`
	Options           []canvasdecide.OptionInput     `json:"options,omitempty"`
}

// CanvasDecideOut carries the classifier verdict plus whichever write ran.
type CanvasDecideOut struct {
	Decision       *canvasstore.DecisionRecord `json:"decision,omitempty"`
	Commit         *canvasdecide.CommitResult  `json:"commit,omitempty"`
	WinnerBranchID string                      `json:"winner_branch_id,omitempty"`
	Totals         []canvasdecide.OptionTotal  `json:"totals,omitempty"`
	Classification canvasdecide.Classification `json:"classification"`
}

func canvasRepoPath(ctx context.Context, thoughtID string) (canvasstore.Thought, string, error) {
	th, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	board, err := canvasstore.GetBoard(ctx, th.BoardID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	repo := ""
	if project.RepoPath != nil {
		repo = strings.TrimSpace(*project.RepoPath)
	}
	return th, repo, nil
}

// CanvasDecide implements classify | upsert | commit via canvasdecide.
func CanvasDecide(ctx context.Context, in canvasDecideIn) (CanvasDecideOut, error) {
	thoughtID := strings.TrimSpace(in.ThoughtID)
	if thoughtID == "" {
		return CanvasDecideOut{}, fmt.Errorf("fabrik: thought id is required")
	}
	th, repo, err := canvasRepoPath(ctx, thoughtID)
	if err != nil {
		return CanvasDecideOut{}, err
	}
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	if cfgErr != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	modelOverride := ""
	if in.Model != nil {
		modelOverride = strings.TrimSpace(*in.Model)
	}
	classification, err := canvasdecide.EvaluateThought(ctx, canvasdecide.EvaluateInput{
		Thought:       th,
		RepoPath:      repo,
		Config:        cfg,
		ModelOverride: modelOverride,
		Options:       in.Options,
	})
	if err != nil {
		return CanvasDecideOut{}, err
	}
	if len(in.Criteria) > 0 || len(in.Options) > 0 {
		conf := 0
		if in.InfoConfidence != nil {
			conf = *in.InfoConfidence
		}
		var wb canvasdecide.WorkingBackwards
		if in.WorkingBackwards != nil {
			wb = *in.WorkingBackwards
		}
		res, err := canvasdecide.UpsertDecision(ctx, canvasdecide.UpsertInput{
			ThoughtID:        thoughtID,
			Reversibility:    strVal(in.Reversibility),
			InfoConfidence:   conf,
			WorkingBackwards: wb,
			Criteria:         in.Criteria,
			Options:          in.Options,
		})
		if err != nil {
			return CanvasDecideOut{}, err
		}
		d := res.Decision
		notifyHostChanges(ctx, th.BoardID)
		return CanvasDecideOut{
			Classification: classification, Decision: &d,
			Totals: res.Totals, WinnerBranchID: res.WinnerBranchID,
		}, nil
	}
	if in.SelectedBranchID != nil && strings.TrimSpace(*in.SelectedBranchID) != "" {
		res, err := canvasdecide.CommitDecision(ctx, canvasdecide.CommitInput{
			ThoughtID:         thoughtID,
			SelectedBranchID:  strings.TrimSpace(*in.SelectedBranchID),
			DisagreeAndCommit: strVal(in.DisagreeAndCommit),
			DecidedBy:         strVal(in.DecidedBy),
			DecidedAt:         strVal(in.DecidedAt),
		})
		if err != nil {
			return CanvasDecideOut{}, err
		}
		d := res.Decision
		notifyHostChanges(ctx, th.BoardID)
		return CanvasDecideOut{Classification: classification, Decision: &d, Totals: res.Totals, Commit: &res}, nil
	}
	out := CanvasDecideOut{Classification: classification}
	if rec, err := canvasstore.GetDecision(ctx, thoughtID); err == nil {
		out.Decision = &rec
	}
	return out, nil
}

func handleCanvasDecide(ctx context.Context, _ *mcp.CallToolRequest,
	in canvasDecideIn) (*mcp.CallToolResult, CanvasDecideOut, error) {
	out, err := CanvasDecide(ctx, in)
	if err != nil {
		return nil, CanvasDecideOut{}, err
	}
	return nil, out, nil
}

type canvasPromoteIn struct {
	BranchID      *string                     `json:"branch_id,omitempty"`
	EpicTitle     *string                     `json:"epic_title,omitempty"`
	EpicBody      *string                     `json:"epic_body,omitempty"`
	EpicThoughtID *string                     `json:"epic_thought_id,omitempty"`
	Disagree      *string                     `json:"disagree,omitempty"`
	DryRun        *bool                       `json:"dry_run,omitempty"`
	BoardID       string                      `json:"board_id"`
	Features      []canvaspromote.FeatureSpec `json:"features,omitempty"`
}

// CanvasPromote plans (dry_run) or commits the Epic -> Features -> Tasks tree.
func CanvasPromote(ctx context.Context, in canvasPromoteIn) (canvaspromote.PromoteResult, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return canvaspromote.PromoteResult{}, fmt.Errorf("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return canvaspromote.PromoteResult{}, err
	}
	winner, err := resolvePromoteBranch(ctx, boardID, strings.TrimSpace(strVal(in.BranchID)))
	if err != nil {
		return canvaspromote.PromoteResult{}, err
	}
	spec := canvaspromote.PromoteSpec{
		DryRun:            true,
		DisagreeAndCommit: strVal(in.Disagree),
		EpicBody:          strVal(in.EpicBody),
		EpicThoughtID:     strings.TrimSpace(strVal(in.EpicThoughtID)),
	}
	if in.DryRun != nil {
		spec.DryRun = *in.DryRun
	}
	if (in.EpicTitle != nil && strings.TrimSpace(*in.EpicTitle) != "") || len(in.Features) > 0 {
		spec.EpicTitle = strings.TrimSpace(strVal(in.EpicTitle))
		spec.Features = in.Features
		if spec.Features == nil {
			spec.Features = []canvaspromote.FeatureSpec{}
		}
	} else if perr := populateDefaultPromoteSpec(ctx, board, winner, &spec); perr != nil {
		return canvaspromote.PromoteResult{}, perr
	}
	out, err := canvaspromote.PromoteBranch(ctx, boardID, winner, spec)
	if err != nil {
		return canvaspromote.PromoteResult{}, err
	}
	if !spec.DryRun {
		notifyHostChanges(ctx, boardID)
	}
	return out, nil
}

func resolvePromoteBranch(ctx context.Context, boardID, winner string) (string, error) {
	if winner == "" {
		branches, err := canvasstore.ListBranches(ctx, boardID)
		if err != nil {
			return "", err
		}
		if len(branches) == 0 {
			return "", fmt.Errorf("fabrik: board %s has no branches (create one first)", boardID)
		}
		return branches[0].ID, nil
	}
	br, err := canvasstore.GetBranch(ctx, winner)
	if err != nil {
		return "", err
	}
	if br.BoardID != boardID {
		return "", fmt.Errorf("fabrik: branch %s belongs to another board", winner)
	}
	return winner, nil
}

func populateDefaultPromoteSpec(ctx context.Context, board canvasstore.Board, winner string,
	spec *canvaspromote.PromoteSpec) error {
	thoughts, err := canvasstore.ListThoughtsByBranch(ctx, board.ID, winner)
	if err != nil {
		return err
	}
	if len(thoughts) == 0 {
		thoughts, err = canvasstore.ListThoughts(ctx, board.ID)
		if err != nil {
			return err
		}
	}
	if len(thoughts) == 0 {
		return fmt.Errorf("fabrik: board %s has no thoughts to promote", board.ID)
	}
	feature := canvaspromote.FeatureSpec{Title: board.Title + " feature"}
	if br, err := canvasstore.GetBranch(ctx, winner); err == nil && strings.TrimSpace(br.Name) != "" {
		feature.Title = br.Name + " feature"
	}
	for _, th := range thoughts {
		feature.Tasks = append(feature.Tasks, canvaspromote.TaskSpec{
			Title: th.Title, Body: th.Body, ThoughtID: th.ID,
		})
	}
	spec.EpicTitle = board.Title + " Epic"
	spec.Features = []canvaspromote.FeatureSpec{feature}
	return nil
}

func handleCanvasPromote(ctx context.Context, _ *mcp.CallToolRequest,
	in canvasPromoteIn) (*mcp.CallToolResult, canvaspromote.PromoteResult, error) {
	out, err := CanvasPromote(ctx, in)
	if err != nil {
		return nil, canvaspromote.PromoteResult{}, err
	}
	return nil, out, nil
}
