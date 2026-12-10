import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createMemo, createSignal, type JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import type { CanvasRewindResult } from '../../lib/api/canvas-chat-turns';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import type { CanvasACPSession } from '../../types/canvas';
import { ChatComposer } from './chat-composer';
import { focusComposerInput } from './chat-center-helpers';
import { createRewindActions } from './chat-rewind-actions';
import { createHomeThreadState } from './home-thread-state';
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

interface ThreadRow {
  readonly boardId: string;
  readonly isHome: boolean;
}

function makeSession(): CanvasACPSession {
  const now = '2026-12-01T19:00:00Z';
  return {
    id: 'cas-1',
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
    message_count: 2,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    auto_continue_count: 0,
  };
}

function rewindFixture(body: string): CanvasRewindResult {
  return {
    session: makeSession(),
    body,
    attachments_json: '[]',
    restored_paths: [],
    dropped_turns: 1,
  };
}

function spyRewind(body: string): void {
  activeSpies.push(
    spyOn(api, 'canvasChatRewind').mockImplementation(() => okAsync(rewindFixture(body))),
  );
}

function spyTurnReads(): void {
  activeSpies.push(
    spyOn(api, 'canvasChatHistory').mockImplementation(() => okAsync([])),
    spyOn(api, 'canvasChatActiveTurn').mockImplementation(() =>
      okAsync({ active: false, last_index: -1, turn_id: '', started_at: '', events: [] }),
    ),
    spyOn(api, 'canvasGetACPSession').mockImplementation(() => errAsync(new Error('not needed'))),
  );
}

interface Pane {
  readonly state: ReturnType<typeof useChatCenterState>;
  readonly actions: ReturnType<typeof createRewindActions>;
  readonly threadLoads: () => number;
  /** Selects a thread on another board, the way the thread list does. */
  readonly selectThread: (boardId: string) => void;
}

/**
 * The rewind path as the real pane wires it: the thread list owns the selected thread (and so the
 * board the pane shows), a rewind reports the updated session, and the list then reloads
 * asynchronously — the same order `canvas-chat-session-created` produces.
 */
function mountPane(): Pane {
  const [sessionId] = createSignal<string | null>('cas-1');
  const [boardId, setBoard] = createSignal('cb-1');
  const [threadRow, setThreadRow] = createSignal<ThreadRow | null>({
    boardId: 'cb-1',
    isHome: false,
  });
  const [threadLoads, setThreadLoads] = createSignal(0);

  let stateRef!: ReturnType<typeof useChatCenterState>;
  let actionsRef!: ReturnType<typeof createRewindActions>;

  function Pane(): JSX.Element {
    const selectedThread = createMemo(() => threadRow());
    const home = createHomeThreadState({
      explicitBoardId: () => boardId(),
      threads: () => {
        const row = threadRow();
        return row === null ? [] : [row];
      },
      selectedThread,
      selectedBoardId: boardId,
      selectedSessionId: sessionId,
      effectiveBoardId: () => boardId(),
    });
    home.setHomeBoardIds([]);
    const state = useChatCenterState({
      sessionId,
      sessionTitle: () => 'Test Chat',
      onDelete: () => undefined,
      onAutoTitle: () => undefined,
      onStreamingChange: () => undefined,
    });
    const stream = useChatStream({
      state,
      boardId: home.centerBoardId,
      repoPath: () => 'C:\\Arbeit\\fabrik',
      thoughtId: () => undefined,
      sessionId,
      sessionTitle: () => 'Test Chat',
      screen: () => 'chats',
      scopeThoughtIds: () => undefined,
      initialAgent: () => 'canvas',
      onSessionCreated: () => undefined,
      onAutoTitle: () => undefined,
      onBoardMutated: () => undefined,
      onEventsSnapshot: () => undefined,
      onThinkingChange: async () => undefined,
      onAgentChange: async () => undefined,
    });
    const actions = createRewindActions({
      state,
      sessionId,
      sendMessage: stream.sendMessage,
      reloadHistory: (id) => stream.loadHistory(id, { force: true, discardOptimistic: true }),
      onSessionUpdated: (session) => {
        // The pane replaces the selected thread with an equal copy, then the list reloads.
        setThreadRow((prev) => ({
          boardId: prev?.boardId ?? session.board_id,
          isHome: prev?.isHome ?? false,
        }));
        window.setTimeout(() => {
          setThreadLoads((count) => count + 1);
          setThreadRow((prev) => ({
            boardId: prev?.boardId ?? session.board_id,
            isHome: prev?.isHome ?? false,
          }));
        }, 5);
      },
    });
    stateRef = state;
    actionsRef = actions;
    return (
      <ChatComposer
        boardId={boardId()}
        repoPath="C:\\Arbeit\\fabrik"
        sessionId={sessionId()}
        draft={state.draft()}
        onDraftChange={(value) => state.setDraft(value)}
        agent="canvas"
        onAgentChange={() => undefined}
        accessMode="read-only"
        onAccessModeChange={() => undefined}
        provider="opencode"
        onProviderChange={() => undefined}
        providerOptions={[]}
        providerLocked={false}
        model="mock-default"
        onModelChange={() => undefined}
        modelOptions={[]}
        thinkingLevel=""
        onThinkingChange={() => undefined}
        thinkingOptions={[]}
        sending={false}
        canSend
        allProvidersDisabled={false}
        noModels={false}
        turnCount={0}
        threadTokensEst={0}
        discussDisabled
        onSend={() => undefined}
        onCancel={() => undefined}
        onSpinDiscuss={() => undefined}
        onCopyTranscript={() => undefined}
        onCommitRename={() => undefined}
        attachments={state.attachments()}
        onAddAttachments={() => undefined}
        onRemoveAttachment={() => undefined}
      />
    );
  }

  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <Pane />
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
    get actions() {
      return actionsRef;
    },
    threadLoads,
    selectThread: (nextBoardId) => {
      setBoard(nextBoardId);
      setThreadRow({ boardId: nextBoardId, isHome: false });
    },
  };
}

