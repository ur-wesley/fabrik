package main

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

func newMemSessionCmd() *cobra.Command {
	session := &cobra.Command{Use: "session", Short: "Session lifecycle"}
	session.AddCommand(newMemSessionStartCmd(), newMemSessionSummaryCmd(), newMemSessionEndCmd())
	return session
}

func newMemSessionStartCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start a memory session",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := memory.SessionStart(cmd.Context(), "")
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintSessionStartJSON(cmd.OutOrStdout(), r)
			}
			memory.PrintSessionStart(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newMemSessionSummaryCmd() *cobra.Command {
	var asJSON bool
	var goal, discoveries, accomplished, nextSteps, files string
	cmd := &cobra.Command{
		Use:   "summary",
		Short: "Summarize session",
		RunE: func(cmd *cobra.Command, args []string) error {
			opt := memory.SessionSummaryOptions{Cwd: repoStartDir()}
			if cmd.Flags().Changed("goal") {
				opt.GoalSet, opt.Goal = true, goal
			}
			if cmd.Flags().Changed("discoveries") {
				opt.DiscoveriesSet, opt.Discoveries = true, discoveries
			}
			if cmd.Flags().Changed("accomplished") {
				opt.AccomplishedSet, opt.Accomplished = true, accomplished
			}
			if cmd.Flags().Changed("next") {
				opt.NextStepsSet, opt.NextSteps = true, nextSteps
			}
			if cmd.Flags().Changed("files") {
				opt.FilesSet, opt.Files = true, files
			}
			if !opt.GoalSet && !opt.DiscoveriesSet && !opt.AccomplishedSet && !opt.NextStepsSet && !opt.FilesSet {
				return clierr.Usage("fabrik: session summary needs at least one of --goal/--discoveries/--accomplished/--next/--files")
			}
			s, err := memory.SessionSummary(cmd.Context(), opt)
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintSessionJSON(cmd.OutOrStdout(), s)
			}
			memory.PrintSession(cmd.OutOrStdout(), s)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&goal, "goal", "", "session goal")
	cmd.Flags().StringVar(&discoveries, "discoveries", "", "discoveries")
	cmd.Flags().StringVar(&accomplished, "accomplished", "", "accomplished work")
	cmd.Flags().StringVar(&nextSteps, "next", "", "next steps")
	cmd.Flags().StringVar(&files, "files", "", "newline-separated file paths")
	return cmd
}

func newMemSessionEndCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "end",
		Short: "End session",
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := memory.SessionEnd(cmd.Context(), "")
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintSessionJSON(cmd.OutOrStdout(), s)
			}
			memory.PrintSession(cmd.OutOrStdout(), s)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newMemUpdateCmd() *cobra.Command {
	var asJSON bool
	var id, title, body, kind, topicKey, symbolID string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update an observation",
		RunE: func(cmd *cobra.Command, args []string) error {
			opt := memory.UpdateOptions{ID: id}
			if cmd.Flags().Changed("title") {
				opt.Title = &title
			}
			if cmd.Flags().Changed("body") {
				opt.Body = &body
			}
			if cmd.Flags().Changed("kind") {
				opt.Kind = &kind
			}
			if cmd.Flags().Changed("topic-key") {
				opt.TopicKey = &topicKey
			}
			if cmd.Flags().Changed("symbol-id") {
				opt.SymbolID = &symbolID
			}
			o, err := memory.Update(cmd.Context(), opt)
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintObservationJSON(cmd.OutOrStdout(), o)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", o.ID, o.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "observation id")
	cmd.Flags().StringVar(&title, "title", "", "new title")
	cmd.Flags().StringVar(&body, "body", "", "new body")
	cmd.Flags().StringVar(&kind, "kind", "", "new kind")
	cmd.Flags().StringVar(&topicKey, "topic-key", "", "new topic key")
	cmd.Flags().StringVar(&symbolID, "symbol-id", "", "new symbol id")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	_ = cmd.MarkFlagRequired("id")
	return cmd
}

func newMemDeleteCmd() *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Soft-delete an observation",
		RunE: func(cmd *cobra.Command, args []string) error {
			return memory.Delete(cmd.Context(), id)
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "observation id")
	_ = cmd.MarkFlagRequired("id")
	return cmd
}

func newMemTimelineCmd() *cobra.Command {
	var asJSON bool
	var id, project string
	var limit int
	cmd := &cobra.Command{
		Use:   "timeline",
		Short: "Observations around an id",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := memory.Timeline(cmd.Context(), memory.TimelineOptions{ID: id, Limit: limit, Project: project})
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", r.Observation.ID, r.Observation.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "observation id")
	cmd.Flags().IntVar(&limit, "limit", 5, "neighbours per side")
	cmd.Flags().StringVar(&project, "project", "", "filter by project label")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	_ = cmd.MarkFlagRequired("id")
	return cmd
}

func newMemSavePromptCmd() *cobra.Command {
	var asJSON bool
	var title, capture string
	cmd := &cobra.Command{
		Use:   "save-prompt",
		Short: "Save a prompt observation",
		RunE: func(cmd *cobra.Command, args []string) error {
			o, err := memory.SavePrompt(cmd.Context(), memory.SavePromptOptions{
				Title: title, CapturePrompt: capture, Cwd: repoStartDir(),
			})
			if err != nil {
				return err
			}
			if asJSON {
				return memory.PrintObservationJSON(cmd.OutOrStdout(), o)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", o.ID, o.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "prompt title")
	cmd.Flags().StringVar(&capture, "capture-prompt", "", "prompt text")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	_ = cmd.MarkFlagRequired("capture-prompt")
	return cmd
}

func newMemSuggestTopicKeyCmd() *cobra.Command {
	var title string
	cmd := &cobra.Command{
		Use:   "suggest-topic-key",
		Short: "Suggest topic_key from title",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintln(cmd.OutOrStdout(), memory.SuggestTopicKey(memory.SuggestTopicKeyOptions{Title: title}))
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "observation title")
	_ = cmd.MarkFlagRequired("title")
	return cmd
}

func newMemStatsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Memory totals",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := memory.Stats(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(st)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "observations %d  sessions %d  projects %d\n",
				st.ObservationCount, st.SessionCount, len(st.Projects))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func newMemCurrentProjectCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "current-project",
		Short: "Detect project from cwd",
		RunE: func(cmd *cobra.Command, args []string) error {
			r := memory.CurrentProject(repoStartDir())
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s (%s)\n", r.Project, r.Source)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}
