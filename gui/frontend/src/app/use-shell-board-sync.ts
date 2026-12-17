import { createEffect, createSignal, onCleanup, onMount, untrack } from 'solid-js';
import { Events } from '@wailsio/runtime';
import type { AppActions, AppState } from '../context/app-context';
import { api, isWailsRuntime, onMockChange, onWailsRuntimeReady } from '../lib/api';
import { mountAlertCoordinator } from '../lib/alert-coordinator';
import { planAutoReadActions } from '../lib/alert-coordinator/alert-mount';
import { ensureProjectBoardForRepo, normalizeProjectRepoPath } from '../lib/canvas-project';
import { invalidateEntityCache } from '../lib/entity-cache';
import { FABRIK_ISSUES_CHANGED } from '../lib/issue-events';
import { navigateToNotificationTarget } from '../lib/notification-navigation';
import { repoPathKey } from '../lib/repo';
import { FABRIK_REPO_INITIALIZED } from '../lib/repo-events';
import { scheduleIdleRoutePrefetch } from '../lib/route-prefetch';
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
import { subscribeFlowEvents } from '../stores/flow-store';
import type { createGraphStore } from '../stores/graph-store';
import { mountQueueCanvasListeners, type QueueStore } from '../stores/queue-store';
import { useNotificationCenter } from '../stores/notification-center-store';
import { loadWorkflowBySlug } from '../stores/flow-store';
import { useActiveView } from '../stores/active-view';
import { useTerminalStore } from '../stores/terminal-store';
import { isWindowFocused } from '../stores/window-focus';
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

  const notificationCenter = useNotificationCenter();
  const terminalStore = useTerminalStore();
  const activeView = useActiveView();

  let repoSwitchSeq = 0;
  let cancelIdlePrefetch: (() => void) | null = null;

  const stopIdlePrefetch = (): void => {
    if (cancelIdlePrefetch !== null) {
      cancelIdlePrefetch();
      cancelIdlePrefetch = null;
    }
  };

  const triggerIdlePrefetch = (): void => {
    stopIdlePrefetch();
    cancelIdlePrefetch = scheduleIdleRoutePrefetch(
      untrack(() => state.screen),
      () => ({
        repo: untrack(() => state.currentRepo),
        boardId: untrack(activeBoardId) ?? untrack(() => state.canvas.boardId) ?? null,
        projectId: untrack(activeProjectId),
        repoInitialized: untrack(() => state.repoInitialized),
        memFilterProject: untrack(() => state.memFilterProject),
      }),
    );
  };

  const queuePausedForBoard = (boardId: string | null): boolean =>
    boardId !== null &&
    boardId !== '' &&
    boardId === queueStore.state.boardId() &&
    queueStore.state.paused();

  /** Terminal panes the user can actually see for the active repo's dock/sidebar tab. */
  const visibleTerminalSessionIds = (repo: string | null): readonly string[] => {
    if (repo === null || repo === '') {
      return [];
    }
    const dock = terminalStore.dock();
    const placement = dock.placement ?? 'bottom';
    const panelVisible =
      placement === 'bottom'
        ? dock.open
        : workbenchStore.prefsForScreen(state.screen).activeTab === 'terminal';
    if (!panelVisible) {
      return [];
    }
    return terminalStore.activeTabForRepo(repo)?.panes ?? [];
  };

  const clearShellForRepoSwitch = (): void => {
    stopIdlePrefetch();
    setActiveBoardId(null);
    setActiveProjectId(null);
    setIssues([]);
    invalidateEntityCache();
    workbenchStore.setLiveJobContext(null);
    void dropStore.actions.refresh('');
    void queueStore.actions.refresh('');
    void graphStore.actions.refresh('');
  };

  const refreshBoardStores = async (
    projectId: string,
    boardId: string,
    repo?: string | null,
  ): Promise<void> => {
    await Promise.all([
      dropStore.actions.refresh(projectId),
      queueStore.actions.refresh(boardId, repo),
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
    await refreshBoardStores(resolved.projectId, resolved.boardId, repo);
    if (switchSeq !== repoSwitchSeq) {
      return;
    }
    triggerIdlePrefetch();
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
      if (
        normalizeProjectRepoPath(repoPath) !==
        normalizeProjectRepoPath(untrack(() => state.currentRepo))
      ) {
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
      onOpenNotificationTarget: (payload) => {
        navigateToNotificationTarget(
          {
            id: payload.id,
            dedupeKey: payload.dedupe_key,
            source: payload.source,
            screen: payload.screen,
            repoPath: payload.repo_path,
            boardId: payload.board_id,
            sessionId: payload.session_id,
            flowSlug: payload.flow_slug,
            terminalSessionId: payload.terminal_session_id,
          },
          {
            getCurrentRepo: () => untrack(() => state.currentRepo),
            setCurrentRepo: (repoPath) => actions.setCurrentRepo(repoPath),
            setScreen: (screen) => actions.setScreen(screen),
            navigateCanvas: (patch) => actions.navigateCanvas(patch),
            openTerminalDock: (repoPath) => terminalStore.openDock(repoPath),
            selectTerminalTabBySession: (repoPath, sessionId) =>
              terminalStore.selectTabBySession(repoPath, sessionId),
            loadWorkflowBySlug: (slug) => loadWorkflowBySlug(slug),
            markReadById: (id) => notificationCenter.markRead(id),
            markSessionRead: (sessionId) => notificationCenter.markSessionRead(sessionId),
            markTerminalSessionRead: (terminalSessionId) =>
              notificationCenter.markTerminalSessionRead(terminalSessionId),
            markSourceRead: (source, repoPath) =>
              notificationCenter.markSourceRead(source, repoPath),
          },
        );
      },
      getCurrentRepo: () => untrack(() => state.currentRepo),
      getCurrentScreen: () => untrack(() => state.screen),
      getActiveSessionId: () => untrack(() => state.canvas.sessionId),
      getActiveGraphSessionId: () => untrack(() => activeView.graphChatSessionId()),
      getVisibleTerminalSessionIds: () =>
        visibleTerminalSessionIds(untrack(() => state.currentRepo)),
      isTerminalSessionFocused,
    });
    const offChatActivity = mountChatActivityCoordinator();
    const offFlows = subscribeFlowEvents();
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
      stopIdlePrefetch();
      offAlerts();
      offChatActivity();
      offFlows();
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
  let wasWindowFocused = isWindowFocused();

  // Rehydrate on refocus so notifications inserted directly by Go (quota alerts)
  // or changed while unfocused enter the store and participate in auto-read.
  createEffect(() => {
    const focused = isWindowFocused();
    if (focused && !wasWindowFocused) {
      void notificationCenter.hydrate();
    }
    wasWindowFocused = focused;
  });

  // Single source of truth for auto-read: whenever the window is focused and the
  // user views an origin (chat, Graph chat tab, flow, terminal pane, Settings
  // usage), mark its unread notifications read. Scoped RPCs only fire for
  // matching unread rows, so repeat passes are no-ops.
  createEffect(() => {
    const focused = isWindowFocused();
    if (!focused) {
      return;
    }
    const items = notificationCenter.items();
    if (items.length === 0) {
      return;
    }
    const repo = state.currentRepo;
    const autoReads = planAutoReadActions(items, {
      screen: state.screen,
      repo,
      activeChatSessionId: state.canvas.sessionId,
      activeGraphChatSessionId: activeView.graphChatSessionId(),
      visibleTerminalSessionIds: visibleTerminalSessionIds(repo),
      isFocused: focused,
    });
    for (const action of autoReads) {
      switch (action.type) {
        case 'sessionRead':
          notificationCenter.markSessionRead(action.sessionId);
          break;
        case 'terminalRead':
          notificationCenter.markTerminalSessionRead(action.terminalSessionId);
          break;
        case 'sourceRead':
          notificationCenter.markSourceRead(action.source, action.repoPath);
          break;
        case 'markRead':
          notificationCenter.markRead(action.notificationId);
          break;
      }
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
    queuePausedForBoard,
    refreshProviders,
  };
}
