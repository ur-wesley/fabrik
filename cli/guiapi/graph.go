package guiapi

import (
	"bytes"
	"context"
	"fmt"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

// GraphTraceOptions mirrors `fabrik graph trace <from> <to> [--via] [--budget] [--nodes]`.
type GraphTraceOptions struct {
	From   string
	To     string
	Via    string
	Budget int
	Nodes  int
}

// graphReadOpts mirrors the shared `--budget/--nodes/--snip` read envelope.
func graphReadOpts(budget, nodes int, snip bool) graph.ReadOpts {
	return graph.ReadOpts{Budget: budget, Nodes: nodes, Snip: snip}
}

// GraphStatus returns the `fabrik graph status --json` payload.
func GraphStatus(ctx context.Context, repo string) ([]byte, error) {
	r, err := graph.RepoStatus(ctx, repo)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintStatusJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphBuild returns the `fabrik graph build --json` payload.
func GraphBuild(ctx context.Context, repo string, fresh bool, jobs int) ([]byte, error) {
	if fresh {
		r, err := graph.FreshBuild(ctx, repo)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := graph.PrintBuildJSON(&buf, r); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.BuildWithOptions(ctx, graph.BuildOptions{Jobs: jobs})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintBuildJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphBuildCheck returns the `fabrik graph build --check --json` payload and
// the CLI's exit-2 stale flag.
func GraphBuildCheck(ctx context.Context, repo string) ([]byte, bool, error) {
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	defer closeQuiet(db)
	stale, err := db.CheckStale(ctx)
	if err != nil {
		return nil, false, err
	}
	var buf bytes.Buffer
	if err := graph.PrintCheckJSON(&buf, stale); err != nil {
		return nil, false, err
	}
	return buf.Bytes(), len(stale) > 0, nil
}

// GraphRepairFTS returns the `fabrik graph repair-fts --json` payload.
func GraphRepairFTS(ctx context.Context, repo string) ([]byte, error) {
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.RepairFTS(ctx)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintRepairJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphSmart returns the `fabrik graph smart <question> --json` payload.
func GraphSmart(ctx context.Context, repo, question string, budget, nodes int, snip bool) ([]byte, error) {
	if question == "" {
		return nil, fmt.Errorf("fabrik: usage: fabrik graph smart <question>")
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Smart(ctx, question, graphReadOpts(budget, nodes, snip))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintSmartJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphContext360 returns the `fabrik graph context360 <symbol> --json` payload.
func GraphContext360(ctx context.Context, repo, symbol string, budget, nodes int, snip bool) ([]byte, error) {
	if symbol == "" {
		return nil, fmt.Errorf("fabrik: usage: fabrik graph context360 <symbol>")
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Context360(ctx, symbol, graphReadOpts(budget, nodes, snip))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintC360JSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphImpact returns the `fabrik graph impact <symbol> --json` payload.
func GraphImpact(ctx context.Context, repo, symbol string, depth, budget, nodes int) ([]byte, error) {
	if symbol == "" {
		return nil, fmt.Errorf("fabrik: usage: fabrik graph impact <symbol>")
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Impact(ctx, symbol, depth, graphReadOpts(budget, nodes, false))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintImpactJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphTrace returns the `fabrik graph trace <from> <to> --json` payload.
func GraphTrace(ctx context.Context, repo string, opts GraphTraceOptions) ([]byte, error) {
	if opts.From == "" || opts.To == "" {
		return nil, fmt.Errorf("fabrik: usage: fabrik graph trace <from> <to> [--via <symbol>]")
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Trace(ctx, opts.From, opts.To, opts.Via, graphReadOpts(opts.Budget, opts.Nodes, false))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintTraceJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphDetect returns the `fabrik graph detect-changes --json` payload.
func GraphDetect(ctx context.Context, repo, ref string, budget, nodes int) ([]byte, error) {
	if ref == "" {
		ref = "HEAD" // the CLI --ref default.
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.DetectChanges(ctx, ref, graphReadOpts(budget, nodes, false))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintDetectJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphSnapshot returns the `fabrik graph snapshot --json` payload.
func GraphSnapshot(ctx context.Context, repo string, includeExternal bool) ([]byte, error) {
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Snapshot(ctx, graph.SnapshotOpts{IncludeExternal: includeExternal})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintSnapshotJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphGods returns the `fabrik graph god-nodes --json` payload.
func GraphGods(ctx context.Context, repo string, top, budget, nodes int) ([]byte, error) {
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Gods(ctx, top, graphReadOpts(budget, nodes, false))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintGodsJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphRoutes returns the `fabrik graph route-map --json` payload.
func GraphRoutes(ctx context.Context, repo, framework string, budget, nodes int) ([]byte, error) {
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.RouteMap(ctx, framework, graphReadOpts(budget, nodes, false))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintRouteMapJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphRename returns the `fabrik graph rename <symbol> --json` payload.
func GraphRename(ctx context.Context, repo, symbol string, includeGods bool, budget, nodes int) ([]byte, error) {
	if symbol == "" {
		return nil, fmt.Errorf("fabrik: usage: fabrik graph rename <symbol>")
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Rename(ctx, symbol, includeGods, graphReadOpts(budget, nodes, false))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintRenameJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GraphCypher returns the `fabrik graph cypher <query> --json` payload.
func GraphCypher(ctx context.Context, repo, query string, limit, budget, nodes int) ([]byte, error) {
	if query == "" {
		return nil, fmt.Errorf("fabrik: usage: fabrik graph cypher <query>")
	}
	switch {
	case limit <= 0:
		limit = 50 // the CLI --limit default.
	case limit > 200:
		limit = 200
	}
	db, err := openGraph(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(db)
	r, err := db.Cypher(ctx, query, limit, graphReadOpts(budget, nodes, false))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := graph.PrintCypherJSON(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
