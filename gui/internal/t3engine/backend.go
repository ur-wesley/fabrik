package t3engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// Event names emitted by Backend through the events.Emitter seam. They match
// the existing Fabrik ChatService event payloads consumed by the frontend.
const (
	EventChatSessionCreated = "canvas-chat-session-created"
	EventChatPatch          = "canvas-chat-patch"
	EventChatDone           = "canvas-chat-done"
	EventChatError          = "canvas-chat-error"
)

// BackendConfig configures a Backend. Supervisor, Meta and Emitter may be nil
// for read-only or test usage; observed methods return descriptive errors.
type BackendConfig struct {
	Supervisor        *Supervisor
	Meta              *MetaStore
	Emitter           events.Emitter
	OnWorktreeRelease func(worktreePath string)
	ResolveBoardRepo  func(boardID string) (string, error)
	// Endpoint optionally pins a static engine endpoint, bypassing the
	// supervisor. Tests use it to point a Backend at a fake t3 server.
	Endpoint *Endpoint
}

// FullEngineStatus combines the supervisor process snapshot with Fabrik's MCP
// wiring inspection for a repository.
type FullEngineStatus struct {
	EngineStatus
	MCP      MCPWiringStatus `json:"mcp"`
	MCPWired bool            `json:"mcpWired"`
}

// StartSessionInput carries the fields needed to create a new t3 thread with
// Fabrik's overlay metadata.
type StartSessionInput struct {
	BoardID         string `json:"board_id"`
	RepoPath        string `json:"repo_path,omitempty"`
	Title           string `json:"title,omitempty"`
	Provider        string `json:"provider"`
	Model           string `json:"model,omitempty"`
	ScopeJSON       string `json:"scope_json,omitempty"`
	ToolsConfigJSON string `json:"tools_config_json,omitempty"`
	Agent           string `json:"agent,omitempty"`
	ThinkingLevel   string `json:"thinking_level,omitempty"`
	AccessMode      string `json:"access_mode,omitempty"`
}

// ChatSessionCreatedEvent mirrors the frontend canvas-chat-session-created
// payload.
type ChatSessionCreatedEvent struct {
	SessionID string `json:"session_id"`
	BoardID   string `json:"board_id,omitempty"`
	RepoPath  string `json:"repo_path,omitempty"`
	Title     string `json:"title,omitempty"`
	Provider  string `json:"provider"`
}

// ChatPatchEvent mirrors the frontend canvas-chat-patch payload.
type ChatPatchEvent struct {
	SessionID string               `json:"session_id"`
	TurnID    string               `json:"turn_id"`
	BoardID   string               `json:"board_id,omitempty"`
	RepoPath  string               `json:"repo_path,omitempty"`
	Title     string               `json:"title,omitempty"`
	Event     canvasapi.PatchEvent `json:"event"`
	Index     int                  `json:"index"`
}

// ChatDoneEvent mirrors the frontend canvas-chat-done payload.
type ChatDoneEvent struct {
	SessionID string   `json:"session_id"`
	TurnID    string   `json:"turn_id"`
	BoardID   string   `json:"board_id,omitempty"`
	RepoPath  string   `json:"repo_path,omitempty"`
	Title     string   `json:"title,omitempty"`
	Replies   []string `json:"replies"`
}

// ChatErrorEvent mirrors the frontend canvas-chat-error payload.
type ChatErrorEvent struct {
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
	BoardID   string `json:"board_id,omitempty"`
	RepoPath  string `json:"repo_path,omitempty"`
	Title     string `json:"title,omitempty"`
	Error     string `json:"error"`
	Rejected  bool   `json:"rejected"`
}

// ActiveSession describes one chat with an in-flight turn.
type ActiveSession struct {
	SessionID string    `json:"session_id"`
	BoardID   string    `json:"board_id"`
	RepoPath  string    `json:"repo_path"`
	Title     string    `json:"title"`
	Provider  string    `json:"provider"`
	StartedAt time.Time `json:"started_at"`
}

// ChatSendResult is an alias for canvasapi.ChatSendOut so callers that use the
// design-document name keep a stable local type.
type ChatSendResult = canvasapi.ChatSendOut

