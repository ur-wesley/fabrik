/**
 * SQLite-persisted Notification Center & Unread Tab Attention store.
 *
 * Zero `localStorage`: all state hydrates from `~/.fabrik/canvas.db` via Wails RPCs
 * and mutates optimistically with background SQLite sync.
 */

import { createRoot, createSignal } from 'solid-js';
import { api, type CanvasNotification, type CanvasNotificationInput } from '../lib/api';
import { normalizeRepoPath } from '../lib/canvas-project';
import type { Tone } from '../lib/status-tone';
import type { Screen } from '../types/workspace';

export type NotificationKind = 'inputRequired' | 'taskDone' | 'error';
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

const MAX_IN_MEMORY_ITEMS = 200;

const KIND_SEVERITY: Readonly<Record<NotificationKind, number>> = {
  inputRequired: 3,
  error: 2,
  taskDone: 1,
};

const KIND_TONE: Readonly<Record<NotificationKind, Tone>> = {
  inputRequired: 'warning',
  error: 'danger',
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

function normalizeKind(raw: string): NotificationKind {
  if (raw === 'inputRequired' || raw === 'error' || raw === 'taskDone') {
    return raw;
  }
  return 'taskDone';
}

function normalizeSource(raw: string): NotificationSource {
  if (raw === 'chat' || raw === 'queue' || raw === 'flow' || raw === 'terminal') {
    return raw;
  }
  return 'chat';
}

function normalizeTargetScreen(raw: string): NotificationTargetScreen {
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

function parseTimestampMs(iso: string): number {
  const parsed = Date.parse(iso);
  return Number.isFinite(parsed) ? parsed : Date.now();
}

export function fromCanvasNotification(raw: CanvasNotification): NotificationItem {
  return {
    id: raw.id,
    dedupeKey: raw.dedupe_key,
    kind: normalizeKind(raw.kind),
    source: normalizeSource(raw.source),
    title: raw.title,
    subtitle: raw.subtitle,
    body: raw.body,
    repoPath: raw.repo_path,
    boardId: raw.board_id,
    screen: normalizeTargetScreen(raw.screen),
    sessionId: raw.session_id,
    jobId: raw.job_id,
    runId: raw.run_id,
    flowSlug: raw.flow_slug,
    thoughtId: raw.thought_id,
    issueId: raw.issue_id,
    terminalSessionId: raw.terminal_session_id,
    read: raw.read_at !== '',
    resolved: raw.resolved_at !== '',
    createdAt: raw.created_at,
    createdAtMs: parseTimestampMs(raw.created_at),
  };
}

function formatAttentionLabel(kind: NotificationKind, count: number): string {
  let prefix = 'Completed work';
  if (kind === 'inputRequired') {
    prefix = 'Awaiting input';
  } else if (kind === 'error') {
    prefix = 'Failed task';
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
  const target = normalizeRepoPath(repoPath);
  if (target === '') {
    return { kind: null, count: 0, label: '' };
  }
  return summarizeAttention(
    items.filter((item) => !item.read && normalizeRepoPath(item.repoPath) === target),
  );
}

export function selectScreenAttentionForRepo(
  items: readonly NotificationItem[],
  screen: Screen,
  repoPath: string | null | undefined,
): TabAttention {
  const targetRepo = normalizeRepoPath(repoPath);
  const matching = items.filter((item) => {
    if (item.read) {
      return false;
    }
    if (item.screen !== screen) {
      return false;
    }
    const itemRepo = normalizeRepoPath(item.repoPath);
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

function toBackendInput(input: RecordNotificationInput): CanvasNotificationInput {
  return {
    dedupe_key: (input.dedupeKey ?? '').trim(),
    kind: input.kind,
    source: input.source,
    title: input.title.trim(),
    subtitle: (input.subtitle ?? '').trim(),
    body: (input.body ?? '').trim(),
    repo_path: (input.repoPath ?? '').trim(),
    board_id: (input.boardId ?? '').trim(),
    screen: input.screen,
    session_id: (input.sessionId ?? '').trim(),
    job_id: (input.jobId ?? '').trim(),
    run_id: (input.runId ?? '').trim(),
    flow_slug: (input.flowSlug ?? '').trim(),
    thought_id: (input.thoughtId ?? '').trim(),
    issue_id: (input.issueId ?? '').trim(),
    terminal_session_id: (input.terminalSessionId ?? '').trim(),
    mark_read: input.markRead === true,
  };
}

function createNotificationCenterRoot(): NotificationCenterStore {
  const [items, setItems] = createSignal<readonly NotificationItem[]>([]);
  const [hydrated, setHydrated] = createSignal(false);
  let tempSeq = 0;

  const hydrate = async (): Promise<void> => {
    const res = await api.listNotifications(100);
    if (res.isOk()) {
      const remote = res.value.map(fromCanvasNotification);
      setItems((prev) => {
        const remoteKeys = new Set(remote.map((r) => r.id));
        const remoteDedupe = new Set(remote.map((r) => r.dedupeKey).filter((k) => k !== ''));
        const pendingLocal = prev.filter(
          (p) =>
            p.id.startsWith('tmp-cn-') &&
            !remoteKeys.has(p.id) &&
            (p.dedupeKey === '' || !remoteDedupe.has(p.dedupeKey)),
        );
        return [...pendingLocal, ...remote].slice(0, MAX_IN_MEMORY_ITEMS);
      });
    }
    setHydrated(true);
  };

  const record = (input: RecordNotificationInput): NotificationItem | null => {
    const dedupeKey = (input.dedupeKey ?? '').trim();
    const current = items();
    if (dedupeKey !== '') {
      const existing = current.find((it) => {
        if (it.dedupeKey !== dedupeKey) {
          return false;
        }
        return input.kind === 'inputRequired' ? !it.resolved : true;
      });
      if (existing !== undefined) {
        return null;
      }
    }

    tempSeq += 1;
    const tempId = `tmp-cn-${Date.now()}-${tempSeq}`;
    const nowIso = new Date().toISOString();
    const optimistic: NotificationItem = {
      id: tempId,
      dedupeKey,
      kind: input.kind,
      source: input.source,
      title: input.title.trim(),
      subtitle: (input.subtitle ?? '').trim(),
      body: (input.body ?? '').trim(),
      repoPath: (input.repoPath ?? '').trim(),
      boardId: (input.boardId ?? '').trim(),
      screen: input.screen,
      sessionId: (input.sessionId ?? '').trim(),
      jobId: (input.jobId ?? '').trim(),
      runId: (input.runId ?? '').trim(),
      flowSlug: (input.flowSlug ?? '').trim(),
      thoughtId: (input.thoughtId ?? '').trim(),
      issueId: (input.issueId ?? '').trim(),
      terminalSessionId: (input.terminalSessionId ?? '').trim(),
      read: input.markRead === true,
      resolved: false,
      createdAt: nowIso,
      createdAtMs: Date.now(),
    };

    setItems((prev) => [optimistic, ...prev].slice(0, MAX_IN_MEMORY_ITEMS));

    void api.createNotification(toBackendInput(input)).then((res) => {
      if (res.isErr()) {
        return;
      }
      const persisted = fromCanvasNotification(res.value);
      let dismissedWhileInFlight = false;
      let readWhileInFlight = false;
      let resolvedWhileInFlight = false;

      setItems((prev) => {
        const idx = prev.findIndex((it) => it.id === tempId);
        if (idx === -1) {
          dismissedWhileInFlight = true;
          return prev;
        }
        const local = prev[idx];
        readWhileInFlight = local !== undefined && local.read && !persisted.read;
        resolvedWhileInFlight = local !== undefined && local.resolved && !persisted.resolved;
        const merged: NotificationItem = {
          ...persisted,
          read: persisted.read || (local?.read ?? false),
          resolved: persisted.resolved || (local?.resolved ?? false),
        };
        const withoutDupes = prev.filter((it) => it.id !== tempId && it.id !== persisted.id);
        withoutDupes.splice(Math.min(idx, withoutDupes.length), 0, merged);
        return withoutDupes;
      });

      if (dismissedWhileInFlight) {
        void api.dismissNotification(persisted.id);
        return;
      }
      if (resolvedWhileInFlight && persisted.dedupeKey !== '') {
        void api.resolveNotificationByDedupeKey(persisted.dedupeKey);
      } else if (readWhileInFlight) {
        void api.markNotificationRead(persisted.id);
      }
    });

    return optimistic;
  };

  const markRead = (id: string): void => {
    let changed = false;
    setItems((prev) =>
      prev.map((item) => {
        if (item.id === id && !item.read) {
          changed = true;
          return { ...item, read: true };
        }
        return item;
      }),
    );
    if (changed && !id.startsWith('tmp-cn-')) {
      void api.markNotificationRead(id);
    }
  };

  const markAllRead = (): void => {
    const hasUnread = items().some((item) => !item.read);
    if (!hasUnread) {
      return;
    }
    setItems((prev) => prev.map((item) => (item.read ? item : { ...item, read: true })));
    void api.markAllNotificationsRead();
  };

  const dismiss = (id: string): void => {
    setItems((prev) => prev.filter((item) => item.id !== id));
    if (!id.startsWith('tmp-cn-')) {
      void api.dismissNotification(id);
    }
  };

  const clearAll = (): void => {
    if (items().length === 0) {
      return;
    }
    setItems([]);
    void api.clearNotifications();
  };

  const resolveByDedupeKey = (dedupeKey: string): void => {
    const key = dedupeKey.trim();
    if (key === '') {
      return;
    }
    let changed = false;
    setItems((prev) =>
      prev.map((item) => {
        if (item.dedupeKey === key && (!item.resolved || !item.read)) {
          changed = true;
          return { ...item, resolved: true, read: true };
        }
        return item;
      }),
    );
    if (changed) {
      void api.resolveNotificationByDedupeKey(key);
    }
  };

  const markSessionRead = (sessionId: string): void => {
    const sid = sessionId.trim();
    if (sid === '') {
      return;
    }
    let changed = false;
    setItems((prev) =>
      prev.map((item) => {
        if (item.sessionId === sid && !item.read) {
          changed = true;
          return { ...item, read: true };
        }
        return item;
      }),
    );
    if (changed) {
      void api.markNotificationsReadByScope({
        source: 'chat',
        repo_path: '',
        session_id: sid,
        terminal_session_id: '',
      });
    }
  };

  const markTerminalSessionRead = (terminalSessionId: string): void => {
    const tid = terminalSessionId.trim();
    if (tid === '') {
      return;
    }
    let changed = false;
    setItems((prev) =>
      prev.map((item) => {
        if (item.terminalSessionId === tid && !item.read) {
          changed = true;
          return { ...item, read: true };
        }
        return item;
      }),
    );
    if (changed) {
      void api.markNotificationsReadByScope({
        source: 'terminal',
        repo_path: '',
        session_id: '',
        terminal_session_id: tid,
      });
    }
  };

  const markSourceRead = (source: NotificationSource, repoPath?: string | null): void => {
    const repoNorm = normalizeRepoPath(repoPath);
    let changed = false;
    setItems((prev) =>
      prev.map((item) => {
        if (item.source !== source || item.read) {
          return item;
        }
        if (repoNorm !== '' && normalizeRepoPath(item.repoPath) !== repoNorm) {
          return item;
        }
        changed = true;
        return { ...item, read: true };
      }),
    );
    if (changed) {
      void api.markNotificationsReadByScope({
        source,
        repo_path: repoPath ?? '',
        session_id: '',
        terminal_session_id: '',
      });
    }
  };

  const resetForTests = (): void => {
    setItems([]);
    setHydrated(false);
    tempSeq = 0;
  };

  return {
    items,
    hydrated,
    unreadCount: () => selectUnreadCount(items()),
    highestUnreadSeverity: () => selectHighestUnreadSeverity(items()),
    tabAttentionForRepo: (repoPath) => selectTabAttentionForRepo(items(), repoPath),
    screenAttentionForRepo: (screen, repoPath) =>
      selectScreenAttentionForRepo(items(), screen, repoPath),
    sessionAttention: (sessionId) => selectSessionAttention(items(), sessionId),
    terminalTabAttention: (sessionIds) => selectTerminalTabAttention(items(), sessionIds),
    hydrate,
    record,
    markRead,
    markAllRead,
    dismiss,
    clearAll,
    resolveByDedupeKey,
    markSessionRead,
    markTerminalSessionRead,
    markSourceRead,
    resetForTests,
  };
}

let sharedNotificationCenter: NotificationCenterStore | null = null;

export function useNotificationCenter(): NotificationCenterStore {
  if (sharedNotificationCenter === null) {
    sharedNotificationCenter = createRoot(() => createNotificationCenterRoot());
  }
  return sharedNotificationCenter;
}
