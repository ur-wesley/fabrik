package canvasacp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

// readSecretsRule is the bounded native read policy: project files are readable,
// local secret files need an explicit approval, and the checked-in examples stay
// readable so an agent can describe configuration without touching a secret.
func readSecretsRule() map[string]any {
	return map[string]any{
		"*":             "allow",
		"*.env":         "ask",
		"*.env.*":       "ask",
		"*.env.example": "allow",
	}
}

func openCodeCanvasPermissions() (primaryPerm, subagentReadPerm, subagentCanvasOnlyPerm map[string]any) {
	readRule := readSecretsRule()
	allowedSubagents := map[string]any{
		"*":              "deny",
		"canvas-planner": "allow",
		"canvas-tasks":   "allow",
		"canvas-fabrik":  "allow",
		"canvas-writer":  "allow",
		"canvas-context": "allow",
		"canvas-queue":   "allow",
		"visualize":      "allow",
	}
	primaryPerm = map[string]any{
		"*":                  "allow",
		"read":               readRule,
		"glob":               "allow",
		"grep":               "allow",
		"list":               "allow",
		"edit":               "deny",
		"bash":               "deny",
		"external_directory": "allow",
		"task":               allowedSubagents,
	}
	subagentReadPerm = map[string]any{
		"*":                  "allow",
		"read":               readRule,
		"glob":               "allow",
		"grep":               "allow",
		"list":               "allow",
		"edit":               "deny",
		"bash":               "deny",
		"external_directory": "allow",
		"task":               map[string]any{"*": "deny"},
	}
	subagentCanvasOnlyPerm = map[string]any{
		"bash": "deny",
		"edit": "deny",
		"task": map[string]any{"*": "deny"},
	}
	return primaryPerm, subagentReadPerm, subagentCanvasOnlyPerm
}

func openCodeGeneralPermissions(allowedBuildDelegates []string) map[string]any {
	readRule := readSecretsRule()
	taskPerm := map[string]any{
		"*":              "deny",
		"canvas-planner": "allow",
		"canvas-tasks":   "allow",
		"canvas-fabrik":  "allow",
		"canvas-writer":  "allow",
		"canvas-context": "allow",
		"canvas-queue":   "allow",
		"visualize":      "allow",
	}
	for _, n := range allowedBuildDelegates {
		clean := strings.TrimSpace(n)
		if clean != "" {
			taskPerm[clean] = "allow"
		}
	}
	return map[string]any{
		"*":                  "allow",
		"read":               readRule,
		"glob":               "allow",
		"grep":               "allow",
		"list":               "allow",
		"edit":               "allow",
		"bash":               "allow",
		"external_directory": "allow",
		"task":               taskPerm,
	}
}

func openCodeQueueExecutorPermissions(editAllow bool, allowedDelegates []string) map[string]any {
	readRule := readSecretsRule()
	edit := "deny"
	if editAllow {
		edit = "allow"
	}
	taskPerm := map[string]any{"*": "deny"}
	for _, n := range allowedDelegates {
		clean := strings.TrimSpace(n)
		if clean != "" {
			taskPerm[clean] = "allow"
		}
	}
	return map[string]any{
		"*":                  "allow",
		"read":               readRule,
		"glob":               "allow",
		"grep":               "allow",
		"list":               "allow",
		"edit":               edit,
		"bash":               "allow",
		"external_directory": "allow",
		"task":               taskPerm,
	}
}

type openCodeAgentSpec struct {
	name     string
	desc     string
	mode     string
	perm     map[string]any
	template string
	// body is an inline prompt used instead of reading template. It lets a
	// package-local agent (the restricted-turn agent) ship without a template
	// file the other providers would also have to install.
	body string
}

func openCodeCanvasAgentSpecs(boardID string, provider Provider, profile RuntimeProfile) []openCodeAgentSpec {
	specs := openCodePrimaryAgentSpecs(boardID, provider, profile)
	if provider == ProviderOpenCode {
		// The restricted and agent-policy agents exist only where this adapter
		// can enforce them: the OpenCode server and CLI both honor a
		// deny-by-default agent.
		specs = append(specs, openCodeRestrictedAgentSpec(), openCodeAgentTurnAgentSpec())
	}
	return append(specs, openCodeSubagentAgentSpecs()...)
}

