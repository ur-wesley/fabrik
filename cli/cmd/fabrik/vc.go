package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func newVcCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "vc",
		Short: "Version control for the issue store (git-backed)",
	}
	root.AddCommand(
		newVcStatusCmd(), newVcLogCmd(), newVcDiffCmd(), newVcCommitCmd(),
		newVcBranchCmd(), newVcCheckoutCmd(), newVcMergeCmd(),
	)
	return root
}

func newVcStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show branch, HEAD, and working changes",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openRepoStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			res, err := st.VCStatus(cmd.Context())
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			writeOut(cmd, "branch %s\nhead %s\n", res.Branch, res.Head)
			if res.Dirty {
				writeOutLn(cmd, "dirty")
				for _, c := range res.Changes {
					writeOut(cmd, "%s\n", c.Table)
				}
			} else {
				writeOutLn(cmd, "clean")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newVcLogCmd() *cobra.Command {
	var asJSON bool
	var limit int
	cmd := &cobra.Command{
		Use:   "log",
		Short: "List recent commits",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openRepoStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			res, err := st.VCLog(cmd.Context(), limit)
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			for _, c := range res.Commits {
				writeOut(cmd, "%s %s %s\n", shortHash(c.Hash), c.Date, c.Message)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().IntVar(&limit, "limit", 20, "max commits (max 200)")
	return cmd
}

func newVcDiffCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "diff [commit-a] [commit-b]",
		Short: "Show table diff stats",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openRepoStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			var res issuestore.VCDiff
			switch len(args) {
			case 0:
				res, err = st.VCDiffWorking(cmd.Context())
			case 2:
				res, err = st.VCDiffRange(cmd.Context(), args[0], args[1])
			default:
				return clierr.Usage("fabrik: usage: fabrik vc diff [commit-a commit-b]")
			}
			if err != nil {
				var unknown *issuestore.ErrUnknownCommit
				if errors.As(err, &unknown) {
					return err
				}
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			for _, t := range res.Tables {
				writeOut(cmd, "%s  +%d ~%d -%d\n", t.Name, t.RowsAdded, t.RowsModified, t.RowsRemoved)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newVcCommitCmd() *cobra.Command {
	var asJSON bool
	var message string
	cmd := &cobra.Command{
		Use:   "commit",
		Short: "Commit working set changes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("message") {
				return clierr.Usage("fabrik: usage: fabrik vc commit -m <message>")
			}
			message = strings.TrimSpace(message)
			if message == "" {
				return clierr.Usage("fabrik: usage: fabrik vc commit -m <message>")
			}
			if utf8.RuneCountInString(message) > 500 {
				return fmt.Errorf("fabrik: commit message is too long")
			}
			st, err := openRepoStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			res, err := st.VCCommitMessage(cmd.Context(), message)
			if issuestore.IsNothingToCommit(err) {
				return fmt.Errorf("fabrik: nothing to commit")
			}
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			writeOut(cmd, "committed %s\n", shortHash(res.Hash))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVarP(&message, "message", "m", "", "commit message")
	return cmd
}

func newVcBranchCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "branch [create <name>]",
		Short: "List or create branches",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openRepoStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			if len(args) >= 1 && args[0] == "create" {
				if len(args) != 2 {
					return clierr.Usage("fabrik: usage: fabrik vc branch create <name>")
				}
				if branchErr := st.VCBranchCreate(cmd.Context(), args[1]); branchErr != nil {
					return issuestore.StoreErr(branchErr)
				}
				if asJSON {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"branch": args[1]})
				}
				writeOut(cmd, "created %s\n", args[1])
				return nil
			}
			if len(args) != 0 {
				return clierr.Usage("fabrik: usage: fabrik vc branch [create <name>]")
			}
			res, err := st.VCBranchList(cmd.Context())
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			for _, b := range res.Branches {
				prefix := "  "
				if b == res.Current {
					prefix = "* "
				}
				writeOut(cmd, "%s%s\n", prefix, b)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newVcCheckoutCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "checkout <name>",
		Short: "Switch branch",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik vc checkout <name>")
			}
			st, err := openRepoStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			if err := st.VCCheckout(cmd.Context(), args[0]); err != nil {
				var nf *issuestore.ErrBranchNotFound
				if errors.As(err, &nf) {
					return err
				}
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"branch": args[0]})
			}
			writeOut(cmd, "checkout %s\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newVcMergeCmd() *cobra.Command {
	var asJSON bool
	var strategy string
	cmd := &cobra.Command{
		Use:   "merge <branch>",
		Short: "Merge another branch",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return clierr.Usage("fabrik: usage: fabrik vc merge <branch>")
			}
			st, err := openRepoStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			res, err := st.VCMerge(cmd.Context(), args[0], strategy)
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				if !res.Merged {
					writeJSONBestEffort(cmd.OutOrStdout(), res)
					return fmt.Errorf("fabrik: merge has conflicts")
				}
				return enc.Encode(res)
			}
			if !res.Merged {
				for _, c := range res.Conflicts {
					writeOutLn(cmd, c)
				}
				return fmt.Errorf("fabrik: merge has conflicts")
			}
			writeOut(cmd, "merged %s\n", shortHash(res.Hash))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&strategy, "strategy", "ours", "ours or theirs on conflict")
	return cmd
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}
