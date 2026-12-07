import { describe, expect, test } from 'bun:test';
import {
  notificationKindTone,
  pickHigherNotificationKind,
  selectHighestUnreadSeverity,
  selectTabAttentionForRepo,
} from './notification-selectors';
import { normalizeKind, type NotificationItem } from './notification-types';

function item(kind: NotificationItem['kind'], repoPath = '/repo'): NotificationItem {
  return {
    id: `n-${kind}`,
    kind,
    repoPath,
    read: false,
  } as NotificationItem;
}

describe('quota notification kind', () => {
  test('is accepted by the backend kind normalizer', () => {
    expect(normalizeKind('quota')).toBe('quota');
  });

  test('uses the warning tone, not the danger tone of failed tasks', () => {
    expect(notificationKindTone('quota')).toBe('warning');
    expect(notificationKindTone('error')).toBe('danger');
  });

  test('ranks with errors: above completed work, below input requests', () => {
    expect(pickHigherNotificationKind('taskDone', 'quota')).toBe('quota');
    expect(pickHigherNotificationKind('quota', 'error')).toBe('quota');
    expect(pickHigherNotificationKind('quota', 'inputRequired')).toBe('inputRequired');
  });

  test('surfaces as the highest unread severity when it is the only unread item', () => {
    expect(selectHighestUnreadSeverity([item('taskDone'), item('quota')])).toBe('quota');
  });

  test('labels the tab attention as a quota warning', () => {
    const attention = selectTabAttentionForRepo([item('quota')], '/repo');
    expect(attention.kind).toBe('quota');
    expect(attention.label).toBe('Quota warning');
  });
});
