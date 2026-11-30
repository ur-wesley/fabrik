package canvasthink

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// SortBoardRequest configures provider-assisted board sorting.
type SortBoardRequest struct {
	BoardID     string
	Provider    canvasacp.ACPProvider
	Model       string
	Instruction string
	Mode        string
}

// SortBoard arranges a board's thoughts in creation order using mode
// "grid" (default) or "flow". Only canvas_layout is written.
func SortBoard(ctx context.Context, boardID, mode string) ([]canvasstore.Position, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: board id is required")
	}
	m, err := normalizeSortMode(mode)
	if err != nil {
		return nil, err
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(thoughts))
	for _, th := range thoughts {
		ids = append(ids, th.ID)
	}
	return applySortLayout(ctx, ids, m)
}

func normalizeSortMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return "grid", nil
	}
	switch m {
	case "grid", "flow":
		return m, nil
	default:
		return "", fmt.Errorf("fabrik: invalid sort mode %q (want grid|flow)", mode)
	}
}

func applySortLayout(ctx context.Context, ids []string, mode string) ([]canvasstore.Position, error) {
	patch := make([]canvasstore.Position, 0, len(ids))
	cols := 1
	if mode == "grid" && len(ids) > 0 {
		cols = int(math.Ceil(math.Sqrt(float64(len(ids)))))
	}
	for i, id := range ids {
		var x, y float64
		if mode == "flow" {
			y = float64(i) * sortGridDY
		} else {
			x = float64(i%cols) * sortGridDX
			y = float64(i/cols) * sortGridDY
		}
		pos, err := canvasstore.SetPosition(ctx, id, x, y)
		if err != nil {
			return nil, err
		}
		patch = append(patch, pos)
	}
	return patch, nil
}

// SuggestSortOrder asks an ACP provider for a thought order WITHOUT writing anything.
func SuggestSortOrder(
	ctx context.Context,
	p canvasacp.ACPProvider,
	boardID, model, instruction string,
) ([]string, error) {
	if p == nil {
		return nil, fmt.Errorf("fabrik: ACP provider is required")
	}
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: board id is required")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, fmt.Errorf("fabrik: model is required")
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, err
	}
	order := make([]string, 0, len(thoughts))
	for _, th := range thoughts {
		order = append(order, th.ID)
	}
	if len(thoughts) == 0 {
		return order, nil
	}
	sess, err := p.StartSession(ctx, boardID, model, nil)
	if err != nil {
		return nil, err
	}
	msg := strings.TrimSpace(instruction)
	if msg == "" {
		msg = fmt.Sprintf("propose an order for %d thoughts", len(thoughts))
	}
	ch, err := p.Send(ctx, sess, msg)
	if err != nil {
		return nil, err
	}
	events, err := collectEvents(ctx, ch)
	if err != nil {
		return nil, err
	}
	return rankSortSuggestions(thoughts, order, events)
}

func rankSortSuggestions(
	thoughts []canvasstore.Thought,
	order []string,
	events []canvasacp.PatchEvent,
) ([]string, error) {
	matched := map[string]bool{}
	var ranked []string
	for _, ev := range events {
		if ev.Op != canvasacp.PatchOpCreate {
			continue
		}
		if err := ev.Validate(); err != nil {
			return nil, err
		}
		var s splitSuggestion
		if err := json.Unmarshal(ev.Payload, &s); err != nil {
			return nil, fmt.Errorf("fabrik: invalid sort suggestion payload: %w", err)
		}
		title := strings.TrimSpace(s.Title)
		if title == "" {
			continue
		}
		for _, th := range thoughts {
			if !matched[th.ID] && (containsFold(th.Title, title) || containsFold(title, th.Title)) {
				matched[th.ID] = true
				ranked = append(ranked, th.ID)
				break
			}
		}
	}
	for _, id := range order {
		if !matched[id] {
			ranked = append(ranked, id)
		}
	}
	return ranked, nil
}

// SortBoardWithProvider applies a provider-suggested order locally using
// mode ("grid"|"flow", default grid). Only canvas_layout is written.
func SortBoardWithProvider(ctx context.Context, req SortBoardRequest) ([]canvasstore.Position, error) {
	m, err := normalizeSortMode(req.Mode)
	if err != nil {
		return nil, err
	}
	order, err := SuggestSortOrder(ctx, req.Provider, req.BoardID, req.Model, req.Instruction)
	if err != nil {
		return nil, err
	}
	return applySortLayout(ctx, order, m)
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}
