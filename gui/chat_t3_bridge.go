package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/settingsfile"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// T3EngineStatusInfo is the Wails-facing engine status snapshot. JSON tags
// mirror T3EngineStatusView in the settings T3 engine card.
type T3EngineStatusInfo struct {
	State            string `json:"state"`              // "running" | "starting" | "stopped" | "not_installed" | "error"
	BinaryPath       string `json:"binary_path"`        // resolved t3 binary path
	Version          string `json:"version"`            // version reported by the running engine
	PinnedVersion    string `json:"pinned_version"`     // version expected by this build
	ProtocolVersion  int    `json:"protocol_version"`   // orchestration protocol version
	BaseDir          string `json:"base_dir"`           // engine state directory
	Port             int    `json:"port"`               // local engine port
	Origin           string `json:"origin"`             // local engine origin URL
	Attached         bool   `json:"attached"`           // whether attached to an external t3 serve
	ConfigBaseDir    string `json:"config_base_dir"`    // configured ChatEngine.BaseDir in settings.toml
	ConfigBinaryPath string `json:"config_binary_path"` // configured ChatEngine.BinaryPath in settings.toml
	LastError        string `json:"last_error"`         // last engine error, if any
	CrashCount       int    `json:"crash_count"`        // recent engine crashes
	MCPWired         bool   `json:"mcp_wired"`          // whether Fabrik MCP is wired for the repo
}

var (
	errT3EngineNotConfigured = errors.New("fabrik: t3 engine is not configured")
	errT3EngineNotInstalled  = errors.New("fabrik: t3code engine is not installed; install it in Settings -> Providers")
)

// SetT3Backend attaches (or replaces) the t3 engine backend. It is a
// startup/test seam, not a remote RPC.
//
//wails:ignore
func (s *ChatService) SetT3Backend(backend *t3engine.Backend) {
	if s == nil {
		return
	}
	s.engineMu.Lock()
	s.t3 = backend
	s.engineMu.Unlock()
}

func (s *ChatService) backend() *t3engine.Backend {
	if s == nil {
		return nil
	}
	s.engineMu.RLock()
	b := s.t3
	s.engineMu.RUnlock()
	return b
}

func (s *ChatService) settings() *settingsfile.Store {
	if s == nil {
		return nil
	}
	s.engineMu.RLock()
	st := s.settingsStore
	s.engineMu.RUnlock()
	return st
}

// requireT3 returns the configured t3 backend or an explicit error if the
// backend is unconfigured or not installed.
func (s *ChatService) requireT3() (*t3engine.Backend, error) {
	b := s.backend()
	if b == nil {
		return nil, errT3EngineNotConfigured
	}
	if b.EngineState() == t3engine.StateNotInstalled {
		return nil, errT3EngineNotInstalled
	}
	return b, nil
}

// t3Emitter wraps target so T3 stream events also trigger host-side side
// effects such as live Home refresh after fabrik_exec tool calls.
func (s *ChatService) t3Emitter(target events.Emitter) events.Emitter {
	if target == nil {
		return events.Nop()
	}
	return events.Func(func(name string, data any) {
		target.Emit(name, data)
		if name != t3engine.EventChatPatch {
			return
		}
		var ev CanvasPatchEvent
		switch p := data.(type) {
		case t3engine.ChatPatchEvent:
			ev = p.Event
		case *t3engine.ChatPatchEvent:
			if p == nil {
				return
			}
			ev = p.Event
		case CanvasChatPatchEvent:
			ev = p.Event
		case *CanvasChatPatchEvent:
			if p == nil {
				return
			}
			ev = p.Event
		default:
			return
		}
		if ev.Kind == homeToolEndKind && isHomeExecTool(ev.Tool) {
			homeEmit := target
			if s != nil && s.emit != nil {
				homeEmit = s.emit
			}
			homeEmit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
		}
	})
}

func (s *ChatService) configuredEngineFields() (baseDir, binaryPath string) {
	store := s.settings()
	if store == nil {
		return "", ""
	}
	cfg, err := store.LoadOrInit()
	if err != nil {
		return "", ""
	}
	return strings.TrimSpace(cfg.ChatEngine.BaseDir), strings.TrimSpace(cfg.ChatEngine.BinaryPath)
}

func (s *ChatService) t3StatusInfo(repoPath string) *T3EngineStatusInfo {
	if s == nil {
		return &T3EngineStatusInfo{
			State:           string(t3engine.StateNotInstalled),
			PinnedVersion:   t3engine.PinnedT3Version,
			ProtocolVersion: t3engine.OrchestrationProtocolVersion,
		}
	}
	repo := strings.TrimSpace(repoPath)
	b := s.backend()
	if b == nil {
		cfgBase, cfgBin := s.configuredEngineFields()
		return &T3EngineStatusInfo{
			State:            string(t3engine.StateNotInstalled),
			PinnedVersion:    t3engine.PinnedT3Version,
			ProtocolVersion:  t3engine.OrchestrationProtocolVersion,
			ConfigBaseDir:    cfgBase,
			ConfigBinaryPath: cfgBin,
		}
	}
	full := b.EngineStatus(repo)
	return s.t3StatusInfoFromEngine(full.EngineStatus, repo)
}

