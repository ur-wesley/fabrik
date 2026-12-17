package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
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
	// HostKind identifies the host process ("gui" or "server") in host.json.
	HostKind string
	// ExePath is the host executable path recorded in host.json.
	ExePath string
	// CLIChat serves the `fabrik chat` CLI endpoints (desktop GUI only).
	CLIChat *CLIChatHostDeps
}

// hostDispatchRequest is the parsed JSON body for every dispatch endpoint.
type hostDispatchRequest struct {
	Action          string `json:"action"`
	BoardID         string `json:"board_id"`
	ThoughtID       string `json:"thought_id"`
	JobID           string `json:"job_id"`
	RunID           string `json:"run_id"`
	TaskID          string `json:"task_id"`
	Agent           string `json:"agent"`
	Prompt          string `json:"prompt"`
	Reason          string `json:"reason"`
	ContinuePrompt  string `json:"continue_prompt"`
	Task            string `json:"task"`
	Title           string `json:"title"`
	Message         string `json:"message"`
	Body            string `json:"body"`
	Base            string `json:"base"`
	BranchSlug      string `json:"branch_slug"`
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	Isolation       string `json:"isolation"`
	SessionID       string `json:"session_id"`
	Name            string `json:"name"`
	ParentDir       string `json:"parent_dir"`
	RepoPath        string `json:"repo_path"`
	ProjectID       string `json:"project_id"`
	ParentSessID    string `json:"parent_session_id"`
	TurnID          string `json:"turn_id"`
	OriginTurnID    string `json:"origin_turn_id"`
	ParentTurnID    string `json:"parent_turn_id"`
	Limit           int    `json:"limit"`
	Force           bool   `json:"force"`
	StageAll        bool   `json:"stage_all"`
	SetUpstream     bool   `json:"set_upstream"`
	Draft           bool   `json:"draft"`
	RemoveAfter     bool   `json:"remove_after"`
	SkipSelf        bool   `json:"skip_self"`
	GitInit         *bool  `json:"git_init,omitempty"`
	FabrikInit      *bool  `json:"fabrik_init,omitempty"`
	MoveCurrentChat *bool  `json:"move_current_chat,omitempty"`
	// chat_action fields: the operation a live chat turn asks the host to
	// execute, the user's exact words supporting it, the inspected snapshot and
	// the proposed commit groups. The target checkout always comes from the
	// authenticated session.
	Operation  string            `json:"operation"`
	Evidence   string            `json:"evidence"`
	Target     string            `json:"target"`
	SnapshotID string            `json:"snapshot_id"`
	Remote     string            `json:"remote"`
	Groups     []chatActionGroup `json:"groups"`
}

