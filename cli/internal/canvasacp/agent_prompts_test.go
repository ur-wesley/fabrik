package canvasacp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

// characterizationAgents is the union of the agentTurnDirective switch cases
// and the buildOpenCodePrompt suffix switch cases, plus the ""/"agent"
// aliases and one unknown name for the default branch.
var characterizationAgents = []string{
	"", "general", "agent",
	"canvas", "discuss", "architect", "dispatch",
	"build", "orchestrator", "queue-build", "queue-verify",
	"unknown-agent",
}

// goldenAgentDirective records the exact agentTurnDirective output per agent
// name. The Chat, Discuss and Plan roles carry the rewritten conversational
// framing from the chat-first gap report; the queue agents keep their
// specialized headless prompts.
var goldenAgentDirective = map[string]string{
	"":        "Be the Chat partner: handle the user's request directly in this thread — answer, inspect, or implement as asked and permitted — and leave Canvas board state untouched unless the user asks.",
	"general": "Be the Chat partner: handle the user's request directly in this thread — answer, inspect, or implement as asked and permitted — and leave Canvas board state untouched unless the user asks.",
	"agent":   "Be the Chat partner: handle the user's request directly in this thread — answer, inspect, or implement as asked and permitted — and leave Canvas board state untouched unless the user asks.",
	"canvas":  "Be the Canvas orchestrator: shape the board and delegate board work; never edit code. If the user asks for code changes, call session_switch_agent with agent general and continue_prompt set to the request, announce it in one line, and continue.",
	"discuss": "Be the Discuss partner: think the question through with the user in this thread and never edit code. If the user asks for code changes, call session_switch_agent with agent general and continue_prompt set to the request, announce it in one line, and continue.",
	"architect": "Be the Plan agent: return an ordered Markdown plan in the reply and never edit code. " +
		"If the user asks for code changes, call session_switch_agent with agent general and " +
		"continue_prompt set to the request, announce it in one line, and continue.",
	"dispatch":      "Be the Dispatch agent: promote tasks and manage the build queue; never edit code. If the user asks for code changes, call session_switch_agent with agent general and continue_prompt set to the request, announce it in one line, and continue.",
	"build":         "Be the Build agent: implement approved work directly with TDD and minimal diffs.",
	"orchestrator":  "Be the Orchestrator: coordinate enabled subagents and never edit code directly.",
	"queue-build":   "Be the Queue Build agent: implement the compiled execution context in the linked repo.",
	"queue-verify":  "Be the Queue Verify agent: run test/lint/build gates and report evidence without editing files.",
	"unknown-agent": "Follow your active primary agent instructions for this turn.",
}

// isCoordinatorRole reports whether the resolved role keeps the build
// orchestration prompt and the delegation contract on every turn.
func isCoordinatorRole(resolved string) bool {
	switch resolved {
	case "orchestrator", "build", "queue-build":
		return true
	default:
		return false
	}
}

// TestAgentPromptFirstTurnShape locks the intended first-turn frame: the user
// message comes last, agent instructions lead it, and board/delegation blocks
// appear only where the role or the session needs them.
func TestAgentPromptFirstTurnShape(t *testing.T) {
	for _, agent := range characterizationAgents {
		h := SessionHandle{BoardID: "board-1", Model: "m", Agent: agent}
		p := buildOpenCodePrompt(h, "MSG")
		resolved := resolveOpenCodeAgent(agent, "")

		require.True(t, strings.HasSuffix(p, "MSG"), agent)
		require.Equal(t, 1, strings.Count(p, "MSG"), agent)
		if suffix := agentPromptSuffix(resolved); suffix != "" {
			require.Contains(t, p, suffix, agent)
		}
		require.Equal(t, boardContextWanted(h, resolved), strings.Contains(p, `Board "board-1".`), agent)
		require.Equal(t, isCoordinatorRole(resolved), strings.Contains(p, "## Delegation rules"), agent)
		// Storage ids and scope refs never leak as prompt scaffolding.
		require.NotContains(t, p, "Scope thought refs", agent)
	}
	// Case and padding normalize to the same role.
	require.Equal(t, goldenAgentDirective["general"], agentTurnDirective("  General "))
	require.Equal(t, goldenAgentDirective["build"], agentTurnDirective("BUILD"))
}

// TestAgentPromptDirectives pins the exact turn reminder for every role.
func TestAgentPromptDirectives(t *testing.T) {
	for _, agent := range characterizationAgents {
		require.Equal(t, goldenAgentDirective[agent], agentTurnDirective(agent), "directive %q", agent)
	}
}