func (s *ChatService) t3StatusInfoFromEngine(st t3engine.EngineStatus, repoPath string) *T3EngineStatusInfo {
	cfgBase, cfgBin := s.configuredEngineFields()
	info := &T3EngineStatusInfo{
		State:            string(st.State),
		BinaryPath:       st.BinaryPath,
		Version:          st.Version,
		PinnedVersion:    st.PinnedVersion,
		ProtocolVersion:  st.ProtocolVersion,
		BaseDir:          st.BaseDir,
		Port:             st.Port,
		Origin:           st.Origin,
		Attached:         st.Attached,
		ConfigBaseDir:    cfgBase,
		ConfigBinaryPath: cfgBin,
		LastError:        st.LastError,
		CrashCount:       st.CrashCount,
	}
	if info.State == "" {
		info.State = string(t3engine.StateStopped)
	}
	if info.PinnedVersion == "" {
		info.PinnedVersion = t3engine.PinnedT3Version
	}
	if info.ProtocolVersion == 0 {
		info.ProtocolVersion = t3engine.OrchestrationProtocolVersion
	}
	if s != nil && s.backend() != nil {
		info.MCPWired = t3engine.InspectFabrikMCPWiring(strings.TrimSpace(repoPath)).Wired
	}
	return info
}

// T3EngineStatus reports the local t3 engine status for the settings card.
func (s *ChatService) T3EngineStatus(repoPath string) (*T3EngineStatusInfo, error) {
	if s == nil {
		return nil, errors.New("fabrik: chat service is not available")
	}
	return s.t3StatusInfo(repoPath), nil
}

// UpdateT3EngineConfig persists ChatEngine.BaseDir and ChatEngine.BinaryPath to
// settings.toml, reconfigures the supervised t3 engine, emits t3-engine-status,
// and returns the updated status snapshot.
func (s *ChatService) UpdateT3EngineConfig(baseDir, binaryPath string) (*T3EngineStatusInfo, error) {
	if s == nil {
		return nil, errors.New("fabrik: chat service is not available")
	}
	b := s.backend()
	if b == nil {
		return nil, errT3EngineNotConfigured
	}
	trimmedBase := strings.TrimSpace(baseDir)
	trimmedBin := strings.TrimSpace(binaryPath)

	if store := s.settings(); store != nil {
		cfg, lerr := store.LoadOrInit()
		if lerr != nil {
			cfg = settingsfile.DefaultUserSettings()
		}
		cfg.ChatEngine.BaseDir = trimmedBase
		cfg.ChatEngine.BinaryPath = trimmedBin
		if _, serr := store.Save(cfg); serr != nil {
			return nil, fmt.Errorf("fabrik: persist t3 engine config: %w", serr)
		}
	}

	err := b.UpdateEngineConfig(s.bgCtx(), trimmedBase, trimmedBin)
	info := s.t3StatusInfo("")
	if s.emit != nil {
		s.emit.Emit(t3engine.EventEngineStatus, info)
	}
	if err != nil {
		return nil, err
	}
	return info, nil
}

// RestartT3Engine restarts the supervised local t3 engine and returns the
// updated status snapshot.
func (s *ChatService) RestartT3Engine() (*T3EngineStatusInfo, error) {
	b := s.backend()
	if b == nil {
		return nil, errT3EngineNotConfigured
	}
	if err := b.RestartEngine(s.bgCtx()); err != nil {
		return nil, err
	}
	return s.t3StatusInfo(""), nil
}

// InstallOrUpdateT3Engine installs or updates the t3 binary and returns the
// installer result.
func (s *ChatService) InstallOrUpdateT3Engine() (*t3engine.InstallResult, error) {
	b := s.backend()
	if b == nil {
		return nil, errT3EngineNotConfigured
	}
	res, err := b.InstallOrUpdateEngine(s.bgCtx())
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// RefreshT3Providers triggers a live provider re-probe in t3 and returns the
// updated provider discovery cards.
func (s *ChatService) RefreshT3Providers() ([]CanvasACPDiscovery, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	if err := b.RefreshProviders(s.bgCtx()); err != nil {
		return nil, err
	}
	return sliceResult(b.ACPDiscovery(s.bgCtx()))
}

// GetT3ServerSettings fetches t3's native server settings.
func (s *ChatService) GetT3ServerSettings() (*t3engine.T3ServerSettings, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return derefResult(b.GetServerSettings(s.bgCtx()))
}

// UpdateT3ServerSettings applies a partial patch to t3's native server settings.
func (s *ChatService) UpdateT3ServerSettings(patch t3engine.T3ServerSettingsPatch) (*t3engine.T3ServerSettings, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return derefResult(b.UpdateServerSettings(s.bgCtx(), patch))
}

// SetPinned pins or unpins a t3 thread.
func (s *ChatService) SetPinned(sessionID string, pinned bool) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.SetPinned(s.bgCtx(), sessionID, pinned)
}

// MarkVisited marks a t3 thread as visited/opened.
func (s *ChatService) MarkVisited(sessionID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.MarkVisited(s.bgCtx(), sessionID)
}