// parseDispatchRequest decodes a host dispatch body. The action handlers
// validate the required fields, so a malformed body degrades to zero values and
// is rejected there with a 400.
func parseDispatchRequest(body []byte) hostDispatchRequest {
	var r hostDispatchRequest
	if len(body) == 0 {
		return r
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return hostDispatchRequest{}
	}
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
	cli := deps.CLIChat
	cliFn := func(pick func(*CLIChatHostDeps) func([]byte) (int, any)) hostipc.HandlerFunc {
		var fn func([]byte) (int, any)
		if cli != nil {
			fn = pick(cli)
		}
		return wireCLIChatHandler(fn)
	}
	var cliStream func(http.ResponseWriter, *http.Request, []byte)
	if cli != nil {
		cliStream = cli.Stream
	}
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
			req := parseDispatchRequest(body)
			bid := strings.TrimSpace(boardID)
			bodyBoard := strings.TrimSpace(req.BoardID)
			if admin {
				if bid == "" {
					bid = bodyBoard
				}
			} else {
				if bid == "" {
					return hostErr(http.StatusForbidden,
						fmt.Errorf("fabrik: board id is missing from session token"))
				}
				if bodyBoard != "" && bodyBoard != bid {
					return hostErr(http.StatusForbidden,
						fmt.Errorf("fabrik: board mismatch for session %s", strings.TrimSpace(sessionID)))
				}
			}
			if deps.OnCanvasNotify != nil && bid != "" {
				notifySafely(deps.OnCanvasNotify, bid)
			}
			return http.StatusOK, map[string]any{"ok": true, "board_id": bid}
		},
		SubagentEvent: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return handleHostSubagentEvent(sessionID, boardID, admin, body)
		},
		SubagentPrompt: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return handleHostSubagentPrompt(sessionID, boardID, admin, body)
		},
		CLIChatOpen:   cliFn(func(c *CLIChatHostDeps) func([]byte) (int, any) { return c.Open }),
		CLIChatList:   cliFn(func(c *CLIChatHostDeps) func([]byte) (int, any) { return c.List }),
		CLIChatStatus: cliFn(func(c *CLIChatHostDeps) func([]byte) (int, any) { return c.Status }),
		CLIChatCancel: cliFn(func(c *CLIChatHostDeps) func([]byte) (int, any) { return c.Cancel }),
		CLIChatLogs:   cliFn(func(c *CLIChatHostDeps) func([]byte) (int, any) { return c.Logs }),
		CLIChatModels: cliFn(func(c *CLIChatHostDeps) func([]byte) (int, any) { return c.Models }),
		CLIChatStream: wireCLIChatStream(cliStream),
		CLIGUIWindow:  cliFn(func(c *CLIChatHostDeps) func([]byte) (int, any) { return c.Window }),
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
	// A session heartbeat keeps a quiet parent turn alive during a long child
	// run: it is a lifecycle marker, not progress, so it bypasses the
	// progress-kind filter below and is never persisted (see drainChatEvents).
	heartbeat := ev.Kind == canvasacp.EventKindSession &&
		strings.EqualFold(strings.TrimSpace(ev.Status), "heartbeat")
	if !heartbeat && !subagentEventKindAllowed(ev.Kind) {
		return hostErr(http.StatusBadRequest, fmt.Errorf(
			"fabrik: subagent event kind %q is not allowed (want tool_start|tool_end|thinking|activity|error, or a session heartbeat)", ev.Kind))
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
	if delivered {
		return http.StatusOK, map[string]any{"ok": true, "delivered": true}
	}
	// The parent turn already ended: a terminal child result would vanish.
	// Persist it as a system message instead of dropping it (heartbeats and
	// non-terminal progress stay dropped). A store failure surfaces a 5xx so
	// the child runtime retries and the tail-dedupe lands it exactly once.
	persisted, perr := persistLateSubagentEvent(targetSID, heartbeat, ev)
	if perr != nil {
		return hostErr(http.StatusInternalServerError, perr)
	}
	if persisted {
		return http.StatusOK, map[string]any{"ok": true, "delivered": false, "persisted": true}
	}
	return http.StatusOK, map[string]any{"ok": true, "delivered": false}
}

// lateSubagentPersistable reports whether an undelivered child event is worth
// keeping as a system chat message: terminal outcomes only (errors, done or
// failed activities). Progress chatter (tool_start, thinking, …) is noise
// once the parent turn is over.
func lateSubagentPersistable(ev PatchEvent) bool {
	if ev.Kind == canvasacp.EventKindError {
		return true
	}
	if ev.Kind != canvasacp.EventKindActivity {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(ev.Status)) {
	case "done", "failed":
		return true
	default:
		return false
	}
}

// lateSubagentMessageBody renders the system message for a late child event:
// "Subagent <agent>: <title>", plus the event detail (capped at 300 runes
// with a "…" suffix when truncated) when set. Blank agent/title fall back to
// placeholders so the message never reads "Subagent : ".
func lateSubagentMessageBody(ev PatchEvent) string {
	agent := strings.TrimSpace(ev.Agent)
	if agent == "" {
		agent = "subagent"
	}
	title := strings.TrimSpace(ev.Title)
	if title == "" {
		title = "(no title)"
	}
	body := fmt.Sprintf("Subagent %s: %s", agent, title)
	if detail := strings.TrimSpace(ev.Detail); detail != "" {
		if runes := []rune(detail); len(runes) > 300 {
			detail = string(runes[:300]) + "…"
		}
		body += " — " + detail
	}
	return body
}

// persistLateSubagentEvent stores an undelivered child event as a system chat
// message so a subagent's final result or failure survives its parent turn.
// It reports (persisted, storeErr): freshly appended, or already present at
// the tail from a retried POST (same-body system message, so at-least-once
// delivery never duplicates it), yields (true, nil). Heartbeats and
// non-terminal progress are intentionally not stored: (false, nil). A
// ListChatMessages/AppendChatMessage failure yields (false, err) so the
// caller answers 5xx and the child runtime retries instead of silently
// dropping the late result.
func persistLateSubagentEvent(sessionID string, heartbeat bool, ev PatchEvent) (bool, error) {
	if heartbeat || !lateSubagentPersistable(ev) {
		return false, nil
	}
	body := lateSubagentMessageBody(ev)
	ctx := background()
	msgs, err := canvasstore.ListChatMessages(ctx, sessionID)
	if err != nil {
		log.Printf("canvasapi: list messages for late subagent event in session %s: %v", sessionID, err)
		return false, fmt.Errorf("fabrik: list messages for late subagent event: %w", err)
	}
	if n := len(msgs); n > 0 {
		if last := msgs[n-1]; last.Role == "system" && last.Body == body {
			emitLateSubagentStored(ctx, sessionID)
			return true, nil
		}
	}
	if _, err := canvasstore.AppendChatMessage(ctx, sessionID, "system", body, "", ""); err != nil {
		log.Printf("canvasapi: persist late subagent event in session %s: %v", sessionID, err)
		return false, fmt.Errorf("fabrik: persist late subagent event: %w", err)
	}
	emitLateSubagentStored(ctx, sessionID)
	return true, nil
}

