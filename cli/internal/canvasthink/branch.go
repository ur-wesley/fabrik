package canvasthink

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Branch T02 think ops (spec canvas-global-sidecar.md, section 3).
//
// CreateBranch / CompareBranches / MergeBranch are LOCAL-ONLY: they read and
// write the canvas DB (canvas_branches, canvas_thoughts, canvas_layout,
// canvas_edges) and NEVER touch issues. This file must never import
// issuestore; only the P01 promote wizard materializes real tickets, and only
// a D02 commit writes decision memory.
//
// Offset applied to copied layout positions so merged thoughts land beside
// their originals instead of exactly on top of them.
const (
	mergeCopyDX = 40.0
	mergeCopyDY = 40.0
)

// ThoughtPair is one content-identical thought present on both compared
// branches: A lives on BranchA, B lives on BranchB.
type ThoughtPair struct {
	A canvasstore.Thought `json:"a"`
	B canvasstore.Thought `json:"b"`
}

// BranchDiff is the content diff of two branches on the same board.
// Thoughts carry no cross-branch identity (each row belongs to exactly one
// branch), so sameness is by content fingerprint: kind + normalized title +
// trimmed body. Added holds thoughts only on BranchB, Removed thoughts only
// on BranchA, Same holds paired thoughts present on both.
type BranchDiff struct {
	BoardID string                `json:"board_id"`
	BranchA canvasstore.Branch    `json:"branch_a"`
	BranchB canvasstore.Branch    `json:"branch_b"`
	Added   []canvasstore.Thought `json:"added"`
	Removed []canvasstore.Thought `json:"removed"`
	Same    []ThoughtPair         `json:"same"`
}

// MergeResult reports a branch merge: Winner keeps its status and gains one
// faithful copy per loser-only thought; Loser is archived (never deleted) and
// carries the rationale; Links are copy->original relates edges preserving
// provenance. Copies never inherit issue linkage (fresh rows have NULL
// issue_id); only P01 links thoughts to tickets.
type MergeResult struct {
	Winner canvasstore.Branch    `json:"winner"`
	Loser  canvasstore.Branch    `json:"loser"`
	Copied []canvasstore.Thought `json:"copied"`
	Links  []canvasstore.Edge    `json:"links"`
}

// thoughtFingerprint keys diff/merge sameness: kind (already normalized by
// the store) + lowercased trimmed title + trimmed body. Layout, file refs,
// meta annotations and issue links are intentionally excluded so cosmetic
// moves never count as divergence.
func thoughtFingerprint(t canvasstore.Thought) string {
	return t.Kind + "\x00" + strings.ToLower(strings.TrimSpace(t.Title)) + "\x00" + strings.TrimSpace(t.Body)
}

// loadBranchPair fetches two branches and rejects cross-board pairs. Boards
// are the unit of isolation: thoughts and edges never cross them.
func loadBranchPair(ctx context.Context, branchAID, branchBID string) (canvasstore.Branch, canvasstore.Branch, error) {
	aID := strings.TrimSpace(branchAID)
	bID := strings.TrimSpace(branchBID)
	if aID == "" || bID == "" {
		return canvasstore.Branch{}, canvasstore.Branch{}, fmt.Errorf("fabrik: branch ids are required")
	}
	a, err := canvasstore.GetBranch(ctx, aID)
	if err != nil {
		return canvasstore.Branch{}, canvasstore.Branch{}, err
	}
	b, err := canvasstore.GetBranch(ctx, bID)
	if err != nil {
		return canvasstore.Branch{}, canvasstore.Branch{}, err
	}
	if a.BoardID != b.BoardID {
		return canvasstore.Branch{}, canvasstore.Branch{}, fmt.Errorf(
			"fabrik: branches %s and %s belong to different boards", a.ID, b.ID)
	}
	return a, b, nil
}

// CreateBranch opens a new draft branch on a board. parentBranchID empty
// creates a root branch (e.g. "main"); otherwise the parent must live on the
// same board and is recorded as ParentBranchID so lineage survives compares
// and merges. New branches always start as draft; promote the winner via the
// P01 wizard, which is the only path that touches issues.
func CreateBranch(ctx context.Context, boardID, parentBranchID, name string) (canvasstore.Branch, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return canvasstore.Branch{}, fmt.Errorf("fabrik: board id is required")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return canvasstore.Branch{}, fmt.Errorf("fabrik: branch name is required")
	}
	return canvasstore.CreateBranch(ctx, boardID, name, strings.TrimSpace(parentBranchID), canvasstore.BranchStatusDraft)
}

