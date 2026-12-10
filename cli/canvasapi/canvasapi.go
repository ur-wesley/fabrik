// Package canvasapi is the PUBLIC façade over the global thinking-canvas
// sidecar (spec .fabrik/specs/canvas-global-sidecar.md v3 FINAL).
//
// cli/internal/* cannot be imported from the gui module (Go internal
// rule), so this package re-exports the canvas types and wraps every store
// call with a background context. gui imports ONLY this package via a
// `replace github.com/ur-wesley/fabrik/cli => ../cli` directive — all calls
// stay in-process; NOTHING here shells out to `fabrik canvas`.
//
// Storage honors FABRIK_CANVAS_DIR via store.CanvasDBPath (never in a repo).
// Long-lived hosts (Wails) call Init once to share a single connection
// (SetMaxOpenConns(1)); tests call ResetForTest + t.Setenv to point at temp
// dirs. Chat/ACP discovery lives in acp.go.
package canvasapi

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/flowtrigger"
)

// Public type aliases: identical JSON shapes to the store structs, usable in
// Wails bindings without importing internal packages.
type (
	Project        = canvasstore.Project
	Board          = canvasstore.Board
	Branch         = canvasstore.Branch
	Thought        = canvasstore.Thought
	ThoughtInput   = canvasstore.ThoughtInput
	Position       = canvasstore.Position
	Edge           = canvasstore.Edge
	DecisionRecord = canvasstore.DecisionRecord
	DecisionInput  = canvasstore.DecisionInput
	ACPSession     = canvasstore.ACPSession
	ChatMessage    = canvasstore.ChatMessage
)

// Thought kind / branch status / edge kind constants (mirrors).
const (
	ThoughtKindIdea      = canvasstore.ThoughtKindIdea
	ThoughtKindDecision  = canvasstore.ThoughtKindDecision
	ThoughtKindFeature   = canvasstore.ThoughtKindFeature
	ThoughtKindTodoDraft = canvasstore.ThoughtKindTodoDraft

	BranchStatusDraft     = canvasstore.BranchStatusDraft
	BranchStatusCandidate = canvasstore.BranchStatusCandidate
	BranchStatusPromoted  = canvasstore.BranchStatusPromoted
	BranchStatusArchived  = canvasstore.BranchStatusArchived

	EdgeKindLeadsTo    = canvasstore.EdgeKindLeadsTo
	EdgeKindBranchOf   = canvasstore.EdgeKindBranchOf
	EdgeKindImplements = canvasstore.EdgeKindImplements
	EdgeKindRelates    = canvasstore.EdgeKindRelates
	EdgeKindBlocks     = canvasstore.EdgeKindBlocks

	ACPProviderOpenCode    = canvasstore.ACPProviderOpenCode
	ACPProviderCursor      = canvasstore.ACPProviderCursor
	ACPProviderAntigravity = canvasstore.ACPProviderAntigravity
	ACPProviderClaude      = canvasstore.ACPProviderClaude
	ACPProviderACP         = canvasstore.ACPProviderACP
)

// Init enables the single-connection shared pool for long-lived hosts
// (Wails). Call once at startup.
func Init() {
	canvasstore.EnableSharedPool(true)
}

// ResetForTest drops the shared handle so tests can re-point FABRIK_CANVAS_DIR.
func ResetForTest() {
	defaultActiveTurns.reset()
	clearModelCache()
	canvasstore.ResetSharedPoolForTest()
	// Wave 4 host hooks are process-wide: clear them so one test's host
	// wiring never leaks into the next test's headless fallback.
	SetHostTokenMinter(nil)
	SetControlPlaneHooks(nil, nil)
	SetPromptBridge(DefaultPromptBridge())
}

// DBPath returns the global canvas.db path (FABRIK_CANVAS_DIR override).
func DBPath() (string, error) {
	return canvasstore.DBPath()
}

// background returns the context for store calls (Wails methods are sync).
func background() context.Context {
	return context.Background()
}

// nonNilContext normalizes a nil context from a binding-layer caller to the
// package background context, so every context-aware entry point can derive its
// own deadline from it.
func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return background()
	}
	return ctx
}

// ---------------------------------------------------------------------------
// Projects
// ---------------------------------------------------------------------------

// CreateProject inserts a canvas project; empty repoPath => virtual (NULL).
func CreateProject(title, repoPath string) (Project, error) {
	return canvasstore.CreateProject(background(), title, repoPath)
}

// GetProject fetches a project by id.
func GetProject(id string) (Project, error) {
	return canvasstore.GetProject(background(), id)
}

// GetChangeSet fetches a home change set by id.
func GetChangeSet(id string) (homeapi.ChangeSet, error) {
	return homeapi.GetChangeSet(id)
}

// ListProjects returns all projects ordered by last_opened_at DESC.
func ListProjects() ([]Project, error) {
	return listProjects(background())
}

// listProjects is the context-aware form for callers that already hold a ctx.
func listProjects(ctx context.Context) ([]Project, error) {
	return canvasstore.ListProjects(ctx)
}