// emitLateSubagentStored announces a freshly persisted (or already stored)
// late child result so open transcripts refresh: the frontend subscribes to
// canvas-chat-history-changed for exactly this. A missing host emit is a
// safe no-op; the message itself is already durable.
func emitLateSubagentStored(ctx context.Context, sessionID string) {
	boardID := ""
	if sess, err := canvasstore.GetACPSession(ctx, sessionID); err == nil {
		boardID = strings.TrimSpace(sess.BoardID)
	}
	emitControlEvent(CanvasEventChatHistoryChanged, boardID, strings.TrimSpace(sessionID), map[string]any{
		"reason": "late-subagent-event",
	})
}

// hostSubagentPromptRequest is the body of POST /v1/subagent/prompt: one child
// subagent question plus the run and parent turn it belongs to.
type hostSubagentPromptRequest struct {
	Question  *canvasacp.QuestionRequest `json:"question"`
	RunID     string                     `json:"run_id"`
	SessionID string                     `json:"session_id"`
	TurnID    string                     `json:"turn_id"`
	BoardID   string                     `json:"board_id"`
}

// handleHostSubagentPrompt serves POST /v1/subagent/prompt: it forwards one
// child subagent question into its parent chat thread and blocks until the
// user answers (or the prompt bridge times out), returning the answer to the
// asking child run. A child is never stranded: timeouts and rejections surface
// as errors and the child falls back to its safe default answer.
func handleHostSubagentPrompt(sessionID, boardID string, admin bool, body []byte) (int, any) {
	var r hostSubagentPromptRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &r); err != nil {
			return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: invalid subagent prompt body: %w", err))
		}
	}
	targetSID := strings.TrimSpace(sessionID)
	bid := strings.TrimSpace(boardID)
	if admin {
		if sid := strings.TrimSpace(r.SessionID); sid != "" {
			targetSID = sid
		}
		if b := strings.TrimSpace(r.BoardID); b != "" {
			bid = b
		}
	}
	if targetSID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: session id is required"))
	}
	runID := strings.TrimSpace(r.RunID)
	if runID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: run id is required"))
	}
	if r.Question == nil || strings.TrimSpace(r.Question.ID) == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: question id is required"))
	}
	bridge := GetPromptBridge()
	if bridge == nil {
		return hostErr(http.StatusServiceUnavailable, fmt.Errorf("fabrik: prompt bridge is not configured"))
	}
	answer, err := bridge.ForwardQuestion(background(), ForwardedPromptRequest{
		BoardID: bid, OriginSessionID: targetSID,
		SourceKind: "subagent", SourceID: runID,
		RequestID: strings.TrimSpace(r.Question.ID), Question: r.Question,
	})
	if err != nil {
		if strings.Contains(err.Error(), "timed out") {
			return hostErr(http.StatusGatewayTimeout, err)
		}
		return hostErr(http.StatusInternalServerError, err)
	}
	if answer == nil {
		answer = QuestionReply{}
	}
	return http.StatusOK, map[string]any{"ok": true, "answer": answer}
}

// hostCaller resolves the authenticated caller: for admin tokens the board
// comes from the body; otherwise the session + board are re-read from SQLite
// using the verified token claims.
func hostCaller(
	admin bool,
	sessionID, tokenBoardID string,
	r hostDispatchRequest,
) (canvasstore.ACPSession, canvasstore.Board, bool, string, error) {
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
	mode, _, err := canvasstore.ChatPolicy(ctx, sid, dispatchTurnID(r))
	if err != nil {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", err
	}
	if mode == "read" || mode == "tools" {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", fmt.Errorf("fabrik: this turn does not allow host dispatch")
	}
	bid := strings.TrimSpace(tokenBoardID)
	if bid == "" {
		bid = strings.TrimSpace(sess.BoardID)
	}
	if strings.TrimSpace(r.BoardID) != "" && strings.TrimSpace(r.BoardID) != bid {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "",
			fmt.Errorf("fabrik: board mismatch for session %s", sid)
	}
	board, err := canvasstore.GetBoard(ctx, bid)
	if err != nil {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "", err
	}
	if strings.TrimSpace(sess.BoardID) != "" && strings.TrimSpace(sess.BoardID) != strings.TrimSpace(board.ID) {
		return canvasstore.ACPSession{}, canvasstore.Board{}, false, "",
			fmt.Errorf("fabrik: session %s does not belong to board %s", sid, board.ID)
	}
	hasRepo := hostBoardHasRepo(ctx, board)
	return sess, board, hasRepo, sid, nil
}

