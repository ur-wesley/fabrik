// Graph layout worker: ForceAtlas2 relaxation off the UI thread.
//
// Contract: main thread seeds positions by community angle (see
// graph-canvas.tsx toRenderable), posts { nodes, edges, ticks }; the worker
// rebuilds a graphology graph, runs FA2 assign for 200-500 iterations, and
// posts back { positions: Record<id, { x, y }> }.
// Wails webview has WebGL2 so sigma renders on the main thread; only the
// layout math lives here.

import GraphologyGraph from 'graphology';
import forceAtlas2 from 'graphology-layout-forceatlas2';

export interface LayoutNodeInput {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  readonly size: number;
  /** When true, ForceAtlas2 leaves this node where it is (used by Ideas rearrange). */
  readonly fixed?: boolean;
}

export interface LayoutEdgeInput {
  readonly src: string;
  readonly dst: string;
}

export interface LayoutRequest {
  readonly nodes: readonly LayoutNodeInput[];
  readonly edges: readonly LayoutEdgeInput[];
  readonly ticks?: number;
}

export interface LayoutResponse {
  readonly positions: Record<string, { readonly x: number; readonly y: number }>;
}

export function clampTicks(nodeCount: number, asked?: number): number {
  if (asked !== undefined && Number.isFinite(asked)) {
    return Math.min(500, Math.max(200, Math.floor(asked)));
  }
  // 200 nodes -> ~400 ticks; small graphs stay at the 200 floor.
  return Math.min(500, Math.max(200, nodeCount * 2));
}

/** Pure layout pass; exported so the fixed-node contract has a direct test. */
export function runLayoutRequest(request: LayoutRequest): LayoutResponse {
  const { nodes, edges, ticks } = request;
  const iterations = clampTicks(nodes.length, ticks);
  try {
    const graph = new GraphologyGraph({ multi: false });
    for (const n of nodes) {
      if (!graph.hasNode(n.id)) {
        graph.addNode(n.id, {
          x: n.x,
          y: n.y,
          size: n.size,
          fixed: n.fixed === true,
        });
      }
    }
    for (const e of edges) {
      if (graph.hasNode(e.src) && graph.hasNode(e.dst) && !graph.hasEdge(e.src, e.dst)) {
        graph.addUndirectedEdge(e.src, e.dst, { weight: 1 });
      }
    }
    if (graph.order > 1) {
      const settings = { ...forceAtlas2.inferSettings(graph), barnesHutOptimize: true };
      forceAtlas2.assign(graph, { iterations, settings });
    }
    const positions: Record<string, { x: number; y: number }> = {};
    graph.forEachNode((id: string, attrs: unknown) => {
      const rec = isPlainRecord(attrs) ? attrs : null;
      const rawX = rec?.['x'];
      const rawY = rec?.['y'];
      const x = typeof rawX === 'number' ? rawX : 0;
      const y = typeof rawY === 'number' ? rawY : 0;
      positions[id] = { x, y };
    });
    return { positions };
  } catch {
    const fallback: Record<string, { x: number; y: number }> = {};
    for (const n of nodes) {
      fallback[n.id] = { x: n.x, y: n.y };
    }
    return { positions: fallback };
  }
}

interface WorkerScopeLike {
  addEventListener: (type: 'message', listener: (ev: MessageEvent<unknown>) => void) => void;
  postMessage: (msg: LayoutResponse, options?: { readonly transfer?: Transferable[] }) => void;
}

function isWorkerScope(value: unknown): value is WorkerScopeLike {
  return (
    typeof value === 'object' &&
    value !== null &&
    'addEventListener' in value &&
    'postMessage' in value
  );
}

function isPlainRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isLayoutRequest(value: unknown): value is LayoutRequest {
  return isPlainRecord(value) && Array.isArray(value['nodes']) && Array.isArray(value['edges']);
}

const scope = isWorkerScope(self) ? self : null;

scope?.addEventListener('message', (ev) => {
  if (!isLayoutRequest(ev.data)) {
    return;
  }
  scope.postMessage(runLayoutRequest(ev.data), { transfer: [] });
});
