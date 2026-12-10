package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvashandoff"
	"github.com/ur-wesley/fabrik/cli/internal/canvaslink"
	"github.com/ur-wesley/fabrik/cli/internal/canvaspromote"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

// ---------------------------------------------------------------------------
// autolink + promote
// ---------------------------------------------------------------------------

func newCanvasAutolinkCmd() *cobra.Command {
	var board string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "autolink",
		Short: "Verify file refs against the code graph and auto-link related thoughts",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas autolink --board BID [--dry-run]"))
			}
			res, err := canvaslink.AutoLinkBoard(cmd.Context(), strings.TrimSpace(board), dryRun)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			writeOut(cmd, "scanned %d  refs stripped %d  refs updated %d  edge suggestions %d  edges applied %d\n",
				res.ThoughtsScanned, res.RefsStripped, res.RefsUpdated, res.EdgeSuggestions, res.EdgesApplied)
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview only (no writes)")
	return cmd
}

func newCanvasPromoteCmd() *cobra.Command {
	root := &cobra.Command{Use: "promote", Short: "Promote a branch to an Epic -> Features -> Tasks tree"}
	root.AddCommand(newCanvasPromotePlanCmd(), newCanvasPromoteRunCmd())
	return root
}

func parsePromoteSpec(
	epic, epicBody, epicThought, featuresJSON, disagree string,
	dryRun bool,
) (canvaspromote.PromoteSpec, error) {
	spec := canvaspromote.PromoteSpec{
		EpicTitle:         strings.TrimSpace(epic),
		EpicBody:          epicBody,
		EpicThoughtID:     strings.TrimSpace(epicThought),
		DisagreeAndCommit: disagree,
		DryRun:            dryRun,
	}
	if strings.TrimSpace(featuresJSON) != "" {
		var features []canvaspromote.FeatureSpec
		if err := json.Unmarshal([]byte(featuresJSON), &features); err != nil {
			return canvaspromote.PromoteSpec{}, clierr.Usage(fmt.Sprintf("fabrik: invalid --features JSON: %v", err))
		}
		spec.Features = features
	}
	return spec, nil
}

func newCanvasPromotePlanCmd() *cobra.Command {
	var board, winner, epic, epicBody, epicThought, features, disagree string
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Preview the Epic -> Features -> Tasks plan (writes nothing)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" || strings.TrimSpace(winner) == "" || strings.TrimSpace(epic) == "" {
				return canvasErr(cmd, clierr.Usage(
					"fabrik: usage: fabrik canvas promote plan "+
						"--board BID --winner BR --epic TITLE --features JSON"))
			}
			spec, err := parsePromoteSpec(epic, epicBody, epicThought, features, disagree, true)
			if err != nil {
				return canvasErr(cmd, err)
			}
			res, err := canvaspromote.PromoteBranch(cmd.Context(), board, winner, spec)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			writeOut(cmd, "epic %q  features %d  planned blocks %d  (dry-run, writes nothing)\n",
				res.EpicTitle, len(res.Features), res.PlannedBlocks)
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&winner, "winner", "", "winner branch id")
	cmd.Flags().StringVar(&epic, "epic", "", "epic title")
	cmd.Flags().StringVar(&epicBody, "epic-body", "", "epic body")
	cmd.Flags().StringVar(&epicThought, "epic-thought", "", "epic thought id (optional)")
	cmd.Flags().StringVar(&features, "features", "", `JSON array [{"title":"F1","tasks":[{"title":"T1"}]}]`)
	cmd.Flags().StringVar(&disagree, "disagree", "", "disagree-and-commit rationale for archived losers")
	return cmd
}

