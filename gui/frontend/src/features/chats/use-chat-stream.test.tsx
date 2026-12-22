import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../context/app-context';
import { Events } from '@wailsio/runtime';
import { api } from '../../lib/api';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import {
  CANVAS_EVENT_CHAT_DONE,
  CANVAS_EVENT_CHAT_ERROR,
  CANVAS_EVENT_CHAT_PATCH,
} from '../../types/canvas';
import type { ChatAttachment } from './chat-attachments';
import { useChatCenterState } from './use-chat-center-state';
import { useChatStream, type UseChatStreamOptions } from './use-chat-stream';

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

type QueueSend = Pick<UseChatStreamOptions, 'onQueueWhileSending' | 'onSteerWhileSending'>;

function mountHarness(initialSessionId: string | null, extra: QueueSend = {}) {
  const [sessionId, setSessionId] = createSignal<string | null>(initialSessionId);
  let stateRef!: ReturnType<typeof useChatCenterState>;
  let streamRef!: ReturnType<typeof useChatStream>;

  function Harness(): null {
    const state = useChatCenterState({
      sessionId,
      sessionTitle: () => 'Test Chat',
      onDelete: () => undefined,
      onAutoTitle: () => undefined,
      onStreamingChange: () => undefined,
    });
    const stream = useChatStream({
      state,
      boardId: () => 'cb-1',
      repoPath: () => 'C:\\Arbeit\\fabrik',
      thoughtId: () => undefined,
      sessionId,
      sessionTitle: () => 'Test Chat',
      scopeThoughtIds: () => undefined,
      initialAgent: () => 'canvas',
      onSessionCreated: () => undefined,
      onAutoTitle: () => undefined,
      onBoardMutated: () => undefined,
      onEventsSnapshot: () => undefined,
      onThinkingChange: async () => undefined,
      onAgentChange: async () => undefined,
      ...extra,
    });
    stateRef = state;
    streamRef = stream;
    return null;
  }

  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <Harness />
      </AppProvider>
    ),
    host,
  );
  activeDisposers.push(() => {
    dispose();
    host.remove();
  });

  return {
    get state() {
      return stateRef;
    },
    get stream() {
      return streamRef;
    },
    setSessionId,
  };
}

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 10));
}

function liveSessionWith(sessionId: string, history: () => unknown, activeTurn: () => unknown) {
  const handlers = new Map<string, LiveHandler>();
  activeSpies.push(
    spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
      handlers.set(name, cb as LiveHandler);
      return () => undefined;
    }) as unknown as { mockRestore: () => void },
    spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
    spyOn(api, 'canvasChatHistory').mockImplementation(history as never),
    spyOn(api, 'canvasChatActiveTurn').mockImplementation(activeTurn as never),
  );
  const h = mountHarness(sessionId);
  const patch = (turnId: string, index: number, reply: string): void => {
    handlers.get(CANVAS_EVENT_CHAT_PATCH)?.({
      data: { session_id: sessionId, turn_id: turnId, index, event: text(reply) },
    });
  };
  const bodies = (): string =>
    h.state
      .events()
      .map((ev) => ev.body ?? '')
      .join('\n');
  return { h, patch, bodies };
}

