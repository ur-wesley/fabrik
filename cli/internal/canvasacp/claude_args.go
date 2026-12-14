package canvasacp

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

func claudeWorkspaceDir(runtimeDir string) string {
	parent := filepath.Dir(runtimeDir)
	if filepath.Base(parent) == "claude-profiles" {
		parent = filepath.Dir(parent)
	}
	return filepath.Join(parent, "claude-workspace")
}

func claudeWorkspace(h SessionHandle, fallback string) string {
	if rp := strings.TrimSpace(h.RepoPath); rp != "" {
		return rp
	}
	return fallback
}

// claudeCodeTools are Claude Code's code-changing tools, denied for non-code chat agents.
//
//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only.
var claudeCodeTools = []string{"Edit", "Write", "NotebookEdit", "Bash"}

// claudeVerifyDeniedTools keep the queue-verify agent from editing files while it still runs Bash gates.
//
//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only.
var claudeVerifyDeniedTools = []string{"Edit", "Write", "NotebookEdit"}

// claudeFabrikWriteTools are Fabrik MCP tools that change state. Read-only access denies
// them while keeping read tools (canvas_state, issue_list, graph_*, mem_search, ...) usable.
//
//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only.
var claudeFabrikWriteTools = []string{
	"canvas_patch", "canvas_think", "canvas_promote", "canvas_decide", "canvas_autolink",
	"canvas_queue", "canvas_handoff", "canvas_chat",
	"issue_create", "issue_claim", "issue_close", "issue_dep", "issue_note", "issue_transition", "issue_update",
	"mem_save", "mem_save_prompt", "mem_update", "mem_delete",
	"mem_session_start", "mem_session_end", "mem_session_summary",
	"flow_save", "flow_run", "flow_delete", "flow_sync",
	"graph_build", "graph_rename", "wiki_build", "mcp_call_tool",
}

// claudeNativeSubagentTools are Claude Code's native subagent tools, denied
// while a cross-provider pool is active (SessionHandle.NativeSubagentsBlocked)
// so all delegation goes through Fabrik MCP subagent_run.
//
//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only.
var claudeNativeSubagentTools = []string{"Task", "Agent"}

func claudeDisallowFlag(tools ...[]string) []string {
	var all []string
	for _, group := range tools {
		all = append(all, group...)
	}
	return []string{"--disallowedTools", strings.Join(all, ",")}
}

func claudeDisabledMCPTools(overrides map[string]bool) []string {
	if len(overrides) == 0 {
		return nil
	}
	var out []string
	for name, enabled := range overrides {
		clean := strings.TrimSpace(name)
		if clean != "" && !enabled {
			out = append(out, "mcp__"+clean+"__*")
		}
	}
	sort.Strings(out)
	return out
}

func claudeFabrikWriteToolNames() []string {
	out := make([]string, 0, len(claudeFabrikWriteTools))
	for _, name := range claudeFabrikWriteTools {
		out = append(out, "mcp__fabrik__"+name)
	}
	sort.Strings(out)
	return out
}

// claudeAccessFlags maps a chat agent and access mode to Claude Code permission flags.
// Claude's plan mode blocks every MCP tool ("Cannot call mcp__fabrik__issue_ready while
// in plan mode"), so it is never used: every agent needs Fabrik MCP tools. Planner and
// chat agents stay non-code through a deny-list instead, and verify agents keep Bash.
func claudeAccessFlags(agent, accessMode string, interactive bool) []string {
	ag := strings.ToLower(strings.TrimSpace(agent))
	if ag == "" {
		ag = "general"
	}
	am := strings.ToLower(strings.TrimSpace(accessMode))
	if am == "" || am == "default" {
		am = "full"
	}
	if am == "readonly" {
		am = "read-only"
	}
	switch {
	case am == "read-only":
		return append([]string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"},
			claudeDisallowFlag(claudeCodeTools, claudeFabrikWriteToolNames())...)
	case ToolPolicyForAgent(ag) == ToolPolicyVerifyOnly:
		// Verify runs test/lint/build gates, which plan mode would block (Bash is denied there).
		return append([]string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"},
			claudeDisallowFlag(claudeVerifyDeniedTools)...)
	}
	var flags []string
	switch am {
	case "auto":
		flags = []string{"--permission-mode", "auto"}
	case "ask":
		if interactive {
			flags = []string{"--permission-mode", "default", "--permission-prompt-tool", "stdio"}
		} else {
			flags = []string{"--permission-mode", "default"}
		}
	default:
		flags = []string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"}
	}
	// Chat agents that must not touch code stay non-code through a deny-list:
	// every ToolPolicyNonCode agent (canvas, discuss, architect, dispatch,
	// plan, explore, reviewer, researcher) runs without Claude Code's file-changing tools.
	// general is ToolPolicyCodeEdit now, so it follows AccessMode instead:
	// full -> bypass, auto -> auto, ask -> default/prompt, read-only -> denies
	// code tools plus Fabrik write tools.
	if ToolPolicyForAgent(ag) == ToolPolicyNonCode {
		flags = append(flags, claudeDisallowFlag(claudeCodeTools)...)
	}
	return flags
}

