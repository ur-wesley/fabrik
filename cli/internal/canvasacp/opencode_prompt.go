package canvasacp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
)

func normalizeOpenCodeAccessMode(accessMode string) string {
	am := strings.ToLower(strings.TrimSpace(accessMode))
	switch am {
	case "", "default":
		return "full"
	case "readonly":
		return "read-only"
	case "read-only", "ask", "auto", "full":
		return am
	default:
		return "full"
	}
}

func openCodePermissionPolicy(accessMode string) map[string]string {
	switch normalizeOpenCodeAccessMode(accessMode) {
	case "read-only":
		return map[string]string{"edit": "deny", "bash": "ask", "webfetch": "deny"}
	case "ask":
		return map[string]string{"edit": "ask", "bash": "ask"}
	default:
		return nil
	}
}

func resolveOpenCodeAgent(agent, accessMode string) string {
	am := normalizeOpenCodeAccessMode(accessMode)
	ag := strings.ToLower(strings.TrimSpace(agent))
	var resolved string
	switch ag {
	case "", "general", "agent":
		resolved = "general"
	case "canvas":
		resolved = "canvas"
	case "discuss", "explore", "reviewer", "researcher":
		resolved = "discuss"
	case "architect", "plan":
		resolved = "architect"
	case "dispatch", "queue":
		resolved = "dispatch"
	case "orchestrator":
		resolved = "orchestrator"
	case "build":
		resolved = "build"
	case "builder":
		resolved = "queue-build"
	case "queue-build":
		resolved = "queue-build"
	case "tester":
		resolved = "queue-verify"
	case "verify", "queue-verify":
		resolved = "queue-verify"
	case "planner", "briefer", "style-smells", "security":
		resolved = "discuss"
	default:
		resolved = "general"
	}
	if am == "read-only" &&
		(resolved == "general" || resolved == "canvas" || resolved == "build" ||
			resolved == "queue-build" || resolved == "orchestrator") {
		return "discuss"
	}
	return resolved
}

func openCodeModelKey(ref *openCodeModelRef) string {
	if ref == nil {
		return ""
	}
	return ref.ProviderID + "/" + ref.ID + "#" + ref.Variant
}

type openCodeServerSendRequest struct {
	emit            func(PatchEvent) error
	cfgDir          string
	workDir         string
	userMsg         string
	opts            AdapterOptions
	env             []string
	attachments     []Attachment
	handle          SessionHandle
	thinkingEnabled bool
}

// createOpenCodeSession creates the server session for a first turn and
// records it on the handle for resume.
func (a *OpenCodeAdapter) createOpenCodeSession(
	ctx context.Context,
	srv *openCodeServerClient,
	req openCodeServerSendRequest,
	modelRef *openCodeModelRef,
	resolvedAgent, modelKey string,
) (string, error) {
	psid, err := srv.createSessionWithAccess(ctx, modelRef, resolvedAgent, req.workDir, req.handle.AccessMode)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	if cur, ok := a.sessions[req.handle.ID]; ok {
		cur.ProviderSessionID = psid
		a.sessions[req.handle.ID] = cur
	}
	a.sessionState[req.handle.ID] = openCodeSessionState{lastAgent: resolvedAgent, lastModelKey: modelKey}
	a.mu.Unlock()
	if err := req.emit(PatchEvent{ProviderSessionID: psid}); err != nil {
		return "", err
	}
	return psid, nil
}

func (a *OpenCodeAdapter) sendViaServer(ctx context.Context, req openCodeServerSendRequest) error {
	srv, err := a.serverFor(ctx, req.cfgDir, req.workDir, req.env)
	if err != nil {
		return err
	}
	srv.beginTurn()
	defer srv.endTurn()
	resolvedAgent := resolveOpenCodeAgent(req.handle.Agent, req.handle.AccessMode)
	modelRef := parseOpenCodeModelRef(req.handle.Model, req.opts, req.handle.ThinkingLevel)
	modelKey := openCodeModelKey(modelRef)
	psid := strings.TrimSpace(req.handle.ProviderSessionID)
	promptText := buildOpenCodePrompt(req.handle, req.userMsg)
	agentChanged := false
	if psid == "" {
		psid, err = a.createOpenCodeSession(ctx, srv, req, modelRef, resolvedAgent, modelKey)
		if err != nil {
			return err
		}
	} else {
		agentChanged, err = a.ensureOpenCodeSessionState(ctx, srv, req, resolvedAgent, modelKey, psid, modelRef)
		if err != nil {
			return err
		}
		promptText = buildResumePrompt(req.handle, req.userMsg, agentChanged)
	}
	var parts []map[string]any
	if len(req.attachments) > 0 {
		parts = openCodePromptParts(promptText, req.attachments)
	}
	return srv.sendPromptAndStreamWithParts(ctx, openCodePromptRequest{
		sessionID:       psid,
		text:            promptText,
		parts:           parts,
		agent:           resolvedAgent,
		thinkingEnabled: req.thinkingEnabled,
		emit:            req.emit,
	})
}

