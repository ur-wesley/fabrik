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
	// turnProvider holds the provider session id of a restricted turn, which is
	// private to the turn and never reused as a resumable session id.
	turnProvider map[string]string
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
		turnProvider: make(map[string]string),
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
	cfgDir, env, warmShared, err := a.runtimeFor(sendCtx, effectiveHandle)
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
	releaseTurnServer := releaseIsolatedTurnServer(effectiveHandle, warmShared)
	a.mu.Unlock()

	go func() {
		defer close(outCh)
		defer a.clearActive(handle.ID, turn)
		if releaseTurnServer {
			// A restricted turn owns an isolated runtime and provider session for
			// this turn only: drop the slot and stop its server so a question turn
			// never occupies the server cache a warm regular session needs.
			defer a.releaseRestrictedRuntime(handle.ID)
		}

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
				args:     append(openCodeExtraArgs(effectiveHandle, optsCopy), args...),
				provider: ProviderOpenCode,
			}, emit)
		}
		emitTerminalError(ctx, sendCtx, outCh, runErr, sendTimeoutForWithOptions(effectiveHandle.Agent, optsCopy))
	}()
	return outCh, nil
}

// releaseIsolatedTurnServer reports whether a finished turn must drop its
// runtime slot and stop its server. A restricted turn owns an isolated server
// only when its runtime was pinned to the turn; a turn the daemon rebound
// shares the thread's warm server, and releasing it would kill the server the
// next turn reuses.
func releaseIsolatedTurnServer(h SessionHandle, warmShared bool) bool {
	return h.turnRestricted() && !warmShared
}

// releaseRestrictedRuntime drops the runtime slot of a finished restricted turn
// and stops its isolated server. The provider session of that turn is discarded
// with the server, so keeping the slot would only keep a cold server resident.
func (a *OpenCodeAdapter) releaseRestrictedRuntime(id string) {
	a.mu.Lock()
	key, hasServer := a.sessionWork[id]
	srv := a.servers[key]
	if hasServer {
		delete(a.servers, key)
	}
	delete(a.sessionWork, id)
	delete(a.runtime, id)
	delete(a.turnProvider, id)
	a.mu.Unlock()
	if srv != nil {
		srv.Close()
	}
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
	mergeHandleScalars(&stored, override)
	mergeHandleFastModel(&stored, override)
	mergeHandleSubagentModels(&stored, override)
	mergeHandleCollections(&stored, override)
	return stored
}

// mergeHandleScalars copies the scalar overrides the caller actually set.
func mergeHandleScalars(stored *SessionHandle, override SessionHandle) {
	mergeScalar(&stored.ThinkingLevel, override.ThinkingLevel)
	mergeScalar(&stored.Agent, override.Agent)
	mergeScalar(&stored.ParentProvider, override.ParentProvider)
	mergeScalar(&stored.ParentAgent, override.ParentAgent)
	mergeScalar(&stored.HostToken, override.HostToken)
	mergeScalar(&stored.HostSessionID, override.HostSessionID)
	mergeScalar(&stored.HostTurnID, override.HostTurnID)
	mergeScalar(&stored.HostBoardID, override.HostBoardID)
	mergeScalar(&stored.AccessMode, override.AccessMode)
	// The host decides the policy of every turn: an empty override is a regular
	// turn, so a previous restricted turn never sticks to the session.
	stored.TurnPolicy = override.TurnPolicy
	mergeScalar(&stored.RepoPath, override.RepoPath)
	mergeScalar(&stored.ProviderSessionID, override.ProviderSessionID)
	mergeScalar(&stored.ScopeContext, override.ScopeContext)
	if override.SubagentDepth > 0 {
		stored.SubagentDepth = override.SubagentDepth
	}
	if override.MaxRetries > 0 {
		stored.MaxRetries = override.MaxRetries
	}
	// Headless is sticky: a Build Queue session never becomes interactive.
	if override.Headless {
		stored.Headless = true
	}
}

// mergeScalar overwrites dst when src carries a non-blank value.
func mergeScalar(dst *string, src string) {
	if strings.TrimSpace(src) != "" {
		*dst = src
	}
}

// mergeHandleFastModel applies the fast-model override and its explicit flag.
func mergeHandleFastModel(stored *SessionHandle, override SessionHandle) {
	if override.HasFastModel {
		// Explicit flag wins: an empty override clears the stored fast model.
		stored.FastModel = strings.TrimSpace(override.FastModel)
		return
	}
	mergeScalar(&stored.FastModel, override.FastModel)
}

// mergeHandleSubagentModels replaces or extends the per-subagent model map.
func mergeHandleSubagentModels(stored *SessionHandle, override SessionHandle) {
	if override.HasSubagentModels {
		// Replace wholesale so keys deleted by the override do not linger.
		stored.SubagentModels = copyStringMap(override.SubagentModels)
		return
	}
	if len(override.SubagentModels) == 0 {
		return
	}
	stored.SubagentModels = mergeStringMapInto(stored.SubagentModels, override.SubagentModels)
}

// copyStringMap returns an independent copy of m, or nil when m is empty.
func copyStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// mergeStringMapInto copies src into dst, allocating dst when nil.
func mergeStringMapInto(dst, src map[string]string) map[string]string {
	if dst == nil {
		dst = make(map[string]string, len(src))
	}
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// mergeHandleCollections applies the slice and map overrides.
func mergeHandleCollections(stored *SessionHandle, override SessionHandle) {
	if override.HasAllowedSubagents || override.AllowedSubagents != nil {
		stored.AllowedSubagents = append([]string(nil), override.AllowedSubagents...)
		stored.HasAllowedSubagents = true
	}
	if override.EnabledSkills != nil {
		stored.EnabledSkills = append([]string(nil), override.EnabledSkills...)
	}
	if override.DisabledSkills != nil {
		stored.DisabledSkills = append([]string(nil), override.DisabledSkills...)
	}
	if len(override.SkillBodies) > 0 {
		stored.SkillBodies = copyStringMap(override.SkillBodies)
	}
	if override.MCPOverrides != nil {
		stored.MCPOverrides = copyBoolMap(override.MCPOverrides)
	}
	if override.MCPServers != nil {
		stored.MCPServers = append([]RuntimeMCPServer(nil), override.MCPServers...)
	}
}

// copyBoolMap returns an independent copy of m.
func copyBoolMap(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (a *OpenCodeAdapter) clearActive(id string, turn *activeTurn) {
	clearTurnActive(&a.mu, a.sessions, a.cancelled, a.active, id, turn)
}

// TouchTurn resets the in-flight turn's idle timer so child subagent progress
// keeps a quiet parent turn alive. Without an active turn it is a no-op.
func (a *OpenCodeAdapter) TouchTurn(h SessionHandle) {
	a.mu.Lock()
	turn := a.active[strings.TrimSpace(h.ID)]
	a.mu.Unlock()
	if turn != nil {
		resetIdleFunc(turn.resetIdle)
	}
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

// Compile-time check: OpenCodeAdapter resets its idle timer on child progress.
var _ TurnToucher = (*OpenCodeAdapter)(nil)
