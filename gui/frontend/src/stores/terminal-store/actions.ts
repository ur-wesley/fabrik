import { Events } from '@wailsio/runtime';
import type { Accessor, Setter } from 'solid-js';
import { untrack } from 'solid-js';
import { api } from '../../lib/api';
import {
  TERMINAL_EVENT_OUTPUT,
  TERMINAL_EVENT_STATE,
  type TerminalDockLayout,
  type TerminalOutputEvent,
  type TerminalPrefs,
  type TerminalSessionInfo,
  type TerminalSplitDirection,
  type TerminalStateEvent,
  type TerminalTab,
} from '../../types/terminal';
import { normalizeTerminalRepoKey } from '../terminal-prefs';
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
      created_at: strField(session, 'created_at'),
    },
  };
}

export function subscribeTerminalEvents(opts: {
  readonly outputListeners: Map<string, Set<TerminalOutputListener>>;
  readonly markTabUnread: (sessionId: string, repoPath: string) => void;
  readonly upsertSession: (session: TerminalSessionInfo) => void;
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
        opts.upsertSession(ev.session);
      }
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

export interface SessionActionCtx {
  readonly ensureInitialized: () => Promise<void>;
  readonly nextTabId: () => string;
  readonly upsertSession: (session: TerminalSessionInfo) => void;
  readonly removeSessionLocally: (sessionId: string) => void;
  readonly onTabClosed?: (entry: ClosedTerminalTabEntry) => void;
  readonly onRepoCleared?: (repoKey: string) => void;
  readonly commitDock: (updater: (prev: TerminalDockLayout) => TerminalDockLayout) => void;
  readonly bumpFocus: () => void;
  readonly dock: Accessor<TerminalDockLayout>;
  readonly prefs: Accessor<TerminalPrefs>;
  readonly tabsByRepo: Accessor<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly setTabsByRepo: Setter<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly activeTabIdByRepo: Accessor<Readonly<Record<string, string>>>;
  readonly setActiveTabIdByRepo: Setter<Readonly<Record<string, string>>>;
  readonly sessionsById: Accessor<Readonly<Record<string, TerminalSessionInfo>>>;
}

export function createTerminalSessionActions(ctx: SessionActionCtx) {
  const createTab = async (
    repoPath: string,
    opts?: CreateTerminalTabOptions,
  ): Promise<TerminalTab | null> => {
    await ctx.ensureInitialized();
    const key = normalizeTerminalRepoKey(repoPath);
    const res = await api.terminalCreate({
      repo_path: repoPath,
      working_dir: opts?.workingDir ?? '',
      shell_id: opts?.shellId ?? ctx.prefs().defaultShellId,
      title: opts?.title ?? '',
      command: opts?.command ?? '',
      cols: opts?.cols ?? 100,
      rows: opts?.rows ?? 24,
    });
    if (res.isErr()) {
      return null;
    }
    const sess = res.value;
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
      unread: false,
    };
    ctx.setTabsByRepo((prev) => ({ ...prev, [key]: [...(prev[key] ?? []), tab] }));
    ctx.setActiveTabIdByRepo((prev) => ({ ...prev, [key]: tab.id }));
    ctx.bumpFocus();
    return tab;
  };

  const splitTab = async (
    repoPath: string,
    tabId: string,
    direction: TerminalSplitDirection,
  ): Promise<TerminalSessionInfo | null> => {
    await ctx.ensureInitialized();
    const key = normalizeTerminalRepoKey(repoPath);
    const existing = (ctx.tabsByRepo()[key] ?? []).find((t) => t.id === tabId);
    if (existing === undefined || existing.panes.length >= 2) {
      return null;
    }
    const focusedShellId =
      ctx.sessionsById()[existing.focusedSessionId]?.shell_id ?? ctx.prefs().defaultShellId;
    const res = await api.terminalCreate({
      repo_path: repoPath,
      shell_id: focusedShellId,
      title: '',
      cols: 60,
      rows: 20,
    });
    if (res.isErr()) {
      return null;
    }
    const sess = res.value;
    ctx.upsertSession(sess);
    ctx.setTabsByRepo((prev) => ({
      ...prev,
      [key]: (prev[key] ?? []).map((t) =>
        t.id === tabId
          ? {
              ...t,
              panes: [...t.panes, sess.id],
              splitDirection: direction,
              focusedSessionId: sess.id,
            }
          : t,
      ),
    }));
    ctx.bumpFocus();
    return sess;
  };

  const closeTab = async (repoPath: string, tabId: string): Promise<void> => {
    const key = normalizeTerminalRepoKey(repoPath);
    const currentTabs = ctx.tabsByRepo()[key] ?? [];
    const targetIndex = currentTabs.findIndex((t) => t.id === tabId);
    const target = targetIndex >= 0 ? currentTabs[targetIndex] : undefined;
    if (target === undefined) {
      return;
    }
    const focusedSess = ctx.sessionsById()[target.focusedSessionId];
    ctx.onTabClosed?.({
      repoPath,
      title: target.title,
      customTitle: target.customTitle,
      shellId: focusedSess?.shell_id ?? ctx.prefs().defaultShellId,
      index: targetIndex,
    });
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
      if (!sid.startsWith('dormant:')) {
        await api.terminalClose(sid);
      }
    }
  };

  const closePane = async (repoPath: string, tabId: string, sessionId: string): Promise<void> => {
    const key = normalizeTerminalRepoKey(repoPath);
    const target = (ctx.tabsByRepo()[key] ?? []).find((t) => t.id === tabId);
    if (target === undefined) {
      return;
    }
    if (target.panes.length <= 1) {
      await closeTab(repoPath, tabId);
      return;
    }
    const nextPanes = target.panes.filter((id) => id !== sessionId);
    ctx.setTabsByRepo((prev) => ({
      ...prev,
      [key]: (prev[key] ?? []).map((t) =>
        t.id === tabId ? { ...t, panes: nextPanes, focusedSessionId: nextPanes[0] ?? '' } : t,
      ),
    }));
    ctx.removeSessionLocally(sessionId);
    if (!sessionId.startsWith('dormant:')) {
      await api.terminalClose(sessionId);
    }
    ctx.bumpFocus();
  };

  const closeRepoSessions = async (repoPath: string): Promise<void> => {
    const key = normalizeTerminalRepoKey(repoPath);
    for (const tab of ctx.tabsByRepo()[key] ?? []) {
      for (const sid of tab.panes) {
        ctx.removeSessionLocally(sid);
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

  const restartSession = async (
    repoPath: string,
    tabId: string,
    oldSessionId: string,
  ): Promise<void> => {
    const oldSess = ctx.sessionsById()[oldSessionId];
    const res = await api.terminalCreate({
      repo_path: repoPath,
      shell_id: oldSess?.shell_id ?? ctx.prefs().defaultShellId,
      title: '',
      cols: oldSess?.cols ?? 100,
      rows: oldSess?.rows ?? 24,
    });
    if (res.isErr()) {
      return;
    }
    const nextSess = res.value;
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
          focusedSessionId: t.focusedSessionId === oldSessionId ? nextSess.id : t.focusedSessionId,
        };
      }),
    }));
    ctx.removeSessionLocally(oldSessionId);
    await api.terminalClose(oldSessionId);
    ctx.bumpFocus();
  };

  return { createTab, splitTab, closeTab, closePane, closeRepoSessions, restartSession };
}
