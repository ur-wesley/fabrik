import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { errAsync, ok, okAsync, ResultAsync } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../context/app-context';
import { Events } from '@wailsio/runtime';
import { api } from '../../lib/api';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import type { CanvasACPSession } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ChatAttachment } from '../../lib/chat-attachments';
import { CANVAS_EVENT_CHAT_HISTORY_CHANGED } from '../../types/canvas';
import { useChatCenterState } from './use-chat-center-state';
import { useChatStream } from './use-chat-stream';

const activeSpies: { mockRestore: () => void }[] = [];
const activeDisposers: (() => void)[] = [];

afterEach(async () => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
  await queryClient.cancelQueries({ queryKey: fabrikKeys.canvas.all });
  queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
});

function mountHarness(
  initialSessionId: string | null,
  overrides: {
    readonly boardId?: () => string | null;
    readonly repoPath?: () => string | null | undefined;
  } = {},
) {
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
      boardId: overrides.boardId ?? (() => 'cb-1'),
      repoPath: overrides.repoPath ?? (() => 'C:\\Arbeit\\fabrik'),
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

function persistedUser(id: string, body: string) {
  return {
    id,
    session_id: 'cas-rewind-1',
    role: 'user',
    body,
    activity_json: '[]',
    patch_json: '',
    attachments_json: '[]',
    created_at: '2026-12-01T19:00:00Z',
  };
}

function inactiveTurn() {
  return okAsync({ active: false, last_index: -1, turn_id: '', started_at: '', events: [] });
}

type InactiveTurnResult = Awaited<ReturnType<typeof inactiveTurn>>;

function makeSession(): CanvasACPSession {
  const now = '2026-12-01T19:00:00Z';
  return {
    id: 'cas-rewind-1',
    board_id: 'cb-1',
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    archived_at: '',
    title: 'Test Chat',
    tokens_in: 0,
    tokens_out: 0,
    reasoning_tokens: 0,
    cache_read_tokens: 0,
    cache_write_tokens: 0,
    cost_usd: 0,
    last_context_tokens: 0,
    last_input_tokens: 0,
    last_output_tokens: 0,
    last_reasoning_tokens: 0,
    last_cache_read_tokens: 0,
    last_cache_write_tokens: 0,
    tools_config_json: '{}',
    created_at: now,
    last_message_at: now,
    message_count: 0,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    auto_continue_count: 0,
  };
}

function spyReads(historyImpl: () => ReturnType<typeof api.canvasChatHistory>): void {
  activeSpies.push(
    spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
    spyOn(api, 'canvasChatHistory').mockImplementation(historyImpl),
    spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn()),
  );
}

