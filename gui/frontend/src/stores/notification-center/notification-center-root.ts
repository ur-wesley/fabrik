/**
 * Stateful notification center root: signals, hydration, and mutations.
 */

import { createSignal } from 'solid-js';
import { api } from '../../lib/api';
import { normalizeProjectRepoPath } from '../../lib/canvas-project';
import type { Screen } from '../../types/workspace';
import { fromCanvasNotification, toBackendInput } from './notification-backend';
import {
  selectHighestUnreadSeverity,
  selectScreenAttentionForRepo,
  selectSessionAttention,
  selectTabAttentionForRepo,
  selectTerminalTabAttention,
  selectUnreadCount,
} from './notification-selectors';
import type {
  NotificationCenterStore,
  NotificationItem,
  NotificationSource,
  RecordNotificationInput,
} from './notification-types';

const MAX_IN_MEMORY_ITEMS = 200;

function buildOptimisticItem(input: RecordNotificationInput, tempId: string): NotificationItem {
  const nowIso = new Date().toISOString();
  return {
    id: tempId,
    dedupeKey: (input.dedupeKey ?? '').trim(),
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
}

export function createNotificationCenterRoot(): NotificationCenterStore {
  const [items, setItems] = createSignal<readonly NotificationItem[]>([]);
  const [hydrated, setHydrated] = createSignal(false);
  let tempSeq = 0;

  const hydrate = async (): Promise<void> => {
    const res = await api.listNotifications(MAX_IN_MEMORY_ITEMS);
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
    const optimistic = buildOptimisticItem(input, tempId);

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
    // Always tell the backend: unread rows can live beyond the in-memory slice, and the desktop
    // shell clears the OS dock/taskbar badge and delivered OS notifications on this call.
    if (items().some((item) => !item.read)) {
      setItems((prev) => prev.map((item) => (item.read ? item : { ...item, read: true })));
    }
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
    const repoNorm = normalizeProjectRepoPath(repoPath);
    let changed = false;
    setItems((prev) =>
      prev.map((item) => {
        if (item.source !== source || item.read) {
          return item;
        }
        if (repoNorm !== '' && normalizeProjectRepoPath(item.repoPath) !== repoNorm) {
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

  const tabAttentionForRepo = (repoPath: string | null | undefined) =>
    selectTabAttentionForRepo(items(), repoPath);
  const screenAttentionForRepo = (screen: Screen, repoPath: string | null | undefined) =>
    selectScreenAttentionForRepo(items(), screen, repoPath);

  return {
    items,
    hydrated,
    unreadCount: () => selectUnreadCount(items()),
    highestUnreadSeverity: () => selectHighestUnreadSeverity(items()),
    tabAttentionForRepo,
    screenAttentionForRepo,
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
