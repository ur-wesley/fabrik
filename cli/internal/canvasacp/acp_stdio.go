package canvasacp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// DefaultACPModels is the static model list for the generic ACP provider.
var DefaultACPModels = []ModelInfo{ //nolint:gochecknoglobals // static fallback, read-only.
	{ID: "default", Label: "Default (ACP Agent)", ReasoningMode: ReasoningModeNone},
}

// acpTransport is the bidirectional JSON-RPC 2.0 channel to one ACP agent process.
type acpTransport interface {
	WriteMessage(msg acpRPCMessage) error
	ReadMessage() (acpRPCMessage, error)
	Close() error
}

// acpStdioOpener spawns the configured binary; tests inject an in-memory pipe pair.
type acpStdioOpener func(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error)

// stdioProcessTransport shells out to a real ACP agent over stdio (line-delimited JSON-RPC).
type stdioProcessTransport struct {
	stdin   io.WriteCloser
	cmd     *exec.Cmd
	reader  *bufio.Reader
	stderr  *bytes.Buffer
	closed  chan struct{}
	wmu     sync.Mutex
	closeMu sync.Mutex
}

func defaultACPStdioOpener(
	ctx context.Context, bin string, args []string, dir string, env []string,
) (acpTransport, error) {
	//nolint:gosec // G204: binary comes from adapter config; no shell involved.
	cmd := exec.CommandContext(ctx, bin, args...)
	//nolint:contextcheck // ConfigureProcessTree takes no ctx: cmd.Cancel needs an uncancelled tree-kill context.
	iexec.ConfigureProcessTree(cmd)
	if strings.TrimSpace(dir) != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = iexec.MergeEnv(os.Environ(), env)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		//nolint:errcheck,gosec // best-effort cleanup.
		stdin.Close()
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		//nolint:errcheck,gosec // best-effort cleanup.
		stdin.Close()
		return nil, err
	}
	return &stdioProcessTransport{
		cmd: cmd, stdin: stdin,
		reader: bufio.NewReaderSize(stdout, 4*1024*1024),
		stderr: &stderr, closed: make(chan struct{}),
	}, nil
}

func (t *stdioProcessTransport) WriteMessage(msg acpRPCMessage) error {
	if msg.JSONRPC == "" {
		msg.JSONRPC = acpRPCVersion
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_, err = t.stdin.Write(raw)
	return err
}

func (t *stdioProcessTransport) ReadMessage() (acpRPCMessage, error) {
	for {
		line, err := t.reader.ReadBytes('\n')
		if err != nil && len(line) == 0 {
			return acpRPCMessage{}, err
		}
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			if err != nil {
				return acpRPCMessage{}, err
			}
			continue
		}
		var msg acpRPCMessage
		if jerr := json.Unmarshal(line, &msg); jerr != nil {
			if err != nil {
				return acpRPCMessage{}, err
			}
			continue
		}
		return msg, nil
	}
}

func (t *stdioProcessTransport) Close() error {
	t.closeMu.Lock()
	defer t.closeMu.Unlock()
	select {
	case <-t.closed:
		return nil
	default:
		close(t.closed)
	}
	//nolint:errcheck,gosec // best-effort teardown.
	t.stdin.Close()
	if t.cmd != nil && t.cmd.Process != nil {
		//nolint:errcheck,gosec // best-effort teardown: the process is exiting anyway.
		_ = t.cmd.Process.Kill()
	}
	//nolint:errcheck,gosec // best-effort wait.
	t.cmd.Wait()
	return nil
}

// pendingACPPermission remembers one session/request_permission request.
type pendingACPPermission struct {
	requestID json.RawMessage
	options   []acpPermissionOption
}

type stdioSessionState struct {
	transport   acpTransport
	terms       *acpTerminalManager
	pending     map[string]*pendingACPPermission
	agentID     string
	workspace   string
	accessMode  string
	nextReqID   int64
	writeMu     sync.Mutex
	pendingMu   sync.Mutex
	loadSupport bool
}

// StdioACPAdapter is a spec-compliant JSON-RPC 2.0 ACP stdio client.
type StdioACPAdapter struct {
	sessions  map[string]SessionHandle
	states    map[string]*stdioSessionState
	active    map[string]*stdioActiveTurn
	cancelled map[string]bool
	opener    acpStdioOpener
	opts      AdapterOptions
	nextID    int
	mu        sync.Mutex
}

