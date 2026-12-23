import { describe, expect, test } from 'bun:test';
import { linkGeometry } from './link-geometry';

describe('linkGeometry', () => {
  test('starts and ends at the facing borders of two boxes', () => {
    const from = { x: 0, y: 0, width: 100, height: 40 };
    const to = { x: 300, y: 0, width: 100, height: 40 };
    const geometry = linkGeometry(from, to);
    expect(geometry.start).toEqual({ x: 100, y: 20 });
    expect(geometry.end).toEqual({ x: 300, y: 20 });
    expect(geometry.mid).toEqual({ x: 200, y: 20 });
  });

  test('never passes through the node interiors for diagonal boxes', () => {
    const from = { x: 0, y: 0, width: 100, height: 40 };
    const to = { x: 300, y: 200, width: 100, height: 40 };
    const geometry = linkGeometry(from, to);
    const insideFrom =
      geometry.start.x > from.x &&
      geometry.start.x < from.x + from.width &&
      geometry.start.y > from.y &&
      geometry.start.y < from.y + from.height;
    expect(insideFrom).toBe(false);
    expect(geometry.mid.x).toBeGreaterThan(geometry.start.x);
    expect(geometry.mid.y).toBeLessThan(geometry.end.y);
  });

  test('handles identical centres without NaN', () => {
    const box = { x: 10, y: 10, width: 60, height: 30 };
    const geometry = linkGeometry(box, { ...box });
    expect(Number.isFinite(geometry.mid.x)).toBe(true);
    expect(Number.isFinite(geometry.mid.y)).toBe(true);
  });
});
