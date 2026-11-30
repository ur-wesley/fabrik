package canvaspromote

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// MaterializeResult summarizes the repo-local issues created or reused when
// materializing a single canvas thought (and its child tasks, if any).
type MaterializeResult struct {
	ParentIssueID string         `json:"parent_issue_id"`
	ParentKind    string         `json:"parent_kind"`
	ParentTitle   string         `json:"parent_title"`
	ParentReused  bool           `json:"parent_reused"`
	Tasks         []PromotedTask `json:"tasks"`
}

func materializeTitle(th canvasstore.Thought) string {
	title := strings.TrimSpace(th.Title)
	if title == "" {
		return th.ID
	}
	return title
}

func isTaskChildKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case canvasstore.ThoughtKindTask, canvasstore.ThoughtKindTodoDraft, canvasstore.ThoughtKindBuild:
		return true
	default:
		return false
	}
}

func parentIssueKindFor(thoughtKind string) string {
	if isTaskChildKind(thoughtKind) {
		return "task"
	}
	return "feature"
}

// MaterializeThought converts a single canvas thought (and any outgoing child
// task/todo-draft thoughts for feature/spec/root nodes) into real Fabrik
// issues in the linked repository, writing thought.issue_id backlinks
// idempotently.
func MaterializeThought(ctx context.Context, boardID, thoughtID string) (MaterializeResult, error) {
	boardID = strings.TrimSpace(boardID)
	thoughtID = strings.TrimSpace(thoughtID)
	if boardID == "" {
		return MaterializeResult{}, fmt.Errorf("fabrik: board id is required")
	}
	if thoughtID == "" {
		return MaterializeResult{}, fmt.Errorf("fabrik: thought id is required")
	}

	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return MaterializeResult{}, err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return MaterializeResult{}, err
	}
	if err := canvasstore.RequireRepo(project); err != nil {
		return MaterializeResult{}, err
	}
	repo := strings.TrimSpace(*project.RepoPath)

	th, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return MaterializeResult{}, err
	}
	if th.BoardID != boardID {
		return MaterializeResult{}, fmt.Errorf("fabrik: thought %s belongs to another board", thoughtID)
	}
	if _, err := checkType1Gate(ctx, boardID); err != nil {
		return MaterializeResult{}, err
	}

	var childTasks []canvasstore.Thought
	if !isTaskChildKind(th.Kind) {
		thoughts, err := canvasstore.ListThoughts(ctx, boardID)
		if err != nil {
			return MaterializeResult{}, err
		}
		edges, err := canvasstore.ListEdges(ctx, boardID)
		if err != nil {
			return MaterializeResult{}, err
		}
		byID := make(map[string]canvasstore.Thought, len(thoughts))
		for _, item := range thoughts {
			byID[item.ID] = item
		}
		seenChild := make(map[string]bool)
		for _, edge := range edges {
			var childID string
			switch {
			case edge.FromID == th.ID:
				switch edge.Kind {
				case canvasstore.EdgeKindLeadsTo, canvasstore.EdgeKindImplements, canvasstore.EdgeKindBranchOf:
					childID = edge.ToID
				}
			case edge.ToID == th.ID && edge.Kind == canvasstore.EdgeKindImplements:
				// Tolerate legacy Task --implements--> Spec edges alongside canonical Spec -> Task.
				childID = edge.FromID
			}
			if childID == "" || seenChild[childID] {
				continue
			}
			if child, ok := byID[childID]; ok && isTaskChildKind(child.Kind) {
				seenChild[child.ID] = true
				childTasks = append(childTasks, child)
			}
		}
	}

	st, err := issuestore.Open(ctx, repo)
	if err != nil {
		return MaterializeResult{}, err
	}
	defer st.Close()

	parentKind := parentIssueKindFor(th.Kind)
	parentTitle := materializeTitle(th)
	parentID, parentReused, err := createOrReuseIssue(ctx, promoteIssueInput{
		st: st, repo: repo, kind: parentKind, title: parentTitle, body: th.Body, thoughtID: th.ID,
	})
	if err != nil {
		return MaterializeResult{}, err
	}

	res := MaterializeResult{
		ParentIssueID: parentID,
		ParentKind:    parentKind,
		ParentTitle:   parentTitle,
		ParentReused:  parentReused,
		Tasks:         []PromotedTask{},
	}

	seenBlocks := map[string]string{}
	for _, child := range childTasks {
		childTitle := materializeTitle(child)
		cID, cReused, err := createOrReuseIssue(ctx, promoteIssueInput{
			st: st, repo: repo, kind: "task", title: childTitle, body: child.Body, thoughtID: child.ID,
		})
		if err != nil {
			return MaterializeResult{}, err
		}
		if err := addBlocksEdge(ctx, st, seenBlocks, cID, parentID); err != nil {
			return MaterializeResult{}, err
		}
		res.Tasks = append(res.Tasks, PromotedTask{
			Title:   childTitle,
			IssueID: cID,
			Reused:  cReused,
		})
	}
	return res, nil
}
