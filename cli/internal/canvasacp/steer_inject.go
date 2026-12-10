package canvasacp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// InjectSupplement writes a follow-up user envelope onto the open Claude turn stdin.
func (a *ClaudeAdapter) InjectSupplement(ctx context.Context, handle SessionHandle, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("fabrik: supplement text is required")
	}
	a.mu.Lock()
	turn := a.active[handle.ID]
	a.mu.Unlock()
	if turn == nil {
		return fmt.Errorf("fabrik: no active claude turn for session %q", handle.ID)
	}
	if err := turn.writeJSON(buildClaudeUserInputEnvelope(text, nil)); err != nil {
		return err
	}
	return nil
}

// InjectSupplement posts a follow-up to the live opencode server session.
func (a *OpenCodeAdapter) InjectSupplement(ctx context.Context, handle SessionHandle, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("fabrik: supplement text is required")
	}
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	a.mu.Lock()
	_, busy := a.active[handle.ID]
	a.mu.Unlock()
	if !busy {
		return fmt.Errorf("fabrik: no active opencode turn for session %q", handle.ID)
	}
	if err := srv.sendPromptAndStream(ctx, psid, text, false, nil); err != nil {
		// Fall back to replyForm path when direct prompt post fails: surface error for caller fallback.
		return err
	}
	a.resetIdleTurn(handle)
	return nil
}

// InjectSupplement sends a JSON-RPC supplement notification on the open stdio transport.
func (a *StdioACPAdapter) InjectSupplement(ctx context.Context, handle SessionHandle, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("fabrik: supplement text is required")
	}
	a.mu.Lock()
	st := a.states[handle.ID]
	_, busy := a.active[handle.ID]
	a.mu.Unlock()
	if st == nil {
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if !busy {
		return fmt.Errorf("fabrik: no active acp turn for session %q", handle.ID)
	}
	if st.transport == nil {
		return fmt.Errorf("fabrik: no live acp transport for session %q", handle.ID)
	}
	params, err := json.Marshal(map[string]any{
		"sessionId": handle.ProviderSessionID,
		"prompt":    []any{map[string]any{"type": "text", "text": text}},
	})
	if err != nil {
		return err
	}
	msg := acpRPCMessage{
		JSONRPC: acpRPCVersion,
		Method:  "session/prompt",
		Params:  params,
	}
	// Notification (no ID): agent queues it when loadSupport allows.
	if err := st.transport.WriteMessage(msg); err != nil {
		return err
	}
	return nil
}

var (
	_ SteerProvider = (*ClaudeAdapter)(nil)
	_ SteerProvider = (*OpenCodeAdapter)(nil)
	_ SteerProvider = (*StdioACPAdapter)(nil)
	_ SteerProvider = (*FakeProvider)(nil)
)
