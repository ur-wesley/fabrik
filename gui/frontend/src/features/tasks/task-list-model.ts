/**
 * Tasks list model: filters, lane grouping, labels, priority bars, assignee
 * initials and collapse persistence for the Linear-style grouped task list.
 * Pure helpers, `readonly` everywhere, zero `any`.
 */

import { tierOfKind } from '../../components/issues/issue-form-model';
import type { Issue, IssuePriority, IssueTier } from '../../types/issue';
import { compareIssues, TASK_LANES, type TaskLane, type TaskLaneConfig } from './task-model';

export interface TaskFilters {
  readonly lanes: ReadonlySet<TaskLane>;
  readonly priorities: ReadonlySet<IssuePriority>;
  readonly labels: ReadonlySet<string>;
  readonly tiers: ReadonlySet<IssueTier>;
}

export const EMPTY_TASK_FILTERS: TaskFilters = {
  lanes: new Set<TaskLane>(),
  priorities: new Set<IssuePriority>(),
  labels: new Set<string>(),
  tiers: new Set<IssueTier>(),
};

export function hasActiveFilters(f: TaskFilters): boolean {
  return f.lanes.size > 0 || f.priorities.size > 0 || f.labels.size > 0 || f.tiers.size > 0;
}

export function toggleInSet<T>(set: ReadonlySet<T>, value: T): ReadonlySet<T> {
  const next = new Set<T>(set);
  if (next.has(value)) {
    next.delete(value);
  } else {
    next.add(value);
  }
  return next;
}

/** An empty set means "no constraint"; all non-empty dimensions must match. */
export function matchesTaskFilters(issue: Issue, lane: TaskLane, f: TaskFilters): boolean {
  if (f.lanes.size > 0 && !f.lanes.has(lane)) {
    return false;
  }
  if (f.priorities.size > 0 && !f.priorities.has(issue.priority)) {
    return false;
  }
  if (f.labels.size > 0) {
    const labels = issue.labels ?? [];
    if (!labels.some((label) => f.labels.has(label))) {
      return false;
    }
  }
  if (f.tiers.size > 0 && !f.tiers.has(tierOfKind(issue.kind))) {
    return false;
  }
  return true;
}

export interface TaskGroup {
  readonly lane: TaskLaneConfig;
  readonly issues: readonly Issue[];
}

export function groupIssuesByLane(
  issues: readonly Issue[],
  laneOf: (issue: Issue) => TaskLane,
): readonly TaskGroup[] {
  const buckets = new Map<TaskLane, Issue[]>();
  for (const issue of issues) {
    const lane = laneOf(issue);
    const bucket = buckets.get(lane);
    if (bucket) {
      bucket.push(issue);
    } else {
      buckets.set(lane, [issue]);
    }
  }
  const groups: TaskGroup[] = [];
  for (const lane of TASK_LANES) {
    const bucket = buckets.get(lane.key);
    if (bucket && bucket.length > 0) {
      groups.push({ lane, issues: bucket.toSorted(compareIssues) });
    }
  }
  return groups;
}

export function collectLabels(issues: readonly Issue[]): readonly string[] {
  const seen = new Set<string>();
  for (const issue of issues) {
    for (const label of issue.labels ?? []) {
      seen.add(label);
    }
  }
  return [...seen].toSorted((a, b) => a.localeCompare(b));
}

export function priorityBarLevel(p: IssuePriority): 0 | 1 | 2 | 3 {
  switch (p) {
    case 0:
    case 1:
      return 3;
    case 2:
      return 2;
    case 3:
      return 1;
    default:
      return 0;
  }
}

export function assigneeInitials(name: string | undefined): string {
  const trimmed = (name ?? '').trim();
  if (trimmed === '') {
    return '';
  }
  const local = trimmed.split('@')[0] ?? '';
  const parts = local.split(/[\s\-_.]+/).filter((part) => part !== '');
  if (parts.length === 0) {
    return '';
  }
  if (parts.length >= 2) {
    return `${(parts[0] ?? '').charAt(0)}${(parts[1] ?? '').charAt(0)}`.toUpperCase();
  }
  return (parts[0] ?? '').slice(0, 2).toUpperCase();
}

export function chipSummary(selected: readonly string[]): string {
  if (selected.length === 0) {
    return '';
  }
  if (selected.length <= 2) {
    return selected.join(', ');
  }
  return `${selected.length} selected`;
}

export const PRIORITY_OPTIONS: readonly {
  readonly value: IssuePriority;
  readonly label: string;
}[] = [
  { value: 0, label: 'Urgent' },
  { value: 1, label: 'High' },
  { value: 2, label: 'Medium' },
  { value: 3, label: 'Low' },
  { value: 4, label: 'No priority' },
];

export const COLLAPSED_LANES_KEY = 'fabrik.tasks.collapsedLanes';

const LANE_KEYS: ReadonlySet<string> = new Set(TASK_LANES.map((lane) => lane.key));

function isTaskLane(value: unknown): value is TaskLane {
  return typeof value === 'string' && LANE_KEYS.has(value);
}

export function loadCollapsedLanes(): ReadonlySet<TaskLane> {
  try {
    const raw = localStorage.getItem(COLLAPSED_LANES_KEY);
    if (raw === null) {
      return new Set<TaskLane>();
    }
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return new Set<TaskLane>();
    }
    const out = new Set<TaskLane>();
    for (const value of parsed) {
      if (isTaskLane(value)) {
        out.add(value);
      }
    }
    return out;
  } catch {
    return new Set<TaskLane>();
  }
}

export function saveCollapsedLanes(lanes: ReadonlySet<TaskLane>): void {
  try {
    localStorage.setItem(COLLAPSED_LANES_KEY, JSON.stringify([...lanes]));
  } catch {
    // Storage unavailable (private mode, blocked); collapse state is per-session only.
  }
}
