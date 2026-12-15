import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { ok, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { api } from '../lib/api';
import type { CanvasACPSession, CanvasBoard } from '../types/canvas';
import type { QueueStore } from '../stores/queue-store';
import type { createGraphStore } from '../stores/graph-store';
import { useShellPaletteData } from './use-shell-palette-data';

const activeSpies: { mockRestore: () => void }[] = [];
const disposers: (() => void)[] = [];

afterEach(() => {
  for (const dispose of disposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
});

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 10));
}

function makeSession(id: string, boardId: string): CanvasACPSession {
  return {
    id,
    board_id: boardId,
    provider: 'opencode',
    model: 'mock',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    title: id,
    message_count: 0,
    queue_paused: false,
    replay_pending: false,
    auto_continue: false,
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
    created_at: '2026-01-01T00:00:00Z',
    last_message_at: '2026-01-01T00:00:00Z',
  };
}

function makeBoard(id: string, projectId: string): CanvasBoard {
  return {
    id,
    project_id: projectId,
    title: id,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  };
}

function deferred<T>() {
  let resolve!: (value: Result<T, Error>) => void;
  const promise = new Promise<Result<T, Error>>((settle) => {
    resolve = settle;
  });
  return { resultAsync: new ResultAsync(promise), resolve };
}

function mountPalette(opts: {
  boardId: () => string | null;
  projectId: () => string | null;
  provider?: () => string;
  paletteOpen?: () => boolean;
}) {
  const [paletteOpen] = createSignal(opts.paletteOpen?.() ?? true);
  const state = {
    get commandPaletteOpen() {
      return paletteOpen();
    },
  } as never;
  const graphStore = {
    state: { thoughts: () => [], branches: () => [], outcomes: () => [] },
  } as unknown as ReturnType<typeof createGraphStore>;
  const queueStore = {
    state: { activeJob: () => null },
  } as unknown as QueueStore;
  let hook!: ReturnType<typeof useShellPaletteData>;
  disposers.push(
    createRoot((dispose) => {
      hook = useShellPaletteData({
        state,
        activeBoardId: opts.boardId,
        activeProjectId: opts.projectId,
        activeProvider: opts.provider ?? (() => ''),
        issues: () => [],
        scopedDropItems: () => [],
        graphStore,
        queueStore,
      });
      return dispose;
    }),
  );
  return hook;
}

describe('useShellPaletteData palette boards and sessions', () => {
  test('clears sessions and boards when active ids change or become empty', async () => {
    const [boardId, setBoardId] = createSignal<string | null>('board-1');
    const [projectId, setProjectId] = createSignal<string | null>('proj-1');
    activeSpies.push(
      spyOn(api, 'canvasListACPSessions').mockImplementation((id) =>
        okAsync([makeSession(`sess-${id}`, id)]),
      ),
      spyOn(api, 'canvasListBoards').mockImplementation((id) =>
        okAsync([makeBoard(`board-${id}`, id)]),
      ),
    );
    const hook = mountPalette({ boardId, projectId });
    await flush();

    expect(hook.paletteThreads().map((t) => t.id)).toEqual(['sess-board-1']);
    expect(hook.paletteBoards().map((b) => b.id)).toEqual(['board-proj-1']);

    setBoardId(null);
    setProjectId('');
    await flush();
    expect(hook.paletteThreads()).toEqual([]);
    expect(hook.paletteBoards()).toEqual([]);

    setBoardId('board-2');
    setProjectId('proj-2');
    await flush();
    expect(hook.paletteThreads().map((t) => t.id)).toEqual(['sess-board-2']);
    expect(hook.paletteBoards().map((b) => b.id)).toEqual(['board-proj-2']);
  });

  test('ignores stale out-of-order sessions and boards responses', async () => {
    const [boardId, setBoardId] = createSignal<string | null>('board-a');
    const [projectId, setProjectId] = createSignal<string | null>('proj-a');
    const sessionA = deferred<readonly CanvasACPSession[]>();
    const sessionB = deferred<readonly CanvasACPSession[]>();
    const boardA = deferred<readonly CanvasBoard[]>();
    const boardB = deferred<readonly CanvasBoard[]>();
    let sessionCalls = 0;
    let boardCalls = 0;
    activeSpies.push(
      spyOn(api, 'canvasListACPSessions').mockImplementation(() => {
        sessionCalls += 1;
        return (sessionCalls === 1 ? sessionA : sessionB).resultAsync;
      }),
      spyOn(api, 'canvasListBoards').mockImplementation(() => {
        boardCalls += 1;
        return (boardCalls === 1 ? boardA : boardB).resultAsync;
      }),
    );
    const hook = mountPalette({ boardId, projectId });
    await flush();

    setBoardId('board-b');
    setProjectId('proj-b');
    await flush();
    expect(sessionCalls).toBe(2);
    expect(boardCalls).toBe(2);

    sessionB.resolve(ok([makeSession('sess-b', 'board-b')]));
    boardB.resolve(ok([makeBoard('board-b', 'proj-b')]));
    await flush();
    expect(hook.paletteThreads().map((t) => t.id)).toEqual(['sess-b']);
    expect(hook.paletteBoards().map((b) => b.id)).toEqual(['board-b']);

    // Late responses from the previous ids must not overwrite the current ones.
    sessionA.resolve(ok([makeSession('sess-a', 'board-a')]));
    boardA.resolve(ok([makeBoard('board-a', 'proj-a')]));
    await flush();
    expect(hook.paletteThreads().map((t) => t.id)).toEqual(['sess-b']);
    expect(hook.paletteBoards().map((b) => b.id)).toEqual(['board-b']);
  });
});
