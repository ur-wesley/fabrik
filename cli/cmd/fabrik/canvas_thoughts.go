package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

// ---------------------------------------------------------------------------
// thought
// ---------------------------------------------------------------------------

func newCanvasThoughtCmd() *cobra.Command {
	root := &cobra.Command{Use: "thought", Short: "Canvas thoughts"}
	root.AddCommand(
		newCanvasThoughtListCmd(),
		newCanvasThoughtCreateCmd(),
		newCanvasThoughtUpdateCmd(),
		newCanvasThoughtDeleteCmd(),
		newCanvasThoughtSplitCmd(),
		newCanvasThoughtMoveCmd(),
	)
	return root
}

func newCanvasThoughtListCmd() *cobra.Command {
	var board, branch string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List thoughts of a board (optionally one branch)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas thought list --board BID [--branch BR]"))
			}
			var (
				list []canvasstore.Thought
				err  error
			)
			if strings.TrimSpace(branch) != "" {
				list, err = canvasstore.ListThoughtsByBranch(cmd.Context(), board, branch)
			} else {
				list, err = canvasstore.ListThoughts(cmd.Context(), board)
			}
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, list)
			}
			for _, t := range list {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  [%s]  %s\n", t.ID, t.Kind, t.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&branch, "branch", "", "branch id (optional)")
	return cmd
}

func newCanvasThoughtCreateCmd() *cobra.Command {
	var board, branch, parent, kind, title, body, fileRefs, meta string
	var posX, posY float64
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a thought",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" || strings.TrimSpace(title) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas thought create --board BID [--branch BR] [--parent TID] [--x X --y Y] --kind K --title T [--body B]"))
			}
			t, err := canvasstore.CreateThought(cmd.Context(), board, canvasstore.ThoughtInput{
				BranchID: branch, Kind: kind, Title: title, Body: body,
				FileRefsJSON: fileRefs, MetaJSON: meta,
			})
			if err != nil {
				return canvasErr(cmd, err)
			}
			hint := canvasstore.PlacementHint{AnchorThoughtID: parent}
			if cmd.Flags().Changed("x") && cmd.Flags().Changed("y") {
				hint.PreferredX = &posX
				hint.PreferredY = &posY
			}
			if _, perr := canvasstore.PlaceThought(cmd.Context(), board, t.ID, hint); perr != nil {
				return canvasErr(cmd, perr)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, t)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  [%s]  %s\n", t.ID, t.Kind, t.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&branch, "branch", "", "branch id (optional)")
	cmd.Flags().StringVar(&parent, "parent", "", "anchor parent thought id for placement (optional)")
	cmd.Flags().Float64Var(&posX, "x", 0, "preferred x coordinate (requires --y)")
	cmd.Flags().Float64Var(&posY, "y", 0, "preferred y coordinate (requires --x)")
	cmd.Flags().StringVar(&kind, "kind", "idea", "idea|decision|feature|todo-draft")
	cmd.Flags().StringVar(&title, "title", "", "thought title")
	cmd.Flags().StringVar(&body, "body", "", "thought body")
	cmd.Flags().StringVar(&fileRefs, "file-refs", "", "JSON array of file refs (default [])")
	cmd.Flags().StringVar(&meta, "meta", "", "JSON object (default {})")
	return cmd
}

func newCanvasThoughtUpdateCmd() *cobra.Command {
	var id, branch, kind, title, body, fileRefs, meta string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update a thought",
		RunE: func(cmd *cobra.Command, args []string) error {
			id = strings.TrimSpace(id)
			if id == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas thought update --id ID [--kind K] [--title T] [--body B]"))
			}
			cur, err := canvasstore.GetThought(cmd.Context(), id)
			if err != nil {
				return canvasErr(cmd, err)
			}
			in := canvasstore.ThoughtInput{
				Kind: cur.Kind, Title: cur.Title, Body: cur.Body,
				FileRefsJSON: cur.FileRefsJSON, MetaJSON: cur.MetaJSON,
			}
			if cur.BranchID != nil {
				in.BranchID = *cur.BranchID
			}
			if strings.TrimSpace(kind) != "" {
				in.Kind = kind
			}
			if strings.TrimSpace(title) != "" {
				in.Title = title
			}
			if cmd.Flags().Changed("body") {
				in.Body = body
			}
			if strings.TrimSpace(branch) != "" {
				in.BranchID = branch
			}
			if strings.TrimSpace(fileRefs) != "" {
				in.FileRefsJSON = fileRefs
			}
			if strings.TrimSpace(meta) != "" {
				in.MetaJSON = meta
			}
			t, err := canvasstore.UpdateThought(cmd.Context(), id, in)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, t)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  [%s]  %s\n", t.ID, t.Kind, t.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "thought id")
	cmd.Flags().StringVar(&branch, "branch", "", "branch id (optional)")
	cmd.Flags().StringVar(&kind, "kind", "", "idea|decision|feature|todo-draft")
	cmd.Flags().StringVar(&title, "title", "", "thought title")
	cmd.Flags().StringVar(&body, "body", "", "thought body")
	cmd.Flags().StringVar(&fileRefs, "file-refs", "", "JSON array of file refs")
	cmd.Flags().StringVar(&meta, "meta", "", "JSON object")
	return cmd
}

