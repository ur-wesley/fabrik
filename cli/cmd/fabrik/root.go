package main

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/guiinstall"
	"github.com/ur-wesley/fabrik/cli/internal/ui"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

func newRootCmd() *cobra.Command {
	opts := &chatPromptOptions{}
	root := &cobra.Command{
		Use:   "fabrik",
		Short: "Fabrik setup: machine tools + per-repo init for Cursor, OpenCode, Pi, Antigravity, DeepSeek Harness",
		Long: `Fabrik sets up native stores (machine memory, repo issues, repo code graph)
and registers the fabrik MCP server for Cursor, OpenCode, Pi, Antigravity, Gemini, and DeepSeek Harness.

With the Fabrik Desktop GUI installed, a bare prompt opens or continues a GUI
chat: ` + "`fabrik \"fix the failing tests\"`" + ` or ` + "`fabrik -d \"audit\"`" + `.`,
		Version:       version.Get(),
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRootPrompt(cmd, opts, args)
		},
	}
	root.SetVersionTemplate("fabrik {{.Version}}\n")
	root.PersistentFlags().BoolP("version", "v", false, "print CLI version")
	root.PersistentFlags().StringVarP(&repoDirFlag, "C", "C", "", "repo directory (default: walk up for issue store)")
	// Chat flags are LOCAL to root so existing subcommands never inherit them.
	addChatPromptFlags(root.Flags(), opts)
	root.AddCommand(
		newSetupCmd(), newInitCmd(), newResetCmd(), newCheckCmd(), newUpdateDepsCmd(),
		newVersionCmd(), newSelfUpdateCmd(), newShowCmd(), newListCmd(), newRunCmd(),
		newLoopCmd(), newMigrateCmd(), newListenCmd(), newMemCmd(), newIssueCmd(),
		newGraphCmd(), newWikiCmd(), newMCPCmd(), newUsageCmd(), newVcCmd(),
		newSyncCmd(), newHistoryCmd(), newExportCmd(), newCanvasCmd(), newFlowCmd(),
		newHomeCmd(), newConfigCmd(), newTeamCmd(), newAgentCmd(), newSquadCmd(), newSkillCmd(),
		newQuickActionCmd(), newAgentsCmd(), newChatCmd(), newGUICmd(),
	)
	_ = ui.OK
	return root
}

func runRootPrompt(cmd *cobra.Command, opts *chatPromptOptions, args []string) error {
	if len(args) == 0 && !opts.Stdin && !opts.Continue && opts.Session == "" {
		return cmd.Help()
	}
	if _, err := detectGUI(cmd.Context()); err != nil {
		if errors.Is(err, guiinstall.ErrGUINotInstalled) {
			if opts.hasExplicitChatFlag(cmd) {
				return errors.New(guiRequiredMessage)
			}
			return rootUnknownCommandErr(cmd, args)
		}
		return err
	}
	if !typoGuardBypassed(cmd, opts) {
		if err := validateTypoGuard(cmd, args); err != nil {
			return err
		}
	}
	return runGUIChatPrompt(cmd, opts, args)
}