// claudeReasoningLevels lists the --effort levels a Claude Code model accepts,
// ascending. nil means the model has no effort support. An empty model is the
// CLI default and is treated like "default".
func claudeReasoningLevels(modelID string) []string {
	id := strings.ToLower(strings.TrimSpace(modelID))
	if id == "" {
		id = "default"
	}
	all := []string{"low", "medium", "high", "xhigh", "max"}
	switch id {
	case "default", "opus", "sonnet", "haiku":
		return all
	}
	for _, p := range []string{
		"claude-fable-", "claude-mythos-", "claude-opus-5", "claude-opus-4-8", "claude-opus-4-7",
		"claude-sonnet-5", "claude-haiku-5",
	} {
		if strings.HasPrefix(id, p) {
			return all
		}
	}
	for _, p := range []string{"claude-opus-4-6", "claude-sonnet-4-6"} {
		if strings.HasPrefix(id, p) {
			return []string{"low", "medium", "high", "max"}
		}
	}
	if strings.HasPrefix(id, "claude-opus-4-5") {
		return []string{"low", "medium", "high"}
	}
	if strings.HasPrefix(id, "claude-") {
		return nil
	}
	return all
}

// claudeEffortFlag maps a thinking level to the value for `claude --effort` on
// the given model. A supported level passes through; minimal becomes low; an
// unsupported level falls back to the highest supported level below it. It
// returns "" when thinking is off, the level is unknown, or the model has no
// effort support.
func claudeEffortFlag(modelID string, thinkingEnabled bool, level string) string {
	if !thinkingEnabled {
		return ""
	}
	levels := claudeReasoningLevels(modelID)
	if levels == nil {
		return ""
	}
	l := strings.ToLower(strings.TrimSpace(level))
	if l == "minimal" {
		l = "low"
	}
	supported := func(x string) bool {
		for _, s := range levels {
			if s == x {
				return true
			}
		}
		return false
	}
	if supported(l) {
		return l
	}
	// Walk the canonical order downward from the requested level.
	canonical := []string{"low", "medium", "high", "xhigh", "max"}
	idx := -1
	for i, c := range canonical {
		if c == l {
			idx = i
		}
	}
	if idx < 0 {
		return ""
	}
	for i := idx - 1; i >= 0; i-- {
		if supported(canonical[i]) {
			return canonical[i]
		}
	}
	return ""
}

// claudeDisplayToolID is the display tool as Claude names a Fabrik MCP tool.
const claudeDisplayToolID = "mcp__fabrik__" + displayMCPToolName

// claudeDisplayMCPConfigPath is the MCP config a restricted turn loads: the
// display-only Fabrik config the runtime writes into the turn's runtime dir. It
// is "" when the Fabrik MCP is off for this turn, which keeps the turn tool-free.
func claudeDisplayMCPConfigPath(h SessionHandle, runtimeDir string) string {
	if fabrikMCPDisabled(h) || strings.TrimSpace(runtimeDir) == "" {
		return ""
	}
	return filepath.Join(runtimeDir, displayMCPConfigFile)
}

func claudeRunArgs(h SessionHandle, userMsg, runtimeDir string, interactive bool) []string {
	return claudeRunArgsWithOptions(h, AdapterOptions{}, userMsg, runtimeDir, interactive)
}

func claudeRunArgsWithOptions(
	h SessionHandle, opts AdapterOptions, userMsg, runtimeDir string, interactive bool,
) []string {
	return claudeRunArgsForTurn(h, opts, userMsg, runtimeDir, interactive, false)
}

