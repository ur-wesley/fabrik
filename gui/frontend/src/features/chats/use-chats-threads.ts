/* oxlint-disable eslint/max-lines -- Thread list owns fetching, filtering, pinning, rename/archive/delete and hidden-screen quiescence in one lifecycle. */
import { createEffect, createMemo, createSignal, on, onCleanup, onMount, untrack } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { onPaletteCommand } from '../../lib/palette-events';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import type { CanvasACPSession, SessionDiffStat } from '../../types/canvas';
import { fabrikRouter } from '../../router';
import { subscribeChatListRefresh } from './chat-list-events';
import { resolveChatBoardDetailed } from './chat-board-bootstrap';
import { chatBoardDeps } from './chat-board-deps';
import {
  consumeNewHomeChatRequest,
  startNewHomeChat,
  takeHomeChatPrompt,
} from './home-chat-intent';
import { prefillNewThread } from './open-chat-handler';
import { interruptOrRecoverIdleSession } from './chat-stream-helpers';
import type { ChatViewFilter } from './chats-types';
import { isBuildThread } from './chats-types';
import {
  fetchChatThreadsCached,
  filterThreads,
  getCachedChatThreads,
  nextSelectionAfterLoad,
  type ChatBoardMeta,
  type ThreadsLoadResult,
  type ThreadsLoadTarget,
} from './chats-loader';
import {
  compareChatThreadsDesc,
  getPinned,
  isChatArchived,
  togglePinned,
  type ChatThreadItem,
} from './chats-types';
import { createHomeThreadState } from './home-thread-state';

export { chatBoardDeps };

export interface UseChatsThreadsOptions {
  readonly projectId: () => string | undefined;
  readonly boardId: () => string | undefined;
  readonly repoPath: () => string | undefined;
  readonly initialSessionId: () => string | null | undefined;
  readonly screen: () => string;
  readonly canvasSessionId: () => string | null | undefined;
  readonly onSessionSelected?: (boardId: string | null, sessionId: string | null) => void;
  readonly onToggleLeftCollapsed: () => void;
  readonly onToggleRightCollapsed: () => void;
}

/**
 * Thread fetching, filtering, pinning, renaming, archive/delete, and Wails sync for ChatsView.
 */
