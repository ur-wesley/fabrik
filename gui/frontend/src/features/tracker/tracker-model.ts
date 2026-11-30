/**
 * Pure Tracker domain helpers: canonical lane classification, DAG dependency
 * resolution, run-batch grouping, status filtering, and dependency-safe reordering.
 */

import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { isSequential } from '../../types/queue';

export type TrackerStatusFilter = 'all' | 'active' | 'issues' | 'done';

export interface JobDependencyState {
  readonly blockers: readonly CanvasQueueJob[];
  readonly missingBlockerIds: readonly string[];
  readonly waitingOn: readonly CanvasQueueJob[];
  readonly blockedBy: CanvasQueueJob | null;
  readonly isBlockedFailure: boolean;
}

export interface TrackerRunGroup {
  readonly runId: string;
  readonly jobs: readonly CanvasQueueJob[];
  readonly doneCount: number;
  readonly failedCount: number;
  readonly cancelledCount: number;
  readonly runningCount: number;
  readonly queuedCount: number;
  readonly superseded: boolean;
  readonly hasRetryable: boolean;
  readonly status: 'running' | 'failed' | 'queued' | 'cancelled' | 'done';
  readonly createdAt: string;
}

export type ReorderValidationResult =
  | { readonly ok: true; readonly orderedIds: readonly string[] }
  | { readonly ok: false; readonly reason: string };

export function isSequentialQueueJob(job: Pick<CanvasQueueJob, 'kind' | 'lane'>): boolean {
  return isSequential(job);
}

export function getJobDependencies(
  job: Pick<CanvasQueueJob, 'depends_on_job_id' | 'depends_on_job_ids'>,
): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const add = (raw: string | null | undefined): void => {
    const clean = (raw ?? '').trim();
    if (clean !== '' && !seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  };
  for (const id of job.depends_on_job_ids ?? []) {
    add(id);
  }
  add(job.depends_on_job_id);
  return out;
}

export function resolveJobDependencyState(
  job: CanvasQueueJob,
  jobsById: ReadonlyMap<string, CanvasQueueJob>,
): JobDependencyState {
  const depIds = getJobDependencies(job);
  const blockers: CanvasQueueJob[] = [];
  const missingBlockerIds: string[] = [];
  const waitingOn: CanvasQueueJob[] = [];

  for (const depId of depIds) {
    const parent = jobsById.get(depId);
    if (parent === undefined) {
      missingBlockerIds.push(depId);
      continue;
    }
    blockers.push(parent);
    if (parent.status !== 'done') {
      waitingOn.push(parent);
    }
  }

  const blockedById = (job.blocked_by_job_id ?? '').trim();
  const blockedBy = blockedById !== '' ? (jobsById.get(blockedById) ?? null) : null;
  const isBlockedFailure =
    blockedById !== '' || job.error_text.trim().toLowerCase().startsWith('blocked:');

  return {
    blockers,
    missingBlockerIds,
    waitingOn,
    blockedBy,
    isBlockedFailure,
  };
}

export function getJobDependents(
  jobId: string,
  jobs: readonly CanvasQueueJob[],
): readonly CanvasQueueJob[] {
  const cleanId = jobId.trim();
  if (cleanId === '') {
    return [];
  }
  return jobs.filter((candidate) =>
    getJobDependencies(candidate).some((depId) => depId === cleanId),
  );
}

export function getBlockedDownstreamJobs(
  jobId: string,
  jobs: readonly CanvasQueueJob[],
): readonly CanvasQueueJob[] {
  const cleanId = jobId.trim();
  if (cleanId === '') {
    return [];
  }
  const root = jobs.find((j) => j.id === cleanId);
  const rootRunId = (root?.run_id ?? '').trim();
  const scope = rootRunId !== '' ? jobs.filter((j) => (j.run_id ?? '').trim() === rootRunId) : jobs;
  const seen = new Set<string>([cleanId]);
  const queue = [cleanId];
  const out: CanvasQueueJob[] = [];
  for (let head = 0; head < queue.length; head++) {
    const curId = queue[head];
    if (curId === undefined) {
      continue;
    }
    for (const cand of scope) {
      if (seen.has(cand.id)) {
        continue;
      }
      if (cand.status !== 'failed' && cand.status !== 'cancelled') {
        continue;
      }
      const blockedBy = (cand.blocked_by_job_id ?? '').trim();
      const linked =
        blockedBy === curId || getJobDependencies(cand).some((depId) => depId === curId);
      if (linked) {
        seen.add(cand.id);
        queue.push(cand.id);
        out.push(cand);
      }
    }
  }
  return out;
}

