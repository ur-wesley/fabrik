import { describe, expect, test } from 'bun:test';
import {
  CORNER_PADDING,
  DEFAULT_CARD_H,
  DEFAULT_CARD_W,
  EDGE_BORDER_GAP,
  PORT_SLOT_STEP,
  applyBorderGap,
  borderAnchorToward,
  computeEdgeEndpointsMap,
  routeCanvasEdge,
  shortestBorderPair,
  type CardRect,
} from './edge-geometry';

function rect(x: number, y: number, w = DEFAULT_CARD_W, h = DEFAULT_CARD_H): CardRect {
  return { x, y, width: w, height: h };
}

function mustNum(value: number | undefined, label: string): number {
  if (value === undefined) {
    throw new Error(`Expected defined ${label}`);
  }
  return value;
}

function mustEntry<T>(value: T | undefined, label: string): T {
  if (value === undefined) {
    throw new Error(`Expected defined ${label}`);
  }
  return value;
}

function parseCubic(pathD: string): readonly number[] | null {
  const match =
    /^M (-?[\d.]+) (-?[\d.]+) C (-?[\d.]+) (-?[\d.]+), (-?[\d.]+) (-?[\d.]+), (-?[\d.]+) (-?[\d.]+)$/u.exec(
      pathD,
    );
  if (match === null) {
    return null;
  }
  return match.slice(1).map((token) => Number.parseFloat(token));
}

describe('shortestBorderPair', () => {
  test('horizontal gap at overlap mid Y when Y ranges overlap', () => {
    const from = rect(0, 50);
    const to = rect(400, 40);
    const [a, b] = shortestBorderPair(from, to);
    const midY = (Math.max(from.y, to.y) + Math.min(from.y + from.height, to.y + to.height)) / 2;
    expect(a.side).toBe('right');
    expect(b.side).toBe('left');
    expect(a.x).toBeCloseTo(from.x + from.width, 5);
    expect(b.x).toBeCloseTo(to.x, 5);
    expect(a.y).toBeCloseTo(midY, 5);
    expect(b.y).toBeCloseTo(midY, 5);
  });

  test('vertical gap at overlap mid X when X ranges overlap', () => {
    const from = rect(40, 0);
    const to = rect(30, 300);
    const [a, b] = shortestBorderPair(from, to);
    const midX = (Math.max(from.x, to.x) + Math.min(from.x + from.width, to.x + to.width)) / 2;
    expect(a.side).toBe('bottom');
    expect(b.side).toBe('top');
    expect(a.y).toBeCloseTo(from.y + from.height, 5);
    expect(b.y).toBeCloseTo(to.y, 5);
    expect(a.x).toBeCloseTo(midX, 5);
    expect(b.x).toBeCloseTo(midX, 5);
  });

  test('diagonal horizontal-dominant pair uses corner-padded right/left faces instead of sharp corners', () => {
    const from = rect(0, 0);
    const to = rect(400, 300);
    // gapX = 160 >= gapY = 150 -> horizontal dominant (right -> left)
    const [a, b] = shortestBorderPair(from, to);
    expect(a.side).toBe('right');
    expect(b.side).toBe('left');
    expect(a.x).toBeCloseTo(from.x + from.width, 5);
    expect(a.y).toBeCloseTo(from.y + from.height - CORNER_PADDING, 5);
    expect(b.x).toBeCloseTo(to.x, 5);
    expect(b.y).toBeCloseTo(to.y + CORNER_PADDING, 5);
  });

  test('diagonal vertical-dominant pair uses corner-padded bottom/top faces', () => {
    const from = rect(0, 0);
    const to = rect(250, 320);
    // gapX = 10 < gapY = 170 -> vertical dominant (bottom -> top)
    const [a, b] = shortestBorderPair(from, to);
    expect(a.side).toBe('bottom');
    expect(b.side).toBe('top');
    expect(a.x).toBeCloseTo(from.x + from.width - CORNER_PADDING, 5);
    expect(a.y).toBeCloseTo(from.y + from.height, 5);
    expect(b.x).toBeCloseTo(to.x + CORNER_PADDING, 5);
    expect(b.y).toBeCloseTo(to.y, 5);
  });
});

