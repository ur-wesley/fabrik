package canvasacp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// DefaultClaudeModels is the curated Claude Code model list returned by
// ClaudeAdapter.ListModels (following t3code's ClaudeDriver manifest).
//
//nolint:gochecknoglobals // curated model catalog, intentionally package-level and read-only.
var DefaultClaudeModels = withClaudeReasoning([]ModelInfo{
	{ID: "default", Label: "Default (Claude Code)"},
	{ID: "opus", Label: "Claude Opus (Latest)"},
	{ID: "sonnet", Label: "Claude Sonnet (Latest)"},
	{ID: "haiku", Label: "Claude Haiku (Latest)"},
	{ID: "claude-fable-5-2", Label: "Claude Fable 5.2"},
	{ID: "claude-opus-5-5", Label: "Claude Opus 5.5"},
	{ID: "claude-sonnet-5-5", Label: "Claude Sonnet 5.5"},
	{ID: "claude-haiku-5-5", Label: "Claude Haiku 5.5"},
	{ID: "claude-sonnet-4-6", Label: "Claude Sonnet 4.6"},
	{ID: "claude-opus-4-6", Label: "Claude Opus 4.6"},
	{ID: "claude-haiku-4-5", Label: "Claude Haiku 4.5"},
})

// withClaudeReasoning returns a copy of models with the effort-mode reasoning
// metadata from claudeReasoningLevels: ReasoningMode "effort" plus levels for
// supported models, "none" otherwise.
func withClaudeReasoning(models []ModelInfo) []ModelInfo {
	out := make([]ModelInfo, len(models))
	for i, m := range models {
		out[i] = m
		if levels := claudeReasoningLevels(m.ID); levels != nil {
			out[i].ReasoningMode = ReasoningModeEffort
			out[i].ReasoningLevels = levels
		} else {
			out[i].ReasoningMode = ReasoningModeNone
			out[i].ReasoningLevels = nil
		}
	}
	return out
}

type claudeActiveTurn struct {
	stdin     io.WriteCloser
	cancel    context.CancelFunc
	resetIdle func()
	pending   map[string]claudeControlMeta
	stdinMu   sync.Mutex
}

func (t *claudeActiveTurn) writeJSON(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	t.stdinMu.Lock()
	defer t.stdinMu.Unlock()
	if t.stdin == nil {
		return fmt.Errorf("fabrik: claude turn stdin closed")
	}
	_, err = t.stdin.Write(raw)
	return err
}

func (t *claudeActiveTurn) closeStdin() {
	t.stdinMu.Lock()
	defer t.stdinMu.Unlock()
	if t.stdin == nil {
		return
	}
	stdin := t.stdin
	t.stdin = nil
	//nolint:errcheck,gosec // owned pipe closed exactly once under lock; nothing to do on failure.
	stdin.Close()
}

// ClaudeAdapter is an ACPProvider that drives the local Claude Code CLI (`claude`)
// in t3code-style NDJSON stream-json mode with bidirectional control requests.
type ClaudeAdapter struct {
	runner         iexec.Runner
	sessions       map[string]SessionHandle
	cancelled      map[string]bool
	active         map[string]*claudeActiveTurn
	runtime        map[string]runtimeSlot
	lastAgents     map[string]string
	opts           AdapterOptions
	mu             sync.Mutex
	nextID         int
	useInteractive bool
}

// NewClaudeAdapter builds an adapter around runner (OSRunner when nil).
func NewClaudeAdapter(runner iexec.Runner) *ClaudeAdapter {
	return NewClaudeAdapterWithOptions(runner, AdapterOptions{})
}

// NewClaudeAdapterWithOptions builds a Claude adapter with binary/args/env overrides.
func NewClaudeAdapterWithOptions(runner iexec.Runner, opts AdapterOptions) *ClaudeAdapter {
	useInteractive := false
	if runner == nil {
		runner = iexec.OSRunner{}
		useInteractive = true
	} else if _, ok := runner.(iexec.OSRunner); ok {
		useInteractive = true
	}
	return &ClaudeAdapter{
		runner:         runner,
		opts:           opts,
		useInteractive: useInteractive,
		sessions:       make(map[string]SessionHandle),
		cancelled:      make(map[string]bool),
		active:         make(map[string]*claudeActiveTurn),
		runtime:        make(map[string]runtimeSlot),
		lastAgents:     make(map[string]string),
	}
}

