package canvasacp

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

type runtimeSlot struct {
	dir       string
	workspace string
	env       []string
}

type openCodeSessionState struct {
	lastAgent    string
	lastModelKey string
}

type activeTurn struct {
	cancel    context.CancelFunc
	resetIdle func()
}

// OpenCodeAdapter is an ACPProvider that shells out to the opencode CLI.
type OpenCodeAdapter struct {
	runner       exec.Runner
	sessionWork  map[string]string
	cancelled    map[string]bool
	active       map[string]*activeTurn
	runtime      map[string]runtimeSlot
	servers      map[string]*openCodeServerClient
	sessions     map[string]SessionHandle
	sessionState map[string]openCodeSessionState
	stopReaper   chan struct{}
	opts         AdapterOptions
	nextID       int
	mu           sync.Mutex
	useServe     bool
	reaperTimer  bool
}

// NewOpenCodeAdapter builds an adapter around runner (OSRunner when nil).
func NewOpenCodeAdapter(runner exec.Runner) *OpenCodeAdapter {
	return NewOpenCodeAdapterWithOptions(runner, AdapterOptions{})
}

// NewOpenCodeAdapterWithOptions builds an adapter with binary/args/env overrides.
func NewOpenCodeAdapterWithOptions(runner exec.Runner, opts AdapterOptions) *OpenCodeAdapter {
	useServe := false
	if runner == nil {
		runner = exec.OSRunner{}
		useServe = true
	} else if _, ok := runner.(exec.OSRunner); ok {
		useServe = true
	}
	return &OpenCodeAdapter{
		runner:       runner,
		opts:         opts,
		useServe:     useServe,
		sessions:     make(map[string]SessionHandle),
		cancelled:    make(map[string]bool),
		active:       make(map[string]*activeTurn),
		runtime:      make(map[string]runtimeSlot),
		servers:      make(map[string]*openCodeServerClient),
		sessionWork:  make(map[string]string),
		sessionState: make(map[string]openCodeSessionState),
	}
}

// SetOptions replaces runtime overrides (call after config save).
func (a *OpenCodeAdapter) SetOptions(opts AdapterOptions) {
	a.mu.Lock()
	a.opts = opts
	a.mu.Unlock()
}

func (a *OpenCodeAdapter) optionsSnapshot() AdapterOptions {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.opts
}

func (a *OpenCodeAdapter) binName() string {
	return a.optionsSnapshot().binaryName("opencode")
}

// Name reports ProviderOpenCode.
func (a *OpenCodeAdapter) Name() Provider { return ProviderOpenCode }

// ListModels enumerates models via plain `opencode models`.
func (a *OpenCodeAdapter) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bin := a.binName()
	if _, err := a.runner.LookPath(bin); err == nil {
		return a.listModelsViaCLI(ctx, bin)
	}
	return append([]ModelInfo(nil), DefaultOpenCodeModels...), nil
}

func (a *OpenCodeAdapter) listModelsViaCLI(ctx context.Context, bin string) ([]ModelInfo, error) {
	out, err := a.runner.Run(ctx, bin, "models")
	if err != nil {
		return nil, fmt.Errorf("fabrik: opencode models: %w", err)
	}
	models, err := parseModelsOutput(out)
	if err != nil {
		return nil, fmt.Errorf("fabrik: opencode models: %w", err)
	}
	return models, nil
}

// StartSession records board/model/scope and mints a deterministic handle.
func (a *OpenCodeAdapter) StartSession(
	ctx context.Context, boardID, model string, scope []string,
) (SessionHandle, error) {
	if err := ctx.Err(); err != nil {
		return SessionHandle{}, err
	}
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return SessionHandle{}, fmt.Errorf("fabrik: board id is required")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return SessionHandle{}, fmt.Errorf("fabrik: model is required")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nextID++
	h := SessionHandle{
		ID:       fmt.Sprintf("opencode-sess-%d", a.nextID),
		Provider: ProviderOpenCode,
		BoardID:  boardID,
		Model:    model,
		Scope:    append([]string(nil), scope...),
	}
	a.sessions[h.ID] = h
	return h, nil
}

// SendWithAttachments stages attachments on disk and streams events using
// multimodal parts when supported by the server.
func (a *OpenCodeAdapter) SendWithAttachments(
	ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment,
) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, attachments)
}

// Send runs `opencode run --model <model> --format json` with the scoped prompt.
func (a *OpenCodeAdapter) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, nil)
}

