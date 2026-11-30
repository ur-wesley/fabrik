import { batch, createMemo, createSignal, untrack, type Accessor, type Setter } from 'solid-js';
import {
  DEFAULT_CARD_H,
  DEFAULT_CARD_W,
  computeNodeFacePorts,
  type CardRect,
  type EdgeEndpointRef,
  type NodeFacePortEntry,
} from './edge-geometry';

export interface WorldPos {
  readonly x: number;
  readonly y: number;
}

export interface CardSize {
  readonly w: number;
  readonly h: number;
}

export interface NodeGeometryStore {
  readonly getPos: (id: string) => WorldPos | undefined;
  readonly setPos: (id: string, pos: WorldPos) => void;
  readonly batchSetPositions: (
    entries: readonly (readonly [string, WorldPos])[],
    replace?: boolean,
  ) => void;
  readonly getSize: (id: string) => CardSize;
  readonly setSize: (id: string, size: CardSize) => void;
  readonly batchSetSizes: (entries: readonly (readonly [string, CardSize])[]) => void;
  readonly getRect: (id: string, fallbackPos?: WorldPos) => CardRect | undefined;
  readonly removeNode: (id: string) => void;
  readonly clearPositions: () => void;
  readonly snapshotPositions: () => Readonly<Record<string, WorldPos>>;
}

interface SignalPair<T> {
  readonly get: Accessor<T>;
  readonly set: Setter<T>;
}

const DEFAULT_SIZE: CardSize = { w: DEFAULT_CARD_W, h: DEFAULT_CARD_H };

function samePos(a: WorldPos | undefined, b: WorldPos | undefined): boolean {
  if (a === b) {
    return true;
  }
  if (a === undefined || b === undefined) {
    return false;
  }
  return a.x === b.x && a.y === b.y;
}

function sameSize(a: CardSize, b: CardSize): boolean {
  return a.w === b.w && a.h === b.h;
}

/**
 * Fine-grained per-node reactive store for canvas coordinates and measured card sizes.
 * Moving one card updates only that card's transform and its incident edges.
 */
export function createNodeGeometryStore(): NodeGeometryStore {
  const posMap = new Map<string, SignalPair<WorldPos | undefined>>();
  const sizeMap = new Map<string, SignalPair<CardSize>>();

  const ensurePos = (id: string): SignalPair<WorldPos | undefined> => {
    let pair = posMap.get(id);
    if (pair === undefined) {
      const [get, set] = createSignal<WorldPos | undefined>(undefined);
      pair = { get, set };
      posMap.set(id, pair);
    }
    return pair;
  };

  const ensureSize = (id: string): SignalPair<CardSize> => {
    let pair = sizeMap.get(id);
    if (pair === undefined) {
      const [get, set] = createSignal<CardSize>(DEFAULT_SIZE);
      pair = { get, set };
      sizeMap.set(id, pair);
    }
    return pair;
  };

  const getPos = (id: string): WorldPos | undefined => ensurePos(id).get();

  const setPos = (id: string, pos: WorldPos): void => {
    const pair = ensurePos(id);
    const current = untrack(pair.get);
    if (samePos(current, pos)) {
      return;
    }
    pair.set(pos);
  };

  const batchSetPositions = (
    entries: readonly (readonly [string, WorldPos])[],
    replace = false,
  ): void => {
    batch(() => {
      if (replace) {
        const nextIds = new Set<string>();
        for (const [id] of entries) {
          nextIds.add(id);
        }
        for (const [id, pair] of posMap) {
          if (!nextIds.has(id) && untrack(pair.get) !== undefined) {
            pair.set(undefined);
          }
        }
      }
      for (const [id, pos] of entries) {
        setPos(id, pos);
      }
    });
  };

  const getSize = (id: string): CardSize => ensureSize(id).get();

  const setSize = (id: string, size: CardSize): void => {
    const pair = ensureSize(id);
    const current = untrack(pair.get);
    if (sameSize(current, size)) {
      return;
    }
    pair.set(size);
  };

  const batchSetSizes = (entries: readonly (readonly [string, CardSize])[]): void => {
    if (entries.length === 0) {
      return;
    }
    batch(() => {
      for (const [id, size] of entries) {
        setSize(id, size);
      }
    });
  };

  const getRect = (id: string, fallbackPos?: WorldPos): CardRect | undefined => {
    const pos = getPos(id) ?? fallbackPos;
    if (pos === undefined) {
      return undefined;
    }
    const size = getSize(id);
    return { x: pos.x, y: pos.y, width: size.w, height: size.h };
  };

  const removeNode = (id: string): void => {
    const pair = posMap.get(id);
    if (pair !== undefined && untrack(pair.get) !== undefined) {
      pair.set(undefined);
    }
  };

  const clearPositions = (): void => {
    batch(() => {
      for (const pair of posMap.values()) {
        if (untrack(pair.get) !== undefined) {
          pair.set(undefined);
        }
      }
    });
  };

  const snapshotPositions = (): Readonly<Record<string, WorldPos>> => {
    const out: Record<string, WorldPos> = {};
    for (const [id, pair] of posMap) {
      const value = untrack(pair.get);
      if (value !== undefined) {
        out[id] = value;
      }
    }
    return out;
  };

  return {
    getPos,
    setPos,
    batchSetPositions,
    getSize,
    setSize,
    batchSetSizes,
    getRect,
    removeNode,
    clearPositions,
    snapshotPositions,
  };
}

export function buildIncidentIndex<T extends EdgeEndpointRef>(
  edges: readonly T[],
): ReadonlyMap<string, readonly T[]> {
  const map = new Map<string, T[]>();
  for (const edge of edges) {
    if (edge.from_id === edge.to_id) {
      continue;
    }
    let fromList = map.get(edge.from_id);
    if (fromList === undefined) {
      fromList = [];
      map.set(edge.from_id, fromList);
    }
    fromList.push(edge);

    let toList = map.get(edge.to_id);
    if (toList === undefined) {
      toList = [];
      map.set(edge.to_id, toList);
    }
    toList.push(edge);
  }
  return map;
}

/**
 * Builds per-node face-port memos keyed by edge topology so moving one node
 * only re-evaluates face ports for itself and its direct neighbors.
 */
export function createFacePortMemos<T extends EdgeEndpointRef>(
  edges: Accessor<readonly T[]>,
  rectOf: (id: string) => CardRect | undefined,
): Accessor<ReadonlyMap<string, Accessor<ReadonlyMap<string, NodeFacePortEntry>>>> {
  const incidentByNode = createMemo(() => buildIncidentIndex(edges()));
  return createMemo(() => {
    const incident = incidentByNode();
    const out = new Map<string, Accessor<ReadonlyMap<string, NodeFacePortEntry>>>();
    for (const [nodeId, nodeEdges] of incident) {
      out.set(
        nodeId,
        createMemo(() => computeNodeFacePorts(nodeId, nodeEdges, rectOf)),
      );
    }
    return out;
  });
}