// Name reports ProviderClaude.
func (a *ClaudeAdapter) Name() Provider { return ProviderClaude }

// SetOptions replaces runtime overrides (call after config save).
func (a *ClaudeAdapter) SetOptions(opts AdapterOptions) {
	a.mu.Lock()
	a.opts = opts
	a.mu.Unlock()
}

func (a *ClaudeAdapter) binName() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.opts.binaryName("claude")
}

func (a *ClaudeAdapter) optionsSnapshot() AdapterOptions {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.opts
}

// ListModels returns DefaultClaudeModels after validating context.
func (a *ClaudeAdapter) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]ModelInfo(nil), DefaultClaudeModels...), nil
}

// StartSession records board/model/scope and mints a deterministic handle.
func (a *ClaudeAdapter) StartSession(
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
		ID:       fmt.Sprintf("claude-sess-%d", a.nextID),
		Provider: ProviderClaude,
		BoardID:  boardID,
		Model:    model,
		Scope:    append([]string(nil), scope...),
	}
	a.sessions[h.ID] = h
	return h, nil
}

// SendWithAttachments stages attachments on disk and streams events from Claude Code.
func (a *ClaudeAdapter) SendWithAttachments(
	ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment,
) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, attachments)
}

// Send executes one turn via Claude Code stream-json and streams PatchEvents.
func (a *ClaudeAdapter) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	return a.sendInternal(ctx, handle, userMsg, nil)
}

func (a *ClaudeAdapter) sendInternal(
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
	effectiveHandle.TurnPolicy = handle.TurnPolicy
	if effectiveHandle.turnRestricted() {
		effectiveHandle.ProviderSessionID = ""
		// Keep the session's own Fabrik enablement: the restricted args load the
		// display-only Fabrik config instead of mcp.json, so every other server,
		// tool, plugin and approval flag stays out of the turn while a disabled
		// Fabrik MCP still leaves it tool-free.
		optsCopy.ExtraArgs = nil
	}
	runtimeDir, workspace, env, err := a.runtimeFor(sendCtx, effectiveHandle)
	if err != nil {
		a.clearActive(handle.ID, turn)
		return nil, err
	}
	if optsCopy.AutoCompactWindow > 0 {
		env = append(env, "CLAUDE_CODE_AUTO_COMPACT_WINDOW="+strconv.Itoa(optsCopy.AutoCompactWindow))
	}
	ws := claudeWorkspace(effectiveHandle, workspace)
	effectiveMsg := userMsg
	var staged []Attachment
	if len(attachments) > 0 {
		var suffix string
		var serr error
		staged, suffix, serr = stageAttachments(runtimeDir, attachments)
		if serr != nil {
			a.clearActive(handle.ID, turn)
			return nil, serr
		}
		if suffix != "" {
			effectiveMsg = effectiveMsg + "\n\n" + suffix
		}
	}
	interactive := a.useInteractive
	resolvedAgent := resolveOpenCodeAgent(effectiveHandle.Agent, effectiveHandle.AccessMode)
	a.mu.Lock()
	prevAgent, hasPrevAgent := a.lastAgents[handle.ID]
	agentChanged := !hasPrevAgent || prevAgent != resolvedAgent
	a.lastAgents[handle.ID] = resolvedAgent
	a.mu.Unlock()
	args := claudeRunArgsForTurn(effectiveHandle, optsCopy, effectiveMsg, runtimeDir, interactive, agentChanged)
	enabled, _ := ResolveThinking(effectiveHandle.ThinkingLevel, optsCopy)
	outCh := make(chan PatchEvent)
	//nolint:contextcheck // ConfigureProcessTree's cmd.Cancel intentionally runs after ctx cancellation.
	go a.streamClaudeRun(claudeStreamParams{
		ctx: ctx, sendCtx: sendCtx, turn: turn, handle: effectiveHandle,
		optsCopy: optsCopy, ws: ws, env: env, args: args,
		prompt:      buildClaudePrompt(effectiveHandle, effectiveMsg, agentChanged),
		attachments: staged, interactive: interactive, enabled: enabled, outCh: outCh,
	})
	return outCh, nil
}