describe('useChatStream recovery and active-turn reconciliation', () => {
  it('clears stale sending and reloads history when handleCancel sees an idle backend turn after interrupt error', async () => {
    activeSpies.push(
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() =>
        okAsync({ active: false, last_index: -1, turn_id: '', started_at: '', events: [] }),
      ),
      spyOn(api, 'canvasChatInterrupt').mockImplementation(() =>
        errAsync(new Error('session is already idle')),
      ),
    );

    const h = mountHarness('cas-stop-recover');
    await flushMicrotasks();

    h.state.setSendingForSession('cas-stop-recover', true);
    expect(h.state.sending()).toBe(true);

    await h.stream.handleCancel();
    await flushMicrotasks();

    expect(h.state.sending()).toBe(false);
  });

  it('replays ActiveTurn buffered events on history load and marks sending true while turn is active', async () => {
    activeSpies.push(
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() =>
        okAsync([
          {
            id: 'm1',
            session_id: 'cas-active-1',
            role: 'user',
            body: 'Check status',
            activity_json: '[]',
            patch_json: '',
            attachments_json: '[]',
            created_at: '2026-12-01T19:00:00Z',
          },
        ]),
      ),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() =>
        okAsync({
          active: true,
          last_index: 1,
          turn_id: 'turn-active',
          started_at: '2026-12-01T19:00:01Z',
          events: [
            { kind: 'activity', title: 'Starting agent', status: 'running' },
            { kind: 'text', reply: 'Inspecting workspace...' },
          ],
        }),
      ),
    );

    const h = mountHarness('cas-active-1');
    await flushMicrotasks();

    expect(h.state.sending()).toBe(true);
    const texts = h.state.events().map((ev) => `${ev.kind}:${ev.label ?? ''}:${ev.body}`);
    expect(texts.some((entry) => entry.includes('Check status'))).toBe(true);
    expect(texts.some((entry) => entry.includes('Starting agent'))).toBe(true);
    expect(texts.some((entry) => entry.includes('Inspecting workspace...'))).toBe(true);
  });

  it('resets sending and appends inline error event when sendMessage fails', async () => {
    activeSpies.push(
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() =>
        okAsync({ active: false, last_index: -1, turn_id: '', started_at: '', events: [] }),
      ),
      spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
        errAsync(new Error('cursor exited without producing a response')),
      ),
    );

    const h = mountHarness('cas-err-1');
    await flushMicrotasks();

    await h.stream.sendMessage('hello agent');
    await flushMicrotasks();

    expect(h.state.sending()).toBe(false);
    const last = h.state.events()[h.state.events().length - 1];
    expect(last?.kind).toBe('error');
    expect(last?.body).toContain('without producing a response');
  });
});

// Turn ids are start times in RFC3339Nano, as the backend emits them.
const T0 = '2026-12-02T10:00:00Z';
const T1 = '2026-12-02T10:01:00.5Z';
const T2 = '2026-12-02T10:02:00.25Z';

type LiveHandler = (payload: { data?: unknown }) => void;

const text = (reply: string) => ({ kind: 'text', reply });

function inactiveTurn(turnId: string) {
  return okAsync({ active: false, last_index: -1, turn_id: turnId, started_at: '', events: [] });
}

// Captures the Wails handlers an open chat subscribes to. snapshot is read each time history is loaded.
function liveHarness(sessionId: string, snapshot: () => unknown) {
  const handlers = new Map<string, LiveHandler>();
  activeSpies.push(
    spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
      handlers.set(name, cb as LiveHandler);
      return () => undefined;
    }) as unknown as { mockRestore: () => void },
    spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
    spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
    spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => snapshot() as never),
  );
  const h = mountHarness(sessionId);
  const patch = (turnId: string, index: number, reply: string): void => {
    handlers.get(CANVAS_EVENT_CHAT_PATCH)?.({
      data: { session_id: sessionId, turn_id: turnId, index, event: text(reply) },
    });
  };
  const raw = (turnId: string, index: number, event: unknown): void => {
    handlers.get(CANVAS_EVENT_CHAT_PATCH)?.({
      data: { session_id: sessionId, turn_id: turnId, index, event },
    });
  };
  const done = (turnId: string): void => {
    handlers.get(CANVAS_EVENT_CHAT_DONE)?.({
      data: { session_id: sessionId, turn_id: turnId, replies: [] },
    });
  };
  const fail = (turnId: string, error: string, rejected: boolean): void => {
    handlers.get(CANVAS_EVENT_CHAT_ERROR)?.({
      data: { session_id: sessionId, turn_id: turnId, error, rejected },
    });
  };
  const resync = (): void => {
    handlers.get('env:resync')?.({ data: undefined });
  };
  const bodies = (): string =>
    h.state
      .events()
      .map((ev) => ev.body ?? '')
      .join('\n');
  return { h, patch, raw, done, fail, resync, bodies };
}

function countOf(haystack: string, word: string): number {
  return haystack.split(word).length - 1;
}

