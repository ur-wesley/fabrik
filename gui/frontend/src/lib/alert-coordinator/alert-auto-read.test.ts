import { describe, expect, test } from 'bun:test';
import { defaultNotificationPrefs, type NotificationPrefs } from '../../stores/notification-prefs';
import type {
  NotificationItem,
  NotificationKind,
  NotificationSource,
} from '../../stores/notification-center-store';
import type { DesktopNotificationPayload } from '../api';
import { isDescriptorViewed, planAutoReadActions, type AlertViewedSnapshot } from './alert-mount';
import { dispatchAlert } from './alert-dispatch';
import type { AlertDescriptor, AlertDispatchDeps } from './alert-types';

const REPO = 'C:\\Arbeit\\fabrik';

function makeDescriptor(overrides: Partial<AlertDescriptor> = {}): AlertDescriptor {
  return {
    alertKind: 'chatReady',
    inboxKind: 'taskDone',
    source: 'chat',
    dedupeKey: 'dedupe-1',
    id: 'descriptor-1',
    title: 'Title',
    subtitle: '',
    body: 'Body',
    repoPath: REPO,
    boardId: 'board-1',
    threadId: '',
    screen: 'chats',
    ...overrides,
  };
}

function makeItem(overrides: Partial<NotificationItem> = {}): NotificationItem {
  return {
    id: 'item-1',
    dedupeKey: 'dedupe-1',
    kind: 'taskDone' as NotificationKind,
    source: 'chat' as NotificationSource,
    title: 'Title',
    subtitle: '',
    body: '',
    repoPath: REPO,
    boardId: 'board-1',
    screen: 'chats',
    sessionId: '',
    jobId: '',
    runId: '',
    flowSlug: '',
    thoughtId: '',
    issueId: '',
    terminalSessionId: '',
    read: false,
    resolved: false,
    createdAt: new Date().toISOString(),
    createdAtMs: Date.now(),
    ...overrides,
  };
}

function makeDeps(overrides: Partial<AlertDispatchDeps> = {}): AlertDispatchDeps {
  const prefs: NotificationPrefs = defaultNotificationPrefs();
  return {
    getPrefs: () => prefs,
    isWindowFocused: () => true,
    playSound: () => false,
    notifyOS: (_payload: DesktopNotificationPayload) => undefined,
    ...overrides,
  };
}

describe('dispatchAlert arrival auto-read', () => {
  test.each([
    ['taskDone', 'chatReady', 'chat'],
    ['error', 'errorAlert', 'chat'],
    ['inputRequired', 'inputRequired', 'chat'],
    ['quota', 'errorAlert', 'flow'],
  ] as const)('marks viewed %s alerts read on arrival', (inboxKind, alertKind, source) => {
    const recorded: boolean[] = [];
    const deps = makeDeps({
      isDescriptorViewed: () => true,
      recordInbox: (_descriptor, markRead) => recorded.push(markRead),
    });
    dispatchAlert(makeDescriptor({ inboxKind, alertKind, source }), deps);
    expect(recorded).toEqual([true]);
  });

  test('stays unread when the origin is not viewed', () => {
    const recorded: boolean[] = [];
    const deps = makeDeps({
      isDescriptorViewed: () => false,
      recordInbox: (_descriptor, markRead) => recorded.push(markRead),
    });
    dispatchAlert(makeDescriptor({ inboxKind: 'error', alertKind: 'errorAlert' }), deps);
    expect(recorded).toEqual([false]);
  });
});

describe('isDescriptorViewed', () => {
  const focusedView: AlertViewedSnapshot = {
    screen: 'chats',
    repo: REPO,
    activeSessionId: 'sess-a',
    activeGraphSessionId: 'sess-graph',
    visibleTerminalSessionIds: ['term-1'],
    isFocused: true,
  };

  test('returns false while the window is unfocused', () => {
    expect(
      isDescriptorViewed(makeDescriptor(), {
        ...focusedView,
        isFocused: false,
      }),
    ).toBe(false);
  });

  test('matches the active chat session on the chats screen', () => {
    expect(
      isDescriptorViewed(makeDescriptor({ source: 'chat', sessionId: 'sess-a' }), focusedView),
    ).toBe(true);
    expect(
      isDescriptorViewed(makeDescriptor({ source: 'chat', sessionId: 'sess-b' }), focusedView),
    ).toBe(false);
    expect(
      isDescriptorViewed(makeDescriptor({ source: 'chat', sessionId: 'sess-a' }), {
        ...focusedView,
        screen: 'flows',
      }),
    ).toBe(false);
  });

  test('matches the active Graph side-panel chat session', () => {
    const graphView: AlertViewedSnapshot = { ...focusedView, screen: 'graph' };
    expect(
      isDescriptorViewed(makeDescriptor({ source: 'chat', sessionId: 'sess-graph' }), graphView),
    ).toBe(true);
    expect(
      isDescriptorViewed(makeDescriptor({ source: 'chat', sessionId: 'sess-a' }), graphView),
    ).toBe(false);
  });

  test('matches visible terminal panes, flows, queue on chats, and quota on settings', () => {
    expect(
      isDescriptorViewed(
        makeDescriptor({ source: 'terminal', inboxKind: 'taskDone', terminalSessionId: 'term-1' }),
        focusedView,
      ),
    ).toBe(true);
    expect(
      isDescriptorViewed(
        makeDescriptor({ source: 'terminal', inboxKind: 'taskDone', terminalSessionId: 'term-2' }),
        focusedView,
      ),
    ).toBe(false);

    expect(
      isDescriptorViewed(makeDescriptor({ source: 'flow', screen: 'flows' }), {
        ...focusedView,
        screen: 'flows',
      }),
    ).toBe(true);
    expect(
      isDescriptorViewed(makeDescriptor({ source: 'queue', screen: 'chats' }), focusedView),
    ).toBe(true);
    expect(
      isDescriptorViewed(makeDescriptor({ source: 'queue', screen: 'chats' }), {
        ...focusedView,
        screen: 'overview',
      }),
    ).toBe(false);

    expect(
      isDescriptorViewed(makeDescriptor({ inboxKind: 'quota' }), {
        ...focusedView,
        screen: 'settings',
      }),
    ).toBe(true);
    expect(isDescriptorViewed(makeDescriptor({ inboxKind: 'quota' }), focusedView)).toBe(false);
  });

  test('rejects descriptors from a different repo', () => {
    expect(
      isDescriptorViewed(
        makeDescriptor({ source: 'chat', sessionId: 'sess-a', repoPath: 'C:\\Arbeit\\beta' }),
        focusedView,
      ),
    ).toBe(false);
  });
});