func newCanvasPromoteRunCmd() *cobra.Command {
	var board, winner, epic, epicBody, epicThought, features, disagree string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Promote a branch (commit, or preview with --dry-run)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" || strings.TrimSpace(winner) == "" || strings.TrimSpace(epic) == "" {
				return canvasErr(cmd, clierr.Usage(
					"fabrik: usage: fabrik canvas promote run --board BID --winner BR "+
						"--epic TITLE --features JSON [--dry-run]"))
			}
			spec, err := parsePromoteSpec(epic, epicBody, epicThought, features, disagree, dryRun)
			if err != nil {
				return canvasErr(cmd, err)
			}
			res, err := canvaspromote.PromoteBranch(cmd.Context(), board, winner, spec)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			if res.DryRun {
				writeOut(cmd, "epic %q  features %d  planned blocks %d  (dry-run, writes nothing)\n",
					res.EpicTitle, len(res.Features), res.PlannedBlocks)
				return nil
			}
			writeOut(cmd, "epic %s  features %d\n", res.EpicIssueID, len(res.Features))
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&winner, "winner", "", "winner branch id")
	cmd.Flags().StringVar(&epic, "epic", "", "epic title")
	cmd.Flags().StringVar(&epicBody, "epic-body", "", "epic body")
	cmd.Flags().StringVar(&epicThought, "epic-thought", "", "epic thought id (optional)")
	cmd.Flags().StringVar(&features, "features", "", `JSON array [{"title":"F1","tasks":[{"title":"T1"}]}]`)
	cmd.Flags().StringVar(&disagree, "disagree", "", "disagree-and-commit rationale for archived losers")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview the plan, write nothing")
	return cmd
}

// ---------------------------------------------------------------------------
// chat
// ---------------------------------------------------------------------------

func newCanvasChatCmd() *cobra.Command {
	root := &cobra.Command{Use: "chat", Short: "Agent chat on a board"}
	root.AddCommand(newCanvasChatSendCmd())
	return root
}

func newCanvasChatSendCmd() *cobra.Command {
	var board, provider, model, message, scope string
	cmd := &cobra.Command{
		Use:   "send",
		Short: "Send a message via an ACP provider (persists session + history)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(message) == "" && len(args) > 0 {
				message = strings.Join(args, " ")
			}
			if strings.TrimSpace(board) == "" || strings.TrimSpace(provider) == "" ||
				strings.TrimSpace(model) == "" || strings.TrimSpace(message) == "" {
				return canvasErr(cmd, clierr.Usage(
					"fabrik: usage: fabrik canvas chat send "+
						"--board BID --provider P --model M --message MSG"))
			}
			return runCanvasChatSend(cmd, board, provider, model, message, scope)
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&provider, "provider", "", "opencode|cursor|antigravity")
	cmd.Flags().StringVar(&model, "model", "", "model id")
	cmd.Flags().StringVar(&message, "message", "", "user message")
	cmd.Flags().StringVar(&scope, "scope", "", "scope JSON (array of refs, or object)")
	return cmd
}

func runCanvasChatSend(cmd *cobra.Command, board, provider, model, message, scope string) error {
	prov, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return canvasErr(cmd, err)
	}
	scopeJSON := strings.TrimSpace(scope)
	if scopeJSON == "" {
		scopeJSON = "{}"
	}
	sess, err := canvasstore.CreateACPSession(
		cmd.Context(), strings.TrimSpace(board), string(prov),
		strings.TrimSpace(model), scopeJSON,
	)
	if err != nil {
		return canvasErr(cmd, err)
	}
	if _, appendErr := canvasstore.AppendChatMessage(
		cmd.Context(), sess.ID, "user", message, "", "",
	); appendErr != nil {
		return canvasErr(cmd, appendErr)
	}
	var scopeList []string
	if s := strings.TrimSpace(scope); s != "" {
		if unmarshalErr := json.Unmarshal([]byte(s), &scopeList); unmarshalErr != nil {
			scopeList = nil
		}
	}
	acp := selectCanvasACPProvider(prov)
	handle, err := acp.StartSession(cmd.Context(), sess.BoardID, sess.Model, scopeList)
	if err != nil {
		return canvasErr(cmd, err)
	}
	ch, err := acp.Send(cmd.Context(), handle, message)
	if err != nil {
		return canvasErr(cmd, err)
	}
	events, replies, patchJSON := collectChatEvents(ch)
	if _, replyErr := canvasstore.AppendChatMessage(
		cmd.Context(), sess.ID, "assistant", strings.Join(replies, "\n"), patchJSON, "",
	); replyErr != nil {
		return canvasErr(cmd, replyErr)
	}
	if canvasWantsJSON(cmd) {
		return canvasOK(cmd, map[string]any{"session_id": sess.ID, "session": sess, "events": events})
	}
	for _, r := range replies {
		writeOut(cmd, "%s\n", r)
	}
	return nil
}