// ensureOpenCodeSessionState syncs agent and model state for a resumed session
// and reports whether the agent changed for this turn.
func (a *OpenCodeAdapter) ensureOpenCodeSessionState(
	ctx context.Context, srv *openCodeServerClient, req openCodeServerSendRequest,
	resolvedAgent, modelKey, psid string, modelRef *openCodeModelRef,
) (bool, error) {
	a.mu.Lock()
	prevState, hasState := a.sessionState[req.handle.ID]
	a.mu.Unlock()
	agentChanged := !hasState || prevState.lastAgent != resolvedAgent
	lastAgent := prevState.lastAgent
	if agentChanged {
		if uerr := srv.updateAgent(ctx, psid, resolvedAgent); uerr != nil {
			// Do not cache the agent on a failed switch: the next turn must retry.
			return false, uerr
		}
		lastAgent = resolvedAgent
	}
	if modelRef != nil && (!hasState || prevState.lastModelKey != modelKey) {
		//nolint:errcheck,gosec // best effort: a dead server fails the prompt send below.
		srv.updateModel(ctx, psid, modelRef)
	}
	a.mu.Lock()
	a.sessionState[req.handle.ID] = openCodeSessionState{lastAgent: lastAgent, lastModelKey: modelKey}
	a.mu.Unlock()
	return agentChanged, nil
}

// buildResumePrompt re-sends the scoped canvas context on resumed turns: the provider
// session already holds the agent instructions, but the board (plan cards, build
// results) changes between turns.
func buildResumePrompt(h SessionHandle, userMsg string, agentChanged ...bool) string {
	var sb strings.Builder
	if len(agentChanged) > 0 && agentChanged[0] {
		resolved := resolveOpenCodeAgent(h.Agent, h.AccessMode)
		fmt.Fprintf(&sb, "Active primary agent switched to %s for this turn.\n%s\n\n",
			resolved, agentTurnDirective(resolved))
	}
	if sc := strings.TrimSpace(h.ScopeContext); sc != "" {
		sb.WriteString("Scoped canvas context (current):\n")
		sb.WriteString(sc)
	}
	appendSessionToolsDirective(&sb, h)
	appendSubagentContract(&sb, h)
	if sb.Len() == 0 {
		return userMsg
	}
	sb.WriteString("\n\n")
	sb.WriteString(userMsg)
	return sb.String()
}

// agentTurnDirective returns a one-line reminder of the active primary agent's
// job so a resumed provider session stops behaving like the previous agent.
func agentTurnDirective(agent string) string {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "", "general", "agent":
		return "Be the full-capability general partner: handle chat, board cards, planning, " +
			"code edits, commands, and subagent delegation directly per Access Mode."
	case "canvas":
		return "Be the Canvas orchestrator: shape the board and delegate board work; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue."
	case "discuss":
		return "Be the Discuss partner: explore trade-offs, record decisions, and never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue."
	case "architect":
		return "Be the Architect: produce spec, constraint, and task cards; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue."
	case "dispatch":
		return "Be the Dispatch agent: promote tasks and manage the build queue; never edit code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue."
	case "build":
		return "Be the Build agent: implement approved work directly with TDD and minimal diffs."
	case "orchestrator":
		return "Be the Orchestrator: coordinate enabled subagents and never edit code directly."
	case "queue-build":
		return "Be the Queue Build agent: implement the compiled execution context in the linked repo."
	case "queue-verify":
		return "Be the Queue Verify agent: run test/lint/build gates and report evidence without editing files."
	default:
		return "Follow your active primary agent instructions for this turn."
	}
}

