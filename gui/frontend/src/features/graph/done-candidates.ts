import { z } from 'zod';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';
import type { ThoughtBuildSummary } from './graph-build-links';
import { collectSubtreeIds, recommendedPostBuildState } from './graph-tree-ops';

export type DoneReason = 'issue_done' | 'subtree_done' | 'build_done';

export interface DoneCandidate {
  readonly thoughtId: string;
  readonly title: string;
  readonly kind: string;
  readonly reason: DoneReason;
  readonly label: string;
  readonly subtreeCount: number;
  readonly openIssueCount: number;
  readonly fingerprint: string;
}

export interface DoneCandidateResult {
  readonly byId: ReadonlyMap<string, DoneCandidate>;
  readonly topLevel: readonly DoneCandidate[];
}

export type DismissedDoneMap = Readonly<Record<string, string>>;

const NON_TREE_EDGE_KINDS = new Set<string>(['rollup', 'context']);
const TERMINAL_ISSUE_STATUSES = new Set<string>(['done', 'closed', 'verified', 'cancelled']);

function isTerminalIssue(status: string): boolean {
  return TERMINAL_ISSUE_STATUSES.has(status.trim().toLowerCase());
}

function hasBusyOrFailedJob(summary: ThoughtBuildSummary | undefined): boolean {
  if (summary === undefined) {
    return false;
  }
  return summary.runningCount > 0 || summary.queuedCount > 0 || summary.failedCount > 0;
}

interface RawDone {
  readonly reason: DoneReason;
  readonly label: string;
  readonly doneChildren: number;
  readonly totalChildren: number;
}

function resolveDirectDone(
  summary: ThoughtBuildSummary | undefined,
  doneChildren: number,
  totalChildren: number,
): RawDone | null {
  if (hasBusyOrFailedJob(summary)) {
    return null;
  }
  const issueStatus = (summary?.issueStatus ?? '').trim().toLowerCase();
  if (isTerminalIssue(issueStatus)) {
    const label = issueStatus === 'cancelled' ? 'Issue cancelled' : 'Issue done';
    return { reason: 'issue_done', label, doneChildren, totalChildren };
  }
  if (totalChildren > 0 && doneChildren === totalChildren) {
    return {
      reason: 'subtree_done',
      label: `${String(doneChildren)}/${String(totalChildren)} subtasks done`,
      doneChildren,
      totalChildren,
    };
  }
  if (summary !== undefined && recommendedPostBuildState(summary.jobs) === 'done') {
    const label = summary.latestJob?.kind === 'verify' ? 'Verify passed' : 'Build passed';
    return { reason: 'build_done', label, doneChildren, totalChildren };
  }
  return null;
}

/**
 * Computes which active canvas nodes look ready to close & archive based on:
 * 1) linked Fabrik issue status (done/cancelled),
 * 2) all structural children being done or archived,
 * 3) latest build/verify job passing with no running/queued/failed jobs.
 */
