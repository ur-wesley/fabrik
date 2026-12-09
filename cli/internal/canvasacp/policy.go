package canvasacp

import (
	"fmt"
	"strings"
)

// ToolPolicy is an agent execution tier: the privilege ceiling a chat agent
// runs under, enforced uniformly across every provider backend.
type ToolPolicy string

const (
	// ToolPolicyNonCode reads the repo and Fabrik MCP; no file edits or shell.
	ToolPolicyNonCode ToolPolicy = "non_code"
	// ToolPolicyVerifyOnly reads and runs test/lint/build gates; no file edits.
	ToolPolicyVerifyOnly ToolPolicy = "verify_only"
	// ToolPolicyCodeEdit edits files and runs shell per the session AccessMode.
	ToolPolicyCodeEdit ToolPolicy = "code_edit"
	// ToolPolicyOrchestrator reads and delegates to allowed subagents; no
	// direct file edits.
	ToolPolicyOrchestrator ToolPolicy = "orchestrator"
)

// ToolPolicyForAgent maps a chat agent name to its execution tier. Unknown,
// empty and non-code planner agents all land on NonCode (fail-closed).
// The default general agent is full-capability (CodeEdit) alongside the
// build executors; its shell/edit ceiling still follows the session AccessMode.
func ToolPolicyForAgent(agent string) ToolPolicy {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "queue-verify", "tester", "verify":
		return ToolPolicyVerifyOnly
	case "", "general", "agent", "build", "queue-build", "builder":
		return ToolPolicyCodeEdit
	case "orchestrator":
		return ToolPolicyOrchestrator
	default:
		return ToolPolicyNonCode
	}
}

// DispatchModeLimit action groups. CheckDispatchAllowed matches a requested
// action against the write/worktree/ship/promote/verify groups below.
const (
	dispatchActionEnqueueSubtree = "enqueue_subtree"
	dispatchActionStart          = "start"
	dispatchActionBuild          = "build"
	dispatchActionWorktree       = "worktree"
	dispatchActionShip           = "ship"
	dispatchActionPromote        = "promote"
	dispatchActionVerify         = "verify"
)

// CheckDispatchAllowed enforces the privilege ceiling for a host dispatch
// request (E4, E5). accessMode is the session's committed access mode, agent
// the session's agent, requestedAction the hostipc action or subagent name,
// and hasRepo false marks a Home/Scratch board with no repo_path.
//
//   - read-only denies write builds (enqueue_subtree, start, build), write
//     subagents (builder, build, tester), worktree mutations, and git ship.
//   - hasRepo == false denies worktree, ship, promote, and repo verify with
//     guidance to link a repository first.
func CheckDispatchAllowed(accessMode, agent, requestedAction string, hasRepo bool) error {
	action := strings.ToLower(strings.TrimSpace(requestedAction))
	if !hasRepo && isNoRepoDeniedAction(action) {
		return fmt.Errorf(
			"fabrik: action %q needs a linked repository: link a repository to this project first",
			strings.TrimSpace(requestedAction))
	}
	if isReadOnlyMode(accessMode) && isWriteAction(action) {
		return fmt.Errorf(
			"fabrik: action %q is denied in read-only mode (agent %q)",
			strings.TrimSpace(requestedAction), strings.TrimSpace(agent))
	}
	return nil
}

// isReadOnlyMode reports whether accessMode is the read-only ceiling.
func isReadOnlyMode(accessMode string) bool {
	am := strings.ToLower(strings.TrimSpace(accessMode))
	return am == "read-only" || am == "readonly"
}

// isWriteAction reports whether action mutates code, worktrees, or git state.
func isWriteAction(action string) bool {
	switch action {
	case dispatchActionEnqueueSubtree, dispatchActionStart, dispatchActionBuild,
		"builder", "tester",
		dispatchActionWorktree, "worktree_create", "worktree_remove", "thread_worktree",
		dispatchActionShip, "git_ship", "push", "pr", "merge_worktree",
		dispatchActionPromote, "canvas_promote", "materialize":
		return true
	default:
		return false
	}
}

// isNoRepoDeniedAction reports whether action needs a linked repository.
func isNoRepoDeniedAction(action string) bool {
	switch action {
	case dispatchActionWorktree, "worktree_create", "worktree_remove", "thread_worktree",
		dispatchActionShip, "git_ship", "push", "pr", "merge_worktree",
		dispatchActionPromote, "canvas_promote", "materialize",
		dispatchActionVerify, "repo_verify":
		return true
	default:
		return false
	}
}
