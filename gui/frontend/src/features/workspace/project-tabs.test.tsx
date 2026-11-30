import { afterAll, beforeAll, describe, expect, test } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { resetMockNotifications } from '../../lib/api/mock/mock-notifications';
import { emptyNavTarget } from '../../lib/nav-history';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { emptyCanvasLink } from '../../types/canvas';
import { ProjectTabs } from './project-tabs';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

const origDocGetAnimations = Reflect.get(document, 'getAnimations');
const origElGetAnimations = Reflect.get(Element.prototype, 'getAnimations');
const origElAnimate = Reflect.get(Element.prototype, 'animate');
const origKeyframeEffect = Reflect.get(globalThis, 'KeyframeEffect');
const origSetPointerCapture = Reflect.get(Element.prototype, 'setPointerCapture');
const origReleasePointerCapture = Reflect.get(Element.prototype, 'releasePointerCapture');

beforeAll(() => {
  if (typeof Reflect.get(document, 'getAnimations') !== 'function') {
    Reflect.set(document, 'getAnimations', () => []);
  }
  if (typeof Reflect.get(Element.prototype, 'getAnimations') !== 'function') {
    Reflect.set(Element.prototype, 'getAnimations', () => []);
  }
  Reflect.set(Element.prototype, 'animate', () => ({
    finished: Promise.resolve(),
    cancel: () => undefined,
  }));
  if (typeof Reflect.get(globalThis, 'KeyframeEffect') !== 'function') {
    Reflect.set(globalThis, 'KeyframeEffect', function KeyframeEffect() {
      return undefined;
    });
  }
  if (typeof Reflect.get(Element.prototype, 'setPointerCapture') !== 'function') {
    Reflect.set(Element.prototype, 'setPointerCapture', () => undefined);
  }
  if (typeof Reflect.get(Element.prototype, 'releasePointerCapture') !== 'function') {
    Reflect.set(Element.prototype, 'releasePointerCapture', () => undefined);
  }
});

afterAll(() => {
  Reflect.set(document, 'getAnimations', origDocGetAnimations);
  Reflect.set(Element.prototype, 'getAnimations', origElGetAnimations);
  Reflect.set(Element.prototype, 'animate', origElAnimate);
  Reflect.set(globalThis, 'KeyframeEffect', origKeyframeEffect);
  Reflect.set(Element.prototype, 'setPointerCapture', origSetPointerCapture);
  Reflect.set(Element.prototype, 'releasePointerCapture', origReleasePointerCapture);
});

const ALPHA = 'C:\\Arbeit\\alpha';
const BETA = 'C:\\Arbeit\\beta';
const GAMMA = 'C:\\Arbeit\\gamma';

function createMockAppState(overrides: Partial<AppState> = {}): AppState {
  return {
    currentRepo: ALPHA,
    recentRepos: [],
    openTabs: [ALPHA, BETA, GAMMA],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    collapsedLanes: [],
    memFilterProject: true,
    screen: 'tasks',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
    ...overrides,
  };
}

function createMockAppActions(
  getState: () => AppState,
  setState: (patch: Partial<AppState>) => void,
  overrides: Partial<AppActions> = {},
): AppActions {
  return {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: (repo) => {
      setState({ currentRepo: repo });
    },
    closeTab: (path) => {
      setState({ openTabs: getState().openTabs.filter((t) => t !== path) });
    },
    reorderTab: (fromIndex, toIndex) => {
      const tabs = getState().openTabs;
      if (
        fromIndex === toIndex ||
        fromIndex < 0 ||
        fromIndex >= tabs.length ||
        toIndex < 0 ||
        toIndex >= tabs.length
      ) {
        return;
      }
      const next = [...tabs];
      const [moved] = next.splice(fromIndex, 1);
      if (moved === undefined) {
        return;
      }
      next.splice(toIndex, 0, moved);
      setState({ openTabs: next });
    },
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: noop,
    setPickerQuery: noop,
    movePicker: noop,
    setSearchQuery: noop,
    setActiveLaneFilter: noop,
    setCollapsedLanes: noop,
    toggleCollapsedLane: noop,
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
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
    ...overrides,
  };
}

