import { createEffect, createMemo, createSignal, onCleanup, untrack } from 'solid-js';
import { isDarkTheme } from '../../lib/theme';
import Graphology from 'graphology';
import SigmaRenderer from 'sigma';
import type { CompactNode, EdgeTuple, SmartGroup, SnapshotCommunity } from '../../types/graph';
import type { CanvasViewMode, HoveredNodeInfo } from './graph-canvas-controls';
import {
  buildClusterGraph,
  buildFocusedClusterGraph,
  buildFullGraph,
  type GraphBuildOutput,
  type LayoutSeed,
} from './graph-canvas-model';
import { observeSigmaContainerResize, startLayoutRefineWorker } from './graph-canvas-sigma';
import {
  graphThemePalette,
  reduceCanvasEdge,
  reduceCanvasNode,
  type ReducerOverlayState,
} from './graph-canvas-theme';
import { clampTicks, type LayoutEdgeInput, type LayoutNodeInput } from './graph-layout.worker';

export const GRAPH_CANVAS_REFINE_LIMIT = 5000;

/** Above this many nodes plus edges the model is built in frame-sized slices. */
const BATCH_THRESHOLD = 400;
/** Milliseconds of main-thread work before yielding to the next frame. */
const FRAME_BUDGET_MS = 8;

/** One in-flight mount. Cancelling it aborts the deferred build after the current slice. */
interface BuildToken {
  cancelled: boolean;
}

function nowMs(): number {
  return typeof performance === 'undefined' ? Date.now() : performance.now();
}

/** Resolves after the next animation frame (or the next macrotask when rAF is unavailable). */
function nextFrame(): Promise<void> {
  return new Promise((resolve) => {
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(() => {
        resolve();
      });
      return;
    }
    setTimeout(resolve, 0);
  });
}

function parseClusterNodeId(nodeId: string): number | null {
  if (!nodeId.startsWith('g:')) {
    return null;
  }
  const parsed = Number(nodeId.slice(2));
  return Number.isFinite(parsed) ? parsed : null;
}

export interface UseGraphCanvasRuntimeOptions {
  readonly nodes: () => readonly CompactNode[];
  readonly edges: () => readonly EdgeTuple[];
  readonly groups: () => readonly SmartGroup[];
  readonly communities: () => readonly SnapshotCommunity[] | undefined;
  readonly layoutSeeds: () => ReadonlyMap<string, LayoutSeed> | undefined;
  readonly highlightIds: () => ReadonlySet<string> | undefined;
  readonly selectedId: () => string | null | undefined;
  readonly onSelect: (id: string) => void;
}

/**
 * Manages the Sigma.js WebGL renderer, Graphology model, hover/selection overlays, and FA2 worker.
 */