async function flush(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 30));
}

function composerField(): HTMLTextAreaElement | null {
  return document.querySelector<HTMLTextAreaElement>('textarea[data-composer-input="true"]');
}

describe('rewind refills the composer and keeps it', () => {
  it('holds the rewound text through the async thread reload, in the state and in the field', async () => {
    spyRewind('earlier prompt');
    spyTurnReads();
    const pane = mountPane();
    await flush();
    pane.state.setDraft('');

    await pane.actions.handleRewind('m2', false);
    // The thread list reload lands after the draft was refilled: the bug lost it here.
    await flush();

    expect(pane.threadLoads()).toBe(1);
    expect(pane.state.draft()).toBe('earlier prompt');
    expect(composerField()?.value).toBe('earlier prompt');
    // The first mount in the file pays the module cold start.
  }, 20_000);

  it('restores the previewed text when the rewind answer has an empty body', async () => {
    spyRewind('');
    spyTurnReads();
    const pane = mountPane();
    await flush();

    await pane.actions.handleRewind('m2', false, 'the prompt the dialog showed');
    await flush();

    expect(pane.state.draft()).toBe('the prompt the dialog showed');
    expect(composerField()?.value).toBe('the prompt the dialog showed');
  });

  it('still clears the composer when the board really changes', async () => {
    spyTurnReads();
    const pane = mountPane();
    await flush();
    pane.state.setDraft('half-written');

    pane.selectThread('cb-2');
    await flush();

    expect(pane.state.draft()).toBe('');
  });

  it('leaves the caret at the end of the restored draft', async () => {
    spyRewind('earlier prompt');
    spyTurnReads();
    const pane = mountPane();
    await flush();

    await pane.actions.handleRewind('m2', false);
    await flush();

    const field = composerField();
    expect(document.activeElement).toBe(field);
    expect(field?.selectionStart).toBe('earlier prompt'.length);
    expect(field?.selectionEnd).toBe('earlier prompt'.length);
  });

  it('takes focus back after a closing dialog restores it to the body', async () => {
    spyTurnReads();
    mountPane();
    await flush();
    const field = composerField();
    expect(field).not.toBeNull();
    // A dialog close hands focus back to its removed trigger, which lands on the body.
    field?.blur();
    expect(document.activeElement === field).toBe(false);

    focusComposerInput();
    await flush();

    expect(document.activeElement).toBe(field);
  });
});

describe('composer draft changes from outside the field', () => {
  it('writes a programmatic draft into the field and grows it to fit', async () => {
    spyTurnReads();
    const pane = mountPane();
    await flush();
    const field = composerField();
    expect(field).not.toBeNull();
    if (field === null) {
      return;
    }
    Object.defineProperty(field, 'scrollHeight', { value: 120, configurable: true });
    pane.state.setDraft('first line\nsecond line\nthird line');
    await flush();

    expect(field.value).toBe('first line\nsecond line\nthird line');
    expect(field.style.height).toBe('120px');
    expect(field.style.overflowY).toBe('hidden');
  });

  it('shrinks the field back when the draft is cleared', async () => {
    spyTurnReads();
    const pane = mountPane();
    await flush();
    const field = composerField();
    expect(field).not.toBeNull();
    if (field === null) {
      return;
    }
    Object.defineProperty(field, 'scrollHeight', { value: 96, configurable: true });
    pane.state.setDraft('a long draft');
    await flush();
    expect(field.style.height).toBe('96px');

    Object.defineProperty(field, 'scrollHeight', { value: 32, configurable: true });
    pane.state.setDraft('');
    await flush();

    expect(field.value).toBe('');
    expect(field.style.height).toBe('32px');
  });
});
