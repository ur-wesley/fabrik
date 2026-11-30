import { createEffect, createMemo, createSignal, onCleanup, onMount, untrack } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { invalidateCanvasBoards, invalidateCanvasProjects } from '../../lib/queries';
import { onPaletteCommand } from '../../lib/palette-events';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { CANVAS_EVENT_CHAT_BOARD_CHANGED, type CanvasACPSession } from '../../types/canvas';
import { resolveChatBoard, type ChatBoardDeps } from './chat-board-bootstrap';
import { consumeNewHomeChatRequest, startNewHomeChat } from './home-chat-intent';
import type { ChatViewFilter } from './chat-thread-list';
import {
  filterThreads,
  loadProjectChatThreads,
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

export const chatBoardDeps: ChatBoardDeps = {
  ensureRepoBoard: (repo) => ensureProjectBoardForRepo(repo, null).catch(() => null),
  listProjects: async () => {
    const res = await api.canvasListProjects();
    return res.isOk() ? res.value : null;
  },
  createProject: async (title, repoPath) => {
    const res = await api.canvasCreateProject(title, repoPath);
    if (!res.isOk()) {
      return null;
    }
    invalidateCanvasProjects();
    return res.value;
  },
  listBoards: async (projectId) => {
    const res = await api.canvasListBoards(projectId);
    return res.isOk() ? res.value : null;
  },
  createBoard: async (projectId, title) => {
    const res = await api.canvasCreateBoard(projectId, title);
    if (!res.isOk()) {
      return null;
    }
    invalidateCanvasBoards(projectId);
    return res.value;
  },
};

export interface UseChatsThreadsOptions {
  readonly projectId: () => string | undefined;
  readonly boardId: () => string | undefined;
  readonly repoPath: () => string | undefined;
  readonly initialSessionId: () => string | null | undefined;
  readonly screen: () => string;
  readonly canvasSessionId: () => string | null | undefined;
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
  const notificationCenter = useNotificationCenter();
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
  const archivedCount = createMemo<number>(
    () => threads().filter((entry) => isChatArchived(entry.session)).length,
  );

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

  const threadsMachine = createAsyncDecisionPreset<ThreadsLoadTarget, ThreadsLoadResult>({
    id: 'chats-view:threads',
    run: loadProjectChatThreads,
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        const result = snap.context.data;
        home.setHomeBoardIds(result.homeBoardIds);
        if (result.clearSelection) {
          setThreads([]);
          setSelectedBoardId(null);
          setSelectedSessionId(null);
          return;
        }
        if (result.resolvedRepoPath !== null) {
          setResolvedRepoPath(result.resolvedRepoPath);
        }
        setBoardMetaById(result.boardMetaById);
        setThreads(result.rows);
        const next = nextSelectionAfterLoad({
          current: { boardId: selectedBoardId(), sessionId: selectedSessionId() },
          result,
          fallbackBoardId: opts.boardId() ?? result.firstBoardId,
        });
        setSelectedBoardId(next.boardId);
        setSelectedSessionId(next.sessionId);
      } else if (entry.eventType === '$ERR') {
        setThreads([]);
      }
    },
  });

  const loading = (): boolean =>
    awaitingProject() ||
    threadsMachine.status() === 'loading' ||
    threadsMachine.status() === 'revalidating';
  const loadError = (): string | null => threadsMachine.context().error;

  const fetchThreads = async (): Promise<void> => {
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
      input: { wantProject, wantRepo, wantBoard },
      force: true,
    });
    await threadsMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  let threadsDirty = false;

  const isLiveScreen = (): boolean => opts.screen() === 'chats';

  const markDirtyOrRefresh = (): void => {
    if (isLiveScreen()) {
      threadsDirty = false;
      void fetchThreads();
    } else {
      threadsDirty = true;
    }
  };

  let newThreadInFlight = false;

  const handleNewThread = (): void => {
    const boardId = home.newThreadBoardId();
    if (boardId !== null) {
      setSelectedBoardId(boardId);
      setSelectedSessionId(null);
      return;
    }
    if (newThreadInFlight) {
      return;
    }
    newThreadInFlight = true;
    void (async () => {
      try {
        const repo = resolvedRepoPath() || opts.repoPath() || null;
        const target = await resolveChatBoard(repo, chatBoardDeps);
        if (target === null) {
          toast.error('Could not create a board for this chat');
          return;
        }
        setSelectedBoardId(target.boardId);
        setSelectedSessionId(null);
        markDirtyOrRefresh();
      } finally {
        newThreadInFlight = false;
      }
    })();
  };

  const createHomeChat = async (): Promise<void> => {
    const target = await resolveChatBoard(null, chatBoardDeps);
    if (target === null) {
      toast.error('Could not create a Home chat');
      return;
    }
    home.addHomeBoardId(target.boardId);
    setSelectedBoardId(target.boardId);
    setSelectedSessionId(null);
    markDirtyOrRefresh();
  };
  const handleNewHomeThread = (): Promise<void> => startNewHomeChat(createHomeChat);

  onMount(() => {
    if (consumeNewHomeChatRequest()) void handleNewHomeThread();
    setPinnedIds(getPinned(pinProjectId()));
    const timer = window.setInterval(() => setNowTick(Date.now()), 30_000);
    window.addEventListener('fabrik:graph-changed', markDirtyOrRefresh);
    let offBoardChanged: (() => void) | undefined;
    try {
      offBoardChanged = Events.On(CANVAS_EVENT_CHAT_BOARD_CHANGED, markDirtyOrRefresh);
    } catch {
      /* vite dev */
    }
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
        offBoardChanged?.();
      } catch {
        /* vite dev */
      }
      window.clearInterval(timer);
      offPalette();
    });
  });

  createEffect(() => {
    const sid = selectedSessionId();
    if (sid !== null && sid !== '' && isLiveScreen()) {
      notificationCenter.markSessionRead(sid);
    }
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

  createEffect(() => {
    const wanted = opts.canvasSessionId() ?? opts.initialSessionId() ?? null;
    if (wanted === null || wanted === '') {
      return;
    }
    const match = threads().find((e) => e.session.id === wanted);
    if (match !== undefined) {
      setSelectedBoardId(match.boardId);
      setSelectedSessionId(match.session.id);
    }
  });

  createEffect(() => {
    const pid = opts.projectId() ?? '';
    const bid = opts.boardId() ?? '';
    const repo = opts.repoPath() ?? '';
    setViewFilter('active');
    setSearchQuery('');
    setThreads([]);
    setBoardMetaById({});
    setSelectedBoardId(null);
    setSelectedSessionId(null);
    setResolvedRepoPath('');
    if (repo !== '' && pid === '' && bid === '') {
      setAwaitingProject(true);
      threadsMachine.send({ type: 'RESET' });
      return;
    }
    setAwaitingProject(false);
    untrack(() => void fetchThreads());
  });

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
    void (async () => {
      const res = await api.canvasChatInterrupt(sessionId);
      if (!res.isOk()) {
        toast.error(`Stop failed: ${res.error.message}`);
        return;
      }
      markWorking(sessionId, false);
      toast.message('Session stopped — partial output kept');
    })();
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
  };

  return {
    selectedSessionId,
    resolvedRepoPath,
    viewFilter,
    searchQuery,
    setSearchQuery,
    pinnedIds,
    nowTick,
    activeCount,
    archivedCount,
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
    markWorking,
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
