package main

import (
	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/ui"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "fabrik",
		Short: "Fabrik setup: machine tools + per-repo init for Cursor, OpenCode, Pi, Antigravity, DeepSeek Harness",
		Long: `Fabrik sets up native stores (machine memory, repo issues, repo code graph)
and registers the fabrik MCP server for Cursor, OpenCode, Pi, Antigravity, Gemini, and DeepSeek Harness.`,
		Version:       version.Get(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate("fabrik {{.Version}}\n")
	root.PersistentFlags().BoolP("version", "v", false, "print CLI version")
	root.PersistentFlags().StringVarP(&repoDirFlag, "C", "C", "", "repo directory (default: walk up for issue store)")
	root.AddCommand(
		newSetupCmd(), newInitCmd(), newResetCmd(), newCheckCmd(), newUpdateDepsCmd(),
		newVersionCmd(), newSelfUpdateCmd(), newShowCmd(), newListCmd(), newRunCmd(),
		newLoopCmd(), newMigrateCmd(), newListenCmd(), newMemCmd(), newIssueCmd(),
		newGraphCmd(), newWikiCmd(), newMCPCmd(), newUsageCmd(), newVcCmd(),
		newSyncCmd(), newHistoryCmd(), newExportCmd(), newCanvasCmd(), newFlowCmd(),
		newHomeCmd(), newConfigCmd(), newTeamCmd(), newAgentCmd(), newSquadCmd(), newSkillCmd(),
		newQuickActionCmd(), newAgentsCmd(),
	)
	_ = ui.OK
	return root
}
