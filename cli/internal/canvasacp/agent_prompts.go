package canvasacp

import "strings"

// defaultAgentDirective is the fallback turn reminder for agent names without
// a table entry.
const defaultAgentDirective = "Follow your active primary agent instructions for this turn."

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
// one-line resumed-turn reminder, Suffix the first-turn prompt trailer
// (including its leading blank line). Either may be empty: an empty
// Directive falls back to defaultAgentDirective, an empty Suffix appends
// nothing, matching the old switches which covered different agent sets.
//
//nolint:gochecknoglobals // prompt table is intentionally package-level and read-only.
var agentPromptSpecs = map[string]struct{ Directive, Suffix string }{
	"general": {
		Directive: "Be the full-capability general partner: handle chat, board cards, planning, " +
			"code edits, commands, and subagent delegation directly per Access Mode.",
		Suffix: "\n\nFollow your General agent instructions: handle what the user asks directly in this turn — " +
			"answer questions, inspect or edit code and run commands (per Access Mode), create/update Canvas board cards " +
			"(canvas_state, canvas_patch, canvas_decide), manage issues/memory/graph, use host controls (canvas_queue, " +
			"thread_worktree, thread_delegate, git_ship), or delegate to Canvas/Build subagents when helpful. " +
			"Do not hand off to another agent just to perform work you can do directly.",
	},
	"canvas": {
		Directive: "Be the Canvas orchestrator: shape the board and delegate board work; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "\n\nFollow your canvas agent instructions: read board state directly when simple, " +
			"delegate planning/tasks/graph mutations/queueing/visualization (including interactive MCP Apps via " +
			"mcp_discover/mcp_list_tools/mcp_call_tool) to canvas-planner, canvas-tasks, canvas-writer, " +
			"canvas-context, canvas-queue, or visualize (or canvas-fabrik), and emit confirm cards only for " +
			"gated operations.",
	},
	"discuss": {
		Directive: "Be the Discuss partner: explore trade-offs, record decisions, and never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "\n\nFollow your Canvas Discuss instructions: explore this tangent in isolation, " +
			"read/update the Canvas board (canvas_state, canvas_patch, canvas_think, canvas_decide, or delegate " +
			"to canvas-writer/canvas-planner/canvas-context/canvas-tasks/canvas-fabrik/visualize), and distill " +
			"a roll-up Outcome summary without editing code. If the user asks for code changes, call " +
			"session_switch_agent with agent general and continue_prompt set to the request, announce it in " +
			"one line, and continue.",
	},
	"architect": {
		Directive: "Be the Architect: produce spec, constraint, and task cards; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "\n\nFollow your Canvas Architect instructions: synthesize Blueprint spec, constraint, " +
			"and task cards with verified project file_refs on the Canvas board without editing code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
	},
	"dispatch": {
		Directive: "Be the Dispatch agent: promote tasks and manage the build queue; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.",
		Suffix: "\n\nFollow your Canvas Dispatch instructions: materialize task cards into Fabrik issues " +
			"(canvas_promote / canvas-tasks), compile handoff packets (canvas_handoff), and enqueue sequential " +
			"build jobs (canvas_queue) without editing code. If the user asks for code changes, call " +
			"session_switch_agent with agent general and continue_prompt set to the request, announce it in " +
			"one line, and continue.",
	},
	"build": {
		Directive: "Be the Build agent: implement approved work directly with TDD and minimal diffs.",
		Suffix: "\n\nFollow your Build agent instructions: implement the compiled execution context " +
			"directly with TDD and minimal diffs, using only enabled scouting subagents when needed.",
	},
	"orchestrator": {
		Directive: "Be the Orchestrator: coordinate enabled subagents and never edit code directly.",
		Suffix: "\n\nFollow your Orchestrator instructions: treat this headless Build Queue packet as " +
			"pre-approved, coordinate only the enabled subagents below, enforce single-writer invariants and " +
			"independent verification, and never edit or commit directly.",
	},
	"queue-build": {
		Directive: "Be the Queue Build agent: implement the compiled execution context in the linked repo.",
		Suffix: "\n\nFollow your Canvas Queue Build instructions: implement the compiled execution " +
			"context directly in the linked repository.",
	},
	"queue-verify": {
		Directive: "Be the Queue Verify agent: run test/lint/build gates and report evidence without editing files.",
		Suffix: "\n\nFollow your Canvas Queue Verify instructions: run test/lint/build gates and " +
			"report evidence without editing files.",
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
