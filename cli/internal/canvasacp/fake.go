package canvasacp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// DefaultFakeModels is the deterministic model list used when
// NewFakeProvider is called without explicit models.
//
//nolint:gochecknoglobals // deterministic test fixture, intentionally package-level and read-only.
var DefaultFakeModels = []ModelInfo{
	{ID: "fake-default", Label: "Fake Default"},
	{ID: "fake-reasoner", Label: "Fake Reasoner"},
}

// FakeProvider is a deterministic, no-network ACPProvider for tests.
// ListModels returns the scripted list; StartSession mints sequential
// handle IDs; Send streams a fixed script (reply echo + create patch +
// link patch); Cancel marks the session so later Sends fail.
//
// SetScript installs a scripted stream: each step runs in order (Sleep of
// stream silence, then the ToolCall hook, then one Question, Error, Activity
// or Text event). Without a script Send keeps its historical fixed behaviour.
// No script → Send output byte-identical to the historical fixed script;
// FakeProvider also implements InteractiveProvider/TurnToucher.
// SetIdleTimeout arms an idle window per Send: the stream fails with an idle
// timeout error when neither an emitted event nor TouchTurn resets it.
type FakeProvider struct {
	sessions    map[string]SessionHandle
	cancelled   map[string]bool
	supplements map[string][]string
	answers     map[string]map[string]any
	timers      map[string]*fakeIdleState
	script      []FakeStep
	name        Provider
	models      []ModelInfo
	nextID      int
	idle        time.Duration
	mu          sync.Mutex
}

// FakeStep is one scripted stream step of a FakeProvider Send. Fields apply in
// order: Sleep is stream silence, ToolCall is a hook run at that point in the
// stream (it receives the Send context), Events are emitted verbatim, Question
// emits an EventKindQuestion event, Error emits an EventKindError event with
// that text, Activity emits an EventKindActivity progress event (Status
// "running") with that title, and Text emits an EventKindText reply. At most one
// event field is typically set per step, but all set fields run in this order.
type FakeStep struct {
	ToolCall func(ctx context.Context)
	Question *QuestionRequest
	Events   []PatchEvent
	Text     string
	Error    string
	Activity string
	Sleep    time.Duration
}

// fakeIdleState is one Send's idle window: every emitted event and every
// TouchTurn resets the timer; the timer firing closes fired, which ends the
// stream with an idle timeout error.
type fakeIdleState struct {
	timer   *time.Timer
	fired   chan struct{}
	expired bool
	mu      sync.Mutex
}

// reset restarts the idle timer unless it already fired.
func (s *fakeIdleState) reset(idle time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.expired {
		s.timer.Reset(idle)
	}
}

// NewFakeProvider builds a FakeProvider reporting name (default
// ProviderOpenCode when empty) with the given scripted models
// (DefaultFakeModels when none are given).
func NewFakeProvider(name Provider, models ...ModelInfo) *FakeProvider {
	if name == "" {
		name = ProviderOpenCode
	}
	if len(models) == 0 {
		models = append([]ModelInfo(nil), DefaultFakeModels...)
	}
	return &FakeProvider{
		name:        name,
		models:      append([]ModelInfo(nil), models...),
		sessions:    make(map[string]SessionHandle),
		cancelled:   make(map[string]bool),
		supplements: make(map[string][]string),
		answers:     make(map[string]map[string]any),
		timers:      make(map[string]*fakeIdleState),
	}
}

// Name reports the provider name the fake stands in for.
func (f *FakeProvider) Name() Provider { return f.name }

// ListModels returns the scripted model list.
func (f *FakeProvider) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ModelInfo(nil), f.models...), nil
}

// StartSession validates board/model and mints a deterministic handle.
// boardID and model are required; model must be in the scripted list.
func (f *FakeProvider) StartSession(ctx context.Context, boardID, model string, scope []string) (SessionHandle, error) {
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
	f.mu.Lock()
	defer f.mu.Unlock()
	known := false
	for _, m := range f.models {
		if m.ID == model {
			known = true
			break
		}
	}
	if !known {
		return SessionHandle{}, fmt.Errorf("fabrik: unknown model %q", model)
	}
	f.nextID++
	h := SessionHandle{
		ID:       fmt.Sprintf("fake-sess-%d", f.nextID),
		Provider: f.name,
		BoardID:  boardID,
		Model:    model,
		Scope:    append([]string(nil), scope...),
	}
	f.sessions[h.ID] = h
	return h, nil
}

