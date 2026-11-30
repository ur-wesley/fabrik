// Patch preview applier for the W4 chat drawer (spec
// canvas-global-sidecar.md v3 FINAL, sections 4 + 8.2).
//
// Streamed PatchEvents are preview-only until the user presses Apply.
// ApplyPatchEvent validates ONE event against the section-4 per-op payload
// schemas and executes it via local-only think/store writers. Reply-only
// events (op == "") are no-ops. Cross-board endpoints are rejected.
package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
)

// createPayload is the PatchOpCreate schema: a new thought on the board.
type createPayload struct {
	Meta           any      `json:"meta"`
	X              *float64 `json:"x,omitempty"`
	Y              *float64 `json:"y,omitempty"`
	BranchID       string   `json:"branch_id"`
	ParentID       string   `json:"parent_id,omitempty"`
	NearThoughtID  string   `json:"near_thought_id,omitempty"`
	AfterThoughtID string   `json:"after_thought_id,omitempty"`
	Kind           string   `json:"kind"`
	Title          string   `json:"title"`
	Body           string   `json:"body"`
	FileRefs       []string `json:"file_refs"`
}

// splitPayload is the PatchOpSplit schema: child parts for one thought.
type splitPayload struct {
	ThoughtID string `json:"thought_id"`
	Parts     []struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Body  string `json:"body"`
	} `json:"parts"`
}

// mergePayload is the PatchOpMerge schema: fold loser into winner.
type mergePayload struct {
	WinnerID  string `json:"winner_id"`
	LoserID   string `json:"loser_id"`
	Rationale string `json:"rationale"`
}

