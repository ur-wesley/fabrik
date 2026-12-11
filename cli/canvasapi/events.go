package canvasapi

// Wave 3 control-plane event names (Hardening Matrix E3, E11, E13).
const (
	CanvasEventBoardChanged        = "canvas-changed"
	CanvasEventChatContinuation    = "canvas-chat-continuation"
	CanvasEventChatPromptForwarded = "canvas-chat-prompt-forwarded"
	CanvasEventDelegateUpdated     = "canvas-delegate-updated"
	// CanvasEventChatHistoryChanged mirrors the GUI history-changed event
	// (gui/helpers.go): open transcripts and sidebars refresh on it. The
	// late-subagent path emits it after persisting a system message.
	CanvasEventChatHistoryChanged = "canvas-chat-history-changed"
)

// EmitFunc publishes a control-plane event. name is one of the CanvasEvent*
// constants above; payload carries board/session/job identifiers.
type EmitFunc func(name, boardID, sessionID string, payload map[string]any)
