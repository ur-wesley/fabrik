import { describe, expect, test } from 'bun:test';
import {
  computeElkLayout,
  layoutOptionsFor,
  sortNodesForElkModelOrder,
  type LayoutEdgeInput,
  type LayoutNodeInput,
} from './elk-layout';
import { DEFAULT_CARD_H, DEFAULT_CARD_W } from './edge-geometry';

function rectOverlaps(
  a: { readonly x: number; readonly y: number; readonly w: number; readonly h: number },
  b: { readonly x: number; readonly y: number; readonly w: number; readonly h: number },
): boolean {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}

function byId(result: readonly { thought_id: string; x: number; y: number }[]) {
  return new Map(result.map((p) => [p.thought_id, p]));
}

function mustItem<T>(value: T | undefined, label: string): T {
  if (value === undefined) {
    throw new Error(`Expected defined ${label}`);
  }
  return value;
}

describe('sortNodesForElkModelOrder', () => {
  test('orders root kinds before others, then y then x', () => {
    const nodes: LayoutNodeInput[] = [
      { id: 't', kind: 'task', x: 0, y: 0 },
      { id: 's', kind: 'spec', x: 100, y: 200 },
      { id: 'r', kind: 'root', x: 50, y: 100 },
      { id: 'i', kind: 'idea', x: 0, y: 50 },
    ];
    const sorted = sortNodesForElkModelOrder(nodes);
    expect(sorted.map((n) => n.id)).toEqual(['r', 'i', 's', 't']);
  });
});

describe('layoutOptionsFor', () => {
  test('includes model order preservation for layered layout', () => {
    expect(layoutOptionsFor('RIGHT')['elk.layered.considerModelOrder.strategy']).toBe(
      'NODES_AND_EDGES',
    );
    expect(layoutOptionsFor('DOWN')['elk.layered.considerModelOrder.strategy']).toBe(
      'NODES_AND_EDGES',
    );
  });
});

