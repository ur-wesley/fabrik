import { Events } from '@wailsio/runtime';
import type { Accessor, Setter } from 'solid-js';
import { untrack } from 'solid-js';
import { api } from '../../lib/api';
import {
  MAX_TERMINAL_PANES,
  TERMINAL_EVENT_OUTPUT,
  TERMINAL_EVENT_STATE,
  type TerminalDockLayout,
  type TerminalOutputEvent,
  type TerminalPrefs,
  type TerminalSessionInfo,
  type TerminalSplitDirection,
  type TerminalShellProfile,
  type TerminalStateEvent,
  type TerminalTab,
} from '../../types/terminal';
import { normalizeTerminalRepoKey } from '../terminal-prefs';
import { ENV_RESYNC_EVENT } from '../../lib/env-events';
import {
  collectLeafSessionIds,
  createLeafNode,
  findParentSplitDirection,
  removeLeafFromTree,
  replaceLeafInTree,
  resolveTerminalLayout,
  splitLeafInTree,
} from '../../lib/terminal-split-tree';
import { resizeSplitInTabs, resolveCreateShellId, toggleFocusedSplitInTabs } from './queries';
import type { CreateTerminalTabOptions, TerminalOutputListener } from './types';

function parseOutputEvent(raw: unknown): TerminalOutputEvent | null {
  if (typeof raw !== 'object' || raw === null) {
    return null;
  }
  const sessionId: unknown = Reflect.get(raw, 'session_id');
  const repoPath: unknown = Reflect.get(raw, 'repo_path');
  const data: unknown = Reflect.get(raw, 'data');
  const seq: unknown = Reflect.get(raw, 'seq');
  if (typeof sessionId !== 'string' || typeof data !== 'string' || typeof seq !== 'number') {
    return null;
  }
  return {
    session_id: sessionId,
    repo_path: typeof repoPath === 'string' ? repoPath : '',
    data,
    seq,
  };
}

function strField(obj: object, key: string, fallback = ''): string {
  const value: unknown = Reflect.get(obj, key);
  return typeof value === 'string' ? value : fallback;
}

function numField(obj: object, key: string, fallback = 0): number {
  const value: unknown = Reflect.get(obj, key);
  return typeof value === 'number' ? value : fallback;
}

function boolField(obj: object, key: string, fallback = false): boolean {
  const value: unknown = Reflect.get(obj, key);
  return typeof value === 'boolean' ? value : fallback;
}

function parseStateEvent(raw: unknown): TerminalStateEvent | null {
  if (typeof raw !== 'object' || raw === null) {
    return null;
  }
  const session: unknown = Reflect.get(raw, 'session');
  if (typeof session !== 'object' || session === null) {
    return null;
  }
  const id = strField(session, 'id');
  if (id === '') {
    return null;
  }
  const exitRaw: unknown = Reflect.get(session, 'exit_code');
  const exitCode = typeof exitRaw === 'number' ? exitRaw : undefined;
  return {
    session: {
      id,
      repo_path: strField(session, 'repo_path'),
      shell_id: strField(session, 'shell_id'),
      shell_label: strField(session, 'shell_label'),
      title: strField(session, 'title'),
      pid: numField(session, 'pid'),
      cols: numField(session, 'cols', 80),
      rows: numField(session, 'rows', 24),
      status: strField(session, 'status'),
      exit_code: exitCode,
      running_task: boolField(session, 'running_task'),
      active_command: strField(session, 'active_command'),
      task_started_at: strField(session, 'task_started_at'),
      created_at: strField(session, 'created_at'),
    },
  };
}

