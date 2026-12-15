package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

var issueIDRe = regexp.MustCompile(`^f-[0-9a-f]{8,32}$`)

func newIssueCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "issue",
		Short: "Repo issue store (SQLite)",
	}
	root.AddCommand(newIssueListCmd())
	root.AddCommand(newIssueReadyCmd())
	root.AddCommand(newIssueShowCmd())
	root.AddCommand(newIssueCreateCmd())
	root.AddCommand(newIssueMoveCmd())
	root.AddCommand(newIssueEditCmd())
	root.AddCommand(newIssueClaimCmd())
	root.AddCommand(newIssueUnclaimCmd())
	root.AddCommand(newIssueCloseCmd())
	root.AddCommand(newIssueDepCmd())
	root.AddCommand(newIssueNoteCmd())
	root.AddCommand(newIssueAssignCmd())
	root.AddCommand(newIssueCommentCmd())
	root.AddCommand(newIssueRunsCmd())
	root.AddCommand(newIssueWakeupCmd())
	return root
}

func issueStoreErr(id string, err error) error {
	if err == nil {
		return nil
	}
	if issuestore.IsValidation(err) {
		return clierr.Usage(err.Error())
	}
	if errors.Is(err, issuestore.ErrNotFound) {
		if id == "" {
			return fmt.Errorf("fabrik: issue not found")
		}
		return fmt.Errorf("fabrik: issue %s not found", id)
	}
	return issuestore.StoreErr(err)
}

func publishIssueWrite(ctx context.Context, st *issuestore.Store, issueID string) error {
	return export.PublishAfterSave(ctx, st, issueID, "write")
}

func publishIssueNote(ctx context.Context, st *issuestore.Store, issueID string) error {
	return export.PublishAfterSave(ctx, st, issueID, "note")
}

func openIssueStore(cmd *cobra.Command) (*issuestore.Store, error) {
	return openRepoStore(cmd)
}

func newIssueListCmd() *cobra.Command {
	var asJSON bool
	var status, kind, label, parentID, assignee, tier string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List issues",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return clierr.Usage("fabrik: usage: fabrik issue list")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if status != "" && !issuestore.IsValidStatus(status) {
				return clierr.Usage(
					"fabrik: status must be backlog, open, active, in_review, needs_testing, blocked, done, or cancelled")
			}
			if kind != "" && !issuestore.IsValidKind(kind) {
				return clierr.Usage("fabrik: kind must be task, bug, feature, epic, or chore")
			}
			if tier != "" && tier != "human" && tier != "agent" {
				return clierr.Usage("fabrik: tier must be human or agent")
			}
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			issues, err := st.ListFiltered(cmd.Context(), issuestore.ListFilter{
				Status:   status,
				Kind:     kind,
				Label:    label,
				ParentID: parentID,
				Assignee: assignee,
				Tier:     tier,
			})
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				if issues == nil {
					issues = []issuestore.Issue{}
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				return enc.Encode(issues)
			}
			for _, i := range issues {
				issuestore.PrintIssueLine(cmd.OutOrStdout(), i)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&status, "status", "", "filter by status")
	cmd.Flags().StringVar(&kind, "kind", "", "filter by kind")
	cmd.Flags().StringVar(&label, "label", "", "filter by label")
	cmd.Flags().StringVar(&parentID, "parent", "", "filter by parent issue id")
	cmd.Flags().StringVar(&assignee, "assignee", "", "filter by assignee")
	cmd.Flags().StringVar(&tier, "tier", "", "filter by tier (human|agent)")
	return cmd
}