describe('borderAnchorToward', () => {
  test('identical centers does not produce NaN', () => {
    const r = rect(10, 10);
    const c = { x: r.x + r.width / 2, y: r.y + r.height / 2 };
    const a = borderAnchorToward(r, c);
    expect(Number.isFinite(a.x)).toBe(true);
    expect(Number.isFinite(a.y)).toBe(true);
    const route = routeCanvasEdge(r, r, true);
    expect(Number.isFinite(route.start.x)).toBe(true);
    expect(Number.isFinite(route.end.x)).toBe(true);
    expect(route.pathD).toContain('M');
  });
});

describe('applyBorderGap', () => {
  test('moves points outward from the border', () => {
    const anchor = { x: 240, y: 75, side: 'right' as const };
    const gap = applyBorderGap(anchor, EDGE_BORDER_GAP);
    expect(gap.x).toBeCloseTo(anchor.x + EDGE_BORDER_GAP, 5);
    expect(gap.y).toBeCloseTo(anchor.y, 5);
  });
});

describe('routeCanvasEdge', () => {
  test('side by side uses shortest horizontal anchors', () => {
    const from = rect(0, 50);
    const to = rect(400, 40);
    const route = routeCanvasEdge(from, to, false);
    const [fromBorder, toBorder] = shortestBorderPair(from, to);
    const startExpected = applyBorderGap(fromBorder);
    const endExpected = applyBorderGap(toBorder);
    expect(route.start.x).toBeCloseTo(startExpected.x, 1);
    expect(route.start.y).toBeCloseTo(startExpected.y, 1);
    expect(route.end.x).toBeCloseTo(endExpected.x, 1);
    expect(route.end.y).toBeCloseTo(endExpected.y, 1);
    expect(route.straight).toBe(true);
  });

  test('diagonal uses face-normal cubic S-curve when curved pref is on', () => {
    const route = routeCanvasEdge(rect(0, 0), rect(400, 300), true);
    expect(route.straight).toBe(false);
    const coords = parseCubic(route.pathD);
    expect(coords).not.toBeNull();
    const list = mustEntry(coords ?? undefined, 'coords');
    const sx = mustNum(list[0], 'sx');
    const sy = mustNum(list[1], 'sy');
    const c1x = mustNum(list[2], 'c1x');
    const c1y = mustNum(list[3], 'c1y');
    const c2x = mustNum(list[4], 'c2x');
    const c2y = mustNum(list[5], 'c2y');
    const ex = mustNum(list[6], 'ex');
    const ey = mustNum(list[7], 'ey');
    // Leaves right face horizontally (c1y === sy, c1x > sx) and enters left face horizontally (c2y === ey, c2x < ex)
    expect(c1y).toBeCloseTo(sy, 1);
    expect(c1x).toBeGreaterThan(sx);
    expect(c2y).toBeCloseTo(ey, 1);
    expect(c2x).toBeLessThan(ex);
  });

  test('curved aligned horizontal pair stays collinear along face normal without hammock bow', () => {
    const from = rect(0, 0);
    const to = rect(400, 0);
    const route = routeCanvasEdge(from, to, true);
    expect(route.straight).toBe(false);
    const coords = parseCubic(route.pathD);
    expect(coords).not.toBeNull();
    const list = mustEntry(coords ?? undefined, 'coords');
    const sy = mustNum(list[1], 'sy');
    const c1y = mustNum(list[3], 'c1y');
    const c2y = mustNum(list[5], 'c2y');
    const ey = mustNum(list[7], 'ey');
    expect(c1y).toBeCloseTo(sy, 5);
    expect(c2y).toBeCloseTo(ey, 5);
    expect(route.midpoint.y).toBeCloseTo(sy, 5);
  });

  test('diagonal endpoints respect border gap', () => {
    const from = rect(0, 0);
    const to = rect(400, 300);
    const route = routeCanvasEdge(from, to, false);
    const [fromBorder, toBorder] = shortestBorderPair(from, to);
    expect(route.start.x).toBeCloseTo(applyBorderGap(fromBorder).x, 1);
    expect(route.end.x).toBeCloseTo(applyBorderGap(toBorder).x, 1);
  });

  test('straight route is a line segment', () => {
    const route = routeCanvasEdge(rect(0, 0), rect(400, 0), false);
    expect(route.straight).toBe(true);
    expect(route.pathD).toMatch(/^M -?[\d.]+ -?[\d.]+ L -?[\d.]+ -?[\d.]+$/u);
    expect(route.midpoint.x).toBeCloseTo((route.start.x + route.end.x) / 2, 1);
  });

  test('straight diagonal stays a line segment', () => {
    const route = routeCanvasEdge(rect(0, 0), rect(400, 300), false);
    expect(route.straight).toBe(true);
    expect(route.pathD).toMatch(/^M -?[\d.]+ -?[\d.]+ L /u);
  });
});

