package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func newFlowCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "flow",
		Short: "Visual workflow blueprints (Flow Studio)",
	}
	root.PersistentFlags().Bool("json", false, "machine-readable JSON output")
	root.AddCommand(
		newFlowListCmd(),
		newFlowShowCmd(),
		newFlowRunCmd(),
		newFlowConnectorsCmd(),
		newFlowCatalogCmd(),
		newFlowCreateCmd(),
		newFlowSaveCmd(),
		newFlowValidateCmd(),
		newFlowSyncCmd(),
		newFlowDeleteCmd(),
		newFlowRunsCmd(),
		newFlowResumeCmd(),
		newFlowEnableCmd(true),
		newFlowEnableCmd(false),
		newFlowDaemonCmd(),
		newFlowHooksCmd(),
		newFlowTriggerCmd(),
	)
	return root
}

func newFlowListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List workflow blueprints",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
				return err
			}
			list, err := canvasapi.CanvasListWorkflows("")
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), list)
			}
			for _, w := range list {
				desc := strings.TrimSpace(w.Description)
				if desc != "" {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n", w.Slug, w.Scope, w.Title, desc); err != nil {
						return err
					}
				} else {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", w.Slug, w.Scope, w.Title); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
	return cmd
}

func newFlowShowCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show <slug>",
		Short: "Show one workflow blueprint",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
				return err
			}
			w, err := canvasapi.CanvasGetWorkflow(args[0], "")
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), w)
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), w.Title); err != nil {
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), w.Description); err != nil {
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), w.DefinitionJSON); err != nil {
				return err
			}
			return nil
		},
	}
	return cmd
}

func newFlowRunCmd() *cobra.Command {
	var issueID string
	var repoPath string
	var dryRun bool
	var rawInputs []string
	cmd := &cobra.Command{
		Use:   "run <slug>",
		Short: "Run a workflow headlessly (sandbox nodes skipped)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
				return err
			}
			inputs, err := parseFlowCLIInputs(rawInputs)
			if err != nil {
				return err
			}
			w, err := canvasapi.CanvasGetWorkflow(args[0], "")
			if err != nil {
				return err
			}
			def, err := scheduler.LoadWorkflowDefinition(w)
			if err != nil {
				return err
			}
			if rep := canvasapi.CanvasValidateWorkflow(def); !rep.Valid {
				return fmt.Errorf("fabrik: invalid workflow %q: %s", w.Slug, rep.Errors[0].Message)
			}
			repoPath = flowRepoRoot(repoPath)
			run, err := canvasstore.CreateWorkflowRun(cmd.Context(), w.ID, repoPath, "manual", issueID, "")
			if err != nil {
				return err
			}
			jsonOut := canvasWantsJSON(cmd)
			var runner scheduler.SubagentRunner
			if !dryRun {
				runner = canvasapi.RunWorkflowSubagent
			}
			engine := &scheduler.WorkflowEngine{
				Pool:           scheduler.NewParallelPool(4),
				Fallback:       true,
				SubagentRunner: runner,
				Emit: func(ev scheduler.WorkflowEvent) {
					emitFlowEvent(cmd, jsonOut, run.ID, ev)
				},
			}
			if statusErr := canvasstore.UpdateWorkflowRunStatus(
				cmd.Context(), run.ID, "running", "", false,
			); statusErr != nil {
				return statusErr
			}
			err = engine.Run(cmd.Context(), def, scheduler.WorkflowRunOptions{
				RunID:       run.ID,
				RepoPath:    repoPath,
				IssueID:     issueID,
				TriggerKind: "trigger.manual",
				Inputs:      inputs,
				DryRun:      dryRun,
			})
			status := "passed"
			if err != nil {
				status = "failed"
				if strings.Contains(err.Error(), "paused at human CTA") {
					status = "waiting_human"
				}
			}
			if updateErr := canvasstore.UpdateWorkflowRunStatus(
				cmd.Context(), run.ID, status, "", status != "waiting_human",
			); updateErr != nil && err == nil {
				return updateErr
			}
			if jsonOut {
				if jerr := encodeFlowJSON(cmd.OutOrStdout(), map[string]any{
					"run_id": run.ID,
					"status": status,
					"ok":     err == nil,
					"error":  errString(err),
				}); jerr != nil {
					return jerr
				}
			}
			return err
		},
	}
	cmd.Flags().StringVar(&issueID, "issue", "", "issue id for triggers and issue_ops nodes")
	cmd.Flags().StringVar(&repoPath, "repo", "", "repo path override")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "compile subagent prompts without invoking ACP providers")
	cmd.Flags().StringArrayVar(&rawInputs, "input", nil, "workflow_dispatch input (key=value)")
	return cmd
}

func newFlowConnectorsCmd() *cobra.Command {
	var discover bool
	cmd := &cobra.Command{
		Use:   "connectors",
		Short: "List discovered MCP connectors",
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = discover
			list, err := canvasapi.CanvasDiscoverMCPConnectors("")
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), list)
			}
			for _, s := range list {
				if _, listErr := fmt.Fprintf(
					cmd.OutOrStdout(), "%s\t%s\t%s\n",
					s.Name, s.Source, strings.Join(s.Command, " "),
				); listErr != nil {
					return listErr
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&discover, "discover", true, "refresh discovery (default true)")
	return cmd
}

func flowRepoRoot(override string) string {
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override)
	}
	if root, ok := store.RepoRoot("."); ok {
		return root
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func encodeFlowJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func emitFlowEvent(cmd *cobra.Command, jsonOut bool, runID string, ev scheduler.WorkflowEvent) {
	if !jsonOut {
		if _, emitErr := fmt.Fprintf(
			cmd.ErrOrStderr(), "[%s] %s (%s)\n", ev.Status, ev.NodeID, ev.NodeKind,
		); emitErr != nil {
			log.Printf("flow emit: %v", emitErr)
		}
	}
	if ev.Status == scheduler.StepStatusRunning {
		return
	}
	outJSON, marshalErr := json.Marshal(ev.Output)
	if marshalErr != nil {
		log.Printf("flow marshal output: %v", marshalErr)
		outJSON = []byte("{}")
	}
	if recordErr := canvasstore.UpsertWorkflowStepRun(
		context.Background(),
		canvasstore.WorkflowStepRun{
			RunID:      runID,
			NodeID:     ev.NodeID,
			NodeKind:   ev.NodeKind,
			Title:      ev.Title,
			Status:     ev.Status,
			Attempt:    ev.Attempt,
			OutputJSON: string(outJSON),
			ErrorText:  ev.Message,
			StartedAt:  ev.Output.StartedAt,
			FinishedAt: ev.Output.FinishedAt,
		},
	); recordErr != nil {
		log.Printf("flow record step: %v", recordErr)
	}
}