// movePayload is the PatchOpMove schema: layout reposition of one thought.
type movePayload struct {
	ThoughtID string  `json:"thought_id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
}

// linkPayload is the PatchOpLink schema: edge between two thoughts.
type linkPayload struct {
	From       string  `json:"from"`
	To         string  `json:"to"`
	Kind       string  `json:"kind"`
	Confidence float64 `json:"confidence"`
}

type updatePayload struct {
	Meta      any      `json:"meta"`
	BranchID  *string  `json:"branch_id"`
	Kind      *string  `json:"kind"`
	Title     *string  `json:"title"`
	Body      *string  `json:"body"`
	ThoughtID string   `json:"thought_id"`
	FileRefs  []string `json:"file_refs"`
}

type deletePayload struct {
	ThoughtID string `json:"thought_id"`
}

type branchPayload struct {
	BoardID        string `json:"board_id"`
	ParentBranchID string `json:"parent_branch_id"`
	Name           string `json:"name"`
}

type clusterPayload struct {
	BoardID string `json:"board_id"`
}

type sortPayload struct {
	BoardID string `json:"board_id"`
	Mode    string `json:"mode"`
}

// ApplyPatchEvent validates one patch preview event (eventJSON encodes a
// PatchEvent) and applies it to boardID via local-only writers. It returns
// the created/affected id (thought, edge, winner, or moved thought id).
// Reply-only events (op == "") return "" with no writes.
func ApplyPatchEvent(boardID, eventJSON string) (string, error) {
	var ev PatchEvent
	if err := json.Unmarshal([]byte(eventJSON), &ev); err != nil {
		return "", fmt.Errorf("fabrik: invalid patch event JSON: %w", err)
	}
	if err := ev.Validate(); err != nil {
		return "", err
	}
	if ev.Op == "" {
		return "", nil
	}
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return "", fmt.Errorf("fabrik: board id is required")
	}
	ctx := background()
	switch ev.Op {
	case canvasacp.PatchOpCreate:
		return applyPatchCreate(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpSplit:
		return applyPatchSplit(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpMerge:
		return applyPatchMerge(ctx, ev.Payload)
	case canvasacp.PatchOpMove:
		return applyPatchMove(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpLink:
		return applyPatchLink(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpUpdate:
		return applyPatchUpdate(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpDelete:
		return applyPatchDelete(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpBranch:
		return applyPatchBranch(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpCluster:
		return applyPatchCluster(ctx, boardID, ev.Payload)
	case canvasacp.PatchOpSort:
		return applyPatchSort(ctx, boardID, ev.Payload)
	default:
		return "", fmt.Errorf(
			"fabrik: invalid patch op %q (want create|split|merge|move|link|update|delete|branch|cluster|sort)",
			string(ev.Op),
		)
	}
}

func decodePatchPayload[T any](raw json.RawMessage, op string) (T, error) {
	var p T
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("fabrik: invalid %s payload: %w", op, err)
	}
	return p, nil
}

func loadBoardThought(ctx context.Context, boardID, thoughtID string) (canvasstore.Thought, error) {
	th, err := canvasstore.GetThought(ctx, strings.TrimSpace(thoughtID))
	if err != nil {
		return canvasstore.Thought{}, err
	}
	if th.BoardID != boardID {
		return canvasstore.Thought{}, fmt.Errorf("fabrik: thought %s belongs to another board", th.ID)
	}
	return th, nil
}

func validateTargetBoardID(rawBoardID, targetBoardID, op string) (string, error) {
	bid := strings.TrimSpace(rawBoardID)
	if bid == "" {
		return "", fmt.Errorf("fabrik: %s payload needs board_id", op)
	}
	if bid != targetBoardID {
		return "", fmt.Errorf("fabrik: %s payload board_id must match target board", op)
	}
	return bid, nil
}

func applyPatchCreate(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[createPayload](raw, "create")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(p.Title) == "" {
		return "", fmt.Errorf("fabrik: create payload needs a title")
	}
	anchor := strings.TrimSpace(p.ParentID)
	if anchor == "" {
		anchor = strings.TrimSpace(p.NearThoughtID)
	}
	if anchor == "" {
		anchor = strings.TrimSpace(p.AfterThoughtID)
	}
	if anchor != "" {
		if _, lerr := loadBoardThought(ctx, boardID, anchor); lerr != nil {
			return "", lerr
		}
	}
	fileRefs := ""
	if len(p.FileRefs) > 0 {
		if b, merr := json.Marshal(p.FileRefs); merr == nil {
			fileRefs = string(b)
		}
	}
	meta := ""
	if p.Meta != nil {
		if b, merr := json.Marshal(p.Meta); merr == nil {
			meta = string(b)
		}
	}
	t, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		BranchID:     strings.TrimSpace(p.BranchID),
		Kind:         p.Kind,
		Title:        strings.TrimSpace(p.Title),
		Body:         p.Body,
		FileRefsJSON: fileRefs,
		MetaJSON:     meta,
	})
	if err != nil {
		return "", err
	}
	hint := canvasstore.PlacementHint{AnchorThoughtID: anchor}
	if p.X != nil && p.Y != nil {
		hint.PreferredX = p.X
		hint.PreferredY = p.Y
	}
	if _, err := canvasstore.PlaceThought(ctx, boardID, t.ID, hint); err != nil {
		return "", err
	}
	return t.ID, nil
}

func applyPatchSplit(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[splitPayload](raw, "split")
	if err != nil {
		return "", err
	}
	th, err := loadBoardThought(ctx, boardID, p.ThoughtID)
	if err != nil {
		return "", err
	}
	parts := make([]canvasthink.SplitPart, 0, len(p.Parts))
	for i, part := range p.Parts {
		if strings.TrimSpace(part.Title) == "" {
			return "", fmt.Errorf("fabrik: split part %d needs a title", i)
		}
		parts = append(parts, canvasthink.SplitPart{
			Kind:  part.Kind,
			Title: strings.TrimSpace(part.Title),
			Body:  part.Body,
		})
	}
	children, _, err := canvasthink.SplitThought(ctx, th.ID, parts)
	if err != nil {
		return "", err
	}
	if len(children) > 0 {
		return children[0].ID, nil
	}
	return th.ID, nil
}

func applyPatchMerge(ctx context.Context, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[mergePayload](raw, "merge")
	if err != nil {
		return "", err
	}
	res, err := canvasthink.MergeBranch(ctx, strings.TrimSpace(p.WinnerID), strings.TrimSpace(p.LoserID), p.Rationale)
	if err != nil {
		return "", err
	}
	return res.Winner.ID, nil
}

func applyPatchMove(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[movePayload](raw, "move")
	if err != nil {
		return "", err
	}
	th, err := loadBoardThought(ctx, boardID, p.ThoughtID)
	if err != nil {
		return "", err
	}
	pos, err := canvasstore.SetPosition(ctx, th.ID, p.X, p.Y)
	if err != nil {
		return "", err
	}
	return pos.ThoughtID, nil
}

func applyPatchLink(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[linkPayload](raw, "link")
	if err != nil {
		return "", err
	}
	from := strings.TrimSpace(p.From)
	to := strings.TrimSpace(p.To)
	if from == "" || to == "" {
		return "", fmt.Errorf("fabrik: link payload needs from and to thought ids")
	}
	e, err := canvasstore.CreateEdge(ctx, boardID, from, to, p.Kind, false, p.Confidence)
	if err != nil {
		return "", err
	}
	return e.ID, nil
}

func applyPatchUpdate(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[updatePayload](raw, "update")
	if err != nil {
		return "", err
	}
	thID := strings.TrimSpace(p.ThoughtID)
	if thID == "" {
		return "", fmt.Errorf("fabrik: update payload needs thought_id")
	}
	cur, err := loadBoardThought(ctx, boardID, thID)
	if err != nil {
		return "", err
	}
	in, err := mergeThoughtPatch(cur, p)
	if err != nil {
		return "", err
	}
	t, err := canvasstore.UpdateThought(ctx, thID, in)
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

func applyPatchDelete(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[deletePayload](raw, "delete")
	if err != nil {
		return "", err
	}
	thID := strings.TrimSpace(p.ThoughtID)
	if thID == "" {
		return "", fmt.Errorf("fabrik: delete payload needs thought_id")
	}
	th, err := loadBoardThought(ctx, boardID, thID)
	if err != nil {
		return "", err
	}
	closeThoughtIssues(ctx, th, "Removed from canvas", "canvas-delete")
	if err := canvasstore.DeleteThought(ctx, thID); err != nil {
		return "", err
	}
	return thID, nil
}

func applyPatchBranch(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[branchPayload](raw, "branch")
	if err != nil {
		return "", err
	}
	bid, err := validateTargetBoardID(p.BoardID, boardID, "branch")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(p.Name) == "" {
		return "", fmt.Errorf("fabrik: branch payload needs name")
	}
	br, err := canvasthink.CreateBranch(ctx, bid, p.ParentBranchID, p.Name)
	if err != nil {
		return "", err
	}
	return br.ID, nil
}

func applyPatchCluster(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[clusterPayload](raw, "cluster")
	if err != nil {
		return "", err
	}
	bid, err := validateTargetBoardID(p.BoardID, boardID, "cluster")
	if err != nil {
		return "", err
	}
	if _, _, err := canvasthink.ClusterThoughts(ctx, bid); err != nil {
		return "", err
	}
	return bid, nil
}

func applyPatchSort(ctx context.Context, boardID string, raw json.RawMessage) (string, error) {
	p, err := decodePatchPayload[sortPayload](raw, "sort")
	if err != nil {
		return "", err
	}
	bid, err := validateTargetBoardID(p.BoardID, boardID, "sort")
	if err != nil {
		return "", err
	}
	if _, err := canvasthink.SortBoard(ctx, bid, p.Mode); err != nil {
		return "", err
	}
	return bid, nil
}

func mergeThoughtPatch(cur canvasstore.Thought, p updatePayload) (canvasstore.ThoughtInput, error) {
	in := canvasstore.ThoughtInput{
		Kind: cur.Kind, Title: cur.Title, Body: cur.Body,
		FileRefsJSON: cur.FileRefsJSON, MetaJSON: cur.MetaJSON,
	}
	if cur.BranchID != nil {
		in.BranchID = *cur.BranchID
	}
	if p.Kind != nil {
		if k := strings.TrimSpace(*p.Kind); k != "" {
			in.Kind = k
		}
	}
	if p.Title != nil {
		t := strings.TrimSpace(*p.Title)
		if t == "" {
			return canvasstore.ThoughtInput{}, fmt.Errorf("fabrik: update payload title must not be empty")
		}
		in.Title = t
	}
	if p.Body != nil {
		in.Body = *p.Body
	}
	if p.BranchID != nil {
		if bid := strings.TrimSpace(*p.BranchID); bid != "" {
			in.BranchID = bid
		}
	}
	if p.FileRefs != nil {
		raw, err := json.Marshal(p.FileRefs)
		if err != nil {
			return canvasstore.ThoughtInput{}, fmt.Errorf("fabrik: invalid file_refs: %w", err)
		}
		in.FileRefsJSON = string(raw)
	}
	if p.Meta != nil {
		raw, err := json.Marshal(p.Meta)
		if err != nil {
			return canvasstore.ThoughtInput{}, fmt.Errorf("fabrik: invalid meta: %w", err)
		}
		in.MetaJSON = string(raw)
	}
	return in, nil
}
