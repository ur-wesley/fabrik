package canvasacp

import "strings"

// defaultAgentDirective is the fallback turn reminder for agent names without
// a table entry.
const defaultAgentDirective = "Follow your active primary agent instructions for this turn."

// visualsDirective teaches every user-facing agent the display tool. It is a
// direct MCP tool on every turn policy, so no subagent and no slash command is
// involved: the agent draws the page itself.
const visualsDirective = "Visuals: when an answer compares numbers, shows a trend or structure, " +
	"or the user asks for a chart, diagram, dashboard, table or mockup, call chat_render_html " +
	"yourself with a self-contained page (theme variables, no outer card, fixed chart heights). " +
	"Use a fenced mermaid block only for small flow/structure diagrams. " +
	"Never describe a visual instead of drawing it, never write it to a file to show it, " +
	"never start a server, and do not restate the rendered page."

// agentPromptAliases maps non-canonical agent names to their canonical
// agentPromptSpecs key. It preserves the old switch behaviour where "",
// "general" and "agent" shared one directive and one suffix.

//nolint:gochecknoglobals // alias table is intentionally package-level and read-only.
var agentPromptAliases = map[string]string{
	"":      "general",
	"agent": "general",
}

// agentPromptSpecs is the single per-agent prompt table behind
// agentTurnDirective and the buildOpenCodePrompt suffix. Directive is the
// one-line resumed-turn reminder, Suffix the first-turn instruction block
// placed before the user message. Either may be empty: an empty Directive
// falls back to defaultAgentDirective, an empty Suffix appends nothing.
//
//nolint:gochecknoglobals // prompt table is intentionally package-level and read-only.
var agentPromptSpecs = map[string]struct{ Directive, Suffix string }{
	"general": {
		Directive: "Be the Chat partner: handle the user's request directly in this thread — answer, " +
			"inspect, or implement as asked and permitted — and leave Canvas board state untouched unless the user asks.",
		Suffix: "Follow your Chat agent instructions: address the user's current request in this thread with " +
			"only the context and tools it requires. Treat linked cards and tickets as references. Keep plans " +
			"in the reply. Use Fabrik issues for requested project tracking when permitted. " +
			"Change Canvas only on an explicit board request." +
			" " + visualsDirective,
	},
	"canvas": {
		Directive: "Be the Canvas orchestrator: shape the board and delegate board work; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "Follow your canvas agent instructions: read board state directly when simple, " +
			"delegate planning/tasks/graph mutations/queueing to canvas-planner, canvas-tasks, canvas-writer, " +
			"canvas-context, canvas-queue (or canvas-fabrik), and emit confirm cards only for " +
			"gated operations. If the user asks for code changes, call session_switch_agent with agent general " +
			"and continue_prompt set to the request, announce it in one line, and continue." +
			" " + visualsDirective,
	},
	"discuss": {
		Directive: "Be the Discuss partner: think the question through with the user in this thread and never " +
			"edit code. If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "Follow your Discuss instructions: explore options, trade-offs and a recommendation " +
			"conversationally for the user's question. Use Fabrik issues for requested project tracking when permitted. " +
			"Change Canvas only on an explicit board request. If the user asks for code changes, call " +
			"session_switch_agent with agent general and continue_prompt set to the request, announce it in " +
			"one line, and continue." +
			" " + visualsDirective,
	},
	"architect": {
		Directive: "Be the Plan agent: return an ordered Markdown plan in the reply and never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "Follow your Plan agent instructions: answer with a concrete ordered Markdown plan in the " +
			"reply — steps, target files and verification — revising the same plan on later turns. " +
			"Use Fabrik issues for requested project tracking when permitted. Change Canvas only on an explicit board request. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue." +
			" " + visualsDirective,
	},
	"dispatch": {
		Directive: "Be the Dispatch agent: promote tasks and manage the build queue; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "Follow your Canvas Dispatch instructions: materialize task cards into Fabrik issues " +
			"(canvas_promote / canvas-tasks), compile handoff packets (canvas_handoff), and enqueue sequential " +
			"build jobs (canvas_queue) without editing code. If the user asks for code changes, call " +
			"session_switch_agent with agent general and continue_prompt set to the request, announce it in " +
			"one line, and continue." +
			" " + visualsDirective,
	},
	"build": {
		Directive: "Be the Build agent: implement approved work directly with TDD and minimal diffs.",
		Suffix: "Follow your Build agent instructions: implement the approved chat plan, direct request or supplied brief " +
			"with TDD and minimal diffs. Publish to Canvas only on explicit request. Use enabled scouting subagents when needed." +
			" " + visualsDirective,
	},
	"orchestrator": {
		Directive: "Be the Orchestrator: coordinate enabled subagents and never edit code directly.",
		Suffix: "Follow your Orchestrator instructions: treat this headless Build Queue packet as " +
			"pre-approved, coordinate only the enabled subagents below, enforce single-writer invariants and " +
			"independent verification, and never edit or commit directly.",
	},
	"queue-build": {
		Directive: "Be the Queue Build agent: implement the compiled execution context in the linked repo.",
		Suffix: "Follow your Canvas Queue Build instructions: implement the compiled execution " +
			"context directly in the linked repository.",
	},
	"queue-verify": {
		Directive: "Be the Queue Verify agent: run test/lint/build gates and report evidence without editing files.",
		Suffix: "Follow your Canvas Queue Verify instructions: run test/lint/build gates and " +
			"report evidence without editing files.",
	},
	// openCodeAgentTurnAgent is the provider primary agent of a TurnPolicyAgent
	// turn. Its entry is keyed by the provider agent id, not a chat role, so the
	// read-only restricted wording never frames an ordinary turn.
	openCodeAgentTurnAgent: {
		Directive: "Be the working partner: read the request with the thread history, answer directly or " +
			"request the one operation it needs through fabrik_search/fabrik_call, and stop when it is answered.",
		Suffix: "Follow your agent-turn instructions: interpret this message in the thread, answer it " +
			"directly or request the needed operation through fabrik_search/fabrik_call, and stop after the " +
			"requested scope. Native commands, edits, builds and delegation stay unavailable this turn." +
			" " + visualsDirective,
	},
}

// agentPromptKey normalizes an agent name to its canonical agentPromptSpecs
// key, following the ""/"agent" alias set. Unknown names pass through so
// lookups miss and callers fall back to the default text.
func agentPromptKey(agent string) string {
	key := strings.ToLower(strings.TrimSpace(agent))
	if canonical, ok := agentPromptAliases[key]; ok {
		return canonical
	}
	return key
}

// agentPromptSuffix returns the buildOpenCodePrompt first-turn trailer for an
// agent, or "" when the agent has no suffix (matching the old switch, which
// appended nothing for unknown names).
func agentPromptSuffix(agent string) string {
	return agentPromptSpecs[agentPromptKey(agent)].Suffix
}

// agentTurnDirective returns a one-line reminder of the active primary agent's
// job so a resumed provider session stops behaving like the previous agent.
func agentTurnDirective(agent string) string {
	if spec, ok := agentPromptSpecs[agentPromptKey(agent)]; ok && spec.Directive != "" {
		return spec.Directive
	}
	return defaultAgentDirective
}
