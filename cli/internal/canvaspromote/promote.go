// Package canvaspromote implements the P01 promote-to-tickets wizard for the
// global thinking-canvas sidecar (spec canvas-global-sidecar.md, section 7).
//
// Promote materializes one winning branch as a strict Epic -> Features ->
// Tasks issue tree in the repo-local issue store: the Epic (kind=epic) sits
// on top, each Feature (kind=feature) carries AT MOST ONE blocks edge
// (blocked-by the Epic), and each Task (kind=task) carries AT MOST ONE
// blocks edge (blocked-by its parent Feature). Any extra cross-link is a
// relates edge only - a second transitive blocks edge would deadlock the
// ready computation (f-baf435c0), so the in-memory DAG guard refuses to add
// one.
package canvaspromote

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// TaskSpec is one leaf task under a feature. ThoughtID is optional but
// strongly recommended: it drives the thought.issue_id backlink and makes
// retries idempotent (already-linked thoughts are skipped).
type TaskSpec struct {
	Title     string `json:"title"`
	Body      string `json:"body,omitempty"`
	ThoughtID string `json:"thought_id,omitempty"`
}

// FeatureSpec is one feature under the epic with its leaf tasks.
type FeatureSpec struct {
	Title     string     `json:"title"`
	Body      string     `json:"body,omitempty"`
	ThoughtID string     `json:"thought_id,omitempty"`
	Tasks     []TaskSpec `json:"tasks"`
}

// PromoteSpec is the full Epic -> Features -> Tasks tree.
type PromoteSpec struct {
	EpicTitle         string         `json:"epic_title"`
	EpicBody          string         `json:"epic_body,omitempty"`
	EpicThoughtID     string         `json:"epic_thought_id,omitempty"`
	DisagreeAndCommit string         `json:"disagree_and_commit,omitempty"`
	Features          []FeatureSpec  `json:"features"`
	DryRun            bool           `json:"dry_run,omitempty"`
}

// PromotedTask is a materialized leaf task.
type PromotedTask struct {
	Title   string `json:"title"`
	IssueID string `json:"issue_id"`
	Reused  bool   `json:"reused"`
}

// PromotedFeature is a materialized feature with its leaf tasks.
type PromotedFeature struct {
	Title   string         `json:"title"`
	IssueID string         `json:"issue_id"`
	Tasks   []PromotedTask `json:"tasks"`
	Reused  bool           `json:"reused"`
}

// PromoteResult is the committed (or dry-run planned) issue tree.
type PromoteResult struct {
	EpicIssueID   string            `json:"epic_issue_id"`
	EpicTitle     string            `json:"epic_title"`
	Features      []PromotedFeature `json:"features"`
	PlannedBlocks int               `json:"planned_blocks"`
	EpicReused    bool              `json:"epic_reused"`
	DryRun        bool              `json:"dry_run"`
}

type promoteIssueInput struct {
	st        *issuestore.Store
	repo      string
	kind      string
	title     string
	body      string
	thoughtID string
}

// PromoteBranch materializes the winner branch as an Epic -> Features ->
// Tasks issue tree. See package doc for guards, ordering, and idempotency.
func PromoteBranch(ctx context.Context, boardID, winnerBranchID string, spec PromoteSpec) (PromoteResult, error) {
	repo, disagreeFallback, blocksPlan, err := preparePromoteBranch(
		ctx, strings.TrimSpace(boardID), strings.TrimSpace(winnerBranchID), spec)
	if err != nil {
		return PromoteResult{}, err
	}
	if spec.DryRun {
		return buildDryRunPromote(spec, len(blocksPlan)), nil
	}
	st, err := issuestore.Open(ctx, repo)
	if err != nil {
		return PromoteResult{}, err
	}
	defer closeQuiet(st)

	res, err := materializePromoteTree(ctx, st, repo, spec, len(blocksPlan))
	if err != nil {
		return PromoteResult{}, err
	}
	disagree := strings.TrimSpace(spec.DisagreeAndCommit)
	if disagree == "" {
		disagree = disagreeFallback
	}
	if err := settleBranches(ctx, strings.TrimSpace(boardID), strings.TrimSpace(winnerBranchID), disagree); err != nil {
		return PromoteResult{}, err
	}
	return res, nil
}

func buildDryRunPromote(spec PromoteSpec, plannedBlocks int) PromoteResult {
	res := PromoteResult{EpicTitle: strings.TrimSpace(spec.EpicTitle), DryRun: true, PlannedBlocks: plannedBlocks}
	for _, f := range spec.Features {
		pf := PromotedFeature{Title: strings.TrimSpace(f.Title)}
		for _, t := range f.Tasks {
			pf.Tasks = append(pf.Tasks, PromotedTask{Title: strings.TrimSpace(t.Title)})
		}
		res.Features = append(res.Features, pf)
	}
	return res
}