// Backend is the stateful, concurrency-safe adapter over the supervised t3
// WebSocket RPC server, Fabrik's metadata overlay and the event emitter.
type Backend struct {
	cfg     BackendConfig
	emitter events.Emitter

	connMu    sync.Mutex
	rpc       *RPCClient
	override  *Endpoint
	closed    atomic.Bool
	closeOnce sync.Once
	closeErr  error

	projectsMu sync.Mutex
	projects   map[string]string

	turnsMu     sync.Mutex
	activeTurns map[string]*activeTurn
	lastTurns   map[string]*activeTurn
}

// NewBackend constructs a Backend. Connections are opened lazily on the first
// RPC by ensureConnected.
func NewBackend(cfg BackendConfig) *Backend {
	if cfg.Emitter == nil {
		cfg.Emitter = events.Nop()
	}
	b := &Backend{
		cfg:         cfg,
		emitter:     cfg.Emitter,
		rpc:         NewRPCClient(),
		projects:    map[string]string{},
		activeTurns: map[string]*activeTurn{},
		lastTurns:   map[string]*activeTurn{},
	}
	if cfg.Endpoint != nil {
		ep := *cfg.Endpoint
		b.override = &ep
	}
	return b
}

// EngineState reports the supervisor's current lifecycle state, or "" when no
// supervisor is configured (for example a statically pinned endpoint).
func (b *Backend) EngineState() EngineState {
	if b == nil || b.cfg.Supervisor == nil {
		return ""
	}
	return b.cfg.Supervisor.Status().State
}

// Supervisor returns the configured supervisor, or nil when the backend has a
// statically pinned endpoint.
func (b *Backend) Supervisor() *Supervisor {
	if b == nil {
		return nil
	}
	return b.cfg.Supervisor
}

// ShellSnapshot fetches a fresh active shell snapshot over the RPC connection.
func (b *Backend) ShellSnapshot(ctx context.Context) (*ShellSnapshot, error) {
	return b.shellSnapshot(ctx)
}

// MetaStore returns the configured Fabrik metadata overlay store, or nil when
// none is configured.
func (b *Backend) MetaStore() *MetaStore {
	if b == nil {
		return nil
	}
	return b.cfg.Meta
}

