package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// HostDispatchDeps carries the injectable scheduler controls for the host IPC
// dispatcher. Every callback is optional: nil callbacks fall back to the
// in-process canvasapi scheduler functions so unit tests can stub behavior.
type HostDispatchDeps struct {
	// Start begins async queue processing for a board.
	Start func(boardID string) error
	// Pause pauses dispatch for a board (cancelActive aborts running jobs).
	Pause func(boardID string, cancelActive bool) (any, error)
	// Resume clears the pause flag for a board.
	Resume func(boardID string) (any, error)
	// Cancel cancels one queue job by id.
	Cancel func(boardID, jobID string) error
	// Retry retries a run (runID) or a single job (jobID).
	Retry func(boardID, runID, jobID string) (any, error)
	// Status reports the live queue state for a board.
	Status func(boardID string) (any, error)
	// OnCanvasNotify fires when an MCP subprocess pings canvas.notify.
	OnCanvasNotify func(boardID string)
	// Emit publishes control-plane events.
	Emit EmitFunc
	// Continuation wakes origin threads when runs/delegates finish.
	Continuation *ChatContinuationService
}

// hostDispatchRequest is the parsed JSON body for every dispatch endpoint.
type hostDispatchRequest struct {
	Action       string `json:"action"`
	BoardID      string `json:"board_id"`
	ThoughtID    string `json:"thought_id"`
	JobID        string `json:"job_id"`
	RunID        string `json:"run_id"`
	TaskID       string `json:"task_id"`
	Agent        string `json:"agent"`
	Prompt       string `json:"prompt"`
	Task         string `json:"task"`
	Title        string `json:"title"`
	Message      string `json:"message"`
	Body         string `json:"body"`
	Base         string `json:"base"`
	BranchSlug   string `json:"branch_slug"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Isolation    string `json:"isolation"`
	SessionID    string `json:"session_id"`
	ParentSessID string `json:"parent_session_id"`
	TurnID       string `json:"turn_id"`
	OriginTurnID string `json:"origin_turn_id"`
	ParentTurnID string `json:"parent_turn_id"`
	Limit        int    `json:"limit"`
	Force        bool   `json:"force"`
	StageAll     bool   `json:"stage_all"`
	SetUpstream  bool   `json:"set_upstream"`
	Draft        bool   `json:"draft"`
	RemoveAfter  bool   `json:"remove_after"`
	SkipSelf     bool   `json:"skip_self"`
}

func parseDispatchRequest(body []byte) hostDispatchRequest {
	var r hostDispatchRequest
	if len(body) == 0 {
		return r
	}
	_ = json.Unmarshal(body, &r)
	return r
}

func dispatchTurnID(r hostDispatchRequest) string {
	for _, v := range []string{r.TurnID, r.OriginTurnID, r.ParentTurnID} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// NewHostDispatchHandler builds the full hostipc.Handlers set (queue, delegate,
// worktree, ship, notify) enforcing the server-side privilege ceiling (E4, E5):
// the caller's session and board are always re-read from SQLite under the
// authenticated token claims — client-supplied access modes are never trusted.
func NewHostDispatchHandler(deps HostDispatchDeps) hostipc.Handlers {
	return hostipc.Handlers{
		QueueDispatch: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return handleHostQueue(deps, sessionID, boardID, admin, parseDispatchRequest(body))
		},
		Delegate: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return handleHostDelegate(deps, sessionID, boardID, admin, parseDispatchRequest(body))
		},
		Worktree: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return handleHostWorktree(deps, sessionID, boardID, admin, parseDispatchRequest(body))
		},
		Ship: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return handleHostShip(deps, sessionID, boardID, admin, parseDispatchRequest(body))
		},
		NotifyChanges: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			bid := strings.TrimSpace(boardID)
			if bid == "" {
				bid = strings.TrimSpace(parseDispatchRequest(body).BoardID)
			}
			if deps.OnCanvasNotify != nil && bid != "" {
				func() {
					defer func() { _ = recover() }()
					deps.OnCanvasNotify(bid)
				}()
			}
			return http.StatusOK, map[string]any{"ok": true, "board_id": bid}
		},
		SubagentEvent: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return handleHostSubagentEvent(sessionID, boardID, admin, body)
		},
	}
}

// hostSubagentEventRequest is the body of POST /v1/subagent/event: one child
// subagent progress event plus the parent turn it belongs to.
type hostSubagentEventRequest struct {
	TurnID    string     `json:"turn_id"`
	SessionID string     `json:"session_id"`
	Event     PatchEvent `json:"event"`
}

// subagentEventKindAllowed reports whether a child subagent may inject this
// event kind into the parent turn. Text and patch events stay provider-owned:
// a child must never write the parent's reply or board.
func subagentEventKindAllowed(kind string) bool {
	switch kind {
	case canvasacp.EventKindToolStart,
		canvasacp.EventKindToolEnd,
		canvasacp.EventKindThinking,
		canvasacp.EventKindActivity,
		canvasacp.EventKindError:
		return true
	default:
		return false
	}
}

// handleHostSubagentEvent serves POST /v1/subagent/event: it injects one child
// subagent progress event into the caller session's active chat turn so a live
// window sees nested subagent steps without waiting for the turn to end.
func handleHostSubagentEvent(sessionID, boardID string, admin bool, body []byte) (int, any) {
	_ = boardID
	var r hostSubagentEventRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &r); err != nil {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: invalid subagent event body: %w", err))
		}
	}
	targetSID := strings.TrimSpace(sessionID)
	if admin {
		if sid := strings.TrimSpace(r.SessionID); sid != "" {
			targetSID = sid
		}
	}
	if targetSID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: session id is required"))
	}
	ev := r.Event
	if !subagentEventKindAllowed(ev.Kind) {
		return hostErr(http.StatusBadRequest, fmt.Errorf(
			"fabrik: subagent event kind %q is not allowed (want tool_start|tool_end|thinking|activity|error)", ev.Kind))
	}
	// A child step summary must not look like a parent turn summary: the usage
	// accounting sums "finish" activities, so a child's finish would
	// double-count the parent turn's tokens.
	if ev.Kind == canvasacp.EventKindActivity && strings.EqualFold(strings.TrimSpace(ev.Status), "finish") {
		ev.Status = "done"
	}
	if ev.Kind == canvasacp.EventKindError && strings.TrimSpace(ev.Tool) == "" {
		ev.Tool = "subagent_run"
	}
	delivered := defaultActiveTurns.emitSynthetic(targetSID, strings.TrimSpace(r.TurnID), ev)
	return http.StatusOK, map[string]any{"ok": true, "delivered": delivered}
}

// hostCaller resolves the authenticated caller: for admin tokens the board
// comes from the body; otherwise the session + board are re-read from SQLite
// using the verified token claims.
func hostCaller(admin bool, sessionID, tokenBoardID string, r hostDispatchRequest) (canvasstore.ACPSession, canvasstore.Board, bool, string, error) {
	ctx := background()
	if admin {
		bid := strings.TrimSpace(r.BoardID)
		if bid == "" {
			bid = strings.TrimSpace(tokenBoardID)
		}
		if bid == "" {
			return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", fmt.Errorf("fabrik: board id is required")
		}
		board, err := canvasstore.GetBoard(ctx, bid)
		if err != nil {
			return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", err
		}
		return canvasstore.ACPSession{}, board, false, "", nil
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", fmt.Errorf("fabrik: session token is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", err
	}
	bid := strings.TrimSpace(tokenBoardID)
	if bid == "" {
		bid = strings.TrimSpace(sess.BoardID)
	}
	if strings.TrimSpace(r.BoardID) != "" && strings.TrimSpace(r.BoardID) != bid {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", fmt.Errorf("fabrik: board mismatch for session %s", sid)
	}
	board, err := canvasstore.GetBoard(ctx, bid)
	if err != nil {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", err
	}
	if strings.TrimSpace(sess.BoardID) != "" && strings.TrimSpace(sess.BoardID) != strings.TrimSpace(board.ID) {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", fmt.Errorf("fabrik: session %s does not belong to board %s", sid, board.ID)
	}
	hasRepo := hostBoardHasRepo(ctx, board)
	return sess, board, hasRepo, sid, nil
}

func hostBoardHasRepo(ctx context.Context, board canvasstore.Board) bool {
	if strings.TrimSpace(board.ProjectID) == "" {
		return false
	}
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return false
	}
	return proj.RepoPath != nil && strings.TrimSpace(*proj.RepoPath) != ""
}

func hostErr(status int, err error) (int, any) {
	msg := "unknown error"
	if err != nil {
		msg = err.Error()
	}
	return status, map[string]any{"ok": false, "error": msg}
}

func shortAction(action string) string {
	a := strings.ToLower(strings.TrimSpace(action))
	if i := strings.LastIndex(a, "."); i >= 0 {
		return a[i+1:]
	}
	return a
}

// subtreeBuildAgent maps a requesting chat agent to a valid queue build agent.
// Only real build agents pass through; chat-only agents (dispatch, general,
// architect, …) resolve to "" so the default orchestrator is used.
func subtreeBuildAgent(agent string) string {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "orchestrator", "queue-build", "build":
		return strings.ToLower(strings.TrimSpace(agent))
	default:
		return ""
	}
}

// handleHostQueue serves POST /v1/queue/dispatch.
func handleHostQueue(deps HostDispatchDeps, sessionID, boardID string, admin bool, r hostDispatchRequest) (int, any) {
	ctx := background()
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	action := shortAction(r.Action)
	boardID = strings.TrimSpace(board.ID)
	switch action {
	case "enqueue_subtree":
		agent := strings.TrimSpace(r.Agent)
		if agent == "" {
			agent = "dispatch"
		}
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, agent, hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "enqueue_subtree", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		thoughtID := strings.TrimSpace(r.ThoughtID)
		if thoughtID == "" {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: thought_id is required for queue.enqueue_subtree"))
		}
		repoPath := ""
		if wt := strings.TrimSpace(sess.WorktreePath); wt != "" && !admin {
			repoPath = wt
		}
		res, err := SchedulerEnqueueSubtreeBuild(boardID, SubtreeBuildInput{
			ThoughtID: thoughtID, RepoPath: repoPath,
			Provider: strings.TrimSpace(r.Provider), Model: strings.TrimSpace(r.Model),
			Isolation: strings.TrimSpace(r.Isolation), Agent: subtreeBuildAgent(agent),
			OriginSessionID: strings.TrimSpace(sess.ID), OriginTurnID: dispatchTurnID(r),
		})
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "enqueue_subtree", "run_id": res.RunID, "jobs": res.Jobs}
	case "enqueue":
		agent := strings.TrimSpace(r.Agent)
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "enqueue_subtree", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		repoPath := ""
		if wt := strings.TrimSpace(sess.WorktreePath); wt != "" && !admin {
			repoPath = wt
		}
		if repoPath == "" {
			if rp, rerr := boardRepoPath(boardID); rerr == nil {
				repoPath = rp
			}
		}
		job, err := SchedulerEnqueue(boardID, canvasstore.QueueJobInput{
			RepoPath: repoPath, ThoughtID: strings.TrimSpace(r.ThoughtID),
			Title: strings.TrimSpace(r.Title), Provider: strings.TrimSpace(r.Provider),
			Model: strings.TrimSpace(r.Model), Status: canvasstore.QueueStatusQueued,
			OriginSessionID: strings.TrimSpace(sess.ID), OriginTurnID: dispatchTurnID(r),
			Agent: agent,
		})
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "enqueue", "job": job}
	case "start", "process":
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "start", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		if deps.Start != nil {
			if err := deps.Start(boardID); err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": action, "started": true}
		}
		SchedulerStartBoard(boardID, nil)
		return http.StatusOK, map[string]any{"ok": true, "action": action, "started": true}
	case "pause":
		if !admin {
			// Pause is a safe control (stops spend), always allowed.
			_ = sess
		}
		if deps.Pause != nil {
			st, err := deps.Pause(boardID, false)
			if err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": "pause", "state": st}
		}
		st, err := SchedulerPauseBoard(boardID, false)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "pause", "state": st}
	case "resume":
		if deps.Resume != nil {
			st, err := deps.Resume(boardID)
			if err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": "resume", "state": st}
		}
		st, err := SchedulerResumeBoard(boardID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "resume", "state": st}
	case "cancel":
		jobID := strings.TrimSpace(r.JobID)
		if jobID == "" {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: job_id is required for queue.cancel"))
		}
		if !admin {
			if job, gerr := canvasstore.GetQueueJob(ctx, jobID); gerr == nil && strings.TrimSpace(job.BoardID) != boardID {
				return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: job %s does not belong to board %s", jobID, boardID))
			}
		}
		if deps.Cancel != nil {
			if err := deps.Cancel(boardID, jobID); err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": "cancel", "job_id": jobID}
		}
		if err := SchedulerCancelJob(jobID); err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "cancel", "job_id": jobID}
	case "retry":
		runID := strings.TrimSpace(r.RunID)
		jobID := strings.TrimSpace(r.JobID)
		if runID == "" && jobID == "" {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: run_id or job_id is required for queue.retry"))
		}
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "start", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		if deps.Retry != nil {
			res, err := deps.Retry(boardID, runID, jobID)
			if err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": "retry", "result": res}
		}
		if runID != "" {
			res, err := SchedulerRetryRun(boardID, runID)
			if err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": "retry", "run_id": res.RunID, "jobs": res.Jobs}
		}
		res, err := SchedulerRetryFromJob(boardID, jobID, r.SkipSelf)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "retry", "run_id": res.RunID, "jobs": res.Jobs}
	case "status", "list":
		if deps.Status != nil {
			st, err := deps.Status(boardID)
			if err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": "status", "state": st}
		}
		st, err := SchedulerGetBoardQueueState(boardID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		if jobs == nil {
			jobs = []canvasstore.QueueJob{}
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "status", "state": st, "jobs": jobs}
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: invalid queue action %q (want enqueue_subtree|start|pause|resume|cancel|retry|status)", r.Action))
	}
}

// handleHostDelegate serves POST /v1/delegate.
func handleHostDelegate(deps HostDispatchDeps, sessionID, boardID string, admin bool, r hostDispatchRequest) (int, any) {
	ctx := background()
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	_ = ctx
	action := shortAction(r.Action)
	boardID = strings.TrimSpace(board.ID)
	switch action {
	case "delegate", "start":
		agent := strings.TrimSpace(r.Agent)
		if agent == "" {
			agent = "general"
		}
		prompt := strings.TrimSpace(r.Prompt)
		if prompt == "" {
			prompt = strings.TrimSpace(r.Task)
		}
		if prompt == "" {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: prompt is required for thread.delegate"))
		}
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, agent, hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		task, err := StartDelegatedTask(ctx, StartDelegatedTaskInput{
			BoardID: boardID, ParentSessionID: strings.TrimSpace(sess.ID),
			ParentTurnID: dispatchTurnID(r), Task: prompt, Agent: agent,
			Provider: strings.TrimSpace(r.Provider), Model: strings.TrimSpace(r.Model),
			Isolation: strings.TrimSpace(r.Isolation),
		})
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "delegate", "task": task}
	case "status", "list":
		taskID := strings.TrimSpace(r.TaskID)
		if taskID != "" {
			task, err := GetDelegatedTask(boardID, taskID)
			if err != nil {
				return hostErr(http.StatusBadRequest, err)
			}
			return http.StatusOK, map[string]any{"ok": true, "action": "status", "task": task}
		}
		parentID := strings.TrimSpace(r.ParentSessID)
		if parentID == "" {
			parentID = strings.TrimSpace(sess.ID)
		}
		tasks, err := ListDelegatedTasks(boardID, parentID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		if tasks == nil {
			tasks = []canvasstore.DelegatedTask{}
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "status", "tasks": tasks}
	case "cancel":
		taskID := strings.TrimSpace(r.TaskID)
		if taskID == "" {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: task_id is required for thread.cancel"))
		}
		updated, err := CancelDelegatedTask(ctx, boardID, taskID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "cancel", "task": updated}
	case "read":
		taskID := strings.TrimSpace(r.TaskID)
		if taskID == "" {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: task_id is required for thread.read"))
		}
		msgs, summary, err := ReadDelegatedTaskTranscript(boardID, taskID, r.Limit)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		if msgs == nil {
			msgs = []canvasstore.ChatMessage{}
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "read", "messages": msgs, "summary": summary}
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: invalid delegate action %q (want delegate|status|cancel|read)", r.Action))
	}
}

// handleHostWorktree serves POST /v1/worktree.
func handleHostWorktree(deps HostDispatchDeps, sessionID, boardID string, admin bool, r hostDispatchRequest) (int, any) {
	_ = deps
	ctx := background()
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	action := shortAction(r.Action)
	boardID = strings.TrimSpace(board.ID)
	targetSession := strings.TrimSpace(r.SessionID)
	if targetSession == "" {
		targetSession = strings.TrimSpace(sess.ID)
	}
	switch action {
	case "create":
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "worktree", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		info, err := CreateThreadWorktree(ctx, boardID, targetSession, strings.TrimSpace(r.BranchSlug))
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "create", "worktree": info}
	case "status":
		st, err := GetThreadWorktreeStatus(ctx, boardID, targetSession)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "status", "status": st}
	case "remove":
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "worktree", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		if err := RemoveThreadWorktree(ctx, boardID, targetSession, r.Force); err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "remove", "removed": true}
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: invalid worktree action %q (want create|status|remove)", r.Action))
	}
}

// handleHostShip serves POST /v1/ship.
func handleHostShip(deps HostDispatchDeps, sessionID, boardID string, admin bool, r hostDispatchRequest) (int, any) {
	_ = deps
	ctx := background()
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	action := shortAction(r.Action)
	boardID = strings.TrimSpace(board.ID)
	targetSession := strings.TrimSpace(r.SessionID)
	if targetSession == "" {
		targetSession = strings.TrimSpace(sess.ID)
	}
	switch action {
	case "commit":
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "ship", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		msg := strings.TrimSpace(r.Message)
		if msg == "" {
			msg = strings.TrimSpace(r.Body)
		}
		res, err := ShipCommit(ctx, boardID, targetSession, msg, r.StageAll)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "commit", "result": res}
	case "push":
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "ship", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		res, err := ShipPush(ctx, boardID, targetSession, r.SetUpstream)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "push", "result": res}
	case "pr", "create_pr":
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "ship", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		res, err := ShipCreatePR(ctx, boardID, targetSession,
			strings.TrimSpace(r.Title), strings.TrimSpace(r.Body), strings.TrimSpace(r.Base), r.Draft)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "pr", "result": res}
	case "merge":
		if !admin {
			if err := canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, "ship", hasRepo); err != nil {
				return hostErr(http.StatusForbidden, err)
			}
		}
		res, err := ShipMergeWorktree(ctx, boardID, targetSession, r.RemoveAfter)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "merge", "result": res}
	case "capabilities", "status":
		caps, err := CheckShipCapabilities(ctx, boardID, targetSession)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "capabilities", "capabilities": caps}
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: invalid ship action %q (want commit|push|pr|merge|capabilities)", r.Action))
	}
}
