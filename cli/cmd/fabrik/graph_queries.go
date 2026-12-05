package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

// runGraphRead opens the graph DB once and runs fn with shared read flags.
func runGraphRead(
	cmd *cobra.Command,
	fn func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error,
) error {
	budget, nodes, _ := graphReadFlags(cmd)
	asJSON := getBoolFlag(cmd, "json")
	db, err := openGraph(cmd)
	if err != nil {
		return err
	}
	defer closeQuiet(db)
	return fn(db, graph.ReadOpts{Budget: budget, Nodes: nodes}, asJSON)
}

func newGraphImpactCmd() *cobra.Command {
	var depth int
	cmd := &cobra.Command{
		Use:   "impact <symbol>",
		Short: "Blast radius of a symbol, depth-grouped with amb flags",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik graph impact <symbol>")
			}
			return runGraphRead(cmd, func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error {
				r, err := db.Impact(cmd.Context(), args[0], depth, opts)
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintImpactJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintImpact(cmd.OutOrStdout(), r)
				return nil
			})
		},
	}
	addReadFlags(cmd)
	cmd.Flags().IntVar(&depth, "depth", 3, "walk depth (<=10)")
	return cmd
}

func newGraphTraceCmd() *cobra.Command {
	var via string
	cmd := &cobra.Command{
		Use:   "trace <from> <to>",
		Short: "Directed path with per-hop confidence (replaces path)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return clierr.Usage("fabrik: usage: fabrik graph trace <from> <to> [--via <symbol>]")
			}
			return runGraphRead(cmd, func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error {
				r, err := db.Trace(cmd.Context(), args[0], args[1], via, opts)
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintTraceJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintTrace(cmd.OutOrStdout(), r)
				return nil
			})
		},
	}
	addReadFlags(cmd)
	cmd.Flags().StringVar(&via, "via", "", "force path through symbol (k=2 alt disabled with --via)")
	return cmd
}

func newGraphDetectChangesCmd() *cobra.Command {
	var ref string
	cmd := &cobra.Command{
		Use:   "detect-changes",
		Short: "Map git diff to symbols+processes+communities",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGraphRead(cmd, func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error {
				r, err := db.DetectChanges(cmd.Context(), ref, opts)
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintDetectJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintDetect(cmd.OutOrStdout(), r)
				return nil
			})
		},
	}
	addReadFlags(cmd)
	cmd.Flags().StringVar(&ref, "ref", "HEAD", "git diff base ref")
	return cmd
}

func newGraphRenameCmd() *cobra.Command {
	var includeGods bool
	cmd := &cobra.Command{
		Use:   "rename <symbol>",
		Short: "Dry-run rename: every occurrence, godnode refusal unless --include-gods",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik graph rename <symbol>")
			}
			return runGraphRead(cmd, func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error {
				r, err := db.Rename(cmd.Context(), args[0], includeGods, opts)
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintRenameJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintRename(cmd.OutOrStdout(), r)
				return nil
			})
		},
	}
	addReadFlags(cmd)
	cmd.Flags().BoolVar(&includeGods, "include-gods", false, "list godnode occurrences instead of refusing")
	return cmd
}

func newGraphRouteMapCmd() *cobra.Command {
	var framework string
	cmd := &cobra.Command{
		Use:   "route-map",
		Short: "Dump routes joined to handlers+processes",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGraphRead(cmd, func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error {
				r, err := db.RouteMap(cmd.Context(), framework, opts)
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintRouteMapJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintRouteMap(cmd.OutOrStdout(), r)
				return nil
			})
		},
	}
	addReadFlags(cmd)
	cmd.Flags().StringVar(&framework, "framework", "", "filter by framework")
	return cmd
}

func newGraphCypherCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "cypher <query>",
		Short: "Read-only cypher-lite: MATCH ... RETURN ... LIMIT n (mandatory)",
		Long: `Read-only cypher-lite (spec 4.8). Subset grammar:

  MATCH (a:Kind {name:"x"})-[e:calls|references]->(b) [WHERE ...] RETURN a,b LIMIT n

Node patterns bind label Kind (+ optional {name:".."} / {id:".."}).
Edge patterns bind one of calls|references|member|contains|imports|
inherits|implements (or * for any). Anything else (CREATE/SET/DELETE/
MERGE/semicolons/missing LIMIT) errors naming the offending clause.
LIMIT is mandatory (default 50, max 200; --limit overrides the query
LIMIT when smaller). WHERE supports AND of var.prop = "lit" /
var.prop CONTAINS "lit".`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return clierr.Usage("fabrik: usage: fabrik graph cypher <query>")
			}
			return runGraphRead(cmd, func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error {
				q := strings.Join(args, " ")
				r, err := db.Cypher(cmd.Context(), q, limit, opts)
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintCypherJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintCypher(cmd.OutOrStdout(), r)
				return nil
			})
		},
	}
	addReadFlags(cmd)
	cmd.Flags().IntVar(&limit, "limit", 50, "row cap (<=200, overrides query LIMIT when smaller)")
	return cmd
}

func newGraphGodNodesCmd() *cobra.Command {
	var top int
	cmd := &cobra.Command{
		Use:   "god-nodes",
		Short: "Flagged hubs with in/out degree and pagerank",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGraphRead(cmd, func(db *graph.DB, opts graph.ReadOpts, asJSON bool) error {
				r, err := db.Gods(cmd.Context(), top, opts)
				if err != nil {
					return err
				}
				if asJSON {
					return graph.PrintGodsJSON(cmd.OutOrStdout(), r)
				}
				graph.PrintGods(cmd.OutOrStdout(), r)
				return nil
			})
		},
	}
	addReadFlags(cmd)
	cmd.Flags().IntVar(&top, "top", 20, "hub count (<=200)")
	return cmd
}
