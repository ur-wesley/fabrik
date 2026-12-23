import { describe, expect, test } from 'bun:test';
import { runLayoutRequest } from './graph-layout.worker';

describe('graph layout worker fixed nodes', () => {
  test('a fixed node keeps its position exactly while other nodes relax', () => {
    const result = runLayoutRequest({
      nodes: [
        { id: 'pinned', x: 10, y: 20, size: 8, fixed: true },
        { id: 'free', x: 200, y: 20, size: 8 },
        { id: 'other', x: 200, y: 180, size: 8 },
      ],
      edges: [
        { src: 'pinned', dst: 'free' },
        { src: 'free', dst: 'other' },
      ],
      ticks: 200,
    });
    expect(result.positions['pinned']).toEqual({ x: 10, y: 20 });
    const free = result.positions['free'];
    expect(free).toBeDefined();
    expect(Number.isFinite(free?.x ?? Number.NaN)).toBe(true);
    expect(Number.isFinite(free?.y ?? Number.NaN)).toBe(true);
  });

  test('omitting fixed keeps the old lookup behaviour for every node', () => {
    const result = runLayoutRequest({
      nodes: [
        { id: 'a', x: 0, y: 0, size: 6 },
        { id: 'b', x: 120, y: 40, size: 6 },
      ],
      edges: [{ src: 'a', dst: 'b' }],
      ticks: 200,
    });
    expect(Object.keys(result.positions).toSorted()).toEqual(['a', 'b']);
  });
});
