import type { TerminalSessionInfo, TerminalShellProfile, TerminalTab } from '../../types/terminal';
import { normalizeTerminalRepoKey } from '../terminal-prefs';

export function pickDefaultShell(
  shells: readonly TerminalShellProfile[],
  preferredIdRaw: string,
): TerminalShellProfile | null {
  if (shells.length === 0) {
    return null;
  }
  const preferredId = preferredIdRaw.trim().toLowerCase();
  if (preferredId !== '') {
    const matched = shells.find((sh) => sh.id.toLowerCase() === preferredId);
    if (matched !== undefined) {
      return matched;
    }
  }
  return shells.find((sh) => sh.default) ?? shells[0] ?? null;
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
      unread: false,
      ...(owned ? {} : { adopted: true }),
    });
    grouped[key] = list;
  }
  return { nextSessions, grouped };
}
