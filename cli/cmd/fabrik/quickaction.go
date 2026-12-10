package main

import (
	"context"
	"encoding/json"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

func runQuickAction(ctx context.Context, actionID, repo, issue string, dryRun bool) (map[string]any, error) {
	j, err := scheduler.RunQuickAction(ctx, actionID, repo, issue, dryRun)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": j.ID, "status": j.Status, "title": j.Title}, nil
}

func newQuickActionCmd() *cobra.Command {
	root := &cobra.Command{Use: "quick-action", Aliases: []string{"quickaction"}, Short: "Saved agent prompt buttons"}
	root.AddCommand(
		newQuickActionListCmd(), newQuickActionCreateCmd(), newQuickActionUpdateCmd(),
		newQuickActionArchiveCmd(), newQuickActionRestoreCmd(), newQuickActionRunCmd(),
	)
	return root
}

func newQuickActionListCmd() *cobra.Command {
	var asJSON, archived bool
	cmd := &cobra.Command{
		Use: "list", Short: "List quick actions",
		RunE: func(cmd *cobra.Command, args []string) error {
			list, err := canvasstore.ListQuickActions(cmd.Context(), archived)
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(list)
			}
			for _, a := range list {
				writeOut(cmd, "%s  %s  %s\n", a.ID, a.Name, a.TargetType)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVar(&archived, "archived", false, "include archived")
	return cmd
}

func newQuickActionCreateCmd() *cobra.Command {
	var asJSON bool
	var targetType, targetID, prompt string
	cmd := &cobra.Command{
		Use: "create [name]", Short: "Create quick action", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasstore.CreateQuickAction(cmd.Context(), canvasstore.QuickActionInput{
				Name: args[0], TargetType: targetType, TargetID: targetID, Prompt: prompt,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
			}
			writeOut(cmd, "%s  %s\n", a.ID, a.Name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&targetType, "target-type", "none", "target type none|agent|squad")
	cmd.Flags().StringVar(&targetID, "target-id", "", "target id")
	cmd.Flags().StringVar(&prompt, "prompt", "", "prompt")
	return cmd
}

func newQuickActionUpdateCmd() *cobra.Command {
	var asJSON bool
	var name, targetType, targetID, prompt string
	cmd := &cobra.Command{
		Use: "update [id]", Short: "Update quick action", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasstore.UpdateQuickAction(cmd.Context(), args[0], canvasstore.QuickActionInput{
				Name: name, TargetType: targetType, TargetID: targetID, Prompt: prompt,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
			}
			writeOut(cmd, "%s  %s\n", a.ID, a.Name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&name, "name", "", "new name")
	cmd.Flags().StringVar(&targetType, "target-type", "", "target type")
	cmd.Flags().StringVar(&targetID, "target-id", "", "target id")
	cmd.Flags().StringVar(&prompt, "prompt", "", "prompt")
	return cmd
}

func newQuickActionArchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use: "archive [id]", Short: "Archive quick action", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasstore.ArchiveQuickAction(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			writeOut(cmd, "%s  %s\n", a.ID, a.Name)
			return nil
		},
	}
}

func newQuickActionRestoreCmd() *cobra.Command {
	return &cobra.Command{
		Use: "restore [id]", Short: "Restore quick action", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasstore.RestoreQuickAction(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			writeOut(cmd, "%s  %s\n", a.ID, a.Name)
			return nil
		},
	}
}

func newQuickActionRunCmd() *cobra.Command {
	var asJSON, dryRun bool
	var repo, issue string
	cmd := &cobra.Command{
		Use: "run [id]", Short: "Run quick action", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if repo == "" || issue == "" {
				return clierr.Usage("fabrik: usage: fabrik quick-action run <id> --repo <path> --issue <id>")
			}
			j, err := runQuickAction(cmd.Context(), args[0], repo, issue, dryRun)
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(j)
			}
			writeOut(cmd, "%s  %s  %s\n", j["id"], j["status"], j["title"])
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "dry run")
	cmd.Flags().StringVar(&repo, "repo", "", "repo path")
	cmd.Flags().StringVar(&issue, "issue", "", "issue id")
	return cmd
}
