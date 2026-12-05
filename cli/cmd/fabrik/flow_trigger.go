package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/flowtrigger"
)

func newFlowEnableCmd(enable bool) *cobra.Command {
	use := "enable <slug>"
	short := "Arm automatic triggers on a workflow"
	if !enable {
		use = "disable <slug>"
		short = "Pause automatic triggers on a workflow"
	}
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := canvasapi.CanvasSeedFlowPresets(); err != nil {
				return err
			}
			w, err := canvasapi.CanvasGetWorkflow(args[0], "")
			if err != nil {
				return err
			}
			updated, err := canvasapi.CanvasSetWorkflowEnabled(w.ID, enable)
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), updated)
			}
			state := "paused"
			if updated.Enabled {
				state = "armed"
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is now %s\n", updated.Slug, state)
			return err
		},
	}
}

func newFlowDaemonCmd() *cobra.Command {
	var repoPath string
	var port int
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Run the headless local trigger daemon (cron, file watch, webhook, events)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, running := flowtrigger.ReadDaemonInfo(); running {
				return flowtrigger.ErrDaemonAlreadyRunning
			}
			_ = repoPath
			if err := canvasapi.CanvasStartFlowTriggerManager(cmd.Context(), "cli", port); err != nil {
				return err
			}
			defer canvasapi.CanvasStopFlowTriggerManager()

			st, err := canvasapi.CanvasFlowTriggerStatus(flowRepoRoot(repoPath))
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				if jerr := encodeFlowJSON(cmd.OutOrStdout(), st); jerr != nil {
					return jerr
				}
			} else {
				if _, werr := fmt.Fprintf(cmd.OutOrStdout(),
					"Fabrik flow trigger daemon listening on %s (%d armed trigger(s))\n",
					st.WebhookBaseURL, st.ArmedCount); werr != nil {
					return werr
				}
			}

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
			defer signal.Stop(sigCh)
			select {
			case <-sigCh:
				return nil
			case <-cmd.Context().Done():
				return nil
			}
		},
	}
	cmd.Flags().StringVar(&repoPath, "repo", "", "default repository path")
	cmd.Flags().IntVar(&port, "port", 0, "loopback listen port (default ephemeral)")
	return cmd
}

func newFlowHooksCmd() *cobra.Command {
	var repoPath string
	root := &cobra.Command{
		Use:   "hooks",
		Short: "Manage git hooks for armed trigger.git_hook workflows",
	}
	root.PersistentFlags().StringVar(&repoPath, "repo", "", "repository path override")

	install := &cobra.Command{
		Use:   "install",
		Short: "Install or sync managed Fabrik git hook blocks",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := canvasapi.CanvasInstallGitHooks(flowRepoRoot(repoPath))
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), st)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Installed Fabrik git hooks in %s\n", st.HooksDir)
			return err
		},
	}
	uninstall := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove managed Fabrik git hook blocks while preserving custom hooks",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := canvasapi.CanvasUninstallGitHooks(flowRepoRoot(repoPath))
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), st)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Uninstalled Fabrik git hooks from %s\n", st.HooksDir)
			return err
		},
	}
	status := &cobra.Command{
		Use:   "status",
		Short: "Show git hook installation status",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := canvasapi.CanvasGitHooksStatus(flowRepoRoot(repoPath))
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), st)
			}
			for _, h := range st.Hooks {
				if _, werr := fmt.Fprintf(cmd.OutOrStdout(), "%s\tinstalled=%t\tblocking=%t\tworkflows=%s\n",
					h.Event, h.Installed, h.Blocking, strings.Join(h.Workflows, ",")); werr != nil {
					return werr
				}
			}
			return nil
		},
	}
	root.AddCommand(install, uninstall, status)
	return root
}

func newFlowTriggerCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "trigger",
		Short: "Dispatch git-hook, webhook, or Fabrik event triggers",
	}
	root.AddCommand(newFlowTriggerGitHookCmd(), newFlowTriggerEventCmd(), newFlowTriggerWebhookCmd())
	return root
}