type stdioActiveTurn struct {
	cancel    context.CancelFunc
	resetIdle func()
}

// NewStdioACPAdapter builds an adapter that spawns real agent binaries.
func NewStdioACPAdapter(opts AdapterOptions) *StdioACPAdapter {
	return &StdioACPAdapter{
		opts: opts, sessions: map[string]SessionHandle{},
		states: map[string]*stdioSessionState{}, active: map[string]*stdioActiveTurn{},
		cancelled: map[string]bool{}, opener: defaultACPStdioOpener,
	}
}

// NewStdioACPAdapterWithOpener injects a transport opener (tests use io.Pipe fakes).
func NewStdioACPAdapterWithOpener(opts AdapterOptions, opener acpStdioOpener) *StdioACPAdapter {
	if opener == nil {
		opener = defaultACPStdioOpener
	}
	return &StdioACPAdapter{
		opts: opts, sessions: map[string]SessionHandle{},
		states: map[string]*stdioSessionState{}, active: map[string]*stdioActiveTurn{},
		cancelled: map[string]bool{}, opener: opener,
	}
}

// SetOptions replaces binary/args/env overrides.
func (a *StdioACPAdapter) SetOptions(opts AdapterOptions) {
	a.mu.Lock()
	a.opts = opts
	a.mu.Unlock()
}

// Name reports ProviderACP.
func (a *StdioACPAdapter) Name() Provider { return ProviderACP }

// ListModels returns the static default model.
func (a *StdioACPAdapter) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]ModelInfo(nil), DefaultACPModels...), nil
}

// StartSession mints a deterministic handle.
func (a *StdioACPAdapter) StartSession(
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
		model = "default"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nextID++
	h := SessionHandle{
		ID: fmrAcpsessID(a.nextID), Provider: ProviderACP,
		BoardID: boardID, Model: model, Scope: append([]string(nil), scope...),
	}
	a.sessions[h.ID] = h
	return h, nil
}

func fmrAcpsessID(n int) string { return fmt.Sprintf("acp-sess-%d", n) }

// Send streams one prompt turn over JSON-RPC 2.0 stdio.
func (a *StdioACPAdapter) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	return a.SendWithAttachments(ctx, handle, userMsg, nil)
}

// SendWithAttachments streams a prompt with image/resource parts.
func (a *StdioACPAdapter) SendWithAttachments(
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
	a.mu.Lock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		a.mu.Unlock()
		return nil, fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		a.mu.Unlock()
		return nil, fmt.Errorf("fabrik: session %q is cancelled", handle.ID)
	}
	if _, busy := a.active[handle.ID]; busy {
		a.mu.Unlock()
		return nil, fmt.Errorf("fabrik: session %q already has an active turn", handle.ID)
	}
	optsCopy := a.opts
	if strings.TrimSpace(optsCopy.Binary) == "" {
		a.mu.Unlock()
		return nil, fmt.Errorf(
			"fabrik: ACP provider requires a configured binary path in Settings " +
				"(e.g. opencode with args [acp] or claude-code-acp)",
		)
	}
	sendCtx, cancel, resetIdle := withIdleTimeout(ctx, sendTimeoutForWithOptions(stored.Agent, optsCopy))
	turn := &stdioActiveTurn{cancel: cancel, resetIdle: resetIdle}
	a.active[handle.ID] = turn
	a.mu.Unlock()

	effective := mergeSessionHandleOverrides(stored, handle)
	outCh := make(chan PatchEvent)
	go func() {
		defer close(outCh)
		defer a.clearActive(handle.ID, turn)
		if runErr := a.runPromptTurn(ctx, sendCtx, effective, optsCopy, userMsg, attachments, outCh); runErr != nil {
			idleFor := sendTimeoutForWithOptions(effective.Agent, optsCopy)
			ev := PatchEvent{Kind: EventKindError, Status: "error", Title: "Agent run failed", Detail: runErr.Error()}
			if ctx.Err() != nil || sendCtx.Err() != nil {
				ev = PatchEvent{
					Kind: EventKindActivity, Title: "Cancelled", Status: "cancelled",
					Detail: activityCancelDetail(ctx, sendCtx, runErr, idleFor),
				}
			}
			select {
			case <-ctx.Done():
			case <-sendCtx.Done():
				// Prefer not to block when the turn already timed out.
				select {
				case <-ctx.Done():
				case outCh <- ev:
				}
			case outCh <- ev:
			}
		}
	}()
	return outCh, nil
}