// resolveHostTargetSession resolves the session a worktree/ship action targets.
// Admin tokens may target any session id. A non-admin session token is pinned
// to its own session or a validated descendant within the same board; sibling
// or cross-board session ids are rejected.
func resolveHostTargetSession(
	ctx context.Context,
	admin bool,
	boardID string,
	caller canvasstore.ACPSession,
	requested string,
) (string, error) {
	requested = strings.TrimSpace(requested)
	callerID := strings.TrimSpace(caller.ID)
	boardID = strings.TrimSpace(boardID)
	if admin {
		if requested != "" {
			return requested, nil
		}
		return callerID, nil
	}
	if callerID == "" {
		return "", fmt.Errorf("fabrik: session token is required")
	}
	if requested == "" || requested == callerID {
		return callerID, nil
	}
	target, err := canvasstore.GetACPSession(ctx, requested)
	if err != nil {
		return "", fmt.Errorf("fabrik: session %s is not accessible: %w", requested, err)
	}
	if strings.TrimSpace(target.BoardID) != boardID {
		return "", fmt.Errorf("fabrik: session %s does not belong to board %s", requested, boardID)
	}
	const maxOwnershipHops = 64
	seen := map[string]bool{}
	cur := target
	for hops := 0; hops < maxOwnershipHops; hops++ {
		curID := strings.TrimSpace(cur.ID)
		if curID == "" || seen[curID] {
			break
		}
		seen[curID] = true
		parentID := strings.TrimSpace(cur.ParentSessionID)
		if parentID == "" {
			break
		}
		if parentID == callerID {
			return strings.TrimSpace(target.ID), nil
		}
		parent, perr := canvasstore.GetACPSession(ctx, parentID)
		if perr != nil {
			break
		}
		if strings.TrimSpace(parent.BoardID) != boardID {
			break
		}
		cur = parent
	}
	return "", fmt.Errorf("fabrik: session %s is not owned by session %s", requested, callerID)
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

// queueAction is the resolved dispatch context of one queue action.
type queueAction struct {
	deps    HostDispatchDeps
	boardID string
	req     hostDispatchRequest
	sess    canvasstore.ACPSession
	admin   bool
	hasRepo bool
}

// requireDispatchAllowed applies the session privilege ceiling for a non-admin
// caller. Admin callers skip the ceiling by design (E4).
func requireDispatchAllowed(admin bool, sess canvasstore.ACPSession, action string, hasRepo bool) error {
	if admin {
		return nil
	}
	return canvasacp.CheckDispatchAllowed(sess.AccessMode, sess.Agent, action, hasRepo)
}

// handleHostQueue serves POST /v1/queue/dispatch.
func handleHostQueue(deps HostDispatchDeps, sessionID, boardID string, admin bool, r hostDispatchRequest) (int, any) {
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	in := queueAction{
		deps: deps, sess: sess, req: r, boardID: strings.TrimSpace(board.ID),
		admin: admin, hasRepo: hasRepo,
	}
	return in.dispatch(shortAction(r.Action))
}

// dispatch routes one queue action to its handler.
func (in queueAction) dispatch(action string) (int, any) {
	switch action {
	case "enqueue_subtree":
		return in.enqueueSubtree()
	case "enqueue":
		return in.enqueue()
	case "start", "process":
		return in.start(action)
	case "pause":
		return in.pause()
	case "resume":
		return in.resume()
	case "cancel":
		return in.cancel()
	case "retry":
		return in.retry()
	case "status", "list":
		return in.status()
	case "switch_agent":
		return in.switchAgent()
	case "create":
		return in.createProject()
	case "move_project":
		return in.moveProject()
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf(
			"fabrik: invalid queue action %q (want enqueue_subtree|start|pause|resume|cancel|retry|status|"+
				"switch_agent|create|move_project)",
			in.req.Action))
	}
}