// MostRecentProject returns the most recently opened project, if any.
func MostRecentProject() (*Project, error) {
	return canvasstore.MostRecentProject(background())
}

// TouchProject bumps last_opened_at to now.
func TouchProject(id string) (Project, error) {
	return canvasstore.TouchProject(background(), id)
}

// RenameProject updates the project title.
func RenameProject(id, title string) (Project, error) {
	return canvasstore.RenameProject(background(), id, title)
}

// LinkRepo validates repoPath is an existing dir and stores it (absolute).
func LinkRepo(id, repoPath string) (Project, error) {
	return canvasstore.LinkRepo(background(), id, repoPath)
}

// UnlinkRepo clears repo_path (NULL = virtual project).
func UnlinkRepo(id string) (Project, error) {
	return canvasstore.UnlinkRepo(background(), id)
}

// DeleteProject removes a project (boards/thoughts cascade via FK).
func DeleteProject(id string) error {
	return canvasstore.DeleteProject(background(), id)
}

// IsVirtual reports whether a project has no linked repo.
func IsVirtual(p Project) bool {
	return canvasstore.IsVirtual(p)
}

// ---------------------------------------------------------------------------
// Boards
// ---------------------------------------------------------------------------

// CreateBoard inserts a board under an existing project.
func CreateBoard(projectID, title string) (Board, error) {
	return canvasstore.CreateBoard(background(), projectID, title)
}

// GetBoard fetches a board by id.
func GetBoard(id string) (Board, error) {
	return canvasstore.GetBoard(background(), id)
}

// ListBoards returns all boards of a project ordered by creation time.
func ListBoards(projectID string) ([]Board, error) {
	return listBoards(background(), projectID)
}

// listBoards is the context-aware form for callers that already hold a ctx.
func listBoards(ctx context.Context, projectID string) ([]Board, error) {
	return canvasstore.ListBoards(ctx, projectID)
}

// RenameBoard updates a board title (and bumps updated_at).
func RenameBoard(id, title string) (Board, error) {
	return canvasstore.RenameBoard(background(), id, title)
}

// TouchBoard bumps updated_at to now.
func TouchBoard(id string) (Board, error) {
	return canvasstore.TouchBoard(background(), id)
}

// DeleteBoard closes open linked issues on the board's thoughts, then removes
// the board (thoughts/edges cascade via FK).
func DeleteBoard(id string) error {
	ctx := background()
	if thoughts, err := canvasstore.ListThoughts(ctx, id); err == nil && len(thoughts) > 0 {
		targetSet := make(map[string]bool, len(thoughts))
		for _, th := range thoughts {
			targetSet[th.ID] = true
		}
		closeLinkedThoughtIssues(ctx, id, thoughts, targetSet, "Board deleted from canvas", "canvas-delete")
	}
	return canvasstore.DeleteBoard(ctx, id)
}

// ---------------------------------------------------------------------------
// Branches
// ---------------------------------------------------------------------------

// CreateBranch inserts a branch on a board. Empty parent => root; empty
// status => draft.
func CreateBranch(boardID, name, parentBranchID, status string) (Branch, error) {
	return canvasstore.CreateBranch(background(), boardID, name, parentBranchID, status)
}

// GetBranch fetches a branch by id.
func GetBranch(id string) (Branch, error) {
	return canvasstore.GetBranch(background(), id)
}

// ListBranches returns all branches of a board ordered by creation time.
func ListBranches(boardID string) ([]Branch, error) {
	return canvasstore.ListBranches(background(), boardID)
}

// UpdateBranch sets name, status and commit rationale (all validated).
func UpdateBranch(id, name, status, commitRationale string) (Branch, error) {
	return canvasstore.UpdateBranch(background(), id, name, status, commitRationale)
}

// SetBranchStatus updates only the branch status.
func SetBranchStatus(id, status string) (Branch, error) {
	return canvasstore.SetBranchStatus(background(), id, status)
}

// DeleteBranch removes a branch (thoughts keep board, branch_id SET NULL).
func DeleteBranch(id string) error {
	return canvasstore.DeleteBranch(background(), id)
}

// ---------------------------------------------------------------------------
// Thoughts
// ---------------------------------------------------------------------------

// CreateThought inserts a thought. Kind is validated (open|active|done
// rejected — those belong to issues).
func CreateThought(boardID string, in ThoughtInput) (Thought, error) {
	th, err := canvasstore.CreateThought(background(), boardID, in)
	if err == nil {
		CanvasPublishFabrikEvent(flowtrigger.FabrikEvent{
			Name:      "canvas.thought_created",
			BoardID:   boardID,
			ThoughtID: th.ID,
			Payload:   map[string]any{"kind": th.Kind, "title": th.Title},
		})
	}
	return th, err
}

// GetThought fetches a thought by id.
func GetThought(id string) (Thought, error) {
	return canvasstore.GetThought(background(), id)
}

