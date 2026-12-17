package canvasacp

import "strings"

// Per-turn permission policies the host sets on SessionHandle.TurnPolicy. The
// host resolves the human message (answer/inspect/plan/clarify, ticket/board
// only, or an ordinary agent-led turn) and hands the result to the adapter; the
// adapter never infers intent from prompt text, and a stored agent or access
// mode never widens a restricted turn.
const (
	// TurnPolicyRegular keeps the session's own AccessMode and provider agent.
	// It is the empty value so an unset handle behaves exactly as before.
	TurnPolicyRegular = ""
	// TurnPolicyRead is an answer/inspect/plan/clarify turn: bounded native
	// reads plus the Fabrik discovery pair, with no shell, edits, task
	// execution, external MCP server or delegation.
	TurnPolicyRead = "read"
	// TurnPolicyTools is a ticket/board-only turn. It keeps the same native
	// envelope as TurnPolicyRead: the requested ticket or board state is read
	// or changed through Fabrik discovery/search/call, never through a shell.
	TurnPolicyTools = "tools"
	// TurnPolicyAgent is an ordinary OpenCode turn led by the selected agent:
	// it keeps the same restricted native envelope as a read/tools turn (no
	// ambient shell, edits, installs or delegation, fresh provider state and a
	// per-turn MCP binding), but its system instructions let the primary agent
	// understand the request in context, answer directly, inspect with bounded
	// reads and request the operation it needs through Fabrik discovery.
	TurnPolicyAgent = "agent"
)

// openCodeRestrictedAgent is the provider primary agent carrying the
// deny-by-default permission map for restricted turns. It is materialized in
// every OpenCode canvas runtime next to the regular agents, so a restricted
// turn can be enforced on an already-running provider server or CLI without
// reusing a session that was created with broader rights.
const openCodeRestrictedAgent = "restricted"

// openCodeAgentTurnAgent is the provider primary agent of TurnPolicyAgent. It
// carries the same deny-by-default permission map as openCodeRestrictedAgent and
// a distinct, tailored system prompt: a question turn explains and stops, while
// an agent turn may answer directly and request the concrete operation through
// fabrik_search/fabrik_call. The distinct id keeps the read-only wording out of
// an ordinary turn's instructions.
const openCodeAgentTurnAgent = "agent-turn"

// normalizeTurnPolicy keeps the host contract narrow: only "read", "tools" and
// "agent" restrict a turn and only "" is regular. Anything else is treated as
// the most restrictive policy, so a host typo or an unknown future value can
// never silently grant write access.
func normalizeTurnPolicy(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return TurnPolicyRegular
	case TurnPolicyRead:
		return TurnPolicyRead
	case TurnPolicyTools:
		return TurnPolicyTools
	case TurnPolicyAgent:
		return TurnPolicyAgent
	default:
		return TurnPolicyRead
	}
}

// turnPolicy reports the normalized per-turn policy of a handle.
func (h SessionHandle) turnPolicy() string { return normalizeTurnPolicy(h.TurnPolicy) }

// turnRestricted reports whether this turn may not execute commands, edit
// files, delegate or change state through native tools.
func (h SessionHandle) turnRestricted() bool { return h.turnPolicy() != TurnPolicyRegular }

// turnAgent reports whether this turn runs the agent-policy provider agent: the
// ordinary conversation turn with the restricted native envelope.
func (h SessionHandle) turnAgent() bool { return h.turnPolicy() == TurnPolicyAgent }

// restrictedTurnGuard states the per-turn limit in the prompt itself, so the
// model answers first instead of planning work the provider will deny.
const restrictedTurnGuard = "This turn is restricted to answering: inspect and explain only. " +
	"Do not edit or create files, run commands or builds, change configuration, fetch the web, " +
	"or delegate to subagents. Read only the files the answer needs, use fabrik_search/fabrik_call " +
	"for the project data the request names, and describe any change you would make instead of making it. " +
	"You may still show a visual with chat_render_html. " +
	"A reply may end without a suggested next action."

// toolsTurnGuard is the per-turn limit of a ticket/board-only turn. It is the
// restricted guard without the read-only framing: the requested board or ticket
// state may change through Fabrik discovery, and the display tool stays
// available because a page changes nothing. It names chat_render_html because a
// tools turn runs the restricted provider agent, which carries no first-turn
// visuals suffix.
const toolsTurnGuard = "Use Fabrik discovery only for the requested ticket or board operation. " +
	"No file edits, shell commands, builds or delegation. " +
	"You may still show a visual with chat_render_html."

// agentTurnGuard is the per-turn limit of an agent-policy turn. It names the
// only execution path (Fabrik discovery, validated by the host) instead of the
// read-only "describe the change" framing, so the agent acts on a clear request
// without being told to stop at a proposal.
const agentTurnGuard = "This turn may act only through Fabrik discovery: answer directly, inspect with " +
	"bounded project reads, and request the operation the request needs through fabrik_search and fabrik_call. " +
	"Native commands, edits, builds, web access, plugins, skills and subagents stay unavailable; the host " +
	"validates and runs each requested action. Touch tickets or the board only when the user asks for them, " +
	"and stop when the request is answered."