func (a *StdioACPAdapter) clearActive(id string, turn *stdioActiveTurn) {
	if turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	a.mu.Lock()
	if cur, ok := a.active[id]; ok && cur == turn {
		delete(a.active, id)
	}
	a.mu.Unlock()
}

// TouchTurn resets the in-flight turn's idle timer so child subagent progress
// keeps a quiet parent turn alive. Without an active turn it is a no-op.
func (a *StdioACPAdapter) TouchTurn(h SessionHandle) {
	a.mu.Lock()
	turn := a.active[strings.TrimSpace(h.ID)]
	a.mu.Unlock()
	if turn != nil {
		resetIdleFunc(turn.resetIdle)
	}
}

func (a *StdioACPAdapter) runPromptTurn(
	ctx, sendCtx context.Context,
	handle SessionHandle, opts AdapterOptions,
	userMsg string, attachments []Attachment, outCh chan<- PatchEvent,
) error {
	resumedTurn := a.hasLiveSession(handle.ID)
	st, err := a.ensureSession(sendCtx, handle, opts)
	if err != nil {
		return err
	}
	idRaw, err := a.writePromptRequest(st, handle, userMsg, attachments, resumedTurn)
	if err != nil {
		return err
	}
	emit := a.turnEmitter(ctx, sendCtx, handle, st, outCh)
	return a.pumpTurnMessages(ctx, sendCtx, st, handle, idRaw, emit)
}

// turnEmitter builds the per-turn event sink: it stamps the provider session id,
// honours cancellation, and keeps the idle window alive on any agent output.
func (a *StdioACPAdapter) turnEmitter(
	ctx, sendCtx context.Context, handle SessionHandle, st *stdioSessionState, outCh chan<- PatchEvent,
) func(PatchEvent) error {
	return func(ev PatchEvent) error {
		if strings.TrimSpace(ev.ProviderSessionID) == "" {
			ev.ProviderSessionID = st.agentID
		}
		a.mu.Lock()
		dead := a.cancelled[handle.ID]
		var idleReset func()
		if t := a.active[handle.ID]; t != nil {
			idleReset = t.resetIdle
		}
		a.mu.Unlock()
		if dead || ctx.Err() != nil {
			return ctx.Err()
		}
		// Any agent output counts as activity: keep the idle window alive.
		resetIdleFunc(idleReset)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sendCtx.Done():
			return sendCtx.Err()
		case outCh <- ev:
			return nil
		}
	}
}

// hasLiveSession reports whether this session already ran a turn; the next
// prompt is then a resumed turn and gets the scoped resume prompt.
func (a *StdioACPAdapter) hasLiveSession(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.states[id]
	return ok
}

// writePromptRequest sends session/prompt and returns the raw request id.
func (a *StdioACPAdapter) writePromptRequest(
	st *stdioSessionState, handle SessionHandle, userMsg string, attachments []Attachment, resumed bool,
) (json.RawMessage, error) {
	prompt := acpBuildPromptParts(acpPromptText(handle, userMsg, resumed), attachments)
	st.writeMu.Lock()
	st.nextReqID++
	promptID := st.nextReqID
	st.writeMu.Unlock()
	idRaw, err := json.Marshal(promptID)
	if err != nil {
		return nil, err
	}
	params, err := json.Marshal(map[string]any{"sessionId": st.agentID, "prompt": prompt})
	if err != nil {
		return nil, err
	}
	msg := acpRPCMessage{JSONRPC: acpRPCVersion, ID: idRaw, Method: acpMethodSessionPrompt, Params: params}
	if werr := a.writeMsg(st, msg); werr != nil {
		return nil, werr
	}
	return idRaw, nil
}

