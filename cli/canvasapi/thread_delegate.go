package canvasapi

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// MaxDelegationDepth caps nested async delegation (E4, E6). A parent whose
// ancestry already reaches this depth cannot spawn another child.
const MaxDelegationDepth = 2

// DelegatedTask is the tracked async child thread record (store shape).
type DelegatedTask = canvasstore.DelegatedTask

// StartDelegatedTaskInput carries create-time delegation fields.
type StartDelegatedTaskInput struct {
	BoardID         string `json:"board_id"`
	ParentSessionID string `json:"parent_session_id"`
	ParentTurnID    string `json:"parent_turn_id,omitempty"`
	Task            string `json:"task"`
	Agent           string `json:"agent,omitempty"`
	Provider        string `json:"provider,omitempty"`
	Model           string `json:"model,omitempty"`
	Isolation       string `json:"isolation,omitempty"`
}

// delegatedTurnRunner executes the child turn asynchronously. Production runs
// StreamChat on the child session; unit tests swap in a deterministic fake.
// It returns the child summary text.
//
//nolint:gochecknoglobals // pluggable runner hook for deterministic unit tests.
var delegatedTurnRunner = func(ctx context.Context, childSessionID, prompt string) (string, error) {
	out, err := StreamChat(childSessionID, prompt, nil)
	if err != nil {
		return "", err
	}
	if len(out.Replies) > 0 {
		return strings.Join(out.Replies, "\n"), nil
	}
	return "done", nil
}

//nolint:gochecknoglobals // paired with the test runner hook below
var launchDelegatedTurn = func(run func()) { go run() }

// SetDelegatedTurnRunnerForTest swaps the async child runner. Restore waits for
// the child result and parent continuation to finish writing to the test store.
func SetDelegatedTurnRunnerForTest(fn func(ctx context.Context, childSessionID, prompt string) (string, error)) func() {
	var turns sync.WaitGroup
	prev, launch := delegatedTurnRunner, launchDelegatedTurn
	delegatedTurnRunner, launchDelegatedTurn = fn, turns.Go
	return func() {
		turns.Wait()
		delegatedTurnRunner, launchDelegatedTurn = prev, launch
	}
}

// delegationDepth counts delegation ancestors of a session: 0 for a root
// thread, 1 for a direct child, etc.
func delegationDepth(ctx context.Context, sessionID string) (int, error) {
	depth := 0
	cur := strings.TrimSpace(sessionID)
	for cur != "" && depth <= MaxDelegationDepth+2 {
		task, found, err := canvasstore.GetDelegatedTaskByChildSession(ctx, cur)
		if err != nil {
			return depth, err
		}
		if !found {
			return depth, nil
		}
		depth++
		cur = strings.TrimSpace(task.ParentSessionID)
	}
	return depth, nil
}

// delegatedChildAgent maps a delegation agent name to the chat agent a child
// thread stores. Chat agents pass through unchanged; build subagents (builder,
// tester, …) are not chat agents, so they are recorded as teammate handles
// (agent:<slug>) that keep their name visible in the thread list. Anything
// unknown falls back to the parent's agent, then to the config default.
func delegatedChildAgent(agent, parentAgent string) string {
	name := strings.TrimSpace(agent)
	if norm, err := canvasstore.NormalizeCanvasAgent(name); err == nil {
		return norm
	}
	if norm, err := canvasstore.NormalizeCanvasAgent("agent:" + strings.ToLower(name)); err == nil {
		return norm
	}
	if norm, err := canvasstore.NormalizeCanvasAgent(parentAgent); err == nil {
		return norm
	}
	return ""
}

