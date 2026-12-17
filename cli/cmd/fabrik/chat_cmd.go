package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/guiinstall"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

const (
	defaultGUICommandTimeout = 15 * time.Second
	maxPromptStdinBytes      = 2 << 20
	pipeReadWait             = 150 * time.Millisecond
)

// chatPromptOptions holds the prompt flags shared by `fabrik` and `fabrik chat`.
type chatPromptOptions struct {
	Detach            bool
	Background        bool
	NoFocus           bool
	Wait              bool
	Follow            bool
	CancelOnInterrupt bool
	Draft             bool
	Session           string
	Continue          bool
	Steer             bool
	Provider          string
	Model             string
	Agent             string
	Thinking          string
	Access            string
	Worktree          bool
	Branch            string
	Title             string
	Cwd               bool
	Stdin             bool
	JSON              bool
	Timeout           time.Duration
}

func addChatPromptFlags(fs *pflag.FlagSet, o *chatPromptOptions) {
	fs.BoolVarP(&o.Detach, "detach", "d", false, "run in the background without focusing the GUI")
	fs.BoolVar(&o.Background, "background", false, "alias for --detach")
	fs.BoolVar(&o.NoFocus, "no-focus", false, "alias for --detach")
	fs.BoolVarP(&o.Wait, "wait", "w", false, "stream the reply until the turn completes")
	fs.BoolVarP(&o.Follow, "follow", "f", false, "follow the session stream")
	fs.BoolVar(&o.CancelOnInterrupt, "cancel-on-interrupt", false, "cancel the turn when interrupted (Ctrl-C)")
	fs.BoolVar(&o.Draft, "draft", false, "prefill the composer without sending")
	fs.StringVarP(&o.Session, "session", "s", "", "chat session id")
	fs.BoolVarP(&o.Continue, "continue", "c", false, "continue the latest chat session")
	fs.BoolVar(&o.Steer, "steer", false, "steer the active turn instead of queueing")
	fs.StringVarP(&o.Provider, "provider", "p", "", "ACP provider id")
	fs.StringVarP(&o.Model, "model", "m", "", "model id")
	fs.StringVar(&o.Agent, "agent", "", "agent name")
	fs.StringVar(&o.Thinking, "thinking", "", "thinking level")
	fs.StringVar(&o.Access, "access", "", "access mode")
	fs.BoolVar(&o.Worktree, "worktree", false, "run in a worktree")
	fs.StringVar(&o.Branch, "branch", "", "worktree branch slug")
	fs.StringVar(&o.Title, "title", "", "chat title")
	fs.BoolVar(&o.Cwd, "cwd", false, "use the exact current directory instead of walking up to the repo root")
	fs.BoolVar(&o.Stdin, "stdin", false, "read the prompt from stdin")
	fs.BoolVar(&o.JSON, "json", false, "machine-readable JSON output")
	fs.DurationVar(&o.Timeout, "timeout", defaultGUICommandTimeout, "how long to wait for the GUI to start")
}

func (o *chatPromptOptions) Detached() bool {
	return o.Detach || o.Background || o.NoFocus
}

func (o *chatPromptOptions) Streams() bool {
	return o.Wait || o.Follow
}

// hasExplicitChatFlag reports whether any prompt-routing chat flag was passed.
// It deliberately checks flags local to cmd (root or `fabrik chat`).
func (o *chatPromptOptions) hasExplicitChatFlag(cmd *cobra.Command) bool {
	if cmd == nil {
		return false
	}
	for _, name := range []string{
		"detach", "background", "no-focus", "wait", "follow", "draft",
		"session", "continue", "provider", "model", "agent", "thinking",
		"access", "worktree", "branch", "title", "cwd", "stdin",
		"steer", "cancel-on-interrupt", "json", "timeout",
	} {
		if f := cmd.Flags().Lookup(name); f != nil && f.Changed {
			return true
		}
	}
	return false
}

func (o *chatPromptOptions) validate() error {
	if !o.Draft {
		return nil
	}
	if o.Detached() {
		return clierr.Usage("fabrik: --draft cannot be combined with --detach/--background/--no-focus")
	}
	if o.Streams() {
		return clierr.Usage("fabrik: --draft cannot be combined with --wait/--follow")
	}
	return nil
}

// resolveTargetProjectDir resolves the repo path sent to the GUI: the Fabrik
// store root, else the nearest git root, else the absolute start directory.
// cwdOnly skips the ancestor walk.
func resolveTargetProjectDir(cwdOnly bool) (string, error) {
	start := repoStartDir()
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("fabrik: resolve repo path %q: %w", start, err)
	}
	abs = filepath.Clean(abs)
	if cwdOnly {
		return abs, nil
	}
	if root, rerr := store.RequireRepo(abs); rerr == nil && strings.TrimSpace(root) != "" {
		return filepath.Clean(root), nil
	}
	for dir := abs; ; {
		if _, serr := os.Stat(filepath.Join(dir, ".git")); serr == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return abs, nil
}

