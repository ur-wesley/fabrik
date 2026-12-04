package canvasapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/flowtrigger"
)

// DecideClassification is the D01 verdict (exported for Wails bindings).
type DecideClassification = canvasdecide.Classification

// DecideCommitOut is the D02 commit payload (decision + totals + side-effect IDs).
type DecideCommitOut = canvasdecide.CommitResult

// DecideClassifyOut is the decision gate classify payload for Wails/CLI.
type DecideClassifyOut struct {
	Decision       *DecisionRecord      `json:"decision,omitempty"`
	Classification DecideClassification `json:"classification"`
	IsVirtual      bool                 `json:"is_virtual"`
}

// repoPathForThought returns the linked repo path for a thought ("" when virtual).
func repoPathForThought(thoughtID string) (canvasstore.Thought, string, error) {
	th, err := canvasstore.GetThought(background(), thoughtID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	board, err := canvasstore.GetBoard(background(), th.BoardID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	project, err := canvasstore.GetProject(background(), board.ProjectID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	repo := ""
	if project.RepoPath != nil {
		repo = strings.TrimSpace(*project.RepoPath)
	}
	return th, repo, nil
}

// DecideClassify runs D01 classification (graph when linked) and returns any stored decision row.
func DecideClassify(thoughtID string) (DecideClassifyOut, error) {
	return DecideClassifyWithModel(thoughtID, "")
}

// DecideClassifyWithModel runs D01 with optional hosted decision model override.
func DecideClassifyWithModel(thoughtID, modelOverride string) (DecideClassifyOut, error) {
	thoughtID = strings.TrimSpace(thoughtID)
	if thoughtID == "" {
		return DecideClassifyOut{}, fmt.Errorf("fabrik: thought id is required")
	}
	th, repo, err := repoPathForThought(thoughtID)
	if err != nil {
		return DecideClassifyOut{}, err
	}
	virtual := strings.TrimSpace(repo) == ""
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	classification, err := canvasdecide.EvaluateThought(background(), canvasdecide.EvaluateInput{
		Thought:       th,
		RepoPath:      repo,
		Config:        cfg,
		ModelOverride: strings.TrimSpace(modelOverride),
	})
	if err != nil {
		return DecideClassifyOut{}, err
	}
	out := DecideClassifyOut{
		Classification: classification,
		IsVirtual:      virtual,
	}
	if rec, derr := GetDecision(thoughtID); derr == nil {
		out.Decision = &rec
	}
	return out, nil
}

// DecideUpsert scores the trade-off matrix via canvasdecide and persists the record.
func DecideUpsert(
	thoughtID, reversibility string,
	confidence int,
	wbJSON, criteriaJSON, optionsJSON string,
) (DecisionRecord, error) {
	thoughtID = strings.TrimSpace(thoughtID)
	if thoughtID == "" {
		return DecisionRecord{}, fmt.Errorf("fabrik: thought id is required")
	}
	if strings.TrimSpace(optionsJSON) == "" {
		return DecisionRecord{}, fmt.Errorf("fabrik: options JSON is required")
	}
	var criteria []canvasdecide.Criterion
	if strings.TrimSpace(criteriaJSON) == "" {
		criteria = canvasdecide.DefaultCriteria()
	} else if err := json.Unmarshal([]byte(criteriaJSON), &criteria); err != nil {
		return DecisionRecord{}, fmt.Errorf("fabrik: invalid criteria JSON: %w", err)
	}
	var options []canvasdecide.OptionInput
	if err := json.Unmarshal([]byte(optionsJSON), &options); err != nil {
		return DecisionRecord{}, fmt.Errorf("fabrik: invalid options JSON: %w", err)
	}
	var wb canvasdecide.WorkingBackwards
	if s := strings.TrimSpace(wbJSON); s != "" && s != "null" && s != "{}" {
		if err := json.Unmarshal([]byte(s), &wb); err != nil {
			return DecisionRecord{}, fmt.Errorf("fabrik: invalid working backwards JSON: %w", err)
		}
	}
	res, err := canvasdecide.UpsertDecision(background(), canvasdecide.UpsertInput{
		ThoughtID:        thoughtID,
		Reversibility:    reversibility,
		InfoConfidence:   confidence,
		WorkingBackwards: wb,
		Criteria:         criteria,
		Options:          options,
	})
	if err != nil {
		return DecisionRecord{}, err
	}
	return res.Decision, nil
}

// DecideCommit validates Working Backwards, commits the selected branch, and
// runs D02 side effects (issue note + memory observation).
func DecideCommit(
	thoughtID, selectedBranchID, disagreeAndCommit, decidedBy, decidedAt string,
) (DecideCommitOut, error) {
	res, err := canvasdecide.CommitDecision(background(), canvasdecide.CommitInput{
		ThoughtID:         thoughtID,
		SelectedBranchID:  selectedBranchID,
		DisagreeAndCommit: disagreeAndCommit,
		DecidedBy:         decidedBy,
		DecidedAt:         decidedAt,
	})
	if err == nil {
		CanvasPublishFabrikEvent(flowtrigger.FabrikEvent{
			Name:      "canvas.decision_made",
			ThoughtID: thoughtID,
			Payload:   map[string]any{"branch_id": selectedBranchID, "decided_by": decidedBy},
		})
	}
	return res, err
}