// StartDelegatedTask spawns a tracked child session, links it via
// canvas_delegated_tasks, and starts its turn asynchronously (E4, E6).
func StartDelegatedTask(ctx context.Context, in StartDelegatedTaskInput) (*canvasstore.DelegatedTask, error) {
	boardID := strings.TrimSpace(in.BoardID)
	parentID := strings.TrimSpace(in.ParentSessionID)
	task := strings.TrimSpace(in.Task)
	if boardID == "" || parentID == "" || task == "" {
		return nil, fmt.Errorf("fabrik: board_id, parent_session_id and task are required")
	}
	parent, hasRepo, err := loadDelegationParent(ctx, boardID, parentID)
	if err != nil {
		return nil, err
	}
	agent, isolation, err := validateDelegationRequest(ctx, parent, in, hasRepo)
	if err != nil {
		return nil, err
	}
	provider, model, err := resolveDelegationTarget(ctx, parent, agent, in)
	if err != nil {
		return nil, err
	}
	delegate, childID, err := createDelegatedChild(ctx, boardID, parentID, parent,
		agent, isolation, provider, model, strings.TrimSpace(in.ParentTurnID))
	if err != nil {
		return nil, err
	}
	emitDelegateUpdated(boardID, parentID, *delegate)
	startDelegatedRunner(ctx, delegate.ID, childID, parentID, boardID, task)
	return delegate, nil
}

// loadDelegationParent reads the parent session, checks it belongs to boardID,
// and reports whether the board has a repository to isolate children in.
func loadDelegationParent(ctx context.Context, boardID, parentID string) (canvasstore.ACPSession, bool, error) {
	parent, err := canvasstore.GetACPSession(ctx, parentID)
	if err != nil {
		return canvasstore.ACPSession{}, false, err
	}
	if strings.TrimSpace(parent.BoardID) != boardID {
		return canvasstore.ACPSession{}, false,
			fmt.Errorf("fabrik: session %s does not belong to board %s", parentID, boardID)
	}
	hasRepo := true
	if _, rerr := boardRepoPath(ctx, boardID); rerr != nil {
		hasRepo = false
	}
	return parent, hasRepo, nil
}

// validateDelegationRequest enforces the privilege ceiling, the isolation mode
// and the depth limit, returning the normalized agent and isolation mode.
func validateDelegationRequest(
	ctx context.Context,
	parent canvasstore.ACPSession,
	in StartDelegatedTaskInput,
	hasRepo bool,
) (agent, isolation string, err error) {
	agent = strings.TrimSpace(in.Agent)
	if agent == "" {
		agent = "general"
	}
	// Privilege ceiling: a read-only parent cannot delegate write agents
	// (E4), and repo-less boards cannot spawn isolated worktree children.
	if err = canvasacp.CheckDispatchAllowed(parent.AccessMode, parent.Agent, agent, hasRepo); err != nil {
		return "", "", err
	}
	isolation = strings.TrimSpace(in.Isolation)
	if isolation == "" {
		isolation = canvasstore.QueueIsolationShared
	}
	if _, err = canvasstore.NormalizeQueueIsolation(isolation); err != nil {
		return "", "", err
	}
	if isolation == canvasstore.QueueIsolationWorktree && !hasRepo {
		return "", "", fmt.Errorf("fabrik: Link a repository to this project first")
	}
	depth, derr := delegationDepth(ctx, strings.TrimSpace(parent.ID))
	if derr != nil {
		return "", "", derr
	}
	if depth >= MaxDelegationDepth {
		return "", "", fmt.Errorf("fabrik: delegation depth limit reached (max %d)", MaxDelegationDepth)
	}
	return agent, isolation, nil
}

// resolveDelegationTarget resolves the provider and model a child thread runs on.
func resolveDelegationTarget(
	ctx context.Context,
	parent canvasstore.ACPSession,
	agent string,
	in StartDelegatedTaskInput,
) (provider, model string, err error) {
	provider = strings.TrimSpace(in.Provider)
	model = strings.TrimSpace(in.Model)
	// A `<provider>:<model>` model spec is more specific than a bare provider
	// argument, so it wins on both fields.
	if target := agentdef.ParseSubagentModelSpec(model); target.Provider != "" {
		provider = target.Provider
		model = target.Model
	}
	if provider == "" && model == "" && agentdef.IsBuildSubagent(agent) {
		provider, model = buildSubagentTarget(ctx, parent, agent)
	}
	if provider == "" {
		provider = strings.TrimSpace(parent.Provider)
	}
	// A named agent instance is as valid a target as a built-in driver.
	provider, _, perr := resolveProviderOrInstance(ctx, provider)
	if perr != nil {
		return "", "", perr
	}
	if model == "" {
		// The parent's model only means something on the parent's provider: a
		// cross-provider child must resolve its own provider's default, or
		// e.g. Claude's "opus" would be handed to OpenCode.
		if strings.EqualFold(provider, strings.TrimSpace(parent.Provider)) {
			model = strings.TrimSpace(parent.Model)
		} else {
			_, model = resolveQueueProviderAndModel(ctx, provider, "")
		}
	}
	if model == "" {
		return "", "", fmt.Errorf("fabrik: model is required")
	}
	return provider, model, nil
}