func openCodeRunArgs(h SessionHandle, userMsg string) []string {
	return openCodeRunArgsWithOptions(h, AdapterOptions{}, userMsg)
}

func openCodeRunArgsWithOptions(h SessionHandle, opts AdapterOptions, userMsg string) []string {
	prompt := buildOpenCodePrompt(h, userMsg)
	agent := resolveOpenCodeAgent(h.Agent, h.AccessMode)
	enabled, level := ResolveThinking(h.ThinkingLevel, opts)
	model := strings.TrimSpace(h.Model)
	if enabled && !strings.Contains(model, "#") {
		switch level {
		case "minimal", "low", "medium", "high", "xhigh", "max":
			model = model + "#" + level
		}
	}
	args := []string{
		"run", "--standalone", "--agent", agent, "--format", "json",
	}
	if enabled {
		args = append(args, "--thinking")
	}
	am := normalizeOpenCodeAccessMode(h.AccessMode)
	if am == "full" || am == "auto" {
		args = append(args, "--auto")
	}
	args = append(args, "--archived", "--model", model)
	if sid := strings.TrimSpace(h.ProviderSessionID); sid != "" {
		args = append(args, "-s", sid)
	}
	args = append(args, prompt)
	return args
}

func buildOpenCodePrompt(h SessionHandle, userMsg string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Board %q.", h.BoardID)
	if rp := strings.TrimSpace(h.RepoPath); rp != "" {
		fmt.Fprintf(&sb, " Linked repo: %s.", rp)
	}
	if len(h.Scope) > 0 {
		fmt.Fprintf(&sb, " Scope thought refs: %s.", strings.Join(h.Scope, ", "))
	}
	if sc := strings.TrimSpace(h.ScopeContext); sc != "" {
		sb.WriteString("\n\nScoped canvas context:\n")
		sb.WriteString(sc)
	}
	appendSessionToolsDirective(&sb, h)
	sb.WriteString("\n\n")
	sb.WriteString(userMsg)
	switch strings.ToLower(strings.TrimSpace(h.Agent)) {
	case "", "general", "agent":
		sb.WriteString("\n\nFollow your General agent instructions: handle what the user asks directly in this turn — " +
			"answer questions, inspect or edit code and run commands (per Access Mode), create/update Canvas board cards " +
			"(canvas_state, canvas_patch, canvas_decide), manage issues/memory/graph, use host controls (canvas_queue, " +
			"thread_worktree, thread_delegate, git_ship), or delegate to Canvas/Build subagents when helpful. " +
			"Do not hand off to another agent just to perform work you can do directly.")
	case "canvas":
		sb.WriteString("\n\nFollow your canvas agent instructions: read board state directly when simple, " +
			"delegate planning/tasks/graph mutations/queueing/visualization (including interactive MCP Apps via " +
			"mcp_discover/mcp_list_tools/mcp_call_tool) to canvas-planner, canvas-tasks, canvas-writer, " +
			"canvas-context, canvas-queue, or visualize (or canvas-fabrik), and emit confirm cards only for " +
			"gated operations.")
	case "discuss":
		sb.WriteString("\n\nFollow your Canvas Discuss instructions: explore this tangent in isolation, " +
			"read/update the Canvas board (canvas_state, canvas_patch, canvas_think, canvas_decide, or delegate " +
			"to canvas-writer/canvas-planner/canvas-context/canvas-tasks/canvas-fabrik/visualize), and distill " +
			"a roll-up Outcome summary without editing code. If the user asks for code changes, call " +
			"session_switch_agent with agent general and continue_prompt set to the request, announce it in " +
			"one line, and continue.")
	case "architect":
		sb.WriteString("\n\nFollow your Canvas Architect instructions: synthesize Blueprint spec, constraint, " +
			"and task cards with verified project file_refs on the Canvas board without editing code. " +
			"If the user asks for code changes, call session_switch_agent with agent general and " +
			"continue_prompt set to the request, announce it in one line, and continue.")
	case "dispatch":
		sb.WriteString("\n\nFollow your Canvas Dispatch instructions: materialize task cards into Fabrik issues " +
			"(canvas_promote / canvas-tasks), compile handoff packets (canvas_handoff), and enqueue sequential " +
			"build jobs (canvas_queue) without editing code. If the user asks for code changes, call " +
			"session_switch_agent with agent general and continue_prompt set to the request, announce it in " +
			"one line, and continue.")
	case "orchestrator":
		sb.WriteString("\n\nFollow your Orchestrator instructions: treat this headless Build Queue packet as " +
			"pre-approved, coordinate only the enabled subagents below, enforce single-writer invariants and " +
			"independent verification, and never edit or commit directly.")
	case "build":
		sb.WriteString("\n\nFollow your Build agent instructions: implement the compiled execution context " +
			"directly with TDD and minimal diffs, using only enabled scouting subagents when needed.")
	case "queue-build":
		sb.WriteString("\n\nFollow your Canvas Queue Build instructions: implement the compiled execution " +
			"context directly in the linked repository.")
	case "queue-verify":
		sb.WriteString("\n\nFollow your Canvas Queue Verify instructions: run test/lint/build gates and " +
			"report evidence without editing files.")
	}
	appendSubagentContract(&sb, h)
	return sb.String()
}

