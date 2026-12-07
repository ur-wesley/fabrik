import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { onMount, type JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { RouterProvider, rootRouteId } from '@tanstack/solid-router';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppProvider, useAppContext } from './index';
import { HeaderBar } from '../../features/workspace/header-bar';
import { api } from '../../lib/api';
import { RouterLocationSync } from '../../lib/router-sync';
import { isRouterSyncMuted } from '../../lib/router-sync-mute';
import { createAppRouteNavigator } from './use-app-route-nav';
import { emptyCanvasLink } from '../../types/canvas';
import type { Screen } from '../../types/workspace';
import { fabrikRouter } from '../../router';

type AppCtx = ReturnType<typeof useAppContext>;

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function NavHarness(props: { readonly onReady: (ctx: AppCtx) => void }) {
  const ctx = useAppContext();
  onMount(() => {
    props.onReady(ctx);
  });
  return (
    <div>
      <RouterLocationSync />
      <HeaderBar />
    </div>
  );
}

describe('Header Back and Forward navigation integration', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  afterEach(() => {
    window.localStorage.clear();
  });

  it('tracks screens, settings sections, coalesced canvas jumps, repo switches, and shortcuts via header Back/Forward buttons', async () => {
    const sFabrik = spyOn(api, 'isFabrikRepo').mockImplementation(() => okResult(true));
    const sGit = spyOn(api, 'isGitRepo').mockImplementation(() => okResult(true));
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const ctxHolder: { current?: AppCtx } = {};
    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalComponent = rootRoute.options.component;

    await fabrikRouter.navigate({
      to: '/$screen',
      params: { screen: 'overview' },
      search: {},
    });

    rootRoute.update({
      component: () => (
        <AppProvider>
          <NavHarness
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
      await Promise.resolve();
      await Promise.resolve();
      const ctx = ctxHolder.current;
      expect(ctx).toBeDefined();
      if (!ctx) return;
      const [state, actions] = ctx;

      const backBtn = (): HTMLButtonElement => {
        const el = host.querySelector<HTMLButtonElement>('button[aria-label="Navigate back"]');
        if (el === null) throw new Error('missing Navigate back button');
        return el;
      };
      const fwdBtn = (): HTMLButtonElement => {
        const el = host.querySelector<HTMLButtonElement>('button[aria-label="Navigate forward"]');
        if (el === null) throw new Error('missing Navigate forward button');
        return el;
      };

      expect(backBtn().disabled).toBe(true);
      expect(fwdBtn().disabled).toBe(true);

      // 1. Navigate via primary nav buttons in HeaderBar
      const navBtn = (label: string): HTMLButtonElement => {
        const el = Array.from(host.querySelectorAll('nav button')).find(
          (b) => b.textContent?.includes(label) || b.getAttribute('aria-label') === label,
        ) as HTMLButtonElement | undefined;
        if (el === undefined) throw new Error(`missing nav button ${label}`);
        return el;
      };

      // Subroute navigation within Overview (/overview -> /overview/wiki)
      actions.openOverview?.('wiki');
      expect(state.screen).toBe('overview');
      expect(state.overviewSubroute).toBe('wiki');
      expect(fabrikRouter.state.location.pathname).toBe('/overview/wiki');
      expect(state.backLabel).toBe('Overview');

      backBtn().click();
      expect(state.screen).toBe('overview');
      expect(state.overviewSubroute).toBe('code');
      expect(fabrikRouter.state.location.pathname).toBe('/overview');
      expect(state.forwardLabel).toBe('Overview · Wiki');

      fwdBtn().click();
      expect(state.screen).toBe('overview');
      expect(state.overviewSubroute).toBe('wiki');
      expect(fabrikRouter.state.location.pathname).toBe('/overview/wiki');

      await Promise.resolve();
      navBtn('Tasks').click();
      expect(state.screen).toBe('tasks');
      expect(backBtn().disabled).toBe(false);
      expect(fwdBtn().disabled).toBe(true);
      expect(state.backLabel).toBe('Overview · Wiki');

      // Wait a microtask to separate turns, then switch to Settings and Settings sections
      await Promise.resolve();
      navBtn('Settings').click();
      expect(state.screen).toBe('settings');
      expect(state.backLabel).toBe('Tasks');

      await Promise.resolve();
      actions.openSettings('cli');
      expect(state.settingsSection).toBe('cli');
      expect(state.backLabel).toBe('Settings · Workspace');

      // Go back via HeaderBar Back button
      backBtn().click();
      expect(state.screen).toBe('settings');
      expect(state.settingsSection).toBe('workspace');
      expect(fwdBtn().disabled).toBe(false);
      expect(state.forwardLabel).toBe('Settings · CLI & MCP');

      backBtn().click();
      expect(state.screen).toBe('tasks');
      expect(state.forwardLabel).toBe('Settings · Workspace');

      // Go forward via HeaderBar Forward button
      fwdBtn().click();
      expect(state.screen).toBe('settings');
      expect(state.settingsSection).toBe('workspace');
      expect(state.forwardLabel).toBe('Settings · CLI & MCP');

      // Branching history clears forward stack
      await Promise.resolve();
      navBtn('Memory').click();
      expect(state.screen).toBe('memory');
      expect(fwdBtn().disabled).toBe(true);
      expect(state.backLabel).toBe('Settings · Workspace');

      // Same-turn navigateCanvas + setScreen coalesces into a single step
      await Promise.resolve();
      actions.navigateCanvas({ sub: 'gantt', boardId: 'cb-1', thoughtId: 'ct-1' });
      actions.setScreen('graph');
      expect(state.screen).toBe('graph');
      expect(state.canvas.sub).toBe('gantt');
      expect(state.backLabel).toBe('Memory');

      backBtn().click();
      expect(state.screen).toBe('memory');
      fwdBtn().click();
      expect(state.screen).toBe('graph');
      expect(state.canvas.sub).toBe('gantt');
      expect(state.canvas.thoughtId).toBe('ct-1');

      // openEntity + repo switch preserves navTarget on Back
      await Promise.resolve();
      actions.setCurrentRepo('/repo/alpha');
      await Promise.resolve();
      await actions.openEntity({ kind: 'issue', id: 'f-1234' });
      expect(state.screen).toBe('tasks');
      expect(state.navTarget.issueId).toBe('f-1234');

      await Promise.resolve();
      actions.setCurrentRepo('/repo/beta');
      expect(state.currentRepo).toBe('/repo/beta');
      expect(state.navTarget.issueId).toBeNull();

      // Mouse button 3 goes back to /repo/alpha with navTarget intact!
      window.dispatchEvent(new window.MouseEvent('mouseup', { button: 3 }));
      expect(state.currentRepo).toBe('/repo/alpha');
      expect(state.screen).toBe('tasks');
      expect(state.navTarget.issueId).toBe('f-1234');

      // Mouse button 4 goes forward to /repo/beta!
      window.dispatchEvent(new window.MouseEvent('mouseup', { button: 4 }));
      expect(state.currentRepo).toBe('/repo/beta');
    } finally {
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
      sFabrik.mockRestore();
      sGit.mockRestore();
    }
  }, 15_000);
});

function BareHarness(props: { readonly onReady: (ctx: AppCtx) => void }): JSX.Element {
  const ctx = useAppContext();
  onMount(() => {
    props.onReady(ctx);
  });
  return <RouterLocationSync />;
}

async function settle(times = 6): Promise<void> {
  for (let i = 0; i < times; i += 1) {
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function withRenderedApp(screen: Screen, run: (ctx: AppCtx) => Promise<void>): Promise<void> {
  const win = globalThis as { scrollTo?: (opts?: unknown) => void };
  if (typeof win.scrollTo !== 'function') {
    win.scrollTo = () => {};
  }
  await fabrikRouter.navigate({ to: '/$screen', params: { screen }, search: {} });
  const ctxHolder: { current?: AppCtx } = {};
  const rootRoute = fabrikRouter.routesById[rootRouteId];
  const originalComponent = rootRoute.options.component;
  rootRoute.update({
    component: () => (
      <AppProvider>
        <BareHarness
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
    await settle(2);
    const ctx = ctxHolder.current;
    if (ctx === undefined) {
      throw new Error('app context did not mount');
    }
    await run(ctx);
  } finally {
    dispose();
    host.remove();
    rootRoute.update({ component: originalComponent });
  }
}

describe('router sync mute span and rapid navigation guards', () => {
  it('holds router sync muted across the async commit of setScreen', async () => {
    await withRenderedApp('overview', async ([state, actions]) => {
      expect(isRouterSyncMuted()).toBe(false);
      actions.setScreen('tasks');
      // The mute must survive the async router commit, not just the synchronous call.
      expect(isRouterSyncMuted()).toBe(true);
      await settle();
      expect(isRouterSyncMuted()).toBe(false);
      expect(state.screen).toBe('tasks');
      expect(fabrikRouter.state.location.pathname).toBe('/tasks');
    });
  }, 15_000);

  it('settles rapid A -> B -> C navigation on C without a stale overwrite', async () => {
    await withRenderedApp('overview', async ([state, actions]) => {
      actions.setScreen('tasks');
      actions.setScreen('memory');
      actions.setScreen('chats');
      await settle();
      expect(state.screen).toBe('chats');
      expect(fabrikRouter.state.location.pathname).toBe('/chats');
      expect(isRouterSyncMuted()).toBe(false);
    });
  }, 15_000);

  it('re-asserts the newest destination when a superseded navigation resolves late', async () => {
    const navigator = createAppRouteNavigator({
      getCurrentRepo: () => null,
      dropDrawerOpen: () => false,
      canvasLink: () => emptyCanvasLink(),
      overviewSubroute: () => 'code',
      settingsSection: () => 'workspace',
    });
    // Land on /tasks first so the stale commit below is the location that currently shows.
    await fabrikRouter.navigate({ to: '/$screen', params: { screen: 'tasks' }, search: {} });
    const targets: string[] = [];
    const releases: (() => void)[] = [];
    const spy = spyOn(fabrikRouter, 'navigate').mockImplementation((options) => {
      const opts = options as { to?: string; params?: { screen?: string } };
      if (opts.to !== '/$screen') {
        throw new Error('unexpected route ' + (opts.to ?? ''));
      }
      targets.push(opts.params?.screen ?? '');
      return new Promise<void>((resolve) => {
        releases.push(resolve);
      });
    });
    try {
      const stale = navigator.navigateScreenRoute('tasks');
      const newest = navigator.navigateScreenRoute('memory');
      expect(targets).toEqual(['tasks', 'memory']);
      // Newest navigation commits first, the superseded one only afterwards.
      releases[1]?.();
      await settle(1);
      releases[0]?.();
      await settle(1);
      expect(targets).toEqual(['tasks', 'memory', 'memory']);
      releases[2]?.();
      await Promise.all([stale, newest]);
      expect(isRouterSyncMuted()).toBe(false);
    } finally {
      spy.mockRestore();
    }
  }, 15_000);
});
