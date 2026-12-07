/**
 * Next triage inbox model: unified pending-item rows + board resolution.
 * Pure helpers, `readonly` everywhere, zero `any`.
 */

import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import type {
  CanvasDecision,
  CanvasDropItem,
  CanvasImproveItem,
  CanvasOutcome,
  CanvasQueueJob,
  CanvasThought,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { NextAlert } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type { Issue } from '../../types/issue';

export type TriageKind = 'outcome' | 'decision' | 'alert' | 'queue' | 'issue' | 'improve' | 'drop';

export interface TriageDecisionEntry {
  readonly thought: CanvasThought;
  readonly decision: CanvasDecision | null;
}

export type TriageSelection =
  | { readonly kind: 'outcome'; readonly outcome: CanvasOutcome }
  | {
      readonly kind: 'decision';
      readonly thought: CanvasThought;
      readonly decision: CanvasDecision | null;
    }
  | { readonly kind: 'alert'; readonly alert: NextAlert }
  | { readonly kind: 'queue'; readonly job: CanvasQueueJob }
  | { readonly kind: 'issue'; readonly issue: Issue }
  | { readonly kind: 'improve'; readonly item: CanvasImproveItem }
  | { readonly kind: 'drop'; readonly drop: CanvasDropItem };

export interface TriageRow {
  readonly id: string;
  readonly kind: TriageKind;
  readonly title: string;
  readonly detail: string;
  readonly selection: TriageSelection;
}

export interface TriageSource {
  readonly outcomes: readonly CanvasOutcome[];
  readonly decisions?: readonly TriageDecisionEntry[];
  readonly alerts?: readonly NextAlert[];
  readonly jobs: readonly CanvasQueueJob[];
  readonly issues: readonly Issue[];
  readonly readyIds: ReadonlySet<string>;
  readonly improveItems?: readonly CanvasImproveItem[];
  readonly drops: readonly CanvasDropItem[];
  readonly dismissedIssueIds: ReadonlySet<string>;
  readonly dismissedDecisionIds?: ReadonlySet<string>;
  readonly dismissedAlertKeys?: ReadonlySet<string>;
}

export interface BoardContext {
  readonly boardId: string;
  readonly projectId: string;
}

export function triageRowId(kind: TriageKind, refId: string): string {
  return `${kind}:${refId}`;
}

function firstLine(value: string, fallback: string): string {
  const head = value.split('\n')[0] ?? '';
  const trimmed = head.trim();
  if (trimmed === '') {
    return fallback;
  }
  return trimmed.length > 96 ? `${trimmed.slice(0, 96)}…` : trimmed;
}

function outcomeRow(outcome: CanvasOutcome): TriageRow {
  return {
    id: triageRowId('outcome', outcome.id),
    kind: 'outcome',
    title: firstLine(outcome.summary, `Outcome ${outcome.id}`),
    detail: `Roll-up pending · ${outcome.id}`,
    selection: { kind: 'outcome', outcome },
  };
}

function decisionRow(entry: TriageDecisionEntry): TriageRow {
  const rev =
    entry.decision !== null && entry.decision.reversibility !== ''
      ? entry.decision.reversibility
      : 'unclassified';
  return {
    id: triageRowId('decision', entry.thought.id),
    kind: 'decision',
    title: firstLine(entry.thought.title, `Decision ${entry.thought.id}`),
    detail: `decision · ${rev} · ${entry.thought.id}`,
    selection: { kind: 'decision', thought: entry.thought, decision: entry.decision },
  };
}

function alertScope(alert: NextAlert): string {
  if (alert.issue_id !== '') {
    return alert.issue_id;
  }
  if (alert.job_id !== '') {
    return alert.job_id;
  }
  return alert.key;
}

function alertRow(alert: NextAlert): TriageRow {
  return {
    id: triageRowId('alert', alert.key),
    kind: 'alert',
    title: alert.title !== '' ? alert.title : `Alert ${alert.key}`,
    detail: `${alert.kind} · ${alert.failure_class}${alert.failure_code !== '' ? ` · ${alert.failure_code}` : ''} · ${alertScope(alert)}`,
    selection: { kind: 'alert', alert },
  };
}

function queueRow(job: CanvasQueueJob): TriageRow {
  const ref = job.issue_id ?? job.thought_id ?? job.id;
  return {
    id: triageRowId('queue', job.id),
    kind: 'queue',
    title: `${job.kind} gate · ${ref}`,
    detail: `${job.status} · ${job.provider}`,
    selection: { kind: 'queue', job },
  };
}

function issueRow(issue: Issue): TriageRow {
  return {
    id: triageRowId('issue', issue.id),
    kind: 'issue',
    title: issue.title,
    detail: `${issue.id} · P${issue.priority} · ${issue.kind}`,
    selection: { kind: 'issue', issue },
  };
}

function improveLocation(item: CanvasImproveItem): string {
  const file = item.file_path.trim();
  if (file === '') {
    return 'workspace';
  }
  return item.line_start > 0 ? `${file}:${item.line_start}` : file;
}

function improveRow(item: CanvasImproveItem): TriageRow {
  return {
    id: triageRowId('improve', item.id),
    kind: 'improve',
    title: firstLine(item.title, `Improve ${item.id}`),
    detail: `${item.category || 'tech-debt'} · ${improveLocation(item)}`,
    selection: { kind: 'improve', item },
  };
}

function dropRow(drop: CanvasDropItem): TriageRow {
  return {
    id: triageRowId('drop', drop.id),
    kind: 'drop',
    title: firstLine(drop.body, `Drop ${drop.id}`),
    detail: `${drop.kind} · unsorted`,
    selection: { kind: 'drop', drop },
  };
}

function isReviewJob(job: CanvasQueueJob): boolean {
  if (job.kind === 'build') {
    return job.status === 'done';
  }
  if (job.kind === 'verify') {
    return job.status === 'queued' || job.status === 'running';
  }
  return false;
}

const KIND_RANK: Record<TriageKind, number> = {
  outcome: 0,
  decision: 1,
  alert: 2,
  queue: 3,
  issue: 4,
  improve: 5,
  drop: 6,
};

const IMPROVE_CATEGORY_RANK: Readonly<Record<string, number>> = {
  security: 0,
  performance: 1,
  'tech-debt': 2,
  tests: 3,
};

function improveRank(category: string): number {
  return IMPROVE_CATEGORY_RANK[category.toLowerCase()] ?? 4;
}

function compareTriageRows(a: TriageRow, b: TriageRow): number {
  const rankDiff = KIND_RANK[a.kind] - KIND_RANK[b.kind];
  if (rankDiff !== 0) {
    return rankDiff;
  }
  if (a.selection.kind === 'issue' && b.selection.kind === 'issue') {
    const prioDiff = a.selection.issue.priority - b.selection.issue.priority;
    if (prioDiff !== 0) {
      return prioDiff;
    }
  }
  if (a.selection.kind === 'improve' && b.selection.kind === 'improve') {
    const catDiff = improveRank(a.selection.item.category) - improveRank(b.selection.item.category);
    if (catDiff !== 0) {
      return catDiff;
    }
  }
  return a.title.localeCompare(b.title);
}

/**
 * Prioritized flat triage list: pending roll-up outcomes, uncommitted
 * decisions, squad escalations and non-retryable failed runs, verify/build
 * gates, ready Fabrik issues, open improve items, and unsorted drop thoughts.
 */
export function buildTriageEntries(source: TriageSource): readonly TriageRow[] {
  const rows: TriageRow[] = [];
  for (const outcome of source.outcomes) {
    if (outcome.status === 'pending') {
      rows.push(outcomeRow(outcome));
    }
  }
  const dismissedDecisions = source.dismissedDecisionIds ?? new Set<string>();
  for (const entry of source.decisions ?? []) {
    if (entry.thought.archived_at !== '') {
      continue;
    }
    if (dismissedDecisions.has(entry.thought.id)) {
      continue;
    }
    if ((entry.decision?.selected_branch_id ?? '') !== '') {
      continue;
    }
    rows.push(decisionRow(entry));
  }
  for (const job of source.jobs) {
    if (isReviewJob(job)) {
      rows.push(queueRow(job));
    }
  }
  const dismissedAlerts = source.dismissedAlertKeys ?? new Set<string>();
  for (const alert of source.alerts ?? []) {
    if (dismissedAlerts.has(alert.key)) {
      continue;
    }
    rows.push(alertRow(alert));
  }
  const ready = source.issues
    .filter((issue) => source.readyIds.has(issue.id))
    .filter((issue) => !source.dismissedIssueIds.has(issue.id));
  for (const issue of ready) {
    rows.push(issueRow(issue));
  }
  for (const item of source.improveItems ?? []) {
    if (item.status === 'open') {
      rows.push(improveRow(item));
    }
  }
  for (const drop of source.drops) {
    if (drop.status === 'unsorted') {
      rows.push(dropRow(drop));
    }
  }
  return rows.toSorted(compareTriageRows);
}

/**
 * Resolve the working board: strict per-repo project via
 * ensureProjectBoardForRepo, never falling back to another repo's project.
 */
export async function resolveBoardContext(
  linkedBoardId: string | null,
  repoPath: string | null,
): Promise<BoardContext | null> {
  const resolved = await ensureProjectBoardForRepo(repoPath, linkedBoardId);
  if (resolved === null) {
    return null;
  }
  return { boardId: resolved.boardId, projectId: resolved.projectId };
}
