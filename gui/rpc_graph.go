package main

import "github.com/ur-wesley/fabrik/gui/internal/codegraph"

// GraphService exposes Fabrik code-graph indexing and query tools over Wails RPC.
type GraphService struct {
	client *codegraph.Client
}

func (s *GraphService) Status(repo string) (*GraphStatus, error) {
	return s.client.Status(repo)
}

func (s *GraphService) Build(repo string, fresh bool, jobs int) (*BuildResult, error) {
	return s.client.Build(repo, fresh, jobs)
}

func (s *GraphService) BuildCheck(repo string) (*BuildCheckResult, bool, error) {
	return s.client.BuildCheck(repo)
}

func (s *GraphService) RepairFTS(repo string) (*RepairResult, error) {
	return s.client.RepairFTS(repo)
}

func (s *GraphService) Smart(repo, question string, budget, nodes int, snip bool) (*SmartResult, error) {
	return s.client.Smart(repo, question, budget, nodes, snip)
}

func (s *GraphService) Context360(repo, symbol string, budget, nodes int, snip bool) (*C360Result, error) {
	return s.client.Context360(repo, symbol, budget, nodes, snip)
}

func (s *GraphService) Impact(repo, symbol string, depth, budget, nodes int) (*ImpactResult, error) {
	return s.client.Impact(repo, symbol, depth, budget, nodes)
}

func (s *GraphService) Trace(repo, from, to, via string, budget, nodes int) (*TraceResult, error) {
	return s.client.Trace(repo, codegraph.TraceOptions{
		From:   from,
		To:     to,
		Via:    via,
		Budget: budget,
		Nodes:  nodes,
	})
}

func (s *GraphService) DetectChanges(repo, ref string, budget, nodes int) (*DetectChangesResult, error) {
	return s.client.DetectChanges(repo, ref, budget, nodes)
}

func (s *GraphService) Snapshot(repo string, includeExternal bool) (*SnapshotResult, error) {
	return s.client.Snapshot(repo, includeExternal)
}

func (s *GraphService) GodNodes(repo string, top, budget, nodes int) (*GodsResult, error) {
	return s.client.GodNodes(repo, top, budget, nodes)
}

func (s *GraphService) RouteMap(repo, framework string, budget, nodes int) (*RouteMapResult, error) {
	return s.client.RouteMap(repo, framework, budget, nodes)
}

func (s *GraphService) Rename(repo, symbol string, includeGods bool, budget, nodes int) (*RenameResult, error) {
	return s.client.Rename(repo, symbol, includeGods, budget, nodes)
}

func (s *GraphService) Cypher(repo, query string, limit, budget, nodes int) (*CypherResult, error) {
	return s.client.Cypher(repo, query, limit, budget, nodes)
}
