import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasEdge, CanvasThought } from '../../../types/canvas';
import { parseScopeIds } from '../chats-types';
import type { BuildFlowActionName } from './build-flow-actions';

export type BuildStage = 'shape' | 'plan' | 'approve' | 'build' | 'verify' | 'ship' | 'done';

export const BUILD_STAGE_ORDER: readonly BuildStage[] = [
  'shape',
  'plan',
  'approve',
  'build',
  'verify',
  'ship',
];

export const BUILD_STAGE_LABEL: Readonly<Record<BuildStage, string>> = {
  shape: 'Shape',
  plan: 'Plan',
  approve: 'Approve',
  build: 'Build',
  verify: 'Verify',
  ship: 'Ship',
  done: 'Done',
};

export type BuildNextActionId =
  | 'draft_plan'
  | 'split_tasks'
  | 'accept_plan'
  | 'build_subtree'
  | 'open_tracker'
  | 'retry_run'
  | 'verify'
  | 'archive_tree'
  | 'none';

// Maps every concrete next-action id to the flow action that performs it.
export const NEXT_ACTION_TO_FLOW: Readonly<
  Record<Exclude<BuildNextActionId, 'none'>, BuildFlowActionName>
> = {
  draft_plan: 'draft_plan',
  split_tasks: 'split_tasks',
  accept_plan: 'accept_plan',
  build_subtree: 'build_subtree',
  open_tracker: 'open_tracker',
  retry_run: 'retry_run',
  verify: 'verify',
  archive_tree: 'archive_tree',
};

export interface BuildNextAction {
  readonly id: BuildNextActionId;
  readonly label: string;
}

export interface ThreadBuildInput {
  readonly rootId: string | null;
  readonly thoughts: readonly CanvasThought[];
  readonly edges: readonly CanvasEdge[];
  readonly jobs: readonly CanvasQueueJob[];
  readonly pendingPatchCount: number;
}

export interface ThreadBuildState {
  readonly stage: BuildStage;
  readonly next: BuildNextAction;
  readonly rootId: string | null;
  // Root first, BFS order, archived EXCLUDED unless it is the root.
  readonly subtree: readonly CanvasThought[];
  // Buildable (task|todo-draft), non-archived, excluding root.
  readonly taskCount: number;
  // threadJobs(...) result.
  readonly jobs: readonly CanvasQueueJob[];
  readonly latestRunId: string | null;
  // Jobs with status queued|running.
  readonly activeCount: number;
  // Jobs in the latest run with status failed|cancelled (all thread jobs when there is no run id).
  readonly failedCount: number;
}

const BUILDABLE_KINDS = new Set<string>(['task', 'todo-draft']);
const ACTIVE_STATUSES = new Set<string>(['queued', 'running']);
const FAILED_STATUSES = new Set<string>(['failed', 'cancelled']);

function isArchived(thought: CanvasThought): boolean {
  return (thought.archived_at ?? '') !== '';
}

function runIdOf(job: CanvasQueueJob): string {
  return job.run_id ?? '';
}

export function resolveThreadRootId(scopeJson: string | null | undefined): string | null {
  return parseScopeIds(scopeJson)[0] ?? null;
}

/**
 * Walks a plan from `rootId` for building and stage tracking. Same rules as Go
 * canvasstore.CollectPlanSubtreeIDs: leads_to, branch_of and blocks edges forward
 * (from -> to). An implements edge is followed forward only when its from node is
 * NOT a task or todo-draft: a task's implements always points up to its parent, so
 * from a task it is never followed (that would pull in the parent's other children).
 * Legacy task|todo-draft --implements--> parent edges are followed in reverse
 * (parent -> child). relates, rollup and context edges are skipped. Returns unique
 * thought IDs in BFS order starting with `rootId`. Cycle-safe.
 */
export function collectPlanSubtreeIds(
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  rootId: string,
): readonly string[] {
  const start = rootId.trim();
  if (start === '') {
    return [];
  }
  const kindById = new Map<string, string>();
  for (const thought of thoughts) {
    kindById.set(thought.id, thought.kind.trim().toLowerCase());
  }
  const adj = new Map<string, string[]>();
  const link = (from: string, to: string): void => {
    const list = adj.get(from);
    if (list !== undefined) {
      list.push(to);
    } else {
      adj.set(from, [to]);
    }
  };
  for (const edge of edges) {
    if (edge.kind === 'leads_to' || edge.kind === 'branch_of' || edge.kind === 'blocks') {
      link(edge.from_id, edge.to_id);
    } else if (edge.kind === 'implements') {
      const fromKind = kindById.get(edge.from_id);
      if (fromKind === 'task' || fromKind === 'todo-draft') {
        link(edge.to_id, edge.from_id);
      } else {
        link(edge.from_id, edge.to_id);
      }
    }
  }
  const visited = new Set<string>([start]);
  const order = [start];
  for (let head = 0; head < order.length; head++) {
    const cur = order[head];
    if (cur === undefined) continue;
    for (const next of adj.get(cur) ?? []) {
      if (next === '' || visited.has(next)) {
        continue;
      }
      visited.add(next);
      order.push(next);
    }
  }
  return order;
}

