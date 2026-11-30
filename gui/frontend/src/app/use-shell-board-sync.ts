import { createEffect, createSignal, onCleanup, onMount, untrack } from 'solid-js';
import { Events } from '@wailsio/runtime';
import type { AppActions, AppState } from '../context/app-context';
import { api, isWailsRuntime, onMockChange, onWailsRuntimeReady } from '../lib/api';
import { defaultIsWindowFocused, mountAlertCoordinator } from '../lib/alert-coordinator';
import { ensureProjectBoardForRepo, normalizeRepoPath } from '../lib/canvas-project';
import { invalidateEntityCache } from '../lib/entity-cache';
import { FABRIK_ISSUES_CHANGED } from '../lib/issue-events';
import { repoPathKey } from '../lib/repo';
import { FABRIK_REPO_INITIALIZED } from '../lib/repo-events';
import {
  fetchIssues as fetchCachedIssues,
  invalidateCanvasBoard,
  invalidateDropQueries,
  invalidateImproveQueries,
  invalidateIssueQueries,
  invalidateOutcomeQueries,
} from '../lib/queries';
import { installUnkernelSandboxListener } from '../lib/unkernel-runner';
import { mountChatActivityCoordinator } from '../stores/chat-activity-store';
import { type createDropStore, FABRIK_DROP_CHANGED } from '../stores/drop-store';
import type { createGraphStore } from '../stores/graph-store';
import { mountQueueCanvasListeners, type QueueStore } from '../stores/queue-store';
import { useNotificationCenter } from '../stores/notification-center-store';
import { useTerminalStore } from '../stores/terminal-store';
import type { useWorkbenchStore } from '../stores/workbench-prefs';
import { CANVAS_EVENT_CHAT_BOARD_CHANGED } from '../types/canvas';
import type { Issue } from '../types/issue';

export interface UseShellBoardSyncOptions {
  readonly state: AppState;
  readonly actions: AppActions;
  readonly dropStore: ReturnType<typeof createDropStore>;
  readonly queueStore: QueueStore;
  readonly graphStore: ReturnType<typeof createGraphStore>;
  readonly workbenchStore: ReturnType<typeof useWorkbenchStore>;
}

