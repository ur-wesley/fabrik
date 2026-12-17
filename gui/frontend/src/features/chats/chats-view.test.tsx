import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppProvider, useAppContext } from '../../context/app-context';
import { MainLayoutPropsProvider } from '../../context/main-layout-props';
import { api } from '../../lib/api';
import { resetMoveChatIntentForTest, requestMoveChatToProject } from '../../lib/move-chat-intent';
import { queryClient } from '../../lib/query-client';
import {
  emptyCanvasLink,
  type CanvasACPSession,
  type CanvasBoard,
  type CanvasChatMessage,
  type CanvasModel,
  type CanvasProject,
} from '../../types/canvas';
import { ChatsView } from './chats-view';

function makeSession(
  id: string,
  boardId: string,
  title: string,
  overrides: Partial<CanvasACPSession> = {},
): CanvasACPSession {
  return {
    id,
    board_id: boardId,
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    title,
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

function makeMessages(
  sessionId: string,
  userBody: string,
  assistantBody: string,
): CanvasChatMessage[] {
  return [
    {
      id: `${sessionId}-m1`,
      session_id: sessionId,
      role: 'user',
      body: userBody,
      activity_json: '[]',
      patch_json: '',
      attachments_json: '[]',
      created_at: '2026-11-24T18:30:00Z',
    },
    {
      id: `${sessionId}-m2`,
      session_id: sessionId,
      role: 'assistant',
      body: assistantBody,
      activity_json: '[]',
      patch_json: '',
      attachments_json: '[]',
      created_at: '2026-11-24T19:00:00Z',
    },
  ];
}

function ScreenChatsInit(props: { readonly initialCanvasSessionId?: string }): null {
  const [, actions] = useAppContext();
  onMount(() => {
    actions.setScreen('chats');
    if (props.initialCanvasSessionId !== undefined) {
      actions.navigateCanvas({ sessionId: props.initialCanvasSessionId });
    }
  });
  return null;
}

const activeSpies: { mockRestore: () => void }[] = [];
const activeDisposers: (() => void)[] = [];

beforeEach(() => {
  queryClient.clear();
});

afterEach(() => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
  resetMoveChatIntentForTest();
  queryClient.clear();
});

describe('ChatsView route load regression', () => {
  it('loads threads and active session history once without re-triggering fetchThreads in a loop', async () => {
    const calls: Record<string, number> = {};
    const bump = (name: string): void => {
      calls[name] = (calls[name] ?? 0) + 1;
    };

    const project: CanvasProject = {
      id: 'cp-1',
      title: 'Fabrik',
      repo_path: 'C:\\Arbeit\\fabrik',
      last_opened_at: '2026-11-24T19:00:00Z',
      created_at: '2026-11-24T18:00:00Z',
    };
    const board: CanvasBoard = {
      id: 'cb-1',
      project_id: 'cp-1',
      title: 'Main',
      created_at: '2026-11-24T18:00:00Z',
      updated_at: '2026-11-24T19:00:00Z',
    };
    const session: CanvasACPSession = {
      id: 'cas-1',
      board_id: 'cb-1',
      provider: 'opencode',
      model: 'mock-default',
      provider_session_id: '',
      scope_json: '[]',
      agent: 'canvas',
      access_mode: 'full',
      title: 'Architecture Review',
      message_count: 2,
      queue_paused: false,
      replay_pending: false,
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
      auto_continue: false,
      auto_continue_count: 0,
      created_at: '2026-11-24T18:30:00Z',
      last_message_at: '2026-11-24T19:00:00Z',
    };
    const messages: CanvasChatMessage[] = [
      {
        id: 'm1',
        session_id: 'cas-1',
        role: 'user',
        body: 'Review the routing behavior',
        activity_json: '[]',
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T18:30:00Z',
      },
      {
        id: 'm2',
        session_id: 'cas-1',
        role: 'assistant',
        body: '# Summary\n\nEverything loaded cleanly.',
        activity_json: '[]',
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T19:00:00Z',
      },
    ];

    const s1 = spyOn(api, 'canvasListProjects').mockImplementation(() => {
      bump('canvasListProjects');
      return fromPromise(Promise.resolve([project]), (e) => e as Error);
    });
    const s2 = spyOn(api, 'canvasListBoards').mockImplementation(() => {
      bump('canvasListBoards');
      return fromPromise(Promise.resolve([board]), (e) => e as Error);
    });
    const s3 = spyOn(api, 'canvasListACPSessions').mockImplementation(() => {
      bump('canvasListACPSessions');
      return fromPromise(Promise.resolve([session]), (e) => e as Error);
    });
    const s4 = spyOn(api, 'canvasListThoughts').mockImplementation(() => {
      bump('canvasListThoughts');
      return fromPromise(Promise.resolve([]), (e) => e as Error);
    });
    const s5 = spyOn(api, 'canvasChatHistory').mockImplementation(() => {
      bump('canvasChatHistory');
      return fromPromise(Promise.resolve(messages), (e) => e as Error);
    });
    const s6 = spyOn(api, 'canvasGetACPSession').mockImplementation(() => {
      bump('canvasGetACPSession');
      return fromPromise(Promise.resolve(session), (e) => e as Error);
    });
    const s7 = spyOn(api, 'homeListChangeSets').mockImplementation(() => {
      bump('homeListChangeSets');
      return fromPromise(
        Promise.resolve([
          {
            id: 'cs_home_only',
            created_at: new Date().toISOString(),
            status: 'applied',
            changes: [
              {
                op: 'quickreach.add',
                summary: 'Quick Reach › add "Cursor"',
                risk: 'additive',
                status: 'applied',
                undo: { op: 'quickreach.remove' },
              },
            ],
          },
        ]),
        (e) => e as Error,
      );
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ScreenChatsInit />
          <MainLayoutPropsProvider
            activeBoardId={() => 'cb-1'}
            activeProjectId={() => 'cp-1'}
            createMemoryOpen={() => false}
            setCreateMemoryOpen={() => false}
            currentRepo={() => 'C:\\Arbeit\\fabrik'}
            canvas={() => emptyCanvasLink()}
            fallbackScreen={() => 'chats'}
          >
            <ChatsView projectId="cp-1" boardId="cb-1" repoPath="C:\\Arbeit\\fabrik" />
          </MainLayoutPropsProvider>
        </AppProvider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 200));
      expect(calls['canvasListProjects']).toBe(1);
      expect(calls['canvasListBoards']).toBe(1);
      expect(calls['canvasListACPSessions']).toBe(1);
      expect(calls['homeListChangeSets']).toBeUndefined();
      expect(host.querySelector('[data-testid="change-set-card"]')).toBeNull();
      expect(host.textContent).toContain('Architecture Review');
      expect(host.textContent).toContain('Everything loaded cleanly.');
    } finally {
      dispose();
      host.remove();
      s1.mockRestore();
      s2.mockRestore();
      s3.mockRestore();
      s4.mockRestore();
      s5.mockRestore();
      s6.mockRestore();
      s7.mockRestore();
    }
  });
});

