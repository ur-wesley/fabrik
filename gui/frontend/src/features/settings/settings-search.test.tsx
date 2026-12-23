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
import { resetProviderVersionsStoreForTest } from './provider-versions-store';
import {
  buildSettingsSearchCatalog,
  countMatchesBySection,
  findHighlightRanges,
  matchesSearchQuery,
} from './settings-search';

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

describe('settings-search pure helpers', () => {
  it('matches single and multi-token queries case-insensitively', () => {
    expect(matchesSearchQuery('', 'Default editor')).toBe(true);
    expect(matchesSearchQuery('   ', 'Default editor')).toBe(true);
    expect(matchesSearchQuery('EDITOR', 'Default editor', 'Open file links')).toBe(true);
    expect(matchesSearchQuery('default links', 'Default editor', 'Open file links')).toBe(true);
    expect(matchesSearchQuery('default missing', 'Default editor', 'Open file links')).toBe(false);
  });

  it('computes non-overlapping highlight segments preserving original case', () => {
    const ranges = findHighlightRanges('Default Directory Access', 'dir acc');
    expect(ranges).toEqual([
      { start: 0, end: 8, match: false },
      { start: 8, end: 11, match: true },
      { start: 11, end: 18, match: false },
      { start: 18, end: 21, match: true },
      { start: 21, end: 24, match: false },
    ]);

    const merged = findHighlightRanges('abcdef', 'abc bcd');
    expect(merged).toEqual([
      { start: 0, end: 4, match: true },
      { start: 4, end: 6, match: false },
    ]);

    const phrase = findHighlightRanges('Claude Sonnet 4', 'Sonnet 4');
    expect(phrase).toEqual([
      { start: 0, end: 7, match: false },
      { start: 7, end: 15, match: true },
    ]);
  });

  it('indexes settings across every section and counts matches per section', () => {
    const catalog = buildSettingsSearchCatalog({
      config: createDefaultCanvasConfig(),
      discovery: null,
      cliStatus: null,
      openTabs: [],
      recentRepos: [],
      hotkeyFormat: () => 'Ctrl+K',
    });

    const counts = countMatchesBySection(catalog, 'volume');
    expect(counts.notifications).toBeGreaterThan(0);
    expect(counts.workspace).toBe(0);

    const binaryCounts = countMatchesBySection(catalog, 'binary');
    expect(binaryCounts.cli).toBeGreaterThan(0);
    expect(binaryCounts.provider).toBeGreaterThan(0);

    const shortcutCounts = countMatchesBySection(catalog, 'Command Palette');
    expect(shortcutCounts.shortcuts).toBeGreaterThan(0);

    const aboutCounts = countMatchesBySection(catalog, 'caveman trim2');
    expect(aboutCounts.about).toBeGreaterThan(0);

    const rtkCounts = countMatchesBySection(catalog, 'rtk');
    expect(rtkCounts.cli).toBeGreaterThan(0);
    expect(rtkCounts.about).toBeGreaterThan(0);

    const projectCounts = countMatchesBySection(catalog, 'sync branch');
    expect(projectCounts.project).toBeGreaterThan(0);

    const ditherCounts = countMatchesBySection(catalog, 'dither');
    expect(ditherCounts.workspace).toBeGreaterThan(0);

    const themeCounts = countMatchesBySection(catalog, 'theme');
    expect(themeCounts.workspace).toBeGreaterThan(0);

    const accentCounts = countMatchesBySection(catalog, 'accent');
    expect(accentCounts.workspace).toBeGreaterThan(0);

    const transparencyCounts = countMatchesBySection(catalog, 'transparency');
    expect(transparencyCounts.workspace).toBeGreaterThan(0);

    const ligaturesCounts = countMatchesBySection(catalog, 'ligatures');
    expect(ligaturesCounts.workspace).toBeGreaterThan(0);

    const densityCounts = countMatchesBySection(catalog, 'density');
    expect(densityCounts.workspace).toBeGreaterThan(0);

    for (const query of ['t3', 't3code', 'engine', 't3 home', 't3 binary']) {
      expect(countMatchesBySection(catalog, query).provider).toBeGreaterThan(0);
    }

    for (const query of ['t3 mcp wiring', 'mcp gateway']) {
      expect(countMatchesBySection(catalog, query).cli).toBeGreaterThan(0);
    }
  });
});

