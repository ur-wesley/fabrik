import { createEffect, createSignal, on, onCleanup } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import type {
  CanvasChatQueueEvent,
  CanvasChatQueueItem,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from '../../lib/api';
import type { CanvasChatQueueState } from '../../lib/api/canvas-chat';
import { CANVAS_EVENT_CHAT_QUEUE } from '../../types/canvas';
import type { ChatAttachment } from './chat-attachments';
import { subscribeEnvResync } from './chat-resync';

export type { CanvasChatQueueState };

export interface ChatQueueView {
  readonly items: () => readonly CanvasChatQueueItem[];
  readonly paused: () => boolean;
  readonly canSteer: () => boolean;
  readonly enqueue: (text: string, attachments: readonly ChatAttachment[]) => Promise<boolean>;
  readonly edit: (queueID: string, text: string) => Promise<boolean>;
  readonly remove: (queueID: string) => Promise<void>;
  readonly steer: (queueID: string) => Promise<boolean>;
  readonly steerDirect: (text: string, attachments: readonly ChatAttachment[]) => Promise<boolean>;
  readonly reorder: (queueID: string, beforeQueueID: string) => Promise<void>;
  readonly steerNext: () => Promise<boolean>;
  readonly latestEditable: () => CanvasChatQueueItem | null;
  readonly resume: () => Promise<void>;
}

export interface UseChatQueueOptions {
  readonly sessionId: () => string | null;
  readonly onStarted: (sessionId: string) => void;
}

const EMPTY_QUEUE: CanvasChatQueueState = { items: [], paused: false, can_steer: false };

function isQueueEvent(raw: unknown): raw is CanvasChatQueueEvent {
  return (
    typeof raw === 'object' &&
    raw !== null &&
    'session_id' in raw &&
    'paused' in raw &&
    'items' in raw
  );
}

/**
 * Folds one queue event into the current state. Events for another session, or events that arrive while no session is
 * selected, leave the state untouched so a window never shows another thread's queue.
 */
export function applyQueueEvent(
  prev: CanvasChatQueueState,
  ev: CanvasChatQueueEvent,
  sessionId: string | null,
): CanvasChatQueueState {
  if (sessionId === null || ev.session_id !== sessionId) {
    return prev;
  }
  return { items: ev.items ?? [], paused: ev.paused, can_steer: ev.can_steer ?? false };
}

/** The item a drain just popped and sent, when the event belongs to the selected session. */
export function queueEventStartedId(
  ev: CanvasChatQueueEvent,
  sessionId: string | null,
): string | null {
  if (sessionId === null || ev.session_id !== sessionId) {
    return null;
  }
  const startedId = ev.started_id ?? '';
  return startedId === '' ? null : startedId;
}

const attachmentsJSON = (attachments: readonly ChatAttachment[]): string =>
  attachments.length === 0 ? '' : JSON.stringify(attachments);

/**
 * Owns one session's pending messages: loads them on session change, follows `canvas-chat-queue` events, re-reads after
 * an env resync, and exposes the mutations the chips need.
 */
export function useChatQueue(opts: UseChatQueueOptions): ChatQueueView {
  const [state, setState] = createSignal<CanvasChatQueueState>(EMPTY_QUEUE);

  const selectedSessionId = (): string | null => {
    const id = opts.sessionId();
    return id === null || id.trim() === '' ? null : id;
  };

  let refreshSeq = 0;

  const refresh = (): void => {
    const id = selectedSessionId();
    const seq = (refreshSeq += 1);
    if (id === null) {
      setState(EMPTY_QUEUE);
      return;
    }
    void api.canvasChatListQueue(id).then((res) => {
      if (seq !== refreshSeq || opts.sessionId() !== id) {
        return;
      }
      if (!res.isOk()) {
        return;
      }
      setState({
        items: res.value.items ?? [],
        paused: res.value.paused,
        can_steer: res.value.can_steer ?? false,
      });
    });
  };

  createEffect(
    on(
      () => opts.sessionId(),
      () => {
        setState(EMPTY_QUEUE);
        refresh();
      },
    ),
  );

  const offs: Array<() => void> = [];
  try {
    offs.push(
      Events.On(CANVAS_EVENT_CHAT_QUEUE, (raw) => {
        const data: unknown = raw.data;
        if (!isQueueEvent(data)) {
          return;
        }
        const sessionId = selectedSessionId();
        if (sessionId !== null && data.session_id === sessionId) {
          refreshSeq += 1;
        }
        setState((prev) => applyQueueEvent(prev, data, sessionId));
        if (queueEventStartedId(data, sessionId) !== null) {
          opts.onStarted(data.session_id);
        }
      }),
    );
  } catch {
    /* vite dev: no Wails event bus */
  }
  offs.push(subscribeEnvResync(refresh));

  onCleanup(() => {
    for (const off of offs) {
      try {
        off();
      } catch {
        /* already unsubscribed */
      }
    }
  });

  const enqueue = async (
    text: string,
    attachments: readonly ChatAttachment[],
  ): Promise<boolean> => {
    const id = selectedSessionId();
    if (id === null) {
      return false;
    }
    const res = await api.canvasChatEnqueue(id, text, attachmentsJSON(attachments));
    if (!res.isOk()) {
      toast.error(`Queue failed: ${res.error.message}`);
      return false;
    }
    // Queue events own the list: every backend mutation emits the full queue. Upserting the response here would
    // resurrect an item the drain already started, because that event can arrive before this response does.
    return true;
  };

  const edit = async (queueID: string, text: string): Promise<boolean> => {
    const id = selectedSessionId();
    if (id === null) {
      return false;
    }
    const res = await api.canvasChatEditQueued(id, queueID, text);
    if (!res.isOk()) {
      toast.error(`Edit queued message failed: ${res.error.message}`);
      return false;
    }
    // The queue event the edit emits carries the new body; a local upsert could add back an item already sent.
    return true;
  };

  const remove = async (queueID: string): Promise<void> => {
    const id = selectedSessionId();
    if (id === null) {
      return;
    }
    const res = await api.canvasChatRemoveQueued(id, queueID);
    if (selectedSessionId() !== id) {
      return;
    }
    if (!res.isOk()) {
      toast.error(`Remove queued message failed: ${res.error.message}`);
      return;
    }
    setState((prev) => ({
      items: (prev.items ?? []).filter((entry) => entry.id !== queueID),
      paused: prev.paused,
      can_steer: prev.can_steer,
    }));
  };

  const steer = async (queueID: string): Promise<boolean> => {
    const id = selectedSessionId();
    if (id === null) {
      return false;
    }
    const res = await api.canvasChatSteer(id, queueID);
    if (!res.isOk()) {
      toast.error(`Send now failed: ${res.error.message}`);
      return false;
    }
    return true;
  };

  const steerDirect = async (
    text: string,
    attachments: readonly ChatAttachment[],
  ): Promise<boolean> => {
    const id = selectedSessionId();
    if (id === null) {
      return false;
    }
    const res = await api.canvasChatSteerDirect(id, text, attachmentsJSON(attachments));
    if (!res.isOk()) {
      toast.error(`Steer failed: ${res.error.message}`);
      return false;
    }
    return true;
  };

  const reorder = async (queueID: string, beforeQueueID: string): Promise<void> => {
    const id = selectedSessionId();
    if (id === null) {
      return;
    }
    const res = await api.canvasChatReorderQueued(id, queueID, beforeQueueID);
    if (!res.isOk()) {
      toast.error(`Reorder queued message failed: ${res.error.message}`);
    }
  };

  const steerNext = async (): Promise<boolean> => {
    const list = state().items ?? [];
    if (list.length === 0) {
      return false;
    }
    const target = list.find((entry) => entry.source === 'user') ?? list[0];
    if (target === undefined) {
      return false;
    }
    return steer(target.id);
  };

  const latestEditable = (): CanvasChatQueueItem | null => {
    const list = state().items ?? [];
    for (let index = list.length - 1; index >= 0; index -= 1) {
      const entry = list[index];
      if (entry?.source === 'user') {
        return entry;
      }
    }
    return null;
  };

  const resume = async (): Promise<void> => {
    const id = selectedSessionId();
    if (id === null) {
      return;
    }
    const res = await api.canvasChatResumeQueue(id);
    if (selectedSessionId() !== id) {
      return;
    }
    if (!res.isOk()) {
      toast.error(`Resume queue failed: ${res.error.message}`);
      return;
    }
    setState((prev) => ({ items: prev.items ?? [], paused: false, can_steer: prev.can_steer }));
  };

  return {
    items: () => state().items ?? [],
    paused: () => state().paused,
    canSteer: () => state().can_steer,
    enqueue,
    edit,
    remove,
    steer,
    steerDirect,
    reorder,
    steerNext,
    latestEditable,
    resume,
  };
}