export function subscribeTerminalEvents(opts: {
  readonly outputListeners: Map<string, Set<TerminalOutputListener>>;
  readonly markTabUnread: (sessionId: string, repoPath: string) => void;
  readonly onSessionState: (session: TerminalSessionInfo) => void;
  readonly onResync: () => void;
}): void {
  try {
    Events.On(TERMINAL_EVENT_OUTPUT, (payload) => {
      untrack(() => {
        const ev = parseOutputEvent(payload.data);
        if (ev === null) {
          return;
        }
        const listeners = opts.outputListeners.get(ev.session_id);
        if (listeners !== undefined) {
          for (const fn of listeners) {
            fn(ev.data, ev.seq);
          }
        }
        opts.markTabUnread(ev.session_id, ev.repo_path);
      });
    });
    Events.On(TERMINAL_EVENT_STATE, (payload) => {
      const ev = parseStateEvent(payload.data);
      if (ev !== null && ev.session !== undefined) {
        opts.onSessionState(ev.session);
      }
    });
    // A resync means events may have been missed, so sessions other GUIs started are read again.
    Events.On(ENV_RESYNC_EVENT, () => {
      opts.onResync();
    });
  } catch {
    /* vite dev without Wails bus */
  }
}

export interface ClosedTerminalTabEntry {
  readonly repoPath: string;
  readonly title: string;
  readonly customTitle: boolean;
  readonly shellId: string;
  readonly index: number;
}

/** Which sessions this GUI created (closing an adopted tab kills those) and which were detached. */
export interface TerminalSessionMarkSets {
  readonly owned: Set<string>;
  readonly dismissed: Set<string>;
}

export interface SessionActionCtx {
  readonly ensureInitialized: () => Promise<void>;
  readonly nextTabId: () => string;
  readonly upsertSession: (session: TerminalSessionInfo) => void;
  readonly removeSessionLocally: (sessionId: string) => void;
  readonly marks: TerminalSessionMarkSets;
  /** Runs a create call made by this GUI, so its state event is not adopted as another GUI's session. */
  readonly runOwnCreate: <T>(create: () => Promise<T>) => Promise<T>;
  readonly onTabClosed?: (entry: ClosedTerminalTabEntry) => void;
  readonly onRepoCleared?: (repoKey: string) => void;
  readonly commitDock: (updater: (prev: TerminalDockLayout) => TerminalDockLayout) => void;
  readonly bumpFocus: () => void;
  readonly dock: Accessor<TerminalDockLayout>;
  readonly prefs: Accessor<TerminalPrefs>;
  /** Shells this host detects; a create call only ever sends an id from this list. */
  readonly shells: Accessor<readonly TerminalShellProfile[]>;
  readonly tabsByRepo: Accessor<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly setTabsByRepo: Setter<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly activeTabIdByRepo: Accessor<Readonly<Record<string, string>>>;
  readonly setActiveTabIdByRepo: Setter<Readonly<Record<string, string>>>;
  readonly sessionsById: Accessor<Readonly<Record<string, TerminalSessionInfo>>>;
}

