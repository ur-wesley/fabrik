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
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	stderr *bytes.Buffer
	wmu    sync.Mutex
	closed chan struct{}
	closeMu sync.Mutex
}

func defaultACPStdioOpener(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error) {
	//nolint:gosec // G204: binary comes from adapter config; no shell involved.
	cmd := exec.CommandContext(ctx, bin, args...)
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
	sessionID string
}

type stdioSessionState struct {
	transport   acpTransport
	writeMu     sync.Mutex
	agentID     string
	loadSupport bool
	workspace   string
	accessMode  string
	terms       *acpTerminalManager
	pendingMu   sync.Mutex
	pending     map[string]*pendingACPPermission
	nextReqID   int64
}

// StdioACPAdapter is a spec-compliant JSON-RPC 2.0 ACP stdio client.
type StdioACPAdapter struct {
	mu        sync.Mutex
	opts      AdapterOptions
	sessions  map[string]SessionHandle
	states    map[string]*stdioSessionState
	active    map[string]*stdioActiveTurn
	cancelled map[string]bool
	nextID    int
	opener    acpStdioOpener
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
func (a *StdioACPAdapter) StartSession(ctx context.Context, boardID, model string, scope []string) (SessionHandle, error) {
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
func (a *StdioACPAdapter) SendWithAttachments(ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment) (<-chan PatchEvent, error) {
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
		return nil, fmt.Errorf("fabrik: ACP provider requires a configured binary path in Settings (e.g. opencode with args [acp] or claude-code-acp)")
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
				ev = PatchEvent{Kind: EventKindActivity, Title: "Cancelled", Status: "cancelled", Detail: activityCancelDetail(ctx, sendCtx, runErr, idleFor)}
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

func (a *StdioACPAdapter) runPromptTurn(
	ctx, sendCtx context.Context,
	handle SessionHandle, opts AdapterOptions,
	userMsg string, attachments []Attachment, outCh chan<- PatchEvent,
) error {
	st, err := a.ensureSession(sendCtx, handle, opts)
	if err != nil {
		return err
	}
	emit := func(ev PatchEvent) error {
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
	prompt := acpBuildPromptParts(userMsg, attachments)
	st.writeMu.Lock()
	st.nextReqID++
	promptID := st.nextReqID
	st.writeMu.Unlock()
	idRaw, _ := json.Marshal(promptID)
	params, _ := json.Marshal(map[string]any{"sessionId": st.agentID, "prompt": prompt})
	if werr := a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: idRaw, Method: acpMethodSessionPrompt, Params: params}); werr != nil {
		return werr
	}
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
		// Response to our prompt?
		if len(msg.ID) > 0 && acpIDEquals(msg.ID, idRaw) && (len(msg.Result) > 0 || msg.Error != nil) {
			if msg.Error != nil {
				return fmt.Errorf("fabrik: ACP prompt failed: %s", strings.TrimSpace(msg.Error.Message))
			}
			// Prompt completed; surface stopReason when present.
			var res struct {
				StopReason string `json:"stopReason"`
				StopReasonAlt string `json:"stop_reason"`
			}
			if len(msg.Result) > 0 {
				_ = json.Unmarshal(msg.Result, &res)
			}
			_ = res
			return nil
		}
		// Incoming notification or request.
		if strings.TrimSpace(msg.Method) != "" {
			if len(msg.ID) > 0 {
				// Request from agent.
				if herr := a.handleAgentRequest(sendCtx, st, handle, msg, emit); herr != nil {
					return herr
				}
			} else {
				// Notification.
				if strings.TrimSpace(msg.Method) == acpMethodSessionUpdate {
					var p struct {
						SessionID string          `json:"sessionId"`
						SessionIDAlt string       `json:"session_id"`
						Update    json.RawMessage `json:"update"`
					}
					if jerr := json.Unmarshal(msg.Params, &p); jerr == nil && len(p.Update) > 0 {
						for _, ev := range decodeACPSessionUpdate(p.Update, st.terms.snapshot) {
							if verr := ev.Validate(); verr != nil {
								continue
							}
							if eerr := emit(ev); eerr != nil {
								return eerr
							}
						}
					}
				}
			}
			continue
		}
		// Unsolicited response (e.g. late handshake): ignore.
	}
}

func acpIDEquals(a, b json.RawMessage) bool {
	return strings.TrimSpace(string(a)) == strings.TrimSpace(string(b))
}

func (a *StdioACPAdapter) writeMsg(st *stdioSessionState, msg acpRPCMessage) error {
	st.writeMu.Lock()
	defer st.writeMu.Unlock()
	return st.transport.WriteMessage(msg)
}

func (a *StdioACPAdapter) ensureSession(ctx context.Context, handle SessionHandle, opts AdapterOptions) (*stdioSessionState, error) {
	a.mu.Lock()
	if st, ok := a.states[handle.ID]; ok {
		a.mu.Unlock()
		// Refresh access mode for read-only guards.
		am := strings.TrimSpace(handle.AccessMode)
		if am == "" {
			if stored, ok2 := a.sessions[handle.ID]; ok2 {
				am = strings.TrimSpace(stored.AccessMode)
			}
		}
		if am != "" {
			st.accessMode = am
			st.terms.setReadOnly(acpIsReadOnly(am))
		}
		return st, nil
	}
	a.mu.Unlock()

	bin := strings.TrimSpace(opts.Binary)
	if bin == "" {
		return nil, fmt.Errorf("fabrik: ACP provider requires a configured binary path in Settings (e.g. opencode with args [acp] or claude-code-acp)")
	}
	workspace := strings.TrimSpace(handle.RepoPath)
	if workspace == "" {
		if wd, werr := os.Getwd(); werr == nil {
			workspace = wd
		}
	}
	dir := workspace
	env := append([]string(nil), opts.envSlice()...)
	// Pin the resolved fabrik CLI so the agent's MCP configs and shell tools
	// never pick up a stale `fabrik` earlier on PATH.
	env = append(env, fabrikBinEnvOverrides(handle.RepoPath)...)

	transport, err := a.opener(ctx, bin, append([]string(nil), opts.ExtraArgs...), dir, env)
	if err != nil {
		return nil, err
	}
	st := &stdioSessionState{
		transport: transport, workspace: workspace,
		accessMode: strings.TrimSpace(handle.AccessMode),
		terms:      newACPTerminalManager(acpIsReadOnly(handle.AccessMode)),
		pending:    map[string]*pendingACPPermission{},
		nextReqID:  1,
	}
	// initialize handshake.
	initParams, _ := json.Marshal(map[string]any{
		"protocolVersion": acpProtocolVersion,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": true, "writeTextFile": true},
			"terminal": true,
		},
	})
	st.nextReqID++
	initIDRaw, _ := json.Marshal(st.nextReqID)
	st.writeMu.Lock()
	werr := transport.WriteMessage(acpRPCMessage{JSONRPC: acpRPCVersion, ID: initIDRaw, Method: acpMethodInitialize, Params: initParams})
	st.writeMu.Unlock()
	if werr != nil {
		transport.Close()
		return nil, werr
	}
	initRes, rerr := acpReadResponse(ctx, transport, initIDRaw)
	if rerr != nil {
		transport.Close()
		return nil, rerr
	}
	var initOut struct {
		AgentCapabilities struct {
			LoadSession *bool `json:"loadSession"`
		} `json:"agentCapabilities"`
	}
	_ = json.Unmarshal(initRes, &initOut)
	loadSupport := initOut.AgentCapabilities.LoadSession != nil && *initOut.AgentCapabilities.LoadSession

	// session/new or session/load.
	resumeID := strings.TrimSpace(handle.ProviderSessionID)
	if resumeID == "" {
		a.mu.Lock()
		if stored, ok := a.sessions[handle.ID]; ok {
			resumeID = strings.TrimSpace(stored.ProviderSessionID)
		}
		a.mu.Unlock()
	}
	var agentID string
	if resumeID != "" && loadSupport {
		loadParams, _ := json.Marshal(map[string]any{"sessionId": resumeID, "cwd": workspace})
		st.nextReqID++
		loadIDRaw, _ := json.Marshal(st.nextReqID)
		st.writeMu.Lock()
		werr = transport.WriteMessage(acpRPCMessage{JSONRPC: acpRPCVersion, ID: loadIDRaw, Method: acpMethodSessionLoad, Params: loadParams})
		st.writeMu.Unlock()
		if werr != nil {
			transport.Close()
			return nil, werr
		}
		loadRes, rerr := acpReadResponse(ctx, transport, loadIDRaw)
		if rerr != nil {
			transport.Close()
			return nil, rerr
		}
		var out struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(loadRes, &out)
		agentID = strings.TrimSpace(out.SessionID)
		if agentID == "" {
			agentID = resumeID
		}
	} else {
		newParams, _ := json.Marshal(map[string]any{
			"cwd":        workspace,
			"mcpServers": acpConvertMCPServers(handle.MCPServers),
		})
		st.nextReqID++
		newIDRaw, _ := json.Marshal(st.nextReqID)
		st.writeMu.Lock()
		werr = transport.WriteMessage(acpRPCMessage{JSONRPC: acpRPCVersion, ID: newIDRaw, Method: acpMethodSessionNew, Params: newParams})
		st.writeMu.Unlock()
		if werr != nil {
			transport.Close()
			return nil, werr
		}
		newRes, rerr := acpReadResponse(ctx, transport, newIDRaw)
		if rerr != nil {
			transport.Close()
			return nil, rerr
		}
		var out struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(newRes, &out)
		agentID = strings.TrimSpace(out.SessionID)
		if agentID == "" {
			return nil, fmt.Errorf("fabrik: ACP agent did not return a session id")
		}
	}
	st.agentID = agentID
	st.loadSupport = loadSupport
	a.mu.Lock()
	a.states[handle.ID] = st
	if stored, ok := a.sessions[handle.ID]; ok {
		stored.ProviderSessionID = agentID
		a.sessions[handle.ID] = stored
	}
	a.mu.Unlock()
	return st, nil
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

func (a *StdioACPAdapter) handleAgentRequest(
	ctx context.Context, st *stdioSessionState, handle SessionHandle,
	msg acpRPCMessage, emit func(PatchEvent) error,
) error {
	method := strings.TrimSpace(msg.Method)
	switch method {
	case acpMethodRequestPermission:
		ev, _, options := decodeACPPermission(msg.Params)
		reqKey := strings.TrimSpace(string(msg.ID))
		permID := ""
		if ev.Permission != nil {
			permID = strings.TrimSpace(ev.Permission.ID)
		}
		if permID == "" {
			permID = reqKey
			if ev.Permission != nil {
				ev.Permission.ID = permID
			}
		}
		ev.TaskID = permID
		st.pendingMu.Lock()
		st.pending[permID] = &pendingACPPermission{requestID: append([]byte(nil), msg.ID...), options: append([]acpPermissionOption(nil), options...)}
		st.pendingMu.Unlock()
		st.pendingMu.Lock()
		_ = st
		st.pendingMu.Unlock()
		if verr := ev.Validate(); verr != nil {
			// Still record pending so ReplyPermission works; skip emit.
			return nil
		}
		return emit(ev)
	case acpMethodSessionUpdate:
		var p struct {
			Update json.RawMessage `json:"update"`
		}
		if jerr := json.Unmarshal(msg.Params, &p); jerr == nil && len(p.Update) > 0 {
			for _, ev := range decodeACPSessionUpdate(p.Update, st.terms.snapshot) {
				if verr := ev.Validate(); verr != nil {
					continue
				}
				if eerr := emit(ev); eerr != nil {
					return eerr
				}
			}
		}
		// session/update as request (some agents send with id): acknowledge.
		if len(msg.ID) > 0 {
			res, _ := json.Marshal(map[string]any{})
			_ = a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: msg.ID, Result: res})
		}
		return nil
	default:
		res, rerr, handled := acpDispatchClientRequest(st.workspace, st.accessMode, st.terms, method, msg.Params)
		if !handled {
			errPayload, _ := json.Marshal(&acpRPCError{Code: -32601, Message: "method not found: " + method})
			_ = a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: msg.ID, Error: &acpRPCError{Code: -32601, Message: "method not found: " + method}})
			_ = errPayload
			return nil
		}
		if rerr != nil {
			_ = a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: msg.ID, Error: rerr})
			return nil
		}
		raw, _ := json.Marshal(res)
		if len(raw) == 0 {
			raw = json.RawMessage(`{}`)
		}
		_ = ctx
		return a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: msg.ID, Result: raw})
	}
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
	params, _ := json.Marshal(map[string]any{"sessionId": st.agentID})
	_ = a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, Method: acpMethodSessionCancel, Params: params})
	return nil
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

