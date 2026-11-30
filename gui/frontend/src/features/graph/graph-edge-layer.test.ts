import { describe, expect, test } from 'bun:test';
import { DEFAULT_CARD_H, DEFAULT_CARD_W } from './edge-geometry';
import { buildIncidentIndex, createNodeGeometryStore } from './node-geometry-store';

describe('createNodeGeometryStore', () => {
  test('stores and snapshots independent node positions with batch replace and merge', () => {
    const store = createNodeGeometryStore();
    store.batchSetPositions([
      ['a', { x: 10, y: 20 }],
      ['b', { x: 300, y: 40 }],
    ]);
    expect(store.getPos('a')).toEqual({ x: 10, y: 20 });
    expect(store.getPos('b')).toEqual({ x: 300, y: 40 });

    store.setPos('a', { x: 15, y: 25 });
    expect(store.getPos('a')).toEqual({ x: 15, y: 25 });
    expect(store.getPos('b')).toEqual({ x: 300, y: 40 });

    // Replace clears stale nodes not included in the replacement batch
    store.batchSetPositions([['c', { x: 80, y: 90 }]], true);
    expect(store.getPos('a')).toBeUndefined();
    expect(store.getPos('b')).toBeUndefined();
    expect(store.getPos('c')).toEqual({ x: 80, y: 90 });
    expect(store.snapshotPositions()).toEqual({ c: { x: 80, y: 90 } });
  });

  test('combines position or fallback position with measured size in getRect', () => {
    const store = createNodeGeometryStore();
    expect(store.getRect('missing')).toBeUndefined();
    expect(store.getRect('missing', { x: 12, y: 34 })).toEqual({
      x: 12,
      y: 34,
      width: DEFAULT_CARD_W,
      height: DEFAULT_CARD_H,
    });

    store.setPos('n1', { x: 50, y: 80 });
    expect(store.getRect('n1')).toEqual({
      x: 50,
      y: 80,
      width: DEFAULT_CARD_W,
      height: DEFAULT_CARD_H,
    });

    store.batchSetSizes([
      ['n1', { w: 240, h: 192 }],
      ['n2', { w: 240, h: 164 }],
    ]);
    expect(store.getRect('n1')).toEqual({ x: 50, y: 80, width: 240, height: 192 });
    expect(store.getSize('n2')).toEqual({ w: 240, h: 164 });
  });

  test('removes individual node positions and clears all positions cleanly', () => {
    const store = createNodeGeometryStore();
    store.batchSetPositions([
      ['a', { x: 1, y: 2 }],
      ['b', { x: 3, y: 4 }],
    ]);
    store.removeNode('a');
    expect(store.getPos('a')).toBeUndefined();
    expect(store.getPos('b')).toEqual({ x: 3, y: 4 });

    store.clearPositions();
    expect(store.snapshotPositions()).toEqual({});
  });
});

describe('buildIncidentIndex', () => {
  test('indexes incident edges per node and skips self-loops', () => {
    const index = buildIncidentIndex([
      { id: 'e1', from_id: 'a', to_id: 'b' },
      { id: 'e2', from_id: 'a', to_id: 'c' },
      { id: 'e-self', from_id: 'b', to_id: 'b' },
    ]);
    expect(index.get('a')?.map((e) => e.id)).toEqual(['e1', 'e2']);
    expect(index.get('b')?.map((e) => e.id)).toEqual(['e1']);
    expect(index.get('c')?.map((e) => e.id)).toEqual(['e2']);
  });
});