function mountTabs(options?: {
  readonly state?: Partial<AppState>;
  readonly actions?: Partial<AppActions>;
}) {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const [state, setState] = createStore<AppState>(createMockAppState(options?.state));
  const actions = createMockAppActions(() => state, setState, options?.actions);
  const dispose = render(
    () => (
      <AppContext.Provider value={[state, actions]}>
        <ProjectTabs />
      </AppContext.Provider>
    ),
    host,
  );
  return {
    host,
    state,
    actions,
    unmount: () => {
      dispose();
      host.remove();
    },
  };
}

function findTab(host: HTMLElement, path: string): HTMLElement | null {
  return (
    [...host.querySelectorAll<HTMLElement>('[data-project-tab]')].find(
      (el) => el.getAttribute('data-project-tab') === path,
    ) ?? null
  );
}

function tabPaths(host: HTMLElement): string[] {
  return [...host.querySelectorAll<HTMLElement>('[data-project-tab]')].map(
    (el) => el.getAttribute('data-project-tab') ?? '',
  );
}

function readTranslateOffset(el: HTMLElement): { readonly x: number; readonly y: number } {
  const raw = el.style.getPropertyValue('--dnd-translate').trim();
  if (raw === '') {
    return { x: 0, y: 0 };
  }
  const parts = raw.split(/\s+/u);
  const x = Number.parseFloat(parts[0] ?? '0');
  const y = Number.parseFloat(parts[1] ?? '0');
  return {
    x: Number.isFinite(x) ? x : 0,
    y: Number.isFinite(y) ? y : 0,
  };
}

function barRect(): DOMRect {
  return {
    left: 0,
    top: 0,
    right: 400,
    bottom: 32,
    width: 400,
    height: 32,
    x: 0,
    y: 0,
    toJSON: () => ({}),
  } as DOMRect;
}

function readPxVar(el: HTMLElement, name: string, fallback = 0): number {
  const raw = el.style.getPropertyValue(name).trim();
  if (raw === '') {
    return fallback;
  }
  const parsed = Number.parseFloat(raw);
  return Number.isFinite(parsed) ? parsed : fallback;
}

function patchOverlayRect(overlay: HTMLElement): void {
  overlay.getBoundingClientRect = () => {
    const offset = readTranslateOffset(overlay);
    const left = readPxVar(overlay, '--dnd-left', 0) + offset.x;
    const top = readPxVar(overlay, '--dnd-top', 2) + offset.y;
    const width = readPxVar(overlay, '--dnd-width', 96);
    const height = readPxVar(overlay, '--dnd-height', 28);
    return {
      left,
      top,
      right: left + width,
      bottom: top + height,
      width,
      height,
      x: left,
      y: top,
      toJSON: () => ({}),
    } as DOMRect;
  };
}

function mockTabRects(host: HTMLElement): () => void {
  const bar = host.firstElementChild;
  document.body.getBoundingClientRect = barRect;
  host.getBoundingClientRect = barRect;
  if (bar instanceof HTMLElement) {
    bar.getBoundingClientRect = barRect;
  }
  const tablist = host.querySelector<HTMLElement>('[role="tablist"]');
  if (tablist !== null) {
    tablist.getBoundingClientRect = barRect;
  }
  const tabs = [...host.querySelectorAll<HTMLElement>('[data-project-tab]')];
  tabs.forEach((tab, index) => {
    tab.getBoundingClientRect = () => {
      const currentIndex = [...host.querySelectorAll<HTMLElement>('[data-project-tab]')].indexOf(
        tab,
      );
      const slot = currentIndex >= 0 ? currentIndex : index;
      const offset = readTranslateOffset(tab);
      const left = slot * 100 + offset.x;
      const right = left + 96;
      const top = 2 + offset.y;
      const bottom = top + 28;
      return {
        left,
        top,
        right,
        bottom,
        width: 96,
        height: 28,
        x: left,
        y: top,
        toJSON: () => ({}),
      } as DOMRect;
    };
  });

  const existingOverlay = host.querySelector<HTMLElement>('[data-dnd-overlay]');
  if (existingOverlay !== null) {
    patchOverlayRect(existingOverlay);
  }
  const observer = new MutationObserver(() => {
    const overlay = host.querySelector<HTMLElement>('[data-dnd-overlay]');
    if (overlay !== null) {
      patchOverlayRect(overlay);
    }
  });
  observer.observe(host, { childList: true, subtree: true });
  return () => observer.disconnect();
}