type claudeStreamParams struct {
	ctx, sendCtx context.Context
	turn         *claudeActiveTurn
	outCh        chan<- PatchEvent
	ws           string
	prompt       string
	optsCopy     AdapterOptions
	env, args    []string
	attachments  []Attachment
	handle       SessionHandle
	interactive  bool
	enabled      bool
}

func (a *ClaudeAdapter) beginSend(
	ctx context.Context, handle SessionHandle,
) (SessionHandle, AdapterOptions, context.Context, *claudeActiveTurn, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		return SessionHandle{}, AdapterOptions{}, nil, nil, fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		return SessionHandle{}, AdapterOptions{}, nil, nil, fmt.Errorf("fabrik: session %q is cancelled", handle.ID)
	}
	if a.active[handle.ID] != nil {
		return SessionHandle{}, AdapterOptions{}, nil, nil,
			fmt.Errorf("fabrik: session %q already has an active turn", handle.ID)
	}
	sendCtx, cancel, resetIdle := withIdleTimeout(ctx, sendTimeoutForWithOptions(handle.Agent, a.opts))
	turn := &claudeActiveTurn{
		cancel:    cancel,
		resetIdle: resetIdle,
		pending:   make(map[string]claudeControlMeta),
	}
	a.active[handle.ID] = turn
	return stored, a.opts, sendCtx, turn, nil
}

func (a *ClaudeAdapter) clearActive(id string, turn *claudeActiveTurn) {
	if turn != nil {
		turn.closeStdin()
		if turn.cancel != nil {
			turn.cancel()
		}
	}
	a.mu.Lock()
	if turn == nil || a.active[id] == turn {
		delete(a.active, id)
		if _, exists := a.sessions[id]; !exists {
			delete(a.cancelled, id)
		}
	}
	a.mu.Unlock()
}

// TouchTurn resets the in-flight turn's idle timer so child subagent progress
// keeps a quiet parent turn alive. Without an active turn it is a no-op.
func (a *ClaudeAdapter) TouchTurn(h SessionHandle) {
	a.mu.Lock()
	turn := a.active[strings.TrimSpace(h.ID)]
	a.mu.Unlock()
	if turn != nil {
		resetIdleFunc(turn.resetIdle)
	}
}

func (a *ClaudeAdapter) streamClaudeRun(p claudeStreamParams) {
	defer close(p.outCh)
	defer a.clearActive(p.handle.ID, p.turn)
	runArgs := append(append([]string(nil), p.optsCopy.ExtraArgs...), p.args...)
	mergedEnv := append(append([]string(nil), p.env...), p.optsCopy.envSlice()...)
	var err error
	if p.interactive {
		err = a.runInteractiveStdio(p, mergedEnv, runArgs)
	} else {
		err = parseACPStreamLive(streamExecRequest{
			runner: a.runner, ctx: p.sendCtx, dir: p.ws, bin: a.binName(),
			env: mergedEnv, args: runArgs, provider: ProviderClaude,
		}, func(ev PatchEvent) error {
			return a.emitClaudeEvent(p, ev)
		})
	}
	emitTerminalError(p.ctx, p.sendCtx, p.outCh, err, sendTimeoutForWithOptions(p.handle.Agent, p.optsCopy))
}

