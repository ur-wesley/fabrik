import { describe, expect, it } from 'bun:test';
import { createSignal, onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { RouterProvider, rootRouteId } from '@tanstack/solid-router';
import {
  AppScreenOutlet,
  preloadScreenModule,
  screenPaneActive,
  updateMountedScreens,
} from './app-screen-outlet';
import type { LatticeWorkspaceState } from './components/lattice';
import { AppProvider, useAppContext } from './context/app-context';
import {
  ideasMapActive,
  ideasWriting,
  setIdeasMapActive,
  setIdeasWriting,
} from './stores/ideas-focus';
import { MainLayoutPropsProvider } from './context/main-layout-props';
import { emptyCanvasLink } from './types/canvas';
import { fabrikRouter } from './router';
import { RouterLocationSync } from './lib/router-sync';
import { findVisibleSearchInput } from './lib/shortcuts';

type AppCtx = ReturnType<typeof useAppContext>;

function OutletHarness(props: { onReady: (ctx: AppCtx) => void }) {
  const ctx = useAppContext();
  const [state] = ctx;
  const [createMemoryOpen, setCreateMemoryOpen] = createSignal(false);
  onMount(() => {
    props.onReady(ctx);
  });
  return (
    <MainLayoutPropsProvider
      activeBoardId={() => null}
      activeProjectId={() => null}
      createMemoryOpen={createMemoryOpen}
      setCreateMemoryOpen={setCreateMemoryOpen}
      currentRepo={() => null}
      canvas={() => emptyCanvasLink()}
      fallbackScreen={() => state.screen}
    >
      <RouterLocationSync />
      <div class="flex min-h-0 flex-1 overflow-hidden">
        <AppScreenOutlet />
      </div>
    </MainLayoutPropsProvider>
  );
}

describe('AppScreenOutlet keep-alive and synchronous switching', () => {
  it('switches screens synchronously and preserves visited screen panes without unmounting', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const ctxHolder: { current?: AppCtx } = {};
    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalComponent = rootRoute.options.component;
    rootRoute.update({
      component: () => (
        <AppProvider>
          <OutletHarness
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
        to: '/settings',
        search: {},
      });
      await Promise.resolve();

      const ctx = ctxHolder.current;
      expect(ctx).toBeDefined();
      if (!ctx) return;
      const [, actions] = ctx;

      const settingsPane = host.querySelector<HTMLElement>('[data-screen-pane="settings"]');
      expect(settingsPane !== null).toBe(true);
      expect(settingsPane?.classList.contains('hidden')).toBe(false);

      // Switch synchronously via actions.setScreen without awaiting router navigation.
      actions.setScreen('memory');
      expect(settingsPane?.classList.contains('hidden')).toBe(true);
      expect(settingsPane?.getAttribute('aria-hidden')).toBe('true');

      const memoryPane = host.querySelector<HTMLElement>('[data-screen-pane="memory"]');
      expect(memoryPane !== null).toBe(true);
      expect(memoryPane?.classList.contains('hidden')).toBe(false);

      // Switching back keeps both panes mounted and flips visibility back synchronously.
      actions.setScreen('settings');
      expect(settingsPane?.classList.contains('hidden')).toBe(false);
      expect(memoryPane?.classList.contains('hidden')).toBe(true);
      expect(host.querySelector('[data-screen-pane="memory"]') === memoryPane).toBe(true);
      expect(host.querySelector('[data-screen-pane="settings"]') === settingsPane).toBe(true);

      await fabrikRouter.navigate({
        to: '/settings/$section',
        params: { section: 'provider' },
        search: {},
      });
      await Promise.resolve();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/provider');
      expect(settingsPane?.classList.contains('hidden')).toBe(false);
      expect(ctx[0].settingsSection).toBe('provider');
    } finally {
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
    }
  }, 15_000);

  it('preloads screen modules eagerly so switching mounts without Suspense fallback', async () => {
    await preloadScreenModule('improve');
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const ctxHolder: { current?: AppCtx } = {};
    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalComponent = rootRoute.options.component;
    rootRoute.update({
      component: () => (
        <AppProvider>
          <OutletHarness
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
        to: '/settings',
        search: {},
      });
      await Promise.resolve();

      const ctx = ctxHolder.current;
      expect(ctx).toBeDefined();
      if (!ctx) return;

      ctx[1].setScreen('improve');
      const improvePane = host.querySelector<HTMLElement>('[data-screen-pane="improve"]');
      expect(improvePane !== null).toBe(true);
      expect(improvePane?.textContent).not.toContain('Loading view…');
    } finally {
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
    }
  }, 15_000);

  it('findVisibleSearchInput skips inputs inside inert/hidden panes', () => {
    const container = document.createElement('div');
    const hiddenPane = document.createElement('div');
    hiddenPane.className = 'hidden';
    hiddenPane.setAttribute('inert', '');
    const hiddenInput = document.createElement('input');
    hiddenInput.setAttribute('data-search-input', '');
    hiddenPane.appendChild(hiddenInput);

    const activePane = document.createElement('div');
    const activeInput = document.createElement('input');
    activeInput.setAttribute('data-search-input', '');
    activePane.appendChild(activeInput);

    container.appendChild(hiddenPane);
    container.appendChild(activePane);
    document.body.appendChild(container);

    try {
      expect(findVisibleSearchInput() === activeInput).toBe(true);
    } finally {
      container.remove();
    }
  });
});