// enqueueSubtree queues a subtree build of one thought.
func (in queueAction) enqueueSubtree() (int, any) {
	agent := strings.TrimSpace(in.req.Agent)
	if agent == "" {
		agent = "dispatch"
	}
	if err := requireDispatchAllowed(in.admin, in.sess, agent, in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	if err := requireDispatchAllowed(in.admin, in.sess, "enqueue_subtree", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	thoughtID := strings.TrimSpace(in.req.ThoughtID)
	if thoughtID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: thought_id is required for queue.enqueue_subtree"))
	}
	repoPath := in.requestedRepoPath()
	res, err := SchedulerEnqueueSubtreeBuild(in.boardID, SubtreeBuildInput{
		ThoughtID: thoughtID, RepoPath: repoPath,
		Provider: strings.TrimSpace(in.req.Provider), Model: strings.TrimSpace(in.req.Model),
		Isolation: strings.TrimSpace(in.req.Isolation), Agent: subtreeBuildAgent(agent),
		OriginSessionID: strings.TrimSpace(in.sess.ID), OriginTurnID: dispatchTurnID(in.req),
	})
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{
		"ok": true, "action": "enqueue_subtree", "run_id": res.RunID, "jobs": res.Jobs,
	}
}

// enqueue queues one job on the board.
func (in queueAction) enqueue() (int, any) {
	ctx := background()
	if err := requireDispatchAllowed(in.admin, in.sess, "enqueue_subtree", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	repoPath := in.requestedRepoPath()
	if repoPath == "" {
		if rp, rerr := boardRepoPath(ctx, in.boardID); rerr == nil {
			repoPath = rp
		}
	}
	job, err := SchedulerEnqueue(in.boardID, canvasstore.QueueJobInput{
		RepoPath: repoPath, ThoughtID: strings.TrimSpace(in.req.ThoughtID),
		Title: strings.TrimSpace(in.req.Title), Provider: strings.TrimSpace(in.req.Provider),
		Model: strings.TrimSpace(in.req.Model), Status: canvasstore.QueueStatusQueued,
		OriginSessionID: strings.TrimSpace(in.sess.ID), OriginTurnID: dispatchTurnID(in.req),
		Agent: strings.TrimSpace(in.req.Agent),
	})
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "enqueue", "job": job}
}

// requestedRepoPath is the worktree a non-admin caller is confined to, if any.
func (in queueAction) requestedRepoPath() string {
	if in.admin {
		return ""
	}
	return strings.TrimSpace(in.sess.WorktreePath)
}

// start runs the board queue.
func (in queueAction) start(action string) (int, any) {
	if err := requireDispatchAllowed(in.admin, in.sess, "start", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	if in.deps.Start != nil {
		if err := in.deps.Start(in.boardID); err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": action, "started": true}
	}
	SchedulerStartBoard(in.boardID, nil)
	return http.StatusOK, map[string]any{"ok": true, "action": action, "started": true}
}

// pause stops the board queue. Pausing is a safe control (it stops spend), so it
// is always allowed.
func (in queueAction) pause() (int, any) {
	if in.deps.Pause != nil {
		st, err := in.deps.Pause(in.boardID, false)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "pause", "state": st}
	}
	st, err := SchedulerPauseBoard(in.boardID, false)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "pause", "state": st}
}

// resume restarts the board queue.
func (in queueAction) resume() (int, any) {
	if in.deps.Resume != nil {
		st, err := in.deps.Resume(in.boardID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "resume", "state": st}
	}
	st, err := SchedulerResumeBoard(in.boardID)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "resume", "state": st}
}

// cancel cancels one queued job.
func (in queueAction) cancel() (int, any) {
	ctx := background()
	jobID := strings.TrimSpace(in.req.JobID)
	if jobID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: job_id is required for queue.cancel"))
	}
	if !in.admin {
		if job, gerr := canvasstore.GetQueueJob(ctx, jobID); gerr == nil &&
			strings.TrimSpace(job.BoardID) != in.boardID {
			return hostErr(http.StatusBadRequest, fmt.Errorf(
				"fabrik: job %s does not belong to board %s", jobID, in.boardID))
		}
	}
	if in.deps.Cancel != nil {
		if err := in.deps.Cancel(in.boardID, jobID); err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "cancel", "job_id": jobID}
	}
	if err := SchedulerCancelJob(jobID); err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "cancel", "job_id": jobID}
}

// retry re-runs a queue job or a whole run.
func (in queueAction) retry() (int, any) {
	runID := strings.TrimSpace(in.req.RunID)
	jobID := strings.TrimSpace(in.req.JobID)
	if runID == "" && jobID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: run_id or job_id is required for queue.retry"))
	}
	if err := requireDispatchAllowed(in.admin, in.sess, "start", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	if in.deps.Retry != nil {
		res, err := in.deps.Retry(in.boardID, runID, jobID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "retry", "result": res}
	}
	if runID != "" {
		return in.retryRun(runID)
	}
	res, err := SchedulerRetryFromJob(in.boardID, jobID, in.req.SkipSelf)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "retry", "run_id": res.RunID, "jobs": res.Jobs}
}

// retryRun re-runs every job of one run.
func (in queueAction) retryRun(runID string) (int, any) {
	res, err := SchedulerRetryRun(in.boardID, runID)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "retry", "run_id": res.RunID, "jobs": res.Jobs}
}

