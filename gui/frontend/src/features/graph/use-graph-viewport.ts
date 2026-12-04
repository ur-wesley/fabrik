import { createMemo, createSignal, type Accessor } from 'solid-js';
import type { NewRootForm } from '../../schemas/forms';
import type { CanvasThought } from '../../types/canvas';
import type { GraphPrefs } from './graph-background';
import { createNodeDragController } from './graph-node-drag';
import {
  findIntersectingThoughtIds,
  normalizeRect,
  type CanvasInteractionMode,
  type WorldRect,
} from './graph-selection';
import { CARD_H, CARD_W, clampZoom, type PlacedNode } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';
import { createGraphObservers } from './use-graph-observers';

export interface UseGraphViewportOptions {
  readonly prefs: Accessor<GraphPrefs>;
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly visibleThoughtIds: Accessor<ReadonlySet<string>>;
  readonly visibleThoughts?: Accessor<readonly CanvasThought[]>;
  readonly selectedIds?: Accessor<ReadonlySet<string>>;
  readonly interactionMode?: Accessor<CanvasInteractionMode>;
  readonly nodePosFor: (id: string) => WorldPos;
  readonly setSelectedId: (id: string | null) => void;
  readonly selectSingle: (id: string | null) => void;
  readonly selectMultiple?: (
    ids: readonly string[],
    options?: { readonly additive?: boolean },
  ) => void;
  readonly clearSelection?: () => void;
  readonly toggleSelect: (id: string) => void;
  readonly setNewRootPos: (pos: WorldPos | null) => void;
  readonly setNewRootKind?: (kind: NewRootForm['kind']) => void;
  readonly setRootOpen: (open: boolean) => void;
}

interface PanDragState {
  readonly sx: number;
  readonly sy: number;
  readonly ox: number;
  readonly oy: number;
  readonly button: number;
  readonly modifier: boolean;
  moved: boolean;
}

interface MarqueeDragState {
  readonly sx: number;
  readonly sy: number;
  readonly startWorld: WorldPos;
  readonly additive: boolean;
  readonly baseIds: ReadonlySet<string>;
  moved: boolean;
}

