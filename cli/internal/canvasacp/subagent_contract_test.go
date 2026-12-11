package canvasacp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// promptForProvider builds the prompt text the adapter of `provider` sends for
// one turn: the real builder each adapter uses, first and resumed turn.
func promptForProvider(provider string, h SessionHandle, userMsg string, resumed bool) string {
	if resumed {
		h.ProviderSessionID = "psid-resume-1"
	}
	switch provider {
	case "opencode":
		if resumed {
			return buildResumePrompt(h, userMsg)
		}
		return buildOpenCodePrompt(h, userMsg)
	case "claude":
		return buildClaudePrompt(h, userMsg)
	case "cursor":
		return buildCursorPrompt(h, userMsg)
	case "antigravity":
		for _, arg := range antigravityRunArgsWithOptions(h, AdapterOptions{}, userMsg, "/tmp/runtime") {
			if rest, ok := strings.CutPrefix(arg, "--print="); ok {
				return rest
			}
		}
		return ""
	case "acp":
		return acpPromptText(h, userMsg, resumed)
	default:
		return ""
	}
}

// TestDelegationContractEveryProviderAndTurn guards the single subagent
// contract: every provider, every turn, every agent carries it.
func TestDelegationContractEveryProviderAndTurn(t *testing.T) {
	providers := []string{"opencode", "claude", "cursor", "antigravity", "acp"}
	turns := map[string]bool{"first": false, "resumed": true}
	for _, provider := range providers {
		for turnName, resumed := range turns {
			for _, agent := range []string{"build", "orchestrator", "general"} {
				h := SessionHandle{
					ID:                  "s-" + provider,
					Provider:            Provider(provider),
					BoardID:             "board-1",
					Model:               "m",
					Agent:               agent,
					AccessMode:          "full",
					AllowedSubagents:    []string{"explore", "builder"},
					HasAllowedSubagents: true,
					MaxRetries:          2,
				}
				p := promptForProvider(provider, h, "do the work", resumed)
				require.NotEmpty(t, p, "%s/%s", provider, turnName)
				assert.Contains(t, p, "## Delegation rules", "%s/%s/%s", provider, turnName, agent)
				assert.Contains(t, p, "subagent_run", "%s/%s/%s", provider, turnName, agent)
				assert.Contains(t, p, "subagent_targets", "%s/%s/%s", provider, turnName, agent)
				assert.Equal(t, 1, strings.Count(p, "## Delegation rules"),
					"%s/%s/%s: contract must not be duplicated", provider, turnName, agent)
				assert.Contains(t, p, "do the work", "%s/%s/%s", provider, turnName, agent)
				if agent == "build" || agent == "orchestrator" {
					assert.Contains(t, p, "Active Build Orchestration", "%s/%s/%s", provider, turnName, agent)
				}
			}
		}
	}
}

// TestDelegationContractExecutionModeFollowsHandle keeps the build entry rules
// honest: only headless queue jobs are pre-approved.
func TestDelegationContractExecutionModeFollowsHandle(t *testing.T) {
	interactive := SessionHandle{
		ID: "s1", Provider: ProviderOpenCode, BoardID: "b", Model: "m", Agent: "build",
		HasAllowedSubagents: true,
	}
	p := buildOpenCodePrompt(interactive, "go")
	assert.Contains(t, p, "- Execution Mode: Interactive chat")
	assert.NotContains(t, p, "pre-approved")

	resumed := buildResumePrompt(interactive, "go")
	assert.Contains(t, resumed, "- Execution Mode: Interactive chat")
	assert.NotContains(t, resumed, "pre-approved")

	headless := interactive
	headless.Headless = true
	hp := buildResumePrompt(headless, "go")
	assert.Contains(t, hp, "pre-approved")
	assert.NotContains(t, hp, "Interactive chat")
}

