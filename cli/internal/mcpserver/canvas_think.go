package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvashandoff"
	"github.com/ur-wesley/fabrik/cli/internal/canvaslink"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/canvasthink"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

type canvasThinkIn struct {
	Action         string `json:"action"`
	ThoughtID      string `json:"thought_id,omitempty"`
	BoardID        string `json:"board_id,omitempty"`
	Parts          any    `json:"parts,omitempty"`
	Mode           string `json:"mode,omitempty"`
	BranchAID      string `json:"branch_a_id,omitempty"`
	BranchBID      string `json:"branch_b_id,omitempty"`
	WinnerID       string `json:"winner_id,omitempty"`
	LoserID        string `json:"loser_id,omitempty"`
	Rationale      string `json:"rationale,omitempty"`
	ParentBranchID string `json:"parent_branch_id,omitempty"`
	Name           string `json:"name,omitempty"`
}

type canvasThinkSplitOut struct {
	Children []canvasstore.Thought `json:"children"`
	Edges    []canvasstore.Edge    `json:"edges"`
}

type canvasThinkClusterOut struct {
	Clusters  []canvasthink.Cluster  `json:"clusters"`
	Positions []canvasstore.Position `json:"positions"`
}

// CanvasThink runs local-only think ops (split|cluster|sort|compare|merge|branch_create).
func CanvasThink(ctx context.Context, in canvasThinkIn) (any, error) {
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "split":
		return thinkSplit(ctx, in)
	case "cluster":
		return thinkCluster(ctx, in)
	case "sort":
		return thinkSort(ctx, in)
	case "compare":
		return thinkCompare(ctx, in)
	case "merge":
		return thinkMerge(ctx, in)
	case "branch_create":
		return thinkBranchCreate(ctx, in)
	default:
		return nil, fmt.Errorf("fabrik: invalid think action %q "+
			"(want split|cluster|sort|compare|merge|branch_create)", in.Action)
	}
}

// thinkSplit splits a thought into parts.
func thinkSplit(ctx context.Context, in canvasThinkIn) (any, error) {
	thID := strings.TrimSpace(in.ThoughtID)
	if thID == "" {
		return nil, fmt.Errorf("fabrik: think split needs thought_id")
	}
	parts, err := decodeSplitParts(in.Parts)
	if err != nil {
		return nil, err
	}
	children, edges, err := canvasthink.SplitThought(ctx, thID, parts)
	if err != nil {
		return nil, err
	}
	if children == nil {
		children = []canvasstore.Thought{}
	}
	if edges == nil {
		edges = []canvasstore.Edge{}
	}
	return canvasThinkSplitOut{Children: children, Edges: edges}, nil
}

// thinkCluster clusters a board's thoughts.
func thinkCluster(ctx context.Context, in canvasThinkIn) (any, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: think cluster needs board_id")
	}
	clusters, patch, err := canvasthink.ClusterThoughts(ctx, boardID)
	if err != nil {
		return nil, err
	}
	if clusters == nil {
		clusters = []canvasthink.Cluster{}
	}
	if patch == nil {
		patch = []canvasstore.Position{}
	}
	return canvasThinkClusterOut{Clusters: clusters, Positions: patch}, nil
}

// thinkSort sorts a board's layout.
func thinkSort(ctx context.Context, in canvasThinkIn) (any, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: think sort needs board_id")
	}
	patch, err := canvasthink.SortBoard(ctx, boardID, in.Mode)
	if err != nil {
		return nil, err
	}
	if patch == nil {
		patch = []canvasstore.Position{}
	}
	return patch, nil
}

// thinkCompare compares two branches.
func thinkCompare(ctx context.Context, in canvasThinkIn) (any, error) {
	a, b := strings.TrimSpace(in.BranchAID), strings.TrimSpace(in.BranchBID)
	if a == "" || b == "" {
		return nil, fmt.Errorf("fabrik: think compare needs branch_a_id and branch_b_id")
	}
	return canvasthink.CompareBranches(ctx, a, b)
}

