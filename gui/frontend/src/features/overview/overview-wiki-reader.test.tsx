import { Events } from '@wailsio/runtime';
import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createSignal } from 'solid-js';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { AppProvider, useAppContext } from '../../context/app-context';
import { STORAGE_WIKI_MODEL_PREFS_KEY } from '../../core/constants';
import { api } from '../../lib/api';
import type { WikiStatusResult } from '../../lib/api/wiki';
import type { WikiPageContent } from '../../lib/api/workspace';
import { WIKI_EVENT_BUILD_PROGRESS } from '../../lib/api/workspace';
import { createACPModelSelection } from '../../lib/use-acp-model-selection';
import { resetOverviewLayoutStoreForTest } from './overview-layout-store';
import { WikiHeaderActions } from './overview-wiki-header-actions';
import { OverviewWikiPage } from './overview-wiki-page';
import { OverviewWikiReader } from './overview-wiki-reader';
import { resetWikiBuildStoreForTest } from './wiki-build-store';
import { activePage, resetWikiUiStoreForTest } from './wiki-ui-store';

// The build and wiki UI stores are module-level; state from one test must not leak into the next.
afterEach(() => {
  resetWikiBuildStoreForTest();
  resetWikiUiStoreForTest();
  resetOverviewLayoutStoreForTest();
  for (const portal of Array.from(
    document.body.querySelectorAll('[role="menu"], [role="dialog"]'),
  )) {
    portal.remove();
  }
});

const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

// Polls until `cond` holds; a fixed sleep is a race when the machine is loaded by parallel test runs.
async function waitUntil(cond: () => boolean, timeoutMs = 5000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!cond()) {
    if (Date.now() > deadline) {
      throw new Error('waitUntil timed out');
    }
    await sleep(10);
  }
}

// Lets pending promises and timers settle: waits at least 60ms, then until the DOM and active page stop
// changing for three consecutive ticks, so a slow tick under load cannot cut an update short.
function uiSnapshot(): string {
  return `${activePage()?.slug ?? ''}|${document.body.innerHTML.length}`;
}

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await sleep(60);
  let last = uiSnapshot();
  let stable = 0;
  for (let i = 0; i < 100 && stable < 3; i += 1) {
    await sleep(20);
    const now = uiSnapshot();
    stable = now === last ? stable + 1 : 0;
    last = now;
  }
}

const TEST_REPO = 'C:\\Arbeit\\fabrik';

// The stepper marks the current stage with aria-current="step".
function currentStep(panel: Element | null): string | null | undefined {
  return panel?.querySelector('[aria-current="step"]')?.textContent?.trim();
}

// Finds a button by its exact visible text, e.g. the "Generate" button.
function buttonByText(root: ParentNode, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find(
    (b) => (b.textContent ?? '').trim() === text,
  );
}

async function startBuildViaPopover(
  host: ParentNode,
  options?: {
    readonly kind?: 'ai' | 'quick';
    readonly scope?: 'update' | 'replan' | 'fresh';
  },
): Promise<void> {
  const trigger = host.querySelector<HTMLButtonElement>('[data-testid="wiki-build-trigger"]');
  trigger?.click();
  await flushUi();
  if (options?.kind !== undefined) {
    document.body
      .querySelector<HTMLInputElement>(
        `[aria-label="Wiki build kind"] input[value="${options.kind}"]`,
      )
      ?.click();
    await flushUi();
  }
  if (options?.scope !== undefined) {
    document.body
      .querySelector<HTMLInputElement>(
        `[aria-label="Wiki build scope"] input[value="${options.scope}"]`,
      )
      ?.click();
    await flushUi();
  }
  document.body.querySelector<HTMLButtonElement>('[data-testid="wiki-build-run"]')?.click();
  await flushUi();
}

// Wraps the real status call so a test can change only the fields it cares about.
function spyWikiStatus(change: (status: WikiStatusResult) => WikiStatusResult) {
  const original = api.wikiStatus.bind(api);
  return spyOn(api, 'wikiStatus').mockImplementation((repo: string) => original(repo).map(change));
}

// Mirrors the Markdown card: one ACP selection is shared by the header actions and the reader.
function WikiHarness(props: { readonly repo: string }) {
  const acp = createACPModelSelection({ storageKey: STORAGE_WIKI_MODEL_PREFS_KEY });
  return (
    <>
      <WikiHeaderActions repo={props.repo} acp={acp} />
      <OverviewWikiReader repo={props.repo} acp={acp} />
    </>
  );
}

