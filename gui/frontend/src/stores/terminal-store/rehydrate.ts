import type { Accessor, Setter } from 'solid-js';
import { api } from '../../lib/api';
import {
  MAX_TERMINAL_PANES,
  type TerminalPrefs,
  type TerminalSessionInfo,
  type TerminalShellProfile,
  type TerminalTab,
} from '../../types/terminal';
import { normalizeTerminalRepoKey } from '../terminal-prefs';
import {
  collectLeafSessionIds,
  remapTreeLeaves,
  removeLeafFromTree,
  resolveTerminalLayout,
} from '../../lib/terminal-split-tree';
import { groupRehydratedSessions, resolveCreateShellId } from './queries';
import type { TerminalSessionMarkSets } from './actions';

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
  readonly marks: TerminalSessionMarkSets;
}): Promise<void> {
  const res = await api.terminalList('');
  const liveList = res.isOk() ? res.value : [];
  const liveIds = new Set(liveList.map((s) => s.id));
  if (res.isOk()) {
    // Marks only matter for sessions that are still running on the engine.
    for (const id of opts.marks.owned) {
      if (!liveIds.has(id)) opts.marks.owned.delete(id);
    }
    for (const id of opts.marks.dismissed) {
      if (!liveIds.has(id)) opts.marks.dismissed.delete(id);
    }
  }

  opts.setTabsByRepo((prev) => {
    let anyUpdated = false;
    const next: Record<string, readonly TerminalTab[]> = {};
    for (const [k, list] of Object.entries(prev)) {
      const updatedList = list.flatMap((tab): TerminalTab[] => {
        const allLive = tab.panes.length > 0 && tab.panes.every((pid) => liveIds.has(pid));
        if (allLive) {
          return [tab];
        }
        anyUpdated = true;
        if (tab.adopted === true) {
          // An adopted session belongs to another GUI: when it is gone there is nothing to wake.
          return [];
        }
        const count = Math.max(1, Math.min(MAX_TERMINAL_PANES, tab.panes.length));
        const dormantPanes = Array.from({ length: count }, (_, idx) => `dormant:${tab.id}:${idx}`);
        const layout = resolveTerminalLayout(tab);
        const leafIds = collectLeafSessionIds(layout);
        const mapping = new Map<string, string>();
        leafIds.forEach((leafId, idx) => {
          const dormantId = dormantPanes[idx];
          if (dormantId !== undefined) {
            mapping.set(leafId, dormantId);
          }
        });
        const dormantLayout = remapTreeLeaves(layout, mapping);
        opts.dormantTabSpecs.set(tab.id, {
          repoPath: tab.repoPath,
          shellId: tab.shellId ?? '',
          paneCount: count,
        });
        return [
          {
            ...tab,
            panes: dormantPanes,
            layout: dormantLayout,
            focusedSessionId: dormantPanes[0] ?? '',
          },
        ];
      });
      if (updatedList.length > 0) {
        next[k] = updatedList;
      }
    }
    return anyUpdated ? next : prev;
  });

  if (liveList.length === 0) {
    return;
  }
  const shownRepoKeys = new Set<string>();
  for (const [key, tabs] of Object.entries(opts.tabsByRepo())) {
    if (tabs.length > 0) {
      shownRepoKeys.add(key);
    }
  }
  const { nextSessions, grouped } = groupRehydratedSessions(
    liveList,
    opts.tabsByRepo(),
    opts.nextTabId,
    { owned: opts.marks.owned, detached: opts.marks.dismissed, shownRepoKeys },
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
  /** Shells this host detects; a wake only ever sends an id from this list. */
  readonly shells: Accessor<readonly TerminalShellProfile[]>;
  readonly tabsByRepo: Accessor<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly setTabsByRepo: Setter<Readonly<Record<string, readonly TerminalTab[]>>>;
  readonly upsertSession: (session: TerminalSessionInfo) => void;
  readonly marks: TerminalSessionMarkSets;
  readonly runOwnCreate: <T>(create: () => Promise<T>) => Promise<T>;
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
    const count =
      spec?.paneCount ?? Math.max(1, Math.min(MAX_TERMINAL_PANES, targetTab.panes.length));
    const shellId = resolveCreateShellId(
      opts.shells(),
      opts.prefs().defaultShellId,
      spec?.shellId ?? targetTab.shellId,
    );
    // The tab commit runs inside the own-create scope so the spawned sessions' state events never
    // turn into a second adopted tab.
    await opts.runOwnCreate(async () => {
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
          opts.marks.owned.add(res.value.id);
          opts.upsertSession(res.value);
        }
      }
      if (spawned.length === 0) {
        return;
      }
      const nextPanes = spawned.map((s) => s.id);
      const firstSess = spawned[0];
      const layout = resolveTerminalLayout(targetTab);
      const dormantLeafIds = collectLeafSessionIds(layout);
      const mapping = new Map<string, string>();
      spawned.forEach((sess, idx) => {
        const leafId = dormantLeafIds[idx];
        if (leafId !== undefined) {
          mapping.set(leafId, sess.id);
        }
      });
      let nextLayout = remapTreeLeaves(layout, mapping);
      for (let idx = spawned.length; idx < dormantLeafIds.length; idx += 1) {
        const leftover = dormantLeafIds[idx];
        if (leftover === undefined) {
          continue;
        }
        const pruned = removeLeafFromTree(nextLayout, leftover);
        if (pruned !== null) {
          nextLayout = pruned;
        }
      }
      opts.setTabsByRepo((prev) => ({
        ...prev,
        [key]: (prev[key] ?? []).map((t) =>
          t.id === opts.tabId
            ? {
                ...t,
                shellId: firstSess?.shell_id ?? t.shellId,
                title: t.customTitle ? t.title : (firstSess?.title ?? t.title),
                panes: nextPanes,
                layout: nextLayout,
                focusedSessionId: nextPanes[0] ?? '',
              }
            : t,
        ),
      }));
    });
  })().finally(() => {
    opts.wakingTabs.delete(opts.tabId);
  });
  opts.wakingTabs.set(opts.tabId, task);
  return task;
}
