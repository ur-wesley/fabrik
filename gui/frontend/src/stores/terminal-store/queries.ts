import type { TerminalSessionInfo, TerminalShellProfile, TerminalTab } from '../../types/terminal';
import {
  createLeafNode,
  findParentSplitDirection,
  resolveTerminalLayout,
  toggleFocusedSplitDirection,
  updateSplitRatio,
} from '../../lib/terminal-split-tree';
import { normalizeTerminalRepoKey } from '../terminal-prefs';

export function pickDefaultShell(
  shells: readonly TerminalShellProfile[],
  preferredIdRaw: string,
): TerminalShellProfile | null {
  if (shells.length === 0) {
    return null;
  }
  const preferred = findDetectedShell(shells, preferredIdRaw);
  if (preferred !== null) {
    return preferred;
  }
  return shells.find((sh) => sh.default) ?? shells[0] ?? null;
}

/** The shell this host detects with `id` (case-insensitive), or null when it does not offer it. */
export function findDetectedShell(
  shells: readonly TerminalShellProfile[],
  id: string,
): TerminalShellProfile | null {
  const wanted = id.trim().toLowerCase();
  if (wanted === '') {
    return null;
  }
  return shells.find((sh) => sh.id.toLowerCase() === wanted) ?? null;
}

/**
 * The shell id a create call may send. Only ids this host still detects are sent, so a stored
 * Windows preference ('pwsh', 'cmd') never reaches a Linux sandbox; otherwise '' and the engine
 * picks the host's own default. An explicit per-tab id wins while the host still offers it.
 */
export function resolveCreateShellId(
  shells: readonly TerminalShellProfile[],
  preferredId: string,
  explicitId = '',
): string {
  const explicit = findDetectedShell(shells, explicitId);
  if (explicit !== null) {
    return explicit.id;
  }
  return findDetectedShell(shells, preferredId)?.id ?? '';
}

export function runningTasksFor(
  sessions: Readonly<Record<string, TerminalSessionInfo>>,
  repoPath: string | null | undefined,
): readonly TerminalSessionInfo[] {
  const key = normalizeTerminalRepoKey(repoPath);
  if (key === '') {
    return [];
  }
  return Object.values(sessions).filter(
    (s) =>
      normalizeTerminalRepoKey(s.repo_path) === key && s.status === 'running' && s.running_task,
  );
}

export function totalRunningTasksCount(
  sessions: Readonly<Record<string, TerminalSessionInfo>>,
): number {
  return Object.values(sessions).filter((s) => s.status === 'running' && s.running_task).length;
}

export function isTabRunning(
  tab: TerminalTab,
  sessions: Readonly<Record<string, TerminalSessionInfo>>,
): boolean {
  return tab.panes.some((id) => {
    const s = sessions[id];
    return s !== undefined && s.status === 'running' && s.running_task;
  });
}

export function readActiveTabCommand(
  tab: TerminalTab,
  sessions: Readonly<Record<string, TerminalSessionInfo>>,
): string {
  for (const id of tab.panes) {
    const s = sessions[id];
    if (s !== undefined && s.status === 'running' && s.running_task) {
      return (s.active_command ?? '') !== '' ? (s.active_command ?? '') : 'running';
    }
  }
  return '';
}

export function readTabTaskStartedAt(
  tab: TerminalTab,
  sessions: Readonly<Record<string, TerminalSessionInfo>>,
): string {
  for (const id of tab.panes) {
    const s = sessions[id];
    if (s !== undefined && s.status === 'running' && s.running_task) {
      return s.task_started_at ?? '';
    }
  }
  return '';
}

export function hasTabExitedError(
  tab: TerminalTab,
  sessions: Readonly<Record<string, TerminalSessionInfo>>,
): boolean {
  return tab.panes.some((id) => {
    const s = sessions[id];
    return (
      s !== undefined && s.exit_code !== null && s.exit_code !== undefined && s.exit_code !== 0
    );
  });
}

