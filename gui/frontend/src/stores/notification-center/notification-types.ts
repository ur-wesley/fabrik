/**
 * Notification center shared types, normalizers, and store contract.
 *
 * SQLite-backed state; no `localStorage` usage.
 */

import type { Screen } from '../../types/workspace';

export type NotificationKind = 'inputRequired' | 'taskDone' | 'error' | 'quota';
export type NotificationSource = 'chat' | 'queue' | 'flow' | 'terminal';
export type NotificationTargetScreen = Extract<
  Screen,
  'chats' | 'tracker' | 'flows' | 'graph' | 'tasks'
>;

export interface NotificationItem {
  readonly id: string;
  readonly dedupeKey: string;
  readonly kind: NotificationKind;
  readonly source: NotificationSource;
  readonly title: string;
  readonly subtitle: string;
  readonly body: string;
  readonly repoPath: string;
  readonly boardId: string;
  readonly screen: NotificationTargetScreen;
  readonly sessionId: string;
  readonly jobId: string;
  readonly runId: string;
  readonly flowSlug: string;
  readonly thoughtId: string;
  readonly issueId: string;
  readonly terminalSessionId: string;
  readonly read: boolean;
  readonly resolved: boolean;
  readonly createdAt: string;
  readonly createdAtMs: number;
}

export interface RecordNotificationInput {
  readonly dedupeKey?: string;
  readonly kind: NotificationKind;
  readonly source: NotificationSource;
  readonly title: string;
  readonly subtitle?: string;
  readonly body?: string;
  readonly repoPath?: string;
  readonly boardId?: string;
  readonly screen: NotificationTargetScreen;
  readonly sessionId?: string;
  readonly jobId?: string;
  readonly runId?: string;
  readonly flowSlug?: string;
  readonly thoughtId?: string;
  readonly issueId?: string;
  readonly terminalSessionId?: string;
  readonly markRead?: boolean;
}

export interface TabAttention {
  readonly kind: NotificationKind | null;
  readonly count: number;
  readonly label: string;
}

export interface NotificationCenterStore {
  readonly items: () => readonly NotificationItem[];
  readonly hydrated: () => boolean;
  readonly unreadCount: () => number;
  readonly highestUnreadSeverity: () => NotificationKind | null;
  readonly tabAttentionForRepo: (repoPath: string | null | undefined) => TabAttention;
  readonly screenAttentionForRepo: (
    screen: Screen,
    repoPath: string | null | undefined,
  ) => TabAttention;
  readonly sessionAttention: (sessionId: string) => NotificationKind | null;
  readonly terminalTabAttention: (sessionIds: readonly string[]) => NotificationKind | null;
  readonly hydrate: () => Promise<void>;
  readonly record: (input: RecordNotificationInput) => NotificationItem | null;
  readonly markRead: (id: string) => void;
  readonly markAllRead: () => void;
  readonly dismiss: (id: string) => void;
  readonly clearAll: () => void;
  readonly resolveByDedupeKey: (dedupeKey: string) => void;
  readonly markSessionRead: (sessionId: string) => void;
  readonly markTerminalSessionRead: (terminalSessionId: string) => void;
  readonly markSourceRead: (source: NotificationSource, repoPath?: string | null) => void;
  readonly resetForTests: () => void;
}

export function normalizeKind(raw: string): NotificationKind {
  if (raw === 'inputRequired' || raw === 'error' || raw === 'taskDone' || raw === 'quota') {
    return raw;
  }
  return 'taskDone';
}

export function normalizeSource(raw: string): NotificationSource {
  if (raw === 'chat' || raw === 'queue' || raw === 'flow' || raw === 'terminal') {
    return raw;
  }
  return 'chat';
}

export function normalizeTargetScreen(raw: string): NotificationTargetScreen {
  if (
    raw === 'chats' ||
    raw === 'tracker' ||
    raw === 'flows' ||
    raw === 'graph' ||
    raw === 'tasks'
  ) {
    return raw;
  }
  return 'chats';
}
