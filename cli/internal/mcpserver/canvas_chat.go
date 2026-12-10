package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type canvasChatIn struct {
	BoardID   *string `json:"board_id,omitempty"`
	Provider  *string `json:"provider,omitempty"`
	Model     *string `json:"model,omitempty"`
	SessionID *string `json:"session_id,omitempty"`
	Message   *string `json:"message,omitempty"`
	Apply     *bool   `json:"apply,omitempty"`
	Limit     *int    `json:"limit,omitempty"`
	Scope     *string `json:"scope,omitempty"`
	Action    string  `json:"action"`
}

// CanvasChatOut is the canvas_chat result.
type CanvasChatOut struct {
	Session  *canvasstore.ACPSession   `json:"session,omitempty"`
	Events   []canvasacp.PatchEvent    `json:"events,omitempty"`
	Replies  []string                  `json:"replies,omitempty"`
	Applied  *CanvasPatchOut           `json:"applied,omitempty"`
	Messages []canvasstore.ChatMessage `json:"messages,omitempty"`
}

type chatEntry struct {
	provider canvasacp.ACPProvider
	handle   canvasacp.SessionHandle
}

type mcpChatRegistry struct {
	sessions    map[string]chatEntry
	openCode    *canvasacp.OpenCodeAdapter
	cursor      *canvasacp.CursorAdapter
	antigravity *canvasacp.AntigravityAdapter
	claude      *canvasacp.ClaudeAdapter
	acp         *canvasacp.StdioACPAdapter
	mu          sync.Mutex
}

var defaultMCPChat = &mcpChatRegistry{ //nolint:gochecknoglobals // process-wide chat registry singleton, mutex-guarded.
	sessions: map[string]chatEntry{},
}

func (r *mcpChatRegistry) close() {
	r.mu.Lock()
	oc := r.openCode
	r.openCode = nil
	for k := range r.sessions {
		delete(r.sessions, k)
	}
	r.mu.Unlock()
	if oc != nil {
		oc.Close()
	}
}

func closeMCPChat() {
	defaultMCPChat.close()
}

func (r *mcpChatRegistry) reset() {
	r.close()
	r.mu.Lock()
	r.cursor = nil
	r.antigravity = nil
	r.claude = nil
	r.acp = nil
	r.mu.Unlock()
}

func (r *mcpChatRegistry) getSession(sid string) (chatEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.sessions[sid]
	return e, ok
}

func (r *mcpChatRegistry) setSession(sid string, e chatEntry) {
	r.mu.Lock()
	r.sessions[sid] = e
	r.mu.Unlock()
}

func (r *mcpChatRegistry) deleteSession(sid string) {
	r.mu.Lock()
	delete(r.sessions, sid)
	r.mu.Unlock()
}

// fakeModelsFor returns the fake provider models, including an ad-hoc id.
func fakeModelsFor(model string) []canvasacp.ModelInfo {
	models := append([]canvasacp.ModelInfo(nil), canvasacp.DefaultFakeModels...)
	trimModel := strings.TrimSpace(model)
	if trimModel == "" || modelKnown(models, trimModel) {
		return models
	}
	return append(models, canvasacp.ModelInfo{ID: trimModel, Label: trimModel})
}

// modelKnown reports whether id is in the model list.
func modelKnown(models []canvasacp.ModelInfo, id string) bool {
	for _, m := range models {
		if m.ID == id {
			return true
		}
	}
	return false
}

func (r *mcpChatRegistry) providerFor(ctx context.Context, provider, model string) (canvasacp.ACPProvider, error) {
	id, isInstance, err := canvasapi.ResolveProviderOrInstance(ctx, provider)
	if err != nil {
		return nil, err
	}
	if isInstance {
		// Named instances resolve through canvasapi, which owns their adapters.
		return canvasapi.ACPProviderFor(ctx, id, model)
	}
	p := canvasacp.Provider(id)
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return canvasacp.NewFakeProvider(p, fakeModelsFor(model)...), nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch p {
	case canvasacp.ProviderCursor:
		if r.cursor == nil {
			r.cursor = canvasacp.NewCursorAdapter(nil)
		}
		return r.cursor, nil
	case canvasacp.ProviderAntigravity:
		if r.antigravity == nil {
			r.antigravity = canvasacp.NewAntigravityAdapter(nil)
		}
		return r.antigravity, nil
	case canvasacp.ProviderClaude:
		if r.claude == nil {
			r.claude = canvasacp.NewClaudeAdapter(nil)
		}
		return r.claude, nil
	case canvasacp.ProviderACP:
		if r.acp == nil {
			r.acp = canvasacp.NewStdioACPAdapter(canvasacp.AdapterOptions{})
		}
		return r.acp, nil
	case canvasacp.ProviderOpenCode:
		if r.openCode == nil {
			r.openCode = canvasacp.NewOpenCodeAdapter(nil)
		}
		return r.openCode, nil
	default:
		if r.openCode == nil {
			r.openCode = canvasacp.NewOpenCodeAdapter(nil)
		}
		return r.openCode, nil
	}
}

