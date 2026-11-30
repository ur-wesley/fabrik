import { DEFAULT_CARD_H, DEFAULT_CARD_W, type CardRect } from './edge-geometry';
import type { WorldPos } from './node-geometry-store';

export interface FindFreeCanvasPosOptions {
  readonly gridSize?: number;
  readonly maxRowWidth?: number;
  readonly gapX?: number;
  readonly gapY?: number;
  readonly cardWidth?: number;
  readonly cardHeight?: number;
}

const DEFAULT_GAP_X = 24;
const DEFAULT_GAP_Y = 30;
const DEFAULT_ROW_WIDTH = 960;

function snapCoord(value: number, gridSize: number): number {
  if (gridSize <= 0) {
    return Math.round(value);
  }
  return Math.round(value / gridSize) * gridSize;
}

function stepSize(minSpan: number, gridSize: number): number {
  if (gridSize <= 0) {
    return Math.ceil(minSpan);
  }
  return Math.ceil(minSpan / gridSize) * gridSize;
}

function rectsOverlap(a: CardRect, b: CardRect, gapX: number, gapY: number): boolean {
  return (
    a.x < b.x + b.width + gapX &&
    a.x + a.width + gapX > b.x &&
    a.y < b.y + b.height + gapY &&
    a.y + a.height + gapY > b.y
  );
}

function collidesAny(
  candidate: CardRect,
  occupied: readonly CardRect[],
  gapX: number,
  gapY: number,
): boolean {
  for (const rect of occupied) {
    if (rectsOverlap(candidate, rect, gapX, gapY)) {
      return true;
    }
  }
  return false;
}

/**
 * Returns a snapped world coordinate near `preferred` that does not overlap any
 * `occupied` card bounding boxes (including clearance gaps). When `preferred` is
 * occupied, scans columns across `maxRowWidth` before wrapping to the next row.
 */
export function findFreeCanvasPos(
  preferred: WorldPos,
  occupied: readonly CardRect[],
  opts: FindFreeCanvasPosOptions = {},
): WorldPos {
  const gridSize = opts.gridSize ?? 0;
  const gapX = opts.gapX ?? DEFAULT_GAP_X;
  const gapY = opts.gapY ?? DEFAULT_GAP_Y;
  const cardWidth = opts.cardWidth ?? DEFAULT_CARD_W;
  const cardHeight = opts.cardHeight ?? DEFAULT_CARD_H;
  const baseX = snapCoord(preferred.x, gridSize);
  const baseY = snapCoord(preferred.y, gridSize);

  const initial: CardRect = { x: baseX, y: baseY, width: cardWidth, height: cardHeight };
  if (!collidesAny(initial, occupied, gapX, gapY)) {
    return { x: baseX, y: baseY };
  }

  const colStep = stepSize(cardWidth + gapX, gridSize);
  const rowStep = stepSize(cardHeight + gapY, gridSize);
  const rowWidth = Math.max(colStep, opts.maxRowWidth ?? DEFAULT_ROW_WIDTH);
  const cols = Math.max(1, Math.floor(rowWidth / colStep));
  const maxRows = occupied.length + 16;

  for (let row = 0; row <= maxRows; row += 1) {
    const y = snapCoord(baseY + row * rowStep, gridSize);
    for (let col = 0; col < cols; col += 1) {
      const x = snapCoord(baseX + col * colStep, gridSize);
      if (!collidesAny({ x, y, width: cardWidth, height: cardHeight }, occupied, gapX, gapY)) {
        return { x, y };
      }
    }
  }

  return {
    x: baseX,
    y: snapCoord(baseY + (maxRows + 1) * rowStep, gridSize),
  };
}
