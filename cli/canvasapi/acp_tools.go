package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

// ChatToolsConfig holds explicit per-session enable/disable overrides relative to defaults.
type ChatToolsConfig struct {
	Skills map[string]bool `json:"skills,omitempty"`
	MCP    map[string]bool `json:"mcp,omitempty"`
	// SubagentModels overrides the global Settings subagent models for this
	// one session, so a thread can route, say, builder to another provider.
	SubagentModels map[string]string `json:"subagent_models,omitempty"`
}

// ChatSkillStatus describes one discovered skill and its effective session state.
type ChatSkillStatus struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Source         string `json:"source"`
	Scope          string `json:"scope"`
	DefaultEnabled bool   `json:"default_enabled"`
	Enabled        bool   `json:"enabled"`
	Overridden     bool   `json:"overridden"`
}

// ChatMCPStatus describes one discovered MCP server and its effective session state.
type ChatMCPStatus struct {
	Name           string `json:"name"`
	Transport      string `json:"transport"`
	Source         string `json:"source"`
	ConfigPath     string `json:"config_path,omitempty"`
	ProbeState     string `json:"probe_state,omitempty"`
	Error          string `json:"error,omitempty"`
	Available      bool   `json:"available"`
	RepoLocal      bool   `json:"repo_local,omitempty"`
	DefaultEnabled bool   `json:"default_enabled"`
	Enabled        bool   `json:"enabled"`
	Overridden     bool   `json:"overridden"`
}

// RecheckChatSessionMCP evicts cached MCP health probes for serverName (all servers when empty) and returns freshly
// probed session tools.
func RecheckChatSessionMCP(sessionID, repoPath, serverName string) (ChatSessionToolsState, error) {
	evictMCPProbeCache(serverName)
	return getChatSessionToolsWithForce(sessionID, repoPath, strings.TrimSpace(serverName), true)
}

// ChatSessionToolsState is the resolved skill & MCP state for an active or draft chat session.
type ChatSessionToolsState struct {
	SessionID         string            `json:"session_id,omitempty"`
	Skills            []ChatSkillStatus `json:"skills"`
	MCP               []ChatMCPStatus   `json:"mcp"`
	DiscoveryWarnings []string          `json:"discovery_warnings,omitempty"`
	HasOverrides      bool              `json:"has_overrides"`
}

func parseChatToolsConfig(raw string) ChatToolsConfig {
	out := ChatToolsConfig{
		Skills:         map[string]bool{},
		MCP:            map[string]bool{},
		SubagentModels: map[string]string{},
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		return out
	}
	var parsed ChatToolsConfig
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return out
	}
	for k, v := range parsed.Skills {
		if clean := strings.TrimSpace(k); clean != "" {
			out.Skills[clean] = v
		}
	}
	for k, v := range parsed.MCP {
		if clean := strings.TrimSpace(k); clean != "" {
			if strings.EqualFold(clean, "fabrik_fabrik") {
				continue
			}
			out.MCP[clean] = v
		}
	}
	out.SubagentModels = canvasstore.SanitizeSubagentModels(parsed.SubagentModels)
	return out
}

// mergeSessionSubagentModels overlays the session's per-thread subagent model
// overrides onto the global Settings map, so one thread can pin a different
// provider/model per subagent without changing the global defaults.
func mergeSessionSubagentModels(global, session map[string]string) map[string]string {
	out := canvasstore.CloneSubagentModels(global)
	if out == nil {
		out = map[string]string{}
	}
	for rawKey, rawVal := range session {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		val := strings.TrimSpace(rawVal)
		if key == "" || val == "" {
			continue
		}
		out[key] = val
	}
	return out
}

// refreshHandleSubagentModels re-reads the global Settings subagent models and
// overlays the session's per-thread overrides, so a Settings edit or a
// per-thread change reaches the next turn of an already-cached session. When
// the config cannot be read the handle is returned untouched, keeping the
// values it already carries.
func refreshHandleSubagentModels(ctx context.Context, handle SessionHandle, toolsConfigJSON string) SessionHandle {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return handle
	}
	toolsCfg := parseChatToolsConfig(toolsConfigJSON)
	handle.FastModel = strings.TrimSpace(cfg.Build.FastSubagentModel)
	handle.HasFastModel = true
	handle.SubagentModels = mergeSessionSubagentModels(cfg.Build.SubagentModels, toolsCfg.SubagentModels)
	handle.HasSubagentModels = true
	return handle
}

