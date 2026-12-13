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

// OfflineFallback marks a degraded host-offline result: the host action
// that could not run (From), what ran instead (To), and why (Reason, always
// starting with "host offline: "). Every degraded result also begins its
// text with "Host offline: " so the agent tells the user and the turn
// continues — nothing ever falls back silently.
type OfflineFallback struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// offlineReason renders the host-offline cause as "host offline: <detail>",
// extracting the short detail from hostOfflineError's parenthesized cause.
func offlineReason(cause error) string {
	if cause != nil {
		if msg := strings.TrimSpace(cause.Error()); msg != "" {
			if i := strings.Index(msg, "("); i >= 0 {
				if j := strings.Index(msg[i+1:], ")"); j > 0 {
					if d := strings.TrimSpace(msg[i+1 : i+1+j]); d != "" {
						return "host offline: " + d
					}
				}
			}
		}
	}
	return "host offline: host unreachable"
}

// offlineFallback builds the consistent degraded-result marker for one host
// action that degraded to an in-process replacement while the host is offline.
func offlineFallback(from, to string, cause error) OfflineFallback {
	return OfflineFallback{From: from, To: to, Reason: offlineReason(cause)}
}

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

// hostDispatchError is a live host answering without success. It keeps the
// decoded body so a caller that owns the effect (a validated chat action) can
// report the work that actually ran instead of discarding it. The error text is
// the historical "host dispatch failed: <cause>" message, and the error is not
// an offline failure, so no fallback is triggered.
type hostDispatchError struct {
	Status int
	Body   map[string]any
	msg    string
}

func (e *hostDispatchError) Error() string { return e.msg }

// callHostThread dispatches one action to the live Fabrik host over hostipc,
// authenticating with FABRIK_HOST_TOKEN. It fails closed with an explicit,
// actionable error when the host is offline or the token is missing — it never
// fakes success or spawns an uncoordinated second scheduler.
func callHostThread(ctx context.Context, endpoint string, payload map[string]any) (map[string]any, error) {
	return callHostThreadWithTimeout(ctx, endpoint, payload, hostCallTimeout(endpoint))
}

// callHostThreadWithTimeout is callHostThread with an explicit per-call cap, so
// a long host operation can use its own budget instead of the generic endpoint
// cap.
func callHostThreadWithTimeout(
	ctx context.Context, endpoint string, payload map[string]any, timeout time.Duration,
) (map[string]any, error) {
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
	call, cancel := context.WithTimeout(ctx, timeout)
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
		return nil, &hostDispatchError{
			Status: status,
			Body:   decoded,
			msg:    fmt.Sprintf("fabrik: host dispatch failed: %s", msg),
		}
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
	return threadDelegateOffline(ctx, in, prompt, err)
}

// offlineDelegateNeedsSession reports whether an offline delegation needs a
// calling session: write-capable agents fail closed without one (like the
// offline worktree/ship paths), while read-only agents may still run.
func offlineDelegateNeedsSession(agent string) bool {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "builder", "build", "tester":
		return true
	default:
		return false
	}
}

