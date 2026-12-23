package main

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// EnsureT3MCPWiring additively wires Fabrik's MCP server into the repository's
// MCP configs so t3 sessions can reach Fabrik tools.
func (s *ChatService) EnsureT3MCPWiring(repoPath string) (*t3engine.MCPWiringStatus, error) {
	b := s.backend()
	if b == nil {
		return nil, errT3EngineNotConfigured
	}
	status, err := b.EnsureMCPWiring(strings.TrimSpace(repoPath))
	if err != nil {
		return nil, err
	}
	return &status, nil
}

func normalizeT3MCPReport(report *t3engine.T3MCPReport) {
	if report == nil {
		return
	}
	if report.Configs == nil {
		report.Configs = []t3engine.MCPConfigStatus{}
	}
	if report.AgentServers == nil {
		report.AgentServers = []t3engine.AgentMcpServer{}
	}
	if report.GatewayServers == nil {
		report.GatewayServers = []t3engine.McpGatewayServer{}
	}
	if report.StartupFailures == nil {
		report.StartupFailures = []t3engine.McpStartupFailure{}
	}
}

// InspectT3MCPWiring inspects local MCP config wiring and (when the t3 engine is
// attached) live T3 MCP server discovery and startup failures.
func (s *ChatService) InspectT3MCPWiring(repoPath string) (*t3engine.T3MCPReport, error) {
	if s == nil {
		return nil, errors.New("fabrik: chat service is not available")
	}
	repo := strings.TrimSpace(repoPath)
	b := s.backend()
	if b == nil {
		report := t3engine.T3MCPReport{
			MCPWiringStatus: t3engine.InspectFabrikMCPWiring(repo),
			EngineReachable: false,
		}
		normalizeT3MCPReport(&report)
		return &report, nil
	}
	report, err := b.InspectLiveMCP(s.bgCtx(), repo)
	if err != nil {
		return nil, err
	}
	normalizeT3MCPReport(&report)
	return &report, nil
}

// EnsureT3MCPWiringTargets additively wires Fabrik's MCP server into the
// selected project/user MCP config targets and returns a live T3 MCP report.
func (s *ChatService) EnsureT3MCPWiringTargets(repoPath string, targetKinds []string) (*t3engine.T3MCPReport, error) {
	if s == nil {
		return nil, errors.New("fabrik: chat service is not available")
	}
	repo := strings.TrimSpace(repoPath)
	b := s.backend()
	var (
		report t3engine.T3MCPReport
		err    error
	)
	if b != nil {
		report, err = b.EnsureMCPTargets(s.bgCtx(), repo, targetKinds)
	} else {
		var wiring t3engine.MCPWiringStatus
		wiring, err = t3engine.EnsureFabrikMCPTargets(repo, targetKinds)
		report = t3engine.T3MCPReport{
			MCPWiringStatus: wiring,
			EngineReachable: false,
		}
	}
	normalizeT3MCPReport(&report)
	if s.emit != nil {
		s.emit.Emit(t3engine.EventEngineStatus, s.t3StatusInfo(repo))
	}
	if err != nil {
		return nil, err
	}
	return &report, nil
}

