package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

// ChatToolsConfig holds explicit per-session enable/disable overrides relative to defaults.
type ChatToolsConfig struct {
	Skills map[string]bool `json:"skills,omitempty"`
	MCP    map[string]bool `json:"mcp,omitempty"`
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
	Error          string `json:"error,omitempty"`
	Available      bool   `json:"available"`
	DefaultEnabled bool   `json:"default_enabled"`
	Enabled        bool   `json:"enabled"`
	Overridden     bool   `json:"overridden"`
}

const (
	mcpProbeTimeout = 3 * time.Second
	mcpProbeTTL     = 20 * time.Second
)

type mcpProbeResult struct {
	Error     string
	Available bool
}

type mcpProbeCacheEntry struct {
	checkedAt time.Time
	result    mcpProbeResult
}

//nolint:gochecknoglobals // probe cache is intentionally process-wide and mutex-guarded.
var (
	mcpProbeMu      sync.Mutex
	mcpProbeCache   = map[string]mcpProbeCacheEntry{}
	mcpHealthProber = defaultMCPHealthProber
)

func clearMCPProbeCache() {
	mcpProbeMu.Lock()
	defer mcpProbeMu.Unlock()
	mcpProbeCache = map[string]mcpProbeCacheEntry{}
}

func defaultMCPHealthProber(ctx context.Context, srv connectors.DiscoveredServer) error {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		if strings.EqualFold(srv.Name, "fabrik") {
			return nil
		}
		return connectors.ValidateServer(srv)
	}
	return connectors.ProbeServer(ctx, srv)
}

func summarizeMCPError(err error) string {
	if err == nil {
		return ""
	}
	line := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(err.Error(), "\r", " "), "\n", " "))
	for strings.Contains(line, "  ") {
		line = strings.ReplaceAll(line, "  ", " ")
	}
	const maxLen = 140
	runes := []rune(line)
	if len(runes) > maxLen {
		return strings.TrimSpace(string(runes[:maxLen-1])) + "…"
	}
	return line
}

func mcpServerCacheKey(srv connectors.DiscoveredServer) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(srv.Name)),
		strings.TrimSpace(srv.Transport),
		strings.TrimSpace(srv.URL),
		strings.Join(srv.Command, "\x00"),
	}, "|")
}

func probeMCPWithCache(ctx context.Context, srv connectors.DiscoveredServer) mcpProbeResult {
	key := mcpServerCacheKey(srv)
	now := time.Now()
	mcpProbeMu.Lock()
	if entry, ok := mcpProbeCache[key]; ok && now.Sub(entry.checkedAt) < mcpProbeTTL {
		mcpProbeMu.Unlock()
		return entry.result
	}
	mcpProbeMu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, mcpProbeTimeout)
	defer cancel()

	var res mcpProbeResult
	if err := mcpHealthProber(probeCtx, srv); err != nil {
		res = mcpProbeResult{
			Available: false,
			Error:     summarizeMCPError(err),
		}
	} else {
		res = mcpProbeResult{Available: true}
	}

	mcpProbeMu.Lock()
	mcpProbeCache[key] = mcpProbeCacheEntry{result: res, checkedAt: time.Now()}
	mcpProbeMu.Unlock()
	return res
}

func probeAllMCPServers(
	ctx context.Context, repoRoot string, discoveredMCP []connectors.DiscoveredServer,
) map[string]mcpProbeResult {
	targets := make([]connectors.DiscoveredServer, 0, len(discoveredMCP)+1)
	seen := map[string]bool{"fabrik": true}

	fabrikBin := canvasacp.ResolveFabrikMCPBin(repoRoot)
	targets = append(targets, connectors.DiscoveredServer{
		Name:      "fabrik",
		Transport: "stdio",
		Source:    "fabrik",
		Command:   []string{fabrikBin, "mcp"},
		Enabled:   true,
	})
	for _, srv := range discoveredMCP {
		name := strings.TrimSpace(srv.Name)
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		targets = append(targets, srv)
	}

	out := make(map[string]mcpProbeResult, len(targets))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, srv := range targets {
		wg.Add(1)
		go func(target connectors.DiscoveredServer) {
			defer wg.Done()
			res := probeMCPWithCache(ctx, target)
			mu.Lock()
			out[strings.ToLower(strings.TrimSpace(target.Name))] = res
			mu.Unlock()
		}(srv)
	}
	wg.Wait()
	return out
}

// ChatSessionToolsState is the resolved skill & MCP state for an active or draft chat session.
type ChatSessionToolsState struct {
	SessionID    string            `json:"session_id,omitempty"`
	Skills       []ChatSkillStatus `json:"skills"`
	MCP          []ChatMCPStatus   `json:"mcp"`
	HasOverrides bool              `json:"has_overrides"`
}

func parseChatToolsConfig(raw string) ChatToolsConfig {
	out := ChatToolsConfig{
		Skills: map[string]bool{},
		MCP:    map[string]bool{},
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
			out.MCP[clean] = v
		}
	}
	return out
}

func resolveSessionRepoPath(sess canvasstore.ACPSession, fallbackRepoPath string) string {
	repo := strings.TrimSpace(fallbackRepoPath)
	if repo != "" {
		return repo
	}
	if sess.BoardID == "" {
		return ""
	}
	ctx := background()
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
	ctx context.Context, repoPath, toolsConfigJSON string,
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

	discoveredMCP, err := connectors.DiscoverMCP(root)
	if err != nil {
		discoveredMCP = nil
	}
	probeResults := probeAllMCPServers(ctx, root, discoveredMCP)

	mcpOut := resolveDiscoveredMCPStatuses(cfg, discoveredMCP, probeResults, &hasOverrides)

	return ChatSessionToolsState{
		Skills:       skillsOut,
		MCP:          mcpOut,
		HasOverrides: hasOverrides,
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
	if fabAvail && hasFabOv {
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
		defEnabled := avail && srv.Enabled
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
			Available:      avail,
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
		resolvedRepo = resolveSessionRepoPath(sess, resolvedRepo)
	}
	state, _, err := resolveToolsWithDiscovery(ctx, resolvedRepo, toolsJSON)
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
	resolvedRepo := resolveSessionRepoPath(sess, repoPath)
	defaultChatStore.update(sid, func(h *SessionHandle) {
		*h = applySessionToolsToHandle(ctx, *h, resolvedRepo, sess.ToolsConfigJSON)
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
	state, discoveredMCP, err := resolveToolsWithDiscovery(ctx, repoPath, toolsConfigJSON)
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
