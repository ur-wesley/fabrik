import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { errAsync, ok, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import type { CanvasRewindResult, CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import { invalidateTurnChanges } from '../../components/agent-stream/turn-changes-cache';
import type { ChatAttachment } from '../../lib/chat-attachments';
import type { CanvasACPSession, CanvasChatSend, CanvasModel } from '../../types/canvas';
import { useChatCenterState } from './use-chat-center-state';
import { useChatPaneActions, type UseChatPaneActionsOptions } from './use-chat-pane-actions';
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
  // The ACP catalog reads config, discovery and models through the query cache. Cancel first:
  // a fetch still in flight from this test would otherwise land in the next test's cache.
  await queryClient.cancelQueries({ queryKey: fabrikKeys.canvas.all });
  queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
});

function makeSession(id: string, overrides: Partial<CanvasACPSession> = {}): CanvasACPSession {
  return {
    id,
    board_id: 'cb-1',
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    title: 'Test Chat',
    message_count: 2,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    auto_continue_count: 0,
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
    archived_at: '',
    created_at: '2026-11-24T18:30:00Z',
    last_message_at: '2026-11-24T19:00:00Z',
    ...overrides,
  };
}

const SESSION = makeSession('cas-1');

function rewindResult(body: string, attachmentsJSON = '[]'): CanvasRewindResult {
  return {
    session: SESSION,
    body,
    attachments_json: attachmentsJSON,
    restored_paths: [],
  };
}

function sendOut(): CanvasChatSend {
  return { events: null, replies: null, session: SESSION };
}

interface Deferred<T> {
  readonly resultAsync: ResultAsync<T, Error>;
  readonly resolve: (value: Result<T, Error>) => void;
}

/** An api read the test settles by hand. */
function deferred<T>(): Deferred<T> {
  let resolve!: (value: Result<T, Error>) => void;
  const promise = new Promise<Result<T, Error>>((settle) => {
    resolve = settle;
  });
  return { resultAsync: new ResultAsync(promise), resolve };
}

function turnChangesFixture(available: boolean): CanvasTurnChanges {
  return { available, files: [], diff: '', truncated: false, repo_root: '' };
}

function attachment(name: string): ChatAttachment {
  return { id: name, name, mime_type: 'text/plain', size: 1, kind: 'file' };
}

interface Harness {
  readonly actions: ReturnType<typeof useChatPaneActions>;
  readonly state: ReturnType<typeof useChatCenterState>;
  readonly forked: string[];
  readonly reloaded: string[];
  readonly baseSession: CanvasACPSession;
}

function mountHarness(initialSessionId: string | null): Harness {
  const [sessionId] = createSignal<string | null>(initialSessionId);
  const forked: string[] = [];
  const reloaded: string[] = [];
  let actionsRef!: ReturnType<typeof useChatPaneActions>;
  let stateRef!: ReturnType<typeof useChatCenterState>;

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
    });
    const opts: UseChatPaneActionsOptions = {
      state,
      boardId: () => 'cb-1',
      sessionId,
      sessionTitle: () => 'Test Chat',
      onRename: () => undefined,
      onAutoTitle: () => undefined,
      onBoardMutated: () => undefined,
      sendMessage: stream.sendMessage,
      handleSpinDiscuss: stream.handleSpinDiscuss,
      reloadHistory: (id) => {
        reloaded.push(id);
      },
      onForkSelected: (session) => {
        forked.push(session.id);
      },
    };
    actionsRef = useChatPaneActions(opts);
    stateRef = state;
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
    get actions() {
      return actionsRef;
    },
    get state() {
      return stateRef;
    },
    forked,
    reloaded,
    baseSession: SESSION,
  };
}

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 10));
}

function spyRewind(result: CanvasRewindResult): void {
  activeSpies.push(spyOn(api, 'canvasChatRewind').mockImplementation(() => okAsync(result)));
}

function spyTurnReads(): void {
  activeSpies.push(
    spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
    spyOn(api, 'canvasChatActiveTurn').mockImplementation(() =>
      okAsync({ active: false, last_index: -1, turn_id: '', started_at: '', events: [] }),
    ),
  );
}