// TestChatPromptHasNoBoardOrDelegationBoilerplate covers the regression scenario:
// a plain question must not carry a board reference, card instructions, or the
// delegation contract.
func TestChatPromptHasNoBoardOrDelegationBoilerplate(t *testing.T) {
	h := SessionHandle{BoardID: "board-1", Model: "m", Agent: "general"}
	p := buildOpenCodePrompt(h, "What is a mutex?")

	for _, banned := range []string{
		`Board "board-1".`,
		"Scope thought refs",
		"canvas_state", "canvas_patch", "canvas_decide",
		"## Delegation rules", "subagent_run", "subagent_targets",
	} {
		require.NotContains(t, p, banned)
	}
	require.Contains(t, p, "Follow your Chat agent instructions")
	require.Contains(t, p, "What is a mutex?")
	// The unscoped Chat frame stays small enough to leave the request visible.
	require.Less(t, len(p), 900, "unscoped chat prompt grew back into boilerplate")
}

// TestScopedPromptCarriesBoardButNoScopeRefs keeps explicit scoped work
// working without leaking the raw storage-id list.
func TestScopedPromptCarriesBoardButNoScopeRefs(t *testing.T) {
	h := SessionHandle{
		BoardID:      "board-7",
		Model:        "m",
		Agent:        "general",
		Scope:        []string{"ct-1"},
		ScopeContext: "- ct-1 [idea] \"Offline queue\": sync notes",
	}
	p := buildOpenCodePrompt(h, "refine this")
	require.Contains(t, p, `Board "board-7".`)
	// The scope block keeps a neutral heading: the same block carries Home
	// context and skills, so it must not read as canvas work.
	require.Contains(t, p, "Thread context (reference only):")
	require.Contains(t, p, "Offline queue")
	require.NotContains(t, p, "Scope thought refs")
	require.True(t, strings.HasSuffix(p, "refine this"))
}

// TestUnscopedHostContextDoesNotAddBoard keeps a scratch/primer session free of
// a board id: host context without a pinned scope is not a board thread.
func TestUnscopedHostContextDoesNotAddBoard(t *testing.T) {
	h := SessionHandle{
		BoardID:      "board-9",
		Model:        "m",
		Agent:        "general",
		ScopeContext: "Home context: this is a scratch thread.",
	}
	p := buildOpenCodePrompt(h, "hi")
	require.NotContains(t, p, `Board "board-9".`)
	require.Contains(t, p, "Home context: this is a scratch thread.")
}

func TestBuildAcceptsThreadPlanWithoutCanvasOrTicket(t *testing.T) {
	p := buildOpenCodePrompt(SessionHandle{BoardID: "board-9", Agent: "build"}, "Implement the plan above")
	require.Contains(t, p, "approved chat plan")
	require.NotContains(t, p, "compiled execution context")
	require.NotContains(t, p, `Board "board-9".`)
	template := tmpl.MustRead("agents/build.md")
	require.Contains(t, template, "approved chat plan")
	require.Contains(t, template, "only when requested or required by repository rules")
}

// TestCanvasRolesKeepBoardID keeps explicit Canvas workflows working: the
// board-owning roles keep the board id unscoped, any pinned scope keeps it for
// every role, and unscoped Discuss/Plan threads stay board-free.
func TestCanvasRolesKeepBoardID(t *testing.T) {
	for _, agent := range []string{"canvas", "dispatch"} {
		p := buildOpenCodePrompt(SessionHandle{BoardID: "board-3", Model: "m", Agent: agent}, "hi")
		require.Contains(t, p, `Board "board-3".`, agent)
	}
	for _, agent := range []string{"discuss", "architect"} {
		p := buildOpenCodePrompt(SessionHandle{BoardID: "board-3", Model: "m", Agent: agent}, "hi")
		require.NotContains(t, p, `Board "board-3".`, agent)
	}
	for _, agent := range []string{"general", "discuss", "architect"} {
		p := buildOpenCodePrompt(SessionHandle{
			BoardID: "board-3", Model: "m", Agent: agent, Scope: []string{"ct-1"},
		}, "hi")
		require.Contains(t, p, `Board "board-3".`, agent)
	}
}

// TestReadOnlyKeepsRoleAndStatesGuard proves access no longer rewrites the role
// and that the real read-only limit is stated in the prompt instead.
func TestReadOnlyKeepsRoleAndStatesGuard(t *testing.T) {
	for _, agent := range []string{"general", "build", "orchestrator", "queue-build"} {
		require.NotEqual(t, "discuss", resolveOpenCodeAgent(agent, "read-only"), agent)
	}
	h := SessionHandle{
		BoardID: "b", Model: "m", Agent: "build", AccessMode: "read-only",
		HasAllowedSubagents: true,
	}
	p := buildOpenCodePrompt(h, "implement it")
	require.Contains(t, p, "Access is read-only for this session")
	require.Contains(t, p, "Follow your Build agent instructions")
	require.NotContains(t, p, "Follow your Discuss")

	resumed := buildResumePrompt(h, "next step", true)
	require.Contains(t, resumed, "Access is read-only for this session")
	require.Contains(t, resumed, "Be the Build agent:")
	require.True(t, strings.HasSuffix(resumed, "next step"))
}

// TestPlainResumePromptIsJustTheUserMessage removes the repeated delegation
// boilerplate the gap report measured on follow-ups.
func TestPlainResumePromptIsJustTheUserMessage(t *testing.T) {
	h := SessionHandle{BoardID: "b", Model: "m", Agent: "general"}
	require.Equal(t, "next", buildResumePrompt(h, "next"))
}

