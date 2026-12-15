import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createSignal } from 'solid-js';
import { createRoot } from 'solid-js';
import { errAsync, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import type {
  CanvasChatQueueEvent,
  CanvasChatQueueItem,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from '../../lib/api';
import { CANVAS_EVENT_CHAT_QUEUE } from '../../types/canvas';
import type { ChatAttachment } from './chat-attachments';
import {
  applyQueueEvent,
  queueEventStartedId,
  useChatQueue,
  type CanvasChatQueueState,
  type ChatQueueView,
} from './use-chat-queue';

const activeSpies: { mockRestore: () => void }[] = [];
const activeDisposers: (() => void)[] = [];

afterEach(() => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
});

async function flushQueueMicrotasks(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 10));
}

/** Mounts one session's queue hook, the way the chat pane does, and returns it. */
function mountQueueHarness(sessionId: string): ChatQueueView {
  const [id] = createSignal<string | null>(sessionId);
  let view!: ChatQueueView;
  activeDisposers.push(
    createRoot((dispose) => {
      view = useChatQueue({ sessionId: id, onStarted: () => undefined });
      return dispose;
    }),
  );
  return view;
}

type QueueHandler = (payload: { data?: unknown }) => void;

function installQueueEventHandlers(): Map<string, QueueHandler> {
  const handlers = new Map<string, QueueHandler>();
  activeSpies.push(
    spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
      handlers.set(name, cb as QueueHandler);
      return () => undefined;
    }) as unknown as { mockRestore: () => void },
  );
  return handlers;
}

function emitQueue(handlers: Map<string, QueueHandler>, event: CanvasChatQueueEvent): void {
  handlers.get(CANVAS_EVENT_CHAT_QUEUE)?.({ data: event });
}

function item(id: string, body: string, position: number, source = 'user'): CanvasChatQueueItem {
  return {
    id,
    session_id: 's-1',
    body,
    attachments_json: '',
    source,
    position,
    created_at: '2026-01-01T00:00:00Z',
  };
}

function queueEvent(overrides: Partial<CanvasChatQueueEvent> = {}): CanvasChatQueueEvent {
  return {
    session_id: 's-1',
    items: [item('q-1', 'first', 1), item('q-2', 'second', 2)],
    paused: false,
    can_steer: true,
    ...overrides,
  };
}

const PREV: CanvasChatQueueState = {
  items: [item('q-9', 'stale', 1)],
  paused: true,
  can_steer: false,
};

describe('applyQueueEvent', () => {
  it('returns the previous state unchanged for another session', () => {
    const next = applyQueueEvent(PREV, queueEvent({ session_id: 's-2' }), 's-1');
    expect(next).toBe(PREV);
  });

  it('returns the previous state unchanged when no session is selected', () => {
    const next = applyQueueEvent(PREV, queueEvent(), null);
    expect(next).toBe(PREV);
  });

  it('replaces items, paused and can_steer for this session', () => {
    const next = applyQueueEvent(PREV, queueEvent({ paused: true, can_steer: true }), 's-1');
    expect(next.paused).toBe(true);
    expect(next.can_steer).toBe(true);
    expect(next.items?.map((entry) => entry.id)).toEqual(['q-1', 'q-2']);
    expect(next.items?.map((entry) => entry.body)).toEqual(['first', 'second']);
  });

  it('treats a null item list as an empty queue', () => {
    const next = applyQueueEvent(PREV, queueEvent({ items: null, paused: false }), 's-1');
    expect(next.items).toEqual([]);
    expect(next.paused).toBe(false);
  });

  it('does not mutate the previous state', () => {
    const next = applyQueueEvent(PREV, queueEvent(), 's-1');
    expect(next).not.toBe(PREV);
    expect(PREV.items?.map((entry) => entry.id)).toEqual(['q-9']);
    expect(PREV.paused).toBe(true);
  });
});

describe('queueEventStartedId', () => {
  it('reports the started item for this session', () => {
    const startedId = queueEventStartedId(queueEvent({ started_id: 'q-1' }), 's-1');
    expect(startedId).toBe('q-1');
  });

  it('reports nothing without a started item', () => {
    expect(queueEventStartedId(queueEvent(), 's-1')).toBeNull();
  });

  it('reports nothing for another session', () => {
    expect(queueEventStartedId(queueEvent({ started_id: 'q-1' }), 's-2')).toBeNull();
    expect(queueEventStartedId(queueEvent({ started_id: 'q-1' }), null)).toBeNull();
  });
});

