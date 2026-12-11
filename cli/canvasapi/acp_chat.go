package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// ChatSendOut is the result of one chat send: the persisted session, the
// streamed events and the reply texts.
type ChatSendOut struct {
	Events           []PatchEvent `json:"events"`
	Replies          []string     `json:"replies"`
	Session          ACPSession   `json:"session"`
	ArtifactsChanged bool         `json:"artifacts_changed,omitempty"`
}

// ActiveChatTurn describes an in-flight turn for a chat session and its
// buffered PatchEvents so re-mounted views can reconcile live progress.
type ActiveChatTurn struct {
	// TurnID identifies a turn for its whole life, and after it ends it is the last turn's id. It is the turn's
	// start time in RFC3339Nano, the same value the turn's patch and done events carry.
	TurnID    string       `json:"turn_id"`
	StartedAt string       `json:"started_at,omitempty"`
	Events    []PatchEvent `json:"events"`
	LastIndex int          `json:"last_index"`
	Active    bool         `json:"active"`
}

const maxActiveTurnEvents = 500

// maxActiveTurnBytes caps the serialized live-turn buffer at 2 MB so a runaway
// provider stream (noisy logs, huge diffs) cannot bloat memory or flood
// remote clients. appendEvent drops events past either cap (E14).
const maxActiveTurnBytes = 2 * 1024 * 1024

// ErrTurnInFlight is what a send returns when its session already has an active turn. Such a send began no turn,
// so its error belongs to no turn and must not end the running one.
var ErrTurnInFlight = errors.New("[turn_in_flight] fabrik: session already has an active turn")

// TurnError is a send error that happened after the send began its turn. TurnID names that turn, so a window
// that is following it can end the turn when the send fails. Code is the classifyTurnError class of the failure
// ("unknown" stays empty so the message renders bare, as before).
type TurnError struct {
	Err    error
	TurnID string
	Code   string
}

// Error renders "[<code>] <msg>" for a known non-unknown code, else the bare
// message as before so user-visible text and string assertions stay unchanged.
func (e *TurnError) Error() string {
	if e.Code != "" && e.Code != string(TurnErrUnknown) {
		return "[" + e.Code + "] " + e.Err.Error()
	}
	return e.Err.Error()
}

// Unwrap exposes the underlying error to errors.Is and errors.As.
func (e *TurnError) Unwrap() error { return e.Err }

// inFlightChatTurn is the live turn of one session. Fields are ordered for
// pointer-word packing; the comments below keep their meaning.
type inFlightChatTurn struct {
	startedAt time.Time
	cancel    context.CancelFunc
	// emitFn is the turn's live emitter: artifact bookkeeping plus the
	// caller's emit callback. It never appends to the turn buffer, so a
	// synthetic event is recorded exactly once.
	emitFn func(ev PatchEvent, index int)
	turnID string
	events []PatchEvent
	// injectedActivity buffers synthetic child-subagent events so the turn's
	// persisted activity feed keeps them at the point where they happened.
	injectedActivity []PatchEvent
	lastIndex        int
	// bytesUsed tracks the serialized size of buffered events against
	// maxActiveTurnBytes.
	bytesUsed int
	// nextIndex is the index the next emitted event receives.
	nextIndex int
	// emitMu serializes monotonic index allocation and emission so the
	// provider stream and injected subagent events never race or emit
	// out-of-order indexes.
	emitMu sync.Mutex
}

// setEmitter registers the turn's live emitter. It is called once the turn has
// its emit callback, so the provider stream and injected subagent events share
// one emission path.
func (t *inFlightChatTurn) setEmitter(fn func(ev PatchEvent, index int)) {
	if t == nil {
		return
	}
	t.emitMu.Lock()
	t.emitFn = fn
	t.emitMu.Unlock()
}

