import { describe, expect, test } from 'bun:test';
import {
  buildClusterGraph,
  buildFocusedClusterGraph,
  buildFullGraph,
  compressOutliers,
  graphThemePalette,
  nodeSize,
  shortSymbolLabel,
  toRenderable,
  toSupernodesFromCommunities,
  reduceCanvasEdge,
  reduceCanvasNode,
  type LayoutSeed,
  type ReducerOverlayState,
} from './graph-canvas-model';
import type { CompactNode, EdgeTuple, SnapshotCommunity } from '../../types/graph';

describe('graph-canvas-model', () => {
  test('compressOutliers pulls extreme disconnected points into bounded halo', () => {
    const core = Array.from({ length: 18 }, (_, i) => ({
      id: `c:${i}`,
      x: Math.cos(i) * (500 + i * 100),
      y: Math.sin(i) * (500 + i * 100),
    }));
    const outliers = [
      { id: 'out:1', x: 46000, y: 2000 },
      { id: 'out:2', x: -44000, y: -12000 },
    ];
    const result = compressOutliers([...core, ...outliers]);
    const out1 = result.find((n) => n.id === 'out:1');
    const out2 = result.find((n) => n.id === 'out:2');
    expect(out1).toBeDefined();
    expect(out2).toBeDefined();
    expect(Math.hypot(out1?.x ?? 0, out1?.y ?? 0)).toBeLessThan(8000);
    expect(Math.hypot(out2?.x ?? 0, out2?.y ?? 0)).toBeLessThan(8000);
  });

  test('nodeSize scales meaningfully for typical low PageRank values', () => {
    const leaf = nodeSize(0, 0.006);
    const mid = nodeSize(0.0015, 0.006);
    const hub = nodeSize(0.006, 0.006);
    expect(leaf).toBe(4.5);
    expect(mid).toBeGreaterThan(leaf);
    expect(hub).toBeCloseTo(16, 1);
  });

  test('shortSymbolLabel extracts concise symbol names', () => {
    expect(shortSymbolLabel('sym:cli/graph/layout.go:computeLayout')).toBe('computeLayout');
    expect(shortSymbolLabel('file:gui/src/App.tsx')).toBe('App.tsx');
    expect(shortSymbolLabel('sym:x:Foo', 'CustomName')).toBe('CustomName');
  });

  test('buildClusterGraph preserves inter-community edges through seeded file nodes', () => {
    const nodes: CompactNode[] = [
      { id: 'sym:a.go:A', kind: 'function', path: 'a.go', line: 1 },
      { id: 'sym:b.go:B', kind: 'function', path: 'b.go', line: 1 },
    ];
    const edges: EdgeTuple[] = [
      ['file:a.go', 'file:b.go', 'imports'],
      ['sym:a.go:A', 'sym:b.go:B', 'calls'],
      ['sym:a.go:A', 'sym:b.go:B', 'references'],
    ];
    const communities: SnapshotCommunity[] = [
      { id: 1, label: 'pkg-a', size: 2, x: -100, y: 0 },
      { id: 2, label: 'pkg-b', size: 2, x: 100, y: 0 },
    ];
    const seeds = new Map<string, LayoutSeed>([
      ['file:a.go', { x: -100, y: 0, comm: 1 }],
      ['file:b.go', { x: 100, y: 0, comm: 2 }],
      ['sym:a.go:A', { x: -100, y: 10, comm: 1, pr: 0.004, name: 'A' }],
      ['sym:b.go:B', { x: 100, y: 10, comm: 2, pr: 0.002, name: 'B' }],
    ]);

    const built = buildClusterGraph({ nodes, edges, groups: [], communities, seeds });
    expect(built.nodes).toHaveLength(2);
    expect(built.edges).toHaveLength(1);
    expect(built.edges[0]?.weight).toBe(3);
    expect(built.edges[0]?.size).toBeGreaterThan(1);
  });

  test('buildFocusedClusterGraph includes community nodes plus 1-hop neighbors', () => {
    const nodes: CompactNode[] = [
      { id: 'n1', kind: 'function', path: 'a.go', line: 1 },
      { id: 'n2', kind: 'function', path: 'a.go', line: 2 },
      { id: 'n3', kind: 'function', path: 'b.go', line: 1 },
      { id: 'n4', kind: 'function', path: 'c.go', line: 1 },
    ];
    const edges: EdgeTuple[] = [
      ['n1', 'n2', 'calls'],
      ['n2', 'n3', 'calls'],
      ['n3', 'n4', 'calls'],
    ];
    const seeds = new Map<string, LayoutSeed>([
      ['n1', { x: 0, y: 0, comm: 1, name: 'n1' }],
      ['n2', { x: 10, y: 0, comm: 1, name: 'n2' }],
      ['n3', { x: 50, y: 0, comm: 2, name: 'n3' }],
      ['n4', { x: 90, y: 0, comm: 3, name: 'n4' }],
    ]);

    const focused = buildFocusedClusterGraph({ communityId: 1, nodes, edges, groups: [], seeds });
    const ids = focused.nodes.map((n) => n.id);
    expect(ids).toEqual(['n1', 'n2', 'n3']);
    expect(focused.edges).toHaveLength(2);
  });

  test('buildFullGraph and toRenderable produce valid finite coordinates and theme contrast', () => {
    const nodes: CompactNode[] = [
      { id: 'sym:x.ts:Alpha', kind: 'function', path: 'x.ts', line: 10 },
      { id: 'sym:y.ts:Beta', kind: 'struct', path: 'y.ts', line: 20 },
    ];
    const edges: EdgeTuple[] = [['sym:x.ts:Alpha', 'sym:y.ts:Beta', 'calls']];
    const renderable = toRenderable(nodes, []);
    expect(renderable).toHaveLength(2);
    expect(renderable[0]?.label).toBe('Alpha');

    const full = buildFullGraph({ nodes, edges, groups: [] });
    expect(full.edges).toHaveLength(1);

    const dark = graphThemePalette(true);
    const light = graphThemePalette(false);
    expect(dark.labelColor).not.toBe('#000');
    expect(dark.labelColor).not.toBe(light.labelColor);
    expect(dark.backdropColor).not.toBe(light.backdropColor);
  });

  test('toSupernodesFromCommunities produces valid cluster nodes', () => {
    const comms: SnapshotCommunity[] = [{ id: 7, label: 'auth', size: 25, x: 12, y: -8 }];
    const supers = toSupernodesFromCommunities(comms);
    expect(supers[0]?.id).toBe('g:7');
    expect(supers[0]?.label).toBe('auth (25)');
    expect(supers[0]?.size).toBeGreaterThanOrEqual(8);
  });

  test('reduceCanvasNode and reduceCanvasEdge highlight selection, cluster matches, and incident edges', () => {
    const state: ReducerOverlayState = {
      theme: graphThemePalette(true),
      hovered: null,
      selected: 'n1',
      highlights: new Set(['n2']),
      clusterHighlights: new Set(['g:2']),
      selectedCluster: 'g:1',
      useClusters: false,
      hasNode: (id) => id === 'n1' || id === 'n2' || id === 'n3',
      areNeighbors: (a, b) => (a === 'n1' && b === 'n2') || (a === 'n2' && b === 'n1'),
      hasExtremity: (edge, node) => edge === 'e12' && (node === 'n1' || node === 'n2'),
    };
    const sel = reduceCanvasNode('n1', { size: 6, label: 'n1' }, state);
    expect(sel.color).toBe(state.theme.selectedColor);
    expect(sel.labelColor).toBe(state.theme.labelColor);
    expect(sel.labelVisibility).toBe('visible');

    const dimmed = reduceCanvasNode('n3', { size: 6, label: 'n3' }, state);
    expect(dimmed.opacity).toBe(0.16);
    expect(dimmed.label).toBe('');

    const activeEdge = reduceCanvasEdge('e12', { size: 1 }, state);
    expect(activeEdge.color).toBe(state.theme.edgeActiveColor);
    expect(activeEdge.opacity).toBe(0.95);

    const dimmedEdge = reduceCanvasEdge('e23', { size: 1 }, state);
    expect(dimmedEdge.opacity).toBe(0.1);
  });
});
