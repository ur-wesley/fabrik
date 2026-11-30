package canvasstore

import (
	"context"
	"fmt"
	"strings"
)

// CollectSubtreeThoughtIDs returns rootID followed by all downstream child
// thought IDs reachable over structural edges (excluding backward rollup and
// context edges). Traversal is BFS and cycle-safe.
func CollectSubtreeThoughtIDs(edges []Edge, rootID string) []string {
	rootID = strings.TrimSpace(rootID)
	if rootID == "" {
		return nil
	}
	adj := make(map[string][]string)
	for _, e := range edges {
		if e.Kind == EdgeKindRollup || e.Kind == EdgeKindContext {
			continue
		}
		adj[e.FromID] = append(adj[e.FromID], e.ToID)
	}
	seen := map[string]bool{rootID: true}
	order := []string{rootID}
	for head := 0; head < len(order); head++ {
		cur := order[head]
		for _, next := range adj[cur] {
			if next == "" || seen[next] {
				continue
			}
			seen[next] = true
			order = append(order, next)
		}
	}
	return order
}

// CollectPlanSubtreeIDs walks a plan from rootID for building and stage tracking:
// leads_to, branch_of and blocks edges forward (from -> to). An implements edge is
// followed forward only when its from node is NOT a task or todo-draft: a task's
// implements always points up to its parent, so from a task it is never followed
// (that would pull in the parent's other children). Legacy Task --implements-->
// Parent edges are followed in reverse (parent -> child) when the child is a task
// or todo-draft. relates, rollup and context edges are associations, not structure,
// and are skipped. Returns ids in BFS order starting with rootID; cycle-safe.
func CollectPlanSubtreeIDs(thoughts []Thought, edges []Edge, rootID string) []string {
	rootID = strings.TrimSpace(rootID)
	if rootID == "" {
		return nil
	}
	kindByID := make(map[string]string, len(thoughts))
	for _, th := range thoughts {
		kindByID[th.ID] = strings.ToLower(strings.TrimSpace(th.Kind))
	}
	adj := make(map[string][]string)
	for _, e := range edges {
		switch e.Kind {
		case EdgeKindLeadsTo, EdgeKindBranchOf, EdgeKindBlocks:
			adj[e.FromID] = append(adj[e.FromID], e.ToID)
		case EdgeKindImplements:
			k := kindByID[e.FromID]
			if k == ThoughtKindTask || k == ThoughtKindTodoDraft {
				adj[e.ToID] = append(adj[e.ToID], e.FromID)
			} else {
				adj[e.FromID] = append(adj[e.FromID], e.ToID)
			}
		}
	}
	seen := map[string]bool{rootID: true}
	order := []string{rootID}
	for head := 0; head < len(order); head++ {
		cur := order[head]
		for _, next := range adj[cur] {
			if next == "" || seen[next] {
				continue
			}
			seen[next] = true
			order = append(order, next)
		}
	}
	return order
}

// SetThoughtArchived marks a thought (and optionally its downstream subtree) as
// archived (archived_at = RFC3339 timestamp) or active (archived_at empty),
// returning all updated Thought records.
func SetThoughtArchived(ctx context.Context, id string, includeSubtree, archived bool) ([]Thought, error) {
	root, err := GetThought(ctx, id)
	if err != nil {
		return nil, err
	}
	ids := []string{root.ID}
	if includeSubtree {
		thoughts, listErr := ListThoughts(ctx, root.BoardID)
		if listErr != nil {
			return nil, listErr
		}
		edges, listErr := ListEdges(ctx, root.BoardID)
		if listErr != nil {
			return nil, listErr
		}
		ids = CollectPlanSubtreeIDs(thoughts, edges, root.ID)
	}

	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer rollbackQuiet(tx)

	ts := nowRFC3339()
	for _, tid := range ids {
		if archived {
			if _, err := tx.ExecContext(ctx, `
				UPDATE canvas_thoughts
				SET archived_at = COALESCE(NULLIF(archived_at, ''), ?),
				    updated_at  = ?
				WHERE id = ?`, ts, ts, tid); err != nil {
				return nil, fmt.Errorf("fabrik: archive thought %s: %w", tid, err)
			}
		} else {
			if _, err := tx.ExecContext(ctx, `
				UPDATE canvas_thoughts
				SET archived_at = '',
				    updated_at  = ?
				WHERE id = ?`, ts, tid); err != nil {
				return nil, fmt.Errorf("fabrik: restore thought %s: %w", tid, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	out := make([]Thought, 0, len(ids))
	for _, tid := range ids {
		th, err := GetThought(ctx, tid)
		if err != nil {
			return nil, err
		}
		out = append(out, th)
	}
	return out, nil
}
