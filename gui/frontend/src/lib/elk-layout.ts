import { DEFAULT_CARD_H, DEFAULT_CARD_W } from './card-dimensions';
import type { ElkExtendedEdge, ElkNode, ELK } from 'elkjs/lib/elk-api';

export type LayoutDirection = 'RIGHT' | 'DOWN';

export interface LayoutNodeInput {
  readonly id: string;
  readonly width?: number;
  readonly height?: number;
  readonly x?: number;
  readonly y?: number;
  readonly kind?: string;
}

export interface LayoutEdgeInput {
  readonly id: string;
  readonly from_id: string;
  readonly to_id: string;
  readonly kind?: string;
  readonly auto_linked?: boolean;
}

export interface ElkLayoutOptions {
  readonly direction?: LayoutDirection;
  readonly gridSize?: number;
}

export interface LayoutPositionResult {
  readonly thought_id: string;
  readonly x: number;
  readonly y: number;
}

interface NodeKindRef {
  readonly id: string;
  readonly kind: string;
}

const DEFAULT_LAYER_GAP_RIGHT = 96;
const DEFAULT_LAYER_GAP_DOWN = 72;
const DEFAULT_NODE_GAP = 48;
const DEFAULT_COMPONENT_GAP = 96;
const DEFAULT_PADDING = 48;

const ROOT_KIND_SORT_PRIORITY: Readonly<Record<string, number>> = {
  root: 0,
  idea: 1,
  feature: 2,
  spec: 3,
};

function kindSortPriority(kind: string): number {
  return ROOT_KIND_SORT_PRIORITY[kind.toLowerCase()] ?? 100;
}

export function sortNodesForElkModelOrder(
  nodes: readonly LayoutNodeInput[],
): readonly LayoutNodeInput[] {
  return nodes.toSorted((a, b) => {
    const byKind = kindSortPriority(a.kind ?? '') - kindSortPriority(b.kind ?? '');
    if (byKind !== 0) {
      return byKind;
    }
    const ay = a.y ?? 0;
    const by = b.y ?? 0;
    if (ay !== by) {
      return ay - by;
    }
    const ax = a.x ?? 0;
    const bx = b.x ?? 0;
    return ax - bx;
  });
}

export function layoutOptionsFor(direction: LayoutDirection): Record<string, string> {
  const betweenLayers =
    direction === 'RIGHT' ? String(DEFAULT_LAYER_GAP_RIGHT) : String(DEFAULT_LAYER_GAP_DOWN);
  return {
    'elk.algorithm': 'layered',
    'elk.direction': direction,
    'elk.spacing.nodeNode': String(DEFAULT_NODE_GAP),
    'elk.layered.spacing.nodeNodeBetweenLayers': betweenLayers,
    'elk.separateConnectedComponents': 'true',
    'elk.spacing.componentComponent': String(DEFAULT_COMPONENT_GAP),
    'elk.padding': `[top=${String(DEFAULT_PADDING)},left=${String(DEFAULT_PADDING)},bottom=${String(DEFAULT_PADDING)},right=${String(DEFAULT_PADDING)}]`,
    'elk.layered.nodePlacement.strategy': 'BRANDES_KOEPF',
    'elk.layered.crossingMinimization.strategy': 'LAYER_SWEEP',
    'elk.layered.considerModelOrder.strategy': 'NODES_AND_EDGES',
  };
}

// Bun's test runner does not define `import.meta.env.MODE` (it is `undefined`),
// so fall back to `process.env.NODE_ENV` there. Vite replaces both expressions
// with literals in production builds, letting Rolldown drop the elk.bundled.js
// dynamic import chunk entirely.
const usesBundledElk =
  (import.meta.env.MODE === 'test' || process.env.NODE_ENV === 'test') &&
  typeof globalThis !== 'undefined' &&
  'Bun' in globalThis;

let elkInstance: ELK | null = null;
let elkInit: Promise<ELK> | null = null;

function snapValue(value: number, gridSize: number): number {
  if (gridSize <= 0) {
    return Math.round(value);
  }
  return Math.round(value / gridSize) * gridSize;
}

function isTaskLeafKind(kind: string): boolean {
  const k = kind.toLowerCase();
  return k === 'task' || k === 'todo-draft' || k === 'build' || k === 'verify';
}

function isParentContainerKind(kind: string): boolean {
  const k = kind.toLowerCase();
  return k === 'spec' || k === 'feature' || k === 'root' || k === 'idea';
}

