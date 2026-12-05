package main

import (
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func newSyncCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Pull then push enabled Fabrik snapshots via git",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := syncRepoRoot()
			if err != nil {
				return err
			}
			res, err := export.SyncRepo(cmd.Context(), root)
			if errors.Is(err, issuestore.ErrNoGitRemote) {
				return err
			}
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			printRepoPull(cmd, res.Pulled, res.Remote)
			if res.Pushed {
				writeOut(cmd, "pushed to %s\n", res.Remote)
			} else {
				writeOutLn(cmd, "nothing to push")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.AddCommand(
		newSyncPushCmd(),
		newSyncPullCmd(),
		newSyncStatusCmd(),
		newSyncImportCmd(),
		newSyncExportCmd(),
		newSyncHooksCmd(),
		newSyncGlobalCmd(),
		newSyncRemoteCmd(),
	)
	return cmd
}

func syncRepoRoot() (string, error) {
	return store.RequireRepo(repoStartDir())
}

func printRepoPull(cmd *cobra.Command, pulled bool, remote string) {
	if pulled {
		writeOut(cmd, "pulled from %s\n", remote)
	} else {
		writeOutLn(cmd, "already up to date")
	}
}

func newSyncPushCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "push",
		Short: "Export enabled snapshots and push",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := syncRepoRoot()
			if err != nil {
				return err
			}
			res, err := export.SyncRepoPush(cmd.Context(), root)
			if errors.Is(err, issuestore.ErrNoGitRemote) {
				return err
			}
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			if res.Pushed {
				writeOut(cmd, "pushed to %s\n", res.Remote)
			} else {
				writeOutLn(cmd, "nothing to push")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newSyncPullCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Pull snapshots and hash-gated import",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := syncRepoRoot()
			if err != nil {
				return err
			}
			res, err := export.SyncRepoPull(cmd.Context(), root)
			if errors.Is(err, issuestore.ErrNoGitRemote) {
				return err
			}
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			printRepoPull(cmd, res.Pulled, res.Remote)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newSyncStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show sync mode, remote, branch, and enabled stores",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := syncRepoRoot()
			if err != nil {
				return err
			}
			res, err := export.SyncRepoStatus(cmd.Context(), root)
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			writeOut(cmd, "repo %s\nmode %s\nremote %s\nbranch %s\nenabled %v\n",
				res.RepoRoot, res.Mode, res.Remote, res.Branch, res.Enabled)
			if res.SyncBranch != "" {
				writeOut(cmd, "sync_branch %s\nworktree %s\n", res.SyncBranch, res.Worktree)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newSyncImportCmd() *cobra.Command {
	var asJSON, quiet bool
	var from string
	cmd := &cobra.Command{
		Use:   "import",
		Short: "Hash-gated import of local .fabrik/export snapshots",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := syncRepoRoot()
			if err != nil {
				return err
			}
			var res export.RepoImportResult
			if from != "" {
				res, err = export.ImportRepoFrom(cmd.Context(), from, root)
			} else {
				res, err = export.ImportRepoIfChanged(cmd.Context(), root)
			}
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			if !quiet {
				writeOut(cmd, "imported %v skipped %v\n", res.Imported, res.Skipped)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress output")
	cmd.Flags().StringVar(&from, "from", "", "import snapshots from this directory")
	return cmd
}

func newSyncExportCmd() *cobra.Command {
	var asJSON, quiet bool
	var scope string
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export enabled stores (repo or global sync scope)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if scope != "repo" && scope != "global" {
				return errors.New("fabrik: --scope must be repo or global")
			}
			if scope == "global" {
				res, err := export.GlobalSyncPush(cmd.Context())
				if err != nil {
					return err
				}
				if asJSON {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
				}
				if !quiet {
					writeOut(cmd, "exported %v\n", res.Exported)
				}
				return nil
			}
			root, err := syncRepoRoot()
			if err != nil {
				return err
			}
			res, err := export.ExportRepoEnabled(cmd.Context(), root)
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			if !quiet {
				writeOut(cmd, "exported %v\n", res.Wrote)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress output")
	cmd.Flags().StringVar(&scope, "scope", "repo", "repo|global")
	return cmd
}

func newSyncHooksCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "hooks",
		Short: "Install or remove fabrik git sync hooks",
	}
	root.AddCommand(newSyncHooksInstallCmd(), newSyncHooksRemoveCmd())
	return root
}

func newSyncHooksInstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install non-destructive post-merge/post-checkout/pre-commit hooks",
		RunE: func(cmd *cobra.Command, args []string) error {
			repoRoot, err := syncRepoRoot()
			if err != nil {
				return err
			}
			paths, err := export.InstallSyncHooks(cmd.Context(), repoRoot)
			if err != nil {
				return err
			}
			for _, path := range paths {
				writeOut(cmd, "installed %s\n", path)
			}
			return nil
		},
	}
	return cmd
}

func newSyncHooksRemoveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove only fabrik blocks from git hooks",
		RunE: func(cmd *cobra.Command, args []string) error {
			repoRoot, err := syncRepoRoot()
			if err != nil {
				return err
			}
			paths, err := export.RemoveSyncHooks(cmd.Context(), repoRoot)
			if err != nil {
				return err
			}
			for _, path := range paths {
				writeOut(cmd, "removed %s\n", path)
			}
			return nil
		},
	}
	return cmd
}

func newSyncGlobalCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "global",
		Short: "Tier 2 personal global sync repo",
	}
	root.AddCommand(
		newSyncGlobalInitCmd(),
		newSyncGlobalPullCmd(),
		newSyncGlobalPushCmd(),
		newSyncGlobalStatusCmd(),
	)
	return root
}

func newSyncGlobalInitCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "init <remote>",
		Short: "Configure and clone the global sync repo",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := export.GlobalSyncInit(cmd.Context(), args[0], dir)
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "managed clone directory")
	return cmd
}

func newSyncGlobalPullCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Pull and import global memory, canvas, and flows",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := export.GlobalSyncPull(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			writeOut(cmd, "imported %v\n", res.Imported)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newSyncGlobalPushCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "push",
		Short: "Export and push global memory, canvas, and flows",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := export.GlobalSyncPush(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			writeOut(cmd, "exported %v\n", res.Exported)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newSyncGlobalStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show global sync configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := export.GlobalSyncStatus(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			writeOut(cmd, "enabled %t\ndir %s\nremote %s\nbranch %s\ninclude %v\n",
				res.Enabled, res.Dir, res.Remote, res.Branch, res.Include)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newSyncRemoteCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "remote",
		Short: "Manage git remotes for issue sync",
	}
	root.AddCommand(newSyncRemoteAddCmd(), newSyncRemoteListCmd())
	return root
}

func newSyncRemoteAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add <name> <url>",
		Short: "Add a sync remote",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openSyncStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			if err := st.RemoteAdd(cmd.Context(), args[0], args[1]); err != nil {
				return err
			}
			writeOut(cmd, "remote %s %s\n", args[0], args[1])
			return nil
		},
	}
	return cmd
}

func newSyncRemoteListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List sync remotes",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openSyncStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			remotes, err := st.ListRemotes(cmd.Context())
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(remotes)
			}
			for _, r := range remotes {
				writeOut(cmd, "%s\t%s\n", r.Name, r.URL)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}