function stubHomeScenario(): {
  archivedSession: CanvasACPSession;
  homeSession: CanvasACPSession;
} {
  const repoProject: CanvasProject = {
    id: 'cp-1',
    title: 'Fabrik',
    repo_path: 'C:\\Arbeit\\fabrik',
    last_opened_at: '2026-11-24T19:00:00Z',
    created_at: '2026-11-24T18:00:00Z',
  };
  const scratchProject: CanvasProject = {
    id: 'cp-scratch',
    title: 'Scratch',
    repo_path: '',
    last_opened_at: '2026-11-24T19:00:00Z',
    created_at: '2026-11-24T18:00:00Z',
  };
  const repoBoard: CanvasBoard = {
    id: 'cb-1',
    project_id: 'cp-1',
    title: 'Main',
    created_at: '2026-11-24T18:00:00Z',
    updated_at: '2026-11-24T19:00:00Z',
  };
  const scratchBoard: CanvasBoard = {
    id: 'cb-scratch',
    project_id: 'cp-scratch',
    title: 'Main',
    created_at: '2026-11-24T18:00:00Z',
    updated_at: '2026-11-24T19:00:00Z',
  };
  const archivedSession = makeSession('cas-archived', 'cb-1', 'Archived Project Chat', {
    archived_at: '2026-11-24T19:05:00Z',
    last_message_at: '2026-11-24T19:05:00Z',
  });
  const homeSession = makeSession('cas-home-1', 'cb-scratch', 'Existing Home Chat', {
    last_message_at: '2026-11-24T19:00:00Z',
  });
  const messagesBySession: Record<string, CanvasChatMessage[]> = {
    'cas-archived': makeMessages(
      'cas-archived',
      'Old archived prompt',
      'Archived assistant reply body',
    ),
    'cas-home-1': makeMessages('cas-home-1', 'Home prompt', 'Existing home reply body'),
  };
  const sessionsById: Record<string, CanvasACPSession> = {
    'cas-archived': archivedSession,
    'cas-home-1': homeSession,
  };

  activeSpies.push(
    spyOn(api, 'canvasListProjects').mockImplementation(() =>
      fromPromise(Promise.resolve([repoProject, scratchProject]), (e) => e as Error),
    ),
    spyOn(api, 'canvasListBoards').mockImplementation((projectId: string) =>
      fromPromise(
        Promise.resolve(projectId === 'cp-scratch' ? [scratchBoard] : [repoBoard]),
        (e) => e as Error,
      ),
    ),
    spyOn(api, 'canvasListACPSessions').mockImplementation((boardId: string) =>
      fromPromise(
        Promise.resolve(boardId === 'cb-scratch' ? [homeSession] : [archivedSession]),
        (e) => e as Error,
      ),
    ),
    spyOn(api, 'canvasListThoughts').mockImplementation(() =>
      fromPromise(Promise.resolve([]), (e) => e as Error),
    ),
    spyOn(api, 'canvasChatHistory').mockImplementation((sessionId: string) =>
      fromPromise(Promise.resolve(messagesBySession[sessionId] ?? []), (e) => e as Error),
    ),
    spyOn(api, 'canvasGetACPSession').mockImplementation((sessionId: string) => {
      const found = sessionsById[sessionId] ?? homeSession;
      return fromPromise(Promise.resolve(found), (e) => e as Error);
    }),
    spyOn(api, 'homeListChangeSets').mockImplementation(() =>
      fromPromise(Promise.resolve([]), (e) => e as Error),
    ),
  );
  return { archivedSession, homeSession };
}