// emitRecorded buffers ev on the turn through s.appendEvent and emits it
// through the registered emitter, both under emitMu so indexes stay monotonic
// and no window sees an out-of-order index.
func (t *inFlightChatTurn) emitRecorded(s *activeTurnStore, id string, ev PatchEvent) int {
	if t == nil {
		return -1
	}
	t.emitMu.Lock()
	defer t.emitMu.Unlock()
	idx := t.nextIndex
	t.nextIndex++
	s.appendEvent(id, t, ev, idx)
	if t.emitFn != nil {
		t.emitFn(ev, idx)
	}
	return idx
}

// drainInjectedActivity returns the synthetic child events buffered since the
// last drain and clears the buffer.
func (t *inFlightChatTurn) drainInjectedActivity() []PatchEvent {
	if t == nil {
		return nil
	}
	t.emitMu.Lock()
	defer t.emitMu.Unlock()
	if len(t.injectedActivity) == 0 {
		return nil
	}
	out := t.injectedActivity
	t.injectedActivity = nil
	return out
}

type activeTurnStore struct {
	turns map[string]*inFlightChatTurn
	// lastTurn keeps the id of each session's most recent turn after that turn ends.
	lastTurn map[string]string
	mu       sync.Mutex
}

//nolint:gochecknoglobals // active turn state is intentionally tracked process-wide.
var defaultActiveTurns = &activeTurnStore{
	turns:    map[string]*inFlightChatTurn{},
	lastTurn: map[string]string{},
}

func (s *activeTurnStore) begin(id string, cancel context.CancelFunc) (*inFlightChatTurn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turns[id] != nil {
		return nil, fmt.Errorf("%w: session %q", ErrTurnInFlight, id)
	}
	turn := &inFlightChatTurn{
		cancel:    cancel,
		startedAt: time.Now().UTC(),
		lastIndex: -1,
	}
	turn.turnID = turn.startedAt.Format(time.RFC3339Nano)
	s.lastTurn[id] = turn.turnID
	s.turns[id] = turn
	return turn, nil
}

func (s *activeTurnStore) end(id string, turn *inFlightChatTurn) {
	s.mu.Lock()
	if s.turns[id] == turn {
		delete(s.turns, id)
	}
	s.mu.Unlock()
}

func (s *activeTurnStore) appendEvent(id string, turn *inFlightChatTurn, ev PatchEvent, index int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turns[id] != turn {
		return
	}
	if index > turn.lastIndex {
		turn.lastIndex = index
	}
	if ev.Kind == canvasacp.EventKindText && !ev.BoardDirty && len(turn.events) > 0 {
		last := &turn.events[len(turn.events)-1]
		if last.Kind == canvasacp.EventKindText && !last.BoardDirty {
			if turn.bytesUsed+len(ev.Reply) > maxActiveTurnBytes {
				return
			}
			turn.bytesUsed += len(ev.Reply)
			last.Reply += ev.Reply
			return
		}
	}
	if len(turn.events) >= maxActiveTurnEvents {
		return
	}
	if size := serializedPatchEventSize(ev); turn.bytesUsed+size > maxActiveTurnBytes {
		return
	} else {
		turn.bytesUsed += size
	}
	turn.events = append(turn.events, ev)
}

// emitSynthetic injects a synthetic event (a child subagent step forwarded by
// an MCP subprocess) into the session's active turn. It reports whether the
// event was delivered: an idle session, or a turn_id that names a different
// turn, delivers nothing. The event is buffered on the turn, remembered for the
// activity feed, and emitted through the turn's live emitter with the next
// monotonic index.
func (s *activeTurnStore) emitSynthetic(sessionID, turnID string, ev PatchEvent) bool {
	id := strings.TrimSpace(sessionID)
	if id == "" {
		return false
	}
	s.mu.Lock()
	turn := s.turns[id]
	s.mu.Unlock()
	if turn == nil {
		return false
	}
	// turnID is set once at begin and never mutated, so reading it is safe.
	if want := strings.TrimSpace(turnID); want != "" && want != turn.turnID {
		return false
	}
	if ev.TS == 0 {
		ev.TS = time.Now().UnixMilli()
	}
	turn.emitMu.Lock()
	defer turn.emitMu.Unlock()
	idx := turn.nextIndex
	turn.nextIndex++
	s.appendEvent(id, turn, ev, idx)
	if len(turn.injectedActivity) < maxActivityEvents {
		turn.injectedActivity = append(turn.injectedActivity, ev)
	}
	if turn.emitFn != nil {
		turn.emitFn(ev, idx)
	}
	// Child progress is parent activity too: reset the live provider turn's
	// idle timer so a quiet parent survives a long child run.
	s.touch(id)
	return true
}