function jobIdentityKey(
  job: Pick<CanvasQueueJob, 'thought_id' | 'issue_id' | 'kind' | 'title'>,
): string {
  const tid = (job.thought_id ?? '').trim();
  if (tid !== '') {
    return `t:${tid}:${job.kind}`;
  }
  const iid = (job.issue_id ?? '').trim();
  if (iid !== '') {
    return `i:${iid}:${job.kind}`;
  }
  return `n:${job.title.trim()}:${job.kind}`;
}

export function isJobSuperseded(job: CanvasQueueJob, allJobs: readonly CanvasQueueJob[]): boolean {
  if (job.status !== 'failed' && job.status !== 'cancelled') {
    return false;
  }
  const key = jobIdentityKey(job);
  return allJobs.some((other) => {
    if (other.id === job.id) {
      return false;
    }
    if (other.status !== 'queued' && other.status !== 'running' && other.status !== 'done') {
      return false;
    }
    if (jobIdentityKey(other) !== key) {
      return false;
    }
    if (other.created_at !== job.created_at) {
      return other.created_at > job.created_at;
    }
    return other.position > job.position;
  });
}

export function matchesStatusFilter(
  job: Pick<CanvasQueueJob, 'status'>,
  filter: TrackerStatusFilter,
): boolean {
  switch (filter) {
    case 'active':
      return job.status === 'running' || job.status === 'queued';
    case 'issues':
      return job.status === 'failed' || job.status === 'cancelled';
    case 'done':
      return job.status === 'done';
    default:
      return true;
  }
}

export function compareRunBatchJobs(a: CanvasQueueJob, b: CanvasQueueJob): number {
  const waveDiff = (a.wave ?? 0) - (b.wave ?? 0);
  if (waveDiff !== 0) {
    return waveDiff;
  }
  const stepDiff = (a.step_index ?? 0) - (b.step_index ?? 0);
  if (stepDiff !== 0) {
    return stepDiff;
  }
  if (a.position !== b.position) {
    return a.position - b.position;
  }
  if (a.created_at !== b.created_at) {
    return a.created_at.localeCompare(b.created_at);
  }
  return a.id.localeCompare(b.id);
}

export function compareStandaloneJobs(a: CanvasQueueJob, b: CanvasQueueJob): number {
  if (a.position !== b.position) {
    return a.position - b.position;
  }
  if (a.created_at !== b.created_at) {
    return a.created_at.localeCompare(b.created_at);
  }
  return a.id.localeCompare(b.id);
}

function resolveRunGroupStatus(
  runningCount: number,
  queuedCount: number,
  failedCount: number,
  cancelledCount: number,
): TrackerRunGroup['status'] {
  if (runningCount > 0) {
    return 'running';
  }
  if (queuedCount > 0) {
    return 'queued';
  }
  if (failedCount > 0) {
    return 'failed';
  }
  if (cancelledCount > 0) {
    return 'cancelled';
  }
  return 'done';
}

