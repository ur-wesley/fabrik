import { createEffect, createSignal, onCleanup, type Accessor } from 'solid-js';
import { addEdge } from '../../stores/flow-store';
import type { FlowDefinition, FlowNodePosition } from '../../types/flow';
import type { DraftWire } from './flow-edge-layer';

const MIN_ZOOM = 0.25;
const MAX_ZOOM = 2;

function clampZoom(z: number): number {
  return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, z));
}

export function useFlowsCanvas(def: Accessor<FlowDefinition | null>) {
  const [draftWire, setDraftWire] = createSignal<DraftWire | null>(null);
  const [pan, setPan] = createSignal<FlowNodePosition>({ x: 0, y: 0 });
  const [zoom, setZoom] = createSignal(1);

  let canvasEl: HTMLDivElement | undefined;
  let lastFittedSlug = '';

  const setCanvasRef = (el: HTMLDivElement): void => {
    canvasEl = el;
  };

  const resetLastFittedSlug = (): void => {
    lastFittedSlug = '';
  };

  const fitToView = (): void => {
    const d = def();
    if (!canvasEl || !d || d.nodes.length === 0) {
      setPan({ x: 0, y: 0 });
      setZoom(1);
      return;
    }
    const rect = canvasEl.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) {
      return;
    }
    let minX = Infinity;
    let minY = Infinity;
    let maxX = -Infinity;
    let maxY = -Infinity;
    for (const n of d.nodes) {
      minX = Math.min(minX, n.position.x);
      minY = Math.min(minY, n.position.y);
      maxX = Math.max(maxX, n.position.x + 224);
      maxY = Math.max(maxY, n.position.y + 110);
    }
    const pad = 48;
    const contentW = Math.max(1, maxX - minX);
    const contentH = Math.max(1, maxY - minY);
    const nextZoom = clampZoom(
      Math.min((rect.width - pad * 2) / contentW, (rect.height - pad * 2) / contentH, 1),
    );
    const offsetX = (rect.width - contentW * nextZoom) / 2 - minX * nextZoom;
    const offsetY = (rect.height - contentH * nextZoom) / 2 - minY * nextZoom;
    setZoom(nextZoom);
    setPan({ x: Math.round(offsetX), y: Math.round(offsetY) });
  };

  createEffect(() => {
    const d = def();
    if (d && d.slug !== lastFittedSlug && d.nodes.length > 0) {
      lastFittedSlug = d.slug;
      queueMicrotask(() => fitToView());
    }
  });

  const canvasPointFromClient = (clientX: number, clientY: number): FlowNodePosition => {
    if (!canvasEl) {
      return { x: 120, y: 120 };
    }
    const rect = canvasEl.getBoundingClientRect();
    const scale = zoom() || 1;
    const worldX = (clientX - rect.left - pan().x) / scale;
    const worldY = (clientY - rect.top - pan().y) / scale;
    return {
      x: Math.round(worldX / 16) * 16,
      y: Math.round(worldY / 16) * 16,
    };
  };

  const centerPoint = (): FlowNodePosition | undefined => {
    if (!canvasEl) {
      return undefined;
    }
    const rect = canvasEl.getBoundingClientRect();
    return canvasPointFromClient(
      rect.left + canvasEl.clientWidth / 2 - 112,
      rect.top + canvasEl.clientHeight / 2 - 48,
    );
  };

  const zoomBy = (factor: number): void => {
    if (!canvasEl) {
      setZoom((z) => clampZoom(z * factor));
      return;
    }
    const rect = canvasEl.getBoundingClientRect();
    const cx = rect.width / 2;
    const cy = rect.height / 2;
    const z0 = zoom();
    const z1 = clampZoom(z0 * factor);
    if (z1 === z0) {
      return;
    }
    const p = pan();
    setPan({
      x: cx - ((cx - p.x) / z0) * z1,
      y: cy - ((cy - p.y) / z0) * z1,
    });
    setZoom(z1);
  };

  let activePanCleanup: (() => void) | undefined;
  let activeWireStartCleanup: (() => void) | undefined;

  const handleCanvasPointerDown = (e: PointerEvent): void => {
    if (e.button !== 0 && e.button !== 1) {
      return;
    }
    const target = e.target instanceof HTMLElement ? e.target : null;
    if (target?.closest('[data-node-id]') || target?.closest('[data-flow-controls]')) {
      return;
    }
    activePanCleanup?.();
    const startX = e.clientX;
    const startY = e.clientY;
    const origPan = pan();
    let panned = false;

    const onPointerMove = (ev: PointerEvent): void => {
      const dx = ev.clientX - startX;
      const dy = ev.clientY - startY;
      if (!panned && Math.abs(dx) + Math.abs(dy) < 3) {
        return;
      }
      panned = true;
      setPan({ x: origPan.x + dx, y: origPan.y + dy });
    };
    const cleanupPan = (): void => {
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('pointerup', cleanupPan);
      window.removeEventListener('pointercancel', cleanupPan);
      window.removeEventListener('blur', cleanupPan);
      if (activePanCleanup === cleanupPan) {
        activePanCleanup = undefined;
      }
    };
    activePanCleanup = cleanupPan;
    window.addEventListener('pointermove', onPointerMove);
    window.addEventListener('pointerup', cleanupPan);
    window.addEventListener('pointercancel', cleanupPan);
    window.addEventListener('blur', cleanupPan);
  };

  const handleCanvasWheel = (e: WheelEvent): void => {
    e.preventDefault();
    if (e.ctrlKey || e.metaKey) {
      if (!canvasEl) {
        return;
      }
      const rect = canvasEl.getBoundingClientRect();
      const mx = e.clientX - rect.left;
      const my = e.clientY - rect.top;
      const z0 = zoom();
      const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12;
      const z1 = clampZoom(z0 * factor);
      if (z1 !== z0) {
        const p = pan();
        setPan({
          x: mx - ((mx - p.x) / z0) * z1,
          y: my - ((my - p.y) / z0) * z1,
        });
        setZoom(z1);
      }
      return;
    }
    setPan((p) => ({
      x: p.x - e.deltaX,
      y: p.y - e.deltaY,
    }));
  };

  let activeWireMove: ((ev: PointerEvent) => void) | undefined;
  let activeWireKey: ((ev: KeyboardEvent) => void) | undefined;

  const cancelDraftWire = (): void => {
    activeWireStartCleanup?.();
    if (activeWireMove) {
      window.removeEventListener('pointermove', activeWireMove);
      activeWireMove = undefined;
    }
    if (activeWireKey) {
      window.removeEventListener('keydown', activeWireKey);
      activeWireKey = undefined;
    }
    setDraftWire(null);
  };

  const handleStartWire = (
    fromNodeId: string,
    fromPort: string,
    clientX: number,
    clientY: number,
  ): void => {
    cancelDraftWire();
    setDraftWire({ fromNodeId, fromPort, toPos: canvasPointFromClient(clientX, clientY) });

    const onPointerMove = (ev: PointerEvent): void => {
      setDraftWire((prev) =>
        prev ? { ...prev, toPos: canvasPointFromClient(ev.clientX, ev.clientY) } : null,
      );
    };
    const cleanupStartWire = (): void => {
      setDraftWire(null);
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('pointerup', cleanupStartWire);
      window.removeEventListener('pointercancel', cleanupStartWire);
      window.removeEventListener('blur', cleanupStartWire);
      if (activeWireStartCleanup === cleanupStartWire) {
        activeWireStartCleanup = undefined;
      }
    };
    activeWireStartCleanup = cleanupStartWire;
    window.addEventListener('pointermove', onPointerMove);
    window.addEventListener('pointerup', cleanupStartWire);
    window.addEventListener('pointercancel', cleanupStartWire);
    window.addEventListener('blur', cleanupStartWire);
  };

  const handleBeginClickWire = (fromNodeId: string, fromPort: string): void => {
    cancelDraftWire();
    const fromNode = def()?.nodes.find((n) => n.id === fromNodeId);
    const startPos = fromNode
      ? { x: fromNode.position.x + 224, y: fromNode.position.y + 32 }
      : { x: 240, y: 180 };
    setDraftWire({ fromNodeId, fromPort, toPos: startPos });

    const onPointerMove = (ev: PointerEvent): void => {
      setDraftWire((prev) =>
        prev ? { ...prev, toPos: canvasPointFromClient(ev.clientX, ev.clientY) } : null,
      );
    };
    const onKeyDown = (ev: KeyboardEvent): void => {
      if (ev.key === 'Escape') {
        cancelDraftWire();
      }
    };
    activeWireMove = onPointerMove;
    activeWireKey = onKeyDown;
    window.addEventListener('pointermove', onPointerMove);
    window.addEventListener('keydown', onKeyDown);
  };

  const handleCompleteWire = (toNodeId: string, toPort: string): void => {
    const draft = draftWire();
    if (draft && draft.fromNodeId !== toNodeId) {
      addEdge(draft.fromNodeId, draft.fromPort, toNodeId, toPort);
    }
    cancelDraftWire();
  };

  onCleanup(() => {
    activePanCleanup?.();
    activeWireStartCleanup?.();
    cancelDraftWire();
  });

  return {
    draftWire,
    pan,
    zoom,
    setCanvasRef,
    resetLastFittedSlug,
    fitToView,
    canvasPointFromClient,
    centerPoint,
    zoomBy,
    handleCanvasPointerDown,
    handleCanvasWheel,
    handleStartWire,
    handleBeginClickWire,
    handleCompleteWire,
    cancelDraftWire,
  };
}