// openCodeRestrictedAgentSpec is the provider primary agent for a restricted
// (answer/inspect/plan/clarify or ticket/board-only) turn. Its permission map
// denies everything except bounded native reads and the Fabrik discovery pair,
// so a session that was created with broader rights can still answer safely.
func openCodeRestrictedAgentSpec() openCodeAgentSpec {
	return openCodeAgentSpec{
		name: openCodeRestrictedAgent,
		desc: "Restricted turn: answers, inspects and explains with bounded reads; " +
			"no edits, commands, tasks, plugins or external tools.",
		mode: "primary",
		perm: openCodeRestrictedPermission(),
		body: openCodeRestrictedPrompt,
	}
}

// openCodeAgentTurnAgentSpec is the provider primary agent of an ordinary
// agent-policy turn. It keeps the restricted permission envelope and carries a
// distinct prompt: understand the request, answer or request the operation
// through Fabrik discovery, and never plan work the provider will deny.
func openCodeAgentTurnAgentSpec() openCodeAgentSpec {
	return openCodeAgentSpec{
		name: openCodeAgentTurnAgent,
		desc: "Agent turn: reads the request in context with the thread, answers directly or " +
			"requests the operation through Fabrik discovery; no native commands, edits or delegation.",
		mode: "primary",
		perm: openCodeRestrictedPermission(),
		body: openCodeAgentTurnPrompt,
	}
}

// profileFabrikMCPDisabled mirrors fabrikMCPDisabled for a materialized
// runtime profile: when the session switched the built-in Fabrik MCP off,
// subagent_run is gone, so the native task tool must stay available.
func profileFabrikMCPDisabled(p RuntimeProfile) bool {
	for name, enabled := range p.MCPOverrides {
		if !enabled && strings.EqualFold(strings.TrimSpace(name), "fabrik") {
			return true
		}
	}
	return false
}

func openCodePrimaryAgentSpecs(boardID string, provider Provider, profile RuntimeProfile) []openCodeAgentSpec {
	primaryPerm, _, _ := openCodeCanvasPermissions()
	var queueBuildDelegates []string
	if profile.HasAllowedSubagents {
		queueBuildDelegates = filterScoutSubagents(profile.AllowedSubagents)
		queueBuildDelegates, _ = splitBuildSubagents(profile, string(provider), queueBuildDelegates)
	}
	allowed := resolveAllowedBuildSubagents(profile)
	if !profile.HasAllowedSubagents {
		allowed = append([]string(nil), agentdef.BuildSubagents...)
	}
	nativeAllowed, _ := splitBuildSubagents(profile, string(provider), allowed)
	generalDelegates := nativeAllowed
	specs := []openCodeAgentSpec{
		{
			name:     "general",
			desc:     "Default chat partner: answers, inspects or implements the current request per Access Mode.",
			mode:     "primary",
			perm:     openCodeGeneralPermissions(generalDelegates),
			template: "agents/canvas-general.md",
		},
		{
			name:     "canvas",
			desc:     "Canvas orchestrator & ideation partner for board " + boardID + " (non-code, routes to Canvas subagents).",
			mode:     "primary",
			perm:     primaryPerm,
			template: "agents/canvas.md",
		},
		{
			name:     "discuss",
			desc:     "Discuss partner: conversational options, trade-offs and a recommendation (non-code).",
			mode:     "primary",
			perm:     primaryPerm,
			template: "agents/canvas-discuss.md",
		},
		{
			name:     "architect",
			desc:     "Plan partner: an ordered Markdown plan in the reply (non-code).",
			mode:     "primary",
			perm:     primaryPerm,
			template: "agents/canvas-architect.md",
		},
		{
			name:     "dispatch",
			desc:     "Canvas task promoter & sequential build-queue dispatcher (non-code).",
			mode:     "primary",
			perm:     primaryPerm,
			template: "agents/canvas-dispatch.md",
		},
		{
			name:     "queue-build",
			desc:     "Headless Canvas sequential queue builder (edit + bash allowed).",
			mode:     "primary",
			perm:     openCodeQueueExecutorPermissions(true, queueBuildDelegates),
			template: "agents/canvas-queue-build.md",
		},
		{
			name:     "queue-verify",
			desc:     "Headless Canvas sequential queue verifier (bash only, no edits).",
			mode:     "primary",
			perm:     openCodeQueueExecutorPermissions(false, nil),
			template: "agents/canvas-queue-verify.md",
		},
	}
	if profile.NativeSubagentsBlocked && !profileFabrikMCPDisabled(profile) {
		// Pool mode routes every delegation through Fabrik MCP subagent_run:
		// no primary agent keeps the native task tool, not even for the
		// canvas subagents the default allowlists name. Never when the Fabrik
		// MCP itself is off, which would strand delegation with no pool route.
		for i := range specs {
			specs[i].perm["task"] = map[string]any{"*": "deny"}
		}
	}
	return specs
}