describe('computeEdgeEndpointsMap', () => {
  test('fans out multiple edges on the same face ordered by target Y without crossing', () => {
    const rects = new Map<string, CardRect>([
      ['p', rect(0, 200)],
      ['c1', rect(360, 0)],
      ['c2', rect(360, 200)],
      ['c3', rect(360, 400)],
    ]);
    const edges = [
      { id: 'e3', from_id: 'p', to_id: 'c3' },
      { id: 'e1', from_id: 'p', to_id: 'c1' },
      { id: 'e2', from_id: 'p', to_id: 'c2' },
    ];
    const map = computeEdgeEndpointsMap(edges, (id) => rects.get(id));
    const p1From = mustNum(map.get('e1')?.fromCoord, 'e1.fromCoord');
    const p2From = mustNum(map.get('e2')?.fromCoord, 'e2.fromCoord');
    const p3From = mustNum(map.get('e3')?.fromCoord, 'e3.fromCoord');
    // Ordered top-to-bottom on parent's right face, spaced by PORT_SLOT_STEP
    expect(p1From).toBeLessThan(p2From);
    expect(p2From).toBeLessThan(p3From);
    expect(p2From - p1From).toBeCloseTo(PORT_SLOT_STEP, 5);
    expect(p3From - p2From).toBeCloseTo(PORT_SLOT_STEP, 5);
    // All coords respect corner padding
    expect(p1From).toBeGreaterThanOrEqual(200 + CORNER_PADDING);
    expect(p3From).toBeLessThanOrEqual(200 + DEFAULT_CARD_H - CORNER_PADDING);
  });

  test('separates bidirectional A->B and B->A edges cleanly without crossing', () => {
    const rects = new Map<string, CardRect>([
      ['a', rect(0, 100)],
      ['b', rect(360, 100)],
    ]);
    const edges = [
      { id: 'e-ab', from_id: 'a', to_id: 'b' },
      { id: 'e-ba', from_id: 'b', to_id: 'a' },
    ];
    const map = computeEdgeEndpointsMap(edges, (id) => rects.get(id));
    const abFrom = mustNum(map.get('e-ab')?.fromCoord, 'ab.fromCoord');
    const abTo = mustNum(map.get('e-ab')?.toCoord, 'ab.toCoord');
    const baFrom = mustNum(map.get('e-ba')?.fromCoord, 'ba.fromCoord');
    const baTo = mustNum(map.get('e-ba')?.toCoord, 'ba.toCoord');
    expect(abFrom).not.toBeCloseTo(baTo, 1);
    expect(Math.abs(abFrom - baTo)).toBeCloseTo(PORT_SLOT_STEP, 5);
    // Symmetric alignment across both faces so edges run parallel
    expect(abFrom).toBeCloseTo(abTo, 5);
    expect(baFrom).toBeCloseTo(baTo, 5);
  });
});
