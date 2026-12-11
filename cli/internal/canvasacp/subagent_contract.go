package canvasacp

import (
	"strings"
)

// delegationRulesBlock is the provider-independent subagent contract: the one
// place that tells an agent how to reach a subagent it cannot spawn natively.
const delegationRulesBlock = "\n\n## Delegation rules\n" +
	"- Same-provider subagents: use your native subagent tool.\n" +
	"- Any other target (another provider, another model, or an external agent app such as \"vibe\"): " +
	"call Fabrik MCP `subagent_run` with `agent` and `target` (\"<instance>[:<model>]\", e.g. \"vibe\", " +
	"\"vibe:devstral-2\", \"opencode:opencode-go/deepseek-v4-flash\"). Call `subagent_targets` to list valid targets.\n" +
	"- When the user names a target, use exactly that target. If it fails, report the error to the user. " +
	"Never silently fall back to a different model or provider.\n" +
	"- An explicit user request for subagents, parallel agents or specific targets is the approval: " +
	"act on it immediately.\n" +
	"- If the user's request needs a different primary agent (e.g. code edits in a non-code agent), " +
	"call session_switch_agent with continue_prompt and announce the switch in one line. " +
	"Ask first only when it would raise access from read-only to write.\n"

// delegationRulesPoolBlock is the delegation contract while a cross-provider
// subagent pool is active (SessionHandle.NativeSubagentsBlocked): native
// subagent tools are disabled, so every delegation goes through Fabrik MCP
// subagent_run. It keeps the shared target/suggestion line and the Task 7
// approval/switch lines, and drops the same-provider native-tool line.
const delegationRulesPoolBlock = "\n\n## Delegation rules\n" +
	"- Delegation always goes through Fabrik MCP `subagent_run`; native subagent tools are disabled in this session.\n" +
	"- When the user asks for subagents, parallel agents, a second opinion or delegation without naming a target, " +
	"call `subagent_run` WITHOUT target: Fabrik routes it to the cross-provider pool. " +
	"Run independent subtasks as parallel `subagent_run` calls.\n" +
	"- If a user-named target fails, say so in one line and retry on one of the returned suggestions; never retry silently.\n" +
	"- Any other target (another provider, another model, or an external agent app such as \"vibe\"): " +
	"call Fabrik MCP `subagent_run` with `agent` and `target` (\"<instance>[:<model>]\", e.g. \"vibe\", " +
	"\"vibe:devstral-2\", \"opencode:opencode-go/deepseek-v4-flash\"). Call `subagent_targets` to list valid targets.\n" +
	"- An explicit user request for subagents, parallel agents or specific targets is the approval: " +
	"act on it immediately.\n" +
	"- If the user's request needs a different primary agent (e.g. code edits in a non-code agent), " +
	"call session_switch_agent with continue_prompt and announce the switch in one line. " +
	"Ask first only when it would raise access from read-only to write.\n"

// appendSubagentContract writes every subagent instruction a session prompt
// carries: the build orchestration allowlist for coordinator agents, the
// cross-provider note for chat agents, and the delegation rules for all of them
// while the built-in Fabrik MCP is available. While a cross-provider pool is
// active the pool-mode block replaces the same-provider block, since native
// subagent tools are disabled for the session.
func appendSubagentContract(sb *strings.Builder, h SessionHandle) {
	switch strings.ToLower(strings.TrimSpace(h.Agent)) {
	case "orchestrator", "build", "queue-build":
		appendBuildOrchestrationPrompt(sb, h)
	default:
		appendCrossProviderSubagentNote(sb, h)
	}
	if fabrikMCPDisabled(h) {
		return
	}
	if h.NativeSubagentsBlocked {
		sb.WriteString(delegationRulesPoolBlock)
		return
	}
	sb.WriteString(delegationRulesBlock)
}

// FabrikMCPDisabled reports whether this session turned the built-in Fabrik
// MCP off, which also disables its subagent_run bridge. Chat entry points
// outside canvasacp read it to decide whether native subagent tools may be
// blocked: without subagent_run there is no pool route, so they must stay on.
func FabrikMCPDisabled(h SessionHandle) bool {
	return fabrikMCPDisabled(h)
}

// fabrikMCPDisabled reports whether this session turned the built-in Fabrik MCP
// off, which also disables its subagent_run bridge.
func fabrikMCPDisabled(h SessionHandle) bool {
	for name, enabled := range h.MCPOverrides {
		if !enabled && strings.EqualFold(strings.TrimSpace(name), "fabrik") {
			return true
		}
	}
	return false
}

// appendExecutionMode writes the build entry mode: only headless Build Queue
// jobs arrive pre-approved, interactive chat keeps the agent's approval gate.
func appendExecutionMode(sb *strings.Builder, h SessionHandle) {
	if h.Headless {
		sb.WriteString("- Execution Mode: Headless Build Queue (pre-approved execution packet; " +
			"do not block waiting for interactive APPROVE).\n")
		return
	}
	sb.WriteString("- Execution Mode: Interactive chat (follow your agent's entry rules; " +
		"the user can approve in chat).\n")
}

// acpPromptText wraps the outgoing user text for the generic ACP adapter, which
// has no provider-side canvas instructions of its own: first turns get the full
// canvas prompt, resumed turns the scoped resume prompt plus the active-agent
// reminder the provider session cannot switch by itself.
func acpPromptText(h SessionHandle, userMsg string, resumed bool) string {
	if !resumed {
		return buildOpenCodePrompt(h, userMsg)
	}
	directive := agentTurnDirective(resolveOpenCodeAgent(h.Agent, h.AccessMode))
	return directive + "\n\n" + buildResumePrompt(h, userMsg)
}
