import {
  clamp,
  faceRange,
  isVerticalBorder,
  PORT_SLOT_STEP,
  rectCenter,
  roundCoord,
  shortestBorderPair,
  type CardRect,
  type CardSide,
  type EdgeEndpointRef,
  type EdgePortOffsets,
  type NodeFacePortEntry,
} from './edge-geometry';

interface FaceAttachment {
  readonly edge: EdgeEndpointRef;
  readonly isStart: boolean;
  readonly idealCoord: number;
  readonly otherOrtho: number;
  readonly pairOrder: number;
}

/**
 * Computes evenly spaced, crossing-free port coordinates for all incident edges
 * attached to `nodeId`. Evaluates only `nodeId` and its direct neighbors.
 */
export function computeNodeFacePorts(
  nodeId: string,
  incidentEdges: readonly EdgeEndpointRef[],
  rectOf: (id: string) => CardRect | undefined,
): ReadonlyMap<string, NodeFacePortEntry> {
  const nodeRect = rectOf(nodeId);
  const result = new Map<string, NodeFacePortEntry>();
  if (nodeRect === undefined || incidentEdges.length === 0) {
    return result;
  }

  const bySide: Record<CardSide, FaceAttachment[]> = {
    left: [],
    right: [],
    top: [],
    bottom: [],
  };

  for (const edge of incidentEdges) {
    if (edge.from_id === edge.to_id) {
      continue;
    }
    const fromRect = rectOf(edge.from_id);
    const toRect = rectOf(edge.to_id);
    if (fromRect === undefined || toRect === undefined) {
      continue;
    }
    const [fromAnchor, toAnchor] = shortestBorderPair(fromRect, toRect);
    const isStart = edge.from_id === nodeId;
    const anchor = isStart ? fromAnchor : toAnchor;
    const otherRect = isStart ? toRect : fromRect;
    const otherCenter = rectCenter(otherRect);
    const idealCoord = isVerticalBorder(anchor.side) ? anchor.y : anchor.x;
    const otherOrtho = isVerticalBorder(anchor.side) ? otherCenter.y : otherCenter.x;
    bySide[anchor.side].push({
      edge,
      isStart,
      idealCoord,
      otherOrtho,
      pairOrder: edge.from_id < edge.to_id ? 0 : 1,
    });
  }

  for (const side of ['left', 'right', 'top', 'bottom'] as const) {
    const group = bySide[side];
    if (group.length === 0) {
      continue;
    }
    const first = group[0];
    if (group.length === 1 && first !== undefined) {
      const coord = roundCoord(first.idealCoord);
      result.set(first.edge.id, first.isStart ? { startCoord: coord } : { endCoord: coord });
      continue;
    }

    group.sort((a, b) => {
      if (a.otherOrtho !== b.otherOrtho) {
        return a.otherOrtho - b.otherOrtho;
      }
      if (a.pairOrder !== b.pairOrder) {
        return a.pairOrder - b.pairOrder;
      }
      return a.edge.id.localeCompare(b.edge.id);
    });

    const { min, max } = faceRange(nodeRect, side);
    const usable = Math.max(0, max - min);
    const step = Math.min(PORT_SLOT_STEP, usable / Math.max(1, group.length - 1));
    const groupSpan = step * (group.length - 1);
    let idealSum = 0;
    for (const item of group) {
      idealSum += item.idealCoord;
    }
    const avgIdeal = idealSum / group.length;
    const center = clamp(avgIdeal, min + groupSpan / 2, max - groupSpan / 2);

    for (let index = 0; index < group.length; index += 1) {
      const item = group[index];
      if (item === undefined) {
        continue;
      }
      const coord = roundCoord(center + (index - (group.length - 1) / 2) * step);
      const prev = result.get(item.edge.id);
      result.set(
        item.edge.id,
        item.isStart ? { ...prev, startCoord: coord } : { ...prev, endCoord: coord },
      );
    }
  }

  return result;
}

/**
 * Convenience batch helper computing `{ fromCoord, toCoord }` for a list of edges.
 */
export function computeEdgeEndpointsMap(
  edges: readonly EdgeEndpointRef[],
  rectOf: (id: string) => CardRect | undefined,
): ReadonlyMap<string, EdgePortOffsets> {
  const incidentByNode = new Map<string, EdgeEndpointRef[]>();
  for (const edge of edges) {
    if (edge.from_id === edge.to_id) {
      continue;
    }
    let fromList = incidentByNode.get(edge.from_id);
    if (fromList === undefined) {
      fromList = [];
      incidentByNode.set(edge.from_id, fromList);
    }
    fromList.push(edge);

    let toList = incidentByNode.get(edge.to_id);
    if (toList === undefined) {
      toList = [];
      incidentByNode.set(edge.to_id, toList);
    }
    toList.push(edge);
  }

  const out = new Map<string, EdgePortOffsets>();
  for (const [nodeId, incident] of incidentByNode) {
    const facePorts = computeNodeFacePorts(nodeId, incident, rectOf);
    for (const [edgeId, entry] of facePorts) {
      const prev = out.get(edgeId);
      out.set(edgeId, {
        fromCoord: entry.startCoord ?? prev?.fromCoord,
        toCoord: entry.endCoord ?? prev?.toCoord,
      });
    }
  }
  return out;
}
