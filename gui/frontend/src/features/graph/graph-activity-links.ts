import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import {
  compareJobsNewestFirst,
  EMPTY_JOBS,
  STRUCTURAL_ACTIVE_EDGE_KINDS,
  type EdgeActivityState,
  type LivePhaseMap,
  type NodeActivityState,
  type SubtreeBuildProgress,
  type ThoughtBuildSummary,
} from './graph-build-links';

export interface BuildNodeActivityOptions {
  readonly chatStreamingIds?: ReadonlySet<string>;
  readonly livePhases?: LivePhaseMap;
}

/**
 * Computes direct (non-subtree-aggregated) activity state per thought for
 * live canvas borders, phase labels, and directional edge animations.
 */
export function buildNodeActivityMap(
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  jobs: readonly CanvasQueueJob[],
  options: BuildNodeActivityOptions = {},
): ReadonlyMap<string, NodeActivityState> {
  const chatStreamingIds = options.chatStreamingIds ?? new Set<string>();
  const livePhases = options.livePhases;
  const thoughtById = new Map<string, CanvasThought>(thoughts.map((t) => [t.id, t] as const));
  const jobsByThought = new Map<string, CanvasQueueJob[]>();
  const jobsByIssue = new Map<string, CanvasQueueJob[]>();

  for (const job of jobs) {
    const tid = (job.thought_id ?? '').trim();
    if (tid !== '') {
      const list = jobsByThought.get(tid) ?? [];
      list.push(job);
      jobsByThought.set(tid, list);
    } else {
      const iid = (job.issue_id ?? '').trim();
      if (iid !== '') {
        const list = jobsByIssue.get(iid) ?? [];
        list.push(job);
        jobsByIssue.set(iid, list);
      }
    }
  }

  const childBuildTargets = new Map<string, string[]>();
  for (const edge of edges) {
    if (edge.kind !== 'leads_to' && edge.kind !== 'implements') {
      continue;
    }
    const target = thoughtById.get(edge.to_id);
    if (target !== undefined && target.kind.toLowerCase() === 'build') {
      const list = childBuildTargets.get(edge.from_id) ?? [];
      list.push(target.id);
      childBuildTargets.set(edge.from_id, list);
    }
  }

  const out = new Map<string, NodeActivityState>();
  for (const th of thoughts) {
    const seenIds = new Set<string>();
    const directJobs: CanvasQueueJob[] = [];
    const addJob = (job: CanvasQueueJob): void => {
      if (seenIds.has(job.id)) {
        return;
      }
      seenIds.add(job.id);
      directJobs.push(job);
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
    for (const buildId of childBuildTargets.get(th.id) ?? []) {
      for (const j of jobsByThought.get(buildId) ?? EMPTY_JOBS) {
        addJob(j);
      }
    }

    directJobs.sort(compareJobsNewestFirst);
    const runningJob = directJobs.find((j) => j.status === 'running');
    const running = runningJob !== undefined;
    const queued = directJobs.some((j) => j.status === 'queued');
    const latest = directJobs[0];
    const failed =
      !running &&
      !queued &&
      latest !== undefined &&
      (latest.status === 'failed' || latest.status === 'error' || latest.status === 'cancelled');

    out.set(th.id, {
      running,
      queued,
      failed,
      chatStreaming: chatStreamingIds.has(th.id),
      livePhase: runningJob !== undefined ? (livePhases?.[runningJob.id] ?? '') : '',
    });
  }

  return out;
}

/**
 * Classifies one canvas edge's live activity state (`running`, `queued`, `failed`,
 * `chat`, or `idle`) using direct endpoint activity so unrelated sibling edges stay calm.
 */
export function classifyEdgeActivity(
  edge: CanvasEdge,
  nodeActivity: ReadonlyMap<string, NodeActivityState>,
  thoughtsById?: ReadonlyMap<string, CanvasThought>,
): EdgeActivityState {
  if (edge.auto_linked || edge.kind === 'relates' || edge.kind === 'context') {
    return 'idle';
  }
  const from = nodeActivity.get(edge.from_id);
  const to = nodeActivity.get(edge.to_id);
  if (from === undefined && to === undefined) {
    return 'idle';
  }

  if (edge.kind === 'rollup') {
    if (from?.chatStreaming === true) {
      return 'chat';
    }
    return 'idle';
  }

  if (!STRUCTURAL_ACTIVE_EDGE_KINDS.has(edge.kind)) {
    return 'idle';
  }

  const targetKind = thoughtsById?.get(edge.to_id)?.kind.toLowerCase() ?? '';
  const toIsBuildTwin = targetKind === 'build';

  if (
    to?.running === true ||
    (edge.kind === 'blocks' && from?.running === true) ||
    (from?.running === true && (toIsBuildTwin || to?.queued === true))
  ) {
    return 'running';
  }

  if (to?.chatStreaming === true) {
    return 'chat';
  }

  if (to?.queued === true || (edge.kind === 'blocks' && from?.queued === true)) {
    return 'queued';
  }

  if (to?.failed === true || (edge.kind === 'blocks' && from?.failed === true)) {
    return 'failed';
  }

  return 'idle';
}

export function buildEdgeActivityMap(
  edges: readonly CanvasEdge[],
  nodeActivity: ReadonlyMap<string, NodeActivityState>,
  thoughtsById?: ReadonlyMap<string, CanvasThought>,
): ReadonlyMap<string, EdgeActivityState> {
  const out = new Map<string, EdgeActivityState>();
  for (const edge of edges) {
    const state = classifyEdgeActivity(edge, nodeActivity, thoughtsById);
    if (state !== 'idle') {
      out.set(edge.id, state);
    }
  }
  return out;
}

/**
 * Computes direct child task build progress for parent `root`/`feature`/`spec`
 * nodes so they display subtree progress in-place without spawned `build` cards.
 */
export function buildSubtreeProgressMap(
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  summaries: ReadonlyMap<string, ThoughtBuildSummary>,
): ReadonlyMap<string, SubtreeBuildProgress> {
  const thoughtById = new Map<string, CanvasThought>(thoughts.map((t) => [t.id, t] as const));
  const childrenByParent = new Map<string, Set<string>>();

  for (const edge of edges) {
    if (!STRUCTURAL_ACTIVE_EDGE_KINDS.has(edge.kind) || edge.kind === 'blocks') {
      continue;
    }
    const parent = thoughtById.get(edge.from_id);
    const child = thoughtById.get(edge.to_id);
    if (parent === undefined || child === undefined) {
      continue;
    }
    const pk = parent.kind.toLowerCase();
    const ck = child.kind.toLowerCase();
    if (
      (pk === 'root' || pk === 'feature' || pk === 'spec') &&
      (ck === 'task' || ck === 'todo-draft')
    ) {
      const set = childrenByParent.get(parent.id) ?? new Set<string>();
      set.add(child.id);
      childrenByParent.set(parent.id, set);
    }
  }

  const out = new Map<string, SubtreeBuildProgress>();
  for (const [parentId, childIds] of childrenByParent) {
    let total = 0;
    let done = 0;
    let running = 0;
    let queued = 0;
    let failed = 0;
    let hasAnyBuild = false;

    for (const cid of childIds) {
      const child = thoughtById.get(cid);
      if (child === undefined || (child.archived_at ?? '') !== '') {
        continue;
      }
      total += 1;
      const sum = summaries.get(cid);
      const issueStatus = (sum?.issueStatus ?? '').trim().toLowerCase();
      if (sum !== undefined && sum.totalJobs > 0) {
        hasAnyBuild = true;
      }
      if ((sum?.runningCount ?? 0) > 0) {
        running += 1;
      } else if ((sum?.queuedCount ?? 0) > 0) {
        queued += 1;
      } else if (
        issueStatus === 'done' ||
        issueStatus === 'closed' ||
        issueStatus === 'verified' ||
        (sum?.latestJob?.status === 'done' && (sum?.failedCount ?? 0) === 0) ||
        ((sum?.doneCount ?? 0) > 0 && sum?.latestJob?.status === 'done')
      ) {
        done += 1;
      } else if (
        sum?.latestJob?.status === 'failed' ||
        sum?.latestJob?.status === 'error' ||
        sum?.latestJob?.status === 'cancelled'
      ) {
        failed += 1;
      }
    }

    if (total > 0 && (hasAnyBuild || running > 0 || queued > 0 || done > 0 || failed > 0)) {
      out.set(parentId, { total, done, running, queued, failed });
    }
  }
  return out;
}