func scopeList(scopeJSON string) []string {
	s := strings.TrimSpace(scopeJSON)
	if s == "" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(s), &list); err == nil {
		return list
	}
	return nil
}

// CanvasChat implements start|send|cancel|history|close.
func CanvasChat(ctx context.Context, in canvasChatIn) (CanvasChatOut, error) {
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "start":
		return canvasChatStart(ctx, in)
	case "send":
		return canvasChatSend(ctx, in)
	case "cancel":
		return canvasChatCancel(ctx, in)
	case "history":
		return canvasChatHistory(ctx, in)
	case "close":
		return canvasChatClose(ctx, in)
	default:
		return CanvasChatOut{}, fmt.Errorf("fabrik: invalid chat action %q (want start|send|cancel|history|close)", in.Action)
	}
}

func canvasChatStart(ctx context.Context, in canvasChatIn) (CanvasChatOut, error) {
	if strVal(in.BoardID) == "" || strVal(in.Provider) == "" || strVal(in.Model) == "" {
		return CanvasChatOut{}, fmt.Errorf("fabrik: chat start needs board_id, provider and model")
	}
	scopeJSON := strings.TrimSpace(strVal(in.Scope))
	if scopeJSON == "" {
		scopeJSON = "{}"
	}
	sess, err := canvasstore.CreateACPSession(ctx, strings.TrimSpace(strVal(in.BoardID)),
		strings.TrimSpace(strVal(in.Provider)), strings.TrimSpace(strVal(in.Model)), scopeJSON)
	if err != nil {
		return CanvasChatOut{}, err
	}
	prov, err := defaultMCPChat.providerFor(
		ctx, strings.TrimSpace(strVal(in.Provider)), strings.TrimSpace(strVal(in.Model)),
	)
	if err != nil {
		return CanvasChatOut{}, err
	}
	handle, err := prov.StartSession(ctx, sess.BoardID, sess.Model, scopeList(scopeJSON))
	if err != nil {
		return CanvasChatOut{}, err
	}
	defaultMCPChat.setSession(sess.ID, chatEntry{provider: prov, handle: handle})
	return CanvasChatOut{Session: &sess}, nil
}

// resolveChatEntry returns the live provider session, starting one if needed.
func resolveChatEntry(ctx context.Context, sid string, sess canvasstore.ACPSession) (chatEntry, error) {
	if entry, ok := defaultMCPChat.getSession(sid); ok {
		return entry, nil
	}
	prov, err := defaultMCPChat.providerFor(ctx, sess.Provider, sess.Model)
	if err != nil {
		return chatEntry{}, err
	}
	handle, err := prov.StartSession(ctx, sess.BoardID, sess.Model, scopeList(sess.ScopeJSON))
	if err != nil {
		return chatEntry{}, err
	}
	entry := chatEntry{provider: prov, handle: handle}
	defaultMCPChat.setSession(sid, entry)
	return entry, nil
}