describe('SettingsView search and highlight integration', () => {
  beforeEach(() => {
    resetSettingsConfigStoreForTest();
    resetProviderVersionsStoreForTest();
  });

  afterEach(() => {
    resetSettingsConfigStoreForTest();
    resetProviderVersionsStoreForTest();
  });

  it('searches across settings, highlights matches, shows section counts, jumps, and clears', async () => {
    const win = globalThis as { scrollTo?: (opts?: unknown) => void };
    if (typeof win.scrollTo !== 'function') {
      win.scrollTo = () => {};
    }

    const sEditors = spyOn(api, 'detectEditors').mockImplementation(() => okResult([]));
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() =>
      okResult(createDefaultCanvasConfig()),
    );
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
      okResult([
        {
          provider: 'opencode',
          binary: 'opencode',
          enabled: true,
          is_default: true,
          default_model: 'gpt-5',
          thinking_enabled: true,
          thinking_level: 'auto',
          model_access: 'all',
          total_models_count: 1,
          available_models: [{ id: 'gpt-5', label: 'GPT-5' }],
          installed: true,
          version: '1.0',
          models_count: 1,
          fallback: false,
          capabilities: {
            queued_messages: true,
            active_steering: true,
            interrupt_turn: true,
            interactive_ask: true,
            interactive_questions: true,
            native_fork: false,
            compact: true,
            non_code_tool_boundary: true,
            strong_terminal_status: false,
            resume_session: true,
          },
        },
        {
          provider: 'cursor',
          binary: 'cursor-agent',
          enabled: true,
          is_default: false,
          default_model: 'sonnet-4',
          thinking_enabled: true,
          thinking_level: 'auto',
          model_access: 'all',
          total_models_count: 1,
          available_models: [{ id: 'sonnet-4', label: 'Sonnet 4' }],
          installed: true,
          version: '1.0',
          models_count: 1,
          fallback: false,
          capabilities: {
            queued_messages: true,
            active_steering: true,
            interrupt_turn: true,
            interactive_ask: true,
            interactive_questions: true,
            native_fork: false,
            compact: true,
            non_code_tool_boundary: true,
            strong_terminal_status: false,
            resume_session: true,
          },
        },
      ]),
    );
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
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
      to: '/settings/$section',
      params: { section: 'workspace' },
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
      const searchInput = host.querySelector<HTMLInputElement>(
        'input[aria-label="Search settings"]',
      );
      expect(searchInput).not.toBeNull();
      expect(searchInput?.hasAttribute('data-search-input')).toBe(true);
      if (searchInput === null) return;

      // 1. Search for "separator" in current Workspace section -> highlights <mark> and row
      searchInput.value = 'separator';
      searchInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      await Promise.resolve();

      const marks = [...host.querySelectorAll('mark')];
      expect(marks.some((m) => m.textContent?.toLowerCase() === 'separator')).toBe(true);
      expect(host.querySelectorAll('[data-search-match="true"]').length).toBeGreaterThan(0);
      expect(
        host.querySelector('[data-testid="settings-nav-count-workspace"]')?.textContent?.trim(),
      ).toBe('1');

      expect(
        host.querySelector('[data-testid="settings-search-summary"]')?.textContent?.trim(),
      ).toBe('1 of 1');
      host.querySelector<HTMLButtonElement>('[aria-label="Focus matched setting"]')?.click();
      expect(host.querySelector('[data-search-active]')?.contains(document.activeElement)).toBe(
        true,
      );
      searchInput.value = 'appearance';
      searchInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      const active = () => host.querySelector('[data-search-active]');
      const first = active();
      expect(first).not.toBeNull();
      host.querySelector<HTMLButtonElement>('[aria-label="Next match"]')?.click();
      expect(active()).not.toBe(first);
      expect(
        host.querySelector('[data-testid="settings-search-summary"]')?.textContent?.trim(),
      ).toStartWith('2 of ');
      searchInput.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'Enter',
          shiftKey: true,
          bubbles: true,
          cancelable: true,
        }),
      );
      expect(active()).toBe(first);
      expect(document.activeElement).toBe(searchInput);
      // 2. Search for "volume" (only in Sounds & Alerts) while on Workspace -> shows jump banner
      searchInput.value = 'volume';
      searchInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      await Promise.resolve();

      const jumpBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="settings-search-jump-notifications"]',
      );
      expect(jumpBtn).not.toBeNull();
      searchInput.focus();
      searchInput.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
      );
      expect(await waitForSelector(host, '[data-testid="settings-notifications"]')).not.toBeNull();
      expect(
        await waitForSelector(host, '[data-settings-pane="notifications"] [data-search-active]'),
      ).not.toBeNull();
      expect(document.activeElement).toBe(searchInput);
      expect(
        host.querySelector('[data-settings-pane="workspace"] [data-search-active]'),
      ).toBeNull();
      const notifMarks = [...host.querySelectorAll('[data-testid="settings-notifications"] mark')];
      expect(notifMarks.some((m) => m.textContent?.toLowerCase() === 'volume')).toBe(true);

      // 3. Search for "Extra CLI args" and jump to Providers -> auto-expands CLI & Environment
      searchInput.value = 'Extra CLI args';
      searchInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      const provJumpBtn = (await waitForSelector(
        host,
        '[data-testid="settings-search-jump-provider"]',
      )) as HTMLButtonElement | null;
      expect(provJumpBtn).not.toBeNull();
      provJumpBtn?.click();
      expect(await waitForSelector(host, '[data-testid="settings-providers"]')).not.toBeNull();
      await new Promise((r) => setTimeout(r, 30));
      const cliToggle = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Toggle CLI settings"]',
      );
      expect(cliToggle?.getAttribute('aria-expanded')).toBe('true');

      // 4. Search for "Sonnet 4" -> switches provider tab to Grok Build and highlights model
      searchInput.value = 'Sonnet 4';
      searchInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      await new Promise((r) => setTimeout(r, 30));
      const cursorTab = host.querySelector<HTMLButtonElement>(
        '[role="tab"][aria-label="Grok Build"]',
      );
      expect(cursorTab?.getAttribute('aria-selected')).toBe('true');
      expect(
        [...host.querySelectorAll('[data-testid="settings-providers"] mark')].some((m) =>
          m.textContent?.includes('Sonnet 4'),
        ),
      ).toBe(true);

      // 5. Search for "caveman" -> jumps to About and highlights Caveman (trim2)
      searchInput.value = 'caveman';
      searchInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      const aboutJumpBtn = (await waitForSelector(
        host,
        '[data-testid="settings-search-jump-about"]',
      )) as HTMLButtonElement | null;
      expect(aboutJumpBtn).not.toBeNull();
      aboutJumpBtn?.click();
      expect(await waitForSelector(host, '[data-testid="settings-about"]')).not.toBeNull();
      expect(
        [...host.querySelectorAll('[data-testid="settings-about"] mark')].some((m) =>
          m.textContent?.toLowerCase().includes('caveman'),
        ),
      ).toBe(true);

      // 6. Clear search via Escape key inside search input
      searchInput.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }),
      );
      await Promise.resolve();
      expect(searchInput.value).toBe('');
      expect(host.querySelectorAll('mark').length).toBe(0);
    } finally {
      dispose();
      host.remove();
      rootRoute.update({ component: originalComponent });
      sEditors.mockRestore();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sCli.mockRestore();
    }
  }, 15_000);
});
