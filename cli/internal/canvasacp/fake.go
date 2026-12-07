package canvasacp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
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
type FakeProvider struct {
	sessions    map[string]SessionHandle
	cancelled   map[string]bool
	supplements map[string][]string
	name        Provider
	models      []ModelInfo
	nextID      int
	mu          sync.Mutex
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

// Send streams the scripted PatchEvents for userMsg, then closes the
// channel. It fails for unknown or cancelled sessions, or empty messages.
// The stream aborts early if ctx is cancelled.
func (f *FakeProvider) Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error) {
	f.mu.Lock()
	_, ok := f.sessions[handle.ID]
	cancelled := f.cancelled[handle.ID]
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

// Compile-time check: FakeProvider implements ACPProvider.
var _ ACPProvider = (*FakeProvider)(nil)
