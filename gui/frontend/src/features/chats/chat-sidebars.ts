export interface ChatSidebarsState {
  readonly leftCollapsed: boolean;
  readonly rightCollapsed: boolean;
}

export const DEFAULT_CHAT_SIDEBARS: ChatSidebarsState = {
  leftCollapsed: false,
  rightCollapsed: false,
} as const;

export const NARROW_CHAT_SIDEBARS: ChatSidebarsState = {
  leftCollapsed: true,
  rightCollapsed: true,
} as const;

/** Stable DOM ids for the collapsible chat panes (aria-controls targets). */
export const CHAT_THREAD_LIST_PANE_ID = 'chat-thread-list-pane' as const;

export const CHAT_CONTEXT_PANE_ID = 'chat-context-pane' as const;

export type ChatSidebarToggle = 'left' | 'right';

/**
 * Matches the chats-screen sidebar chords: Ctrl/Cmd+B toggles the thread
 * list, Ctrl/Cmd+. toggles the context sidebar. The chords carry a modifier,
 * so they fire even while typing; callers still skip them on key repeat,
 * inside the terminal dock, or while a dialog/palette is open.
 */
export function matchChatSidebarToggleKey(event: {
  readonly key: string;
  readonly ctrlKey: boolean;
  readonly metaKey: boolean;
  readonly altKey: boolean;
  readonly shiftKey: boolean;
  readonly repeat: boolean;
}): ChatSidebarToggle | null {
  if (event.repeat || event.altKey || event.shiftKey) {
    return null;
  }
  if (!event.ctrlKey && !event.metaKey) {
    return null;
  }
  if (event.key.toLowerCase() === 'b') {
    return 'left';
  }
  if (event.key === '.') {
    return 'right';
  }
  return null;
}

export function normalizeChatSidebars(value: unknown): ChatSidebarsState | null {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return null;
  }
  const entries = new Map<string, unknown>(Object.entries(value));
  const leftCollapsed = entries.get('leftCollapsed');
  const rightCollapsed = entries.get('rightCollapsed');
  if (typeof leftCollapsed !== 'boolean' || typeof rightCollapsed !== 'boolean') {
    return null;
  }
  return { leftCollapsed, rightCollapsed };
}

export function resolveInitialChatSidebars(
  stored: unknown,
  narrowMatches: boolean,
): ChatSidebarsState {
  const normalized = normalizeChatSidebars(stored);
  if (normalized !== null) {
    return normalized;
  }
  if (narrowMatches) {
    return { ...NARROW_CHAT_SIDEBARS };
  }
  return { ...DEFAULT_CHAT_SIDEBARS };
}