// TestDelegationContractSkippedWithoutFabrikMCP keeps the contract off sessions
// that disabled the built-in Fabrik MCP.
func TestDelegationContractSkippedWithoutFabrikMCP(t *testing.T) {
	h := SessionHandle{
		ID: "s1", Provider: ProviderOpenCode, BoardID: "b", Model: "m", Agent: "general",
		MCPOverrides: map[string]bool{"fabrik": false},
	}
	for _, p := range []string{buildOpenCodePrompt(h, "hi"), buildResumePrompt(h, "hi")} {
		assert.NotContains(t, p, "## Delegation rules")
		assert.NotContains(t, p, "subagent_targets")
	}

	// Third-party overrides leave the contract in place.
	h.MCPOverrides = map[string]bool{"playwright": false}
	assert.Contains(t, buildOpenCodePrompt(h, "hi"), "## Delegation rules")
}

// TestSessionToolsDirectiveNamesFabrikCarveOut makes the disabled-MCP line
// state that subagent_run stays available.
func TestSessionToolsDirectiveNamesFabrikCarveOut(t *testing.T) {
	var sb strings.Builder
	appendSessionToolsDirective(&sb, SessionHandle{MCPOverrides: map[string]bool{"playwright": false}})
	out := sb.String()
	assert.Contains(t, out, "Disabled MCP servers for this session (do not invoke): playwright.")
	assert.Contains(t, out, "subagent_run for cross-provider subagents")
	assert.NotContains(t, out, "third-party")
}

// TestDelegationRulesNoConfirmation guards Task 7 (F6): the delegation
// contract must not tell the agent to stop and confirm. Case-insensitive and
// covers confirm / ask-the-user stems so reworded stops still fail.
func TestDelegationRulesNoConfirmation(t *testing.T) {
	lowered := strings.ToLower(delegationRulesBlock)
	assert.NotContains(t, lowered, "confirm")
	assert.NotContains(t, lowered, "confirmation")
	assert.NotContains(t, lowered, "ask the user")
}

// TestNonCodeDirectivesSwitchClause guards Task 7 (F6): non-code runtime
// prompts must switch via session_switch_agent instead of refusing code work.
func TestNonCodeDirectivesSwitchClause(t *testing.T) {
	for _, agent := range []string{"canvas", "discuss", "architect", "dispatch"} {
		d := agentTurnDirective(agent)
		assert.Contains(t, d, "session_switch_agent", agent)
		assert.Contains(t, d, "continue_prompt", agent)
		p := buildOpenCodePrompt(SessionHandle{BoardID: "b", Model: "m", Agent: agent}, "hi")
		assert.Contains(t, p, "session_switch_agent", agent)
		assert.NotContains(t, strings.ToLower(p), "ask the user once", agent)
	}
	// Orchestrator stays a headless coordinator: no switch clause, no stop.
	od := agentTurnDirective("orchestrator")
	assert.NotContains(t, strings.ToLower(od), "ask the user once")
	op := buildOpenCodePrompt(SessionHandle{BoardID: "b", Model: "m", Agent: "orchestrator"}, "hi")
	assert.NotContains(t, strings.ToLower(op), "ask the user once")
}

// TestACPPromptWrapsUserText covers the generic ACP adapter: the raw user text
// is wrapped exactly like OpenCode's first and resumed turns.
func TestACPPromptWrapsUserText(t *testing.T) {
	h := SessionHandle{
		ID: "acp-1", Provider: ProviderACP, BoardID: "b", Model: "default",
		Agent: "build", AccessMode: "full",
		AllowedSubagents:    []string{"explore", "researcher"},
		HasAllowedSubagents: true,
		DisabledSkills:      []string{"jev-loop"},
		SubagentModels:      map[string]string{"researcher": "cursor:composer-1"},
	}
	first := acpPromptText(h, "hello acp", false)
	assert.Contains(t, first, "Session tool constraints:")
	assert.Contains(t, first, "## Delegation rules")
	assert.Contains(t, first, "Follow your Build agent instructions")
	assert.Contains(t, first, "researcher=cursor:composer-1")
	assert.Contains(t, first, "hello acp")

	resumed := acpPromptText(h, "hello acp", true)
	assert.Contains(t, resumed, "Be the Build agent:")
	assert.Contains(t, resumed, "## Delegation rules")
	assert.Contains(t, resumed, "researcher=cursor:composer-1")
	assert.Equal(t, 1, strings.Count(resumed, "## Delegation rules"))
	assert.True(t, strings.HasSuffix(resumed, "hello acp"))
}