// touch resets the live provider turn's idle timer for sessionID when the
// provider implements TurnToucher. Providers without an idle window simply do
// not implement it, so the lookup is a no-op for them.
func (s *activeTurnStore) touch(sessionID string) {
	id := strings.TrimSpace(sessionID)
	if id == "" {
		return
	}
	entry, ok := defaultChatStore.get(id)
	if !ok || entry.provider == nil {
		return
	}
	if toucher, ok := entry.provider.(canvasacp.TurnToucher); ok {
		toucher.TouchTurn(entry.handle)
	}
}

// serializedPatchEventSize approximates the serialized size of one buffered
// event for the live-turn byte budget.
func serializedPatchEventSize(ev PatchEvent) int {
	if raw, err := json.Marshal(ev); err == nil {
		return len(raw)
	}
	return len(ev.Reply) + len(ev.Detail) + len(ev.Title) + 64
}

func (s *activeTurnStore) cancel(id string) bool {
	s.mu.Lock()
	turn := s.turns[id]
	var fn context.CancelFunc
	if turn != nil {
		fn = turn.cancel
	}
	s.mu.Unlock()
	if turn == nil {
		return false
	}
	if fn != nil {
		fn()
	}
	return true
}

func (s *activeTurnStore) snapshot(id string) ActiveChatTurn {
	s.mu.Lock()
	defer s.mu.Unlock()
	turn := s.turns[id]
	if turn == nil {
		return ActiveChatTurn{Active: false, LastIndex: -1, Events: []PatchEvent{}, TurnID: s.lastTurn[id]}
	}
	evs := make([]PatchEvent, len(turn.events))
	copy(evs, turn.events)
	return ActiveChatTurn{
		Active:    true,
		TurnID:    turn.turnID,
		LastIndex: turn.lastIndex,
		StartedAt: turn.startedAt.Format(time.RFC3339Nano),
		Events:    evs,
	}
}

// startedSessions maps every session with an in-flight turn to that turn's start time.
func (s *activeTurnStore) startedSessions() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]time.Time, len(s.turns))
	for id, turn := range s.turns {
		out[id] = turn.startedAt
	}
	return out
}

func (s *activeTurnStore) reset() {
	s.mu.Lock()
	clear(s.lastTurn)
	for id, turn := range s.turns {
		if turn != nil && turn.cancel != nil {
			turn.cancel()
		}
		delete(s.turns, id)
	}
	s.mu.Unlock()
}

// GetActiveChatTurn reports whether sessionID currently has an in-flight turn
// and returns the PatchEvents buffered for that turn.
func GetActiveChatTurn(sessionID string) ActiveChatTurn {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ActiveChatTurn{Active: false, Events: []PatchEvent{}}
	}
	return defaultActiveTurns.snapshot(sid)
}

type chatEntry struct {
	provider canvasacp.ACPProvider
	handle   SessionHandle
}

type chatSessionStore struct {
	entries map[string]chatEntry
	mu      sync.Mutex
}

//nolint:gochecknoglobals // live chat sessions are intentionally cached process-wide.
var defaultChatStore = &chatSessionStore{
	entries: map[string]chatEntry{},
}

func (s *chatSessionStore) get(id string) (chatEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[id]
	return e, ok
}

func (s *chatSessionStore) set(id string, e chatEntry) {
	s.mu.Lock()
	s.entries[id] = e
	s.mu.Unlock()
}

func (s *chatSessionStore) delete(id string) {
	s.mu.Lock()
	delete(s.entries, id)
	s.mu.Unlock()
}

