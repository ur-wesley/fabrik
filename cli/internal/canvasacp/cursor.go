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
//
//nolint:gochecknoglobals // curated model catalog, intentionally package-level and read-only.
var DefaultCursorModels = finalizeCLIReasoning([]ModelInfo{
	{ID: "auto", Label: "auto"},
	{ID: "composer-2.5", Label: "Composer 2.5"},
	{ID: "grok-4.7-high", Label: "Grok 4.7 High"},
})

// CursorAdapter is an ACPProvider that shells out to the cursor-agent CLI.
type CursorAdapter struct {
	runner    exec.Runner
	sessions  map[string]SessionHandle
	cancelled map[string]bool
	active    map[string]*activeTurn
	runtime   map[string]runtimeSlot
	opts      AdapterOptions
	nextID    int
	mu        sync.Mutex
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
		active:    make(map[string]*activeTurn),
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
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.opts.binaryName("cursor-agent")
}

func (a *CursorAdapter) optionsSnapshot() AdapterOptions {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.opts
}

// ListModels enumerates models via `cursor-agent models`, falling back to
// `--list-models`, and returns DefaultCursorModels when missing from PATH.
func (a *CursorAdapter) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bin := a.binName()
	if _, err := a.runner.LookPath(bin); err == nil {
		return a.listModelsViaCLI(ctx, bin)
	}
	return append([]ModelInfo(nil), DefaultCursorModels...), nil
}

func (a *CursorAdapter) listModelsViaCLI(ctx context.Context, bin string) ([]ModelInfo, error) {
	opts := a.optionsSnapshot()
	out, err := a.runModelListCommand(ctx, bin, opts, "models")
	if err != nil {
		if isCursorAuthError(err) {
			return nil, fmt.Errorf("fabrik: cursor-agent models: %w", err)
		}
		out, err = a.runModelListCommand(ctx, bin, opts, "--list-models")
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

func (a *CursorAdapter) runModelListCommand(
	ctx context.Context, bin string, opts AdapterOptions, subArgs ...string,
) (string, error) {
	execName, prefix := cursorStreamExec(a.runner, bin)
	args := append(append([]string(nil), prefix...), cursorModelListArgs(opts.ExtraArgs, subArgs...)...)
	mergedEnv := cursorStreamEnv(execName, cursorAuthEnv(opts.envSlice()))
	if len(mergedEnv) > 0 {
		if sr, ok := a.runner.(exec.EnvStreamer); ok {
			return sr.RunStreamEnv(ctx, "", mergedEnv, execName, nil, args...)
		}
	}
	return a.runner.Run(ctx, execName, args...)
}

func isCursorAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "authentication required") ||
		strings.Contains(msg, "api key is invalid")
}

// StartSession records board/model/scope and mints a deterministic handle.
func (a *CursorAdapter) StartSession(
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
func (a *CursorAdapter) SendWithAttachments(
	ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment,
) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, attachments)
}

func (a *CursorAdapter) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, nil)
}

func (a *CursorAdapter) sendInternal(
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
	stored, optsCopy, sendCtx, turn, err := a.beginSend(ctx, handle)
	if err != nil {
		return nil, err
	}
	effectiveHandle := mergeSessionHandleOverrides(stored, handle)
	pluginDir, workspace, env, err := a.runtimeFor(sendCtx, effectiveHandle)
	if err != nil {
		a.clearActive(handle.ID, turn)
		return nil, err
	}
	ws := cursorWorkspace(effectiveHandle, workspace)
	effectiveMsg := userMsg
	if len(attachments) > 0 {
		_, suffix, serr := stageAttachments(pluginDir, attachments)
		if serr != nil {
			a.clearActive(handle.ID, turn)
			return nil, serr
		}
		if suffix != "" {
			effectiveMsg = effectiveMsg + "\n\n" + suffix
		}
	}
	args := cursorRunArgsWithOptions(effectiveHandle, optsCopy, effectiveMsg, pluginDir, ws)
	if isCursorNativeSlashCommand(effectiveMsg) {
		args = replaceCursorPromptArg(args, strings.TrimSpace(effectiveMsg))
	}
	enabled, _ := ResolveThinking(effectiveHandle.ThinkingLevel, optsCopy)
	outCh := make(chan PatchEvent)
	go a.streamCursorRun(cursorStreamParams{
		ctx: ctx, sendCtx: sendCtx, turn: turn, handle: effectiveHandle,
		optsCopy: optsCopy, ws: ws, env: env, args: args, enabled: enabled, outCh: outCh,
	})
	return outCh, nil
}

type cursorStreamParams struct {
	ctx, sendCtx context.Context
	turn         *activeTurn
	outCh        chan<- PatchEvent
	ws           string
	optsCopy     AdapterOptions
	env, args    []string
	handle       SessionHandle
	enabled      bool
}

func (a *CursorAdapter) beginSend(
	ctx context.Context, handle SessionHandle,
) (SessionHandle, AdapterOptions, context.Context, *activeTurn, error) {
	return beginTurnSend(ctx, &a.mu, a.sessions, a.cancelled, a.active, &a.opts, handle)
}

func (a *CursorAdapter) clearActive(id string, turn *activeTurn) {
	clearTurnActive(&a.mu, a.sessions, a.cancelled, a.active, id, turn)
}

