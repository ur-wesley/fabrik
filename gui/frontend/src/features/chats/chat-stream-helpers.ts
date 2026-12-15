import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { api } from '../../lib/api';
import { toStreamEvents } from './canvas-chat-text';
import {
  isCanvasACPProvider,
  normalizeCanvasACPProvider,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type CanvasACPSession,
  type CanvasActiveChatTurn,
  type CanvasPatchEvent,
} from '../../types/canvas';
import { normalizeThinkingLevel, thinkingForCard } from './chat-center-helpers';
import { extractMentionedFiles } from './chat-mentions';
import { parseFileRefs } from './chats-types';
import type { ChatCenterStateStore } from './use-chat-center-state';

export interface BufferedLivePatch {
  readonly turnId: string;
  readonly sessionId: string;
  readonly event: CanvasPatchEvent;
  readonly index: number;
}

export function hasErrorSinceLastUser(events: readonly AgentStreamEvent[]): boolean {
  for (let i = events.length - 1; i >= 0; i -= 1) {
    const ev = events[i];
    if (ev === undefined) {
      continue;
    }
    if (ev.role === 'user') {
      return false;
    }
    if (ev.kind === 'error') {
      return true;
    }
  }
  return false;
}

export function makeInlineErrorEvent(message: string): AgentStreamEvent {
  return {
    id: `live-err-${Date.now()}`,
    kind: 'error',
    label: 'Agent error',
    body: message,
    role: 'assistant',
    timestamp: new Date().toISOString(),
    status: 'error',
  };
}

/**
 * Emits the board-changed event every canvas/graph listener subscribes to.
 * Guarded for SSR and non-window test environments.
 */
export function emitGraphChanged(): void {
  try {
    if (typeof window !== 'undefined' && typeof window.dispatchEvent === 'function') {
      window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
    }
  } catch {
    // Advisory event: a missing window must never break streaming.
  }
}

/**
 * Reports a canvas-mutating patch. Always refreshes graph listeners (`fabrik:graph-changed`)
 * because panes such as ChatsView omit `onBoardMutated`; then calls the pane's own callback.
 */
export function reportBoardMutation(
  event: { readonly board_dirty?: boolean; readonly op?: string },
  onBoardMutated?: () => void,
): void {
  if (event.board_dirty === true || (event.op ?? '') !== '') {
    emitGraphChanged();
    onBoardMutated?.();
  }
}

export async function linkMentionedFilesToThought(
  linkedThoughtId: string,
  text: string,
  onBoardMutated: () => void,
): Promise<void> {
  const files = extractMentionedFiles(text);
  if (!linkedThoughtId || files.length === 0) {
    toast.error('Select a card and include @file paths');
    return;
  }
  const res = await api.canvasGetThought(linkedThoughtId);
  if (!res.isOk()) {
    toast.error(res.error.message);
    return;
  }
  const thought = res.value;
  const existing = parseFileRefs(thought.file_refs_json);
  const merged = [...new Set([...existing, ...files])];
  if (merged.length === existing.length) {
    toast.message('Files already linked');
    return;
  }
  const updated = await api.canvasUpdateThought(linkedThoughtId, {
    BranchID: thought.branch_id ?? '',
    Kind: thought.kind,
    Title: thought.title,
    Body: thought.body,
    FileRefsJSON: JSON.stringify(merged),
    MetaJSON: thought.meta_json,
  });
  if (!updated.isOk()) {
    toast.error(updated.error.message);
    return;
  }
  window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
  onBoardMutated();
  toast.success('Files linked to card');
}

export function replayAndDrainActiveTurn(opts: {
  readonly sessionId: string;
  readonly turn: CanvasActiveChatTurn;
  readonly buffered: readonly BufferedLivePatch[];
  readonly ingestPatch: (ev: CanvasPatchEvent) => void;
  readonly flushPendingDeltas: () => void;
  readonly onBoardMutated: () => void;
}): number {
  const activeEvents = opts.turn.events ?? [];
  for (const raw of activeEvents) {
    opts.ingestPatch(raw);
  }
  let lastIdx = opts.turn.last_index;
  for (const entry of opts.buffered) {
    if (entry.sessionId !== opts.sessionId || entry.index <= lastIdx) {
      continue;
    }
    lastIdx = entry.index;
    opts.ingestPatch(entry.event);
    reportBoardMutation(entry.event, opts.onBoardMutated);
  }
  opts.flushPendingDeltas();
  return lastIdx;
}

/**
 * Stops an active chat turn, reconciling idle sessions if interrupt fails after
 * the backend turn has already exited.
 */
