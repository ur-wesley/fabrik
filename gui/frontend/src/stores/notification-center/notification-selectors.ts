/**
 * Pure selectors for notification attention, severity, and tone.
 */

import { normalizeProjectRepoPath } from '../../lib/canvas-project';
import type { Tone } from '../../lib/status-tone';
import type { Screen } from '../../types/workspace';
import type { NotificationItem, NotificationKind, TabAttention } from './notification-types';

// Quota notifications rank with errors so they stay visible in the tab and header
// attention, but they use the warning tone because nothing has failed yet.
const KIND_SEVERITY: Readonly<Record<NotificationKind, number>> = {
  inputRequired: 3,
  error: 2,
  quota: 2,
  taskDone: 1,
};

const KIND_TONE: Readonly<Record<NotificationKind, Tone>> = {
  inputRequired: 'warning',
  error: 'danger',
  quota: 'warning',
  taskDone: 'success',
};

export function notificationKindTone(kind: NotificationKind): Tone {
  return KIND_TONE[kind];
}

export function pickHigherNotificationKind(
  a: NotificationKind | null,
  b: NotificationKind | null,
): NotificationKind | null {
  if (a === null) {
    return b;
  }
  if (b === null) {
    return a;
  }
  return KIND_SEVERITY[a] >= KIND_SEVERITY[b] ? a : b;
}

function formatAttentionLabel(kind: NotificationKind, count: number): string {
  let prefix = 'Completed work';
  if (kind === 'inputRequired') {
    prefix = 'Awaiting input';
  } else if (kind === 'error') {
    prefix = 'Failed task';
  } else if (kind === 'quota') {
    prefix = 'Quota warning';
  }
  return count > 1 ? `${prefix} (${count} unread)` : prefix;
}

function summarizeAttention(items: readonly NotificationItem[]): TabAttention {
  let highest: NotificationKind | null = null;
  let count = 0;
  for (const item of items) {
    if (item.read) {
      continue;
    }
    count += 1;
    highest = pickHigherNotificationKind(highest, item.kind);
  }
  if (highest === null || count === 0) {
    return { kind: null, count: 0, label: '' };
  }
  return {
    kind: highest,
    count,
    label: formatAttentionLabel(highest, count),
  };
}

export function selectUnreadCount(items: readonly NotificationItem[]): number {
  let total = 0;
  for (const item of items) {
    if (!item.read) {
      total += 1;
    }
  }
  return total;
}

export function selectHighestUnreadSeverity(
  items: readonly NotificationItem[],
): NotificationKind | null {
  let highest: NotificationKind | null = null;
  for (const item of items) {
    if (!item.read) {
      highest = pickHigherNotificationKind(highest, item.kind);
    }
  }
  return highest;
}

export function selectTabAttentionForRepo(
  items: readonly NotificationItem[],
  repoPath: string | null | undefined,
): TabAttention {
  const target = normalizeProjectRepoPath(repoPath);
  if (target === '') {
    return { kind: null, count: 0, label: '' };
  }
  return summarizeAttention(
    items.filter((item) => !item.read && normalizeProjectRepoPath(item.repoPath) === target),
  );
}

export function selectScreenAttentionForRepo(
  items: readonly NotificationItem[],
  screen: Screen,
  repoPath: string | null | undefined,
): TabAttention {
  const targetRepo = normalizeProjectRepoPath(repoPath);
  const matching = items.filter((item) => {
    if (item.read) {
      return false;
    }
    if (item.source === 'terminal') {
      return false;
    }
    if (item.screen !== screen) {
      return false;
    }
    const itemRepo = normalizeProjectRepoPath(item.repoPath);
    if (targetRepo === '') {
      return itemRepo === '';
    }
    return itemRepo === targetRepo || itemRepo === '';
  });
  return summarizeAttention(matching);
}

export function selectSessionAttention(
  items: readonly NotificationItem[],
  sessionId: string,
): NotificationKind | null {
  const sid = sessionId.trim();
  if (sid === '') {
    return null;
  }
  let highest: NotificationKind | null = null;
  for (const item of items) {
    if (!item.read && item.sessionId === sid) {
      highest = pickHigherNotificationKind(highest, item.kind);
    }
  }
  return highest;
}

export function selectTerminalTabAttention(
  items: readonly NotificationItem[],
  sessionIds: readonly string[],
): NotificationKind | null {
  if (sessionIds.length === 0) {
    return null;
  }
  const set = new Set(sessionIds);
  let highest: NotificationKind | null = null;
  for (const item of items) {
    if (!item.read && item.source === 'terminal' && set.has(item.terminalSessionId)) {
      highest = pickHigherNotificationKind(highest, item.kind);
    }
  }
  return highest;
}
