import { z } from 'zod';
import type { IssueKind, IssuePriority, IssueStatus, IssueTier, LaneKey } from '../../types/issue';
import { STORAGE_BOARD_COLLAPSED_KEY, STORAGE_BOARD_VIEW_MODE_KEY } from '../../core/constants';
import { readString, writeString } from '../../core/storage';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';
import type { SelectFieldOption } from '../../components/ui/select';

export interface LaneConfig {
  readonly key: LaneKey;
  readonly label: string;
  readonly icon: string;
  readonly dotColor: string;
}

export const LANES: readonly LaneConfig[] = [
  { key: 'backlog', label: 'Backlog', icon: 'i-mdi-tray-full', dotColor: 'bg-muted' },
  { key: 'ready', label: 'Ready', icon: 'i-mdi-check-circle-outline', dotColor: 'bg-success' },
  { key: 'wip', label: 'In Progress', icon: 'i-mdi-progress-wrench', dotColor: 'bg-warning' },
  { key: 'review', label: 'In Review', icon: 'i-mdi-eye-check-outline', dotColor: 'bg-purple' },
  {
    key: 'testing',
    label: 'Needs Testing',
    icon: 'i-mdi-flask-outline',
    dotColor: 'bg-accent',
  },
  {
    key: 'blocked',
    label: 'Blocked',
    icon: 'i-mdi-alert-octagon-outline',
    dotColor: 'bg-danger',
  },
  { key: 'done', label: 'Done', icon: 'i-mdi-check-all', dotColor: 'bg-muted/60' },
];

export interface FilterChip {
  readonly key: LaneKey | 'all';
  readonly label: string;
  readonly icon: string;
}

export const FILTERS: readonly FilterChip[] = [
  { key: 'all', label: 'All', icon: 'i-mdi-apps' },
  { key: 'backlog', label: 'Backlog', icon: 'i-mdi-tray-full' },
  { key: 'ready', label: 'Ready', icon: 'i-mdi-check-circle-outline' },
  { key: 'wip', label: 'WIP', icon: 'i-mdi-progress-wrench' },
  { key: 'review', label: 'Review', icon: 'i-mdi-eye-check-outline' },
  { key: 'testing', label: 'Testing', icon: 'i-mdi-flask-outline' },
  { key: 'blocked', label: 'Blocked', icon: 'i-mdi-alert-octagon-outline' },
  { key: 'done', label: 'Done', icon: 'i-mdi-check-all' },
];

export const LANE_KEYS: readonly LaneKey[] = [
  'backlog',
  'ready',
  'wip',
  'review',
  'testing',
  'blocked',
  'done',
];

export const ISSUE_STATUS_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'backlog', label: 'Backlog' },
  { value: 'open', label: 'Open (Ready)' },
  { value: 'active', label: 'In Progress' },
  { value: 'in_review', label: 'In Review' },
  { value: 'needs_testing', label: 'Needs Testing' },
  { value: 'blocked', label: 'Blocked' },
  { value: 'done', label: 'Done' },
  { value: 'cancelled', label: 'Cancelled' },
];

export const ISSUE_KIND_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'task', label: 'Task (Agent)' },
  { value: 'chore', label: 'Chore (Agent)' },
  { value: 'bug', label: 'Bug (Product)' },
  { value: 'feature', label: 'Feature (Product)' },
  { value: 'epic', label: 'Epic (Product)' },
];

export const ISSUE_PRIORITY_OPTIONS: readonly SelectFieldOption[] = [
  { value: '0', label: 'P0 - Critical' },
  { value: '1', label: 'P1 - High' },
  { value: '2', label: 'P2 - Medium' },
  { value: '3', label: 'P3 - Low' },
  { value: '4', label: 'P4 - Backlog' },
];

export type TierFilter = 'all' | IssueTier;

export function tierOfKind(kind: string): IssueTier {
  const k = kind.toLowerCase();
  if (k === 'epic' || k === 'feature' || k === 'bug') {
    return 'human';
  }
  return 'agent';
}

export function parseIssueKind(raw: string): IssueKind {
  switch (raw) {
    case 'bug':
    case 'feature':
    case 'task':
    case 'epic':
    case 'chore':
      return raw;
    default:
      return 'task';
  }
}

export function parseIssueStatus(raw: string): IssueStatus {
  switch (raw) {
    case 'backlog':
    case 'open':
    case 'active':
    case 'in_review':
    case 'needs_testing':
    case 'blocked':
    case 'done':
    case 'cancelled':
      return raw;
    default:
      return 'open';
  }
}

export function parseIssuePriority(raw: string): IssuePriority {
  switch (Number(raw)) {
    case 0:
      return 0;
    case 1:
      return 1;
    case 3:
      return 3;
    case 4:
      return 4;
    case 2:
    default:
      return 2;
  }
}

export function formatIssueStatusLabel(status: string): string {
  switch (status.toLowerCase()) {
    case 'backlog':
      return 'Backlog';
    case 'open':
      return 'Open';
    case 'active':
    case 'in_progress':
    case 'wip':
      return 'In Progress';
    case 'in_review':
      return 'In Review';
    case 'needs_testing':
      return 'Needs Testing';
    case 'blocked':
      return 'Blocked';
    case 'done':
    case 'closed':
      return 'Done';
    case 'cancelled':
      return 'Cancelled';
    default:
      return status;
  }
}

export function parseLabelsInput(raw: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(',')) {
    const clean = part.trim().toLowerCase();
    if (clean !== '' && !seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  }
  return out;
}

export type BoardViewMode = 'list' | 'kanban';

export function loadViewMode(): BoardViewMode {
  return readString(STORAGE_BOARD_VIEW_MODE_KEY, 'kanban') === 'list' ? 'list' : 'kanban';
}

export function saveViewMode(mode: BoardViewMode): void {
  writeString(STORAGE_BOARD_VIEW_MODE_KEY, mode);
}

const CollapsedLanesSchema = z.array(
  z.enum(['backlog', 'ready', 'wip', 'review', 'testing', 'blocked', 'done']),
);

const BOARD_COLLAPSED_CONFIG: PersistenceConfig<'ready', readonly LaneKey[]> = {
  storageKey: STORAGE_BOARD_COLLAPSED_KEY,
  version: 2,
  statusSchema: z.literal('ready'),
  contextSchema: CollapsedLanesSchema,
};

export function loadCollapsed(): readonly LaneKey[] {
  return loadZodPersistedOrLegacy<readonly LaneKey[]>({
    config: BOARD_COLLAPSED_CONFIG,
    fallback: () => [],
    parseLegacy: (parsed) => {
      if (!Array.isArray(parsed)) {
        return null;
      }
      return parsed.filter(
        (v): v is LaneKey => typeof v === 'string' && (LANE_KEYS as readonly string[]).includes(v),
      );
    },
  });
}

export function saveCollapsed(collapsed: readonly LaneKey[]): void {
  saveZodPersisted(BOARD_COLLAPSED_CONFIG, [...collapsed]);
}

/** Lane membership across the 7-stage software ticket lifecycle. */
export function laneOfIssue(status: string, isReady: boolean): LaneKey {
  const s = status.toLowerCase();
  if (s === 'closed' || s === 'done' || s === 'cancelled') return 'done';
  if (s === 'blocked') return 'blocked';
  if (s === 'in_review') return 'review';
  if (s === 'needs_testing') return 'testing';
  if (s === 'in_progress' || s === 'active' || s === 'wip') return 'wip';
  if (s === 'backlog') return 'backlog';
  if (isReady) return 'ready';
  return 'backlog';
}

export type { IssueStatus };