// agentSpecBody returns the prompt body of an agent spec: an inline body wins
// over the packaged template.
func agentSpecBody(spec openCodeAgentSpec) (string, error) {
	if inline := strings.TrimSpace(spec.body); inline != "" {
		return inline, nil
	}
	body, err := tmpl.Read(spec.template)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(body), nil
}

func openCodeSubagentAgentSpecs() []openCodeAgentSpec {
	_, subagentReadPerm, subagentCanvasOnlyPerm := openCodeCanvasPermissions()
	return []openCodeAgentSpec{
		{
			name:     "canvas-planner",
			desc:     "Canvas blueprint & task card planner (spec, task, constraint nodes & deps).",
			mode:     "subagent",
			perm:     subagentReadPerm,
			template: "agents/canvas-planner.md",
		},
		{
			name:     "canvas-tasks",
			desc:     "Canvas task promoter & decision bridge (canvas_promote, issue_*, canvas_decide).",
			mode:     "subagent",
			perm:     subagentCanvasOnlyPerm,
			template: "agents/canvas-tasks.md",
		},
		{
			name:     "canvas-fabrik",
			desc:     "Canvas Fabrik bridge (canvas+graph+mem+issues; gated promote/decide).",
			mode:     "subagent",
			perm:     subagentCanvasOnlyPerm,
			template: "agents/canvas-fabrik.md",
		},
		{
			name:     "canvas-writer",
			desc:     "Canvas graph writer (state/patch/think only).",
			mode:     "subagent",
			perm:     subagentCanvasOnlyPerm,
			template: "agents/canvas-writer.md",
		},
		{
			name:     "canvas-context",
			desc:     "Canvas project-scope file, code-graph & memory scout (read-only).",
			mode:     "subagent",
			perm:     subagentReadPerm,
			template: "agents/canvas-context.md",
		},
		{
			name:     "canvas-queue",
			desc:     "Canvas execution packet compiler & sequential build-queue dispatcher.",
			mode:     "subagent",
			perm:     subagentCanvasOnlyPerm,
			template: "agents/canvas-queue.md",
		},
		{
			name: "visualize",
			desc: "GUI-only visual synthesis subagent: returns inline mermaid diagrams or " +
				"fabrik-widget HTML/SVG elements and dashboards.",
			mode:     "subagent",
			perm:     subagentReadPerm,
			template: "agents/visualize.md",
		},
	}
}

