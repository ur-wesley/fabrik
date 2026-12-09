package canvasapi

import (
	"context"
	"fmt"
	"strings"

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

// SetDelegatedTurnRunnerForTest swaps the async child runner (tests only).
func SetDelegatedTurnRunnerForTest(fn func(ctx context.Context, childSessionID, prompt string) (string, error)) func() {
	prev := delegatedTurnRunner
	delegatedTurnRunner = fn
	return func() { delegatedTurnRunner = prev }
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
	parent, err := canvasstore.GetACPSession(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(parent.BoardID) != boardID {
		return nil, fmt.Errorf("fabrik: session %s does not belong to board %s", parentID, boardID)
	}
	hasRepo := true
	if _, rerr := boardRepoPath(boardID); rerr != nil {
		hasRepo = false
	}
	agent := strings.TrimSpace(in.Agent)
	if agent == "" {
		agent = "general"
	}
	// Privilege ceiling: a read-only parent cannot delegate write agents
	// (E4), and repo-less boards cannot spawn isolated worktree children.
	if err := canvasacp.CheckDispatchAllowed(parent.AccessMode, parent.Agent, agent, hasRepo); err != nil {
		return nil, err
	}
	isolation := strings.TrimSpace(in.Isolation)
	if isolation == "" {
		isolation = canvasstore.QueueIsolationShared
	}
	if _, err := canvasstore.NormalizeQueueIsolation(isolation); err != nil {
		return nil, err
	}
	if isolation == canvasstore.QueueIsolationWorktree && !hasRepo {
		return nil, fmt.Errorf("fabrik: Link a repository to this project first")
	}
	depth, err := delegationDepth(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if depth >= MaxDelegationDepth {
		return nil, fmt.Errorf("fabrik: delegation depth limit reached (max %d)", MaxDelegationDepth)
	}
	provider := strings.TrimSpace(in.Provider)
	model := strings.TrimSpace(in.Model)
	// A `<provider>:<model>` model spec is more specific than a bare provider
	// argument, so it wins on both fields.
	if target := agentdef.ParseSubagentModelSpec(model); target.Provider != "" {
		provider = target.Provider
		model = target.Model
	}
	// With neither provider nor model given, a build subagent inherits the
	// configured cross-provider target (Settings → subagent models).
	if provider == "" && model == "" && agentdef.IsBuildSubagent(agent) {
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
		if target.Provider != "" {
			provider = target.Provider
		}
		if target.Model != "" {
			model = target.Model
		}
	}
	if provider == "" {
		provider = strings.TrimSpace(parent.Provider)
	}
	pNorm, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return nil, err
	}
	provider = string(pNorm)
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
		return nil, fmt.Errorf("fabrik: model is required")
	}
	child, err := canvasstore.CreateACPSessionWithOptions(ctx, boardID, provider, model, `{}`, canvasstore.CreateACPSessionOptions{
		Agent:           delegatedChildAgent(agent, parent.Agent),
		ParentSessionID: parentID,
		AccessMode:      strings.TrimSpace(parent.AccessMode),
	})
	if err != nil {
		return nil, err
	}
	worktreePath, worktreeBranch := "", ""
	if isolation == canvasstore.QueueIsolationWorktree {
		info, werr := CreateThreadWorktree(ctx, boardID, child.ID, "delegate-"+shortSessionID(child.ID))
		if werr != nil {
			_ = canvasstore.DeleteACPSession(ctx, child.ID)
			return nil, werr
		}
		worktreePath, worktreeBranch = info.Path, info.Branch
	}
	delegate, err := canvasstore.CreateDelegatedTask(ctx, canvasstore.DelegatedTaskInput{
		ParentSessionID: parentID, ParentTurnID: strings.TrimSpace(in.ParentTurnID),
		ChildSessionID: child.ID, BoardID: boardID, Agent: agent,
		Provider: provider, Model: model, Isolation: isolation,
		WorktreePath: worktreePath, WorktreeBranch: worktreeBranch,
	})
	if err != nil {
		_ = canvasstore.DeleteACPSession(ctx, child.ID)
		return nil, err
	}
	emitDelegateUpdated(boardID, parentID, delegate)
	runner := delegatedTurnRunner
	prompt := task
	go func(taskID, childID, parentSID, bid, wtPath string) {
		bctx := context.WithoutCancel(ctx)
		summary, rerr := runner(bctx, childID, prompt)
		if rerr != nil {
			updated, _ := canvasstore.UpdateDelegatedTask(bctx, taskID, canvasstore.DelegatedStatusFailed, "", truncateFirstLine(rerr.Error(), 400), 0)
			_ = updated
			emitDelegateUpdated(bid, parentSID, updated)
			return
		}
		updated, _ := canvasstore.UpdateDelegatedTask(bctx, taskID, canvasstore.DelegatedStatusDone, truncateFirstLine(summary, 2000), "", 0)
		emitDelegateUpdated(bid, parentSID, updated)
		_ = controlContinuation().OnDelegatedTaskFinished(bctx, bid, parentSID, taskID)
		_ = wtPath
	}(delegate.ID, child.ID, parentID, boardID, worktreePath)
	return &delegate, nil
}

// GetDelegatedTask fetches one delegated task.
func GetDelegatedTask(boardID, taskID string) (canvasstore.DelegatedTask, error) {
	task, err := canvasstore.GetDelegatedTask(background(), strings.TrimSpace(taskID))
	if err != nil {
		return canvasstore.DelegatedTask{}, err
	}
	if strings.TrimSpace(boardID) != "" && strings.TrimSpace(task.BoardID) != strings.TrimSpace(boardID) {
		return canvasstore.DelegatedTask{}, fmt.Errorf("fabrik: delegated task %s does not belong to board %s", strings.TrimSpace(taskID), strings.TrimSpace(boardID))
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
		return canvasstore.DelegatedTask{}, fmt.Errorf("fabrik: delegated task %s does not belong to board %s", taskID, strings.TrimSpace(boardID))
	}
	_ = interruptTurn(task.ChildSessionID)
	updated, err := canvasstore.UpdateDelegatedTask(ctx, taskID, canvasstore.DelegatedStatusCancelled, task.Summary, task.ErrorText, task.DeliveredGeneration)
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
