// Command canvas is the global thinking-canvas sidecar CLI (spec
// canvas-global-sidecar.md, section 8.1).
//
// Default project = most-recent last_opened_at when --project is omitted.
// Every command accepts the persistent --json flag; with --json all output
// uses the shared envelope {"ok":bool,"data"?:any,"error"?:string}.
package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

func newCanvasCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "canvas",
		Short: "Global thinking-canvas sidecar (canvas.db, never inside a repo)",
		Long: `Global thinking-canvas sidecar (SQLite canvas.db under FABRIK_CANVAS_DIR or ~/.fabrik).

Canvas lives beside tickets, never inside them: thoughts end in tickets only
via the promote wizard. Virtual projects (no linked repo) get no graph
grounding and no promote until linked. Default project = most-recent
last_opened_at. Use --json for the {"ok","data","error"} envelope on every
command.`,
	}
	root.PersistentFlags().Bool("json", false, "machine-readable envelope output {ok,data,error}")
	root.AddCommand(
		newCanvasProjectCmd(),
		newCanvasBoardCmd(),
		newCanvasThoughtCmd(),
		newCanvasEdgeCmd(),
		newCanvasBranchCmd(),
		newCanvasDecideCmd(),
		newCanvasPromoteCmd(),
		newCanvasAutolinkCmd(),
		newCanvasChatCmd(),
		newCanvasHandoffCmd(),
		newCanvasSyncStatusCmd(),
	)
	return root
}

// canvasWantsJSON reports whether --json was passed on cmd or any parent.
func canvasWantsJSON(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if f := c.PersistentFlags().Lookup("json"); f != nil {
			if v, err := strconv.ParseBool(f.Value.String()); err == nil && v {
				return true
			}
		}
		if f := c.Flags().Lookup("json"); f != nil {
			if v, err := strconv.ParseBool(f.Value.String()); err == nil && v {
				return true
			}
		}
	}
	return false
}

// canvasOK prints data wrapped in {"ok":true,"data":...} when --json is set.
func canvasOK(cmd *cobra.Command, data any) error {
	if !canvasWantsJSON(cmd) {
		return nil
	}
	if data == nil {
		data = map[string]any{}
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"ok": true, "data": data})
}

// canvasErr prints {"ok":false,"error":...} when --json is set and returns err.
func canvasErr(cmd *cobra.Command, err error) error {
	if err == nil {
		return nil
	}
	if canvasWantsJSON(cmd) {
		_ = json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"ok": false, "error": err.Error()})
	}
	return err
}

// resolveCanvasProjectID returns flagVal when set, else the most-recent project.
func resolveCanvasProjectID(cmd *cobra.Command, flagVal string) (string, error) {
	if strings.TrimSpace(flagVal) != "" {
		return strings.TrimSpace(flagVal), nil
	}
	most, err := canvasstore.MostRecentProject(cmd.Context())
	if err != nil {
		return "", err
	}
	if most == nil {
		return "", clierr.Usage("fabrik: no canvas project (create one with: fabrik canvas project create --title T)")
	}
	return most.ID, nil
}

// ---------------------------------------------------------------------------
// project
// ---------------------------------------------------------------------------

func newCanvasProjectCmd() *cobra.Command {
	root := &cobra.Command{Use: "project", Short: "Canvas projects (virtual until linked)"}
	root.AddCommand(
		newCanvasProjectListCmd(),
		newCanvasProjectCreateCmd(),
		newCanvasProjectLinkCmd(),
		newCanvasProjectUnlinkCmd(),
	)
	return root
}

func newCanvasProjectListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List projects (most-recent first)",
		RunE: func(cmd *cobra.Command, args []string) error {
			list, err := canvasstore.ListProjects(cmd.Context())
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, list)
			}
			for _, p := range list {
				repo := "(virtual)"
				if p.RepoPath != nil && strings.TrimSpace(*p.RepoPath) != "" {
					repo = *p.RepoPath
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %s\n", p.ID, p.Title, repo)
			}
			return nil
		},
	}
	return cmd
}