// pumpTurnMessages reads agent messages until the prompt response arrives.
func (a *StdioACPAdapter) pumpTurnMessages(
	ctx, sendCtx context.Context, st *stdioSessionState, handle SessionHandle,
	idRaw json.RawMessage, emit func(PatchEvent) error,
) error {
	for {
		if sendCtx.Err() != nil {
			return sendCtx.Err()
		}
		msg, rerr := st.transport.ReadMessage()
		if rerr != nil {
			if sendCtx.Err() != nil {
				return sendCtx.Err()
			}
			return rerr
		}
		done, herr := a.handleTurnMessage(ctx, st, idRaw, msg, emit)
		if herr != nil {
			return herr
		}
		if done {
			return nil
		}
	}
}

// handleTurnMessage dispatches one inbound message and reports whether the
// prompt response arrived, which ends the turn.
func (a *StdioACPAdapter) handleTurnMessage(
	ctx context.Context, st *stdioSessionState,
	idRaw json.RawMessage, msg acpRPCMessage, emit func(PatchEvent) error,
) (bool, error) {
	if len(msg.ID) > 0 && acpIDEquals(msg.ID, idRaw) && (len(msg.Result) > 0 || msg.Error != nil) {
		if msg.Error != nil {
			return true, fmt.Errorf("fabrik: ACP prompt failed: %s", strings.TrimSpace(msg.Error.Message))
		}
		return true, nil
	}
	if strings.TrimSpace(msg.Method) == "" {
		// Unsolicited response (e.g. late handshake): ignore.
		return false, nil
	}
	if len(msg.ID) > 0 {
		return false, a.handleAgentRequest(ctx, st, msg, emit)
	}
	return false, emitSessionUpdateNotification(st, msg, emit)
}

