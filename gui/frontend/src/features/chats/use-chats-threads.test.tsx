import { Events } from '@wailsio/runtime';
import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import { isSessionWorking } from '../../stores/chat-activity';
import {
  mountChatActivityCoordinator,
  useChatActivityStore,
} from '../../stores/chat-activity-store';
import {
  CANVAS_EVENT_CHAT_BOARD_CHANGED,
  CANVAS_EVENT_CHAT_PATCH,
  CANVAS_EVENT_CHAT_SESSION_CREATED,
  CANVAS_EVENT_CHAT_SESSION_MOVED,
  type CanvasACPSession,
} from '../../types/canvas';
import { useChatsThreads } from './use-chats-threads';

type Handler = (payload: { data?: unknown }) => void;

const activeSpies: { mockRestore: () => void }[] = [];
const activeDisposers: (() => void)[] = [];

afterEach(() => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
  useChatActivityStore().resetForTests();
  queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
});

// The loader reads the project, its boards, and each board's sessions from the server. The tests change
// serverSessions to stand for chats another window (or this one) has written.
let serverSessions: CanvasACPSession[] = [];
let activeCanvasSessionId: string | null = null;
let listSessionsCalls = 0;
let hook!: ReturnType<typeof useChatsThreads>;

function Harness(): null {
  hook = useChatsThreads({
    projectId: () => 'project-1',
    boardId: () => undefined,
    repoPath: () => undefined,
    initialSessionId: () => null,
    screen: () => 'chats',
    canvasSessionId: () => activeCanvasSessionId,
    onToggleLeftCollapsed: () => undefined,
    onToggleRightCollapsed: () => undefined,
  });
  return null;
}

function session(id: string): CanvasACPSession {
  return {
    id,
    board_id: 'board-1',
    title: id,
    provider: 'opencode',
    model: 'fake-default',
    agent: '',
    thinking_level: '',
    access_mode: '',
    scope_json: '[]',
    created_at: '2026-12-02T10:00:00Z',
    updated_at: '2026-12-02T10:00:00Z',
    archived_at: '',
  } as unknown as CanvasACPSession;
}

async function waitFor(cond: () => boolean): Promise<void> {
  for (let i = 0; i < 200; i++) {
    if (cond()) return;
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  throw new Error('condition not reached');
}

function mountList(): { handlers: Map<string, Handler> } {
  const handlers = new Map<string, Handler>();
  activeSpies.push(
    spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
      handlers.set(name, cb as Handler);
      return () => undefined;
    }) as unknown as { mockRestore: () => void },
    spyOn(api, 'canvasListProjects').mockImplementation(() =>
      okAsync([{ id: 'project-1', title: 'Project', repo_path: '' }] as never),
    ) as unknown as { mockRestore: () => void },
    spyOn(api, 'canvasListBoards').mockImplementation(() =>
      okAsync([{ id: 'board-1', title: 'Board', project_id: 'project-1' }] as never),
    ) as unknown as { mockRestore: () => void },
    spyOn(api, 'canvasListACPSessions').mockImplementation(() => {
      listSessionsCalls += 1;
      return okAsync([...serverSessions]);
    }) as unknown as { mockRestore: () => void },
    spyOn(api, 'canvasListThoughts').mockImplementation(() => okAsync([])) as unknown as {
      mockRestore: () => void;
    },
    spyOn(api, 'canvasChatListActiveSessions').mockImplementation(() => okAsync([])) as unknown as {
      mockRestore: () => void;
    },
  );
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
  return { handlers };
}

describe('useChatsThreads live list', () => {
  it('subscribes to board changes and session creation', () => {
    serverSessions = [];
    const names: string[] = [];
    activeSpies.push(
      spyOn(Events, 'On').mockImplementation((name: string) => {
        names.push(name);
        return () => undefined;
      }) as unknown as { mockRestore: () => void },
    );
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
    expect(names).toContain(CANVAS_EVENT_CHAT_BOARD_CHANGED);
    expect(names).toContain(CANVAS_EVENT_CHAT_SESSION_CREATED);
    expect(names).toContain(CANVAS_EVENT_CHAT_SESSION_MOVED);
  });

  it('a moved active session refreshes the list and stays selected on the target board', async () => {
    serverSessions = [session('sess-active')];
    activeCanvasSessionId = null;
    listSessionsCalls = 0;
    const { handlers } = mountList();
    await waitFor(() => !hook.loading());
    await waitFor(() => hook.selectedSessionId() === 'sess-active');
    const callsBeforeMove = listSessionsCalls;

    serverSessions = [];
    activeCanvasSessionId = 'sess-active';
    handlers.get(CANVAS_EVENT_CHAT_SESSION_MOVED)?.({
      data: {
        board_id: 'board-target',
        session_id: 'sess-active',
        project_id: 'project-target',
        project_title: 'Target',
        repo_path: 'C:\\Arbeit\\target',
        switch_to: true,
      },
    });

    await waitFor(() => listSessionsCalls > callsBeforeMove);
    await waitFor(() => hook.threads().length === 0);
    expect(hook.selectedSessionId()).toBe('sess-active');
    expect(hook.effectiveBoardId()).toBe('board-target');
    activeCanvasSessionId = null;
  });

  it('a session created elsewhere reloads the list and shows up without a manual refresh', async () => {
    serverSessions = [];
    const { handlers } = mountList();
    await waitFor(() => !hook.loading());
    expect(hook.visibleThreads().length).toBe(0);

    serverSessions = [session('sess-elsewhere')];
    handlers.get(CANVAS_EVENT_CHAT_SESSION_CREATED)?.({
      data: { session_id: 'sess-elsewhere', board_id: 'board-1', provider: 'opencode' },
    });
    await waitFor(() => hook.visibleThreads().some((e) => e.session.id === 'sess-elsewhere'));
    expect(hook.visibleThreads().filter((e) => e.session.id === 'sess-elsewhere').length).toBe(1);
  });

  it('a session this window started appears once, with one activity marker', async () => {
    serverSessions = [];
    const { handlers } = mountList();
    const off = mountChatActivityCoordinator();
    try {
      await waitFor(() => !hook.loading());

      // This window creates the session: the local insert and the server reload both name it.
      serverSessions = [session('sess-own')];
      hook.handleSessionCreated('board-1', session('sess-own'));
      handlers.get(CANVAS_EVENT_CHAT_SESSION_CREATED)?.({
        data: { session_id: 'sess-own', board_id: 'board-1', provider: 'opencode' },
      });
      handlers.get(CANVAS_EVENT_CHAT_PATCH)?.({
        data: { session_id: 'sess-own', index: 0, event: { kind: 'text', reply: 'hi' } },
      });
      await waitFor(() => hook.visibleThreads().some((e) => e.session.id === 'sess-own'));
      await new Promise((resolve) => setTimeout(resolve, 50));

      expect(hook.visibleThreads().filter((e) => e.session.id === 'sess-own').length).toBe(1);
      const { activity } = useChatActivityStore();
      expect(Object.keys(activity().sessions).filter((k) => k === 'sess-own').length).toBe(1);
      expect(isSessionWorking(activity(), 'sess-own')).toBe(true);
    } finally {
      off();
    }
  });
});
