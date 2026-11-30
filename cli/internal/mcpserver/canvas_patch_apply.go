package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
)

func applyOnePatch(ctx context.Context, boardID string, op canvasacp.PatchOp, p map[string]any, eventID string) (string, *canvasstore.Position, error) {
	switch op {
	case canvasacp.PatchOpCreate:
		return applyCreatePatch(ctx, boardID, p, eventID)
	case canvasacp.PatchOpSplit:
		parts, err := decodeSplitParts(p["parts"])
		if err != nil {
			return "", nil, err
		}
		children, _, err := canvasthink.SplitThought(ctx, patchStr(p, "thought_id", "thought"), parts)
		if err != nil {
			return "", nil, err
		}
		if strings.TrimSpace(eventID) != "" {
			_ = markThoughtClientEvent(ctx, patchStr(p, "thought_id", "thought"), eventID)
		}
		if len(children) > 0 {
			return children[0].ID, nil, nil
		}
		return strings.TrimSpace(patchStr(p, "thought_id", "thought")), nil, nil
	case canvasacp.PatchOpMerge:
		res, err := canvasthink.MergeBranch(ctx,
			patchStr(p, "winner_id", "winner", "winner_branch_id"),
			patchStr(p, "loser_id", "loser", "loser_branch_id"),
			patchStr(p, "rationale", "reason"))
		if err != nil {
			return "", nil, err
		}
		return res.Winner.ID, nil, nil
	case canvasacp.PatchOpMove:
		x, _ := patchFloat(p, "x")
		y, _ := patchFloat(p, "y")
		pos, err := canvasstore.SetPosition(ctx, patchStr(p, "thought_id", "thought"), x, y)
		if err != nil {
			return "", nil, err
		}
		if strings.TrimSpace(eventID) != "" {
			_ = markThoughtClientEvent(ctx, patchStr(p, "thought_id", "thought"), eventID)
		}
		return pos.ThoughtID, &pos, nil
	case canvasacp.PatchOpLink:
		conf, _ := patchFloat(p, "confidence")
		e, err := canvasstore.CreateEdge(ctx, boardID,
			patchStr(p, "from", "from_id", "source"),
			patchStr(p, "to", "to_id", "target"),
			patchStr(p, "kind"), false, conf)
		if err != nil {
			return "", nil, err
		}
		return e.ID, nil, nil
	case canvasacp.PatchOpUpdate:
		id, err := applyUpdatePatch(ctx, p, eventID)
		return id, nil, err
	case canvasacp.PatchOpDelete:
		thID := patchStr(p, "thought_id", "thought")
		if err := canvasstore.DeleteThought(ctx, thID); err != nil {
			return "", nil, err
		}
		return thID, nil, nil
	case canvasacp.PatchOpBranch:
		br, err := canvasthink.CreateBranch(ctx, boardID,
			patchStr(p, "parent_branch_id", "parent"),
			patchStr(p, "name"))
		if err != nil {
			return "", nil, err
		}
		return br.ID, nil, nil
	case canvasacp.PatchOpCluster:
		if _, _, err := canvasthink.ClusterThoughts(ctx, boardID); err != nil {
			return "", nil, err
		}
		return boardID, nil, nil
	case canvasacp.PatchOpSort:
		if _, err := canvasthink.SortBoard(ctx, boardID, patchStr(p, "mode")); err != nil {
			return "", nil, err
		}
		return boardID, nil, nil
	default:
		return "", nil, fmt.Errorf("fabrik: invalid patch op %q", string(op))
	}
}