describe('useChatQueue mutations', () => {
  it('does not resurrect an item a queue event already dropped', async () => {
    // The drain's started event can arrive before the enqueue response. Queue events own the list, so the response
    // must not add the item back: the chips would show a message that is already running.
    const handlers = installQueueEventHandlers();
    activeSpies.push(
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [], paused: false, can_steer: false }),
      ),
      spyOn(api, 'canvasChatEnqueue').mockImplementation(() => {
        emitQueue(handlers, {
          session_id: 's-1',
          items: [],
          paused: false,
          can_steer: false,
          started_id: 'q-1',
        });
        return okAsync<CanvasChatQueueItem, Error>(item('q-1', 'hello', 1));
      }),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.enqueue('hello', [])).toBe(true);
    await flushQueueMicrotasks();

    expect(view.items()).toEqual([]);
  });

  it('does not resurrect an edited item that already left the queue', async () => {
    const handlers = installQueueEventHandlers();
    activeSpies.push(
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [item('q-1', 'first', 1)], paused: false, can_steer: false }),
      ),
      spyOn(api, 'canvasChatEditQueued').mockImplementation(() => {
        emitQueue(handlers, {
          session_id: 's-1',
          items: [],
          paused: false,
          can_steer: false,
        });
        return okAsync<CanvasChatQueueItem, Error>(item('q-1', 'edited', 1));
      }),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.edit('q-1', 'edited')).toBe(true);
    await flushQueueMicrotasks();

    expect(view.items()).toEqual([]);
  });

  it('returns false from edit when the backend rejects the change', async () => {
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(toastError);
    activeSpies.push(
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [item('q-1', 'first', 1)], paused: false, can_steer: false }),
      ),
      spyOn(api, 'canvasChatEditQueued').mockImplementation(() =>
        errAsync(new Error('queue item is no longer editable')),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.edit('q-1', 'edited')).toBe(false);
    expect(toastError).toHaveBeenCalledTimes(1);
  });

  it('tracks can_steer from the queue response and from queue events', async () => {
    const handlers = installQueueEventHandlers();
    activeSpies.push(
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [], paused: false, can_steer: true }),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(view.canSteer()).toBe(true);

    emitQueue(handlers, { session_id: 's-1', items: [], paused: false, can_steer: false });
    expect(view.canSteer()).toBe(false);

    emitQueue(handlers, { session_id: 's-1', items: [], paused: false, can_steer: true });
    expect(view.canSteer()).toBe(true);
  });

  it('steers a direct message and attaches the serialized attachments', async () => {
    const steerDirect = spyOn(api, 'canvasChatSteerDirect').mockImplementation(() =>
      okAsync({ mode: 'live_injected', start_now: false }),
    );
    activeSpies.push(
      steerDirect,
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [], paused: false, can_steer: true }),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();
    const attachment: ChatAttachment = {
      id: 'att-1',
      name: 'notes.txt',
      mime_type: 'text/plain',
      size: 4,
      kind: 'pasted',
      text_content: 'body',
    };

    expect(await view.steerDirect('steer this', [attachment])).toBe(true);
    expect(steerDirect).toHaveBeenCalledWith('s-1', 'steer this', JSON.stringify([attachment]));
  });

  it('reports steerDirect failure with a toast and returns false', async () => {
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(
      toastError,
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [], paused: false, can_steer: true }),
      ),
      spyOn(api, 'canvasChatSteerDirect').mockImplementation(() =>
        errAsync(new Error('steer refused')),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.steerDirect('steer this', [])).toBe(false);
    expect(toastError).toHaveBeenCalledTimes(1);
  });

  it('reorders queued messages and reports failures', async () => {
    const reorder = spyOn(api, 'canvasChatReorderQueued').mockImplementation(() =>
      okAsync(undefined),
    );
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(
      reorder,
      toastError,
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({
          items: [item('q-1', 'first', 1), item('q-2', 'second', 2)],
          paused: false,
          can_steer: false,
        }),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    await view.reorder('q-2', 'q-1');
    expect(reorder).toHaveBeenCalledWith('s-1', 'q-2', 'q-1');
    expect(toastError).not.toHaveBeenCalled();

    reorder.mockImplementation(() => errAsync(new Error('not found in session')));
    await view.reorder('q-2', 'q-1');
    expect(toastError).toHaveBeenCalledTimes(1);
  });

  it('steerNext sends the first user queued item now', async () => {
    const steer = spyOn(api, 'canvasChatSteer').mockImplementation(() => okAsync(undefined));
    activeSpies.push(
      steer,
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({
          items: [
            item('q-auto', 'auto check', 1, 'agent'),
            item('q-1', 'first', 2, 'user'),
            item('q-2', 'second', 3, 'user'),
          ],
          paused: false,
          can_steer: true,
        }),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.steerNext()).toBe(true);
    expect(steer).toHaveBeenCalledWith('s-1', 'q-1');
  });

  it('steerNext falls back to the first item and returns false for an empty queue', async () => {
    const handlers = installQueueEventHandlers();
    const steer = spyOn(api, 'canvasChatSteer').mockImplementation(() => okAsync(undefined));
    activeSpies.push(
      steer,
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({
          items: [item('q-auto', 'auto check', 1, 'agent')],
          paused: false,
          can_steer: true,
        }),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.steerNext()).toBe(true);
    expect(steer).toHaveBeenCalledWith('s-1', 'q-auto');

    emitQueue(handlers, { session_id: 's-1', items: [], paused: false, can_steer: true });
    steer.mockClear();
    expect(await view.steerNext()).toBe(false);
    expect(steer).not.toHaveBeenCalled();
  });

  it('latestEditable returns the last user item or null when none exist', async () => {
    activeSpies.push(
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({
          items: [
            item('q-1', 'first', 1, 'user'),
            item('q-auto', 'auto', 2, 'agent'),
            item('q-2', 'second', 3, 'user'),
            item('q-auto-2', 'auto again', 4, 'agent'),
          ],
          paused: false,
          can_steer: true,
        }),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(view.latestEditable()?.id).toBe('q-2');
  });

  it('latestEditable is null for queues with no user items', async () => {
    activeSpies.push(
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({
          items: [item('q-auto', 'auto', 1, 'agent')],
          paused: false,
          can_steer: true,
        }),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(view.latestEditable()).toBeNull();
  });

  it('steer returns false and toasts when the backend rejects sending now', async () => {
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(
      toastError,
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({
          items: [item('q-1', 'first', 1, 'user')],
          paused: false,
          can_steer: true,
        }),
      ),
      spyOn(api, 'canvasChatSteer').mockImplementation(() =>
        errAsync(new Error('queue item is no longer queued')),
      ),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.steer('q-1')).toBe(false);
    expect(toastError).toHaveBeenCalledTimes(1);
  });

  it('steerNext propagates a steer failure as false', async () => {
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(
      toastError,
      spyOn(Events, 'On').mockImplementation(() => () => undefined),
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({
          items: [item('q-1', 'first', 1, 'user')],
          paused: false,
          can_steer: true,
        }),
      ),
      spyOn(api, 'canvasChatSteer').mockImplementation(() => errAsync(new Error('steer refused'))),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    expect(await view.steerNext()).toBe(false);
    expect(toastError).toHaveBeenCalledTimes(1);
  });

  it('ignores an older refresh response when overlapping same-session refreshes settle out of order', async () => {
    const handlers = installQueueEventHandlers();
    let firstResolve!: (value: Result<CanvasChatQueueState, Error>) => void;
    let secondResolve!: (value: Result<CanvasChatQueueState, Error>) => void;
    let calls = 0;
    const first = new ResultAsync<CanvasChatQueueState, Error>(
      new Promise((resolve) => {
        firstResolve = resolve;
      }),
    );
    const second = new ResultAsync<CanvasChatQueueState, Error>(
      new Promise((resolve) => {
        secondResolve = resolve;
      }),
    );
    activeSpies.push(
      spyOn(api, 'canvasChatListQueue').mockImplementation(() => {
        calls += 1;
        return calls === 1 ? first : second;
      }),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    handlers.get('env:resync')?.({ data: undefined });
    await flushQueueMicrotasks();
    expect(calls).toBe(2);

    secondResolve(
      okAsync({
        items: [item('q-fresh', 'fresh', 1, 'user')],
        paused: false,
        can_steer: true,
      }) as unknown as Result<CanvasChatQueueState, Error>,
    );
    await flushQueueMicrotasks();
    expect(view.items().map((entry) => entry.id)).toEqual(['q-fresh']);

    firstResolve(
      okAsync({
        items: [item('q-stale', 'stale', 1, 'user')],
        paused: false,
        can_steer: true,
      }) as unknown as Result<CanvasChatQueueState, Error>,
    );
    await flushQueueMicrotasks();
    expect(view.items().map((entry) => entry.id)).toEqual(['q-fresh']);
  });

  it('a live queue event supersedes an older in-flight refresh response', async () => {
    const handlers = installQueueEventHandlers();
    let refreshResolve!: (value: Result<CanvasChatQueueState, Error>) => void;
    const pendingRefresh = new ResultAsync<CanvasChatQueueState, Error>(
      new Promise((resolve) => {
        refreshResolve = resolve;
      }),
    );
    activeSpies.push(spyOn(api, 'canvasChatListQueue').mockImplementation(() => pendingRefresh));
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    emitQueue(handlers, {
      session_id: 's-1',
      items: [item('q-live', 'live', 1, 'user')],
      paused: false,
      can_steer: true,
    });
    refreshResolve(
      okAsync({
        items: [item('q-stale', 'stale', 1, 'user')],
        paused: false,
        can_steer: true,
      }) as unknown as Result<CanvasChatQueueState, Error>,
    );
    await flushQueueMicrotasks();

    expect(view.items().map((entry) => entry.id)).toEqual(['q-live']);
  });
});