// appendBuildSubagentModels lists per-subagent model overrides for the
// enabled build subagents.
func appendBuildSubagentModels(sb *strings.Builder, h SessionHandle, allowed []string) {
	var modelNotes []string
	for _, s := range allowed {
		defModel := ""
		if d, err := agentdef.Load(s); err == nil {
			defModel = d.Model
		}
		ov := strings.TrimSpace(h.SubagentModels[s])
		resolved := agentdef.ResolveSubagentModel(defModel, ov, h.FastModel)
		if resolved != "" {
			modelNotes = append(modelNotes, s+"="+resolved)
		} else if strings.EqualFold(ov, agentdef.SubagentModelFast) {
			modelNotes = append(modelNotes, s+"=fast")
		} else if strings.EqualFold(ov, agentdef.SubagentModelInherit) {
			modelNotes = append(modelNotes, s+"=inherit")
		}
	}
	if len(modelNotes) > 0 {
		fmt.Fprintf(sb, "- Subagent Models: %s (all others inherit job model)\n", strings.Join(modelNotes, ", "))
	}
}

// sessionSubagentTargets partitions subagent names for a live session into
// native (same provider) and cross-provider `sub=provider:model` descriptors.
func sessionSubagentTargets(h SessionHandle, names []string) (native, cross []string) {
	for _, s := range names {
		defModel := ""
		if d, err := agentdef.Load(s); err == nil {
			defModel = d.Model
		}
		target, isCross := agentdef.ResolveSubagentTarget(
			defModel, h.SubagentModels[s], h.FastModel, string(h.Provider),
		)
		if isCross {
			cross = append(cross, fmt.Sprintf("%s=%s:%s", s, target.Provider, target.Model))
			continue
		}
		native = append(native, s)
	}
	return native, cross
}

// poolRoutedSubagents lists every allowed subagent the way a pool-mode
// orchestrator must invoke it: cross-provider entries keep their
// `name=provider:model` descriptor, native entries route bare through
// subagent_run without a named target.
func poolRoutedSubagents(allowed, cross []string) []string {
	byName := make(map[string]string, len(cross))
	for _, c := range cross {
		name := c
		if i := strings.Index(c, "="); i >= 0 {
			name = c[:i]
		}
		byName[name] = c
	}
	routed := make([]string, 0, len(allowed))
	for _, s := range allowed {
		if d, ok := byName[s]; ok {
			routed = append(routed, d)
			continue
		}
		routed = append(routed, s)
	}
	return routed
}

