import { createMemo, createSignal, untrack, type Accessor } from 'solid-js';
import { api } from '../../lib/api';
import type { NewRootForm } from '../../schemas/forms';
import type { GraphPrefs } from './graph-background';
import { CARD_H, CARD_W, clampZoom, emitGraphChanged, type PlacedNode } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';
import { createGraphObservers } from './use-graph-observers';

function swallowPostDragClick(clickEvent: MouseEvent): void {
  clickEvent.stopPropagation();
  clickEvent.preventDefault();
}

export interface UseGraphViewportOptions {
  readonly prefs: Accessor<GraphPrefs>;
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly visibleThoughtIds: Accessor<ReadonlySet<string>>;
  readonly nodePosFor: (id: string) => WorldPos;
  readonly setSelectedId: (id: string | null) => void;
  readonly selectSingle: (id: string | null) => void;
  readonly toggleSelect: (id: string) => void;
  readonly setNewRootPos: (pos: WorldPos | null) => void;
  readonly setNewRootKind?: (kind: NewRootForm['kind']) => void;
  readonly setRootOpen: (open: boolean) => void;
}

export function useGraphViewport(opts: UseGraphViewportOptions) {
  const [draggingId, setDraggingId] = createSignal<string | null>(null);
  const [isPanning, setIsPanning] = createSignal(false);
  const [pan, setPan] = createSignal<WorldPos>({ x: 0, y: 0 });
  const [zoom, setZoom] = createSignal(1);
  const [viewportPixels, setViewportPixels] = createSignal<{
    readonly w: number;
    readonly h: number;
  }>({ w: 960, h: 640 });

  const observers = createGraphObservers(opts.nodeGeo, setViewportPixels);
  let panDrag: {
    readonly sx: number;
    readonly sy: number;
    readonly ox: number;
    readonly oy: number;
  } | null = null;
  let panRafId: number | null = null;
  let pendingPanClientX = 0;
  let pendingPanClientY = 0;
  let cleanupNodeDrag: (() => void) | null = null;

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

  const startNodeDrag = (nodeId: string, event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target?.closest('[aria-label="Quick handles"] button, [data-no-drag]') !== null) {
      return;
    }
    if (!opts.visibleThoughtIds().has(nodeId)) {
      return;
    }
    const current = opts.nodePosFor(nodeId);
    event.stopPropagation();
    cleanupNodeDrag?.();
    const startClientX = event.clientX;
    const startClientY = event.clientY;
    const originX = current.x;
    const originY = current.y;
    const host = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    let moved = false;
    let latest: WorldPos = { x: originX, y: originY };
    let rafId: number | null = null;
    let pendingClientX = startClientX;
    let pendingClientY = startClientY;
    const prevCursor = document.body.style.cursor;
    const prevUserSelect = document.body.style.userSelect;
    try {
      host?.setPointerCapture(event.pointerId);
    } catch {
      // Best-effort pointer capture; window listeners handle drag.
    }

    const applyDragPos = (clientX: number, clientY: number): void => {
      const scale = zoom() || 1;
      const raw = {
        x: originX + (clientX - startClientX) / scale,
        y: originY + (clientY - startClientY) / scale,
      };
      const snapped = snapPoint(raw);
      latest = { x: Math.round(snapped.x), y: Math.round(snapped.y) };
      opts.nodeGeo.setPos(nodeId, latest);
    };

    const onMove = (moveEvent: PointerEvent): void => {
      pendingClientX = moveEvent.clientX;
      pendingClientY = moveEvent.clientY;
      const dxScreen = pendingClientX - startClientX;
      const dyScreen = pendingClientY - startClientY;
      if (!moved && Math.hypot(dxScreen, dyScreen) < 4) {
        return;
      }
      if (!moved) {
        moved = true;
        setDraggingId(nodeId);
        opts.setSelectedId(nodeId);
        document.body.style.cursor = 'grabbing';
        document.body.style.userSelect = 'none';
      }
      if (rafId === null) {
        rafId = window.requestAnimationFrame(() => {
          rafId = null;
          applyDragPos(pendingClientX, pendingClientY);
        });
      }
    };

    const finish = (commit: boolean): void => {
      if (rafId !== null) {
        window.cancelAnimationFrame(rafId);
        rafId = null;
      }
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onCancel);
      window.removeEventListener('blur', onCancel);
      document.body.style.cursor = prevCursor;
      document.body.style.userSelect = prevUserSelect;
      setDraggingId(null);
      cleanupNodeDrag = null;
      if (moved) {
        applyDragPos(pendingClientX, pendingClientY);
        window.addEventListener('click', swallowPostDragClick, { capture: true, once: true });
        window.setTimeout(() => {
          window.removeEventListener('click', swallowPostDragClick, { capture: true });
        }, 0);
        if (commit) {
          void api.canvasSetPosition(nodeId, latest.x, latest.y);
          emitGraphChanged();
        }
      }
    };

    function onUp(upEvent: PointerEvent): void {
      if (!moved) {
        const additive = upEvent.shiftKey || upEvent.ctrlKey || upEvent.metaKey;
        if (additive) {
          opts.toggleSelect(nodeId);
        } else {
          opts.selectSingle(nodeId);
        }
      }
      finish(true);
    }

    function onCancel(): void {
      finish(true);
    }

    cleanupNodeDrag = () => untrack(() => finish(false));
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onCancel);
    window.addEventListener('blur', onCancel);
  };

  const handleViewportDblClick = (event: MouseEvent): void => {
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target?.closest('[data-thought-id]') !== null) {
      return;
    }
    opts.setNewRootKind?.('idea');
    opts.setNewRootPos(toWorld(event.clientX, event.clientY));
    opts.setRootOpen(true);
  };

  const handleViewportPointerDown = (event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (
      target?.closest('[data-thought-id]') !== null ||
      target?.closest('[data-edge-id]') !== null
    ) {
      return;
    }
    const current = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    current?.setPointerCapture(event.pointerId);
    panDrag = { sx: event.clientX, sy: event.clientY, ox: pan().x, oy: pan().y };
    pendingPanClientX = event.clientX;
    pendingPanClientY = event.clientY;
    setIsPanning(true);
  };

  const handleViewportPointerMove = (event: PointerEvent): void => {
    if (panDrag === null) {
      return;
    }
    pendingPanClientX = event.clientX;
    pendingPanClientY = event.clientY;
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
    if (panRafId !== null) {
      window.cancelAnimationFrame(panRafId);
      panRafId = null;
    }
    if (panDrag !== null) {
      setPan({
        x: panDrag.ox + (pendingPanClientX - panDrag.sx),
        y: panDrag.oy + (pendingPanClientY - panDrag.sy),
      });
    }
    panDrag = null;
    setIsPanning(false);
  };

  const handleViewportPointerCancel = (): void => {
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
    cleanupNodeDrag?.();
    cleanupNodeDrag = null;
    if (panRafId !== null) {
      window.cancelAnimationFrame(panRafId);
      panRafId = null;
    }
    observers.cleanupObservers();
  };

  return {
    draggingId,
    isPanning,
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