func applyCreatePatch(ctx context.Context, boardID string, p map[string]any, eventID string) (string, *canvasstore.Position, error) {
	fileRefs, err := jsonValueString(p["file_refs"], "[]")
	if err != nil {
		fileRefs, err = jsonValueString(firstPresent(p, "file_refs_json", "files", "refs"), "[]")
		if err != nil {
			return "", nil, err
		}
	}
	meta, err := jsonValueString(firstPresent(p, "meta", "meta_json"), "{}")
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(eventID) != "" {
		meta = mergeClientEvent(meta, eventID)
	}
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		BranchID:     strings.TrimSpace(patchStr(p, "branch_id", "branch")),
		Kind:         patchStr(p, "kind"),
		Title:        strings.TrimSpace(patchStr(p, "title")),
		Body:         patchStr(p, "body"),
		FileRefsJSON: fileRefs, MetaJSON: meta,
	})
	if err != nil {
		return "", nil, err
	}
	hint := canvasstore.PlacementHint{
		AnchorThoughtID: strings.TrimSpace(patchStr(p, "parent_id", "near_thought_id", "after_thought_id")),
	}
	x, hasX := patchFloat(p, "x")
	y, hasY := patchFloat(p, "y")
	if hasX && hasY {
		hint.PreferredX = &x
		hint.PreferredY = &y
	}
	pos, err := canvasstore.PlaceThought(ctx, boardID, th.ID, hint)
	if err != nil {
		return "", nil, err
	}
	return th.ID, &pos, nil
}

func applyUpdatePatch(ctx context.Context, p map[string]any, eventID string) (string, error) {
	thID := patchStr(p, "thought_id", "thought")
	cur, err := canvasstore.GetThought(ctx, thID)
	if err != nil {
		return "", err
	}
	in, err := thoughtInputFromPatch(p, cur)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(eventID) != "" {
		meta, err := jsonValueString(firstPresent(p, "meta", "meta_json"), in.MetaJSON)
		if err != nil {
			return "", err
		}
		in.MetaJSON = mergeClientEvent(meta, eventID)
	}
	t, err := canvasstore.UpdateThought(ctx, thID, in)
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

func thoughtInputFromPatch(p map[string]any, cur canvasstore.Thought) (canvasstore.ThoughtInput, error) {
	in := canvasstore.ThoughtInput{
		Kind: cur.Kind, Title: cur.Title, Body: cur.Body,
		FileRefsJSON: cur.FileRefsJSON, MetaJSON: cur.MetaJSON,
	}
	if cur.BranchID != nil {
		in.BranchID = *cur.BranchID
	}
	if k := patchStr(p, "kind"); k != "" {
		in.Kind = k
	}
	if t := patchStr(p, "title"); t != "" {
		in.Title = t
	} else if _, ok := p["title"]; ok {
		return canvasstore.ThoughtInput{}, fmt.Errorf("fabrik: update title must not be empty")
	}
	if _, ok := p["body"]; ok {
		in.Body = patchStr(p, "body")
	}
	if bid := patchStr(p, "branch_id", "branch"); bid != "" {
		in.BranchID = bid
	}
	if v := firstPresent(p, "file_refs", "file_refs_json", "files", "refs"); v != nil {
		s, err := jsonValueString(v, "[]")
		if err != nil {
			return canvasstore.ThoughtInput{}, err
		}
		in.FileRefsJSON = s
	}
	if v := firstPresent(p, "meta", "meta_json"); v != nil {
		s, err := jsonValueString(v, "{}")
		if err != nil {
			return canvasstore.ThoughtInput{}, err
		}
		in.MetaJSON = s
	}
	return in, nil
}

func mergeClientEvent(metaJSON, eventID string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(metaJSON), &m); err != nil || m == nil {
		m = map[string]any{}
	}
	m["client_event_id"] = eventID
	b, err := json.Marshal(m)
	if err != nil {
		return metaJSON
	}
	return string(b)
}

func markThoughtClientEvent(ctx context.Context, thoughtID, eventID string) error {
	th, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return err
	}
	merged := mergeClientEvent(th.MetaJSON, eventID)
	branch := ""
	if th.BranchID != nil {
		branch = *th.BranchID
	}
	_, err = canvasstore.UpdateThought(ctx, th.ID, canvasstore.ThoughtInput{
		BranchID: branch, Kind: th.Kind, Title: th.Title, Body: th.Body,
		FileRefsJSON: th.FileRefsJSON, MetaJSON: merged,
	})
	return err
}
