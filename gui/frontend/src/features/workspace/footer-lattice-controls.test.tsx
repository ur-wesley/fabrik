import { RouterProvider, rootRouteId } from '@tanstack/solid-router';
import { afterEach, beforeEach, describe, expect, it } from 'bun:test';
import { onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { AppScreenOutlet } from '../../app-screen-outlet';
import { AppProvider, useAppContext } from '../../context/app-context';
import { MainLayoutPropsProvider } from '../../context/main-layout-props';
import { RouterLocationSync } from '../../lib/router-sync';
import { fabrikRouter } from '../../router';
import {
  resetRouteLatticeStoreForTest,
  useRouteLatticeStore,
} from '../../stores/route-lattice-store';
import { emptyCanvasLink } from '../../types/canvas';
import { FooterBar } from './footer-bar';

type AppCtx = ReturnType<typeof useAppContext>;

function RouteFooterHarness(props: { readonly onReady: (ctx: AppCtx) => void }) {
  const ctx = useAppContext();
  const [state] = ctx;
  onMount(() => {
    props.onReady(ctx);
  });
  return (
    <MainLayoutPropsProvider
      activeBoardId={() => null}
      activeProjectId={() => null}
      createMemoryOpen={() => false}
      setCreateMemoryOpen={() => undefined}
      currentRepo={() => null}
      canvas={() => emptyCanvasLink()}
      fallbackScreen={() => state.screen}
    >
      <RouterLocationSync />
      <div class="flex h-screen w-screen flex-col overflow-hidden">
        <main class="flex min-h-0 flex-1 overflow-hidden">
          <AppScreenOutlet />
        </main>
        <FooterBar repoPath="" issueCount={0} />
      </div>
    </MainLayoutPropsProvider>
  );
}

describe('FooterLatticeControls & optional live route integration', () => {
  beforeEach(() => {
    resetRouteLatticeStoreForTest('overview');
  });

  afterEach(() => {
    resetRouteLatticeStoreForTest('overview');
  });

  it('defaults to Classic route mode with compact Footer toggle, enables Lattice on demand, handles nested teardown & zoom, and exits cleanly', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalRoot = rootRoute.options.component;
    let capturedCtx: AppCtx | undefined;

    await fabrikRouter.navigate({ to: '/$screen', params: { screen: 'overview' }, search: {} });
    rootRoute.update({
      component: () => (
        <AppProvider>
          <RouteFooterHarness
            onReady={(ctx) => {
              capturedCtx = ctx;
            }}
          />
        </AppProvider>
      ),
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <RouterProvider router={fabrikRouter} />, host);

    try {
      await Promise.resolve();
      expect(capturedCtx).toBeDefined();

      // Default Classic mode: only the opt-in Lattice toggle is shown, no LatticeWorkspace wrapper
      const toggleBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="footer-lattice-toggle"]',
      );
      expect(toggleBtn).not.toBeNull();
      expect(toggleBtn?.getAttribute('aria-pressed')).toBe('false');
      expect(host.querySelector('[data-testid="lattice-workspace"]')).toBeNull();
      expect(host.querySelector('[data-testid="footer-zoom-mode"]')).toBeNull();

      // Classic ScreenPane uses bounded flex-col h-full for scrolling and Canvas height
      const classicPane = host.querySelector<HTMLElement>('[data-screen-pane="overview"]');
      expect(classicPane?.classList.contains('flex-col')).toBe(true);
      expect(classicPane?.classList.contains('h-full')).toBe(true);

      // Clicking Lattice toggle in Footer enables Fractal Workspace mode
      toggleBtn?.click();
      for (
        let i = 0;
        i < 20 && host.querySelector('[data-testid="lattice-workspace"]') === null;
        i += 1
      ) {
        await new Promise((r) => setTimeout(r, 10));
      }
      expect(toggleBtn?.getAttribute('aria-pressed')).toBe('true');
      expect(host.querySelector('[data-testid="lattice-workspace"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="lattice-zoom-breadcrumbs"]')).toBeNull();

      // Verify slot container has flex-col h-full for inner scrollability & Canvas sizing
      const slotEl = host.querySelector<HTMLElement>('[data-lattice-slot]');
      expect(slotEl?.classList.contains('flex-col')).toBe(true);
      expect(slotEl?.classList.contains('h-full')).toBe(true);

      // Zoom mode toggle in footer flips between Snap (focus) and Free
      const zoomModeBtn = host.querySelector<HTMLButtonElement>('[data-testid="footer-zoom-mode"]');
      expect(zoomModeBtn?.textContent).toContain('Snap');
      zoomModeBtn?.click();
      await Promise.resolve();
      expect(zoomModeBtn?.textContent).toContain('Free');
      zoomModeBtn?.click();
      await Promise.resolve();
      expect(zoomModeBtn?.textContent).toContain('Snap');

      // Nested splits + teardown back to single route must clean up without errors
      const routeLattice = useRouteLatticeStore();
      routeLattice.splitScreen('tasks', 'right');
      routeLattice.splitScreen('memory', 'bottom');
      await Promise.resolve();
      expect(routeLattice.panelCount()).toBe(3);

      // Zoom a split panel via panel Zoom button -> appears in FooterBar only
      const primaryPanel = host.querySelector<HTMLElement>('[data-lattice-panel]');
      primaryPanel?.querySelector<HTMLButtonElement>('button[aria-label="Zoom panel"]')?.click();
      await Promise.resolve();
      expect(host.querySelector('[data-testid="lattice-zoom-breadcrumbs"]')).toBeNull();
      expect(host.querySelector('[data-testid="footer-zoom-trail"]')).not.toBeNull();

      // Footer Reset exits zoom cleanly
      host
        .querySelector<HTMLButtonElement>(
          '[data-testid="footer-zoom-trail"] button[aria-label="Reset zoom"]',
        )
        ?.click();
      await Promise.resolve();
      expect(host.querySelector('[data-testid="footer-zoom-trail"]')).toBeNull();

      // Resetting nested split back to single route + toggling Clean Single View
      routeLattice.resetLayout('overview');
      await Promise.resolve();
      expect(routeLattice.panelCount()).toBe(1);
      routeLattice.toggleHideSingleHeader();
      await Promise.resolve();
      expect(host.querySelector('[data-lattice-tabbar]')).toBeNull();

      // Exiting Lattice mode via Footer toggle returns cleanly to Classic single-route outlet
      toggleBtn?.click();
      await Promise.resolve();
      expect(toggleBtn?.getAttribute('aria-pressed')).toBe('false');
      expect(host.querySelector('[data-testid="lattice-workspace"]')).toBeNull();
      expect(host.querySelector('[data-screen-pane="overview"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
      rootRoute.update({ component: originalRoot });
    }
  }, 20_000);
});