function mountChatsView(initialCanvasSessionId?: string): HTMLElement {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <ScreenChatsInit initialCanvasSessionId={initialCanvasSessionId} />
        <MainLayoutPropsProvider
          activeBoardId={() => 'cb-1'}
          activeProjectId={() => 'cp-1'}
          createMemoryOpen={() => false}
          setCreateMemoryOpen={() => false}
          currentRepo={() => 'C:\\Arbeit\\fabrik'}
          canvas={() => emptyCanvasLink()}
          fallbackScreen={() => 'chats'}
        >
          <ChatsView projectId="cp-1" boardId="cb-1" repoPath="C:\\Arbeit\\fabrik" />
        </MainLayoutPropsProvider>
      </AppProvider>
    ),
    host,
  );
  activeDisposers.push(() => {
    dispose();
    host.remove();
  });
  return host;
}

describe('ChatsView New Home chat regression', () => {
  it('selects active Home chat over archived project chat and opens an empty New Home chat on + click', async () => {
    stubHomeScenario();
    const host = mountChatsView();

    await new Promise((resolve) => setTimeout(resolve, 200));
    expect(host.textContent).toContain('Existing home reply body');
    expect(host.textContent).not.toContain('Archived assistant reply body');

    const newHomeBtn = host.querySelector<HTMLButtonElement>('button[aria-label="New Home chat"]');
    expect(newHomeBtn).not.toBeNull();
    newHomeBtn?.click();

    await new Promise((resolve) => setTimeout(resolve, 250));
    expect(host.textContent).toContain('New thread');
    expect(host.textContent).toContain('What do you want to build or explore?');
    expect(host.textContent).not.toContain('Archived assistant reply body');
    expect(host.textContent).not.toContain('Existing home reply body');
  });

  it('clears an archived route sessionId when clicking New Home chat and does not restore it on refresh', async () => {
    stubHomeScenario();
    const host = mountChatsView('cas-archived');

    await new Promise((resolve) => setTimeout(resolve, 200));
    expect(host.textContent).toContain('Archived assistant reply body');

    const newHomeBtn = host.querySelector<HTMLButtonElement>('button[aria-label="New Home chat"]');
    expect(newHomeBtn).not.toBeNull();
    newHomeBtn?.click();

    await new Promise((resolve) => setTimeout(resolve, 250));
    expect(host.textContent).toContain('New thread');
    expect(host.textContent).toContain('What do you want to build or explore?');
    expect(host.textContent).not.toContain('Archived assistant reply body');
    expect(host.textContent).not.toContain('Existing home reply body');
  });
});

