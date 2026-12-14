package codegraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/ur-wesley/fabrik/cli/guiapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// Client wraps Fabrik CLI code-graph commands.
type Client struct {
	runner *clirunner.Runner
}

// NewClient constructs a codegraph Client backed by runner. The graph.db shared
// pool is enabled on the first in-process call (see inProcess).
func NewClient(runner *clirunner.Runner) *Client {
	return &Client{runner: runner}
}

// inProcess reports whether RPCs run in-process through cli/guiapi. An explicit
// CLI binary override (FABRIK_BIN or the GUI custom CLI config) keeps the
// subprocess path so mock/custom runners behave exactly as before.
func (c *Client) inProcess() bool {
	if c.runner == nil {
		return false
	}
	if os.Getenv("FABRIK_BIN") != "" || clirunner.LoadCustomBinPath() != "" {
		return false
	}
	guiapi.Init() // shared graph.db pool for in-process calls (idempotent)
	return true
}

// svcErr keeps the UI-facing *clirunner.ServiceError contract for in-process
// failures so callers keep their bin+args+message diagnostics.
func (c *Client) svcErr(op string, args []string, err error) error {
	if err == nil {
		return nil
	}
	var se *clirunner.ServiceError
	if errors.As(err, &se) {
		return err
	}
	return clirunner.NewError(op, clirunner.BinBaseName(), args, err.Error())
}

// parseErr mirrors clirunner.RunJSON's decode failure shape.
func (c *Client) parseErr(op string, args []string, err error) error {
	return clirunner.NewError(op, clirunner.BinBaseName(), args, fmt.Sprintf("failed to parse %s: %v", op, err))
}