function makeLatticeState(tabs: readonly string[]): LatticeWorkspaceState {
  return {
    version: 1,
    root: {
      id: 'tabs-1',
      kind: 'tabs',
      tabs,
      activeTab: tabs[0] ?? null,
    },
    floating: [],
    zoomStack: [],
    focusedNodeId: 'tabs-1',
    hiddenViewIds: [],
  };
}

describe('updateMountedScreens bounded keep-alive', () => {
  it('evicts lookup (WebGL) immediately when hidden, keeps graph warm, and caps warm hidden panes at 6', () => {
    const emptyLattice = makeLatticeState([]);

    const step1 = updateMountedScreens('overview', false, emptyLattice, []);
    expect([...step1.mounted]).toEqual(['overview']);

    const step2 = updateMountedScreens('lookup', false, emptyLattice, step1.nextWarm);
    expect(step2.mounted.has('lookup')).toBe(true);
    expect(step2.mounted.has('overview')).toBe(true);
    expect(step2.nextWarm.includes('lookup')).toBe(false);

    const step3 = updateMountedScreens('graph', false, emptyLattice, step2.nextWarm);
    expect(step3.mounted.has('graph')).toBe(true);
    expect(step3.mounted.has('lookup')).toBe(false);
    expect(step3.mounted.has('overview')).toBe(true);

    const step4 = updateMountedScreens('chats', false, emptyLattice, step3.nextWarm);
    expect(step4.mounted.has('chats')).toBe(true);
    expect(step4.mounted.has('graph')).toBe(true);
    expect(step4.mounted.has('overview')).toBe(true);

    const step5 = updateMountedScreens('tasks', false, emptyLattice, step4.nextWarm);
    const step6 = updateMountedScreens('flows', false, emptyLattice, step5.nextWarm);
    const step7 = updateMountedScreens('next', false, emptyLattice, step6.nextWarm);
    const step8 = updateMountedScreens('team', false, emptyLattice, step7.nextWarm);
    const step9 = updateMountedScreens('improve', false, emptyLattice, step8.nextWarm);
    // Active screen ('improve') + at most 6 hidden warm screens ('team', 'next', 'flows', 'tasks', 'chats', 'graph'); oldest ('overview') evicted.
    expect(step9.mounted.has('improve')).toBe(true);
    expect(step9.mounted.has('team')).toBe(true);
    expect(step9.mounted.has('next')).toBe(true);
    expect(step9.mounted.has('flows')).toBe(true);
    expect(step9.mounted.has('tasks')).toBe(true);
    expect(step9.mounted.has('chats')).toBe(true);
    expect(step9.mounted.has('graph')).toBe(true);
    expect(step9.mounted.has('overview')).toBe(false);
    expect(step9.mounted.size).toBe(7);
  });

  it('keeps heavy screens mounted while visible in lattice mode', () => {
    const latticeWithLookup = makeLatticeState(['chats', 'lookup']);
    const res = updateMountedScreens('chats', true, latticeWithLookup, ['overview', 'tasks']);
    expect(res.mounted.has('chats')).toBe(true);
    expect(res.mounted.has('lookup')).toBe(true);
    expect(res.mounted.has('overview')).toBe(true);
    expect(res.mounted.has('tasks')).toBe(true);
  });
});

describe('Ideas writing mode in the outlet', () => {
  it('keeps only the ideas pane active while writing', () => {
    expect(screenPaneActive('ideas', true, true)).toBe(true);
    expect(screenPaneActive('chats', true, true)).toBe(false);
    expect(screenPaneActive('chats', true, false)).toBe(true);
    expect(screenPaneActive('chats', false, false)).toBe(false);
  });

  it('renders the ideas pane and resets writing mode when leaving the screen', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const ctxHolder: { current?: AppCtx } = {};
    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalComponent = rootRoute.options.component;
    rootRoute.update({
      component: () => (
        <AppProvider>
          <OutletHarness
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
      await fabrikRouter.navigate({ to: '/settings', search: {} });
      await Promise.resolve();

      const ctx = ctxHolder.current;
      expect(ctx).toBeDefined();
      if (!ctx) return;
      const [, actions] = ctx;

      actions.setScreen('ideas');
      const ideasPane = host.querySelector<HTMLElement>('[data-screen-pane="ideas"]');
      expect(ideasPane !== null).toBe(true);
      expect(ideasPane?.classList.contains('hidden')).toBe(false);

      setIdeasWriting(true);
      setIdeasMapActive(true);
      actions.setScreen('memory');
      await Promise.resolve();
      expect(ideasWriting()).toBe(false);
      expect(ideasMapActive()).toBe(false);
      expect(ideasPane?.classList.contains('hidden')).toBe(true);
      expect(ideasPane?.getAttribute('aria-hidden')).toBe('true');
    } finally {
      setIdeasWriting(false);
      setIdeasMapActive(false);
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
    }
  }, 15_000);
});