func newFlowTriggerGitHookCmd() *cobra.Command {
	var repoPath string
	cmd := &cobra.Command{
		Use:   "git-hook <event> [-- hook-args...]",
		Short: "Handle an invoked git hook event",
		// Git passes hook arguments after the event (pre-push: remote name and URL), forwarded via "--".
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := canvasapi.CanvasDispatchGitHook(cmd.Context(), flowRepoRoot(repoPath), args[0], args[1:])
			if err != nil {
				return err
			}
			if canvasWantsJSON(cmd) {
				if jerr := encodeFlowJSON(cmd.OutOrStdout(), res); jerr != nil {
					return jerr
				}
			}
			if res.Blocked {
				return errors.New(res.Message)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&repoPath, "repo", "", "repository path override")
	return cmd
}

func newFlowTriggerEventCmd() *cobra.Command {
	var repoPath, issueID, issueKind, boardID, thoughtID string
	var priority int
	cmd := &cobra.Command{
		Use:   "event <event-name>",
		Short: "Dispatch a Fabrik domain event (e.g. issue.ready, canvas.thought_created)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ev := flowtrigger.FabrikEvent{
				Name:      args[0],
				RepoPath:  flowRepoRoot(repoPath),
				IssueID:   issueID,
				IssueKind: issueKind,
				BoardID:   boardID,
				ThoughtID: thoughtID,
				Priority:  priority,
			}
			if info, ok := flowtrigger.ReadDaemonInfo(); ok {
				return postFlowEventToDaemon(cmd, info, ev)
			}
			mgr := flowtrigger.NewManager(flowtrigger.ManagerConfig{DefaultRepo: ev.RepoPath})
			if err := mgr.Reload(cmd.Context()); err != nil {
				return err
			}
			return mgr.DispatchFabrikEvent(cmd.Context(), ev)
		},
	}
	cmd.Flags().StringVar(&repoPath, "repo", "", "repository path override")
	cmd.Flags().StringVar(&issueID, "issue", "", "issue ID")
	cmd.Flags().StringVar(&issueKind, "issue-kind", "", "issue kind")
	cmd.Flags().StringVar(&boardID, "board", "", "board ID")
	cmd.Flags().StringVar(&thoughtID, "thought", "", "thought ID")
	cmd.Flags().IntVar(&priority, "priority", 2, "issue priority")
	return cmd
}

// postFlowEventToDaemon forwards ev to a running daemon and writes the raw JSON
// body when the caller asked for JSON output.
func postFlowEventToDaemon(cmd *cobra.Command, info flowtrigger.DaemonInfo, ev flowtrigger.FabrikEvent) error {
	body, status, err := flowtrigger.PostDaemonJSON(cmd.Context(), info, "/internal/event", ev)
	if err != nil {
		return err
	}
	if status >= 400 {
		return fmt.Errorf("daemon rejected event (%d): %s", status, string(body))
	}
	if canvasWantsJSON(cmd) {
		if _, werr := cmd.OutOrStdout().Write(body); werr != nil {
			return werr
		}
	}
	return nil
}

func newFlowTriggerWebhookCmd() *cobra.Command {
	var dataJSON string
	var secret string
	cmd := &cobra.Command{
		Use:   "webhook <path-or-slug>",
		Short: "Send a local POST request to an armed webhook endpoint",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, ok := flowtrigger.ReadDaemonInfo()
			if !ok {
				return errors.New("fabrik: no active flow daemon or GUI running")
			}
			p := strings.TrimSpace(args[0])
			if !strings.HasPrefix(p, "/hooks/") {
				p = "/hooks/" + strings.TrimPrefix(p, "/")
			}
			payload := strings.TrimSpace(dataJSON)
			if payload == "" {
				payload = "{}"
			}
			req, err := http.NewRequestWithContext(cmd.Context(), http.MethodPost,
				fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, p), bytes.NewBufferString(payload))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			if strings.TrimSpace(secret) != "" {
				req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(secret))
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer func() {
				if cerr := resp.Body.Close(); cerr != nil {
					return
				}
			}()
			var out any
			if derr := json.NewDecoder(resp.Body).Decode(&out); derr != nil && !errors.Is(derr, io.EOF) {
				return derr
			}
			if resp.StatusCode >= 400 {
				return fmt.Errorf("webhook failed (%d)", resp.StatusCode)
			}
			if canvasWantsJSON(cmd) {
				return encodeFlowJSON(cmd.OutOrStdout(), out)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Webhook %s accepted (%d)\n", p, resp.StatusCode)
			return err
		},
	}
	cmd.Flags().StringVar(&dataJSON, "data", "{}", "JSON payload body")
	cmd.Flags().StringVar(&secret, "secret", "", "optional webhook secret (Bearer)")
	return cmd
}

func parseFlowCLIInputs(pairs []string) (map[string]any, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := make(map[string]any, len(pairs))
	for _, raw := range pairs {
		k, v, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("invalid --input %q (expected key=value)", raw)
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		switch val {
		case "true":
			out[key] = true
		case "false":
			out[key] = false
		default:
			if n, err := strconv.ParseInt(val, 10, 64); err == nil {
				out[key] = n
			} else {
				out[key] = v
			}
		}
	}
	return out, nil
}