export function groupSequentialRuns(
  jobs: readonly CanvasQueueJob[],
  filter: TrackerStatusFilter = 'all',
): {
  readonly runs: readonly TrackerRunGroup[];
  readonly standalone: readonly CanvasQueueJob[];
} {
  const seq = jobs.filter((job) => isSequentialQueueJob(job));
  const byRun = new Map<string, CanvasQueueJob[]>();
  const standaloneRaw: CanvasQueueJob[] = [];

  for (const job of seq) {
    const rid = (job.run_id ?? '').trim();
    if (rid === '') {
      standaloneRaw.push(job);
      continue;
    }
    const list = byRun.get(rid) ?? [];
    list.push(job);
    byRun.set(rid, list);
  }

  const runs: TrackerRunGroup[] = [];
  for (const [runId, rawList] of byRun.entries()) {
    const sorted = rawList.toSorted(compareRunBatchJobs);
    let doneCount = 0;
    let failedCount = 0;
    let cancelledCount = 0;
    let runningCount = 0;
    let queuedCount = 0;
    let createdAt = sorted[0]?.created_at ?? '';

    for (const j of sorted) {
      if (j.created_at !== '' && (createdAt === '' || j.created_at < createdAt)) {
        createdAt = j.created_at;
      }
      if (j.status === 'done') {
        doneCount += 1;
      } else if (j.status === 'failed') {
        failedCount += 1;
      } else if (j.status === 'cancelled') {
        cancelledCount += 1;
      } else if (j.status === 'running') {
        runningCount += 1;
      } else {
        queuedCount += 1;
      }
    }

    const filteredJobs = sorted.filter((j) => matchesStatusFilter(j, filter));
    if (filteredJobs.length === 0) {
      continue;
    }

    const status = resolveRunGroupStatus(runningCount, queuedCount, failedCount, cancelledCount);
    const failedOrCancelled = sorted.filter(
      (j) => j.status === 'failed' || j.status === 'cancelled',
    );
    const superseded =
      failedOrCancelled.length > 0 && failedOrCancelled.every((j) => isJobSuperseded(j, seq));

    runs.push({
      runId,
      jobs: filteredJobs,
      doneCount,
      failedCount,
      cancelledCount,
      runningCount,
      queuedCount,
      superseded,
      hasRetryable: (failedCount > 0 || cancelledCount > 0) && !superseded,
      status,
      createdAt,
    });
  }

  const statusRank = (status: TrackerRunGroup['status']): number => {
    if (status === 'running') {
      return 0;
    }
    if (status === 'queued') {
      return 1;
    }
    if (status === 'failed' || status === 'cancelled') {
      return 2;
    }
    return 3;
  };
  runs.sort((a, b) => {
    const rDiff = statusRank(a.status) - statusRank(b.status);
    if (rDiff !== 0) {
      return rDiff;
    }
    return b.createdAt.localeCompare(a.createdAt);
  });

  const standalone = standaloneRaw
    .toSorted(compareStandaloneJobs)
    .filter((j) => matchesStatusFilter(j, filter));

  return { runs, standalone };
}

export function buildReorderPayload(
  sourceId: string,
  targetQueuedIndex: number,
  queuedJobs: readonly CanvasQueueJob[],
  jobsById: ReadonlyMap<string, CanvasQueueJob>,
): ReorderValidationResult {
  const sourceIndex = queuedJobs.findIndex((j) => j.id === sourceId);
  if (sourceIndex < 0) {
    return { ok: false, reason: 'Only queued jobs can be reordered' };
  }
  if (targetQueuedIndex < 0 || targetQueuedIndex >= queuedJobs.length) {
    return { ok: false, reason: 'Target position out of range' };
  }
  const sourceJob = queuedJobs[sourceIndex];
  if (sourceJob === undefined || sourceJob.status !== 'queued') {
    return { ok: false, reason: 'Only queued jobs can be reordered' };
  }

  const next = [...queuedJobs];
  next.splice(sourceIndex, 1);
  next.splice(targetQueuedIndex, 0, sourceJob);

  const queuedSet = new Set(next.map((j) => j.id));
  const rank = new Map<string, number>();
  next.forEach((j, idx) => {
    rank.set(j.id, idx);
  });

  for (const job of next) {
    const jobRank = rank.get(job.id) ?? 0;
    for (const depId of getJobDependencies(job)) {
      if (!queuedSet.has(depId)) {
        continue;
      }
      const depRank = rank.get(depId) ?? 0;
      if (jobRank <= depRank) {
        const depTitle = jobsById.get(depId)?.title || depId;
        return {
          ok: false,
          reason: `Cannot move "${job.title || job.id}" ahead of blocker "${depTitle}"`,
        };
      }
    }
  }

  return { ok: true, orderedIds: next.map((j) => j.id) };
}