describe('useChatStream turn identity for an adopted session', () => {
  it('a stale index-0 patch of the snapshot turn, delivered after history loads, is not shown twice', async () => {
    const { promise: pending, resolve: resolveSnapshot } = Promise.withResolvers<unknown>();
    const live = liveHarness('cas-stale-snapshot', () => pending);
    // The turn T2 is active when history is read, so its patches 0..1 are already in the snapshot.
    live.patch(T2, 0, 'two-a ');
    live.patch(T2, 1, 'two-b ');
    live.patch(T2, 2, 'two-c ');
    resolveSnapshot(
      okAsync({
        active: true,
        last_index: 1,
        turn_id: T2,
        started_at: T2,
        events: [
          { kind: 'activity', title: 'Starting agent', status: 'running' },
          { kind: 'text', reply: 'two-a two-b ' },
        ],
      }),
    );
    await flushMicrotasks();
    await flushMicrotasks();

    const joined = live.bodies();
    expect(countOf(joined, 'two-a')).toBe(1);
    expect(countOf(joined, 'two-b')).toBe(1);
    expect(countOf(joined, 'two-c')).toBe(1);
  });

  it('a resync after a missed done shows the next turn in full', async () => {
    const current = { turn: T0 };
    const live = liveHarness('cas-resync-turn', () => inactiveTurn(current.turn));
    await flushMicrotasks();
    live.patch(T1, 0, 'old-a ');
    live.patch(T1, 40, 'old-b ');
    // The done for T1 was lost while disconnected; the window reconnects and resyncs.
    current.turn = T1;
    live.resync();
    await flushMicrotasks();

    live.patch(T2, 0, 'next-a ');
    live.patch(T2, 1, 'next-b ');
    live.done(T2);
    await flushMicrotasks();

    expect(countOf(live.bodies(), 'next-a')).toBe(1);
    expect(countOf(live.bodies(), 'next-b')).toBe(1);
  });

  it('a new turn that starts before the previous done arrives is shown once, and a late done does not reset it', async () => {
    const live = liveHarness('cas-out-of-order', () => inactiveTurn(T0));
    await flushMicrotasks();
    live.patch(T1, 0, 'one-a ');
    live.patch(T1, 1, 'one-b ');
    live.patch(T2, 0, 'two-a ');
    live.patch(T2, 1, 'two-b ');
    live.patch(T2, 2, 'two-c ');
    live.patch(T2, 3, 'two-d ');
    live.done(T1);
    live.patch(T2, 4, 'two-e ');
    live.done(T2);
    await flushMicrotasks();

    const joined = live.bodies();
    for (const word of ['two-a', 'two-b', 'two-c', 'two-d', 'two-e', 'one-a', 'one-b']) {
      expect(countOf(joined, word)).toBe(1);
    }
  });

  it('in-order turns are each shown once', async () => {
    const live = liveHarness('cas-in-order', () => inactiveTurn(T0));
    await flushMicrotasks();
    live.patch(T1, 0, 'one-a ');
    live.patch(T1, 1, 'one-b ');
    live.done(T1);
    live.patch(T2, 0, 'two-a ');
    live.patch(T2, 1, 'two-b ');
    live.done(T2);
    await flushMicrotasks();

    for (const word of ['one-a', 'one-b', 'two-a', 'two-b']) {
      expect(countOf(live.bodies(), word)).toBe(1);
    }
  });

  it('a patch of a turn that already finished is ignored', async () => {
    const live = liveHarness('cas-finished', () => inactiveTurn(T0));
    await flushMicrotasks();
    live.patch(T1, 0, 'one-a ');
    live.done(T1);
    live.patch(T1, 2, 'late-x ');
    await flushMicrotasks();

    expect(live.bodies()).not.toContain('late-x');
  });
});

describe('useChatStream errors and the running turn', () => {
  it('a rejected send with no turn id does not end the running turn', async () => {
    const live = liveHarness('cas-rejected-send', () => inactiveTurn(T0));
    await flushMicrotasks();
    live.patch(T1, 0, 'one-a ');
    live.patch(T1, 1, 'one-b ');
    live.fail('', 'a send is already running', true);
    live.patch(T1, 2, 'one-c ');
    await flushMicrotasks();

    expect(countOf(live.bodies(), 'one-c')).toBe(1);
  });

  it('a mid-turn error that names the turn ends that turn', async () => {
    const live = liveHarness('cas-mid-error', () => inactiveTurn(T0));
    await flushMicrotasks();
    live.patch(T1, 0, 'one-a ');
    live.fail(T1, 'boom', false);
    live.patch(T1, 1, 'late-x ');
    await flushMicrotasks();

    expect(live.bodies()).not.toContain('late-x');
  });

  it('a send that fails after its turn began ends that turn and clears sending', async () => {
    const live = liveHarness('cas-turn-error', () => inactiveTurn(T0));
    await flushMicrotasks();
    live.h.state.setSendingForSession('cas-turn-error', true);
    live.patch(T1, 0, 'one-a ');
    expect(live.h.state.sending()).toBe(true);

    // The originating window gets the error with the turn id and rejected false (R32).
    live.fail(T1, 'could not save the reply', false);
    live.patch(T1, 1, 'late-x ');
    await flushMicrotasks();

    expect(live.h.state.sending()).toBe(false);
    expect(live.bodies()).not.toContain('late-x');
  });

  it('re-enters working state when a live work patch arrives while idle', async () => {
    const live = liveHarness('cas-resume-working', () => inactiveTurn(T0));
    await flushMicrotasks();
    expect(live.h.state.sending()).toBe(false);

    live.raw(T1, 0, {
      kind: 'tool_start',
      tool: 'shell',
      title: 'Running bun test',
      status: 'running',
    });
    await flushMicrotasks();
    expect(live.h.state.sending()).toBe(true);
  });
});

