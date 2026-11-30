package canvasdecide

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func normalizeReversibility(raw string) (string, error) {
	rev := strings.ToLower(strings.TrimSpace(raw))
	if rev == "" {
		return Type2, nil
	}
	if rev != Type1 && rev != Type2 {
		return "", fmt.Errorf("fabrik: invalid reversibility %q (want type1|type2)", raw)
	}
	return rev, nil
}

func validateWorkingBackwards(ctx context.Context, rev string, wb WorkingBackwards) error {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return err
	}
	return validateWorkingBackwardsConfig(rev, wb, cfg.Classifier.RequireWorkingBackwardsType1)
}

func validateWorkingBackwardsConfig(rev string, wb WorkingBackwards, require bool) error {
	if rev != Type1 || !require {
		return nil
	}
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
		return fmt.Errorf("fabrik: type1 decisions require Working Backwards (%s)", strings.Join(missing, ", "))
	}
	return nil
}

func parseWorkingBackwards(raw string) (WorkingBackwards, error) {
	var wb WorkingBackwards
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" || s == "{}" {
		return wb, nil
	}
	if err := json.Unmarshal([]byte(s), &wb); err != nil {
		return WorkingBackwards{}, fmt.Errorf("fabrik: invalid working_backwards_json: %w", err)
	}
	return wb, nil
}

func validateCriteria(criteria []Criterion) ([]Criterion, error) {
	if len(criteria) == 0 {
		return nil, fmt.Errorf("fabrik: at least one trade-off criterion is required")
	}
	out := make([]Criterion, 0, len(criteria))
	seen := map[string]bool{}
	for i, c := range criteria {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			return nil, fmt.Errorf("fabrik: criterion %d needs a name", i)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, fmt.Errorf("fabrik: duplicate criterion %q", name)
		}
		seen[key] = true
		if math.IsNaN(c.Weight) || math.IsInf(c.Weight, 0) || c.Weight <= 0 {
			return nil, fmt.Errorf("fabrik: criterion %q weight must be > 0 (got %v)", name, c.Weight)
		}
		out = append(out, Criterion{Name: name, Weight: c.Weight})
	}
	return out, nil
}

type optionScoreCtx struct {
	lowerCrit map[string]string
	boardID   string
	criteria  []Criterion
	weightSum float64
	minS      int
	maxS      int
}

func scoreOptions(
	ctx context.Context, boardID string, criteria []Criterion, options []OptionInput,
) ([]StoredOption, []OptionTotal, error) {
	if len(options) == 0 {
		return nil, nil, fmt.Errorf("fabrik: at least one trade-off option is required")
	}
	weightSum := 0.0
	lowerCrit := make(map[string]string, len(criteria))
	for _, c := range criteria {
		weightSum += c.Weight
		lowerCrit[strings.ToLower(c.Name)] = c.Name
	}
	if weightSum <= 0 {
		return nil, nil, fmt.Errorf("fabrik: criterion weights must sum > 0")
	}
	minS, maxS := scoreScaleBounds(ctx)
	sc := optionScoreCtx{
		boardID: boardID, criteria: criteria, lowerCrit: lowerCrit,
		weightSum: weightSum, minS: minS, maxS: maxS,
	}
	stored := make([]StoredOption, 0, len(options))
	totals := make([]OptionTotal, 0, len(options))
	for i, o := range options {
		so, ot, err := scoreSingleOption(ctx, sc, i, o)
		if err != nil {
			return nil, nil, err
		}
		stored = append(stored, so)
		totals = append(totals, ot)
	}
	return stored, totals, nil
}

