import { beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { api } from '../lib/api';
import { resetMockNotifications } from '../lib/api/mock/mock-notifications';
import {
  selectHighestUnreadSeverity,
  selectScreenAttentionForRepo,
  selectSessionAttention,
  selectTabAttentionForRepo,
  selectTerminalTabAttention,
  useNotificationCenter,
} from './notification-center-store';

const waitUntil = async (cond: () => boolean, timeoutMs = 2000): Promise<void> => {
  const deadline = Date.now() + timeoutMs;
  while (!cond()) {
    if (Date.now() > deadline) {
      throw new Error('waitUntil timed out');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
};

describe('notification-center-store (SQLite-backed, zero localStorage)', () => {
  beforeEach(() => {
    resetMockNotifications();
    useNotificationCenter().resetForTests();
    localStorage.clear();
  });

  test('hydrates from SQLite/mock API and never writes to localStorage', async () => {
    const store = useNotificationCenter();
    const keysBefore = new Set(Object.keys(localStorage));
    store.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Build finished',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      jobId: 'j-1',
    });
    await waitUntil(() => {
      const first = store.items()[0];
      return first !== undefined && !first.id.startsWith('tmp-cn-');
    });

    const addedKeys = Object.keys(localStorage).filter((k) => !keysBefore.has(k));
    expect(addedKeys.filter((k) => k.includes('notif'))).toEqual([]);

    // Simulate reload: reset in-memory signals only and hydrate from backend store.
    store.resetForTests();
    expect(store.items().length).toBe(0);
    await store.hydrate();
    expect(store.items().length).toBe(1);
    expect(store.items()[0]?.title).toBe('Build finished');
    expect(Object.keys(localStorage).filter((k) => k.includes('notif'))).toEqual([]);
  });

  test('hydrate requests the full 200-notification SQLite window', async () => {
    const store = useNotificationCenter();
    const limits: (number | undefined)[] = [];
    const original = api.listNotifications.bind(api);
    const spy = spyOn(api, 'listNotifications').mockImplementation((limit?: number) => {
      limits.push(limit);
      return original(limit);
    });
    try {
      await store.hydrate();
    } finally {
      spy.mockRestore();
    }
    expect(limits).toEqual([200]);
  });

  test('deduplicates active inputRequired items and enforces severity precedence', () => {
    const store = useNotificationCenter();
    const first = store.record({
      dedupeKey: 'question:q-1',
      kind: 'inputRequired',
      source: 'chat',
      title: 'Question 1',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      sessionId: 'sess-1',
    });
    const dup = store.record({
      dedupeKey: 'question:q-1',
      kind: 'inputRequired',
      source: 'chat',
      title: 'Question 1 duplicate',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      sessionId: 'sess-1',
    });
    expect(first).not.toBeNull();
    expect(dup).toBeNull();

    store.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Job done',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      jobId: 'j-2',
    });
    store.record({
      kind: 'error',
      source: 'terminal',
      title: 'bun test',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'tasks',
      terminalSessionId: 'term-1',
    });

    expect(store.unreadCount()).toBe(3);
    expect(selectHighestUnreadSeverity(store.items())).toBe('inputRequired');

    // Resolving question lowers highest unread severity to error, then clearing error leaves taskDone.
    store.resolveByDedupeKey('question:q-1');
    expect(store.unreadCount()).toBe(2);
    expect(selectHighestUnreadSeverity(store.items())).toBe('error');

    store.markTerminalSessionRead('term-1');
    expect(store.unreadCount()).toBe(1);
    expect(selectHighestUnreadSeverity(store.items())).toBe('taskDone');
  });

  test('computes per-repo, per-screen, per-session, and per-terminal-tab attention selectors', () => {
    const store = useNotificationCenter();
    store.record({
      dedupeKey: 'question:q-9',
      kind: 'inputRequired',
      source: 'chat',
      title: 'Need approval',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      sessionId: 'sess-a',
    });
    store.record({
      kind: 'taskDone',
      source: 'chat',
      title: 'Reply ready',
      repoPath: 'c:/Arbeit/beta/',
      screen: 'chats',
      sessionId: 'sess-b',
    });
    store.record({
      kind: 'taskDone',
      source: 'terminal',
      title: 'go test',
      repoPath: 'C:\\Arbeit\\beta',
      screen: 'tasks',
      terminalSessionId: 'term-9',
    });

    const alphaTab = selectTabAttentionForRepo(store.items(), 'c:/Arbeit/alpha');
    expect(alphaTab.kind).toBe('inputRequired');
    expect(alphaTab.count).toBe(1);

    const betaTab = selectTabAttentionForRepo(store.items(), 'C:\\Arbeit\\beta');
    expect(betaTab.kind).toBe('taskDone');
    expect(betaTab.count).toBe(2);

    expect(selectScreenAttentionForRepo(store.items(), 'chats', 'C:\\Arbeit\\alpha').kind).toBe(
      'inputRequired',
    );
    expect(
      selectScreenAttentionForRepo(store.items(), 'flows', 'C:\\Arbeit\\alpha').kind,
    ).toBeNull();
    // Terminal alerts have screen: 'tasks' as fallback but must NOT badge the Tasks nav tab.
    expect(
      selectScreenAttentionForRepo(store.items(), 'tasks', 'C:\\Arbeit\\beta').kind,
    ).toBeNull();
    expect(selectSessionAttention(store.items(), 'sess-b')).toBe('taskDone');
    expect(selectTerminalTabAttention(store.items(), ['term-1', 'term-9'])).toBe('taskDone');

    store.markSessionRead('sess-b');
    expect(selectSessionAttention(store.items(), 'sess-b')).toBeNull();

    store.markSourceRead('terminal', 'C:\\Arbeit\\beta');
    expect(selectTerminalTabAttention(store.items(), ['term-9'])).toBeNull();
  });

  test('markAllRead always calls the backend so a stale OS badge clears', async () => {
    const store = useNotificationCenter();
    store.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Build finished',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      jobId: 'j-1',
    });
    await waitUntil(() => {
      const first = store.items()[0];
      return first !== undefined && !first.id.startsWith('tmp-cn-');
    });

    // A stale OS badge or an unread row outside the in-memory slice keeps the local slice empty.
    store.resetForTests();
    expect(store.items().length).toBe(0);
    expect(store.unreadCount()).toBe(0);

    const calls = spyOn(api, 'markAllNotificationsRead');
    try {
      store.markAllRead();
      await waitUntil(() => calls.mock.calls.length === 1);
      expect(calls.mock.calls.length).toBe(1);
      expect(store.items().length).toBe(0);
    } finally {
      calls.mockRestore();
    }
  });

  test('markAllRead flips local unread items and persists read state', async () => {
    const store = useNotificationCenter();
    store.record({
      kind: 'taskDone',
      source: 'queue',
      title: 'Build finished',
      repoPath: 'C:\\Arbeit\\alpha',
      screen: 'chats',
      jobId: 'j-1',
    });
    await waitUntil(() => {
      const first = store.items()[0];
      return first !== undefined && !first.id.startsWith('tmp-cn-');
    });
    expect(store.unreadCount()).toBe(1);

    store.markAllRead();
    expect(store.unreadCount()).toBe(0);

    // The backend write is fire-and-forget; a rehydrate must eventually observe it as read.
    let persistedRead = false;
    for (let attempt = 0; attempt < 50 && !persistedRead; attempt += 1) {
      await store.hydrate();
      persistedRead = store.items()[0]?.read === true;
      if (!persistedRead) {
        await new Promise((resolve) => setTimeout(resolve, 10));
      }
    }
    expect(persistedRead).toBe(true);
  });
});