describe('useChatStream a send that loses the turn to the drain', () => {
  it('queues instead when the backend reports an active turn', async () => {
    const busy = 'fabrik: session already has an active turn: session "cas-busy-gap"';
    activeSpies.push(
      spyOn(api, 'canvasChatSendStream').mockImplementation(() => errAsync(new Error(busy))),
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const queued: string[] = [];
    const h = mountHarness('cas-busy-gap', {
      onQueueWhileSending: async (queuedText) => {
        queued.push(queuedText);
        return true;
      },
    });
    await flushMicrotasks();

    // The drain of the previous turn started a queued item between the user pressing Enter and the send reaching the
    // backend, so the direct send is refused. The text belongs in the queue, not in an error toast.
    await h.stream.sendMessage('typed in the gap');
    await flushMicrotasks();

    expect(queued).toEqual(['typed in the gap']);
    expect(h.state.events().some((ev) => ev.role === 'user')).toBe(false);
    expect(h.state.events().some((ev) => ev.kind === 'error')).toBe(false);
  });
});

describe('useChatStream send while a turn is running', () => {
  it('queues the draft and pending attachments instead of sending, then clears them', async () => {
    const sendSpy = spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
      errAsync(new Error('must not send')),
    );
    activeSpies.push(
      sendSpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const queued: { text: string; attachments: readonly ChatAttachment[] }[] = [];
    const attachment: ChatAttachment = {
      id: 'att-1',
      name: 'notes.txt',
      mime_type: 'text/plain',
      size: 12,
      kind: 'pasted',
      text_content: 'note body',
    };
    const h = mountHarness('cas-queue-1', {
      onQueueWhileSending: async (queuedText, queuedAttachments) => {
        queued.push({ text: queuedText, attachments: queuedAttachments });
        return true;
      },
    });
    await flushMicrotasks();

    h.state.setSendingForSession('cas-queue-1', true);
    h.state.setDraft('  next message  ');
    h.state.setAttachments([attachment]);
    await h.stream.sendMessage();

    expect(queued.map((entry) => entry.text)).toEqual(['next message']);
    expect(queued[0]?.attachments.map((entry) => entry.id)).toEqual(['att-1']);
    expect(h.state.draft()).toBe('');
    expect(h.state.attachments()).toEqual([]);
    expect(sendSpy).not.toHaveBeenCalled();
  });

  it('does not wipe text typed while queueing', async () => {
    activeSpies.push(
      spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
        errAsync(new Error('must not send')),
      ),
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const { promise, resolve } = Promise.withResolvers<boolean>();
    const queued: string[] = [];
    const h = mountHarness('cas-queue-late-text', {
      onQueueWhileSending: async (queuedText) => {
        queued.push(queuedText);
        return promise;
      },
    });
    await flushMicrotasks();

    h.state.setSendingForSession('cas-queue-late-text', true);
    h.state.setDraft('first message');
    const sending = h.stream.sendMessage();
    // The user keeps typing while the enqueue is still in flight.
    h.state.setDraft('second message');
    resolve(true);
    await sending;
    await flushMicrotasks();

    expect(queued).toEqual(['first message']);
    expect(h.state.draft()).toBe('second message');
  });

  it('ignores a second Enter while an enqueue is pending', async () => {
    activeSpies.push(
      spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
        errAsync(new Error('must not send')),
      ),
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const { promise, resolve } = Promise.withResolvers<boolean>();
    const queued: string[] = [];
    const h = mountHarness('cas-queue-twice', {
      onQueueWhileSending: async (queuedText) => {
        queued.push(queuedText);
        return promise;
      },
    });
    await flushMicrotasks();

    h.state.setSendingForSession('cas-queue-twice', true);
    h.state.setDraft('only once');
    const first = h.stream.sendMessage();
    const second = h.stream.sendMessage();
    resolve(true);
    await Promise.all([first, second]);
    await flushMicrotasks();

    expect(queued).toEqual(['only once']);
  });

  it('keeps the draft and attachments when queueing fails', async () => {
    const sendSpy = spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
      errAsync(new Error('must not send')),
    );
    activeSpies.push(
      sendSpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const queued: { text: string; attachments: readonly ChatAttachment[] }[] = [];
    const attachment: ChatAttachment = {
      id: 'att-2',
      name: 'kept.txt',
      mime_type: 'text/plain',
      size: 12,
      kind: 'pasted',
      text_content: 'kept body',
    };
    const h = mountHarness('cas-queue-fail', {
      onQueueWhileSending: async (queuedText, queuedAttachments) => {
        queued.push({ text: queuedText, attachments: queuedAttachments });
        return false;
      },
    });
    await flushMicrotasks();

    h.state.setSendingForSession('cas-queue-fail', true);
    h.state.setDraft('  keeps me  ');
    h.state.setAttachments([attachment]);
    await h.stream.sendMessage();

    expect(queued.map((entry) => entry.text)).toEqual(['keeps me']);
    expect(queued[0]?.attachments.map((entry) => entry.id)).toEqual(['att-2']);
    expect(h.state.draft()).toBe('  keeps me  ');
    expect(h.state.attachments().map((entry) => entry.id)).toEqual(['att-2']);
    expect(sendSpy).not.toHaveBeenCalled();
  });

  it('does not reload history for a session that is not selected', async () => {
    const historySpy = spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([]));
    activeSpies.push(
      historySpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const h = mountHarness('cas-selected');
    await flushMicrotasks();
    historySpy.mockClear();

    h.state.setLoadError('boom');
    await h.stream.loadHistory('cas-other');
    await flushMicrotasks();

    expect(h.state.loadError()).toBe('boom');
    expect(historySpy).not.toHaveBeenCalled();
  });

  it('keeps the draft and sends nothing when no queue callback is wired', async () => {
    const sendSpy = spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
      errAsync(new Error('must not send')),
    );
    activeSpies.push(
      sendSpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const h = mountHarness('cas-queue-2');
    await flushMicrotasks();

    h.state.setSendingForSession('cas-queue-2', true);
    h.state.setDraft('still here');
    await h.stream.sendMessage();

    expect(h.state.draft()).toBe('still here');
    expect(sendSpy).not.toHaveBeenCalled();
  });

  it('steers the draft instead of queueing when followUpMode is steer', async () => {
    const sendSpy = spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
      errAsync(new Error('must not send')),
    );
    activeSpies.push(
      sendSpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const queued: string[] = [];
    const steered: string[] = [];
    const h = mountHarness('cas-steer-1', {
      onQueueWhileSending: async (queuedText) => {
        queued.push(queuedText);
        return true;
      },
      onSteerWhileSending: async (steeredText) => {
        steered.push(steeredText);
        return true;
      },
    });
    await flushMicrotasks();

    h.state.setSendingForSession('cas-steer-1', true);
    h.state.setDraft('  steer this  ');
    await h.stream.sendMessage(undefined, undefined, false, 'steer');

    expect(steered).toEqual(['steer this']);
    expect(queued).toEqual([]);
    expect(h.state.draft()).toBe('');
    expect(sendSpy).not.toHaveBeenCalled();
  });
});

function mountNewChatHarness() {
  const [sessionId, setSessionId] = createSignal<string | null>(null);
  let stateRef!: ReturnType<typeof useChatCenterState>;
  let streamRef!: ReturnType<typeof useChatStream>;

  function Harness(): null {
    const state = useChatCenterState({
      sessionId,
      sessionTitle: () => null,
      onDelete: () => undefined,
      onAutoTitle: () => undefined,
      onStreamingChange: () => undefined,
    });
    const stream = useChatStream({
      state,
      boardId: () => 'cb-1',
      repoPath: () => 'C:\\Arbeit\\fabrik',
      thoughtId: () => undefined,
      sessionId,
      sessionTitle: () => null,
      scopeThoughtIds: () => undefined,
      initialAgent: () => 'general',
      onSessionCreated: (_boardId, session) => setSessionId(session.id),
      onAutoTitle: () => undefined,
      onBoardMutated: () => undefined,
      onEventsSnapshot: () => undefined,
      onThinkingChange: async () => undefined,
      onAgentChange: async () => undefined,
    });
    stateRef = state;
    streamRef = stream;
    return null;
  }

  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <Harness />
      </AppProvider>
    ),
    host,
  );
  activeDisposers.push(() => {
    dispose();
    host.remove();
  });
  return {
    get state() {
      return stateRef;
    },
    get stream() {
      return streamRef;
    },
    sessionId,
  };
}