/** Which live sessions init restores: owned ones as own tabs, others only in shown repos. */
export interface RehydrateScope {
  readonly owned: ReadonlySet<string>;
  readonly detached: ReadonlySet<string>;
  readonly shownRepoKeys: ReadonlySet<string>;
}

export function groupRehydratedSessions(
  sessions: readonly TerminalSessionInfo[],
  existingTabsByRepo: Readonly<Record<string, readonly TerminalTab[]>>,
  allocateTabId: () => string,
  scope: RehydrateScope = { owned: new Set(), detached: new Set(), shownRepoKeys: new Set() },
): {
  readonly nextSessions: Readonly<Record<string, TerminalSessionInfo>>;
  readonly grouped: Readonly<Record<string, readonly TerminalTab[]>>;
} {
  const grouped: Record<string, TerminalTab[]> = {};
  const nextSessions: Record<string, TerminalSessionInfo> = {};
  for (const sess of sessions) {
    nextSessions[sess.id] = sess;
    const key = normalizeTerminalRepoKey(sess.repo_path);
    const mapped = Object.values(existingTabsByRepo).some((tabs) =>
      tabs.some((tab) => tab.panes.includes(sess.id)),
    );
    if (mapped || scope.detached.has(sess.id)) {
      continue;
    }
    // A session this GUI created comes back as its own tab. Any other live session is adopted only
    // when its repo's dock is shown (has saved tabs); the rest are adopted once their dock opens.
    const owned = scope.owned.has(sess.id);
    if (!owned && !scope.shownRepoKeys.has(key)) {
      continue;
    }
    const list = grouped[key] ?? [];
    list.push({
      id: allocateTabId(),
      repoPath: key,
      title: sess.title !== '' ? sess.title : sess.shell_label,
      customTitle: false,
      panes: [sess.id],
      splitDirection: 'horizontal',
      focusedSessionId: sess.id,
      layout: createLeafNode(sess.id),
      unread: false,
      ...(owned ? {} : { adopted: true }),
    });
    grouped[key] = list;
  }
  return { nextSessions, grouped };
}

/** Returns the tab with `sessionId` focused and its splitDirection synced to that pane's parent split. */
export function focusTabPane(tab: TerminalTab, sessionId: string): TerminalTab {
  return {
    ...tab,
    focusedSessionId: sessionId,
    unread: false,
    splitDirection: findParentSplitDirection(
      resolveTerminalLayout(tab),
      sessionId,
      tab.splitDirection,
    ),
  };
}

/** Applies a ratio to one split of one tab, returning the same list when nothing changed. */
export function resizeSplitInTabs(
  tabs: readonly TerminalTab[],
  tabId: string,
  splitId: string,
  ratio: number,
): readonly TerminalTab[] {
  let changed = false;
  const next = tabs.map((t) => {
    if (t.id !== tabId) return t;
    const currentLayout = resolveTerminalLayout(t);
    const nextLayout = updateSplitRatio(currentLayout, splitId, ratio);
    if (nextLayout === currentLayout) return t;
    changed = true;
    return { ...t, layout: nextLayout };
  });
  return changed ? next : tabs;
}

/** Flips only the focused pane's parent split, returning the same list when nothing changed. */
export function toggleFocusedSplitInTabs(
  tabs: readonly TerminalTab[],
  tabId: string,
): readonly TerminalTab[] {
  let changed = false;
  const next = tabs.map((t) => {
    if (t.id !== tabId || t.panes.length <= 1) return t;
    const currentLayout = resolveTerminalLayout(t);
    const nextLayout = toggleFocusedSplitDirection(currentLayout, t.focusedSessionId);
    if (nextLayout === currentLayout) return t;
    changed = true;
    return {
      ...t,
      layout: nextLayout,
      splitDirection: findParentSplitDirection(nextLayout, t.focusedSessionId, t.splitDirection),
    } satisfies TerminalTab;
  });
  return changed ? next : tabs;
}
