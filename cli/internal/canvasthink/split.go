// Package canvasthink implements local-only think ops for the global
// thinking-canvas sidecar (spec canvas-global-sidecar.md, section 3).
//
// Every op in this package is local-only: split/cluster/sort read and write
// the canvas DB (canvas_thoughts, canvas_layout, canvas_edges) and NEVER
// touch issues. This package must never import issuestore; only the P01
// promote wizard materializes real tickets.
package canvasthink

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// SplitPart is one child piece of a thought split. Kind defaults to idea
// when empty; open|active|done are rejected (they belong to issues).
type SplitPart struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Layout of split children relative to the parent position.
const (
	splitChildDX = 280.0
	splitChildDY = 240.0
)

// SplitThought breaks one thought into len(parts) child thoughts on the same
// board and branch. Each child is linked parent->child with a leads_to edge
// and positioned on the row below the parent via canvas_layout. The parent
// itself is never rewritten (content, branch and issue linkage untouched).
func SplitThought(
	ctx context.Context,
	thoughtID string,
	parts []SplitPart,
) ([]canvasstore.Thought, []canvasstore.Edge, error) {
	thoughtID = strings.TrimSpace(thoughtID)
	if thoughtID == "" {
		return nil, nil, fmt.Errorf("fabrik: thought id is required")
	}
	if len(parts) == 0 {
		return nil, nil, fmt.Errorf("fabrik: split needs at least one part")
	}
	parent, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return nil, nil, err
	}
	// Validate all parts before writing anything.
	kinds := make([]string, len(parts))
	for i, p := range parts {
		k, err := canvasstore.NormalizeThoughtKind(p.Kind)
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(p.Title) == "" {
			return nil, nil, fmt.Errorf("fabrik: split part %d needs a title", i)
		}
		kinds[i] = k
	}

	px, py := 0.0, 0.0
	if pos, err := canvasstore.GetPosition(ctx, parent.ID); err == nil {
		px, py = pos.X, pos.Y
	}

	var branchID string
	if parent.BranchID != nil {
		branchID = *parent.BranchID
	}
	children := make([]canvasstore.Thought, 0, len(parts))
	edges := make([]canvasstore.Edge, 0, len(parts))
	for i, p := range parts {
		child, err := canvasstore.CreateThought(ctx, parent.BoardID, canvasstore.ThoughtInput{
			BranchID: branchID,
			Kind:     kinds[i],
			Title:    strings.TrimSpace(p.Title),
			Body:     p.Body,
		})
		if err != nil {
			return nil, nil, err
		}
		edge, err := canvasstore.CreateEdge(ctx, parent.BoardID, parent.ID, child.ID,
			canvasstore.EdgeKindLeadsTo, false, 1.0)
		if err != nil {
			return nil, nil, err
		}
		prefX := px + (float64(i)-float64(len(parts)-1)/2.0)*splitChildDX
		prefY := py + splitChildDY
		if _, err := canvasstore.PlaceThought(ctx, parent.BoardID, child.ID, canvasstore.PlacementHint{
			PreferredX: &prefX,
			PreferredY: &prefY,
			Direction:  "down",
		}); err != nil {
			return nil, nil, err
		}
		children = append(children, child)
		edges = append(edges, edge)
	}
	return children, edges, nil
}

// splitSuggestion is the parsed form of a PatchOpCreate event.
type splitSuggestion struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Kind  string `json:"kind"`
}

// collectEvents drains an ACP event stream until it closes or ctx ends.
func collectEvents(ctx context.Context, ch <-chan canvasacp.PatchEvent) ([]canvasacp.PatchEvent, error) {
	var out []canvasacp.PatchEvent
	for {
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case ev, ok := <-ch:
			if !ok {
				return out, nil
			}
			out = append(out, ev)
		}
	}
}

// SplitSuggestRequest configures SuggestSplit.
type SplitSuggestRequest struct {
	Provider    canvasacp.ACPProvider
	BoardID     string
	ThoughtID   string
	Model       string
	Instruction string
}

// SuggestSplit asks an ACP provider how to split a thought and returns the
// suggested parts WITHOUT writing anything: the caller applies them locally
// via SplitThought. Tests drive this with FakeProvider (fully offline).
func SuggestSplit(ctx context.Context, req SplitSuggestRequest) ([]SplitPart, error) {
	p := req.Provider
	if p == nil {
		return nil, fmt.Errorf("fabrik: ACP provider is required")
	}
	boardID := strings.TrimSpace(req.BoardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: board id is required")
	}
	thoughtID := strings.TrimSpace(req.ThoughtID)
	if thoughtID == "" {
		return nil, fmt.Errorf("fabrik: thought id is required")
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		return nil, fmt.Errorf("fabrik: model is required")
	}
	th, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return nil, err
	}
	if th.BoardID != boardID {
		return nil, fmt.Errorf("fabrik: thought %s belongs to another board", thoughtID)
	}
	sess, err := p.StartSession(ctx, boardID, model, []string{thoughtID})
	if err != nil {
		return nil, err
	}
	msg := strings.TrimSpace(req.Instruction)
	if msg == "" {
		msg = fmt.Sprintf(
			"Split thought %q (kind=%s) into concrete buildable child parts.\nBody:\n%s\n\n"+
				`Return ONLY a JSON array of objects: [{"kind":"task","title":"...","body":"..."}].`,
			th.Title, th.Kind, th.Body,
		)
	}
	ch, err := p.Send(ctx, sess, msg)
	if err != nil {
		return nil, err
	}
	events, err := collectEvents(ctx, ch)
	if err != nil {
		return nil, err
	}
	parts, err := partsFromCreateEvents(events)
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		var replyBuf strings.Builder
		for _, ev := range events {
			if ev.Kind == canvasacp.EventKindText || ev.Op == "" {
				replyBuf.WriteString(ev.Reply)
			}
		}
		parts = parseSplitReplyParts(replyBuf.String(), defaultSplitChildKind(th.Kind))
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("fabrik: provider suggested no split parts")
	}
	return parts, nil
}

