import { describe, expect, test } from 'bun:test';
import { DEFAULT_CARD_H, DEFAULT_CARD_W, type CardRect } from './edge-geometry';
import { findFreeCanvasPos } from './node-placement';

function overlapsWithGap(a: CardRect, b: CardRect, gapX = 24, gapY = 30): boolean {
  return (
    a.x < b.x + b.width + gapX &&
    a.x + a.width + gapX > b.x &&
    a.y < b.y + b.height + gapY &&
    a.y + a.height + gapY > b.y
  );
}

describe('findFreeCanvasPos', () => {
  test('returns snapped preferred coordinate when board is empty', () => {
    expect(findFreeCanvasPos({ x: 121, y: 119 }, [], { gridSize: 24 })).toEqual({
      x: 120,
      y: 120,
    });
  });

  test('prevents sequential posts at the same preferred point from stacking', () => {
    const placed: CardRect[] = [];
    for (let i = 0; i < 6; i += 1) {
      const pos = findFreeCanvasPos({ x: 120, y: 120 }, placed, { gridSize: 24, maxRowWidth: 800 });
      const nextRect: CardRect = {
        x: pos.x,
        y: pos.y,
        width: DEFAULT_CARD_W,
        height: DEFAULT_CARD_H,
      };
      for (const existing of placed) {
        expect(overlapsWithGap(nextRect, existing)).toBe(false);
      }
      placed.push(nextRect);
    }

    expect(placed[0]).toMatchObject({ x: 120, y: 120 });
    expect(placed[1]?.x).toBeGreaterThan(120);
    expect(placed[1]?.y).toBe(120);
    // Wraps to next row once row width is exceeded
    const wrapped = placed.find((r) => r.y > 120);
    expect(wrapped).toBeDefined();
    expect(wrapped?.x).toBe(120);
  });

  test('clears taller measured existing cards', () => {
    const occupied: readonly CardRect[] = [{ x: 120, y: 120, width: 240, height: 320 }];
    const pos = findFreeCanvasPos({ x: 120, y: 120 }, occupied, { gridSize: 24, maxRowWidth: 264 });
    expect(pos.x).toBe(120);
    expect(pos.y).toBeGreaterThanOrEqual(120 + 320 + 30);
  });
});
