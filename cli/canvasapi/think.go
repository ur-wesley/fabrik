// Think-op façade for the global thinking-canvas sidecar (spec
// canvas-global-sidecar.md v3 FINAL, section 5 + 8.3 chat drawer).
//
// Every op here is local-only: split/cluster/sort/compare/merge read and
// write the canvas DB (canvas_thoughts, canvas_layout, canvas_edges,
// canvas_branches) and NEVER touch issues. The W4 chat drawer calls these
// for its Split/Cluster/Branch/Compare/Merge action buttons and for
// Apply-ing streamed patch previews; only the P01 promote wizard
// materializes real tickets.
package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
)

// Think-op result aliases: identical JSON shapes, no internal import needed
// by gui.
type (
	ThinkClusterGroup = canvasthink.Cluster
	ThinkBranchDiff   = canvasthink.BranchDiff
	ThinkMergeResult  = canvasthink.MergeResult
	ThinkSplitPart    = canvasthink.SplitPart
)

// ThinkSplitOut is the result of splitting one thought into children.
type ThinkSplitOut struct {
	Children []Thought `json:"children"`
	Edges    []Edge    `json:"edges"`
}

// ThinkClusterOut is the result of clustering a board (labels + layout).
type ThinkClusterOut struct {
	Clusters  []ThinkClusterGroup `json:"clusters"`
	Positions []Position          `json:"positions"`
}

// ThinkSplit breaks one thought into len(parts) children on the same board
// and branch (parent untouched, children linked parent->child leads_to).
// partsJSON is a JSON array of {kind,title,body}; validated before any
// write. Wires canvasthink.SplitThought.
func ThinkSplit(thoughtID, partsJSON string) (ThinkSplitOut, error) {
	var parts []canvasthink.SplitPart
	if err := json.Unmarshal([]byte(partsJSON), &parts); err != nil {
		return ThinkSplitOut{}, fmt.Errorf("fabrik: invalid split parts JSON: %w", err)
	}
	children, edges, err := canvasthink.SplitThought(background(), strings.TrimSpace(thoughtID), parts)
	if err != nil {
		return ThinkSplitOut{}, err
	}
	if children == nil {
		children = []Thought{}
	}
	if edges == nil {
		edges = []Edge{}
	}
	return ThinkSplitOut{Children: children, Edges: edges}, nil
}

// ThinkCluster groups a board's thoughts by kind/keyword and applies the
// column layout locally. Writes ONLY canvas_layout.
func ThinkCluster(boardID string) (ThinkClusterOut, error) {
	clusters, patch, err := canvasthink.ClusterThoughts(background(), strings.TrimSpace(boardID))
	if err != nil {
		return ThinkClusterOut{}, err
	}
	if clusters == nil {
		clusters = []ThinkClusterGroup{}
	}
	if patch == nil {
		patch = []Position{}
	}
	return ThinkClusterOut{Clusters: clusters, Positions: patch}, nil
}

// ThinkSort arranges a board's thoughts in creation order ("grid" default,
// "flow" single column). Writes ONLY canvas_layout.
func ThinkSort(boardID, mode string) ([]Position, error) {
	patch, err := canvasthink.SortBoard(background(), strings.TrimSpace(boardID), mode)
	if err != nil {
		return nil, err
	}
	if patch == nil {
		patch = []Position{}
	}
	return patch, nil
}

// ThinkCompare diffs two branches of the same board WITHOUT writing
// anything. Added holds thoughts only on branchB, Removed only on branchA,
// Same pairs content-identical thoughts across both.
func ThinkCompare(branchAID, branchBID string) (ThinkBranchDiff, error) {
	return canvasthink.CompareBranches(background(), strings.TrimSpace(branchAID), strings.TrimSpace(branchBID))
}

// ThinkMerge folds the loser branch into the winner (same board only):
// loser-only thoughts are copied onto the winner, the loser is archived
// (never deleted) with the rationale. Rationale is required.
func ThinkMerge(winnerID, loserID, rationale string) (ThinkMergeResult, error) {
	return canvasthink.MergeBranch(background(),
		strings.TrimSpace(winnerID), strings.TrimSpace(loserID), rationale)
}

// ThinkCreateBranch opens a new draft branch on a board. Empty
// parentBranchID creates a root branch. Wires canvasthink.CreateBranch
// (same-board parent check included).
func ThinkCreateBranch(boardID, parentBranchID, name string) (Branch, error) {
	return canvasthink.CreateBranch(background(),
		strings.TrimSpace(boardID), strings.TrimSpace(parentBranchID), name)
}

// ThinkSuggestSplit asks an ACP provider to propose child parts for thoughtID
// without writing to the board. Empty provider/model fall back to the
// configured default ACP provider and model.
func ThinkSuggestSplit(boardID, thoughtID, provider, model, instruction string) ([]ThinkSplitPart, error) {
	ctx := background()
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return nil, err
	}
	if provider == "" {
		provider = strings.TrimSpace(cfg.ACP.DefaultProvider)
	}
	if provider == "" {
		for name, pc := range cfg.ACP.Providers {
			if pc.Enabled {
				provider = name
				break
			}
		}
	}
	pNorm, isInstance, err := resolveProviderOrInstanceIn(cfg, provider)
	if err != nil {
		return nil, err
	}
	if isInstance {
		model, err = resolveSuggestInstanceModel(ctx, cfg, pNorm, model)
	} else {
		model, err = resolveSuggestProviderModel(ctx, cfg, pNorm, model)
	}
	if err != nil {
		return nil, err
	}
	prov, err := providerFor(ctx, pNorm, model)
	if err != nil {
		return nil, err
	}
	parts, err := canvasthink.SuggestSplit(ctx, canvasthink.SplitSuggestRequest{
		Provider: prov, BoardID: boardID, ThoughtID: thoughtID, Model: model, Instruction: instruction,
	})
	if err != nil {
		return nil, err
	}
	if parts == nil {
		parts = []ThinkSplitPart{}
	}
	return parts, nil
}

// resolveSuggestInstanceModel resolves the model a split suggestion runs on for
// an agent instance: the explicit model, else the instance default, else its
// first enabled model.
func resolveSuggestInstanceModel(
	ctx context.Context, cfg canvasstore.CanvasConfig, provider, model string,
) (string, error) {
	inst, _ := AgentInstance(cfg, provider)
	if model == "" {
		model = strings.TrimSpace(inst.DefaultModel)
	}
	if model == "" {
		models, merr := listAgentInstanceModels(ctx, provider, inst, cfg)
		if merr != nil {
			return "", merr
		}
		if len(models) == 0 {
			return "", fmt.Errorf("fabrik: provider %q has no models", provider)
		}
		model = models[0].ID
	}
	return model, nil
}

// resolveSuggestProviderModel resolves the model a split suggestion runs on for
// a built-in ACP provider, rejecting a provider Canvas config disables.
func resolveSuggestProviderModel(
	ctx context.Context, cfg canvasstore.CanvasConfig, provider, model string,
) (string, error) {
	pc, ok := cfg.ACP.Providers[provider]
	if !ok || !pc.Enabled {
		return "", fmt.Errorf("fabrik: ACP provider %q is disabled in Canvas config", provider)
	}
	if model == "" {
		model = strings.TrimSpace(pc.DefaultModel)
	}
	if model == "" {
		models, merr := ListModels(ctx, provider)
		if merr != nil {
			return "", merr
		}
		if len(models) == 0 {
			return "", fmt.Errorf("fabrik: provider %q has no enabled models", provider)
		}
		model = models[0].ID
	}
	return model, nil
}