export function createTerminalSessionActions(ctx: SessionActionCtx) {
  let splitSeq = 0;
  const nextSplitId = (): string => {
    splitSeq += 1;
    return `tsplit-${Date.now()}-${splitSeq}`;
  };

  const createTab = (
    repoPath: string,
    opts?: CreateTerminalTabOptions,
  ): Promise<TerminalTab | null> =>
    ctx.runOwnCreate(async () => {
      await ctx.ensureInitialized();
      const key = normalizeTerminalRepoKey(repoPath);
      const res = await api.terminalCreate({
        repo_path: repoPath,
        working_dir: opts?.workingDir ?? '',
        shell_id: resolveCreateShellId(ctx.shells(), ctx.prefs().defaultShellId, opts?.shellId),
        title: opts?.title ?? '',
        command: opts?.command ?? '',
        cols: opts?.cols ?? 100,
        rows: opts?.rows ?? 24,
      });
      if (res.isErr()) {
        return null;
      }
      const sess = res.value;
      ctx.marks.owned.add(sess.id);
      ctx.upsertSession(sess);
      const hasCustom = opts?.title !== undefined && opts.title !== '';
      const tab: TerminalTab = {
        id: ctx.nextTabId(),
        repoPath: key,
        title: hasCustom ? (opts?.title ?? sess.title) : sess.title,
        customTitle: hasCustom,
        shellId: sess.shell_id,
        panes: [sess.id],
        splitDirection: 'horizontal',
        focusedSessionId: sess.id,
        layout: createLeafNode(sess.id),
        unread: false,
      };
      ctx.setTabsByRepo((prev) => ({ ...prev, [key]: [...(prev[key] ?? []), tab] }));
      ctx.setActiveTabIdByRepo((prev) => ({ ...prev, [key]: tab.id }));
      ctx.bumpFocus();
      return tab;
    });

  const splitTab = (
    repoPath: string,
    tabId: string,
    direction: TerminalSplitDirection,
    targetSessionId?: string,
  ): Promise<TerminalSessionInfo | null> =>
    ctx.runOwnCreate(async () => {
      await ctx.ensureInitialized();
      const key = normalizeTerminalRepoKey(repoPath);
      const existing = (ctx.tabsByRepo()[key] ?? []).find((t) => t.id === tabId);
      if (existing === undefined || existing.panes.length >= MAX_TERMINAL_PANES) {
        return null;
      }
      const shellId = resolveCreateShellId(
        ctx.shells(),
        ctx.prefs().defaultShellId,
        ctx.sessionsById()[targetSessionId ?? existing.focusedSessionId]?.shell_id,
      );
      const res = await api.terminalCreate({
        repo_path: repoPath,
        shell_id: shellId,
        title: '',
        cols: 60,
        rows: 20,
      });
      if (res.isErr()) {
        return null;
      }
      const sess = res.value;
      ctx.marks.owned.add(sess.id);
      ctx.upsertSession(sess);
      let committed = false;
      ctx.setTabsByRepo((prev) => ({
        ...prev,
        [key]: (prev[key] ?? []).map((t) => {
          if (t.id !== tabId || t.panes.length >= MAX_TERMINAL_PANES) {
            return t;
          }
          committed = true;
          const splitTarget =
            targetSessionId !== undefined && t.panes.includes(targetSessionId)
              ? targetSessionId
              : t.focusedSessionId;
          const currentLayout = resolveTerminalLayout(t);
          const nextLayout = splitLeafInTree(
            currentLayout,
            splitTarget,
            sess.id,
            direction,
            nextSplitId(),
          );
          const nextPanes = collectLeafSessionIds(nextLayout);
          return {
            ...t,
            panes: nextPanes,
            layout: nextLayout,
            splitDirection: direction,
            focusedSessionId: sess.id,
          };
        }),
      }));
      if (!committed) {
        ctx.removeSessionLocally(sess.id);
        ctx.marks.owned.delete(sess.id);
        ctx.marks.dismissed.add(sess.id);
        await api.terminalClose(sess.id);
        return null;
      }
      ctx.bumpFocus();
      return sess;
    });

  const resizeSplit = (repoPath: string, tabId: string, splitId: string, ratio: number): void => {
    const key = normalizeTerminalRepoKey(repoPath);
    ctx.setTabsByRepo((prev) => {
      const list = prev[key];
      if (list === undefined) {
        return prev;
      }
      const nextList = resizeSplitInTabs(list, tabId, splitId, ratio);
      return nextList === list ? prev : { ...prev, [key]: nextList };
    });
  };

  const toggleSplitDirection = (repoPath: string, tabId: string): void => {
    const key = normalizeTerminalRepoKey(repoPath);
    let changed = false;
    ctx.setTabsByRepo((prev) => {
      const list = prev[key];
      if (list === undefined) {
        return prev;
      }
      const nextList = toggleFocusedSplitInTabs(list, tabId);
      if (nextList === list) {
        return prev;
      }
      changed = true;
      return { ...prev, [key]: nextList };
    });
    if (changed) {
      ctx.bumpFocus();
    }
  };

  /**
   * An adopted tab only detaches: its sessions keep running for the GUI that created them. Panes this
   * GUI split or restarted are its own and are closed. Own tabs always close their sessions.
   */
  const shouldDetachPane = (tab: TerminalTab, sid: string, kill: boolean): boolean =>
    tab.adopted === true && !kill && !ctx.marks.owned.has(sid);

  const closeTab = async (
    repoPath: string,
    tabId: string,
    opts?: { readonly killSessions?: boolean },
  ): Promise<void> => {
    const key = normalizeTerminalRepoKey(repoPath);
    const currentTabs = ctx.tabsByRepo()[key] ?? [];
    const targetIndex = currentTabs.findIndex((t) => t.id === tabId);
    const target = targetIndex >= 0 ? currentTabs[targetIndex] : undefined;
    if (target === undefined) {
      return;
    }
    const kill = opts?.killSessions === true;
    const focusedSess = ctx.sessionsById()[target.focusedSessionId];
    if (target.adopted !== true) {
      ctx.onTabClosed?.({
        repoPath,
        title: target.title,
        customTitle: target.customTitle,
        shellId: focusedSess?.shell_id ?? ctx.prefs().defaultShellId,
        index: targetIndex,
      });
    }
    // Decide each pane's fate once, before any mark changes: the decision reads marks.owned.
    const detach = new Map<string, boolean>();
    for (const sid of target.panes) {
      if (!sid.startsWith('dormant:')) {
        detach.set(sid, shouldDetachPane(target, sid, kill));
      }
    }
    // Detached panes are dismissed before the tab write, so the save that write triggers carries the mark (the
    // marks are plain sets and do not trigger that save). Closed panes keep their owned handling below.
    for (const [sid, detached] of detach) {
      if (detached) {
        ctx.marks.dismissed.add(sid);
      }
    }
    const nextTabs = currentTabs.filter((t) => t.id !== tabId);
    ctx.setTabsByRepo((prev) => ({ ...prev, [key]: nextTabs }));
    if (ctx.activeTabIdByRepo()[key] === tabId) {
      ctx.setActiveTabIdByRepo((prev) => ({
        ...prev,
        [key]: nextTabs[nextTabs.length - 1]?.id ?? '',
      }));
    }
    for (const sid of target.panes) {
      ctx.removeSessionLocally(sid);
      if (sid.startsWith('dormant:')) {
        continue;
      }
      if (detach.get(sid) === true) {
        continue;
      }
      ctx.marks.owned.delete(sid);
      // Marked before the kill, so the ended session state is never adopted as another GUI session.
      ctx.marks.dismissed.add(sid);
      await api.terminalClose(sid);
    }
  };

  const closePane = async (repoPath: string, tabId: string, sessionId: string): Promise<void> => {
    const key = normalizeTerminalRepoKey(repoPath);
    const target = (ctx.tabsByRepo()[key] ?? []).find((t) => t.id === tabId);
    if (target === undefined || !target.panes.includes(sessionId)) {
      return;
    }
    if (target.panes.length <= 1) {
      await closeTab(repoPath, tabId);
      return;
    }
    const detach = shouldDetachPane(target, sessionId, false);
    const closedIndex = target.panes.indexOf(sessionId);
    const nextLayout = removeLeafFromTree(resolveTerminalLayout(target), sessionId);
    const nextPanes = nextLayout === null ? [] : collectLeafSessionIds(nextLayout);
    const nextFocused =
      target.focusedSessionId !== sessionId && nextPanes.includes(target.focusedSessionId)
        ? target.focusedSessionId
        : (nextPanes[Math.min(closedIndex, nextPanes.length - 1)] ?? nextPanes[0] ?? '');
    const nextSplitDirection =
      nextLayout === null
        ? target.splitDirection
        : findParentSplitDirection(nextLayout, nextFocused, target.splitDirection);
    const nextSess = ctx.sessionsById()[nextFocused];
    const nextTitle =
      !target.customTitle && nextSess !== undefined
        ? (nextSess.active_command ?? '') || nextSess.title || nextSess.shell_label || target.title
        : target.title;
    // Marked before the tab write, for the same reason as in closeTab: the save that follows must carry the mark.
    if (!sessionId.startsWith('dormant:')) {
      if (!detach) {
        ctx.marks.owned.delete(sessionId);
      }
      ctx.marks.dismissed.add(sessionId);
    }
    ctx.setTabsByRepo((prev) => ({
      ...prev,
      [key]: (prev[key] ?? []).map((t) =>
        t.id === tabId
          ? {
              ...t,
              title: nextTitle,
              panes: nextPanes,
              layout: nextLayout ?? undefined,
              splitDirection: nextSplitDirection,
              focusedSessionId: nextFocused,
            }
          : t,
      ),
    }));
    ctx.removeSessionLocally(sessionId);
    ctx.bumpFocus();
    if (sessionId.startsWith('dormant:')) {
      return;
    }
    if (detach) {
      ctx.marks.dismissed.add(sessionId);
      return;
    }
    ctx.marks.owned.delete(sessionId);
    // Marked before the kill, so the ended session state is never adopted as another GUI session.
    ctx.marks.dismissed.add(sessionId);
    await api.terminalClose(sessionId);
  };

  const closeRepoSessions = async (repoPath: string): Promise<void> => {
    const key = normalizeTerminalRepoKey(repoPath);
    for (const tab of ctx.tabsByRepo()[key] ?? []) {
      for (const sid of tab.panes) {
        ctx.removeSessionLocally(sid);
        ctx.marks.dismissed.add(sid);
      }
    }
    ctx.setTabsByRepo((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
    ctx.setActiveTabIdByRepo((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
    ctx.onRepoCleared?.(key);
    await api.terminalCloseRepo(repoPath);
  };

  const restartSession = (repoPath: string, tabId: string, oldSessionId: string): Promise<void> =>
    ctx.runOwnCreate(async () => {
      const oldSess = ctx.sessionsById()[oldSessionId];
      const res = await api.terminalCreate({
        repo_path: repoPath,
        shell_id: resolveCreateShellId(ctx.shells(), ctx.prefs().defaultShellId, oldSess?.shell_id),
        title: '',
        cols: oldSess?.cols ?? 100,
        rows: oldSess?.rows ?? 24,
      });
      if (res.isErr()) {
        return;
      }
      const nextSess = res.value;
      ctx.marks.owned.add(nextSess.id);
      ctx.upsertSession(nextSess);
      const key = normalizeTerminalRepoKey(repoPath);
      ctx.setTabsByRepo((prev) => ({
        ...prev,
        [key]: (prev[key] ?? []).map((t) => {
          if (t.id !== tabId) {
            return t;
          }
          return {
            ...t,
            panes: t.panes.map((id) => (id === oldSessionId ? nextSess.id : id)),
            layout: replaceLeafInTree(resolveTerminalLayout(t), oldSessionId, nextSess.id),
            focusedSessionId:
              t.focusedSessionId === oldSessionId ? nextSess.id : t.focusedSessionId,
          };
        }),
      }));
      ctx.removeSessionLocally(oldSessionId);
      ctx.marks.owned.delete(oldSessionId);
      // Marked before the kill, so the ended session state is never adopted as another GUI session.
      ctx.marks.dismissed.add(oldSessionId);
      await api.terminalClose(oldSessionId);
      ctx.bumpFocus();
    });

  return {
    createTab,
    splitTab,
    resizeSplit,
    toggleSplitDirection,
    closeTab,
    closePane,
    closeRepoSessions,
    restartSession,
  };
}