func applyCreateTemplate(tpl string, cmd *cobra.Command, kind, status, body, acceptance *string) error {
	switch strings.ToLower(strings.TrimSpace(tpl)) {
	case "":
		return nil
	case "bug":
		if !cmd.Flags().Changed("kind") {
			*kind = "bug"
		}
		if !cmd.Flags().Changed("status") {
			*status = "backlog"
		}
		if *body == "" {
			*body = "## Steps to Reproduce\n1. \n\n## Expected\n\n\n## Actual\n"
		}
	case "feature":
		if !cmd.Flags().Changed("kind") {
			*kind = "feature"
		}
		if !cmd.Flags().Changed("status") {
			*status = "backlog"
		}
		if *body == "" {
			*body = "## Problem\n\n\n## Proposed Solution\n"
		}
		if *acceptance == "" {
			*acceptance = "- [ ] "
		}
	case "epic":
		if !cmd.Flags().Changed("kind") {
			*kind = "epic"
		}
		if !cmd.Flags().Changed("status") {
			*status = "backlog"
		}
		if *body == "" {
			*body = "## Goal\n\n\n## Scope\n"
		}
	case "task":
		if !cmd.Flags().Changed("kind") {
			*kind = "task"
		}
		if *body == "" {
			*body = "## Context\n\n\n## Changes\n"
		}
		if *acceptance == "" {
			*acceptance = "- [ ] "
		}
	default:
		return clierr.Usage("fabrik: template must be bug, feature, epic, or task")
	}
	return nil
}

func newIssueCreateCmd() *cobra.Command {
	var asJSON, backlog bool
	var requestKey, body, acceptance, kind, status, parentID, reporter, assignee, assigneeType, template string
	var priority int
	var labels []string
	cmd := &cobra.Command{
		Use:   "create [title]",
		Short: "Create an issue",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return clierr.Usage("fabrik: usage: fabrik issue create <title>")
			}
			title := strings.TrimSpace(strings.Join(args, " "))
			if title == "" {
				return clierr.Usage("fabrik: usage: fabrik issue create <title>")
			}
			if err := applyCreateTemplate(template, cmd, &kind, &status, &body, &acceptance); err != nil {
				return err
			}
			if backlog && !cmd.Flags().Changed("status") {
				status = "backlog"
			}
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			p := priority
			iss, err := st.Create(cmd.Context(), issuestore.CreateInput{
				RequestKey:   requestKey,
				Title:        title,
				Body:         body,
				Acceptance:   acceptance,
				Priority:     &p,
				Kind:         kind,
				Status:       status,
				ParentID:     parentID,
				Labels:       labels,
				Reporter:     reporter,
				Assignee:     assignee,
				AssigneeType: assigneeType,
			})
			if err != nil {
				return issueStoreErr(parentID, err)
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
	cmd.Flags().StringVar(&requestKey, "request-key", "", "reuse the created issue on retries of this request")
	cmd.Flags().StringVar(&body, "body", "", "issue body")
	cmd.Flags().StringVar(&acceptance, "acceptance", "", "acceptance criteria")
	cmd.Flags().IntVar(&priority, "priority", 2, "priority 0-4")
	cmd.Flags().StringVar(&kind, "kind", "task", "issue kind (task|bug|feature|epic|chore)")
	cmd.Flags().StringVar(&status, "status", "open", "initial status (backlog|open|...)")
	cmd.Flags().BoolVar(&backlog, "backlog", false, "create in backlog status")
	cmd.Flags().StringVar(&parentID, "parent", "", "parent issue id")
	cmd.Flags().StringSliceVar(&labels, "label", nil, "issue labels (repeatable or comma-separated)")
	cmd.Flags().StringVar(&reporter, "reporter", "", "reporter name")
	cmd.Flags().StringVar(&assignee, "assignee", "", "assignee name or id")
	cmd.Flags().StringVar(&assigneeType, "assignee-type", "", "assignee type (human|agent|squad)")
	cmd.Flags().StringVar(&template, "template", "", "ticket template (bug|feature|epic|task)")
	return cmd
}

func newIssueMoveCmd() *cobra.Command {
	var asJSON, force bool
	var note, by string
	cmd := &cobra.Command{
		Use:     "move [id] [status]",
		Aliases: []string{"status"},
		Short:   "Transition an issue to a workflow status",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue move <id> <status>")
			}
			id, status := args[0], args[1]
			if !issuestore.IsValidStatus(status) {
				return clierr.Usage(
					"fabrik: status must be backlog, open, active, in_review, needs_testing, blocked, done, or cancelled")
			}
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			res, err := st.Transition(cmd.Context(), id, status, by, note, force)
			if err != nil {
				return issueStoreErr(id, err)
			}
			if err := publishIssueWrite(cmd.Context(), st, res.Issue.ID); err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res.Issue)
			}
			issuestore.PrintIssueLine(cmd.OutOrStdout(), res.Issue)
			if res.NoteID != "" {
				writeOut(cmd, "note %s\n", res.NoteID)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&note, "note", "", "transition note")
	cmd.Flags().StringVar(&by, "by", "", "actor performing transition")
	cmd.Flags().BoolVar(&force, "force", false, "override active assignee check")
	return cmd
}

