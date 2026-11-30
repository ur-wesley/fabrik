import { describe, expect, it } from 'bun:test';
import { onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { RouterProvider, rootRouteId } from '@tanstack/solid-router';
import { AppProvider, useAppContext } from '../context/app-context';
import { fabrikRouter } from '../router';
import { RouterLocationSync } from './router-sync';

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
});