// rpcJSON runs fn in-process and decodes its CLI-compatible JSON payload into T.
// handled is false when an explicit CLI binary override keeps the subprocess
// path, so the caller falls back to the runner.
func rpcJSON[T any](
	c *Client, op string, args []string,
	fn func(context.Context) ([]byte, error),
) (T, bool, error) {
	var zero T
	if !c.inProcess() {
		return zero, false, nil
	}
	raw, err := fn(context.Background())
	if err != nil {
		return zero, true, c.svcErr(op, args, err)
	}
	var out T
	if uerr := json.Unmarshal(raw, &out); uerr != nil {
		return zero, true, c.parseErr(op, args, uerr)
	}
	return out, true, nil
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
	args := []string{"graph", "status", "--json"}
	st, ok, err := rpcJSON[GraphStatus](c, "graph status", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphStatus(ctx, repo)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &st, nil
	}
	parsed, runErr := clirunner.RunJSON[GraphStatus](c.runner, repo, "graph status", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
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
	res, ok, err := rpcJSON[BuildResult](c, "graph build", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphBuild(ctx, repo, fresh, jobs)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		if res.Langs == nil {
			res.Langs = map[string]*LangStats{}
		}
		res.Warns = nonNil(res.Warns)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSONTimeout[BuildResult](c.runner, repo, clirunner.LongTimeout, "graph build", args...)
	if runErr != nil {
		return nil, runErr
	}
	if parsed.Langs == nil {
		parsed.Langs = map[string]*LangStats{}
	}
	parsed.Warns = nonNil(parsed.Warns)
	return &parsed, nil
}

// BuildCheck reports stale files without mutating the store.
func (c *Client) BuildCheck(repo string) (*BuildCheckResult, bool, error) {
	args := []string{"graph", "build", "--check", "--json"}
	if c.inProcess() {
		raw, stale, err := guiapi.GraphBuildCheck(context.Background(), repo)
		if err != nil {
			return nil, false, c.svcErr("graph build --check", args, err)
		}
		var res BuildCheckResult
		if uerr := json.Unmarshal(raw, &res); uerr != nil {
			return nil, stale, c.parseErr("graph build --check", args, uerr)
		}
		res.Stale = nonNil(res.Stale)
		return &res, stale, nil
	}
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
	args := []string{"graph", "repair-fts", "--json"}
	res, ok, err := rpcJSON[RepairResult](c, "graph repair-fts", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphRepairFTS(ctx, repo)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[RepairResult](c.runner, repo, "graph repair-fts", args...)
	if runErr != nil {
		return nil, runErr
	}
	return &parsed, nil
}

// Smart runs the grouped one-call code lookup (`graph smart <question>`).
func (c *Client) Smart(repo, question string, budget, nodes int, snip bool) (*SmartResult, error) {
	if question == "" {
		return nil, c.runner.ValidationError(repo, "graph smart", []string{"graph", "smart", "--json"}, "question required")
	}
	args := readArgs([]string{"graph", "smart", question, "--json"}, budget, nodes, snip)
	res, ok, err := rpcJSON[SmartResult](c, "graph smart", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphSmart(ctx, repo, question, budget, nodes, snip)
	})
	if ok {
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
	parsed, runErr := clirunner.RunJSON[SmartResult](c.runner, repo, "graph smart", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseGraph(&parsed.Nodes, &parsed.Edges)
	parsed.Extra.Groups = nonNil(parsed.Extra.Groups)
	if parsed.Extra.Snippets == nil {
		parsed.Extra.Snippets = map[string]string{}
	}
	return &parsed, nil
}

// Context360 returns the symbol bundle (`graph context360 <symbol>`).
func (c *Client) Context360(repo, symbol string, budget, nodes int, snip bool) (*C360Result, error) {
	if symbol == "" {
		return nil, c.runner.ValidationError(
			repo, "graph context360", []string{"graph", "context360", "--json"}, "symbol required",
		)
	}
	args := readArgs([]string{"graph", "context360", symbol, "--json"}, budget, nodes, snip)
	res, ok, err := rpcJSON[C360Result](c, "graph context360", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphContext360(ctx, repo, symbol, budget, nodes, snip)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseC360(&res)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[C360Result](c.runner, repo, "graph context360", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseC360(&parsed)
	return &parsed, nil
}

func normaliseC360(res *C360Result) {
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
	res, ok, err := rpcJSON[ImpactResult](c, "graph impact", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphImpact(ctx, repo, symbol, depth, budget, nodes)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseGraph(&res.Nodes, &res.Edges)
		res.Extra.Depths = nonNil(res.Extra.Depths)
		res.Extra.ViaHub = nonNil(res.Extra.ViaHub)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[ImpactResult](c.runner, repo, "graph impact", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseGraph(&parsed.Nodes, &parsed.Edges)
	parsed.Extra.Depths = nonNil(parsed.Extra.Depths)
	parsed.Extra.ViaHub = nonNil(parsed.Extra.ViaHub)
	return &parsed, nil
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
	res, ok, err := rpcJSON[TraceResult](c, "graph trace", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphTrace(ctx, repo, guiapi.GraphTraceOptions{
			From:   opts.From,
			To:     opts.To,
			Via:    opts.Via,
			Budget: opts.Budget,
			Nodes:  opts.Nodes,
		})
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseGraph(&res.Nodes, &res.Edges)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[TraceResult](c.runner, repo, "graph trace", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseGraph(&parsed.Nodes, &parsed.Edges)
	return &parsed, nil
}

// DetectChanges maps a git diff onto symbols, processes, and communities.
func (c *Client) DetectChanges(repo, ref string, budget, nodes int) (*DetectChangesResult, error) {
	if ref == "" {
		ref = "HEAD"
	}
	args := readArgs([]string{"graph", "detect-changes", "--json", "--ref", ref}, budget, nodes, false)
	res, ok, err := rpcJSON[DetectChangesResult](c, "graph detect-changes", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphDetect(ctx, repo, ref, budget, nodes)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseDetect(&res)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[DetectChangesResult](c.runner, repo, "graph detect-changes", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseDetect(&parsed)
	return &parsed, nil
}

func normaliseDetect(res *DetectChangesResult) {
	normaliseGraph(&res.Nodes, &res.Edges)
	res.Extra.Files = nonNil(res.Extra.Files)
	res.Extra.Symbols = nonNil(res.Extra.Symbols)
	res.Extra.Processes = nonNil(res.Extra.Processes)
	res.Extra.Communities = nonNil(res.Extra.Communities)
}

// Snapshot returns the whole-repo layout snapshot.
func (c *Client) Snapshot(repo string, includeExternal bool) (*SnapshotResult, error) {
	args := []string{"graph", "snapshot", "--json"}
	if includeExternal {
		args = append(args, "--include-external")
	}
	res, ok, err := rpcJSON[SnapshotResult](c, "graph snapshot", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphSnapshot(ctx, repo, includeExternal)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseSnapshot(&res)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[SnapshotResult](c.runner, repo, "graph snapshot", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseSnapshot(&parsed)
	return &parsed, nil
}

func normaliseSnapshot(res *SnapshotResult) {
	res.Nodes = nonNil(res.Nodes)
	res.Edges = nonNil(res.Edges)
	res.Communities = nonNil(res.Communities)
	res.Processes = nonNil(res.Processes)
}

// GodNodes returns flagged hub nodes with degree and pagerank.
func (c *Client) GodNodes(repo string, top, budget, nodes int) (*GodsResult, error) {
	argv := []string{"graph", "god-nodes", "--json"}
	if top > 0 {
		argv = append(argv, "--top", fmt.Sprintf("%d", top))
	}
	args := readArgs(argv, budget, nodes, false)
	res, ok, err := rpcJSON[GodsResult](c, "graph god-nodes", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphGods(ctx, repo, top, budget, nodes)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseGraph(&res.Nodes, &res.Edges)
		res.Extra.Gods = nonNil(res.Extra.Gods)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[GodsResult](c.runner, repo, "graph god-nodes", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseGraph(&parsed.Nodes, &parsed.Edges)
	parsed.Extra.Gods = nonNil(parsed.Extra.Gods)
	return &parsed, nil
}

// RouteMap dumps routes joined to handlers and processes.
func (c *Client) RouteMap(repo, framework string, budget, nodes int) (*RouteMapResult, error) {
	argv := []string{"graph", "route-map", "--json"}
	if framework != "" {
		argv = append(argv, "--framework", framework)
	}
	args := readArgs(argv, budget, nodes, false)
	res, ok, err := rpcJSON[RouteMapResult](c, "graph route-map", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphRoutes(ctx, repo, framework, budget, nodes)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseGraph(&res.Nodes, &res.Edges)
		res.Extra.Routes = nonNil(res.Extra.Routes)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[RouteMapResult](c.runner, repo, "graph route-map", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseGraph(&parsed.Nodes, &parsed.Edges)
	parsed.Extra.Routes = nonNil(parsed.Extra.Routes)
	return &parsed, nil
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
	res, ok, err := rpcJSON[RenameResult](c, "graph rename", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphRename(ctx, repo, symbol, includeGods, budget, nodes)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseGraph(&res.Nodes, &res.Edges)
		res.Extra.Occurrences = nonNil(res.Extra.Occurrences)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[RenameResult](c.runner, repo, "graph rename", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseGraph(&parsed.Nodes, &parsed.Edges)
	parsed.Extra.Occurrences = nonNil(parsed.Extra.Occurrences)
	return &parsed, nil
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
	res, ok, err := rpcJSON[CypherResult](c, "graph cypher", args, func(ctx context.Context) ([]byte, error) {
		return guiapi.GraphCypher(ctx, repo, query, limit, budget, nodes)
	})
	if ok {
		if err != nil {
			return nil, err
		}
		normaliseGraph(&res.Nodes, &res.Edges)
		res.Extra.Rows = nonNil(res.Extra.Rows)
		return &res, nil
	}
	parsed, runErr := clirunner.RunJSON[CypherResult](c.runner, repo, "graph cypher", args...)
	if runErr != nil {
		return nil, runErr
	}
	normaliseGraph(&parsed.Nodes, &parsed.Edges)
	parsed.Extra.Rows = nonNil(parsed.Extra.Rows)
	return &parsed, nil
}
