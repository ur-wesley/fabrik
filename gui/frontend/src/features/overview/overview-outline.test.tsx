import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { STORAGE_OVERVIEW_OUTLINE_OPEN_KEY } from '../../core/constants';
import { AppProvider, useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { buildMockRepoFileContent } from '../../lib/api/mock/mock-workspace-files';
import { resetOverviewLayoutStoreForTest, useOverviewLayoutStore } from './overview-layout-store';
import { clearOverviewCache } from './overview-cache';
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

async function nextFrame(): Promise<void> {
  await new Promise<void>((resolve) => {
    requestAnimationFrame(() => resolve());
  });
}

async function waitUntil(cond: () => boolean, timeoutMs = 5000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!cond()) {
    if (Date.now() > deadline) {
      throw new Error('waitUntil timed out');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function mountHarness(onReady: (ctx: AppCtx) => void): {
  readonly host: HTMLDivElement;
  readonly dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <OverviewHarness onReady={onReady} />
      </AppProvider>
    ),
    host,
  );
  return { host, dispose };
}

async function readyCodeView(host: HTMLDivElement, ctx: AppCtx): Promise<void> {
  ctx[1].setCurrentRepo('/test/repo');
  ctx[1].openOverview?.('code');
  await waitUntil(
    () =>
      host.querySelector('[aria-label="Repository files"]') !== null &&
      host.querySelector('[aria-label="Markdown document reader"]') !== null &&
      host.querySelector('[data-testid="overview-outline-sidebar"]') !== null,
  );
  await waitUntil(
    () => host.querySelector('[data-testid="overview-outline-docs-toggle"]') !== null,
  );
  await flushUi();
}

function outlineItemIdsInGroup(host: HTMLDivElement, groupId: string): readonly string[] {
  const group = host.querySelector(`[data-outline-group="${groupId}"]`);
  if (group === null) {
    return [];
  }
  return Array.from(group.querySelectorAll('[data-testid^="overview-outline-item-"]')).map(
    (el) => el.getAttribute('data-testid')?.replace('overview-outline-item-', '') ?? '',
  );
}

function domRectWithTop(top: number): DOMRect {
  return {
    x: 0,
    y: top,
    top,
    left: 0,
    right: 0,
    bottom: top,
    width: 0,
    height: 0,
  } as DOMRect;
}

function mockRectTop(el: Element, top: number): { readonly mockRestore: () => void } {
  return spyOn(el, 'getBoundingClientRect').mockImplementation(() => domRectWithTop(top));
}

function domRectWithBounds(top: number, bottom: number): DOMRect {
  return {
    x: 0,
    y: top,
    top,
    left: 0,
    right: 0,
    bottom,
    width: 0,
    height: bottom - top,
  } as DOMRect;
}

function toError(err: unknown): Error {
  return err instanceof Error ? err : new Error(String(err));
}

function spyOnScrollTo(
  el: HTMLElement,
  calls: ScrollToOptions[],
): { readonly mockRestore: () => void } {
  const record = (options?: ScrollToOptions): void => {
    if (options !== undefined) {
      calls.push(options);
    }
  };
  if (typeof el.scrollTo !== 'function') {
    const holder = el as unknown as { scrollTo?: (options?: ScrollToOptions) => void };
    holder.scrollTo = record;
    return {
      mockRestore: () => {
        Reflect.deleteProperty(holder, 'scrollTo');
      },
    };
  }
  return spyOn(el, 'scrollTo').mockImplementation((...args: unknown[]) => {
    record(args[0] as ScrollToOptions | undefined);
  });
}

describe('Overview outline TOC sidebar (Wave 3)', () => {
  let scrolled: Element[] = [];
  let scrollSpy: { readonly mockRestore: () => void } | null = null;
  let extraSpies: { readonly mockRestore: () => void }[] = [];

  function trackSpy(spy: { readonly mockRestore: () => void }): void {
    extraSpies.push(spy);
  }

  beforeEach(() => {
    localStorage.clear();
    resetOverviewLayoutStoreForTest();
    scrolled = [];
    extraSpies = [];
    scrollSpy = spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function (
      this: Element,
    ) {
      scrolled.push(this);
    });
  });

  afterEach(() => {
    for (const spy of extraSpies) {
      spy.mockRestore();
    }
    extraSpies = [];
    scrollSpy?.mockRestore();
    scrollSpy = null;
    document.body.innerHTML = '';
    localStorage.clear();
    resetOverviewLayoutStoreForTest();
  });

  it('renders Main and Side groups with nested Docs headings from the active README', async () => {
    let captured: AppCtx | undefined;
    const { host, dispose } = mountHarness((ctx) => {
      captured = ctx;
    });
    try {
      await flushUi();
      expect(captured).toBeDefined();
      if (captured === undefined) {
        return;
      }
      await readyCodeView(host, captured);

      const mainIds = outlineItemIdsInGroup(host, 'classic-main');
      expect(mainIds).toContain('files');
      expect(mainIds).toContain('docs');
      expect(mainIds).toContain('tasks');

      const sideIds = outlineItemIdsInGroup(host, 'classic-side');
      expect(sideIds).toContain('about');
      expect(sideIds).toContain('languages');
      expect(sideIds).toContain('issues');

      // Docs nested headings start collapsed by default.
      expect(host.querySelector('[data-testid="overview-outline-docs-headings"]')).toBeNull();
      const docsToggle = host.querySelector<HTMLButtonElement>(
        '[data-testid="overview-outline-docs-toggle"]',
      );
      expect(docsToggle).not.toBeNull();
      expect(docsToggle?.getAttribute('aria-expanded')).toBe('false');

      docsToggle?.click();
      await flushUi();

      const headings = host.querySelector('[data-testid="overview-outline-docs-headings"]');
      expect(headings).not.toBeNull();
      expect(docsToggle?.getAttribute('aria-expanded')).toBe('true');
      const headingButtons = Array.from(
        headings?.querySelectorAll('[data-testid^="overview-outline-heading-"]') ?? [],
      );
      expect(headingButtons.length).toBeGreaterThan(0);
      expect(headings?.textContent).toContain('Highlights');
    } finally {
      dispose();
      host.remove();
    }
  }, 20_000);

  it('live-updates when toggling about off, moving issues to Main, and reordering via Customize', async () => {
    let captured: AppCtx | undefined;
    const { host, dispose } = mountHarness((ctx) => {
      captured = ctx;
    });
    try {
      await flushUi();
      if (captured === undefined) {
        expect(captured).toBeDefined();
        return;
      }
      await readyCodeView(host, captured);

      const trigger = host.querySelector<HTMLButtonElement>(
        '[data-testid="overview-customize-trigger"]',
      );
      expect(trigger).not.toBeNull();
      trigger?.click();
      await flushUi();

      const toggleAbout = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-section-toggle-about"]',
      );
      expect(toggleAbout).not.toBeNull();
      toggleAbout?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-item-about"]')).toBeNull();

      const moveIssuesCol = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-section-col-issues"]',
      );
      expect(moveIssuesCol?.textContent?.trim()).toBe('Side');
      moveIssuesCol?.click();
      await flushUi();
      expect(outlineItemIdsInGroup(host, 'classic-main')).toContain('issues');
      expect(outlineItemIdsInGroup(host, 'classic-side')).not.toContain('issues');

      const moveDocsUp = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="overview-section-up-docs"]',
      );
      expect(moveDocsUp).not.toBeNull();
      moveDocsUp?.click();
      await flushUi();
      const mainIds = outlineItemIdsInGroup(host, 'classic-main');
      expect(mainIds[0]).toBe('docs');

      for (const portal of Array.from(document.body.querySelectorAll('[role="dialog"]'))) {
        portal.remove();
      }
    } finally {
      dispose();
      await flushUi();
      host.remove();
    }
  }, 20_000);

  it('collapses to rail with persisted state, toggles Docs headings, and jumps to sections and headings', async () => {
    let captured: AppCtx | undefined;
    const { host, dispose } = mountHarness((ctx) => {
      captured = ctx;
    });
    try {
      await flushUi();
      if (captured === undefined) {
        expect(captured).toBeDefined();
        return;
      }
      await readyCodeView(host, captured);

      const collapseBtn = host.querySelector<HTMLElement>(
        '[aria-label="Collapse overview outline"]',
      );
      expect(collapseBtn).not.toBeNull();
      (collapseBtn as HTMLElement | null)?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-rail"]')).not.toBeNull();
      expect(localStorage.getItem(STORAGE_OVERVIEW_OUTLINE_OPEN_KEY)).not.toBeNull();

      const expandBtn = host.querySelector<HTMLElement>('[aria-label="Expand overview outline"]');
      expect(expandBtn).not.toBeNull();
      (expandBtn as HTMLElement | null)?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-sidebar"]')).not.toBeNull();

      // Docs headings start collapsed by default.
      const docsToggle = host.querySelector<HTMLButtonElement>(
        '[data-testid="overview-outline-docs-toggle"]',
      );
      expect(docsToggle).not.toBeNull();
      expect(docsToggle?.getAttribute('aria-expanded')).toBe('false');
      expect(host.querySelector('[data-testid="overview-outline-docs-headings"]')).toBeNull();

      docsToggle?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-docs-headings"]')).not.toBeNull();
      expect(docsToggle?.getAttribute('aria-expanded')).toBe('true');
      docsToggle?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-docs-headings"]')).toBeNull();
      docsToggle?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-docs-headings"]')).not.toBeNull();

      // Section jumps scroll the Classic container, never the full layout.
      scrolled = [];
      const langItem = host.querySelector<HTMLElement>(
        '[data-testid="overview-outline-item-languages"]',
      );
      expect(langItem).not.toBeNull();
      const langSection = host.querySelector('[data-overview-section="languages"]');
      expect(langSection).not.toBeNull();
      if (langSection === null) {
        return;
      }
      const classicScrollContainer = langSection.closest('.overflow-y-auto') as HTMLElement | null;
      expect(classicScrollContainer).not.toBeNull();
      if (classicScrollContainer === null) {
        return;
      }
      const classicScrollToCalls: ScrollToOptions[] = [];
      trackSpy(spyOnScrollTo(classicScrollContainer, classicScrollToCalls));
      trackSpy(mockRectTop(classicScrollContainer, 100));
      trackSpy(mockRectTop(langSection, 520));
      langItem?.click();
      await flushUi();
      let scrollIntoViewCalls = scrolled.length;
      expect(scrollIntoViewCalls).toBe(0);
      expect(classicScrollToCalls.length).toBeGreaterThan(0);
      // 520 (target top) - 100 (container top) - 16 (classic offset) = 404.
      const firstClassicScroll = classicScrollToCalls[0];
      expect(firstClassicScroll?.top).toBe(404);
      expect(
        firstClassicScroll?.behavior === 'smooth' || firstClassicScroll?.behavior === 'auto',
      ).toBe(true);
      expect(langItem?.getAttribute('aria-current')).toBe('location');

      // Heading jumps stay inside the Classic container too.
      scrolled = [];
      classicScrollToCalls.length = 0;
      const firstHeading = host.querySelector<HTMLElement>(
        '[data-testid^="overview-outline-heading-"]',
      );
      expect(firstHeading).not.toBeNull();
      const headingTestId = firstHeading?.getAttribute('data-testid') ?? '';
      const anchorId = headingTestId.replace('overview-outline-heading-', '');
      expect(anchorId).not.toBe('');
      const headingTarget = host.querySelector(`[data-outline-anchor="${anchorId}"]`);
      expect(headingTarget).not.toBeNull();
      if (firstHeading === null || headingTarget === null) {
        return;
      }
      trackSpy(mockRectTop(headingTarget, 520));
      firstHeading.click();
      await flushUi();
      scrollIntoViewCalls = scrolled.length;
      expect(scrollIntoViewCalls).toBe(0);
      expect(classicScrollToCalls.length).toBeGreaterThan(0);
      expect(classicScrollToCalls[0]?.top).toBe(404);
      expect(firstHeading.getAttribute('aria-current')).toBe('location');

      // Collapsing Docs while its heading is active keeps Docs highlighted.
      const docsToggleFresh = host.querySelector<HTMLButtonElement>(
        '[data-testid="overview-outline-docs-toggle"]',
      );
      expect(docsToggleFresh).not.toBeNull();
      docsToggleFresh?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-docs-headings"]')).toBeNull();
      expect(
        host
          .querySelector('[data-testid="overview-outline-item-docs"]')
          ?.getAttribute('aria-current'),
      ).toBe('location');
    } finally {
      dispose();
      await flushUi();
      host.remove();
    }
  }, 20_000);

  it('switches to lattice panels and focuses tasks from the outline', async () => {
    let captured: AppCtx | undefined;
    const { host, dispose } = mountHarness((ctx) => {
      captured = ctx;
    });
    try {
      await flushUi();
      if (captured === undefined) {
        expect(captured).toBeDefined();
        return;
      }
      await readyCodeView(host, captured);

      useOverviewLayoutStore().setMode('lattice');
      await waitUntil(() => host.querySelector('[data-testid="lattice-workspace"]') !== null);
      await flushUi();

      const panelGroups = Array.from(host.querySelectorAll('[data-outline-group^="lattice-"]'));
      expect(panelGroups.length).toBeGreaterThan(1);
      const labels = panelGroups.map((g) => g.querySelector('h3')?.textContent?.trim() ?? '');
      expect(labels[0]).toContain('Panel 1');

      const tasksItem = host.querySelector<HTMLElement>(
        '[data-testid="overview-outline-item-tasks"]',
      );
      expect(tasksItem).not.toBeNull();
      tasksItem?.click();
      await waitUntil(
        () =>
          host.querySelector(
            '[data-lattice-slot="ov-tabs-docs"] [data-lattice-view-root="tasks"]',
          ) !== null,
      );
      expect(
        host.querySelector('[data-lattice-slot="ov-tabs-docs"] [data-lattice-view-root="tasks"]'),
      ).not.toBeNull();

      // Docs heading jumps in Lattice mode scroll the docs panel, never the full layout.
      scrolled = [];
      expect(host.querySelector('[data-testid="overview-outline-docs-toggle"]')).not.toBeNull();
      const latticeDocsItem = host.querySelector<HTMLElement>(
        '[data-testid="overview-outline-item-docs"]',
      );
      expect(latticeDocsItem).not.toBeNull();
      latticeDocsItem?.click();
      await waitUntil(
        () =>
          host.querySelector(
            '[data-lattice-slot="ov-tabs-docs"] [data-lattice-view-root="docs"]',
          ) !== null,
      );
      await flushUi();
      // Focusing the docs panel remounts the outline rows, so re-query the toggle.
      const latticeDocsToggle = host.querySelector<HTMLButtonElement>(
        '[data-testid="overview-outline-docs-toggle"]',
      );
      expect(latticeDocsToggle).not.toBeNull();
      expect(latticeDocsToggle?.getAttribute('aria-expanded')).toBe('false');
      latticeDocsToggle?.click();
      await flushUi();
      expect(host.querySelector('[data-testid="overview-outline-docs-headings"]')).not.toBeNull();
      const latticeHeading = host.querySelector<HTMLElement>(
        '[data-testid^="overview-outline-heading-"]',
      );
      expect(latticeHeading).not.toBeNull();
      const docsSlot = host.querySelector('[data-lattice-slot="ov-tabs-docs"]');
      expect(docsSlot).not.toBeNull();
      const latticeScrollables = Array.from(host.querySelectorAll<HTMLElement>('.overflow-y-auto'));
      expect(latticeScrollables.length).toBeGreaterThan(0);
      const docsPanelScrollToCalls: ScrollToOptions[] = [];
      for (const panel of latticeScrollables) {
        trackSpy(spyOnScrollTo(panel, docsPanelScrollToCalls));
      }
      latticeHeading?.click();
      await nextFrame();
      await flushUi();
      expect(
        host.querySelector('[data-lattice-slot="ov-tabs-docs"] [data-lattice-view-root="docs"]'),
      ).not.toBeNull();
      expect(docsPanelScrollToCalls.length).toBeGreaterThan(0);
      const latticeScrollIntoViewCalls = scrolled.length;
      expect(latticeScrollIntoViewCalls).toBe(0);
    } finally {
      dispose();
      await flushUi();
      host.remove();
    }
  }, 20_000);

  it('marks all simultaneously visible Main, Side, and Docs heading items and updates on scroll', async () => {
    clearOverviewCache();
    const readmeContent = [
      '# README',
      '',
      'Overview paragraph.',
      '',
      '## Highlights',
      '',
      '- Issue board',
      '- Code graph',
      '',
      '## Usage',
      '',
      '```bash',
      'fabrik issue ready',
      '```',
    ].join('\n');
    const readSpy = spyOn(api, 'readRepoFile').mockImplementation((_repo, fileRef) => {
      if (fileRef === 'README.md') {
        return fromPromise(
          Promise.resolve({
            ...buildMockRepoFileContent(fileRef),
            content: readmeContent,
            line_count: readmeContent.split('\n').length,
            size_bytes: readmeContent.length,
          }),
          toError,
        );
      }
      return fromPromise(Promise.resolve(buildMockRepoFileContent(fileRef)), toError);
    });
    trackSpy(readSpy);

    let captured: AppCtx | undefined;
    const { host, dispose } = mountHarness((ctx) => {
      captured = ctx;
    });
    try {
      await flushUi();
      if (captured === undefined) {
        expect(captured).toBeDefined();
        return;
      }
      await readyCodeView(host, captured);

      const docsToggle = host.querySelector<HTMLButtonElement>(
        '[data-testid="overview-outline-docs-toggle"]',
      );
      expect(docsToggle).not.toBeNull();
      docsToggle?.click();
      await flushUi();

      const languagesSection = host.querySelector<HTMLElement>(
        '[data-overview-section="languages"]',
      );
      expect(languagesSection).not.toBeNull();
      const docsSection = host.querySelector<HTMLElement>('[data-overview-section="docs"]');
      expect(docsSection).not.toBeNull();
      if (languagesSection === null || docsSection === null) {
        return;
      }
      const classicScrollEl = languagesSection.closest<HTMLElement>('.overflow-y-auto');
      expect(classicScrollEl).not.toBeNull();
      if (classicScrollEl === null) {
        return;
      }

      const sectionEls = new Map<string, HTMLElement>();
      for (const el of host.querySelectorAll<HTMLElement>('[data-overview-section]')) {
        const id = el.getAttribute('data-overview-section');
        if (id !== null && id !== '') {
          sectionEls.set(id, el);
        }
      }
      const sectionEl = (id: string): HTMLElement => {
        const el = sectionEls.get(id);
        if (el === undefined) {
          throw new Error(`missing overview section ${id}`);
        }
        return el;
      };
      for (const id of ['files', 'docs', 'tasks', 'about', 'git', 'languages', 'issues']) {
        expect(sectionEls.get(id)).toBeDefined();
      }

      const headingEls = Array.from(
        docsSection.querySelectorAll<HTMLElement>('[data-outline-anchor]'),
      );
      expect(headingEls.length).toBe(3);
      const h0 = headingEls[0];
      const h1 = headingEls[1];
      const h2 = headingEls[2];
      if (h0 === undefined || h1 === undefined || h2 === undefined) {
        return;
      }
      const anchor0 = h0.getAttribute('data-outline-anchor') ?? '';
      const anchor1 = h1.getAttribute('data-outline-anchor') ?? '';
      const anchor2 = h2.getAttribute('data-outline-anchor') ?? '';
      expect(anchor0).not.toBe('');
      expect(anchor1).not.toBe('');
      expect(anchor2).not.toBe('');

      const bounds = new Map<Element, { readonly top: number; readonly bottom: number }>();
      const setBounds = (el: Element, top: number, bottom: number): void => {
        bounds.set(el, { top, bottom });
      };
      const trackBoundsSpy = (el: Element): void => {
        trackSpy(
          spyOn(el, 'getBoundingClientRect').mockImplementation(() => {
            const box = bounds.get(el) ?? { top: -10_000, bottom: -9000 };
            return domRectWithBounds(box.top, box.bottom);
          }),
        );
      };
      trackBoundsSpy(classicScrollEl);
      for (const el of sectionEls.values()) {
        trackBoundsSpy(el);
      }
      for (const el of headingEls) {
        trackBoundsSpy(el);
      }

      setBounds(classicScrollEl, 100, 700);
      setBounds(sectionEl('files'), 100, 360);
      setBounds(sectionEl('docs'), 380, 1200);
      setBounds(sectionEl('tasks'), 1240, 1500);
      setBounds(sectionEl('about'), 100, 220);
      setBounds(sectionEl('git'), 230, 360);
      setBounds(sectionEl('languages'), 370, 560);
      setBounds(sectionEl('issues'), 760, 920);
      setBounds(h0, 410, 440);
      setBounds(h1, 620, 650);
      setBounds(h2, 900, 930);

      classicScrollEl.dispatchEvent(new Event('scroll'));
      await nextFrame();
      await flushUi();

      const sectionRow = (id: string): HTMLElement | null =>
        host.querySelector<HTMLElement>(`[data-testid="overview-outline-item-${id}"]`);
      const headingRow = (anchorId: string): HTMLElement | null =>
        host.querySelector<HTMLElement>(`[data-testid="overview-outline-heading-${anchorId}"]`);

      for (const id of ['files', 'docs', 'about', 'git', 'languages']) {
        expect(sectionRow(id)?.getAttribute('data-outline-visible')).toBe('true');
      }
      for (const id of ['tasks', 'issues']) {
        expect(sectionRow(id)?.getAttribute('data-outline-visible')).toBeNull();
      }
      expect(headingRow(anchor0)?.getAttribute('data-outline-visible')).toBe('true');
      expect(headingRow(anchor1)?.getAttribute('data-outline-visible')).toBe('true');
      expect(headingRow(anchor2)?.getAttribute('data-outline-visible')).toBeNull();
      expect(sectionRow('files')?.getAttribute('aria-current')).toBe('location');

      // Scroll down into Docs: Main moves up, the Side rail follows, and h0 leaves the viewport.
      setBounds(sectionEl('files'), -400, -140);
      setBounds(sectionEl('docs'), -120, 800);
      setBounds(sectionEl('tasks'), 740, 980);
      setBounds(sectionEl('about'), -400, -280);
      setBounds(sectionEl('git'), -270, -140);
      setBounds(sectionEl('languages'), -130, 160);
      setBounds(sectionEl('issues'), 200, 380);
      setBounds(h0, 40, 70);
      setBounds(h1, 120, 150);
      setBounds(h2, 400, 430);

      classicScrollEl.dispatchEvent(new Event('scroll'));
      await nextFrame();
      await flushUi();

      for (const id of ['files', 'about', 'git']) {
        expect(sectionRow(id)?.getAttribute('data-outline-visible')).toBeNull();
      }
      for (const id of ['docs', 'languages', 'issues']) {
        expect(sectionRow(id)?.getAttribute('data-outline-visible')).toBe('true');
      }
      expect(headingRow(anchor0)?.getAttribute('data-outline-visible')).toBeNull();
      expect(headingRow(anchor1)?.getAttribute('data-outline-visible')).toBe('true');
      expect(headingRow(anchor2)?.getAttribute('data-outline-visible')).toBe('true');
      expect(sectionRow('files')?.getAttribute('aria-current')).toBeNull();
      // h1 (120..150) is also at/above the 148 reading anchor, so it wins over h0.
      expect(headingRow(anchor1)?.getAttribute('aria-current')).toBe('location');
    } finally {
      dispose();
      await flushUi();
      host.remove();
    }
  }, 20_000);
});
