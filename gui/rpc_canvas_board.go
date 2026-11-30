package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

// CanvasService exposes Canvas thinking-board CRUD, decisions, think ops, promote, and handoff over Wails RPC.
type CanvasService struct{}

// --- Projects ------------------------------------------------------------

func (s *CanvasService) ListProjects() ([]CanvasProject, error) {
	return sliceResult(canvasapi.ListProjects())
}

func (s *CanvasService) GetProject(id string) (*CanvasProject, error) {
	return derefResult(canvasapi.GetProject(id))
}

func (s *CanvasService) CreateProject(title, repoPath string) (*CanvasProject, error) {
	return derefResult(canvasapi.CreateProject(title, repoPath))
}

func (s *CanvasService) TouchProject(id string) (*CanvasProject, error) {
	return derefResult(canvasapi.TouchProject(id))
}

func (s *CanvasService) RenameProject(id, title string) (*CanvasProject, error) {
	return derefResult(canvasapi.RenameProject(id, title))
}

func (s *CanvasService) LinkRepo(id, repoPath string) (*CanvasProject, error) {
	return derefResult(canvasapi.LinkRepo(id, repoPath))
}

func (s *CanvasService) UnlinkRepo(id string) (*CanvasProject, error) {
	return derefResult(canvasapi.UnlinkRepo(id))
}

func (s *CanvasService) DeleteProject(id string) error {
	return canvasapi.DeleteProject(id)
}

func (s *CanvasService) MostRecentProject() (*CanvasProject, error) {
	return canvasapi.MostRecentProject()
}

// --- Boards --------------------------------------------------------------

func (s *CanvasService) CreateBoard(projectID, title string) (*CanvasBoard, error) {
	return derefResult(canvasapi.CreateBoard(projectID, title))
}

func (s *CanvasService) GetBoard(id string) (*CanvasBoard, error) {
	return derefResult(canvasapi.GetBoard(id))
}

func (s *CanvasService) ListBoards(projectID string) ([]CanvasBoard, error) {
	return sliceResult(canvasapi.ListBoards(projectID))
}

func (s *CanvasService) RenameBoard(id, title string) (*CanvasBoard, error) {
	return derefResult(canvasapi.RenameBoard(id, title))
}

func (s *CanvasService) TouchBoard(id string) (*CanvasBoard, error) {
	return derefResult(canvasapi.TouchBoard(id))
}

func (s *CanvasService) DeleteBoard(id string) error {
	return canvasapi.DeleteBoard(id)
}

// --- Branches ------------------------------------------------------------

func (s *CanvasService) CreateBranch(boardID, name, parentBranchID, status string) (*CanvasBranch, error) {
	return derefResult(canvasapi.CreateBranch(boardID, name, parentBranchID, status))
}

func (s *CanvasService) GetBranch(id string) (*CanvasBranch, error) {
	return derefResult(canvasapi.GetBranch(id))
}

func (s *CanvasService) ListBranches(boardID string) ([]CanvasBranch, error) {
	return sliceResult(canvasapi.ListBranches(boardID))
}

func (s *CanvasService) UpdateBranch(id, name, status, commitRationale string) (*CanvasBranch, error) {
	return derefResult(canvasapi.UpdateBranch(id, name, status, commitRationale))
}

func (s *CanvasService) SetBranchStatus(id, status string) (*CanvasBranch, error) {
	return derefResult(canvasapi.SetBranchStatus(id, status))
}

func (s *CanvasService) DeleteBranch(id string) error {
	return canvasapi.DeleteBranch(id)
}

// --- Thoughts ------------------------------------------------------------

func (s *CanvasService) CreateThought(boardID string, in CanvasThoughtInput) (*CanvasThought, error) {
	return derefResult(canvasapi.CreateThought(boardID, in))
}

func (s *CanvasService) GetThought(id string) (*CanvasThought, error) {
	return derefResult(canvasapi.GetThought(id))
}

func (s *CanvasService) ListThoughts(boardID string) ([]CanvasThought, error) {
	return sliceResult(canvasapi.ListThoughts(boardID))
}

func (s *CanvasService) ListThoughtsByBranch(boardID, branchID string) ([]CanvasThought, error) {
	return sliceResult(canvasapi.ListThoughtsByBranch(boardID, branchID))
}

func (s *CanvasService) UpdateThought(id string, in CanvasThoughtInput) (*CanvasThought, error) {
	return derefResult(canvasapi.UpdateThought(id, in))
}

func (s *CanvasService) MoveThoughtToBranch(id, branchID string) (*CanvasThought, error) {
	return derefResult(canvasapi.MoveThoughtToBranch(id, branchID))
}

// MoveThoughtsToBoard moves a node/subtree cluster to another project's board.
func (s *CanvasService) MoveThoughtsToBoard(ids []string, destBoardID string) ([]CanvasThought, error) {
	return sliceResult(canvasapi.MoveThoughtsToBoard(ids, destBoardID))
}

func (s *CanvasService) LinkThoughtIssue(id, issueID, issueRepo string) (*CanvasThought, error) {
	return derefResult(canvasapi.LinkThoughtIssue(id, issueID, issueRepo))
}

func (s *CanvasService) DeleteThought(id string) error {
	return canvasapi.DeleteThought(id)
}

func (s *CanvasService) ArchiveThought(in CanvasArchiveThoughtInput) (*CanvasArchiveThoughtResult, error) {
	return derefResult(canvasapi.ArchiveThought(in))
}

// --- Layout --------------------------------------------------------------

func (s *CanvasService) SetPosition(thoughtID string, x, y float64) (*CanvasPosition, error) {
	return derefResult(canvasapi.SetPosition(thoughtID, x, y))
}

func (s *CanvasService) SetPositions(positions []CanvasPosition) ([]CanvasPosition, error) {
	return sliceResult(canvasapi.SetPositions(positions))
}

func (s *CanvasService) GetPosition(thoughtID string) (*CanvasPosition, error) {
	return derefResult(canvasapi.GetPosition(thoughtID))
}

func (s *CanvasService) ListLayout(boardID string) ([]CanvasPosition, error) {
	return sliceResult(canvasapi.ListLayout(boardID))
}

func (s *CanvasService) DeletePosition(thoughtID string) error {
	return canvasapi.DeletePosition(thoughtID)
}

// --- Edges ---------------------------------------------------------------

func (s *CanvasService) CreateEdge(
	boardID, fromID, toID, kind string,
	autoLinked bool,
	confidence float64,
) (*CanvasEdge, error) {
	return derefResult(canvasapi.CreateEdge(boardID, fromID, toID, kind, autoLinked, confidence))
}

func (s *CanvasService) GetEdge(id string) (*CanvasEdge, error) {
	return derefResult(canvasapi.GetEdge(id))
}

func (s *CanvasService) ListEdges(boardID string) ([]CanvasEdge, error) {
	return sliceResult(canvasapi.ListEdges(boardID))
}

func (s *CanvasService) ListEdgesForThought(thoughtID string) ([]CanvasEdge, error) {
	return sliceResult(canvasapi.ListEdgesForThought(thoughtID))
}

func (s *CanvasService) UpdateEdge(id, kind string, autoLinked bool, confidence float64) (*CanvasEdge, error) {
	return derefResult(canvasapi.UpdateEdge(id, kind, autoLinked, confidence))
}

func (s *CanvasService) DeleteEdge(id string) error {
	return canvasapi.DeleteEdge(id)
}
