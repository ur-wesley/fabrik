import { describe, expect, test } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasThought } from '../../types/canvas';
import type { Issue } from '../../types/issue';
import {
  buildTaskMenuEntries,
  isCurrentIssueStatus,
  isIssueClaimed,
  type TaskMenuHandlers,
  type TaskTableActions,
} from './task-menu-model';

const BASE_ISSUE: Issue = {
  id: 'f-101',
  title: 'Refactor task actions',
  status: 'open',
  priority: 1,
  kind: 'task',
};

function makeHandlers(): TaskMenuHandlers {
  const actions: TaskTableActions = {
    onClaim: () => {},
    onUnclaim: () => {},
    onEnqueue: () => {},
    onOpenRoot: () => {},
    onTransition: () => {},
    onClose: () => {},
  };
  return {
    onOpen: () => {},
    onCopyId: () => {},
    onOpenJob: () => {},
    onOpenThought: () => {},
    actions,
  };
}

describe('isIssueClaimed', () => {
  test('treats non-empty assignee or active/wip statuses as claimed', () => {
    expect(isIssueClaimed(BASE_ISSUE)).toBe(false);
    expect(isIssueClaimed({ ...BASE_ISSUE, assignee: 'alice' })).toBe(true);
    expect(isIssueClaimed({ ...BASE_ISSUE, status: 'active' })).toBe(true);
    expect(isIssueClaimed({ ...BASE_ISSUE, status: 'in_progress' })).toBe(true);
    expect(isIssueClaimed({ ...BASE_ISSUE, status: 'wip' })).toBe(true);
  });
});

describe('isCurrentIssueStatus', () => {
  test('maps in_progress and wip to active', () => {
    expect(isCurrentIssueStatus('in_progress', 'active')).toBe(true);
    expect(isCurrentIssueStatus('wip', 'active')).toBe(true);
    expect(isCurrentIssueStatus('open', 'active')).toBe(false);
    expect(isCurrentIssueStatus('in_review', 'in_review')).toBe(true);
  });
});

describe('buildTaskMenuEntries', () => {
  test('shows Claim and Open as root when unclaimed without thought or board job', () => {
    const entries = buildTaskMenuEntries({ issue: BASE_ISSUE, hasBoard: true }, makeHandlers());
    const ids = entries.map((e) => e.id);
    expect(ids).toContain('claim');
    expect(ids).not.toContain('unclaim');
    expect(ids).toContain('open-root');
    expect(ids).not.toContain('focus-canvas');
    expect(ids).not.toContain('open-job');
  });

  test('switches to Unclaim, Focus Canvas node, and Tracker job when linked', () => {
    const thought = { id: 'ct-1', kind: 'task', title: 'Node' } as CanvasThought;
    const job = { id: 'job-9', kind: 'build', status: 'running' } as CanvasQueueJob;
    const entries = buildTaskMenuEntries(
      {
        issue: { ...BASE_ISSUE, assignee: 'agent', status: 'active' },
        hasBoard: true,
        linkedThought: thought,
        latestJob: job,
      },
      makeHandlers(),
    );
    const ids = entries.map((e) => e.id);
    expect(ids).toContain('unclaim');
    expect(ids).not.toContain('claim');
    expect(ids).toContain('focus-canvas');
    expect(ids).not.toContain('open-root');
    expect(ids).toContain('open-job');

    const move = entries.find((e) => e.id === 'move-status');
    expect(move?.kind).toBe('submenu');
    if (move?.kind === 'submenu') {
      const current = move.items.find((i) => i.status === 'active');
      expect(current?.current).toBe(true);
    }
  });

  test('disables board-dependent and terminal actions appropriately when closed or without board', () => {
    const closedEntries = buildTaskMenuEntries(
      { issue: { ...BASE_ISSUE, status: 'done' }, hasBoard: false },
      makeHandlers(),
    );
    const byId = new Map(closedEntries.map((e) => [e.id, e]));
    const enqueue = byId.get('enqueue');
    const openRoot = byId.get('open-root');
    const close = byId.get('close');
    expect(enqueue?.kind === 'item' && enqueue.disabled).toBe(true);
    expect(openRoot?.kind === 'item' && openRoot.disabled).toBe(true);
    expect(close?.kind === 'item' && close.disabled).toBe(true);
  });
});
