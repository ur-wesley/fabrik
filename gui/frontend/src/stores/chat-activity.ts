import type { CanvasPatchEvent } from '../types/canvas';

export type ChatActivityStatus = 'idle' | 'working' | 'input' | 'failed';

export interface ChatSessionActivity {
  readonly working: boolean;
  readonly pendingPromptIds: readonly string[];
  readonly error: string | null;
}

export interface ChatActivityState {
  readonly sessions: Readonly<Record<string, ChatSessionActivity>>;
}

export function emptyChatActivityState(): ChatActivityState {
  return { sessions: {} };
}

function emptySession(): ChatSessionActivity {
  return { working: false, pendingPromptIds: [], error: null };
}

function withSession(
  state: ChatActivityState,
  sessionId: string,
  next: ChatSessionActivity,
): ChatActivityState {
  const isDefault =
    !next.working && next.pendingPromptIds.length === 0 && (next.error ?? '') === '';
  if (isDefault) {
    if (state.sessions[sessionId] === undefined) {
      return state;
    }
    const { [sessionId]: _, ...rest } = state.sessions;
    return { sessions: rest };
  }
  return { sessions: { ...state.sessions, [sessionId]: next } };
}

function sessionOf(state: ChatActivityState, sessionId: string): ChatSessionActivity {
  return state.sessions[sessionId] ?? emptySession();
}

export function chatActivityFor(state: ChatActivityState, sessionId: string): ChatActivityStatus {
  const s = sessionOf(state, sessionId);
  if (s.pendingPromptIds.length > 0) {
    return 'input';
  }
  if ((s.error ?? '').trim() !== '') {
    return 'failed';
  }
  if (s.working) {
    return 'working';
  }
  return 'idle';
}

export function chatActivityLabel(
  status: ChatActivityStatus,
  errorMessage?: string | null,
): string {
  if (status === 'working') {
    return 'Working';
  }
  if (status === 'input') {
    return 'Input needed';
  }
  if (status === 'failed') {
    const msg = (errorMessage ?? '').trim();
    return msg !== '' ? msg : 'Failed';
  }
  return '';
}

export function reduceMarkWorking(
  state: ChatActivityState,
  sessionId: string,
  active: boolean,
): ChatActivityState {
  const prev = sessionOf(state, sessionId);
  if (active) {
    if (prev.working && prev.error === null) {
      return state;
    }
    return withSession(state, sessionId, {
      working: true,
      pendingPromptIds: prev.pendingPromptIds,
      error: null,
    });
  }
  if (!prev.working) {
    return state;
  }
  return withSession(state, sessionId, {
    working: false,
    pendingPromptIds: prev.pendingPromptIds,
    error: prev.error,
  });
}

function promptKey(event: CanvasPatchEvent): string {
  const task = (event.task_id ?? '').trim();
  if (task !== '') {
    return task;
  }
  if (event.question?.id) {
    return event.question.id;
  }
  if (event.permission?.id) {
    return event.permission.id;
  }
  return '';
}

export function reduceChatPatch(
  state: ChatActivityState,
  sessionId: string,
  event: CanvasPatchEvent,
): ChatActivityState {
  const kind = (event.kind ?? '').trim();
  if (kind !== 'question' && kind !== 'permission') {
    return state;
  }
  const key = promptKey(event);
  if (key === '') {
    return state;
  }
  const status = (event.status ?? '').trim().toLowerCase();
  const prev = sessionOf(state, sessionId);
  if (status === 'pending') {
    const ids = prev.pendingPromptIds.includes(key)
      ? prev.pendingPromptIds
      : [...prev.pendingPromptIds, key];
    return withSession(state, sessionId, {
      working: prev.working,
      pendingPromptIds: ids,
      error: prev.error,
    });
  }
  if (status === 'replied' || status === 'cancelled' || (status !== '' && status !== 'pending')) {
    const ids = prev.pendingPromptIds.filter((id) => id !== key);
    return withSession(state, sessionId, {
      working: prev.working,
      pendingPromptIds: ids,
      error: prev.error,
    });
  }
  return state;
}

export function reduceChatDone(state: ChatActivityState, sessionId: string): ChatActivityState {
  const prev = sessionOf(state, sessionId);
  if (prev.pendingPromptIds.length === 0 && (prev.error ?? '') === '') {
    return withSession(state, sessionId, emptySession());
  }
  return withSession(state, sessionId, {
    working: false,
    pendingPromptIds: prev.pendingPromptIds,
    error: prev.error,
  });
}

export function reduceChatError(
  state: ChatActivityState,
  sessionId: string,
  message: string,
): ChatActivityState {
  const clean = message.trim();
  return withSession(state, sessionId, {
    working: false,
    pendingPromptIds: [],
    error: clean !== '' ? clean : 'Failed',
  });
}

export function isSessionWorking(state: ChatActivityState, sessionId: string): boolean {
  const status = chatActivityFor(state, sessionId);
  return status === 'working' || status === 'input';
}
