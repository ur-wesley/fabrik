package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/usage"
)

func newUsageCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Record and summarize agent usage stats",
	}
	cmd.AddCommand(newUsageRecordCmd(), newUsageHookCmd(), newUsageSummaryCmd(), newUsageProvidersCmd())
	return cmd
}

func newUsageHookCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "hook <host> <event>",
		Short: "Handle a host plugin usage event (JSON on stdin)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return usage.Hook(cmd.Context(), args[0], args[1], os.Stdin)
		},
	}
}

func newUsageRecordCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "record",
		Short: "Append one usage event from JSON on stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			return usage.RecordFromReader(cmd.Context(), os.Stdin)
		},
	}
}

func newUsageSummaryCmd() *cobra.Command {
	var sessionID, project string
	var jsonOut bool
	c := &cobra.Command{
		Use:   "summary",
		Short: "Summarize usage events",
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := usage.SummaryQuery(cmd.Context(), usage.SummaryOptions{
				SessionID: sessionID,
				Project:   project,
			})
			if err != nil {
				return err
			}
			if jsonOut {
				return usage.PrintSummaryJSON(cmd.OutOrStdout(), s)
			}
			return usage.PrintSummaryText(cmd.OutOrStdout(), s)
		},
	}
	c.Flags().StringVar(&sessionID, "session", "", "Fabrik session id")
	c.Flags().StringVar(&project, "project", "", "project root path")
	c.Flags().BoolVar(&jsonOut, "json", false, "JSON output")
	return c
}

func newUsageProvidersCmd() *cobra.Command {
	var force bool
	var jsonOut bool
	c := &cobra.Command{
		Use:   "providers",
		Short: "Check auth, tier, and usage across configured ACP providers",
		RunE: func(cmd *cobra.Command, args []string) error {
			report, err := canvasapi.GetACPProviderUsage(force, true)
			if err != nil {
				return err
			}
			if jsonOut {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(report)
			}
			for _, p := range report.Providers {
				auth := "not signed in"
				if p.Authenticated {
					auth = "authenticated"
					if p.AccountLabel != "" {
						auth += " (" + p.AccountLabel + ")"
					}
				}
				tier := ""
				if p.PlanTier != "" {
					tier = " [" + p.PlanTier + "]"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s%s: installed=%v enabled=%v %s | today=%d in / %d out ($%.2f) | 7d=%d in / %d out ($%.2f) | fabrik_chat=%d/%d\n",
					p.Provider, tier, p.Installed, p.Enabled, auth,
					p.TodayTokensIn, p.TodayTokensOut, p.TodayCostUSD,
					p.WeekTokensIn, p.WeekTokensOut, p.WeekCostUSD,
					p.FabrikChatTokensIn, p.FabrikChatTokensOut)
			}
			return nil
		},
	}
	c.Flags().BoolVar(&force, "force", false, "bypass 60s cache")
	c.Flags().BoolVar(&jsonOut, "json", false, "JSON output")
	return c
}
