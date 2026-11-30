package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

func (s *CanvasService) ThinkSplit(thoughtID, partsJSON string) (*CanvasThinkSplitOut, error) {
	out, err := canvasapi.ThinkSplit(thoughtID, partsJSON)
	if err != nil {
		return nil, err
	}
	out.Children = nonNilSlice(out.Children)
	out.Edges = nonNilSlice(out.Edges)
	return &out, nil
}

func (s *CanvasService) ThinkSuggestSplit(
	boardID, thoughtID, provider, model, instruction string,
) ([]CanvasThinkSplitPart, error) {
	parts, err := canvasapi.ThinkSuggestSplit(boardID, thoughtID, provider, model, instruction)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(parts), nil
}

func (s *CanvasService) ThinkCluster(boardID string) (*CanvasThinkClusterOut, error) {
	out, err := canvasapi.ThinkCluster(boardID)
	if err != nil {
		return nil, err
	}
	out.Clusters = nonNilSlice(out.Clusters)
	out.Positions = nonNilSlice(out.Positions)
	return &out, nil
}

func (s *CanvasService) ThinkSort(boardID, mode string) ([]CanvasPosition, error) {
	out, err := canvasapi.ThinkSort(boardID, mode)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}

func (s *CanvasService) ThinkCompare(branchAID, branchBID string) (*canvasapi.ThinkBranchDiff, error) {
	diff, err := canvasapi.ThinkCompare(branchAID, branchBID)
	if err != nil {
		return nil, err
	}
	diff.Added = nonNilSlice(diff.Added)
	diff.Removed = nonNilSlice(diff.Removed)
	diff.Same = nonNilSlice(diff.Same)
	return &diff, nil
}

func (s *CanvasService) ThinkMerge(winnerID, loserID, rationale string) (*canvasapi.ThinkMergeResult, error) {
	res, err := canvasapi.ThinkMerge(winnerID, loserID, rationale)
	if err != nil {
		return nil, err
	}
	res.Copied = nonNilSlice(res.Copied)
	res.Links = nonNilSlice(res.Links)
	return &res, nil
}

func (s *CanvasService) ThinkCreateBranch(boardID, parentBranchID, name string) (*CanvasBranch, error) {
	b, err := canvasapi.ThinkCreateBranch(boardID, parentBranchID, name)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *CanvasService) ThinkApplyEvent(boardID, eventJSON string) (string, error) {
	return canvasapi.ApplyPatchEvent(boardID, eventJSON)
}
