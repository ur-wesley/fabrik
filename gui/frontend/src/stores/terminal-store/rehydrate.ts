import type { Accessor, Setter } from 'solid-js';
import { api } from '../../lib/api';
import type { TerminalPrefs, TerminalSessionInfo, TerminalTab } from '../../types/terminal';
import { normalizeTerminalRepoKey } from '../terminal-prefs';
import { groupRehydratedSessions } from './queries';

export interface DormantTabSpec {
  readonly repoPath: string;
  readonly shellId: string;
  readonly paneCount: number;
}

export async function rehydrateTerminalSessions(opts: {
  readonly nextTabId: () => string;
  readonly dormantTabSpecs: Map<string, DormantTabSpec>;
  readonly tabsByRepo: Accessor<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly setTabsByRepo: Setter<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly setActiveTabIdByRepo: Setter<Readonly<Record<string, string>>>;
  readonly setSessionsById: Setter<Readonly<Record<string, TerminalSessionInfo>>>;
}): Promise<void> {
  const res = await api.terminalList('');
  const liveList = res.isOk() ? res.value : [];
  const liveIds = new Set(liveList.map((s) => s.id));

  opts.setTabsByRepo((prev) => {
    let anyUpdated = false;
    const next: Record<string, readonly TerminalTab[]> = {};
    for (const [k, list] of Object.entries(prev)) {
      const updatedList = list.map((tab) => {
        const allLive = tab.panes.length > 0 && tab.panes.every((pid) => liveIds.has(pid));
        if (allLive) {
          return tab;
        }
        anyUpdated = true;
        const count = Math.max(1, Math.min(2, tab.panes.length));
        const dormantPanes = Array.from({ length: count }, (_, idx) => `dormant:${tab.id}:${idx}`);
        opts.dormantTabSpecs.set(tab.id, {
          repoPath: tab.repoPath,
          shellId: tab.shellId ?? '',
          paneCount: count,
        });
        return {
          ...tab,
          panes: dormantPanes,
          focusedSessionId: dormantPanes[0] ?? '',
        };
      });
      next[k] = updatedList;
    }
    return anyUpdated ? next : prev;
  });

  if (liveList.length === 0) {
    return;
  }
  const { nextSessions, grouped } = groupRehydratedSessions(
    liveList,
    opts.tabsByRepo(),
    opts.nextTabId,
  );
  opts.setSessionsById((prev) => ({ ...prev, ...nextSessions }));
  if (Object.keys(grouped).length === 0) {
    return;
  }
  opts.setTabsByRepo((prev) => {
    const next = { ...prev };
    for (const [k, tabs] of Object.entries(grouped)) {
      next[k] = [...(next[k] ?? []), ...tabs];
    }
    return next;
  });
  opts.setActiveTabIdByRepo((prev) => {
    const next = { ...prev };
    for (const [k, tabs] of Object.entries(grouped)) {
      if ((next[k] ?? '') === '' && tabs[0] !== undefined) {
        next[k] = tabs[0].id;
      }
    }
    return next;
  });
}

export async function wakeDormantTerminalTab(opts: {
  readonly repoPath: string;
  readonly tabId: string;
  readonly dormantTabSpecs: Map<string, DormantTabSpec>;
  readonly wakingTabs: Map<string, Promise<void>>;
  readonly prefs: Accessor<TerminalPrefs>;
  readonly tabsByRepo: Accessor<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly setTabsByRepo: Setter<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly upsertSession: (session: TerminalSessionInfo) => void;
}): Promise<void> {
  const existingWake = opts.wakingTabs.get(opts.tabId);
  if (existingWake !== undefined) {
    return existingWake;
  }
  const spec = opts.dormantTabSpecs.get(opts.tabId);
  const key = normalizeTerminalRepoKey(opts.repoPath);
  const currentTab = (opts.tabsByRepo()[key] ?? []).find((t) => t.id === opts.tabId);
  if (
    spec === undefined &&
    (currentTab === undefined || !currentTab.panes.some((p) => p.startsWith('dormant:')))
  ) {
    return;
  }
  const task = (async () => {
    opts.dormantTabSpecs.delete(opts.tabId);
    const targetTab = (opts.tabsByRepo()[key] ?? []).find((t) => t.id === opts.tabId);
    if (targetTab === undefined) {
      return;
    }
    const count = spec?.paneCount ?? Math.max(1, Math.min(2, targetTab.panes.length));
    const shellId = (spec?.shellId ?? targetTab.shellId ?? '') || opts.prefs().defaultShellId;
    const spawned: TerminalSessionInfo[] = [];
    for (let i = 0; i < count; i += 1) {
      const res = await api.terminalCreate({
        repo_path: opts.repoPath,
        shell_id: shellId,
        title: i === 0 && targetTab.customTitle ? targetTab.title : '',
        cols: 100,
        rows: 24,
      });
      if (res.isOk()) {
        spawned.push(res.value);
        opts.upsertSession(res.value);
      }
    }
    if (spawned.length === 0) {
      return;
    }
    const nextPanes = spawned.map((s) => s.id);
    const firstSess = spawned[0];
    opts.setTabsByRepo((prev) => ({
      ...prev,
      [key]: (prev[key] ?? []).map((t) =>
        t.id === opts.tabId
          ? {
              ...t,
              shellId: firstSess?.shell_id ?? t.shellId,
              title: t.customTitle ? t.title : (firstSess?.title ?? t.title),
              panes: nextPanes,
              focusedSessionId: nextPanes[0] ?? '',
            }
          : t,
      ),
    }));
  })().finally(() => {
    opts.wakingTabs.delete(opts.tabId);
  });
  opts.wakingTabs.set(opts.tabId, task);
  return task;
}