const flush = async (ms = 30): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

describe('ProjectTabs sortable tabs', () => {
  test('renders tabs in order, activates on click, and closes on close button click', async () => {
    const mounted = mountTabs();
    try {
      await flush(10);
      expect(tabPaths(mounted.host)).toEqual([ALPHA, BETA, GAMMA]);

      const betaTab = findTab(mounted.host, BETA);
      expect(betaTab).not.toBeNull();
      betaTab?.click();
      await flush(10);
      expect(mounted.state.currentRepo).toBe(BETA);

      const closeGamma = [...mounted.host.querySelectorAll<HTMLButtonElement>('button')].find(
        (btn) => btn.getAttribute('aria-label') === `Close ${GAMMA}`,
      );
      expect(closeGamma).not.toBeUndefined();
      expect(closeGamma?.className.includes('opacity-0')).toBe(false);
      closeGamma?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
      closeGamma?.click();
      await flush(10);
      expect(mounted.state.openTabs).toEqual([ALPHA, BETA]);
      expect(tabPaths(mounted.host)).toEqual([ALPHA, BETA]);
    } finally {
      mounted.unmount();
    }
  });

  test('reorders tabs via keyboard sorting and preserves active repo', async () => {
    const mounted = mountTabs();
    const stopRectMock = mockTabRects(mounted.host);
    try {
      await flush(10);

      const alphaTab = findTab(mounted.host, ALPHA);
      expect(alphaTab).not.toBeNull();
      alphaTab?.focus();
      alphaTab?.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      await flush(25);

      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
      await flush(40);

      expect(
        mounted.host
          .querySelector('[data-project-tab-overlay]')
          ?.getAttribute('data-project-tab-overlay'),
      ).toBe(ALPHA);
      expect(findTab(mounted.host, ALPHA)?.getAttribute('data-ghost')).toBe('true');

      document.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      await flush(120);

      expect(mounted.state.openTabs).toEqual([BETA, ALPHA, GAMMA]);
      expect(tabPaths(mounted.host)).toEqual([BETA, ALPHA, GAMMA]);
      expect(mounted.state.currentRepo).toBe(ALPHA);
      expect(mounted.host.querySelector('[data-project-tab-overlay]') === null).toBe(true);
      expect(findTab(mounted.host, ALPHA)?.getAttribute('data-ghost')).toBeNull();
    } finally {
      stopRectMock();
      mounted.unmount();
    }
  });

  test('restores initial tab order when keyboard drag is canceled with Escape', async () => {
    const mounted = mountTabs();
    const stopRectMock = mockTabRects(mounted.host);
    try {
      await flush(10);

      const alphaTab = findTab(mounted.host, ALPHA);
      expect(alphaTab).not.toBeNull();
      alphaTab?.focus();
      alphaTab?.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      await flush(25);

      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
      await flush(40);
      expect(mounted.state.openTabs).toEqual([BETA, ALPHA, GAMMA]);

      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await flush(120);

      expect(mounted.state.openTabs).toEqual([ALPHA, BETA, GAMMA]);
      expect(tabPaths(mounted.host)).toEqual([ALPHA, BETA, GAMMA]);
      expect(mounted.host.querySelector('[data-project-tab-overlay]') === null).toBe(true);
      expect(findTab(mounted.host, ALPHA)?.getAttribute('data-ghost')).toBeNull();
    } finally {
      stopRectMock();
      mounted.unmount();
    }
  });

  test('reorders tabs via pointer drag with live ghost/overlay preview and no active repo switch', async () => {
    const mounted = mountTabs({ state: { currentRepo: BETA } });
    const stopRectMock = mockTabRects(mounted.host);
    try {
      await flush(10);

      const alphaTab = findTab(mounted.host, ALPHA);
      expect(alphaTab).not.toBeNull();

      alphaTab?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 1,
          clientX: 40,
          clientY: 16,
        }),
      );
      alphaTab?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 1,
          clientX: 50,
          clientY: 16,
        }),
      );
      await flush(30);

      alphaTab?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 1,
          clientX: 150,
          clientY: 16,
        }),
      );
      await flush(60);

      expect(mounted.state.openTabs).toEqual([BETA, ALPHA, GAMMA]);
      expect(tabPaths(mounted.host)).toEqual([BETA, ALPHA, GAMMA]);
      expect(
        mounted.host
          .querySelector('[data-project-tab-overlay]')
          ?.getAttribute('data-project-tab-overlay'),
      ).toBe(ALPHA);
      expect(findTab(mounted.host, ALPHA)?.getAttribute('data-ghost')).toBe('true');

      alphaTab?.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 1,
          clientX: 150,
          clientY: 16,
        }),
      );
      // Simulated browser click fired right after pointerup on dragged tab should be suppressed.
      alphaTab?.click();
      await flush(120);

      expect(mounted.state.openTabs).toEqual([BETA, ALPHA, GAMMA]);
      expect(tabPaths(mounted.host)).toEqual([BETA, ALPHA, GAMMA]);
      expect(mounted.state.currentRepo).toBe(BETA);
      expect(mounted.host.querySelector('[data-project-tab-overlay]') === null).toBe(true);
      expect(findTab(mounted.host, ALPHA)?.getAttribute('data-ghost')).toBeNull();
    } finally {
      stopRectMock();
      mounted.unmount();
    }
  });

  test('uses single-axis thin x-scrollbar and auto-scrolls horizontally on wheel and drag edge', async () => {
    const delta = 'C:\\Arbeit\\delta';
    const mounted = mountTabs({
      state: { openTabs: [ALPHA, BETA, GAMMA, delta], currentRepo: ALPHA },
    });
    const stopRectMock = mockTabRects(mounted.host);
    try {
      await flush(10);

      const outer = mounted.host.firstElementChild;
      const tablist = mounted.host.querySelector<HTMLElement>('[role="tablist"]');
      expect(outer instanceof HTMLElement).toBe(true);
      expect(tablist).not.toBeNull();
      expect(outer?.className.includes('overflow-hidden')).toBe(true);
      expect(outer?.className.includes('overflow-x-auto')).toBe(false);
      expect(tablist?.className.includes('overflow-x-auto')).toBe(true);
      expect(tablist?.className.includes('overflow-y-hidden')).toBe(true);

      if (tablist !== null) {
        Object.defineProperty(tablist, 'clientWidth', { value: 220, configurable: true });
        Object.defineProperty(tablist, 'scrollWidth', { value: 420, configurable: true });
        Object.defineProperty(tablist, 'clientHeight', { value: 28, configurable: true });
        Object.defineProperty(tablist, 'scrollHeight', { value: 28, configurable: true });
        tablist.style.overflowX = 'auto';
        tablist.style.overflowY = 'hidden';
        tablist.getBoundingClientRect = () =>
          ({
            left: 0,
            top: 0,
            right: 220,
            bottom: 32,
            width: 220,
            height: 32,
            x: 0,
            y: 0,
            toJSON: () => ({}),
          }) as DOMRect;
      }

      // Vertical mouse wheel over overflowing tablist scrolls horizontally.
      tablist?.dispatchEvent(
        Object.assign(new window.MouseEvent('wheel', { bubbles: true, cancelable: true }), {
          deltaX: 0,
          deltaY: 40,
        }),
      );
      expect(tablist?.scrollLeft).toBe(40);

      // Dragging near the right auto-scroll edge scrolls tablist.scrollLeft forward.
      const alphaTab = findTab(mounted.host, ALPHA);
      expect(alphaTab).not.toBeNull();
      const origElementFromPoint = Reflect.get(document, 'elementFromPoint');
      Reflect.set(document, 'elementFromPoint', () => tablist);
      try {
        alphaTab?.dispatchEvent(
          new PointerEvent('pointerdown', {
            bubbles: true,
            button: 0,
            isPrimary: true,
            pointerId: 1,
            clientX: 40,
            clientY: 16,
          }),
        );
        alphaTab?.dispatchEvent(
          new PointerEvent('pointermove', {
            bubbles: true,
            isPrimary: true,
            pointerId: 1,
            clientX: 50,
            clientY: 16,
          }),
        );
        await flush(30);

        alphaTab?.dispatchEvent(
          new PointerEvent('pointermove', {
            bubbles: true,
            isPrimary: true,
            pointerId: 1,
            clientX: 210,
            clientY: 16,
          }),
        );
        await flush(80);

        expect((tablist?.scrollLeft ?? 0) > 40).toBe(true);

        alphaTab?.dispatchEvent(
          new PointerEvent('pointerup', {
            bubbles: true,
            button: 0,
            isPrimary: true,
            pointerId: 1,
            clientX: 210,
            clientY: 16,
          }),
        );
        await flush(120);
      } finally {
        Reflect.set(document, 'elementFromPoint', origElementFromPoint);
      }
    } finally {
      stopRectMock();
      mounted.unmount();
    }
  });

  test('shows unread done and input-required indicators on inactive project tabs only', () => {
    resetMockNotifications();
    const center = useNotificationCenter();
    center.resetForTests();
    center.record({
      kind: 'inputRequired',
      source: 'chat',
      title: 'Question waiting',
      repoPath: BETA,
      screen: 'chats',
      sessionId: 'sess-b',
    });
    center.record({
      kind: 'taskDone',
      source: 'terminal',
      title: 'go test',
      repoPath: GAMMA,
      screen: 'tasks',
      terminalSessionId: 'term-g',
    });
    center.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Alpha job',
      repoPath: ALPHA,
      screen: 'tracker',
      jobId: 'j-a',
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state, setState] = createStore<AppState>(createMockAppState({ currentRepo: ALPHA }));
    const actions = createMockAppActions(
      () => state,
      (patch) => setState(patch),
    );
    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <ProjectTabs />
        </AppContext.Provider>
      ),
      host,
    );

    const findAttention = (tab: string): Element | undefined =>
      Array.from(host.querySelectorAll('[data-testid^="project-tab-attention-"]')).find(
        (el) => el.getAttribute('data-testid') === `project-tab-attention-${tab}`,
      );

    try {
      // Active tab (ALPHA) hides tab attention pill; inactive BETA and GAMMA show theirs.
      expect(findAttention(ALPHA)).toBeUndefined();
      const betaAtt = findAttention(BETA);
      expect(betaAtt).toBeDefined();
      expect(betaAtt?.getAttribute('aria-label')).toContain('Awaiting input');

      const gammaAtt = findAttention(GAMMA);
      expect(gammaAtt).toBeDefined();
      expect(gammaAtt?.getAttribute('aria-label')).toContain('Completed work');

      // Clearing BETA's unread item removes its indicator.
      center.markSessionRead('sess-b');
      expect(findAttention(BETA)).toBeUndefined();
    } finally {
      dispose();
      host.remove();
      center.resetForTests();
    }
  });
});
