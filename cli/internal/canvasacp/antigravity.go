package canvasacp

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

// DefaultAntigravityModels is the static fallback list returned by
// AntigravityAdapter.ListModels when the agy binary is not on PATH.
var DefaultAntigravityModels = finalizeCLIReasoning([]ModelInfo{
	{ID: "gemini-4-hydrogen-high", Label: "Gemini 4 Hydrogen (High)"},
	{ID: "gemini-4-hydrogen-medium", Label: "Gemini 4 Hydrogen (Medium)"},
	{ID: "gemini-3.8-flash-high", Label: "Gemini 3.8 Flash (High)"},
	{ID: "claude-sonnet-4-6", Label: "Claude Sonnet 4.6 (Thinking)"},
})

// AntigravityAdapter is an ACPProvider that shells out to the agy CLI.
type AntigravityAdapter struct {
	mu        sync.Mutex
	runner    exec.Runner
	opts      AdapterOptions
	nextID    int
	sessions  map[string]SessionHandle
	cancelled map[string]bool
	active    map[string]context.CancelFunc
	runtime   map[string]runtimeSlot
}

// NewAntigravityAdapter builds an adapter around runner (OSRunner when nil).
func NewAntigravityAdapter(runner exec.Runner) *AntigravityAdapter {
	return NewAntigravityAdapterWithOptions(runner, AdapterOptions{})
}

// NewAntigravityAdapterWithOptions builds an adapter with binary/args/env overrides.
func NewAntigravityAdapterWithOptions(runner exec.Runner, opts AdapterOptions) *AntigravityAdapter {
	if runner == nil {
		runner = exec.OSRunner{}
	}
	return &AntigravityAdapter{
		runner:    runner,
		opts:      opts,
		sessions:  make(map[string]SessionHandle),
		cancelled: make(map[string]bool),
		active:    make(map[string]context.CancelFunc),
		runtime:   make(map[string]runtimeSlot),
	}
}

// Name reports ProviderAntigravity.
func (a *AntigravityAdapter) Name() Provider { return ProviderAntigravity }

// SetOptions replaces runtime overrides (call after config save).
func (a *AntigravityAdapter) SetOptions(opts AdapterOptions) {
	a.mu.Lock()
	a.opts = opts
	a.mu.Unlock()
}

func (a *AntigravityAdapter) binName() string {
	return a.opts.binaryName("agy")
}

// ListModels enumerates models via `agy models` and returns
// DefaultAntigravityModels when missing from PATH.
func (a *AntigravityAdapter) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bin := a.binName()
	if _, err := a.runner.LookPath(bin); err != nil {
		return append([]ModelInfo(nil), DefaultAntigravityModels...), nil
	}
	out, err := a.runner.Run(ctx, bin, "models")
	if err != nil {
		return nil, fmt.Errorf("fabrik: agy models: %w", err)
	}
	models, err := parseModelsOutput(out)
	if err != nil {
		return nil, fmt.Errorf("fabrik: agy models: %w", err)
	}
	return finalizeCLIReasoning(models), nil
}

// StartSession records board/model/scope and mints a deterministic handle.
func (a *AntigravityAdapter) StartSession(ctx context.Context, boardID, model string, scope []string) (SessionHandle, error) {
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
		ID:       fmt.Sprintf("agy-sess-%d", a.nextID),
		Provider: ProviderAntigravity,
		BoardID:  boardID,
		Model:    model,
		Scope:    append([]string(nil), scope...),
	}
	a.sessions[h.ID] = h
	return h, nil
}

// SendWithAttachments stages attachments on disk and references them in the prompt.
func (a *AntigravityAdapter) SendWithAttachments(ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, attachments)
}

// Send runs `agy --print=... --output-format stream-json` with the scoped prompt.
func (a *AntigravityAdapter) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, nil)
}