describe('computeElkLayout', () => {
  test('RIGHT: parent left of children, shared child column, parent within children vertical span', async () => {
    const nodes: LayoutNodeInput[] = [
      { id: 'root', width: 240, height: 150, kind: 'root' },
      { id: 'c1', width: 240, height: 150, kind: 'discuss' },
      { id: 'c2', width: 240, height: 150, kind: 'discuss' },
      { id: 'c3', width: 240, height: 150, kind: 'task' },
    ];
    const edges: LayoutEdgeInput[] = [
      { id: 'e1', from_id: 'root', to_id: 'c1' },
      { id: 'e2', from_id: 'root', to_id: 'c2' },
      { id: 'e3', from_id: 'root', to_id: 'c3' },
    ];

    const result = await computeElkLayout(nodes, edges, { direction: 'RIGHT', gridSize: 0 });
    const map = byId(result);
    const root = mustItem(map.get('root'), 'root');
    const c1 = mustItem(map.get('c1'), 'c1');
    const c2 = mustItem(map.get('c2'), 'c2');
    const c3 = mustItem(map.get('c3'), 'c3');

    expect(root.x).toBeLessThan(c1.x);
    expect(c1.x).toBe(c2.x);
    expect(c2.x).toBe(c3.x);

    const childYs = [c1.y, c2.y, c3.y];
    const minChildY = Math.min(...childYs);
    const maxChildY = Math.max(...childYs);
    expect(root.y).toBeGreaterThanOrEqual(minChildY);
    expect(root.y).toBeLessThanOrEqual(maxChildY);
  });

  test('DOWN: parent above children', async () => {
    const nodes: LayoutNodeInput[] = [
      { id: 'a1', width: DEFAULT_CARD_W, height: DEFAULT_CARD_H },
      { id: 'a2', width: DEFAULT_CARD_W, height: DEFAULT_CARD_H },
    ];
    const edges: LayoutEdgeInput[] = [{ id: 'ea', from_id: 'a1', to_id: 'a2' }];

    const result = await computeElkLayout(nodes, edges, { direction: 'DOWN', gridSize: 0 });
    const map = byId(result);
    expect(mustItem(map.get('a1'), 'a1').y).toBeLessThan(mustItem(map.get('a2'), 'a2').y);
  });

  test('snaps positions to gridSize 24', async () => {
    const nodes: LayoutNodeInput[] = [
      { id: 'n1', width: 240, height: 180 },
      { id: 'n2', width: 240, height: 220 },
    ];
    const edges: LayoutEdgeInput[] = [{ id: 'e1', from_id: 'n1', to_id: 'n2' }];

    const result = await computeElkLayout(nodes, edges, { direction: 'RIGHT', gridSize: 24 });
    for (const p of result) {
      expect(p.x % 24).toBe(0);
      expect(p.y % 24).toBe(0);
    }
  });

  test('no rectangle overlap on cyclic graph after layout', async () => {
    const nodes: LayoutNodeInput[] = [
      { id: 'n1', width: 240, height: 180 },
      { id: 'n2', width: 240, height: 220 },
      { id: 'n3', width: 240, height: 150 },
    ];
    const edges: LayoutEdgeInput[] = [
      { id: 'e1', from_id: 'n1', to_id: 'n2' },
      { id: 'e2', from_id: 'n2', to_id: 'n1' },
      { id: 'e3', from_id: 'n2', to_id: 'n3' },
      { id: 'e4', from_id: 'n3', to_id: 'n1' },
    ];

    const result = await computeElkLayout(nodes, edges, { direction: 'RIGHT', gridSize: 0 });
    expect(result).toHaveLength(3);

    const sizeMap = new Map(nodes.map((n) => [n.id, { w: n.width ?? 240, h: n.height ?? 150 }]));
    for (let i = 0; i < result.length; i += 1) {
      for (let j = i + 1; j < result.length; j += 1) {
        const a = mustItem(result[i], `result[${i}]`);
        const b = mustItem(result[j], `result[${j}]`);
        const sa = mustItem(sizeMap.get(a.thought_id), a.thought_id);
        const sb = mustItem(sizeMap.get(b.thought_id), b.thought_id);
        expect(
          rectOverlaps({ x: a.x, y: a.y, w: sa.w, h: sa.h }, { x: b.x, y: b.y, w: sb.w, h: sb.h }),
        ).toBe(false);
      }
    }
  });

  test('packs disconnected components without overlap', async () => {
    const nodes: LayoutNodeInput[] = [
      { id: 'a1' },
      { id: 'a2' },
      { id: 'b1' },
      { id: 'b2' },
      { id: 's1' },
    ];
    const edges: LayoutEdgeInput[] = [
      { id: 'ea', from_id: 'a1', to_id: 'a2' },
      { id: 'eb', from_id: 'b1', to_id: 'b2' },
    ];

    const result = await computeElkLayout(nodes, edges, { direction: 'DOWN', gridSize: 0 });
    expect(result).toHaveLength(5);
    const map = byId(result);
    expect(mustItem(map.get('a1'), 'a1').y).toBeLessThan(mustItem(map.get('a2'), 'a2').y);
    expect(mustItem(map.get('b1'), 'b1').y).toBeLessThan(mustItem(map.get('b2'), 'b2').y);

    for (let i = 0; i < result.length; i += 1) {
      for (let j = i + 1; j < result.length; j += 1) {
        const a = mustItem(result[i], `result[${i}]`);
        const b = mustItem(result[j], `result[${j}]`);
        expect(
          rectOverlaps(
            { x: a.x, y: a.y, w: DEFAULT_CARD_W, h: DEFAULT_CARD_H },
            { x: b.x, y: b.y, w: DEFAULT_CARD_W, h: DEFAULT_CARD_H },
          ),
        ).toBe(false);
      }
    }
  });

  test('ignores auto_linked and cross-tree relates; preserves relates-only trees', async () => {
    const nodes: LayoutNodeInput[] = [
      { id: 's1', kind: 'spec' },
      { id: 't1', kind: 'task' },
      { id: 's2', kind: 'spec' },
      { id: 't2', kind: 'task' },
      { id: 's3', kind: 'spec' },
      { id: 'ctx3', kind: 'context' },
    ];
    const edges: LayoutEdgeInput[] = [
      { id: 'e1', from_id: 't1', to_id: 's1', kind: 'implements', auto_linked: false },
      { id: 'e2', from_id: 's2', to_id: 't2', kind: 'leads_to', auto_linked: false },
      { id: 'e3', from_id: 's3', to_id: 'ctx3', kind: 'relates', auto_linked: false },
      { id: 'noise-1', from_id: 't1', to_id: 's2', kind: 'relates', auto_linked: true },
      { id: 'noise-2', from_id: 't1', to_id: 't2', kind: 'relates', auto_linked: false },
    ];

    const result = await computeElkLayout(nodes, edges, { direction: 'RIGHT', gridSize: 0 });
    const map = byId(result);

    expect(mustItem(map.get('s1'), 's1').x).toBeLessThan(mustItem(map.get('t1'), 't1').x);
    expect(mustItem(map.get('s2'), 's2').x).toBeLessThan(mustItem(map.get('t2'), 't2').x);
    expect(mustItem(map.get('s3'), 's3').x).toBeLessThan(mustItem(map.get('ctx3'), 'ctx3').x);
    expect(mustItem(map.get('s2'), 's2').x).toBe(mustItem(map.get('s1'), 's1').x);
  });

  test('DOWN: sibling discuss nodes keep top-to-bottom model order when y differs', async () => {
    const nodes: LayoutNodeInput[] = [
      { id: 'parent', kind: 'feature', x: 0, y: 0 },
      { id: 'c-top', kind: 'discuss', x: 0, y: 40 },
      { id: 'c-mid', kind: 'discuss', x: 0, y: 120 },
      { id: 'c-bot', kind: 'discuss', x: 0, y: 200 },
    ];
    const edges: LayoutEdgeInput[] = [
      { id: 'e1', from_id: 'parent', to_id: 'c-top' },
      { id: 'e2', from_id: 'parent', to_id: 'c-mid' },
      { id: 'e3', from_id: 'parent', to_id: 'c-bot' },
    ];

    const result = await computeElkLayout(nodes, edges, { direction: 'DOWN', gridSize: 0 });
    const map = byId(result);
    expect(mustItem(map.get('parent'), 'parent').y).toBeLessThan(
      mustItem(map.get('c-top'), 'c-top').y,
    );
    expect(mustItem(map.get('c-top'), 'c-top').y).toBeLessThanOrEqual(
      mustItem(map.get('c-mid'), 'c-mid').y,
    );
    expect(mustItem(map.get('c-mid'), 'c-mid').y).toBeLessThanOrEqual(
      mustItem(map.get('c-bot'), 'c-bot').y,
    );
  });
});