func resolveSessionRepoPath(ctx context.Context, sess canvasstore.ACPSession, fallbackRepoPath string) string {
	repo := strings.TrimSpace(fallbackRepoPath)
	if repo != "" {
		return repo
	}
	if sess.BoardID == "" {
		return ""
	}
	board, err := canvasstore.GetBoard(ctx, sess.BoardID)
	if err != nil || board.ProjectID == "" {
		return ""
	}
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil || proj.RepoPath == nil {
		return ""
	}
	return strings.TrimSpace(*proj.RepoPath)
}

func resolveToolsWithDiscovery(
	ctx context.Context, repoPath, toolsConfigJSON, forceServerName string, allowLiveProbe bool,
) (ChatSessionToolsState, []connectors.DiscoveredServer, error) {
	cfg := parseChatToolsConfig(toolsConfigJSON)
	root := ""
	if strings.TrimSpace(repoPath) != "" {
		root = connectors.FabrikRepoRootContext(ctx, strings.TrimSpace(repoPath))
	}

	discoveredSkills, err := flowcatalog.DiscoverDetailedSkills(root)
	if err != nil {
		return ChatSessionToolsState{}, nil, err
	}
	skillsOut := make([]ChatSkillStatus, 0, len(discoveredSkills))
	hasOverrides := false
	for _, s := range discoveredSkills {
		defEnabled := s.Scope == "workspace"
		ov, hasOv := cfg.Skills[s.ID]
		eff := defEnabled
		overridden := false
		if hasOv {
			eff = ov
			overridden = ov != defEnabled
			if overridden {
				hasOverrides = true
			}
		}
		skillsOut = append(skillsOut, ChatSkillStatus{
			ID:             s.ID,
			Title:          s.Title,
			Description:    s.Summary,
			Source:         s.Source,
			Scope:          s.Scope,
			DefaultEnabled: defEnabled,
			Enabled:        eff,
			Overridden:     overridden,
		})
	}

	rawMCP, warnings, derr := connectors.DiscoverMCPWithWarnings(root)
	if derr != nil {
		rawMCP = nil
		warnings = append(warnings, derr.Error())
	}
	discoveredMCP := dedupeDiscoveredForTools(rawMCP)
	var probeResults map[string]mcpProbeResult
	if allowLiveProbe {
		probeResults = probeAllMCPServers(ctx, root, discoveredMCP, cfg, forceServerName)
	} else {
		probeResults = resolveMCPProbesFast(root, discoveredMCP, cfg)
	}

	mcpOut := resolveDiscoveredMCPStatuses(cfg, discoveredMCP, probeResults, &hasOverrides)
	if len(cfg.SubagentModels) > 0 {
		hasOverrides = true
	}

	return ChatSessionToolsState{
		Skills:            skillsOut,
		MCP:               mcpOut,
		DiscoveryWarnings: warnings,
		HasOverrides:      hasOverrides,
	}, discoveredMCP, nil
}