describe('useChatStream attachments in a new chat', () => {
  it('first send with image and file keeps the bubble after history reload', async () => {
    const imageAtt: ChatAttachment = {
      id: 'att-img-1',
      name: 'shot.png',
      mime_type: 'image/png',
      size: 204800,
      kind: 'image',
      data_base64: 'iVBORw0KGgoAAAANSUhEUg==',
    };
    const fileAtt: ChatAttachment = {
      id: 'att-file-1',
      name: 'notes.txt',
      mime_type: 'text/plain',
      size: 12,
      kind: 'file',
      text_content: 'hello',
    };
    // The persisted copy compacts the image (no inline data, as before thumbnails).
    const persistedAttachments = JSON.stringify([
      { id: 'att-img-1', name: 'shot.png', mime_type: 'image/png', size: 204800, kind: 'image' },
      {
        id: 'att-file-1',
        name: 'notes.txt',
        mime_type: 'text/plain',
        size: 12,
        kind: 'file',
        text_content: '',
      },
    ]);
    activeSpies.push(
      spyOn(api, 'canvasChatStartWithOptions').mockImplementation(() =>
        okAsync({ id: 'cas-new-attach-1' } as never),
      ),
      spyOn(api, 'canvasChatSendStreamWithAttachments').mockImplementation(() =>
        okAsync({ session: { id: 'cas-new-attach-1' }, events: [] } as never),
      ),
      spyOn(api, 'canvasChatHistory').mockImplementation(() =>
        okAsync([
          {
            id: 'm-user-1',
            session_id: 'cas-new-attach-1',
            role: 'user',
            body: 'look at this',
            activity_json: '[]',
            patch_json: '',
            attachments_json: persistedAttachments,
            created_at: '2026-12-02T10:00:00Z',
          },
        ] as never),
      ),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
    );

    const h = mountNewChatHarness();
    await flushMicrotasks();
    h.state.setModels([{ id: 'fake-default', label: 'Fake' }]);
    h.state.setModel('fake-default');
    h.state.setDraft('look at this');
    h.state.setAttachments([imageAtt, fileAtt]);

    await h.stream.sendMessage();
    await flushMicrotasks();

    expect(h.sessionId()).toBe('cas-new-attach-1');
    const userEvents = h.state.events().filter((ev) => ev.role === 'user');
    expect(userEvents.length).toBeGreaterThan(0);
    const withAttachments = userEvents.filter((ev) => (ev.attachments?.length ?? 0) > 0);
    expect(withAttachments.length).toBeGreaterThan(0);
    const names = withAttachments.flatMap((ev) => (ev.attachments ?? []).map((att) => att.name));
    expect(names).toContain('shot.png');
    expect(names).toContain('notes.txt');
  });

  it('loads history exactly once on mount (no reload loop from reading events)', async () => {
    const historySpy = spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([]));
    activeSpies.push(
      historySpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    mountHarness('cas-once');
    await flushMicrotasks();
    await flushMicrotasks();

    expect(historySpy).toHaveBeenCalledTimes(1);
  });

  it('a stale history load keeps the optimistic bubble with attachments', async () => {
    const historySpy = spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([]));
    activeSpies.push(
      historySpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const h = mountHarness('cas-stale-attach');
    await flushMicrotasks();
    historySpy.mockClear();

    // Simulate the optimistic bubble added by sendMessage before the backend write.
    h.state.setEvents([
      {
        id: `user-${Date.now()}`,
        kind: 'text',
        label: 'You',
        body: 'stale check',
        role: 'user',
        timestamp: new Date().toISOString(),
        attachments: [
          {
            id: 'att-stale-1',
            name: 'shot.png',
            mime_type: 'image/png',
            size: 99,
            kind: 'image',
          },
        ],
      },
    ]);
    await h.stream.loadHistory('cas-stale-attach');
    await flushMicrotasks();

    expect(historySpy).toHaveBeenCalledTimes(1);
    const kept = h.state.events().filter((ev) => ev.role === 'user');
    expect(kept.length).toBe(1);
    expect(kept[0]?.attachments?.length).toBe(1);
    expect(kept[0]?.attachments?.[0]?.name).toBe('shot.png');
  });

  it('skips a background history load while a send is in flight', async () => {
    const historySpy = spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([]));
    activeSpies.push(
      historySpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const h = mountHarness('cas-inflight-1');
    await flushMicrotasks();
    historySpy.mockClear();

    h.state.flags.inFlightSendSessionId = 'cas-inflight-1';
    h.state.setEvents([
      {
        id: 'user-999',
        kind: 'text',
        label: 'You',
        body: 'optimistic',
        role: 'user',
        timestamp: new Date().toISOString(),
      },
    ]);
    await h.stream.loadHistory('cas-inflight-1');
    await flushMicrotasks();

    expect(historySpy).not.toHaveBeenCalled();
    expect(h.state.events().some((ev) => ev.id === 'user-999')).toBe(true);

    // The send's own final load is forced and must go through.
    await h.stream.loadHistory('cas-inflight-1', { force: true });
    expect(historySpy).toHaveBeenCalledTimes(1);
    h.state.flags.inFlightSendSessionId = null;
  });

  it('clears the in-flight flag after a rejected send so later loads are not blocked', async () => {
    const historySpy = spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([]));
    activeSpies.push(
      historySpy,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
      spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
        errAsync(new Error('backend exploded')),
      ),
    );
    const h = mountHarness('cas-flag-clear');
    await flushMicrotasks();

    await h.stream.sendMessage('hello');
    await flushMicrotasks();
    expect(h.state.flags.inFlightSendSessionId).toBeNull();

    historySpy.mockClear();
    await h.stream.loadHistory('cas-flag-clear');
    expect(historySpy).toHaveBeenCalledTimes(1);
  });
});

