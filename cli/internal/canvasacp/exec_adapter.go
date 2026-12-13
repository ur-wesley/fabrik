package canvasacp

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// execMaxLineBytes bounds one stdout line; agent transcripts can be long.
const execMaxLineBytes = 4 * 1024 * 1024

// ExecAdapter drives any headless agent CLI as an ACPProvider: one process per
// turn, events read from its stdout. ProviderInstanceConfig.Command is the argv
// template, so no bespoke integration code is needed per app.
type ExecAdapter struct {
	launcher  execLauncher
	sessions  map[string]SessionHandle
	cancelled map[string]bool
	active    map[string]*execTurn
	id        string
	cfg       ProviderInstanceConfig
	nextID    int
	mu        sync.Mutex
}

// execTurn is one in-flight turn; cancel aborts it.
type execTurn struct {
	cancel context.CancelFunc
}

// NewExecAdapter builds an adapter for the named instance. A nil launcher (or
// none given) runs real child processes.
func NewExecAdapter(id string, cfg ProviderInstanceConfig, launchers ...execLauncher) *ExecAdapter {
	launcher := execLauncher(defaultExecLauncher)
	for _, l := range launchers {
		if l != nil {
			launcher = l
		}
	}
	return &ExecAdapter{
		id: strings.TrimSpace(id), cfg: cfg, launcher: launcher,
		sessions: map[string]SessionHandle{}, cancelled: map[string]bool{},
		active: map[string]*execTurn{},
	}
}

// SetConfig replaces the instance config (command template, output mode, env).
func (a *ExecAdapter) SetConfig(cfg ProviderInstanceConfig) {
	a.mu.Lock()
	a.cfg = cfg
	a.mu.Unlock()
}

// Name reports the instance id rather than a driver name: the exec driver has
// no fixed identity, and the id is what the user picked. Callers that need the
// driver compare ProviderInstanceConfig.Driver instead.
func (a *ExecAdapter) Name() Provider { return Provider(a.id) }

// ListModels returns the configured model list, else the default model, else an
// empty slice (the app decides its own models).
func (a *ExecAdapter) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	models := make([]ModelInfo, 0, len(cfg.Models))
	for _, id := range cfg.Models {
		clean := strings.TrimSpace(id)
		if clean == "" {
			continue
		}
		models = append(models, ModelInfo{ID: clean, Label: clean, ReasoningMode: ReasoningModeNone})
	}
	if len(models) == 0 {
		if def := strings.TrimSpace(cfg.DefaultModel); def != "" {
			models = append(models, ModelInfo{ID: def, Label: def, ReasoningMode: ReasoningModeNone})
		}
	}
	return models, nil
}

