import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import type { CanvasChatArtifact } from '../../types/canvas';
import { api } from '../../lib/api';
import { TurnArtifactsCard } from './turn-artifacts-card';
import { invalidateSessionArtifacts, subscribeSessionArtifacts } from './turn-artifacts-cache';
import type { ArtifactViewerTarget } from '../../context/app-context/types';

interface RestorableSpy {
  readonly mockRestore: () => void;
}

const spies: RestorableSpy[] = [];

beforeEach(() => {
  invalidateSessionArtifacts('cas-art-1');
  invalidateSessionArtifacts('cas-art-2');
});

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  document.body.innerHTML = '';
});

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the turn artifacts card');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await new Promise((resolve) => setTimeout(resolve, 0));
}

function artifact(overrides: Partial<CanvasChatArtifact> = {}): CanvasChatArtifact {
  return {
    id: 'cca-1',
    session_id: 'cas-art-1',
    message_id: 'm-1',
    kind: 'plan',
    title: 'Demo Plan',
    summary: 'A test plan',
    path: '.fabrik/specs/demo-plan.md',
    abs_path: '/repo/.fabrik/specs/demo-plan.md',
    scope: 'repo',
    mime_type: 'text/markdown',
    request_feedback: false,
    revision: 1,
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    ...overrides,
  };
}

function testNoop(): void {}

async function testNoopAsync(): Promise<void> {}

function createMockAppContext(opened: ArtifactViewerTarget[]): readonly [AppState, AppActions] {
  const noop = testNoop;
  const noopAsync = testNoopAsync;
  const [state] = createStore<AppState>({
    currentRepo: 'c:/Arbeit/fabrik',
    recentRepos: [],
    openTabs: ['c:/Arbeit/fabrik'],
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
  });
  const actions: AppActions = {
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
    openArtifactViewer: (target) => {
      opened.push(target);
    },
    closeArtifactViewer: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
  };
  return [state, actions] as const;
}

function mountCard(
  opened: ArtifactViewerTarget[],
  sessionId = 'cas-art-1',
  userMessageId = 'm-1',
): { readonly host: HTMLDivElement; readonly dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppContext.Provider value={createMockAppContext(opened)}>
        <TurnArtifactsCard sessionId={sessionId} userMessageId={userMessageId} />
      </AppContext.Provider>
    ),
    host,
  );
  return { host, dispose };
}

describe('TurnArtifactsCard', () => {
  test('lists the turn artifacts and opens the viewer on click', async () => {
    const list = spyOn(api, 'canvasChatListArtifacts').mockImplementation(() =>
      okAsync<readonly CanvasChatArtifact[], Error>([
        artifact(),
        artifact({
          id: 'cca-2',
          kind: 'walkthrough',
          title: 'Walkthrough',
          summary: '',
          path: 'walkthrough.md',
          revision: 2,
          request_feedback: true,
        }),
      ]),
    );
    spies.push(list);
    const opened: ArtifactViewerTarget[] = [];
    const { host, dispose } = mountCard(opened);

    try {
      const card = await waitFor(() =>
        host.querySelector<HTMLElement>('[data-testid="turn-artifacts-card"]'),
      );
      expect(card.textContent).toContain('Demo Plan');
      expect(card.textContent).toContain('A test plan');
      expect(card.textContent).toContain('Walkthrough');
      expect(card.textContent).toContain('Plan');
      expect(card.textContent).toContain('v2');
      expect(card.textContent).toContain('Review');
      expect(list.mock.calls[0]).toEqual(['cas-art-1']);

      const rows = card.querySelectorAll('[role="button"], button');
      expect(rows.length).toBe(2);
      (rows[0] as HTMLButtonElement).click();
      expect(opened).toEqual([
        {
          sessionId: 'cas-art-1',
          artifactId: 'cca-1',
          title: 'Demo Plan',
          path: '.fabrik/specs/demo-plan.md',
          kind: 'plan',
          scope: 'repo',
          revision: 1,
        },
      ]);
    } finally {
      dispose();
    }
  });

  test('renders nothing when the turn recorded no artifacts', async () => {
    const list = spyOn(api, 'canvasChatListArtifacts').mockImplementation(() =>
      okAsync<readonly CanvasChatArtifact[], Error>([]),
    );
    spies.push(list);
    const { host, dispose } = mountCard([]);

    try {
      await flush();
      expect(host.querySelector('[data-testid="turn-artifacts-card"]')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('only shows artifacts recorded for this turn', async () => {
    const list = spyOn(api, 'canvasChatListArtifacts').mockImplementation(() =>
      okAsync<readonly CanvasChatArtifact[], Error>([
        artifact(),
        artifact({ id: 'cca-9', message_id: 'm-2', title: 'Other Turn Doc' }),
      ]),
    );
    spies.push(list);
    const { host, dispose } = mountCard([]);

    try {
      const card = await waitFor(() =>
        host.querySelector<HTMLElement>('[data-testid="turn-artifacts-card"]'),
      );
      expect(card.textContent).toContain('Demo Plan');
      expect(card.textContent).not.toContain('Other Turn Doc');
    } finally {
      dispose();
    }
  });

  test('reloads in place when the session is invalidated', async () => {
    let titles = ['Demo Plan'];
    const list = spyOn(api, 'canvasChatListArtifacts').mockImplementation(() =>
      okAsync<readonly CanvasChatArtifact[], Error>(
        titles.map((title, index) =>
          artifact({ id: `cca-${index + 1}`, title, path: `${title}.md` }),
        ),
      ),
    );
    spies.push(list);
    const { host, dispose } = mountCard([]);

    try {
      const card = await waitFor(() =>
        host.querySelector<HTMLElement>('[data-testid="turn-artifacts-card"]'),
      );
      expect(card.textContent).toContain('Demo Plan');

      // The agent wrote another artifact mid-turn: the session event drops the memo.
      titles = ['Demo Plan', 'Follow-up Doc'];
      invalidateSessionArtifacts('cas-art-1');

      await waitFor(() =>
        host
          .querySelector<HTMLElement>('[data-testid="turn-artifacts-card"]')
          ?.textContent?.includes('Follow-up Doc') === true
          ? true
          : null,
      );
      const reloaded = host.querySelector<HTMLElement>('[data-testid="turn-artifacts-card"]');
      expect(reloaded?.textContent).toContain('Follow-up Doc');
      // Same DOM node: the card refreshed without remounting.
      expect(reloaded).toBe(card);
      expect(list.mock.calls.length).toBe(2);
    } finally {
      dispose();
    }
  });

  test('session subscribers hear an invalidate and stop after unsubscribe', () => {
    const heard: string[] = [];
    const stop = subscribeSessionArtifacts('cas-art-2', () => heard.push('m-2'));

    invalidateSessionArtifacts('cas-art-2');
    expect(heard).toEqual(['m-2']);

    stop();
    invalidateSessionArtifacts('cas-art-2');
    expect(heard).toEqual(['m-2']);
  });
});
