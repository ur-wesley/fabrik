/**
 * Next triage inbox model: unified pending-item rows + board resolution.
 * Pure helpers, `readonly` everywhere, zero `any`.
 */

import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import type {
  CanvasDecision,
  CanvasDropItem,
  CanvasOutcome,
  CanvasQueueJob,
  CanvasThought,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { Issue } from '../../types/issue';

export type TriageKind = 'outcome' | 'decision' | 'queue' | 'issue' | 'drop';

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
  | { readonly kind: 'queue'; readonly job: CanvasQueueJob }
  | { readonly kind: 'issue'; readonly issue: Issue }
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
  readonly jobs: readonly CanvasQueueJob[];
  readonly issues: readonly Issue[];
  readonly readyIds: ReadonlySet<string>;
  readonly drops: readonly CanvasDropItem[];
  readonly dismissedIssueIds: ReadonlySet<string>;
  readonly dismissedDecisionIds?: ReadonlySet<string>;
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
  const active = job.status === 'queued' || job.status === 'running';
  return active && (job.kind === 'build' || job.kind === 'verify');
}

function rankOf(kind: TriageKind): number {
  switch (kind) {
    case 'outcome':
      return 0;
    case 'decision':
      return 1;
    case 'queue':
      return 2;
    case 'issue':
      return 3;
    case 'drop':
      return 4;
    default:
      return 5;
  }
}

/**
 * Prioritized flat triage list: pending roll-up outcomes, uncommitted
 * decisions, verify/build gates, ready Fabrik issues, unsorted drop thoughts.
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
  const ready = source.issues
    .filter((issue) => source.readyIds.has(issue.id))
    .filter((issue) => !source.dismissedIssueIds.has(issue.id))
    .toSorted((a, b) => a.priority - b.priority || a.title.localeCompare(b.title));
  for (const issue of ready) {
    rows.push(issueRow(issue));
  }
  for (const drop of source.drops) {
    if (drop.status === 'unsorted') {
      rows.push(dropRow(drop));
    }
  }
  return rows.toSorted((a, b) => rankOf(a.kind) - rankOf(b.kind) || a.title.localeCompare(b.title));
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