func appendBuildOrchestrationPrompt(sb *strings.Builder, h SessionHandle) {
	ag := strings.ToLower(strings.TrimSpace(h.Agent))
	if ag != "orchestrator" && ag != "build" && ag != "queue-build" {
		return
	}
	if !h.HasAllowedSubagents && ag != "orchestrator" && ag != "build" {
		return
	}
	allowed := resolveAllowedBuildSubagents(runtimeProfileFromHandle(h))
	if ag == "build" || ag == "queue-build" {
		allowed = filterScoutSubagents(allowed)
	}
	native, cross := sessionSubagentTargets(h, allowed)
	allowedSet := make(map[string]bool, len(allowed))
	for _, s := range allowed {
		allowedSet[s] = true
	}
	var disabled []string
	for _, s := range agentdef.BuildSubagents {
		if !allowedSet[s] {
			disabled = append(disabled, s)
		}
	}
	sb.WriteString("\n\n## Active Build Orchestration\n")
	appendExecutionMode(sb, h)
	fmt.Fprintf(sb, "- Active Orchestrator: %s\n", ag)
	if h.NativeSubagentsBlocked && !fabrikMCPDisabled(h) {
		// Pool mode denies the native task tool at the enforcement layer, so
		// the native list must not invite a first failed delegation attempt:
		// every allowed subagent routes through Fabrik MCP subagent_run.
		sb.WriteString("- Enabled Subagents: none (native disabled; delegate via subagent_run)\n")
		if routed := poolRoutedSubagents(allowed, cross); len(routed) > 0 {
			fmt.Fprintf(sb, "- Cross-Provider Subagents (MUST invoke via Fabrik MCP subagent_run, "+
				"NOT native task/Agent): %s\n", strings.Join(routed, ", "))
		}
	} else {
		if len(native) == 0 {
			sb.WriteString("- Enabled Subagents: none (do not delegate natively; work directly or report blocked if read-only)\n")
		} else {
			fmt.Fprintf(sb, "- Enabled Subagents: %s\n", strings.Join(native, ", "))
			appendBuildSubagentModels(sb, h, native)
		}
		if len(cross) > 0 {
			fmt.Fprintf(sb, "- Cross-Provider Subagents (MUST invoke via Fabrik MCP subagent_run, "+
				"NOT native task/Agent): %s\n", strings.Join(cross, ", "))
		}
	}
	if len(disabled) > 0 {
		fmt.Fprintf(sb, "- Disabled Subagents (forbidden): %s\n", strings.Join(disabled, ", "))
	}
	if h.MaxRetries > 0 {
		fmt.Fprintf(sb, "- Max Builder Retries: %d\n", h.MaxRetries)
	}
}

// appendCrossProviderSubagentNote reminds non-build chat sessions that their
// cross-provider subagent overrides must be invoked via Fabrik MCP subagent_run.
func appendCrossProviderSubagentNote(sb *strings.Builder, h SessionHandle) {
	switch strings.ToLower(strings.TrimSpace(h.Agent)) {
	case "", "agent", "general", "canvas", "architect", "discuss", "dispatch":
	default:
		return
	}
	if len(h.SubagentModels) == 0 {
		return
	}
	keys := make([]string, 0, len(h.SubagentModels))
	for k := range h.SubagentModels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	_, cross := sessionSubagentTargets(h, keys)
	if len(cross) == 0 {
		return
	}
	fmt.Fprintf(sb, "\n\nCross-provider subagents: invoke these with Fabrik MCP subagent_run "+
		"(not native task/Agent): %s.", strings.Join(cross, ", "))
}

func appendSessionToolsDirective(sb *strings.Builder, h SessionHandle) {
	if len(h.DisabledSkills) == 0 && len(h.MCPOverrides) == 0 {
		return
	}
	var disabledMCPs []string
	for name, enabled := range h.MCPOverrides {
		if !enabled && strings.TrimSpace(name) != "" {
			clean := strings.TrimSpace(name)
			if strings.EqualFold(clean, "fabrik_fabrik") {
				continue
			}
			disabledMCPs = append(disabledMCPs, clean)
		}
	}
	sort.Strings(disabledMCPs)
	if len(h.DisabledSkills) == 0 && len(disabledMCPs) == 0 {
		return
	}
	sb.WriteString("\n\nSession tool constraints:")
	if len(h.DisabledSkills) > 0 {
		fmt.Fprintf(sb, "\n- Disabled skills for this session (do not load or apply): %s",
			strings.Join(h.DisabledSkills, ", "))
	}
	if len(disabledMCPs) > 0 {
		fmt.Fprintf(sb, "\n- Disabled MCP servers for this session (do not invoke): %s.",
			strings.Join(disabledMCPs, ", "))
		if !fabrikMCPDisabled(h) {
			sb.WriteString(" The built-in Fabrik MCP stays enabled, including subagent_run " +
				"for cross-provider subagents.")
		}
	}
}