func buildPrompt(cmd *cobra.Command, opts *chatPromptOptions, args []string) (string, error) {
	argParts := make([]string, 0, len(args))
	dashStdin := false
	for _, a := range args {
		if a == "-" {
			dashStdin = true
			continue
		}
		argParts = append(argParts, a)
	}
	argText := strings.Join(argParts, " ")
	if opts.Stdin || dashStdin {
		data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), maxPromptStdinBytes))
		if err != nil {
			return "", fmt.Errorf("fabrik: read stdin: %w", err)
		}
		return joinPromptParts(argText, string(data)), nil
	}
	if len(argParts) > 0 {
		data, rerr := autoReadPipedStdin(cmd.InOrStdin())
		if rerr != nil {
			return "", fmt.Errorf("fabrik: read stdin: %w", rerr)
		}
		if strings.TrimSpace(string(data)) != "" {
			return joinPromptParts(argText, string(data)), nil
		}
	}
	return argText, nil
}

func joinPromptParts(argsText, stdinText string) string {
	a := strings.TrimSpace(argsText)
	s := strings.TrimSpace(stdinText)
	switch {
	case a == "":
		return s
	case s == "":
		return a
	default:
		return a + "\n\n" + s
	}
}

// autoReadPipedStdin reads piped stdin without ever blocking on an idle,
// unclosed parent pipe. Non-file readers (tests, SetIn) are read synchronously.
// A pipe timeout returns (nil, nil): no data is ready, not a read failure.
func autoReadPipedStdin(in io.Reader) ([]byte, error) {
	if in == nil {
		return nil, nil
	}
	f, ok := in.(*os.File)
	if !ok {
		data, err := io.ReadAll(io.LimitReader(in, maxPromptStdinBytes))
		if err != nil {
			return nil, err
		}
		return data, nil
	}
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	mode := fi.Mode()
	if mode.IsRegular() {
		if fi.Size() == 0 {
			return nil, nil
		}
		data, rerr := io.ReadAll(io.LimitReader(f, maxPromptStdinBytes))
		if rerr != nil {
			return nil, rerr
		}
		return data, nil
	}
	if mode&os.ModeNamedPipe == 0 {
		return nil, nil
	}
	type readResult struct {
		err  error
		data []byte
	}
	ch := make(chan readResult, 1)
	go func() {
		data, rerr := io.ReadAll(io.LimitReader(f, maxPromptStdinBytes))
		ch <- readResult{data: data, err: rerr}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		return r.data, nil
	case <-time.After(pipeReadWait):
		return nil, nil
	}
}

// ---------------------------------------------------------------------------
// GUI chat JSON contract
// ---------------------------------------------------------------------------

type cliChatOpenRequest struct {
	RepoPath      string `json:"repo_path"`
	Prompt        string `json:"prompt"`
	SessionID     string `json:"session_id"`
	ContinueLast  bool   `json:"continue_last"`
	Draft         bool   `json:"draft"`
	Background    bool   `json:"background"`
	Steer         bool   `json:"steer"`
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	Agent         string `json:"agent"`
	ThinkingLevel string `json:"thinking_level"`
	AccessMode    string `json:"access_mode"`
	Worktree      bool   `json:"worktree"`
	BranchSlug    string `json:"branch_slug"`
	Title         string `json:"title"`
}

type cliChatOpenResponse struct {
	OK             bool   `json:"ok"`
	SessionID      string `json:"session_id"`
	BoardID        string `json:"board_id"`
	ProjectID      string `json:"project_id"`
	RepoPath       string `json:"repo_path"`
	Title          string `json:"title"`
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	Agent          string `json:"agent"`
	WorktreePath   string `json:"worktree_path"`
	WorktreeBranch string `json:"worktree_branch"`
	Started        bool   `json:"started"`
	Queued         bool   `json:"queued"`
	Draft          bool   `json:"draft"`
	Focused        bool   `json:"focused"`
	Error          string `json:"error"`
}

type cliChatListRequest struct {
	RepoPath   string `json:"repo_path"`
	All        bool   `json:"all"`
	ActiveOnly bool   `json:"active_only"`
	Limit      int    `json:"limit"`
}