// StartSession mints a handle and records the model; no process starts until
// the first Send.
func (a *ExecAdapter) StartSession(
	ctx context.Context, boardID, model string, scope []string,
) (SessionHandle, error) {
	if err := ctx.Err(); err != nil {
		return SessionHandle{}, err
	}
	clean := strings.TrimSpace(boardID)
	if clean == "" {
		return SessionHandle{}, fmt.Errorf("fabrik: board id is required")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	picked := strings.TrimSpace(model)
	if picked == "" {
		picked = strings.TrimSpace(a.cfg.DefaultModel)
	}
	a.nextID++
	h := SessionHandle{
		ID:       fmt.Sprintf("exec-sess-%d", a.nextID),
		Provider: a.Name(),
		BoardID:  clean,
		Model:    picked,
		Scope:    append([]string(nil), scope...),
	}
	a.sessions[h.ID] = h
	return h, nil
}

// Send runs one turn: it resolves the command template, starts the process, and
// streams its output as PatchEvents until the process exits and the channel
// closes.
func (a *ExecAdapter) Send(
	ctx context.Context, handle SessionHandle, userMsg string,
) (<-chan PatchEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(userMsg) == "" {
		return nil, fmt.Errorf("fabrik: message is required")
	}
	cfg, stored, err := a.beginTurn(handle)
	if err != nil {
		return nil, err
	}
	accessArgs, aerr := execAccessArgs(cfg, firstNonEmptyTrimmed(handle.AccessMode, stored.AccessMode))
	if aerr != nil {
		return nil, aerr
	}
	turnCtx, cancel := execTurnContext(ctx, cfg.TimeoutSec)
	turn := &execTurn{cancel: cancel}
	if err := a.registerTurn(handle.ID, turn); err != nil {
		cancel()
		return nil, err
	}
	workDir := execWorkDir(handle, stored)
	effective := mergeSessionHandleOverrides(stored, handle)
	plan, perr := buildExecTurnPlan(cfg, execTurnValues{
		Prompt:   execTurnPrompt(effective, userMsg),
		Model:    execTurnModel(handle, stored, cfg),
		WorkDir:  workDir,
		Thinking: firstNonEmptyTrimmed(handle.ThinkingLevel, stored.ThinkingLevel),
	})
	if perr != nil {
		a.clearTurn(handle.ID, turn)
		return nil, perr
	}
	plan.Args = append(plan.Args, accessArgs...)
	proc, lerr := a.launcher(turnCtx, plan.Name, execSpec{
		Dir: workDir, Env: execTurnEnv(cfg.Env, handle, stored), Args: plan.Args, Stdin: plan.Stdin,
	})
	if lerr != nil {
		a.clearTurn(handle.ID, turn)
		plan.close()
		return nil, lerr
	}
	outCh := make(chan PatchEvent)
	go a.streamExecTurn(turnCtx, ctx, handle.ID, cfg, turn, plan, proc, outCh)
	return outCh, nil
}

// beginTurn validates the session and snapshots the config for one turn.
func (a *ExecAdapter) beginTurn(handle SessionHandle) (ProviderInstanceConfig, SessionHandle, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		return ProviderInstanceConfig{}, SessionHandle{}, fmt.Errorf(
			"fabrik: unknown session %q", handle.ID,
		)
	}
	if a.cancelled[handle.ID] {
		return ProviderInstanceConfig{}, SessionHandle{}, fmt.Errorf(
			"fabrik: session %q is cancelled", handle.ID,
		)
	}
	return a.cfg, stored, nil
}

// registerTurn claims the session's single active-turn slot.
func (a *ExecAdapter) registerTurn(id string, turn *execTurn) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelled[id] {
		return fmt.Errorf("fabrik: session %q is cancelled", id)
	}
	if _, busy := a.active[id]; busy {
		return fmt.Errorf("fabrik: session %q already has an active turn", id)
	}
	a.active[id] = turn
	return nil
}

// clearTurn releases the active-turn slot of exactly this turn.
func (a *ExecAdapter) clearTurn(id string, turn *execTurn) {
	if turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	a.mu.Lock()
	if cur, ok := a.active[id]; ok && cur == turn {
		delete(a.active, id)
	}
	a.mu.Unlock()
}

// streamExecTurn pumps the child's stdout into events and closes the channel.
func (a *ExecAdapter) streamExecTurn(
	turnCtx, parentCtx context.Context, sessionID string,
	cfg ProviderInstanceConfig, turn *execTurn,
	plan execTurnPlan, proc execProc, out chan<- PatchEvent,
) {
	defer close(out)
	defer a.clearTurn(sessionID, turn)
	defer plan.close()
	started := time.Now()
	stopWatch := watchExecProcess(turnCtx, proc)
	defer stopWatch()

	usage, readErr := pumpExecOutput(turnCtx, cfg.Output, proc, out)
	waitErr := proc.Wait()
	if parentCtx.Err() != nil {
		return
	}
	if turnCtx.Err() != nil {
		emitEvent(turnCtx, out, PatchEvent{
			Kind: EventKindError, Status: "error", Title: "Agent run failed",
			Detail: fmt.Sprintf("exec turn timed out after %ds", cfg.TimeoutSec),
		})
		return
	}
	if readErr != nil {
		emitEvent(turnCtx, out, PatchEvent{
			Kind: EventKindError, Status: "error", Title: "Agent run failed",
			Detail: fmt.Sprintf("reading agent stdout: %v", readErr),
		})
		return
	}
	if waitErr != nil {
		emitEvent(turnCtx, out, execFailureEvent(proc, waitErr))
		return
	}
	emitEvent(turnCtx, out, PatchEvent{
		Kind:       EventKindActivity,
		Status:     "finish",
		Title:      "Step finished",
		Detail:     execUsageDetail(usage),
		DurationMS: int(time.Since(started).Milliseconds()),
		TokensIn:   usage.In,
		TokensOut:  usage.Out,
	})
}

