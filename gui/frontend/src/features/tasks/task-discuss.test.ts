import { describe, expect, test } from 'bun:test';
import {
  buildTaskMenuEntries,
  type TaskMenuHandlers,
  type TaskTableActions,
} from './task-menu-model';
import type { Issue } from '../../types/issue';

const BASE_ISSUE: Issue = {
  id: 'f-101',
  title: 'Refactor task actions',
  status: 'open',
  priority: 1,
  kind: 'task',
};

function makeHandlers(withDiscuss: boolean): TaskMenuHandlers {
  const actions: TaskTableActions = {
    onClaim: () => {},
    onUnclaim: () => {},
    onEnqueue: () => {},
    onOpenRoot: () => {},
    onTransition: () => {},
    onClose: () => {},
    ...(withDiscuss ? { onDiscuss: () => {} } : {}),
  };
  return {
    onOpen: () => {},
    onCopyId: () => {},
    onOpenJob: () => {},
    onOpenThought: () => {},
    actions,
  };
}

describe('discuss in chat', () => {
  test('adds a Discuss in Chat entry when the handler is wired', () => {
    const entries = buildTaskMenuEntries({ issue: BASE_ISSUE, hasBoard: true }, makeHandlers(true));
    expect(entries.map((e) => e.id)).toContain('discuss');
  });

  test('omits Discuss in Chat without the handler (legacy callers keep working)', () => {
    const entries = buildTaskMenuEntries(
      { issue: BASE_ISSUE, hasBoard: true },
      makeHandlers(false),
    );
    expect(entries.map((e) => e.id)).not.toContain('discuss');
  });
});