func materializePromoteTree(
	ctx context.Context,
	st *issuestore.Store,
	repo string,
	spec PromoteSpec,
	plannedBlocks int,
) (PromoteResult, error) {
	epicID, epicReused, err := createOrReuseIssue(ctx, promoteIssueInput{
		st: st, repo: repo, kind: "epic", title: strings.TrimSpace(spec.EpicTitle),
		body: spec.EpicBody, thoughtID: strings.TrimSpace(spec.EpicThoughtID),
	})
	if err != nil {
		return PromoteResult{}, err
	}
	res := PromoteResult{
		EpicIssueID: epicID, EpicTitle: strings.TrimSpace(spec.EpicTitle),
		EpicReused: epicReused, PlannedBlocks: plannedBlocks,
	}
	seenBlocks := map[string]string{}

	for _, f := range spec.Features {
		fID, fReused, err := createOrReuseIssue(ctx, promoteIssueInput{
			st: st, repo: repo, kind: "feature", title: strings.TrimSpace(f.Title),
			body: f.Body, thoughtID: strings.TrimSpace(f.ThoughtID),
		})
		if err != nil {
			return PromoteResult{}, err
		}
		if err := addBlocksEdge(ctx, st, seenBlocks, fID, epicID); err != nil {
			return PromoteResult{}, err
		}
		pf := PromotedFeature{
			Title: strings.TrimSpace(f.Title), IssueID: fID, Reused: fReused,
		}
		for _, t := range f.Tasks {
			tID, tReused, err := createOrReuseIssue(ctx, promoteIssueInput{
				st: st, repo: repo, kind: "task", title: strings.TrimSpace(t.Title),
				body: t.Body, thoughtID: strings.TrimSpace(t.ThoughtID),
			})
			if err != nil {
				return PromoteResult{}, err
			}
			if err := addBlocksEdge(ctx, st, seenBlocks, tID, fID); err != nil {
				return PromoteResult{}, err
			}
			pf.Tasks = append(pf.Tasks, PromotedTask{
				Title: strings.TrimSpace(t.Title), IssueID: tID, Reused: tReused,
			})
		}
		res.Features = append(res.Features, pf)
	}
	return res, nil
}

// createOrReuseIssue creates a repo-local issue unless the thought is already
// linked, then writes back thought.issue_id + issue_repo LAST.
func createOrReuseIssue(ctx context.Context, in promoteIssueInput) (string, bool, error) {
	thoughtID := strings.TrimSpace(in.thoughtID)
	if thoughtID != "" {
		th, err := canvasstore.GetThought(ctx, thoughtID)
		if err != nil {
			return "", false, err
		}
		if th.IssueID != nil && strings.TrimSpace(*th.IssueID) != "" {
			return strings.TrimSpace(*th.IssueID), true, nil
		}
	}
	iss, err := in.st.Create(ctx, issuestore.CreateInput{
		Title: in.title, Body: in.body, Kind: in.kind,
	})
	if err != nil {
		return "", false, err
	}
	if thoughtID != "" {
		if _, err := canvasstore.LinkThoughtIssue(ctx, thoughtID, iss.ID, in.repo); err != nil {
			return "", false, err
		}
	}
	return iss.ID, false, nil
}

func addBlocksEdge(
	ctx context.Context,
	st *issuestore.Store,
	seen map[string]string,
	blockedID, blockerID string,
) error {
	if strings.TrimSpace(blockedID) == "" || strings.TrimSpace(blockerID) == "" {
		return fmt.Errorf("fabrik: blocks edge needs both ends")
	}
	if blockedID == blockerID {
		return fmt.Errorf("fabrik: blocks edge would link an issue to itself")
	}
	if prev, ok := seen[blockedID]; ok {
		if prev == blockerID {
			return nil
		}
		return fmt.Errorf(
			"fabrik: issue %s already blocked by %s; relates only for cross-links (refusing second blocks edge to %s)",
			blockedID, prev, blockerID)
	}
	seen[blockedID] = blockerID
	_, err := st.Dep(ctx, blockedID, blockerID, "blocks")
	return err
}

func settleBranches(ctx context.Context, boardID, winnerBranchID, disagree string) error {
	branches, err := canvasstore.ListBranches(ctx, boardID)
	if err != nil {
		return err
	}
	for _, br := range branches {
		if br.ID == winnerBranchID {
			if br.Status != canvasstore.BranchStatusPromoted {
				_, err := canvasstore.UpdateBranch(
					ctx, br.ID, br.Name, canvasstore.BranchStatusPromoted, br.CommitRationale)
				if err != nil {
					return err
				}
			}
			continue
		}
		if br.Status != canvasstore.BranchStatusArchived {
			if _, err := canvasstore.UpdateBranch(ctx, br.ID, br.Name, canvasstore.BranchStatusArchived, disagree); err != nil {
				return err
			}
		} else if strings.TrimSpace(disagree) != "" && strings.TrimSpace(br.CommitRationale) == "" {
			if _, err := canvasstore.UpdateBranch(ctx, br.ID, br.Name, canvasstore.BranchStatusArchived, disagree); err != nil {
				return err
			}
		}
	}
	return nil
}
