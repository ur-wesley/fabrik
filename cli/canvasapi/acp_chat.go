package canvasapi

import (
	"context"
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
	Events  []PatchEvent `json:"events"`
	Replies []string     `json:"replies"`
	Session ACPSession   `json:"session"`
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
	pNorm, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return ACPSession{}, err
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	pc, ok := cfg.ACP.Providers[string(pNorm)]
	if !ok {
		return ACPSession{}, fmt.Errorf("fabrik: unknown ACP provider %q", provider)
	}
	if !pc.Enabled {
		return ACPSession{}, fmt.Errorf("fabrik: ACP provider %q is disabled in Canvas config", provider)
	}
	model, err = resolveStartModel(ctx, provider, model, pc)
	if err != nil {
		return ACPSession{}, err
	}
	if !pc.IsModelEnabled(model) {
		return ACPSession{}, fmt.Errorf("fabrik: model %q is disabled for provider %q", model, provider)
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

// WarmupChat asynchronously pre-initializes the OpenCode server for boardID.
func WarmupChat(boardID, provider string) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return
	}
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return
	}
	p, err := canvasacp.NormalizeProvider(provider)
	if err != nil || p != canvasacp.ProviderOpenCode {
		return
	}
	if perr := ensureProviderEnabled(background(), string(p)); perr != nil {
		return
	}
	prov, err := providerFor(background(), string(p), "")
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
	if err := canvasstore.DeleteACPSession(ctx, sid); err != nil {
		return ACPSession{}, err
	}
	defaultChatStore.delete(sid)
	return sess, nil
}
