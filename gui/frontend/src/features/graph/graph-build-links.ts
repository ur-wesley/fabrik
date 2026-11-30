/**
 * Pure aggregation helpers mapping launched CanvasQueueJobs and Fabrik Issues
 * onto Canvas thoughts (both directly linked `build` cards and parent cards).
 */

import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import type { Issue } from '../../types/issue';

export interface ThoughtBuildSummary {
  readonly latestJob: CanvasQueueJob | null;
  readonly jobs: readonly CanvasQueueJob[];
  readonly totalJobs: number;
  readonly queuedCount: number;
  readonly runningCount: number;
  readonly doneCount: number;
  readonly failedCount: number;
  readonly totalTokens: number;
  readonly issueStatus: string;
  readonly issueTitle: string;
}

export type LiveTokenMap = Readonly<Record<string, { readonly in: number; readonly out: number }>>;
export type LivePhaseMap = Readonly<Record<string, string>>;

export type EdgeActivityState = 'idle' | 'running' | 'queued' | 'failed' | 'chat';

export interface NodeActivityState {
  readonly running: boolean;
  readonly queued: boolean;
  readonly failed: boolean;
  readonly chatStreaming: boolean;
  readonly livePhase: string;
}

export interface SubtreeBuildProgress {
  readonly total: number;
  readonly done: number;
  readonly running: number;
  readonly queued: number;
  readonly failed: number;
}

export {
  buildEdgeActivityMap,
  buildNodeActivityMap,
  buildSubtreeProgressMap,
  classifyEdgeActivity,
  type BuildNodeActivityOptions,
} from './graph-activity-links';

export const EMPTY_JOBS: readonly CanvasQueueJob[] = [];
export const STRUCTURAL_ACTIVE_EDGE_KINDS = new Set<string>([
  'leads_to',
  'implements',
  'branch_of',
  'blocks',
]);

function jobStatusRank(status: string): number {
  if (status === 'running') {
    return 3;
  }
  if (status === 'queued') {
    return 2;
  }
  return 1;
}

export function compareJobsNewestFirst(a: CanvasQueueJob, b: CanvasQueueJob): number {
  const rDiff = jobStatusRank(b.status) - jobStatusRank(a.status);
  if (rDiff !== 0) {
    return rDiff;
  }
  const timeA = b.updated_at || b.created_at || '';
  const timeB = a.updated_at || a.created_at || '';
  if (timeA !== timeB) {
    return timeA.localeCompare(timeB);
  }
  return b.position - a.position;
}

export function jobTokenTotal(job: CanvasQueueJob, liveTokens?: LiveTokenMap): number {
  const live = liveTokens?.[job.id];
  const tokIn = Math.max(job.tokens_in, live?.in ?? 0);
  const tokOut = Math.max(job.tokens_out, live?.out ?? 0);
  return tokIn + tokOut;
}

export interface BuildThoughtSummariesContext {
  readonly issuesById: ReadonlyMap<string, Issue>;
  readonly liveTokens?: LiveTokenMap;
}

/**
 * Computes per-thought build summaries across all board thoughts.
 * Matches:
 *  1) jobs with `job.thought_id === thought.id`,
 *  2) jobs whose `job.issue_id === thought.issue_id`,
 *  3) jobs on directly connected child `build` nodes (`from --leads_to|implements--> buildNode`).
 */
export function buildThoughtSummaries(
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  jobs: readonly CanvasQueueJob[],
  context: BuildThoughtSummariesContext,
): ReadonlyMap<string, ThoughtBuildSummary> {
  const { issuesById, liveTokens } = context;
  const thoughtById = new Map<string, CanvasThought>(thoughts.map((t) => [t.id, t] as const));
  const jobsByThought = new Map<string, CanvasQueueJob[]>();
  const jobsByIssue = new Map<string, CanvasQueueJob[]>();

  for (const job of jobs) {
    const tid = (job.thought_id ?? '').trim();
    if (tid !== '') {
      const list = jobsByThought.get(tid) ?? [];
      list.push(job);
      jobsByThought.set(tid, list);
    }
    const iid = (job.issue_id ?? '').trim();
    if (iid !== '') {
      const list = jobsByIssue.get(iid) ?? [];
      list.push(job);
      jobsByIssue.set(iid, list);
    }
  }

  const childBuildTargets = new Map<string, string[]>();
  const buildParentSources = new Map<string, string[]>();
  for (const edge of edges) {
    if (edge.kind !== 'leads_to' && edge.kind !== 'implements') {
      continue;
    }
    const target = thoughtById.get(edge.to_id);
    if (target !== undefined && target.kind.toLowerCase() === 'build') {
      const childList = childBuildTargets.get(edge.from_id) ?? [];
      childList.push(target.id);
      childBuildTargets.set(edge.from_id, childList);

      const parentList = buildParentSources.get(target.id) ?? [];
      parentList.push(edge.from_id);
      buildParentSources.set(target.id, parentList);
    }
  }

  const result = new Map<string, ThoughtBuildSummary>();
  for (const th of thoughts) {
    const seenIds = new Set<string>();
    const combined: CanvasQueueJob[] = [];
    const addJob = (job: CanvasQueueJob): void => {
      if (seenIds.has(job.id)) {
        return;
      }
      seenIds.add(job.id);
      combined.push(job);
    };

    for (const j of jobsByThought.get(th.id) ?? EMPTY_JOBS) {
      addJob(j);
    }
    const iid = (th.issue_id ?? '').trim();
    if (iid !== '') {
      for (const j of jobsByIssue.get(iid) ?? EMPTY_JOBS) {
        addJob(j);
      }
    }
    if (th.kind.toLowerCase() !== 'build') {
      for (const buildId of childBuildTargets.get(th.id) ?? []) {
        for (const j of jobsByThought.get(buildId) ?? EMPTY_JOBS) {
          addJob(j);
        }
      }
    } else {
      for (const parentId of buildParentSources.get(th.id) ?? []) {
        for (const j of jobsByThought.get(parentId) ?? EMPTY_JOBS) {
          addJob(j);
        }
      }
    }

    combined.sort(compareJobsNewestFirst);

    let queuedCount = 0;
    let runningCount = 0;
    let doneCount = 0;
    let failedCount = 0;
    let totalTokens = 0;
    for (const j of combined) {
      if (j.status === 'running') {
        runningCount += 1;
      } else if (j.status === 'queued') {
        queuedCount += 1;
      } else if (j.status === 'done') {
        doneCount += 1;
      } else if (j.status === 'failed' || j.status === 'cancelled' || j.status === 'error') {
        failedCount += 1;
      }
      totalTokens += jobTokenTotal(j, liveTokens);
    }

    const linkedIssue = iid !== '' ? issuesById.get(iid) : undefined;
    result.set(th.id, {
      latestJob: combined[0] ?? null,
      jobs: combined,
      totalJobs: combined.length,
      queuedCount,
      runningCount,
      doneCount,
      failedCount,
      totalTokens,
      issueStatus: linkedIssue?.status ?? '',
      issueTitle: linkedIssue?.title ?? '',
    });
  }

  return result;
}