export function useGraphViewport(opts: UseGraphViewportOptions) {
  const [draggingId, setDraggingId] = createSignal<string | null>(null);
  const [draggingIds, setDraggingIds] = createSignal<ReadonlySet<string>>(new Set());
  const [isPanning, setIsPanning] = createSignal(false);
  const [spacePanning, setSpacePanning] = createSignal(false);
  const [marqueeScreen, setMarqueeScreen] = createSignal<WorldRect | null>(null);
  const [pan, setPan] = createSignal<WorldPos>({ x: 0, y: 0 });
  const [zoom, setZoom] = createSignal(1);
  const [viewportPixels, setViewportPixels] = createSignal<{
    readonly w: number;
    readonly h: number;
  }>({ w: 960, h: 640 });

  const observers = createGraphObservers(opts.nodeGeo, setViewportPixels);
  let panDrag: PanDragState | null = null;
  let marqueeDrag: MarqueeDragState | null = null;
  let panRafId: number | null = null;
  let pendingPanClientX = 0;
  let pendingPanClientY = 0;

  const centerOnThought = (pos: WorldPos): void => {
    const el = observers.getViewportEl();
    if (el === undefined) {
      return;
    }
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) {
      return;
    }
    const z = zoom();
    const cx = pos.x + CARD_W / 2;
    const cy = pos.y + CARD_H / 2;
    setPan({
      x: rect.width / 2 - cx * z,
      y: rect.height / 2 - cy * z,
    });
  };

  const fitToContent = (nodes: readonly PlacedNode[]): void => {
    const el = observers.getViewportEl();
    if (el === undefined || nodes.length === 0) {
      return;
    }
    let minX = Number.POSITIVE_INFINITY;
    let minY = Number.POSITIVE_INFINITY;
    let maxX = Number.NEGATIVE_INFINITY;
    let maxY = Number.NEGATIVE_INFINITY;
    for (const node of nodes) {
      const size = opts.nodeGeo.getSize(node.thought.id);
      if (node.x < minX) {
        minX = node.x;
      }
      if (node.y < minY) {
        minY = node.y;
      }
      if (node.x + size.w > maxX) {
        maxX = node.x + size.w;
      }
      if (node.y + size.h > maxY) {
        maxY = node.y + size.h;
      }
    }
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) {
      return;
    }
    const next = clampZoom(
      Math.min(rect.width / (maxX - minX + 80), rect.height / (maxY - minY + 80), 1),
    );
    setZoom(next);
    setPan({ x: 40 - minX * next, y: 40 - minY * next });
  };

  const zoomBy = (factor: number): void => {
    setZoom((prev) => clampZoom(prev * factor));
  };

  const resetZoom = (): void => {
    setZoom(1);
  };

  const resetView = (): void => {
    setPan({ x: 0, y: 0 });
    setZoom(1);
  };

  const snapPoint = (world: WorldPos): WorldPos => {
    if (!opts.prefs().snapToGrid) {
      return world;
    }
    const grid = opts.prefs().spacing;
    return { x: Math.round(world.x / grid) * grid, y: Math.round(world.y / grid) * grid };
  };

  const toWorld = (clientX: number, clientY: number): WorldPos => {
    const el = observers.getViewportEl();
    if (el === undefined) {
      return { x: 0, y: 0 };
    }
    const rect = el.getBoundingClientRect();
    const factor = zoom();
    const point = pan();
    return {
      x: (clientX - rect.left - point.x) / factor,
      y: (clientY - rect.top - point.y) / factor,
    };
  };

  const { bindCardMeasure, bindViewportElement } = observers;

  const viewportWorld = createMemo(() => {
    const pixels = viewportPixels();
    const point = pan();
    const factor = zoom();
    return {
      x: -point.x / factor,
      y: -point.y / factor,
      width: pixels.w / factor,
      height: pixels.h / factor,
    };
  });

  const nodeDrag = createNodeDragController({
    nodeGeo: opts.nodeGeo,
    visibleThoughtIds: opts.visibleThoughtIds,
    selectedIds: opts.selectedIds,
    zoom,
    nodePosFor: opts.nodePosFor,
    snapPoint,
    setSelectedId: opts.setSelectedId,
    selectSingle: opts.selectSingle,
    toggleSelect: opts.toggleSelect,
    setDraggingId,
    setDraggingIds,
  });
  const startNodeDrag = nodeDrag.startNodeDrag;

  const applyMarqueeSelection = (
    drag: MarqueeDragState,
    clientX: number,
    clientY: number,
  ): void => {
    const el = observers.getViewportEl();
    if (el !== undefined) {
      const rect = el.getBoundingClientRect();
      setMarqueeScreen(
        normalizeRect(
          { x: drag.sx - rect.left, y: drag.sy - rect.top },
          { x: clientX - rect.left, y: clientY - rect.top },
        ),
      );
    }
    const worldRect = normalizeRect(drag.startWorld, toWorld(clientX, clientY));
    const thoughts = opts.visibleThoughts?.() ?? [];
    const hits = findIntersectingThoughtIds(
      worldRect,
      thoughts,
      (id) =>
        opts.nodeGeo.getRect(id, opts.nodePosFor(id)) ?? {
          ...opts.nodePosFor(id),
          width: CARD_W,
          height: CARD_H,
        },
    );
    const merged = drag.additive ? [...drag.baseIds, ...hits] : hits;
    opts.selectMultiple?.(merged);
  };

  const handleViewportDblClick = (event: MouseEvent): void => {
    const current = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    const targetNode = event.target instanceof Node ? event.target : null;
    if (current !== null && targetNode !== null && !current.contains(targetNode)) {
      return;
    }
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target?.closest('[data-thought-id], [data-selection-bar], [role="toolbar"]') !== null) {
      return;
    }
    opts.setNewRootKind?.('idea');
    opts.setNewRootPos(toWorld(event.clientX, event.clientY));
    opts.setRootOpen(true);
  };

  const handleViewportPointerDown = (event: PointerEvent): void => {
    if (event.button !== 0 && event.button !== 1) {
      return;
    }
    const current = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    const targetNode = event.target instanceof Node ? event.target : null;
    if (current !== null && targetNode !== null && !current.contains(targetNode)) {
      return;
    }
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (
      target?.closest(
        '[data-thought-id], [data-edge-id], [data-selection-bar], [role="toolbar"]',
      ) !== null
    ) {
      return;
    }
    try {
      current?.setPointerCapture(event.pointerId);
    } catch {
      // Synthetic PointerEvents in unit tests have no active pointer id.
    }
    const mode = opts.interactionMode?.() ?? 'pan';
    const shouldMarquee =
      event.button === 0 && !spacePanning() && (event.shiftKey || mode === 'select');
    if (shouldMarquee) {
      marqueeDrag = {
        sx: event.clientX,
        sy: event.clientY,
        startWorld: toWorld(event.clientX, event.clientY),
        additive: event.shiftKey || event.ctrlKey || event.metaKey,
        baseIds: new Set(opts.selectedIds?.() ?? []),
        moved: false,
      };
      return;
    }
    panDrag = {
      sx: event.clientX,
      sy: event.clientY,
      ox: pan().x,
      oy: pan().y,
      button: event.button,
      modifier: event.shiftKey || event.ctrlKey || event.metaKey,
      moved: false,
    };
    pendingPanClientX = event.clientX;
    pendingPanClientY = event.clientY;
    setIsPanning(true);
  };

  const handleViewportPointerMove = (event: PointerEvent): void => {
    if (marqueeDrag !== null) {
      if (
        !marqueeDrag.moved &&
        Math.hypot(event.clientX - marqueeDrag.sx, event.clientY - marqueeDrag.sy) < 4
      ) {
        return;
      }
      marqueeDrag.moved = true;
      applyMarqueeSelection(marqueeDrag, event.clientX, event.clientY);
      return;
    }
    if (panDrag === null) {
      return;
    }
    pendingPanClientX = event.clientX;
    pendingPanClientY = event.clientY;
    if (
      !panDrag.moved &&
      Math.hypot(pendingPanClientX - panDrag.sx, pendingPanClientY - panDrag.sy) >= 4
    ) {
      panDrag.moved = true;
    }
    if (panRafId === null) {
      panRafId = window.requestAnimationFrame(() => {
        panRafId = null;
        if (panDrag === null) {
          return;
        }
        setPan({
          x: panDrag.ox + (pendingPanClientX - panDrag.sx),
          y: panDrag.oy + (pendingPanClientY - panDrag.sy),
        });
      });
    }
  };

  const handleViewportPointerUp = (): void => {
    if (marqueeDrag !== null) {
      if (!marqueeDrag.moved && !marqueeDrag.additive) {
        opts.clearSelection?.();
      }
      marqueeDrag = null;
      setMarqueeScreen(null);
      return;
    }
    if (panRafId !== null) {
      window.cancelAnimationFrame(panRafId);
      panRafId = null;
    }
    if (panDrag !== null) {
      if (panDrag.moved) {
        setPan({
          x: panDrag.ox + (pendingPanClientX - panDrag.sx),
          y: panDrag.oy + (pendingPanClientY - panDrag.sy),
        });
      } else if (panDrag.button === 0 && !panDrag.modifier) {
        opts.clearSelection?.();
      }
    }
    panDrag = null;
    setIsPanning(false);
  };

  const handleViewportPointerCancel = (): void => {
    marqueeDrag = null;
    setMarqueeScreen(null);
    if (panRafId !== null) {
      window.cancelAnimationFrame(panRafId);
      panRafId = null;
    }
    panDrag = null;
    setIsPanning(false);
  };

  const handleViewportWheel = (event: WheelEvent): void => {
    event.preventDefault();
    if (event.ctrlKey || event.metaKey) {
      const z0 = zoom();
      setZoom(clampZoom(z0 * Math.exp(-event.deltaY * 0.002)));
    } else {
      setPan((prev) => ({ x: prev.x - event.deltaX, y: prev.y - event.deltaY }));
    }
  };

  const cleanupViewport = (): void => {
    nodeDrag.cleanup();
    if (panRafId !== null) {
      window.cancelAnimationFrame(panRafId);
      panRafId = null;
    }
    observers.cleanupObservers();
  };

  return {
    draggingId,
    draggingIds,
    isPanning,
    spacePanning,
    setSpacePanning,
    marqueeScreen,
    pan,
    setPan,
    zoom,
    setZoom,
    viewportPixels,
    centerOnThought,
    fitToContent,
    zoomBy,
    resetZoom,
    resetView,
    snapPoint,
    toWorld,
    bindCardMeasure,
    bindViewportElement,
    viewportWorld,
    startNodeDrag,
    handleViewportDblClick,
    handleViewportPointerDown,
    handleViewportPointerMove,
    handleViewportPointerUp,
    handleViewportPointerCancel,
    handleViewportWheel,
    cleanupViewport,
  };
}