describe('useChatPaneActions rewind and fork', () => {
  it('rewinds then sends the edited text, in that order', async () => {
    const order: string[] = [];
    const rewind = spyOn(api, 'canvasChatRewind').mockImplementation(() => {
      order.push('rewind');
      return okAsync(rewindResult('old prompt'));
    });
    const send = spyOn(api, 'canvasChatSendStream').mockImplementation(
      (_id: string, text: string) => {
        order.push(`send:${text}`);
        return okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>;
      },
    );
    activeSpies.push(rewind, send);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleEditMessage('m2', 'new text', true);
    await flushMicrotasks();

    expect(rewind.mock.calls).toEqual([['cas-1', 'm2', true]]);
    expect(send.mock.calls).toEqual([['cas-1', 'new text']]);
    expect(order).toEqual(['rewind', 'send:new text']);
  });

  it('keeps the edited text in the draft when the rewind fails', async () => {
    const rewind = spyOn(api, 'canvasChatRewind').mockImplementation(() =>
      errAsync(new Error('checkpoint is gone')),
    );
    const send = spyOn(api, 'canvasChatSendStream').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(rewind, send, toastError);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleEditMessage('m2', 'new text', true);
    await flushMicrotasks();

    expect(send.mock.calls).toEqual([]);
    expect(h.state.draft()).toBe('new text');
    expect(toastError.mock.calls.length).toBeGreaterThan(0);
  });

  it('sends the edited text with the original message attachments', async () => {
    spyRewind(rewindResult('old prompt', '[{"name":"a.txt","size":3,"kind":"file"}]'));
    const plain = spyOn(api, 'canvasChatSendStream').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    const withAttachments = spyOn(api, 'canvasChatSendStreamWithAttachments').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    activeSpies.push(plain, withAttachments);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleEditMessage('m2', 'new text', true);
    await flushMicrotasks();

    expect(plain.mock.calls).toEqual([]);
    expect(withAttachments.mock.calls.length).toBe(1);
    const call = withAttachments.mock.calls[0];
    expect(call?.[0]).toBe('cas-1');
    expect(call?.[1]).toBe('new text');
    const sent = JSON.parse(String(call?.[2])) as readonly { readonly name: string }[];
    expect(sent.map((entry) => entry.name)).toEqual(['a.txt']);
  });

  it('rewinds into the draft instead of sending', async () => {
    spyRewind(rewindResult('earlier prompt', '[{"name":"a.txt","size":3,"kind":"file"}]'));
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleRewind('m2', true);
    await flushMicrotasks();

    expect(h.state.draft()).toBe('earlier prompt');
    expect(h.state.attachments().map((att) => att.name)).toEqual(['a.txt']);
    expect(h.reloaded).toEqual(['cas-1']);
  });

  it('retries a turn by rewinding to its user message and resending that body', async () => {
    spyRewind(rewindResult('the original prompt'));
    const send = spyOn(api, 'canvasChatSendStream').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    activeSpies.push(send);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleRetry('m2', false, 'the original prompt');
    await flushMicrotasks();

    expect(send.mock.calls).toEqual([['cas-1', 'the original prompt']]);
  });

  it('forks a message and selects the new session', async () => {
    const fork = spyOn(api, 'canvasChatFork').mockImplementation(() =>
      okAsync(makeSession('cas-fork')),
    );
    activeSpies.push(fork);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleFork('m2');
    await flushMicrotasks();

    expect(fork.mock.calls).toEqual([['cas-1', 'm2']]);
    expect(h.forked).toEqual(['cas-fork']);
  });
});