// status reports the board queue state and its jobs.
func (in queueAction) status() (int, any) {
	ctx := background()
	if in.deps.Status != nil {
		st, err := in.deps.Status(in.boardID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "status", "state": st}
	}
	st, err := SchedulerGetBoardQueueState(in.boardID)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, in.boardID)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	if jobs == nil {
		jobs = []canvasstore.QueueJob{}
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "status", "state": st, "jobs": jobs}
}

// targetSessionID resolves the chat session a project action acts on: the
// verified token session, or an admin-supplied session_id.
func (in queueAction) targetSessionID() string {
	sid := strings.TrimSpace(in.sess.ID)
	if in.admin {
		if explicit := strings.TrimSpace(in.req.SessionID); explicit != "" {
			sid = explicit
		}
	}
	return sid
}

// requireProjectActionAllowed enforces the read-only session ceiling for
// project creation and chat moves. Home sessions without a repo are explicitly
// allowed: creating and moving into projects from Home is a primary workflow.
func (in queueAction) requireProjectActionAllowed(ctx context.Context, targetSID string) error {
	sess := in.sess
	if in.admin && targetSID != "" && strings.TrimSpace(sess.ID) != targetSID {
		loaded, err := canvasstore.GetACPSession(ctx, targetSID)
		if err != nil {
			return err
		}
		sess = loaded
	}
	if strings.TrimSpace(sess.ID) != "" &&
		sessionSwitchAccessMode(ctx, sess) == canvasstore.AccessModeReadOnly {
		return fmt.Errorf("fabrik: session %s is read-only", strings.TrimSpace(sess.ID))
	}
	return nil
}

// createProject handles project.create: it creates a new local project folder
// and canvas project/board, then (by default for Home chats) moves the current
// chat there after its live turn finishes.
func (in queueAction) createProject() (int, any) {
	ctx := background()
	sid := in.targetSessionID()
	if err := in.requireProjectActionAllowed(ctx, sid); err != nil {
		if strings.Contains(err.Error(), "read-only") {
			return hostErr(http.StatusForbidden, err)
		}
		return hostErr(http.StatusUnauthorized, err)
	}
	moveCurrent := !in.hasRepo
	if in.req.MoveCurrentChat != nil {
		moveCurrent = *in.req.MoveCurrentChat
	}
	// Avoid yanking the active tab mid-turn before a deferred move commits, or when
	// creating a sibling project without moving the current chat. When no session
	// is attached (admin/CLI), keep the default switchTo=true.
	switchTo := sid == ""
	res, err := CreateWorkspaceProject(ctx, CreateWorkspaceProjectInput{
		Name:       in.req.Name,
		ParentDir:  in.req.ParentDir,
		Title:      in.req.Title,
		GitInit:    in.req.GitInit,
		FabrikInit: in.req.FabrikInit,
		Apps:       nil,
		SwitchTo:   &switchTo,
	})
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	out := map[string]any{
		"ok":                 true,
		"action":             "create",
		"path":               res.Path,
		"title":              res.Title,
		"project_id":         res.ProjectID,
		"board_id":           res.BoardID,
		"git_initialized":    res.GitInitialized,
		"fabrik_initialized": res.FabrikInitialized,
	}
	if len(res.Warnings) > 0 {
		out["warnings"] = res.Warnings
	}
	if moveCurrent && sid != "" {
		moved, merr := MoveChatSessionToBoard(ctx, sid, res.BoardID, MoveChatSessionOptions{
			ContinuePrompt: in.req.ContinuePrompt,
			SwitchTo:       true,
			InFlight:       true,
		})
		if merr != nil {
			return hostErr(http.StatusBadRequest, fmt.Errorf(
				"fabrik: project created at %s, but moving chat failed: %w", res.Path, merr))
		}
		out["session"] = moved.Session
		out["project_title"] = moved.ProjectTitle
		out["repo_path"] = moved.RepoPath
		out["deferred"] = moved.Deferred
		out["queued"] = moved.Queued
	}
	return http.StatusOK, out
}