// t3SessionTools resolves a t3 thread's skills/MCP tool catalog. It reads the
// thread's tools_config_json from the Fabrik overlay store, merges live T3 MCP
// servers/startup failures, and applies session overrides.
func (s *ChatService) t3SessionTools(
	b *t3engine.Backend,
	sessionID, repoPath string,
) (*canvasapi.ChatSessionToolsState, error) {
	sid := strings.TrimSpace(sessionID)
	toolsJSON := "{}"
	resolvedRepo := strings.TrimSpace(repoPath)
	if sid != "" && b != nil {
		if store := b.MetaStore(); store != nil {
			if meta, err := store.Get(sid); err == nil {
				if trimmed := strings.TrimSpace(meta.ToolsConfigJSON); trimmed != "" {
					toolsJSON = trimmed
				}
				if resolvedRepo == "" {
					resolvedRepo = strings.TrimSpace(meta.RepoPath)
				}
				if resolvedRepo == "" && strings.TrimSpace(meta.BoardID) != "" {
					resolvedRepo = s.ensureSessionBoardRepo(meta.BoardID)
				}
			}
		}
		if resolvedRepo == "" {
			if sess, err := b.GetSession(s.bgCtx(), sid); err == nil && sess != nil {
				resolvedRepo = s.ensureSessionBoardRepo(sess.BoardID)
			}
		}
	}
	state, err := canvasapi.ChatSessionToolCatalog("", resolvedRepo)
	if err != nil {
		return nil, err
	}
	state.SessionID = sid
	if state.Skills == nil {
		state.Skills = []canvasapi.ChatSkillStatus{}
	}
	if state.MCP == nil {
		state.MCP = []canvasapi.ChatMCPStatus{}
	}

	if b != nil {
		if report, rerr := b.InspectLiveMCP(s.bgCtx(), resolvedRepo); rerr == nil {
			mergeLiveT3MCP(&state, report)
		}
	}

	var cfg struct {
		Skills         map[string]bool   `json:"skills"`
		MCP            map[string]bool   `json:"mcp"`
		SubagentModels map[string]string `json:"subagent_models"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(toolsJSON)), &cfg) != nil {
		return &state, nil
	}
	for i := range state.Skills {
		sk := &state.Skills[i]
		if ov, ok := cfg.Skills[sk.ID]; ok {
			sk.Enabled = ov
			sk.Overridden = ov != sk.DefaultEnabled
			if sk.Overridden {
				state.HasOverrides = true
			}
		}
	}
	for i := range state.MCP {
		m := &state.MCP[i]
		ov, ok := cfg.MCP[m.Name]
		if !ok {
			continue
		}
		if strings.EqualFold(m.Name, "fabrik") && !ov {
			m.Enabled = false
			m.Overridden = true
			state.HasOverrides = true
			continue
		}
		if !m.Available {
			continue
		}
		m.Enabled = ov
		m.Overridden = ov != m.DefaultEnabled
		if m.Overridden {
			state.HasOverrides = true
		}
	}
	if len(cfg.SubagentModels) > 0 {
		state.HasOverrides = true
	}
	return &state, nil
}

func mergeLiveT3MCP(state *canvasapi.ChatSessionToolsState, report t3engine.T3MCPReport) {
	if state == nil {
		return
	}
	idxByName := make(map[string]int, len(state.MCP))
	for i, m := range state.MCP {
		key := strings.ToLower(strings.TrimSpace(m.Name))
		if key != "" {
			idxByName[key] = i
		}
	}
	for _, srv := range report.AgentServers {
		name := strings.TrimSpace(srv.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		transport := "stdio"
		if srv.Transport != nil && strings.TrimSpace(srv.Transport.Type) != "" {
			transport = strings.TrimSpace(srv.Transport.Type)
		}
		configPath := ""
		source := "t3-agent"
		if len(srv.Sources) > 0 {
			configPath = strings.TrimSpace(srv.Sources[0].File)
			if src := strings.TrimSpace(srv.Sources[0].Agent); src != "" {
				source = "t3:" + src
			} else if drv := strings.TrimSpace(srv.Sources[0].Driver); drv != "" {
				source = "t3:" + drv
			}
		}
		if idx, ok := idxByName[key]; ok {
			state.MCP[idx].Available = true
			state.MCP[idx].Enabled = true
			if state.MCP[idx].ConfigPath == "" && configPath != "" {
				state.MCP[idx].ConfigPath = configPath
			}
			continue
		}
		idxByName[key] = len(state.MCP)
		state.MCP = append(state.MCP, canvasapi.ChatMCPStatus{
			Name:           name,
			Transport:      transport,
			Source:         source,
			ConfigPath:     configPath,
			Available:      true,
			DefaultEnabled: true,
			Enabled:        true,
		})
	}
	for _, gw := range report.GatewayServers {
		name := strings.TrimSpace(gw.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		unavail := strings.TrimSpace(gw.Unavailable)
		if idx, ok := idxByName[key]; ok {
			state.MCP[idx].Available = true
			state.MCP[idx].Enabled = true
			if state.MCP[idx].Error == "" && unavail != "" {
				state.MCP[idx].Error = unavail
			}
			continue
		}
		idxByName[key] = len(state.MCP)
		state.MCP = append(state.MCP, canvasapi.ChatMCPStatus{
			Name:           name,
			Transport:      "gateway",
			Source:         "t3-gateway",
			Error:          unavail,
			Available:      true,
			DefaultEnabled: true,
			Enabled:        true,
		})
	}
	for _, fail := range report.StartupFailures {
		name := strings.TrimSpace(fail.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		errMsg := strings.TrimSpace(fail.Error)
		if errMsg == "" {
			errMsg = strings.TrimSpace(fail.Message)
		}
		if errMsg == "" {
			errMsg = "MCP server startup failed"
		}
		if idx, ok := idxByName[key]; ok {
			state.MCP[idx].Error = errMsg
			continue
		}
		source := "t3"
		if defBy := strings.TrimSpace(fail.DefinedBy); defBy != "" {
			source = "t3-" + defBy
		}
		idxByName[key] = len(state.MCP)
		state.MCP = append(state.MCP, canvasapi.ChatMCPStatus{
			Name:           name,
			Transport:      "stdio",
			Source:         source,
			Error:          errMsg,
			Available:      false,
			DefaultEnabled: true,
			Enabled:        false,
		})
	}
}