// pumpExecOutput reads stdout line by line, emitting events, and returns the
// usage totals it observed plus any stdout read error.
func pumpExecOutput(
	ctx context.Context, output string, proc execProc, out chan<- PatchEvent,
) (execUsage, error) {
	mode, err := normalizeExecOutput(output)
	if err != nil {
		mode = OutputText
	}
	var usage execUsage
	scanner := bufio.NewScanner(proc.Stdout())
	scanner.Buffer(make([]byte, 0, 64*1024), execMaxLineBytes)
	for scanner.Scan() {
		if ctx.Err() != nil {
			//nolint:nilerr // cancellation is reported by the caller; return the usage collected so far.
			return usage, nil
		}
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if mode == OutputJSONL {
			res := parseExecLine(line)
			usage = usage.merge(res.Usage)
			for _, ev := range res.Events {
				if !emitEvent(ctx, out, ev) {
					return usage, nil
				}
			}
			continue
		}
		if !emitEvent(ctx, out, PatchEvent{Kind: EventKindText, Reply: line + "\n"}) {
			return usage, nil
		}
	}
	if ctx.Err() != nil {
		//nolint:nilerr // cancellation is reported by the caller; return the usage collected so far.
		return usage, nil
	}
	if err := scanner.Err(); err != nil {
		return usage, err
	}
	return usage, nil
}

// execFailureEvent builds the error event for a non-zero exit, carrying a short
// stderr tail.
func execFailureEvent(proc execProc, waitErr error) PatchEvent {
	detail := tailLines(proc.StderrTail(), execStderrLines)
	if detail == "" {
		detail = waitErr.Error()
	}
	return PatchEvent{
		Kind: EventKindError, Status: "error", Title: "Agent run failed", Detail: detail,
	}
}

// tailLines keeps the last n lines of s.
func tailLines(s string, n int) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// execUsageDetail renders a token summary for the closing activity event.
func execUsageDetail(usage execUsage) string {
	if usage.In == 0 && usage.Out == 0 {
		return ""
	}
	return fmt.Sprintf("tokens in %d, out %d", usage.In, usage.Out)
}

// emitEvent sends ev unless the turn is already over.
func emitEvent(ctx context.Context, out chan<- PatchEvent, ev PatchEvent) bool {
	select {
	case <-ctx.Done():
		return false
	case out <- ev:
		return true
	}
}

// execTurnPrompt hydrates the outgoing text for a hosted interactive session.
// An exec CLI keeps no provider session between turns, so every interactive
// turn is a first turn and must carry the same host context, access guard and
// agent frame as the other adapters. Headless queue packets and delegated child
// prompts pass through unchanged.
func execTurnPrompt(effective SessionHandle, userMsg string) string {
	if p := runtimeProfileFromHandle(effective); !p.interactive() && !p.restricted() {
		return userMsg
	}
	return buildOpenCodePrompt(effective, userMsg)
}

// execWorkDir is the turn's working directory: the handle repo path, else the
// process working directory.
func execWorkDir(handle, stored SessionHandle) string {
	if dir := strings.TrimSpace(handle.RepoPath); dir != "" {
		return dir
	}
	if dir := strings.TrimSpace(stored.RepoPath); dir != "" {
		return dir
	}
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}

