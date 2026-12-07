import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { buildMockRepoFileContent } from '../../lib/api/mock/mock-workspace-files';
import {
  buildMockProjectOverview,
  buildMockRepoDirListing,
} from '../../lib/api/mock/mock-workspace-overview';
import { isMacPlatform } from '../../lib/hotkey-format';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import { emptyNavTarget } from '../../lib/nav-history';
import { queryClient } from '../../lib/query-client';
import { notifyRepoInitialized } from '../../lib/repo-events';
import { emptyCanvasLink } from '../../types/canvas';
import type { ProjectOverview } from '../../types/workspace';
import { clearOverviewCache } from './overview-cache';
import { OverviewView } from './overview-view';

type MutableAppState = { -readonly [K in keyof AppState]: AppState[K] };

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

beforeEach(() => {
  clearOverviewCache();
  queryClient.clear();
});

afterEach(() => {
  clearOverviewCache();
  queryClient.clear();
});

function createMockAppState(overrides: Partial<AppState> = {}): MutableAppState {
  return {
    currentRepo: 'C:\\Arbeit\\fabrik',
    recentRepos: [
      { path: 'C:\\Arbeit\\fabrik', name: 'fabrik', parent: 'C:\\Arbeit' },
      { path: 'C:\\Arbeit\\calplan', name: 'calplan', parent: 'C:\\Arbeit' },
    ],
    openTabs: ['C:\\Arbeit\\fabrik'],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: true,
    screen: 'overview',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    artifactViewerTarget: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
    ...overrides,
  };
}

function createMockAppActions(overrides: Partial<AppActions> = {}): AppActions {
  return {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: noop,
    closeTab: noop,
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: noop,
    setPickerQuery: noop,
    movePicker: noop,
    setSearchQuery: noop,
    setActiveLaneFilter: noop,
    setMemFilterProject: noop,
    toggleMemFilterProject: noop,
    removeRecentRepo: noop,
    clearRecentRepos: noop,
    refreshRepos: noopAsync,
    initProject: noopAsync,
    toggleDropDrawer: noop,
    setDropDrawerOpen: noop,
    setDropDrawerOpenState: noop,
    setCommandPaletteOpen: noop,
    toggleCommandPalette: noop,
    requestNewRoot: noop,
    consumeNewRoot: () => false,
    openEntity: noopAsync,
    openFileViewer: noop,
    closeFileViewer: noop,
    openArtifactViewer: noop,
    closeArtifactViewer: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
    ...overrides,
  };
}