func selectCanvasACPProvider(prov canvasacp.Provider) canvasacp.ACPProvider {
	switch prov {
	case canvasacp.ProviderCursor:
		return canvasacp.NewCursorAdapter(nil)
	case canvasacp.ProviderAntigravity:
		return canvasacp.NewAntigravityAdapter(nil)
	case canvasacp.ProviderClaude:
		return canvasacp.NewClaudeAdapter(nil)
	case canvasacp.ProviderOpenCode, canvasacp.ProviderACP:
		// The generic ACP provider has no dedicated adapter here: both it and an
		// unknown provider keep the OpenCode adapter this switch always fell back
		// to via default.
		return canvasacp.NewOpenCodeAdapter(nil)
	default:
		return canvasacp.NewOpenCodeAdapter(nil)
	}
}

func collectChatEvents(ch <-chan canvasacp.PatchEvent) ([]canvasacp.PatchEvent, []string, string) {
	events := []canvasacp.PatchEvent{}
	var replies []string
	var patches []canvasacp.PatchEvent
	for ev := range ch {
		events = append(events, ev)
		if strings.TrimSpace(ev.Reply) != "" {
			replies = append(replies, ev.Reply)
		}
		if ev.Op != "" {
			patches = append(patches, ev)
		}
	}
	patchJSON := ""
	if len(patches) > 0 {
		if raw, err := json.Marshal(patches); err == nil {
			patchJSON = string(raw)
		}
	}
	return events, replies, patchJSON
}

// ---------------------------------------------------------------------------
// handoff + sync-status
// ---------------------------------------------------------------------------

func newCanvasHandoffCmd() *cobra.Command {
	var thought, provider, model string
	var dryRun, execute bool
	cmd := &cobra.Command{
		Use:   "handoff",
		Short: "Build or dispatch an execution context packet for a thought",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(thought) == "" {
				return canvasErr(cmd, clierr.Usage(
					"fabrik: usage: fabrik canvas handoff --thought TID "+
						"[--provider opencode|cursor|antigravity] [--model M] [--dry-run] [--execute]"))
			}
			if execute {
				res, err := canvashandoff.ExecuteHandoff(cmd.Context(), thought, provider, model, dryRun)
				if err != nil {
					return canvasErr(cmd, err)
				}
				if canvasWantsJSON(cmd) {
					return canvasOK(cmd, res)
				}
				writeOutLn(cmd, res.Markdown)
				if res.Dispatched {
					writeOut(cmd, "dispatched session %s\n", res.SessionID)
				} else {
					writeOut(cmd, "suggested: %s\n", res.SuggestedCommand)
				}
				return nil
			}
			md, pkt, err := canvashandoff.CompileContextPacket(cmd.Context(), thought)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, map[string]any{"markdown": md, "packet": pkt})
			}
			writeOutLn(cmd, md)
			return nil
		},
	}
	cmd.Flags().StringVar(&thought, "thought", "", "todo-draft (or any) thought id")
	cmd.Flags().StringVar(&provider, "provider", "opencode", "opencode|cursor|antigravity")
	cmd.Flags().StringVar(&model, "model", "default", "model id for agent dispatch")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview dispatch without shelling to provider")
	cmd.Flags().BoolVar(&execute, "execute", false, "dispatch packet to provider (default: compile only)")
	return cmd
}

func newCanvasSyncStatusCmd() *cobra.Command {
	var board string
	cmd := &cobra.Command{
		Use:   "sync-status",
		Short: "Map linked thought ids to Fabrik issue status on a board",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas sync-status --board BID"))
			}
			res, err := canvashandoff.SyncBoardIssueStatusDetail(cmd.Context(), board)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, res)
			}
			for _, e := range res.Entries {
				writeOut(cmd, "%s  %s  %s\n", e.ThoughtID, e.IssueID, e.Status)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	return cmd
}