func openCodeCanvasAgentMaps(
	boardID string, provider Provider, profile RuntimeProfile,
) (map[string]any, map[string]any, error) {
	specs := openCodeCanvasAgentSpecs(boardID, provider, profile)
	fullAgents := make(map[string]any, len(specs)+len(agentdef.BuildSubagents)+2)
	overrideAgents := make(map[string]any, len(CanvasPrimaryAgents)+4)

	for _, spec := range specs {
		body, err := agentSpecBody(spec)
		if err != nil {
			return nil, nil, err
		}
		entry := map[string]any{
			"description": spec.desc,
			"mode":        spec.mode,
			"permission":  spec.perm,
			"prompt":      body,
		}
		fullAgents[spec.name] = entry
		if spec.mode == "primary" {
			compact := map[string]any{
				"description": spec.desc,
				"mode":        spec.mode,
				"permission":  spec.perm,
			}
			if strings.TrimSpace(spec.body) != "" {
				// An inline agent has no template file to fall back to, so the
				// env-supplied override must carry its prompt too.
				compact["prompt"] = body
			}
			overrideAgents[spec.name] = compact
		}
	}

	allowed := resolveAllowedBuildSubagents(profile)
	nativeAllowed, _ := splitBuildSubagents(profile, string(provider), allowed)
	if profile.HasAllowedSubagents && nativeAllowed == nil {
		// Preserve an explicit empty allowlist (deny all) instead of falling back
		// to the template's default delegates.
		nativeAllowed = []string{}
	}
	buildScouts := filterScoutSubagents(nativeAllowed)
	if !profile.HasAllowedSubagents {
		buildScouts, _ = splitBuildSubagents(profile, string(provider), []string{"explore", "researcher"})
	}
	for _, primary := range []struct {
		name      string
		delegates []string
	}{
		{name: agentdef.BuildOrchestratorOrchestrator, delegates: nativeAllowed},
		{name: agentdef.BuildOrchestratorBuild, delegates: buildScouts},
	} {
		d, err := agentdef.Load(primary.name)
		if err != nil {
			return nil, nil, err
		}
		entry := d.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{
			AllowedDelegates:  primary.delegates,
			ExternalDirectory: true,
		})
		fullAgents[primary.name] = entry
		compact := map[string]any{
			"description": entry["description"],
			"mode":        entry["mode"],
			"permission":  entry["permission"],
		}
		if steps, ok := entry["steps"]; ok {
			compact["steps"] = steps
		}
		overrideAgents[primary.name] = compact
	}
	for _, sub := range agentdef.BuildSubagents {
		// Cross-provider subagents are omitted from the native agent map and task
		// allowlist; they are invoked via Fabrik MCP subagent_run instead.
		if isCrossProviderSubagent(profile, string(provider), sub) {
			continue
		}
		d, err := agentdef.Load(sub)
		if err != nil {
			return nil, nil, err
		}
		fullAgents[sub] = d.OpenCodeWithOptions(agentdef.OpenCodeRenderOptions{
			FastModel:         profile.FastModel,
			ModelOverride:     profile.SubagentModels[sub],
			ParentProvider:    string(provider),
			ExternalDirectory: true,
		})
	}
	return fullAgents, overrideAgents, nil
}

func buildOpenCodeOverrideJSON(repoPath string) ([]byte, error) {
	_, overrideAgents, err := openCodeCanvasAgentMaps("default", ProviderOpenCode, RuntimeProfile{})
	if err != nil {
		return nil, err
	}
	doc := map[string]any{
		"default_agent": "general",
		"agent":         overrideAgents,
		"mcp": map[string]any{
			"fabrik": fabrikMCPEntry(repoPath),
		},
	}
	return json.Marshal(doc)
}

func openCodeConfigOverrideContent(dir string) ([]byte, error) {
	//nolint:gosec // G304: override.json is read from our own runtime dir.
	clean := filepath.Clean(filepath.Join(dir, "override.json"))
	if raw, err := os.ReadFile(clean); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		return bytes.TrimSpace(raw), nil
	}
	return buildOpenCodeOverrideJSON("")
}

func openCodeMCPMaps(repoPath string, profile RuntimeProfile) (fullMCP, overrideMCP map[string]any) {
	fabrikEntry := fabrikMCPEntryWithProfile(repoPath, profile, isFabrikMCPEnabled(profile))
	fullMCP = map[string]any{"fabrik": fabrikEntry}
	overrideMCP = map[string]any{"fabrik": fabrikEntry}
	for _, srv := range profile.MCPServers {
		name := strings.TrimSpace(srv.Name)
		if name == "" || strings.EqualFold(name, "fabrik") {
			continue
		}
		if profile.toolSpec() == "chat" && isFabrikMCPEnabled(profile) {
			disabled := map[string]any{"enabled": false}
			fullMCP[name], overrideMCP[name] = disabled, disabled
			continue
		}
		if profile.restricted() {
			// A restricted turn never reaches an external MCP server or plugin,
			// even when the Fabrik MCP is switched off.
			disabled := map[string]any{"enabled": false}
			fullMCP[name], overrideMCP[name] = disabled, disabled
			continue
		}
		ov, hasOv := profile.MCPOverrides[name]
		enabled := srv.Enabled
		if hasOv {
			enabled = ov
		}
		if !enabled {
			if hasOv {
				disabledEntry := map[string]any{"enabled": false}
				fullMCP[name] = disabledEntry
				overrideMCP[name] = disabledEntry
			}
			continue
		}
		entry := map[string]any{"enabled": true}
		if strings.TrimSpace(srv.URL) != "" {
			entry["type"] = "remote"
			entry["url"] = strings.TrimSpace(srv.URL)
			if len(srv.Headers) > 0 {
				entry["headers"] = srv.Headers
			}
		} else if len(srv.Command) > 0 {
			entry["type"] = "local"
			entry["command"] = srv.Command
			if len(srv.Env) > 0 {
				entry["environment"] = srv.Env
			}
		} else {
			continue
		}
		fullMCP[name] = entry
		if hasOv {
			overrideMCP[name] = entry
		}
	}
	return fullMCP, overrideMCP
}