// decodeSessionUpdateParams extracts the raw `update` object of session/update params.
func decodeSessionUpdateParams(params json.RawMessage) (json.RawMessage, bool) {
	var p struct {
		Update json.RawMessage `json:"update"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, false
	}
	return p.Update, len(p.Update) > 0
}

// emitSessionUpdateNotification emits the events of a session/update notification.
func emitSessionUpdateNotification(
	st *stdioSessionState, msg acpRPCMessage, emit func(PatchEvent) error,
) error {
	if strings.TrimSpace(msg.Method) != acpMethodSessionUpdate {
		return nil
	}
	update, ok := decodeSessionUpdateParams(msg.Params)
	if !ok {
		return nil
	}
	return emitSessionUpdates(st, update, emit)
}

// emitSessionUpdates decodes one session/update payload and emits its valid events.
func emitSessionUpdates(st *stdioSessionState, update json.RawMessage, emit func(PatchEvent) error) error {
	for _, ev := range decodeACPSessionUpdate(update, st.terms.snapshot) {
		if verr := ev.Validate(); verr != nil {
			continue
		}
		if eerr := emit(ev); eerr != nil {
			return eerr
		}
	}
	return nil
}
func acpIDEquals(a, b json.RawMessage) bool {
	return strings.TrimSpace(string(a)) == strings.TrimSpace(string(b))
}

func (a *StdioACPAdapter) writeMsg(st *stdioSessionState, msg acpRPCMessage) error {
	st.writeMu.Lock()
	defer st.writeMu.Unlock()
	return st.transport.WriteMessage(msg)
}

func (a *StdioACPAdapter) ensureSession(
	ctx context.Context, handle SessionHandle, opts AdapterOptions,
) (*stdioSessionState, error) {
	if st := a.reuseSession(handle); st != nil {
		return st, nil
	}
	bin := strings.TrimSpace(opts.Binary)
	if bin == "" {
		return nil, fmt.Errorf(
			"fabrik: ACP provider requires a configured binary path in Settings " +
				"(e.g. opencode with args [acp] or claude-code-acp)",
		)
	}
	st, err := a.spawnSession(ctx, handle, opts, bin)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.states[handle.ID] = st
	if stored, ok := a.sessions[handle.ID]; ok {
		stored.ProviderSessionID = st.agentID
		a.sessions[handle.ID] = stored
	}
	a.mu.Unlock()
	return st, nil
}

// reuseSession returns the cached session state, refreshing its access mode so
// read-only guards follow the latest handle.
func (a *StdioACPAdapter) reuseSession(handle SessionHandle) *stdioSessionState {
	a.mu.Lock()
	st, ok := a.states[handle.ID]
	if !ok {
		a.mu.Unlock()
		return nil
	}
	am := strings.TrimSpace(handle.AccessMode)
	if am == "" {
		if stored, sok := a.sessions[handle.ID]; sok {
			am = strings.TrimSpace(stored.AccessMode)
		}
	}
	a.mu.Unlock()
	if am != "" {
		st.accessMode = am
		st.terms.setReadOnly(acpIsReadOnly(am))
	}
	return st
}

// spawnSession starts the agent process and performs the ACP handshake.
func (a *StdioACPAdapter) spawnSession(
	ctx context.Context, handle SessionHandle, opts AdapterOptions, bin string,
) (*stdioSessionState, error) {
	workspace := acpWorkspaceDir(handle.RepoPath)
	env := append([]string(nil), opts.envSlice()...)
	// Pin the resolved fabrik CLI so the agent's MCP configs and shell tools
	// never pick up a stale `fabrik` earlier on PATH.
	env = append(env, fabrikBinEnvOverrides(handle.RepoPath)...)
	transport, err := a.opener(ctx, bin, append([]string(nil), opts.ExtraArgs...), workspace, env)
	if err != nil {
		return nil, err
	}
	st := &stdioSessionState{
		transport:  transport,
		workspace:  workspace,
		accessMode: strings.TrimSpace(handle.AccessMode),
		terms:      newACPTerminalManager(acpIsReadOnly(handle.AccessMode)),
		pending:    map[string]*pendingACPPermission{},
		nextReqID:  1,
	}
	agentID, err := a.handshakeSession(ctx, st, handle)
	if err != nil {
		//nolint:errcheck,gosec // best-effort cleanup of the half-open transport.
		transport.Close()
		return nil, err
	}
	st.agentID = agentID
	return st, nil
}

// acpWorkspaceDir resolves the workspace root for a session.
func acpWorkspaceDir(repoPath string) string {
	if ws := strings.TrimSpace(repoPath); ws != "" {
		return ws
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return ""
}

// handshakeSession runs initialize plus session/new (or session/load).
func (a *StdioACPAdapter) handshakeSession(
	ctx context.Context, st *stdioSessionState, handle SessionHandle,
) (string, error) {
	initRes, err := a.acpRequest(ctx, st, acpMethodInitialize, map[string]any{
		"protocolVersion": acpProtocolVersion,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": true, "writeTextFile": true},
			"terminal": true,
		},
	})
	if err != nil {
		return "", err
	}
	loadSupport := acpLoadSessionSupport(initRes)
	st.loadSupport = loadSupport
	return a.openAgentSession(ctx, st, handle, loadSupport)
}

// openAgentSession resumes a stored provider session when the agent supports
// session/load, otherwise it starts a fresh one.
func (a *StdioACPAdapter) openAgentSession(
	ctx context.Context, st *stdioSessionState, handle SessionHandle, loadSupport bool,
) (string, error) {
	resumeID := a.resumeSessionID(handle)
	if resumeID != "" && loadSupport {
		res, err := a.acpRequest(ctx, st, acpMethodSessionLoad, map[string]any{
			"sessionId":  resumeID,
			"mcpServers": acpSessionServers(handle),
			"cwd":        st.workspace,
		})
		if err != nil {
			return "", err
		}
		agentID, err := acpSessionIDFrom(res)
		if err != nil {
			return "", err
		}
		if agentID == "" {
			agentID = resumeID
		}
		return agentID, nil
	}
	res, err := a.acpRequest(ctx, st, acpMethodSessionNew, map[string]any{
		"cwd":        st.workspace,
		"mcpServers": acpSessionServers(handle),
	})
	if err != nil {
		return "", err
	}
	agentID, err := acpSessionIDFrom(res)
	if err != nil {
		return "", err
	}
	if agentID == "" {
		return "", fmt.Errorf("fabrik: ACP agent did not return a session id")
	}
	return agentID, nil
}

// resumeSessionID resolves the provider session id a handle wants to resume.
func (a *StdioACPAdapter) resumeSessionID(handle SessionHandle) string {
	if id := strings.TrimSpace(handle.ProviderSessionID); id != "" {
		return id
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if stored, ok := a.sessions[handle.ID]; ok {
		return strings.TrimSpace(stored.ProviderSessionID)
	}
	return ""
}

// acpLoadSessionSupport reports whether the agent advertised session/load.
func acpLoadSessionSupport(raw json.RawMessage) bool {
	var out struct {
		AgentCapabilities struct {
			LoadSession *bool `json:"loadSession"`
		} `json:"agentCapabilities"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return false
	}
	return out.AgentCapabilities.LoadSession != nil && *out.AgentCapabilities.LoadSession
}

