import { describe, expect, it, spyOn } from 'bun:test';
import { createSignal, onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { RouterProvider, rootRouteId } from '@tanstack/solid-router';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppProvider, useAppContext } from '../context/app-context';
import { MainLayoutPropsProvider } from '../context/main-layout-props';
import { AppScreenOutlet } from '../app-screen-outlet';
import { fabrikRouter } from '../router';
import { RouterLocationSync } from './router-sync';
import { isRouterSyncMuted, withRouterSyncMuted } from './router-sync-mute';
import { createAppRouteNavigator } from '../context/app-context/use-app-route-nav';
import { emptyCanvasLink } from '../types/canvas';
import { api } from './api';
import { fabrikKeys } from './queries';
import { queryClient } from './query-client';
import type {
  CanvasACPSession,
  CanvasBoard,
  CanvasChatMessage,
  CanvasProject,
} from '../types/canvas';

type AppCtx = ReturnType<typeof useAppContext>;

function Probe(props: { onReady: (ctx: AppCtx) => void }): null {
  const ctx = useAppContext();
  onMount(() => {
    props.onReady(ctx);
  });
  return null;
}

function TestRoot(props: { onReady: (ctx: AppCtx) => void }) {
  return (
    <AppProvider>
      <RouterLocationSync />
      <Probe onReady={props.onReady} />
    </AppProvider>
  );
}

function ChatsOutletHarness(props: { onReady: (ctx: AppCtx) => void }) {
  const ctx = useAppContext();
  const [state] = ctx;
  const [createMemoryOpen, setCreateMemoryOpen] = createSignal(false);
  onMount(() => {
    props.onReady(ctx);
  });
  return (
    <MainLayoutPropsProvider
      activeBoardId={() => 'cb-chats-route'}
      activeProjectId={() => 'cp-chats-route'}
      createMemoryOpen={createMemoryOpen}
      setCreateMemoryOpen={setCreateMemoryOpen}
      currentRepo={() => 'C:\\Arbeit\\fabrik'}
      canvas={() => state.canvas}
      fallbackScreen={() => state.screen}
    >
      <RouterLocationSync />
      <div class="flex min-h-0 flex-1 overflow-hidden">
        <AppScreenOutlet />
      </div>
    </MainLayoutPropsProvider>
  );
}

