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

// openCodeAccessPermission widens the access-mode policy to the JSON payload
// shape the server accepts for a new session.
func openCodeAccessPermission(accessMode string) map[string]any {
	perms := openCodePermissionPolicy(accessMode)
	if len(perms) == 0 {
		return nil
	}
	out := make(map[string]any, len(perms))
	for name, decision := range perms {
		out[name] = decision
	}
	return out
}

// resolveOpenCodeAgent maps a chat agent name to the provider primary agent.
// Access mode deliberately never changes the role: a read-only session keeps
// its chosen task and the real read-only guard is enforced at the provider
// permission layer (openCodePermissionPolicy, claudeAccessFlags,
// antigravityDenyRules), so selecting read-only cannot silently turn Build or
// Chat into Discuss.
func resolveOpenCodeAgent(agent, _ string) string {
	ag := strings.ToLower(strings.TrimSpace(agent))
	switch ag {
	case "", "general", "agent":
		return "general"
	case "canvas":
		return "canvas"
	case "discuss", "explore", "reviewer", "researcher":
		return "discuss"
	case "architect", "plan":
		return "architect"
	case "dispatch", "queue":
		return "dispatch"
	case "orchestrator":
		return "orchestrator"
	case "build":
		return "build"
	case "builder", "queue-build":
		return "queue-build"
	case "tester", "verify", "queue-verify":
		return "queue-verify"
	case "planner", "briefer", "style-smells", "security":
		return "discuss"
	default:
		return "general"
	}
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

// createOpenCodeSession creates the provider session for this turn. A regular
// first turn records the id on the handle for resume; a restricted turn keeps it
// private to the turn, so the session's resumable id never points at a
// deny-by-default provider session.
func (a *OpenCodeAdapter) createOpenCodeSession(
	ctx context.Context,
	srv *openCodeServerClient,
	req openCodeServerSendRequest,
	modelRef *openCodeModelRef,
	resolvedAgent, modelKey string,
) (string, error) {
	psid, err := srv.createSessionWithPermission(
		ctx, modelRef, resolvedAgent, req.workDir, openCodeSessionPermission(req.handle),
	)
	if err != nil {
		return "", err
	}
	if req.handle.turnRestricted() {
		a.mu.Lock()
		a.turnProvider[req.handle.ID] = psid
		a.mu.Unlock()
		return psid, nil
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
	resolvedAgent := resolveOpenCodeTurnAgent(req.handle)
	modelRef := parseOpenCodeModelRef(req.handle.Model, req.opts, req.handle.ThinkingLevel)
	modelKey := openCodeModelKey(modelRef)
	psid := strings.TrimSpace(req.handle.ProviderSessionID)
	promptText := buildOpenCodePrompt(req.handle, req.userMsg)
	agentChanged := false
	// A restricted turn never resumes the provider session: that session was
	// created with the regular agent's permissions, and a provider keeps its
	// permissions and approvals for the life of a session. Each restricted turn
	// starts a fresh, deny-by-default session with the host's bounded context.
	resume := psid != "" && !req.handle.turnRestricted()
	if resume {
		agentChanged, err = a.ensureOpenCodeSessionState(ctx, srv, req, resolvedAgent, modelKey, psid, modelRef)
		if err != nil {
			if !isOpenCodeSessionGone(err) {
				return err
			}
			// The provider server was reaped or replaced and no longer knows the
			// session id. Start a fresh session instead of failing the turn; the
			// prompt already carries the host's thread context.
			resume = false
		} else {
			promptText = buildResumePrompt(req.handle, req.userMsg, agentChanged)
		}
	}
	if !resume {
		psid, err = a.createOpenCodeSession(ctx, srv, req, modelRef, resolvedAgent, modelKey)
		if err != nil {
			return err
		}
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

// buildResumePrompt re-sends only what changed since the provider session was
// created: the active-agent reminder after a role switch, the host-provided
// thread context, an explicit read-only guard, and delegation guidance when the
// session actually has explicit targets. Plain chat follow-ups stay the user
// message alone.
func buildResumePrompt(h SessionHandle, userMsg string, agentChanged ...bool) string {
	resolved := resolveOpenCodeTurnAgent(h)
	var sb strings.Builder
	if len(agentChanged) > 0 && agentChanged[0] {
		fmt.Fprintf(&sb, "Active primary agent switched to %s for this turn.\n%s",
			resolved, agentTurnDirective(resolved))
	}
	writePromptBlock(&sb, accessGuardText(h))
	if sc := strings.TrimSpace(h.ScopeContext); sc != "" {
		writePromptBlock(&sb, threadContextHeadingCurrent+"\n"+sc)
	}
	appendSessionToolsDirective(&sb, h)
	if !h.turnRestricted() {
		appendSubagentContract(&sb, h)
	}
	if sb.Len() == 0 {
		return userMsg
	}
	sb.WriteString("\n\n")
	sb.WriteString(userMsg)
	return sb.String()
}

func openCodeRunArgs(h SessionHandle, userMsg string) []string {
	return openCodeRunArgsWithOptions(h, AdapterOptions{}, userMsg)
}

func openCodeRunArgsWithOptions(h SessionHandle, opts AdapterOptions, userMsg string) []string {
	prompt := buildOpenCodePrompt(h, userMsg)
	agent := resolveOpenCodeTurnAgent(h)
	restricted := h.turnRestricted()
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
	// A restricted turn never auto-approves, whatever the session access mode
	// says: the restricted agent denies the tools, and --auto would otherwise
	// re-open every prompt the restriction did not name.
	if !restricted && (am == "full" || am == "auto") {
		args = append(args, "--auto")
	}
	args = append(args, "--archived", "--model", model)
	// A restricted turn starts a fresh provider session: resuming the regular
	// session would inherit its permissions and approvals.
	if sid := strings.TrimSpace(h.ProviderSessionID); sid != "" && !restricted {
		args = append(args, "-s", sid)
	}
	args = append(args, prompt)
	return args
}

// Only diagnostic options can pass through on restricted turns. Session,
// permission or agent overrides could otherwise undo the host policy.
func openCodeExtraArgs(h SessionHandle, opts AdapterOptions) []string {
	extra := append([]string(nil), opts.ExtraArgs...)
	if !h.turnRestricted() {
		return extra
	}
	out := make([]string, 0, len(extra))
	for i := 0; i < len(extra); i++ {
		switch extra[i] {
		case "--print-logs":
			out = append(out, extra[i])
		case "--log-level":
			if i+1 < len(extra) && !strings.HasPrefix(extra[i+1], "-") {
				out = append(out, extra[i], extra[i+1])
				i++
			}
		}
	}
	return out
}

// buildOpenCodePrompt composes one first-turn prompt. Host context and agent
// instructions lead; the user's message always comes last so it stays the
// request under attention. Unscoped chat gets no board id, no card content and
// no delegation boilerplate: those appear only when the thread is scoped, the
// agent owns the board, or the session has explicit subagent settings.
func buildOpenCodePrompt(h SessionHandle, userMsg string) string {
	resolved := resolveOpenCodeTurnAgent(h)
	var sb strings.Builder
	writePromptBlock(&sb, hostContextText(h, resolved))
	writePromptBlock(&sb, accessGuardText(h))
	appendSessionToolsDirective(&sb, h)
	writePromptBlock(&sb, agentPromptSuffix(resolved))
	if !h.turnRestricted() {
		appendSubagentContract(&sb, h)
	}
	if sb.Len() == 0 {
		return userMsg
	}
	sb.WriteString("\n\n")
	sb.WriteString(userMsg)
	return sb.String()
}

// readOnlyAccessGuard states the effective read-only limit in the prompt
// itself, so a read-only Chat or Build session never plans an edit the
// provider will deny.
const readOnlyAccessGuard = "Access is read-only for this session: inspect and explain only. " +
	"Do not edit files, run write commands, or mutate the canvas, issues or memory; " +
	"describe the change you would make instead."

// accessGuardText returns the current-turn access statement, or "" when the
// turn carries no extra limit. A restricted or agent-policy turn states its
// limit first: it overrides the session's own access mode for this turn.
func accessGuardText(h SessionHandle) string {
	switch h.turnPolicy() {
	case TurnPolicyTools:
		return "Use Fabrik discovery only for the requested ticket or board operation. No file edits, shell commands, builds or delegation."
	case TurnPolicyAgent:
		return agentTurnGuard
	}
	if h.turnRestricted() {
		return restrictedTurnGuard
	}
	if normalizeOpenCodeAccessMode(h.AccessMode) == "read-only" {
		return readOnlyAccessGuard
	}
	return ""
}

// writePromptBlock appends a non-empty block separated by one blank line.
func writePromptBlock(sb *strings.Builder, block string) {
	block = strings.TrimSpace(block)
	if block == "" {
		return
	}
	if sb.Len() > 0 {
		sb.WriteString("\n\n")
	}
	sb.WriteString(block)
}

// threadContextHeading labels host-provided reference context on a first turn.
// It stays neutral because the same block carries the Home primer, inline skill
// bodies and pinned card content: a plain chat thread must not read it as
// canvas work.
const threadContextHeading = "Thread context (reference only):"

// threadContextHeadingCurrent labels the same block on a resumed turn.
const threadContextHeadingCurrent = "Thread context (current, reference only):"

// hostContextText is the host-provided grounding for this turn. Storage ids
// stay in the host: the board id appears only for a scoped thread or a role
// whose job is the board, never at the front of an unscoped chat.
func hostContextText(h SessionHandle, resolvedAgent string) string {
	var head []string
	if rp := strings.TrimSpace(h.RepoPath); rp != "" {
		head = append(head, fmt.Sprintf("Linked repo: %s.", rp))
	}
	if bid := strings.TrimSpace(h.BoardID); bid != "" && boardContextWanted(h, resolvedAgent) {
		head = append(head, fmt.Sprintf("Board %q.", bid))
	}
	out := strings.Join(head, " ")
	if sc := strings.TrimSpace(h.ScopeContext); sc != "" {
		if out != "" {
			out += "\n\n"
		}
		out += threadContextHeading + "\n" + sc
	}
	return out
}

// boardContextWanted reports whether this turn needs the board id: a pinned
// scope or a board-owning role. Unscoped Chat, Discuss, Plan and Build turns do
// not, so a storage id never becomes part of an ordinary request.
func boardContextWanted(h SessionHandle, resolvedAgent string) bool {
	if len(h.Scope) > 0 {
		return true
	}
	switch resolvedAgent {
	case "canvas", "dispatch":
		return true
	default:
		return false
	}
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

// buildOrchestrationText renders the build-orchestration allowlist for a
// coordinator role. It returns "" for any other role or when a non-orchestrator
// coordinator has no explicit allowlist.
func buildOrchestrationText(h SessionHandle, resolvedAgent string) string {
	ag := resolvedAgent
	if ag != "orchestrator" && ag != "build" && ag != "queue-build" {
		return ""
	}
	if !h.HasAllowedSubagents && ag != "orchestrator" && ag != "build" {
		return ""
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
	var sb strings.Builder
	sb.WriteString("## Active Build Orchestration\n")
	appendExecutionMode(&sb, h)
	fmt.Fprintf(&sb, "- Active Orchestrator: %s\n", ag)
	if h.NativeSubagentsBlocked && !fabrikMCPDisabled(h) {
		// Pool mode denies the native task tool at the enforcement layer, so
		// the native list must not invite a first failed delegation attempt:
		// every allowed subagent routes through Fabrik MCP subagent_run.
		sb.WriteString("- Enabled Subagents: none (native disabled; delegate via subagent_run)\n")
		if routed := poolRoutedSubagents(allowed, cross); len(routed) > 0 {
			fmt.Fprintf(&sb, "- Cross-Provider Subagents (MUST invoke via Fabrik MCP subagent_run, "+
				"NOT native task/Agent): %s\n", strings.Join(routed, ", "))
		}
	} else {
		if len(native) == 0 {
			sb.WriteString("- Enabled Subagents: none (do not delegate natively; work directly or report blocked if read-only)\n")
		} else {
			fmt.Fprintf(&sb, "- Enabled Subagents: %s\n", strings.Join(native, ", "))
			appendBuildSubagentModels(&sb, h, native)
		}
		if len(cross) > 0 {
			fmt.Fprintf(&sb, "- Cross-Provider Subagents (MUST invoke via Fabrik MCP subagent_run, "+
				"NOT native task/Agent): %s\n", strings.Join(cross, ", "))
		}
	}
	if len(disabled) > 0 {
		fmt.Fprintf(&sb, "- Disabled Subagents (forbidden): %s\n", strings.Join(disabled, ", "))
	}
	if h.MaxRetries > 0 {
		fmt.Fprintf(&sb, "- Max Builder Retries: %d\n", h.MaxRetries)
	}
	return strings.TrimSpace(sb.String())
}

// crossProviderSubagentNoteText reminds non-build chat sessions that their
// cross-provider subagent overrides must be invoked via Fabrik MCP subagent_run.
// It returns "" when the role or the settings have nothing cross-provider.
func crossProviderSubagentNoteText(h SessionHandle, resolvedAgent string) string {
	switch resolvedAgent {
	case "general", "canvas", "architect", "discuss", "dispatch":
	default:
		return ""
	}
	if len(h.SubagentModels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(h.SubagentModels))
	for k := range h.SubagentModels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	_, cross := sessionSubagentTargets(h, keys)
	if len(cross) == 0 {
		return ""
	}
	return fmt.Sprintf("Cross-provider subagents: invoke these with Fabrik MCP subagent_run "+
		"(not native task/Agent): %s.", strings.Join(cross, ", "))
}

// appendSessionToolsDirective states manual skill/MCP limits for sessions that
// receive the full tool set. Deferred-discovery chat sessions keep disabled
// tools out of the instructions: the host narrows the catalog and the agent
// finds the operations it may use through fabrik_search / fabrik_call.
func appendSessionToolsDirective(sb *strings.Builder, h SessionHandle) {
	if len(h.DisabledSkills) == 0 && len(h.MCPOverrides) == 0 {
		return
	}
	// Discovery filters connectors on each call. Skill constraints still
	// apply to provider-native skill loading on both first and resumed turns.
	overrides := h.MCPOverrides
	if p := runtimeProfileFromHandle(h); p.toolSpec() == "chat" && isFabrikMCPEnabled(p) {
		overrides = nil
	}
	var disabledMCPs []string
	for name, enabled := range overrides {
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
	var block strings.Builder
	block.WriteString("Session tool constraints:")
	if len(h.DisabledSkills) > 0 {
		fmt.Fprintf(&block, "\n- Disabled skills for this session (do not load or apply): %s",
			strings.Join(h.DisabledSkills, ", "))
	}
	if len(disabledMCPs) > 0 {
		fmt.Fprintf(&block, "\n- Disabled MCP servers for this session (do not invoke): %s.",
			strings.Join(disabledMCPs, ", "))
		if !fabrikMCPDisabled(h) {
			block.WriteString(" The built-in Fabrik MCP stays enabled, including subagent_run " +
				"for cross-provider subagents.")
		}
	}
	writePromptBlock(sb, block.String())
}
