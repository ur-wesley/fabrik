package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

var nonSlugCharsRe = regexp.MustCompile(`[^a-z0-9]+`)

func newFlowCatalogCmd() *cobra.Command {
	var repoPath string
	cmd := &cobra.Command{
		Use:   "catalog",
		Short: "List available node kinds, subagents, skills, and presets",
		RunE: func(cmd *cobra.Command, args []string) error {
			cat, err := canvasapi.CanvasGetFlowCatalog(flowRepoRoot(repoPath))
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), cat)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Native Tools (%d):\n", len(cat.NativeTools)); err != nil {
				return err
			}
			for _, t := range cat.NativeTools {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "  %s\t%s\n", t.Kind, t.Title); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Agents (%d):\n", len(cat.Agents)); err != nil {
				return err
			}
			for _, a := range cat.Agents {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "  %s\t%s (%s)\n", a.ID, a.Title, a.ExecutionLane); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Skills (%d):\n", len(cat.Skills)); err != nil {
				return err
			}
			for _, s := range cat.Skills {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "  %s\t%s\n", s.ID, s.Title); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&repoPath, "repo", "", "repo path override")
	return cmd
}

func newFlowCreateCmd() *cobra.Command {
	var slug, desc, scope, fromPreset, filePath, repoPath string
	cmd := &cobra.Command{
		Use:   "create <title>",
		Short: "Create a new workflow blueprint (starter, cloned preset, or from YAML/JSON)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			title := strings.TrimSpace(args[0])
			repo := flowRepoRoot(repoPath)
			cleanScope := normalizeFlowScope(scope)

			var def flowcatalog.PresetDefinition
			switch {
			case strings.TrimSpace(filePath) != "":
				loaded, err := readFlowDefinitionFile(filePath)
				if err != nil {
					return err
				}
				def = loaded
				if title != "" {
					def.Title = title
				}
			case strings.TrimSpace(fromPreset) != "":
				if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
					return err
				}
				src, err := canvasapi.CanvasGetWorkflow(strings.TrimSpace(fromPreset), "")
				if err != nil {
					return err
				}
				loaded, err := scheduler.LoadWorkflowDefinition(src)
				if err != nil {
					return err
				}
				def = loaded
				def.Title = title
			default:
				def = starterFlowDefinition(title)
			}

			if strings.TrimSpace(slug) != "" {
				def.Slug = slugifyFlowTitle(slug)
			} else if strings.TrimSpace(def.Slug) == "" || strings.TrimSpace(fromPreset) != "" {
				def.Slug = slugifyFlowTitle(def.Title)
			}
			if def.Slug == "" {
				return fmt.Errorf("fabrik: could not derive valid slug from %q", title)
			}
			if strings.TrimSpace(def.ID) == "" || strings.TrimSpace(fromPreset) != "" {
				def.ID = "flow-" + def.Slug
			}
			if strings.TrimSpace(desc) != "" {
				def.Description = strings.TrimSpace(desc)
			}

			if rep := canvasapi.CanvasValidateWorkflow(def); !rep.Valid {
				return fmt.Errorf("fabrik: validation failed: %s", rep.Errors[0].Message)
			}
			saved, err := canvasapi.CanvasSaveWorkflow("", repo, def, cleanScope)
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), saved)
			}
			if _, saveErr := fmt.Fprintf(
				cmd.OutOrStdout(), "Created %s (%s) -> %s\n",
				saved.Slug, saved.Scope, saved.YAMLPath,
			); saveErr != nil {
				return saveErr
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "workflow slug (defaults to slugified title)")
	cmd.Flags().StringVar(&desc, "desc", "", "workflow description")
	cmd.Flags().StringVar(&scope, "scope", canvasstore.WorkflowScopeRepo, "repo|global")
	cmd.Flags().StringVar(&fromPreset, "from-preset", "", "clone an existing preset or workflow slug")
	cmd.Flags().StringVar(&filePath, "file", "", "load nodes/edges from YAML or JSON file")
	cmd.Flags().StringVar(&repoPath, "repo", "", "repo path override")
	return cmd
}