// buildSubagentTarget resolves the configured cross-provider target of a build
// subagent (Settings -> subagent models).
func buildSubagentTarget(ctx context.Context, parent canvasstore.ACPSession, agent string) (provider, model string) {
	cfg := subagentConfig(ctx)
	defModel := ""
	if def, derr := agentdef.Load(strings.ToLower(agent)); derr == nil {
		defModel = def.Model
	}
	target, _ := agentdef.ResolveSubagentTarget(
		defModel,
		strings.TrimSpace(cfg.Build.SubagentModels[strings.ToLower(agent)]),
		strings.TrimSpace(cfg.Build.FastSubagentModel),
		strings.TrimSpace(parent.Provider),
	)
	return target.Provider, target.Model
}

// createDelegatedChild creates the child session (with its worktree when
// isolated) and the tracked delegated task. A half-built child is discarded so
// a failed delegation never leaves an orphaned thread behind.
func createDelegatedChild(
	ctx context.Context,
	boardID, parentID string,
	parent canvasstore.ACPSession,
	agent, isolation, provider, model, parentTurnID string,
) (*canvasstore.DelegatedTask, string, error) {
	child, err := canvasstore.CreateACPSessionWithOptions(ctx, boardID, provider, model, `{}`,
		canvasstore.CreateACPSessionOptions{
			Agent:           delegatedChildAgent(agent, parent.Agent),
			ParentSessionID: parentID,
			AccessMode:      strings.TrimSpace(parent.AccessMode),
		})
	if err != nil {
		return nil, "", err
	}
	worktreePath, worktreeBranch := "", ""
	if isolation == canvasstore.QueueIsolationWorktree {
		info, werr := CreateThreadWorktree(ctx, boardID, child.ID, "delegate-"+shortSessionID(child.ID))
		if werr != nil {
			discardOrphanSession(ctx, child.ID)
			return nil, "", werr
		}
		worktreePath, worktreeBranch = info.Path, info.Branch
	}
	delegate, derr := canvasstore.CreateDelegatedTask(ctx, canvasstore.DelegatedTaskInput{
		ParentSessionID: parentID, ParentTurnID: parentTurnID,
		ChildSessionID: child.ID, BoardID: boardID, Agent: agent,
		Provider: provider, Model: model, Isolation: isolation,
		WorktreePath: worktreePath, WorktreeBranch: worktreeBranch,
	})
	if derr != nil {
		discardOrphanSession(ctx, child.ID)
		return nil, "", derr
	}
	return &delegate, child.ID, nil
}

// startDelegatedRunner runs the child turn asynchronously and records its result
// against the tracked task.
func startDelegatedRunner(ctx context.Context, taskID, childID, parentID, boardID, task string) {
	runner := delegatedTurnRunner
	prompt := task
	launchDelegatedTurn(func() {
		bctx := context.WithoutCancel(ctx)
		summary, rerr := runner(bctx, childID, prompt)
		out := delegatedTaskOutcome{
			taskID: taskID, parentID: parentID, boardID: boardID,
			status: canvasstore.DelegatedStatusDone, summary: truncateFirstLine(summary, 2000),
		}
		if rerr != nil {
			out.status = canvasstore.DelegatedStatusFailed
			out.summary = ""
			out.errText = truncateFirstLine(rerr.Error(), 400)
		}
		finishDelegatedTask(bctx, out)
	})
}

// delegatedTaskOutcome is the terminal state written for a delegated task.
type delegatedTaskOutcome struct {
	taskID   string
	parentID string
	boardID  string
	status   string
	summary  string
	errText  string
}

