package main

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

func newIssueWakeupCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "wakeup",
		Short: "Issue wakeups (time, event & barrier rules)",
	}
	root.AddCommand(newIssueWakeupCreateCmd())
	root.AddCommand(newIssueWakeupListCmd())
	root.AddCommand(newIssueWakeupGetCmd())
	root.AddCommand(newIssueWakeupRunsCmd())
	root.AddCommand(newIssueWakeupDisableCmd())
	root.AddCommand(newIssueWakeupEnableCmd())
	root.AddCommand(newIssueWakeupTriggerCmd())
	root.AddCommand(newIssueWakeupDeleteCmd())
	root.AddCommand(newIssueWakeupCheckinCmd())
	return root
}

func repoPathFor(cmd *cobra.Command) string {
	if repoDirFlag != "" {
		return repoDirFlag
	}
	if root := repoRootIfAny(); root != "" {
		return root
	}
	return repoStartDir()
}

func printWakeupJSON(cmd *cobra.Command, v any) error {
	return json.NewEncoder(cmd.OutOrStdout()).Encode(v)
}

func newIssueWakeupCreateCmd() *cobra.Command {
	var asJSON bool
	var kind, triggerConfig, instruction, agentID, squadID, maxFires, nextFireAt, expiresAt, onTimeout string
	var maxFiresN int
	var systemRule bool
	cmd := &cobra.Command{
		Use:   "create [issue-id]",
		Short: "Create a wakeup rule",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup create <issue-id> --kind <kind> --config '{}'")
			}
			if strings.TrimSpace(kind) == "" {
				return clierr.Usage("fabrik: --kind is required " +
					"(at|every|cron|event|until_status|until_children_done|until_blockers_cleared)")
			}
			cfg := strings.TrimSpace(triggerConfig)
			if cfg == "" {
				cfg = "{}"
			}
			w, err := canvasapi.CreateIssueWakeup(cmd.Context(), canvasstore.IssueWakeupInput{
				RepoPath: repoPathFor(cmd), IssueID: strings.TrimSpace(args[0]),
				AgentID: agentID, SquadID: squadID, Kind: kind, TriggerConfigJSON: cfg,
				Instruction: instruction, SystemRule: systemRule, MaxFires: maxFiresN,
				NextFireAt: nextFireAt, ExpiresAt: expiresAt, OnTimeout: onTimeout,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return printWakeupJSON(cmd, w)
			}
			writeOut(cmd, "%s %s %s\n", w.ID, w.Kind, w.IssueID)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&kind, "kind", "", "wakeup kind")
	cmd.Flags().StringVar(&triggerConfig, "config", "{}", "trigger config JSON")
	cmd.Flags().StringVar(&instruction, "instruction", "", "wakeup instruction")
	cmd.Flags().StringVar(&agentID, "agent", "", "agent id/slug")
	cmd.Flags().StringVar(&squadID, "squad", "", "squad id/slug")
	cmd.Flags().IntVar(&maxFiresN, "max-fires", 0, "max fires")
	cmd.Flags().StringVar(&nextFireAt, "next-fire-at", "", "next fire time")
	cmd.Flags().StringVar(&expiresAt, "expires-at", "", "expiry time")
	cmd.Flags().StringVar(&onTimeout, "on-timeout", "wake", "on timeout (wake|end)")
	cmd.Flags().BoolVar(&systemRule, "system", false, "mark as system rule")
	_ = maxFires
	return cmd
}

func newIssueWakeupListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list [issue-id]",
		Short: "List wakeups",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup list <issue-id>")
			}
			ws, err := canvasapi.ListIssueWakeups(cmd.Context(), repoPathFor(cmd), strings.TrimSpace(args[0]))
			if err != nil {
				return err
			}
			if asJSON {
				return printWakeupJSON(cmd, ws)
			}
			for _, w := range ws {
				writeOut(cmd, "%s %s enabled=%v fires=%d next=%s\n", w.ID, w.Kind, w.Enabled, w.FireCount, w.NextFireAt)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newIssueWakeupGetCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "get [wakeup-id]",
		Short: "Show one wakeup",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup get <wakeup-id>")
			}
			w, err := canvasapi.GetIssueWakeup(cmd.Context(), strings.TrimSpace(args[0]))
			if err != nil {
				return err
			}
			if asJSON {
				return printWakeupJSON(cmd, w)
			}
			writeOut(cmd, "%s %s %s\n", w.ID, w.Kind, w.IssueID)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newIssueWakeupRunsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "runs [wakeup-id]",
		Short: "List wakeup runs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup runs <wakeup-id>")
			}
			runs, err := canvasapi.ListWakeupRuns(cmd.Context(), strings.TrimSpace(args[0]))
			if err != nil {
				return err
			}
			if asJSON {
				return printWakeupJSON(cmd, runs)
			}
			for _, r := range runs {
				writeOut(cmd, "%s %s %s\n", r.ID, r.Outcome, r.CreatedAt)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func wakeupToggleCmd(use string, enabled bool) *cobra.Command {
	var asJSON bool
	return &cobra.Command{
		Use:   use + " [wakeup-id]",
		Short: use + " a wakeup",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup " + use + " <wakeup-id>")
			}
			w, err := canvasapi.ToggleIssueWakeup(cmd.Context(), strings.TrimSpace(args[0]), enabled)
			if err != nil {
				return err
			}
			if asJSON {
				return printWakeupJSON(cmd, w)
			}
			writeOut(cmd, "%s enabled=%v\n", w.ID, w.Enabled)
			return nil
		},
	}
}

func newIssueWakeupDisableCmd() *cobra.Command {
	c := wakeupToggleCmd("disable", false)
	c.Flags().Bool("json", false, "machine-readable output")
	return c
}

func newIssueWakeupEnableCmd() *cobra.Command {
	c := wakeupToggleCmd("enable", true)
	c.Flags().Bool("json", false, "machine-readable output")
	return c
}

func newIssueWakeupTriggerCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "trigger [wakeup-id]",
		Short: "Fire a wakeup now",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup trigger <wakeup-id>")
			}
			w, err := canvasapi.GetIssueWakeup(cmd.Context(), strings.TrimSpace(args[0]))
			if err != nil {
				return err
			}
			evs, err := triggerWakeupNow(cmd.Context(), w)
			if err != nil {
				return err
			}
			if asJSON {
				return printWakeupJSON(cmd, evs)
			}
			writeOut(cmd, "triggered %d\n", len(evs))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func triggerWakeupNow(ctx context.Context, w canvasstore.IssueWakeup) ([]scheduler.WakeupEvent, error) {
	job, err := scheduler.EnqueueWakeupNow(ctx, w)
	if err != nil {
		return nil, err
	}
	// Best-effort audit record: the wakeup already fired, so a missing run record
	// must not fail the caller.
	//nolint:errcheck // best-effort audit record
	_, _ = canvasstore.RecordWakeupRun(ctx, w.ID, job.ID, "triggered_manual", "")
	return []scheduler.WakeupEvent{{Wakeup: w, Job: job}}, nil
}

func newIssueWakeupDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete [wakeup-id]",
		Short: "Delete a wakeup",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup delete <wakeup-id>")
			}
			return canvasapi.DeleteIssueWakeup(cmd.Context(), strings.TrimSpace(args[0]))
		},
	}
	return cmd
}

func newIssueWakeupCheckinCmd() *cobra.Command {
	var asJSON bool
	var note string
	cmd := &cobra.Command{
		Use:   "checkin [wakeup-id]",
		Short: "Silent check-in (no issue comment)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik issue wakeup checkin <wakeup-id> --note <text>")
			}
			r, err := canvasapi.RecordWakeupCheckin(cmd.Context(), strings.TrimSpace(args[0]), note)
			if err != nil {
				return err
			}
			if asJSON {
				return printWakeupJSON(cmd, r)
			}
			writeOut(cmd, "%s %s\n", r.ID, r.Outcome)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&note, "note", "", "check-in note")
	return cmd
}
