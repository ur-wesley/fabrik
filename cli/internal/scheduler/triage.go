package scheduler

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

var (
	errSameThought     = errors.New("fabrik: discuss and target must differ")
	errWrongBoard      = errors.New("fabrik: thoughts belong to another board")
	errSummaryRequired = errors.New("fabrik: summary is required")
)

func requireNonEmpty(label, val string) error {
	if strings.TrimSpace(val) == "" {
		return fmt.Errorf("fabrik: %s is required", label)
	}
	return nil
}

// Triage actions.
const (
	TriageActionCluster    = "cluster"
	TriageActionNewRoot    = "new_root"
	TriageActionConstraint = "constraint"
	TriageActionContext    = "context"
	TriageActionTask       = "task"
)

// TriageSuggestion is one placement proposal for an unsorted drop item.
type TriageSuggestion struct {
	TargetThoughtID *string  `json:"target_thought_id,omitempty"`
	TargetBranchID  *string  `json:"target_branch_id,omitempty"`
	DropItemID      string   `json:"drop_item_id"`
	Action          string   `json:"action"`
	Rationale       string   `json:"rationale"`
	GroupWith       []string `json:"group_with,omitempty"`
	Confidence      float64  `json:"confidence"`
}

var (
	triageConstraintKeys = []string{ //nolint:gochecknoglobals // read-only table.
		"must", "never", "no new", "constraint", "only", "require", "forbidden", "always",
	}
	triageTaskKeys = []string{ //nolint:gochecknoglobals // read-only table.
		"todo", "fix", "implement", "add", "task", "build", "verify", "refactor",
	}
	triageContextKeys = []string{ //nolint:gochecknoglobals // read-only table.
		".go", "/", "context", "file:", "ref:", "see ", "docs", "repo",
	}
)

type scoredDrop struct {
	best     *canvasstore.Thought
	dropToks map[string]bool
	lower    string
	idx      int
	score    int
	denom    int
}

func tokenize(s string) map[string]bool {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '/' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	out := map[string]bool{}
	for _, w := range strings.Fields(b.String()) {
		if len(w) >= 2 {
			out[w] = true
		}
	}
	return out
}

func containsKey(lower string, keys []string) bool {
	for _, k := range keys {
		if strings.Contains(lower, k) {
			return true
		}
	}
	return false
}

// TriageDropItems analyzes unsorted drop items against the board's thoughts and branches.
func TriageDropItems(ctx context.Context, boardID string) ([]TriageSuggestion, error) {
	boardID = strings.TrimSpace(boardID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return nil, err
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return nil, err
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, err
	}
	drops, err := canvasstore.ListDropItems(ctx, board.ProjectID)
	if err != nil {
		return nil, err
	}
	unsorted := filterUnsortedDrops(drops, boardID)
	if len(unsorted) == 0 {
		return []TriageSuggestion{}, nil
	}
	scores := scoreDropsAgainstThoughts(unsorted, thoughts)
	clustered := detectDropClusters(unsorted, scores)

	out := make([]TriageSuggestion, 0, len(unsorted))
	for i, d := range unsorted {
		out = append(out, buildTriageSuggestion(d, scores[i], clustered[i]))
	}
	return out, nil
}

func filterUnsortedDrops(drops []canvasstore.DropItem, boardID string) []canvasstore.DropItem {
	var unsorted []canvasstore.DropItem
	for _, d := range drops {
		if !strings.EqualFold(strings.TrimSpace(d.Status), canvasstore.DropStatusUnsorted) {
			continue
		}
		if bid := derefStr(d.BoardID); bid != "" && bid != boardID {
			continue
		}
		unsorted = append(unsorted, d)
	}
	return unsorted
}

func scoreDropsAgainstThoughts(unsorted []canvasstore.DropItem, thoughts []canvasstore.Thought) []scoredDrop {
	scores := make([]scoredDrop, len(unsorted))
	for i, d := range unsorted {
		dropToks := tokenize(d.Body)
		bestScore, best := 0, (*canvasstore.Thought)(nil)
		for ti := range thoughts {
			th := thoughts[ti]
			thToks := tokenize(th.Title + " " + th.Body)
			overlap := 0
			for w := range dropToks {
				if thToks[w] {
					overlap++
				}
			}
			if overlap > bestScore {
				bestScore = overlap
				cp := th
				best = &cp
			}
		}
		denom := max(1, len(dropToks))
		scores[i] = scoredDrop{idx: i, best: best, score: bestScore, denom: denom,
			lower: strings.ToLower(d.Body), dropToks: dropToks}
	}
	return scores
}

