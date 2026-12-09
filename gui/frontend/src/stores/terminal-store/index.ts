import { createEffect, createRoot, createSignal } from 'solid-js';
import { onExternalSettingsReload } from '../../core/gui-persistence';
import { clampTerminalFontSize, DEFAULT_TERMINAL_FONT_SIZE } from '../../lib/terminal-theme';
import { api } from '../../lib/api';
import { slotToIndex, stepIndex } from '../../lib/tab-hotkeys';
import { useNotificationCenter } from '../notification-center-store';
import type {
  TerminalCursorStyle,
  TerminalDockLayout,
  TerminalDockPlacement,
  TerminalPrefs,
  TerminalSessionInfo,
  TerminalShellProfile,
  TerminalTab,
} from '../../types/terminal';
import {
  clampDockHeight,
  loadTerminalDockLayout,
  loadTerminalPrefs,
  loadTerminalTabsState,
  normalizeTerminalRepoKey,
  resolveTabAutoTitle,
  saveTerminalDockLayout,
  saveTerminalPrefs,
  saveTerminalTabsState,
} from '../terminal-prefs';
import {
  createTerminalSessionActions,
  subscribeTerminalEvents,
  type ClosedTerminalTabEntry,
} from './actions';
import { createAdoptionController } from './adoption-controller';
import {
  focusTabPane,
  hasTabExitedError,
  isTabRunning,
  pickDefaultShell,
  readActiveTabCommand,
  readTabTaskStartedAt,
  runningTasksFor,
  totalRunningTasksCount,
} from './queries';
import {
  rehydrateTerminalSessions,
  wakeDormantTerminalTab,
  type DormantTabSpec,
} from './rehydrate';
import type { CreateTerminalTabOptions, TerminalOutputListener, TerminalStore } from './types';

export { clampDockHeight, normalizeTerminalRepoKey };
export type { CreateTerminalTabOptions, TerminalOutputListener, TerminalStore };

