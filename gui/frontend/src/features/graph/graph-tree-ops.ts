import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';

const NON_TREE_EDGE_KINDS = new Set<string>(['rollup', 'context']);

export type PostBuildState = 'none' | 'done' | 'failed';

/**
 * Walks outgoing structural edges (`from_id -> to_id`, excluding backward
 * `rollup` and `context` edges) starting at `rootId` and returns unique
 * thought IDs in BFS order, starting with `rootId`. Cycle-safe.
 */
export function collectSubtreeIds(edges: readonly CanvasEdge[], rootId: string): readonly string[] {
  const start = rootId.trim();
  if (start === '') {
    return [];
  }
  const adj = new Map<string, string[]>();
  for (const edge of edges) {
    if (NON_TREE_EDGE_KINDS.has(edge.kind)) {
      continue;
    }
    const list = adj.get(edge.from_id);
    if (list !== undefined) {
      list.push(edge.to_id);
    } else {
      adj.set(edge.from_id, [edge.to_id]);
    }
  }
  const visited = new Set<string>([start]);
  const order = [start];
  for (let head = 0; head < order.length; head++) {
    const cur = order[head];
    if (cur === undefined) continue;
    const children = adj.get(cur);
    if (children === undefined) {
      continue;
    }
    for (const next of children) {
      if (next === '' || visited.has(next)) {
        continue;
      }
      visited.add(next);
      order.push(next);
    }
  }
  return order;
}

/**
 * Computes which active descendant node IDs are hidden because an ancestor in
 * `collapsedRootIds` is folded, along with the number of hidden active
 * descendants under each collapsed root.
 */
export function computeHiddenByFold(
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  collapsedRootIds: ReadonlySet<string>,
): {
  readonly hiddenIds: ReadonlySet<string>;
  readonly foldedCountByRoot: ReadonlyMap<string, number>;
} {
  const activeIds = new Set<string>();
  for (const thought of thoughts) {
    if ((thought.archived_at ?? '') === '') {
      activeIds.add(thought.id);
    }
  }
  const hiddenIds = new Set<string>();
  const foldedCountByRoot = new Map<string, number>();

  for (const rootId of collapsedRootIds) {
    if (!activeIds.has(rootId)) {
      continue;
    }
    const subtree = collectSubtreeIds(edges, rootId);
    let hiddenCount = 0;
    for (let i = 1; i < subtree.length; i++) {
      const childId = subtree[i];
      if (childId === undefined || !activeIds.has(childId)) {
        continue;
      }
      hiddenIds.add(childId);
      hiddenCount += 1;
    }
    if (hiddenCount > 0) {
      foldedCountByRoot.set(rootId, hiddenCount);
    }
  }
  return { hiddenIds, foldedCountByRoot };
}

/**
 * Returns whether a thought has at least one active downstream child on the
 * current edge graph, so parent fold controls only appear where a subtree exists.
 */
export function hasActiveChildren(
  thoughtId: string,
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
): boolean {
  const activeIds = new Set<string>();
  for (const thought of thoughts) {
    if ((thought.archived_at ?? '') === '') {
      activeIds.add(thought.id);
    }
  }
  for (const edge of edges) {
    if (edge.from_id !== thoughtId || NON_TREE_EDGE_KINDS.has(edge.kind)) {
      continue;
    }
    if (edge.to_id !== thoughtId && activeIds.has(edge.to_id)) {
      return true;
    }
  }
  return false;
}

function effectiveJobTime(job: CanvasQueueJob): string {
  const finished = job.finished_at;
  return typeof finished === 'string' && finished !== '' ? finished : job.updated_at;
}

/**
 * Summarizes the terminal post-build state of a thought from its linked queue
 * jobs (assuming latest finished/terminal job decides `done` vs `failed`).
 */
export function recommendedPostBuildState(jobs: readonly CanvasQueueJob[]): PostBuildState {
  if (jobs.length === 0) {
    return 'none';
  }
  const hasRunning = jobs.some((j) => j.status === 'running' || j.status === 'queued');
  if (hasRunning) {
    return 'none';
  }
  const sorted = jobs.toSorted((a, b) => effectiveJobTime(b).localeCompare(effectiveJobTime(a)));
  const latest = sorted[0];
  if (latest === undefined) {
    return 'none';
  }
  if (latest.status === 'done') {
    return 'done';
  }
  if (latest.status === 'failed' || latest.status === 'cancelled') {
    return 'failed';
  }
  return 'none';
}
