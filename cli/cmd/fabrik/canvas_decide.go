package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

// ---------------------------------------------------------------------------
// branch
// ---------------------------------------------------------------------------

func newCanvasBranchCmd() *cobra.Command {
	root := &cobra.Command{Use: "branch", Short: "Canvas branches"}
	root.AddCommand(
		newCanvasBranchListCmd(),
		newCanvasBranchCreateCmd(),
		newCanvasBranchCompareCmd(),
		newCanvasBranchMergeCmd(),
	)
	return root
}

func newCanvasBranchListCmd() *cobra.Command {
	var board string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List branches of a board",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas branch list --board BID"))
			}
			list, err := canvasstore.ListBranches(cmd.Context(), board)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, list)
			}
			for _, b := range list {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  [%s]  %s\n", b.ID, b.Status, b.Name)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	return cmd
}

func newCanvasBranchCreateCmd() *cobra.Command {
	var board, name, parent string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a draft branch",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" || strings.TrimSpace(name) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas branch create --board BID --name N [--parent P]"))
			}
			b, err := canvasthink.CreateBranch(cmd.Context(), board, parent, name)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, b)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  [%s]  %s\n", b.ID, b.Status, b.Name)
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&name, "name", "", "branch name")
	cmd.Flags().StringVar(&parent, "parent", "", "parent branch id (optional)")
	return cmd
}

func newCanvasBranchCompareCmd() *cobra.Command {
	var a, b string
	cmd := &cobra.Command{
		Use:   "compare",
		Short: "Diff two branches (read-only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas branch compare --a A --b B"))
			}
			diff, err := canvasthink.CompareBranches(cmd.Context(), a, b)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, diff)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "added %d  removed %d  same %d\n", len(diff.Added), len(diff.Removed), len(diff.Same))
			return nil
		},
	}
	cmd.Flags().StringVar(&a, "a", "", "branch A id")
	cmd.Flags().StringVar(&b, "b", "", "branch B id")
	return cmd
}

func newCanvasBranchMergeCmd() *cobra.Command {
	var winner, loser, rationale string
	cmd := &cobra.Command{
		Use:   "merge",
		Short: "Merge loser into winner (loser archived, rationale required)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(winner) == "" || strings.TrimSpace(loser) == "" || strings.TrimSpace(rationale) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas branch merge --winner W --loser L --rationale R"))
			}
			res, err := canvasthink.MergeBranch(cmd.Context(), winner, loser, rationale)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "winner %s  loser %s archived  copied %d\n", res.Winner.ID, res.Loser.ID, len(res.Copied))
			return nil
		},
	}
	cmd.Flags().StringVar(&winner, "winner", "", "winner branch id")
	cmd.Flags().StringVar(&loser, "loser", "", "loser branch id")
	cmd.Flags().StringVar(&rationale, "rationale", "", "merge rationale (required)")
	return cmd
}

// ---------------------------------------------------------------------------
// decide
// ---------------------------------------------------------------------------

func newCanvasDecideCmd() *cobra.Command {
	root := &cobra.Command{Use: "decide", Short: "Decision classifier + trade-off matrix"}
	root.AddCommand(
		newCanvasDecideClassifyCmd(),
		newCanvasDecideScoreCmd(),
		newCanvasDecideUpsertCmd(),
		newCanvasDecideCommitCmd(),
	)
	return root
}

// decideRepoPath loads the linked repo path for a thought ("" when virtual).
func decideRepoPath(cmd *cobra.Command, thoughtID string) (canvasstore.Thought, string, error) {
	th, err := canvasstore.GetThought(cmd.Context(), thoughtID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	board, err := canvasstore.GetBoard(cmd.Context(), th.BoardID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	project, err := canvasstore.GetProject(cmd.Context(), board.ProjectID)
	if err != nil {
		return canvasstore.Thought{}, "", err
	}
	repo := ""
	if project.RepoPath != nil {
		repo = strings.TrimSpace(*project.RepoPath)
	}
	return th, repo, nil
}

func newCanvasDecideClassifyCmd() *cobra.Command {
	var thought, model string
	cmd := &cobra.Command{
		Use:   "classify",
		Short: "Classify a decision thought (type-1|type-2, local or hosted model)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(thought) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas decide classify --thought TID [--model local|jev|gemini-decision-1]"))
			}
			th, repo, err := decideRepoPath(cmd, thought)
			if err != nil {
				return canvasErr(cmd, err)
			}
			cfg, cfgErr := canvasstore.GetCanvasConfig(cmd.Context())
			if cfgErr != nil {
				cfg = canvasstore.DefaultCanvasConfig()
			}
			c, err := canvasdecide.EvaluateThought(cmd.Context(), canvasdecide.EvaluateInput{
				Thought:       th,
				RepoPath:      repo,
				Config:        cfg,
				ModelOverride: strings.TrimSpace(model),
			})
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, c)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  confidence %d\n", c.Reversibility, c.Confidence)
			for _, r := range c.Reasons {
				fmt.Fprintf(cmd.OutOrStdout(), "- %s\n", r)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&thought, "thought", "", "decision thought id")
	cmd.Flags().StringVar(&model, "model", "", "decision model override (local|jev|gemini-decision-1)")
	return cmd
}

