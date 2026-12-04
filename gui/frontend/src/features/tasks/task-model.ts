/**
 * Tasks backlog model: tonal board lanes + board resolution.
 * Pure helpers, `readonly` everywhere, zero `any`.
 */

import { STORAGE_BOARD_VIEW_MODE_KEY } from '../../core/constants';
import { readString, writeString } from '../../core/storage';
import type { Issue, IssuePriority } from '../../types/issue';
import { resolveBoardContext } from '../next/triage-model';

export type { BoardContext } from '../next/triage-model';
export { resolveBoardContext };

export type TasksViewMode = 'table' | 'board';

export function loadTasksViewMode(): TasksViewMode {
  return readString(STORAGE_BOARD_VIEW_MODE_KEY, 'table') === 'board' ? 'board' : 'table';
}

export function saveTasksViewMode(mode: TasksViewMode): void {
  writeString(STORAGE_BOARD_VIEW_MODE_KEY, mode);
}

export type TaskLane = 'backlog' | 'ready' | 'progress' | 'review' | 'testing' | 'blocked' | 'done';

export interface TaskLaneConfig {
  readonly key: TaskLane;
  readonly label: string;
  readonly icon: string;
  readonly dot: string;
}

export const TASK_LANES: readonly TaskLaneConfig[] = [
  { key: 'backlog', label: 'Backlog', icon: 'i-mdi-tray-full', dot: 'bg-muted' },
  { key: 'ready', label: 'Ready', icon: 'i-mdi-check-circle-outline', dot: 'bg-success' },
  { key: 'progress', label: 'In Progress', icon: 'i-mdi-progress-wrench', dot: 'bg-warning' },
  { key: 'review', label: 'In Review', icon: 'i-mdi-eye-check-outline', dot: 'bg-purple' },
  { key: 'testing', label: 'Needs Testing', icon: 'i-mdi-flask-outline', dot: 'bg-accent' },
  { key: 'blocked', label: 'Blocked', icon: 'i-mdi-alert-octagon-outline', dot: 'bg-danger' },
  { key: 'done', label: 'Done', icon: 'i-mdi-check-all', dot: 'bg-muted/60' },
];

export function isClosedIssueStatus(status: string): boolean {
  const s = status.toLowerCase();
  return s === 'closed' || s === 'done' || s === 'verified' || s === 'cancelled';
}

/**
 * Lane membership across the 7-stage software ticket lifecycle:
 * terminal statuses -> done, blocked -> blocked, review/testing -> dedicated lanes,
 * queued/active/claimed -> progress, open & ready -> ready, else backlog.
 */
export function taskLaneOf(
  status: string,
  assignee: string | undefined,
  queued: boolean,
  isReady = false,
): TaskLane {
  if (isClosedIssueStatus(status)) {
    return 'done';
  }
  const s = status.toLowerCase();
  if (s === 'blocked') {
    return 'blocked';
  }
  if (s === 'in_review') {
    return 'review';
  }
  if (s === 'needs_testing') {
    return 'testing';
  }
  const claimed = assignee !== undefined && assignee.trim() !== '';
  if (
    queued ||
    s === 'queued' ||
    s === 'build' ||
    s === 'in_progress' ||
    s === 'active' ||
    s === 'wip' ||
    claimed
  ) {
    return 'progress';
  }
  if (s === 'backlog') {
    return 'backlog';
  }
  if (isReady) {
    return 'ready';
  }
  return 'backlog';
}

export function priorityLabel(priority: IssuePriority): string {
  return `P${priority}`;
}

export function compareIssues(a: Issue, b: Issue): number {
  return a.priority - b.priority || a.id.localeCompare(b.id);
}
