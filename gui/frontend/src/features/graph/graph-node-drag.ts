import { untrack, type Accessor, type Setter } from 'solid-js';
import { api } from '../../lib/api';
import { computeGroupDragPositions } from './graph-selection';
import { emitGraphChanged } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';

function swallowPostDragClick(clickEvent: MouseEvent): void {
  clickEvent.stopPropagation();
  clickEvent.preventDefault();
}

export interface NodeDragControllerOptions {
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly visibleThoughtIds: Accessor<ReadonlySet<string>>;
  readonly selectedIds?: Accessor<ReadonlySet<string>>;
  readonly zoom: Accessor<number>;
  readonly nodePosFor: (id: string) => WorldPos;
  readonly snapPoint: (world: WorldPos) => WorldPos;
  readonly setSelectedId: (id: string | null) => void;
  readonly selectSingle: (id: string | null) => void;
  readonly toggleSelect: (id: string) => void;
  readonly setDraggingId: Setter<string | null>;
  readonly setDraggingIds: Setter<ReadonlySet<string>>;
}

/**
 * Manages single-card and multi-selection group drag lifecycle, click suppression,
 * and batch coordinate persistence for `useGraphViewport`.
 */
export function createNodeDragController(opts: NodeDragControllerOptions) {
  let cleanupNodeDrag: (() => void) | null = null;
  let clickSwallowTimer: number | null = null;

  const clearClickSwallow = (): void => {
    if (clickSwallowTimer !== null) {
      window.clearTimeout(clickSwallowTimer);
      clickSwallowTimer = null;
    }
    window.removeEventListener('click', swallowPostDragClick, { capture: true });
  };

  const scheduleClickSwallow = (): void => {
    clearClickSwallow();
    window.addEventListener('click', swallowPostDragClick, { capture: true, once: true });
    clickSwallowTimer = window.setTimeout(() => {
      clickSwallowTimer = null;
      window.removeEventListener('click', swallowPostDragClick, { capture: true });
    }, 0);
  };

  const startNodeDrag = (nodeId: string, event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    const host = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    const targetNode = event.target instanceof Node ? event.target : null;
    if (host !== null && targetNode !== null && !host.contains(targetNode)) {
      return;
    }
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target?.closest('[aria-label="Quick handles"] button, [data-no-drag]') !== null) {
      return;
    }
    const visible = opts.visibleThoughtIds();
    if (!visible.has(nodeId)) {
      return;
    }
    const currentSelected = opts.selectedIds?.() ?? new Set<string>();
    const dragGroupIds =
      currentSelected.has(nodeId) && currentSelected.size > 1
        ? [...currentSelected].filter((id) => visible.has(id))
        : [nodeId];
    const origins = new Map<string, WorldPos>(
      dragGroupIds.map((id) => [id, opts.nodePosFor(id)] as const),
    );
    event.stopPropagation();
    cleanupNodeDrag?.();
    const startClientX = event.clientX;
    const startClientY = event.clientY;
    let moved = false;
    let latestPositions: ReadonlyMap<string, WorldPos> = origins;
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
      const scale = opts.zoom() || 1;
      latestPositions = computeGroupDragPositions({
        leadId: nodeId,
        activeIds: dragGroupIds,
        origins,
        rawDelta: { x: (clientX - startClientX) / scale, y: (clientY - startClientY) / scale },
        snap: opts.snapPoint,
      });
      if (dragGroupIds.length === 1) {
        const singlePos = latestPositions.get(nodeId) ?? opts.nodePosFor(nodeId);
        opts.nodeGeo.setPos(nodeId, singlePos);
        return;
      }
      opts.nodeGeo.batchSetPositions([...latestPositions.entries()]);
    };

    const onMove = (moveEvent: PointerEvent): void => {
      pendingClientX = moveEvent.clientX;
      pendingClientY = moveEvent.clientY;
      if (!moved && Math.hypot(pendingClientX - startClientX, pendingClientY - startClientY) < 4) {
        return;
      }
      if (!moved) {
        moved = true;
        opts.setDraggingId(nodeId);
        opts.setDraggingIds(new Set(dragGroupIds));
        if (dragGroupIds.length === 1) {
          opts.setSelectedId(nodeId);
        }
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
      opts.setDraggingId(null);
      opts.setDraggingIds(new Set<string>());
      cleanupNodeDrag = null;
      if (commit) {
        scheduleClickSwallow();
      }
      if (!moved) {
        return;
      }
      applyDragPos(pendingClientX, pendingClientY);
      if (!commit) {
        return;
      }
      if (dragGroupIds.length === 1) {
        const singlePos = latestPositions.get(nodeId);
        if (singlePos !== undefined) {
          void api.canvasSetPosition(nodeId, singlePos.x, singlePos.y).then((res) => {
            if (res.isOk()) {
              emitGraphChanged();
            }
          });
        }
        return;
      }
      const batch = [...latestPositions.entries()].map(([thought_id, pos]) => ({
        thought_id,
        x: pos.x,
        y: pos.y,
      }));
      void api.canvasSetPositions(batch).then((res) => {
        if (res.isOk()) {
          emitGraphChanged();
        }
      });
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

  const cleanup = (): void => {
    cleanupNodeDrag?.();
    cleanupNodeDrag = null;
    clearClickSwallow();
  };

  return { startNodeDrag, cleanup };
}
