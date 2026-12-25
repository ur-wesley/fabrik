import { createEffect, createSignal, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { STORAGE_ACTIVE_SCREEN_KEY } from '../../core/constants';
import { writeString } from '../../core/storage';
import { invalidateOverviewCache } from '../../features/overview/overview-cache';
import { api } from '../../lib/api';
import { repoDisplayName } from '../../lib/canvas-project';
import { ensureT3ProjectForUserOpen, mergeProjectPaths } from '../../lib/t3-chat/projects';
import { notifyIssuesChanged } from '../../lib/issue-events';
import { invalidateIssueQueries } from '../../lib/queries';
import { normalizeRepoPath, repoPathKey, toRecentRepo } from '../../lib/repo';
import { notifyRepoInitialized } from '../../lib/repo-events';
import { useTerminalStore } from '../../stores/terminal-store';
import type { RecentRepo, Screen } from '../../types/workspace';
import type { SetCurrentRepoOptions } from './types';
import {
  hasPersistedWorkspace,
  resolveInitialSelectedRepo,
  savePersistedWorkspace,
  type PersistedWorkspace,
} from '../workspace-persistence';
import { MAX_RECENTS, MAX_TABS, MAX_TAB_SLOT } from './types';
import { useWorkspaceLiveEvents, type ChatSessionMovedInfo } from './use-workspace-live-events';

export type { ChatSessionMovedInfo };

/** User opened this project in Fabrik: ask T3 to create it when missing, never blocking. */
function ensureT3ProjectForPath(path: string): void {
  void ensureT3ProjectForUserOpen(path, 'user-open');
}

export interface UseWorkspaceTabsOptions {
  readonly initial: PersistedWorkspace;
  readonly screen: Accessor<Screen>;
  readonly onRepoReset: () => void;
  readonly onRepoSwitched?: (repo: string | null) => void;
  /** The chat session currently open in the chat viewer, used to follow moved chats. */
  readonly activeChatSessionId?: Accessor<string | null | undefined>;
  /** Restores the moved chat selection after a moved-session event switched the repo. */
  readonly onChatSessionMoved?: (info: ChatSessionMovedInfo) => void;
}

export function useWorkspaceTabs(opts: UseWorkspaceTabsOptions) {
  const { initial, screen, onRepoReset, onRepoSwitched } = opts;
  const hadSavedWorkspace = hasPersistedWorkspace();
  const initialRepo = resolveInitialSelectedRepo(initial);

  const [currentRepo, setCurrentRepoSignal] = createSignal<string | null>(initialRepo);
  const [recentRepos, setRecentRepos] = createSignal<readonly RecentRepo[]>(
    initial.recents.map(toRecentRepo),
  );
  const [openTabs, setOpenTabs] = createSignal<readonly string[]>([...initial.openTabs]);
  const [closedTabs, setClosedTabs] = createSignal<readonly { path: string; index: number }[]>([]);
  const [pickerOpen, setPickerOpen] = createSignal(false);
  const [pickerQuery, setPickerQuerySignal] = createSignal('');
  const [pickerSelected, setPickerSelected] = createSignal(0);
  const [repoInitialized, setRepoInitialized] = createSignal(true);
  const [repoIsGit, setRepoIsGit] = createSignal(true);
  const [initInProgress, setInitInProgress] = createSignal(false);
  const [isLoading, setIsLoading] = createSignal<boolean>(false);
  const [reposHydrated, setReposHydrated] = createSignal(false);
  const [repoPickSeq, setRepoPickSeq] = createSignal(0);
  const noteManualRepoPick = (): void => {
    setRepoPickSeq((n) => n + 1);
  };
  const [error, setError] = createSignal<string | null>(null);
  const [memFilterProject, setMemFilterProjectSignal] = createSignal<boolean>(
    initial.memFilterProject,
  );

  const setMemFilterProject = (value: boolean): void => {
    setMemFilterProjectSignal(value);
  };

  const toggleMemFilterProject = (): void => {
    setMemFilterProjectSignal((prev) => !prev);
  };

  const pushRecent = (path: string): void => {
    const normalized = normalizeRepoPath(path);
    const key = repoPathKey(normalized);
    if (key === '') {
      return;
    }
    setRecentRepos((prev) => {
      const next = [toRecentRepo(normalized), ...prev.filter((r) => repoPathKey(r.path) !== key)];
      return next.slice(0, MAX_RECENTS);
    });
  };

  const pushTab = (path: string): void => {
    const normalized = normalizeRepoPath(path);
    const key = repoPathKey(normalized);
    if (key === '') {
      return;
    }
    setOpenTabs((prev) => {
      if (prev.some((t) => repoPathKey(t) === key)) {
        return prev;
      }
      const next = [...prev, normalized];
      return next.length > MAX_TABS ? next.slice(next.length - MAX_TABS) : next;
    });
  };

  const checkRepo = async (repo: string): Promise<void> => {
    const fabRes = await api.isFabrikRepo(repo);
    const gitRes = await api.isGitRepo(repo);
    if (repoPathKey(currentRepo() ?? '') !== repoPathKey(repo)) {
      return;
    }
    if (fabRes.isOk()) {
      setRepoInitialized(fabRes.value);
    }
    if (gitRes.isOk()) {
      setRepoIsGit(gitRes.value);
    }
  };

  const setCurrentRepo = (repo: string, options?: SetCurrentRepoOptions): void => {
    const normalized = normalizeRepoPath(repo);
    if (normalized === '') {
      return;
    }
    noteManualRepoPick();
    const existingTab = openTabs().find((t) => repoPathKey(t) === repoPathKey(normalized));
    const targetRepo = existingTab ?? normalized;
    const prev = currentRepo();
    const repoChanged = repoPathKey(prev ?? '') !== repoPathKey(targetRepo);
    pushRecent(targetRepo);
    pushTab(targetRepo);
    if (repoChanged) {
      onRepoReset();
    }
    setCurrentRepoSignal(targetRepo);
    setPickerOpen(false);
    if (repoChanged) {
      onRepoSwitched?.(targetRepo);
    }
    void checkRepo(targetRepo);
    if (options?.ensureT3 !== false) {
      ensureT3ProjectForPath(targetRepo);
    }
  };

  const applyTabRemoval = (
    removed: readonly { readonly path: string; readonly index: number }[],
    nextTabs: readonly string[],
  ): void => {
    if (removed.length === 0) {
      return;
    }
    const prev = currentRepo();
    setClosedTabs((closed) => [...closed, ...removed]);
    setOpenTabs(nextTabs);
    for (const entry of removed) {
      void useTerminalStore().closeRepoSessions(entry.path);
    }
    if (nextTabs.length === 0) {
      if (prev !== null) {
        onRepoReset();
      }
      setCurrentRepoSignal(null);
      if (prev !== null) {
        onRepoSwitched?.(null);
      }
      return;
    }
    const prevKey = repoPathKey(prev ?? '');
    if (prevKey !== '' && !nextTabs.some((t) => repoPathKey(t) === prevKey)) {
      const fallback = nextTabs[nextTabs.length - 1] ?? null;
      const changed = prevKey !== repoPathKey(fallback ?? '');
      if (changed) {
        noteManualRepoPick();
        onRepoReset();
      }
      setCurrentRepoSignal(fallback);
      if (changed) {
        onRepoSwitched?.(fallback);
      }
      if (fallback !== null) {
        pushRecent(fallback);
        void checkRepo(fallback);
      }
    }
  };

  const closeTab = (path: string): void => {
    const key = repoPathKey(path);
    const tabs = openTabs();
    const index = tabs.findIndex((t) => repoPathKey(t) === key);
    if (index < 0) {
      return;
    }
    const targetPath = tabs[index] ?? path;
    const next = tabs.filter((_, idx) => idx !== index);
    applyTabRemoval([{ path: targetPath, index }], next);
  };

  const closeOtherTabs = (path: string): void => {
    const key = repoPathKey(path);
    const tabs = openTabs();
    const index = tabs.findIndex((t) => repoPathKey(t) === key);
    if (index < 0 || tabs.length <= 1) {
      return;
    }
    const target = tabs[index];
    if (target === undefined) {
      return;
    }
    const removed = tabs
      .map((t, idx) => ({ path: t, index: idx }))
      .filter((_, idx) => idx !== index);
    applyTabRemoval(removed, [target]);
  };

  const closeTabsToRight = (path: string): void => {
    const key = repoPathKey(path);
    const tabs = openTabs();
    const index = tabs.findIndex((t) => repoPathKey(t) === key);
    if (index < 0 || index >= tabs.length - 1) {
      return;
    }
    const kept = tabs.slice(0, index + 1);
    const removed = tabs
      .slice(index + 1)
      .map((t, offset) => ({ path: t, index: index + 1 + offset }));
    applyTabRemoval(removed, kept);
  };

  const closeAllTabs = (): void => {
    const tabs = openTabs();
    if (tabs.length === 0) {
      return;
    }
    const removed = tabs.map((t, idx) => ({ path: t, index: idx }));
    applyTabRemoval(removed, []);
  };

  const canReopenTab = (): boolean => closedTabs().length > 0;

  const reorderTab = (fromIndex: number, toIndex: number): void => {
    const tabs = openTabs();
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
    setOpenTabs(next);
  };

  const removeRecentRepo = (path: string): void => {
    const key = repoPathKey(path);
    setRecentRepos((prev) => prev.filter((repo) => repoPathKey(repo.path) !== key));
    const matchingTab = openTabs().find((t) => repoPathKey(t) === key);
    if (matchingTab !== undefined) {
      closeTab(matchingTab);
    }
  };

  const clearRecentRepos = (): void => {
    setRecentRepos([]);
  };

  /** Merges T3's shared projects into recents/picker without opening any tabs. */
  const mergeKnownProjects = (paths: readonly string[]): void => {
    if (paths.length === 0) {
      return;
    }
    setRecentRepos((prev) => {
      const merged = mergeProjectPaths(
        prev.map((repo) => repo.path),
        paths,
      );
      return merged.slice(0, MAX_RECENTS).map(toRecentRepo);
    });
  };

  const stepTab = (delta: number): void => {
    const tabs = openTabs();
    if (tabs.length < 2) {
      return;
    }
    const current = currentRepo() === null ? -1 : tabs.indexOf(currentRepo() ?? '');
    if (current < 0) {
      return;
    }
    const next = (((current + delta) % tabs.length) + tabs.length) % tabs.length;
    const path = tabs[next];
    if (path !== undefined && path !== currentRepo()) {
      noteManualRepoPick();
      onRepoReset();
      setCurrentRepoSignal(path);
      onRepoSwitched?.(path);
      pushRecent(path);
      void checkRepo(path);
      ensureT3ProjectForPath(path);
    }
  };

  const selectTabSlot = (slot: number): void => {
    const tabs = openTabs();
    if (slot < 1 || slot > MAX_TAB_SLOT || tabs.length === 0) {
      return;
    }
    const target = slot === MAX_TAB_SLOT && tabs.length > MAX_TABS ? tabs.length - 1 : slot - 1;
    const path = tabs[target];
    if (path === undefined || path === currentRepo()) {
      return;
    }
    noteManualRepoPick();
    onRepoReset();
    setCurrentRepoSignal(path);
    onRepoSwitched?.(path);
    pushRecent(path);
    void checkRepo(path);
    ensureT3ProjectForPath(path);
  };

  const reopenTab = (): void => {
    const stack = closedTabs();
    const closed = stack[stack.length - 1];
    if (closed === undefined) {
      return;
    }
    setClosedTabs(stack.slice(0, -1));
    const tabs = openTabs();
    if (tabs.includes(closed.path)) {
      return;
    }
    let insertAt = Math.min(closed.index, tabs.length);
    let next = [...tabs];
    if (next.length >= MAX_TABS) {
      next = next.slice(1);
      insertAt = Math.max(0, Math.min(insertAt - 1, next.length));
    }
    next.splice(insertAt, 0, closed.path);
    setOpenTabs(next);
    const changed = currentRepo() !== closed.path;
    if (changed) {
      noteManualRepoPick();
      onRepoReset();
    }
    setCurrentRepoSignal(closed.path);
    if (changed) {
      onRepoSwitched?.(closed.path);
    }
    pushRecent(closed.path);
    void checkRepo(closed.path);
    if (changed) {
      ensureT3ProjectForPath(closed.path);
    }
  };

  const setPicker = (open: boolean): void => {
    setPickerOpen(open);
    if (open) {
      setPickerQuerySignal('');
      setPickerSelected(0);
    }
  };

  const setPickerQuery = (query: string): void => {
    setPickerQuerySignal(query);
    setPickerSelected(0);
  };

  const movePicker = (delta: number): void => {
    setPickerSelected((prev) => Math.max(0, prev + delta));
  };

  const refreshRepos = async (): Promise<void> => {
    setIsLoading(true);
    setError(null);
    const result = await api.getRecentRepos();
    if (result.isOk()) {
      const backendPaths = result.value.map((r) => normalizeRepoPath(r.path)).filter(Boolean);
      const knownKeys = new Set<string>();
      const mergedPaths: string[] = [];
      for (const candidate of [
        ...openTabs(),
        ...recentRepos().map((r) => r.path),
        ...backendPaths,
      ]) {
        const normalized = normalizeRepoPath(candidate);
        const key = repoPathKey(normalized);
        if (key === '' || knownKeys.has(key)) {
          continue;
        }
        knownKeys.add(key);
        mergedPaths.push(normalized);
      }
      setRecentRepos(mergedPaths.slice(0, MAX_RECENTS).map(toRecentRepo));
      if (
        !hadSavedWorkspace &&
        currentRepo() === null &&
        openTabs().length === 0 &&
        mergedPaths.length > 0
      ) {
        const first = mergedPaths[0];
        if (first !== undefined) {
          pushTab(first);
          setCurrentRepoSignal(first);
          await checkRepo(first);
        }
      } else {
        const repo = currentRepo();
        if (repo !== null) {
          await checkRepo(repo);
        }
      }
    } else {
      setError(result.error.message);
    }
    setIsLoading(false);
    setReposHydrated(true);
  };

  const initProject = async (): Promise<void> => {
    const repo = currentRepo();
    if (repo === null || initInProgress()) {
      return;
    }
    setInitInProgress(true);
    setError(null);
    try {
      const res = await api.initProject(repo);
      if (res.isOk()) {
        invalidateOverviewCache(repo, 'all');
        invalidateIssueQueries(repo);
        await checkRepo(repo);
        notifyIssuesChanged(repo);
        notifyRepoInitialized(repo);
        toast.success(`Initialized ${repoDisplayName(repo)} with Fabrik`);
      } else {
        setError(res.error.message);
        toast.error(`Initialization failed: ${res.error.message}`);
      }
    } finally {
      setInitInProgress(false);
    }
  };

  useWorkspaceLiveEvents({
    pushTab,
    pushRecent,
    refreshRepos,
    setCurrentRepo,
    activeChatSessionId: opts.activeChatSessionId,
    onChatSessionMoved: opts.onChatSessionMoved,
  });

  // Persist workspace state (recents12/tabs8/selected) to SQLite gui_state.
  createEffect(() => {
    const snapshot: PersistedWorkspace = {
      recents: recentRepos().map((r) => r.path),
      openTabs: [...openTabs()],
      selectedTab: currentRepo(),
      memFilterProject: memFilterProject(),
    };
    savePersistedWorkspace(snapshot);
    writeString(STORAGE_ACTIVE_SCREEN_KEY, screen());
  });

  return {
    initialRepo,
    currentRepo,
    recentRepos,
    openTabs,
    pickerOpen,
    pickerQuery,
    pickerSelected,
    repoInitialized,
    repoIsGit,
    initInProgress,
    isLoading,
    reposHydrated,
    repoPickSeq,
    error,
    memFilterProject,
    setCurrentRepo,
    closeTab,
    closeOtherTabs,
    closeTabsToRight,
    closeAllTabs,
    canReopenTab,
    reorderTab,
    stepTab,
    selectTabSlot,
    reopenTab,
    setPicker,
    setPickerQuery,
    movePicker,
    setMemFilterProject,
    toggleMemFilterProject,
    removeRecentRepo,
    clearRecentRepos,
    mergeKnownProjects,
    refreshRepos,
    initProject,
  };
}
