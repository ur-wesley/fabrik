import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import type { CanvasTodoItem } from '../../types/canvas';

/** One normalized agent todo row for live display. */
export interface ChatTodoItem {
  readonly id?: string;
  readonly content: string;
  readonly activeForm?: string;
  readonly status: 'pending' | 'in_progress' | 'completed';
  readonly priority?: string;
  readonly cancelled?: boolean;
}

export interface ChatTodosState {
  readonly turnId: string | null;
  readonly items: readonly ChatTodoItem[];
  readonly finished: boolean;
}

export const EMPTY_CHAT_TODOS: ChatTodosState = { turnId: null, items: [], finished: false };

function normalizeStatus(raw: string | undefined): ChatTodoItem['status'] {
  const clean = (raw ?? '').trim();
  if (clean === 'in_progress') {
    return 'in_progress';
  }
  if (clean === 'completed') {
    return 'completed';
  }
  return 'pending';
}

/** Normalize raw canvas todos: drop empty content, preserve active_form, id, priority and cancelled. */
export function normalizeTodoItems(
  raw: readonly CanvasTodoItem[] | null | undefined,
): readonly ChatTodoItem[] {
  if (raw === null || raw === undefined) {
    return [];
  }
  const out: ChatTodoItem[] = [];
  for (const entry of raw) {
    if (entry === null || entry === undefined) {
      continue;
    }
    const content = (entry.content ?? '').trim();
    if (content === '') {
      continue;
    }
    const activeRaw = (entry.active_form ?? '').trim();
    const idRaw = (entry.id ?? '').trim();
    const priorityRaw = (entry.priority ?? '').trim();
    out.push({
      ...(idRaw !== '' ? { id: idRaw } : {}),
      content,
      ...(activeRaw !== '' ? { activeForm: activeRaw } : {}),
      status: normalizeStatus(entry.status),
      ...(priorityRaw !== '' ? { priority: priorityRaw } : {}),
      ...(entry.cancelled === true ? { cancelled: true } : {}),
    });
  }
  return out;
}

/** Apply a live todos patch for a turn. Late events for a finished turn are ignored. */
export function applyTodosEvent(
  prev: ChatTodosState,
  turnId: string,
  rawItems: readonly CanvasTodoItem[] | null | undefined,
): ChatTodosState {
  if (prev.finished && prev.turnId !== null && prev.turnId === turnId) {
    return prev;
  }
  const items = normalizeTodoItems(rawItems);
  if (items.length === 0 && rawItems === null) {
    return prev;
  }
  if (items.length === 0 && rawItems === undefined) {
    return prev;
  }
  return { turnId, items, finished: false };
}

/** Mark the todos for a turn finished. A mismatched turn id keeps the previous state. */
export function finishTodos(prev: ChatTodosState, turnId?: string | null): ChatTodosState {
  if (turnId !== undefined && turnId !== null && prev.turnId !== null && prev.turnId !== turnId) {
    return prev;
  }
  if (prev.finished) {
    return prev;
  }
  return { turnId: prev.turnId, items: prev.items, finished: true };
}

function isUserEvent(event: AgentStreamEvent): boolean {
  return event.role === 'user' || event.label === 'You';
}

/**
 * Hydrate todos from history events. Keeps only the latest turn's todos:
 * a user message after the last todos event means the newest turn has no todos yet.
 */
export function todosFromHistory(
  events: readonly AgentStreamEvent[],
  streaming = false,
): ChatTodosState {
  let lastTodosIndex = -1;
  let lastUserIndex = -1;
  for (let i = 0; i < events.length; i += 1) {
    const entry = events[i];
    if (entry === undefined) {
      continue;
    }
    if (entry.kind === 'todos') {
      lastTodosIndex = i;
    }
    if (isUserEvent(entry)) {
      lastUserIndex = i;
    }
  }
  if (lastTodosIndex === -1) {
    return EMPTY_CHAT_TODOS;
  }
  if (lastUserIndex > lastTodosIndex) {
    return EMPTY_CHAT_TODOS;
  }
  const last = events[lastTodosIndex];
  if (last === undefined || last.todos === undefined) {
    return EMPTY_CHAT_TODOS;
  }
  const items = normalizeTodoItems(last.todos);
  if (items.length === 0) {
    return EMPTY_CHAT_TODOS;
  }
  return { turnId: 'history', items, finished: !streaming };
}

/** Counts and the active task label for headers and badges. */
export function summarizeTodos(items: readonly ChatTodoItem[]): {
  readonly done: number;
  readonly total: number;
  readonly activeLabel: string | null;
} {
  let done = 0;
  let activeLabel: string | null = null;
  for (const item of items) {
    if (item.status === 'completed') {
      done += 1;
    }
    if (activeLabel === null && item.status === 'in_progress') {
      const label = (item.activeForm ?? '').trim() !== '' ? (item.activeForm ?? '') : item.content;
      activeLabel = label.trim() !== '' ? label : null;
    }
  }
  return { done, total: items.length, activeLabel };
}
