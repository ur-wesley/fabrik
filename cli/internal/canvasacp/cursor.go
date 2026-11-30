package canvasacp

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

// DefaultCursorModels is the static fallback list returned by
// CursorAdapter.ListModels when the cursor-agent binary is not on PATH.
var DefaultCursorModels = finalizeCLIReasoning([]ModelInfo{
	{ID: "auto", Label: "auto"},
	{ID: "composer-1", Label: "composer-1"},
})

// CursorAdapter is an ACPProvider that shells out to the cursor-agent CLI.
type CursorAdapter struct {
	mu        sync.Mutex
	runner    exec.Runner
	opts      AdapterOptions
	nextID    int
	sessions  map[string]SessionHandle
	cancelled map[string]bool
	active    map[string]context.CancelFunc
	runtime   map[string]runtimeSlot
}

// NewCursorAdapter builds an adapter around runner (OSRunner when nil).
func NewCursorAdapter(runner exec.Runner) *CursorAdapter {
	return NewCursorAdapterWithOptions(runner, AdapterOptions{})
}

// NewCursorAdapterWithOptions builds an adapter with binary/args/env overrides.
func NewCursorAdapterWithOptions(runner exec.Runner, opts AdapterOptions) *CursorAdapter {
	if runner == nil {
		runner = exec.OSRunner{}
	}
	return &CursorAdapter{
		runner:    runner,
		opts:      opts,
		sessions:  make(map[string]SessionHandle),
		cancelled: make(map[string]bool),
		active:    make(map[string]context.CancelFunc),
		runtime:   make(map[string]runtimeSlot),
	}
}

// Name reports ProviderCursor.
func (a *CursorAdapter) Name() Provider { return ProviderCursor }

// SetOptions replaces runtime overrides (call after config save).
func (a *CursorAdapter) SetOptions(opts AdapterOptions) {
	a.mu.Lock()
	a.opts = opts
	a.mu.Unlock()
}

func (a *CursorAdapter) binName() string {
	return a.opts.binaryName("cursor-agent")
}

// ListModels enumerates models via `cursor-agent models`, falling back to
// `--list-models`, and returns DefaultCursorModels when missing from PATH.
func (a *CursorAdapter) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bin := a.binName()
	if _, err := a.runner.LookPath(bin); err != nil {
		return append([]ModelInfo(nil), DefaultCursorModels...), nil
	}
	out, err := a.runner.Run(ctx, bin, "models")
	if err != nil {
		out, err = a.runner.Run(ctx, bin, "--list-models")
	}
	if err != nil {
		return nil, fmt.Errorf("fabrik: cursor-agent models: %w", err)
	}
	models, err := parseModelsOutput(out)
	if err != nil {
		return nil, fmt.Errorf("fabrik: cursor-agent models: %w", err)
	}
	return finalizeCLIReasoning(models), nil
}

// StartSession records board/model/scope and mints a deterministic handle.
func (a *CursorAdapter) StartSession(ctx context.Context, boardID, model string, scope []string) (SessionHandle, error) {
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
		ID:       fmt.Sprintf("cursor-sess-%d", a.nextID),
		Provider: ProviderCursor,
		BoardID:  boardID,
		Model:    model,
		Scope:    append([]string(nil), scope...),
	}
	a.sessions[h.ID] = h
	return h, nil
}

// SendWithAttachments stages attachments on disk and references them in the prompt.
func (a *CursorAdapter) SendWithAttachments(ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, attachments)
}

func (a *CursorAdapter) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, nil)
}

func (a *CursorAdapter) sendInternal(ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment) (<-chan PatchEvent, error) {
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
	pluginDir, workspace, env, err := a.runtimeFor(sendCtx, effectiveHandle)
	if err != nil {
		a.clearActive(handle.ID, stop)
		return nil, err
	}
	ws := cursorWorkspace(effectiveHandle, workspace)
	effectiveMsg := userMsg
	if len(attachments) > 0 {
		_, suffix, serr := stageAttachments(pluginDir, attachments)
		if serr != nil {
			a.clearActive(handle.ID, stop)
			return nil, serr
		}
		if suffix != "" {
			effectiveMsg = effectiveMsg + "\n\n" + suffix
		}
	}
	args := cursorRunArgsWithOptions(effectiveHandle, optsCopy, effectiveMsg, pluginDir, ws)
	enabled, _ := ResolveThinking(effectiveHandle.ThinkingLevel, optsCopy)
	outCh := make(chan PatchEvent)
	go a.streamCursorRun(cursorStreamParams{
		ctx: ctx, sendCtx: sendCtx, stop: stop, handle: effectiveHandle,
		optsCopy: optsCopy, ws: ws, env: env, args: args, enabled: enabled, outCh: outCh,
	})
	return outCh, nil
}

type cursorStreamParams struct {
	ctx, sendCtx context.Context
	stop         context.CancelFunc
	handle       SessionHandle
	optsCopy     AdapterOptions
	ws           string
	env, args    []string
	enabled      bool
	outCh        chan<- PatchEvent
}

func (a *CursorAdapter) beginSend(ctx context.Context, handle SessionHandle) (SessionHandle, AdapterOptions, context.Context, context.CancelFunc, error) {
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

func (a *CursorAdapter) clearActive(id string, stop context.CancelFunc) {
	if stop != nil {
		stop()
	}
	a.mu.Lock()
	delete(a.active, id)
	a.mu.Unlock()
}

func (a *CursorAdapter) streamCursorRun(p cursorStreamParams) {
	defer p.stop()
	defer close(p.outCh)
	defer a.clearActive(p.handle.ID, nil)
	runArgs := append(append([]string(nil), p.optsCopy.ExtraArgs...), p.args...)
	mergedEnv := append(append([]string(nil), p.env...), p.optsCopy.envSlice()...)
	execName, prefix := cursorStreamExec(a.runner, a.binName())
	err := parseACPStreamLive(streamExecRequest{
		runner: a.runner, ctx: p.sendCtx, dir: p.ws, bin: execName,
		env: mergedEnv, args: append(append([]string(nil), prefix...), runArgs...),
	}, func(ev PatchEvent) error {
		return a.emitCursorEvent(p, ev)
	})
	emitTerminalError(p.ctx, p.sendCtx, p.outCh, err, p.handle.Agent)
}

func (a *CursorAdapter) emitCursorEvent(p cursorStreamParams, ev PatchEvent) error {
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
func (a *CursorAdapter) Interrupt(handle SessionHandle) error {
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
func (a *CursorAdapter) Cancel(handle SessionHandle) error {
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

func (a *CursorAdapter) runtimeFor(ctx context.Context, h SessionHandle) (pluginDir, workspace string, env []string, err error) {
	profile := runtimeProfileFromHandle(h)
	dir, _, err := MaterializeRuntimeWithProfile(ctx, ProviderCursor, h.BoardID, h.RepoPath, profile)
	if err != nil {
		return "", "", nil, err
	}
	workspace = cursorWorkspaceDir(dir)
	env = runtimeEnv(ProviderCursor, dir)
	a.mu.Lock()
	a.runtime[h.ID] = runtimeSlot{dir: dir, env: env, workspace: workspace}
	a.mu.Unlock()
	return dir, workspace, env, nil
}

// Compile-time check: CursorAdapter implements ACPProvider.
var _ ACPProvider = (*CursorAdapter)(nil)