// thinkMerge merges the loser branch into the winner.
func thinkMerge(ctx context.Context, in canvasThinkIn) (any, error) {
	winner := strings.TrimSpace(in.WinnerID)
	loser := strings.TrimSpace(in.LoserID)
	rationale := strings.TrimSpace(in.Rationale)
	if winner == "" || loser == "" || rationale == "" {
		return nil, fmt.Errorf("fabrik: think merge needs winner_id, loser_id, and rationale")
	}
	return canvasthink.MergeBranch(ctx, winner, loser, rationale)
}

// thinkBranchCreate creates a branch from a parent.
func thinkBranchCreate(ctx context.Context, in canvasThinkIn) (any, error) {
	boardID, name := strings.TrimSpace(in.BoardID), strings.TrimSpace(in.Name)
	if boardID == "" || name == "" {
		return nil, fmt.Errorf("fabrik: think branch_create needs board_id and name")
	}
	return canvasthink.CreateBranch(ctx, boardID, strings.TrimSpace(in.ParentBranchID), name)
}

func handleCanvasThink(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasThinkIn) (*mcp.CallToolResult, any, error) {
	out, err := CanvasThink(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type canvasHandoffIn struct {
	ThoughtID string `json:"thought_id"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	DryRun    bool   `json:"dry_run,omitempty"`
	Execute   bool   `json:"execute,omitempty"`
}

func CanvasHandoff(ctx context.Context, in canvasHandoffIn) (any, error) {
	if in.Execute {
		return canvashandoff.ExecuteHandoff(ctx, in.ThoughtID, in.Provider, in.Model, in.DryRun)
	}
	md, pkt, err := canvashandoff.CompileContextPacket(ctx, in.ThoughtID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"markdown": md, "packet": pkt}, nil
}

func handleCanvasHandoff(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasHandoffIn) (*mcp.CallToolResult, any, error) {
	out, err := CanvasHandoff(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type canvasSyncStatusIn struct {
	BoardID string `json:"board_id"`
}

func CanvasSyncStatus(ctx context.Context, in canvasSyncStatusIn) (canvashandoff.SyncStatusResult, error) {
	return canvashandoff.SyncBoardIssueStatusDetail(ctx, in.BoardID)
}

func handleCanvasSyncStatus(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasSyncStatusIn) (*mcp.CallToolResult, canvashandoff.SyncStatusResult, error) {
	out, err := CanvasSyncStatus(ctx, in)
	if err != nil {
		return nil, canvashandoff.SyncStatusResult{}, err
	}
	return nil, out, nil
}

type canvasAutolinkIn struct {
	DryRun  *bool  `json:"dry_run,omitempty"`
	BoardID string `json:"board_id"`
}

func CanvasAutoLink(ctx context.Context, in canvasAutolinkIn) (canvaslink.Result, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return canvaslink.Result{}, fmt.Errorf("fabrik: board id is required")
	}
	dryRun := false
	if in.DryRun != nil {
		dryRun = *in.DryRun
	}
	return canvaslink.AutoLinkBoard(ctx, boardID, dryRun)
}

func handleCanvasAutolink(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasAutolinkIn) (*mcp.CallToolResult, canvaslink.Result, error) {
	out, err := CanvasAutoLink(ctx, in)
	if err != nil {
		return nil, canvaslink.Result{}, err
	}
	return nil, out, nil
}

type canvasQueueIn struct {
	Action    string `json:"action"`
	BoardID   string `json:"board_id,omitempty"`
	JobID     string `json:"job_id,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	ThoughtID string `json:"thought_id,omitempty"`
	IssueID   string `json:"issue_id,omitempty"`
	Title     string `json:"title,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	Isolation string `json:"isolation,omitempty"`
	Agent     string `json:"agent,omitempty"`
	SkipSelf  bool   `json:"skip_self,omitempty"`
}

// CanvasQueueOut is the result shape for canvas_queue (list|enqueue|
// enqueue_subtree|cancel|process|start|pause|resume|retry|status).
type CanvasQueueOut struct {
	State  any                    `json:"state,omitempty"`
	Job    *canvasstore.QueueJob  `json:"job,omitempty"`
	Action string                 `json:"action"`
	RunID  string                 `json:"run_id,omitempty"`
	Jobs   []canvasstore.QueueJob `json:"jobs,omitempty"`
	// Queued with StartsWhen is the host-offline process/start fallback: the
	// work is only enqueued and execution starts when the host is back online.
	Queued     bool   `json:"queued,omitempty"`
	StartsWhen string `json:"starts_when,omitempty"`
	// Fallback with Notice marks every host-offline degraded result: what
	// could not run on the host, what ran instead, and why. Notice always
	// begins with "Host offline: " so the agent tells the user.
	Fallback *OfflineFallback `json:"fallback,omitempty"`
	Notice   string           `json:"notice,omitempty"`
}

// isMCPAgent reports whether this session runs as a chat agent subprocess.
func isMCPAgent(ctx context.Context) bool {
	return sessionConfigOrEnv(ctx).IsMCPAgent
}

// errHostOffline marks errors caused by an unreachable desktop/headless
// host (missing token, missing host.json, failed health probe, transport
// error). hostOfflineError wraps it, so errors.Is(err, errHostOffline)
// distinguishes offline failures (which degrade to in-process fallbacks) from
// HTTP errors returned by a live host (which never trigger a fallback).
var errHostOffline = errors.New("fabrik: the Fabrik desktop/headless host is not running")

// isHostOffline reports whether err is an offline-host failure.
func isHostOffline(err error) bool {
	return errors.Is(err, errHostOffline)
}

// hostOfflineError is the explicit, actionable error returned when a live host
// is required but unreachable (E1, E2). It never fakes success or spawns a
// second uncoordinated scheduler.
func hostOfflineError(detail string) error {
	const suffix = ". Start the Fabrik app (or headless server) so <canvasDir>/host.json exists, " +
		"then retry — queue execution, delegation, worktrees and ship run on the live host"
	if strings.TrimSpace(detail) != "" {
		return fmt.Errorf("%w (%s)%s", errHostOffline, strings.TrimSpace(detail), suffix)
	}
	return fmt.Errorf("%w%s", errHostOffline, suffix)
}

// hostQueueDispatch routes one queue control action to the live host over
// hostipc, authenticating with FABRIK_HOST_TOKEN and identifying the session
// via FABRIK_SESSION_ID / FABRIK_TURN_ID / FABRIK_BOARD_ID.
func hostQueueDispatch(ctx context.Context, action string, payload map[string]any) (map[string]any, error) {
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
	payload["action"] = action
	if _, ok := payload["board_id"]; !ok {
		if bid := strings.TrimSpace(cfg.BoardID); bid != "" {
			payload["board_id"] = bid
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
	call, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	respRaw, status, err := c.WithToken(token).Post(call, "/v1/queue/dispatch", raw)
	if err != nil {
		return nil, hostOfflineError(err.Error())
	}
	var decoded map[string]any
	if err := json.Unmarshal(respRaw, &decoded); err != nil {
		return nil, fmt.Errorf("fabrik: host queue dispatch returned non-JSON (status %d)", status)
	}
	okValue, isOK := decoded["ok"].(bool)
	if !isOK || !okValue || status < 200 || status >= 300 {
		msg := "unknown host error"
		if e, isString := decoded["error"].(string); isString && strings.TrimSpace(e) != "" {
			msg = e
		}
		return nil, fmt.Errorf("fabrik: host queue dispatch failed: %s", msg)
	}
	return decoded, nil
}

// stringField returns m[key] as a string, or "" when the host omitted it or
// sent another type.
func stringField(m map[string]any, key string) string {
	v, ok := m[key].(string)
	if !ok {
		return ""
	}
	return v
}

// boolField reports whether m[key] is the boolean true.
func boolField(m map[string]any, key string) bool {
	v, ok := m[key].(bool)
	return ok && v
}

// decodeHostQueueJobs extracts jobs from a host dispatch response.
func decodeHostQueueJobs(decoded map[string]any) []canvasstore.QueueJob {
	rawJobs, ok := decoded["jobs"]
	if !ok {
		return []canvasstore.QueueJob{}
	}
	raw, err := json.Marshal(rawJobs)
	if err != nil {
		return []canvasstore.QueueJob{}
	}
	var jobs []canvasstore.QueueJob
	if err := json.Unmarshal(raw, &jobs); err != nil {
		return []canvasstore.QueueJob{}
	}
	if jobs == nil {
		return []canvasstore.QueueJob{}
	}
	return jobs
}

func decodeHostQueueJob(decoded map[string]any) *canvasstore.QueueJob {
	rawJob, ok := decoded["job"]
	if !ok {
		return nil
	}
	raw, err := json.Marshal(rawJob)
	if err != nil {
		return nil
	}
	var job canvasstore.QueueJob
	if err := json.Unmarshal(raw, &job); err != nil {
		return nil
	}
	return &job
}

// notifyHostChanges best-effort pings the live host so the GUI refreshes
// within ~50ms of a direct SQLite canvas write. Never blocks the caller and
// never fails the tool when no host is running.
func notifyHostChanges(ctx context.Context, boardID string) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return
	}
	// Capture the session token before the goroutine starts: ctx may be
	// cancelled as soon as the handler returns.
	token := strings.TrimSpace(sessionConfigOrEnv(ctx).HostToken)
	if token == "" {
		return
	}
	// The ping must not be cancelled with the request, so it runs on a detached
	// context that keeps the request's values.
	notifyCtx := context.WithoutCancel(ctx)
	go func() {
		//nolint:errcheck // a notification is best-effort: never surface its panic.
		defer func() { _ = recover() }()
		ctx, cancel := context.WithTimeout(notifyCtx, 2*time.Second)
		defer cancel()
		c, err := hostipc.LoadClient("")
		if err != nil {
			return
		}
		raw, err := json.Marshal(map[string]any{"action": "canvas.notify", "board_id": boardID})
		if err != nil {
			return
		}
		if _, _, perr := c.WithToken(token).Post(ctx, "/v1/notify/changes", raw); perr != nil {
			return
		}
	}()
}

// CanvasQueue manages the sequential build/verify queue for a Canvas board.
// Execution actions (enqueue_subtree, pause, resume, cancel, retry) run on
// the live Fabrik host via hostipc when this process is a chat agent
// (FABRIK_MCP_AGENT=1); without a reachable host they fail with an explicit
// actionable error instead of faking success. start and process (aliases on
// the host: queueAction.dispatch routes both to start) degrade to
// enqueue-only with queued/starts_when when the host is offline.
// Headless CLI automation (non-agent, no live host) keeps the in-process
// fallback.
func CanvasQueue(ctx context.Context, in canvasQueueIn) (CanvasQueueOut, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	boardID := strings.TrimSpace(in.BoardID)
	switch action {
	case "list":
		return canvasQueueList(ctx, boardID, "list")
	case "status":
		if isMCPAgent(ctx) {
			decoded, err := hostQueueDispatch(ctx, "queue.status", map[string]any{"board_id": boardID})
			if err != nil {
				return CanvasQueueOut{}, err
			}
			return CanvasQueueOut{Action: "status", State: decoded["state"], Jobs: decodeHostQueueJobs(decoded)}, nil
		}
		//nolint:contextcheck // canvasapi scheduler helpers predate context plumbing.
		st, err := canvasapi.SchedulerGetBoardQueueState(boardID)
		if err != nil {
			return CanvasQueueOut{}, err
		}
		jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
		if err != nil {
			return CanvasQueueOut{}, err
		}
		if jobs == nil {
			jobs = []canvasstore.QueueJob{}
		}
		return CanvasQueueOut{Action: "status", State: st, Jobs: jobs}, nil
	case "enqueue":
		if isMCPAgent(ctx) {
			decoded, err := hostQueueDispatch(ctx, "queue.enqueue", map[string]any{
				"board_id": boardID, "thought_id": in.ThoughtID, "title": in.Title,
				"provider": in.Provider, "model": in.Model,
			})
			if err != nil {
				return CanvasQueueOut{}, err
			}
			return CanvasQueueOut{Action: "enqueue", Job: decodeHostQueueJob(decoded)}, nil
		}
		return canvasQueueEnqueue(ctx, boardID, in)
	case "enqueue_subtree":
		if isMCPAgent(ctx) {
			decoded, err := hostQueueDispatch(ctx, "queue.enqueue_subtree", map[string]any{
				"board_id": boardID, "thought_id": in.ThoughtID, "provider": in.Provider,
				"model": in.Model, "isolation": in.Isolation, "agent": in.Agent,
			})
			if err != nil {
				return CanvasQueueOut{}, err
			}
			return CanvasQueueOut{
				Action: "enqueue_subtree", RunID: stringField(decoded, "run_id"),
				Jobs: decodeHostQueueJobs(decoded),
			}, nil
		}
		return canvasQueueEnqueueSubtree(ctx, boardID, in)
	case "start", "process", "pause", "resume", "cancel", "retry":
		if isMCPAgent(ctx) {
			return canvasQueueHostExec(ctx, action, boardID, in)
		}
		return canvasQueueLocalExec(ctx, action, boardID, in)
	default:
		return CanvasQueueOut{}, fmt.Errorf("fabrik: invalid queue action %q "+
			"(want list|enqueue|enqueue_subtree|start|process|pause|resume|cancel|retry|status)", in.Action)
	}
}

// canvasQueueHostExec runs one queue control action on the live Fabrik host,
// which owns the scheduler and the agent processes behind it.
func canvasQueueHostExec(ctx context.Context, action, boardID string, in canvasQueueIn) (CanvasQueueOut, error) {
	hostAction := "queue." + action
	if action == "process" {
		hostAction = "queue.start"
	}
	payload := map[string]any{"board_id": boardID, "job_id": in.JobID, "run_id": in.RunID}
	if action == "retry" {
		payload["skip_self"] = in.SkipSelf
	}
	decoded, err := hostQueueDispatch(ctx, hostAction, payload)
	if err != nil {
		// start and process are aliases (both dispatch to queue.start on the
		// host), so both degrade to enqueue-only when the host is offline.
		if (action == "process" || action == "start") && isHostOffline(err) {
			return canvasQueueProcessOffline(ctx, action, boardID, in, err)
		}
		return CanvasQueueOut{}, err
	}
	out := CanvasQueueOut{Action: action, State: decoded["state"], Jobs: decodeHostQueueJobs(decoded)}
	if job := decodeHostQueueJob(decoded); job != nil {
		out.Job = job
	}
	if runID := stringField(decoded, "run_id"); runID != "" {
		out.RunID = runID
	}
	if res, ok := decoded["result"]; ok {
		out.State = res
	}
	return out, nil
}

// canvasQueueProcessOffline degrades queue process/start when the host is
// offline: it never runs the scheduler in-process (that would fork a second
// uncoordinated scheduler); it only ensures the work is queued and reports
// that execution starts when the host is back online.
func canvasQueueProcessOffline(ctx context.Context, action, boardID string, in canvasQueueIn, cause error) (CanvasQueueOut, error) {
	if strings.TrimSpace(boardID) == "" {
		return CanvasQueueOut{}, fmt.Errorf("fabrik: queue %s needs board_id", action)
	}
	var enqueued *canvasstore.QueueJob
	if strings.TrimSpace(in.ThoughtID) != "" || strings.TrimSpace(in.IssueID) != "" {
		enq, err := canvasQueueEnqueue(ctx, boardID, in)
		if err != nil {
			return CanvasQueueOut{}, err
		}
		enqueued = enq.Job
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return CanvasQueueOut{}, err
	}
	if jobs == nil {
		jobs = []canvasstore.QueueJob{}
	}
	out := CanvasQueueOut{Action: action, Jobs: jobs, Queued: true, StartsWhen: "host_online",
		Fallback: &OfflineFallback{From: "queue.start", To: "enqueue_only", Reason: offlineReason(cause)},
		Notice:   "Host offline: work is only enqueued; execution starts when the host is online."}
	if enqueued != nil {
		out.Job = enqueued
	}
	return out, nil
}

// canvasQueueLocalExec runs queue control actions in-process for headless CLI
// automation (non-agent, no live host required).
func canvasQueueLocalExec(ctx context.Context, action, boardID string, in canvasQueueIn) (CanvasQueueOut, error) {
	switch action {
	case "cancel":
		jobID := strings.TrimSpace(in.JobID)
		if jobID == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue cancel needs job_id")
		}
		job, err := canvasstore.UpdateQueueJob(ctx, jobID, canvasstore.QueueJobUpdate{
			Status: canvasstore.QueueStatusCancelled,
		})
		if err != nil {
			return CanvasQueueOut{}, err
		}
		return CanvasQueueOut{Action: "cancel", Job: &job}, nil
	case "process", "start":
		if boardID == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue %s needs board_id", action)
		}
		if err := scheduler.NewSequentialQueue(nil,
			canvasapi.SchedulerQueueExecutor()).ProcessBoard(ctx, boardID); err != nil {
			return CanvasQueueOut{}, err
		}
		return canvasQueueList(ctx, boardID, action)
	case "pause":
		if boardID == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue pause needs board_id")
		}
		//nolint:contextcheck // canvasapi scheduler helpers predate context plumbing.
		st, err := canvasapi.SchedulerPauseBoard(boardID, false)
		if err != nil {
			return CanvasQueueOut{}, err
		}
		return CanvasQueueOut{Action: "pause", State: st}, nil
	case "resume":
		if boardID == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue resume needs board_id")
		}
		//nolint:contextcheck // canvasapi scheduler helpers predate context plumbing.
		st, err := canvasapi.SchedulerResumeBoard(boardID)
		if err != nil {
			return CanvasQueueOut{}, err
		}
		return CanvasQueueOut{Action: "resume", State: st}, nil
	case "retry":
		if boardID == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue retry needs board_id")
		}
		if strings.TrimSpace(in.RunID) != "" {
			//nolint:contextcheck // canvasapi scheduler helpers predate context plumbing.
			res, err := canvasapi.SchedulerRetryRun(boardID, strings.TrimSpace(in.RunID))
			if err != nil {
				return CanvasQueueOut{}, err
			}
			return CanvasQueueOut{Action: "retry", RunID: res.RunID, Jobs: res.Jobs}, nil
		}
		if strings.TrimSpace(in.JobID) == "" {
			return CanvasQueueOut{}, fmt.Errorf("fabrik: queue retry needs run_id or job_id")
		}
		//nolint:contextcheck // canvasapi scheduler helpers predate context plumbing.
		res, err := canvasapi.SchedulerRetryFromJob(boardID, strings.TrimSpace(in.JobID), in.SkipSelf)
		if err != nil {
			return CanvasQueueOut{}, err
		}
		return CanvasQueueOut{Action: "retry", RunID: res.RunID, Jobs: res.Jobs}, nil
	default:
		return CanvasQueueOut{}, fmt.Errorf("fabrik: invalid queue action %q", action)
	}
}

// canvasQueueEnqueueSubtree plans + enqueues a dependency-ordered build batch
// in-process (headless CLI fallback when no live host owns the scheduler).
func canvasQueueEnqueueSubtree(ctx context.Context, boardID string, in canvasQueueIn) (CanvasQueueOut, error) {
	if boardID == "" {
		return CanvasQueueOut{}, fmt.Errorf("fabrik: queue enqueue_subtree needs board_id")
	}
	thoughtID := strings.TrimSpace(in.ThoughtID)
	if thoughtID == "" {
		return CanvasQueueOut{}, fmt.Errorf("fabrik: queue enqueue_subtree needs thought_id")
	}
	//nolint:contextcheck // canvasapi scheduler helpers predate context plumbing.
	res, err := canvasapi.SchedulerEnqueueSubtreeBuild(boardID, canvasapi.SubtreeBuildInput{
		ThoughtID: thoughtID, Provider: strings.TrimSpace(in.Provider),
		Model: strings.TrimSpace(in.Model), Isolation: strings.TrimSpace(in.Isolation),
		OriginSessionID: strings.TrimSpace(sessionConfigOrEnv(ctx).SessionID),
		OriginTurnID:    strings.TrimSpace(sessionConfigOrEnv(ctx).TurnID),
	})
	if err != nil {
		return CanvasQueueOut{}, err
	}
	return CanvasQueueOut{Action: "enqueue_subtree", RunID: res.RunID, Jobs: res.Jobs}, nil
}

func canvasQueueList(ctx context.Context, boardID, action string) (CanvasQueueOut, error) {
	if boardID == "" {
		return CanvasQueueOut{}, fmt.Errorf("fabrik: queue %s needs board_id", action)
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return CanvasQueueOut{}, err
	}
	if jobs == nil {
		jobs = []canvasstore.QueueJob{}
	}
	return CanvasQueueOut{Action: action, Jobs: jobs}, nil
}

func canvasQueueEnqueue(ctx context.Context, boardID string, in canvasQueueIn) (CanvasQueueOut, error) {
	if boardID == "" {
		return CanvasQueueOut{}, fmt.Errorf("fabrik: queue enqueue needs board_id")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return CanvasQueueOut{}, err
	}
	repoPath := ""
	if proj, perr := canvasstore.GetProject(ctx, board.ProjectID); perr == nil && proj.RepoPath != nil {
		repoPath = strings.TrimSpace(*proj.RepoPath)
	}
	thoughtID := strings.TrimSpace(in.ThoughtID)
	issueID := strings.TrimSpace(in.IssueID)
	if thoughtID != "" && issueID == "" {
		if th, terr := canvasstore.GetThought(ctx, thoughtID); terr == nil && th.IssueID != nil {
			issueID = strings.TrimSpace(*th.IssueID)
		}
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = canvasstore.QueueKindBuild
	}
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	if cfgErr != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	provider, model := canvasQueueProviderModel(ctx, boardID, in.Provider, in.Model, cfg)
	jobIn := canvasstore.QueueJobInput{
		RepoPath: repoPath, ThoughtID: thoughtID, IssueID: issueID,
		Kind: kind, Lane: canvasstore.QueueLaneSequential,
		Provider: provider, Model: model, Status: canvasstore.QueueStatusQueued,
	}
	var job canvasstore.QueueJob
	if strings.EqualFold(kind, canvasstore.QueueKindBuild) {
		// Route builds through the canvas facade so agent/subagents/subagent
		// models are resolved exactly like the desktop app's queue.
		//nolint:contextcheck // canvasapi scheduler helpers predate context plumbing.
		job, err = canvasapi.SchedulerEnqueue(boardID, jobIn)
	} else {
		job, err = scheduler.Enqueue(ctx, boardID, jobIn)
	}
	if err != nil {
		return CanvasQueueOut{}, err
	}
	return CanvasQueueOut{Action: "enqueue", Job: &job}, nil
}

// canvasQueueProviderModel resolves provider/model for a queued job, inheriting
// the board's most recent ACP session when the tool args omit them.
func canvasQueueProviderModel(
	ctx context.Context,
	boardID, provider, model string,
	cfg canvasstore.CanvasConfig,
) (string, string) {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	var latest *canvasstore.ACPSession
	if provider == "" || model == "" {
		if sessions, err := canvasstore.ListACPSessions(ctx, boardID); err == nil && len(sessions) > 0 {
			last := sessions[len(sessions)-1]
			latest = &last
		}
	}
	if provider == "" && latest != nil {
		provider = strings.TrimSpace(latest.Provider)
	}
	if provider == "" {
		provider = strings.TrimSpace(cfg.ACP.DefaultProvider)
	}
	if provider == "" {
		provider = canvasstore.ACPProviderOpenCode
	}
	if model == "" && latest != nil &&
		strings.EqualFold(strings.TrimSpace(latest.Provider), provider) {
		model = strings.TrimSpace(latest.Model)
	}
	if model == "" {
		if pc, ok := cfg.ACP.Providers[strings.ToLower(provider)]; ok {
			model = strings.TrimSpace(pc.DefaultModel)
		}
	}
	return provider, model
}

func handleCanvasQueue(ctx context.Context,
	_ *mcp.CallToolRequest, in canvasQueueIn) (*mcp.CallToolResult, CanvasQueueOut, error) {
	out, err := CanvasQueue(ctx, in)
	if err != nil {
		return nil, CanvasQueueOut{}, err
	}
	return nil, out, nil
}
