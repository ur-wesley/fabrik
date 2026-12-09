package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
)

// CanvasPatchEventIn is one patch op.
type CanvasPatchEventIn struct {
	Payload       map[string]any `json:"payload,omitempty"`
	ClientEventID *string        `json:"client_event_id,omitempty"`
	Op            string         `json:"op"`
}

// CanvasAppliedItem reports one applied op with the new/existing row id.
type CanvasAppliedItem struct {
	X     *float64 `json:"x,omitempty"`
	Y     *float64 `json:"y,omitempty"`
	Op    string   `json:"op"`
	ID    string   `json:"id"`
	Index int      `json:"index"`
}

// CanvasSkippedItem reports one replay-skipped op.
type CanvasSkippedItem struct {
	Reason string `json:"reason"`
	Index  int    `json:"index"`
}

// CanvasPatchOut is the canvas_patch result shape (spec 8.2).
type CanvasPatchOut struct {
	Applied []CanvasAppliedItem `json:"applied"`
	Skipped []CanvasSkippedItem `json:"skipped"`
}

type canvasPatchIn struct {
	BoardID string               `json:"board_id"`
	Events  []CanvasPatchEventIn `json:"events"`
}

type patchPlanItem struct {
	payload map[string]any
	op      canvasacp.PatchOp
	eventID string
	idx     int
}

// CanvasApplyPatch validates every event (op shape + board membership) BEFORE
// writing anything, then applies sequentially.
func CanvasApplyPatch(ctx context.Context, boardID string, events []CanvasPatchEventIn) (CanvasPatchOut, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return CanvasPatchOut{}, fmt.Errorf("fabrik: board id is required")
	}
	if _, err := canvasstore.GetBoard(ctx, boardID); err != nil {
		return CanvasPatchOut{}, err
	}
	out := CanvasPatchOut{Applied: []CanvasAppliedItem{}, Skipped: []CanvasSkippedItem{}}
	if len(events) == 0 {
		return out, nil
	}
	plan, err := buildPatchPlan(events)
	if err != nil {
		return CanvasPatchOut{}, err
	}
	for _, p := range plan {
		if merr := checkPatchMembership(ctx, boardID, p.op, p.payload); merr != nil {
			return CanvasPatchOut{}, fmt.Errorf("fabrik: event %d: %w", p.idx, merr)
		}
	}
	seen, err := scanAppliedClientEvents(ctx, boardID, plan)
	if err != nil {
		return CanvasPatchOut{}, err
	}
	for _, p := range plan {
		if p.eventID != "" && seen[p.eventID] && idempotentOp(p.op) {
			out.Skipped = append(out.Skipped, CanvasSkippedItem{Index: p.idx,
				Reason: fmt.Sprintf("client_event_id %q already applied", p.eventID)})
			continue
		}
		id, pos, err := applyOnePatch(ctx, boardID, p.op, p.payload, p.eventID)
		if err != nil {
			return out, fmt.Errorf("fabrik: event %d: %w", p.idx, err)
		}
		item := CanvasAppliedItem{Index: p.idx, Op: string(p.op), ID: id}
		if pos != nil {
			x, y := pos.X, pos.Y
			item.X = &x
			item.Y = &y
		}
		out.Applied = append(out.Applied, item)
		if p.eventID != "" {
			seen[p.eventID] = true
		}
	}
	if len(out.Applied) > 0 {
		notifyHostChanges(ctx, boardID)
	}
	return out, nil
}

func buildPatchPlan(events []CanvasPatchEventIn) ([]patchPlanItem, error) {
	plan := make([]patchPlanItem, 0, len(events))
	for i, ev := range events {
		op := canvasacp.PatchOp(strings.ToLower(strings.TrimSpace(ev.Op)))
		if !op.Valid() {
			return nil, fmt.Errorf("fabrik: event %d: invalid patch op %q "+
				"(want create|split|merge|move|link|update|delete|branch|cluster|sort)", i, ev.Op)
		}
		if _, err := json.Marshal(ev.Payload); err != nil || len(ev.Payload) == 0 {
			return nil, fmt.Errorf("fabrik: event %d: patch op %q needs a JSON payload", i, string(op))
		}
		pev := canvasacp.PatchEvent{Op: op, Payload: mustJSON(ev.Payload)}
		if err := pev.Validate(); err != nil {
			return nil, fmt.Errorf("fabrik: event %d: %w", i, err)
		}
		eid := ""
		if ev.ClientEventID != nil {
			eid = strings.TrimSpace(*ev.ClientEventID)
		}
		plan = append(plan, patchPlanItem{idx: i, op: op, payload: ev.Payload, eventID: eid})
	}
	return plan, nil
}

func scanAppliedClientEvents(ctx context.Context, boardID string, plan []patchPlanItem) (map[string]bool, error) {
	seen := map[string]bool{}
	if !needsSeenScan(plan) {
		return seen, nil
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, err
	}
	for _, th := range thoughts {
		for id := range metaClientEvents(th.MetaJSON) {
			seen[id] = true
		}
	}
	return seen, nil
}

