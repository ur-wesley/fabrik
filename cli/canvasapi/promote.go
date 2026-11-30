// Promote façade for the P01 Epic -> Features -> Tasks wizard (spec
// canvas-global-sidecar.md v3 FINAL, section 7 + 8.3 promote subroute).
//
// PromoteBranch is the ONLY writer of real issues from the canvas sidecar:
// every other canvas op stays local to canvas.db. The GUI drives a DryRun
// plan first (PromotePlan) and commits explicitly (PromoteRun); gui
// binds both through FabrikService.CanvasPromote*. Virtual projects are
// refused by canvaspromote before any graph or issue touch (link-first
// remedy naming the project id).
package canvasapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvaspromote"
)

// Public type aliases: identical JSON shapes to the canvaspromote structs,
// usable in Wails bindings without importing internal packages.
type (
	PromoteTaskSpec    = canvaspromote.TaskSpec
	PromoteFeatureSpec = canvaspromote.FeatureSpec
	PromoteSpec        = canvaspromote.PromoteSpec
	PromotedTask       = canvaspromote.PromotedTask
	PromotedFeature    = canvaspromote.PromotedFeature
	PromoteResult      = canvaspromote.PromoteResult
	MaterializeResult  = canvaspromote.MaterializeResult
)

// PromotePlan previews the Epic -> Features -> Tasks tree (DryRun forced:
// writes nothing, returns PlannedBlocks plus the per-feature/task titles).
// specJSON carries the PromoteSpec JSON (epic_title, features with
// thought_id backlinks, disagree_and_commit); any dry_run flag in the
// payload is ignored and forced true.
func PromotePlan(boardID, winnerBranchID, specJSON string) (PromoteResult, error) {
	return promoteWith(boardID, winnerBranchID, specJSON, true)
}

// PromoteRun commits the Epic -> Features -> Tasks tree: creates real
// issues in the target repo (top-down, at most ONE blocks edge per issue),
// writes back thought.issue_id / issue_repo LAST, and settles branches
// (winner promoted, losers archived with disagree-and-commit). Already
// linked thoughts are SKIPPED and reused (idempotent re-run). The spec
// payload's dry_run flag is ignored and forced false.
func PromoteRun(boardID, winnerBranchID, specJSON string) (PromoteResult, error) {
	return promoteWith(boardID, winnerBranchID, specJSON, false)
}

func promoteWith(boardID, winnerBranchID, specJSON string, dryRun bool) (PromoteResult, error) {
	var spec canvaspromote.PromoteSpec
	if err := json.Unmarshal([]byte(specJSON), &spec); err != nil {
		return PromoteResult{}, fmt.Errorf("fabrik: invalid promote spec JSON: %w", err)
	}
	spec.DryRun = dryRun
	res, err := canvaspromote.PromoteBranch(background(),
		strings.TrimSpace(boardID), strings.TrimSpace(winnerBranchID), spec)
	if err != nil {
		return PromoteResult{}, err
	}
	if res.Features == nil {
		res.Features = []canvaspromote.PromotedFeature{}
	}
	for i := range res.Features {
		if res.Features[i].Tasks == nil {
			res.Features[i].Tasks = []canvaspromote.PromotedTask{}
		}
	}
	return res, nil
}

// MaterializeThought materializes a single thought (and any linked child task
// thoughts for feature/spec/root nodes) as real Fabrik issues in the linked
// repository, writing thought.issue_id backlinks idempotently.
func MaterializeThought(boardID, thoughtID string) (MaterializeResult, error) {
	res, err := canvaspromote.MaterializeThought(background(),
		strings.TrimSpace(boardID), strings.TrimSpace(thoughtID))
	if err != nil {
		return MaterializeResult{}, err
	}
	if res.Tasks == nil {
		res.Tasks = []canvaspromote.PromotedTask{}
	}
	return res, nil
}