// scriptPayload marshals a deterministic string-pair payload. The maps hold
// only strings, so marshalling cannot fail; an empty object is the fallback.
func scriptPayload(pairs ...string) json.RawMessage {
	m := make(map[string]string, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return json.RawMessage("{}")
	}
	return raw
}

// scriptFor builds the deterministic reply script for one user message.
func scriptFor(userMsg string) []PatchEvent {
	createPayload := scriptPayload("title", userMsg, "body", "fake body for "+userMsg)
	linkPayload := scriptPayload("from", "thought-a", "to", "thought-b", "kind", "relates")
	return []PatchEvent{
		{Kind: EventKindText, Reply: "fake reply to: " + userMsg},
		{Kind: EventKindPatch, Op: PatchOpCreate, Payload: createPayload, Reply: "created one thought"},
		{Kind: EventKindPatch, Op: PatchOpLink, Payload: linkPayload, TokensIn: max(1, (len(userMsg)+3)/4), TokensOut: 32},
	}
}

// SetScript installs the scripted stream Send plays per call: every Send
// streams the same steps in order. An empty script restores the historical
// fixed behaviour: no script → Send output byte-identical to the fixed
// reply+create+link script. Note FakeProvider also implements
// InteractiveProvider/TurnToucher.
func (f *FakeProvider) SetScript(steps ...FakeStep) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script = append([]FakeStep(nil), steps...)
}

// SetIdleTimeout arms an idle window for future Sends: the stream fails with
// an idle timeout error when neither an emitted event nor TouchTurn resets it
// within d. Zero disables the window (the default, keeping historical
// behaviour).
func (f *FakeProvider) SetIdleTimeout(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d < 0 {
		d = 0
	}
	f.idle = d
}

// Answered returns the question answers recorded by ReplyQuestion, keyed by
// form id. Inner maps are deep-copied so callers cannot mutate the recording.
func (f *FakeProvider) Answered() map[string]map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]map[string]any, len(f.answers))
	for id, answer := range f.answers {
		cp := make(map[string]any, len(answer))
		for k, v := range answer {
			cp[k] = v
		}
		out[id] = cp
	}
	return out
}