func newFlowSaveCmd() *cobra.Command {
	var scope, repoPath string
	cmd := &cobra.Command{
		Use:   "save <file.yaml|json>",
		Short: "Validate and save a workflow blueprint file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			def, err := readFlowDefinitionFile(args[0])
			if err != nil {
				return err
			}
			if rep := canvasapi.CanvasValidateWorkflow(def); !rep.Valid {
				return fmt.Errorf("fabrik: validation failed: %s", rep.Errors[0].Message)
			}
			saved, err := canvasapi.CanvasSaveWorkflow("", flowRepoRoot(repoPath), def, normalizeFlowScope(scope))
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), saved)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Saved %s (%s)\n", saved.Slug, saved.YAMLPath); err != nil {
				return err
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&scope, "scope", canvasstore.WorkflowScopeRepo, "repo|global")
	cmd.Flags().StringVar(&repoPath, "repo", "", "repo path override")
	return cmd
}

func newFlowValidateCmd() *cobra.Command {
	var filePath string
	cmd := &cobra.Command{
		Use:   "validate [<slug>]",
		Short: "Validate a workflow blueprint or file",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			def, err := loadFlowValidateDefinition(cmd, filePath, args)
			if err != nil {
				return err
			}
			rep := canvasapi.CanvasValidateWorkflow(def)
			if canvasWantsJSON(cmd) {
				if err := encodeFlowJSON(cmd.OutOrStdout(), rep); err != nil {
					return err
				}
			} else if err := printFlowValidation(cmd, rep); err != nil {
				return err
			}
			if !rep.Valid {
				return fmt.Errorf("fabrik: workflow validation failed (%d error(s))", len(rep.Errors))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&filePath, "file", "", "YAML or JSON blueprint file to validate")
	return cmd
}

func loadFlowValidateDefinition(
	cmd *cobra.Command, filePath string, args []string,
) (flowcatalog.PresetDefinition, error) {
	if strings.TrimSpace(filePath) != "" {
		return readFlowDefinitionFile(filePath)
	}
	if len(args) == 1 {
		if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
			return flowcatalog.PresetDefinition{}, err
		}
		w, err := canvasapi.CanvasGetWorkflow(args[0], "")
		if err != nil {
			return flowcatalog.PresetDefinition{}, err
		}
		return scheduler.LoadWorkflowDefinition(w)
	}
	return flowcatalog.PresetDefinition{}, fmt.Errorf("fabrik: provide a workflow <slug> or --file <path>")
}

func printFlowValidation(cmd *cobra.Command, rep canvasapi.FlowValidationReport) error {
	if rep.Valid {
		if _, err := fmt.Fprintf(
			cmd.OutOrStdout(), "Valid (%d warning(s))\n", len(rep.Warnings),
		); err != nil {
			return err
		}
	}
	for _, e := range rep.Errors {
		if _, err := fmt.Fprintf(
			cmd.OutOrStdout(), "ERROR [%s] %s\n", e.Code, e.Message,
		); err != nil {
			return err
		}
	}
	for _, w := range rep.Warnings {
		if _, err := fmt.Fprintf(
			cmd.OutOrStdout(), "WARN  [%s] %s\n", w.Code, w.Message,
		); err != nil {
			return err
		}
	}
	return nil
}