describe('RouterLocationSync regression', () => {
  it('syncs /graph search params and view=gantt without recursive RangeError', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const ctxHolder: { current?: AppCtx } = {};
    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalComponent = rootRoute.options.component;
    rootRoute.update({
      component: () => (
        <TestRoot
          onReady={(ctx) => {
            ctxHolder.current = ctx;
          }}
        />
      ),
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <RouterProvider router={fabrikRouter} />, host);

    try {
      await fabrikRouter.navigate({
        to: '/$screen',
        params: { screen: 'graph' },
        search: { boardId: 'cb-loop', nodeId: 'ct-root', drop: 'open' },
      });
      await Promise.resolve();
      await Promise.resolve();

      const ctx = ctxHolder.current;
      expect(ctx).toBeDefined();
      if (!ctx) return;
      const [state, actions] = ctx;

      expect(state.screen).toBe('graph');
      expect(state.canvas.boardId).toBe('cb-loop');
      expect(state.canvas.thoughtId).toBe('ct-root');
      expect(state.dropDrawerOpen).toBe(true);

      actions.navigateCanvas({ sub: 'gantt', boardId: 'cb-loop', thoughtId: 'ct-root' });
      await Promise.resolve();
      await Promise.resolve();
      expect(state.canvas.sub).toBe('gantt');

      await fabrikRouter.navigate({
        to: '/$screen',
        params: { screen: 'graph' },
        search: { boardId: 'cb-loop', nodeId: 'ct-root' },
      });
      await Promise.resolve();
      await Promise.resolve();
      expect(state.canvas.sub).toBe('viewport');
    } finally {
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
    }
  });

  it('holds router-sync mute across async chats navigate without RangeError or unhandled rejection', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }
    expect(isRouterSyncMuted()).toBe(false);
    let releaseMute!: () => void;
    const gate = new Promise<void>((resolve) => {
      releaseMute = resolve;
    });
    const pending = withRouterSyncMuted(() => gate);
    expect(isRouterSyncMuted()).toBe(true);
    releaseMute();
    await pending;
    expect(isRouterSyncMuted()).toBe(false);
  });

  it('enters /chats with active board/project/session without stack overflow or history ping-pong', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }
    queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
    const project: CanvasProject = {
      id: 'cp-chats-route',
      title: 'Fabrik',
      repo_path: 'C:\\Arbeit\\fabrik',
      last_opened_at: '2026-11-24T19:00:00Z',
      created_at: '2026-11-24T18:00:00Z',
    };
    const board: CanvasBoard = {
      id: 'cb-chats-route',
      project_id: 'cp-chats-route',
      title: 'Main',
      created_at: '2026-11-24T18:00:00Z',
      updated_at: '2026-11-24T19:00:00Z',
    };
    const session: CanvasACPSession = {
      id: 'cas-chats-route',
      board_id: 'cb-chats-route',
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
    };
    const messages: CanvasChatMessage[] = [
      {
        id: 'm1',
        session_id: 'cas-chats-route',
        role: 'user',
        body: 'Review the routing behavior',
        activity_json: '[]',
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T18:30:00Z',
      },
      {
        id: 'm2',
        session_id: 'cas-chats-route',
        role: 'assistant',
        body: '# Summary\n\nEverything loaded cleanly.',
        activity_json: '[]',
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T19:00:00Z',
      },
    ];
    const spies = [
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
      spyOn(api, 'homeListChangeSets').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'canvasChatListArtifacts').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'canvasListModels').mockImplementation(() =>
        fromPromise(Promise.resolve([]), (e) => e as Error),
      ),
      spyOn(api, 'gitGetDiff').mockImplementation(() =>
        fromPromise(Promise.reject(new Error('mock diff')), (e) => e as Error),
      ),
    ];
    const rejections: unknown[] = [];
    const onUnhandled = (event: PromiseRejectionEvent): void => {
      rejections.push(event.reason);
    };
    window.addEventListener('unhandledrejection', onUnhandled);
    const ctxHolder: { current?: AppCtx } = {};
    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalComponent = rootRoute.options.component;
    rootRoute.update({
      component: () => (
        <AppProvider>
          <ChatsOutletHarness
            onReady={(ctx) => {
              ctxHolder.current = ctx;
            }}
          />
        </AppProvider>
      ),
    });
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <RouterProvider router={fabrikRouter} />, host);
    try {
      await fabrikRouter.navigate({
        to: '/$screen',
        params: { screen: 'chats' },
        search: { boardId: 'cb-chats-route', sessionId: 'cas-chats-route' } as never,
      });
      for (let i = 0; i < 6; i += 1) {
        if (host.textContent?.includes('Architecture Review')) break;
        await new Promise((resolve) => setTimeout(resolve, 50));
      }
      const ctx = ctxHolder.current;
      expect(ctx).toBeDefined();
      if (!ctx) return;
      const [state, actions] = ctx;
      expect(state.screen).toBe('chats');
      expect(state.canvas.sessionId).toBe('cas-chats-route');
      expect(state.canvas.boardId).toBe('cb-chats-route');
      expect(host.textContent).toContain('Architecture Review');
      expect(host.textContent).toContain('Everything loaded cleanly.');
      const beforeSession = state.canvas.sessionId;
      actions.navigateCanvas({ sessionId: 'cas-chats-route', boardId: 'cb-chats-route' });
      await Promise.resolve();
      await Promise.resolve();
      expect(state.canvas.sessionId).toBe(beforeSession);
      expect(isRouterSyncMuted()).toBe(false);
      const stackOverflow = rejections.some((reason) => {
        const message = reason instanceof Error ? reason.message : `${reason}`;
        return message.includes('Maximum call stack');
      });
      expect(stackOverflow).toBe(false);
      expect(rejections).toEqual([]);
    } finally {
      window.removeEventListener('unhandledrejection', onUnhandled);
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
      for (const spy of spies) spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
    }
  }, 15000);
});

function makeRouteNavigator() {
  return createAppRouteNavigator({
    getCurrentRepo: () => null,
    dropDrawerOpen: () => false,
    canvasLink: () => emptyCanvasLink(),
    overviewSubroute: () => 'code',
    settingsSection: () => 'workspace',
  });
}

async function settleRouter(): Promise<void> {
  for (let i = 0; i < 8; i += 1) {
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

describe('route navigator mute span', () => {
  it('stays muted until navigateScreenRoute resolves its async router commit', async () => {
    const navigator = makeRouteNavigator();
    await fabrikRouter.navigate({ to: '/$screen', params: { screen: 'chats' }, search: {} });
    expect(isRouterSyncMuted()).toBe(false);

    const pending = withRouterSyncMuted(() =>
      navigator.navigateScreenRoute('tasks', { replace: true }),
    );
    expect(pending).toBeInstanceOf(Promise);
    expect(isRouterSyncMuted()).toBe(true);

    await pending;
    expect(isRouterSyncMuted()).toBe(false);
    await settleRouter();
    expect(fabrikRouter.state.location.pathname).toBe('/tasks');
  });

  it('navigateFabrikRoute resolves only after the muted commit and leaves the mute balanced', async () => {
    const navigator = makeRouteNavigator();
    const pending = navigator.navigateFabrikRoute('memory', { replace: true });
    expect(pending).toBeInstanceOf(Promise);
    expect(isRouterSyncMuted()).toBe(true);

    await pending;
    await settleRouter();
    expect(isRouterSyncMuted()).toBe(false);
    expect(fabrikRouter.state.location.pathname).toBe('/memory');
  });
});