async function flushMicrotasks(): Promise<void> {
  for (let i = 0; i < 6; i++) {
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

const toError = (err: unknown): Error => (err instanceof Error ? err : new Error(String(err)));

function fireContextMenu(target: EventTarget): MouseEvent {
  const event = new MouseEvent('contextmenu', {
    bubbles: true,
    cancelable: true,
    clientX: 40,
    clientY: 60,
  });
  target.dispatchEvent(event);
  return event;
}

async function waitForContextMenuItems(timeoutMs = 3000): Promise<Element[]> {
  const started = Date.now();
  for (;;) {
    const items = Array.from(
      document.body.querySelectorAll('[role="menu"][data-expanded] [role="menuitem"]'),
    );
    if (items.length > 0) {
      return items;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for context menu items');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function selectMenuItem(items: readonly Element[], label: string): void {
  const target = items.find((item) => item.textContent?.includes(label));
  expect(target).toBeDefined();
  target?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
}

function cleanupContextMenus(): void {
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
}

function installFakeClipboard(written: (text: string) => void): () => void {
  const nav = globalThis.navigator as unknown as Record<string, unknown>;
  const descriptor = Object.getOwnPropertyDescriptor(nav, 'clipboard');
  Object.defineProperty(nav, 'clipboard', {
    value: {
      writeText: (text: string): Promise<void> => {
        written(text);
        return Promise.resolve();
      },
    },
    configurable: true,
    writable: true,
  });
  return () => {
    if (descriptor === undefined) {
      delete nav['clipboard'];
    } else {
      Object.defineProperty(nav, 'clipboard', descriptor);
    }
  };
}

describe('OverviewView', () => {
  it('renders GitHub-style repo explorer, inline rendered Markdown, and About rail', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState());
    const actions = createMockAppActions();

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      const heroHeader = host.querySelector('header');
      expect(heroHeader).not.toBeNull();
      expect(heroHeader?.classList.contains('surface-subheader')).toBe(true);
      expect(heroHeader?.classList.contains('chrome-header')).toBe(false);
      expect(heroHeader?.classList.contains('shrink-0')).toBe(true);
      expect(heroHeader?.classList.contains('sticky')).toBe(false);
      expect(heroHeader?.classList.contains('bg-base')).toBe(false);

      // GitHub-style vertical layout: Repository files appears before Markdown document reader in main column.
      const filesSection = host.querySelector('[aria-label="Repository files"]');
      const docsSection = host.querySelector('[aria-label="Markdown document reader"]');
      expect(filesSection).not.toBeNull();
      expect(docsSection).not.toBeNull();
      if (filesSection !== null && docsSection !== null) {
        expect(
          (filesSection.compareDocumentPosition(docsSection) & Node.DOCUMENT_POSITION_FOLLOWING) !==
            0,
        ).toBe(true);
      }
      const text = host.textContent ?? '';
      expect(text).toContain('fabrik');
      expect(text).toContain('C:/Arbeit');
      expect(text).not.toContain('C:\\Arbeit');
      expect(text).toContain('684 files');
      expect(text).toContain('Runnable Tasks');
      expect(text).toContain('cli:test');
      expect(text).toContain('About');
      const aboutEl = host.querySelector('[aria-label="About repository"]');
      expect(aboutEl?.querySelector('.canvas-chat-prose strong')?.textContent).toBe('Fabrik');
      expect(aboutEl?.querySelector('.canvas-chat-prose code')?.textContent).toBe('fabrik');
      expect(aboutEl?.querySelector('.canvas-chat-prose a')?.textContent).toBe('code graph');
      expect(text).toContain('Projects (3)');
      expect(text).toContain('Languages');
      expect(text).toContain('TypeScript');
      expect(text).toContain('66.2%');
      expect(text).not.toContain('Markdown8.5%');
      expect(text).toContain('Code Graph & Canvas');

      // Switch Linguist scope from Code to All (includes Prose/Data)
      const allScopeBtn = host.querySelector<HTMLInputElement>(
        '[aria-label="Language scope"] input[value="all"]',
      );
      expect(allScopeBtn).toBeDefined();
      allScopeBtn?.click();
      await flushMicrotasks();
      expect(host.textContent).toContain('Markdown');
      expect(host.textContent).toContain('8.5%');
      expect(host.querySelector('[data-lang="TypeScript"]')).not.toBeNull();

      // Switch to Tokei LOC third mode
      const locScopeBtn = host.querySelector<HTMLInputElement>(
        '[aria-label="Language scope"] input[value="loc"]',
      );
      expect(locScopeBtn).toBeDefined();
      locScopeBtn?.click();
      await flushMicrotasks();
      const locTable = host.querySelector('[aria-label="Tokei lines of code breakdown"]');
      expect(locTable).not.toBeNull();
      const locText = locTable?.textContent ?? '';
      expect(locText).toContain('Files');
      expect(locText).toContain('Lines');
      expect(locText).toContain('Code');
      expect(locText).toContain('Cmts');
      expect(locText).toContain('Blanks');
      expect(locText).toContain((48_200).toLocaleString());
      expect(locText).toContain('Total');
      expect(locText).toContain((80_000).toLocaleString());
      expect(locText).toContain((98_540).toLocaleString());
      expect(text).toContain('README.md');
      expect(host.querySelector('.i-catppuccin-folder-client')).not.toBeNull();
      expect(host.querySelector('.i-catppuccin-folder-docs')).not.toBeNull();
      expect(host.querySelector('.i-catppuccin-folder-command')).not.toBeNull();
      expect(host.querySelector('.i-catppuccin-readme')).not.toBeNull();
      expect(host.querySelector('.i-catppuccin-markdown')).not.toBeNull();
      expect(host.querySelector('.canvas-chat-prose')).not.toBeNull();
      expect(text).toContain('Highlights');

      // Drill into 'gui' directory
      const guiRow = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('gui'));
      expect(guiRow).toBeDefined();
      guiRow?.click();
      await flushMicrotasks();
      expect(host.textContent).toContain('app.go');
      expect(host.querySelector('.i-catppuccin-go')).not.toBeNull();
      expect(host.querySelector('.i-catppuccin-folder-lib')).not.toBeNull();
      expect(host.querySelector('.i-catppuccin-folder-client-open')).not.toBeNull();
      expect(host.textContent).toContain('..');

      // Toggle Raw Markdown mode
      const rawBtn = host.querySelector<HTMLInputElement>(
        '[aria-label="Markdown render mode"] input[value="raw"]',
      );
      expect(rawBtn).toBeDefined();
      rawBtn?.click();
      await flushMicrotasks();
      expect(
        host.querySelector('[aria-label="Markdown document reader"] pre')?.textContent,
      ).toContain('## Highlights');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('renders welcome state when no repository is open', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState({ currentRepo: null, openTabs: [] }));
    const actions = createMockAppActions();

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      const text = host.textContent ?? '';
      expect(text).toContain('Welcome to Fabrik');
      expect(text).toContain(isMacPlatform() ? 'Open Project (Cmd+P)' : 'Open Project (Ctrl+P)');
      expect(text).toContain('calplan');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('reuses cached overview when switching back to a recently visited project', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state, setState] = createStore<MutableAppState>(createMockAppState());
    const actions = createMockAppActions();
    const overviewSpy = spyOn(api, 'projectOverview');

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      expect(overviewSpy.mock.calls.length).toBe(1);
      expect(host.textContent).toContain('fabrik');

      setState('currentRepo', 'C:\\Arbeit\\calplan');
      await flushMicrotasks();
      expect(overviewSpy.mock.calls.length).toBe(2);
      expect(host.textContent).toContain('calplan');

      // Switching back to fabrik within the stale window uses cached data with 0 extra RPCs.
      setState('currentRepo', 'C:\\Arbeit\\fabrik');
      expect(host.textContent).toContain('fabrik');
      expect(host.textContent).toContain('684 files');
      await flushMicrotasks();
      expect(overviewSpy.mock.calls.length).toBe(2);
    } finally {
      overviewSpy.mockRestore();
      dispose();
      host.remove();
    }
  });

  it('defers overview loading when switching projects on another screen until overview is active', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state, setState] = createStore<MutableAppState>(createMockAppState({ screen: 'tasks' }));
    const actions = createMockAppActions();
    const overviewSpy = spyOn(api, 'projectOverview');

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      expect(overviewSpy.mock.calls.length).toBe(0);

      setState('currentRepo', 'C:\\Arbeit\\calplan');
      await flushMicrotasks();
      expect(overviewSpy.mock.calls.length).toBe(0);

      setState('screen', 'overview');
      await flushMicrotasks();
      expect(overviewSpy.mock.calls.length).toBe(1);
      expect(host.textContent).toContain('calplan');
    } finally {
      overviewSpy.mockRestore();
      dispose();
      host.remove();
    }
  });

  it('renders hero and file explorer immediately while overview metadata is still loading', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const initialState = createMockAppState();
    const [state] = createStore<MutableAppState>(initialState);
    const actions = createMockAppActions();

    let resolveOverview!: (val: ProjectOverview) => void;
    const pendingOverview = new Promise<ProjectOverview>((resolve) => {
      resolveOverview = resolve;
    });
    const overviewSpy = spyOn(api, 'projectOverview').mockImplementation(() =>
      fromPromise(pendingOverview, (err) => (err instanceof Error ? err : new Error(String(err)))),
    );

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      // Even before projectOverview resolves, hero, file explorer, and markdown reader are already visible.
      expect(
        host.querySelector('[role="status"][aria-label="Loading project overview"]'),
      ).toBeNull();
      expect(host.textContent).toContain('fabrik');
      expect(host.textContent).toContain('C:/Arbeit');
      expect(host.querySelector('[aria-label="Repository files"]')).not.toBeNull();
      expect(host.textContent).toContain('AGENTS.md');
      expect(host.querySelector('[aria-label="Loading language breakdown"]')).not.toBeNull();

      const resolvedMock = buildMockProjectOverview(
        ['C:\\Arbeit\\fabrik'],
        initialState.recentRepos,
      );
      resolveOverview(resolvedMock);
      await flushMicrotasks();
      expect(host.textContent).toContain('684 files');
      expect(host.textContent).toContain('TypeScript');
    } finally {
      overviewSpy.mockRestore();
      dispose();
      host.remove();
    }
  });

  it('refreshes overview and flips Not initialized to Fabrik on repo-initialized event', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const repoPath = 'C:\\Arbeit\\zen-marbles';
    const initialState = createMockAppState({
      currentRepo: repoPath,
      openTabs: [repoPath],
      repoInitialized: false,
    });
    const [state, setState] = createStore<MutableAppState>(initialState);

    let initialized = false;
    const overviewSpy = spyOn(api, 'projectOverview').mockImplementation((repo) => {
      const base = buildMockProjectOverview([repo], initialState.recentRepos);
      return fromPromise(
        Promise.resolve({
          ...base,
          is_fabrik: initialized,
          has_issues_db: initialized,
          has_graph_db: initialized,
          config: initialized ? { ...base.config, apps: ['cursor'] } : { ...base.config, apps: [] },
        }),
        (err) => (err instanceof Error ? err : new Error(String(err))),
      );
    });

    const actions = createMockAppActions({
      initProject: async () => {
        initialized = true;
        setState('repoInitialized', true);
        clearOverviewCache();
        notifyRepoInitialized(repoPath);
      },
    });

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      expect(host.textContent).toContain('Not initialized');
      const initBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        b.textContent?.includes('Initialize Fabrik'),
      );
      expect(initBtn).toBeDefined();
      initBtn?.click();
      await flushMicrotasks();

      expect(overviewSpy.mock.calls.length).toBe(2);
      expect(host.textContent).not.toContain('Not initialized');
      expect(host.textContent).toContain('Fabrik');
      expect(
        Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
          b.textContent?.includes('Initialize Fabrik'),
        ),
      ).toBeUndefined();
    } finally {
      overviewSpy.mockRestore();
      dispose();
      host.remove();
    }
  });

  it('supports file and folder actions via context menu on the start page', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState());
    const openedEntities: string[] = [];
    const openedEditors: string[] = [];
    const revealedPaths: string[] = [];
    const copiedPaths: string[] = [];
    const restoreClipboard = installFakeClipboard((text) => copiedPaths.push(text));

    const actions = createMockAppActions({
      openEntity: async (ref) => {
        openedEntities.push(`${ref.kind}:${ref.id}`);
      },
      openFileInExternalEditor: async (fileRef) => {
        openedEditors.push(fileRef);
      },
      revealFileInExplorer: async (fileRef) => {
        revealedPaths.push(fileRef);
      },
    });

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();

    try {
      await flushMicrotasks();

      // 1. Directory row context menu -> Open Folder, Reveal in Explorer, Open in Code Editor
      const guiBtn = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('gui'));
      expect(guiBtn).toBeDefined();
      const dirEvent = fireContextMenu(guiBtn as Element);
      expect(dirEvent.defaultPrevented).toBe(true);

      let items = await waitForContextMenuItems();
      const openMenu = document.body.querySelector('[role="menu"][data-expanded]');
      expect(openMenu?.classList.contains('surface-floating')).toBe(true);
      expect(openMenu?.classList.contains('bg-pop')).toBe(false);
      const dirLabels = items.map((el) => el.textContent ?? '');
      for (const expectedLabel of [
        'Open Folder',
        'Open in Code Editor',
        'Reveal in Explorer',
        'Copy Path',
        'Copy Full Path',
      ]) {
        expect(dirLabels.some((label) => label.includes(expectedLabel))).toBe(true);
      }
      selectMenuItem(items, 'Open Folder');
      await flushMicrotasks();
      expect(host.textContent).toContain('app.go');

      // 2. Regular file row context menu -> Open in File Viewer, Open in Code Editor, Reveal in Explorer, Copy Path, Copy Full Path
      const appGoBtn = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('app.go'));
      expect(appGoBtn).toBeDefined();
      fireContextMenu(appGoBtn as Element);

      items = await waitForContextMenuItems();
      selectMenuItem(items, 'Open in File Viewer');
      await flushMicrotasks();
      expect(openedEntities).toContain('file:gui/app.go');

      fireContextMenu(appGoBtn as Element);
      items = await waitForContextMenuItems();
      selectMenuItem(items, 'Open in Code Editor');
      await flushMicrotasks();
      expect(openedEditors).toContain('gui/app.go');

      fireContextMenu(appGoBtn as Element);
      items = await waitForContextMenuItems();
      selectMenuItem(items, 'Reveal in Explorer');
      await flushMicrotasks();
      expect(revealedPaths).toContain('gui/app.go');

      fireContextMenu(appGoBtn as Element);
      items = await waitForContextMenuItems();
      selectMenuItem(items, 'Copy Path');
      await flushMicrotasks();
      expect(copiedPaths).toContain('gui/app.go');

      fireContextMenu(appGoBtn as Element);
      items = await waitForContextMenuItems();
      selectMenuItem(items, 'Copy Full Path');
      await flushMicrotasks();
      expect(copiedPaths).toContain('C:/Arbeit/fabrik/gui/app.go');

      // 3. Markdown quick doc tab context menu -> Preview in Markdown Reader + Open in File Viewer
      const agentsTab = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Markdown document reader"] button'),
      ).find((btn) => btn.textContent?.includes('AGENTS.md'));
      expect(agentsTab).toBeDefined();
      fireContextMenu(agentsTab as Element);

      items = await waitForContextMenuItems();
      selectMenuItem(items, 'Preview in Markdown Reader');
      await flushMicrotasks();
      expect(host.querySelector('[aria-label="Markdown document reader"]')?.textContent).toContain(
        'AGENTS',
      );

      // 4. Recent Activity file context menu -> Reveal in Explorer
      const recentFileBtn = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="About repository"] button'),
      ).find((btn) => btn.textContent?.includes('overview-view.tsx'));
      expect(recentFileBtn).toBeDefined();
      fireContextMenu(recentFileBtn as Element);

      items = await waitForContextMenuItems();
      selectMenuItem(items, 'Reveal in Explorer');
      await flushMicrotasks();
      expect(revealedPaths).toContain('gui/frontend/src/features/overview/overview-view.tsx');
    } finally {
      cleanupContextMenus();
      uninstallSuppression();
      restoreClipboard();
      dispose();
      host.remove();
    }
  });

  it('keeps file list mounted without collapsing to spinner when drilling into an uncached directory, and caches directory revisits', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState());
    const actions = createMockAppActions();

    let resolveGuiDir!: (listing: ReturnType<typeof buildMockRepoDirListing>) => void;
    const guiDirListing = new Promise<ReturnType<typeof buildMockRepoDirListing>>((resolve) => {
      resolveGuiDir = resolve;
    });
    const dirSpy = spyOn(api, 'listRepoDir').mockImplementation((repo, relDir) => {
      if (relDir === 'gui') {
        return fromPromise(guiDirListing, toError);
      }
      return fromPromise(Promise.resolve(buildMockRepoDirListing([repo, relDir])), toError);
    });

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      expect(host.textContent).toContain('README.md');
      const filesSection = host.querySelector('[aria-label="Repository files"]');
      expect(filesSection).not.toBeNull();
      const filesList = filesSection?.querySelector('ul') ?? null;
      expect(filesList).not.toBeNull();

      const guiRow = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('gui'));
      expect(guiRow).toBeDefined();
      guiRow?.click();

      // The cached root listing stays mounted while the uncached child directory loads.
      expect(host.querySelector('[aria-label="Repository files"] ul')).toBe(filesList);
      expect(filesList?.isConnected).toBe(true);
      expect(host.textContent ?? '').not.toContain('Loading files…');
      expect(filesList?.getAttribute('aria-busy')).toBe('true');
      expect(filesList?.classList.contains('opacity-65')).toBe(true);
      expect(
        host.querySelector('[aria-label="Repository files"] [aria-label="Refreshing files"]'),
      ).not.toBeNull();

      await flushMicrotasks();

      // Still pending: the same list node is mounted and marked stale, never remounted.
      expect(host.querySelector('[aria-label="Repository files"] ul')).toBe(filesList);
      expect(filesList?.isConnected).toBe(true);
      expect(host.textContent ?? '').not.toContain('Loading files…');
      expect(filesList?.getAttribute('aria-busy')).toBe('true');
      expect(filesList?.classList.contains('opacity-65')).toBe(true);
      expect(
        host.querySelector('[aria-label="Repository files"] [aria-label="Refreshing files"]'),
      ).not.toBeNull();

      resolveGuiDir(buildMockRepoDirListing(['C:\\Arbeit\\fabrik', 'gui']));
      await flushMicrotasks();

      expect(host.textContent).toContain('app.go');
      expect(host.querySelector('[aria-label="Repository files"] ul')).toBe(filesList);
      expect(filesList?.getAttribute('aria-busy')).toBeNull();
      expect(filesList?.classList.contains('opacity-65')).toBe(false);
      expect(
        host.querySelector('[aria-label="Repository files"] [aria-label="Refreshing files"]'),
      ).toBeNull();

      // Returning up and re-entering uses both cached directories without new RPCs.
      const upRow = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.trim() === '..');
      expect(upRow).toBeDefined();
      upRow?.click();
      await flushMicrotasks();
      expect(host.textContent).toContain('README.md');

      const guiRowAgain = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('gui'));
      expect(guiRowAgain).toBeDefined();
      guiRowAgain?.click();

      expect(host.textContent).toContain('app.go');
      expect(
        host.querySelector('[aria-label="Repository files"] [aria-label="Refreshing files"]'),
      ).toBeNull();
      const rootCalls = dirSpy.mock.calls.filter((call) => (call[1] ?? '') === '').length;
      const guiCalls = dirSpy.mock.calls.filter((call) => call[1] === 'gui').length;
      expect(rootCalls).toBe(1);
      expect(guiCalls).toBe(1);
    } finally {
      dirSpy.mockRestore();
      dispose();
      host.remove();
    }
  });

  it('keeps Markdown reader mounted without flashing empty or spinner states when switching uncached Markdown files, and caches visited docs', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState());
    const actions = createMockAppActions();

    let resolveAgentsDoc!: (doc: ReturnType<typeof buildMockRepoFileContent>) => void;
    const agentsDoc = new Promise<ReturnType<typeof buildMockRepoFileContent>>((resolve) => {
      resolveAgentsDoc = resolve;
    });
    const readSpy = spyOn(api, 'readRepoFile').mockImplementation((_repo, fileRef) => {
      if (fileRef === 'AGENTS.md') {
        return fromPromise(agentsDoc, toError);
      }
      return fromPromise(Promise.resolve(buildMockRepoFileContent(fileRef)), toError);
    });

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushMicrotasks();
      const docsSection = host.querySelector('[aria-label="Markdown document reader"]');
      expect(docsSection).not.toBeNull();
      const readerProse = docsSection?.querySelector('.canvas-chat-prose') ?? null;
      expect(readerProse).not.toBeNull();
      expect(docsSection?.querySelector('.canvas-chat-prose h1')?.textContent).toContain('README');

      const agentsRow = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('AGENTS.md'));
      expect(agentsRow).toBeDefined();
      agentsRow?.click();

      // The previous document stays mounted while the uncached file is read.
      expect(docsSection?.querySelector('.canvas-chat-prose')).toBe(readerProse);
      expect(readerProse?.isConnected).toBe(true);
      expect(docsSection?.textContent ?? '').not.toContain('Rendering ');
      expect(docsSection?.textContent ?? '').not.toContain('No markdown document found');
      expect(docsSection?.querySelector('[aria-busy="true"]')).not.toBeNull();
      expect(docsSection?.querySelector('[aria-label="Loading document"]')).not.toBeNull();

      await flushMicrotasks();

      // Still pending: reader keeps the old prose, stale marker, and inline spinner.
      expect(docsSection?.querySelector('.canvas-chat-prose')).toBe(readerProse);
      expect(readerProse?.isConnected).toBe(true);
      expect(docsSection?.textContent ?? '').not.toContain('Rendering ');
      expect(docsSection?.textContent ?? '').not.toContain('No markdown document found');
      expect(docsSection?.querySelector('[aria-busy="true"]')).not.toBeNull();
      expect(docsSection?.querySelector('[aria-label="Loading document"]')).not.toBeNull();

      resolveAgentsDoc(buildMockRepoFileContent('AGENTS.md'));
      await flushMicrotasks();

      expect(docsSection?.querySelector('.canvas-chat-prose h1')?.textContent).toContain('AGENTS');
      expect(docsSection?.querySelector('[aria-busy="true"]')).toBeNull();
      expect(docsSection?.querySelector('[aria-label="Loading document"]')).toBeNull();
      expect(readSpy.mock.calls.length).toBe(2);

      // Revisiting both docs while fresh must not trigger any further reads.
      const readmeRow = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('README.md'));
      expect(readmeRow).toBeDefined();
      readmeRow?.click();
      await flushMicrotasks();
      expect(readSpy.mock.calls.length).toBe(2);

      const agentsRowAgain = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Repository files"] button'),
      ).find((btn) => btn.textContent?.includes('AGENTS.md'));
      expect(agentsRowAgain).toBeDefined();
      agentsRowAgain?.click();
      await flushMicrotasks();
      expect(readSpy.mock.calls.length).toBe(2);
    } finally {
      readSpy.mockRestore();
      dispose();
      host.remove();
    }
  });
});