export async function interruptOrRecoverIdleSession(
  sessionID: string,
): Promise<'stopped' | 'already_idle' | 'failed'> {
  const res = await api.canvasChatInterrupt(sessionID);
  if (res.isOk()) {
    toast.message('Session stopped — partial output kept');
    return 'stopped';
  }
  const turnRes = await api.canvasChatActiveTurn(sessionID);
  if (turnRes.isOk() && !turnRes.value.active) {
    toast.message('Session was already stopped');
    return 'already_idle';
  }
  toast.error(`Stop failed: ${res.error.message}`);
  return 'failed';
}

export function applySessionMetadataToState(
  state: ChatCenterStateStore,
  session: CanvasACPSession,
): void {
  if (isCanvasACPProvider(session.provider)) {
    state.setProvider(session.provider);
  }
  if (session.model.trim() !== '') {
    state.setModel(session.model);
  }
  state.setAgent(normalizeCanvasChatAgent(session.agent));
  const rawAccess = (session.access_mode ?? '').trim();
  state.setAccessMode(
    rawAccess !== '' ? normalizeCanvasAccessMode(rawAccess) : state.defaultAccessMode(),
  );
  const raw = session.thinking_level ?? '';
  if (raw.trim() !== '') {
    state.setThinkingLevel(normalizeThinkingLevel(raw));
    return;
  }
  const card = state
    .discovery()
    .find((entry) => entry.provider === normalizeCanvasACPProvider(session.provider));
  if (card !== undefined) {
    state.setThinkingLevel(thinkingForCard(card));
  }
}

/** A refused send: say why, in the session it was sent to. The running turn and its sending state are untouched. */
export function showRejectedSend(
  state: ChatCenterStateStore,
  shownSessionId: string | null,
  errorSessionId: string,
  message: string,
): void {
  toast.error(`Send rejected: ${message}`);
  if (shownSessionId === errorSessionId && !hasErrorSinceLastUser(state.events())) {
    state.setEvents((prev) => [...prev, makeInlineErrorEvent(message)]);
  }
}

/** Shows the live patches that arrived during a history load, in order, through the turn guard. */
export function acceptBufferedPatches(opts: {
  readonly buffered: readonly BufferedLivePatch[];
  readonly accept: (turnId: string, index: number) => boolean;
  readonly ingestPatch: (ev: CanvasPatchEvent, entry: BufferedLivePatch) => void;
  readonly onBoardMutated: () => void;
}): void {
  for (const entry of opts.buffered) {
    if (!opts.accept(entry.turnId, entry.index)) {
      continue;
    }
    opts.ingestPatch(entry.event, entry);
    reportBoardMutation(entry.event, opts.onBoardMutated);
  }
}

/** The transcript as stream events, one run per persisted message, numbered by message. */
export function historyStreamEvents(
  messages: readonly Parameters<typeof toStreamEvents>[0][],
): AgentStreamEvent[] {
  const out: AgentStreamEvent[] = [];
  messages.forEach((message, index) => {
    for (const item of toStreamEvents(message, index)) {
      out.push(item);
    }
  });
  return out;
}

function attachmentsSignature(
  attachments:
    | readonly { readonly name: string; readonly size: number; readonly kind: string }[]
    | undefined,
): string {
  if (attachments === undefined || attachments.length === 0) {
    return '';
  }
  return [...attachments]
    .map((att) => `${att.name}|${att.size}|${att.kind}`)
    .toSorted()
    .join(';');
}

/** An optimistic `user-*` bubble added before the backend persisted the turn. */
export function isOptimisticUserEvent(event: AgentStreamEvent): boolean {
  return event.role === 'user' && event.id.startsWith('user-');
}

function historyContainsUserEvent(
  history: readonly AgentStreamEvent[],
  optimistic: AgentStreamEvent,
): boolean {
  const body = optimistic.body.trim();
  const signature = attachmentsSignature(optimistic.attachments);
  return history.some(
    (entry) =>
      entry.role === 'user' &&
      entry.body.trim() === body &&
      attachmentsSignature(entry.attachments) === signature,
  );
}

/**
 * Keeps in-flight optimistic user bubbles when a stale `loadHistory` response
 * does not contain them yet. Events already represented in history are dropped
 * so the persisted bubble replaces the optimistic one without duplicates.
 */
export function mergeOptimisticUserEvents(
  history: readonly AgentStreamEvent[],
  current: readonly AgentStreamEvent[],
): AgentStreamEvent[] {
  const missing = current.filter(
    (entry) => isOptimisticUserEvent(entry) && !historyContainsUserEvent(history, entry),
  );
  if (missing.length === 0) {
    return [...history];
  }
  return [...history, ...missing];
}