func (a *AntigravityAdapter) sendInternal(ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment) (<-chan PatchEvent, error) {
	if strings.TrimSpace(userMsg) == "" && len(attachments) == 0 {
		return nil, fmt.Errorf("fabrik: message is required")
	}
	if strings.TrimSpace(userMsg) == "" {
		userMsg = "Analyze the attached files."
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stored, optsCopy, sendCtx, stop, err := a.beginSend(ctx, handle)
	if err != nil {
		return nil, err
	}
	effectiveHandle := mergeSessionHandleOverrides(stored, handle)
	runtimeDir, workspace, env, err := a.runtimeFor(sendCtx, effectiveHandle)
	if err != nil {
		a.clearActive(handle.ID, stop)
		return nil, err
	}
	ws := antigravityWorkspace(effectiveHandle, workspace)
	effectiveMsg := userMsg
	if len(attachments) > 0 {
		_, suffix, serr := stageAttachments(runtimeDir, attachments)
		if serr != nil {
			a.clearActive(handle.ID, stop)
			return nil, serr
		}
		if suffix != "" {
			effectiveMsg = effectiveMsg + "\n\n" + suffix
		}
	}
	args := antigravityRunArgsWithOptions(effectiveHandle, optsCopy, effectiveMsg, runtimeDir)
	enabled, _ := ResolveThinking(effectiveHandle.ThinkingLevel, optsCopy)
	outCh := make(chan PatchEvent)
	go a.streamAntigravityRun(antigravityStreamParams{
		ctx: ctx, sendCtx: sendCtx, stop: stop, handle: effectiveHandle,
		optsCopy: optsCopy, ws: ws, env: env, args: args, enabled: enabled, outCh: outCh,
	})
	return outCh, nil
}

type antigravityStreamParams struct {
	ctx, sendCtx context.Context
	stop         context.CancelFunc
	handle       SessionHandle
	optsCopy     AdapterOptions
	ws           string
	env, args    []string
	enabled      bool
	outCh        chan<- PatchEvent
}

func (a *AntigravityAdapter) beginSend(ctx context.Context, handle SessionHandle) (SessionHandle, AdapterOptions, context.Context, context.CancelFunc, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		return SessionHandle{}, AdapterOptions{}, nil, nil, fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		return SessionHandle{}, AdapterOptions{}, nil, nil, fmt.Errorf("fabrik: session %q is cancelled", handle.ID)
	}
	sendCtx, stop := context.WithTimeout(ctx, sendTimeoutFor(handle.Agent))
	a.active[handle.ID] = stop
	return stored, a.opts, sendCtx, stop, nil
}

func (a *AntigravityAdapter) clearActive(id string, stop context.CancelFunc) {
	if stop != nil {
		stop()
	}
	a.mu.Lock()
	delete(a.active, id)
	a.mu.Unlock()
}

func (a *AntigravityAdapter) streamAntigravityRun(p antigravityStreamParams) {
	defer p.stop()
	defer close(p.outCh)
	defer a.clearActive(p.handle.ID, nil)
	runArgs := append(append([]string(nil), p.optsCopy.ExtraArgs...), p.args...)
	mergedEnv := append(append([]string(nil), p.env...), p.optsCopy.envSlice()...)
	err := parseACPStreamLive(streamExecRequest{
		runner: a.runner, ctx: p.sendCtx, dir: p.ws, bin: a.binName(),
		env: mergedEnv, args: runArgs,
	}, func(ev PatchEvent) error {
		return a.emitAntigravityEvent(p, ev)
	})
	emitTerminalError(p.ctx, p.sendCtx, p.outCh, err, p.handle.Agent)
}

func (a *AntigravityAdapter) emitAntigravityEvent(p antigravityStreamParams, ev PatchEvent) error {
	a.mu.Lock()
	dead := a.cancelled[p.handle.ID]
	if psid := strings.TrimSpace(ev.ProviderSessionID); psid != "" {
		if cur, ok := a.sessions[p.handle.ID]; ok {
			cur.ProviderSessionID = psid
			a.sessions[p.handle.ID] = cur
		}
	}
	a.mu.Unlock()
	if dead || p.ctx.Err() != nil {
		return p.ctx.Err()
	}
	if !p.enabled && ev.Kind == EventKindThinking {
		return nil
	}
	select {
	case <-p.ctx.Done():
		return p.ctx.Err()
	case p.outCh <- ev:
		return nil
	}
}

// Interrupt aborts the in-flight turn without permanently cancelling the session.
func (a *AntigravityAdapter) Interrupt(handle SessionHandle) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.sessions[handle.ID]; !ok {
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	if stop, ok := a.active[handle.ID]; ok {
		stop()
	}
	return nil
}

// Cancel marks the session cancelled, aborts the active CLI call, and blocks sends.
func (a *AntigravityAdapter) Cancel(handle SessionHandle) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.sessions[handle.ID]; !ok {
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	a.cancelled[handle.ID] = true
	if stop, ok := a.active[handle.ID]; ok {
		stop()
	}
	return nil
}

func (a *AntigravityAdapter) runtimeFor(ctx context.Context, h SessionHandle) (runtimeDir, workspace string, env []string, err error) {
	profile := runtimeProfileFromHandle(h)
	dir, _, err := MaterializeRuntimeWithProfile(ctx, ProviderAntigravity, h.BoardID, h.RepoPath, profile)
	if err != nil {
		return "", "", nil, err
	}
	workspace = antigravityWorkspaceDir(dir)
	env = runtimeEnv(ProviderAntigravity, dir)
	a.mu.Lock()
	a.runtime[h.ID] = runtimeSlot{dir: dir, env: env, workspace: workspace}
	a.mu.Unlock()
	return dir, workspace, env, nil
}

// Compile-time check: AntigravityAdapter implements ACPProvider.
var _ ACPProvider = (*AntigravityAdapter)(nil)
