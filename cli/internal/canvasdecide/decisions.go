// Package canvasdecide implements the D02 trade-off matrix + Working
// Backwards gate for the global thinking-canvas sidecar.
package canvasdecide

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Default rubric dimension names (docs/CANVAS.md section 3.2).
const (
	CritSimplicity    = "Simplicity / KISS"
	CritBlastRadius   = "Blast Radius & Coupling"
	CritPerformance   = "Performance & Latency"
	CritReversibility = "Reversibility & Migration Cost"
	CritTestability   = "Testability & Verification"
)

// DefaultCriteria returns the Google-inspired rubric with unit weights.
func DefaultCriteria() []Criterion {
	return []Criterion{
		{Name: CritSimplicity, Weight: 1},
		{Name: CritBlastRadius, Weight: 1},
		{Name: CritPerformance, Weight: 1},
		{Name: CritReversibility, Weight: 1},
		{Name: CritTestability, Weight: 1},
	}
}

// Criterion is one weighted trade-off dimension.
type Criterion struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

// OptionInput is one candidate branch with per-criterion scores (1..5).
type OptionInput struct {
	Scores   map[string]float64 `json:"scores"`
	BranchID string             `json:"branch_id"`
	Label    string             `json:"label"`
	Pros     string             `json:"pros,omitempty"`
	Cons     string             `json:"cons,omitempty"`
	Summary  string             `json:"summary,omitempty"`
}

// WorkingBackwards is the Amazon-style gate block. All four fields are
// required for Type-1 decisions; optional for Type-2.
type WorkingBackwards struct {
	CustomerProblem string `json:"customer_problem"`
	PressRelease    string `json:"press_release"`
	FAQRisks        string `json:"faq_risks"`
	ReversalCost    string `json:"reversal_cost"`
}

// StoredOption is the persisted option shape (input scores + computed total).
type StoredOption struct {
	Scores   map[string]float64 `json:"scores"`
	BranchID string             `json:"branch_id"`
	Label    string             `json:"label"`
	Pros     string             `json:"pros,omitempty"`
	Cons     string             `json:"cons,omitempty"`
	Summary  string             `json:"summary,omitempty"`
	Total    float64            `json:"total"`
}

// OptionTotal is the weighted total for one option (1..5 score scale).
type OptionTotal struct {
	BranchID string  `json:"branch_id"`
	Label    string  `json:"label"`
	Total    float64 `json:"total"`
}

// UpsertResult is the persisted decision plus computed totals in input order.
type UpsertResult struct {
	WinnerBranchID string                     `json:"winner_branch_id"`
	Decision       canvasstore.DecisionRecord `json:"decision"`
	Totals         []OptionTotal              `json:"totals"`
}

// CommitResult is the committed decision plus D02 side-effect ids.
type CommitResult struct {
	Decision canvasstore.DecisionRecord `json:"decision"`
	Totals   []OptionTotal              `json:"totals"`
	NoteID   *string                    `json:"note_id,omitempty"`
	MemoryID *string                    `json:"memory_id,omitempty"`
	Warnings []string                   `json:"warnings,omitempty"`
}

// UpsertInput configures UpsertDecision.
type UpsertInput struct {
	WorkingBackwards WorkingBackwards
	ThoughtID        string
	Reversibility    string
	Criteria         []Criterion
	Options          []OptionInput
	InfoConfidence   int
}

// CommitInput configures CommitDecision.
type CommitInput struct {
	ThoughtID         string
	SelectedBranchID  string
	DisagreeAndCommit string
	DecidedBy         string
	DecidedAt         string
}

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

// UpsertDecision scores the trade-off matrix and persists the decision record.
func UpsertDecision(ctx context.Context, input UpsertInput) (UpsertResult, error) {
	thoughtID := strings.TrimSpace(input.ThoughtID)
	if thoughtID == "" {
		return UpsertResult{}, fmt.Errorf("fabrik: thought id is required")
	}
	th, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return UpsertResult{}, err
	}
	rev, err := normalizeReversibility(input.Reversibility)
	if err != nil {
		return UpsertResult{}, err
	}
	if input.InfoConfidence < 0 || input.InfoConfidence > 100 {
		return UpsertResult{}, fmt.Errorf("fabrik: info_confidence must be 0..100 (got %d)", input.InfoConfidence)
	}
	if serr := validateWorkingBackwards(ctx, rev, input.WorkingBackwards); serr != nil {
		return UpsertResult{}, serr
	}
	cleanCrit, err := validateCriteria(input.Criteria)
	if err != nil {
		return UpsertResult{}, err
	}
	stored, totals, err := scoreOptions(ctx, th.BoardID, cleanCrit, input.Options)
	if err != nil {
		return UpsertResult{}, err
	}
	in, err := buildUpsertDecisionInput(ctx, thoughtID, rev, input, cleanCrit, stored)
	if err != nil {
		return UpsertResult{}, err
	}
	rec, err := canvasstore.UpsertDecision(ctx, thoughtID, in)
	if err != nil {
		return UpsertResult{}, err
	}
	return UpsertResult{Decision: rec, Totals: totals, WinnerBranchID: winnerOf(totals)}, nil
}