// resolveDiscoveredMCPStatuses builds effective MCP statuses for the fabrik
// server plus every discovered server.
func resolveDiscoveredMCPStatuses(
	cfg ChatToolsConfig,
	discoveredMCP []connectors.DiscoveredServer,
	probeResults map[string]mcpProbeResult,
	hasOverrides *bool,
) []ChatMCPStatus {
	mcpOut := make([]ChatMCPStatus, 0, len(discoveredMCP)+1)
	seenMCP := map[string]bool{"fabrik": true}

	fabProbe := probeResults["fabrik"]
	fabAvail := fabProbe.Available
	fabDefault := fabAvail
	fabOv, hasFabOv := cfg.MCP["fabrik"]
	fabEff := fabDefault
	fabOverridden := false
	if hasFabOv && !fabOv {
		fabEff = false
		fabOverridden = true
		*hasOverrides = true
	} else if fabAvail && hasFabOv {
		fabEff = fabOv
		fabOverridden = fabOv != fabDefault
		if fabOverridden {
			*hasOverrides = true
		}
	}
	mcpOut = append(mcpOut, ChatMCPStatus{
		Name:           "fabrik",
		Transport:      "stdio",
		Source:         "fabrik",
		ProbeState:     fabProbe.ProbeState,
		Available:      fabAvail,
		Error:          fabProbe.Error,
		DefaultEnabled: fabDefault,
		Enabled:        fabEff,
		Overridden:     fabOverridden,
	})

	for _, srv := range discoveredMCP {
		name := strings.TrimSpace(srv.Name)
		key := strings.ToLower(name)
		if name == "" || seenMCP[key] {
			continue
		}
		seenMCP[key] = true
		probe := probeResults[key]
		avail := probe.Available
		defEnabled := avail && srv.Enabled && !srv.RepoLocal
		ov, hasOv := cfg.MCP[name]
		eff := defEnabled
		overridden := false
		if avail && hasOv {
			eff = ov
			overridden = ov != defEnabled
			if overridden {
				*hasOverrides = true
			}
		}
		mcpOut = append(mcpOut, ChatMCPStatus{
			Name:           name,
			Transport:      srv.Transport,
			Source:         srv.Source,
			ConfigPath:     srv.ConfigPath,
			ProbeState:     probe.ProbeState,
			Available:      avail,
			RepoLocal:      srv.RepoLocal,
			Error:          probe.Error,
			DefaultEnabled: defEnabled,
			Enabled:        eff,
			Overridden:     overridden,
		})
	}
	if len(mcpOut) > 1 {
		sort.SliceStable(mcpOut[1:], func(i, j int) bool {
			ai := strings.ToLower(mcpOut[1+i].Name)
			aj := strings.ToLower(mcpOut[1+j].Name)
			if ai != aj {
				return ai < aj
			}
			return mcpOut[1+i].Name < mcpOut[1+j].Name
		})
	}
	return mcpOut
}

// GetChatSessionTools returns discovered skills & MCP servers with effective session state.
// Empty sessionID returns workspace/local defaults for draft threads.
func GetChatSessionTools(sessionID, repoPath string) (ChatSessionToolsState, error) {
	return getChatSessionToolsWithForce(sessionID, repoPath, "", true)
}

// ChatSessionToolCatalog never starts external connector processes.
func ChatSessionToolCatalog(sessionID, repoPath string) (ChatSessionToolsState, error) {
	return getChatSessionToolsWithForce(sessionID, repoPath, "", false)
}

func getChatSessionToolsWithForce(sessionID, repoPath, forceServerName string, live bool) (ChatSessionToolsState, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	toolsJSON := "{}"
	resolvedRepo := strings.TrimSpace(repoPath)
	if sid != "" {
		sess, err := canvasstore.GetACPSession(ctx, sid)
		if err != nil {
			return ChatSessionToolsState{}, err
		}
		toolsJSON = sess.ToolsConfigJSON
		resolvedRepo = resolveSessionRepoPath(ctx, sess, resolvedRepo)
	}
	state, _, err := resolveToolsWithDiscovery(ctx, resolvedRepo, toolsJSON, forceServerName, live)
	if err != nil {
		return ChatSessionToolsState{}, err
	}
	state.SessionID = sid
	return state, nil
}

// SetChatTools updates a session's tools_config_json overrides and refreshes the cached handle.
func SetChatTools(sessionID, repoPath, toolsConfigJSON string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.SetACPSessionToolsConfig(ctx, sid, toolsConfigJSON)
	if err != nil {
		return ACPSession{}, err
	}
	resolvedRepo := resolveSessionRepoPath(ctx, sess, repoPath)
	defaultChatStore.update(sid, func(h *SessionHandle) {
		*h = applySessionToolsToHandle(ctx, *h, resolvedRepo, sess.ToolsConfigJSON)
		*h = refreshHandleSubagentModels(ctx, *h, sess.ToolsConfigJSON)
	})
	return sess, nil
}