// moveProject handles session.move_project: it moves the calling chat session
// into the project linked to repo_path (or project_id).
func (in queueAction) moveProject() (int, any) {
	ctx := background()
	sid := in.targetSessionID()
	if sid == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: session id is required for session.move_project"))
	}
	if err := in.requireProjectActionAllowed(ctx, sid); err != nil {
		if strings.Contains(err.Error(), "read-only") {
			return hostErr(http.StatusForbidden, err)
		}
		return hostErr(http.StatusUnauthorized, err)
	}
	opts := MoveChatSessionOptions{
		ContinuePrompt: in.req.ContinuePrompt,
		SwitchTo:       true,
		InFlight:       true,
	}
	var (
		moved MoveChatSessionResult
		err   error
	)
	repoPath := strings.TrimSpace(in.req.RepoPath)
	projectID := strings.TrimSpace(in.req.ProjectID)
	switch {
	case repoPath != "":
		moved, err = MoveChatSessionToRepo(ctx, sid, repoPath, opts)
	case projectID != "":
		proj, perr := canvasstore.GetProject(ctx, projectID)
		if perr != nil {
			return hostErr(http.StatusBadRequest, perr)
		}
		boards, berr := canvasstore.ListBoards(ctx, proj.ID)
		if berr != nil {
			return hostErr(http.StatusBadRequest, berr)
		}
		var targetBoard canvasstore.Board
		if len(boards) > 0 {
			targetBoard = boards[0]
		} else {
			targetBoard, berr = canvasstore.CreateBoard(ctx, proj.ID, "Main")
			if berr != nil {
				return hostErr(http.StatusBadRequest, berr)
			}
		}
		moved, err = MoveChatSessionToBoard(ctx, sid, targetBoard.ID, opts)
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf(
			"fabrik: repo_path or project_id is required for session.move_project"))
	}
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{
		"ok":            true,
		"action":        "move_project",
		"session":       moved.Session,
		"project_id":    moved.ProjectID,
		"project_title": moved.ProjectTitle,
		"board_id":      moved.BoardID,
		"repo_path":     moved.RepoPath,
		"deferred":      moved.Deferred,
		"queued":        moved.Queued,
	}
}

// delegateAction is the resolved dispatch context of one delegate action.
type delegateAction struct {
	boardID string
	req     hostDispatchRequest
	sess    canvasstore.ACPSession
	admin   bool
	hasRepo bool
}

// handleHostDelegate serves POST /v1/delegate.
func handleHostDelegate(
	deps HostDispatchDeps,
	sessionID, boardID string,
	admin bool,
	r hostDispatchRequest,
) (int, any) {
	_ = deps
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	in := delegateAction{sess: sess, req: r, boardID: strings.TrimSpace(board.ID), admin: admin, hasRepo: hasRepo}
	return in.dispatch(shortAction(r.Action))
}

// dispatch routes one delegate action to its handler.
func (in delegateAction) dispatch(action string) (int, any) {
	switch action {
	case "delegate", "start":
		return in.start()
	case "status", "list":
		return in.status()
	case "cancel":
		return in.cancel()
	case "read":
		return in.read()
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf(
			"fabrik: invalid delegate action %q (want delegate|status|cancel|read)", in.req.Action))
	}
}

// start spawns a delegated child thread.
func (in delegateAction) start() (int, any) {
	ctx := background()
	agent := strings.TrimSpace(in.req.Agent)
	if agent == "" {
		agent = "general"
	}
	prompt := strings.TrimSpace(in.req.Prompt)
	if prompt == "" {
		prompt = strings.TrimSpace(in.req.Task)
	}
	if prompt == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: prompt is required for thread.delegate"))
	}
	if err := requireDispatchAllowed(in.admin, in.sess, agent, in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	task, err := StartDelegatedTask(ctx, StartDelegatedTaskInput{
		BoardID: in.boardID, ParentSessionID: strings.TrimSpace(in.sess.ID),
		ParentTurnID: dispatchTurnID(in.req), Task: prompt, Agent: agent,
		Provider: strings.TrimSpace(in.req.Provider), Model: strings.TrimSpace(in.req.Model),
		Isolation: strings.TrimSpace(in.req.Isolation),
	})
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "delegate", "task": task}
}

// status reports one delegated task, or all tasks of a parent thread.
func (in delegateAction) status() (int, any) {
	if taskID := strings.TrimSpace(in.req.TaskID); taskID != "" {
		task, err := GetDelegatedTask(in.boardID, taskID)
		if err != nil {
			return hostErr(http.StatusBadRequest, err)
		}
		return http.StatusOK, map[string]any{"ok": true, "action": "status", "task": task}
	}
	parentID := strings.TrimSpace(in.req.ParentSessID)
	if parentID == "" {
		parentID = strings.TrimSpace(in.sess.ID)
	}
	tasks, err := ListDelegatedTasks(in.boardID, parentID)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	if tasks == nil {
		tasks = []canvasstore.DelegatedTask{}
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "status", "tasks": tasks}
}

// cancel cancels one delegated task.
func (in delegateAction) cancel() (int, any) {
	ctx := background()
	taskID := strings.TrimSpace(in.req.TaskID)
	if taskID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: task_id is required for thread.cancel"))
	}
	updated, err := CancelDelegatedTask(ctx, in.boardID, taskID)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "cancel", "task": updated}
}