// Close releases the RPC connection, metadata store and supervised engine. It
// is idempotent.
func (b *Backend) Close() error {
	b.closeOnce.Do(func() {
		b.closed.Store(true)
		b.cancelAllActiveTurns()
		var errs []error
		if b.rpc != nil {
			if err := b.rpc.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		if b.cfg.Supervisor != nil {
			if err := b.cfg.Supervisor.Stop(); err != nil {
				errs = append(errs, err)
			}
		}
		if b.cfg.Meta != nil {
			if err := b.cfg.Meta.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		b.closeErr = errors.Join(errs...)
	})
	return b.closeErr
}

func (b *Backend) emit(name string, data any) {
	if b.emitter != nil {
		b.emitter.Emit(name, data)
	}
}

func (b *Backend) endpoint(ctx context.Context) (Endpoint, error) {
	if b.override != nil {
		return *b.override, nil
	}
	if b.cfg.Supervisor == nil {
		return Endpoint{}, errors.New("t3engine: supervisor is not configured")
	}
	return b.cfg.Supervisor.EnsureRunning(ctx)
}

func (b *Backend) ensureConnected(ctx context.Context) error {
	b.connMu.Lock()
	defer b.connMu.Unlock()
	if b.closed.Load() {
		return errors.New("t3engine: backend is closed")
	}
	if b.rpc.IsConnected() {
		return nil
	}
	ep, err := b.endpoint(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(ep.WSURL) == "" {
		return errors.New("t3engine: t3 endpoint has no websocket URL")
	}
	if err := b.rpc.Connect(ctx, ep.WSURL, ep.Token); err != nil {
		return err
	}
	return nil
}

// rpcCall performs a unary RPC, reconnecting once when the socket was not
// connected or dropped between calls. t3 commands carry a client-generated
// commandId, so a retried dispatch is idempotent on the server.
func (b *Backend) rpcCall(ctx context.Context, method string, payload any, out any) error {
	if err := b.ensureConnected(ctx); err != nil {
		return err
	}
	err := b.rpc.Call(ctx, method, payload, out)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if !errors.Is(err, ErrNotConnected) && !errors.Is(err, ErrConnectionLost) {
		return err
	}
	if rerr := b.ensureConnected(ctx); rerr != nil {
		return err
	}
	return b.rpc.Call(ctx, method, payload, out)
}

func (b *Backend) rpcSubscribe(
	ctx context.Context,
	method string,
	payload any,
	onItem func(raw json.RawMessage) error,
) error {
	if err := b.ensureConnected(ctx); err != nil {
		return err
	}
	return b.rpc.Subscribe(ctx, method, payload, onItem)
}

// EngineStatus combines supervisor state with Fabrik MCP wiring inspection.
func (b *Backend) EngineStatus(repoPath string) FullEngineStatus {
	var st EngineStatus
	if b.cfg.Supervisor != nil {
		st = b.cfg.Supervisor.Status()
	}
	mcp := InspectFabrikMCPWiring(repoPath)
	return FullEngineStatus{EngineStatus: st, MCP: mcp, MCPWired: mcp.Wired}
}

// RestartEngine restarts the supervised t3 server and drops the old RPC
// connection so the next call reconnects to the new endpoint.
func (b *Backend) RestartEngine(ctx context.Context) error {
	if b.cfg.Supervisor == nil {
		return errors.New("t3engine: supervisor is not configured")
	}
	if b.rpc != nil {
		_ = b.rpc.Close()
	}
	return b.cfg.Supervisor.Restart(ctx)
}

// UpdateEngineConfig updates the supervised t3 server's BaseDir and BinaryPath,
// closes the existing RPC connection, and starts/adopts with the new config.
func (b *Backend) UpdateEngineConfig(ctx context.Context, baseDir, binaryPath string) error {
	if b.cfg.Supervisor == nil {
		return errors.New("t3engine: supervisor is not configured")
	}
	if b.rpc != nil {
		_ = b.rpc.Close()
	}
	return b.cfg.Supervisor.UpdateConfig(ctx, baseDir, binaryPath)
}

// InstallOrUpdateEngine installs or updates the t3 binary.
func (b *Backend) InstallOrUpdateEngine(ctx context.Context) (InstallResult, error) {
	if b.cfg.Supervisor == nil {
		return InstallResult{}, errors.New("t3engine: supervisor is not configured")
	}
	return b.cfg.Supervisor.InstallOrUpdate(ctx)
}

// EnsureMCPWiring additively wires `fabrik mcp` into the repository's MCP
// configs.
func (b *Backend) EnsureMCPWiring(repoPath string) (MCPWiringStatus, error) {
	return EnsureFabrikMCPConfig(repoPath)
}

func (b *Backend) canQueryLiveEngine() bool {
	if b == nil || b.closed.Load() {
		return false
	}
	if b.override != nil {
		return true
	}
	if b.cfg.Supervisor == nil {
		return false
	}
	return b.cfg.Supervisor.Status().State != StateNotInstalled
}

// InspectLiveMCP inspects local MCP config wiring for repoPath and best-effort
// queries the running T3 server for agent MCP servers, gateway servers, and
// provider MCP startup failures.
func (b *Backend) InspectLiveMCP(ctx context.Context, repoPath string) (T3MCPReport, error) {
	wiring := InspectFabrikMCPWiring(repoPath)
	if wiring.Configs == nil {
		wiring.Configs = []MCPConfigStatus{}
	}
	report := T3MCPReport{
		MCPWiringStatus: wiring,
		AgentServers:    []AgentMcpServer{},
		GatewayServers:  []McpGatewayServer{},
		StartupFailures: []McpStartupFailure{},
	}
	if !b.canQueryLiveEngine() {
		return report, nil
	}

	var agentResp AgentMcpServers
	if err := b.rpcCall(ctx, MethodToolsAgentMcpServers, map[string]any{}, &agentResp); err == nil {
		report.EngineReachable = true
		if len(agentResp.Servers) > 0 {
			report.AgentServers = agentResp.Servers
		}
	}

	var gwResp McpGatewayServers
	if err := b.rpcCall(ctx, MethodMcpGatewayServers, map[string]any{}, &gwResp); err == nil {
		report.EngineReachable = true
		report.GatewayEnabled = gwResp.Enabled
		if len(gwResp.Servers) > 0 {
			report.GatewayServers = gwResp.Servers
		}
	}

	if cfg, err := b.getConfig(ctx); err == nil && cfg != nil {
		report.EngineReachable = true
		for _, p := range cfg.Providers {
			if len(p.McpStartupFailures) > 0 {
				report.StartupFailures = append(report.StartupFailures, p.McpStartupFailures...)
			}
		}
	}

	for _, srv := range report.AgentServers {
		if strings.EqualFold(strings.TrimSpace(srv.Name), "fabrik") {
			report.FabrikDetectedByT3 = true
			break
		}
	}
	if !report.FabrikDetectedByT3 {
		for _, srv := range report.GatewayServers {
			if strings.EqualFold(strings.TrimSpace(srv.Name), "fabrik") {
				report.FabrikDetectedByT3 = true
				break
			}
		}
	}
	return report, nil
}

// EnsureMCPTargets wires the requested MCP config targets (defaulting to
// project targets when targetKinds is empty) and returns a live T3 MCP report.
func (b *Backend) EnsureMCPTargets(
	ctx context.Context,
	repoPath string,
	targetKinds []string,
) (T3MCPReport, error) {
	wiring, err := EnsureFabrikMCPTargets(repoPath, targetKinds)
	if wiring.Configs == nil {
		wiring.Configs = []MCPConfigStatus{}
	}
	if err != nil {
		return T3MCPReport{
			MCPWiringStatus: wiring,
			AgentServers:    []AgentMcpServer{},
			GatewayServers:  []McpGatewayServer{},
			StartupFailures: []McpStartupFailure{},
		}, err
	}
	return b.InspectLiveMCP(ctx, repoPath)
}

func (b *Backend) getConfig(ctx context.Context) (*ServerConfig, error) {
	var cfg ServerConfig
	if err := b.rpcCall(ctx, MethodServerGetConfig, map[string]any{}, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// GetServerSettings fetches T3's native server settings via server.getSettings.
func (b *Backend) GetServerSettings(ctx context.Context) (T3ServerSettings, error) {
	var out T3ServerSettings
	if err := b.rpcCall(ctx, MethodServerGetSettings, map[string]any{}, &out); err != nil {
		return T3ServerSettings{}, err
	}
	return out, nil
}

// UpdateServerSettings applies a partial patch via server.updateSettings and
// returns the updated settings.
func (b *Backend) UpdateServerSettings(
	ctx context.Context,
	patch T3ServerSettingsPatch,
) (T3ServerSettings, error) {
	var out T3ServerSettings
	if err := b.rpcCall(ctx, MethodServerUpdateSettings, map[string]any{"patch": patch}, &out); err != nil {
		return T3ServerSettings{}, err
	}
	return out, nil
}

func (b *Backend) getMeta(threadID string) (*ThreadMeta, error) {
	if b.cfg.Meta == nil {
		return nil, nil
	}
	meta, err := b.cfg.Meta.Get(threadID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &meta, nil
}

func (b *Backend) updateMeta(threadID string, mutate func(*ThreadMeta)) (ThreadMeta, error) {
	if b.cfg.Meta == nil {
		return ThreadMeta{}, errors.New("t3engine: meta store is not configured")
	}
	meta := ThreadMeta{
		T3ThreadID:      strings.TrimSpace(threadID),
		ScopeJSON:       DefaultRepoJSON,
		ToolsConfigJSON: DefaultRepoJSON,
		FlowJSON:        DefaultRepoJSON,
		Agent:           DefaultAgent,
		ThinkingLevel:   DefaultThinkingLevel,
		AccessMode:      DefaultAccessMode,
	}
	if existing, err := b.cfg.Meta.Get(threadID); err == nil {
		meta = existing
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ThreadMeta{}, err
	}
	if mutate != nil {
		mutate(&meta)
	}
	meta.T3ThreadID = strings.TrimSpace(threadID)
	meta.UpdatedAt = metaNow()
	meta = normalizeThreadMeta(meta)
	if err := b.cfg.Meta.Upsert(meta); err != nil {
		return ThreadMeta{}, err
	}
	return meta, nil
}

func normalizeJSONDocument(raw, fallback string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback, nil
	}
	if !json.Valid([]byte(trimmed)) {
		return "", errors.New("t3engine: value is not valid JSON")
	}
	return trimmed, nil
}

func normalizeRepoKey(p string) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	if abs, err := filepath.Abs(s); err == nil {
		s = abs
	}
	s = filepath.Clean(s)
	if resolved, err := filepath.EvalSymlinks(s); err == nil && strings.TrimSpace(resolved) != "" {
		s = filepath.Clean(resolved)
	}
	s = filepath.ToSlash(s)
	if runtime.GOOS == "windows" {
		s = strings.ToLower(s)
	}
	return s
}

func sameRepoPath(a, b string) bool {
	ka, kb := normalizeRepoKey(a), normalizeRepoKey(b)
	return ka != "" && ka == kb
}

func (b *Backend) cacheProject(key, id string) {
	if id == "" {
		return
	}
	b.projectsMu.Lock()
	b.projects[key] = id
	b.projectsMu.Unlock()
}

func (b *Backend) cachedProject(key string) string {
	b.projectsMu.Lock()
	defer b.projectsMu.Unlock()
	return b.projects[key]
}

func (b *Backend) ensureScratchProject(ctx context.Context) (string, error) {
	const key = ""
	if id := b.cachedProject(key); id != "" {
		return id, nil
	}
	var out struct {
		ProjectID string `json:"projectId"`
	}
	if err := b.rpcCall(ctx, MethodProjectsEnsureScratch, map[string]any{}, &out); err != nil {
		return "", err
	}
	id := strings.TrimSpace(out.ProjectID)
	if id == "" {
		return "", errors.New("t3engine: projects.ensureScratch returned an empty project id")
	}
	b.cacheProject(key, id)
	return id, nil
}

// EnsureProject resolves repoPath to a t3 ProjectId, creating the project when
// necessary. An empty repoPath resolves to t3's scratch project.
func (b *Backend) EnsureProject(ctx context.Context, repoPath string) (string, error) {
	repo := strings.TrimSpace(repoPath)
	key := normalizeRepoKey(repo)
	if id := b.cachedProject(key); id != "" {
		return id, nil
	}
	if repo == "" {
		return b.ensureScratchProject(ctx)
	}
	if snap, err := b.shellSnapshot(ctx); err == nil {
		for _, p := range snap.Projects {
			if sameRepoPath(p.WorkspaceRoot, repo) {
				b.cacheProject(key, p.ID)
				return p.ID, nil
			}
		}
	}
	projectID := uuid.NewString()
	payload := map[string]any{
		"type":                         "project.create",
		"commandId":                    uuid.NewString(),
		"projectId":                    projectID,
		"title":                        defaultProjectTitle(repo),
		"workspaceRoot":                repo,
		"createWorkspaceRootIfMissing": false,
	}
	var out ProjectShell
	if err := b.rpcCall(ctx, MethodProjectsMutate, payload, &out); err != nil {
		return "", err
	}
	if id := strings.TrimSpace(out.ID); id != "" {
		projectID = id
	}
	b.cacheProject(key, projectID)
	return projectID, nil
}

func defaultProjectTitle(repoPath string) string {
	base := strings.TrimSpace(filepath.Base(filepath.Clean(repoPath)))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "Project"
	}
	return base
}

// dispatch sends one OrchestrationV2Command with a fresh commandId.
func (b *Backend) dispatch(ctx context.Context, cmd map[string]any) error {
	if id, _ := cmd["commandId"].(string); strings.TrimSpace(id) == "" {
		cmd["commandId"] = uuid.NewString()
	}
	var out struct {
		Sequence int `json:"sequence"`
	}
	return b.rpcCall(ctx, MethodOrchestrationDispatchCommand, cmd, &out)
}
