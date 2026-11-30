package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/homeapi"
)

func newHomeCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "home",
		Short: "Fabrik home API: describe operations, run scripts, review staged changes",
	}
	root.AddCommand(newHomeAPICmd(), newHomeExecCmd(), newHomeChangesCmd())
	return root
}

func newHomeAPICmd() *cobra.Command {
	return &cobra.Command{
		Use:   "api [namespace]",
		Short: "Describe home API operations (all namespaces, or one)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ns := ""
			if len(args) == 1 {
				ns = args[0]
			}
			desc := homeapi.Default().Describe(ns)
			if desc == "" {
				return fmt.Errorf("no operations in namespace %q", ns)
			}
			fmt.Fprintln(cmd.OutOrStdout(), desc)
			return nil
		},
	}
}

func newHomeExecCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "exec <file|->",
		Short: "Run a JS script against the home API (- reads stdin) and print the result as JSON",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var code []byte
			var err error
			if args[0] == "-" {
				code, err = io.ReadAll(cmd.InOrStdin())
			} else {
				code, err = os.ReadFile(args[0])
			}
			if err != nil {
				return err
			}
			res := homeapi.Exec(cmd.Context(), homeapi.Default(), string(code), homeapi.ExecOptions{})
			b, err := json.Marshal(res)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), string(b))
			if !res.OK {
				cmd.SilenceUsage = true
				return fmt.Errorf("script failed: %s", res.Error)
			}
			return nil
		},
	}
}

func newHomeChangesCmd() *cobra.Command {
	var status string
	cmd := &cobra.Command{
		Use:   "changes [list|apply|discard|undo] [id]",
		Short: "List or act on staged change sets (default: list)",
		Long: `List or act on staged change sets (default: list).

Actions:
  list               list change sets (filter with --status)
  apply <id>         run the pending changes in a set (for humans; agents must not apply)
  discard <id>       drop the pending changes in a set without running them
  undo <id>          revert the applied changes in a set that have an undo`,
		Args: cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			action := "list"
			if len(args) >= 1 {
				action = args[0]
			}
			id := ""
			if len(args) == 2 {
				id = args[1]
			}
			var out any
			var err error
			switch action {
			case "list":
				out, err = homeapi.ListChangeSets(status)
			case "apply", "discard", "undo":
				if id == "" {
					return fmt.Errorf("changes %s requires a change set id", action)
				}
				out, err = runChangeSetAction(cmd, action, id)
			default:
				return fmt.Errorf("unknown action %q: use list|apply|discard|undo", action)
			}
			if err != nil {
				return err
			}
			b, err := json.Marshal(out)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), string(b))
			return nil
		},
	}
	cmd.Flags().StringVar(&status, "status", "", "filter list by status (pending|partial|discarded|undone|applied)")
	return cmd
}

func runChangeSetAction(cmd *cobra.Command, action, id string) (homeapi.ChangeSet, error) {
	switch action {
	case "apply":
		return homeapi.ApplyChangeSet(cmd.Context(), homeapi.Default(), id)
	case "undo":
		return homeapi.UndoChangeSet(cmd.Context(), homeapi.Default(), id)
	default:
		return homeapi.DiscardChangeSet(id)
	}
}
