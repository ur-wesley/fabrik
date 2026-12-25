import { createEffect, createMemo, createSignal, type Accessor } from 'solid-js';
import type { IdeaPosition, IdeaSnapshot } from '../../../types/ideas';
import type { MapPoint } from './map-model';
import { placeNewIdeas } from './placement';

interface NodeDrag {
  readonly id: string;
  readonly startX: number;
  readonly startY: number;
  readonly originX: number;
  readonly originY: number;
  readonly allowDrag: boolean;
  moved: boolean;
}

export interface IdeaPositionsOptions {
  readonly snapshot: Accessor<IdeaSnapshot>;
  readonly zoom: Accessor<number>;
  readonly dragEnabled: Accessor<boolean>;
  readonly onNodeClick: (id: string) => void;
  readonly onMove: (positions: readonly IdeaPosition[]) => void;
}

export interface IdeaPositions {
  /** Snapshot currently applied to the map; held back while the user drags. */
  readonly snapshot: Accessor<IdeaSnapshot>;
  readonly displayPositions: Accessor<ReadonlyMap<string, MapPoint>>;
  readonly draggingId: Accessor<string | null>;
  readonly handleNodePointerDown: (id: string, event: PointerEvent) => void;
  readonly handleNodePointerMove: (event: PointerEvent) => void;
  readonly handleNodePointerUp: (event: PointerEvent) => void;
  readonly handleNodePointerCancel: () => void;
}

function capturePointer(event: PointerEvent): void {
  const element = event.currentTarget instanceof Element ? event.currentTarget : null;
  try {
    element?.setPointerCapture(event.pointerId);
  } catch {
    // Synthetic pointer events in tests have no active pointer id.
  }
}

/**
 * Local node positions: merges incoming snapshots without ever moving placed
 * nodes, holds snapshots back during a drag, and commits dragged positions.
 */
export function createIdeaPositions(options: IdeaPositionsOptions): IdeaPositions {
  const [activeSnapshot, setActiveSnapshot] = createSignal<IdeaSnapshot>(options.snapshot());
  // Only hand-moved ideas live here: a drag pins them and shields them from stale snapshots.
  const [dragOverrides, setDragOverrides] = createSignal<ReadonlyMap<string, IdeaPosition>>(
    new Map(),
  );
  const [dragPos, setDragPos] = createSignal<{
    readonly id: string;
    readonly x: number;
    readonly y: number;
  } | null>(null);
  const [draggingId, setDraggingId] = createSignal<string | null>(null);
  let nodeDrag: NodeDrag | null = null;
  let pendingSnapshot: IdeaSnapshot | null = null;

  const fallbackPositions = createMemo<ReadonlyMap<string, IdeaPosition>>(() => {
    const out = new Map<string, IdeaPosition>();
    for (const pos of placeNewIdeas(activeSnapshot())) {
      out.set(pos.id, pos);
    }
    return out;
  });

  const displayPositions = createMemo<ReadonlyMap<string, MapPoint>>(() => {
    const out = new Map<string, MapPoint>();
    const overrides = dragOverrides();
    const fallback = fallbackPositions();
    const dragged = dragPos();
    for (const idea of activeSnapshot().ideas) {
      if (dragged !== null && dragged.id === idea.id) {
        out.set(idea.id, { x: dragged.x, y: dragged.y });
        continue;
      }
      const override = overrides.get(idea.id);
      if (override !== undefined) {
        out.set(idea.id, { x: override.x, y: override.y });
        continue;
      }
      if (
        typeof idea.x === 'number' &&
        typeof idea.y === 'number' &&
        Number.isFinite(idea.x) &&
        Number.isFinite(idea.y)
      ) {
        out.set(idea.id, { x: idea.x, y: idea.y });
        continue;
      }
      const placed = fallback.get(idea.id);
      if (placed !== undefined) {
        out.set(idea.id, { x: placed.x, y: placed.y });
      }
    }
    return out;
  });

  createEffect(() => {
    const snap = options.snapshot();
    if (draggingId() !== null) {
      pendingSnapshot = snap;
      return;
    }
    const incoming = pendingSnapshot ?? snap;
    pendingSnapshot = null;
    setActiveSnapshot(incoming);
  });

  const handleNodePointerDown = (id: string, event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    const target = event.target instanceof Element ? event.target : null;
    if (target?.closest('[data-no-drag]') !== null) {
      return;
    }
    event.stopPropagation();
    const pos = displayPositions().get(id);
    if (pos === undefined) {
      return;
    }
    capturePointer(event);
    nodeDrag = {
      id,
      startX: event.clientX,
      startY: event.clientY,
      originX: pos.x,
      originY: pos.y,
      allowDrag: options.dragEnabled(),
      moved: false,
    };
  };

  const handleNodePointerMove = (event: PointerEvent): void => {
    if (nodeDrag === null || !nodeDrag.allowDrag) {
      return;
    }
    const dx = event.clientX - nodeDrag.startX;
    const dy = event.clientY - nodeDrag.startY;
    if (!nodeDrag.moved && Math.hypot(dx, dy) < 4) {
      return;
    }
    if (!nodeDrag.moved) {
      nodeDrag.moved = true;
      setDraggingId(nodeDrag.id);
    }
    const scale = options.zoom() > 0 ? options.zoom() : 1;
    setDragPos({
      id: nodeDrag.id,
      x: nodeDrag.originX + dx / scale,
      y: nodeDrag.originY + dy / scale,
    });
    event.stopPropagation();
  };

  const handleNodePointerUp = (event: PointerEvent): void => {
    if (nodeDrag === null) {
      return;
    }
    const drag = nodeDrag;
    nodeDrag = null;
    event.stopPropagation();
    if (!drag.moved) {
      setDragPos(null);
      options.onNodeClick(drag.id);
      return;
    }
    const finalPos = dragPos();
    const x = Math.round((finalPos?.x ?? drag.originX) * 10) / 10;
    const y = Math.round((finalPos?.y ?? drag.originY) * 10) / 10;
    const committed: IdeaPosition = { id: drag.id, x, y, pinned: true };
    setDragOverrides((previous) => {
      const next = new Map(previous);
      next.set(drag.id, committed);
      return next;
    });
    setDragPos(null);
    setDraggingId(null);
    options.onMove([committed]);
  };

  const handleNodePointerCancel = (): void => {
    nodeDrag = null;
    setDragPos(null);
    setDraggingId(null);
  };

  return {
    snapshot: activeSnapshot,
    displayPositions,
    draggingId,
    handleNodePointerDown,
    handleNodePointerMove,
    handleNodePointerUp,
    handleNodePointerCancel,
  };
}