func newCanvasThoughtDeleteCmd() *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete a thought",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(id) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas thought delete --id ID"))
			}
			if err := canvasstore.DeleteThought(cmd.Context(), strings.TrimSpace(id)); err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, map[string]any{"id": strings.TrimSpace(id), "deleted": true})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s\n", strings.TrimSpace(id))
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "thought id")
	return cmd
}

func newCanvasThoughtSplitCmd() *cobra.Command {
	var thought, partsJSON string
	cmd := &cobra.Command{
		Use:   "split",
		Short: "Split a thought into child thoughts (local-only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(thought) == "" || strings.TrimSpace(partsJSON) == "" {
				return canvasErr(cmd, clierr.Usage(`fabrik: usage: fabrik canvas thought split --thought TID --parts '[{"kind":"idea","title":"A"}]'`))
			}
			var parts []canvasthink.SplitPart
			if err := json.Unmarshal([]byte(partsJSON), &parts); err != nil {
				return canvasErr(cmd, clierr.Usage(fmt.Sprintf("fabrik: invalid --parts JSON: %v", err)))
			}
			children, edges, err := canvasthink.SplitThought(cmd.Context(), thought, parts)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				if children == nil {
					children = []canvasstore.Thought{}
				}
				if edges == nil {
					edges = []canvasstore.Edge{}
				}
				return canvasOK(cmd, map[string]any{"children": children, "edges": edges})
			}
			for _, c := range children {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", c.ID, c.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&thought, "thought", "", "thought id")
	cmd.Flags().StringVar(&partsJSON, "parts", "", "JSON array of {kind,title,body} parts")
	return cmd
}

func newCanvasThoughtMoveCmd() *cobra.Command {
	var thought, branch string
	cmd := &cobra.Command{
		Use:   "move",
		Short: "Move a thought to another branch (omit --branch to clear)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(thought) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas thought move --thought TID [--branch BR]"))
			}
			t, err := canvasstore.MoveThoughtToBranch(cmd.Context(), thought, branch)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, t)
			}
			br := "(none)"
			if t.BranchID != nil {
				br = *t.BranchID
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", t.ID, br)
			return nil
		},
	}
	cmd.Flags().StringVar(&thought, "thought", "", "thought id")
	cmd.Flags().StringVar(&branch, "branch", "", "branch id (empty clears)")
	return cmd
}

// ---------------------------------------------------------------------------
// edge
// ---------------------------------------------------------------------------

func newCanvasEdgeCmd() *cobra.Command {
	root := &cobra.Command{Use: "edge", Short: "Canvas edges"}
	root.AddCommand(newCanvasEdgeCreateCmd(), newCanvasEdgeDeleteCmd())
	return root
}

func newCanvasEdgeCreateCmd() *cobra.Command {
	var board, from, to, kind string
	var autoLinked bool
	var confidence float64
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an edge between two thoughts",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" || strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas edge create --board BID --from F --to T [--kind K]"))
			}
			e, err := canvasstore.CreateEdge(cmd.Context(), board, from, to, kind, autoLinked, confidence)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, e)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s -> %s\n", e.ID, e.FromID, e.ToID)
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&from, "from", "", "from thought id")
	cmd.Flags().StringVar(&to, "to", "", "to thought id")
	cmd.Flags().StringVar(&kind, "kind", "relates", "leads_to|branch_of|implements|relates|blocks")
	cmd.Flags().BoolVar(&autoLinked, "auto", false, "auto-linked flag")
	cmd.Flags().Float64Var(&confidence, "confidence", 0, "confidence 0..1")
	return cmd
}

func newCanvasEdgeDeleteCmd() *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete an edge",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(id) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas edge delete --id ID"))
			}
			if err := canvasstore.DeleteEdge(cmd.Context(), strings.TrimSpace(id)); err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, map[string]any{"id": strings.TrimSpace(id), "deleted": true})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s\n", strings.TrimSpace(id))
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "edge id")
	return cmd
}