func (s *chatSessionStore) update(id string, fn func(*SessionHandle)) {
	s.mu.Lock()
	if e, ok := s.entries[id]; ok {
		fn(&e.handle)
		s.entries[id] = e
	}
	s.mu.Unlock()
}

// StartChatOptions configures optional initial overrides on chat start.
type StartChatOptions struct {
	Agent           string `json:"agent,omitempty"`
	ThinkingLevel   string `json:"thinking_level,omitempty"`
	AccessMode      string `json:"access_mode,omitempty"`
	ToolsConfigJSON string `json:"tools_config_json,omitempty"`
}

// StartChat persists an ACP session row and opens the live provider handle.
func StartChat(boardID, provider, model, scopeJSON string) (ACPSession, error) {
	return StartChatWithOptions(boardID, provider, model, scopeJSON, StartChatOptions{})
}

// StartChatWithOptions persists an ACP session with initial overrides in one round-trip.
func StartChatWithOptions(boardID, provider, model, scopeJSON string, opts StartChatOptions) (ACPSession, error) {
	ctx := background()
	if strings.TrimSpace(scopeJSON) == "" {
		scopeJSON = "{}"
	}
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	provider, isInstance, err := resolveProviderOrInstanceIn(cfg, provider)
	if err != nil {
		return ACPSession{}, err
	}
	if isInstance {
		// Instances carry their own model list: the built-in per-provider
		// allowlist below does not apply to them.
		inst, _ := AgentInstance(cfg, provider)
		model, err = resolveStartInstanceModel(ctx, cfg, provider, model, inst)
	} else {
		model, err = resolveStartProviderModel(ctx, cfg, provider, model)
	}
	if err != nil {
		return ACPSession{}, err
	}
	agent, accessMode := resolveChatDefaults(cfg, opts)
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx,
		strings.TrimSpace(boardID), provider, model, scopeJSON, canvasstore.CreateACPSessionOptions{
			Agent: agent, ThinkingLevel: opts.ThinkingLevel, AccessMode: accessMode, ToolsConfigJSON: opts.ToolsConfigJSON,
		})
	if err != nil {
		return ACPSession{}, err
	}
	prov, err := providerFor(ctx, sess.Provider, sess.Model)
	if err != nil {
		return ACPSession{}, err
	}
	handle, err := prov.StartSession(ctx, sess.BoardID, sess.Model, scopeList(scopeJSON))
	if err != nil {
		return ACPSession{}, err
	}
	handle = hydrateHandle(ctx, sess, handle)
	defaultChatStore.set(sess.ID, chatEntry{provider: prov, handle: handle})
	return sess, nil
}

func resolveChatDefaults(cfg canvasstore.CanvasConfig, opts StartChatOptions) (agent, accessMode string) {
	agent = strings.TrimSpace(opts.Agent)
	if agent == "" {
		agent = cfg.ACP.DefaultAgent
	}
	if agent == "" {
		agent = canvasstore.DefaultCanvasAgent
	}
	accessMode = strings.TrimSpace(opts.AccessMode)
	if accessMode == "" {
		accessMode = cfg.ACP.DefaultAccessMode
	}
	if accessMode == "" {
		accessMode = canvasstore.AccessModeFull
	}
	return agent, accessMode
}

func resolveStartModel(ctx context.Context, provider, model string, pc canvasstore.ACPProviderConfig) (string, error) {
	if model != "" {
		return model, nil
	}
	if dm := strings.TrimSpace(pc.DefaultModel); dm != "" {
		return dm, nil
	}
	enabled, err := ListModels(ctx, provider)
	if err != nil {
		return "", err
	}
	if len(enabled) == 0 {
		return "", fmt.Errorf("fabrik: provider %q has no enabled models", provider)
	}
	return enabled[0].ID, nil
}

