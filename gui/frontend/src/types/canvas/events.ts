import type { CanvasPatchEvent } from './bindings';

// Wails service-event names for chat streaming (spec v3 FINAL D-OPEN-2).
export const CANVAS_EVENT_CHAT_PATCH = 'canvas-chat-patch';
export const CANVAS_EVENT_CHAT_COMPACTED = 'canvas-chat-compacted';
export const CANVAS_EVENT_CHAT_DONE = 'canvas-chat-done';
export const CANVAS_EVENT_CHAT_ERROR = 'canvas-chat-error';
export const CANVAS_EVENT_CHAT_BOARD_CHANGED = 'canvas-board-changed';
// Emitted whenever any window (or a paired remote device) creates a chat session.
export const CANVAS_EVENT_CHAT_SESSION_CREATED = 'canvas-chat-session-created';
export const CANVAS_EVENT_CHAT_HISTORY_CHANGED = 'canvas-chat-history-changed';
// A new project folder was created from the GUI, a chat, or a paired device.
export const CANVAS_EVENT_WORKSPACE_PROJECT_ADDED = 'workspace-project-added';
// A chat session moved to another board/project.
export const CANVAS_EVENT_CHAT_SESSION_MOVED = 'canvas-chat-session-moved';
export const CANVAS_EVENT_CHAT_QUEUE = 'canvas-chat-queue';
export const CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED = 'canvas-chat-artifacts-changed';

export interface CanvasChatArtifactsChangedEnvelope {
  readonly session_id: string;
}
export const CANVAS_EVENT_QUEUE_UPDATED = 'canvas-queue-updated';
export const CANVAS_EVENT_QUEUE_STREAM = 'canvas-queue-stream';

export interface CanvasQueueStreamEnvelope {
  readonly board_id: string;
  readonly job_id: string;
  readonly index: number;
  readonly phase?: string;
  readonly provider?: string;
  readonly model?: string;
  readonly queue_index?: number;
  readonly queue_total?: number;
  readonly tokens_in?: number;
  readonly tokens_out?: number;
  readonly event?: CanvasPatchEvent;
}

export const CANVAS_PATCH_KIND_TEXT = 'text';
export const CANVAS_PATCH_KIND_THINKING = 'thinking';
export const CANVAS_PATCH_KIND_TOOL_START = 'tool_start';
export const CANVAS_PATCH_KIND_TOOL_END = 'tool_end';
export const CANVAS_PATCH_KIND_ACTIVITY = 'activity';
export const CANVAS_PATCH_KIND_CONFIRM = 'confirm';
export const CANVAS_PATCH_KIND_BOARD_DIRTY = 'board_dirty';
export const CANVAS_PATCH_KIND_PATCH = 'patch';
export const CANVAS_PATCH_KIND_SUGGESTED_ACTIONS = 'suggested_actions';
export const CANVAS_PATCH_KIND_ERROR = 'error';
export const CANVAS_PATCH_KIND_TODOS = 'todos';
export const CANVAS_PATCH_KIND_FOCUS = 'focus';
export const CANVAS_PATCH_KIND_COMPACTION = 'compaction';
/** One inline page a turn published; the backend builds it from stored renders, never from tool text. */
export const CANVAS_PATCH_KIND_HTML_RENDER = 'html_render';
/** Live-only session metadata (provider session id). Never rendered as a timeline row. */
export const CANVAS_PATCH_KIND_SESSION = 'session';

export type SuggestedActionKind = 'send' | 'draft' | 'slash' | 'confirm' | 'action';

export interface CanvasSuggestedAction {
  readonly id?: string;
  readonly label: string;
  readonly prompt: string;
  readonly kind?: SuggestedActionKind;
  readonly action?: string;
  readonly target?: string;
}

export type CanvasPatchEventWithActions = CanvasPatchEvent & {
  readonly suggested_actions?: readonly CanvasSuggestedAction[];
};

export const CANVAS_AGENT_WRITER = 'canvas-writer';
export const CANVAS_AGENT_FABRIK = 'canvas-fabrik';

export type CanvasThoughtIssueStatus = 'open' | 'active' | 'done';

export interface CanvasChatPatchEnvelope {
  readonly session_id: string;
  readonly turn_id?: string;
  readonly board_id?: string;
  readonly repo_path?: string;
  readonly title?: string;
  readonly index: number;
  readonly event: CanvasPatchEvent;
}

export interface CanvasChatDoneEnvelope {
  readonly session_id: string;
  readonly turn_id?: string;
  readonly board_id?: string;
  readonly repo_path?: string;
  readonly title?: string;
  readonly replies: readonly string[] | null;
}

export interface CanvasChatErrorEnvelope {
  readonly session_id: string;
  readonly turn_id?: string;
  readonly board_id?: string;
  readonly repo_path?: string;
  readonly title?: string;
  readonly error: string;
  /** Set when the send was refused before it started a turn, so it does not end the running turn. */
  readonly rejected?: boolean;
}

export interface CanvasChatBoardChangedEnvelope {
  readonly session_id: string;
  readonly event: CanvasPatchEvent;
}

// Wave 4 control-plane service events (mirror cli/canvasapi/events.go).
export const CANVAS_EVENT_CANVAS_CHANGED = 'canvas-changed';
export const CANVAS_EVENT_CHAT_CONTINUATION = 'canvas-chat-continuation';
export const CANVAS_EVENT_CHAT_PROMPT_FORWARDED = 'canvas-chat-prompt-forwarded';
export const CANVAS_EVENT_DELEGATE_UPDATED = 'canvas-delegate-updated';

export interface CanvasChangedEnvelope {
  readonly board_id: string;
  readonly session_id: string;
}

export interface CanvasChatContinuationEnvelope {
  readonly board_id: string;
  readonly session_id: string;
  readonly auto_continue: boolean;
  readonly auto_continue_count: number;
  /** Set when the circuit breaker pauses automatic turns (`circuit_breaker`). */
  readonly paused_reason?: string;
  readonly dedupe_key?: string;
}

export interface CanvasChatPromptForwardedEnvelope {
  readonly board_id: string;
  readonly session_id: string;
  readonly source_kind: string;
  readonly source_id: string;
  readonly kind: string;
  readonly request_id: string;
}

export interface CanvasDelegateUpdatedEnvelope {
  readonly board_id: string;
  readonly task_id: string;
  readonly parent_session_id: string;
  readonly status: string;
}
