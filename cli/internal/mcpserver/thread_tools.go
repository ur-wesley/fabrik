package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// runSubagent executes one delegated subagent synchronously in-process. It is
// a package-level seam so tests can stub the provider run.
var runSubagent = canvasapi.RunSubagent

// hostCallTimeout is the per-call cap for one host dispatch. Git operations
// on Windows can be slow, so ship and worktree calls get 5 minutes; every
// other endpoint keeps the 60s cap.
func hostCallTimeout(endpoint string) time.Duration {
	switch endpoint {
	case "/v1/ship", "/v1/worktree":
		return 5 * time.Minute
	default:
		return 60 * time.Second
	}
}

// callHostThread dispatches one action to the live Fabrik host over hostipc,
// authenticating with FABRIK_HOST_TOKEN. It fails closed with an explicit,
// actionable error when the host is offline or the token is missing — it never
// fakes success or spawns an uncoordinated second scheduler.
func callHostThread(ctx context.Context, endpoint string, payload map[string]any) (map[string]any, error) {
	cfg := sessionConfigOrEnv(ctx)
	token := strings.TrimSpace(cfg.HostToken)
	if token == "" {
		return nil, hostOfflineError("FABRIK_HOST_TOKEN is not set")
	}
	c, err := hostipc.LoadClient("")
	if err != nil {
		return nil, hostOfflineError("no host.json: " + err.Error())
	}
	probe, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	if !c.Available(probe) {
		return nil, hostOfflineError("host health probe failed")
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if _, ok := payload["board_id"]; !ok {
		if bid := strings.TrimSpace(cfg.BoardID); bid != "" {
			payload["board_id"] = bid
		}
	}
	if _, ok := payload["session_id"]; !ok {
		if sid := strings.TrimSpace(cfg.SessionID); sid != "" {
			payload["session_id"] = sid
		}
	}
	if _, ok := payload["turn_id"]; !ok {
		if tid := strings.TrimSpace(cfg.TurnID); tid != "" {
			payload["turn_id"] = tid
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	call, cancel := context.WithTimeout(ctx, hostCallTimeout(endpoint))
	defer cancel()
	respRaw, status, err := c.WithToken(token).Post(call, endpoint, raw)
	if err != nil {
		return nil, hostOfflineError(err.Error())
	}
	var decoded map[string]any
	if err := json.Unmarshal(respRaw, &decoded); err != nil {
		return nil, fmt.Errorf("fabrik: host returned non-JSON (status %d)", status)
	}
	if !boolField(decoded, "ok") || status < 200 || status >= 300 {
		msg := "unknown host error"
		if e := stringField(decoded, "error"); strings.TrimSpace(e) != "" {
			msg = e
		}
		return nil, fmt.Errorf("fabrik: host dispatch failed: %s", msg)
	}
	return decoded, nil
}

type threadDelegateIn struct {
	Agent     string `json:"agent,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	Isolation string `json:"isolation,omitempty"`
	Title     string `json:"title,omitempty"`
}

// ThreadDelegate spawns an async child subagent thread on the live host.
// When the host is offline it degrades to a synchronous in-process
// RunSubagent with the same agent/prompt/provider/model instead of failing
// the turn.
func ThreadDelegate(ctx context.Context, in threadDelegateIn) (any, error) {
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		prompt = strings.TrimSpace(in.Title)
	}
	if prompt == "" {
		return nil, fmt.Errorf("fabrik: thread_delegate needs prompt")
	}
	out, err := callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.delegate", "agent": in.Agent, "prompt": prompt,
		"provider": in.Provider, "model": in.Model, "isolation": in.Isolation,
	})
	if err == nil || !isHostOffline(err) {
		return out, err
	}
	return threadDelegateOffline(ctx, in, prompt)
}

// threadDelegateOffline runs the delegation synchronously in-process under the
// host's privilege ceiling (read-only sessions stay refused).
func threadDelegateOffline(ctx context.Context, in threadDelegateIn, prompt string) (any, error) {
	agent := strings.TrimSpace(in.Agent)
	if agent == "" {
		agent = "general"
	}
	sess, boardID, hasRepo, err := offlineCallerSession(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sess.ID) != "" {
		if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, agent, hasRepo); err != nil {
			return nil, err
		}
	}
	res, err := runSubagent(ctx, canvasapi.SubagentRunInput{
		Agent: agent, Prompt: prompt,
		Provider: strings.TrimSpace(in.Provider), Model: strings.TrimSpace(in.Model),
		BoardID: boardID,
	})
	if err != nil {
		return nil, err
	}
	const prefix = "Host offline: ran synchronously instead of a background thread."
	body := strings.TrimSpace(res.Output)
	if body == "" {
		res.Output = prefix
	} else {
		res.Output = prefix + "\n\n" + body
	}
	return map[string]any{
		"ok": true, "action": "delegate", "offline_fallback": true,
		"agent": res.Agent, "provider": res.Provider, "model": res.Model,
		"status": res.Status, "output": res.Output, "error": res.Error,
	}, nil
}

func handleThreadDelegate(ctx context.Context,
	_ *mcp.CallToolRequest, in threadDelegateIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadDelegate(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadStatusIn struct {
	TaskID          string `json:"task_id,omitempty"`
	ParentSessionID string `json:"parent_session_id,omitempty"`
}

// ThreadStatus reports one delegated task or lists a parent's tasks.
func ThreadStatus(ctx context.Context, in threadStatusIn) (any, error) {
	return callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.status", "task_id": in.TaskID,
		"parent_session_id": in.ParentSessionID,
	})
}

func handleThreadStatus(ctx context.Context,
	_ *mcp.CallToolRequest, in threadStatusIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadStatus(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadCancelIn struct {
	TaskID string `json:"task_id"`
}

// ThreadCancel cancels a delegated task on the live host.
func ThreadCancel(ctx context.Context, in threadCancelIn) (any, error) {
	if strings.TrimSpace(in.TaskID) == "" {
		return nil, fmt.Errorf("fabrik: thread_cancel needs task_id")
	}
	return callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.cancel", "task_id": in.TaskID,
	})
}

func handleThreadCancel(ctx context.Context,
	_ *mcp.CallToolRequest, in threadCancelIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadCancel(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadReadIn struct {
	TaskID string `json:"task_id"`
	Limit  int    `json:"limit,omitempty"`
}

// ThreadRead reads a delegated task's transcript on the live host.
func ThreadRead(ctx context.Context, in threadReadIn) (any, error) {
	if strings.TrimSpace(in.TaskID) == "" {
		return nil, fmt.Errorf("fabrik: thread_read needs task_id")
	}
	return callHostThread(ctx, "/v1/delegate", map[string]any{
		"action": "thread.read", "task_id": in.TaskID, "limit": in.Limit,
	})
}

func handleThreadRead(ctx context.Context,
	_ *mcp.CallToolRequest, in threadReadIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadRead(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type threadWorktreeIn struct {
	Action     string `json:"action"`
	BranchSlug string `json:"branch_slug,omitempty"`
	Force      bool   `json:"force,omitempty"`
}

// offlineCallerSession resolves the calling chat session from SQLite the way
// the host does (by FABRIK_SESSION_ID), so offline fallbacks keep the host's
// privilege ceiling. Without a session id it returns the zero session so
// read-only fallbacks still work; mutating canvasapi calls then fail with
// their own "session id is required" error.
func offlineCallerSession(ctx context.Context) (canvasstore.ACPSession, string, bool, error) {
	cfg := sessionConfigOrEnv(ctx)
	sid := strings.TrimSpace(cfg.SessionID)
	boardID := strings.TrimSpace(cfg.BoardID)
	if sid == "" {
		return canvasstore.ACPSession{}, boardID, false, nil
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return canvasstore.ACPSession{}, "", false, err
	}
	if boardID == "" {
		boardID = strings.TrimSpace(sess.BoardID)
	}
	var hasRepo bool
	if boardID != "" {
		if board, berr := canvasstore.GetBoard(ctx, boardID); berr == nil {
			if proj, perr := canvasstore.GetProject(ctx, board.ProjectID); perr == nil && proj.RepoPath != nil {
				hasRepo = strings.TrimSpace(*proj.RepoPath) != ""
			}
		}
	}
	return sess, boardID, hasRepo, nil
}

// ThreadWorktree manages the calling thread's isolated git worktree on the host.
// When the host is offline, create/status/remove run the existing canvasapi
// git functions in-process under the same privilege ceiling.
func ThreadWorktree(ctx context.Context, in threadWorktreeIn) (any, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "create", "status", "remove":
	default:
		return nil, fmt.Errorf("fabrik: invalid thread_worktree action %q (want create|status|remove)", in.Action)
	}
	out, err := callHostThread(ctx, "/v1/worktree", map[string]any{
		"action": "worktree." + action, "branch_slug": in.BranchSlug, "force": in.Force,
	})
	if err == nil || !isHostOffline(err) {
		return out, err
	}
	return threadWorktreeOffline(ctx, in, action)
}

// threadWorktreeOffline runs the worktree action in-process. Create/remove
// keep the host's safety checks (read-only sessions refused, repo required);
// status is read-only like on the host.
func threadWorktreeOffline(ctx context.Context, in threadWorktreeIn, action string) (any, error) {
	sess, boardID, hasRepo, err := offlineCallerSession(ctx)
	if err != nil {
		return nil, err
	}
	target := strings.TrimSpace(sess.ID)
	if boardID == "" || target == "" {
		return nil, fmt.Errorf("fabrik: thread_worktree needs a session (FABRIK_SESSION_ID is not set)")
	}
	if action != "status" {
		if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "worktree", hasRepo); err != nil {
			return nil, err
		}
	}
	switch action {
	case "create":
		info, err := canvasapi.CreateThreadWorktree(ctx, boardID, target, strings.TrimSpace(in.BranchSlug))
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "create", "worktree": info}, nil
	case "status":
		st, err := canvasapi.GetThreadWorktreeStatus(ctx, boardID, target)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "status", "status": st}, nil
	default: // remove
		if err := canvasapi.RemoveThreadWorktree(ctx, boardID, target, in.Force); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "remove", "removed": true}, nil
	}
}

func handleThreadWorktree(ctx context.Context,
	_ *mcp.CallToolRequest, in threadWorktreeIn) (*mcp.CallToolResult, any, error) {
	out, err := ThreadWorktree(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type gitShipIn struct {
	Action      string `json:"action"`
	Message     string `json:"message,omitempty"`
	Title       string `json:"title,omitempty"`
	Body        string `json:"body,omitempty"`
	Base        string `json:"base,omitempty"`
	StageAll    bool   `json:"stage_all,omitempty"`
	SetUpstream bool   `json:"set_upstream,omitempty"`
	Draft       bool   `json:"draft,omitempty"`
	RemoveAfter bool   `json:"remove_after,omitempty"`
}

// GitShip runs ship-from-chat actions (commit|push|pr|merge|capabilities) on
// the live host, which enforces read-only and Home-board limits server-side.
// When the host is offline, local actions (commit|merge|capabilities) run the
// existing canvasapi git functions in-process under the same privilege
// ceiling; remote-touching push/pr degrade to a needs-host_online result
// because their approval gate can only be answered in the GUI.
func GitShip(ctx context.Context, in gitShipIn) (any, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "capabilities", "commit", "push", "pr", "merge":
	default:
		return nil, fmt.Errorf("fabrik: invalid git_ship action %q (want capabilities|commit|push|pr|merge)", in.Action)
	}
	out, err := callHostThread(ctx, "/v1/ship", map[string]any{
		"action": "ship." + action, "message": in.Message, "stage_all": in.StageAll,
		"set_upstream": in.SetUpstream, "title": in.Title, "body": in.Body,
		"base": in.Base, "draft": in.Draft, "remove_after": in.RemoveAfter,
	})
	if err == nil || !isHostOffline(err) {
		return out, err
	}
	return gitShipOffline(ctx, in, action)
}

// gitShipOffline runs the ship action in-process, keeping the host's safety
// checks (read-only sessions refused, repo required).
func gitShipOffline(ctx context.Context, in gitShipIn, action string) (any, error) {
	sess, boardID, hasRepo, err := offlineCallerSession(ctx)
	if err != nil {
		return nil, err
	}
	target := strings.TrimSpace(sess.ID)
	if boardID == "" || target == "" {
		return nil, fmt.Errorf("fabrik: git_ship needs a session (FABRIK_SESSION_ID is not set)")
	}
	if action != "capabilities" {
		if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "ship", hasRepo); err != nil {
			return nil, err
		}
	}
	switch action {
	case "capabilities":
		caps, err := canvasapi.CheckShipCapabilities(ctx, boardID, target)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "capabilities", "capabilities": caps}, nil
	case "commit":
		msg := strings.TrimSpace(in.Message)
		if msg == "" {
			msg = strings.TrimSpace(in.Body)
		}
		res, err := canvasapi.ShipCommit(ctx, boardID, target, msg, in.StageAll)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "commit", "result": res}, nil
	case "merge":
		res, err := canvasapi.ShipMergeWorktree(ctx, boardID, target, in.RemoveAfter)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "merge", "result": res}, nil
	default: // push, pr: pushing needs the GUI approval gate, so report back
		// instead of pushing. This is a result, not an error, so the turn continues.
		verb := "push"
		if action == "pr" {
			verb = "open a pull request"
		}
		return map[string]any{
			"ok": false, "needs": "host_online",
			"reason": fmt.Sprintf("fabrik: cannot %s while the host is offline "+
				"(remote approval is answered in the GUI); start the Fabrik app, then retry", verb),
		}, nil
	}
}

func handleGitShip(ctx context.Context,
	_ *mcp.CallToolRequest, in gitShipIn) (*mcp.CallToolResult, any, error) {
	out, err := GitShip(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}
