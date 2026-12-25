import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { RouterProvider, rootRouteId } from '@tanstack/solid-router';
import { onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppScreenOutlet } from '../../app-screen-outlet';
import { AppProvider, useAppContext } from '../../context/app-context';
import { MainLayoutPropsProvider } from '../../context/main-layout-props';
import { api } from '../../lib/api';
import { RouterLocationSync } from '../../lib/router-sync';
import { fabrikRouter } from '../../router';
import { emptyCanvasLink } from '../../types/canvas';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from './settings-config-store';

type AppCtx = ReturnType<typeof useAppContext>;

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

async function waitForSelector(
  root: ParentNode,
  selector: string,
  timeoutMs = 1500,
): Promise<Element | null> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const found = root.querySelector(selector);
    if (found !== null) {
      return found;
    }
    await new Promise((r) => setTimeout(r, 15));
  }
  return root.querySelector(selector);
}

/** Clicks a section in the sidebar. A badge may follow the label, such as "About 1" when an update is available. */
function clickNav(root: ParentNode, label: string): void {
  const buttons = root.querySelectorAll<HTMLButtonElement>(
    'nav[aria-label="Settings sections"] button',
  );
  const button = [...buttons].find((btn) => btn.textContent?.trim().startsWith(label));
  if (button === undefined) {
    throw new Error(`No settings section named ${label}`);
  }
  button.click();
}

function SettingsHarness(props: { onReady: (ctx: AppCtx) => void }) {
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
      <div class="flex min-h-0 flex-1 overflow-hidden">
        <AppScreenOutlet />
      </div>
    </MainLayoutPropsProvider>
  );
}

describe('Settings subroutes and UX cleanup', () => {
  beforeEach(() => {
    resetSettingsConfigStoreForTest();
  });

  afterEach(() => {
    resetSettingsConfigStoreForTest();
  });

  it('routes /settings to /settings/workspace, normalizes /settings/providers, and removes Health and Runtime', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const sEditors = spyOn(api, 'detectEditors').mockImplementation(() => okResult([]));
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() =>
      okResult(createDefaultCanvasConfig()),
    );
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sCli = spyOn(api, 'checkCLI').mockImplementation(() =>
      okResult({
        status: 'ok',
        gui_version: '2.1.0',
        cli_version: '2.1.0',
        resolved_path: '/usr/local/bin/fabrik',
        source: 'path',
        supports_mcp: true,
        supports_snapshot: true,
        managed_install_path: '~/.fabrik/bin/fabrik',
        custom_path: '',
        attempted_paths: [],
      }),
    );

    const ctxHolder: { current?: AppCtx } = {};
    const rootRoute = fabrikRouter.routesById[rootRouteId];
    const originalComponent = rootRoute.options.component;

    await fabrikRouter.navigate({
      to: '/settings',
      search: {},
    });

    rootRoute.update({
      component: () => (
        <AppProvider>
          <SettingsHarness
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
      expect(await waitForSelector(host, '[data-testid="settings-workspace"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/workspace');
      expect(host.textContent?.includes('Health')).toBe(false);
      expect(host.textContent?.includes('Runtime')).toBe(false);
      expect(host.querySelector('[data-testid="settings-diagnostics"]')).toBeNull();
      expect(host.querySelector('[data-testid="settings-runtime"]')).toBeNull();

      const workspacePane = host.querySelector('[data-testid="settings-workspace"]');
      clickNav(host, 'Project');
      expect(await waitForSelector(host, '[data-testid="settings-project"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/project');

      // Alias /settings/providers normalizes to /settings/provider.
      await fabrikRouter.navigate({
        to: '/settings/$section',
        params: { section: 'providers' as never },
        search: {},
      });
      expect(await waitForSelector(host, '[data-testid="settings-providers"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/provider');

      // Switching via sidebar buttons updates subroute URL and active pane.
      clickNav(host, 'CLI & MCP');
      expect(await waitForSelector(host, '[data-testid="settings-cli"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/cli');
      // A visited pane stays mounted (hidden), so returning to it never rebuilds its subtrees.
      expect(host.querySelector('[data-testid="settings-workspace"]')).toBe(workspacePane);
      expect(host.querySelector('[data-testid="settings-project"]')).not.toBeNull();

      clickNav(host, 'Build & Agents');
      expect(await waitForSelector(host, '[data-testid="settings-orchestration"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/orchestration');

      clickNav(host, 'Decision Models');
      expect(await waitForSelector(host, '[data-testid="settings-decision"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/decision');

      clickNav(host, 'Sounds & Alerts');
      expect(await waitForSelector(host, '[data-testid="settings-notifications"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/notifications');

      clickNav(host, 'Shortcuts');
      expect(await waitForSelector(host, '[data-testid="settings-shortcuts"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/shortcuts');

      clickNav(host, 'About');
      expect(await waitForSelector(host, '[data-testid="settings-about"]')).not.toBeNull();
      expect(fabrikRouter.state.location.pathname).toBe('/settings/about');
    } finally {
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
      sEditors.mockRestore();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sCli.mockRestore();
    }
  });
});