// TestResumePromptKeepsExplicitSubagentTargets preserves targeting settings:
// a session with configured subagent models still routes them correctly.
func TestResumePromptKeepsExplicitSubagentTargets(t *testing.T) {
	h := SessionHandle{
		BoardID: "b", Model: "m", Agent: "general", Provider: ProviderOpenCode,
		SubagentModels: map[string]string{"builder": "cursor:composer-1"},
	}
	p := buildResumePrompt(h, "next")
	require.Contains(t, p, "## Delegation rules")
	require.Contains(t, p, "builder=cursor:composer-1")
	require.NotContains(t, p, `Board "b".`)
	require.True(t, strings.HasSuffix(p, "next"))

	pool := h
	pool.NativeSubagentsBlocked = true
	pool.SubagentModels = nil
	pp := buildResumePrompt(pool, "next")
	require.Contains(t, pp, "native subagent tools are disabled in this session")
	require.Equal(t, 1, strings.Count(pp, "## Delegation rules"))
}

// TestCanvasTemplatesStayChatFirst guards the primary agent bodies that ship
// with the runtime: neutral Chat, Markdown Plan, conversational Discuss, and
// inline Mermaid/widget visuals without board-first framing.
func TestCanvasTemplatesStayChatFirst(t *testing.T) {
	for _, role := range []string{"general", "discuss", "architect"} {
		prompt := buildOpenCodePrompt(SessionHandle{Agent: role, BoardID: "board-1"}, "Track steps 1 and 2")
		require.Contains(t, prompt, "Fabrik issues", role)
		require.NotContains(t, prompt, "publish or track", role)
		body := tmpl.MustRead("agents/canvas-" + role + ".md")
		require.Contains(t, body, "Fabrik issues", role)
		require.NotContains(t, body, "publish or track", role)
	}
	chat := tmpl.MustRead("agents/canvas-general.md")
	require.Contains(t, chat, "Address the user's current request in this thread")
	require.Contains(t, chat, "fabrik_search")
	require.Contains(t, chat, "fabrik_call")
	require.Contains(t, chat, "chat_render_html")
	require.Contains(t, chat, "mermaid")
	require.NotContains(t, chat, "fabrik-widget")
	require.NotContains(t, chat, "Board \"")
	require.NotContains(t, chat, "create/update Canvas board cards")

	plan := tmpl.MustRead("agents/canvas-architect.md")
	require.Contains(t, plan, "Markdown plan")
	require.Contains(t, plan, "only when the user explicitly asks")
	require.NotContains(t, plan, "Ground every turn")

	discuss := tmpl.MustRead("agents/canvas-discuss.md")
	require.Contains(t, discuss, "conversational")
	require.Contains(t, discuss, "unless the user asks")
	require.NotContains(t, discuss, "Ground every turn in board state")
}

// TestAgentSuffixesIncludeVisualsDirective: every agent that talks to the user
// learns the display tool from its first-turn suffix, not from a subagent.
func TestAgentSuffixesIncludeVisualsDirective(t *testing.T) {
	for _, agent := range []string{
		"general", "canvas", "discuss", "architect", "dispatch", "build",
		openCodeAgentTurnAgent,
	} {
		suffix := agentPromptSuffix(agent)
		require.Contains(t, suffix, "chat_render_html", agent)
		require.Contains(t, suffix, "mermaid", agent)
		require.NotContains(t, suffix, "visualize", agent)
	}
}

// TestAgentPromptSpecsCoverAllAgents guards the prompt table: every primary
// chat agent constant in canvasstore must have an entry in agentPromptSpecs,
// and the ""/"agent" aliases must resolve to the general entry.
func TestAgentPromptSpecsCoverAllAgents(t *testing.T) {
	for _, agent := range []string{
		canvasstore.CanvasAgentGeneral,
		canvasstore.CanvasAgentCanvas,
		canvasstore.CanvasAgentDiscuss,
		canvasstore.CanvasAgentArchitect,
		canvasstore.CanvasAgentDispatch,
		canvasstore.CanvasAgentBuild,
	} {
		_, ok := agentPromptSpecs[agent]
		require.True(t, ok, "agent %q must have an entry in agentPromptSpecs", agent)
	}
	for _, alias := range []string{"", "agent"} {
		target, ok := agentPromptAliases[alias]
		require.True(t, ok, "alias %q must be an explicit entry in agentPromptAliases", alias)
		_, ok = agentPromptSpecs[target]
		require.True(t, ok, "alias %q must resolve to an agentPromptSpecs entry", alias)
	}
	// Unknown names keep the old table behaviour: default directive, no suffix
	// from the table itself. The builder still resolves them to Chat.
	require.Equal(t, defaultAgentDirective, agentTurnDirective("unknown-agent"))
	require.Empty(t, agentPromptSuffix("unknown-agent"))
}
