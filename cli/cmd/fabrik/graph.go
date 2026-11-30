package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/internal/check"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

func newGraphCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "graph",
		Short: "Repo code graph (SQLite)",
		Long: `Repo code graph (SQLite, schema v3).

Read tools share one compact JSON shape {nodes,edges,extra,budget} and
one token-budget envelope: --budget tokens (default 4000, max 16000) +
--nodes max node rows (default 40, max 200). Sources snippets appear
only with --snip. Human text prints one line per node/edge.

Build is incremental (mtime+size, hash on change): only the dirty
closure (changed files + their reverse-import/call dependents) is
re-parsed; a >30% dirty repo degrades to a full rebuild (full:true).
--jobs N tunes the parse worker pool (0 = auto NumCPU clamped 4-16).
--check reports stale files and exits 2 when stale (CI hook, no writes).
repair-fts rebuilds the FTS5 + trigram seed tables from nodes.`,
	}
	root.AddCommand(
		newGraphBuildCmd(),
		newGraphRepairFTSCmd(),
		newGraphStatusCmd(),
		newGraphSmartCmd(),
		newGraphContext360Cmd(),
		newGraphImpactCmd(),
		newGraphTraceCmd(),
		newGraphDetectChangesCmd(),
		newGraphRenameCmd(),
		newGraphRouteMapCmd(),
		newGraphCypherCmd(),
		newGraphGodNodesCmd(),
		newGraphSnapshotCmd(),
	)
	return root
}

func newGraphSnapshotCmd() *cobra.Command {
	var includeExternal bool
	cmd := &cobra.Command{
		Use:   "snapshot",
		Short: "Full-repo graph layout snapshot (JSON)",
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON, _ := cmd.Flags().GetBool("json")
			db, err := openGraph(cmd)
			if err != nil {
				return err
			}
			defer db.Close()
			res, err := db.Snapshot(cmd.Context(), graph.SnapshotOpts{IncludeExternal: includeExternal})
			if err != nil {
				return err
			}
			if asJSON {
				return graph.PrintSnapshotJSON(cmd.OutOrStdout(), res)
			}
			_, err = cmd.OutOrStdout().Write([]byte(fmt.Sprintf(
				"nodes %d edges %d communities %d (%dms)\n",
				res.Stats.Nodes, res.Stats.Edges, res.Stats.Communities, res.ElapsedMs)))
			return err
		},
	}
	cmd.Flags().Bool("json", false, "machine-readable output")
	cmd.Flags().Bool("include-external", false, "retain dangling ext:* edges")
	return cmd
}

func openGraph(cmd *cobra.Command) (*graph.DB, error) {
	return graph.Open(cmd.Context(), repoStartDir())
}

func graphReadFlags(cmd *cobra.Command) (budget, nodes int, snip bool) {
	budget, _ = cmd.Flags().GetInt("budget")
	nodes, _ = cmd.Flags().GetInt("nodes")
	snip, _ = cmd.Flags().GetBool("snip")
	return budget, nodes, snip
}

func addReadFlags(cmd *cobra.Command) {
	cmd.Flags().Int("budget", 4000, "token budget (<=16000)")
	cmd.Flags().Int("nodes", 40, "max node rows (<=200)")
	cmd.Flags().Bool("snip", false, "include source snippets")
	cmd.Flags().Bool("json", false, "machine-readable output")
}

func newGraphBuildCmd() *cobra.Command {
	var asJSON, fresh, checkFlag bool
	var jobs int
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Parse repo into graph.db (incremental; --check exits 2 when stale)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if checkFlag {
				return runGraphCheckCmd(cmd, asJSON)
			}
			if fresh {
				r, err := graph.FreshBuild(cmd.Context(), repoStartDir())
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintBuildJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintBuild(cmd.OutOrStdout(), r)
				return nil
			}
			db, err := openGraph(cmd)
			if err != nil {
				return err
			}
			defer db.Close()
			r, err := db.BuildWithOptions(cmd.Context(), graph.BuildOptions{Jobs: jobs})
			if err != nil {
				return err
			}
			if asJSON {
				return graph.PrintBuildJSON(cmd.OutOrStdout(), r)
			}
			graph.PrintBuild(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVar(&fresh, "fresh", false, "delete graph.db and rebuild from zero (v3 gate repair)")
	cmd.Flags().BoolVar(&checkFlag, "check", false, "report stale files and exit 2 when stale (CI hook, no writes)")
	cmd.Flags().IntVar(&jobs, "jobs", 0, "parse worker count (0 = auto NumCPU clamped to 4-16)")
	return cmd
}

func runGraphCheckCmd(cmd *cobra.Command, asJSON bool) error {
	db, err := openGraph(cmd)
	if err != nil {
		return err
	}
	defer db.Close()
	stale, err := db.CheckStale(cmd.Context())
	if err != nil {
		return err
	}
	if asJSON {
		if err := graph.PrintCheckJSON(cmd.OutOrStdout(), stale); err != nil {
			return err
		}
	} else {
		graph.PrintCheck(cmd.OutOrStdout(), stale)
	}
	if len(stale) > 0 {
		return &check.ExitError{Code: 2, Msg: "fabrik: graph is stale (run fabrik graph build)"}
	}
	return nil
}

func newGraphRepairFTSCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "repair-fts",
		Short: "Rebuild FTS5 + trigram seed tables from nodes (fixes drift/dropped tables)",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := openGraph(cmd)
			if err != nil {
				return err
			}
			defer db.Close()
			r, err := db.RepairFTS(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return graph.PrintRepairJSON(cmd.OutOrStdout(), r)
			}
			graph.PrintRepair(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newGraphStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Graph index health",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := graph.RepoStatus(cmd.Context(), repoStartDir())
			if err != nil {
				return err
			}
			if asJSON {
				return graph.PrintStatusJSON(cmd.OutOrStdout(), r)
			}
			graph.PrintStatus(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newGraphSmartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "smart <question>",
		Short: "One-call code lookup grouped by process+community (replaces query/explore/overview)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return clierr.Usage("fabrik: usage: fabrik graph smart <question>")
			}
			budget, nodes, snip := graphReadFlags(cmd)
			asJSON, _ := cmd.Flags().GetBool("json")
			db, err := openGraph(cmd)
			if err != nil {
				return err
			}
			defer db.Close()
			r, err := db.Smart(cmd.Context(), strings.Join(args, " "), graph.ReadOpts{Budget: budget, Nodes: nodes, Snip: snip})
			if err != nil {
				return err
			}
			if asJSON {
				return graph.PrintSmartJSON(cmd.OutOrStdout(), r)
			}
			graph.PrintSmart(cmd.OutOrStdout(), r)
			return nil
		},
	}
	addReadFlags(cmd)
	return cmd
}

func newGraphContext360Cmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "context360 <symbol>",
		Short: "Symbol bundle: file, callers, callees, community, processes, routes (replaces context/explain)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik graph context360 <symbol>")
			}
			budget, nodes, snip := graphReadFlags(cmd)
			asJSON, _ := cmd.Flags().GetBool("json")
			db, err := openGraph(cmd)
			if err != nil {
				return err
			}
			defer db.Close()
			r, err := db.Context360(cmd.Context(), args[0], graph.ReadOpts{Budget: budget, Nodes: nodes, Snip: snip})
			if err != nil {
				return err
			}
			if asJSON {
				return graph.PrintC360JSON(cmd.OutOrStdout(), r)
			}
			graph.PrintC360(cmd.OutOrStdout(), r)
			return nil
		},
	}
	addReadFlags(cmd)
	return cmd
}