type cliChatSessionSummary struct {
	SessionID      string `json:"session_id"`
	BoardID        string `json:"board_id"`
	ProjectID      string `json:"project_id"`
	RepoPath       string `json:"repo_path"`
	Title          string `json:"title"`
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	Agent          string `json:"agent"`
	Status         string `json:"status"`
	Active         bool   `json:"active"`
	TurnID         string `json:"turn_id"`
	QueuedCount    int    `json:"queued_count"`
	QueuePaused    bool   `json:"queue_paused"`
	WaitingInput   bool   `json:"waiting_input"`
	WorktreeBranch string `json:"worktree_branch"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type cliChatListResponse struct {
	OK       bool                    `json:"ok"`
	Sessions []cliChatSessionSummary `json:"sessions"`
	Error    string                  `json:"error"`
}

type cliChatStatusRequest struct {
	SessionID string `json:"session_id"`
	RepoPath  string `json:"repo_path"`
}

type cliChatSessionStatus struct {
	cliChatSessionSummary
	LastMessageRole    string          `json:"last_message_role"`
	LastMessagePreview string          `json:"last_message_preview"`
	PendingQuestions   json.RawMessage `json:"pending_questions"`
	PendingPermissions json.RawMessage `json:"pending_permissions"`
}

type cliChatStatusResponse struct {
	OK      bool                 `json:"ok"`
	Session cliChatSessionStatus `json:"session"`
	Error   string               `json:"error"`
}

type cliChatCancelRequest struct {
	SessionID string `json:"session_id"`
	Hard      bool   `json:"hard"`
}

type cliChatCancelResponse struct {
	OK        bool   `json:"ok"`
	SessionID string `json:"session_id"`
	Hard      bool   `json:"hard"`
	Error     string `json:"error"`
}

type cliChatLogsRequest struct {
	SessionID string `json:"session_id"`
	RepoPath  string `json:"repo_path"`
	Limit     int    `json:"limit"`
}

type cliChatMessage struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

type cliChatLogsResponse struct {
	OK        bool             `json:"ok"`
	SessionID string           `json:"session_id"`
	Messages  []cliChatMessage `json:"messages"`
	Error     string           `json:"error"`
}

type cliChatModelsRequest struct {
	Provider string `json:"provider"`
}

type cliChatModelsResponse struct {
	OK              bool                              `json:"ok"`
	DefaultProvider string                            `json:"default_provider"`
	DefaultModel    string                            `json:"default_model"`
	Providers       []canvasapi.CLIChatProviderOption `json:"providers"`
	Error           string                            `json:"error"`
}

type cliChatStreamRequest struct {
	SessionID string `json:"session_id"`
	Follow    bool   `json:"follow"`
}

type cliChatStreamLine struct {
	Type      string          `json:"type"`
	SessionID string          `json:"session_id"`
	TurnID    string          `json:"turn_id"`
	Index     int             `json:"index"`
	Event     json.RawMessage `json:"event"`
	Replies   []string        `json:"replies"`
	Error     string          `json:"error"`
}

type cliChatPatchEvent struct {
	Kind       string          `json:"kind"`
	Reply      string          `json:"reply"`
	Text       string          `json:"text"`
	Delta      string          `json:"delta"`
	Detail     string          `json:"detail"`
	Tool       string          `json:"tool"`
	ToolKind   string          `json:"tool_kind"`
	Status     string          `json:"status"`
	Title      string          `json:"title"`
	Agent      string          `json:"agent"`
	Confirm    bool            `json:"confirm"`
	Question   json.RawMessage `json:"question"`
	Permission json.RawMessage `json:"permission"`
}

// ---------------------------------------------------------------------------
// chat command tree
// ---------------------------------------------------------------------------

func newChatCmd() *cobra.Command {
	opts := &chatPromptOptions{}
	cmd := &cobra.Command{
		Use:   "chat",
		Short: "Send a prompt to the Fabrik Desktop GUI chat or manage GUI chat sessions",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChatPrompt(cmd, opts, args)
		},
	}
	addChatPromptFlags(cmd.Flags(), opts)
	cmd.AddCommand(
		newChatListCmd(),
		newChatStatusCmd(),
		newChatOpenCmd(),
		newChatAttachCmd(),
		newChatLogsCmd(),
		newChatReplyCmd(),
		newChatCancelCmd(),
		newChatModelsCmd(),
	)
	return cmd
}

func runChatPrompt(cmd *cobra.Command, opts *chatPromptOptions, args []string) error {
	if len(args) == 0 && !opts.Stdin && !opts.Continue && opts.Session == "" {
		return cmd.Help()
	}
	if _, err := detectGUI(cmd.Context()); err != nil {
		if errors.Is(err, guiinstall.ErrGUINotInstalled) {
			return errors.New(guiRequiredMessage)
		}
		return err
	}
	return runGUIChatPrompt(cmd, opts, args)
}

func runGUIChatPrompt(cmd *cobra.Command, opts *chatPromptOptions, args []string) error {
	if err := opts.validate(); err != nil {
		return err
	}
	prompt, err := buildPrompt(cmd, opts, args)
	if err != nil {
		return err
	}
	if strings.TrimSpace(prompt) == "" && !opts.Continue && opts.Session == "" {
		return clierr.Usage("fabrik: prompt is required (or use --continue / --session)")
	}
	repoPath, err := resolveTargetProjectDir(opts.Cwd)
	if err != nil {
		return err
	}
	client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
		Background: opts.Detached(),
		Timeout:    opts.Timeout,
	})
	if err != nil {
		return err
	}
	return sendChatPrompt(cmd, client, opts, repoPath, prompt)
}

func sendChatPrompt(cmd *cobra.Command, client *hostipc.Client, opts *chatPromptOptions, repoPath, prompt string) error {
	req := cliChatOpenRequest{
		RepoPath:      repoPath,
		Prompt:        prompt,
		SessionID:     opts.Session,
		ContinueLast:  opts.Continue,
		Draft:         opts.Draft,
		Background:    opts.Detached(),
		Steer:         opts.Steer,
		Provider:      opts.Provider,
		Model:         opts.Model,
		Agent:         opts.Agent,
		ThinkingLevel: opts.Thinking,
		AccessMode:    opts.Access,
		Worktree:      opts.Worktree,
		BranchSlug:    opts.Branch,
		Title:         opts.Title,
	}
	var resp cliChatOpenResponse
	if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/open", req, &resp); err != nil {
		return err
	}
	if opts.JSON {
		return encodeJSONOut(cmd, resp)
	}
	printOpenResult(cmd, resp, opts)
	if opts.Streams() && !opts.Draft && !resp.Draft {
		sid := strings.TrimSpace(resp.SessionID)
		if sid == "" {
			sid = strings.TrimSpace(opts.Session)
		}
		if sid == "" {
			return errors.New("fabrik: GUI did not return a session id to stream")
		}
		return streamChatSession(cmd.Context(), cmd, client, sid, opts.Follow, opts.CancelOnInterrupt)
	}
	return nil
}

func printOpenResult(cmd *cobra.Command, resp cliChatOpenResponse, opts *chatPromptOptions) {
	switch {
	case resp.Draft || opts.Draft:
		if resp.SessionID != "" {
			writeOut(cmd, "Draft saved to session %s\n", resp.SessionID)
		} else {
			writeOutLn(cmd, "Draft saved")
		}
	case resp.SessionID != "":
		writeOut(cmd, "Session %s\n", resp.SessionID)
	case resp.Focused:
		writeOutLn(cmd, "Focused Fabrik GUI")
	default:
		writeOutLn(cmd, "OK")
	}
}

// ---------------------------------------------------------------------------
// chat subcommands
// ---------------------------------------------------------------------------

func newChatListCmd() *cobra.Command {
	var all, active, asJSON bool
	var limit int
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List GUI chat sessions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			repoPath, err := resolveTargetProjectDir(false)
			if err != nil {
				return err
			}
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: true,
				Timeout:    defaultGUICommandTimeout,
			})
			if err != nil {
				return err
			}
			var resp cliChatListResponse
			req := cliChatListRequest{RepoPath: repoPath, All: all, ActiveOnly: active, Limit: limit}
			if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/list", req, &resp); err != nil {
				return err
			}
			if asJSON {
				return encodeJSONOut(cmd, resp)
			}
			printChatSessions(cmd, resp.Sessions)
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "include sessions from every repository")
	cmd.Flags().BoolVar(&active, "active", false, "only active sessions")
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum number of sessions")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

func newChatStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status [session-id]",
		Short: "Show a GUI chat session's status",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sid := ""
			if len(args) == 1 {
				sid = strings.TrimSpace(args[0])
			}
			repoPath, err := resolveTargetProjectDir(false)
			if err != nil {
				return err
			}
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: true,
				Timeout:    defaultGUICommandTimeout,
			})
			if err != nil {
				return err
			}
			var resp cliChatStatusResponse
			req := cliChatStatusRequest{SessionID: sid, RepoPath: repoPath}
			if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/status", req, &resp); err != nil {
				return err
			}
			if asJSON {
				return encodeJSONOut(cmd, resp)
			}
			printChatStatus(cmd, resp.Session)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

func newChatOpenCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "open [session-id]",
		Aliases: []string{"show"},
		Short:   "Open or focus a chat session in the Fabrik Desktop GUI",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sid := ""
			if len(args) == 1 {
				sid = strings.TrimSpace(args[0])
			}
			repoPath, err := resolveTargetProjectDir(false)
			if err != nil {
				return err
			}
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: false,
				Timeout:    defaultGUICommandTimeout,
			})
			if err != nil {
				return err
			}
			req := cliChatOpenRequest{
				RepoPath:     repoPath,
				SessionID:    sid,
				ContinueLast: sid == "",
			}
			var resp cliChatOpenResponse
			if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/open", req, &resp); err != nil {
				if sid == "" {
					var wresp cliGUIWindowResponse
					if _, werr := postGUIJSON(cmd.Context(), client, "/v1/cli/gui/window",
						cliGUIWindowRequest{Action: "focus", RepoPath: repoPath}, &wresp); werr == nil {
						if asJSON {
							return encodeJSONOut(cmd, wresp)
						}
						writeOutLn(cmd, "Focused Fabrik GUI")
						return nil
					}
				}
				return err
			}
			if asJSON {
				return encodeJSONOut(cmd, resp)
			}
			if resp.SessionID != "" {
				writeOut(cmd, "Session %s\n", resp.SessionID)
			} else {
				writeOutLn(cmd, "Opened Fabrik GUI")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

func newChatAttachCmd() *cobra.Command {
	var cancelOnInterrupt bool
	cmd := &cobra.Command{
		Use:     "attach [session-id]",
		Aliases: []string{"tail", "watch"},
		Short:   "Attach to a live chat session stream",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sid := ""
			if len(args) == 1 {
				sid = strings.TrimSpace(args[0])
			}
			repoPath := ""
			if sid == "" {
				var rerr error
				repoPath, rerr = resolveTargetProjectDir(false)
				if rerr != nil {
					return rerr
				}
			}
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: true,
				Timeout:    defaultGUICommandTimeout,
			})
			if err != nil {
				return err
			}
			if sid == "" {
				var listResp cliChatListResponse
				req := cliChatListRequest{RepoPath: repoPath, Limit: 1}
				if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/list", req, &listResp); err != nil {
					return err
				}
				if len(listResp.Sessions) == 0 {
					return fmt.Errorf("fabrik: no chat sessions found for %s; start one with 'fabrik \"prompt\"'", repoPath)
				}
				sid = strings.TrimSpace(listResp.Sessions[0].SessionID)
				if sid == "" {
					return fmt.Errorf("fabrik: chat session list for %s returned an empty session id", repoPath)
				}
			}
			return streamChatSession(cmd.Context(), cmd, client, sid, true, cancelOnInterrupt)
		},
	}
	cmd.Flags().BoolVar(&cancelOnInterrupt, "cancel-on-interrupt", false, "cancel the turn when interrupted (Ctrl-C)")
	return cmd
}

func newChatLogsCmd() *cobra.Command {
	var limit int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "logs [session-id]",
		Short: "Print a GUI chat session's conversation",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sid := ""
			if len(args) == 1 {
				sid = strings.TrimSpace(args[0])
			}
			repoPath, err := resolveTargetProjectDir(false)
			if err != nil {
				return err
			}
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: true,
				Timeout:    defaultGUICommandTimeout,
			})
			if err != nil {
				return err
			}
			var resp cliChatLogsResponse
			req := cliChatLogsRequest{SessionID: sid, RepoPath: repoPath, Limit: limit}
			if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/logs", req, &resp); err != nil {
				return err
			}
			if asJSON {
				return encodeJSONOut(cmd, resp)
			}
			printChatLogs(cmd, resp)
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum number of messages")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

func newChatReplyCmd() *cobra.Command {
	var steer, wait, detach, asJSON bool
	cmd := &cobra.Command{
		Use:   "reply <session-id> <message...>",
		Short: "Send a follow-up message to a chat session",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				return clierr.Usage("fabrik: usage: fabrik chat reply <session-id> <message...>")
			}
			sid := strings.TrimSpace(args[0])
			prompt := strings.Join(args[1:], " ")
			if sid == "" || strings.TrimSpace(prompt) == "" {
				return clierr.Usage("fabrik: usage: fabrik chat reply <session-id> <message...>")
			}
			repoPath, err := resolveTargetProjectDir(false)
			if err != nil {
				return err
			}
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: detach,
				Timeout:    defaultGUICommandTimeout,
			})
			if err != nil {
				return err
			}
			req := cliChatOpenRequest{
				RepoPath:   repoPath,
				Prompt:     prompt,
				SessionID:  sid,
				Background: detach,
				Steer:      steer,
			}
			var resp cliChatOpenResponse
			if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/open", req, &resp); err != nil {
				return err
			}
			if asJSON {
				return encodeJSONOut(cmd, resp)
			}
			writeOut(cmd, "Session %s\n", sid)
			if wait {
				if resp.SessionID != "" {
					sid = resp.SessionID
				}
				return streamChatSession(cmd.Context(), cmd, client, sid, false, false)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&steer, "steer", false, "steer the active turn instead of queueing")
	cmd.Flags().BoolVar(&wait, "wait", false, "stream the reply until the turn completes")
	cmd.Flags().BoolVar(&detach, "detach", false, "run in the background without focusing the GUI")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

func newChatCancelCmd() *cobra.Command {
	var hard, asJSON bool
	cmd := &cobra.Command{
		Use:   "cancel <session-id>",
		Short: "Cancel a GUI chat session's active turn",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return clierr.Usage("fabrik: usage: fabrik chat cancel <session-id>")
			}
			sid := strings.TrimSpace(args[0])
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: true,
				Timeout:    defaultGUICommandTimeout,
			})
			if err != nil {
				return err
			}
			var resp cliChatCancelResponse
			req := cliChatCancelRequest{SessionID: sid, Hard: hard}
			if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/chat/cancel", req, &resp); err != nil {
				return err
			}
			if asJSON {
				return encodeJSONOut(cmd, resp)
			}
			if resp.SessionID != "" {
				sid = resp.SessionID
			}
			if resp.Hard || hard {
				writeOut(cmd, "Cancelled session %s (hard)\n", sid)
			} else {
				writeOut(cmd, "Cancelled session %s\n", sid)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&hard, "hard", false, "hard-cancel the session")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

func newChatModelsCmd() *cobra.Command {
	var provider string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "models",
		Short: "List chat providers and models",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := loadChatModels(cmd.Context(), provider)
			if err != nil {
				return err
			}
			if asJSON {
				return encodeJSONOut(cmd, resp)
			}
			printChatModels(cmd, resp)
			return nil
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "filter by provider id")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

// loadChatModels prefers a live GUI's /v1/cli/chat/models; when the GUI is
// installed but closed it resolves the catalog in-process without booting it.
func loadChatModels(ctx context.Context, provider string) (cliChatModelsResponse, error) {
	if c, err := loadHostClient(""); err == nil {
		if health, herr := c.Health(ctx); herr == nil && health.Kind == "gui" {
			if tok, terr := c.MintAdmin(); terr == nil {
				var resp cliChatModelsResponse
				req := cliChatModelsRequest{Provider: provider}
				if _, perr := postGUIJSON(ctx, c.WithToken(tok), "/v1/cli/chat/models", req, &resp); perr == nil {
					return resp, nil
				}
			}
		}
	}
	if _, derr := detectGUI(ctx); derr != nil {
		if errors.Is(derr, guiinstall.ErrGUINotInstalled) {
			return cliChatModelsResponse{}, errors.New(guiRequiredMessage)
		}
		return cliChatModelsResponse{}, derr
	}
	cat, err := listChatCatalog(ctx, provider)
	if err != nil {
		return cliChatModelsResponse{}, err
	}
	providers := cat.Providers
	if providers == nil {
		providers = []canvasapi.CLIChatProviderOption{}
	}
	return cliChatModelsResponse{
		OK:              true,
		DefaultProvider: cat.DefaultProvider,
		DefaultModel:    cat.DefaultModel,
		Providers:       providers,
	}, nil
}

// ---------------------------------------------------------------------------
// chat output formatting
// ---------------------------------------------------------------------------

func printChatSessions(cmd *cobra.Command, sessions []cliChatSessionSummary) {
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	writeOutTo(w, "SESSION\tSTATUS\tPROVIDER/MODEL\tAGE\tTITLE\n")
	for _, s := range sessions {
		status := strings.TrimSpace(s.Status)
		if status == "" {
			if s.Active {
				status = "active"
			} else {
				status = "idle"
			}
		}
		if s.WaitingInput {
			status += " (waiting)"
		}
		if s.QueuedCount > 0 {
			if s.QueuePaused {
				status += fmt.Sprintf(" (%d queued, paused)", s.QueuedCount)
			} else {
				status += fmt.Sprintf(" (%d queued)", s.QueuedCount)
			}
		}
		pm := strings.TrimSpace(s.Provider)
		if s.Model != "" {
			if pm != "" {
				pm += "/" + s.Model
			} else {
				pm = s.Model
			}
		}
		title := s.Title
		if title == "" {
			title = "(untitled)"
		}
		writeOutTo(w, "%s\t%s\t%s\t%s\t%s\n", s.SessionID, status, pm, formatSessionAge(s.UpdatedAt, s.CreatedAt), title)
	}
	//nolint:errcheck,gosec // best-effort table flush
	w.Flush()
}

func formatSessionAge(updatedAt, createdAt string) string {
	raw := strings.TrimSpace(updatedAt)
	if raw == "" {
		raw = strings.TrimSpace(createdAt)
	}
	if raw == "" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339, raw)
	}
	if err != nil {
		return "-"
	}
	d := time.Since(t)
	if d < 0 {
		return "now"
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func printChatStatus(cmd *cobra.Command, s cliChatSessionStatus) {
	if s.SessionID != "" {
		writeOut(cmd, "Session: %s\n", s.SessionID)
	}
	if s.Title != "" {
		writeOut(cmd, "Title: %s\n", s.Title)
	}
	if s.RepoPath != "" {
		writeOut(cmd, "Repo: %s\n", s.RepoPath)
	}
	status := strings.TrimSpace(s.Status)
	if status == "" {
		if s.Active {
			status = "active"
		} else {
			status = "idle"
		}
	} else if s.Active && !strings.Contains(strings.ToLower(status), "active") {
		status += " (active)"
	}
	writeOut(cmd, "Status: %s\n", status)
	pm := strings.TrimSpace(s.Provider)
	if s.Model != "" {
		if pm != "" {
			pm += "/" + s.Model
		} else {
			pm = s.Model
		}
	}
	if pm != "" {
		writeOut(cmd, "Provider/Model: %s\n", pm)
	}
	if s.Agent != "" {
		writeOut(cmd, "Agent: %s\n", s.Agent)
	}
	if s.TurnID != "" {
		writeOut(cmd, "Turn: %s\n", s.TurnID)
	}
	if s.BoardID != "" {
		writeOut(cmd, "Board: %s\n", s.BoardID)
	}
	if s.QueuedCount > 0 || s.QueuePaused {
		paused := ""
		if s.QueuePaused {
			paused = " (paused)"
		}
		writeOut(cmd, "Queue: %d queued%s\n", s.QueuedCount, paused)
	}
	if s.WaitingInput {
		writeOutLn(cmd, "Waiting input: yes")
	} else {
		writeOutLn(cmd, "Waiting input: no")
	}
	if s.WorktreeBranch != "" {
		writeOut(cmd, "Worktree branch: %s\n", s.WorktreeBranch)
	}
	if s.LastMessagePreview != "" {
		role := s.LastMessageRole
		if role == "" {
			role = "message"
		}
		writeOut(cmd, "Last %s: %s\n", role, s.LastMessagePreview)
	}
	if q := rawJSONCount(s.PendingQuestions); q != "" {
		writeOut(cmd, "Pending questions: %s\n", q)
	}
	if p := rawJSONCount(s.PendingPermissions); p != "" {
		writeOut(cmd, "Pending permissions: %s\n", p)
	}
	if s.UpdatedAt != "" {
		writeOut(cmd, "Updated: %s\n", s.UpdatedAt)
	}
	if s.CreatedAt != "" {
		writeOut(cmd, "Created: %s\n", s.CreatedAt)
	}
}

func rawJSONCount(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		return strconv.Itoa(len(arr))
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return strconv.Itoa(n)
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		return "1"
	}
	return ""
}

func printChatLogs(cmd *cobra.Command, resp cliChatLogsResponse) {
	for _, m := range resp.Messages {
		role := m.Role
		if role == "" {
			role = "message"
		}
		writeOut(cmd, "[%s] %s\n", role, m.Body)
	}
}

func printChatModels(cmd *cobra.Command, resp cliChatModelsResponse) {
	if resp.DefaultProvider != "" {
		writeOut(cmd, "Default provider: %s\n", resp.DefaultProvider)
	}
	if resp.DefaultModel != "" {
		writeOut(cmd, "Default model: %s\n", resp.DefaultModel)
	}
	if resp.DefaultProvider != "" || resp.DefaultModel != "" {
		writeOutLn(cmd)
	}
	for _, p := range resp.Providers {
		mark := "  "
		isDefault := p.IsDefault || (resp.DefaultProvider != "" && strings.EqualFold(p.ID, resp.DefaultProvider))
		if isDefault {
			mark = "* "
		}
		label := p.Name
		if label == "" {
			label = p.ID
		}
		writeOut(cmd, "%s%s (%s)", mark, p.ID, label)
		if !p.Enabled {
			writeOut(cmd, " [disabled]")
		}
		if isDefault {
			writeOut(cmd, " [default]")
		}
		writeOutLn(cmd)
		defaultModel := p.DefaultModel
		if isDefault && resp.DefaultModel != "" {
			defaultModel = resp.DefaultModel
		}
		for _, m := range p.Models {
			mmark := "    "
			if defaultModel != "" && m.ID == defaultModel {
				mmark = "  * "
			}
			name := m.Name
			if name == "" {
				name = m.ID
			}
			if name == m.ID {
				writeOut(cmd, "%s%s\n", mmark, m.ID)
			} else {
				writeOut(cmd, "%s%s  %s\n", mmark, m.ID, name)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// live stream renderer
// ---------------------------------------------------------------------------

func streamChatSession(parent context.Context, cmd *cobra.Command, client *hostipc.Client, sessionID string, follow, cancelOnInterrupt bool) error {
	body, err := json.Marshal(cliChatStreamRequest{SessionID: sessionID, Follow: follow})
	if err != nil {
		return fmt.Errorf("fabrik: encode stream request: %w", err)
	}
	ctx, stop := notifyInterruptContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	resp, err := client.StreamPost(ctx, "/v1/cli/chat/stream", body)
	if err != nil {
		if isInterruptCtx(parent, ctx) {
			return finishStreamInterrupt(cmd, client, sessionID, cancelOnInterrupt)
		}
		if parent.Err() != nil {
			return parent.Err()
		}
		return fmt.Errorf("fabrik: stream session %s: %w", sessionID, err)
	}
	defer closeQuiet(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var env struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &env)
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return guiError(msg)
	}
	dec := json.NewDecoder(resp.Body)
	wroteText := false
	endsNewline := true
	notifiedAction := false
	for {
		var line cliChatStreamLine
		if derr := dec.Decode(&line); derr != nil {
			if errors.Is(derr, io.EOF) {
				break
			}
			if isInterruptCtx(parent, ctx) {
				return finishStreamInterrupt(cmd, client, sessionID, cancelOnInterrupt)
			}
			if parent.Err() != nil {
				return parent.Err()
			}
			return fmt.Errorf("fabrik: read stream: %w", derr)
		}
		done, rerr := renderChatStreamLine(cmd, sessionID, &line, follow, &wroteText, &endsNewline, &notifiedAction)
		if rerr != nil {
			if wroteText && !endsNewline {
				writeOut(cmd, "\n")
			}
			return rerr
		}
		if done {
			if wroteText && !endsNewline {
				writeOut(cmd, "\n")
			}
			return nil
		}
	}
	if wroteText && !endsNewline {
		writeOut(cmd, "\n")
	}
	if isInterruptCtx(parent, ctx) {
		return finishStreamInterrupt(cmd, client, sessionID, cancelOnInterrupt)
	}
	return nil
}

func isInterruptCtx(parent, ctx context.Context) bool {
	return parent.Err() == nil && ctx.Err() != nil
}

func finishStreamInterrupt(cmd *cobra.Command, client *hostipc.Client, sessionID string, cancelOnInterrupt bool) error {
	if !cancelOnInterrupt {
		writeErr(cmd, "Detached (session %s continues in GUI). Attach: fabrik chat attach %s | Cancel: fabrik chat cancel %s\n",
			sessionID, sessionID, sessionID)
		return nil
	}
	cancelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var resp cliChatCancelResponse
	req := cliChatCancelRequest{SessionID: sessionID, Hard: false}
	if _, err := postGUIJSON(cancelCtx, client, "/v1/cli/chat/cancel", req, &resp); err != nil {
		return fmt.Errorf("fabrik: cancel session %s: %w", sessionID, err)
	}
	writeErr(cmd, "Cancelled session %s\n", sessionID)
	return nil
}

func renderChatStreamLine(cmd *cobra.Command, sessionID string, line *cliChatStreamLine, follow bool, wroteText, endsNewline, notifiedAction *bool) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(line.Type)) {
	case "done":
		if !*wroteText && len(line.Replies) > 0 {
			for _, reply := range line.Replies {
				if reply == "" {
					continue
				}
				if *wroteText && !*endsNewline {
					writeOut(cmd, "\n")
				}
				writeOut(cmd, "%s", reply)
				*wroteText = true
				*endsNewline = strings.HasSuffix(reply, "\n")
			}
		}
		if follow {
			if *wroteText && !*endsNewline {
				writeOut(cmd, "\n")
				*endsNewline = true
			}
			*wroteText = false
			*notifiedAction = false
			return false, nil
		}
		return true, nil
	case "error":
		msg := strings.TrimSpace(line.Error)
		if msg == "" {
			msg = "chat stream failed"
		}
		return false, guiError(msg)
	case "status":
		return false, nil
	case "patch":
		renderChatPatchEvent(cmd, sessionID, line.Event, wroteText, endsNewline, notifiedAction)
		return false, nil
	default:
		if rawJSONPresent(line.Event) {
			renderChatPatchEvent(cmd, sessionID, line.Event, wroteText, endsNewline, notifiedAction)
		}
		return false, nil
	}
}

func renderChatPatchEvent(cmd *cobra.Command, sessionID string, raw json.RawMessage, wroteText, endsNewline, notifiedAction *bool) {
	if !rawJSONPresent(raw) {
		return
	}
	var ev cliChatPatchEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(ev.Kind))
	needsAction := kind == "question" || kind == "permission" || kind == "confirm" ||
		rawJSONPresent(ev.Question) || rawJSONPresent(ev.Permission)
	if needsAction && !*notifiedAction {
		writeErr(cmd, "Action required in GUI: run 'fabrik chat open %s'\n", sessionID)
		*notifiedAction = true
	}
	if kind == "text" || kind == "delta" || (kind == "" && ev.Reply != "") {
		text := ev.Reply
		if text == "" {
			text = ev.Text
		}
		if text == "" && kind == "delta" {
			text = ev.Delta
		}
		if text != "" {
			writeOut(cmd, "%s", text)
			*wroteText = true
			*endsNewline = strings.HasSuffix(text, "\n")
		}
	}
	switch kind {
	case "thinking":
		detail := firstNonEmpty(ev.Detail, ev.Reply, ev.Text)
		if detail == "" {
			writeErr(cmd, "thinking...\n")
		} else {
			writeErr(cmd, "thinking: %s\n", compactOneLine(detail, 120))
		}
	case "tool_start":
		name := firstNonEmpty(ev.Tool, ev.Title, ev.Detail, ev.ToolKind, "tool")
		writeErr(cmd, "tool: %s\n", compactOneLine(name, 120))
	case "tool_end":
		name := firstNonEmpty(ev.Tool, ev.Title, ev.Detail, ev.ToolKind, "tool")
		if strings.TrimSpace(ev.Status) != "" {
			writeErr(cmd, "tool: %s (%s)\n", compactOneLine(name, 120), compactOneLine(ev.Status, 40))
		} else {
			writeErr(cmd, "tool: %s done\n", compactOneLine(name, 120))
		}
	case "activity":
		if strings.EqualFold(strings.TrimSpace(ev.Status), "heartbeat") {
			return
		}
		label := firstNonEmpty(ev.Detail, ev.Title, ev.Status)
		if label != "" {
			writeErr(cmd, "activity: %s\n", compactOneLine(label, 120))
		}
	case "error":
		msg := firstNonEmpty(ev.Detail, ev.Reply, ev.Title, "error")
		writeErr(cmd, "error: %s\n", compactOneLine(msg, 200))
	}
}

func rawJSONPresent(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != `""`
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func compactOneLine(s string, max int) string {
	fields := strings.Fields(s)
	joined := strings.Join(fields, " ")
	runes := []rune(joined)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return joined
}