// acpSessionIDFrom extracts sessionId from an ACP response payload.
func acpSessionIDFrom(raw json.RawMessage) (string, error) {
	var out struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.SessionID), nil
}

// acpRequest sends one JSON-RPC request on st and returns its result payload.
func (a *StdioACPAdapter) acpRequest(
	ctx context.Context, st *stdioSessionState, method string, params map[string]any,
) (json.RawMessage, error) {
	rawParams, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	st.writeMu.Lock()
	st.nextReqID++
	reqID := st.nextReqID
	st.writeMu.Unlock()
	idRaw, err := json.Marshal(reqID)
	if err != nil {
		return nil, err
	}
	msg := acpRPCMessage{JSONRPC: acpRPCVersion, ID: idRaw, Method: method, Params: rawParams}
	if werr := a.writeMsg(st, msg); werr != nil {
		return nil, werr
	}
	return acpReadResponse(ctx, st.transport, idRaw)
}

// acpReadResponse reads until the response with the given id arrives.
func acpReadResponse(ctx context.Context, t acpTransport, id json.RawMessage) (json.RawMessage, error) {
	want := strings.TrimSpace(string(id))
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg, err := t.ReadMessage()
		if err != nil {
			return nil, err
		}
		if len(msg.ID) > 0 && strings.TrimSpace(string(msg.ID)) == want {
			if msg.Error != nil {
				return nil, fmt.Errorf("fabrik: ACP request failed: %s", strings.TrimSpace(msg.Error.Message))
			}
			if len(msg.Result) == 0 {
				return json.RawMessage(`{}`), nil
			}
			return msg.Result, nil
		}
		// Ignore stray notifications during handshake.
	}
}

// handleAgentRequest answers one inbound agent->client request.
func (a *StdioACPAdapter) handleAgentRequest(
	ctx context.Context, st *stdioSessionState, msg acpRPCMessage, emit func(PatchEvent) error,
) error {
	method := strings.TrimSpace(msg.Method)
	switch method {
	case acpMethodRequestPermission:
		return a.handlePermissionRequest(st, msg, emit)
	case acpMethodSessionUpdate:
		return a.handleSessionUpdateRequest(st, msg, emit)
	default:
		return a.handleClientMethod(ctx, st, method, msg)
	}
}

// validPatchEvent reports whether an event is safe to surface.
func validPatchEvent(ev PatchEvent) (PatchEvent, bool) {
	if err := ev.Validate(); err != nil {
		return ev, false
	}
	return ev, true
}

// handlePermissionRequest records the pending request and surfaces the prompt.
func (a *StdioACPAdapter) handlePermissionRequest(
	st *stdioSessionState, msg acpRPCMessage, emit func(PatchEvent) error,
) error {
	ev, _, options := decodeACPPermission(msg.Params)
	permID := ""
	if ev.Permission != nil {
		permID = strings.TrimSpace(ev.Permission.ID)
	}
	if permID == "" {
		permID = strings.TrimSpace(string(msg.ID))
		if ev.Permission != nil {
			ev.Permission.ID = permID
		}
	}
	ev.TaskID = permID
	// Record pending before any early return: ReplyPermission needs the options.
	st.pendingMu.Lock()
	st.pending[permID] = &pendingACPPermission{
		requestID: append([]byte(nil), msg.ID...),
		options:   append([]acpPermissionOption(nil), options...),
	}
	st.pendingMu.Unlock()
	ev, ok := validPatchEvent(ev)
	if !ok {
		return nil
	}
	return emit(ev)
}

