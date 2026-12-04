import { DEFAULT_CARD_H, DEFAULT_CARD_W } from '../../lib/card-dimensions';

export { DEFAULT_CARD_H, DEFAULT_CARD_W };

export type CardSide = 'left' | 'right' | 'top' | 'bottom';

export interface CardRect {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export interface BorderAnchor {
  readonly x: number;
  readonly y: number;
  readonly side: CardSide;
}

export interface EdgePortOffsets {
  readonly fromCoord?: number;
  readonly toCoord?: number;
}

export interface EdgeRoute {
  readonly pathD: string;
  readonly start: { readonly x: number; readonly y: number };
  readonly end: { readonly x: number; readonly y: number };
  readonly midpoint: { readonly x: number; readonly y: number };
  readonly straight: boolean;
}

export interface EdgeEndpointRef {
  readonly id: string;
  readonly from_id: string;
  readonly to_id: string;
}

export interface NodeFacePortEntry {
  readonly startCoord?: number;
  readonly endCoord?: number;
}

export const EDGE_BORDER_GAP = 2;
export const CORNER_PADDING = 14;
export const PORT_SLOT_STEP = 18;

const MIN_BEZIER_TANGENT = 28;
const MAX_BEZIER_TANGENT = 140;

export { computeEdgeEndpointsMap, computeNodeFacePorts } from './edge-ports';

export function roundCoord(value: number): number {
  return Math.round(value * 10) / 10;
}

export function clamp(value: number, min: number, max: number): number {
  if (min >= max) {
    return (min + max) / 2;
  }
  return Math.min(max, Math.max(min, value));
}

export function isVerticalBorder(side: CardSide): boolean {
  return side === 'left' || side === 'right';
}

export function rectCenter(rect: CardRect): { readonly x: number; readonly y: number } {
  return { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 };
}

function rangesOverlap(a0: number, a1: number, b0: number, b1: number): boolean {
  return Math.max(a0, b0) < Math.min(a1, b1);
}

function overlapMid(a0: number, a1: number, b0: number, b1: number): number {
  return (Math.max(a0, b0) + Math.min(a1, b1)) / 2;
}

export function faceRange(
  rect: CardRect,
  side: CardSide,
): { readonly min: number; readonly max: number } {
  if (isVerticalBorder(side)) {
    const pad = Math.min(CORNER_PADDING, rect.height * 0.25);
    return { min: rect.y + pad, max: rect.y + rect.height - pad };
  }
  const pad = Math.min(CORNER_PADDING, rect.width * 0.25);
  return { min: rect.x + pad, max: rect.x + rect.width - pad };
}

function clampToFace(rect: CardRect, side: CardSide, coord: number): number {
  const range = faceRange(rect, side);
  return clamp(coord, range.min, range.max);
}

function anchorOnFace(rect: CardRect, side: CardSide, coord: number): BorderAnchor {
  const clamped = clampToFace(rect, side, coord);
  switch (side) {
    case 'left':
      return { x: rect.x, y: clamped, side };
    case 'right':
      return { x: rect.x + rect.width, y: clamped, side };
    case 'top':
      return { x: clamped, y: rect.y, side };
    case 'bottom':
      return { x: clamped, y: rect.y + rect.height, side };
    default:
      return { x: rect.x, y: clamped, side };
  }
}

function outwardDelta(side: CardSide, gap: number): { readonly dx: number; readonly dy: number } {
  switch (side) {
    case 'left':
      return { dx: -gap, dy: 0 };
    case 'right':
      return { dx: gap, dy: 0 };
    case 'top':
      return { dx: 0, dy: -gap };
    case 'bottom':
      return { dx: 0, dy: gap };
    default:
      return { dx: 0, dy: 0 };
  }
}

export function outwardNormal(side: CardSide): { readonly x: number; readonly y: number } {
  switch (side) {
    case 'left':
      return { x: -1, y: 0 };
    case 'right':
      return { x: 1, y: 0 };
    case 'top':
      return { x: 0, y: -1 };
    case 'bottom':
      return { x: 0, y: 1 };
    default:
      return { x: 0, y: 0 };
  }
}

/**
 * Ray from rect center toward target center; returns the first border hit.
 */
export function borderAnchorToward(
  rect: CardRect,
  target: { readonly x: number; readonly y: number },
): BorderAnchor {
  const { x: cx, y: cy } = rectCenter(rect);
  const dx = target.x - cx;
  const dy = target.y - cy;
  if (dx === 0 && dy === 0) {
    return { x: cx, y: cy, side: 'right' };
  }
  const hw = rect.width / 2;
  const hh = rect.height / 2;
  const absDx = Math.abs(dx);
  const absDy = Math.abs(dy);
  const scaleX = absDx > 0 ? hw / absDx : Number.POSITIVE_INFINITY;
  const scaleY = absDy > 0 ? hh / absDy : Number.POSITIVE_INFINITY;
  const scale = Math.min(scaleX, scaleY);
  const ix = cx + dx * scale;
  const iy = cy + dy * scale;
  if (scale === scaleX) {
    const side: CardSide = dx > 0 ? 'right' : 'left';
    return { x: ix, y: clampToFace(rect, side, iy), side };
  }
  const side: CardSide = dy > 0 ? 'bottom' : 'top';
  return { x: clampToFace(rect, side, ix), y: iy, side };
}

export function shortestBorderPair(
  fromRect: CardRect,
  toRect: CardRect,
): readonly [BorderAnchor, BorderAnchor] {
  const ax0 = fromRect.x;
  const ax1 = fromRect.x + fromRect.width;
  const ay0 = fromRect.y;
  const ay1 = fromRect.y + fromRect.height;
  const bx0 = toRect.x;
  const bx1 = toRect.x + toRect.width;
  const by0 = toRect.y;
  const by1 = toRect.y + toRect.height;

  const overlapX = rangesOverlap(ax0, ax1, bx0, bx1);
  const overlapY = rangesOverlap(ay0, ay1, by0, by1);

  if (overlapX && overlapY) {
    const fromCenter = rectCenter(fromRect);
    const toCenter = rectCenter(toRect);
    return [borderAnchorToward(fromRect, toCenter), borderAnchorToward(toRect, fromCenter)];
  }

  if (overlapY && !overlapX) {
    const y = overlapMid(ay0, ay1, by0, by1);
    if (ax1 <= bx0) {
      return [anchorOnFace(fromRect, 'right', y), anchorOnFace(toRect, 'left', y)];
    }
    return [anchorOnFace(fromRect, 'left', y), anchorOnFace(toRect, 'right', y)];
  }

  if (overlapX && !overlapY) {
    const x = overlapMid(ax0, ax1, bx0, bx1);
    if (ay1 <= by0) {
      return [anchorOnFace(fromRect, 'bottom', x), anchorOnFace(toRect, 'top', x)];
    }
    return [anchorOnFace(fromRect, 'top', x), anchorOnFace(toRect, 'bottom', x)];
  }

  const fromLeft = ax1 <= bx0;
  const fromAbove = ay1 <= by0;
  const gapX = fromLeft ? bx0 - ax1 : ax0 - bx1;
  const gapY = fromAbove ? by0 - ay1 : ay0 - by1;
  const fromCenter = rectCenter(fromRect);
  const toCenter = rectCenter(toRect);

  if (gapX >= gapY) {
    const fromSide: CardSide = fromLeft ? 'right' : 'left';
    const toSide: CardSide = fromLeft ? 'left' : 'right';
    return [
      anchorOnFace(fromRect, fromSide, toCenter.y),
      anchorOnFace(toRect, toSide, fromCenter.y),
    ];
  }

  const fromSide: CardSide = fromAbove ? 'bottom' : 'top';
  const toSide: CardSide = fromAbove ? 'top' : 'bottom';
  return [anchorOnFace(fromRect, fromSide, toCenter.x), anchorOnFace(toRect, toSide, fromCenter.x)];
}

export function applyBorderGap(
  anchor: BorderAnchor,
  gap = EDGE_BORDER_GAP,
): { readonly x: number; readonly y: number } {
  const d = outwardDelta(anchor.side, gap);
  return { x: anchor.x + d.dx, y: anchor.y + d.dy };
}

function cubicMidpoint(
  p0: { readonly x: number; readonly y: number },
  c1: { readonly x: number; readonly y: number },
  c2: { readonly x: number; readonly y: number },
  p3: { readonly x: number; readonly y: number },
): { readonly x: number; readonly y: number } {
  return {
    x: roundCoord(0.125 * p0.x + 0.375 * c1.x + 0.375 * c2.x + 0.125 * p3.x),
    y: roundCoord(0.125 * p0.y + 0.375 * c1.y + 0.375 * c2.y + 0.125 * p3.y),
  };
}

function lineRoute(
  start: { readonly x: number; readonly y: number },
  end: { readonly x: number; readonly y: number },
): EdgeRoute {
  const sx = roundCoord(start.x);
  const sy = roundCoord(start.y);
  const ex = roundCoord(end.x);
  const ey = roundCoord(end.y);
  const midpoint = { x: roundCoord((sx + ex) / 2), y: roundCoord((sy + ey) / 2) };
  return {
    pathD: `M ${String(sx)} ${String(sy)} L ${String(ex)} ${String(ey)}`,
    start: { x: sx, y: sy },
    end: { x: ex, y: ey },
    midpoint,
    straight: true,
  };
}

function curvedRoute(
  start: { readonly x: number; readonly y: number },
  end: { readonly x: number; readonly y: number },
  fromSide: CardSide,
  toSide: CardSide,
): EdgeRoute {
  const dx = end.x - start.x;
  const dy = end.y - start.y;
  const chord = Math.hypot(dx, dy);
  if (chord <= 1e-6) {
    return lineRoute(start, end);
  }
  const sx = roundCoord(start.x);
  const sy = roundCoord(start.y);
  const ex = roundCoord(end.x);
  const ey = roundCoord(end.y);
  const n0 = outwardNormal(fromSide);
  const n1 = outwardNormal(toSide);
  const primarySpan = isVerticalBorder(fromSide) ? Math.abs(dx) : Math.abs(dy);
  const tangent = Math.min(
    MAX_BEZIER_TANGENT,
    Math.max(MIN_BEZIER_TANGENT, primarySpan * 0.5, chord * 0.25),
  );
  const c1x = roundCoord(sx + n0.x * tangent);
  const c1y = roundCoord(sy + n0.y * tangent);
  const c2x = roundCoord(ex + n1.x * tangent);
  const c2y = roundCoord(ey + n1.y * tangent);
  const midpoint = cubicMidpoint(
    { x: sx, y: sy },
    { x: c1x, y: c1y },
    { x: c2x, y: c2y },
    { x: ex, y: ey },
  );
  return {
    pathD: `M ${String(sx)} ${String(sy)} C ${String(c1x)} ${String(c1y)}, ${String(c2x)} ${String(c2y)}, ${String(ex)} ${String(ey)}`,
    start: { x: sx, y: sy },
    end: { x: ex, y: ey },
    midpoint,
    straight: false,
  };
}

function applyCoordOverride(
  rect: CardRect,
  anchor: BorderAnchor,
  coord: number | undefined,
): BorderAnchor {
  if (coord === undefined) {
    return anchor;
  }
  return anchorOnFace(rect, anchor.side, coord);
}

export function routeCanvasEdge(
  fromRect: CardRect,
  toRect: CardRect,
  curved: boolean,
  options?: { readonly gap?: number; readonly offsets?: EdgePortOffsets },
): EdgeRoute {
  const gap = options?.gap ?? EDGE_BORDER_GAP;
  const offsets = options?.offsets;
  const [rawFrom, rawTo] = shortestBorderPair(fromRect, toRect);
  const fromBorder = applyCoordOverride(fromRect, rawFrom, offsets?.fromCoord);
  const toBorder = applyCoordOverride(toRect, rawTo, offsets?.toCoord);
  const start = applyBorderGap(fromBorder, gap);
  const end = applyBorderGap(toBorder, gap);
  if (!curved) {
    return lineRoute(start, end);
  }
  return curvedRoute(start, end, fromBorder.side, toBorder.side);
}