// resolveStartProviderModel resolves the model a new chat starts on for a
// built-in ACP provider, rejecting a provider or model Canvas config disables.
func resolveStartProviderModel(
	ctx context.Context, cfg canvasstore.CanvasConfig, provider, model string,
) (string, error) {
	pc, ok := cfg.ACP.Providers[provider]
	if !ok {
		return "", fmt.Errorf("fabrik: unknown ACP provider %q", provider)
	}
	if !pc.Enabled {
		return "", fmt.Errorf("fabrik: ACP provider %q is disabled in Canvas config", provider)
	}
	model, err := resolveStartModel(ctx, provider, model, pc)
	if err != nil {
		return "", err
	}
	if !pc.IsModelEnabled(model) {
		return "", fmt.Errorf("fabrik: model %q is disabled for provider %q", model, provider)
	}
	return model, nil
}

// resolveStartInstanceModel picks the model a new instance-backed chat starts
// on: the explicit model, else the instance default, else its first model.
func resolveStartInstanceModel(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	id, model string,
	inst canvasstore.ProviderInstanceConfig,
) (string, error) {
	if model != "" {
		return model, nil
	}
	if dm := strings.TrimSpace(inst.DefaultModel); dm != "" {
		return dm, nil
	}
	enabled, err := listAgentInstanceModels(ctx, id, inst, cfg)
	if err != nil {
		return "", err
	}
	if len(enabled) == 0 {
		return "", fmt.Errorf("fabrik: provider %q has no models", id)
	}
	return enabled[0].ID, nil
}

// WarmupChat asynchronously pre-initializes the OpenCode server for boardID.
func WarmupChat(boardID, provider string) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return
	}
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return
	}
	// Only the opencode adapter has a warmup; instances driven by it benefit
	// too, everything else simply skips.
	if _, _, err := resolveProviderOrInstance(background(), provider); err != nil {
		return
	}
	prov, err := providerFor(background(), provider, "")
	if err != nil {
		return
	}
	oc, ok := prov.(*canvasacp.OpenCodeAdapter)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var repoPath string
		if board, err := canvasstore.GetBoard(ctx, bid); err == nil {
			if proj, err := canvasstore.GetProject(ctx, board.ProjectID); err == nil && proj.RepoPath != nil {
				repoPath = strings.TrimSpace(*proj.RepoPath)
			}
		}
		//nolint:errcheck,gosec // best-effort: warmup only primes caches; failures surface on real use.
		oc.Warmup(ctx, bid, repoPath)
	}()
}

// ChatHistory returns a session's persisted messages in insertion order.
func ChatHistory(sessionID string, limit int) ([]ChatMessage, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return nil, fmt.Errorf("fabrik: session id is required")
	}
	if _, err := canvasstore.GetACPSession(ctx, sid); err != nil {
		return nil, err
	}
	msgs, err := canvasstore.ListChatMessages(ctx, sid)
	if err != nil {
		return nil, err
	}
	if limit >= 0 && len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	if msgs == nil {
		msgs = []ChatMessage{}
	}
	return msgs, nil
}

// ListACPSessions returns all sessions of a board ordered by creation time.
func ListACPSessions(boardID string) ([]ACPSession, error) {
	return canvasstore.ListACPSessions(background(), strings.TrimSpace(boardID))
}

// GetACPSession fetches a session by id.
func GetACPSession(id string) (ACPSession, error) {
	return canvasstore.GetACPSession(background(), id)
}

// CloseChat deletes the persisted session and drops its live handle.
func CloseChat(sessionID string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return ACPSession{}, err
	}
	// Best-effort: the session's checkpoint refs go with it, but a cleanup failure never blocks the close.
	dropSessionCheckpoints(ctx, sid, resolveSessionRepoPath(ctx, sess, ""))
	if err := canvasstore.DeleteACPSession(ctx, sid); err != nil {
		return ACPSession{}, err
	}
	if entry, ok := defaultChatStore.get(sid); ok && entry.provider != nil {
		//nolint:errcheck,gosec // best-effort cleanup when closing persisted chat session
		entry.provider.Cancel(entry.handle)
	}
	defaultChatStore.delete(sid)
	return sess, nil
}

// ActiveChatTurnStarts reports every session with an in-flight turn and when that turn started.
func ActiveChatTurnStarts() map[string]time.Time {
	return defaultActiveTurns.startedSessions()
}