func newFlowSyncCmd() *cobra.Command {
	var repoPath string
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync .fabrik/flows/*.yaml blueprints into the local store",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
				return err
			}
			synced, err := canvasapi.CanvasSyncRepoFlows(flowRepoRoot(repoPath), "")
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), synced)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Synced %d repo flow(s)\n", len(synced)); err != nil {
				return err
			}
			for _, w := range synced {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "  %s\t%s\n", w.Slug, w.YAMLPath); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&repoPath, "repo", "", "repo path override")
	return cmd
}

func newFlowDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete <slug-or-id>",
		Short: "Delete a custom workflow blueprint",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := strings.TrimSpace(args[0])
			w, err := canvasapi.CanvasGetWorkflow(target, "")
			if err != nil {
				w, err = canvasstore.GetWorkflowByID(cmd.Context(), target)
				if err != nil {
					return err
				}
			}
			if w.Scope == canvasstore.WorkflowScopePreset {
				return fmt.Errorf("fabrik: cannot delete built-in preset %q", w.Slug)
			}
			if err := canvasapi.CanvasDeleteWorkflow(w.ID); err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), map[string]any{"deleted": true, "id": w.ID, "slug": w.Slug})
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Deleted %s (%s)\n", w.Slug, w.ID); err != nil {
				return err
			}
			return nil
		},
	}
	return cmd
}

func newFlowRunsCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "runs <slug>",
		Short: "List recent runs for a workflow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
				return err
			}
			w, err := canvasapi.CanvasGetWorkflow(args[0], "")
			if err != nil {
				return err
			}
			runs, err := canvasapi.CanvasListWorkflowRuns(w.ID, limit)
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), runs)
			}
			for _, r := range runs {
				if _, runsErr := fmt.Fprintf(
					cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n",
					r.ID, r.Status, r.TriggerRef, r.CreatedAt,
				); runsErr != nil {
					return runsErr
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 15, "max runs to show")
	return cmd
}

func newFlowResumeCmd() *cobra.Command {
	var choice string
	cmd := &cobra.Command{
		Use:   "resume <run-id>",
		Short: "Resume a workflow run paused at a Human CTA node",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c := strings.ToLower(strings.TrimSpace(choice))
			if c != "approve" && c != "review" && c != "stop" {
				return fmt.Errorf("fabrik: --choice must be approve|review|stop (got %q)", choice)
			}
			if err := canvasapi.CanvasResumeWorkflowRun(args[0], c); err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), map[string]any{"resumed": true, "run_id": args[0], "choice": c})
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Resumed %s with choice %s\n", args[0], c); err != nil {
				return err
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&choice, "choice", "approve", "approve|review|stop")
	return cmd
}

func normalizeFlowScope(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case canvasstore.WorkflowScopeGlobal:
		return canvasstore.WorkflowScopeGlobal
	default:
		return canvasstore.WorkflowScopeRepo
	}
}

func slugifyFlowTitle(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = nonSlugCharsRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func starterFlowDefinition(title string) flowcatalog.PresetDefinition {
	slug := slugifyFlowTitle(title)
	if slug == "" {
		slug = "custom-flow"
	}
	return flowcatalog.PresetDefinition{
		ID:          "flow-" + slug,
		Slug:        slug,
		Title:       title,
		Description: "Custom Fabrik workflow blueprint.",
		Category:    "Custom",
		Nodes: []flowcatalog.PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.manual",
				Title:       "Manual Start",
				Description: "Starts this flow from Flow Studio or fabrik flow run.",
				Position:    map[string]float64{"x": 80, "y": 176},
			},
			{
				ID:          "n_gate",
				Kind:        "control.quality_gate",
				Title:       "Repo Quality Gate",
				Description: "Runs auto-detected local CI checks.",
				Position:    map[string]float64{"x": 384, "y": 176},
				Config:      map[string]any{"auto_detect": true, "profile": "full", "max_retries": 0},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_gate", ToPort: "in"},
		},
	}
}

func readFlowDefinitionFile(path string) (flowcatalog.PresetDefinition, error) {
	//nolint:gosec // G304: path comes from explicit --file flag, user-intended file read.
	b, err := os.ReadFile(path)
	if err != nil {
		return flowcatalog.PresetDefinition{}, err
	}
	var def flowcatalog.PresetDefinition
	if strings.EqualFold(filepath.Ext(path), ".json") {
		if err := json.Unmarshal(b, &def); err != nil {
			return flowcatalog.PresetDefinition{}, fmt.Errorf("%s: %w", path, err)
		}
	} else {
		if err := yaml.Unmarshal(b, &def); err != nil {
			return flowcatalog.PresetDefinition{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	if strings.TrimSpace(def.Slug) == "" {
		def.Slug = slugifyFlowTitle(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	}
	if strings.TrimSpace(def.Title) == "" {
		def.Title = def.Slug
	}
	if strings.TrimSpace(def.ID) == "" && def.Slug != "" {
		def.ID = "flow-" + def.Slug
	}
	return def, nil
}
