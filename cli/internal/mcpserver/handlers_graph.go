package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

type graphSmartIn struct {
	Snip        *bool   `json:"snip,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Query       string  `json:"query"`
}

type graphSymbolIn struct {
	Snip        *bool   `json:"snip,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Symbol      string  `json:"symbol"`
}

type graphImpactIn struct {
	Depth       *int    `json:"depth,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Symbol      string  `json:"symbol"`
}

type graphTraceIn struct {
	Via         *string `json:"via,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	From        string  `json:"from"`
	To          string  `json:"to"`
}

type graphDetectIn struct {
	Ref         *string `json:"ref,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type graphRenameIn struct {
	IncludeGods *bool   `json:"include_gods,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Symbol      string  `json:"symbol"`
}

type graphRouteMapIn struct {
	Framework   *string `json:"framework,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

type graphCypherIn struct {
	Limit       *int    `json:"limit,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
	Query       string  `json:"query"`
}

type graphGodsIn struct {
	Top         *int    `json:"top,omitempty"`
	Budget      *int    `json:"budget,omitempty"`
	Nodes       *int    `json:"nodes,omitempty"`
	ProjectPath *string `json:"project_path,omitempty"`
}

func handleGraphSmart(ctx context.Context,
	_ *mcp.CallToolRequest, in graphSmartIn) (*mcp.CallToolResult, graph.SmartResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.SmartResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes), Snip: boolVal(in.Snip)}
	r, err := db.Smart(ctx, in.Query, opts)
	if err != nil {
		return nil, graph.SmartResult{}, err
	}
	return nil, r, nil
}

func handleGraphContext360(ctx context.Context,
	_ *mcp.CallToolRequest, in graphSymbolIn) (*mcp.CallToolResult, graph.C360Result, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.C360Result{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes), Snip: boolVal(in.Snip)}
	r, err := db.Context360(ctx, in.Symbol, opts)
	if err != nil {
		return nil, graph.C360Result{}, err
	}
	return nil, r, nil
}

func handleGraphImpact(ctx context.Context,
	_ *mcp.CallToolRequest, in graphImpactIn) (*mcp.CallToolResult, graph.ImpactResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.ImpactResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes)}
	r, err := db.Impact(ctx, in.Symbol, intVal(in.Depth), opts)
	if err != nil {
		return nil, graph.ImpactResult{}, err
	}
	return nil, r, nil
}

func handleGraphTrace(ctx context.Context,
	_ *mcp.CallToolRequest, in graphTraceIn) (*mcp.CallToolResult, graph.TraceResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.TraceResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes)}
	r, err := db.Trace(ctx, in.From, in.To, strVal(in.Via), opts)
	if err != nil {
		return nil, graph.TraceResult{}, err
	}
	return nil, r, nil
}

func handleGraphDetectChanges(ctx context.Context,
	_ *mcp.CallToolRequest, in graphDetectIn) (*mcp.CallToolResult, graph.DetectChangesResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.DetectChangesResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes)}
	r, err := db.DetectChanges(ctx, strVal(in.Ref), opts)
	if err != nil {
		return nil, graph.DetectChangesResult{}, err
	}
	return nil, r, nil
}

func handleGraphRename(ctx context.Context,
	_ *mcp.CallToolRequest, in graphRenameIn) (*mcp.CallToolResult, graph.RenameResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.RenameResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes)}
	r, err := db.Rename(ctx, in.Symbol, boolVal(in.IncludeGods), opts)
	if err != nil {
		return nil, graph.RenameResult{}, err
	}
	return nil, r, nil
}

func handleGraphRouteMap(ctx context.Context,
	_ *mcp.CallToolRequest, in graphRouteMapIn) (*mcp.CallToolResult, graph.RouteMapResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.RouteMapResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes)}
	r, err := db.RouteMap(ctx, strVal(in.Framework), opts)
	if err != nil {
		return nil, graph.RouteMapResult{}, err
	}
	return nil, r, nil
}

func handleGraphCypher(ctx context.Context,
	_ *mcp.CallToolRequest, in graphCypherIn) (*mcp.CallToolResult, graph.CypherResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.CypherResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes)}
	// CLI parity: `graph cypher` defaults --limit to 50 when the flag is
	// absent; an explicit limit (even 0) passes through to the subset
	// parser, which applies min(query LIMIT, flag) semantics (spec 4.8).
	lim := intVal(in.Limit)
	if in.Limit == nil {
		lim = 50
	}
	r, err := db.Cypher(ctx, in.Query, lim, opts)
	if err != nil {
		return nil, graph.CypherResult{}, err
	}
	return nil, r, nil
}

func handleGraphGodNodes(ctx context.Context,
	_ *mcp.CallToolRequest, in graphGodsIn) (*mcp.CallToolResult, graph.GodsResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.GodsResult{}, err
	}
	defer closeQuiet(db)
	opts := graph.ReadOpts{Budget: intVal(in.Budget), Nodes: intVal(in.Nodes)}
	r, err := db.Gods(ctx, intVal(in.Top), opts)
	if err != nil {
		return nil, graph.GodsResult{}, err
	}
	return nil, r, nil
}

func handleGraphBuild(ctx context.Context,
	_ *mcp.CallToolRequest, in projectPathIn) (*mcp.CallToolResult, graph.BuildResult, error) {
	db, err := openGraphDB(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.BuildResult{}, err
	}
	defer closeQuiet(db)
	r, err := db.Build(ctx)
	if err != nil {
		return nil, graph.BuildResult{}, err
	}
	return nil, r, nil
}

func handleGraphStatus(ctx context.Context,
	_ *mcp.CallToolRequest, in projectPathIn) (*mcp.CallToolResult, graph.StatusResult, error) {
	r, err := graph.RepoStatus(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, graph.StatusResult{}, err
	}
	return nil, r, nil
}