describe('OverviewWikiReader', () => {
  it('renders GitBook navigation, the status chip, and the fuzzy search popover', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      expect(host.textContent).toContain('Up to date');
      expect(host.querySelector('[aria-label="Wiki navigation"]')).not.toBeNull();
      expect(host.querySelector('[aria-label="On this page"]')).not.toBeNull();
      expect(host.textContent).toContain('llms.txt');

      const searchInput = host.querySelector<HTMLInputElement>('[aria-label="Search wiki"]');
      expect(searchInput).not.toBeNull();
      if (searchInput !== null) {
        searchInput.value = 'arch';
        searchInput.dispatchEvent(new Event('input', { bubbles: true }));
        await waitUntil(() =>
          (document.body.textContent ?? '').includes('Architecture & Subsystems'),
        );
        // The results open in a popover portalled to the body, not inside the header.
        expect(document.body.textContent).toContain('Architecture & Subsystems');
      }
    } finally {
      dispose();
      host.remove();
    }
  }, 15_000);

  it('selecting a search hit navigates to that page and closes the popover', async () => {
    const readSpy = spyOn(api, 'wikiRead');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      const searchInput = host.querySelector<HTMLInputElement>('[aria-label="Search wiki"]');
      expect(searchInput).not.toBeNull();
      if (searchInput === null) {
        return;
      }
      searchInput.value = 'arch';
      searchInput.dispatchEvent(new Event('input', { bubbles: true }));
      await waitUntil(() =>
        Array.from(document.body.querySelectorAll('button')).some((b) =>
          (b.textContent ?? '').includes('›'),
        ),
      );

      const hit = Array.from(document.body.querySelectorAll('button')).find((b) =>
        (b.textContent ?? '').includes('›'),
      );
      expect(hit).toBeDefined();
      readSpy.mockClear();
      hit?.click();
      await flushUi();

      expect(activePage()?.slug).toBe('architecture');
      expect(searchInput.value).toBe('');
      const stillOpen = Array.from(document.body.querySelectorAll('button')).some((b) =>
        (b.textContent ?? '').includes('›'),
      );
      expect(stillOpen).toBe(false);
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('clicking the outdated status chip starts an update build', async () => {
    const statusSpy = spyWikiStatus((status) => ({
      ...status,
      stale: true,
      stale_pages: 2,
      stale_files: ['cli/cmd/fabrik/wiki.go', 'cli/internal/wiki/build.go'],
    }));
    // Keep the quick build in flight; only the call matters here.
    const buildSpy = spyOn(api, 'wikiBuild').mockImplementation(
      () => new Promise(() => undefined) as never,
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await waitUntil(() =>
        Array.from(host.querySelectorAll('button')).some((b) =>
          (b.textContent ?? '').includes('Outdated'),
        ),
      );
      const chip = Array.from(host.querySelectorAll('button')).find((b) =>
        (b.textContent ?? '').includes('Outdated'),
      );
      expect(chip).toBeDefined();
      expect(chip?.textContent).toContain('2 files');
      chip?.click();
      await flushUi();

      expect(buildSpy).toHaveBeenCalled();
    } finally {
      statusSpy.mockRestore();
      buildSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('Build popover triggers an AI build with the selected provider/model, not fresh', async () => {
    const startSpy = spyOn(api, 'wikiStartBuild');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await waitUntil(() => buttonByText(host, 'Rebuild') !== undefined);
      expect(buttonByText(host, 'Rebuild')).toBeDefined();
      await startBuildViaPopover(host);

      expect(startSpy).toHaveBeenCalledWith(TEST_REPO, {
        provider: 'opencode',
        model: 'mock-default',
        mode: 'ai',
        fresh: false,
      });
    } finally {
      startSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('Build popover "Re-plan" scope starts an AI build with replan', async () => {
    const startSpy = spyOn(api, 'wikiStartBuild');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      await startBuildViaPopover(host, { scope: 'replan' });

      expect(startSpy).toHaveBeenCalledWith(TEST_REPO, {
        provider: 'opencode',
        model: 'mock-default',
        mode: 'ai',
        fresh: false,
        replan: true,
      });
    } finally {
      startSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('the build trigger reads "Update · 4 stale" when the wiki has 4 stale pages', async () => {
    const statusSpy = spyWikiStatus((s) => ({ ...s, stale: true, stale_pages: 4 }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      expect(buttonByText(host, 'Update · 4 stale')).toBeDefined();
    } finally {
      statusSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('the build trigger reads "Generate" when no wiki exists', async () => {
    const statusSpy = spyWikiStatus((s) => ({ ...s, exists: false }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      expect(buttonByText(host, 'Generate')).toBeDefined();
    } finally {
      statusSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('Build popover "Fresh" scope starts a fresh AI build', async () => {
    const startSpy = spyOn(api, 'wikiStartBuild');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      await startBuildViaPopover(host, { scope: 'fresh' });

      expect(startSpy).toHaveBeenCalledWith(TEST_REPO, {
        provider: 'opencode',
        model: 'mock-default',
        mode: 'ai',
        fresh: true,
      });
    } finally {
      startSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('shows stage, page counter, live elapsed and per-page list during AI build', async () => {
    let progressHandler: ((payload: { data?: unknown }) => void) | undefined;
    const onSpy = spyOn(Events, 'On').mockImplementation((eventName, cb) => {
      if (eventName === WIKI_EVENT_BUILD_PROGRESS) {
        progressHandler = cb as (payload: { data?: unknown }) => void;
      }
      return () => undefined;
    });
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      await startBuildViaPopover(host);

      const emitProgress = (extra: Record<string, unknown>): void => {
        progressHandler?.({
          data: {
            run_id: 'mock-wiki-run-1',
            repo_path: TEST_REPO,
            provider: 'opencode',
            model: 'mock-default',
            total_pages: 3,
            completed_pages: 0,
            elapsed_ms: 1000,
            ...extra,
          },
        });
      };
      emitProgress({
        stage: 'outline',
        pages: [
          { slug: 'index', title: 'Overview' },
          { slug: 'architecture', title: 'Architecture' },
          { slug: 'auth', title: 'Auth' },
        ],
      });
      emitProgress({
        stage: 'writing',
        current_slug: 'index',
        current_title: 'Overview',
        page_status: 'writing',
      });
      emitProgress({
        stage: 'writing',
        completed_pages: 1,
        current_slug: 'index',
        current_title: 'Overview',
        page_status: 'done',
      });
      await flushUi();

      // While the build runs the Generate button shows the page counter and is disabled.
      expect(host.textContent).toContain('Building… 1/3');
      expect(buttonByText(host, 'Building… 1/3')?.disabled).toBe(true);

      const panel = host.querySelector<HTMLElement>('[aria-label="Wiki build progress"]');
      expect(panel).not.toBeNull();
      expect(panel?.textContent).toContain('Writing pages · 1 of 3');
      expect(currentStep(panel)).toBe('Write');

      const pagesToggle = Array.from(panel?.querySelectorAll('button') ?? []).find((b) =>
        (b.textContent ?? '').includes('Pages'),
      );
      expect(pagesToggle?.getAttribute('aria-expanded')).toBe('false');
      pagesToggle?.click();
      await flushUi();
      expect(pagesToggle?.getAttribute('aria-expanded')).toBe('true');
      const rows = Array.from(panel?.querySelectorAll('[data-page-status]') ?? []).map((row) =>
        row.getAttribute('data-page-status'),
      );
      expect(rows).toEqual(['done', 'queued', 'queued']);
    } finally {
      onSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('shows the done summary with retry failed, which restarts without fresh', async () => {
    let progressHandler: ((payload: { data?: unknown }) => void) | undefined;
    const onSpy = spyOn(Events, 'On').mockImplementation((eventName, cb) => {
      if (eventName === WIKI_EVENT_BUILD_PROGRESS) {
        progressHandler = cb as (payload: { data?: unknown }) => void;
      }
      return () => undefined;
    });
    const startSpy = spyOn(api, 'wikiStartBuild');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      await startBuildViaPopover(host);
      progressHandler?.({
        data: {
          run_id: 'mock-wiki-run-1',
          repo_path: TEST_REPO,
          stage: 'done',
          provider: 'opencode',
          model: 'mock-default',
          total_pages: 31,
          completed_pages: 31,
          elapsed_ms: 252000,
          pages_written: 28,
          pages_cached: 2,
          pages_failed: 1,
        },
      });
      await flushUi();

      const panel = host.querySelector<HTMLElement>('[aria-label="Wiki build progress"]');
      expect(panel?.textContent).toContain('28 new');
      expect(panel?.textContent).toContain('2 unchanged');
      expect(panel?.textContent).toContain('1 failed');
      expect(panel?.textContent).toContain('Done in');
      const retry = Array.from(panel?.querySelectorAll('button') ?? []).find((b) =>
        (b.textContent ?? '').includes('Retry failed'),
      );
      expect(retry).toBeDefined();

      startSpy.mockClear();
      retry?.click();
      await flushUi();
      expect(startSpy).toHaveBeenCalledWith(TEST_REPO, {
        provider: 'opencode',
        model: 'mock-default',
        mode: 'ai',
        fresh: false,
      });
    } finally {
      onSpy.mockRestore();
      startSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('scrolls to stamped heading ids on outline clicks and highlights active outline item', async () => {
    const readSpy = spyOn(api, 'wikiRead');
    const listSpy = spyOn(api, 'wikiList');
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      const deadline = Date.now() + 5000;
      while (Date.now() < deadline) {
        await flushUi();
        if (
          host.querySelector('#summary') !== null &&
          host.querySelectorAll('[aria-label="On this page"] button').length > 0
        ) {
          break;
        }
      }
      const tocAside = host.querySelector('[aria-label="On this page"]');
      expect(tocAside).not.toBeNull();
      const tocButtons = Array.from(tocAside?.querySelectorAll('button') ?? []);
      expect(tocButtons.length).toBeGreaterThan(0);
      const firstHeadingBtn = tocButtons.find((btn) => (btn.textContent ?? '').includes('Summary'));
      expect(firstHeadingBtn).toBeDefined();
      const targetHeading = host.querySelector<HTMLElement>('#summary');
      expect(targetHeading).not.toBeNull();

      let scrolledId = '';
      const targetProto = Object.hasOwn(window.Element.prototype, 'scrollIntoView')
        ? window.Element.prototype
        : window.HTMLElement.prototype;
      const scrollSpy = spyOn(targetProto, 'scrollIntoView').mockImplementation(function mockScroll(
        this: Element,
      ) {
        scrolledId = this.id;
      });
      try {
        firstHeadingBtn?.click();
        await flushUi();
      } finally {
        scrollSpy.mockRestore();
      }

      expect(scrolledId).toBe('summary');
      expect(firstHeadingBtn?.className).toContain('text-accent-text');
    } finally {
      readSpy.mockRestore();
      listSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('cancels an AI build from the panel and shows Cancelled', async () => {
    let progressHandler: ((payload: { data?: unknown }) => void) | undefined;
    const onSpy = spyOn(Events, 'On').mockImplementation((eventName, cb) => {
      if (eventName === WIKI_EVENT_BUILD_PROGRESS) {
        progressHandler = cb as (payload: { data?: unknown }) => void;
      }
      return () => undefined;
    });
    const startSpy = spyOn(api, 'wikiStartBuild');
    const cancelSpy = spyOn(api, 'wikiCancelBuild');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      await startBuildViaPopover(host);
      expect(startSpy).toHaveBeenCalled();

      progressHandler?.({
        data: {
          run_id: 'mock-wiki-run-1',
          repo_path: TEST_REPO,
          stage: 'writing',
          provider: 'opencode',
          model: 'mock-default',
          total_pages: 6,
          completed_pages: 3,
          current_slug: 'architecture',
          current_title: 'Architecture & Subsystems',
          activity: 'reading cli/cmd/fabrik/main.go',
          elapsed_ms: 4000,
        },
      });
      await flushUi();

      const banner = host.querySelector('[aria-label="Wiki build progress"]');
      expect(banner).not.toBeNull();
      const cancelBtn = Array.from(banner?.querySelectorAll('button') ?? []).find((b) =>
        (b.textContent ?? '').includes('Cancel'),
      );
      expect(cancelBtn).toBeDefined();
      cancelBtn?.click();
      await flushUi();
      expect(cancelSpy).toHaveBeenCalledWith('mock-wiki-run-1');

      progressHandler?.({
        data: {
          run_id: 'mock-wiki-run-1',
          repo_path: TEST_REPO,
          stage: 'cancelled',
          total_pages: 6,
          completed_pages: 3,
          elapsed_ms: 4200,
        },
      });
      await flushUi();
      // A cancelled build keeps its panel for the retention window, showing the outcome.
      const finished = host.querySelector('[aria-label="Wiki build progress"]');
      expect(finished?.textContent).toContain('Cancelled');
      const finishedButtons = Array.from(finished?.querySelectorAll('button') ?? []);
      expect(finishedButtons.some((b) => (b.textContent ?? '').includes('Cancel'))).toBe(false);
    } finally {
      onSpy.mockRestore();
      startSpy.mockRestore();
      cancelSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('a quick build from the build popover shows Building and no AI progress banner', async () => {
    // Keep the quick build in flight so the mid-build UI is what gets checked.
    const buildSpy = spyOn(api, 'wikiBuild').mockImplementation(
      () => new Promise(() => undefined) as never,
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      await startBuildViaPopover(host, { kind: 'quick' });

      expect(buildSpy).toHaveBeenCalled();
      expect(host.textContent).toContain('Building…');
      expect(host.querySelector('[aria-label="Wiki build progress"]')).toBeNull();
    } finally {
      buildSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('Ctrl+K focuses the search input while the wiki is visible', async () => {
    let actions: ReturnType<typeof useAppContext>[1] | undefined;
    function WikiRouteHarness() {
      const [, appActions] = useAppContext();
      actions = appActions;
      return <WikiHarness repo={TEST_REPO} />;
    }
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiRouteHarness />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      actions?.openOverview?.('wiki');
      await flushUi();
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }),
      );
      await flushUi();

      expect(document.activeElement).toBe(
        host.querySelector<HTMLInputElement>('[aria-label="Search wiki"]'),
      );
    } finally {
      dispose();
      host.remove();
    }
  }, 15_000);

  it('shows the empty state with Generate with AI and a quick build when no wiki exists', async () => {
    const statusSpy = spyWikiStatus((status) => ({ ...status, exists: false }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      expect(host.textContent).toContain('No wiki yet');
      expect(host.textContent).toContain('cited guide to it.');
      expect(buttonByText(host, 'Generate with AI')).toBeDefined();
      expect(buttonByText(host, 'Quick build without AI')).toBeDefined();
    } finally {
      statusSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});

// Polls until the article shows the given text, since the page loads asynchronously.
async function waitForPageText(host: HTMLElement, text: string): Promise<void> {
  const deadline = Date.now() + 5000;
  while (Date.now() < deadline && !(host.textContent ?? '').includes(text)) {
    await flushUi();
  }
}

// Serves the real mock page but with a body and source files chosen by the test.
function spyWikiRead(change: (slug: string) => Partial<WikiPageContent>) {
  const original = api.wikiRead.bind(api);
  return spyOn(api, 'wikiRead').mockImplementation((repo: string, slug: string) =>
    original(repo, slug).map((page) => ({ ...page, ...change(slug) })),
  );
}

function ReaderWithFiles(props: {
  readonly repo: string;
  readonly onOpenFile: (path: string) => void;
}) {
  const acp = createACPModelSelection({ storageKey: STORAGE_WIKI_MODEL_PREFS_KEY });
  return <OverviewWikiReader repo={props.repo} acp={acp} onOpenFile={props.onOpenFile} />;
}

describe('OverviewWikiReader reading surface', () => {
  it('clicking a code citation opens the file, and a wiki link loads its page', async () => {
    const readSpy = spyWikiRead(() => ({
      body: 'See [build](cli/internal/wiki/build.go#L20-L40) and [Wiki](../cli/wiki.md).',
    }));
    const onOpenFile = (() => {
      const calls: string[] = [];
      const fn = (path: string) => calls.push(path);
      return Object.assign(fn, { calls });
    })();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ReaderWithFiles repo={TEST_REPO} onOpenFile={onOpenFile} />
        </AppProvider>
      ),
      host,
    );

    try {
      await waitForPageText(host, 'See ');
      const citation = host.querySelector<HTMLAnchorElement>(
        'a[href="cli/internal/wiki/build.go#L20-L40"]',
      );
      expect(citation).not.toBeNull();
      citation?.click();
      await flushUi();
      expect(onOpenFile.calls).toEqual(['cli/internal/wiki/build.go']);

      readSpy.mockClear();
      host.querySelector<HTMLAnchorElement>('a[href="../cli/wiki.md"]')?.click();
      await flushUi();
      expect(readSpy).toHaveBeenCalledWith(TEST_REPO, 'cli/wiki');
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('the Relevant source files toggle lists page.source_files and opens a chip', async () => {
    const readSpy = spyWikiRead(() => ({
      source_files: ['cli/internal/wiki/build.go', 'cli/internal/wiki/types.go'],
    }));
    const opened: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ReaderWithFiles repo={TEST_REPO} onOpenFile={(path) => opened.push(path)} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      const toggle = Array.from(host.querySelectorAll('button')).find((b) =>
        (b.textContent ?? '').includes('Relevant source files'),
      );
      expect(toggle).toBeDefined();
      expect(toggle?.getAttribute('aria-expanded')).toBe('false');
      toggle?.click();
      await flushUi();
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');

      const chip = Array.from(host.querySelectorAll<HTMLElement>('button, [role="button"]')).find(
        (b) => (b.textContent ?? '').trim() === 'cli/internal/wiki/types.go',
      );
      expect(chip).toBeDefined();
      chip?.click();
      await flushUi();
      expect(opened).toEqual(['cli/internal/wiki/types.go']);
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});

describe('OverviewWikiReader link routing', () => {
  it('resolves wiki links against the page path and never lets a local link navigate the app', async () => {
    const readSpy = spyWikiRead(() => ({
      path: 'gui/features/graph.md',
      body: 'Up [wiki](../../cli/internal/wiki.md), [abs](/etc/hosts), [drive](C:\\repo\\x.go).',
    }));
    const opened: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ReaderWithFiles repo={TEST_REPO} onOpenFile={(path) => opened.push(path)} />
        </AppProvider>
      ),
      host,
    );

    try {
      await waitForPageText(host, 'Up ');
      readSpy.mockClear();
      const wiki = host.querySelector<HTMLAnchorElement>('a[href="../../cli/internal/wiki.md"]');
      expect(wiki).not.toBeNull();
      wiki?.click();
      await flushUi();
      expect(readSpy).toHaveBeenCalledWith(TEST_REPO, 'cli/internal/wiki');

      // The markdown sanitiser drops the href of a drive-letter link, so only the rooted link is clicked here.
      for (const label of ['abs']) {
        const link = Array.from(host.querySelectorAll<HTMLAnchorElement>('a')).find(
          (a) => a.textContent === label,
        );
        expect(link).not.toBeNull();
        const event = new MouseEvent('click', { bubbles: true, cancelable: true });
        link?.dispatchEvent(event);
        expect(event.defaultPrevented).toBe(true);
      }
      expect(opened).toEqual([]);
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});

const toError = (err: unknown): Error => (err instanceof Error ? err : new Error(String(err)));

function SwitchableReader(props: { readonly repo: string }) {
  const acp = createACPModelSelection({ storageKey: STORAGE_WIKI_MODEL_PREFS_KEY });
  return <OverviewWikiReader repo={props.repo} acp={acp} />;
}

// A promise the test resolves by hand, to hold one response back.
function gate(): { readonly promise: Promise<void>; readonly open: () => void } {
  const releasers: Array<() => void> = [];
  const promise = new Promise<void>((resolve) => {
    releasers.push(resolve);
  });
  return {
    promise,
    open: () => {
      for (const release of releasers) {
        release();
      }
    },
  };
}

function twoHitSearch() {
  const original = api.wikiSearch.bind(api);
  return spyOn(api, 'wikiSearch').mockImplementation((repo, query, limit) =>
    original(repo, query, limit).map((res) => ({
      ...res,
      hits: [
        ...(res.hits ?? []),
        {
          slug: 'cli',
          title: 'CLI',
          heading: 'Usage',
          anchor: 'usage',
          kind: 'cli',
          snippet: 'Command reference.',
          score: 1,
          fuzzy: false,
          match_kind: 'fts',
        },
      ],
    })),
  );
}

describe('OverviewWikiReader search keyboard', () => {
  it('ArrowDown and ArrowUp move the active hit, Enter opens it', async () => {
    const readSpy = spyOn(api, 'wikiRead');
    const searchSpy = twoHitSearch();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      const input = host.querySelector<HTMLInputElement>('[aria-label="Search wiki"]');
      if (input === null) {
        throw new Error('search input missing');
      }
      input.value = 'arch';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await waitUntil(() => document.body.querySelectorAll('[role="option"]').length > 1);

      expect(document.body.querySelector('[role="listbox"]')).not.toBeNull();
      const options = Array.from(document.body.querySelectorAll<HTMLElement>('[role="option"]'));
      expect(options.length).toBeGreaterThan(1);

      const key = (k: string) =>
        input.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
      // First suggestion is highlighted automatically so ArrowUp/ArrowDown/Enter work immediately.
      expect(options[0]?.getAttribute('aria-selected')).toBe('true');
      expect(input.getAttribute('aria-activedescendant')).toBe(options[0]?.id ?? '');

      key('ArrowDown');
      expect(options[1]?.getAttribute('aria-selected')).toBe('true');
      expect(options[0]?.getAttribute('aria-selected')).toBe('false');
      expect(input.getAttribute('aria-activedescendant')).toBe(options[1]?.id ?? '');

      key('ArrowUp');
      expect(options[0]?.getAttribute('aria-selected')).toBe('true');
      expect(input.getAttribute('aria-activedescendant')).toBe(options[0]?.id ?? '');

      readSpy.mockClear();
      key('Enter');
      await flushUi();
      expect(activePage()?.slug).toBe('architecture');
      expect(input.getAttribute('aria-expanded')).toBe('false');
    } finally {
      readSpy.mockRestore();
      searchSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('Enter opens the first suggestion directly after typing', async () => {
    const readSpy = spyOn(api, 'wikiRead');
    const searchSpy = twoHitSearch();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      const input = host.querySelector<HTMLInputElement>('[aria-label="Search wiki"]');
      if (input === null) {
        throw new Error('search input missing');
      }
      input.value = 'arch';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await waitUntil(() => document.body.querySelectorAll('[role="option"]').length > 1);

      readSpy.mockClear();
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      await flushUi();
      expect(activePage()?.slug).toBe('architecture');
      expect(input.getAttribute('aria-expanded')).toBe('false');
    } finally {
      readSpy.mockRestore();
      searchSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('Escape closes the hit list without choosing a hit', async () => {
    const readSpy = spyOn(api, 'wikiRead');
    const searchSpy = twoHitSearch();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await waitUntil(
        () =>
          activePage()?.slug === 'index' && readSpy.mock.calls.some((c) => c[1] === 'architecture'),
      );
      await flushUi();
      const input = host.querySelector<HTMLInputElement>('[aria-label="Search wiki"]');
      if (input === null) {
        throw new Error('search input missing');
      }
      input.value = 'arch';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await waitUntil(() => document.body.querySelector('[role="listbox"]') !== null);
      readSpy.mockClear();
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await flushUi();
      expect(input.getAttribute('aria-expanded')).toBe('false');
      expect(readSpy).not.toHaveBeenCalled();
    } finally {
      readSpy.mockRestore();
      searchSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('renders markdown in suggestions and highlights search matches', async () => {
    const original = api.wikiSearch.bind(api);
    const searchSpy = spyOn(api, 'wikiSearch').mockImplementation((repo, q, limit) =>
      original(repo, q, limit).map((res) => ({
        ...res,
        hits: [
          {
            slug: 'architecture',
            title: 'Architecture Guide',
            heading: '`buildWiki` Pipeline',
            anchor: 'buildwiki',
            kind: 'section',
            snippet:
              'Uses **FTS5 Architecture** and `wikiSearch` from [Wiki Docs](architecture.md).',
            score: 2,
            fuzzy: false,
            match_kind: 'fts',
          },
        ],
      })),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      const input = host.querySelector<HTMLInputElement>('[aria-label="Search wiki"]');
      if (input === null) {
        throw new Error('search input missing');
      }
      input.value = 'arch wiki';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await waitUntil(() => document.body.querySelectorAll('[role="option"]').length === 1);

      const option = document.body.querySelector<HTMLElement>('[role="option"]');
      expect(option).not.toBeNull();
      expect(option?.querySelector('strong')).not.toBeNull();
      expect(option?.querySelectorAll('code').length).toBeGreaterThanOrEqual(2);
      expect(option?.querySelector('a')).toBeNull();
      expect(option?.textContent).not.toContain('**');
      expect(option?.textContent).not.toContain('`');
      expect(option?.textContent).not.toContain('architecture.md');

      const marked = Array.from(option?.querySelectorAll('mark') ?? []).map((m) =>
        (m.textContent ?? '').toLowerCase(),
      );
      expect(marked).toContain('arch');
      expect(marked).toContain('wiki');
    } finally {
      searchSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});

describe('OverviewWikiReader repo switching', () => {
  const OTHER_REPO = 'C:\\Arbeit\\other';

  it('switching repos clears the previous repo active page', async () => {
    const [repo, setRepo] = createSignal(TEST_REPO);
    const original = api.wikiRead.bind(api);
    const readSpy = spyOn(api, 'wikiRead').mockImplementation((r: string, slug: string) =>
      r === OTHER_REPO
        ? fromPromise(new Promise<WikiPageContent>(() => {}), toError)
        : original(r, slug),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <SwitchableReader repo={repo()} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      expect(activePage()?.slug).toBe('index');
      setRepo(OTHER_REPO);
      await flushUi();
      expect(activePage()).toBeNull();
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('ignores a slow response for the previous repo', async () => {
    const oldGate = gate();
    const [repo, setRepo] = createSignal(TEST_REPO);
    const original = api.wikiRead.bind(api);
    const readSpy = spyOn(api, 'wikiRead').mockImplementation((r: string, slug: string) => {
      if (r === TEST_REPO) {
        return fromPromise(
          oldGate.promise.then(async () => {
            const res = await original(r, slug);
            if (res.isErr()) {
              throw res.error;
            }
            return { ...res.value, body: 'Alpha body' };
          }),
          toError,
        );
      }
      return original(r, slug).map((page) => ({ ...page, body: 'Beta body' }));
    });
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <SwitchableReader repo={repo()} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      setRepo(OTHER_REPO);
      await waitForPageText(host, 'Beta body');
      oldGate.open();
      await flushUi();
      await flushUi();
      expect(host.textContent).toContain('Beta body');
      expect(host.textContent).not.toContain('Alpha body');
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});

describe('OverviewWikiReader non-web links', () => {
  it('lets a mailto link keep its default action', async () => {
    const readSpy = spyWikiRead(() => ({
      body: 'Write [mail](mailto:dev@example.com).',
    }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ReaderWithFiles repo={TEST_REPO} onOpenFile={() => {}} />
        </AppProvider>
      ),
      host,
    );

    try {
      await waitForPageText(host, 'Write ');
      const link = host.querySelector<HTMLAnchorElement>('a[href="mailto:dev@example.com"]');
      expect(link).not.toBeNull();
      const event = new MouseEvent('click', { bubbles: true, cancelable: true });
      link?.dispatchEvent(event);
      expect(event.defaultPrevented).toBe(false);
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});

// Three-page manifest: index and architecture are neighbours, "extra" is not next to the index.
function threePageManifest() {
  const original = api.wikiList.bind(api);
  return spyOn(api, 'wikiList').mockImplementation((repo: string) =>
    original(repo).map((m) => ({
      ...m,
      pages: [
        ...(m.pages ?? []),
        {
          slug: 'extra',
          title: 'Extra Topic',
          kind: 'topic',
          path: 'extra.md',
          summary: 'Extra',
          order: 2,
          tokens_est: 10,
        },
      ],
    })),
  );
}

function navButton(host: HTMLElement, title: string): HTMLButtonElement {
  const nav = host.querySelector('[aria-label="Wiki navigation"]');
  const found = Array.from(nav?.querySelectorAll<HTMLButtonElement>('button') ?? []).find((b) =>
    (b.textContent ?? '').includes(title),
  );
  if (found === undefined) {
    throw new Error(`nav item ${title} missing`);
  }
  return found;
}

function mountReader(repo: string): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <WikiHarness repo={repo} />
      </AppProvider>
    ),
    host,
  );
  return { host, dispose };
}

describe('OverviewWikiReader snappy navigation', () => {
  it('renders a revisited page from cache without another backend call', async () => {
    const listSpy = threePageManifest();
    const readSpy = spyOn(api, 'wikiRead');
    const { host, dispose } = mountReader(TEST_REPO);
    try {
      await flushUi();
      navButton(host, 'Extra Topic').click();
      await flushUi();
      navButton(host, 'fabrik Overview').click();
      await flushUi();
      expect(activePage()?.slug).toBe('index');
      const callsBefore = readSpy.mock.calls.length;
      navButton(host, 'Extra Topic').click();
      await flushUi();
      navButton(host, 'fabrik Overview').click();
      await flushUi();
      expect(activePage()?.slug).toBe('index');
      expect(readSpy.mock.calls.length).toBe(callsBefore);
      const indexReads = readSpy.mock.calls.filter((c) => c[1] === 'index').length;
      expect(indexReads).toBe(1);
    } finally {
      listSpy.mockRestore();
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('prefetches a hovered nav item after 120ms and never changes the visible page', async () => {
    const listSpy = threePageManifest();
    const readSpy = spyOn(api, 'wikiRead');
    const { host, dispose } = mountReader(TEST_REPO);
    try {
      await flushUi();
      expect(readSpy.mock.calls.some((c) => c[1] === 'extra')).toBe(false);
      navButton(host, 'Extra Topic').dispatchEvent(new PointerEvent('pointerenter'));
      expect(readSpy.mock.calls.some((c) => c[1] === 'extra')).toBe(false);
      await waitUntil(() => readSpy.mock.calls.some((c) => c[1] === 'extra'));
      await sleep(250);
      expect(readSpy.mock.calls.filter((c) => c[1] === 'extra').length).toBe(1);
      expect(activePage()?.slug).toBe('index');
      navButton(host, 'Extra Topic').click();
      await flushUi();
      expect(activePage()?.slug).toBe('extra');
      expect(readSpy.mock.calls.filter((c) => c[1] === 'extra').length).toBe(1);
    } finally {
      listSpy.mockRestore();
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('prefetches the next page after a page loads', async () => {
    const readSpy = spyOn(api, 'wikiRead');
    const { host, dispose } = mountReader(TEST_REPO);
    try {
      await flushUi();
      expect(readSpy.mock.calls.some((c) => c[1] === 'architecture')).toBe(true);
      expect(activePage()?.slug).toBe('index');
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('keeps the current article visible while the next loads and shows a bar only after 150ms', async () => {
    const listSpy = threePageManifest();
    const slow = gate();
    const original = api.wikiRead.bind(api);
    const readSpy = spyOn(api, 'wikiRead').mockImplementation((r: string, slug: string) =>
      slug === 'extra'
        ? fromPromise(
            slow.promise.then(async () => {
              const res = await original(r, slug);
              if (res.isErr()) {
                throw res.error;
              }
              return { ...res.value, body: 'Extra body' };
            }),
            toError,
          )
        : original(r, slug).map((page) => ({ ...page, body: `Body of ${slug}` })),
    );
    const { host, dispose } = mountReader(TEST_REPO);
    try {
      await waitForPageText(host, 'Body of index');
      navButton(host, 'Extra Topic').click();
      expect(host.textContent).toContain('Body of index');
      expect(host.textContent).not.toContain('Loading wiki page');
      expect(host.querySelector('[role="progressbar"]')).toBeNull();
      await waitUntil(() => host.querySelector('[role="progressbar"]') !== null);
      expect(host.textContent).toContain('Body of index');
      slow.open();
      await waitForPageText(host, 'Extra body');
      await flushUi();
      expect(host.textContent).not.toContain('Body of index');
      expect(host.querySelector('[role="progressbar"]')).toBeNull();
    } finally {
      listSpy.mockRestore();
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('drops a page read that was in flight when a build finished', async () => {
    let progressHandler: ((payload: { data?: unknown }) => void) | undefined;
    const onSpy = spyOn(Events, 'On').mockImplementation((eventName, cb) => {
      if (eventName === WIKI_EVENT_BUILD_PROGRESS) {
        progressHandler = cb as (payload: { data?: unknown }) => void;
      }
      return () => undefined;
    });
    const listSpy = threePageManifest();
    const slow = gate();
    const original = api.wikiRead.bind(api);
    const readSpy = spyOn(api, 'wikiRead').mockImplementation((r: string, slug: string) =>
      slug === 'extra'
        ? fromPromise(
            slow.promise.then(async () => {
              const res = await original(r, slug);
              if (res.isErr()) {
                throw res.error;
              }
              return { ...res.value, body: 'Stale extra body' };
            }),
            toError,
          )
        : original(r, slug).map((page) => ({ ...page, body: `Body of ${slug}` })),
    );
    const { host, dispose } = mountReader(TEST_REPO);
    try {
      await waitForPageText(host, 'Body of index');
      await startBuildViaPopover(host);
      navButton(host, 'Extra Topic').click();
      await flushUi();
      progressHandler?.({
        data: { run_id: 'mock-wiki-run-1', repo_path: TEST_REPO, stage: 'cancelled' },
      });
      await flushUi();
      slow.open();
      await flushUi();
      expect(host.textContent).not.toContain('Stale extra body');
      expect(activePage()?.slug).toBe('index');
    } finally {
      onSpy.mockRestore();
      listSpy.mockRestore();
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('opens from list + read without waiting for status, and fills the chip in the background', async () => {
    const statusGate = gate();
    const original = api.wikiStatus.bind(api);
    const statusSpy = spyOn(api, 'wikiStatus').mockImplementation((repo: string) =>
      fromPromise(
        statusGate.promise.then(async () => {
          const res = await original(repo);
          if (res.isErr()) {
            throw res.error;
          }
          return res.value;
        }),
        toError,
      ),
    );
    const { host, dispose } = mountReader(TEST_REPO);
    try {
      await flushUi();
      expect(host.querySelector('[aria-label="Wiki navigation"]')).not.toBeNull();
      expect(activePage()?.slug).toBe('index');
      expect(host.textContent).not.toContain('Up to date');
      statusGate.open();
      await flushUi();
      expect(host.textContent).toContain('Up to date');
    } finally {
      statusSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});

describe('OverviewWikiReader Ask tab and collapsible sidebars', () => {
  it('switches between Outline and Ask tabs, supports retry/clear, and collapses both sidebars', async () => {
    let callCount = 0;
    const askSpy = spyOn(api, 'wikiAsk').mockImplementation((_repo: string, question: string) => {
      callCount += 1;
      if (callCount === 1) {
        return fromPromise(Promise.reject(new Error('backend busy')), (err) =>
          err instanceof Error ? err : new Error(String(err)),
        );
      }
      return fromPromise(
        Promise.resolve({
          question,
          answer: 'See [Architecture](architecture.md) for details.',
          citations: [
            {
              slug: 'architecture',
              title: 'Architecture',
              heading: 'Summary',
              anchor: 'summary',
              kind: 'section',
              snippet: 'Core architecture',
              score: 0.9,
              fuzzy: false,
              match_kind: 'exact',
            },
          ],
          mode_used: 'ai',
          provenance: {
            generated_at: '2026-11-27T18:00:00Z',
            version: 'v0.3.0',
            git_dirty: false,
            fabrik_version: '0.3.0',
            generator: 'acp:codex/gpt-5',
          },
        }),
        (err) => (err instanceof Error ? err : new Error(String(err))),
      );
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <WikiHarness repo={TEST_REPO} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      const rightSidebar = (): Element | null =>
        host.querySelector('aside[aria-label="Wiki outline and ask"]');
      expect(rightSidebar()).not.toBeNull();
      expect(rightSidebar()?.querySelector('aside[aria-label="On this page"]')).not.toBeNull();
      expect(rightSidebar()?.textContent).toContain('Summary');

      const askToggle = host.querySelector<HTMLButtonElement>('button[aria-label="Ask"]');
      expect(askToggle).not.toBeNull();
      askToggle?.click();
      await flushUi();

      const panel = host.querySelector('aside[aria-label="Ask Wiki"]');
      expect(panel).not.toBeNull();
      expect(panel?.textContent).toContain('Ask about this codebase');

      // Click a suggested prompt -> first call fails and shows Retry
      const starterBtn = Array.from(panel?.querySelectorAll('button') ?? []).find((b) =>
        b.textContent?.includes('How is this repository structured?'),
      );
      expect(starterBtn).toBeDefined();
      starterBtn?.click();
      await flushUi();
      expect(panel?.textContent).toContain('Failed to answer');
      expect(panel?.textContent).toContain('backend busy');

      // Retry succeeds -> shows AI synthesis badge, markdown answer, and citation chip
      buttonByText(panel as ParentNode, 'Retry')?.click();
      await flushUi();
      expect(panel?.textContent).toContain('AI synthesis');
      expect(panel?.textContent).toContain('Sources (1)');
      expect(panel?.textContent).toContain('Architecture');

      // Clicking citation navigates the wiki reader to architecture
      const citationBtn = Array.from(panel?.querySelectorAll('button') ?? []).find((b) =>
        b.textContent?.includes('Architecture › Summary'),
      );
      expect(citationBtn).toBeDefined();
      citationBtn?.click();
      await flushUi();
      expect(activePage()?.slug).toBe('architecture');

      // Clear resets conversation back to starter prompts
      buttonByText(panel as ParentNode, 'Clear')?.click();
      await flushUi();
      expect(panel?.textContent).toContain('Ask about this codebase');

      // Switching back to the Outline tab hides Ask and shows the outline again
      const outlineTab = Array.from(
        rightSidebar()?.querySelectorAll<HTMLElement>('[role="tab"]') ?? [],
      ).find((tab) => (tab.textContent ?? '').includes('Outline'));
      expect(outlineTab).toBeDefined();
      outlineTab?.click();
      await flushUi();
      expect(host.querySelector('aside[aria-label="Ask Wiki"]')).toBeNull();
      expect(rightSidebar()?.querySelector('aside[aria-label="On this page"]')).not.toBeNull();

      // Both sidebars use the shared docked resizable <Sidebar> with collapse buttons inside their own headers and a 40px rail when collapsed.
      expect(host.querySelector('[aria-label="Resize Wiki pages sidebar"]')).not.toBeNull();
      expect(host.querySelector('[aria-label="Resize Wiki outline and ask"]')).not.toBeNull();
      expect(
        rightSidebar()?.querySelector('button[aria-label="Collapse outline & ask sidebar"]'),
      ).not.toBeNull();

      rightSidebar()
        ?.querySelector<HTMLButtonElement>('button[aria-label="Collapse outline & ask sidebar"]')
        ?.click();
      await flushUi();
      expect(rightSidebar()?.getAttribute('data-sidebar-phase')).toBe('closed');
      expect((rightSidebar() as HTMLElement | null)?.style.width).toBe('40px');
      expect(rightSidebar()?.querySelector('aside[aria-label="On this page"]')).toBeNull();

      rightSidebar()
        ?.querySelector<HTMLButtonElement>('button[aria-label="Expand outline & ask sidebar"]')
        ?.click();
      await flushUi();
      expect(rightSidebar()?.getAttribute('data-sidebar-phase')).toBe('open');
      expect(rightSidebar()?.querySelector('aside[aria-label="On this page"]')).not.toBeNull();
    } finally {
      askSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);

  it('toggles both left and right resizable sidebars from inside each sidebar without header buttons', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <OverviewWikiPage repo={TEST_REPO} onOpenFile={() => undefined} />
        </AppProvider>
      ),
      host,
    );

    try {
      await flushUi();
      const wikiHeader = host.querySelector<HTMLElement>('[aria-label="Wiki header"]');
      const leftSidebar = (): HTMLElement | null =>
        host.querySelector<HTMLElement>('#wiki-left-sidebar');
      const rightSidebar = (): HTMLElement | null =>
        host.querySelector<HTMLElement>('#wiki-right-sidebar');

      expect(leftSidebar()?.getAttribute('data-sidebar-mode')).toBe('docked');
      expect(rightSidebar()?.getAttribute('data-sidebar-mode')).toBe('docked');
      expect(host.querySelector('[aria-label="Wiki navigation"]')).not.toBeNull();
      expect(wikiHeader?.querySelector('button[aria-label*="pages sidebar"]')).toBeNull();
      expect(wikiHeader?.querySelector('button[aria-label*="outline & ask sidebar"]')).toBeNull();
      expect(leftSidebar()?.querySelectorAll('button[aria-label*="pages sidebar"]')).toHaveLength(
        1,
      );
      expect(
        rightSidebar()?.querySelectorAll('button[aria-label*="outline & ask sidebar"]'),
      ).toHaveLength(1);

      leftSidebar()
        ?.querySelector<HTMLButtonElement>('button[aria-label="Collapse pages sidebar"]')
        ?.click();
      await flushUi();
      expect(leftSidebar()?.getAttribute('data-sidebar-phase')).toBe('closed');
      expect(leftSidebar()?.style.width).toBe('40px');
      expect(host.querySelector('[aria-label="Wiki navigation"]')).toBeNull();

      leftSidebar()
        ?.querySelector<HTMLButtonElement>('button[aria-label="Expand pages sidebar"]')
        ?.click();
      await flushUi();
      expect(leftSidebar()?.getAttribute('data-sidebar-phase')).toBe('open');
      expect(host.querySelector('[aria-label="Wiki navigation"]')).not.toBeNull();

      rightSidebar()
        ?.querySelector<HTMLButtonElement>('button[aria-label="Collapse outline & ask sidebar"]')
        ?.click();
      await flushUi();
      expect(rightSidebar()?.getAttribute('data-sidebar-phase')).toBe('closed');
      expect(rightSidebar()?.style.width).toBe('40px');

      rightSidebar()?.querySelector<HTMLButtonElement>('button[aria-label="Ask Wiki"]')?.click();
      await flushUi();
      expect(rightSidebar()?.getAttribute('data-sidebar-phase')).toBe('open');
      expect(rightSidebar()?.querySelector('aside[aria-label="Ask Wiki"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  }, 15_000);
});

describe('OverviewWikiReader layout', () => {
  it('scopes the article to wiki-article at full container width and mutes Sources: paragraphs', async () => {
    const readSpy = spyWikiRead(() => ({
      body: '## Part\n\nPlain text.\n\nSources: [a](cli/a.go#L1)\n',
    }));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ReaderWithFiles repo={TEST_REPO} onOpenFile={() => {}} />
        </AppProvider>
      ),
      host,
    );
    try {
      await waitForPageText(host, 'Plain text.');
      await flushUi();
      const article = host.querySelector('.wiki-article');
      expect(article).not.toBeNull();
      expect(article?.className).toContain('w-full');
      expect(article?.className).not.toContain('max-w-[75ch]');
      expect(article?.parentElement?.className).toContain('max-w-6xl');
      const paras = Array.from(article?.querySelectorAll('p') ?? []);
      const sources = paras.find((p) => (p.textContent ?? '').startsWith('Sources:'));
      expect(sources?.classList.contains('wiki-sources')).toBe(true);
      const plain = paras.find((p) => (p.textContent ?? '').startsWith('Plain'));
      expect(plain?.classList.contains('wiki-sources')).toBe(false);
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  }, 15_000);
});
