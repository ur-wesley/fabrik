import { KeyboardSensor, PointerActivationConstraints, PointerSensor } from '@dnd-kit/dom';
import type { DragDropEventHandlers } from '@dnd-kit/solid';
import type {
  LatticeDockEdge,
  LatticeDragData,
  LatticeDroppableData,
  LatticeDropTarget,
  LatticeDropZone,
  LatticeRect,
} from './lattice-types';

export function createLatticeSensors() {
  return [
    PointerSensor.configure({
      activationConstraints: [new PointerActivationConstraints.Distance({ value: 5 })],
    }),
    KeyboardSensor,
  ];
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

export function parseLatticeDragData(raw: unknown): LatticeDragData | null {
  if (!isRecord(raw)) {
    return null;
  }
  const kind = raw.kind;
  if (kind === 'tab' && typeof raw.viewId === 'string' && typeof raw.tabsId === 'string') {
    const fromFloatId = typeof raw.fromFloatId === 'string' ? raw.fromFloatId : null;
    return { kind: 'tab', viewId: raw.viewId, tabsId: raw.tabsId, fromFloatId };
  }
  if (kind === 'group' && typeof raw.nodeId === 'string' && typeof raw.label === 'string') {
    const fromFloatId = typeof raw.fromFloatId === 'string' ? raw.fromFloatId : null;
    return { kind: 'group', nodeId: raw.nodeId, fromFloatId, label: raw.label };
  }
  return null;
}

function isDockEdge(value: unknown): value is LatticeDockEdge {
  return value === 'left' || value === 'right' || value === 'top' || value === 'bottom';
}

function isDropZone(value: unknown): value is LatticeDropZone {
  return value === 'center' || isDockEdge(value);
}

export function parseLatticeDroppableData(raw: unknown): LatticeDroppableData | null {
  if (!isRecord(raw)) {
    return null;
  }
  const kind = raw.kind;
  if (
    (kind === 'tab-slot' || kind === 'tab') &&
    typeof raw.tabsId === 'string' &&
    typeof raw.viewId === 'string' &&
    typeof raw.index === 'number'
  ) {
    return { kind: 'tab-slot', tabsId: raw.tabsId, viewId: raw.viewId, index: raw.index };
  }
  if (kind === 'tabbar' && typeof raw.tabsId === 'string') {
    return { kind: 'tabbar', tabsId: raw.tabsId };
  }
  if (kind === 'panel-zone' && typeof raw.nodeId === 'string' && isDropZone(raw.zone)) {
    return { kind: 'panel-zone', nodeId: raw.nodeId, zone: raw.zone };
  }
  if (kind === 'root-edge' && isDockEdge(raw.edge)) {
    return { kind: 'root-edge', edge: raw.edge };
  }
  return null;
}

export function buildFloatRectAroundPointer(input: {
  readonly pointerX: number;
  readonly pointerY: number;
  readonly workspaceRect: DOMRect | null;
}): LatticeRect {
  const width = 440;
  const height = 320;
  const box = input.workspaceRect;
  if (box === null || box.width <= 0 || box.height <= 0) {
    return { x: 48, y: 48, width, height };
  }
  const relX = input.pointerX - box.left - width * 0.4;
  const relY = input.pointerY - box.top - 18;
  const maxX = Math.max(12, box.width - width - 12);
  const maxY = Math.max(12, box.height - height - 12);
  return {
    x: Math.round(Math.max(12, Math.min(maxX, relX))),
    y: Math.round(Math.max(12, Math.min(maxY, relY))),
    width: Math.min(width, Math.max(220, Math.round(box.width - 24))),
    height: Math.min(height, Math.max(160, Math.round(box.height - 24))),
  };
}

export function resolveLatticeDropTarget(input: {
  readonly drag: LatticeDragData;
  readonly droppable: LatticeDroppableData | null;
  readonly pointerX: number;
  readonly pointerY: number;
  readonly workspaceRect: DOMRect | null;
  readonly altKey: boolean;
}): LatticeDropTarget {
  const floatRect = buildFloatRectAroundPointer({
    pointerX: input.pointerX,
    pointerY: input.pointerY,
    workspaceRect: input.workspaceRect,
  });

  if (input.altKey || input.droppable === null) {
    return { kind: 'float-new', rect: floatRect };
  }

  const drop = input.droppable;
  if (drop.kind === 'tab-slot') {
    if (input.drag.kind === 'tab') {
      return { kind: 'tab-insert', tabsId: drop.tabsId, index: drop.index };
    }
    return { kind: 'panel-zone', nodeId: drop.tabsId, zone: 'center' };
  }

  if (drop.kind === 'tabbar') {
    return { kind: 'tab-insert', tabsId: drop.tabsId, index: Number.MAX_SAFE_INTEGER };
  }

  if (drop.kind === 'panel-zone') {
    return { kind: 'panel-zone', nodeId: drop.nodeId, zone: drop.zone };
  }

  return { kind: 'root-edge', edge: drop.edge };
}

export type LatticeDragMoveHandler = Parameters<
  NonNullable<DragDropEventHandlers['onDragMove']>
>[0];
export type LatticeDragEndHandler = Parameters<NonNullable<DragDropEventHandlers['onDragEnd']>>[0];