// TouchTurn resets the in-flight turn's idle timer so child subagent progress
// keeps a quiet parent turn alive. Without an active turn it is a no-op.
func (a *CursorAdapter) TouchTurn(h SessionHandle) {
	a.mu.Lock()
	turn := a.active[strings.TrimSpace(h.ID)]
	a.mu.Unlock()
	if turn != nil {
		resetIdleFunc(turn.resetIdle)
	}
}

func (a *CursorAdapter) streamCursorRun(p cursorStreamParams) {
	defer close(p.outCh)
	defer a.clearActive(p.handle.ID, p.turn)
	runArgs := append(append([]string(nil), p.optsCopy.ExtraArgs...), p.args...)
	mergedEnv := append(append([]string(nil), p.env...), p.optsCopy.envSlice()...)
	execName, prefix := cursorStreamExec(a.runner, a.binName())
	mergedEnv = cursorStreamEnv(execName, cursorAuthEnv(mergedEnv))
	err := parseACPStreamLive(streamExecRequest{
		runner: a.runner, ctx: p.sendCtx, dir: p.ws, bin: execName,
		env: mergedEnv, args: append(append([]string(nil), prefix...), runArgs...),
		provider: ProviderCursor,
	}, func(ev PatchEvent) error {
		return a.emitCursorEvent(p, ev)
	})
	emitTerminalError(p.ctx, p.sendCtx, p.outCh, err, sendTimeoutForWithOptions(p.handle.Agent, p.optsCopy))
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
	var idleReset func()
	if t := a.active[p.handle.ID]; t != nil {
		idleReset = t.resetIdle
	}
	a.mu.Unlock()
	if dead || p.ctx.Err() != nil {
		return p.ctx.Err()
	}
	// Any agent output counts as activity: keep the idle window alive
	// even for events filtered out below.
	resetIdleFunc(idleReset)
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

// isCursorNativeSlashCommand reports whether userMsg opens with a cursor-agent
// native slash command that must be sent raw (not wrapped in prompt preamble).
func isCursorNativeSlashCommand(userMsg string) bool {
	msg := strings.TrimSpace(userMsg)
	return strings.HasPrefix(msg, "/compress") || strings.HasPrefix(msg, "/compact")
}

// replaceCursorPromptArg replaces the value after -p with raw so the native
// slash command opens the prompt.
func replaceCursorPromptArg(args []string, raw string) []string {
	out := append([]string(nil), args...)
	for i := 0; i+1 < len(out); i++ {
		if out[i] == "-p" {
			out[i+1] = raw
			break
		}
	}
	return out
}

// Compact compacts the native Cursor session without extra instructions.
func (a *CursorAdapter) Compact(ctx context.Context, handle SessionHandle) error {
	return a.CompactWithInstructions(ctx, handle, "")
}

// CompactWithInstructions runs cursor-agent's native /compress slash command
// on the resumed provider session and drains the stream.
func (a *CursorAdapter) CompactWithInstructions(
	ctx context.Context, handle SessionHandle, instructions string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	psid := strings.TrimSpace(handle.ProviderSessionID)
	if psid == "" {
		if stored, ok := a.sessions[handle.ID]; ok {
			psid = strings.TrimSpace(stored.ProviderSessionID)
		}
	}
	a.mu.Unlock()
	if psid == "" {
		return fmt.Errorf("fabrik: session %q has no provider session to compact", handle.ID)
	}
	prompt := "/compress"
	if instr := strings.TrimSpace(instructions); instr != "" {
		prompt = "/compress " + instr
	}
	h := handle
	h.ProviderSessionID = psid
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch, err := a.Send(cctx, h, prompt)
	if err != nil {
		return err
	}
	for ev := range ch {
		if ev.Kind == EventKindError {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" {
				detail = "cursor compact failed"
			}
			cancel()
			for range ch {
			}
			return fmt.Errorf("fabrik: cursor compact: %s", detail)
		}
		if err := ctx.Err(); err != nil {
			cancel()
			for range ch {
			}
			return err
		}
	}
	return nil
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
	if turn, ok := a.active[handle.ID]; ok && turn != nil && turn.cancel != nil {
		turn.cancel()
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
	turn, hasActive := a.active[handle.ID]
	if hasActive && turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	delete(a.sessions, handle.ID)
	delete(a.runtime, handle.ID)
	if !hasActive {
		delete(a.cancelled, handle.ID)
	}
	return nil
}

func (a *CursorAdapter) runtimeFor(
	ctx context.Context, h SessionHandle,
) (pluginDir, workspace string, env []string, err error) {
	profile := runtimeProfileFromHandle(h)
	dir, _, err := MaterializeRuntimeWithProfile(ctx, ProviderCursor, h.BoardID, h.RepoPath, profile)
	if err != nil {
		return "", "", nil, err
	}
	workspace = cursorWorkspaceDir(dir)
	env = runtimeEnvFor(ProviderCursor, dir, h.RepoPath, runtimeProfileFromHandle(h))
	a.mu.Lock()
	a.runtime[h.ID] = runtimeSlot{dir: dir, env: env, workspace: workspace}
	a.mu.Unlock()
	return dir, workspace, env, nil
}

// Compile-time checks: CursorAdapter implements ACPProvider, compact, and
// resets its idle timer on child progress.
var (
	_ ACPProvider                     = (*CursorAdapter)(nil)
	_ CompactProvider                 = (*CursorAdapter)(nil)
	_ CompactWithInstructionsProvider = (*CursorAdapter)(nil)
	_ TurnToucher                     = (*CursorAdapter)(nil)
)
