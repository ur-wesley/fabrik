package canvaslink

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type EdgeSuggestion struct {
	FromID     string  `json:"from_id"`
	ToID       string  `json:"to_id"`
	Kind       string  `json:"kind"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason,omitempty"`
}

type Result struct {
	ThoughtsScanned int              `json:"thoughts_scanned"`
	RefsStripped    int              `json:"refs_stripped"`
	RefsUpdated     int              `json:"refs_updated"`
	EdgeSuggestions int              `json:"edge_suggestions"`
	EdgesApplied    int              `json:"edges_applied"`
	DryRun          bool             `json:"dry_run"`
	Virtual         bool             `json:"virtual"`
	Suggestions     []EdgeSuggestion `json:"suggestions,omitempty"`
}

type thoughtProfile struct {
	thought canvasstore.Thought
	paths   []string
	nodes   map[string]bool
}

type autolinkEnv struct {
	gx      *graphRead
	graphOK bool
	virtual bool
	repo    string
	dryRun  bool
}

func AutoLinkBoard(ctx context.Context, boardID string, dryRun bool) (Result, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return Result{}, fmt.Errorf("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return Result{}, err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return Result{}, err
	}
	virtual := project.RepoPath == nil || strings.TrimSpace(*project.RepoPath) == ""
	repo := ""
	if !virtual {
		repo = filepath.Clean(strings.TrimSpace(*project.RepoPath))
	}

	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return Result{}, err
	}
	existing, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return Result{}, err
	}
	edgeSeen := map[string]bool{}
	for _, e := range existing {
		edgeSeen[undirectedPair(e.FromID, e.ToID)] = true
	}

	gx, graphOK := openGraphRead(repo)
	if gx != nil {
		defer gx.Close()
	}
	env := autolinkEnv{gx: gx, graphOK: graphOK, virtual: virtual, repo: repo, dryRun: dryRun}

	res := Result{DryRun: dryRun, Virtual: virtual}
	profiles := make([]thoughtProfile, 0, len(thoughts))
	for _, th := range thoughts {
		res.ThoughtsScanned++
		p, stripped, updated, err := cleanseThoughtRefs(ctx, th, env)
		if err != nil {
			return Result{}, err
		}
		res.RefsStripped += stripped
		if updated {
			res.RefsUpdated++
		}
		profiles = append(profiles, p)
	}

	if err := applySuggestedEdges(ctx, boardID, profiles, existing, edgeSeen, dryRun, &res); err != nil {
		return res, err
	}
	if res.Suggestions == nil {
		res.Suggestions = []EdgeSuggestion{}
	}
	return res, nil
}

func applySuggestedEdges(ctx context.Context, boardID string, profiles []thoughtProfile, existing []canvasstore.Edge, edgeSeen map[string]bool, dryRun bool, res *Result) error {
	for _, s := range suggestEdges(profiles, existing) {
		pair := undirectedPair(s.FromID, s.ToID)
		if edgeSeen[pair] {
			continue
		}
		res.EdgeSuggestions++
		res.Suggestions = append(res.Suggestions, s)
		if dryRun {
			continue
		}
		if _, err := canvasstore.CreateEdge(ctx, boardID, s.FromID, s.ToID, s.Kind, true, s.Confidence); err != nil {
			return err
		}
		res.EdgesApplied++
		edgeSeen[pair] = true
	}
	return nil
}