func handleCanvasPatch(ctx context.Context, _ *mcp.CallToolRequest,
	in canvasPatchIn) (*mcp.CallToolResult, CanvasPatchOut, error) {
	out, err := CanvasApplyPatch(ctx, in.BoardID, in.Events)
	if err != nil {
		return nil, out, err
	}
	return nil, out, nil
}

func idempotentOp(op canvasacp.PatchOp) bool {
	switch op {
	case canvasacp.PatchOpCreate, canvasacp.PatchOpSplit, canvasacp.PatchOpMove:
		return true
	case canvasacp.PatchOpMerge, canvasacp.PatchOpLink, canvasacp.PatchOpUpdate, canvasacp.PatchOpDelete,
		canvasacp.PatchOpBranch, canvasacp.PatchOpCluster, canvasacp.PatchOpSort:
		return false
	default:
		return false
	}
}

func needsSeenScan(plan []patchPlanItem) bool {
	for _, p := range plan {
		if p.eventID != "" && idempotentOp(p.op) {
			return true
		}
	}
	return false
}

func metaClientEvents(metaJSON string) map[string]bool {
	out := map[string]bool{}
	var m map[string]any
	if err := json.Unmarshal([]byte(metaJSON), &m); err != nil || m == nil {
		return out
	}
	if v, ok := m["client_event_id"]; ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out[strings.TrimSpace(s)] = true
		}
	}
	if arr, ok := m["client_event_ids"]; ok {
		if list, ok := arr.([]any); ok {
			for _, v := range list {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					out[strings.TrimSpace(s)] = true
				}
			}
		}
	}
	return out
}

func requireThoughtOnBoard(ctx context.Context, boardID, id, what string) (canvasstore.Thought, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return canvasstore.Thought{}, fmt.Errorf("fabrik: %s is required", what)
	}
	th, err := canvasstore.GetThought(ctx, id)
	if err != nil {
		return canvasstore.Thought{}, err
	}
	if th.BoardID != boardID {
		return canvasstore.Thought{}, fmt.Errorf("fabrik: thought %s belongs to another board", id)
	}
	return th, nil
}

func requireBranchOnBoard(ctx context.Context, boardID, id string, optional bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		if optional {
			return nil
		}
		return fmt.Errorf("fabrik: branch_id is required")
	}
	br, err := canvasstore.GetBranch(ctx, id)
	if err != nil {
		return err
	}
	if br.BoardID != boardID {
		return fmt.Errorf("fabrik: branch %s belongs to another board", id)
	}
	return nil
}

func checkPatchMembership(ctx context.Context, boardID string, op canvasacp.PatchOp, p map[string]any) error {
	switch op {
	case canvasacp.PatchOpCreate:
		return checkCreatePatch(ctx, boardID, p)
	case canvasacp.PatchOpSplit:
		return checkSplitPatch(ctx, boardID, p)
	case canvasacp.PatchOpMerge:
		return checkMergePatch(ctx, boardID, p)
	case canvasacp.PatchOpMove:
		if _, err := requireThoughtOnBoard(ctx, boardID, patchStr(p, "thought_id", "thought"), "thought_id"); err != nil {
			return err
		}
		if _, ok := patchFloat(p, "x"); !ok {
			return fmt.Errorf("fabrik: move needs numeric x/y")
		}
		if _, ok := patchFloat(p, "y"); !ok {
			return fmt.Errorf("fabrik: move needs numeric x/y")
		}
		return nil
	case canvasacp.PatchOpLink:
		return checkLinkPatch(ctx, boardID, p)
	case canvasacp.PatchOpUpdate:
		return checkUpdatePatch(ctx, boardID, p)
	case canvasacp.PatchOpDelete:
		_, err := requireThoughtOnBoard(ctx, boardID, patchStr(p, "thought_id", "thought"), "thought_id")
		return err
	case canvasacp.PatchOpBranch, canvasacp.PatchOpCluster, canvasacp.PatchOpSort:
		return checkBoardOpPatch(ctx, boardID, op, p)
	default:
		return fmt.Errorf("fabrik: invalid patch op %q", string(op))
	}
}

// checkCreatePatch validates a create patch payload.
func checkCreatePatch(ctx context.Context, boardID string, p map[string]any) error {
	if strings.TrimSpace(patchStr(p, "title")) == "" {
		return fmt.Errorf("fabrik: create needs a title")
	}
	if _, err := canvasstore.NormalizeThoughtKind(patchStr(p, "kind")); err != nil {
		return err
	}
	if anchor := strings.TrimSpace(patchStr(p, "parent_id", "near_thought_id", "after_thought_id")); anchor != "" {
		if _, err := requireThoughtOnBoard(ctx, boardID, anchor, "parent_id"); err != nil {
			return err
		}
	}
	if _, hasX := p["x"]; hasX {
		if _, ok := patchFloat(p, "x"); !ok {
			return fmt.Errorf("fabrik: create x must be numeric")
		}
	}
	if _, hasY := p["y"]; hasY {
		if _, ok := patchFloat(p, "y"); !ok {
			return fmt.Errorf("fabrik: create y must be numeric")
		}
	}
	return requireBranchOnBoard(ctx, boardID, patchStr(p, "branch_id", "branch"), true)
}