describe('planAutoReadActions', () => {
  const baseView = {
    screen: 'chats' as const,
    repo: REPO,
    activeChatSessionId: 'sess-a',
    activeGraphChatSessionId: 'sess-graph',
    visibleTerminalSessionIds: ['term-1'],
    isFocused: true,
  };

  test('emits nothing while unfocused', () => {
    expect(
      planAutoReadActions([makeItem({ source: 'chat', sessionId: 'sess-a' })], {
        ...baseView,
        isFocused: false,
      }),
    ).toEqual([]);
  });

  test('auto-reads the viewed chat session only', () => {
    const actions = planAutoReadActions(
      [
        makeItem({ id: 'a', source: 'chat', sessionId: 'sess-a' }),
        makeItem({ id: 'b', source: 'chat', sessionId: 'sess-b' }),
        makeItem({ id: 'c', source: 'chat', sessionId: 'sess-a', read: true }),
      ],
      baseView,
    );
    expect(actions).toEqual([{ type: 'sessionRead', sessionId: 'sess-a' }]);
  });

  test('auto-reads the viewed Graph side-panel chat session', () => {
    const actions = planAutoReadActions([makeItem({ source: 'chat', sessionId: 'sess-graph' })], {
      ...baseView,
      screen: 'graph',
    });
    expect(actions).toEqual([{ type: 'sessionRead', sessionId: 'sess-graph' }]);
  });

  test('does not auto-read another chat while on Graph', () => {
    expect(
      planAutoReadActions([makeItem({ source: 'chat', sessionId: 'sess-a' })], {
        ...baseView,
        screen: 'graph',
      }),
    ).toEqual([]);
  });

  test('auto-reads visible terminal panes', () => {
    const actions = planAutoReadActions(
      [
        makeItem({ id: 't1', source: 'terminal', terminalSessionId: 'term-1' }),
        makeItem({ id: 't2', source: 'terminal', terminalSessionId: 'term-2' }),
      ],
      baseView,
    );
    expect(actions).toEqual([{ type: 'terminalRead', terminalSessionId: 'term-1' }]);
  });

  test('auto-reads queue and flow sources on their screens', () => {
    expect(planAutoReadActions([makeItem({ source: 'queue', jobId: 'j-1' })], baseView)).toEqual([
      { type: 'sourceRead', source: 'queue', repoPath: REPO },
    ]);
    expect(
      planAutoReadActions([makeItem({ source: 'flow', screen: 'flows' })], {
        ...baseView,
        screen: 'flows',
      }),
    ).toEqual([{ type: 'sourceRead', source: 'flow', repoPath: REPO }]);
  });

  test('auto-reads quota notifications on settings', () => {
    const quota = makeItem({ id: 'q-1', kind: 'quota', source: 'queue', repoPath: '' });
    expect(planAutoReadActions([quota], { ...baseView, screen: 'settings' })).toEqual([
      { type: 'markRead', notificationId: 'q-1' },
    ]);
    expect(planAutoReadActions([quota], baseView)).toEqual([]);
  });

  test('ignores notifications for a different repo and already-read rows', () => {
    expect(
      planAutoReadActions(
        [
          makeItem({
            id: 'other',
            source: 'chat',
            sessionId: 'sess-a',
            repoPath: 'C:\\Arbeit\\beta',
          }),
          makeItem({ id: 'read', source: 'queue', jobId: 'j-1', read: true }),
        ],
        baseView,
      ),
    ).toEqual([]);
  });

  test('deduplicates scoped reads across multiple matching rows', () => {
    const actions = planAutoReadActions(
      [
        makeItem({ id: 'a', source: 'chat', sessionId: 'sess-a' }),
        makeItem({ id: 'b', source: 'chat', sessionId: 'sess-a' }),
      ],
      baseView,
    );
    expect(actions).toEqual([{ type: 'sessionRead', sessionId: 'sess-a' }]);
  });
});