// handleSessionUpdateRequest emits a session/update sent as a request and acks it.
func (a *StdioACPAdapter) handleSessionUpdateRequest(
	st *stdioSessionState, msg acpRPCMessage, emit func(PatchEvent) error,
) error {
	if update, ok := decodeSessionUpdateParams(msg.Params); ok {
		if eerr := emitSessionUpdates(st, update, emit); eerr != nil {
			return eerr
		}
	}
	if len(msg.ID) == 0 {
		return nil
	}
	// session/update as request (some agents send with id): acknowledge.
	return a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: msg.ID, Result: json.RawMessage(`{}`)})
}

// handleClientMethod serves fs/* and terminal/* requests issued by the agent.
func (a *StdioACPAdapter) handleClientMethod(
	ctx context.Context, st *stdioSessionState, method string, msg acpRPCMessage,
) error {
	res, rerr, handled := acpDispatchClientRequest(
		ctx, st.workspace, st.accessMode, st.terms, method, msg.Params,
	)
	if !handled {
		return a.writeMsg(st, acpRPCMessage{
			JSONRPC: acpRPCVersion,
			ID:      msg.ID,
			Error:   &acpRPCError{Code: acpMethodNotFoundCode, Message: "method not found: " + method},
		})
	}
	if rerr != nil {
		return a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: msg.ID, Error: rerr})
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	return a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: msg.ID, Result: raw})
}

// Interrupt sends session/cancel without dropping the session.
func (a *StdioACPAdapter) Interrupt(handle SessionHandle) error {
	a.mu.Lock()
	st, ok := a.states[handle.ID]
	if _, known := a.sessions[handle.ID]; !known {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	if !ok || st == nil {
		a.mu.Unlock()
		return nil
	}
	if turn, busy := a.active[handle.ID]; busy && turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	a.mu.Unlock()
	params, err := json.Marshal(map[string]any{"sessionId": st.agentID})
	if err != nil {
		return err
	}
	return a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, Method: acpMethodSessionCancel, Params: params})
}

// Cancel aborts the turn, closes stdio/terminals, and drops session state.
func (a *StdioACPAdapter) Cancel(handle SessionHandle) error {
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
	st := a.states[handle.ID]
	delete(a.states, handle.ID)
	delete(a.sessions, handle.ID)
	if _, hasActive := a.active[handle.ID]; !hasActive {
		delete(a.cancelled, handle.ID)
	}
	a.mu.Unlock()
	if turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	if st != nil {
		st.terms.closeAll()
		//nolint:errcheck,gosec // best-effort transport close.
		st.transport.Close()
	}
	return nil
}

// takePending resolves and consumes one pending permission request.
func takePending(st *stdioSessionState, requestID string) *pendingACPPermission {
	key := strings.TrimSpace(requestID)
	st.pendingMu.Lock()
	defer st.pendingMu.Unlock()
	pend, ok := st.pending[key]
	if !ok && len(st.pending) == 1 {
		// Single outstanding request: honour the caller's id as an alias.
		for k, v := range st.pending {
			pend, ok = v, true
			delete(st.pending, k)
		}
	}
	delete(st.pending, key)
	if !ok {
		return nil
	}
	// Drop a now-single alias entry pointing at the consumed request.
	if len(st.pending) == 1 {
		for k, v := range st.pending {
			if v == pend {
				delete(st.pending, k)
			}
		}
	}
	return pend
}

// ReplyPermission answers a pending session/request_permission request.
func (a *StdioACPAdapter) ReplyPermission(
	ctx context.Context, handle SessionHandle, requestID, decision, message string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	st, ok := a.states[handle.ID]
	if _, known := a.sessions[handle.ID]; !known {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: session %q is cancelled", handle.ID)
	}
	if !ok || st == nil {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: no active session transport for %q", handle.ID)
	}
	a.mu.Unlock()
	pend := takePending(st, requestID)
	if pend == nil {
		return fmt.Errorf("fabrik: unknown pending request %q", requestID)
	}
	_ = message
	payload := acpOutcomeForDecision(decision, pend.options)
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if werr := a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: pend.requestID, Result: raw}); werr != nil {
		return werr
	}
	// A user reply is activity: give the agent a fresh idle window to respond.
	a.mu.Lock()
	var idleReset func()
	if t := a.active[handle.ID]; t != nil {
		idleReset = t.resetIdle
	}
	a.mu.Unlock()
	resetIdleFunc(idleReset)
	return nil
}