func (a *ClaudeAdapter) runInteractiveStdio(p claudeStreamParams, mergedEnv, runArgs []string) error {
	//nolint:gosec // G204: no shell involved; binary comes from adapter config and args are passed directly to exec.
	cmd := exec.CommandContext(p.sendCtx, a.binName(), runArgs...)
	iexec.ConfigureProcessTree(cmd)
	if p.ws != "" {
		cmd.Dir = p.ws
	}
	if len(mergedEnv) > 0 {
		cmd.Env = iexec.MergeEnv(os.Environ(), mergedEnv)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		//nolint:errcheck,gosec // best-effort pipe cleanup on launch failure
		stdin.Close()
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if serr := cmd.Start(); serr != nil {
		//nolint:errcheck,gosec // best-effort pipe cleanup on launch failure
		stdin.Close()
		return serr
	}
	p.turn.setStdin(stdin)

	if werr := p.turn.writeJSON(buildClaudeUserInputEnvelope(p.prompt, p.attachments)); werr != nil {
		return abortClaudeInteractive(cmd, werr)
	}

	scanDone := make(chan struct{})
	var scanDoneOnce sync.Once
	var watcherWG sync.WaitGroup
	closeScanDone := func() {
		scanDoneOnce.Do(func() { close(scanDone) })
		watcherWG.Wait()
	}
	watcherWG.Add(1)
	go func() {
		defer watcherWG.Done()
		select {
		case <-p.sendCtx.Done():
			//nolint:errcheck,gosec // best-effort unblock of the pipe reader on cancellation.
			_ = stdout.Close()
		case <-scanDone:
		}
	}()
	defer closeScanDone()

	err = a.consumeClaudePipe(p, stdout)
	closeScanDone()
	waitErr := cmd.Wait()
	if err != nil {
		if p.sendCtx.Err() != nil && errors.Is(err, os.ErrClosed) {
			return p.sendCtx.Err()
		}
		return err
	}
	if waitErr != nil {
		if ctxErr := p.sendCtx.Err(); ctxErr != nil {
			return ctxErr
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		return &iexec.Error{Name: a.binName(), Msg: msg, Err: waitErr}
	}
	return p.sendCtx.Err()
}

func (t *claudeActiveTurn) setStdin(stdin io.WriteCloser) {
	t.stdinMu.Lock()
	t.stdin = stdin
	t.stdinMu.Unlock()
}

// abortClaudeInteractive tears down cmd after the initial stdin write failed and
// returns the write error as the root cause.
func abortClaudeInteractive(cmd *exec.Cmd, cause error) error {
	if cmd.Cancel != nil {
		//nolint:errcheck // best-effort cancel; cause is the returned failure.
		_ = cmd.Cancel()
	} else {
		//nolint:errcheck,gosec // best-effort teardown: Kill fails when the child already exited.
		cmd.Process.Kill()
	}
	//nolint:errcheck,gosec // best-effort teardown: Wait fails when the child already exited.
	cmd.Wait()
	return cause
}

func (a *ClaudeAdapter) consumeClaudePipe(p claudeStreamParams, stdout io.Reader) error {
	dec := LineDecoder{Provider: ProviderClaude}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		evs, ctrl := dec.decodeClaudeLine(line, p.handle.ID)
		if ctrl != nil {
			a.mu.Lock()
			p.turn.pending[ctrl.RequestID] = *ctrl
			a.mu.Unlock()
		}
		for _, ev := range evs {
			if ev.Validate() != nil {
				continue
			}
			if err := a.emitClaudeEvent(p, ev); err != nil {
				return err
			}
		}
		if isClaudeResultLine([]byte(line)) {
			p.turn.closeStdin()
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func isClaudeResultLine(raw []byte) bool {
	var wire struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &wire) != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(wire.Type), "result")
}

func buildClaudeUserInputEnvelope(prompt string, attachments []Attachment) map[string]any {
	content := []map[string]any{
		{"type": "text", "text": prompt},
	}
	for _, att := range attachments {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(att.MimeType)), "image/") && att.DataBase64 != "" {
			content = append(content, map[string]any{
				"type": "image",
				"source": map[string]any{
					"type":       "base64",
					"media_type": att.MimeType,
					"data":       att.DataBase64,
				},
			})
		}
	}
	return map[string]any{
		"type": "user",
		"message": map[string]any{
			"role":    "user",
			"content": content,
		},
	}
}

func (a *ClaudeAdapter) emitClaudeEvent(p claudeStreamParams, ev PatchEvent) error {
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
	// Any agent output counts as activity: keep the idle window alive
	// even for events filtered out below.
	resetIdleFunc(p.turn.resetIdle)
	if !p.enabled && ev.Kind == EventKindThinking {
		return nil
	}
	if ev.TokensIn > 0 || ev.TokensOut > 0 || ev.ContextTokens > 0 ||
		ev.CacheReadTokens > 0 || ev.CacheWriteTokens > 0 {
		ev.AutoCompactThreshold = claudeAutoCompactThreshold(p.handle.Model, p.optsCopy.AutoCompactWindow)
	}
	select {
	case <-p.ctx.Done():
		return p.ctx.Err()
	case p.outCh <- ev:
		return nil
	}
}