func buildUpsertDecisionInput(
	ctx context.Context, thoughtID, rev string, input UpsertInput, cleanCrit []Criterion, stored []StoredOption,
) (canvasstore.DecisionInput, error) {
	critJSON, err := json.Marshal(cleanCrit)
	if err != nil {
		return canvasstore.DecisionInput{}, err
	}
	optsJSON, err := json.Marshal(stored)
	if err != nil {
		return canvasstore.DecisionInput{}, err
	}
	wbJSON, err := json.Marshal(WorkingBackwards{
		CustomerProblem: strings.TrimSpace(input.WorkingBackwards.CustomerProblem),
		PressRelease:    strings.TrimSpace(input.WorkingBackwards.PressRelease),
		FAQRisks:        strings.TrimSpace(input.WorkingBackwards.FAQRisks),
		ReversalCost:    strings.TrimSpace(input.WorkingBackwards.ReversalCost),
	})
	if err != nil {
		return canvasstore.DecisionInput{}, err
	}
	in := canvasstore.DecisionInput{
		Reversibility:        rev,
		InfoConfidence:       input.InfoConfidence,
		WorkingBackwardsJSON: string(wbJSON),
		CriteriaJSON:         string(critJSON),
		OptionsJSON:          string(optsJSON),
	}
	if prev, perr := canvasstore.GetDecision(ctx, thoughtID); perr == nil {
		if prev.SelectedBranchID != nil {
			in.SelectedBranchID = *prev.SelectedBranchID
		}
		in.DisagreeAndCommit = prev.DisagreeAndCommit
		in.DecidedBy = prev.DecidedBy
		if prev.DecidedAt != nil {
			in.DecidedAt = *prev.DecidedAt
		}
	}
	return in, nil
}

// CommitDecision validates the gate, writes commit fields, and runs D02 side effects.
func CommitDecision(ctx context.Context, input CommitInput) (CommitResult, error) {
	thoughtID := strings.TrimSpace(input.ThoughtID)
	if thoughtID == "" {
		return CommitResult{}, fmt.Errorf("fabrik: thought id is required")
	}
	selectedBranchID := strings.TrimSpace(input.SelectedBranchID)
	if selectedBranchID == "" {
		return CommitResult{}, fmt.Errorf("fabrik: selected branch id is required")
	}
	th, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return CommitResult{}, err
	}
	rec, err := canvasstore.GetDecision(ctx, thoughtID)
	if err != nil {
		return CommitResult{}, fmt.Errorf(
			"fabrik: no decision record for thought %s (run UpsertDecision first): %w", thoughtID, err,
		)
	}
	rev, wb, br, crit, totals, err := validateCommitPreconditions(ctx, th.BoardID, selectedBranchID, rec)
	if err != nil {
		return CommitResult{}, err
	}
	ts := strings.TrimSpace(input.DecidedAt)
	if ts == "" {
		ts = nowRFC3339()
	}
	updated, err := canvasstore.UpsertDecision(ctx, thoughtID, canvasstore.DecisionInput{
		Reversibility:        rev,
		InfoConfidence:       rec.InfoConfidence,
		WorkingBackwardsJSON: rec.WorkingBackwardsJSON,
		CriteriaJSON:         rec.CriteriaJSON,
		OptionsJSON:          rec.OptionsJSON,
		SelectedBranchID:     selectedBranchID,
		DisagreeAndCommit:    input.DisagreeAndCommit,
		DecidedBy:            strings.TrimSpace(input.DecidedBy),
		DecidedAt:            ts,
	})
	if err != nil {
		return CommitResult{}, err
	}
	return runDecisionSideEffects(ctx, decisionEffectInput{
		thought: th, updated: updated, rev: rev, confidence: rec.InfoConfidence,
		winner: br, totals: totals, criteria: crit, wb: wb,
		disagree: input.DisagreeAndCommit, decidedBy: input.DecidedBy,
	}), nil
}
