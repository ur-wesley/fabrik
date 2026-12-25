import { beforeEach, describe, expect, test } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { resetMockNotifications } from '../../lib/api/mock/mock-notifications';
import { emptyNavTarget } from '../../lib/nav-history';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { useNotificationPrefs } from '../../stores/notification-prefs';
import { emptyCanvasLink } from '../../types/canvas';
import { HeaderBar, type HeaderBarBadges } from './header-bar';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function createMockAppState(overrides: Partial<AppState> = {}): AppState {
  return {
    currentRepo: null,
    recentRepos: [],
    openTabs: [],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: true,
    screen: 'graph',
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

function mountHeaderBar(options?: {
  readonly state?: Partial<AppState>;
  readonly actions?: Partial<AppActions>;
  readonly badges?: HeaderBarBadges;
}): {
  readonly host: HTMLDivElement;
  readonly unmount: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const [state] = createStore<AppState>(createMockAppState(options?.state));
  const actions = createMockAppActions(options?.actions);
  const dispose = render(
    () => (
      <AppContext.Provider value={[state, actions]}>
        <HeaderBar badges={options?.badges} />
      </AppContext.Provider>
    ),
    host,
  );
  return {
    host,
    unmount: () => {
      dispose();
      host.remove();
    },
  };
}

function isNavDivider(el: Element): boolean {
  return el.tagName === 'SPAN' && el.classList.contains('bg-line-subtle');
}

describe('HeaderBar', () => {
  beforeEach(() => {
    resetMockNotifications();
    useNotificationCenter().resetForTests();
    useNotificationPrefs().setSoundsEnabled(true);
  });

  test('no longer renders the environment switcher; it lives in the footer', () => {
    const { host, unmount } = mountHeaderBar();
    try {
      expect(host.querySelector('[data-testid="env-switcher"]')).toBeNull();
    } finally {
      unmount();
    }
  });

  test('shows the Chat nav item normally and hides it when embedded', () => {
    const win = globalThis as unknown as { window: Record<string, unknown> };
    const normal = mountHeaderBar();
    try {
      expect(normal.host.querySelector('button[aria-label="Chat"]')).not.toBeNull();
    } finally {
      normal.unmount();
    }
    Reflect.set(win.window, '__FABRIK_EMBED__', {
      host: 't3',
      v: 1,
      parentOrigins: ['t3code://app'],
    });
    try {
      const embedded = mountHeaderBar();
      try {
        expect(embedded.host.querySelector('button[aria-label="Chat"]')).toBeNull();
        expect(embedded.host.querySelector('button[aria-label="Overview"]')).not.toBeNull();
      } finally {
        embedded.unmount();
      }
    } finally {
      Reflect.deleteProperty(win.window, '__FABRIK_EMBED__');
    }
  });

  test('uses non-magnifier compass icon for Lookup and omits removed clutter controls', () => {
    const { host, unmount } = mountHeaderBar();
    try {
      const lookupBtn = host.querySelector('button[aria-label="Lookup"]');
      expect(lookupBtn).not.toBeNull();
      expect(lookupBtn?.querySelector('.i-mdi-compass-outline')).not.toBeNull();
      expect(host.querySelector('.i-mdi-magnify')).toBeNull();

      expect(host.querySelector('[aria-label="Toggle Terminal dock"]')).toBeNull();
      expect(host.querySelector('[data-testid="header-terminal-running-badge"]')).toBeNull();
      expect(host.querySelector('[aria-label="More actions"]')).toBeNull();
      expect(host.querySelector('[data-testid="acp-status-dot"]')).toBeNull();
    } finally {
      unmount();
    }
  });

  test('exposes calm sounds toggle directly in the header quick actions', () => {
    const { host, unmount } = mountHeaderBar();
    try {
      const muteBtn = host.querySelector('button[aria-label="Mute calm sounds"]');
      expect(muteBtn).not.toBeNull();
      expect(muteBtn?.getAttribute('aria-pressed')).toBe('false');
      expect(muteBtn?.querySelector('.i-mdi-volume-high')).not.toBeNull();

      (muteBtn as HTMLButtonElement).click();

      const unmuteBtn = host.querySelector('button[aria-label="Unmute calm sounds"]');
      expect(unmuteBtn).not.toBeNull();
      expect(unmuteBtn?.getAttribute('aria-pressed')).toBe('true');
      expect(unmuteBtn?.querySelector('.i-mdi-volume-off')).not.toBeNull();
      expect(useNotificationPrefs().prefs().soundsEnabled).toBe(false);
    } finally {
      unmount();
    }
  });

  test('splits chrome into brand+nav, a caption drag zone, and screens+actions+window controls', () => {
    const { host, unmount } = mountHeaderBar();
    try {
      const primary = host.querySelector('nav[aria-label="Primary"]');
      const screens = host.querySelector('nav[aria-label="Screens"]');
      const caption = host.querySelector('.wails-nc-caption');
      expect(primary).not.toBeNull();
      expect(screens).not.toBeNull();
      expect(caption?.classList.contains('wails-drag')).toBe(true);
      expect(caption?.getAttribute('aria-hidden')).toBe('true');
      expect(primary?.closest('.wails-no-drag')).not.toBeNull();
      expect(screens?.closest('.wails-no-drag')).not.toBeNull();
      expect(host.querySelectorAll('.surface-toolbar').length).toBe(2);
    } finally {
      unmount();
    }
  });

  test('wires Drop drawer and New Idea / Root quick actions', () => {
    let drops = 0;
    let newRoots = 0;
    const { host, unmount } = mountHeaderBar({
      badges: { drop: 3 },
      actions: {
        toggleDropDrawer: () => {
          drops += 1;
        },
        requestNewRoot: () => {
          newRoots += 1;
        },
      },
    });
    try {
      const dropBtn = host.querySelector('button[aria-label="Toggle Drop drawer"]');
      const newRootBtn = host.querySelector('button[aria-label="New Idea or Root"]');
      expect(dropBtn).not.toBeNull();
      expect(dropBtn?.textContent).toContain('3');
      expect(newRootBtn).not.toBeNull();

      (dropBtn as HTMLButtonElement).click();
      (newRootBtn as HTMLButtonElement).click();
      expect(drops).toBe(1);
      expect(newRoots).toBe(1);
    } finally {
      unmount();
    }
  });

  test('keeps Chat in slot #1 with a divider before the Visualization & Control lenses', () => {
    const { host, unmount } = mountHeaderBar();
    try {
      const primary = host.querySelector('nav[aria-label="Primary"]');
      expect(primary).not.toBeNull();
      const labels = Array.from(primary?.querySelectorAll('button') ?? []).map(
        (btn) => btn.getAttribute('aria-label') ?? '',
      );
      expect(labels.slice(0, 4)).toEqual(['Navigate back', 'Navigate forward', 'Chat', 'Overview']);
      expect(labels).toEqual([
        'Navigate back',
        'Navigate forward',
        'Chat',
        'Overview',
        'Canvas',
        'Tasks',
        'Team',
        'Flows',
        'Next',
        'Improve',
        'Ideas',
      ]);
      const chatBtn = primary?.querySelector('button[aria-label="Chat"]');
      expect(chatBtn).not.toBeNull();
      const afterChat = chatBtn?.nextElementSibling;
      expect(afterChat?.getAttribute('aria-hidden')).toBe('true');
      expect(afterChat?.classList.contains('bg-line-subtle')).toBe(true);
    } finally {
      unmount();
    }
  });

  test('renders Overview primary nav and clickable brand chip', () => {
    const navigated: string[] = [];
    const { host, unmount } = mountHeaderBar({
      actions: {
        setScreen: (s) => navigated.push(s),
      },
    });
    try {
      const brandBtn = host.querySelector('button[aria-label="Project Overview"]');
      expect(brandBtn).not.toBeNull();
      const overviewNavBtn = host.querySelector(
        'nav[aria-label="Primary"] button[aria-label="Overview"]',
      );
      expect(overviewNavBtn).not.toBeNull();
      (brandBtn as HTMLButtonElement).click();
      (overviewNavBtn as HTMLButtonElement).click();
      expect(navigated).toEqual(['overview', 'overview']);
    } finally {
      unmount();
    }
  });

  test('enables Back and Forward buttons when history exists and fires actions on click', () => {
    let backs = 0;
    let forwards = 0;
    const { host, unmount } = mountHeaderBar({
      state: {
        canGoBack: true,
        canGoForward: true,
        backLabel: 'Tasks',
        forwardLabel: 'Settings · CLI & MCP',
      },
      actions: {
        goBack: () => {
          backs += 1;
        },
        goForward: () => {
          forwards += 1;
        },
      },
    });
    try {
      const backBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Navigate back"]');
      const fwdBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Navigate forward"]');
      expect(backBtn).not.toBeNull();
      expect(fwdBtn).not.toBeNull();
      expect(backBtn?.disabled).toBe(false);
      expect(fwdBtn?.disabled).toBe(false);

      backBtn?.click();
      fwdBtn?.click();
      expect(backs).toBe(1);
      expect(forwards).toBe(1);
    } finally {
      unmount();
    }
  });

  test('renders Notification Center bell in Zone 3 and unread attention dots on inactive screens', () => {
    const center = useNotificationCenter();
    center.record({
      kind: 'inputRequired',
      source: 'chat',
      title: 'Input needed',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      sessionId: 'sess-1',
    });
    center.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Build done',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      jobId: 'job-1',
    });

    const { host, unmount } = mountHeaderBar({
      state: { currentRepo: 'C:\\Arbeit\\alpha', screen: 'graph' },
    });
    try {
      expect(host.querySelectorAll('.surface-toolbar').length).toBe(2);
      const badge = host.querySelector('[data-testid="notification-center-badge"]');
      expect(badge?.textContent).toBe('2');

      expect(host.querySelector('[data-testid="nav-attention-chats"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="nav-attention-graph"]')).toBeNull();
    } finally {
      unmount();
    }
  });

  test('renders responsive nav labels that collapse to icons-only on narrower widths', () => {
    const { host, unmount } = mountHeaderBar({
      badges: { tasks: 49 },
    });
    try {
      const overviewBtn = host.querySelector<HTMLButtonElement>(
        'nav[aria-label="Primary"] button[aria-label="Overview"]',
      );
      expect(overviewBtn).not.toBeNull();
      expect(overviewBtn?.classList.contains('size-control-md')).toBe(true);
      expect(overviewBtn?.classList.contains('min-[1200px]:w-auto')).toBe(true);

      const overviewLabel = Array.from(overviewBtn?.querySelectorAll('span') ?? []).find(
        (el) => el.textContent === 'Overview',
      );
      expect(overviewLabel).not.toBeUndefined();
      expect(overviewLabel?.classList.contains('hidden')).toBe(true);
      expect(overviewLabel?.classList.contains('min-[1200px]:inline')).toBe(true);

      const tasksBtn = host.querySelector<HTMLButtonElement>(
        'nav[aria-label="Primary"] button[aria-label="Tasks"]',
      );
      expect(tasksBtn).not.toBeNull();
      const tasksBadge = Array.from(tasksBtn?.querySelectorAll('span') ?? []).find(
        (el) => el.textContent === '49',
      );
      expect(tasksBadge).not.toBeUndefined();
      expect(tasksBadge?.classList.contains('absolute')).toBe(true);
      expect(tasksBadge?.classList.contains('min-[1200px]:static')).toBe(true);

      const settingsBtn = host.querySelector<HTMLButtonElement>(
        'nav[aria-label="Screens"] button[aria-label="Settings"]',
      );
      expect(settingsBtn).not.toBeNull();
      expect(settingsBtn?.classList.contains('min-[1440px]:w-auto')).toBe(true);
      const settingsLabel = Array.from(settingsBtn?.querySelectorAll('span') ?? []).find(
        (el) => el.textContent === 'Settings',
      );
      expect(settingsLabel).not.toBeUndefined();
      expect(settingsLabel?.classList.contains('hidden')).toBe(true);
      expect(settingsLabel?.classList.contains('min-[1440px]:inline')).toBe(true);
    } finally {
      unmount();
    }
  });

  test('renders Chat in slot #1 with a divider before the Visualization lenses', () => {
    const { host, unmount } = mountHeaderBar();
    try {
      const primary = host.querySelector('nav[aria-label="Primary"]');
      expect(primary).not.toBeNull();
      const labels = Array.from(primary?.querySelectorAll('button[aria-label]') ?? []).map((btn) =>
        btn.getAttribute('aria-label'),
      );
      expect(labels).toEqual([
        'Navigate back',
        'Navigate forward',
        'Chat',
        'Overview',
        'Canvas',
        'Tasks',
        'Team',
        'Flows',
        'Next',
        'Improve',
        'Ideas',
      ]);

      const kids = Array.from(primary?.children ?? []);
      const indexOfLabel = (label: string): number =>
        kids.findIndex(
          (el) =>
            el.querySelector(`button[aria-label="${label}"]`) !== null ||
            (el.tagName === 'BUTTON' && el.getAttribute('aria-label') === label),
        );
      const chatIdx = indexOfLabel('Chat');
      const overviewIdx = indexOfLabel('Overview');
      expect(chatIdx).toBeGreaterThanOrEqual(0);
      expect(overviewIdx).toBeGreaterThan(chatIdx);
      expect(kids.slice(chatIdx + 1, overviewIdx).filter(isNavDivider).length).toBe(1);
    } finally {
      unmount();
    }
  });
});