function createTerminalStoreInner(): TerminalStore {
  const initialTabsState = loadTerminalTabsState();
  const initialTabsRecord: Record<string, readonly TerminalTab[]> = {};
  for (const [k, list] of Object.entries(initialTabsState.tabsByRepo)) {
    initialTabsRecord[k] = list.map((t) => ({
      ...t,
      unread: false,
    }));
  }

  const [dock, setDockSignal] = createSignal<TerminalDockLayout>(loadTerminalDockLayout());
  const [prefs, setPrefsSignal] = createSignal<TerminalPrefs>(loadTerminalPrefs());
  const [shells, setShells] = createSignal<readonly TerminalShellProfile[]>([]);
  const [tabsByRepo, setTabsByRepo] =
    createSignal<Readonly<Record<string, readonly TerminalTab[]>>>(initialTabsRecord);
  const [activeTabIdByRepo, setActiveTabIdByRepo] = createSignal<Readonly<Record<string, string>>>({
    ...initialTabsState.activeTabIdByRepo,
  });
  const [sessionsById, setSessionsById] = createSignal<
    Readonly<Record<string, TerminalSessionInfo>>
  >({});
  const [focusSignal, setFocusSignal] = createSignal(0);

  onExternalSettingsReload(() => {
    setPrefsSignal(loadTerminalPrefs());
  });

  const outputListeners = new Map<string, Set<TerminalOutputListener>>();
  const closedTabsByRepo = new Map<string, ClosedTerminalTabEntry[]>();
  const dormantTabSpecs = new Map<string, DormantTabSpec>();
  const wakingTabs = new Map<string, Promise<void>>();
  let initialized = false;
  let initPromise: Promise<void> | null = null;
  let tabSeq = 0;

  const commitDock = (updater: (prev: TerminalDockLayout) => TerminalDockLayout): void => {
    setDockSignal((prev) => {
      const next = updater(prev);
      saveTerminalDockLayout(next);
      return next;
    });
  };

  const commitPrefs = (updater: (prev: TerminalPrefs) => TerminalPrefs): void => {
    setPrefsSignal((prev) => {
      const next = updater(prev);
      saveTerminalPrefs(next);
      return next;
    });
  };

  const nextTabId = (): string => {
    tabSeq += 1;
    return `ttab-${Date.now()}-${tabSeq}`;
  };

  const upsertSession = (session: TerminalSessionInfo): void => {
    setSessionsById((prev) => ({ ...prev, [session.id]: session }));
    const key = normalizeTerminalRepoKey(session.repo_path);
    setTabsByRepo((prev) => {
      const repoTabs = prev[key];
      if (repoTabs === undefined) {
        return prev;
      }
      let changed = false;
      const nextTabs = repoTabs.map((tab) => {
        const candidate = resolveTabAutoTitle(tab, session);
        if (candidate === null || candidate === tab.title) {
          return tab;
        }
        changed = true;
        return { ...tab, title: candidate };
      });
      return changed ? { ...prev, [key]: nextTabs } : prev;
    });
  };

  const markTabUnread = (sessionId: string, repoPath: string): void => {
    const key = normalizeTerminalRepoKey(repoPath);
    const activeId = activeTabIdByRepo()[key];
    setTabsByRepo((prev) => {
      const list = prev[key];
      if (list === undefined) {
        return prev;
      }
      let changed = false;
      const next = list.map((tab) => {
        if (!tab.panes.includes(sessionId)) {
          return tab;
        }
        const isVisible = dock().open && tab.id === activeId;
        if (isVisible || tab.unread) {
          return tab;
        }
        changed = true;
        return { ...tab, unread: true };
      });
      return changed ? { ...prev, [key]: next } : prev;
    });
  };

  const adoption = createAdoptionController({
    initialMarks: initialTabsState.sessionMarks,
    tabsByRepo,
    setTabsByRepo,
    setActiveTabIdByRepo,
    upsertSession,
    ensureInitialized: () => ensureInitialized(),
    nextTabId,
  });
  const { marks, runOwnCreate, onSessionState, adoptRepoSessions, reconcileAdoptedSessions } =
    adoption;

  createEffect(() => {
    saveTerminalTabsState(tabsByRepo(), activeTabIdByRepo(), {
      owned: [...marks.owned],
      dismissed: [...marks.dismissed],
    });
  });

  const rehydrateSessions = (): Promise<void> =>
    rehydrateTerminalSessions({
      nextTabId,
      dormantTabSpecs,
      tabsByRepo,
      setTabsByRepo,
      setActiveTabIdByRepo,
      setSessionsById,
      marks,
    });

  const wakeTabIfDormant = (repoPath: string, tabId: string): Promise<void> =>
    wakeDormantTerminalTab({
      repoPath,
      tabId,
      dormantTabSpecs,
      wakingTabs,
      prefs,
      shells,
      tabsByRepo,
      setTabsByRepo,
      upsertSession,
      marks,
      runOwnCreate,
    });

  const ensureInitialized = async (): Promise<void> => {
    if (initialized) {
      return;
    }
    if (initPromise !== null) {
      return initPromise;
    }
    initPromise = (async () => {
      subscribeTerminalEvents({
        outputListeners,
        markTabUnread,
        onSessionState,
        onResync: () => {
          void reconcileAdoptedSessions();
        },
      });
      const shellsRes = await api.terminalDetectShells();
      if (shellsRes.isOk()) {
        setShells(shellsRes.value);
      }
      await rehydrateSessions();
      initialized = true;
    })();
    return initPromise;
  };

  const removeSessionLocally = (sessionId: string): void => {
    setSessionsById((prev) => {
      const next = { ...prev };
      delete next[sessionId];
      return next;
    });
  };

  const sessionActions = createTerminalSessionActions({
    ensureInitialized,
    nextTabId,
    upsertSession,
    removeSessionLocally,
    marks,
    runOwnCreate,
    onTabClosed: (entry) => {
      const key = normalizeTerminalRepoKey(entry.repoPath);
      const stack = closedTabsByRepo.get(key) ?? [];
      stack.push(entry);
      if (stack.length > 20) {
        stack.shift();
      }
      closedTabsByRepo.set(key, stack);
    },
    onRepoCleared: (repoKey) => {
      closedTabsByRepo.delete(repoKey);
    },
    commitDock,
    bumpFocus: () => setFocusSignal((n) => n + 1),
    dock,
    prefs,
    shells,
    tabsByRepo,
    setTabsByRepo,
    activeTabIdByRepo,
    setActiveTabIdByRepo,
    sessionsById,
  });

  const tabsForRepo = (repoPath: string | null | undefined): readonly TerminalTab[] =>
    tabsByRepo()[normalizeTerminalRepoKey(repoPath)] ?? [];

  const activeTabForRepo = (repoPath: string | null | undefined): TerminalTab | null => {
    const key = normalizeTerminalRepoKey(repoPath);
    const tabs = tabsByRepo()[key] ?? [];
    const activeId = activeTabIdByRepo()[key];
    return tabs.find((tab) => tab.id === activeId) ?? tabs[0] ?? null;
  };

  const selectTab = (repoPath: string, tabId: string): void => {
    const key = normalizeTerminalRepoKey(repoPath);
    const prevActive = activeTabIdByRepo()[key];
    const target = (tabsByRepo()[key] ?? []).find((t) => t.id === tabId);
    if (prevActive !== tabId) {
      setActiveTabIdByRepo((prev) => ({ ...prev, [key]: tabId }));
    }
    if (target !== undefined) {
      for (const paneId of target.panes) {
        useNotificationCenter().markTerminalSessionRead(paneId);
      }
      if (target.unread) {
        setTabsByRepo((prev) => ({
          ...prev,
          [key]: (prev[key] ?? []).map((t) => (t.id === tabId ? { ...t, unread: false } : t)),
        }));
      }
      void wakeTabIfDormant(repoPath, tabId);
    }
    setFocusSignal((n) => n + 1);
  };

  const stepTab = (repoPath: string, delta: 1 | -1): void => {
    const tabs = tabsForRepo(repoPath);
    if (tabs.length < 2) {
      return;
    }
    const active = activeTabForRepo(repoPath);
    const currentIdx = active === null ? -1 : tabs.findIndex((t) => t.id === active.id);
    const nextIdx = stepIndex(currentIdx, tabs.length, delta);
    const target = nextIdx >= 0 ? tabs[nextIdx] : undefined;
    if (target !== undefined) {
      selectTab(repoPath, target.id);
    }
  };

  const selectTabSlot = (repoPath: string, slot: number): void => {
    const tabs = tabsForRepo(repoPath);
    const idx = slotToIndex(slot, tabs.length);
    const target = idx >= 0 ? tabs[idx] : undefined;
    if (target !== undefined) {
      selectTab(repoPath, target.id);
    }
  };

  const reopenTab = async (repoPath: string): Promise<TerminalTab | null> => {
    const key = normalizeTerminalRepoKey(repoPath);
    const stack = closedTabsByRepo.get(key);
    const closed = stack?.pop();
    if (closed === undefined) {
      return null;
    }
    const created = await sessionActions.createTab(repoPath, {
      shellId: closed.shellId,
      title: closed.customTitle ? closed.title : undefined,
    });
    if (created !== null) {
      setTabsByRepo((prev) => {
        const list = prev[key] ?? [];
        const without = list.filter((t) => t.id !== created.id);
        const insertAt = Math.max(0, Math.min(closed.index, without.length));
        const next = [...without];
        next.splice(insertAt, 0, created);
        return { ...prev, [key]: next };
      });
    }
    return created;
  };

  const focusPane = (repoPath: string, tabId: string, sessionId: string): void => {
    useNotificationCenter().markTerminalSessionRead(sessionId);
    const key = normalizeTerminalRepoKey(repoPath);
    const target = (tabsByRepo()[key] ?? []).find((t) => t.id === tabId);
    if (target === undefined || (target.focusedSessionId === sessionId && !target.unread)) {
      return;
    }
    setTabsByRepo((prev) => ({
      ...prev,
      [key]: (prev[key] ?? []).map((t) => (t.id === tabId ? focusTabPane(t, sessionId) : t)),
    }));
  };

  const focusAdjacentPane = (repoPath: string, tabId: string, delta: 1 | -1): void => {
    const key = normalizeTerminalRepoKey(repoPath);
    const target = (tabsByRepo()[key] ?? []).find((t) => t.id === tabId);
    if (target === undefined || target.panes.length < 2) {
      return;
    }
    const nextIdx = stepIndex(
      target.panes.indexOf(target.focusedSessionId),
      target.panes.length,
      delta,
    );
    const nextSid = target.panes[nextIdx];
    if (nextSid !== undefined) {
      focusPane(repoPath, tabId, nextSid);
      setFocusSignal((n) => n + 1);
    }
  };

  const renameTab = (repoPath: string, tabId: string, title: string): void => {
    const clean = title.trim();
    if (clean === '') {
      return;
    }
    const key = normalizeTerminalRepoKey(repoPath);
    setTabsByRepo((prev) => ({
      ...prev,
      [key]: (prev[key] ?? []).map((t) =>
        t.id === tabId ? { ...t, title: clean, customTitle: true } : t,
      ),
    }));
  };

  const ensureRepoTab = async (repoPath?: string | null): Promise<void> => {
    await ensureInitialized();
    const targetRepo = (repoPath ?? '').trim();
    if (targetRepo !== '') {
      await adoptRepoSessions(targetRepo);
    }
    if (targetRepo !== '' && tabsForRepo(targetRepo).length === 0) {
      await sessionActions.createTab(targetRepo);
    } else if (targetRepo !== '') {
      const active = activeTabForRepo(targetRepo);
      if (active !== null) {
        selectTab(targetRepo, active.id);
      }
    }
    setFocusSignal((n) => n + 1);
  };

  const openDock = async (repoPath?: string | null): Promise<void> => {
    await ensureInitialized();
    commitDock((prev) => ({ ...prev, open: true, placement: 'bottom' }));
    const targetRepo = (repoPath ?? '').trim();
    if (targetRepo !== '') {
      await adoptRepoSessions(targetRepo);
    }
    if (targetRepo !== '') {
      const active = activeTabForRepo(targetRepo);
      if (active !== null) {
        selectTab(targetRepo, active.id);
      }
    }
    setFocusSignal((n) => n + 1);
  };

  const toggleDock = async (repoPath?: string | null): Promise<void> => {
    if (dock().open && (dock().placement ?? 'bottom') === 'bottom') {
      commitDock((prev) => ({ ...prev, open: false }));
      return;
    }
    await openDock(repoPath);
  };

  const subscribeOutput = (sessionId: string, listener: TerminalOutputListener): (() => void) => {
    let set = outputListeners.get(sessionId);
    if (set === undefined) {
      set = new Set();
      outputListeners.set(sessionId, set);
    }
    set.add(listener);
    return () => {
      const current = outputListeners.get(sessionId);
      if (current === undefined) {
        return;
      }
      current.delete(listener);
      if (current.size === 0) {
        outputListeners.delete(sessionId);
      }
    };
  };

  const selectTabBySession = (repoPath: string, sessionId: string): boolean => {
    const key = normalizeTerminalRepoKey(repoPath);
    const tabs = tabsByRepo()[key] ?? [];
    const target = tabs.find((t) => t.panes.includes(sessionId));
    if (target === undefined) {
      return false;
    }
    selectTab(repoPath, target.id);
    focusPane(repoPath, target.id, sessionId);
    return true;
  };

  return {
    dock,
    prefs,
    shells,
    effectiveDefaultShell: () => pickDefaultShell(shells(), prefs().defaultShellId),
    tabsForRepo,
    activeTabForRepo,
    sessionById: (sessionId) => sessionsById()[sessionId] ?? null,
    runningTasksForRepo: (repoPath) => runningTasksFor(sessionsById(), repoPath),
    runningCountForRepo: (repoPath) => runningTasksFor(sessionsById(), repoPath).length,
    totalRunningTasks: () => totalRunningTasksCount(sessionsById()),
    isTabRunningTask: (tab) => isTabRunning(tab, sessionsById()),
    activeTabCommand: (tab) => readActiveTabCommand(tab, sessionsById()),
    tabTaskStartedAt: (tab) => readTabTaskStartedAt(tab, sessionsById()),
    tabHasExitedError: (tab) => hasTabExitedError(tab, sessionsById()),
    focusSignal,
    ensureInitialized,
    wakeTabIfDormant,
    toggleDock,
    openDock,
    closeDock: () => commitDock((prev) => ({ ...prev, open: false })),
    toggleMaximize: () => {
      commitDock((prev) => ({ ...prev, open: true, maximized: !prev.maximized }));
      setFocusSignal((n) => n + 1);
    },
    setDockHeight: (heightPx) =>
      commitDock((prev) => ({ ...prev, heightPx: clampDockHeight(heightPx) })),
    setPlacement: (placement: TerminalDockPlacement) => {
      commitDock((prev) => ({
        ...prev,
        placement,
        open: placement === 'bottom',
        maximized: placement === 'bottom' ? prev.maximized : false,
      }));
      setFocusSignal((n) => n + 1);
    },
    ensureRepoTab,
    adoptRepoSessions,
    ...sessionActions,
    selectTab,
    selectTabBySession,
    stepTab,
    selectTabSlot,
    reopenTab,
    focusPane,
    focusAdjacentPane,
    renameTab,
    sendSignal: async (sessionId: string, signal: 'INT' | 'KILL') => {
      await api.terminalSendSignal(sessionId, signal);
    },
    zoomFont: (delta: number) =>
      commitPrefs((prev) => ({ ...prev, fontSize: clampTerminalFontSize(prev.fontSize + delta) })),
    resetFont: () => commitPrefs((prev) => ({ ...prev, fontSize: DEFAULT_TERMINAL_FONT_SIZE })),
    setCursorStyle: (style: TerminalCursorStyle) =>
      commitPrefs((prev) => ({ ...prev, cursorStyle: style })),
    toggleCursorBlink: () => commitPrefs((prev) => ({ ...prev, cursorBlink: !prev.cursorBlink })),
    toggleCopyOnSelect: () =>
      commitPrefs((prev) => ({ ...prev, copyOnSelect: !prev.copyOnSelect })),
    setDefaultShellId: (shellId: string) =>
      commitPrefs((prev) => ({ ...prev, defaultShellId: shellId })),
    subscribeOutput,
    requestFocus: () => setFocusSignal((n) => n + 1),
  };
}

let sharedTerminalStore: TerminalStore | null = null;

export function useTerminalStore(): TerminalStore {
  if (sharedTerminalStore === null) {
    sharedTerminalStore = createRoot(() => createTerminalStoreInner());
  }
  return sharedTerminalStore;
}
