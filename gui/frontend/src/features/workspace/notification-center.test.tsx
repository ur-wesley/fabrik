import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { resetMockNotifications } from '../../lib/api/mock/mock-notifications';
import { emptyNavTarget } from '../../lib/nav-history';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { emptyCanvasLink } from '../../types/canvas';
import { NotificationCenter } from './notification-center';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function createMockAppState(overrides: Partial<AppState> = {}): AppState {
  return {
    currentRepo: 'C:\\Arbeit\\alpha',
    recentRepos: [],
    openTabs: ['C:\\Arbeit\\alpha', 'C:\\Arbeit\\beta'],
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

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

describe('NotificationCenter', () => {
  beforeEach(() => {
    resetMockNotifications();
    useNotificationCenter().resetForTests();
  });

  test('renders unread badge, opens popover, filters items, and jumps to target on click', async () => {
    const center = useNotificationCenter();
    center.record({
      dedupeKey: 'question:q-1',
      kind: 'inputRequired',
      source: 'chat',
      title: 'Approval needed',
      body: 'Run deploy?',
      repoPath: 'C:\\Arbeit\\beta',
      boardId: 'cb-beta',
      screen: 'chats',
      sessionId: 'sess-beta',
    });
    center.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Done · Build API',
      body: 'Completed cleanly',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      jobId: 'job-1',
    });

    const switchedRepos: string[] = [];
    const navigatedScreens: string[] = [];
    const canvasPatches: unknown[] = [];

    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState());
    const actions = createMockAppActions({
      setCurrentRepo: (repo) => switchedRepos.push(repo),
      setScreen: (scr) => navigatedScreens.push(scr),
      navigateCanvas: (patch) => canvasPatches.push(patch),
    });

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <NotificationCenter />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      const badge = host.querySelector('[data-testid="notification-center-badge"]');
      expect(badge?.textContent).toBe('2');

      const trigger = host.querySelector<HTMLButtonElement>(
        '[data-testid="notification-center-trigger"]',
      );
      expect(trigger).not.toBeNull();
      trigger?.click();
      await flush();

      const popover = document.body.querySelector('[data-testid="notification-center-popover"]');
      expect(popover).not.toBeNull();
      expect(popover?.textContent).toContain('Approval needed');
      expect(popover?.textContent).toContain('Done · Build API');

      // Filter by "Done"
      const doneRadio = popover?.querySelector<HTMLInputElement>(
        'input[type="radio"][value="done"]',
      );
      expect(doneRadio).not.toBeNull();
      doneRadio?.click();
      await flush();
      expect(popover?.textContent).toContain('Done · Build API');
      expect(popover?.textContent).not.toContain('Approval needed');

      // Switch back to All and click chat notification to deep-link + mark read.
      const allRadio = popover?.querySelector<HTMLInputElement>('input[type="radio"][value="all"]');
      expect(allRadio).not.toBeNull();
      allRadio?.click();
      await flush();

      const row = Array.from(
        popover?.querySelectorAll('[data-testid^="notification-row-"]') ?? [],
      ).find((el) => el.textContent?.includes('Approval needed'));
      const rowBtn = row?.querySelector('button');
      expect(rowBtn).not.toBeNull();
      rowBtn?.click();
      await flush();

      expect(switchedRepos).toEqual(['C:\\Arbeit\\beta']);
      expect(navigatedScreens).toEqual(['chats']);
      expect(canvasPatches).toEqual([{ boardId: 'cb-beta', sessionId: 'sess-beta' }]);
      expect(center.unreadCount()).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  describe('on a remote environment', () => {
    afterEach(() => {
      setActiveEnvForTest('local');
    });

    test('labels the inbox as This machine, because it lists only local notifications', async () => {
      setActiveEnvForTest('remote-1');
      useNotificationCenter().record({
        kind: 'taskDone',
        source: 'queue',
        title: 'Local build finished',
        body: 'Completed on this machine',
        repoPath: 'C:\\Arbeit\\alpha',
        screen: 'chats',
        jobId: 'job-local',
      });
      const host = document.createElement('div');
      document.body.appendChild(host);
      const [state] = createStore<AppState>(createMockAppState());
      const dispose = render(
        () => (
          <AppContext.Provider value={[state, createMockAppActions()]}>
            <NotificationCenter />
          </AppContext.Provider>
        ),
        host,
      );
      try {
        host
          .querySelector<HTMLButtonElement>('[data-testid="notification-center-trigger"]')
          ?.click();
        await flush();
        const header = document.body.querySelector('[data-testid="notification-center-popover"]');
        expect(header?.textContent).toContain('This machine');
      } finally {
        dispose();
        host.remove();
      }
    });
  });

  test('clicking a quota notification opens Usage and marks it read', async () => {
    const center = useNotificationCenter();
    center.record({
      kind: 'quota',
      source: 'queue',
      title: 'Claude quota low',
      body: '12% left this window',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      jobId: 'quota-1',
    });

    const openedSections: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState());
    const dispose = render(
      () => (
        <AppContext.Provider
          value={[
            state,
            createMockAppActions({
              openSettings: (section) => openedSections.push(section ?? ''),
            }),
          ]}
        >
          <NotificationCenter />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      host.querySelector<HTMLButtonElement>('[data-testid="notification-center-trigger"]')?.click();
      await flush();

      const popover = document.body.querySelector('[data-testid="notification-center-popover"]');
      const row = Array.from(
        popover?.querySelectorAll('[data-testid^="notification-row-"]') ?? [],
      ).find((el) => el.textContent?.includes('Claude quota low'));
      expect(row).not.toBeUndefined();
      row?.querySelector('button')?.click();
      await flush();

      expect(openedSections).toEqual(['usage']);
      expect(center.unreadCount()).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('supports mark all read and clear all actions', async () => {
    const center = useNotificationCenter();
    center.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Job 1',
      screen: 'chats',
      jobId: 'j-1',
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createMockAppState());
    const dispose = render(
      () => (
        <AppContext.Provider value={[state, createMockAppActions()]}>
          <NotificationCenter />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      host.querySelector<HTMLButtonElement>('[data-testid="notification-center-trigger"]')?.click();
      await flush();

      const popover = document.body.querySelector('[data-testid="notification-center-popover"]');
      const markAllBtn = Array.from(popover?.querySelectorAll('button') ?? []).find((btn) =>
        btn.textContent?.includes('Mark all read'),
      );
      markAllBtn?.click();
      await flush();
      expect(center.unreadCount()).toBe(0);

      const clearBtn = popover?.querySelector<HTMLButtonElement>(
        'button[aria-label="Clear all notifications"]',
      );
      clearBtn?.click();
      await flush();
      expect(center.items().length).toBe(0);
      expect(popover?.textContent).toContain('No notifications yet');
    } finally {
      dispose();
      host.remove();
    }
  });
});
