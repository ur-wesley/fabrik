package codegraph

import (
	"encoding/json"
	"fmt"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// Client wraps Fabrik CLI code-graph commands.
type Client struct {
	runner *clirunner.Runner
}

// NewClient constructs a codegraph Client backed by runner.
func NewClient(runner *clirunner.Runner) *Client {
	return &Client{runner: runner}
}

func readArgs(args []string, budget, nodes int, snip bool) []string {
	if budget > 0 {
		args = append(args, "--budget", fmt.Sprintf("%d", budget))
	}
	if nodes > 0 {
		args = append(args, "--nodes", fmt.Sprintf("%d", nodes))
	}
	if snip {
		args = append(args, "--snip")
	}
	return args
}

func normaliseGraph(nodes *[]CompactNode, edges *[]EdgeTuple) {
	if *nodes == nil {
		*nodes = []CompactNode{}
	}
	if *edges == nil {
		*edges = []EdgeTuple{}
	}
}

func nonNil[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

// Status returns index health for repo.
func (c *Client) Status(repo string) (*GraphStatus, error) {
	st, err := clirunner.RunJSON[GraphStatus](c.runner, repo, "graph status", "graph", "status", "--json")
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// Build builds or reindexes the code graph.
func (c *Client) Build(repo string, fresh bool, jobs int) (*BuildResult, error) {
	args := []string{"graph", "build", "--json"}
	if fresh {
		args = append(args, "--fresh")
	}
	if jobs > 0 {
		args = append(args, "--jobs", fmt.Sprintf("%d", jobs))
	}
	res, err := clirunner.RunJSONTimeout[BuildResult](c.runner, repo, clirunner.LongTimeout, "graph build", args...)
	if err != nil {
		return nil, err
	}
	if res.Langs == nil {
		res.Langs = map[string]*LangStats{}
	}
	res.Warns = nonNil(res.Warns)
	return &res, nil
}

// BuildCheck reports stale files without mutating the store.
func (c *Client) BuildCheck(repo string) (*BuildCheckResult, bool, error) {
	args := []string{"graph", "build", "--check", "--json"}
	out, stale, err := c.runner.RunCheck(repo, args...)
	if err != nil {
		return nil, false, err
	}
	var res BuildCheckResult
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, stale, clirunner.NewError("graph build --check", c.runner.ResolveBin(repo), args,
			fmt.Sprintf("failed to parse graph build --check: %v", err))
	}
	res.Stale = nonNil(res.Stale)
	return &res, stale, nil
}

// RepairFTS rebuilds the FTS5 + trigram seed tables.
func (c *Client) RepairFTS(repo string) (*RepairResult, error) {
	res, err := clirunner.RunJSON[RepairResult](c.runner, repo, "graph repair-fts", "graph", "repair-fts", "--json")
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Smart runs the grouped one-call code lookup (`graph smart <question>`).
func (c *Client) Smart(repo, question string, budget, nodes int, snip bool) (*SmartResult, error) {
	if question == "" {
		return nil, c.runner.ValidationError(repo, "graph smart", []string{"graph", "smart", "--json"}, "question required")
	}
	args := readArgs([]string{"graph", "smart", question, "--json"}, budget, nodes, snip)
	res, err := clirunner.RunJSON[SmartResult](c.runner, repo, "graph smart", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Groups = nonNil(res.Extra.Groups)
	if res.Extra.Snippets == nil {
		res.Extra.Snippets = map[string]string{}
	}
	return &res, nil
}

// Context360 returns the symbol bundle (`graph context360 <symbol>`).
func (c *Client) Context360(repo, symbol string, budget, nodes int, snip bool) (*C360Result, error) {
	if symbol == "" {
		return nil, c.runner.ValidationError(
			repo, "graph context360", []string{"graph", "context360", "--json"}, "symbol required",
		)
	}
	args := readArgs([]string{"graph", "context360", symbol, "--json"}, budget, nodes, snip)
	res, err := clirunner.RunJSON[C360Result](c.runner, repo, "graph context360", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.File = nonNil(res.Extra.File)
	res.Extra.Callers = nonNil(res.Extra.Callers)
	res.Extra.Callees = nonNil(res.Extra.Callees)
	res.Extra.Imports = nonNil(res.Extra.Imports)
	res.Extra.Processes = nonNil(res.Extra.Processes)
	res.Extra.Routes = nonNil(res.Extra.Routes)
	if res.Extra.Snippets == nil {
		res.Extra.Snippets = map[string]string{}
	}
	return &res, nil
}

// Impact returns the depth-grouped blast radius of symbol.
func (c *Client) Impact(repo, symbol string, depth, budget, nodes int) (*ImpactResult, error) {
	if symbol == "" {
		return nil, c.runner.ValidationError(repo, "graph impact", []string{"graph", "impact", "--json"}, "symbol required")
	}
	if depth < 1 {
		depth = 1
	} else if depth > 10 {
		depth = 10
	}
	args := readArgs(
		[]string{"graph", "impact", symbol, "--json", "--depth", fmt.Sprintf("%d", depth)}, budget, nodes, false,
	)
	res, err := clirunner.RunJSON[ImpactResult](c.runner, repo, "graph impact", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Depths = nonNil(res.Extra.Depths)
	res.Extra.ViaHub = nonNil(res.Extra.ViaHub)
	return &res, nil
}

// TraceOptions configures a directed path query between two symbols.
type TraceOptions struct {
	From   string
	To     string
	Via    string
	Budget int
	Nodes  int
}

// Trace returns the directed path with per-hop confidence between two symbols.
func (c *Client) Trace(repo string, opts TraceOptions) (*TraceResult, error) {
	if opts.From == "" || opts.To == "" {
		return nil, c.runner.ValidationError(
			repo, "graph trace", []string{"graph", "trace", "--json"}, "from and to required",
		)
	}
	argv := []string{"graph", "trace", opts.From, opts.To, "--json"}
	if opts.Via != "" {
		argv = append(argv, "--via", opts.Via)
	}
	args := readArgs(argv, opts.Budget, opts.Nodes, false)
	res, err := clirunner.RunJSON[TraceResult](c.runner, repo, "graph trace", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	return &res, nil
}

// DetectChanges maps a git diff onto symbols, processes, and communities.
func (c *Client) DetectChanges(repo, ref string, budget, nodes int) (*DetectChangesResult, error) {
	if ref == "" {
		ref = "HEAD"
	}
	args := readArgs([]string{"graph", "detect-changes", "--json", "--ref", ref}, budget, nodes, false)
	res, err := clirunner.RunJSON[DetectChangesResult](c.runner, repo, "graph detect-changes", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Files = nonNil(res.Extra.Files)
	res.Extra.Symbols = nonNil(res.Extra.Symbols)
	res.Extra.Processes = nonNil(res.Extra.Processes)
	res.Extra.Communities = nonNil(res.Extra.Communities)
	return &res, nil
}

// Snapshot returns the whole-repo layout snapshot.
func (c *Client) Snapshot(repo string, includeExternal bool) (*SnapshotResult, error) {
	args := []string{"graph", "snapshot", "--json"}
	if includeExternal {
		args = append(args, "--include-external")
	}
	res, err := clirunner.RunJSON[SnapshotResult](c.runner, repo, "graph snapshot", args...)
	if err != nil {
		return nil, err
	}
	res.Nodes = nonNil(res.Nodes)
	res.Edges = nonNil(res.Edges)
	res.Communities = nonNil(res.Communities)
	res.Processes = nonNil(res.Processes)
	return &res, nil
}

// GodNodes returns flagged hub nodes with degree and pagerank.
func (c *Client) GodNodes(repo string, top, budget, nodes int) (*GodsResult, error) {
	argv := []string{"graph", "god-nodes", "--json"}
	if top > 0 {
		argv = append(argv, "--top", fmt.Sprintf("%d", top))
	}
	args := readArgs(argv, budget, nodes, false)
	res, err := clirunner.RunJSON[GodsResult](c.runner, repo, "graph god-nodes", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Gods = nonNil(res.Extra.Gods)
	return &res, nil
}

// RouteMap dumps routes joined to handlers and processes.
func (c *Client) RouteMap(repo, framework string, budget, nodes int) (*RouteMapResult, error) {
	argv := []string{"graph", "route-map", "--json"}
	if framework != "" {
		argv = append(argv, "--framework", framework)
	}
	args := readArgs(argv, budget, nodes, false)
	res, err := clirunner.RunJSON[RouteMapResult](c.runner, repo, "graph route-map", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Routes = nonNil(res.Extra.Routes)
	return &res, nil
}

// Rename dry-runs a symbol rename without modifying files.
func (c *Client) Rename(repo, symbol string, includeGods bool, budget, nodes int) (*RenameResult, error) {
	if symbol == "" {
		return nil, c.runner.ValidationError(repo, "graph rename", []string{"graph", "rename", "--json"}, "symbol required")
	}
	argv := []string{"graph", "rename", symbol, "--json"}
	if includeGods {
		argv = append(argv, "--include-gods")
	}
	args := readArgs(argv, budget, nodes, false)
	res, err := clirunner.RunJSON[RenameResult](c.runner, repo, "graph rename", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Occurrences = nonNil(res.Extra.Occurrences)
	return &res, nil
}

// Cypher runs the read-only cypher-lite query subset.
func (c *Client) Cypher(repo, query string, limit, budget, nodes int) (*CypherResult, error) {
	if query == "" {
		return nil, c.runner.ValidationError(repo, "graph cypher", []string{"graph", "cypher", "--json"}, "query required")
	}
	argv := []string{"graph", "cypher", query, "--json"}
	if limit > 0 {
		if limit > 200 {
			limit = 200
		}
		argv = append(argv, "--limit", fmt.Sprintf("%d", limit))
	}
	args := readArgs(argv, budget, nodes, false)
	res, err := clirunner.RunJSON[CypherResult](c.runner, repo, "graph cypher", args...)
	if err != nil {
		return nil, err
	}
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Rows = nonNil(res.Extra.Rows)
	return &res, nil
}