// ReplyQuestion is unsupported: standard ACP uses request_permission forms.
func (a *StdioACPAdapter) ReplyQuestion(
	ctx context.Context, handle SessionHandle, formID string, answer map[string]any,
) error {
	return fmt.Errorf("fabrik: ACP provider does not support questions (standard ACP uses request_permission)")
}

// RejectQuestion is unsupported: standard ACP uses request_permission forms.
func (a *StdioACPAdapter) RejectQuestion(ctx context.Context, handle SessionHandle, formID string) error {
	return fmt.Errorf("fabrik: ACP provider does not support questions (standard ACP uses request_permission)")
}
func acpBuildPromptParts(text string, attachments []Attachment) []map[string]any {
	parts := []map[string]any{{"type": "text", "text": text}}
	for _, att := range attachments {
		mime := strings.ToLower(strings.TrimSpace(att.MimeType))
		if strings.HasPrefix(mime, "image/") && strings.TrimSpace(att.DataBase64) != "" {
			if _, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(att.DataBase64)); derr == nil {
				parts = append(parts, map[string]any{
					"type": "image", "mimeType": att.MimeType, "data": strings.TrimSpace(att.DataBase64),
				})
				continue
			}
		}
		// Text/file attachments become resource parts.
		body := strings.TrimSpace(att.TextContent)
		if body == "" && strings.TrimSpace(att.Path) != "" {
			//nolint:gosec // G304: attachment path comes from the staged user upload.
			if raw, rerr := os.ReadFile(att.Path); rerr == nil {
				body = string(raw)
			}
		}
		if body == "" && strings.TrimSpace(att.DataBase64) != "" {
			if raw, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(att.DataBase64)); derr == nil {
				body = string(raw)
			}
		}
		name := strings.TrimSpace(att.Name)
		if name == "" {
			name = "attachment"
		}
		parts = append(parts, map[string]any{
			"type": "resource",
			"resource": map[string]any{
				"uri":  "file://" + name,
				"text": body,
			},
		})
	}
	return parts
}

func acpSessionServers(handle SessionHandle) []map[string]any {
	p := runtimeProfileFromHandle(handle)
	if p.toolSpec() != "chat" {
		return acpConvertMCPServers(handle.MCPServers)
	}
	if !isFabrikMCPEnabled(p) {
		var enabled []RuntimeMCPServer
		for _, s := range handle.MCPServers {
			if s.Enabled && !strings.EqualFold(s.Name, "fabrik") {
				enabled = append(enabled, s)
			}
		}
		return acpConvertMCPServers(enabled)
	}
	entry := standardFabrikMCPServerEntry(handle.RepoPath, p)
	entry["name"] = "fabrik"
	env := []map[string]string{}
	for name, value := range entry["env"].(map[string]string) {
		env = append(env, map[string]string{"name": name, "value": value})
	}
	entry["env"] = env
	return []map[string]any{entry}
}

func acpConvertMCPServers(servers []RuntimeMCPServer) []map[string]any {
	out := make([]map[string]any, 0, len(servers))
	for _, s := range servers {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			continue
		}
		entry := map[string]any{"name": name}
		if t := strings.TrimSpace(s.Transport); t != "" {
			entry["transport"] = t
		}
		if u := strings.TrimSpace(s.URL); u != "" {
			entry["url"] = u
		}
		if len(s.Command) > 0 {
			entry["command"] = s.Command[0]
			if len(s.Command) > 1 {
				entry["args"] = s.Command[1:]
			}
		}
		if len(s.Env) > 0 {
			entry["env"] = s.Env
		}
		if len(s.Headers) > 0 {
			entry["headers"] = s.Headers
		}
		out = append(out, entry)
	}
	return out
}

var (
	_ ACPProvider           = (*StdioACPAdapter)(nil)
	_ InteractiveProvider   = (*StdioACPAdapter)(nil)
	_ InterruptibleProvider = (*StdioACPAdapter)(nil)
	_ AttachmentProvider    = (*StdioACPAdapter)(nil)
	_ TurnToucher           = (*StdioACPAdapter)(nil)
)