func newCanvasDecideScoreCmd() *cobra.Command {
	var thought, model, optionsJSON string
	cmd := &cobra.Command{
		Use:   "score",
		Short: "Suggest trade-off scores via a hosted decision model",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(thought) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas decide score --thought TID [--model jev|gemini-decision-1] [--options JSON]"))
			}
			th, repo, err := decideRepoPath(cmd, thought)
			if err != nil {
				return canvasErr(cmd, err)
			}
			cfg, cfgErr := canvasstore.GetCanvasConfig(cmd.Context())
			if cfgErr != nil {
				cfg = canvasstore.DefaultCanvasConfig()
			}
			var options []canvasdecide.OptionInput
			if strings.TrimSpace(optionsJSON) != "" {
				if err := json.Unmarshal([]byte(optionsJSON), &options); err != nil {
					return canvasErr(cmd, clierr.Usage(fmt.Sprintf("fabrik: invalid --options JSON: %v", err)))
				}
			} else {
				branches, berr := canvasstore.ListBranches(cmd.Context(), th.BoardID)
				if berr != nil {
					return canvasErr(cmd, berr)
				}
				for _, br := range branches {
					if br.Status == canvasstore.BranchStatusArchived {
						continue
					}
					options = append(options, canvasdecide.OptionInput{BranchID: br.ID, Label: br.Name})
				}
			}
			res, err := canvasdecide.ScoreOptionsWithModel(cmd.Context(), canvasdecide.ScoreOptionsInput{
				Thought:  th,
				RepoPath: repo,
				Config:   cfg,
				ModelKey: strings.TrimSpace(model),
				Options:  options,
			})
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			for _, opt := range res {
				fmt.Fprintf(cmd.OutOrStdout(), "%s (%s): %v\n", opt.Label, opt.BranchID, opt.Scores)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&thought, "thought", "", "decision thought id")
	cmd.Flags().StringVar(&model, "model", "", "hosted decision model (jev|gemini-decision-1)")
	cmd.Flags().StringVar(&optionsJSON, "options", "", `optional JSON array [{"branch_id":"cbr-..","label":"A"}] (defaults to active board branches)`)
	return cmd
}

func newCanvasDecideUpsertCmd() *cobra.Command {
	var thought, reversibility, criteriaJSON, optionsJSON, wbJSON string
	var confidence int
	cmd := &cobra.Command{
		Use:   "upsert",
		Short: "Score the trade-off matrix (Type-1 requires Working Backwards)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(thought) == "" || strings.TrimSpace(optionsJSON) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas decide upsert --thought TID --options JSON [--criteria JSON] [--reversibility R] [--confidence N] [--wb JSON]"))
			}
			var criteria []canvasdecide.Criterion
			if strings.TrimSpace(criteriaJSON) == "" {
				criteria = canvasdecide.DefaultCriteria()
			} else if err := json.Unmarshal([]byte(criteriaJSON), &criteria); err != nil {
				return canvasErr(cmd, clierr.Usage(fmt.Sprintf("fabrik: invalid --criteria JSON: %v", err)))
			}
			var options []canvasdecide.OptionInput
			if err := json.Unmarshal([]byte(optionsJSON), &options); err != nil {
				return canvasErr(cmd, clierr.Usage(fmt.Sprintf("fabrik: invalid --options JSON: %v", err)))
			}
			var wb canvasdecide.WorkingBackwards
			if strings.TrimSpace(wbJSON) != "" {
				if err := json.Unmarshal([]byte(wbJSON), &wb); err != nil {
					return canvasErr(cmd, clierr.Usage(fmt.Sprintf("fabrik: invalid --wb JSON: %v", err)))
				}
			}
			res, err := canvasdecide.UpsertDecision(cmd.Context(), canvasdecide.UpsertInput{
				ThoughtID:        thought,
				Reversibility:    reversibility,
				InfoConfidence:   confidence,
				WorkingBackwards: wb,
				Criteria:         criteria,
				Options:          options,
			})
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "winner %s\n", res.WinnerBranchID)
			for _, t := range res.Totals {
				fmt.Fprintf(cmd.OutOrStdout(), "- %s (%s): %.2f\n", t.Label, t.BranchID, t.Total)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&thought, "thought", "", "decision thought id")
	cmd.Flags().StringVar(&reversibility, "reversibility", "", "type1|type2 (default type2)")
	cmd.Flags().IntVar(&confidence, "confidence", 0, "info confidence 0..100")
	cmd.Flags().StringVar(&criteriaJSON, "criteria", "", `JSON criteria (default: Google rubric from docs/CANVAS.md)`)
	cmd.Flags().StringVar(&optionsJSON, "options", "", `JSON array [{"branch_id":"cbr-..","label":"A","scores":{"Simplicity / KISS":3}}]`)
	cmd.Flags().StringVar(&wbJSON, "wb", "", `Working Backwards JSON (required for type1)`)
	return cmd
}

func newCanvasDecideCommitCmd() *cobra.Command {
	var thought, branch, disagree, by, decidedAt string
	cmd := &cobra.Command{
		Use:   "commit",
		Short: "Commit a decision to a branch (gate-checked, writes note+memory)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(thought) == "" || strings.TrimSpace(branch) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas decide commit --thought TID --branch BR [--disagree T] [--by U]"))
			}
			res, err := canvasdecide.CommitDecision(cmd.Context(), canvasdecide.CommitInput{
				ThoughtID:         thought,
				SelectedBranchID:  branch,
				DisagreeAndCommit: disagree,
				DecidedBy:         by,
				DecidedAt:         decidedAt,
			})
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "committed %s -> %s\n", thought, branch)
			for _, w := range res.Warnings {
				fmt.Fprintf(cmd.OutOrStdout(), "warning: %s\n", w)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&thought, "thought", "", "decision thought id")
	cmd.Flags().StringVar(&branch, "branch", "", "selected branch id")
	cmd.Flags().StringVar(&disagree, "disagree", "", "disagree-and-commit rationale")
	cmd.Flags().StringVar(&by, "by", "", "decided by")
	cmd.Flags().StringVar(&decidedAt, "decided-at", "", "decided-at timestamp (default now)")
	return cmd
}