func scoreSingleOption(
	ctx context.Context, sc optionScoreCtx, idx int, o OptionInput,
) (StoredOption, OptionTotal, error) {
	branchID := strings.TrimSpace(o.BranchID)
	if branchID == "" {
		return StoredOption{}, OptionTotal{}, fmt.Errorf("fabrik: option %d needs a branch id", idx)
	}
	br, err := canvasstore.GetBranch(ctx, branchID)
	if err != nil {
		return StoredOption{}, OptionTotal{}, err
	}
	if br.BoardID != sc.boardID {
		return StoredOption{}, OptionTotal{}, fmt.Errorf("fabrik: branch %s belongs to another board", branchID)
	}
	label := strings.TrimSpace(o.Label)
	if label == "" {
		label = br.Name
	}
	if o.Scores == nil {
		return StoredOption{}, OptionTotal{}, fmt.Errorf(
			"fabrik: option %q (%s) needs scores for every criterion", label, branchID,
		)
	}
	norm := map[string]float64{}
	for k, v := range o.Scores {
		key := strings.TrimSpace(k)
		canon, ok := sc.lowerCrit[strings.ToLower(key)]
		if !ok {
			return StoredOption{}, OptionTotal{}, fmt.Errorf("fabrik: option %q scores unknown criterion %q", label, key)
		}
		norm[canon] = v
	}
	weighted := 0.0
	for _, c := range sc.criteria {
		s, ok := norm[c.Name]
		if !ok {
			return StoredOption{}, OptionTotal{}, fmt.Errorf(
				"fabrik: option %q (%s) missing score for criterion %q", label, branchID, c.Name,
			)
		}
		if math.IsNaN(s) || math.IsInf(s, 0) || s < float64(sc.minS) || s > float64(sc.maxS) {
			return StoredOption{}, OptionTotal{}, fmt.Errorf(
				"fabrik: option %q score for %q must be %d..%d (got %v)",
				label, c.Name, sc.minS, sc.maxS, s,
			)
		}
		weighted += c.Weight * s
	}
	total := weighted / sc.weightSum
	return StoredOption{
		BranchID: branchID, Label: label, Pros: strings.TrimSpace(o.Pros),
		Cons: strings.TrimSpace(o.Cons), Summary: strings.TrimSpace(o.Summary),
		Scores: norm, Total: total,
	}, OptionTotal{BranchID: branchID, Label: label, Total: total}, nil
}

func scoreScaleBounds(ctx context.Context) (int, int) {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		def := canvasstore.DefaultCanvasConfig()
		return def.Rubric.ScoreScaleMin, def.Rubric.ScoreScaleMax
	}
	minS, maxS := cfg.Rubric.ScoreScaleMin, cfg.Rubric.ScoreScaleMax
	if minS <= 0 {
		minS = 1
	}
	if maxS <= 0 {
		maxS = 5
	}
	return minS, maxS
}

func winnerOf(totals []OptionTotal) string {
	if len(totals) == 0 {
		return ""
	}
	best := totals[0]
	for _, t := range totals[1:] {
		if t.Total > best.Total {
			best = t
		}
	}
	return best.BranchID
}

func storedMatrix(rec canvasstore.DecisionRecord) ([]Criterion, []StoredOption, error) {
	var crit []Criterion
	if s := strings.TrimSpace(rec.CriteriaJSON); s != "" && s != "null" {
		if err := json.Unmarshal([]byte(s), &crit); err != nil {
			return nil, nil, fmt.Errorf("fabrik: invalid criteria_json: %w", err)
		}
	}
	var opts []StoredOption
	if s := strings.TrimSpace(rec.OptionsJSON); s != "" && s != "null" {
		if err := json.Unmarshal([]byte(s), &opts); err != nil {
			return nil, nil, fmt.Errorf("fabrik: invalid options_json: %w", err)
		}
	}
	if crit == nil {
		crit = []Criterion{}
	}
	if opts == nil {
		opts = []StoredOption{}
	}
	return crit, opts, nil
}

func validateCommitPreconditions(
	ctx context.Context, boardID, selectedBranchID string, rec canvasstore.DecisionRecord,
) (string, WorkingBackwards, canvasstore.Branch, []Criterion, []OptionTotal, error) {
	rev, err := normalizeReversibility(rec.Reversibility)
	if err != nil {
		return "", WorkingBackwards{}, canvasstore.Branch{}, nil, nil, err
	}
	wb, err := parseWorkingBackwards(rec.WorkingBackwardsJSON)
	if err != nil {
		return "", WorkingBackwards{}, canvasstore.Branch{}, nil, nil, err
	}
	if serr := validateWorkingBackwards(ctx, rev, wb); serr != nil {
		return "", WorkingBackwards{}, canvasstore.Branch{}, nil, nil, serr
	}
	br, err := canvasstore.GetBranch(ctx, selectedBranchID)
	if err != nil {
		return "", WorkingBackwards{}, canvasstore.Branch{}, nil, nil, err
	}
	if br.BoardID != boardID {
		return "", WorkingBackwards{}, canvasstore.Branch{}, nil, nil, fmt.Errorf(
			"fabrik: branch %s belongs to another board", selectedBranchID,
		)
	}
	crit, opts, err := storedMatrix(rec)
	if err != nil {
		return "", WorkingBackwards{}, canvasstore.Branch{}, nil, nil, err
	}
	totals := make([]OptionTotal, 0, len(opts))
	known := map[string]bool{}
	for _, o := range opts {
		totals = append(totals, OptionTotal{BranchID: o.BranchID, Label: o.Label, Total: o.Total})
		known[o.BranchID] = true
	}
	if len(opts) > 0 && !known[selectedBranchID] {
		return "", WorkingBackwards{}, canvasstore.Branch{}, nil, nil, fmt.Errorf(
			"fabrik: selected branch %s is not among the scored options", selectedBranchID,
		)
	}
	return rev, wb, br, crit, totals, nil
}