// checkSplitPatch validates a split patch payload.
func checkSplitPatch(ctx context.Context, boardID string, p map[string]any) error {
	if _, err := requireThoughtOnBoard(ctx, boardID, patchStr(p, "thought_id", "thought"), "thought_id"); err != nil {
		return err
	}
	parts, err := decodeSplitParts(p["parts"])
	if err != nil {
		return err
	}
	if len(parts) == 0 {
		return fmt.Errorf("fabrik: split needs at least one part")
	}
	for i, sp := range parts {
		if _, err := canvasstore.NormalizeThoughtKind(sp.Kind); err != nil {
			return err
		}
		if strings.TrimSpace(sp.Title) == "" {
			return fmt.Errorf("fabrik: split part %d needs a title", i)
		}
	}
	return nil
}

func checkMergePatch(ctx context.Context, boardID string, p map[string]any) error {
	winner := strings.TrimSpace(patchStr(p, "winner_id", "winner", "winner_branch_id"))
	loser := strings.TrimSpace(patchStr(p, "loser_id", "loser", "loser_branch_id"))
	if winner == "" || loser == "" {
		return fmt.Errorf("fabrik: merge needs winner_id and loser_id")
	}
	if strings.TrimSpace(patchStr(p, "rationale", "reason")) == "" {
		return fmt.Errorf("fabrik: merge rationale is required")
	}
	for _, id := range []string{winner, loser} {
		if err := requireBranchOnBoard(ctx, boardID, id, false); err != nil {
			return err
		}
	}
	return nil
}

func checkLinkPatch(ctx context.Context, boardID string, p map[string]any) error {
	from := strings.TrimSpace(patchStr(p, "from", "from_id", "source"))
	to := strings.TrimSpace(patchStr(p, "to", "to_id", "target"))
	if from == "" || to == "" {
		return fmt.Errorf("fabrik: from and to are required")
	}
	if _, err := canvasstore.NormalizeEdgeKind(patchStr(p, "kind")); err != nil {
		return err
	}
	for _, id := range []string{from, to} {
		if _, err := requireThoughtOnBoard(ctx, boardID, id, "thought_id"); err != nil {
			return err
		}
	}
	return nil
}

func checkUpdatePatch(ctx context.Context, boardID string, p map[string]any) error {
	if _, err := requireThoughtOnBoard(ctx, boardID, patchStr(p, "thought_id", "thought"), "thought_id"); err != nil {
		return err
	}
	if k := patchStr(p, "kind"); k != "" {
		if _, err := canvasstore.NormalizeThoughtKind(k); err != nil {
			return err
		}
	}
	if _, ok := p["title"]; ok && strings.TrimSpace(patchStr(p, "title")) == "" {
		return fmt.Errorf("fabrik: update title must not be empty")
	}
	return requireBranchOnBoard(ctx, boardID, patchStr(p, "branch_id", "branch"), true)
}

func checkBoardOpPatch(ctx context.Context, boardID string, op canvasacp.PatchOp, p map[string]any) error {
	bid := strings.TrimSpace(patchStr(p, "board_id", "board"))
	if bid == "" {
		return fmt.Errorf("fabrik: %s needs board_id", op)
	}
	if bid != boardID {
		return fmt.Errorf("fabrik: %s board_id must match target board", op)
	}
	if op == canvasacp.PatchOpBranch {
		if strings.TrimSpace(patchStr(p, "name")) == "" {
			return fmt.Errorf("fabrik: branch needs name")
		}
		return requireBranchOnBoard(ctx, boardID, patchStr(p, "parent_branch_id", "parent"), true)
	}
	if op == canvasacp.PatchOpSort {
		if m := patchStr(p, "mode"); m != "" {
			if _, err := normalizeSortModePatch(m); err != nil {
				return err
			}
		}
	}
	return nil
}

func normalizeSortModePatch(mode string) (string, error) {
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

func decodeSplitParts(v any) ([]canvasthink.SplitPart, error) {
	if v == nil {
		return nil, fmt.Errorf("fabrik: split needs parts")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("fabrik: invalid split parts: %w", err)
	}
	var parts []canvasthink.SplitPart
	if err := json.Unmarshal(b, &parts); err != nil {
		return nil, fmt.Errorf("fabrik: invalid split parts: %w", err)
	}
	return parts, nil
}