func claudeRunArgsForTurn(
	h SessionHandle, opts AdapterOptions, userMsg, runtimeDir string, interactive, agentChanged bool,
) []string {
	agent := resolveOpenCodeAgent(h.Agent, h.AccessMode)
	enabled, level := ResolveThinking(h.ThinkingLevel, opts)
	model := strings.TrimSpace(h.Model)

	if h.turnRestricted() {
		// Use a fresh process. Never inherit approval flags, a plugin, a previous
		// session, or any MCP server but the display one. `--tools ""` removes
		// every built-in tool; the allow list keeps the display tool the display
		// config exposes, and the deny-all list is dropped because a deny would
		// override that allow.
		args := []string{"--bare", "--strict-mcp-config"}
		if display := claudeDisplayMCPConfigPath(h, runtimeDir); display != "" {
			args = append(args, "--mcp-config", display, "--tools", "", "--allowedTools", claudeDisplayToolID)
		} else {
			args = append(args, "--tools", "", "--disallowedTools", "*")
		}
		args = append(args, "--output-format", "stream-json", "--verbose", "--include-partial-messages")
		if model != "" && !strings.EqualFold(model, "default") {
			args = append(args, "--model", model)
		}
		if interactive {
			return append(args, "--input-format", "stream-json")
		}
		return append(args, "-p", buildClaudePrompt(h, userMsg, agentChanged))
	}
	args := []string{
		"--plugin-dir", runtimeDir,
		"--mcp-config", filepath.Join(runtimeDir, "mcp.json"),
		"--agent", agent,
	}
	if model != "" && !strings.EqualFold(model, "default") {
		args = append(args, "--model", model)
	}
	if eff := claudeEffortFlag(model, enabled, level); eff != "" {
		args = append(args, "--effort", eff)
	}
	args = append(args, claudeAccessFlags(h.Agent, h.AccessMode, interactive)...)
	if disabled := claudeDisabledMCPTools(h.MCPOverrides); len(disabled) > 0 {
		args = append(args, claudeDisallowFlag(disabled)...)
	}
	// Pool mode routes every delegation through Fabrik MCP subagent_run, so
	// the native Task/Agent tools go on the deny list. Like the access and
	// MCP-override lists above, this is a separate --disallowedTools pair;
	// never when the Fabrik MCP itself is off, which would strand delegation.
	if h.NativeSubagentsBlocked && !fabrikMCPDisabled(h) {
		args = append(args, claudeDisallowFlag(claudeNativeSubagentTools)...)
	}
	if sid := strings.TrimSpace(h.ProviderSessionID); sid != "" {
		args = append(args, "--resume", sid)
	}
	args = append(args,
		"--output-format", "stream-json",
		"--verbose",
		"--include-partial-messages",
	)
	if interactive {
		args = append(args, "--input-format", "stream-json")
		return args
	}
	prompt := buildClaudePrompt(h, userMsg, agentChanged)
	return append(args, "-p", prompt)
}

// isClaudeNativeSlashCommand reports whether userMsg opens with a Claude Code
// native slash command that only executes when the prompt starts with it.
func isClaudeNativeSlashCommand(userMsg string) bool {
	msg := strings.TrimSpace(userMsg)
	return strings.HasPrefix(msg, "/compact") || strings.HasPrefix(msg, "/compress")
}

func buildClaudePrompt(h SessionHandle, userMsg string, agentChanged ...bool) string {
	if isClaudeNativeSlashCommand(userMsg) {
		return strings.TrimSpace(userMsg)
	}
	if h.turnRestricted() {
		// The display tool is the one exception a restricted turn keeps, and it
		// is absent when the Fabrik MCP is off for this turn.
		return "Answer using only the supplied context. No native tools are available; call " +
			displayMCPToolName + " when it is offered, to show a visual inline. " +
			"Explain when inspection is needed.\n\n" +
			h.ScopeContext + "\n\n" + userMsg
	}
	if strings.TrimSpace(h.ProviderSessionID) != "" {
		return buildResumePrompt(h, userMsg, agentChanged...)
	}
	base := buildOpenCodePrompt(h, userMsg)
	agent := strings.ToLower(strings.TrimSpace(h.Agent))
	if agent != "" && agent != "agent" {
		return fmt.Sprintf("Active primary agent mode: %s.\n\n%s", resolveOpenCodeAgent(agent, h.AccessMode), base)
	}
	return base
}