// read returns a delegated task's transcript.
func (in delegateAction) read() (int, any) {
	taskID := strings.TrimSpace(in.req.TaskID)
	if taskID == "" {
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: task_id is required for thread.read"))
	}
	msgs, summary, err := ReadDelegatedTaskTranscript(in.boardID, taskID, in.req.Limit)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	if msgs == nil {
		msgs = []canvasstore.ChatMessage{}
	}
	return http.StatusOK, map[string]any{
		"ok": true, "action": "read", "messages": msgs, "summary": summary,
	}
}

// handleHostWorktree serves POST /v1/worktree.
func handleHostWorktree(
	deps HostDispatchDeps,
	sessionID, boardID string,
	admin bool,
	r hostDispatchRequest,
) (int, any) {
	_ = deps
	ctx := background()
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	action := shortAction(r.Action)
	boardID = strings.TrimSpace(board.ID)
	targetSession, terr := resolveHostTargetSession(ctx, admin, boardID, sess, r.SessionID)
	if terr != nil {
		return hostErr(http.StatusForbidden, terr)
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
		return hostErr(http.StatusBadRequest, fmt.Errorf(
			"fabrik: invalid worktree action %q (want create|status|remove)", r.Action))
	}
}

// shipAction is the resolved dispatch context of one ship action.
type shipAction struct {
	boardID string
	session string
	req     hostDispatchRequest
	sess    canvasstore.ACPSession
	admin   bool
	hasRepo bool
}

// handleHostShip serves POST /v1/ship. A chat_action body is intercepted first:
// it rides the same authenticated route but has its own turn, evidence and
// access checks, so it never inherits the ordinary ship handlers.
func handleHostShip(deps HostDispatchDeps, sessionID, boardID string, admin bool, r hostDispatchRequest) (int, any) {
	if shortAction(r.Action) == chatActionShipAction {
		return handleHostChatAction(deps, sessionID, boardID, admin, r)
	}
	sess, board, hasRepo, _, herr := hostCaller(admin, sessionID, boardID, r)
	if herr != nil {
		return hostErr(http.StatusUnauthorized, herr)
	}
	in := shipAction{
		sess: sess, req: r, boardID: strings.TrimSpace(board.ID),
		session: strings.TrimSpace(r.SessionID), admin: admin, hasRepo: hasRepo,
	}
	targetSession, terr := resolveHostTargetSession(background(), admin, in.boardID, sess, r.SessionID)
	if terr != nil {
		return hostErr(http.StatusForbidden, terr)
	}
	in.session = targetSession
	return in.dispatch(shortAction(r.Action))
}

// dispatch routes one ship action to its handler.
func (in shipAction) dispatch(action string) (int, any) {
	switch action {
	case "commit":
		return in.commit()
	case "push":
		return in.push()
	case "pr", "create_pr":
		return in.createPR()
	case "merge":
		return in.merge()
	case "capabilities", "status":
		return in.capabilities()
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf(
			"fabrik: invalid ship action %q (want commit|push|pr|merge|capabilities)", in.req.Action))
	}
}

// commit stages and commits the session worktree.
func (in shipAction) commit() (int, any) {
	ctx := background()
	if err := requireDispatchAllowed(in.admin, in.sess, "ship", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	msg := strings.TrimSpace(in.req.Message)
	if msg == "" {
		msg = strings.TrimSpace(in.req.Body)
	}
	res, err := ShipCommit(ctx, in.boardID, in.session, msg, in.req.StageAll)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "commit", "result": res}
}

// push pushes the session branch.
func (in shipAction) push() (int, any) {
	ctx := background()
	if err := requireDispatchAllowed(in.admin, in.sess, "ship", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	res, err := ShipPush(ctx, in.boardID, in.session, in.req.SetUpstream)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "push", "result": res}
}

// createPR opens a pull request for the session branch.
func (in shipAction) createPR() (int, any) {
	ctx := background()
	if err := requireDispatchAllowed(in.admin, in.sess, "ship", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	res, err := ShipCreatePR(ctx, in.boardID, in.session,
		strings.TrimSpace(in.req.Title), strings.TrimSpace(in.req.Body), strings.TrimSpace(in.req.Base), in.req.Draft)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "pr", "result": res}
}

// merge merges the session branch into its base branch.
func (in shipAction) merge() (int, any) {
	ctx := background()
	if err := requireDispatchAllowed(in.admin, in.sess, "ship", in.hasRepo); err != nil {
		return hostErr(http.StatusForbidden, err)
	}
	res, err := ShipMergeWorktree(ctx, in.boardID, in.session, in.req.RemoveAfter)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "merge", "result": res}
}

// capabilities reports the repo/worktree/gh state of the session.
func (in shipAction) capabilities() (int, any) {
	caps, err := CheckShipCapabilities(background(), in.boardID, in.session)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "action": "capabilities", "capabilities": caps}
}