// threadDelegateOffline runs the delegation synchronously in-process under the
// host's privilege ceiling (read-only sessions stay refused). An
// isolation:"worktree" request creates the thread worktree in-process first
// (same code path as the offline thread_worktree create) and runs RunSubagent
// with RepoPath set to it; when that creation fails the delegate does NOT
// run in the shared repo and returns a non-error needs:worktree result.
func threadDelegateOffline(ctx context.Context, in threadDelegateIn, prompt string, cause error) (any, error) {
	agent := strings.TrimSpace(in.Agent)
	if agent == "" {
		agent = "general"
	}
	sess, boardID, hasRepo, err := offlineCallerSession(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sess.ID) == "" {
		// Without a session there is no privilege ceiling to check: read-only
		// agents may still run, but a write agent fails closed like the
		// offline worktree/ship paths.
		if offlineDelegateNeedsSession(agent) {
			return nil, fmt.Errorf("fabrik: thread_delegate needs a session (FABRIK_SESSION_ID is not set) for write agent %q", agent)
		}
	} else if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, agent, hasRepo); err != nil {
		return nil, err
	}
	var worktree *canvasapi.ThreadWorktreeInfo
	repoPath := ""
	if strings.EqualFold(strings.TrimSpace(in.Isolation), "worktree") {
		wtOut, werr := threadWorktreeOffline(ctx,
			threadWorktreeIn{Action: "create", BranchSlug: strings.TrimSpace(in.Title)}, "create", cause)
		if werr != nil {
			return map[string]any{
				"ok": false, "needs": "worktree",
				"reason": fmt.Sprintf("fabrik: cannot run in an isolated worktree while the host is offline: %s",
					strings.TrimSpace(werr.Error())),
				"fallback": offlineFallback("thread.delegate", "worktree_create_in_process", cause),
				"notice":   "Host offline: isolated worktree creation failed, so the task did not run in the shared repo.",
			}, nil
		}
		if wm, ok := wtOut.(map[string]any); ok {
			worktree, _ = wm["worktree"].(*canvasapi.ThreadWorktreeInfo)
		}
		if worktree != nil {
			repoPath = strings.TrimSpace(worktree.Path)
		}
		if repoPath == "" {
			return map[string]any{
				"ok": false, "needs": "worktree",
				"reason":   "fabrik: isolated worktree creation returned no path while the host is offline",
				"fallback": offlineFallback("thread.delegate", "worktree_create_in_process", cause),
				"notice":   "Host offline: isolated worktree creation failed, so the task did not run in the shared repo.",
			}, nil
		}
	}
	res, err := runSubagent(ctx, canvasapi.SubagentRunInput{
		Agent: agent, Prompt: prompt,
		Provider: strings.TrimSpace(in.Provider), Model: strings.TrimSpace(in.Model),
		RepoPath: repoPath, BoardID: boardID,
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
	degraded := map[string]any{
		"ok": true, "action": "delegate", "offline_fallback": true,
		"agent": res.Agent, "provider": res.Provider, "model": res.Model,
		"status": res.Status, "output": res.Output, "error": res.Error,
		"fallback": offlineFallback("thread.delegate", "run_subagent_sync", cause),
		"notice":   prefix,
	}
	if worktree != nil {
		degraded["worktree"] = worktree
	}
	return degraded, nil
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
	return threadWorktreeOffline(ctx, in, action, err)
}

// threadWorktreeOffline runs the worktree action in-process. Create/remove
// keep the host's safety checks (read-only sessions refused, repo required);
// status is read-only like on the host.
func threadWorktreeOffline(ctx context.Context, in threadWorktreeIn, action string, cause error) (any, error) {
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
		return map[string]any{"ok": true, "action": "create", "worktree": info,
			"fallback": offlineFallback("worktree.create", "worktree_create_in_process", cause),
			"notice":   "Host offline: created the worktree in-process instead of on the host."}, nil
	case "status":
		st, err := canvasapi.GetThreadWorktreeStatus(ctx, boardID, target)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "status", "status": st,
			"fallback": offlineFallback("worktree.status", "worktree_status_in_process", cause),
			"notice":   "Host offline: read the worktree status in-process instead of on the host."}, nil
	default: // remove
		if err := canvasapi.RemoveThreadWorktree(ctx, boardID, target, in.Force); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "remove", "removed": true,
			"fallback": offlineFallback("worktree.remove", "worktree_remove_in_process", cause),
			"notice":   "Host offline: removed the worktree in-process instead of on the host."}, nil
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
// When the host is offline, all five actions run the existing canvasapi git
// functions in-process under the same privilege ceiling: the host's push and
// createPR handlers (cli/canvasapi/host_dispatch.go handleHostShip push,
// createPR) enforce no approval gate beyond requireDispatchAllowed, so the
// offline path mirrors them exactly and propagates in-process errors instead
// of faking a needs:host_online deferral.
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
	return gitShipOffline(ctx, in, action, err)
}

// gitShipOffline runs the ship action in-process, keeping the host's safety
// checks (read-only sessions refused, repo required).
func gitShipOffline(ctx context.Context, in gitShipIn, action string, cause error) (any, error) {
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
		return map[string]any{"ok": true, "action": "capabilities", "capabilities": caps,
			"fallback": offlineFallback("ship.capabilities", "ship_capabilities_in_process", cause),
			"notice":   "Host offline: checked ship capabilities in-process instead of on the host."}, nil
	case "commit":
		msg := strings.TrimSpace(in.Message)
		if msg == "" {
			msg = strings.TrimSpace(in.Body)
		}
		res, err := canvasapi.ShipCommit(ctx, boardID, target, msg, in.StageAll)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "commit", "result": res,
			"fallback": offlineFallback("ship.commit", "ship_commit_in_process", cause),
			"notice":   "Host offline: committed in-process instead of on the host."}, nil
	case "merge":
		res, err := canvasapi.ShipMergeWorktree(ctx, boardID, target, in.RemoveAfter)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "merge", "result": res,
			"fallback": offlineFallback("ship.merge", "ship_merge_in_process", cause),
			"notice":   "Host offline: merged in-process instead of on the host."}, nil
	case "push":
		// Mirrors the host's push handler exactly (requireDispatchAllowed,
		// then ShipPush): no approval gate exists server-side.
		res, err := canvasapi.ShipPush(ctx, boardID, target, in.SetUpstream)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "push", "result": res,
			"fallback": offlineFallback("ship.push", "ship_push_in_process", cause),
			"notice":   "Host offline: pushed in-process instead of on the host."}, nil
	default: // pr: mirrors the host's createPR handler exactly
		// (requireDispatchAllowed, then ShipCreatePR).
		res, err := canvasapi.ShipCreatePR(ctx, boardID, target,
			strings.TrimSpace(in.Title), strings.TrimSpace(in.Body), strings.TrimSpace(in.Base), in.Draft)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "action": "pr", "result": res,
			"fallback": offlineFallback("ship.pr", "ship_create_pr_in_process", cause),
			"notice":   "Host offline: opened the pull request in-process instead of on the host."}, nil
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
