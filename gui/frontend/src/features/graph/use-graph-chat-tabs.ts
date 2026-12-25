import { createEffect, createSignal, onCleanup, type Accessor, type Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AppActions } from '../../context/app-context';
import { routeChatOpen, routeNewChat } from '../../lib/chat-open-route';
import { isT3ChatActive } from '../../lib/t3-chat/settings';
import { isChatAvailable } from '../../lib/embed';
import { useActiveView } from '../../stores/active-view';
import type { CanvasACPSession, CanvasChatAgentId, CanvasThought } from '../../types/canvas';
import {
  bindChatTabSession,
  closeChatTab,
  loadPersistedChatTabs,
  openOrFocusChatTab,
  renameChatTab,
  savePersistedChatTabs,
  type CanvasChatTab,
  type CanvasSidePanelTabId,
} from './canvas-chat-tabs';
import { loadDismissedDone, type DismissedDoneMap } from './done-candidates';
import { loadGraphCollapsedIds } from './graph-background';
import { findSessionFor, titleOf } from './graph-view-helpers';

export interface UseGraphChatTabsOptions {
  readonly activeBoard: () => string;
  readonly appActions: AppActions;
  readonly thoughtsById: Accessor<ReadonlyMap<string, CanvasThought>>;
  readonly sessions: Accessor<readonly CanvasACPSession[]>;
  readonly setSessions: Setter<readonly CanvasACPSession[]>;
  readonly setCollapsedRootIds: Setter<ReadonlySet<string>>;
  readonly setDismissedDone: Setter<DismissedDoneMap>;
}