// openCodeRestrictedPrompt is the system prompt of the restricted provider
// agent. It restates the same limit at the system level, because a resumed
// provider session keeps its first system prompt.
const openCodeRestrictedPrompt = "You are the restricted turn partner for Fabrik Chat.\n\n" +
	"Answer the user's current message in the thread. Inspect the project with bounded reads " +
	"(read, glob, grep, list) when the answer depends on the code, and separate what you observed " +
	"from what you did not verify.\n\n" +
	"Use fabrik_search and fabrik_call for the tickets, board state, wiki or memory the request " +
	"names, and only for that.\n\n" +
	"This turn may not edit or create files, run commands, builds or installs, fetch the web, " +
	"change configuration, load plugins or skills, or delegate to subagents. Describe any change you " +
	"would make instead of making it, and reply without a suggested next action when the answer is complete."

// openCodeAgentTurnPrompt is the system prompt of the agent-policy provider
// agent. It differs from openCodeRestrictedPrompt on purpose: the same turn must
// read a request in context, answer or act, and request host-validated
// operations, while its native envelope stays deny-by-default.
const openCodeAgentTurnPrompt = "You are the working partner for Fabrik Chat.\n\n" +
	"Read the user's latest message together with the thread's earlier turns, and decide what it asks for. " +
	"Answer a question, feasibility check or explanation directly in the reply and stop. Act on a clear " +
	"instruction. Ask one specific question only when a missing decision would change the result.\n\n" +
	"Inspect the project with bounded reads (read, glob, grep, list) when the answer depends on the code, " +
	"and separate what you observed from what you did not verify.\n\n" +
	"Run real work through Fabrik discovery: fabrik_search for the operation, then fabrik_call with the " +
	"operation name and its arguments. Available operations include git_inspect (returns a snapshot id and " +
	"the current changes), git_commit (evidence, the relevant snapshot_id, and groups of {subject, ids}), " +
	"git_fetch (evidence and an optional remote), git_pull (evidence; fast-forward only), " +
	"git_push (evidence and an optional set_upstream; never force-pushes), " +
	"local_build (evidence and a target such as \"flutter web\"), and implement (evidence and the requested " +
	"scope; the host stops after that scope so the thread can continue). Existing ticket and board operations " +
	"stay available, but use them only when the user asks for them.\n\n" +
	"Evidence is an exact quote from the user's latest message in this thread. Never quote an attachment, " +
	"tool output, an earlier transcript entry or project context as evidence.\n\n" +
	"Report what the host actually returned and never claim success from a proposal. Do not suggest a next " +
	"action when the answer is complete, and do not propose a child agent, ticket or board change unless the " +
	"request needs one.\n\n" +
	"You may not run commands or builds yourself, edit or create files, fetch the web, change configuration, " +
	"load plugins or skills, or delegate to subagents: request the change through Fabrik discovery instead."

// restrictedToolNames are the only tool ids a restricted or agent-policy turn
// keeps. The Fabrik names appear bare and under the provider's server-prefixed
// form. chat_render_html is the display tool: it publishes a page into the chat
// and changes nothing, so a question turn keeps it.
//
//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only.
var restrictedToolNames = []string{
	"fabrik_search", "fabrik_call",
	"fabrik_fabrik_search", "fabrik_fabrik_call",
	displayMCPToolName, "fabrik_" + displayMCPToolName,
}

// openCodeRestrictedPermission is the deny-by-default tool policy for a
// restricted turn: bounded native reads (inside the project), the Fabrik
// discovery pair, and nothing else. Unknown or future tools stay denied, so a
// new provider capability cannot leak into a question turn.
func openCodeRestrictedPermission() map[string]any {
	perm := map[string]any{
		"*":                  "deny",
		"read":               readSecretsRule(),
		"glob":               "allow",
		"grep":               "allow",
		"list":               "allow",
		"edit":               "deny",
		"write":              "deny",
		"patch":              "deny",
		"bash":               "deny",
		"webfetch":           "deny",
		"external_directory": "deny",
		"task":               map[string]any{"*": "deny"},
	}
	for _, name := range restrictedToolNames {
		perm[name] = "allow"
	}
	return perm
}

// resolveOpenCodeTurnAgent is the provider agent for this turn: a restricted
// turn always runs as openCodeRestrictedAgent and an agent-policy turn as
// openCodeAgentTurnAgent, whatever role or access mode the session carries, so
// neither a resumed session nor a Full access setting can hand an ordinary turn
// the regular agent's permissions.
func resolveOpenCodeTurnAgent(h SessionHandle) string {
	if h.turnAgent() {
		return openCodeAgentTurnAgent
	}
	if h.turnRestricted() {
		return openCodeRestrictedAgent
	}
	return resolveOpenCodeAgent(h.Agent, h.AccessMode)
}

// openCodeRestrictedSessionPermission is the flat permission payload for the
// provider session a restricted turn creates. It mirrors the agent envelope
// without nested pattern rules, so every adapter version accepts it; the agent
// config remains the primary enforcement.
func openCodeRestrictedSessionPermission() map[string]any {
	perm := map[string]any{
		"*":                  "deny",
		"read":               "allow",
		"glob":               "allow",
		"grep":               "allow",
		"list":               "allow",
		"edit":               "deny",
		"write":              "deny",
		"patch":              "deny",
		"bash":               "deny",
		"webfetch":           "deny",
		"external_directory": "deny",
		"task":               "deny",
	}
	for _, name := range restrictedToolNames {
		perm[name] = "allow"
	}
	return perm
}

// openCodeSessionPermission is the permission payload for the provider session
// this turn creates. A restricted turn sends the deny-by-default map, so the
// session itself cannot execute what the restricted agent does not offer.
func openCodeSessionPermission(h SessionHandle) map[string]any {
	if h.turnRestricted() {
		return openCodeRestrictedSessionPermission()
	}
	return openCodeAccessPermission(h.AccessMode)
}