describe('useChatPaneActions provider switch', () => {
  it('switches the provider of an idle session to the model the picker resolves', async () => {
    const models: CanvasModel[] = [{ id: 'claude-sonnet', label: 'Claude Sonnet' }];
    const list = spyOn(api, 'canvasListModels').mockImplementation(() => okAsync(models));
    const setProvider = spyOn(api, 'canvasChatSetProvider').mockImplementation(() =>
      okAsync(makeSession('cas-1', { provider: 'claude', model: 'claude-sonnet' })),
    );
    activeSpies.push(list, setProvider);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleProviderChange('claude');
    await flushMicrotasks();

    expect(h.state.provider()).toBe('claude');
    expect(setProvider.mock.calls).toEqual([['cas-1', 'claude', 'claude-sonnet']]);
  });

  it('keeps the current model when the new provider offers it', async () => {
    const models: CanvasModel[] = [
      { id: 'default-model', label: 'Default' },
      { id: 'shared-model', label: 'Shared' },
    ];
    const list = spyOn(api, 'canvasListModels').mockImplementation(() => okAsync(models));
    const setProvider = spyOn(api, 'canvasChatSetProvider').mockImplementation(() =>
      okAsync(makeSession('cas-1', { provider: 'claude', model: 'shared-model' })),
    );
    activeSpies.push(list, setProvider);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();
    h.state.setModel('shared-model');

    await h.actions.handleProviderChange('claude');
    await flushMicrotasks();

    expect(setProvider.mock.calls).toEqual([['cas-1', 'claude', 'shared-model']]);
  });

  it('restores the previous provider and model when the switch fails', async () => {
    const models: CanvasModel[] = [
      { id: 'prev-model', label: 'Previous' },
      { id: 'claude-sonnet', label: 'Claude Sonnet' },
    ];
    const list = spyOn(api, 'canvasListModels').mockImplementation(() => okAsync(models));
    const setProvider = spyOn(api, 'canvasChatSetProvider').mockImplementation(() =>
      errAsync(new Error('provider unavailable')),
    );
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(list, setProvider, toastError);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();
    h.state.setModel('prev-model');

    await h.actions.handleProviderChange('claude');
    await flushMicrotasks();

    expect(h.state.provider()).toBe('opencode');
    expect(h.state.model()).toBe('prev-model');
    expect(toastError.mock.calls.length).toBeGreaterThan(0);
  });

  it('leaves the session alone while a turn is running', async () => {
    const setProvider = spyOn(api, 'canvasChatSetProvider').mockImplementation(() =>
      okAsync(SESSION),
    );
    activeSpies.push(setProvider);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();
    h.state.setSendingForSession('cas-1', true);

    await h.actions.handleProviderChange('claude');
    await flushMicrotasks();

    expect(setProvider.mock.calls).toEqual([]);
  });

  it('only changes the draft provider when no session exists yet', async () => {
    const setProvider = spyOn(api, 'canvasChatSetProvider').mockImplementation(() =>
      okAsync(SESSION),
    );
    activeSpies.push(setProvider);
    spyTurnReads();
    const h = mountHarness(null);
    await flushMicrotasks();

    await h.actions.handleProviderChange('cursor');
    await flushMicrotasks();

    expect(h.state.provider()).toBe('cursor');
    expect(setProvider.mock.calls).toEqual([]);
  });
});

describe('useChatPaneActions checkpoint probe', () => {
  it('does not rewind when confirm is clicked before the probe settles', async () => {
    invalidateTurnChanges('cas-1', 'm-probe');
    const probe = deferred<CanvasTurnChanges>();
    const turnRead = spyOn(api, 'canvasChatTurnChanges').mockImplementation(
      () => probe.resultAsync,
    );
    const rewind = spyOn(api, 'canvasChatRewind').mockImplementation(() =>
      okAsync(rewindResult('old prompt')),
    );
    activeSpies.push(turnRead, rewind);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    h.actions.beginRewind('m-probe', 'old prompt');
    await flushMicrotasks();
    h.actions.confirm('old prompt', true);
    await flushMicrotasks();

    // The probe is unanswered: confirming now would quietly skip the file restore.
    expect(rewind.mock.calls).toEqual([]);
    expect(h.actions.request()).not.toBeNull();

    probe.resolve(ok(turnChangesFixture(true)));
    await flushMicrotasks();
    h.actions.confirm('old prompt', true);
    await flushMicrotasks();

    expect(rewind.mock.calls).toEqual([['cas-1', 'm-probe', true]]);
  });
});

