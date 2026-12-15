package main

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func newIssueAssignCmd() *cobra.Command {
	var asJSON bool
	var assigneeType, by string
	cmd := &cobra.Command{
		Use:   "assign [id] [assignee]",
		Short: "Assign an issue",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue assign <id> <assignee>")
			}
			id, assignee := args[0], args[1]
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			iss, err := st.Assign(cmd.Context(), id, assigneeType, assignee, by)
			if err != nil {
				return issueStoreErr(id, err)
			}
			if err := publishIssueWrite(cmd.Context(), st, iss.ID); err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(iss)
			}
			issuestore.PrintIssueLine(cmd.OutOrStdout(), iss)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&assigneeType, "type", "", "assignee type")
	cmd.Flags().StringVar(&by, "by", "", "actor")
	return cmd
}

func newIssueCommentCmd() *cobra.Command {
	var asJSON bool
	var isNote bool
	var authorType, authorID, authorName, delivery string
	cmd := &cobra.Command{
		Use:   "comment [id] [body]",
		Short: "Post comment",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue comment <id> <body>")
			}
			id := args[0]
			body := strings.Join(args[1:], " ")
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			c, err := st.AddComment(cmd.Context(), id, issuestore.CommentInput{
				Body: body, IsNote: isNote, AuthorType: authorType,
				AuthorID: authorID, AuthorName: authorName, DeliveryMode: delivery,
			})
			if err != nil {
				return issueStoreErr(id, err)
			}
			if err := publishIssueWrite(cmd.Context(), st, id); err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(c)
			}
			writeOut(cmd, "%s  %s  %s\n", c.ID, c.IssueID, c.CreatedAt)
			writeOut(cmd, "%s\n", c.Body)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVar(&isNote, "note", false, "note")
	cmd.Flags().StringVar(&authorType, "author-type", "", "author type")
	cmd.Flags().StringVar(&authorID, "author-id", "", "author id")
	cmd.Flags().StringVar(&authorName, "author-name", "", "author name")
	cmd.Flags().StringVar(&delivery, "delivery", "", "delivery mode")
	return cmd
}

func newIssueRunsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "runs [id]",
		Short: "List issue runs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue runs <id>")
			}
			repo, err := store.RequireRepo(repoStartDir())
			if err != nil {
				return err
			}
			jobs, err := listIssueRuns(cmd.Context(), repo, args[0])
			if err != nil {
				return err
			}
			if asJSON {
				if jobs == nil {
					jobs = []map[string]any{}
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(jobs)
			}
			for _, j := range jobs {
				writeOut(cmd, "%s  %s  %s\n", j["id"], j["status"], j["title"])
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func listIssueRuns(ctx context.Context, repo, issueID string) ([]map[string]any, error) {
	jobs, err := canvasstore.ListQueueJobsByIssue(ctx, repo, issueID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, map[string]any{"id": j.ID, "status": j.Status, "title": j.Title})
	}
	return out, nil
}