function normalizeLayoutDirection(
  edge: LayoutEdgeInput,
  nodesById: ReadonlyMap<string, NodeKindRef>,
): LayoutEdgeInput {
  if ((edge.kind ?? '').toLowerCase() !== 'implements') {
    return edge;
  }
  const fromNode = nodesById.get(edge.from_id);
  const toNode = nodesById.get(edge.to_id);
  if (
    fromNode !== undefined &&
    toNode !== undefined &&
    isTaskLeafKind(fromNode.kind) &&
    isParentContainerKind(toNode.kind)
  ) {
    return { ...edge, from_id: edge.to_id, to_id: edge.from_id };
  }
  return edge;
}

function selectLayoutEdges(
  edges: readonly LayoutEdgeInput[],
  nodesById: ReadonlyMap<string, NodeKindRef>,
): readonly LayoutEdgeInput[] {
  const structural: LayoutEdgeInput[] = [];
  const hasStructural = new Set<string>();
  for (const edge of edges) {
    if (edge.from_id === edge.to_id || edge.auto_linked === true) {
      continue;
    }
    if ((edge.kind ?? '').toLowerCase() === 'relates') {
      continue;
    }
    structural.push(normalizeLayoutDirection(edge, nodesById));
    hasStructural.add(edge.from_id);
    hasStructural.add(edge.to_id);
  }
  for (const edge of edges) {
    if (edge.from_id === edge.to_id || edge.auto_linked === true) {
      continue;
    }
    if ((edge.kind ?? '').toLowerCase() !== 'relates') {
      continue;
    }
    if (!hasStructural.has(edge.from_id) || !hasStructural.has(edge.to_id)) {
      structural.push(edge);
    }
  }
  return structural;
}

async function getElk(): Promise<ELK> {
  if (elkInstance !== null) {
    return elkInstance;
  }
  if (elkInit === null) {
    elkInit = (async () => {
      if (usesBundledElk) {
        const mod = await import('elkjs/lib/elk.bundled.js');
        const ElkCtor = mod.default;
        return new ElkCtor();
      }
      const ELKMod = await import('elkjs/lib/elk-api.js');
      const ElkCtor = ELKMod.default as new (args: { workerUrl: string }) => ELK;
      const workerMod = await import('elkjs/lib/elk-worker.min.js?url');
      const workerUrl = workerMod.default;
      return new ElkCtor({ workerUrl });
    })().catch((err) => {
      elkInit = null;
      throw err;
    });
  }
  elkInstance = await elkInit;
  return elkInstance;
}

function collectElkPositions(graph: ElkNode, gridSize: number, out: LayoutPositionResult[]): void {
  const children = graph.children;
  if (children === undefined) {
    return;
  }
  for (const child of children) {
    if (child.id !== undefined && child.x !== undefined && child.y !== undefined) {
      out.push({
        thought_id: child.id,
        x: snapValue(child.x, gridSize),
        y: snapValue(child.y, gridSize),
      });
    }
    collectElkPositions(child, gridSize, out);
  }
}

export async function computeElkLayout(
  nodes: readonly LayoutNodeInput[],
  edges: readonly LayoutEdgeInput[],
  options: ElkLayoutOptions = {},
): Promise<readonly LayoutPositionResult[]> {
  if (nodes.length === 0) {
    return [];
  }

  const direction = options.direction ?? 'RIGHT';
  const gridSize = options.gridSize ?? 0;

  const nodesById = new Map<string, NodeKindRef>();
  for (const node of nodes) {
    nodesById.set(node.id, { id: node.id, kind: node.kind ?? '' });
  }

  const layoutEdges = selectLayoutEdges(edges, nodesById);
  const elkChildren: ElkNode[] = sortNodesForElkModelOrder(nodes).map((node) => ({
    id: node.id,
    width: node.width ?? DEFAULT_CARD_W,
    height: node.height ?? DEFAULT_CARD_H,
  }));

  const elkEdges: ElkExtendedEdge[] = layoutEdges.map((edge) => ({
    id: edge.id,
    sources: [edge.from_id],
    targets: [edge.to_id],
  }));

  const graph: ElkNode = {
    id: 'canvas-root',
    layoutOptions: layoutOptionsFor(direction),
    children: elkChildren,
    edges: elkEdges,
  };

  const elk = await getElk();
  const laidOut = await elk.layout(graph);
  const out: LayoutPositionResult[] = [];
  collectElkPositions(laidOut, gridSize, out);

  if (out.length !== nodes.length) {
    const seen = new Set(out.map((p) => p.thought_id));
    for (const node of nodes) {
      if (!seen.has(node.id)) {
        out.push({
          thought_id: node.id,
          x: snapValue(node.x ?? DEFAULT_PADDING, gridSize),
          y: snapValue(node.y ?? DEFAULT_PADDING, gridSize),
        });
      }
    }
  }

  return out;
}