func writeOpenCodeCanvasRuntime(dir, boardID, repoPath string, profile RuntimeProfile) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	fullMCP, overrideMCP := openCodeMCPMaps(repoPath, profile)
	agentMap, overrideAgents, err := openCodeCanvasAgentMaps(boardID, ProviderOpenCode, profile)
	if err != nil {
		return err
	}

	cfg := map[string]any{
		"$schema":       "https://opencode.ai/config.json",
		"default_agent": "general",
		"agent":         agentMap,
		"mcp":           fullMCP,
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if serr := writeFileIfChanged(filepath.Join(dir, "opencode.json"), raw, 0o644); serr != nil {
		return serr
	}
	overrideDoc := map[string]any{
		"default_agent": "general",
		"agent":         overrideAgents,
		"mcp":           overrideMCP,
	}
	overrideRaw, err := json.Marshal(overrideDoc)
	if err != nil {
		return err
	}
	if err := writeFileIfChanged(filepath.Join(dir, "override.json"), overrideRaw, 0o644); err != nil {
		return err
	}
	if err := syncRuntimeSkills(filepath.Join(dir, ".opencode", "skills"), profile, false); err != nil {
		return err
	}
	agentsDir := filepath.Join(dir, ".opencode", "agents")
	if err := os.MkdirAll(agentsDir, 0o750); err != nil {
		return err
	}
	for _, spec := range openCodeCanvasAgentSpecs(boardID, ProviderOpenCode, profile) {
		body, err := agentSpecBody(spec)
		if err != nil {
			return err
		}
		if err := writeOpenCodeAgentMarkdown(agentsDir, spec.name, spec.desc, spec.mode, "", body); err != nil {
			return err
		}
	}
	names := append(
		[]string{agentdef.BuildOrchestratorOrchestrator, agentdef.BuildOrchestratorBuild},
		agentdef.BuildSubagents...,
	)
	for _, name := range names {
		if agentdef.IsBuildSubagent(name) && isCrossProviderSubagent(profile, string(ProviderOpenCode), name) {
			if err := removeDisabledAgent(filepath.Join(agentsDir, name+".md")); err != nil {
				return err
			}
			continue
		}
		d, err := agentdef.Load(name)
		if err != nil {
			return err
		}
		mode := "subagent"
		model := ""
		if d.Primary() {
			mode = "primary"
		} else {
			model = nativeBuildSubagentModel(profile, string(ProviderOpenCode), d.Name)
		}
		if err := writeOpenCodeAgentMarkdown(agentsDir, d.Name, d.Description, mode, model, d.Prompt()); err != nil {
			return err
		}
	}
	return nil
}

func writeOpenCodeAgentMarkdown(agentsDir, name, description, mode, model, body string) error {
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString("description: ")
	sb.WriteString(strconv.Quote(description))
	sb.WriteString("\n")
	sb.WriteString("mode: ")
	sb.WriteString(mode)
	sb.WriteString("\n")
	if strings.TrimSpace(model) != "" {
		sb.WriteString("model: ")
		sb.WriteString(strconv.Quote(strings.TrimSpace(model)))
		sb.WriteString("\n")
	}
	sb.WriteString("---\n\n")
	sb.WriteString(strings.TrimSpace(body))
	sb.WriteByte('\n')
	return writeFileIfChanged(filepath.Join(agentsDir, name+".md"), []byte(sb.String()), 0o644)
}