export function useGraphCanvasRuntime(opts: UseGraphCanvasRuntimeOptions) {
  const [container, setContainer] = createSignal<HTMLDivElement | undefined>();
  const [sigmaRef, setSigmaRef] = createSignal<SigmaRenderer | null>(null);
  const [hoveredId, setHoveredId] = createSignal<string | null>(null);
  const [hoveredInfo, setHoveredInfo] = createSignal<HoveredNodeInfo | null>(null);
  const isDark = isDarkTheme;
  const [refining, setRefining] = createSignal(false);
  const [layoutNote, setLayoutNote] = createSignal('precomputed');
  const [viewMode, setViewMode] = createSignal<CanvasViewMode>('full');
  const [focusedCommId, setFocusedCommId] = createSignal<number | null>(null);
  const [renderedCount, setRenderedCount] = createSignal(0);

  let sigma: SigmaRenderer | null = null;
  let graphRef: Graphology | null = null;
  let worker: Worker | null = null;
  let currentLayout: { nodes: LayoutNodeInput[]; edges: LayoutEdgeInput[] } | null = null;
  let lastDatasetKey = '';
  let lastSelfSelectedId: string | null = null;
  let resizeObserver: ResizeObserver | undefined;
  let activeBuild: BuildToken | null = null;

  const highlightedClusterIds = createMemo(() => {
    const out = new Set<string>();
    const highlights = opts.highlightIds();
    const seeds = opts.layoutSeeds();
    if (highlights !== undefined && highlights.size > 0 && seeds !== undefined) {
      for (const id of highlights) {
        const comm = seeds.get(id)?.comm;
        if (comm !== undefined) {
          out.add(`g:${comm}`);
        }
      }
    }
    return out;
  });

  const selectedClusterId = createMemo(() => {
    const selected = opts.selectedId();
    const seeds = opts.layoutSeeds();
    if (selected === undefined || selected === null || selected === '' || seeds === undefined) {
      return null;
    }
    const comm = seeds.get(selected)?.comm;
    return comm !== undefined ? `g:${comm}` : null;
  });

  const palette = createMemo(() => graphThemePalette(isDark()));
  const hasClusters = createMemo(
    () => (opts.communities()?.length ?? 0) > 1 || opts.groups().length > 1,
  );
  const focusedClusterLabel = createMemo(() => {
    const cid = focusedCommId();
    return cid === null
      ? ''
      : (opts.communities()?.find((c) => c.id === cid)?.label ?? `cluster ${cid}`);
  });

  createEffect(() => {
    const comms = opts.communities()?.length ?? 0;
    const nodeCount = opts.nodes().length;
    const groupCount = comms === 0 ? opts.groups().length : 0;
    const key = `${nodeCount}:${comms}:${groupCount}`;
    if (key === lastDatasetKey) {
      return;
    }
    lastDatasetKey = key;
    setFocusedCommId(null);
    setViewMode(comms > 8 || (comms === 0 && groupCount > 1) ? 'clusters' : 'full');
  });

  const stopWorker = (): void => {
    if (worker !== null) {
      worker.terminate();
      worker = null;
    }
    setRefining(false);
  };

  const cancelBuild = (): void => {
    if (activeBuild !== null) {
      activeBuild.cancelled = true;
      activeBuild = null;
    }
  };

  const teardown = (): void => {
    cancelBuild();
    if (resizeObserver !== undefined) {
      resizeObserver.disconnect();
      resizeObserver = undefined;
    }
    if (sigma !== null) {
      try {
        sigma.kill();
      } catch {
        // Renderer already gone.
      }
      sigma = null;
      setSigmaRef(null);
    }
    graphRef = null;
    currentLayout = null;
    setHoveredId(null);
    setHoveredInfo(null);
    stopWorker();
  };

  const canRefine = (): boolean =>
    renderedCount() > 1 && renderedCount() < GRAPH_CANVAS_REFINE_LIMIT && !refining();

  const runRefine = (): void => {
    const graph = graphRef;
    const layout = currentLayout;
    if (
      graph === null ||
      layout === null ||
      layout.nodes.length <= 1 ||
      layout.nodes.length >= GRAPH_CANVAS_REFINE_LIMIT
    ) {
      return;
    }
    stopWorker();
    const ticks = clampTicks(layout.nodes.length);
    setRefining(true);
    setLayoutNote(`refining (${ticks})…`);
    try {
      const started = startLayoutRefineWorker({
        request: {
          nodes: layout.nodes.map((n) => ({ id: n.id, x: n.x, y: n.y, size: n.size })),
          edges: layout.edges,
          ticks,
        },
        onPositions: (positions) => {
          if (worker !== started || graphRef !== graph) {
            return;
          }
          for (const [id, p] of Object.entries(positions)) {
            if (graph.hasNode(id)) {
              graph.setNodeAttribute(id, 'x', p.x);
              graph.setNodeAttribute(id, 'y', p.y);
            }
          }
          const live = sigmaRef();
          if (live !== null) {
            live.refresh();
            void live.getCamera().reset();
          }
          stopWorker();
          setLayoutNote(`refined ${Object.keys(positions).length}`);
        },
        onError: () => {
          if (worker === started) {
            stopWorker();
            setLayoutNote('precomputed');
          }
        },
      });
      worker = started;
    } catch {
      stopWorker();
      setLayoutNote('precomputed');
    }
  };

  onCleanup(teardown);

  const buildGraphData = async (
    token: BuildToken,
    output: GraphBuildOutput,
  ): Promise<Graphology | null> => {
    const graph = new Graphology({ multi: false });
    // Read the base edge color without tracking: theme flips are handled by the refresh effect
    // below (reducers re-read palette()), so a System / Light / Dark switch must not tear down
    // and rebuild the whole graph.
    const baseEdgeColor = untrack(() => palette().edgeColor);
    const batched = output.nodes.length + output.edges.length > BATCH_THRESHOLD;
    let sliceStart = nowMs();
    const yieldFrame = async (): Promise<boolean> => {
      await nextFrame();
      sliceStart = nowMs();
      return !token.cancelled;
    };
    for (const n of output.nodes) {
      if (token.cancelled) {
        return null;
      }
      if (!graph.hasNode(n.id)) {
        graph.addNode(n.id, {
          label: n.label,
          x: n.x,
          y: n.y,
          size: n.size,
          color: n.color,
          kind: n.kind,
        });
      }
      if (batched && nowMs() - sliceStart >= FRAME_BUDGET_MS && !(await yieldFrame())) {
        return null;
      }
    }
    for (const e of output.edges) {
      if (token.cancelled) {
        return null;
      }
      if (graph.hasNode(e.src) && graph.hasNode(e.dst) && !graph.hasEdge(e.src, e.dst)) {
        graph.addUndirectedEdge(e.src, e.dst, { size: e.size, color: baseEdgeColor });
      }
      if (batched && nowMs() - sliceStart >= FRAME_BUDGET_MS && !(await yieldFrame())) {
        return null;
      }
    }
    return graph;
  };

  const mountGraph = async (mount: {
    readonly el: HTMLDivElement;
    readonly token: BuildToken;
    readonly output: GraphBuildOutput;
    readonly comms: readonly SnapshotCommunity[];
    readonly seeds: ReadonlyMap<string, LayoutSeed> | undefined;
    readonly useClusters: boolean;
  }): Promise<void> => {
    const { el, token, output, comms, seeds, useClusters } = mount;
    // Let the toolbar, search bar and inspector paint before the WebGL stage is built.
    await nextFrame();
    if (token.cancelled) {
      return;
    }
    const graph = await buildGraphData(token, output);
    if (graph === null || token.cancelled) {
      return;
    }
    const overlayState = (): ReducerOverlayState => ({
      theme: palette(),
      hovered: hoveredId(),
      selected: opts.selectedId(),
      highlights: opts.highlightIds(),
      clusterHighlights: highlightedClusterIds(),
      selectedCluster: selectedClusterId(),
      useClusters,
      hasNode: (id) => graph.hasNode(id),
      areNeighbors: (a, b) => graph.areNeighbors(a, b),
      hasExtremity: (edge, node) => graph.hasExtremity(edge, node),
    });
    const renderer = new SigmaRenderer(graph, el, {
      settings: {
        allowInvalidContainer: true,
        renderLabels: true,
        renderEdgeLabels: false,
        labelDensity: 1.5,
        labelGridCellSize: 90,
        labelRenderedSizeThreshold: useClusters ? 0 : 6,
        hideLabelsOnMove: true,
        hideEdgesOnMove: false,
        minEdgeThickness: 0.7,
        stagePadding: 36,
      },
      nodeReducer: (node, data) => reduceCanvasNode(node, data, overlayState()),
      edgeReducer: (edge, data) => reduceCanvasEdge(edge, data, overlayState()),
    });
    if (token.cancelled) {
      try {
        renderer.kill();
      } catch {
        // Teardown beat this mount to the stage.
      }
      return;
    }
    sigma = renderer;
    renderer.on('clickNode', (payload) => {
      const node = payload.node;
      if (node.startsWith('g:')) {
        const parsedId = parseClusterNodeId(node);
        if (comms.length > 0 && parsedId !== null) {
          setFocusedCommId(parsedId);
          setViewMode('cluster');
        } else {
          setViewMode('full');
        }
        return;
      }
      lastSelfSelectedId = node;
      opts.onSelect(node);
    });
    renderer.on('enterNode', (payload) => {
      const node = payload.node;
      setHoveredId(node);
      el.style.cursor = 'pointer';
      const attrs = graph.getNodeAttributes(node) as {
        readonly label?: string;
        readonly kind?: string;
      };
      setHoveredInfo({
        label: attrs.label ?? node,
        kind: attrs.kind ?? (node.startsWith('g:') ? 'cluster' : 'symbol'),
        degree: graph.degree(node),
      });
      renderer.refresh({ skipIndexation: true });
    });
    renderer.on('leaveNode', () => {
      setHoveredId(null);
      setHoveredInfo(null);
      el.style.cursor = 'grab';
      renderer.refresh({ skipIndexation: true });
    });
    el.style.cursor = 'grab';
    graphRef = graph;
    currentLayout = { nodes: [...output.nodes], edges: [...output.edges] };
    setRenderedCount(output.nodes.length);
    setSigmaRef(renderer);
    setLayoutNote(seeds !== undefined ? 'precomputed' : 'seeded');
    resizeObserver = observeSigmaContainerResize(el, () => sigma);
  };

  createEffect(() => {
    const el = container();
    const nodes = opts.nodes();
    const edges = opts.edges();
    const comms = opts.communities() ?? [];
    const seeds = opts.layoutSeeds();
    const mode = viewMode();
    const cid = focusedCommId();
    const groups = comms.length === 0 ? opts.groups() : [];

    if (el === undefined || nodes.length === 0) {
      teardown();
      setRenderedCount(0);
      return;
    }
    // Any build still in flight belongs to the previous dataset; cancel it before starting.
    teardown();

    const useClusters = mode === 'clusters' && (comms.length > 1 || groups.length > 1);
    const output = (() => {
      if (useClusters) {
        return buildClusterGraph({ nodes, edges, groups, communities: comms, seeds });
      }
      if (mode === 'cluster' && cid !== null) {
        return buildFocusedClusterGraph({ communityId: cid, nodes, edges, groups, seeds });
      }
      return buildFullGraph({ nodes, edges, groups, seeds });
    })();

    const token: BuildToken = { cancelled: false };
    activeBuild = token;
    onCleanup(() => {
      token.cancelled = true;
    });
    void mountGraph({ el, token, output, comms, seeds, useClusters }).catch(() => {
      // A failed mount (WebGL gone, container detached mid-build) leaves the stage empty.
      if (activeBuild === token) {
        teardown();
      }
    });
  });

  const focusNodeInCamera = (nodeId: string): void => {
    const live = sigmaRef();
    if (live === null || graphRef === null || !graphRef.hasNode(nodeId)) {
      return;
    }
    const pos = live.getNodeDisplayData(nodeId);
    if (pos === undefined) {
      return;
    }
    const camera = live.getCamera();
    void camera.animate(
      { x: pos.x, y: pos.y, ratio: Math.min(camera.ratio, 0.28) },
      { duration: 220 },
    );
  };

  createEffect(() => {
    const selected = opts.selectedId();
    void opts.highlightIds();
    void isDark();
    const live = sigmaRef();
    if (live === null) {
      return;
    }
    live.refresh({ skipIndexation: true });
    if (selected !== undefined && selected !== null && selected !== '') {
      if (lastSelfSelectedId === selected) {
        lastSelfSelectedId = null;
      } else if (graphRef?.hasNode(selected) === true) {
        focusNodeInCamera(selected);
      }
    }
  });

  const zoomBy = (factor: number): void => {
    const live = sigmaRef();
    if (live === null) {
      return;
    }
    const camera = live.getCamera();
    if (factor < 1) {
      void camera.zoomIn({ duration: 180 });
      return;
    }
    void camera.zoomOut({ duration: 180 });
  };

  const resetView = (): void => {
    const live = sigmaRef();
    if (live !== null) {
      void live.getCamera().reset({ duration: 200 });
    }
  };

  const canFocusSelected = (): boolean => {
    const live = sigmaRef();
    const selected = opts.selectedId();
    if (live === null || selected === undefined || selected === null || selected === '') {
      return false;
    }
    if (graphRef?.hasNode(selected) === true) {
      return true;
    }
    const clusterNode = selectedClusterId();
    return clusterNode !== null && graphRef?.hasNode(clusterNode) === true;
  };

  const handleFocusSelected = (): void => {
    const selected = opts.selectedId();
    if (selected !== undefined && selected !== null && selected !== '') {
      if (graphRef?.hasNode(selected) === true) {
        focusNodeInCamera(selected);
        return;
      }
      const comm = opts.layoutSeeds()?.get(selected)?.comm;
      if (comm !== undefined) {
        setFocusedCommId(comm);
        setViewMode('cluster');
      }
    }
  };

  return {
    setContainer,
    hoveredInfo,
    refining,
    layoutNote,
    viewMode,
    renderedCount,
    hasClusters,
    focusedClusterLabel,
    canRefine,
    runRefine,
    zoomIn: () => zoomBy(0.8),
    zoomOut: () => zoomBy(1.25),
    resetView,
    handleBackToClusters: () => {
      setFocusedCommId(null);
      setViewMode('clusters');
    },
    handleToggleFullGraph: () => {
      setFocusedCommId(null);
      setViewMode(viewMode() === 'full' ? 'clusters' : 'full');
    },
    canFocusSelected,
    handleFocusSelected,
  };
}