// ListThoughts returns all thoughts of a board ordered by creation time.
func ListThoughts(boardID string) ([]Thought, error) {
	return canvasstore.ListThoughts(background(), boardID)
}

// ListThoughtsByBranch returns thoughts of one branch on a board.
func ListThoughtsByBranch(boardID, branchID string) ([]Thought, error) {
	return canvasstore.ListThoughtsByBranch(background(), boardID, branchID)
}

// UpdateThought rewrites content fields (title/body/kind/branch/file_refs/meta).
// Position moves never go through here — use SetPosition.
func UpdateThought(id string, in ThoughtInput) (Thought, error) {
	return canvasstore.UpdateThought(background(), id, in)
}

// MoveThoughtToBranch reassigns (or clears with empty branchID) a thought's branch.
func MoveThoughtToBranch(id, branchID string) (Thought, error) {
	return canvasstore.MoveThoughtToBranch(background(), id, branchID)
}

// MoveThoughtsToBoard moves a cluster of thoughts onto another board in one
// transaction (layout follows, crossing edges drop, branch_id clears).
func MoveThoughtsToBoard(ids []string, destBoardID string) ([]Thought, error) {
	return canvasstore.MoveThoughtsToBoard(background(), ids, destBoardID)
}

// LinkThoughtIssue records the promoted issue (written only by the P01
// promote wizard; thoughts never own open|active|done status themselves).
func LinkThoughtIssue(id, issueID, issueRepo string) (Thought, error) {
	return canvasstore.LinkThoughtIssue(background(), id, issueID, issueRepo)
}

// DeleteThought closes open linked issues on the thought and its jobs, then
// removes the thought (layout/decisions/edges cascade via FK).
func DeleteThought(id string) error {
	ctx := background()
	if th, err := canvasstore.GetThought(ctx, id); err == nil {
		closeThoughtIssues(ctx, th, "Removed from canvas", "canvas-delete")
	}
	return canvasstore.DeleteThought(ctx, id)
}

// ---------------------------------------------------------------------------
// Layout (positions live apart from thought content)
// ---------------------------------------------------------------------------

// SetPosition upserts a thought's viewport coordinate.
func SetPosition(thoughtID string, x, y float64) (Position, error) {
	return canvasstore.SetPosition(background(), thoughtID, x, y)
}

// SetPositions upserts multiple thought viewport coordinates in one transaction.
func SetPositions(positions []Position) ([]Position, error) {
	return canvasstore.SetPositions(background(), positions)
}

// GetPosition fetches a thought's coordinate.
func GetPosition(thoughtID string) (Position, error) {
	return canvasstore.GetPosition(background(), thoughtID)
}

// ListLayout returns all positions of a board's thoughts.
func ListLayout(boardID string) ([]Position, error) {
	return canvasstore.ListLayout(background(), boardID)
}

// DeletePosition removes a thought's layout row (thought itself untouched).
func DeletePosition(thoughtID string) error {
	return canvasstore.DeletePosition(background(), thoughtID)
}

// ---------------------------------------------------------------------------
// Edges
// ---------------------------------------------------------------------------

// CreateEdge links two thoughts on the same board (self-loops and
// cross-board endpoints rejected).
func CreateEdge(boardID, fromID, toID, kind string, autoLinked bool, confidence float64) (Edge, error) {
	return canvasstore.CreateEdge(background(), boardID, fromID, toID, kind, autoLinked, confidence)
}

// GetEdge fetches an edge by id.
func GetEdge(id string) (Edge, error) {
	return canvasstore.GetEdge(background(), id)
}

// ListEdges returns all edges of a board ordered by creation time.
func ListEdges(boardID string) ([]Edge, error) {
	return canvasstore.ListEdges(background(), boardID)
}

// ListEdgesForThought returns edges touching a thought (either direction).
func ListEdgesForThought(thoughtID string) ([]Edge, error) {
	return canvasstore.ListEdgesForThought(background(), thoughtID)
}

// UpdateEdge rewrites kind/flags of an existing edge.
func UpdateEdge(id, kind string, autoLinked bool, confidence float64) (Edge, error) {
	return canvasstore.UpdateEdge(background(), id, kind, autoLinked, confidence)
}

// DeleteEdge removes an edge.
func DeleteEdge(id string) error {
	return canvasstore.DeleteEdge(background(), id)
}

// ---------------------------------------------------------------------------
// Decisions
// ---------------------------------------------------------------------------

// UpsertDecision creates or replaces the decision record for a thought.
func UpsertDecision(thoughtID string, in DecisionInput) (DecisionRecord, error) {
	return canvasstore.UpsertDecision(background(), thoughtID, in)
}

// GetDecision fetches the decision record for a thought.
func GetDecision(thoughtID string) (DecisionRecord, error) {
	return canvasstore.GetDecision(background(), thoughtID)
}

// DeleteDecision removes the decision record (thought itself untouched).
func DeleteDecision(thoughtID string) error {
	return canvasstore.DeleteDecision(background(), thoughtID)
}