// Send streams the scripted PatchEvents for userMsg, then closes the
// channel. It fails for unknown or cancelled sessions, or empty messages.
// The stream aborts early if ctx is cancelled; with a script installed each
// step runs in order instead of the fixed reply script.
func (f *FakeProvider) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	f.mu.Lock()
	_, ok := f.sessions[handle.ID]
	cancelled := f.cancelled[handle.ID]
	script := append([]FakeStep(nil), f.script...)
	idle := f.idle
	f.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if cancelled {
		return nil, fmt.Errorf("fabrik: session %q is cancelled", handle.ID)
	}
	if strings.TrimSpace(userMsg) == "" {
		return nil, fmt.Errorf("fabrik: message is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make(chan PatchEvent)
	if len(script) == 0 {
		go func(script []PatchEvent) {
			defer close(out)
			for _, ev := range script {
				select {
				case <-ctx.Done():
					return
				case out <- ev:
				}
			}
		}(scriptFor(userMsg))
		return out, nil
	}
	var state *fakeIdleState
	if idle > 0 {
		state = &fakeIdleState{fired: make(chan struct{})}
		state.timer = time.AfterFunc(idle, func() {
			state.mu.Lock()
			state.expired = true
			state.mu.Unlock()
			close(state.fired)
		})
		f.mu.Lock()
		f.timers[handle.ID] = state
		f.mu.Unlock()
	}
	go func() {
		defer close(out)
		defer f.unidle(handle.ID, state)
		f.streamScript(ctx, out, script, state, idle)
	}()
	return out, nil
}

// unidle stops one Send's idle timer and forgets it. A nil state is a no-op.
func (f *FakeProvider) unidle(id string, state *fakeIdleState) {
	if state == nil {
		return
	}
	state.mu.Lock()
	stopped := !state.expired
	state.mu.Unlock()
	if stopped {
		state.timer.Stop()
	}
	f.mu.Lock()
	if f.timers[id] == state {
		delete(f.timers, id)
	}
	f.mu.Unlock()
}

// TouchTurn resets the in-flight Send's idle timer for h, so child subagent
// progress keeps a quiet parent stream alive. Without an active Send for h it
// is a no-op.
func (f *FakeProvider) TouchTurn(h SessionHandle) {
	f.mu.Lock()
	state := f.timers[h.ID]
	idle := f.idle
	f.mu.Unlock()
	if state != nil {
		state.reset(idle)
	}
}

// streamScript plays one scripted stream: Sleep is silence, ToolCall runs at
// that point, then one Question, Error, Activity or Text event. Emitted events
// and the fired idle timer race: the idle timeout wins and ends the stream
// with an idle error event.
func (f *FakeProvider) streamScript(
	ctx context.Context,
	out chan<- PatchEvent,
	script []FakeStep,
	state *fakeIdleState,
	idle time.Duration,
) {
	idleErr := func() {
		ev := PatchEvent{
			Kind: "error", Status: "error", Title: "Agent run failed",
			Detail: fmt.Sprintf("fabrik: agent run idle timeout: no activity for %s", idle),
		}
		select {
		case <-ctx.Done():
		case out <- ev:
		}
	}
	emit := func(ev PatchEvent) bool {
		if state != nil {
			select {
			case <-ctx.Done():
				return false
			case <-state.fired:
				idleErr()
				return false
			default:
			}
		}
		select {
		case <-ctx.Done():
			return false
		case out <- ev:
			if state != nil {
				state.reset(idle)
			}
			return true
		}
	}
	for _, step := range script {
		if step.Sleep > 0 {
			if state != nil {
				select {
				case <-ctx.Done():
					return
				case <-state.fired:
					idleErr()
					return
				case <-time.After(step.Sleep):
				}
			} else {
				select {
				case <-ctx.Done():
					return
				case <-time.After(step.Sleep):
				}
			}
		}
		if step.ToolCall != nil {
			step.ToolCall(ctx)
			if ctx.Err() != nil {
				return
			}
			if state != nil {
				select {
				case <-state.fired:
					idleErr()
					return
				default:
				}
			}
		}
		if step.Question != nil {
			if !emit(PatchEvent{Kind: EventKindQuestion, Question: step.Question}) {
				return
			}
		}
		for _, ev := range step.Events {
			if !emit(ev) {
				return
			}
		}
		if strings.TrimSpace(step.Error) != "" {
			if !emit(PatchEvent{Kind: EventKindError, Title: "Agent run failed", Detail: step.Error}) {
				return
			}
		}
		if strings.TrimSpace(step.Activity) != "" {
			if !emit(PatchEvent{Kind: EventKindActivity, Title: step.Activity, Status: "running"}) {
				return
			}
		}
		if strings.TrimSpace(step.Text) != "" {
			if !emit(PatchEvent{Kind: EventKindText, Reply: step.Text}) {
				return
			}
		}
	}
}

// Cancel marks the session cancelled; later Sends fail.
// Unknown IDs and double-cancels return an error.
func (f *FakeProvider) Cancel(handle SessionHandle) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.sessions[handle.ID]; !ok {
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if f.cancelled[handle.ID] {
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	f.cancelled[handle.ID] = true
	return nil
}

// InjectSupplement records a mid-run supplement for tests.
func (f *FakeProvider) InjectSupplement(ctx context.Context, handle SessionHandle, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("fabrik: supplement text is required")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.sessions[handle.ID]; !ok {
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	f.supplements[handle.ID] = append(f.supplements[handle.ID], text)
	return nil
}

// Supplements returns recorded supplements for a session.
func (f *FakeProvider) Supplements(id string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.supplements[id]...)
}

// ReplyQuestion records the answer for a scripted child question and keeps
// the stream moving. It lets scripted RunSubagent children answer forwarded
// parent-chat questions in-process.
func (f *FakeProvider) ReplyQuestion(
	_ context.Context, _ SessionHandle, formID string, answer map[string]any,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.answers == nil {
		f.answers = make(map[string]map[string]any)
	}
	f.answers[strings.TrimSpace(formID)] = answer
	return nil
}

// RejectQuestion records a rejected scripted child question.
func (f *FakeProvider) RejectQuestion(_ context.Context, _ SessionHandle, _ string) error {
	return nil
}

// ReplyPermission accepts a scripted child permission request so headless
// scripted runs keep moving.
func (f *FakeProvider) ReplyPermission(
	_ context.Context, _ SessionHandle, _, _, _ string,
) error {
	return nil
}

// Compile-time checks: FakeProvider implements ACPProvider, answers scripted
// questions like an interactive backend, and resets its idle timer on child
// progress.
var (
	_ ACPProvider         = (*FakeProvider)(nil)
	_ InteractiveProvider = (*FakeProvider)(nil)
	_ TurnToucher         = (*FakeProvider)(nil)
)