describe('useChatStream board mutations refresh graph listeners', () => {
  it('dispatches fabrik:graph-changed for a board_dirty live patch even without onBoardMutated', async () => {
    const live = liveHarness('cas-graph-dirty', () => inactiveTurn(T0));
    await flushMicrotasks();
    let changed = 0;
    const onGraph = (): void => {
      changed += 1;
    };
    window.addEventListener('fabrik:graph-changed', onGraph);
    try {
      live.raw(T1, 0, { kind: 'board_dirty', board_dirty: true });
      await flushMicrotasks();
      expect(changed).toBe(1);
    } finally {
      window.removeEventListener('fabrik:graph-changed', onGraph);
    }
  });

  it('dispatches fabrik:graph-changed for a patch carrying an op', async () => {
    const live = liveHarness('cas-graph-op', () => inactiveTurn(T0));
    await flushMicrotasks();
    let changed = 0;
    const onGraph = (): void => {
      changed += 1;
    };
    window.addEventListener('fabrik:graph-changed', onGraph);
    try {
      live.raw(T1, 0, { kind: 'patch', op: 'create', payload: { kind: 'note' } });
      await flushMicrotasks();
      expect(changed).toBe(1);
    } finally {
      window.removeEventListener('fabrik:graph-changed', onGraph);
    }
  });
});

