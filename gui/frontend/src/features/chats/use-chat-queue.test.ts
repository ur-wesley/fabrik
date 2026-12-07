import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createSignal } from 'solid-js';
import { createRoot } from 'solid-js';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { Events } from '@wailsio/runtime';
import type {
  CanvasChatQueueEvent,
  CanvasChatQueueItem,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from '../../lib/api';
import { CANVAS_EVENT_CHAT_QUEUE } from '../../types/canvas';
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

function item(id: string, body: string, position: number): CanvasChatQueueItem {
  return {
    id,
    session_id: 's-1',
    body,
    attachments_json: '',
    source: 'user',
    position,
    created_at: '2026-01-01T00:00:00Z',
  };
}

function queueEvent(overrides: Partial<CanvasChatQueueEvent> = {}): CanvasChatQueueEvent {
  return {
    session_id: 's-1',
    items: [item('q-1', 'first', 1), item('q-2', 'second', 2)],
    paused: false,
    ...overrides,
  };
}

const PREV: CanvasChatQueueState = { items: [item('q-9', 'stale', 1)], paused: true };

describe('applyQueueEvent', () => {
  it('returns the previous state unchanged for another session', () => {
    const next = applyQueueEvent(PREV, queueEvent({ session_id: 's-2' }), 's-1');
    expect(next).toBe(PREV);
  });

  it('returns the previous state unchanged when no session is selected', () => {
    const next = applyQueueEvent(PREV, queueEvent(), null);
    expect(next).toBe(PREV);
  });

  it('replaces items and paused for this session', () => {
    const next = applyQueueEvent(PREV, queueEvent({ paused: true }), 's-1');
    expect(next.paused).toBe(true);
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
    const handlers = new Map<string, (payload: { data?: unknown }) => void>();
    activeSpies.push(
      spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
        handlers.set(name, cb as (payload: { data?: unknown }) => void);
        return () => undefined;
      }) as unknown as { mockRestore: () => void },
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [], paused: false }),
      ),
      spyOn(api, 'canvasChatEnqueue').mockImplementation(() => {
        handlers.get(CANVAS_EVENT_CHAT_QUEUE)?.({
          data: { session_id: 's-1', items: [], paused: false, started_id: 'q-1' },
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
    const handlers = new Map<string, (payload: { data?: unknown }) => void>();
    activeSpies.push(
      spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
        handlers.set(name, cb as (payload: { data?: unknown }) => void);
        return () => undefined;
      }) as unknown as { mockRestore: () => void },
      spyOn(api, 'canvasChatListQueue').mockImplementation(() =>
        okAsync({ items: [item('q-1', 'first', 1)], paused: false }),
      ),
      spyOn(api, 'canvasChatEditQueued').mockImplementation(() => {
        handlers.get(CANVAS_EVENT_CHAT_QUEUE)?.({
          data: { session_id: 's-1', items: [], paused: false },
        });
        return okAsync<CanvasChatQueueItem, Error>(item('q-1', 'edited', 1));
      }),
    );
    const view = mountQueueHarness('s-1');
    await flushQueueMicrotasks();

    await view.edit('q-1', 'edited');
    await flushQueueMicrotasks();

    expect(view.items()).toEqual([]);
  });
});