// execTurnModel picks the model the handle asked for, else the stored session
// model, else the instance default.
func execTurnModel(handle, stored SessionHandle, cfg ProviderInstanceConfig) string {
	if m := strings.TrimSpace(handle.Model); m != "" {
		return m
	}
	if m := strings.TrimSpace(stored.Model); m != "" {
		return m
	}
	return strings.TrimSpace(cfg.DefaultModel)
}

// firstNonEmptyTrimmed returns the first value with content.
func firstNonEmptyTrimmed(values ...string) string {
	for _, v := range values {
		if clean := strings.TrimSpace(v); clean != "" {
			return clean
		}
	}
	return ""
}

// envList renders env overrides as KEY=VAL lines.
func envList(env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

// execTurnEnv merges the instance env with the handle-scoped Fabrik env. The
// exec driver cannot receive MCP servers over a protocol, so a `fabrik mcp`
// spawned by the child CLI learns its board, repo, depth, and access mode here.
func execTurnEnv(cfgEnv map[string]string, handle, stored SessionHandle) []string {
	merged := make(map[string]string, len(cfgEnv)+4)
	for k, v := range cfgEnv {
		merged[k] = v
	}
	for k, v := range execHandleEnv(handle, stored) {
		merged[k] = v
	}
	return envList(merged)
}

// execHandleEnv is the handle-scoped Fabrik env of one turn: only non-empty
// values are exported, so a plain session keeps the CLI's own environment.
func execHandleEnv(handle, stored SessionHandle) map[string]string {
	env := map[string]string{}
	if p := runtimeProfileFromHandle(handle); p.toolSpec() == "chat" {
		env["FABRIK_MCP_TOOLS"] = p.toolSpec()
		if fabrikMCPDisabled(handle) {
			env["FABRIK_MCP_TOOLS"] = "none"
		}
		env[FabrikMCPAgentEnv] = "1"
		applyProfileMCPEnv(env, handle.RepoPath, p)
	}
	if board := firstNonEmptyTrimmed(handle.BoardID, stored.BoardID); board != "" {
		env["FABRIK_BOARD_ID"] = board
	}
	if repo := firstNonEmptyTrimmed(handle.RepoPath, stored.RepoPath); repo != "" {
		env["FABRIK_REPO_PATH"] = repo
	}
	if depth := firstPositiveInt(handle.SubagentDepth, stored.SubagentDepth); depth > 0 {
		env["FABRIK_SUBAGENT_DEPTH"] = strconv.Itoa(depth)
	}
	if mode := firstNonEmptyTrimmed(handle.AccessMode, stored.AccessMode); mode != "" {
		env["FABRIK_ACCESS_MODE"] = mode
	}
	return env
}

// firstPositiveInt returns the first value greater than zero.
func firstPositiveInt(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}

// TouchTurn is a no-op: the exec driver bounds a turn by wall-clock timeout,
// not by an idle window, so there is no idle timer to reset.
func (a *ExecAdapter) TouchTurn(SessionHandle) {}

// Cancel aborts the session's in-flight turn and refuses new ones.
func (a *ExecAdapter) Cancel(handle SessionHandle) error {
	a.mu.Lock()
	if _, ok := a.sessions[handle.ID]; !ok {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	a.cancelled[handle.ID] = true
	turn := a.active[handle.ID]
	a.mu.Unlock()
	if turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	return nil
}

// Interrupt aborts the in-flight turn but keeps the session usable.
func (a *ExecAdapter) Interrupt(handle SessionHandle) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.sessions[handle.ID]; !ok {
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	if turn := a.active[handle.ID]; turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	return nil
}

// Compile-time checks: the exec driver is a full provider plus a cancellable one.
var (
	_ ACPProvider           = (*ExecAdapter)(nil)
	_ InterruptibleProvider = (*ExecAdapter)(nil)
	_ TurnToucher           = (*ExecAdapter)(nil)
)