func (a *OpenCodeAdapter) sendInternal(
	ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment,
) (<-chan PatchEvent, error) {
	if strings.TrimSpace(userMsg) == "" && len(attachments) == 0 {
		return nil, fmt.Errorf("fabrik: message is required")
	}
	if strings.TrimSpace(userMsg) == "" {
		userMsg = "Analyze the attached files."
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stored, optsCopy, sendCtx, turn, err := a.beginOpenCodeSend(ctx, handle)
	if err != nil {
		return nil, err
	}
	effectiveHandle := mergeSessionHandleOverrides(stored, handle)
	cfgDir, env, err := a.runtimeFor(sendCtx, effectiveHandle)
	if err != nil {
		a.clearActive(handle.ID, turn)
		return nil, err
	}
	workDir := cfgDir
	if rp := strings.TrimSpace(effectiveHandle.RepoPath); rp != "" {
		workDir = rp
	}
	var staged []Attachment
	effectiveMsg := userMsg
	if len(attachments) > 0 {
		var suffix string
		staged, suffix, err = stageAttachments(cfgDir, attachments)
		if err != nil {
			a.clearActive(handle.ID, turn)
			return nil, err
		}
		if suffix != "" {
			effectiveMsg = effectiveMsg + "\n\n" + suffix
		}
	}
	enabled, _ := ResolveThinking(effectiveHandle.ThinkingLevel, optsCopy)
	outCh := make(chan PatchEvent)
	emit := a.openCodeEmitter(ctx, handle.ID, enabled, outCh, turn.resetIdle)

	a.mu.Lock()
	serverKey := openCodeServerKey(workDir, cfgDir)
	useServe := a.useServe || a.servers[serverKey] != nil || a.servers[workDir] != nil
	a.sessionWork[handle.ID] = serverKey
	a.mu.Unlock()

	go func() {
		defer close(outCh)
		defer a.clearActive(handle.ID, turn)

		var runErr error
		if useServe {
			runErr = a.sendViaServer(sendCtx, openCodeServerSendRequest{
				handle: effectiveHandle, opts: optsCopy, cfgDir: cfgDir,
				workDir: workDir, env: env, userMsg: effectiveMsg, attachments: staged,
				thinkingEnabled: enabled, emit: emit,
			})
		} else {
			args := openCodeRunArgsWithOptions(effectiveHandle, optsCopy, effectiveMsg)
			runErr = parseACPStreamLive(streamExecRequest{
				runner: a.runner, ctx: sendCtx, dir: workDir, bin: optsCopy.binaryName("opencode"),
				env:      append(append([]string(nil), env...), optsCopy.envSlice()...),
				args:     append(append([]string(nil), optsCopy.ExtraArgs...), args...),
				provider: ProviderOpenCode,
			}, emit)
		}
		emitTerminalError(ctx, sendCtx, outCh, runErr, sendTimeoutForWithOptions(effectiveHandle.Agent, optsCopy))
	}()
	return outCh, nil
}

func beginTurnSend(
	ctx context.Context,
	mu *sync.Mutex,
	sessions map[string]SessionHandle,
	cancelled map[string]bool,
	active map[string]*activeTurn,
	opts *AdapterOptions,
	handle SessionHandle,
) (SessionHandle, AdapterOptions, context.Context, *activeTurn, error) {
	mu.Lock()
	defer mu.Unlock()
	stored, ok := sessions[handle.ID]
	if !ok {
		return SessionHandle{}, AdapterOptions{}, nil, nil, fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if cancelled[handle.ID] {
		return SessionHandle{}, AdapterOptions{}, nil, nil, fmt.Errorf("fabrik: session %q is cancelled", handle.ID)
	}
	if active[handle.ID] != nil {
		return SessionHandle{}, AdapterOptions{}, nil, nil,
			fmt.Errorf("fabrik: session %q already has an active turn", handle.ID)
	}
	var optsCopy AdapterOptions
	if opts != nil {
		optsCopy = *opts
	}
	sendCtx, cancel, resetIdle := withIdleTimeout(ctx, sendTimeoutForWithOptions(handle.Agent, optsCopy))
	turn := &activeTurn{cancel: cancel, resetIdle: resetIdle}
	active[handle.ID] = turn
	return stored, optsCopy, sendCtx, turn, nil
}

func clearTurnActive(
	mu *sync.Mutex,
	sessions map[string]SessionHandle,
	cancelled map[string]bool,
	active map[string]*activeTurn,
	id string,
	turn *activeTurn,
) {
	if turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	mu.Lock()
	if turn == nil || active[id] == turn {
		delete(active, id)
		if _, exists := sessions[id]; !exists {
			delete(cancelled, id)
		}
	}
	mu.Unlock()
}

func (a *OpenCodeAdapter) beginOpenCodeSend(
	ctx context.Context, handle SessionHandle,
) (SessionHandle, AdapterOptions, context.Context, *activeTurn, error) {
	return beginTurnSend(ctx, &a.mu, a.sessions, a.cancelled, a.active, &a.opts, handle)
}

func (a *OpenCodeAdapter) openCodeEmitter(
	ctx context.Context, sessionID string, enabled bool, outCh chan<- PatchEvent, resetIdle func(),
) func(PatchEvent) error {
	return func(ev PatchEvent) error {
		a.mu.Lock()
		dead := a.cancelled[sessionID]
		a.mu.Unlock()
		if dead || ctx.Err() != nil {
			return ctx.Err()
		}
		// Any agent output counts as activity: keep the idle window alive
		// even for events filtered out below.
		resetIdleFunc(resetIdle)
		if !enabled && ev.Kind == EventKindThinking {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case outCh <- ev:
			return nil
		}
	}
}

func mergeSessionHandleOverrides(stored, override SessionHandle) SessionHandle {
	if s := strings.TrimSpace(override.ThinkingLevel); s != "" {
		stored.ThinkingLevel = override.ThinkingLevel
	}
	if s := strings.TrimSpace(override.Agent); s != "" {
		stored.Agent = override.Agent
	}
	if s := strings.TrimSpace(override.ParentProvider); s != "" {
		stored.ParentProvider = override.ParentProvider
	}
	if s := strings.TrimSpace(override.ParentAgent); s != "" {
		stored.ParentAgent = override.ParentAgent
	}
	if s := strings.TrimSpace(override.HostToken); s != "" {
		stored.HostToken = override.HostToken
	}
	if s := strings.TrimSpace(override.HostSessionID); s != "" {
		stored.HostSessionID = override.HostSessionID
	}
	if s := strings.TrimSpace(override.HostTurnID); s != "" {
		stored.HostTurnID = override.HostTurnID
	}
	if s := strings.TrimSpace(override.HostBoardID); s != "" {
		stored.HostBoardID = override.HostBoardID
	}
	if override.SubagentDepth > 0 {
		stored.SubagentDepth = override.SubagentDepth
	}
	if s := strings.TrimSpace(override.AccessMode); s != "" {
		stored.AccessMode = override.AccessMode
	}
	if s := strings.TrimSpace(override.RepoPath); s != "" {
		stored.RepoPath = override.RepoPath
	}
	if s := strings.TrimSpace(override.ProviderSessionID); s != "" {
		stored.ProviderSessionID = override.ProviderSessionID
	}
	if override.HasAllowedSubagents || override.AllowedSubagents != nil {
		stored.AllowedSubagents = append([]string(nil), override.AllowedSubagents...)
		stored.HasAllowedSubagents = true
	}
	if override.HasFastModel {
		// Explicit flag wins: an empty override clears the stored fast model.
		stored.FastModel = strings.TrimSpace(override.FastModel)
	} else if s := strings.TrimSpace(override.FastModel); s != "" {
		stored.FastModel = s
	}
	if override.HasSubagentModels {
		// Replace wholesale so keys deleted by the override do not linger.
		if len(override.SubagentModels) == 0 {
			stored.SubagentModels = nil
		} else {
			stored.SubagentModels = make(map[string]string, len(override.SubagentModels))
			for k, v := range override.SubagentModels {
				stored.SubagentModels[k] = v
			}
		}
	} else if len(override.SubagentModels) > 0 {
		if stored.SubagentModels == nil {
			stored.SubagentModels = make(map[string]string, len(override.SubagentModels))
		}
		for k, v := range override.SubagentModels {
			stored.SubagentModels[k] = v
		}
	}
	if override.MaxRetries > 0 {
		stored.MaxRetries = override.MaxRetries
	}
	if override.EnabledSkills != nil {
		stored.EnabledSkills = append([]string(nil), override.EnabledSkills...)
	}
	if override.DisabledSkills != nil {
		stored.DisabledSkills = append([]string(nil), override.DisabledSkills...)
	}
	if len(override.SkillBodies) > 0 {
		stored.SkillBodies = make(map[string]string, len(override.SkillBodies))
		for k, v := range override.SkillBodies {
			stored.SkillBodies[k] = v
		}
	}
	if override.MCPOverrides != nil {
		stored.MCPOverrides = make(map[string]bool, len(override.MCPOverrides))
		for k, v := range override.MCPOverrides {
			stored.MCPOverrides[k] = v
		}
	}
	if override.MCPServers != nil {
		stored.MCPServers = append([]RuntimeMCPServer(nil), override.MCPServers...)
	}
	if strings.TrimSpace(override.ScopeContext) != "" {
		stored.ScopeContext = override.ScopeContext
	}
	return stored
}

func (a *OpenCodeAdapter) clearActive(id string, turn *activeTurn) {
	clearTurnActive(&a.mu, a.sessions, a.cancelled, a.active, id, turn)
}

func emitTerminalError(ctx, sendCtx context.Context, outCh chan<- PatchEvent, runErr error, idleFor time.Duration) {
	if runErr == nil {
		return
	}
	var ev PatchEvent
	if ctx.Err() != nil || sendCtx.Err() != nil {
		ev = PatchEvent{
			Kind:   EventKindActivity,
			Title:  "Cancelled",
			Status: "cancelled",
			Detail: activityCancelDetail(ctx, sendCtx, runErr, idleFor),
		}
	} else {
		ev = PatchEvent{
			Kind:   EventKindError,
			Status: "error",
			Title:  "Agent run failed",
			Detail: runErr.Error(),
		}
	}
	select {
	case <-ctx.Done():
	case outCh <- ev:
	}
}

// Compile-time check: OpenCodeAdapter implements ACPProvider.
var _ ACPProvider = (*OpenCodeAdapter)(nil)

// Compile-time check: OpenCodeAdapter implements CompactProvider.
var _ CompactProvider = (*OpenCodeAdapter)(nil)
