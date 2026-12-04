import type {
  CanvasNotification,
  CanvasNotificationInput,
  CanvasNotificationScope,
} from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models.js';
import { normalizeProjectRepoPath } from '../../canvas-project';

let mockNotifications: CanvasNotification[] = [];
let mockSeq = 0;

export function resetMockNotifications(): void {
  mockNotifications = [];
  mockSeq = 0;
}

function nowIso(): string {
  return new Date().toISOString();
}

export const NOTIFICATIONS_MOCK_HANDLERS = {
  ListNotifications(limit = 100): CanvasNotification[] {
    const cap = limit > 0 ? Math.min(limit, 200) : 100;
    return mockNotifications.slice(0, cap);
  },

  CreateNotification(input: CanvasNotificationInput): CanvasNotification {
    const key = input.dedupe_key.trim();
    if (key !== '') {
      const existing = mockNotifications.find((item) => {
        if (item.dedupe_key !== key) {
          return false;
        }
        return input.kind === 'inputRequired' ? item.resolved_at === '' : true;
      });
      if (existing !== undefined) {
        return existing;
      }
    }
    mockSeq += 1;
    const now = nowIso();
    const created: CanvasNotification = {
      id: `cn-mock-${mockSeq}`,
      dedupe_key: key,
      kind: input.kind,
      source: input.source,
      title: input.title,
      subtitle: input.subtitle,
      body: input.body,
      repo_path: input.repo_path,
      board_id: input.board_id,
      screen: input.screen || 'chats',
      session_id: input.session_id,
      job_id: input.job_id,
      run_id: input.run_id,
      flow_slug: input.flow_slug,
      thought_id: input.thought_id,
      issue_id: input.issue_id,
      terminal_session_id: input.terminal_session_id,
      read_at: input.mark_read ? now : '',
      resolved_at: '',
      created_at: now,
    };
    mockNotifications = [created, ...mockNotifications].slice(0, 200);
    return created;
  },

  MarkNotificationRead(id: string): void {
    const now = nowIso();
    mockNotifications = mockNotifications.map((item) =>
      item.id === id && item.read_at === '' ? { ...item, read_at: now } : item,
    );
  },

  MarkAllNotificationsRead(): void {
    const now = nowIso();
    mockNotifications = mockNotifications.map((item) =>
      item.read_at === '' ? { ...item, read_at: now } : item,
    );
  },

  MarkNotificationsReadByScope(scope: CanvasNotificationScope): void {
    const now = nowIso();
    const sid = scope.session_id.trim();
    const tid = scope.terminal_session_id.trim();
    const src = scope.source.trim();
    const repo = normalizeProjectRepoPath(scope.repo_path);
    mockNotifications = mockNotifications.map((item) => {
      if (item.read_at !== '') {
        return item;
      }
      if (sid !== '' && item.session_id === sid) {
        return { ...item, read_at: now };
      }
      if (tid !== '' && item.terminal_session_id === tid) {
        return { ...item, read_at: now };
      }
      if (sid === '' && tid === '' && src !== '' && item.source === src) {
        if (repo === '' || normalizeProjectRepoPath(item.repo_path) === repo) {
          return { ...item, read_at: now };
        }
      }
      return item;
    });
  },

  ResolveNotificationByDedupeKey(dedupeKey: string): void {
    const key = dedupeKey.trim();
    if (key === '') {
      return;
    }
    const now = nowIso();
    mockNotifications = mockNotifications.map((item) =>
      item.dedupe_key === key && item.resolved_at === ''
        ? { ...item, resolved_at: now, read_at: item.read_at === '' ? now : item.read_at }
        : item,
    );
  },

  DismissNotification(id: string): void {
    mockNotifications = mockNotifications.filter((item) => item.id !== id);
  },

  ClearNotifications(): void {
    mockNotifications = [];
  },
};
