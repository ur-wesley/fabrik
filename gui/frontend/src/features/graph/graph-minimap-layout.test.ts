import { describe, expect, test } from 'bun:test';
import {
  MINIMAP_BOX_H,
  MINIMAP_BOX_W,
  MINIMAP_INSET,
  computeMinimapTransform,
  nodeCenterInMinimap,
  nodeRectInMinimap,
  worldToMinimap,
} from './graph-minimap-layout';

describe('computeMinimapTransform', () => {
  test('fits node extents and viewport into the minimap content box', () => {
    const nodes = [
      { x: 0, y: 0, w: 240, h: 150 },
      { x: 520, y: 180, w: 240, h: 150 },
    ];
    const viewport = { x: 80, y: 40, width: 900, height: 700 };
    const t = computeMinimapTransform(nodes, viewport);
    let maxBx = 0;
    let maxBy = 0;
    for (const node of nodes) {
      const rect = nodeRectInMinimap(node, t);
      if (rect.x < t.offsetX) {
        expect(rect.x).toBeGreaterThanOrEqual(t.offsetX);
      }
      if (rect.y < t.offsetY) {
        expect(rect.y).toBeGreaterThanOrEqual(t.offsetY);
      }
      maxBx = Math.max(maxBx, rect.x + rect.w);
      maxBy = Math.max(maxBy, rect.y + rect.h);
    }
    const viewCorner = worldToMinimap(viewport.x + viewport.width, viewport.y + viewport.height, t);
    maxBx = Math.max(maxBx, viewCorner.bx);
    maxBy = Math.max(maxBy, viewCorner.by);
    expect(maxBx).toBeLessThanOrEqual(MINIMAP_BOX_W - MINIMAP_INSET + 1);
    expect(maxBy).toBeLessThanOrEqual(MINIMAP_BOX_H - MINIMAP_INSET + 1);
  });

  test('viewport frame moves when panning inside node bounds', () => {
    const first = { x: 200, y: 200, w: 240, h: 150 };
    const nodes = [first];
    const base = computeMinimapTransform(nodes, { x: 210, y: 210, width: 150, height: 100 });
    const panned = computeMinimapTransform(nodes, { x: 250, y: 220, width: 150, height: 100 });
    const nodeBox = nodeRectInMinimap(first, base);
    const nodeBoxPanned = nodeRectInMinimap(first, panned);
    expect(nodeBox.x).toBeCloseTo(nodeBoxPanned.x, 1);
    expect(nodeBox.y).toBeCloseTo(nodeBoxPanned.y, 1);
    const viewA = worldToMinimap(210, 210, base);
    const viewB = worldToMinimap(250, 220, panned);
    expect(viewA.bx).not.toBeCloseTo(viewB.bx, 0);
  });

  test('node rect center matches node center mapping', () => {
    const node = { x: 0, y: 0, w: 240, h: 150 };
    const viewport = { x: 0, y: 0, width: 1200, height: 900 };
    const t = computeMinimapTransform([node], viewport);
    const rect = nodeRectInMinimap(node, t);
    const center = nodeCenterInMinimap(node, t);
    expect(center.cx).toBeCloseTo(rect.x + rect.w / 2, 3);
    expect(center.cy).toBeCloseTo(rect.y + rect.h / 2, 3);
    expect(rect.w).toBeGreaterThan(MINIMAP_INSET);
  });
});