// collectEnabledSkill records one enabled session skill and its inline body.
func collectEnabledSkill(
	root string,
	sk ChatSkillStatus,
	enabledSkills *[]string,
	skillBodies map[string]string,
	inlineExtraSkills *[]string,
) {
	if !sk.Overridden && sk.Scope != "workspace" {
		return
	}
	*enabledSkills = append(*enabledSkills, sk.ID)
	body, berr := flowcatalog.ReadSkillBody(root, sk.ID)
	if berr != nil || strings.TrimSpace(body) == "" {
		return
	}
	skillBodies[sk.ID] = body
	if sk.Overridden && sk.Scope != "workspace" {
		*inlineExtraSkills = append(
			*inlineExtraSkills,
			fmt.Sprintf("## Active Session Skill: %s\n%s", sk.ID, strings.TrimSpace(body)),
		)
	}
}

func applySessionToolsToHandle(
	ctx context.Context, handle SessionHandle, repoPath, toolsConfigJSON string,
) SessionHandle {
	state, discoveredMCP, err := resolveToolsWithDiscovery(ctx, repoPath, toolsConfigJSON, "", false)
	if err != nil {
		return handle
	}
	var enabledSkills, disabledSkills []string
	var inlineExtraSkills []string
	skillBodies := map[string]string{}
	root := ""
	if strings.TrimSpace(repoPath) != "" {
		root = connectors.FabrikRepoRootContext(ctx, strings.TrimSpace(repoPath))
	}

	for _, sk := range state.Skills {
		if handle.TurnPolicy != "" {
			// A question should not receive project workflow instructions,
			// including non-native skills inlined into the scope context.
			break
		}
		if sk.Enabled {
			collectEnabledSkill(root, sk, &enabledSkills, skillBodies, &inlineExtraSkills)
		} else if sk.Overridden {
			disabledSkills = append(disabledSkills, sk.ID)
		}
	}

	mcpOverrides := map[string]bool{}
	mcpByName := make(map[string]ChatMCPStatus, len(state.MCP))
	for _, m := range state.MCP {
		mcpByName[strings.ToLower(strings.TrimSpace(m.Name))] = m
		if strings.EqualFold(m.Name, "fabrik") {
			if m.Overridden && !m.Enabled {
				mcpOverrides[m.Name] = false
			} else if m.Overridden {
				mcpOverrides[m.Name] = m.Enabled
			}
			continue
		}
		if !m.Available {
			mcpOverrides[m.Name] = false
		} else if m.Overridden {
			mcpOverrides[m.Name] = m.Enabled
		}
	}

	runtimeMCP := make([]canvasacp.RuntimeMCPServer, 0, len(discoveredMCP))
	for _, srv := range discoveredMCP {
		effEnabled := srv.Enabled
		if st, ok := mcpByName[strings.ToLower(strings.TrimSpace(srv.Name))]; ok {
			effEnabled = st.Available && st.Enabled
		}
		runtimeMCP = append(runtimeMCP, canvasacp.RuntimeMCPServer{
			Name:      srv.Name,
			Transport: srv.Transport,
			Command:   append([]string(nil), srv.Command...),
			URL:       srv.URL,
			Env:       srv.Env,
			Headers:   srv.Headers,
			Enabled:   effEnabled,
		})
	}

	handle.EnabledSkills = enabledSkills
	handle.DisabledSkills = disabledSkills
	handle.SkillBodies = skillBodies
	handle.MCPOverrides = mcpOverrides
	handle.MCPServers = runtimeMCP

	if len(inlineExtraSkills) > 0 {
		joined := strings.Join(inlineExtraSkills, "\n\n")
		if len(joined) > 2500 {
			joined = joined[:2500] + "…"
		}
		if sc := strings.TrimSpace(handle.ScopeContext); sc != "" {
			handle.ScopeContext = sc + "\n\n" + joined
		} else {
			handle.ScopeContext = joined
		}
	}
	return handle
}