describe('useChatStream tangent forks real history', () => {
  it('forks from the latest persisted message instead of starting a new card session', async () => {
    const history = spyOn(api, 'canvasChatHistory').mockImplementation(() =>
      okAsync([
        {
          id: 'm-last',
          session_id: 'cas-tangent',
          role: 'user',
          body: 'the api question',
          activity_json: '[]',
          patch_json: '',
          attachments_json: '[]',
          created_at: '2026-12-02T10:00:00Z',
        },
      ] as never),
    );
    const fork = spyOn(api, 'canvasChatFork').mockImplementation(() =>
      okAsync({ id: 'cas-fork' } as never),
    );
    const start = spyOn(api, 'canvasChatStartWithOptions').mockImplementation(() => {
      throw new Error('a tangent must not start a brand-new session');
    });
    const thought = spyOn(api, 'canvasCreateThought').mockImplementation(() => {
      throw new Error('a tangent must not create a card');
    });
    activeSpies.push(
      history,
      fork,
      start,
      thought,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const h = mountHarness('cas-tangent');
    await flushMicrotasks();

    await h.stream.handleSpinDiscuss('dig into the api');
    await flushMicrotasks();

    expect(fork.mock.calls).toEqual([['cas-tangent', 'm-last']]);
    expect(start).not.toHaveBeenCalled();
    expect(thought).not.toHaveBeenCalled();
    expect(h.state.draft()).toBe('dig into the api');
  });
});

describe('useChatStream file mentions stay read-only', () => {
  it('sends an @file mention without mutating the linked card', async () => {
    const send = spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
      okAsync({ session: { id: 'cas-mention' }, events: [] } as never),
    );
    const updateThought = spyOn(api, 'canvasUpdateThought').mockImplementation(() => {
      throw new Error('a file mention must not mutate a card');
    });
    activeSpies.push(
      send,
      updateThought,
      spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn(T0) as never),
    );
    const h = mountHarness('cas-mention');
    await flushMicrotasks();

    h.state.setDraft('look at @src/app.ts');
    await h.stream.sendMessage();
    await flushMicrotasks();

    expect(updateThought).not.toHaveBeenCalled();
    expect(send.mock.calls).toEqual([['cas-mention', 'look at @src/app.ts']]);
  });
});