// CompareBranches diffs two branches of the same board WITHOUT writing
// anything: no thoughts, no layout, no edges, never issues. Added holds
// thoughts only on branchB, Removed thoughts only on branchA, Same pairs
// content-identical thoughts across both (duplicates pair up in creation
// order; surpluses land in Added/Removed).
func CompareBranches(ctx context.Context, branchAID, branchBID string) (BranchDiff, error) {
	a, b, err := loadBranchPair(ctx, branchAID, branchBID)
	if err != nil {
		return BranchDiff{}, err
	}
	if a.ID == b.ID {
		return BranchDiff{}, fmt.Errorf("fabrik: cannot compare branch %s with itself", a.ID)
	}
	aThoughts, err := canvasstore.ListThoughtsByBranch(ctx, a.BoardID, a.ID)
	if err != nil {
		return BranchDiff{}, err
	}
	bThoughts, err := canvasstore.ListThoughtsByBranch(ctx, b.BoardID, b.ID)
	if err != nil {
		return BranchDiff{}, err
	}

	pending := map[string][]canvasstore.Thought{}
	for _, t := range aThoughts {
		fp := thoughtFingerprint(t)
		pending[fp] = append(pending[fp], t)
	}
	diff := BranchDiff{
		BoardID: a.BoardID,
		BranchA: a,
		BranchB: b,
		Added:   []canvasstore.Thought{},
		Removed: []canvasstore.Thought{},
		Same:    []ThoughtPair{},
	}
	matched := map[string]bool{}
	for _, t := range bThoughts {
		fp := thoughtFingerprint(t)
		if q := pending[fp]; len(q) > 0 {
			diff.Same = append(diff.Same, ThoughtPair{A: q[0], B: t})
			matched[q[0].ID] = true
			if len(q) == 1 {
				delete(pending, fp)
			} else {
				pending[fp] = q[1:]
			}
		} else {
			diff.Added = append(diff.Added, t)
		}
	}
	for _, t := range aThoughts {
		if !matched[t.ID] {
			diff.Removed = append(diff.Removed, t)
		}
	}
	return diff, nil
}

// MergeBranch folds the loser branch into the winner (same board only).
// Every loser-only thought (by content fingerprint) is copied faithfully onto
// the winner — same kind/title/body/file-refs/meta, new id — with its layout
// position carried over at a small offset and a copy->original relates edge
// recording provenance. Thoughts already present on the winner are skipped,
// never duplicated. The loser is then archived (never deleted) with the
// rationale so its ParentBranchID lineage and rejected-alternative history
// stay queryable; the winner's own status and rationale are untouched.
// Copies never inherit issue linkage. Only P01 promotes and links tickets.
func MergeBranch(ctx context.Context, winnerID, loserID, rationale string) (MergeResult, error) {
	winner, loser, err := loadBranchPair(ctx, winnerID, loserID)
	if err != nil {
		return MergeResult{}, err
	}
	if winner.ID == loser.ID {
		return MergeResult{}, fmt.Errorf("fabrik: cannot merge branch %s into itself", winner.ID)
	}
	rationale = strings.TrimSpace(rationale)
	if rationale == "" {
		return MergeResult{}, fmt.Errorf("fabrik: merge rationale is required")
	}
	if loser.Status == canvasstore.BranchStatusArchived {
		return MergeResult{}, fmt.Errorf("fabrik: branch %s is already archived", loser.ID)
	}
	if winner.Status == canvasstore.BranchStatusArchived {
		return MergeResult{}, fmt.Errorf("fabrik: cannot merge into archived branch %s", winner.ID)
	}

	winnerThoughts, err := canvasstore.ListThoughtsByBranch(ctx, winner.BoardID, winner.ID)
	if err != nil {
		return MergeResult{}, err
	}
	loserThoughts, err := canvasstore.ListThoughtsByBranch(ctx, loser.BoardID, loser.ID)
	if err != nil {
		return MergeResult{}, err
	}
	available := map[string]int{}
	for _, t := range winnerThoughts {
		available[thoughtFingerprint(t)]++
	}

	res := MergeResult{
		Winner: winner,
		Loser:  loser,
		Copied: []canvasstore.Thought{},
		Links:  []canvasstore.Edge{},
	}
	for _, orig := range loserThoughts {
		fp := thoughtFingerprint(orig)
		if available[fp] > 0 {
			available[fp]--
			continue
		}
		dup, derr := canvasstore.CreateThought(ctx, winner.BoardID, canvasstore.ThoughtInput{
			BranchID:     winner.ID,
			Kind:         orig.Kind,
			Title:        orig.Title,
			Body:         orig.Body,
			FileRefsJSON: orig.FileRefsJSON,
			MetaJSON:     orig.MetaJSON,
		})
		if derr != nil {
			return MergeResult{}, derr
		}
		if pos, perr := canvasstore.GetPosition(ctx, orig.ID); perr == nil {
			if _, serr := canvasstore.SetPosition(ctx, dup.ID, pos.X+mergeCopyDX, pos.Y+mergeCopyDY); serr != nil {
				return MergeResult{}, serr
			}
		}
		link, lerr := canvasstore.CreateEdge(ctx, winner.BoardID, dup.ID, orig.ID, canvasstore.EdgeKindRelates, false, 1.0)
		if lerr != nil {
			return MergeResult{}, lerr
		}
		res.Copied = append(res.Copied, dup)
		res.Links = append(res.Links, link)
	}

	archived, err := canvasstore.UpdateBranch(ctx, loser.ID, loser.Name, canvasstore.BranchStatusArchived, rationale)
	if err != nil {
		return MergeResult{}, err
	}
	res.Loser = archived
	fresh, err := canvasstore.GetBranch(ctx, winner.ID)
	if err != nil {
		return MergeResult{}, err
	}
	res.Winner = fresh
	return res, nil
}
