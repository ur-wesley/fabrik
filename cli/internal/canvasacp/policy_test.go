package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestToolPolicyForAgent(t *testing.T) {
	for _, agent := range []string{"general", "", "agent", "build", "queue-build", "builder"} {
		assert.Equal(t, ToolPolicyCodeEdit, ToolPolicyForAgent(agent), "agent %q", agent)
	}
	for _, agent := range []string{"canvas", "discuss", "architect", "dispatch", "plan", "explore", "unknown-agent"} {
		assert.Equal(t, ToolPolicyNonCode, ToolPolicyForAgent(agent), "agent %q", agent)
	}
	for _, agent := range []string{"queue-verify", "tester", "verify"} {
		assert.Equal(t, ToolPolicyVerifyOnly, ToolPolicyForAgent(agent), "agent %q", agent)
	}
	assert.Equal(t, ToolPolicyOrchestrator, ToolPolicyForAgent("orchestrator"))
	assert.Equal(t, ToolPolicyNonCode, ToolPolicyForAgent("CANVAS"),
		"matching is case-insensitive")
}

func TestCheckDispatchAllowedReadOnly(t *testing.T) {
	for _, action := range []string{
		"enqueue_subtree", "start", "build",
		"builder", "tester",
		"worktree", "worktree_create", "thread_worktree",
		"ship", "git_ship", "push", "pr",
		"promote", "canvas_promote",
	} {
		assert.Error(t, CheckDispatchAllowed("read-only", "dispatch", action, true), "action %q", action)
		assert.Error(t, CheckDispatchAllowed("readonly", "dispatch", action, true), "action %q", action)
	}
	for _, action := range []string{"status", "list", "thread_read"} {
		assert.NoError(t, CheckDispatchAllowed("read-only", "dispatch", action, true), "action %q", action)
	}
	assert.NoError(t, CheckDispatchAllowed("full", "build", "start", true))
	assert.NoError(t, CheckDispatchAllowed("ask", "dispatch", "enqueue_subtree", true))
}

func TestCheckDispatchAllowedNoRepo(t *testing.T) {
	for _, action := range []string{
		"worktree", "worktree_create", "thread_worktree",
		"ship", "git_ship", "push", "pr", "merge_worktree",
		"promote", "canvas_promote", "materialize",
		"verify", "repo_verify",
	} {
		err := CheckDispatchAllowed("full", "dispatch", action, false)
		assert.Error(t, err, "action %q", action)
		assert.Contains(t, err.Error(), "link a repository")
	}
	assert.NoError(t, CheckDispatchAllowed("full", "dispatch", "start", false),
		"code dispatch without a repo is a scheduler concern, not a repo one")
	assert.NoError(t, CheckDispatchAllowed("full", "general", "status", false))
}
