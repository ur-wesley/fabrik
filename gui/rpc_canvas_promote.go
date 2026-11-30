package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

func (s *CanvasService) PromotePlan(boardID, winnerBranchID, specJSON string) (*CanvasPromoteResult, error) {
	res, err := canvasapi.PromotePlan(boardID, winnerBranchID, specJSON)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *CanvasService) PromoteRun(boardID, winnerBranchID, specJSON string) (*CanvasPromoteResult, error) {
	res, err := canvasapi.PromoteRun(boardID, winnerBranchID, specJSON)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *CanvasService) MaterializeThought(boardID, thoughtID string) (*CanvasMaterializeResult, error) {
	res, err := canvasapi.MaterializeThought(boardID, thoughtID)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *CanvasService) HandoffCompile(thoughtID string) (*CanvasHandoffCompileOut, error) {
	res, err := canvasapi.HandoffCompile(thoughtID)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *CanvasService) HandoffExecute(
	thoughtID, provider, model string,
	dryRun bool,
) (*CanvasHandoffExecuteResult, error) {
	res, err := canvasapi.HandoffExecute(thoughtID, provider, model, dryRun)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *CanvasService) SyncIssueStatus(boardID string) (map[string]string, error) {
	return canvasapi.HandoffSyncIssueStatus(boardID)
}

func (s *CanvasService) SyncIssueStatusDetail(boardID string) (*CanvasHandoffSyncStatus, error) {
	res, err := canvasapi.HandoffSyncIssueStatusDetail(boardID)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *CanvasService) AutoLink(boardID string, dryRun bool) (*CanvasAutoLinkResult, error) {
	res, err := canvasapi.AutoLinkBoard(boardID, dryRun)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *CanvasService) ListProjectFiles(boardID, repoPath, query string, limit int) ([]CanvasProjectFile, error) {
	out, err := canvasapi.ListProjectFiles(boardID, repoPath, query, limit)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}
