package canvaspromote

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type workingBackwards struct {
	CustomerProblem string `json:"customer_problem"`
	PressRelease    string `json:"press_release"`
	FAQRisks        string `json:"faq_risks"`
	ReversalCost    string `json:"reversal_cost"`
}

func preparePromoteBranch(
	ctx context.Context,
	boardID, winnerBranchID string,
	spec PromoteSpec,
) (repo, disagreeFallback string, blocksPlan [][2]string, err error) {
	if boardID == "" {
		return "", "", nil, fmt.Errorf("fabrik: board id is required")
	}
	if winnerBranchID == "" {
		return "", "", nil, fmt.Errorf("fabrik: winner branch id is required")
	}
	if serr := validateSpec(spec); serr != nil {
		return "", "", nil, serr
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return "", "", nil, err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return "", "", nil, err
	}
	if rerr := canvasstore.RequireRepo(project); rerr != nil {
		return "", "", nil, rerr
	}
	repo = strings.TrimSpace(*project.RepoPath)
	winner, err := canvasstore.GetBranch(ctx, winnerBranchID)
	if err != nil {
		return "", "", nil, err
	}
	if winner.BoardID != boardID {
		return "", "", nil, fmt.Errorf("fabrik: branch %s belongs to another board", winnerBranchID)
	}
	if verr := validateThoughtRefs(ctx, boardID, spec); verr != nil {
		return "", "", nil, verr
	}
	disagreeFallback, err = checkType1Gate(ctx, boardID)
	if err != nil {
		return "", "", nil, err
	}
	blocksPlan, err = planBlocks(spec)
	if err != nil {
		return "", "", nil, err
	}
	return repo, disagreeFallback, blocksPlan, nil
}

// validateSpec enforces the FULL Epic -> Features -> Tasks shape.
func validateSpec(spec PromoteSpec) error {
	if strings.TrimSpace(spec.EpicTitle) == "" {
		return fmt.Errorf("fabrik: epic title is required")
	}
	if len(spec.Features) == 0 {
		return fmt.Errorf("fabrik: at least one feature is required")
	}
	seenThoughts := map[string]bool{}
	noteThought := func(id string) error {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil
		}
		if seenThoughts[id] {
			return fmt.Errorf("fabrik: thought %s is referenced twice in the promote spec (would double-link)", id)
		}
		seenThoughts[id] = true
		return nil
	}
	if err := noteThought(spec.EpicThoughtID); err != nil {
		return err
	}
	for i, f := range spec.Features {
		if strings.TrimSpace(f.Title) == "" {
			return fmt.Errorf("fabrik: feature %d needs a title", i)
		}
		if len(f.Tasks) == 0 {
			return fmt.Errorf("fabrik: feature %q needs at least one task", strings.TrimSpace(f.Title))
		}
		if err := noteThought(f.ThoughtID); err != nil {
			return err
		}
		for j, t := range f.Tasks {
			if strings.TrimSpace(t.Title) == "" {
				return fmt.Errorf("fabrik: feature %q task %d needs a title", strings.TrimSpace(f.Title), j)
			}
			if err := noteThought(t.ThoughtID); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateThoughtRefs ensures every referenced thought exists on this board.
func validateThoughtRefs(ctx context.Context, boardID string, spec PromoteSpec) error {
	check := func(id string) error {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil
		}
		th, err := canvasstore.GetThought(ctx, id)
		if err != nil {
			return err
		}
		if th.BoardID != boardID {
			return fmt.Errorf("fabrik: thought %s belongs to another board", id)
		}
		return nil
	}
	if err := check(spec.EpicThoughtID); err != nil {
		return err
	}
	for _, f := range spec.Features {
		if err := check(f.ThoughtID); err != nil {
			return err
		}
		for _, t := range f.Tasks {
			if err := check(t.ThoughtID); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkType1Gate refuses promotion while any Type-1 decision on the board
// lacks a complete Working Backwards block or a commit (selected branch).
func checkType1Gate(ctx context.Context, boardID string) (string, error) {
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return "", err
	}
	fallback := ""
	for _, th := range thoughts {
		rec, err := canvasstore.GetDecision(ctx, th.ID)
		if err != nil || strings.TrimSpace(rec.Reversibility) == "" ||
			!strings.EqualFold(strings.TrimSpace(rec.Reversibility), "type1") {
			continue
		}
		var wb workingBackwards
		if s := strings.TrimSpace(rec.WorkingBackwardsJSON); s != "" && s != "null" && s != "{}" {
			if err := json.Unmarshal([]byte(s), &wb); err != nil {
				return "", fmt.Errorf(
					"fabrik: type1 decision on thought %s has invalid Working Backwards: %w", th.ID, err)
			}
		}
		if err := validateWorkingBackwardsFields(th.ID, wb); err != nil {
			return "", err
		}
		if rec.SelectedBranchID == nil || strings.TrimSpace(*rec.SelectedBranchID) == "" {
			return "", fmt.Errorf(
				"fabrik: type1 decision on thought %s requires a commit (selected branch) before promote", th.ID)
		}
		if fallback == "" && strings.TrimSpace(rec.DisagreeAndCommit) != "" {
			fallback = strings.TrimSpace(rec.DisagreeAndCommit)
		}
	}
	return fallback, nil
}

func validateWorkingBackwardsFields(thoughtID string, wb workingBackwards) error {
	var missing []string
	if strings.TrimSpace(wb.CustomerProblem) == "" {
		missing = append(missing, "customer_problem")
	}
	if strings.TrimSpace(wb.PressRelease) == "" {
		missing = append(missing, "press_release")
	}
	if strings.TrimSpace(wb.FAQRisks) == "" {
		missing = append(missing, "faq_risks")
	}
	if strings.TrimSpace(wb.ReversalCost) == "" {
		missing = append(missing, "reversal_cost")
	}
	if len(missing) > 0 {
		return fmt.Errorf(
			"fabrik: type1 decisions require Working Backwards (%s) before promote (thought %s)",
			strings.Join(missing, ", "), thoughtID)
	}
	return nil
}

func planBlocks(spec PromoteSpec) ([][2]string, error) {
	var out [][2]string
	epic := strings.TrimSpace(spec.EpicTitle)
	for _, f := range spec.Features {
		ft := strings.TrimSpace(f.Title)
		out = append(out, [2]string{epic, ft})
		for _, t := range f.Tasks {
			out = append(out, [2]string{ft, strings.TrimSpace(t.Title)})
		}
	}
	return out, nil
}
