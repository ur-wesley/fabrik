package main

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

var observationIDRe = regexp.MustCompile(`^o-[0-9a-f]+$`)

func newMemCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "mem",
		Short: "Machine-wide memory (SQLite)",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			autoImportRepo(cmd)
			return nil
		},
	}
	root.AddCommand(
		newMemCheckCmd(),
		newMemContextCmd(),
		newMemListCmd(),
		newMemSearchCmd(),
		newMemSaveCmd(),
		newMemGetCmd(),
		newMemSessionCmd(),
		newMemExportCmd(),
		newMemUpdateCmd(),
		newMemDeleteCmd(),
		newMemTimelineCmd(),
		newMemSavePromptCmd(),
		newMemSuggestTopicKeyCmd(),
		newMemStatsCmd(),
		newMemCurrentProjectCmd(),
	)
	return root
}

func newMemExportCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export observations JSONL snapshot",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := export.Observations(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]interface{}{
					"observations":      res.Count,
					"path_observations": res.Path,
				})
			}
			writeOut(cmd, "exported %d observations\n", res.Count)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newMemCheckCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Report memory.db health",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := memory.Check(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintCheckJSON(cmd.OutOrStdout(), r)
			}
			memory.PrintCheck(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newMemContextCmd() *cobra.Command {
	var asJSON bool
	var project, scope string
	cmd := &cobra.Command{
		Use:   "context",
		Short: "Load memory context for agents",
		RunE: func(cmd *cobra.Command, args []string) error {
			switch scope {
			case "", "project", "personal":
			default:
				return clierr.Usage("fabrik: --scope must be project|personal")
			}
			r, err := memory.Context(cmd.Context(), memory.ContextOptions{Project: project, Scope: scope})
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintContextJSON(cmd.OutOrStdout(), r)
			}
			memory.PrintContext(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&project, "project", "", "filter observations to this repo path label")
	cmd.Flags().StringVar(&scope, "scope", "", "project|personal (v1: same table, personal reserved)")
	return cmd
}

func newMemListCmd() *cobra.Command {
	var asJSON bool
	var limit, offset int
	var project, kind string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List observations (paged)",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := memory.List(cmd.Context(), memory.ListOptions{
				Project: project, Kind: kind, Limit: limit, Offset: offset,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintListJSON(cmd.OutOrStdout(), r)
			}
			memory.PrintList(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().IntVar(&limit, "limit", 40, "max results (1-100)")
	cmd.Flags().IntVar(&offset, "offset", 0, "skip first N results")
	cmd.Flags().StringVar(&project, "project", "", "filter observations to this repo path label")
	cmd.Flags().StringVar(&kind, "kind", "", "filter observations to this kind")
	return cmd
}

func newMemSearchCmd() *cobra.Command {
	var asJSON bool
	var limit, offset int
	var project, kind string
	var allProjects bool
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search observations",
		RunE: func(cmd *cobra.Command, args []string) error {
			query := strings.Join(args, " ")
			obs, err := memory.Search(cmd.Context(), memory.SearchOptions{
				Query: query, Limit: limit, Offset: offset, Project: project, Kind: kind, AllProjects: allProjects,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintSearchJSON(cmd.OutOrStdout(), obs)
			}
			memory.PrintSearch(cmd.OutOrStdout(), obs)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().IntVar(&limit, "limit", 20, "max results (1-100)")
	cmd.Flags().IntVar(&offset, "offset", 0, "skip first N results")
	cmd.Flags().StringVar(&project, "project", "", "filter observations to this repo path label")
	cmd.Flags().StringVar(&kind, "kind", "", "filter observations to this kind")
	cmd.Flags().BoolVar(&allProjects, "all-projects", true, "search all projects when --project is omitted")
	return cmd
}

func newMemSaveCmd() *cobra.Command {
	var asJSON bool
	var title, body, kind, symbolID, topicKey, capturePrompt string
	cmd := &cobra.Command{
		Use:   "save",
		Short: "Save an observation",
		RunE: func(cmd *cobra.Command, args []string) error {
			o, err := memory.Save(cmd.Context(), memory.SaveOptions{
				Title: title, Body: body, Kind: kind, SymbolID: symbolID, Cwd: repoStartDir(),
				TopicKey: topicKey, CapturePrompt: capturePrompt,
			})
			if err != nil {
				return err
			}
			publishMemoryRepo()
			if asJSON {
				return memory.PrintObservationJSON(cmd.OutOrStdout(), o)
			}
			writeOut(cmd, "%s  %s\n", o.ID, o.Title)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&title, "title", "", "observation title")
	cmd.Flags().StringVar(&body, "body", "", "observation body")
	cmd.Flags().StringVar(&kind, "kind", "discovery", "decision|bugfix|pattern|discovery|handoff")
	cmd.Flags().StringVar(&symbolID, "symbol-id", "", "optional sym:… id")
	cmd.Flags().StringVar(&topicKey, "topic-key", "", "optional topic key")
	cmd.Flags().StringVar(&capturePrompt, "capture-prompt", "", "optional prompt body")
	mustMarkRequired(cmd, "title")
	mustMarkRequired(cmd, "body")
	return cmd
}

func newMemGetCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "get <id>",
		Short: "Get observation by id",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if !observationIDRe.MatchString(id) {
				return clierr.Usage("fabrik: observation id must match o-<hex>")
			}
			o, err := memory.Get(cmd.Context(), id)
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintGetJSON(cmd.OutOrStdout(), o)
			}
			memory.PrintGet(cmd.OutOrStdout(), o)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}
