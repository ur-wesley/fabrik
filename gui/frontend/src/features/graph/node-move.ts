import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import { collectSubtreeIds } from './graph-tree-ops';

/** Resolved node/subtree move targets for one right-clicked card. */
export interface NodeMoveSelection {
  readonly nodeIds: readonly string[];
  readonly subtreeIds: readonly string[];
  readonly multi: boolean;
}

export interface NodeMoveLabels {
  readonly node: string;
  readonly subtree: string;
}

/**
 * Resolves which thoughts a context-menu move applies to. A right-click inside a
 * multi-selection moves the whole selection; otherwise only the clicked node.
 * Subtree targets are the union of every member's structural subtree.
 */
export function resolveNodeMoveSelection(
  edges: readonly CanvasEdge[],
  id: string,
  selectedIds: ReadonlySet<string>,
): NodeMoveSelection {
  const useSelection = selectedIds.has(id) && selectedIds.size > 1;
  const nodeIds: readonly string[] = useSelection ? [...selectedIds] : [id];
  const seen = new Set<string>();
  const subtreeIds: string[] = [];
  for (const memberId of nodeIds) {
    for (const subtreeId of collectSubtreeIds(edges, memberId)) {
      if (seen.has(subtreeId)) {
        continue;
      }
      seen.add(subtreeId);
      subtreeIds.push(subtreeId);
    }
  }
  return { nodeIds, subtreeIds, multi: nodeIds.length > 1 };
}

/** Scope labels for the two move submenus, pluralized on multi-select. */
export function nodeMoveLabels(selection: NodeMoveSelection): NodeMoveLabels {
  const count = selection.nodeIds.length;
  if (!selection.multi) {
    return { node: 'Move node to project', subtree: 'Move subtree to project' };
  }
  return {
    node: `Move ${String(count)} nodes to project`,
    subtree: `Move ${String(count)} subtrees to project`,
  };
}

function issueIdOf(thought: Pick<CanvasThought, 'id' | 'issue_id'>): string {
  return (thought.issue_id ?? '').trim();
}

/**
 * First refusal that blocks moving `ids` across projects: issue-linked nodes
 * win over queued builds so the message names the strongest reason.
 */
export function nodeMoveRefusal(
  thoughts: readonly Pick<CanvasThought, 'id' | 'issue_id'>[],
  jobs: readonly CanvasQueueJob[],
  ids: readonly string[],
): string | null {
  const targets = new Set(ids);
  const linked: string[] = [];
  for (const thought of thoughts) {
    if (!targets.has(thought.id)) {
      continue;
    }
    const issueId = issueIdOf(thought);
    if (issueId !== '') {
      linked.push(issueId);
    }
  }
  if (linked.length === 1) {
    return `Already linked to issue ${linked[0] ?? ''}`;
  }
  if (linked.length > 1) {
    return `${String(linked.length)} nodes are linked to issues`;
  }
  let queuedCount = 0;
  for (const job of jobs) {
    const thoughtId = job.thought_id ?? '';
    if (thoughtId !== '' && targets.has(thoughtId)) {
      queuedCount += 1;
    }
  }
  if (queuedCount === 1) {
    return 'A queued build references this node';
  }
  if (queuedCount > 1) {
    return `${String(queuedCount)} nodes are referenced by queued builds`;
  }
  return null;
}