func partsFromCreateEvents(events []canvasacp.PatchEvent) ([]SplitPart, error) {
	var parts []SplitPart
	for _, ev := range events {
		if ev.Op != canvasacp.PatchOpCreate {
			continue
		}
		part, ok, err := partFromCreateEvent(ev)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		parts = append(parts, part)
	}
	return parts, nil
}

func partFromCreateEvent(ev canvasacp.PatchEvent) (SplitPart, bool, error) {
	if err := ev.Validate(); err != nil {
		return SplitPart{}, false, err
	}
	var s splitSuggestion
	if err := json.Unmarshal(ev.Payload, &s); err != nil {
		return SplitPart{}, false, fmt.Errorf("fabrik: invalid split suggestion payload: %w", err)
	}
	if strings.TrimSpace(s.Title) == "" {
		return SplitPart{}, false, nil
	}
	kind, err := canvasstore.NormalizeThoughtKind(s.Kind)
	if err != nil {
		return SplitPart{}, false, err
	}
	return SplitPart{
		Kind: kind, Title: strings.TrimSpace(s.Title), Body: s.Body,
	}, true, nil
}

func defaultSplitChildKind(parentKind string) string {
	switch strings.ToLower(strings.TrimSpace(parentKind)) {
	case canvasstore.ThoughtKindFeature, canvasstore.ThoughtKindSpec, canvasstore.ThoughtKindRoot:
		return canvasstore.ThoughtKindTask
	default:
		return canvasstore.ThoughtKindIdea
	}
}

// parseSplitReplyParts extracts SplitParts from a JSON array (optionally fenced)
// or bulleted/numbered markdown list when an ACP provider returns text instead
// of PatchOpCreate events.
func parseSplitReplyParts(raw, fallbackKind string) []SplitPart {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if out := parseSplitJSONCandidate(trimmed, fallbackKind); len(out) > 0 {
		return out
	}
	return parseSplitListLines(trimmed, fallbackKind)
}

func parseSplitJSONCandidate(trimmed, fallbackKind string) []SplitPart {
	start := strings.Index(trimmed, "[")
	if start < 0 {
		return nil
	}
	end := strings.LastIndex(trimmed, "]")
	if end <= start {
		return nil
	}
	var items []splitSuggestion
	if err := json.Unmarshal([]byte(trimmed[start:end+1]), &items); err != nil {
		return nil
	}
	var out []SplitPart
	for _, item := range items {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		kind := normalizeSplitKind(item.Kind, fallbackKind)
		out = append(out, SplitPart{
			Kind: kind, Title: title, Body: strings.TrimSpace(item.Body),
		})
	}
	return out
}

func normalizeSplitKind(raw, fallback string) string {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	if norm, err := canvasstore.NormalizeThoughtKind(raw); err == nil {
		return norm
	}
	return fallback
}

func parseSplitListLines(trimmed, fallbackKind string) []SplitPart {
	var out []SplitPart
	for _, line := range strings.Split(trimmed, "\n") {
		clean := cleanSplitListLine(strings.TrimSpace(line))
		if clean == "" {
			continue
		}
		title, body, hasSep := strings.Cut(clean, ":")
		if hasSep && strings.TrimSpace(title) != "" {
			out = append(out, SplitPart{
				Kind:  fallbackKind,
				Title: strings.TrimSpace(title),
				Body:  strings.TrimSpace(body),
			})
		} else {
			out = append(out, SplitPart{Kind: fallbackKind, Title: clean})
		}
	}
	return out
}

func cleanSplitListLine(clean string) string {
	switch {
	case strings.HasPrefix(clean, "- "):
		return strings.TrimSpace(strings.TrimPrefix(clean, "- "))
	case strings.HasPrefix(clean, "* "):
		return strings.TrimSpace(strings.TrimPrefix(clean, "* "))
	default:
		return cleanSplitNumberedLine(clean)
	}
}

func cleanSplitNumberedLine(clean string) string {
	dot := strings.Index(clean, ". ")
	if dot <= 0 || dot > 3 {
		return ""
	}
	for _, r := range clean[:dot] {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return strings.TrimSpace(clean[dot+2:])
}
