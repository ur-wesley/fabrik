import { afterEach, beforeEach, describe, expect, it } from 'bun:test';
import { onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { STORAGE_OVERVIEW_LAYOUT_KEY } from '../../core/constants';
import { AppProvider, useAppContext } from '../../context/app-context';
import { resetOverviewLayoutStoreForTest, useOverviewLayoutStore } from './overview-layout-store';
import { OverviewView } from './overview-view';

type AppCtx = ReturnType<typeof useAppContext>;

function OverviewHarness(props: { readonly onReady: (ctx: AppCtx) => void }) {
  const ctx = useAppContext();
  onMount(() => {
    props.onReady(ctx);
  });
  return (
    <div class="flex h-screen w-screen flex-col overflow-hidden">
      <OverviewView />
    </div>
  );
}

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
}

async function waitUntil(cond: () => boolean, timeoutMs = 3000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!cond()) {
    if (Date.now() > deadline) {
      throw new Error('waitUntil timed out');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('Overview configurable sections & layout modes', () => {
  beforeEach(() => {
    localStorage.clear();
    resetOverviewLayoutStoreForTest();
  });

  afterEach(() => {
    localStorage.clear();
    resetOverviewLayoutStoreForTest();
  });

  it('orders files before docs before tasks in classic mode and persists config changes', () => {
    const store = useOverviewLayoutStore();
    expect(store.mode()).toBe('classic');
    expect(store.classicSections().length).toBe(10);
    expect(store.classicSections().every((s) => s.visible)).toBe(true);
    expect(store.classicSections().find((s) => s.id === 'git')?.column).toBe('side');
    expect(
      store
        .classicSections()
        .filter((s) => s.column === 'main')
        .map((s) => s.id),
    ).toEqual(['files', 'docs', 'tasks']);

    store.toggleSectionVisibility('about');
    expect(store.classicSections().find((s) => s.id === 'about')?.visible).toBe(false);
    expect(localStorage.getItem(STORAGE_OVERVIEW_LAYOUT_KEY)).not.toBeNull();

    store.setSectionColumn('issues', 'main');
    expect(store.classicSections().find((s) => s.id === 'issues')?.column).toBe('main');

    const beforeIds = store.classicSections().map((s) => s.id);
    const docsIdx = beforeIds.indexOf('docs');
    store.moveSectionOrder('docs', -1);
    const afterIds = store.classicSections().map((s) => s.id);
    expect(afterIds[docsIdx - 1]).toBe('docs');

    store.applyPreset('focus-code');
    expect(store.mode()).toBe('lattice');

    store.applyPreset('focus-ops');
    expect(store.mode()).toBe('lattice');

    store.resetConfig();
    expect(store.mode()).toBe('classic');
    expect(store.classicSections().every((s) => s.visible)).toBe(true);
  });

  it('renders Customize popover in OverviewHero and switches Classic grid config & Interactive Splits live', async () => {
    let capturedCtx: AppCtx | undefined;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <OverviewHarness
            onReady={(ctx) => {
              capturedCtx = ctx;
            }}
          />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      expect(capturedCtx).toBeDefined();
      capturedCtx?.[1].setCurrentRepo('/test/repo');
      capturedCtx?.[1].openOverview?.('code');
      await waitUntil(
        () =>
          host.querySelector('[aria-label="Repository files"]') !== null &&
          host.querySelector('[aria-label="Markdown document reader"]') !== null,
      );

      // Default Classic mode places Repository files before Markdown document reader alongside About rail
      const filesEl = host.querySelector('[aria-label="Repository files"]');
      const docsEl = host.querySelector('[aria-label="Markdown document reader"]');
      expect(filesEl).not.toBeNull();
      expect(docsEl).not.toBeNull();
      if (filesEl !== null && docsEl !== null) {
        expect(
          (filesEl.compareDocumentPosition(docsEl) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0,
        ).toBe(true);
      }
      const sideAside = host.querySelector<HTMLElement>('[aria-label="About repository"]');
      expect(sideAside).not.toBeNull();
      expect(sideAside?.textContent).toContain('About');
      expect(sideAside?.textContent).toContain('Issues');

      // Open Customize popover
      const trigger = host.querySelector<HTMLButtonElement>(
        '[data-testid="overview-customize-trigger"]',
      );
      expect(trigger).not.toBeNull();
      trigger?.click();
      await flushUi();

      // Toggle 'about' section off in Classic Grid
      const toggleAbout = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-section-toggle-about"]',
      );
      expect(toggleAbout).not.toBeNull();
      toggleAbout?.click();
      await flushUi();
      expect(host.querySelector('[aria-label="About repository"]')?.textContent).not.toContain(
        'About',
      );

      // Move 'issues' from Side to Main column
      const moveIssuesCol = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-section-col-issues"]',
      );
      expect(moveIssuesCol?.textContent?.trim()).toBe('Side');
      moveIssuesCol?.click();
      await flushUi();
      const updatedIssuesCol = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-section-col-issues"]',
      );
      expect(updatedIssuesCol?.textContent?.trim()).toBe('Main');
      expect(host.querySelector('[aria-label="About repository"]')?.textContent).not.toContain(
        'Issues',
      );

      // Switch to Interactive Splits (Lattice) mode — Customize popover remains open
      const latticeModeBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-mode-lattice"]',
      );
      expect(latticeModeBtn).not.toBeNull();
      latticeModeBtn?.click();
      // The lattice is code-split, so its workspace appears once the module has loaded.
      await waitUntil(() => host.querySelector('[data-testid="lattice-workspace"]') !== null);
      expect(host.querySelector('[data-testid="lattice-workspace"]') !== null).toBe(true);
      const latticeHeader = host.querySelector('header');
      expect(latticeHeader?.classList.contains('surface-subheader')).toBe(true);
      expect(latticeHeader?.classList.contains('chrome-header')).toBe(false);
      expect(latticeHeader?.classList.contains('shrink-0')).toBe(true);
      expect(latticeHeader?.classList.contains('sticky')).toBe(false);

      // Every mounted section slot wrapper is scrollable (block overflow-y-auto) and Portal wrapper preserves flex height
      const docsRoot = host.querySelector(
        '[data-lattice-slot="ov-tabs-docs"] [data-lattice-view-root="docs"]',
      );
      expect(docsRoot !== null).toBe(true);
      expect(docsRoot?.firstElementChild?.classList.contains('flex-1')).toBe(true);
      const scrollBox = docsRoot?.querySelector('.overflow-y-auto');
      expect(scrollBox !== null).toBe(true);
      expect(scrollBox?.classList.contains('flex-col')).toBe(false);

      // Switching a tab inside Interactive Splits keeps active slot content mounted (never wiped to staging)
      const tasksTab = host.querySelector<HTMLElement>('[data-lattice-tab="tasks"]');
      expect(tasksTab !== null).toBe(true);
      tasksTab?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
      await flushUi();
      expect(
        host.querySelector(
          '[data-lattice-slot="ov-tabs-docs"] [data-lattice-view-root="tasks"]',
        ) !== null,
      ).toBe(true);
      expect(
        host.querySelector(
          '[data-lattice-slot="ov-tabs-main"] [data-lattice-view-root="files"]',
        ) !== null,
      ).toBe(true);

      // Apply Focus Code preset (2 panels) while popover is still open
      const focusCodeBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-preset-focus-code"]',
      );
      expect(focusCodeBtn !== null).toBe(true);
      focusCodeBtn?.click();
      await flushUi();
      expect(host.querySelectorAll('[data-lattice-panel]').length).toBe(2);

      // Reset restores Classic Grid
      const resetBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-layout-reset"]',
      );
      expect(resetBtn !== null).toBe(true);
      resetBtn?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="lattice-workspace"]') !== null).toBe(false);
      expect(host.querySelector('[aria-label="About repository"]')?.textContent).toContain('About');
    } finally {
      dispose();
      await flushUi();
      host.remove();
    }
  }, 20_000);

  it('switches between Code and full-size Wiki subroutes via OverviewHero tabs and keeps Wiki mounted', async () => {
    let capturedCtx: AppCtx | undefined;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <OverviewHarness
            onReady={(ctx) => {
              capturedCtx = ctx;
            }}
          />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      capturedCtx?.[1].setCurrentRepo('/test/repo');
      await flushUi();

      // Code subroute is active initially; Markdown reader has no Wiki mode toggle
      expect(host.querySelector('[data-testid="overview-subroute-code"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="overview-subroute-wiki"]')).not.toBeNull();
      expect(host.querySelector('[aria-label="Documentation source mode"]')).toBeNull();
      expect(host.querySelector('[data-testid="overview-customize-trigger"]')).not.toBeNull();
      expect(host.querySelector('section[aria-label="Repository wiki"]')).toBeNull();
      const heroInner = host.querySelector<HTMLElement>('header.surface-subheader > div');
      expect(heroInner?.classList.contains('w-full')).toBe(true);
      expect(heroInner?.classList.contains('max-w-[1680px]')).toBe(false);

      // Switch to Wiki subroute
      capturedCtx?.[1].openOverview?.('wiki');
      await waitUntil(() => host.querySelector('section[aria-label="Repository wiki"]') !== null);

      expect(heroInner?.classList.contains('w-full')).toBe(true);
      expect(heroInner?.classList.contains('max-w-[1680px]')).toBe(false);

      const wikiSection = host.querySelector<HTMLElement>('section[aria-label="Repository wiki"]');
      expect(wikiSection).not.toBeNull();
      expect(wikiSection?.classList.contains('flex-1')).toBe(true);
      expect(wikiSection?.closest('.hidden')).toBeNull();
      expect(host.querySelector('[data-testid="overview-customize-trigger"]')).toBeNull();
      // The Code sub-route stays mounted, so returning to it never rebuilds the outline and reader.
      const filesPane = host.querySelector<HTMLElement>('[aria-label="Repository files"]');
      expect(filesPane).not.toBeNull();
      expect(filesPane?.closest('.hidden')?.getAttribute('aria-hidden')).toBe('true');
      expect(host.querySelector('header')?.classList.contains('shrink-0')).toBe(true);
      expect(host.querySelector('header')?.classList.contains('sticky')).toBe(false);

      // Switch back to Code subroute — Wiki section stays mounted in hidden inert wrapper
      capturedCtx?.[1].openOverview?.('code');
      await flushUi();
      expect(host.querySelector('section[aria-label="Repository wiki"]')).toBe(wikiSection);
      expect(wikiSection?.closest('.hidden')).not.toBeNull();
      expect(host.querySelector('[aria-label="Repository files"]')).not.toBeNull();
      expect(host.querySelector('[aria-label="Markdown document reader"]')).not.toBeNull();
    } finally {
      dispose();
      await flushUi();
      host.remove();
    }
  }, 20_000);
});