// Compact compacts the native Claude Code session without extra instructions.
func (a *ClaudeAdapter) Compact(ctx context.Context, handle SessionHandle) error {
	return a.CompactWithInstructions(ctx, handle, "")
}

// CompactWithInstructions runs Claude Code's native /compact slash command on
// the resumed provider session. The slash command must open the prompt so
// Claude executes it natively; buildClaudePrompt keeps it raw.
func (a *ClaudeAdapter) CompactWithInstructions(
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
	prompt := "/compact"
	if instr := strings.TrimSpace(instructions); instr != "" {
		prompt = "/compact " + instr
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
				detail = "claude compact failed"
			}
			cancel()
			for range ch {
			}
			return fmt.Errorf("fabrik: claude compact: %s", detail)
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

// ReplyPermission answers a pending Claude Code `can_use_tool` control_request.
func (a *ClaudeAdapter) ReplyPermission(
	ctx context.Context, handle SessionHandle, requestID, decision, message string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	turn, meta, err := a.popPendingControl(handle.ID, requestID)
	if err != nil {
		return err
	}
	dec := strings.ToLower(strings.TrimSpace(decision))
	if dec == "reject" || dec == "deny" {
		msg := strings.TrimSpace(message)
		if msg == "" {
			msg = "User rejected tool execution."
		}
		if err := turn.writeJSON(buildClaudeControlDeny(requestID, msg)); err != nil {
			return err
		}
		resetIdleFunc(turn.resetIdle)
		return nil
	}
	var origInput map[string]any
	if len(meta.Input) > 0 {
		if uerr := json.Unmarshal(meta.Input, &origInput); uerr != nil {
			origInput = map[string]any{}
		}
	}
	if origInput == nil {
		origInput = map[string]any{}
	}
	resp := map[string]any{
		"behavior":     "allow",
		"updatedInput": origInput,
	}
	if dec == "always" && len(meta.PermissionSuggestions) > 0 {
		resp["updatedPermissions"] = meta.PermissionSuggestions
	}
	if err := turn.writeJSON(map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": requestID,
			"response":   resp,
		},
	}); err != nil {
		return err
	}
	resetIdleFunc(turn.resetIdle)
	return nil
}

// ReplyQuestion answers a pending Claude Code `AskUserQuestion` control_request.
func (a *ClaudeAdapter) ReplyQuestion(
	ctx context.Context, handle SessionHandle, formID string, answer map[string]any,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	turn, meta, err := a.popPendingControl(handle.ID, formID)
	if err != nil {
		return err
	}
	updatedInput := buildClaudeQuestionAnswerInput(meta.Input, answer)
	if err := turn.writeJSON(map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": formID,
			"response": map[string]any{
				"behavior":     "allow",
				"updatedInput": updatedInput,
			},
		},
	}); err != nil {
		return err
	}
	resetIdleFunc(turn.resetIdle)
	return nil
}

// RejectQuestion denies a pending Claude Code `AskUserQuestion` control_request.
func (a *ClaudeAdapter) RejectQuestion(ctx context.Context, handle SessionHandle, formID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	turn, _, err := a.popPendingControl(handle.ID, formID)
	if err != nil {
		return err
	}
	if werr := turn.writeJSON(buildClaudeControlDeny(formID, "User dismissed the question.")); werr != nil {
		return werr
	}
	resetIdleFunc(turn.resetIdle)
	return nil
}

func (a *ClaudeAdapter) popPendingControl(sessionID, requestID string) (*claudeActiveTurn, claudeControlMeta, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.sessions[sessionID]; !ok {
		return nil, claudeControlMeta{}, fmt.Errorf("fabrik: unknown session %q", sessionID)
	}
	if a.cancelled[sessionID] {
		return nil, claudeControlMeta{}, fmt.Errorf("fabrik: session %q is cancelled", sessionID)
	}
	turn, ok := a.active[sessionID]
	if !ok || turn == nil {
		return nil, claudeControlMeta{}, fmt.Errorf("fabrik: no active turn for session %q", sessionID)
	}
	meta, ok := turn.pending[requestID]
	if !ok {
		return nil, claudeControlMeta{}, fmt.Errorf("fabrik: unknown pending request %q", requestID)
	}
	delete(turn.pending, requestID)
	return turn, meta, nil
}