describe('useChatPaneActions busy state', () => {
  it('treats the thread as busy while a rewind runs', async () => {
    const gate = deferred<CanvasRewindResult>();
    const rewind = spyOn(api, 'canvasChatRewind').mockImplementation(() => gate.resultAsync);
    const send = spyOn(api, 'canvasChatSendStream').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    activeSpies.push(rewind, send);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();
    h.state.setDraft('a half-written prompt');

    const pending = h.actions.handleRewind('m-busy', false);
    await flushMicrotasks();
    expect(h.actions.busy()).toBe(true);

    // Message actions stay shut while the rewind holds the thread.
    h.actions.beginRewind('m-busy', 'old prompt');
    expect(h.actions.request()).toBeNull();
    // ...and the composer sends nothing.
    await h.actions.sendMessage();
    await flushMicrotasks();
    expect(send.mock.calls).toEqual([]);

    gate.resolve(ok(rewindResult('old prompt')));
    await pending;
    await flushMicrotasks();
    expect(h.actions.busy()).toBe(false);

    await h.actions.sendMessage();
    await flushMicrotasks();
    expect(send.mock.calls.length).toBe(1);
  });
});

describe('useChatPaneActions draft in progress', () => {
  it('appends the rewound prompt and its attachments to a draft in progress', async () => {
    spyRewind(rewindResult('earlier prompt', '[{"name":"a.txt","size":3,"kind":"file"}]'));
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();
    h.state.setDraft('half-written');
    h.state.setAttachments([attachment('b.txt')]);

    await h.actions.handleRewind('m2', false);
    await flushMicrotasks();

    expect(h.state.draft()).toBe('half-written\n\nearlier prompt');
    expect(h.state.attachments().map((item) => item.name)).toEqual(['b.txt', 'a.txt']);
  });

  it('appends the failed edit to a draft in progress instead of replacing it', async () => {
    const rewind = spyOn(api, 'canvasChatRewind').mockImplementation(() =>
      errAsync(new Error('checkpoint is gone')),
    );
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    activeSpies.push(rewind, toastError);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();
    h.state.setDraft('half-written');

    await h.actions.handleEditMessage('m2', 'new text', false);
    await flushMicrotasks();

    expect(h.state.draft()).toBe('half-written\n\nnew text');
  });
});

describe('useChatPaneActions retry', () => {
  it('resends the original attachments the way an edit is resent', async () => {
    spyRewind(rewindResult('the original prompt', '[{"name":"a.txt","size":3,"kind":"file"}]'));
    const plain = spyOn(api, 'canvasChatSendStream').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    const withAttachments = spyOn(api, 'canvasChatSendStreamWithAttachments').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    activeSpies.push(plain, withAttachments);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleRetry('m2', true, 'the original prompt');
    await flushMicrotasks();

    expect(plain.mock.calls).toEqual([]);
    expect(withAttachments.mock.calls.length).toBe(1);
    const call = withAttachments.mock.calls[0];
    expect(call?.[1]).toBe('the original prompt');
    const sent = JSON.parse(String(call?.[2])) as readonly { readonly name: string }[];
    expect(sent.map((entry) => entry.name)).toEqual(['a.txt']);
  });

  it('does not rewind when there is nothing to resend', async () => {
    const rewind = spyOn(api, 'canvasChatRewind').mockImplementation(() =>
      okAsync(rewindResult('')),
    );
    const toastMessage = spyOn(toast, 'message').mockImplementation(() => '');
    const send = spyOn(api, 'canvasChatSendStream').mockImplementation(
      () => okAsync(sendOut()) as ResultAsync<CanvasChatSend, Error>,
    );
    activeSpies.push(rewind, toastMessage, send);
    spyTurnReads();
    const h = mountHarness('cas-1');
    await flushMicrotasks();

    await h.actions.handleRetry('m2', false);
    await flushMicrotasks();

    expect(rewind.mock.calls).toEqual([]);
    expect(send.mock.calls).toEqual([]);
    expect(toastMessage.mock.calls[0]?.[0]).toBe('Nothing to retry yet');
  });
});