func canvasChatSend(ctx context.Context, in canvasChatIn) (CanvasChatOut, error) {
	if strVal(in.SessionID) == "" || strVal(in.Message) == "" {
		return CanvasChatOut{}, fmt.Errorf("fabrik: chat send needs session_id and message")
	}
	sid := strings.TrimSpace(strVal(in.SessionID))
	msg := strVal(in.Message)
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return CanvasChatOut{}, err
	}
	entry, err := resolveChatEntry(ctx, sid, sess)
	if err != nil {
		return CanvasChatOut{}, err
	}
	if _, aerr := canvasstore.AppendChatMessage(ctx, sid, "user", msg, "", ""); aerr != nil {
		return CanvasChatOut{}, aerr
	}
	ch, err := entry.provider.Send(ctx, entry.handle, msg)
	if err != nil {
		return CanvasChatOut{}, err
	}
	events := []canvasacp.PatchEvent{}
	for ev := range ch {
		events = append(events, ev)
	}
	var replies []string
	var patches []canvasacp.PatchEvent
	for _, ev := range events {
		if strings.TrimSpace(ev.Reply) != "" {
			replies = append(replies, ev.Reply)
		}
		if ev.Op != "" {
			patches = append(patches, ev)
		}
	}
	patchJSON := ""
	if len(patches) > 0 {
		if raw, err := json.Marshal(patches); err == nil {
			patchJSON = string(raw)
		}
	}
	if _, err := canvasstore.AppendChatMessage(ctx, sid, "assistant", strings.Join(replies, "\n"),
		patchJSON, ""); err != nil {
		return CanvasChatOut{}, err
	}
	if replies == nil {
		replies = []string{}
	}
	out := CanvasChatOut{Session: &sess, Events: events, Replies: replies}
	if in.Apply != nil && *in.Apply && len(patches) > 0 {
		applied, err := applyChatPatches(ctx, sess, patches)
		if err != nil {
			return out, err
		}
		out.Applied = &applied
	}
	return out, nil
}

// applyChatPatches applies ACP-suggested patch events to the session board.
func applyChatPatches(ctx context.Context, sess canvasstore.ACPSession,
	patches []canvasacp.PatchEvent) (CanvasPatchOut, error) {
	inputs := make([]CanvasPatchEventIn, 0, len(patches))
	for _, ev := range patches {
		var m map[string]any
		if len(ev.Payload) > 0 {
			if uerr := json.Unmarshal(ev.Payload, &m); uerr != nil {
				m = nil
			}
		}
		inputs = append(inputs, CanvasPatchEventIn{Op: string(ev.Op), Payload: m})
	}
	return CanvasApplyPatch(ctx, sess.BoardID, inputs)
}

func canvasChatCancel(ctx context.Context, in canvasChatIn) (CanvasChatOut, error) {
	if strVal(in.SessionID) == "" {
		return CanvasChatOut{}, fmt.Errorf("fabrik: chat cancel needs session_id")
	}
	sid := strings.TrimSpace(strVal(in.SessionID))
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return CanvasChatOut{}, err
	}
	entry, ok := defaultMCPChat.getSession(sid)
	if !ok {
		return CanvasChatOut{}, fmt.Errorf("fabrik: unknown session %q", sid)
	}
	if err := entry.provider.Cancel(entry.handle); err != nil {
		return CanvasChatOut{}, err
	}
	return CanvasChatOut{Session: &sess}, nil
}

func canvasChatHistory(ctx context.Context, in canvasChatIn) (CanvasChatOut, error) {
	if strVal(in.SessionID) == "" {
		return CanvasChatOut{}, fmt.Errorf("fabrik: chat history needs session_id")
	}
	sid := strings.TrimSpace(strVal(in.SessionID))
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return CanvasChatOut{}, err
	}
	msgs, err := canvasstore.ListChatMessages(ctx, sid)
	if err != nil {
		return CanvasChatOut{}, err
	}
	if in.Limit != nil && *in.Limit >= 0 && len(msgs) > *in.Limit {
		msgs = msgs[len(msgs)-*in.Limit:]
	}
	if msgs == nil {
		msgs = []canvasstore.ChatMessage{}
	}
	return CanvasChatOut{Session: &sess, Messages: msgs}, nil
}

func canvasChatClose(ctx context.Context, in canvasChatIn) (CanvasChatOut, error) {
	if strVal(in.SessionID) == "" {
		return CanvasChatOut{}, fmt.Errorf("fabrik: chat close needs session_id")
	}
	sid := strings.TrimSpace(strVal(in.SessionID))
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return CanvasChatOut{}, err
	}
	if err := canvasstore.DeleteACPSession(ctx, sid); err != nil {
		return CanvasChatOut{}, err
	}
	defaultMCPChat.deleteSession(sid)
	return CanvasChatOut{Session: &sess}, nil
}

func handleCanvasChat(ctx context.Context, _ *mcp.CallToolRequest,
	in canvasChatIn) (*mcp.CallToolResult, CanvasChatOut, error) {
	out, err := CanvasChat(ctx, in)
	if err != nil {
		return nil, CanvasChatOut{}, err
	}
	return nil, out, nil
}