func newCanvasProjectCreateCmd() *cobra.Command {
	var title, repo string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a project (--repo DIR links it, omit for virtual)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(title) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas project create --title T [--repo DIR]"))
			}
			p, err := canvasstore.CreateProject(cmd.Context(), title, repo)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, p)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", p.ID, p.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "project title")
	cmd.Flags().StringVar(&repo, "repo", "", "link repo directory (omit for virtual brainstorming)")
	return cmd
}

func newCanvasProjectLinkCmd() *cobra.Command {
	var id, repo string
	cmd := &cobra.Command{
		Use:   "link",
		Short: "Link a project to a repo directory",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(id) == "" || strings.TrimSpace(repo) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas project link --id ID --repo DIR"))
			}
			p, err := canvasstore.LinkRepo(cmd.Context(), id, repo)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, p)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", p.ID, p.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "project id")
	cmd.Flags().StringVar(&repo, "repo", "", "repo directory")
	return cmd
}

func newCanvasProjectUnlinkCmd() *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "unlink",
		Short: "Unlink a project (back to virtual)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(id) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas project unlink --id ID"))
			}
			p, err := canvasstore.UnlinkRepo(cmd.Context(), id)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, p)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", p.ID, p.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "project id")
	return cmd
}

// ---------------------------------------------------------------------------
// board
// ---------------------------------------------------------------------------

func newCanvasBoardCmd() *cobra.Command {
	root := &cobra.Command{Use: "board", Short: "Canvas boards"}
	root.AddCommand(
		newCanvasBoardListCmd(),
		newCanvasBoardCreateCmd(),
		newCanvasBoardClusterCmd(),
		newCanvasBoardSortCmd(),
	)
	return root
}

func newCanvasBoardListCmd() *cobra.Command {
	var project string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List boards of a project (default: most-recent project)",
		RunE: func(cmd *cobra.Command, args []string) error {
			pid, err := resolveCanvasProjectID(cmd, project)
			if err != nil {
				return canvasErr(cmd, err)
			}
			list, err := canvasstore.ListBoards(cmd.Context(), pid)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, list)
			}
			for _, b := range list {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", b.ID, b.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "project id (default: most-recent)")
	return cmd
}

func newCanvasBoardCreateCmd() *cobra.Command {
	var project, title string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a board",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(title) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas board create --title T [--project PID]"))
			}
			pid, err := resolveCanvasProjectID(cmd, project)
			if err != nil {
				return canvasErr(cmd, err)
			}
			b, err := canvasstore.CreateBoard(cmd.Context(), pid, title)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				return canvasOK(cmd, b)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", b.ID, b.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "project id (default: most-recent)")
	cmd.Flags().StringVar(&title, "title", "", "board title")
	return cmd
}

func newCanvasBoardClusterCmd() *cobra.Command {
	var board string
	cmd := &cobra.Command{
		Use:   "cluster",
		Short: "Cluster thoughts on a board (layout only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas board cluster --board BID"))
			}
			clusters, positions, err := canvasthink.ClusterThoughts(cmd.Context(), strings.TrimSpace(board))
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				if clusters == nil {
					clusters = []canvasthink.Cluster{}
				}
				if positions == nil {
					positions = []canvasstore.Position{}
				}
				return canvasOK(cmd, map[string]any{"clusters": clusters, "positions": positions})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "clusters %d  positions %d\n", len(clusters), len(positions))
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	return cmd
}

func newCanvasBoardSortCmd() *cobra.Command {
	var board, mode string
	cmd := &cobra.Command{
		Use:   "sort",
		Short: "Sort thoughts on a board (layout only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(board) == "" {
				return canvasErr(cmd, clierr.Usage("fabrik: usage: fabrik canvas board sort --board BID [--mode grid|flow]"))
			}
			positions, err := canvasthink.SortBoard(cmd.Context(), strings.TrimSpace(board), mode)
			if err != nil {
				return canvasErr(cmd, err)
			}
			if canvasWantsJSON(cmd) {
				if positions == nil {
					positions = []canvasstore.Position{}
				}
				return canvasOK(cmd, positions)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "sorted %d thoughts\n", len(positions))
			return nil
		},
	}
	cmd.Flags().StringVar(&board, "board", "", "board id")
	cmd.Flags().StringVar(&mode, "mode", "", "grid|flow (default grid)")
	return cmd
}