func mergeLabels(cur, add, remove []string) []string {
	rm := make(map[string]bool, len(remove))
	for _, r := range remove {
		rm[strings.ToLower(strings.TrimSpace(r))] = true
	}
	var out []string
	for _, c := range cur {
		if !rm[strings.ToLower(strings.TrimSpace(c))] {
			out = append(out, c)
		}
	}
	out = append(out, add...)
	return out
}

func newIssueEditCmd() *cobra.Command {
	var asJSON, clearParent, clearAssignee, force bool
	var title, body, acceptance, kind, status, parentID, assignee, assigneeType, reporter, by string
	var priority int
	var labels, addLabels, removeLabels []string
	cmd := &cobra.Command{
		Use:     "edit [id]",
		Aliases: []string{"update"},
		Short:   "Edit issue fields",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue edit <id>")
			}
			id := args[0]
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			in := issuestore.UpdateInput{
				ClearParent:   clearParent,
				ClearAssignee: clearAssignee,
				By:            by,
				Force:         force,
			}
			flags := cmd.Flags()
			if flags.Changed("title") {
				in.Title = &title
			}
			if flags.Changed("body") {
				in.Body = &body
			}
			if flags.Changed("acceptance") {
				in.Acceptance = &acceptance
			}
			if flags.Changed("priority") {
				in.Priority = &priority
			}
			if flags.Changed("kind") {
				in.Kind = &kind
			}
			if flags.Changed("status") {
				in.Status = &status
			}
			if flags.Changed("parent") {
				in.ParentID = &parentID
			}
			if flags.Changed("assignee") {
				in.Assignee = &assignee
			}
			if flags.Changed("assignee-type") {
				in.AssigneeType = &assigneeType
			}
			if flags.Changed("reporter") {
				in.Reporter = &reporter
			}
			if flags.Changed("label") {
				in.Labels = &labels
			} else if len(addLabels) > 0 || len(removeLabels) > 0 {
				cur, getErr := st.Get(cmd.Context(), id)
				if getErr != nil {
					return issueStoreErr(id, getErr)
				}
				merged := mergeLabels(cur.Labels, addLabels, removeLabels)
				in.Labels = &merged
			}
			iss, err := st.Update(cmd.Context(), id, in)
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
	cmd.Flags().StringVar(&title, "title", "", "new title")
	cmd.Flags().StringVar(&body, "body", "", "new body")
	cmd.Flags().StringVar(&acceptance, "acceptance", "", "new acceptance criteria")
	cmd.Flags().IntVar(&priority, "priority", 2, "new priority 0-4")
	cmd.Flags().StringVar(&kind, "kind", "", "new kind")
	cmd.Flags().StringVar(&status, "status", "", "new status")
	cmd.Flags().StringVar(&parentID, "parent", "", "new parent issue id")
	cmd.Flags().BoolVar(&clearParent, "clear-parent", false, "remove parent issue link")
	cmd.Flags().StringSliceVar(&labels, "label", nil, "replace all labels")
	cmd.Flags().StringSliceVar(&addLabels, "add-label", nil, "add labels")
	cmd.Flags().StringSliceVar(&removeLabels, "remove-label", nil, "remove labels")
	cmd.Flags().StringVar(&assignee, "assignee", "", "new assignee")
	cmd.Flags().BoolVar(&clearAssignee, "clear-assignee", false, "clear assignee")
	cmd.Flags().StringVar(&assigneeType, "assignee-type", "", "new assignee type (human|agent|squad)")
	cmd.Flags().StringVar(&reporter, "reporter", "", "new reporter")
	cmd.Flags().StringVar(&by, "by", "", "actor performing edit")
	cmd.Flags().BoolVar(&force, "force", false, "override active assignee check")
	return cmd
}

func newIssueShowCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show [id]",
		Short: "Show one issue",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue show <id>")
			}
			id := args[0]
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			iss, err := st.Show(cmd.Context(), id)
			if errors.Is(err, issuestore.ErrNotFound) {
				return fmt.Errorf("fabrik: issue %s not found", id)
			}
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(iss)
			}
			issuestore.PrintShowText(cmd.OutOrStdout(), iss)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newIssueReadyCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ready",
		Short: "List ready issues",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return clierr.Usage("fabrik: usage: fabrik issue ready")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			issues, err := st.Ready(cmd.Context())
			if err != nil {
				return issuestore.StoreErr(err)
			}
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				return enc.Encode(issues)
			}
			for _, i := range issues {
				issuestore.PrintIssueLine(cmd.OutOrStdout(), i)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newIssueClaimCmd() *cobra.Command {
	var asJSON bool
	var by string
	cmd := &cobra.Command{
		Use:   "claim [id]",
		Short: "Claim an issue",
		RunE: func(cmd *cobra.Command, args []string) error {
			var id string
			if len(args) == 1 {
				if !issueIDRe.MatchString(args[0]) {
					return clierr.Usage("fabrik: usage: fabrik issue claim [<id>]")
				}
				id = args[0]
			} else if len(args) != 0 {
				return clierr.Usage("fabrik: usage: fabrik issue claim [<id>]")
			}
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			iss, err := st.Claim(cmd.Context(), id, by)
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
	cmd.Flags().StringVar(&by, "by", "fabrik", "assignee")
	return cmd
}

func newIssueUnclaimCmd() *cobra.Command {
	var asJSON bool
	var by string
	var force bool
	cmd := &cobra.Command{
		Use:   "unclaim [id]",
		Short: "Release an active issue",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue unclaim <id>")
			}
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			iss, err := st.Unclaim(cmd.Context(), args[0], by, force)
			if err != nil {
				return issueStoreErr(args[0], err)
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
	cmd.Flags().StringVar(&by, "by", "fabrik", "assignee releasing the claim")
	cmd.Flags().BoolVar(&force, "force", false, "release even if assignee differs")
	return cmd
}

func newIssueCloseCmd() *cobra.Command {
	var asJSON bool
	var reason string
	var by string
	var force bool
	cmd := &cobra.Command{
		Use:   "close [id]",
		Short: "Close an issue",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue close <id>")
			}
			id := args[0]
			if cmd.Flags().Changed("reason") && strings.TrimSpace(reason) == "" {
				return clierr.Usage("fabrik: reason is empty")
			}
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			res, err := st.CloseIssueBy(cmd.Context(), id, reason, by, force)
			if err != nil {
				return issueStoreErr(id, err)
			}
			if err := publishIssueWrite(cmd.Context(), st, res.Issue.ID); err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res.Issue)
			}
			issuestore.PrintIssueLine(cmd.OutOrStdout(), res.Issue)
			if res.NoteID != "" {
				writeOut(cmd, "note %s\n", res.NoteID)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&reason, "reason", "", "close reason (stored as note)")
	cmd.Flags().StringVar(&by, "by", "fabrik", "assignee closing (must match active assignee unless --force)")
	cmd.Flags().BoolVar(&force, "force", false, "close even if assignee differs")
	return cmd
}

func runIssueDepRemove(
	cmd *cobra.Command, st *issuestore.Store, blocked, blocker, effectiveKind string, asJSON bool,
) error {
	res, rerr := st.RemoveDep(cmd.Context(), blocked, blocker, effectiveKind)
	if rerr != nil {
		return issueStoreErr(blocked, rerr)
	}
	if pubErr := publishIssueWrite(cmd.Context(), st, res.Issue.ID); pubErr != nil {
		return pubErr
	}
	if asJSON {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(res.Issue)
	}
	if effectiveKind == "relates" {
		writeOut(cmd, "%s no longer relates to %s\n", blocker, blocked)
	} else {
		writeOut(cmd, "%s no longer blocks %s\n", blocker, blocked)
	}
	issuestore.PrintIssueLine(cmd.OutOrStdout(), res.Issue)
	return nil
}

func newIssueDepCmd() *cobra.Command {
	var asJSON bool
	var kind string
	cmd := &cobra.Command{
		Use:   "dep [rm] [blocked] [blocker]",
		Short: "Add or remove an issue dependency",
		RunE: func(cmd *cobra.Command, args []string) error {
			remove := false
			var blocked, blocker string
			switch {
			case len(args) == 3 && args[0] == "rm":
				remove = true
				blocked, blocker = args[1], args[2]
			case len(args) == 2:
				blocked, blocker = args[0], args[1]
			default:
				return clierr.Usage("fabrik: usage: fabrik issue dep [rm] <blocked> <blocker>")
			}
			if !issueIDRe.MatchString(blocked) || !issueIDRe.MatchString(blocker) {
				return clierr.Usage("fabrik: usage: fabrik issue dep [rm] <blocked> <blocker>")
			}
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			effectiveKind := strings.ToLower(strings.TrimSpace(kind))
			if effectiveKind == "" {
				effectiveKind = "blocks"
			}
			if remove {
				return runIssueDepRemove(cmd, st, blocked, blocker, effectiveKind, asJSON)
			}
			res, err := st.Dep(cmd.Context(), blocked, blocker, effectiveKind)
			if err != nil {
				if errors.Is(err, issuestore.ErrNotFound) {
					if _, e := st.Get(cmd.Context(), blocked); errors.Is(e, issuestore.ErrNotFound) {
						return issueStoreErr(blocked, e)
					}
					return issueStoreErr(blocker, err)
				}
				return issueStoreErr(blocked, err)
			}
			if !res.AlreadyExists {
				if pubErr := publishIssueWrite(cmd.Context(), st, res.Issue.ID); pubErr != nil {
					return pubErr
				}
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res.Issue)
			}
			verb := "blocks"
			if effectiveKind == "relates" {
				verb = "relates to"
			}
			if res.AlreadyExists {
				writeOut(cmd, "%s already %s %s\n", blocker, verb, blocked)
			} else {
				writeOut(cmd, "%s %s %s\n", blocker, verb, blocked)
			}
			issuestore.PrintIssueLine(cmd.OutOrStdout(), res.Issue)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&kind, "kind", "blocks", "blocks or relates")
	return cmd
}

func newIssueNoteCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "note [id] [body]",
		Short: "Add issue note",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 || !issueIDRe.MatchString(args[0]) {
				return clierr.Usage("fabrik: usage: fabrik issue note <id> <body>")
			}
			id := args[0]
			body := strings.Join(args[1:], " ")
			st, err := openIssueStore(cmd)
			if err != nil {
				return err
			}
			defer closeQuiet(st)
			note, err := st.Note(cmd.Context(), id, body)
			if err != nil {
				return issueStoreErr(id, err)
			}
			if err := publishIssueNote(cmd.Context(), st, id); err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(note)
			}
			writeOut(cmd, "%s  %s  %s\n", note.ID, note.IssueID, note.CreatedAt)
			writeOut(cmd, "%s\n", note.Body)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}