describe('ChatsView deferred Move chat request', () => {
  it('opens the Move chat dialog for a palette request queued before mount', async () => {
    stubHomeScenario();
    requestMoveChatToProject();
    mountChatsView();

    const started = Date.now();
    while (!(document.body.textContent ?? '').includes('Choose an existing project')) {
      if (Date.now() - started > 3000) {
        throw new Error('Move chat dialog did not open');
      }
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
    expect(document.body.textContent).toContain('Move "Existing Home Chat" to project');
  });
});

describe('ChatsView provider switch on an existing thread', () => {
  it('keeps the provider picker enabled on an idle session and switches the session provider', async () => {
    stubHomeScenario();
    const models: CanvasModel[] = [{ id: 'claude-sonnet', label: 'Claude Sonnet' }];
    const listed = spyOn(api, 'canvasListModels').mockImplementation(() =>
      fromPromise(Promise.resolve(models), (e) => e as Error),
    );
    const switched = spyOn(api, 'canvasChatSetProvider').mockImplementation(
      (sessionId: string, provider: string, model: string) =>
        fromPromise(
          Promise.resolve(
            makeSession(sessionId, 'cb-scratch', 'Existing Home Chat', { provider, model }),
          ),
          (e) => e as Error,
        ),
    );
    activeSpies.push(listed, switched);
    const host = mountChatsView('cas-home-1');

    await new Promise((resolve) => setTimeout(resolve, 250));
    // An idle existing thread no longer shows the "provider locked" badge…
    expect(host.querySelector('[aria-label="Provider locked"]')).toBeNull();
    const trigger = host.querySelector<HTMLButtonElement>('[aria-label="Select model"]');
    expect(trigger).not.toBeNull();
    expect(trigger?.disabled).toBe(false);
    // …and the provider rail is reachable, so a new provider can be picked.
    trigger?.click();
    await new Promise((resolve) => setTimeout(resolve, 120));
    const tab = Array.from(document.body.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
      (el) => el.textContent?.trim() === 'Claude Code',
    );
    expect(tab).not.toBeUndefined();
    expect(tab?.disabled).toBe(false);
    tab?.click();
    await new Promise((resolve) => setTimeout(resolve, 150));
    expect(listed.mock.calls.map((call) => call[0])).toContain('claude');
    expect(switched.mock.calls).toEqual([['cas-home-1', 'claude', 'claude-sonnet']]);
  });
});

describe('ChatsView chats-route crash edge cases', () => {
  it('renders empty sessions without RangeError and does not ping-pong navigateCanvas', async () => {
    const project: CanvasProject = {
      id: 'cp-1',
      title: 'Fabrik',
      repo_path: 'C:\\Arbeit\\fabrik',
      last_opened_at: '2026-11-24T19:00:00Z',
      created_at: '2026-11-24T18:00:00Z',
    };
    const board: CanvasBoard = {
      id: 'cb-1',
      project_id: 'cp-1',
      title: 'Main',
      created_at: '2026-11-24T18:00:00Z',
      updated_at: '2026-11-24T19:00:00Z',
    };
    const rejections: unknown[] = [];
    const onUnhandled = (event: PromiseRejectionEvent): void => {
      rejections.push(event.reason);
    };
    window.addEventListener('unhandledrejection', onUnhandled);
    activeSpies.push(
      spyOn(api, 'canvasListProjects').mockImplementation(() =>
        fromPromise(Promise.resolve([project]), (e) => e as Error),
      ),
      spyOn(api, 'canvasListBoards').mockImplementation(() =>
        fromPromise(Promise.resolve([board]), (e) => e as Error),
      ),
      spyOn(api, 'canvasListACPSessions').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'canvasListThoughts').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'canvasChatHistory').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'canvasGetACPSession').mockImplementation((sessionId: string) =>
        fromPromise(Promise.resolve(makeSession(sessionId, 'cb-1', 'Missing')), (e) => e as Error),
      ),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(
        () =>
          fromPromise(
            Promise.resolve({ turn_id: '', active: false, last_index: 0 }),
            (e) => e as Error,
          ) as never,
      ),
      spyOn(api, 'homeListChangeSets').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
    );
    try {
      const host = mountChatsView();
      await new Promise((resolve) => setTimeout(resolve, 250));
      expect(host.textContent).toContain('New thread');
      const stackOverflow = rejections.some((reason) => {
        const message = reason instanceof Error ? reason.message : `${reason}`;
        return message.includes('Maximum call stack');
      });
      expect(stackOverflow).toBe(false);
      expect(rejections).toEqual([]);
    } finally {
      window.removeEventListener('unhandledrejection', onUnhandled);
    }
  });

  it('renders active sessions with rich markdown, cached threads, and stream console without stack overflow', async () => {
    const session = makeSession('cas-rich', 'cb-1', 'Rich Thread', { message_count: 3 });
    const messages: CanvasChatMessage[] = [
      {
        id: 'cas-rich-m1',
        session_id: 'cas-rich',
        role: 'user',
        body: 'Explain @src/app.ts and review the plan',
        activity_json: '[]',
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T18:30:00Z',
      },
      {
        id: 'cas-rich-m2',
        session_id: 'cas-rich',
        role: 'assistant',
        body: '# Summary\n\n| Col | Val |\n| --- | --- |\n| a | b |\n\n```ts\nconst x = 1;\n```\n\n## Details\n\nBody with `code` and **bold.',
        activity_json: JSON.stringify([
          { kind: 'thinking', body: 'Considering edge cases', status: 'done' },
          { kind: 'tool_start', tool: 'read', label: 'Read src/app.ts', taskId: 't-1' },
          {
            kind: 'tool_end',
            tool: 'read',
            label: 'Read src/app.ts',
            taskId: 't-1',
            status: 'done',
          },
        ]),
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T19:00:00Z',
      },
    ];
    const project: CanvasProject = {
      id: 'cp-1',
      title: 'Fabrik',
      repo_path: 'C:\\Arbeit\\fabrik',
      last_opened_at: '2026-11-24T19:00:00Z',
      created_at: '2026-11-24T18:00:00Z',
    };
    const board: CanvasBoard = {
      id: 'cb-1',
      project_id: 'cp-1',
      title: 'Main',
      created_at: '2026-11-24T18:00:00Z',
      updated_at: '2026-11-24T19:00:00Z',
    };
    const rejections: unknown[] = [];
    const onUnhandled = (event: PromiseRejectionEvent): void => {
      rejections.push(event.reason);
    };
    window.addEventListener('unhandledrejection', onUnhandled);
    activeSpies.push(
      spyOn(api, 'canvasListProjects').mockImplementation(() =>
        fromPromise(Promise.resolve([project]), (e) => e as Error),
      ),
      spyOn(api, 'canvasListBoards').mockImplementation(() =>
        fromPromise(Promise.resolve([board]), (e) => e as Error),
      ),
      spyOn(api, 'canvasListACPSessions').mockImplementation(() =>
        fromPromise(Promise.resolve([session]), (e) => e as Error),
      ),
      spyOn(api, 'canvasListThoughts').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'canvasChatHistory').mockImplementation(() =>
        fromPromise(Promise.resolve(messages), (e) => e as Error),
      ),
      spyOn(api, 'canvasGetACPSession').mockImplementation(() =>
        fromPromise(Promise.resolve(session), (e) => e as Error),
      ),
      spyOn(api, 'canvasChatActiveTurn').mockImplementation(
        () =>
          fromPromise(
            Promise.resolve({ turn_id: '', active: false, last_index: 0 }),
            (e) => e as Error,
          ) as never,
      ),
      spyOn(api, 'canvasChatListArtifacts').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'homeListChangeSets').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
    );
    try {
      const host = mountChatsView('cas-rich');
      await new Promise((resolve) => setTimeout(resolve, 300));
      expect(host.textContent).toContain('Rich Thread');
      expect(host.textContent).toContain('Summary');
      expect(host.textContent).toContain('Details');
      const stackOverflow = rejections.some((reason) => {
        const message = reason instanceof Error ? reason.message : `${reason}`;
        return message.includes('Maximum call stack');
      });
      expect(stackOverflow).toBe(false);
      expect(rejections).toEqual([]);
    } finally {
      window.removeEventListener('unhandledrejection', onUnhandled);
    }
  });
});