export function collectThreadSubtree(
  rootId: string | null,
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
): readonly CanvasThought[] {
  if (rootId === null) {
    return [];
  }
  const byId = new Map<string, CanvasThought>();
  for (const thought of thoughts) {
    byId.set(thought.id, thought);
  }
  if (!byId.has(rootId)) {
    return [];
  }
  const out: CanvasThought[] = [];
  for (const id of collectPlanSubtreeIds(thoughts, edges, rootId)) {
    const thought = byId.get(id);
    if (thought === undefined) {
      continue;
    }
    if (id !== rootId && isArchived(thought)) {
      continue;
    }
    out.push(thought);
  }
  return out;
}

export function threadJobs(
  jobs: readonly CanvasQueueJob[],
  subtreeIds: ReadonlySet<string>,
): readonly CanvasQueueJob[] {
  const runIds = new Set<string>();
  for (const job of jobs) {
    if (typeof job.thought_id === 'string' && subtreeIds.has(job.thought_id)) {
      const runId = runIdOf(job);
      if (runId !== '') {
        runIds.add(runId);
      }
    }
  }
  return jobs.filter((job) => {
    if (typeof job.thought_id === 'string' && subtreeIds.has(job.thought_id)) {
      return true;
    }
    const runId = runIdOf(job);
    return runId !== '' && runIds.has(runId);
  });
}

export function latestRunId(jobs: readonly CanvasQueueJob[]): string | null {
  let best: string | null = null;
  let bestCreatedAt = '';
  for (const job of jobs) {
    const runId = runIdOf(job);
    if (runId === '') {
      continue;
    }
    if (best === null || job.created_at > bestCreatedAt) {
      best = runId;
      bestCreatedAt = job.created_at;
    }
  }
  return best;
}

/**
 * True when the newest verify job (by created_at, across all thread jobs, run id or not)
 * is done and is not older than the newest build job.
 */
function isVerifiedAfterBuild(jobs: readonly CanvasQueueJob[]): boolean {
  let newestVerify: CanvasQueueJob | undefined;
  let newestBuildAt: string | undefined;
  for (const job of jobs) {
    if (job.kind === 'verify') {
      if (newestVerify === undefined || job.created_at > newestVerify.created_at) {
        newestVerify = job;
      }
    } else if (job.kind === 'build') {
      if (newestBuildAt === undefined || job.created_at > newestBuildAt) {
        newestBuildAt = job.created_at;
      }
    }
  }
  if (newestVerify === undefined || newestVerify.status !== 'done') {
    return false;
  }
  return newestBuildAt === undefined || newestVerify.created_at >= newestBuildAt;
}

export function deriveThreadBuildState(input: ThreadBuildInput): ThreadBuildState {
  const rootThought =
    input.rootId === null ? undefined : input.thoughts.find((t) => t.id === input.rootId);
  const subtree = collectThreadSubtree(input.rootId, input.thoughts, input.edges);
  const jobs = threadJobs(input.jobs, new Set(subtree.map((t) => t.id)));
  const latest = latestRunId(jobs);
  const latestJobs = latest === null ? [] : jobs.filter((job) => runIdOf(job) === latest);
  const failureScope = latest === null ? jobs : latestJobs;
  const activeCount = jobs.filter((job) => ACTIVE_STATUSES.has(job.status)).length;
  const failedCount = failureScope.filter((job) => FAILED_STATUSES.has(job.status)).length;
  const childTaskCount = subtree.filter(
    (t) => t.id !== input.rootId && BUILDABLE_KINDS.has(t.kind) && !isArchived(t),
  ).length;
  // A standalone task card roots its own build: with no child tasks it is the unit of work.
  const rootIsBuildable =
    rootThought !== undefined && BUILDABLE_KINDS.has(rootThought.kind) && !isArchived(rootThought);
  const taskCount = rootIsBuildable && childTaskCount === 0 ? 1 : childTaskCount;

  const base = {
    rootId: input.rootId,
    subtree,
    taskCount,
    jobs,
    latestRunId: latest,
    activeCount,
    failedCount,
  };

  if (input.pendingPatchCount > 0) {
    return { ...base, stage: 'approve', next: { id: 'accept_plan', label: 'Accept plan' } };
  }
  if (rootThought === undefined) {
    return { ...base, stage: 'shape', next: { id: 'draft_plan', label: 'Draft plan' } };
  }
  if (isArchived(rootThought)) {
    return { ...base, stage: 'done', next: { id: 'none', label: '' } };
  }
  if (activeCount > 0) {
    return { ...base, stage: 'build', next: { id: 'open_tracker', label: 'Watch builds' } };
  }
  if (taskCount === 0 && jobs.length === 0) {
    return { ...base, stage: 'plan', next: { id: 'split_tasks', label: 'Split into tasks' } };
  }
  if (jobs.length === 0) {
    return { ...base, stage: 'build', next: { id: 'build_subtree', label: 'Build it' } };
  }
  if (failedCount > 0) {
    return { ...base, stage: 'verify', next: { id: 'retry_run', label: 'Retry failed' } };
  }
  if (isVerifiedAfterBuild(jobs)) {
    return { ...base, stage: 'ship', next: { id: 'archive_tree', label: 'Ship & archive' } };
  }
  return { ...base, stage: 'verify', next: { id: 'verify', label: 'Verify' } };
}