// ReplyPermission answers a pending session/request_permission request.
func (a *StdioACPAdapter) ReplyPermission(ctx context.Context, handle SessionHandle, requestID, decision, message string) error {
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
	st.pendingMu.Lock()
	pend, ok := st.pending[strings.TrimSpace(requestID)]
	if !ok {
		// Fallback: match by raw request key or single pending entry.
		for k, v := range st.pending {
			if k == strings.TrimSpace(requestID) {
				pend = v
				ok = true
				break
			}
		}
		if !ok && len(st.pending) == 1 {
			for _, v := range st.pending {
				pend = v
				ok = true
				break
			}
			// Consume the single entry under the requested key.
			delete(st.pending, strings.TrimSpace(requestID))
		}
	}
	if ok {
		delete(st.pending, strings.TrimSpace(requestID))
		if len(st.pending) == 1 {
			// Also drop the consumed single entry alias.
			for k := range st.pending {
				if st.pending[k] == pend {
					delete(st.pending, k)
					break
				}
			}
		}
	}
	st.pendingMu.Unlock()
	if !ok || pend == nil {
		return fmt.Errorf("fabrik: unknown pending request %q", requestID)
	}
	_ = message
	payload, _ := acpOutcomeForDecision(decision, pend.options)
	raw, _ := json.Marshal(payload)
	if err := a.writeMsg(st, acpRPCMessage{JSONRPC: acpRPCVersion, ID: pend.requestID, Result: raw}); err != nil {
		return err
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
func (a *StdioACPAdapter) ReplyQuestion(ctx context.Context, handle SessionHandle, formID string, answer map[string]any) error {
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
)