export function useShellBoardSync(opts: UseShellBoardSyncOptions) {
  const { state, actions, dropStore, queueStore, graphStore, workbenchStore } = opts;
  const [showMock, setShowMock] = createSignal(!isWailsRuntime());
  const [activeBoardId, setActiveBoardId] = createSignal<string | null>(null);
  const [activeProjectId, setActiveProjectId] = createSignal<string | null>(null);
  const [issues, setIssues] = createSignal<readonly Issue[]>([]);
  const [providers, setProviders] = createSignal<readonly string[]>([]);
  const [activeProvider, setActiveProvider] = createSignal<string>('opencode');
  const [pausedBoardIds, setPausedBoardIds] = createSignal<ReadonlySet<string>>(new Set());

  const notificationCenter = useNotificationCenter();
  const terminalStore = useTerminalStore();

  let repoSwitchSeq = 0;

  const queuePausedForBoard = (boardId: string | null): boolean =>
    boardId !== null &&
    boardId !== '' &&
    ((boardId === queueStore.state.boardId() && queueStore.state.paused()) ||
      pausedBoardIds().has(boardId));

  const clearShellForRepoSwitch = (): void => {
    setActiveBoardId(null);
    setActiveProjectId(null);
    setIssues([]);
    invalidateEntityCache();
    workbenchStore.setLiveJobContext(null);
    void dropStore.actions.refresh('');
    void queueStore.actions.refresh('');
    void graphStore.actions.refresh('');
  };

  const refreshBoardStores = async (projectId: string, boardId: string): Promise<void> => {
    await Promise.all([
      dropStore.actions.refresh(projectId),
      queueStore.actions.refresh(boardId),
      graphStore.actions.refresh(boardId),
    ]);
  };

  const ensureBoard = async (
    repo: string | null,
    linkedBoardId: string | null,
    switchSeq: number,
  ): Promise<void> => {
    const resolved = await ensureProjectBoardForRepo(repo, linkedBoardId);
    if (switchSeq !== repoSwitchSeq) {
      return;
    }
    if (resolved === null) {
      setActiveBoardId(null);
      setActiveProjectId(null);
      await dropStore.actions.refresh('');
      await queueStore.actions.refresh('');
      await graphStore.actions.refresh('');
      return;
    }
    void api.canvasTouchProject(resolved.projectId);
    setActiveProjectId(resolved.projectId);
    setActiveBoardId(resolved.boardId);
    await refreshBoardStores(resolved.projectId, resolved.boardId);
  };

  const fetchIssues = async (repo: string | null, switchSeq: number): Promise<void> => {
    if (switchSeq !== repoSwitchSeq) {
      return;
    }
    if (repo === null || repo === '') {
      setIssues([]);
      return;
    }
    try {
      const list = await fetchCachedIssues(repo);
      if (switchSeq !== repoSwitchSeq) {
        return;
      }
      setIssues(list);
    } catch {
      // Preserve prior behavior: ignore errors silently on shell background sync.
    }
  };

  const refreshProviders = async (): Promise<void> => {
    const discovery = await api.canvasACPDiscovery();
    if (discovery.isOk()) {
      setProviders(discovery.value.map((entry) => entry.provider));
    }
    const config = await api.canvasGetConfig();
    if (config.isErr()) {
      return;
    }
    const current = config.value.acp?.default_provider ?? '';
    if (current !== '') {
      setActiveProvider(current);
    }
    if (providers().length === 0) {
      const names = Object.keys(config.value.acp?.providers ?? {});
      if (names.length > 0) {
        setProviders(names);
      }
    }
  };

  const handleGraphChanged = (): void => {
    invalidateEntityCache();
    const bid = activeBoardId();
    if (bid !== null && bid !== '') {
      invalidateCanvasBoard(bid);
      void graphStore.actions.refresh(bid);
    }
    const repo = state.currentRepo;
    if (repo !== null && repo !== '') {
      invalidateIssueQueries(repo);
    }
  };

  const handleIssuesChanged = (event: Event): void => {
    const detail: unknown = Reflect.get(event, 'detail');
    const current = state.currentRepo;
    if (
      current === null ||
      current === '' ||
      typeof detail !== 'string' ||
      repoPathKey(detail) !== repoPathKey(current)
    ) {
      return;
    }
    invalidateIssueQueries(current);
    void fetchIssues(current, repoSwitchSeq);
  };

  const handleRepoInitialized = (event: Event): void => {
    const detail: unknown = Reflect.get(event, 'detail');
    const current = state.currentRepo;
    if (
      current === null ||
      current === '' ||
      typeof detail !== 'string' ||
      repoPathKey(detail) !== repoPathKey(current)
    ) {
      return;
    }
    invalidateIssueQueries(current);
    void fetchIssues(current, repoSwitchSeq);
    void ensureBoard(current, state.canvas.boardId, repoSwitchSeq);
  };

  const syncMockBanner = (): void => {
    setShowMock(!isWailsRuntime());
  };

  const handleDropChanged = (): void => {
    const pid = activeProjectId();
    invalidateDropQueries(pid ?? undefined);
    if (pid !== null && pid !== '') {
      void dropStore.actions.refresh(pid);
    }
  };

  onMount(() => {
    installUnkernelSandboxListener();
    const unsubscribe = onMockChange(() => syncMockBanner());
    const offRuntimeReady = onWailsRuntimeReady(() => syncMockBanner());
    onCleanup(unsubscribe);
    onCleanup(offRuntimeReady);
    void actions.refreshRepos().then(() => {
      syncMockBanner();
    });
    const bootSeq = repoSwitchSeq;
    void ensureBoard(state.currentRepo, state.canvas.boardId, bootSeq);
    void fetchIssues(state.currentRepo, bootSeq);
    void refreshProviders();
    window.addEventListener('fabrik:graph-changed', handleGraphChanged);
    window.addEventListener(FABRIK_ISSUES_CHANGED, handleIssuesChanged);
    window.addEventListener(FABRIK_DROP_CHANGED, handleDropChanged);
    window.addEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);

    let offDrop: (() => void) | undefined;
    let offQueueListeners: (() => void) | undefined;
    let offImprove: (() => void) | undefined;
    let offOutcome: (() => void) | undefined;
    let offBoardChanged: (() => void) | undefined;
    void notificationCenter.hydrate();
    const isTerminalSessionFocused = (sessionId: string, repoPath: string): boolean => {
      if (!defaultIsWindowFocused()) {
        return false;
      }
      if (normalizeRepoPath(repoPath) !== normalizeRepoPath(untrack(() => state.currentRepo))) {
        return false;
      }
      const dock = untrack(() => terminalStore.dock());
      const placement = dock.placement ?? 'bottom';
      const panelVisible =
        placement === 'bottom'
          ? dock.open
          : workbenchStore.prefsForScreen(untrack(() => state.screen)).activeTab === 'terminal';
      if (!panelVisible) {
        return false;
      }
      const activeTab = untrack(() => terminalStore.activeTabForRepo(repoPath));
      if (activeTab === null || !activeTab.panes.includes(sessionId)) {
        return false;
      }
      if (typeof document === 'undefined' || !(document.activeElement instanceof HTMLElement)) {
        return false;
      }
      return (
        document.activeElement.closest(
          '[data-tab-scope="terminal"], [data-testid="terminal-dock"]',
        ) !== null
      );
    };

    const offAlerts = mountAlertCoordinator({
      onNavigateScreen: (screen) => actions.setScreen(screen),
      getCurrentRepo: () => untrack(() => state.currentRepo),
      getCurrentScreen: () => untrack(() => state.screen),
      getActiveSessionId: () => untrack(() => state.canvas.sessionId),
      isTerminalSessionFocused,
    });
    const offChatActivity = mountChatActivityCoordinator();
    try {
      offDrop = Events.On('canvas-drop-updated', () => {
        const pid = untrack(activeProjectId);
        invalidateDropQueries(pid ?? undefined);
        if (pid !== null && pid !== '') {
          void dropStore.actions.refresh(pid);
        }
      });
      offQueueListeners = mountQueueCanvasListeners({
        getActiveBoardId: () => activeBoardId() ?? queueStore.state.boardId(),
        onQueueUpdated: (bid) => {
          invalidateCanvasBoard(bid);
          const repo = untrack(() => state.currentRepo);
          if (repo !== null && repo !== '') {
            invalidateIssueQueries(repo);
          }
          void graphStore.actions.refresh(bid);
        },
      });
      offImprove = Events.On('canvas-improve-updated', () => {
        const bid = untrack(activeBoardId);
        if (bid !== null && bid !== '') {
          invalidateImproveQueries(bid);
          void graphStore.actions.refresh(bid);
        }
      });
      offOutcome = Events.On('canvas-outcome-ready', () => {
        const bid = untrack(activeBoardId);
        if (bid !== null && bid !== '') {
          invalidateOutcomeQueries(bid);
          void graphStore.actions.refresh(bid);
        }
      });
      offBoardChanged = Events.On(CANVAS_EVENT_CHAT_BOARD_CHANGED, () => {
        window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
      });
    } catch {
      /* vite dev: no Wails event bus */
    }
    onCleanup(() => {
      offAlerts();
      offChatActivity();
      window.removeEventListener('fabrik:graph-changed', handleGraphChanged);
      window.removeEventListener(FABRIK_ISSUES_CHANGED, handleIssuesChanged);
      window.removeEventListener(FABRIK_DROP_CHANGED, handleDropChanged);
      window.removeEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);
      try {
        offDrop?.();
        offQueueListeners?.();
        offImprove?.();
        offOutcome?.();
        offBoardChanged?.();
      } catch {
        /* vite dev: nothing to unsubscribe */
      }
    });
  });

  let lastRepoForSwitch: string | null | undefined;

  createEffect(() => {
    const activeScreen = state.screen;
    const activeRepo = state.currentRepo;
    if (activeScreen === 'tracker') {
      notificationCenter.markSourceRead('queue', activeRepo);
    } else if (activeScreen === 'flows') {
      notificationCenter.markSourceRead('flow', activeRepo);
    }
  });

  createEffect(() => {
    const repo = state.currentRepo;
    const linked = state.canvas.boardId;
    const repoChanged = lastRepoForSwitch !== undefined && lastRepoForSwitch !== repo;
    lastRepoForSwitch = repo;
    const seq = repoChanged ? ++repoSwitchSeq : repoSwitchSeq;
    if (repoChanged) {
      clearShellForRepoSwitch();
      void fetchIssues(repo, seq);
    }
    void ensureBoard(repo, linked, seq);
  });

  return {
    showMock,
    activeBoardId,
    setActiveBoardId,
    activeProjectId,
    issues,
    providers,
    activeProvider,
    setActiveProvider,
    pausedBoardIds,
    setPausedBoardIds,
    queuePausedForBoard,
    refreshProviders,
  };
}
