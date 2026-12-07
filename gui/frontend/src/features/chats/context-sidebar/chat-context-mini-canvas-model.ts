import type { CanvasEdge, CanvasThought } from '../../../types/canvas';

export interface MiniCanvasDraftNode {
  readonly id: string;
  readonly title: string;
  readonly kind?: string;
  readonly parentId?: string;
}

export interface MiniCanvasNode {
  readonly id: string;
  readonly title: string;
  readonly kind: string;
  readonly archived: boolean;
  readonly draft: boolean;
}

export interface MiniCanvasLink {
  readonly id: string;
  readonly from: string;
  readonly to: string;
}

export interface MiniCanvasGraph {
  readonly nodes: readonly MiniCanvasNode[];
  readonly links: readonly MiniCanvasLink[];
  /** True when the graph was narrowed to the thread's scoped subtree. */
  readonly scoped: boolean;
}

export interface MiniCanvasScopeInput {
  readonly thoughts: readonly CanvasThought[];
  readonly edges: readonly CanvasEdge[];
  readonly scopedIds?: readonly string[] | null;
  readonly rootId?: string | null;
  readonly drafts?: readonly MiniCanvasDraftNode[];
}

const FALLBACK_ROOT_KINDS = new Set(['root', 'idea', 'feature', 'spec']);

function isLiveThought(thought: CanvasThought): boolean {
  return (thought.archived_at ?? '') === '';
}

function childrenByParent(edges: readonly CanvasEdge[]): Map<string, string[]> {
  const index = new Map<string, string[]>();
  for (const edge of edges) {
    if (edge.auto_linked || edge.from_id === edge.to_id) {
      continue;
    }
    const list = index.get(edge.from_id);
    if (list === undefined) {
      index.set(edge.from_id, [edge.to_id]);
    } else {
      list.push(edge.to_id);
    }
  }
  return index;
}

function collectSubtreeIds(
  root: string,
  known: (id: string) => boolean,
  children: ReadonlyMap<string, readonly string[]>,
): Set<string> {
  const seen = new Set<string>([root]);
  const queue = [root];
  let head = 0;
  while (head < queue.length) {
    const current = queue[head];
    head += 1;
    if (current === undefined) {
      continue;
    }
    for (const child of children.get(current) ?? []) {
      if (!known(child) || seen.has(child)) {
        continue;
      }
      seen.add(child);
      queue.push(child);
    }
  }
  return seen;
}

/**
 * Narrow the board graph to the thread's scoped subtree: explicit scope ids
 * first, the build root's descendant subtree second, and the board's active
 * roots (or a bounded slice) as a graceful unscoped fallback.
 */
export function filterMiniCanvasGraph(input: MiniCanvasScopeInput): MiniCanvasGraph {
  const byId = new Map(input.thoughts.map((thought) => [thought.id, thought]));
  const known = (id: string): boolean => byId.has(id);

  const wanted = new Set<string>();
  for (const id of input.scopedIds ?? []) {
    if (known(id)) {
      wanted.add(id);
    }
  }

  let scoped = wanted.size > 0;
  if (!scoped) {
    const root = (input.rootId ?? '').trim();
    if (root !== '' && known(root)) {
      scoped = true;
      for (const id of collectSubtreeIds(root, known, childrenByParent(input.edges))) {
        wanted.add(id);
      }
    }
  }

  if (wanted.size === 0) {
    const live = input.thoughts.filter((thought) => isLiveThought(thought));
    const roots = live.filter((thought) => FALLBACK_ROOT_KINDS.has(thought.kind.toLowerCase()));
    for (const thought of (roots.length > 0 ? roots : live).slice(0, 12)) {
      wanted.add(thought.id);
    }
  }

  const draftById = new Map<string, MiniCanvasDraftNode>();
  for (const draft of input.drafts ?? []) {
    if (draft.id.trim() !== '') {
      draftById.set(draft.id, draft);
    }
  }

  const nodes: MiniCanvasNode[] = [];
  for (const id of wanted) {
    const thought = byId.get(id);
    if (thought === undefined) {
      continue;
    }
    nodes.push({
      id: thought.id,
      title: thought.title,
      kind: thought.kind,
      archived: !isLiveThought(thought),
      draft: draftById.has(thought.id),
    });
  }
  for (const draft of draftById.values()) {
    if (wanted.has(draft.id) || byId.has(draft.id)) {
      continue;
    }
    nodes.push({
      id: draft.id,
      title: draft.title,
      kind: draft.kind ?? 'task',
      archived: false,
      draft: true,
    });
  }

  const inSet = new Set(nodes.map((node) => node.id));
  const links: MiniCanvasLink[] = [];
  for (const edge of input.edges) {
    if (inSet.has(edge.from_id) && inSet.has(edge.to_id)) {
      links.push({ id: edge.id, from: edge.from_id, to: edge.to_id });
    }
  }
  for (const draft of draftById.values()) {
    const parent = (draft.parentId ?? '').trim();
    if (parent !== '' && inSet.has(parent) && inSet.has(draft.id)) {
      links.push({ id: `draft-link:${draft.id}`, from: parent, to: draft.id });
    }
  }
  return { nodes, links, scoped };
}