export function computeDoneCandidates(
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  summaries: ReadonlyMap<string, ThoughtBuildSummary>,
  dismissedMap: DismissedDoneMap = {},
): DoneCandidateResult {
  const byThoughtId = new Map<string, CanvasThought>();
  for (const t of thoughts) {
    byThoughtId.set(t.id, t);
  }

  const childrenByParent = new Map<string, string[]>();
  const parentsByChild = new Map<string, string[]>();
  for (const edge of edges) {
    if (NON_TREE_EDGE_KINDS.has(edge.kind)) {
      continue;
    }
    if (!byThoughtId.has(edge.from_id) || !byThoughtId.has(edge.to_id)) {
      continue;
    }
    if (edge.from_id === edge.to_id) {
      continue;
    }
    const kids = childrenByParent.get(edge.from_id) ?? [];
    if (!kids.includes(edge.to_id)) {
      kids.push(edge.to_id);
      childrenByParent.set(edge.from_id, kids);
    }
    const parents = parentsByChild.get(edge.to_id) ?? [];
    if (!parents.includes(edge.from_id)) {
      parents.push(edge.from_id);
      parentsByChild.set(edge.to_id, parents);
    }
  }

  const rawMemo = new Map<string, RawDone | null>();
  const visiting = new Set<string>();

  const evalRaw = (id: string): RawDone | null => {
    const cached = rawMemo.get(id);
    if (cached !== undefined) {
      return cached;
    }
    if (visiting.has(id)) {
      return null;
    }
    const thought = byThoughtId.get(id);
    if (thought === undefined || (thought.archived_at ?? '') !== '') {
      rawMemo.set(id, null);
      return null;
    }

    visiting.add(id);
    const kids = childrenByParent.get(id) ?? [];
    let doneChildren = 0;
    for (const kidId of kids) {
      const kid = byThoughtId.get(kidId);
      if (kid === undefined) {
        continue;
      }
      if ((kid.archived_at ?? '') !== '' || evalRaw(kidId) !== null) {
        doneChildren += 1;
      }
    }
    visiting.delete(id);

    const resolved = resolveDirectDone(summaries.get(id), doneChildren, kids.length);
    rawMemo.set(id, resolved);
    return resolved;
  };

  const byId = new Map<string, DoneCandidate>();
  for (const t of thoughts) {
    if ((t.archived_at ?? '') !== '') {
      continue;
    }
    const raw = evalRaw(t.id);
    if (raw === null) {
      continue;
    }
    const summary = summaries.get(t.id);
    const fingerprint = `${t.updated_at}|${summary?.issueStatus ?? ''}|${String(summary?.doneCount ?? 0)}|${String(raw.doneChildren)}/${String(raw.totalChildren)}`;
    if (dismissedMap[t.id] === fingerprint) {
      continue;
    }

    const subtreeIds = collectSubtreeIds(edges, t.id);
    let activeDescendants = 0;
    let openIssueCount = 0;
    for (const sid of subtreeIds) {
      const node = byThoughtId.get(sid);
      if (node === undefined || (node.archived_at ?? '') !== '') {
        continue;
      }
      if (sid !== t.id) {
        activeDescendants += 1;
      }
      const iid = (node.issue_id ?? '').trim();
      if (iid !== '') {
        const st = summaries.get(sid)?.issueStatus ?? '';
        if (!isTerminalIssue(st)) {
          openIssueCount += 1;
        }
      }
    }

    byId.set(t.id, {
      thoughtId: t.id,
      title: t.title !== '' ? t.title : t.id,
      kind: t.kind,
      reason: raw.reason,
      label: raw.label,
      subtreeCount: activeDescendants,
      openIssueCount,
      fingerprint,
    });
  }

  const topLevel: DoneCandidate[] = [];
  for (const cand of byId.values()) {
    const parents = parentsByChild.get(cand.thoughtId) ?? [];
    const hasDoneParent = parents.some((pid) => byId.has(pid));
    if (!hasDoneParent) {
      topLevel.push(cand);
    }
  }

  return { byId, topLevel };
}

const DismissedMapSchema = z.record(z.string(), z.string());

function dismissedConfig(boardId: string): PersistenceConfig<'ready', DismissedDoneMap> {
  return {
    storageKey: `fabrik:canvas-done-dismissed:${boardId}`,
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: DismissedMapSchema,
  };
}

export function loadDismissedDone(boardId: string): DismissedDoneMap {
  if (boardId.trim() === '') {
    return {};
  }
  return loadZodPersistedOrLegacy<DismissedDoneMap>({
    config: dismissedConfig(boardId),
    fallback: () => ({}),
    parseLegacy: () => null,
  });
}

export function saveDismissedDone(boardId: string, map: DismissedDoneMap): void {
  if (boardId.trim() === '') {
    return;
  }
  saveZodPersisted(dismissedConfig(boardId), map);
}
