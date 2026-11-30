import { describe, expect, it } from 'bun:test';
import { createSignal, onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { RouterProvider, rootRouteId } from '@tanstack/solid-router';
import { AppScreenOutlet } from './app-screen-outlet';
import { AppProvider, useAppContext } from './context/app-context';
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