describe('useChatStream rewind reloads', () => {
  it('drops stale optimistic user events when reloading with discardOptimistic', async () => {
    spyReads(() => okAsync([]));
    const h = mountHarness('cas-rewind-1');
    await flushMicrotasks();

    // A rewound turn's optimistic bubble that the truncated history no longer contains.
    h.state.setEvents([
      {
        id: `user-${Date.now()}`,
        kind: 'text',
        label: 'You',
        body: 'stale optimistic',
        role: 'user',
        timestamp: '2026-12-01T19:00:00Z',
      },
    ]);
    h.state.setPendingQuestions([
      {
        id: 'q-1',
        session_id: 'cas-rewind-1',
        title: 'Keep going?',
        fields: [],
      },
    ]);
    h.state.setLiveFocus('t-1');

    await h.stream.loadHistory('cas-rewind-1', { force: true, discardOptimistic: true });
    await flushMicrotasks();

    expect(h.state.events()).toEqual([]);
    expect(h.state.events().some((event) => event.id.startsWith('user-'))).toBe(false);
    expect(h.state.pendingQuestions()).toEqual([]);
    expect(h.state.pendingPermissions()).toEqual([]);
    expect(h.state.liveFocus()).toBeNull();
    expect(h.state.liveUsage()).toBeNull();
    expect(h.state.loadError()).toBeNull();
  });

  it('an in-flight history load never clobbers a newer sendMessage', async () => {
    // History answers immediately per call; the turn read is a direct api call
    // (no query dedup), so gating it parks only the stale load.
    let releaseStaleTurn!: (value: InactiveTurnResult) => void;
    const staleTurn = new Promise<InactiveTurnResult>((resolve) => {
      releaseStaleTurn = resolve;
    });
    let historyCalls = 0;
    let turnCalls = 0;
    activeSpies.push(
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatHistory').mockImplementation(() => {
        historyCalls += 1;
        if (historyCalls === 1) {
          return okAsync([persistedUser('m-stale', 'stale ghost')]);
        }
        return okAsync([persistedUser('m-new', 'persisted hello')]);
      }),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => {
        turnCalls += 1;
        if (turnCalls === 1) {
          return new ResultAsync(staleTurn);
        }
        return inactiveTurn();
      }),
      spyOn(api, 'canvasChatSendStream').mockImplementation(() =>
        okAsync({ events: [], replies: null, session: makeSession() }),
      ),
    );
    const h = mountHarness('cas-rewind-1');
    await flushMicrotasks();
    // The mount's own load consumed call 1 of each; the stale load is next.
    historyCalls = 0;
    turnCalls = 0;
    const setEvents = spyOn(h.state, 'setEvents');
    activeSpies.push(setEvents);
    setEvents.mockClear();

    // An older loadHistory starts and parks on its turn read.
    const stale = h.stream.loadHistory('cas-rewind-1');
    await flushMicrotasks();
    // A newer sendMessage starts its turn after the stale load did.
    h.state.setDraft('hello agent');
    await h.stream.sendMessage();
    await flushMicrotasks();
    // The stale turn read finally answers: the older load must bail.
    releaseStaleTurn(
      ok({ active: false, last_index: -1, turn_id: '', started_at: '', events: [] }),
    );
    await stale;
    await flushMicrotasks();

    // One write for the optimistic bubble, one for the send's own reload. The
    // stale load must not write a third time over the newer turn.
    expect(setEvents.mock.calls.length).toBe(2);
    const bodies = h.state.events().map((event) => event.body);
    expect(bodies).toContain('hello agent');
    expect(bodies).toContain('persisted hello');
    expect(bodies).not.toContain('stale ghost');
    expect(h.state.sending()).toBe(false);
  });

  it('reloads with discard when another window reports a history change', async () => {
    const handlers = new Map<string, (payload: { data?: unknown }) => void>();
    activeSpies.push(
      spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
        handlers.set(name, cb as (payload: { data?: unknown }) => void);
        return () => undefined;
      }) as unknown as { mockRestore: () => void },
    );
    const history = spyOn(api, 'canvasChatHistory').mockImplementation(() =>
      okAsync([persistedUser('m-1', 'persisted hello')]),
    );
    activeSpies.push(
      history,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(() => inactiveTurn()),
    );
    const h = mountHarness('cas-rewind-1');
    await flushMicrotasks();
    const baseline = history.mock.calls.length;
    h.state.setEvents([
      {
        id: 'user-stale',
        kind: 'text',
        label: 'You',
        body: 'stale optimistic',
        role: 'user',
        timestamp: '2026-12-01T19:00:00Z',
      },
    ]);

    handlers.get(CANVAS_EVENT_CHAT_HISTORY_CHANGED)?.({ data: { session_id: 'cas-rewind-1' } });
    await flushMicrotasks();

    expect(history.mock.calls.length).toBeGreaterThan(baseline);
    const bodies = h.state.events().map((event) => event.body);
    expect(bodies).toContain('persisted hello');
    expect(h.state.events().some((event) => event.id === 'user-stale')).toBe(false);

    // Events for other sessions and for an in-flight local send are ignored.
    const afterMatch = history.mock.calls.length;
    handlers.get(CANVAS_EVENT_CHAT_HISTORY_CHANGED)?.({ data: { session_id: 'cas-other' } });
    await flushMicrotasks();
    expect(history.mock.calls.length).toBe(afterMatch);
    h.state.flags.inFlightSendSessionId = 'cas-rewind-1';
    handlers.get(CANVAS_EVENT_CHAT_HISTORY_CHANGED)?.({ data: { session_id: 'cas-rewind-1' } });
    await flushMicrotasks();
    expect(history.mock.calls.length).toBe(afterMatch);
    h.state.flags.inFlightSendSessionId = null;
  });

  it('keeps a rewound draft through a pane re-render and clears it on a real board switch', async () => {
    spyReads(() => okAsync([]));
    const [row, setRow] = createSignal({ id: 'row-1' });
    const [board, setBoard] = createSignal<string | null>('cb-1');
    const h = mountHarness('cas-rewind-1', {
      // Mirrors the pane wiring: the board getter reads the selected thread row, which a thread
      // list reload replaces with an equal copy while the board id stays the same.
      boardId: () => {
        void row();
        return board();
      },
    });
    await flushMicrotasks();
    const attachment: ChatAttachment = {
      id: 'a.txt',
      name: 'a.txt',
      mime_type: 'text/plain',
      size: 3,
      kind: 'file',
    };

    // A rewind refilled the composer from the rolled back turn.
    h.state.setDraft('earlier prompt');
    h.state.setAttachments([attachment]);

    // The thread list refresh re-notifies the board getter with the same board id.
    setRow({ id: 'row-2' });
    await flushMicrotasks();
    expect(h.state.draft()).toBe('earlier prompt');
    expect(h.state.attachments().map((item) => item.name)).toEqual(['a.txt']);

    // A real board switch still drops the composer with the thread it belonged to.
    setBoard('cb-2');
    await flushMicrotasks();
    expect(h.state.draft()).toBe('');
    expect(h.state.attachments()).toEqual([]);
  });
});