describe('useChatStream live html renders', () => {
  it('adds a page to the active turn the moment its html_render event arrives', async () => {
    const live = liveHarness('cas-live-render', () => inactiveTurn(T0));
    await flushMicrotasks();
    live.raw(T1, 0, {
      kind: 'tool_start',
      tool: 'fabrik_chat_render_html',
      title: 'Issue status mix',
      status: 'running',
    });
    live.raw(T1, 1, {
      kind: 'html_render',
      html_render: { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280 },
    });
    await flushMicrotasks();

    const part = live.h.state.events().find((ev) => ev.kind === 'html_render');
    expect(part?.htmlRender).toEqual({
      id: 'hr_0123456789ab',
      title: 'Issue status mix',
      height: 280,
    });
  });
});

describe('useChatStream history load races and failed-load live patches', () => {
  it('replays live patches received while a failing history load is in flight', async () => {
    const pending = Promise.withResolvers<unknown>();
    const session = 'cas-failed-history-live';
    const live = liveSessionWith(
      session,
      () => pending.promise,
      () => inactiveTurn(T0),
    );
    await flushMicrotasks();

    live.patch(T1, 0, 'live-during-failed-history ');
    pending.resolve(errAsync(new Error('history unavailable')));
    await flushMicrotasks();
    await flushMicrotasks();

    expect(live.h.state.loadError()).toContain('history unavailable');
    expect(live.bodies()).toContain('live-during-failed-history');
  });

  it('replays live patches received while a failing active-turn probe settles', async () => {
    const pending = Promise.withResolvers<unknown>();
    const session = 'cas-failed-turn-live';
    const live = liveSessionWith(
      session,
      () => okAsync([]),
      () => pending.promise,
    );
    await flushMicrotasks();

    live.patch(T1, 0, 'live-during-failed-turn ');
    pending.resolve(errAsync(new Error('turn probe failed')));
    await flushMicrotasks();
    await flushMicrotasks();

    expect(live.bodies()).toContain('live-during-failed-turn');
  });

  it('a stale overlapping load does not overwrite the newer load or drop its buffered live patches', async () => {
    const first = Promise.withResolvers<unknown>();
    const second = Promise.withResolvers<unknown>();
    let calls = 0;
    const session = 'cas-overlapping-history';
    const live = liveSessionWith(
      session,
      () => {
        calls += 1;
        return calls === 1 ? first.promise : second.promise;
      },
      () => inactiveTurn(T0),
    );
    await flushMicrotasks();

    queryClient.removeQueries({ queryKey: fabrikKeys.canvas.chatHistory(session, 150) });
    const secondLoad = live.h.stream.loadHistory(session, { force: true });
    await flushMicrotasks();
    expect(calls).toBe(2);

    live.patch(T1, 0, 'live-overlap ');
    // The superseded first load resolves last with stale history; it must be ignored.
    first.resolve(
      okAsync([
        {
          id: 'm-old',
          session_id: session,
          role: 'user',
          body: 'stale-history',
          activity_json: '[]',
          patch_json: '',
          attachments_json: '[]',
          created_at: '2026-12-02T10:00:00Z',
        },
      ]),
    );
    await flushMicrotasks();
    expect(live.bodies()).not.toContain('stale-history');

    second.resolve(okAsync([]));
    await secondLoad;
    await flushMicrotasks();
    expect(live.bodies()).toContain('live-overlap');
  });
});