// finishDelegatedTask persists the terminal task state and wakes the parent thread.
func finishDelegatedTask(ctx context.Context, out delegatedTaskOutcome) {
	updated, uerr := canvasstore.UpdateDelegatedTask(ctx, out.taskID, out.status, out.summary, out.errText, 0)
	if uerr != nil {
		log.Printf("canvasapi: record delegated task %s as %s: %v", out.taskID, out.status, uerr)
	}
	emitDelegateUpdated(out.boardID, out.parentID, updated)
	if cerr := controlContinuation().OnDelegatedTaskFinished(ctx, out.boardID, out.parentID, out.taskID); cerr != nil {
		log.Printf("canvasapi: wake parent %s after delegated task %s: %v", out.parentID, out.taskID, cerr)
	}
}

func GetDelegatedTask(boardID, taskID string) (canvasstore.DelegatedTask, error) {
	task, err := canvasstore.GetDelegatedTask(background(), strings.TrimSpace(taskID))
	if err != nil {
		return canvasstore.DelegatedTask{}, err
	}
	if strings.TrimSpace(boardID) != "" && strings.TrimSpace(task.BoardID) != strings.TrimSpace(boardID) {
		return canvasstore.DelegatedTask{}, fmt.Errorf("fabrik: delegated task %s does not belong to board %s",
			strings.TrimSpace(taskID), strings.TrimSpace(boardID))
	}
	return task, nil
}

// ListDelegatedTasks returns all delegated tasks spawned from a parent session.
func ListDelegatedTasks(boardID, parentSessionID string) ([]canvasstore.DelegatedTask, error) {
	tasks, err := canvasstore.ListDelegatedTasksByParent(background(), strings.TrimSpace(parentSessionID))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(boardID) == "" {
		return tasks, nil
	}
	out := make([]canvasstore.DelegatedTask, 0, len(tasks))
	for _, t := range tasks {
		if strings.TrimSpace(t.BoardID) == strings.TrimSpace(boardID) {
			out = append(out, t)
		}
	}
	return out, nil
}

// ListBoardDelegatedTasks returns all delegated tasks belonging to a board,
// newest first.
func ListBoardDelegatedTasks(boardID string) ([]canvasstore.DelegatedTask, error) {
	return canvasstore.ListDelegatedTasksByBoard(background(), strings.TrimSpace(boardID))
}

// CancelDelegatedTask cancels the child turn and marks the task cancelled.
func CancelDelegatedTask(ctx context.Context, boardID, taskID string) (canvasstore.DelegatedTask, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return canvasstore.DelegatedTask{}, fmt.Errorf("fabrik: delegated task id is required")
	}
	task, err := canvasstore.GetDelegatedTask(ctx, taskID)
	if err != nil {
		return canvasstore.DelegatedTask{}, err
	}
	if strings.TrimSpace(boardID) != "" && strings.TrimSpace(task.BoardID) != strings.TrimSpace(boardID) {
		return canvasstore.DelegatedTask{}, fmt.Errorf("fabrik: delegated task %s does not belong to board %s",
			taskID, strings.TrimSpace(boardID))
	}
	if terr := interruptTurn(ctx, task.ChildSessionID); terr != nil {
		log.Printf("canvasapi: interrupt cancelled delegated task %s: %v", taskID, terr)
	}
	updated, err := canvasstore.UpdateDelegatedTask(ctx, taskID, canvasstore.DelegatedStatusCancelled,
		task.Summary, task.ErrorText, task.DeliveredGeneration)
	if err != nil {
		return canvasstore.DelegatedTask{}, err
	}
	emitDelegateUpdated(task.BoardID, task.ParentSessionID, updated)
	return updated, nil
}

// ReadDelegatedTaskTranscript returns bounded child-session messages/summary.
func ReadDelegatedTaskTranscript(boardID, taskID string, limit int) ([]canvasstore.ChatMessage, string, error) {
	task, err := GetDelegatedTask(boardID, taskID)
	if err != nil {
		return nil, "", err
	}
	msgs, err := canvasstore.ListChatMessages(background(), task.ChildSessionID)
	if err != nil {
		return nil, "", err
	}
	if limit > 0 && len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return msgs, task.Summary, nil
}
