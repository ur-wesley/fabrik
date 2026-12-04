import { beforeEach, describe, expect, test } from 'bun:test';
import type { Issue } from '../../types/issue';
import {
  assigneeInitials,
  chipSummary,
  COLLAPSED_LANES_KEY,
  collectLabels,
  EMPTY_TASK_FILTERS,
  groupIssuesByLane,
  hasActiveFilters,
  loadCollapsedLanes,
  matchesTaskFilters,
  priorityBarLevel,
  saveCollapsedLanes,
  toggleInSet,
  type TaskFilters,
} from './task-list-model';
import type { TaskLane } from './task-model';

function issue(overrides: Partial<Issue> & { readonly id: string }): Issue {
  return {
    title: overrides.id,
    status: 'open',
    priority: 2,
    kind: 'task',
    ...overrides,
  };
}

function filters(overrides: Partial<TaskFilters>): TaskFilters {
  return { ...EMPTY_TASK_FILTERS, ...overrides };
}

describe('matchesTaskFilters', () => {
  test('empty filters match everything', () => {
    expect(matchesTaskFilters(issue({ id: 'a' }), 'backlog', EMPTY_TASK_FILTERS)).toBe(true);
  });

  test('lane filter constrains by lane', () => {
    const f = filters({ lanes: new Set<TaskLane>(['ready']) });
    expect(matchesTaskFilters(issue({ id: 'a' }), 'backlog', f)).toBe(false);
    expect(matchesTaskFilters(issue({ id: 'a' }), 'ready', f)).toBe(true);
  });

  test('label filter matches any selected label', () => {
    const f = filters({ labels: new Set(['ui']) });
    expect(matchesTaskFilters(issue({ id: 'a', labels: ['ui', 'x'] }), 'backlog', f)).toBe(true);
    expect(matchesTaskFilters(issue({ id: 'a' }), 'backlog', f)).toBe(false);
  });

  test('tier filter uses tierOfKind', () => {
    const f = filters({ tiers: new Set(['human' as const]) });
    expect(matchesTaskFilters(issue({ id: 'a', kind: 'bug' }), 'backlog', f)).toBe(true);
    expect(matchesTaskFilters(issue({ id: 'a', kind: 'task' }), 'backlog', f)).toBe(false);
  });

  test('priority filter constrains by priority', () => {
    const f = filters({ priorities: new Set([0 as const]) });
    expect(matchesTaskFilters(issue({ id: 'a', priority: 2 }), 'backlog', f)).toBe(false);
  });
});

describe('groupIssuesByLane', () => {
  test('groups in lane order, sorts by priority, omits empty lanes', () => {
    const issues = [
      issue({ id: 'd1', status: 'done', priority: 2 }),
      issue({ id: 'b2', status: 'backlog', priority: 2 }),
      issue({ id: 'b1', status: 'backlog', priority: 1 }),
    ];
    const groups = groupIssuesByLane(issues, (i) => (i.status === 'done' ? 'done' : 'backlog'));
    expect(groups.map((g) => g.lane.key)).toEqual(['backlog', 'done']);
    expect(groups[0]?.issues.map((i) => i.id)).toEqual(['b1', 'b2']);
    expect(groups.some((g) => g.lane.key === 'ready')).toBe(false);
  });
});

describe('toggleInSet', () => {
  test('adds then removes without mutating the original', () => {
    const original = new Set(['a']) as ReadonlySet<string>;
    const added = toggleInSet(original, 'b');
    expect([...added].toSorted()).toEqual(['a', 'b']);
    expect(added).not.toBe(original);
    expect([...original]).toEqual(['a']);
    const removed = toggleInSet(added, 'a');
    expect([...removed]).toEqual(['b']);
    expect([...added].toSorted()).toEqual(['a', 'b']);
  });
});

describe('collectLabels', () => {
  test('returns unique sorted labels', () => {
    expect(
      collectLabels([
        issue({ id: '1', labels: ['b', 'a'] }),
        issue({ id: '2', labels: ['a'] }),
        issue({ id: '3' }),
      ]),
    ).toEqual(['a', 'b']);
  });
});

describe('priorityBarLevel', () => {
  test('maps priorities to bar levels', () => {
    expect(priorityBarLevel(0)).toBe(3);
    expect(priorityBarLevel(1)).toBe(3);
    expect(priorityBarLevel(2)).toBe(2);
    expect(priorityBarLevel(3)).toBe(1);
    expect(priorityBarLevel(4)).toBe(0);
  });
});

describe('assigneeInitials', () => {
  test('derives uppercase initials', () => {
    expect(assigneeInitials('Wes Urb')).toBe('WU');
    expect(assigneeInitials('ur-wesley')).toBe('UW');
    expect(assigneeInitials('claude')).toBe('CL');
    expect(assigneeInitials('a.b@x.com')).toBe('AB');
    expect(assigneeInitials('')).toBe('');
    expect(assigneeInitials(undefined)).toBe('');
  });
});

describe('chipSummary', () => {
  test('summarises selection', () => {
    expect(chipSummary([])).toBe('');
    expect(chipSummary(['Backlog'])).toBe('Backlog');
    expect(chipSummary(['A', 'B'])).toBe('A, B');
    expect(chipSummary(['A', 'B', 'C'])).toBe('3 selected');
  });
});

describe('hasActiveFilters', () => {
  test('false when empty, true with a label', () => {
    expect(hasActiveFilters(EMPTY_TASK_FILTERS)).toBe(false);
    expect(hasActiveFilters(filters({ labels: new Set(['ui']) }))).toBe(true);
  });
});

describe('collapsed lanes persistence', () => {
  beforeEach(() => localStorage.clear());

  test('save then load round-trips', () => {
    saveCollapsedLanes(new Set<TaskLane>(['done', 'backlog']));
    expect(loadCollapsedLanes()).toEqual(new Set(['done', 'backlog']));
  });

  test('garbage JSON yields empty set', () => {
    localStorage.setItem(COLLAPSED_LANES_KEY, '{garbage');
    expect(loadCollapsedLanes().size).toBe(0);
  });

  test('unknown keys are ignored', () => {
    localStorage.setItem(COLLAPSED_LANES_KEY, '["done","nope"]');
    expect(loadCollapsedLanes()).toEqual(new Set(['done']));
  });
});