func detectDropClusters(unsorted []canvasstore.DropItem, scores []scoredDrop) map[int]string {
	byBest := map[string][]int{}
	for i, s := range scores {
		if s.best != nil && s.score > 0 {
			byBest[s.best.ID] = append(byBest[s.best.ID], i)
		}
	}
	clustered := map[int]string{}
	for _, idxs := range byBest {
		if len(idxs) < 2 {
			continue
		}
		first := unsorted[idxs[0]].ID
		for _, k := range idxs[1:] {
			shared := 0
			for w := range scores[k].dropToks {
				if scores[idxs[0]].dropToks[w] {
					shared++
				}
			}
			if shared >= 1 {
				clustered[k] = first
			}
		}
	}
	return clustered
}

func buildTriageSuggestion(d canvasstore.DropItem, s scoredDrop, clusterHead string) TriageSuggestion {
	conf := min(1.0, max(0.0, float64(s.score)/float64(s.denom)))
	conf = 0.2 + 0.8*conf

	if clusterHead != "" && s.best != nil {
		tid := s.best.ID
		return TriageSuggestion{
			DropItemID: d.ID, Action: TriageActionCluster, TargetThoughtID: &tid,
			TargetBranchID: copyStrPtr(s.best.BranchID), GroupWith: []string{clusterHead},
			Rationale: "shares topic with " + clusterHead + " near thought " + s.best.ID, Confidence: conf,
		}
	}
	if s.best == nil || s.score == 0 {
		return TriageSuggestion{
			DropItemID: d.ID, Action: TriageActionNewRoot,
			Rationale: "no overlapping thought; propose new root", Confidence: conf,
		}
	}
	action, rationale := classifyOverlappingDrop(s.lower, s.best.ID)
	tid := s.best.ID
	return TriageSuggestion{
		DropItemID: d.ID, Action: action, TargetThoughtID: &tid,
		TargetBranchID: copyStrPtr(s.best.BranchID), Rationale: rationale, Confidence: conf,
	}
}

func classifyOverlappingDrop(lower, bestID string) (string, string) {
	switch {
	case containsKey(lower, triageConstraintKeys):
		return TriageActionConstraint, "constraint keywords overlap thought " + bestID
	case containsKey(lower, triageContextKeys):
		return TriageActionContext, "context/file reference overlaps thought " + bestID
	case containsKey(lower, triageTaskKeys):
		return TriageActionTask, "actionable task overlaps thought " + bestID
	default:
		return TriageActionContext, "topical overlap with thought " + bestID
	}
}

func copyStrPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// ApplyTriageSuggestions marks drops triaged and materializes new_root thoughts.
func ApplyTriageSuggestions(ctx context.Context, boardID string, suggestions []TriageSuggestion) error {
	boardID = strings.TrimSpace(boardID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return err
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return err
	}
	for _, sg := range suggestions {
		if err := requireNonEmpty("drop item id", sg.DropItemID); err != nil {
			return err
		}
		d, err := canvasstore.GetDropItem(ctx, sg.DropItemID)
		if err != nil {
			return err
		}
		action := strings.ToLower(strings.TrimSpace(sg.Action))
		switch action {
		case TriageActionCluster, TriageActionNewRoot, TriageActionConstraint, TriageActionContext, TriageActionTask:
		default:
			return fmt.Errorf("fabrik: invalid triage action %q", sg.Action)
		}
		targetID := derefStr(sg.TargetThoughtID)
		if targetID != "" {
			if _, err := canvasstore.GetThought(ctx, targetID); err != nil {
				return err
			}
		}
		if action == TriageActionNewRoot && targetID == "" {
			title := strings.TrimSpace(firstLine(d.Body, 80))
			if title == "" {
				title = "Triaged note"
			}
			th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
				Kind: canvasstore.ThoughtKindRoot, Title: title, Body: d.Body,
			})
			if err != nil {
				return err
			}
			if _, perr := canvasstore.PlaceThought(ctx, boardID, th.ID, canvasstore.PlacementHint{}); perr != nil {
				return perr
			}
			targetID = th.ID
		}
		if _, err := canvasstore.UpdateDropItem(ctx, d.ID, canvasstore.DropItemInput{
			ProjectID: board.ProjectID, BoardID: boardID, Body: d.Body,
			Kind: d.Kind, Source: d.Source, TagsJSON: d.TagsJSON,
			Status: canvasstore.DropStatusTriaged, TargetThoughtID: targetID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func firstLine(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	r := []rune(s)
	if len(r) > maxLen {
		return string(r[:maxLen])
	}
	return s
}