export function useChatsThreads(opts: UseChatsThreadsOptions) {
  const [threads, setThreads] = createSignal<readonly ChatThreadItem[]>([]);
  const [boardMetaById, setBoardMetaById] = createSignal<Record<string, ChatBoardMeta>>({});
  const [awaitingProject, setAwaitingProject] = createSignal(true);
  const [selectedBoardId, setSelectedBoardId] = createSignal<string | null>(null);
  const [selectedSessionId, setSelectedSessionId] = createSignal<string | null>(
    opts.initialSessionId() ?? null,
  );
  const { markWorking } = useChatActivityStore();
  const [resolvedRepoPath, setResolvedRepoPath] = createSignal<string>('');
  const [viewFilter, setViewFilter] = createSignal<ChatViewFilter>('active');
  const [searchQuery, setSearchQuery] = createSignal('');
  const [pinnedIds, setPinnedIds] = createSignal<readonly string[]>([]);
  const [manualTitles, setManualTitles] = createSignal<ReadonlySet<string>>(new Set());
  const [nowTick, setNowTick] = createSignal(Date.now());
  const pinProjectId = createMemo<string>(() => opts.projectId() ?? threads()[0]?.projectId ?? '');
  const activeCount = createMemo<number>(
    () => threads().filter((entry) => !isChatArchived(entry.session)).length,
  );
  const buildsCount = createMemo<number>(
    () =>
      threads().filter((entry) => !isChatArchived(entry.session) && isBuildThread(entry.session))
        .length,
  );
  const archivedCount = createMemo<number>(
    () => threads().filter((entry) => isChatArchived(entry.session)).length,
  );
  const [diffStatsBySessionId, setDiffStatsBySessionId] = createSignal<
    Readonly<Record<string, SessionDiffStat>>
  >({});

  const refreshDiffStats = (): void => {
    const fn = (api as { canvasChatSessionDiffStats?: unknown }).canvasChatSessionDiffStats;
    if (typeof fn !== 'function') {
      return;
    }
    const boardIds = Array.from(new Set(threads().map((entry) => entry.boardId))).filter(
      (id) => id !== '',
    );
    if (boardIds.length === 0) {
      return;
    }
    void (async () => {
      const merged: Record<string, SessionDiffStat> = {};
      await Promise.all(
        boardIds.map(async (boardId) => {
          try {
            const res = await api.canvasChatSessionDiffStats(boardId);
            if (res.isOk()) {
              for (const stat of res.value) {
                merged[stat.session_id] = stat;
              }
            }
          } catch {
            /* best-effort fleet pill */
          }
        }),
      );
      setDiffStatsBySessionId(merged);
    })();
  };

  const visibleThreads = createMemo<readonly ChatThreadItem[]>(() => {
    const filtered = filterThreads(threads(), viewFilter(), searchQuery());
    const pinned = new Set(pinnedIds());
    return filtered.toSorted((a, b) => {
      const aPin = pinned.has(a.session.id) ? 0 : 1;
      const bPin = pinned.has(b.session.id) ? 0 : 1;
      return aPin !== bPin ? aPin - bPin : compareChatThreadsDesc(a, b);
    });
  });

  const selectedThread = createMemo<ChatThreadItem | null>(() => {
    const wanted = selectedSessionId();
    return wanted === null
      ? null
      : (threads().find((entry) => entry.session.id === wanted) ?? null);
  });

  const selectedArchived = createMemo<boolean>(() => {
    const current = selectedThread();
    return current !== null && isChatArchived(current.session);
  });

  const effectiveBoardId = createMemo<string | null>(
    () => opts.boardId() ?? selectedBoardId() ?? threads()[0]?.boardId ?? null,
  );

  const home = createHomeThreadState({
    explicitBoardId: () => opts.boardId(),
    threads,
    selectedThread,
    selectedBoardId,
    selectedSessionId,
    effectiveBoardId,
  });

  // A moved chat stays selected across the source-board refresh until its target project's
  // list arrives, so the viewer never flashes another thread while the workspace switches.
  let pendingMovedSession: { readonly boardId: string; readonly sessionId: string } | null = null;

  const applyLoadedThreads = (result: ThreadsLoadResult): void => {
    home.setHomeBoardIds(result.homeBoardIds);
    if (result.clearSelection) {
      setThreads([]);
      setSelectedBoardId(null);
      setSelectedSessionId(null);
      clearRouteSession();
      return;
    }
    if (result.resolvedRepoPath !== null) setResolvedRepoPath(result.resolvedRepoPath);
    setBoardMetaById(result.boardMetaById);
    setThreads(result.rows);
    const next = nextSelectionAfterLoad({
      current: { boardId: selectedBoardId(), sessionId: selectedSessionId() },
      result,
      fallbackBoardId: opts.boardId() ?? result.firstBoardId,
    });
    const pinned = pendingMovedSession;
    if (pinned !== null && selectedSessionId() === pinned.sessionId) {
      const row = result.rows.find((entry) => entry.session.id === pinned.sessionId);
      if (row !== undefined) {
        pendingMovedSession = null;
        setSelectedBoardId(row.boardId);
        setSelectedSessionId(row.session.id);
        return;
      }
      setSelectedBoardId(pinned.boardId !== '' ? pinned.boardId : next.boardId);
      setSelectedSessionId(pinned.sessionId);
      return;
    }
    if (pinned !== null) {
      pendingMovedSession = null;
    }
    setSelectedBoardId(next.boardId);
    setSelectedSessionId(next.sessionId);
  };

  const threadsMachine = createAsyncDecisionPreset<
    ThreadsLoadTarget & { readonly fresh?: boolean },
    ThreadsLoadResult
  >({
    id: 'chats-view:threads',
    run: (target, signal) => fetchChatThreadsCached(target, signal, target.fresh),
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        applyLoadedThreads(snap.context.data);
        refreshDiffStats();
      } else if (entry.eventType === '$ERR' && threads().length === 0) {
        setThreads([]);
      }
    },
  });

  const loading = (): boolean =>
    awaitingProject() ||
    ((threadsMachine.status() === 'loading' || threadsMachine.status() === 'revalidating') &&
      threads().length === 0);
  const loadError = (): string | null => threadsMachine.context().error;

  const fetchThreads = async (fresh = true): Promise<void> => {
    const wantProject = opts.projectId() ?? '';
    const wantRepo = opts.repoPath() ?? '';
    const wantBoard = opts.boardId() ?? selectedBoardId() ?? '';
    if (wantRepo !== '' && wantProject === '' && wantBoard === '') {
      setAwaitingProject(true);
      threadsMachine.send({ type: 'RESET' });
      return;
    }
    setAwaitingProject(false);
    threadsMachine.send({
      type: 'LOAD',
      input: { wantProject, wantRepo, wantBoard, fresh },
      force: true,
    });
    await threadsMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  let threadsDirty = false;

  const isLiveScreen = (): boolean => opts.screen() === 'chats';

  // The list's relative timestamps only need to tick while the screen is visible:
  // a hidden ChatsView keeps its state but spends no timer wake-ups.
  let nowTickTimer: number | undefined;
  const startNowTickTimer = (): void => {
    if (nowTickTimer !== undefined) {
      return;
    }
    nowTickTimer = window.setInterval(() => setNowTick(Date.now()), 30_000);
  };
  const stopNowTickTimer = (): void => {
    if (nowTickTimer === undefined) {
      return;
    }
    window.clearInterval(nowTickTimer);
    nowTickTimer = undefined;
  };

  const markDirtyOrRefresh = (): void => {
    if (isLiveScreen()) {
      threadsDirty = false;
      void fetchThreads();
    } else {
      threadsDirty = true;
    }
  };

  let newThreadInFlight = false;

  const clearRouteSession = (): void => {
    if (opts.screen() === 'chats') opts.onSessionSelected?.(null, null);
  };

  const openBlankThreadOnBoard = (boardId: string): void => {
    setViewFilter('active');
    setSelectedBoardId(boardId);
    setSelectedSessionId(null);
    clearRouteSession();
  };

  const handleNewThread = (): void => {
    const boardId = home.newThreadBoardId();
    if (boardId !== null) {
      openBlankThreadOnBoard(boardId);
      return;
    }
    if (newThreadInFlight) {
      return;
    }
    newThreadInFlight = true;
    void (async () => {
      try {
        const repo = resolvedRepoPath() || opts.repoPath() || null;
        const outcome = await resolveChatBoardDetailed(repo, chatBoardDeps);
        if (!outcome.ok) {
          toast.error(
            outcome.error !== ''
              ? `Could not create a board for this chat: ${outcome.error}`
              : 'Could not create a board for this chat',
          );
          return;
        }
        openBlankThreadOnBoard(outcome.target.boardId);
        markDirtyOrRefresh();
      } finally {
        newThreadInFlight = false;
      }
    })();
  };

  const createHomeChat = async (): Promise<void> => {
    const prompt = takeHomeChatPrompt();
    const outcome = await resolveChatBoardDetailed(null, chatBoardDeps);
    if (!outcome.ok) {
      toast.error(
        outcome.error !== ''
          ? `Could not create a Home chat: ${outcome.error}`
          : 'Could not create a Home chat',
      );
      return;
    }
    home.addHomeBoardId(outcome.target.boardId);
    openBlankThreadOnBoard(outcome.target.boardId);
    if (prompt !== '') {
      prefillNewThread(outcome.target.boardId, prompt);
    }
    markDirtyOrRefresh();
  };
  const handleNewHomeThread = (): Promise<void> => startNewHomeChat(createHomeChat);

  onMount(() => {
    try {
      const search = fabrikRouter.state.location.search as { readonly filter?: unknown };
      if (typeof search.filter === 'string' && search.filter.trim().toLowerCase() === 'builds') {
        setViewFilter('builds');
      } else if (typeof window !== 'undefined') {
        const hash = window.location.hash;
        if (hash.includes('filter=builds')) {
          setViewFilter('builds');
        }
      }
    } catch {
      /* query param is advisory */
    }
    if (consumeNewHomeChatRequest()) void handleNewHomeThread();
    setPinnedIds(getPinned(pinProjectId()));
    window.addEventListener('fabrik:graph-changed', markDirtyOrRefresh);
    const offListEvents = subscribeChatListRefresh(markDirtyOrRefresh, (moved) => {
      const sid = moved.session_id ?? '';
      if (sid === '') {
        return;
      }
      const selected = selectedSessionId();
      const active = selected ?? opts.canvasSessionId() ?? opts.initialSessionId() ?? null;
      if (active !== sid) {
        return;
      }
      pendingMovedSession = { boardId: moved.board_id ?? '', sessionId: sid };
      if ((moved.board_id ?? '') !== '') {
        setSelectedBoardId(moved.board_id ?? null);
      }
      setSelectedSessionId(sid);
    });
    const offPalette = onPaletteCommand((cmd) => {
      if (opts.screen() !== 'chats') {
        return;
      }
      if (cmd.type === 'chats-new-thread') {
        handleNewThread();
      } else if (cmd.type === 'chats-new-home-thread') {
        void handleNewHomeThread();
      } else if (cmd.type === 'chats-toggle-context') {
        opts.onToggleRightCollapsed();
      } else if (cmd.type === 'chats-toggle-threads') {
        opts.onToggleLeftCollapsed();
      }
    });
    onCleanup(() => {
      window.removeEventListener('fabrik:graph-changed', markDirtyOrRefresh);
      try {
        offListEvents();
      } catch {
        /* vite dev */
      }
      stopNowTickTimer();
      offPalette();
    });
  });

  createEffect(() => {
    if (isLiveScreen()) {
      setNowTick(Date.now());
      startNowTickTimer();
      return;
    }
    stopNowTickTimer();
  });

  createEffect(() => {
    if (isLiveScreen() && threadsDirty) {
      threadsDirty = false;
      void fetchThreads();
    }
  });

  createEffect(() => {
    setPinnedIds(getPinned(pinProjectId()));
  });

  let prevScopeKey: string | null = null;
  createEffect(() => {
    const pid = opts.projectId() ?? '';
    const bid = opts.boardId() ?? '';
    const repo = opts.repoPath() ?? '';
    const scopeKey = `${pid}|${bid}|${repo}`;
    const scopeChanged = prevScopeKey !== null && prevScopeKey !== scopeKey;
    prevScopeKey = scopeKey;
    if (scopeChanged) {
      let nextFilter: ChatViewFilter = 'active';
      try {
        const search = fabrikRouter.state.location.search as { readonly filter?: unknown };
        if (typeof search.filter === 'string' && search.filter.trim().toLowerCase() === 'builds') {
          nextFilter = 'builds';
        }
      } catch {
        /* keep default */
      }
      setViewFilter(nextFilter);
      setSearchQuery('');
      setThreads([]);
      setBoardMetaById({});
      setSelectedBoardId(null);
      setSelectedSessionId(null);
      setResolvedRepoPath('');
    }
    if (repo !== '' && pid === '' && bid === '') {
      setAwaitingProject(true);
      threadsMachine.send({ type: 'RESET' });
      return;
    }
    setAwaitingProject(false);
    const cached = getCachedChatThreads({ wantProject: pid, wantRepo: repo, wantBoard: bid });
    if (cached !== undefined) untrack(() => applyLoadedThreads(cached));
    // Hidden screens keep the new scope but skip the network: the dirty flush resumes it once shown.
    if (untrack(isLiveScreen)) {
      untrack(() => void fetchThreads(Boolean(opts.canvasSessionId() ?? opts.initialSessionId())));
    } else {
      threadsDirty = true;
    }
  });

  // An external session (desktop:open-chat / deep link) selects its board and thread even when the
  // live CLI-started session is not in the list yet, and refreshes the list once so it appears.
  let lastAppliedExternalSelection: string | null = null;
  createEffect(() => {
    const screen = opts.screen();
    const wanted = opts.canvasSessionId() ?? opts.initialSessionId() ?? null;
    if (wanted === null || wanted === '') {
      lastAppliedExternalSelection = null;
      return;
    }
    if (screen !== 'chats') {
      return;
    }
    const hintBoardId = opts.boardId() ?? null;
    const key = `${wanted}|${hintBoardId ?? ''}`;
    if (key === lastAppliedExternalSelection) {
      return;
    }
    lastAppliedExternalSelection = key;
    const match = untrack(threads).find((entry) => entry.session.id === wanted);
    const boardId = match?.boardId ?? hintBoardId;
    if (boardId !== null) {
      setSelectedBoardId(boardId);
    }
    setSelectedSessionId(wanted);
    if (match === undefined) {
      const status = threadsMachine.status();
      if (status !== 'loading' && status !== 'revalidating') {
        void fetchThreads(true);
      }
    }
  });

  createEffect(
    on(
      () => [selectedSessionId(), selectedBoardId(), opts.screen()] as const,
      ([sid, bid, scr]) => {
        if (scr === 'chats' && sid) opts.onSessionSelected?.(bid, sid);
      },
    ),
  );

  const handleSelect = (boardId: string, sessionId: string): void => {
    setSelectedBoardId(boardId);
    setSelectedSessionId(sessionId);
  };

  const handleSessionCreated = (boardId: string, session: CanvasACPSession): void => {
    setSelectedBoardId(boardId);
    setSelectedSessionId(session.id);
    const meta = boardMetaById()[boardId];
    if (meta === undefined) {
      void fetchThreads();
      return;
    }
    const created: ChatThreadItem = {
      session,
      boardId,
      boardTitle: meta.boardTitle,
      projectId: meta.projectId,
      projectTitle: meta.projectTitle,
      thoughtId: null,
      thoughtTitle: '',
      thoughtKind: 'thread',
      isHome: home.isHomeBoard(boardId),
    };
    setThreads((prev) => [created, ...prev.filter((entry) => entry.session.id !== session.id)]);
  };

  const selectFallbackFrom = (list: readonly ChatThreadItem[]): void => {
    const next = list[0];
    if (next !== undefined) {
      setSelectedBoardId(next.boardId);
      setSelectedSessionId(next.session.id);
    } else {
      setSelectedSessionId(null);
      clearRouteSession();
    }
  };

  const handleArchive = (sessionId: string, archived: boolean): void => {
    void (async () => {
      const res = await api.canvasChatArchive(sessionId, archived);
      if (!res.isOk()) {
        toast.error(`Archive failed: ${res.error.message}`);
        return;
      }
      const updated = res.value;
      setThreads((prev) =>
        prev.map((entry) =>
          entry.session.id === sessionId ? { ...entry, session: updated } : entry,
        ),
      );
      if (!visibleThreads().some((entry) => entry.session.id === selectedSessionId())) {
        selectFallbackFrom(visibleThreads().filter((entry) => entry.session.id !== sessionId));
      }
      toast.success(archived ? 'Thread archived' : 'Thread restored', {
        action: { label: 'Undo', onClick: () => handleArchive(sessionId, !archived) },
      });
    })();
  };

  const handleDelete = (sessionId: string): void => {
    void (async () => {
      const res = await api.canvasChatClose(sessionId);
      if (!res.isOk()) {
        toast.error(`Delete failed: ${res.error.message}`);
        return;
      }
      setThreads((prev) => prev.filter((entry) => entry.session.id !== sessionId));
      if (selectedSessionId() === sessionId) {
        selectFallbackFrom(visibleThreads().filter((entry) => entry.session.id !== sessionId));
      }
      toast.success('Thread deleted');
    })();
  };

  const handleAutoTitle = (sessionId: string, title: string): void => {
    const trimmed = title.trim();
    if (trimmed === '' || manualTitles().has(sessionId)) {
      return;
    }
    setThreads((prev) =>
      prev.map((entry) =>
        entry.session.id === sessionId && entry.session.title !== trimmed
          ? { ...entry, session: { ...entry.session, title: trimmed } }
          : entry,
      ),
    );
  };

  const handleStop = (sessionId: string): void => {
    void interruptOrRecoverIdleSession(sessionId).then((outcome) => {
      if (outcome !== 'failed') {
        markWorking(sessionId, false);
      }
    });
  };

  const handleRename = (sessionId: string, title: string): void => {
    void (async () => {
      const trimmed = title.trim();
      if (trimmed === '') {
        return;
      }
      const res = await api.canvasChatRename(sessionId, trimmed);
      if (!res.isOk()) {
        toast.error(`Rename failed: ${res.error.message}`);
        return;
      }
      const updated = res.value;
      setManualTitles((prev) => new Set(prev).add(sessionId));
      setThreads((prev) =>
        prev.map((entry) =>
          entry.session.id === sessionId ? { ...entry, session: updated } : entry,
        ),
      );
      toast.success('Thread renamed');
    })();
  };

  const handleClearArchived = (): void => {
    void (async () => {
      const archived = threads().filter((entry) => isChatArchived(entry.session));
      if (archived.length === 0) {
        return;
      }
      const removed: string[] = [];
      for (const entry of archived) {
        if ((await api.canvasChatClose(entry.session.id)).isOk()) {
          removed.push(entry.session.id);
        }
      }
      if (removed.length === 0) {
        toast.error('Clear archived failed');
        return;
      }
      const removedSet = new Set(removed);
      setThreads((prev) => prev.filter((entry) => !removedSet.has(entry.session.id)));
      const selectedId = selectedSessionId();
      if (selectedId !== null && removedSet.has(selectedId)) {
        selectFallbackFrom(
          filterThreads(
            threads().filter((entry) => !removedSet.has(entry.session.id)),
            viewFilter(),
            searchQuery(),
          ),
        );
      }
      toast.success(`Cleared ${removed.length} archived threads`);
    })();
  };

  const handleTogglePin = (id: string): void => {
    setPinnedIds(togglePinned(pinProjectId(), id));
  };
  const handleViewFilterChange = (filter: ChatViewFilter): void => {
    setViewFilter(filter);
    const visible = filterThreads(threads(), filter, searchQuery());
    if (!visible.some((e) => e.session.id === selectedSessionId())) selectFallbackFrom(visible);
  };
  const handleSessionUpdated = (updated: CanvasACPSession): void => {
    setThreads((prev) =>
      prev.map((e) => (e.session.id === updated.id ? { ...e, session: updated } : e)),
    );
    refreshDiffStats();
  };

  const handleMarkWorking = (sessionId: string, active: boolean): void => {
    markWorking(sessionId, active);
    if (!active) {
      refreshDiffStats();
    }
  };

  return {
    threads,
    selectedSessionId,
    resolvedRepoPath,
    viewFilter,
    searchQuery,
    setSearchQuery,
    pinnedIds,
    nowTick,
    activeCount,
    buildsCount,
    archivedCount,
    diffStatsBySessionId,
    refreshDiffStats,
    visibleThreads,
    selectedThread,
    selectedArchived,
    effectiveBoardId,
    homeBoardIds: home.homeBoardIds,
    isHomeBoard: home.isHomeBoard,
    isHomeSelected: home.isHomeSelected,
    centerBoardId: home.centerBoardId,
    loading,
    loadError,
    fetchThreads,
    markWorking: handleMarkWorking,
    handleSelect,
    handleNewThread,
    handleNewHomeThread,
    handleSessionCreated,
    handleArchive,
    handleDelete,
    handleAutoTitle,
    handleStop,
    handleRename,
    handleClearArchived,
    handleTogglePin,
    handleViewFilterChange,
    handleSessionUpdated,
  };
}