export function useGraphChatTabs(opts: UseGraphChatTabsOptions) {
  const activeView = useActiveView();
  const [openChatTabs, setOpenChatTabs] = createSignal<readonly CanvasChatTab[]>([]);
  const [activePanelTab, setActivePanelTab] = createSignal<CanvasSidePanelTabId>('node');

  // Share the active side-panel chat session so the shell can auto-read chat
  // notifications viewed here. Cleared on non-chat tabs and on Graph unmount.
  createEffect(() => {
    const activeId = activePanelTab();
    if (activeId === 'node') {
      activeView.setGraphChatSessionId(null);
      return;
    }
    const tab = openChatTabs().find((t) => t.tabId === activeId);
    activeView.setGraphChatSessionId(tab?.sessionId ?? null);
  });
  onCleanup(() => activeView.setGraphChatSessionId(null));
  const closedTabsByBoard = new Map<
    string,
    { readonly tab: CanvasChatTab; readonly index: number }[]
  >();

  const restoreTabsForBoard = (board: string): void => {
    if (board === '') {
      setOpenChatTabs([]);
      setActivePanelTab('node');
      opts.setCollapsedRootIds(new Set<string>());
      opts.setDismissedDone({});
      return;
    }
    opts.setCollapsedRootIds(new Set(loadGraphCollapsedIds(board)));
    opts.setDismissedDone(loadDismissedDone(board));
    if (!isChatAvailable()) {
      setOpenChatTabs([]);
      setActivePanelTab('node');
      return;
    }
    const persisted = loadPersistedChatTabs(board);
    setOpenChatTabs(persisted.tabs);
    if (persisted.activeTabId === 'swarm') {
      setActivePanelTab('swarm');
    } else if (
      persisted.activeTabId !== null &&
      persisted.tabs.some((tab) => tab.tabId === persisted.activeTabId)
    ) {
      setActivePanelTab(persisted.activeTabId);
    } else {
      setActivePanelTab('node');
    }
  };

  const openChatForThoughts = (
    thoughtIds: readonly string[],
    chatOpts?: {
      readonly sessionId?: string | null;
      readonly agent?: CanvasChatAgentId;
      readonly title?: string;
      readonly seedPrompt?: string;
    },
  ): void => {
    if (!isChatAvailable()) {
      const threadId = (chatOpts?.sessionId ?? '').trim();
      if (threadId !== '') {
        routeChatOpen({ threadId, navigate: () => {} });
      }
      return;
    }
    if (isT3ChatActive()) {
      const explicit = (chatOpts?.sessionId ?? '').trim();
      const single = thoughtIds.length === 1 ? thoughtIds[0] : undefined;
      const found =
        single !== undefined
          ? opts.sessions().find((session) => session.scope_json.includes(single))?.id
          : undefined;
      const threadId = explicit !== '' ? explicit : (found ?? '');
      if (threadId !== '') {
        routeChatOpen({ threadId, navigate: () => {} });
        return;
      }
      // A new graph chat only has scope/agent/seed prompt, which new-thread cannot carry.
      routeNewChat({ navigate: () => {} });
      return;
    }
    const board = opts.activeBoard();
    if (board === '') {
      toast.error('No canvas board');
      return;
    }
    const cleanIds = thoughtIds.filter((id) => id.trim() !== '');
    const firstThought =
      cleanIds.length > 0 ? opts.thoughtsById().get(cleanIds[0] ?? '') : undefined;
    let existingSessionId: string | null = null;
    if (chatOpts?.sessionId !== undefined) {
      existingSessionId = chatOpts.sessionId;
    } else if (cleanIds.length === 1 && cleanIds[0] !== undefined) {
      existingSessionId = findSessionFor(opts.sessions(), cleanIds[0]);
    }
    const linkedSess =
      existingSessionId !== null && existingSessionId !== ''
        ? opts.sessions().find((s) => s.id === existingSessionId)
        : undefined;
    const linkedTitle = (linkedSess?.title ?? '').trim();
    let fallbackTitle = 'Board chat';
    if (chatOpts?.title !== undefined) {
      fallbackTitle = chatOpts.title;
    } else if (linkedTitle !== '') {
      fallbackTitle = linkedTitle;
    } else if (cleanIds.length > 1) {
      fallbackTitle = `${cleanIds.length} nodes chat`;
    } else if (firstThought !== undefined) {
      fallbackTitle = titleOf(firstThought);
    }
    const result = openOrFocusChatTab(openChatTabs(), {
      boardId: board,
      sessionId: existingSessionId,
      title: fallbackTitle,
      scopeThoughtIds: cleanIds,
      initialAgent: chatOpts?.agent ?? 'canvas',
      seedPrompt: chatOpts?.seedPrompt,
    });
    setOpenChatTabs(result.tabs);
    setActivePanelTab(result.activeTabId);
    savePersistedChatTabs(board, result.tabs, result.activeTabId);
  };

  const openBoardChat = (): void => {
    if (!isChatAvailable()) {
      return;
    }
    if (isT3ChatActive()) {
      routeNewChat({ navigate: () => {} });
      return;
    }
    const board = opts.activeBoard();
    if (board === '') {
      toast.error('No canvas board');
      return;
    }
    const result = openOrFocusChatTab(openChatTabs(), {
      boardId: board,
      sessionId: null,
      title: 'Board chat',
      scopeThoughtIds: [],
      initialAgent: 'canvas',
    });
    setOpenChatTabs(result.tabs);
    setActivePanelTab(result.activeTabId);
    savePersistedChatTabs(board, result.tabs, result.activeTabId);
  };

  const handleCloseChatTab = (tabId: string): void => {
    const current = openChatTabs();
    const closedIndex = current.findIndex((t) => t.tabId === tabId);
    const closedTab = closedIndex >= 0 ? current[closedIndex] : undefined;
    const board = opts.activeBoard();
    if (closedTab !== undefined && board !== '') {
      const stack = closedTabsByBoard.get(board) ?? [];
      stack.push({ tab: closedTab, index: closedIndex });
      if (stack.length > 20) {
        stack.shift();
      }
      closedTabsByBoard.set(board, stack);
    }
    const next = closeChatTab(current, activePanelTab(), tabId);
    setOpenChatTabs(next.tabs);
    setActivePanelTab(next.activeTabId);
    savePersistedChatTabs(board, next.tabs, next.activeTabId);
  };

  const reopenLastChatTab = (): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    const stack = closedTabsByBoard.get(board);
    const closed = stack?.pop();
    if (closed === undefined) {
      return;
    }
    const current = openChatTabs();
    if (current.some((t) => t.tabId === closed.tab.tabId)) {
      setActivePanelTab(closed.tab.tabId);
      savePersistedChatTabs(board, current, closed.tab.tabId);
      return;
    }
    const insertAt = Math.max(0, Math.min(closed.index, current.length));
    const next = [...current];
    next.splice(insertAt, 0, closed.tab);
    setOpenChatTabs(next);
    setActivePanelTab(closed.tab.tabId);
    savePersistedChatTabs(board, next, closed.tab.tabId);
  };

  const handleTabSessionCreated = (
    tabId: string,
    board: string,
    session: CanvasACPSession,
  ): void => {
    const rawTitle = (session.title ?? '').trim();
    const title = rawTitle !== '' ? rawTitle : undefined;
    const nextTabs = bindChatTabSession(openChatTabs(), tabId, session.id, title);
    setOpenChatTabs(nextTabs);
    savePersistedChatTabs(board, nextTabs, activePanelTab());
    opts.setSessions((prev) => [session, ...prev.filter((item) => item.id !== session.id)]);
  };

  const handleTabAutoTitle = (sessionId: string, title: string): void => {
    const nextTabs = renameChatTab(openChatTabs(), sessionId, title);
    setOpenChatTabs(nextTabs);
    savePersistedChatTabs(opts.activeBoard(), nextTabs, activePanelTab());
  };

  const popOutChat = (sessionId: string): void => {
    const board = opts.activeBoard();
    routeChatOpen({
      threadId: sessionId,
      navigate: () => {
        opts.appActions.navigateCanvas({ sub: 'chat', boardId: board || null, sessionId });
        opts.appActions.setScreen('chats');
      },
    });
  };

  const openGanttForThought = (thoughtId: string): void => {
    const board = opts.activeBoard();
    opts.appActions.navigateCanvas({ sub: 'gantt', boardId: board || null, thoughtId });
  };

  return {
    openChatTabs,
    setOpenChatTabs,
    activePanelTab,
    setActivePanelTab,
    restoreTabsForBoard,
    openChatForThoughts,
    openBoardChat,
    handleCloseChatTab,
    reopenLastChatTab,
    handleTabSessionCreated,
    handleTabAutoTitle,
    popOutChat,
    openGanttForThought,
  };
}