func buildClaudeControlDeny(requestID, message string) map[string]any {
	return map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": requestID,
			"response": map[string]any{
				"behavior": "deny",
				"message":  message,
			},
		},
	}
}

func buildClaudeQuestionAnswerInput(rawInput json.RawMessage, answer map[string]any) map[string]any {
	var orig map[string]any
	if uerr := json.Unmarshal(rawInput, &orig); uerr != nil {
		orig = map[string]any{}
	}
	if orig == nil {
		orig = map[string]any{}
	}
	answers := make(map[string]string)
	var questions []struct {
		Question string `json:"question"`
		Header   string `json:"header"`
	}
	if rawQ, ok := orig["questions"]; ok {
		if b, merr := json.Marshal(rawQ); merr == nil {
			if uerr := json.Unmarshal(b, &questions); uerr != nil {
				questions = nil
			}
		}
	}
	for i, q := range questions {
		key := fmt.Sprintf("q%d", i)
		if h := strings.TrimSpace(q.Header); h != "" {
			key = h
		}
		if val, ok := answer[key]; ok {
			answers[q.Question] = stringifyAnswerValue(val)
		} else if val, ok := answer[q.Question]; ok {
			answers[q.Question] = stringifyAnswerValue(val)
		}
	}
	for k, v := range answer {
		if _, exists := answers[k]; !exists && len(questions) == 0 {
			answers[k] = stringifyAnswerValue(v)
		}
	}
	orig["answers"] = answers
	return orig
}

func stringifyAnswerValue(v any) string {
	switch tv := v.(type) {
	case string:
		return tv
	case []string:
		return strings.Join(tv, ", ")
	case []any:
		parts := make([]string, 0, len(tv))
		for _, item := range tv {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(tv)
	}
}

// Interrupt aborts the in-flight turn without permanently cancelling the session.
func (a *ClaudeAdapter) Interrupt(handle SessionHandle) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.sessions[handle.ID]; !ok {
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	if turn, ok := a.active[handle.ID]; ok && turn != nil {
		//nolint:errcheck,gosec // best effort: the interrupt notification may fail while cancel below still aborts the turn.
		turn.writeJSON(map[string]any{
			"type":       "control_request",
			"request_id": "interrupt-" + handle.ID,
			"request":    map[string]any{"subtype": "interrupt"},
		})
		if turn.cancel != nil {
			turn.cancel()
		}
	}
	return nil
}

// Cancel marks the session cancelled, aborts the active CLI call, and blocks sends.
func (a *ClaudeAdapter) Cancel(handle SessionHandle) error {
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
	delete(a.lastAgents, handle.ID)
	if !hasActive {
		delete(a.cancelled, handle.ID)
	}
	return nil
}

func (a *ClaudeAdapter) runtimeFor(
	ctx context.Context, h SessionHandle,
) (runtimeDir, workspace string, env []string, err error) {
	profile := runtimeProfileFromHandle(h)
	dir, _, err := MaterializeRuntimeWithProfile(ctx, ProviderClaude, h.BoardID, h.RepoPath, profile)
	if err != nil {
		return "", "", nil, err
	}
	workspace = claudeWorkspaceDir(dir)
	env = runtimeEnvFor(ProviderClaude, dir, h.RepoPath, runtimeProfileFromHandle(h))
	a.mu.Lock()
	a.runtime[h.ID] = runtimeSlot{dir: dir, env: env, workspace: workspace}
	a.mu.Unlock()
	return dir, workspace, env, nil
}

var (
	_ ACPProvider                     = (*ClaudeAdapter)(nil)
	_ AttachmentProvider              = (*ClaudeAdapter)(nil)
	_ InterruptibleProvider           = (*ClaudeAdapter)(nil)
	_ InteractiveProvider             = (*ClaudeAdapter)(nil)
	_ TurnToucher                     = (*ClaudeAdapter)(nil)
	_ CompactProvider                 = (*ClaudeAdapter)(nil)
	_ CompactWithInstructionsProvider = (*ClaudeAdapter)(nil)
	_ PreparedCompactionProvider      = (*ClaudeAdapter)(nil)
)
