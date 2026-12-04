import { describe, expect, test } from 'bun:test';
import type {
  TerminalSplitGeometry,
  TerminalSplitHandle,
  TerminalSplitRect,
} from './terminal-split-tree';
import {
  MAX_TERMINAL_SPLIT_RATIO,
  MIN_TERMINAL_SPLIT_RATIO,
  buildLinearSplitTree,
  clampSplitRatio,
  collectLeafSessionIds,
  computeSplitGeometry,
  createLeafNode,
  findParentSplitDirection,
  normalizeTerminalLayout,
  remapTreeLeaves,
  removeLeafFromTree,
  replaceLeafInTree,
  resolveTerminalLayout,
  splitLeafInTree,
  toggleFocusedSplitDirection,
  updateSplitRatio,
} from './terminal-split-tree';
import type { TerminalSplitBranchNode, TerminalSplitNode } from '../types/terminal';

function rectFor(geometry: TerminalSplitGeometry, sessionId: string): TerminalSplitRect {
  const rect = geometry.leafRects.get(sessionId);
  if (rect === undefined) throw new Error(`missing leaf rect for ${sessionId}`);
  return rect;
}

function handleFor(geometry: TerminalSplitGeometry, splitId: string): TerminalSplitHandle {
  const handle = geometry.handles.find((entry) => entry.splitId === splitId);
  if (handle === undefined) throw new Error(`missing handle for ${splitId}`);
  return handle;
}

function requireNode(node: TerminalSplitNode | null): TerminalSplitNode {
  if (node === null) throw new Error('expected a split tree node');
  return node;
}

function requireSplit(node: TerminalSplitNode): TerminalSplitBranchNode {
  if (node.kind !== 'split') throw new Error('expected a split branch');
  return node;
}

function expectRect(actual: TerminalSplitRect, expected: TerminalSplitRect): void {
  expect(actual.left).toBeCloseTo(expected.left, 6);
  expect(actual.top).toBeCloseTo(expected.top, 6);
  expect(actual.width).toBeCloseTo(expected.width, 6);
  expect(actual.height).toBeCloseTo(expected.height, 6);
}

describe('clampSplitRatio', () => {
  test('falls back to an even split for non-finite input', () => {
    expect(clampSplitRatio(Number.NaN)).toBe(0.5);
    expect(clampSplitRatio(Number.POSITIVE_INFINITY)).toBe(0.5);
    expect(clampSplitRatio(Number.NEGATIVE_INFINITY)).toBe(0.5);
  });

  test('clamps to the configured bounds', () => {
    expect(clampSplitRatio(0)).toBe(MIN_TERMINAL_SPLIT_RATIO);
    expect(clampSplitRatio(-4)).toBe(MIN_TERMINAL_SPLIT_RATIO);
    expect(clampSplitRatio(1)).toBe(MAX_TERMINAL_SPLIT_RATIO);
    expect(clampSplitRatio(12)).toBe(MAX_TERMINAL_SPLIT_RATIO);
  });

  test('keeps in-range values untouched', () => {
    expect(clampSplitRatio(0.42)).toBe(0.42);
    expect(clampSplitRatio(MIN_TERMINAL_SPLIT_RATIO)).toBe(MIN_TERMINAL_SPLIT_RATIO);
    expect(clampSplitRatio(MAX_TERMINAL_SPLIT_RATIO)).toBe(MAX_TERMINAL_SPLIT_RATIO);
  });
});

describe('createLeafNode', () => {
  test('creates a leaf node', () => {
    expect(createLeafNode('A')).toEqual({ kind: 'leaf', sessionId: 'A' });
  });
});

describe('buildLinearSplitTree', () => {
  test('returns a single leaf for one pane', () => {
    expect(buildLinearSplitTree(['A'], 'horizontal')).toEqual(createLeafNode('A'));
  });

  test('returns an empty leaf for no panes', () => {
    expect(buildLinearSplitTree([], 'vertical')).toEqual(createLeafNode(''));
  });

  test('builds equal shares for three panes', () => {
    const tree = buildLinearSplitTree(['a', 'b', 'c'], 'vertical');
    expect(collectLeafSessionIds(tree)).toEqual(['a', 'b', 'c']);
    const root = requireSplit(tree);
    expect(root.ratio).toBeCloseTo(1 / 3, 6);
    const geometry = computeSplitGeometry(tree);
    expectRect(rectFor(geometry, 'a'), { left: 0, top: 0, width: 100, height: 100 / 3 });
    expectRect(rectFor(geometry, 'b'), { left: 0, top: 100 / 3, width: 100, height: 100 / 3 });
    expectRect(rectFor(geometry, 'c'), { left: 0, top: 200 / 3, width: 100, height: 100 / 3 });
  });

  test('builds equal shares for four panes', () => {
    const tree = buildLinearSplitTree(['a', 'b', 'c', 'd'], 'horizontal');
    const geometry = computeSplitGeometry(tree);
    expectRect(rectFor(geometry, 'a'), { left: 0, top: 0, width: 25, height: 100 });
    expectRect(rectFor(geometry, 'b'), { left: 25, top: 0, width: 25, height: 100 });
    expectRect(rectFor(geometry, 'c'), { left: 50, top: 0, width: 25, height: 100 });
    expectRect(rectFor(geometry, 'd'), { left: 75, top: 0, width: 25, height: 100 });
  });
});

describe('collectLeafSessionIds', () => {
  test('walks left to right and top to bottom', () => {
    const tree: TerminalSplitBranchNode = {
      kind: 'split',
      id: 'root',
      direction: 'horizontal',
      ratio: 0.5,
      first: {
        kind: 'split',
        id: 'left',
        direction: 'vertical',
        ratio: 0.5,
        first: createLeafNode('A'),
        second: createLeafNode('B'),
      },
      second: createLeafNode('C'),
    };
    expect(collectLeafSessionIds(tree)).toEqual(['A', 'B', 'C']);
  });
});

describe('split geometry: split right then split down', () => {
  const tree = splitLeafInTree(
    splitLeafInTree(createLeafNode('A'), 'A', 'B', 'horizontal', 'split-1'),
    'B',
    'C',
    'vertical',
    'split-2',
  );

  test('places A left, B top-right, C bottom-right', () => {
    const geometry = computeSplitGeometry(tree);
    expectRect(rectFor(geometry, 'A'), { left: 0, top: 0, width: 50, height: 100 });
    expectRect(rectFor(geometry, 'B'), { left: 50, top: 0, width: 50, height: 50 });
    expectRect(rectFor(geometry, 'C'), { left: 50, top: 50, width: 50, height: 50 });
  });

  test('exposes one vertical and one horizontal divider', () => {
    const geometry = computeSplitGeometry(tree);
    expect(geometry.handles).toHaveLength(2);
    const horizontal = handleFor(geometry, 'split-1');
    expect(horizontal.direction).toBe('horizontal');
    expect(horizontal).toEqual({
      splitId: 'split-1',
      direction: 'horizontal',
      ratio: 0.5,
      left: 50,
      top: 0,
      width: 0,
      height: 100,
      containerWidthPct: 100,
      containerHeightPct: 100,
      firstSpanCount: 1,
      secondSpanCount: 1,
    });
    const vertical = handleFor(geometry, 'split-2');
    expect(vertical.direction).toBe('vertical');
    expect(vertical).toEqual({
      splitId: 'split-2',
      direction: 'vertical',
      ratio: 0.5,
      left: 50,
      top: 50,
      width: 50,
      height: 0,
      containerWidthPct: 50,
      containerHeightPct: 100,
      firstSpanCount: 1,
      secondSpanCount: 1,
    });
  });
});

describe('split geometry: split down then split right', () => {
  const tree = splitLeafInTree(
    splitLeafInTree(createLeafNode('A'), 'A', 'B', 'vertical', 'split-1'),
    'B',
    'C',
    'horizontal',
    'split-2',
  );

  test('places A top, B bottom-left, C bottom-right', () => {
    const geometry = computeSplitGeometry(tree);
    expectRect(rectFor(geometry, 'A'), { left: 0, top: 0, width: 100, height: 50 });
    expectRect(rectFor(geometry, 'B'), { left: 0, top: 50, width: 50, height: 50 });
    expectRect(rectFor(geometry, 'C'), { left: 50, top: 50, width: 50, height: 50 });
  });

  test('exposes the expected dividers', () => {
    const geometry = computeSplitGeometry(tree);
    expect(geometry.handles).toHaveLength(2);
    expect(handleFor(geometry, 'split-1')).toEqual({
      splitId: 'split-1',
      direction: 'vertical',
      ratio: 0.5,
      left: 0,
      top: 50,
      width: 100,
      height: 0,
      containerWidthPct: 100,
      containerHeightPct: 100,
      firstSpanCount: 1,
      secondSpanCount: 1,
    });
    expect(handleFor(geometry, 'split-2')).toEqual({
      splitId: 'split-2',
      direction: 'horizontal',
      ratio: 0.5,
      left: 50,
      top: 50,
      width: 0,
      height: 50,
      containerWidthPct: 100,
      containerHeightPct: 50,
      firstSpanCount: 1,
      secondSpanCount: 1,
    });
  });
});

describe('split geometry: four-pane 2x2 grid', () => {
  const tree = splitLeafInTree(
    splitLeafInTree(
      splitLeafInTree(createLeafNode('A'), 'A', 'B', 'horizontal', 'h1'),
      'A',
      'C',
      'vertical',
      'v1',
    ),
    'B',
    'D',
    'vertical',
    'v2',
  );

  test('maps each pane to its quadrant', () => {
    const geometry = computeSplitGeometry(tree);
    expectRect(rectFor(geometry, 'A'), { left: 0, top: 0, width: 50, height: 50 });
    expectRect(rectFor(geometry, 'C'), { left: 0, top: 50, width: 50, height: 50 });
    expectRect(rectFor(geometry, 'B'), { left: 50, top: 0, width: 50, height: 50 });
    expectRect(rectFor(geometry, 'D'), { left: 50, top: 50, width: 50, height: 50 });
  });

  test('reports three dividers with per-axis span counts', () => {
    const geometry = computeSplitGeometry(tree);
    expect(geometry.handles).toHaveLength(3);
    const root = handleFor(geometry, 'h1');
    expect(root.firstSpanCount).toBe(1);
    expect(root.secondSpanCount).toBe(1);
    expect(root.containerWidthPct).toBe(100);
    expect(root.containerHeightPct).toBe(100);
    expect(handleFor(geometry, 'v1')).toEqual({
      splitId: 'v1',
      direction: 'vertical',
      ratio: 0.5,
      left: 0,
      top: 50,
      width: 50,
      height: 0,
      containerWidthPct: 50,
      containerHeightPct: 100,
      firstSpanCount: 1,
      secondSpanCount: 1,
    });
    expect(handleFor(geometry, 'v2')).toEqual({
      splitId: 'v2',
      direction: 'vertical',
      ratio: 0.5,
      left: 50,
      top: 50,
      width: 50,
      height: 0,
      containerWidthPct: 50,
      containerHeightPct: 100,
      firstSpanCount: 1,
      secondSpanCount: 1,
    });
  });
});

describe('computeSplitGeometry', () => {
  test('gives a lone leaf the whole container and no handles', () => {
    const geometry = computeSplitGeometry(createLeafNode('A'));
    expect(geometry.handles).toEqual([]);
    expect(rectFor(geometry, 'A')).toEqual({ left: 0, top: 0, width: 100, height: 100 });
  });
});

describe('removeLeafFromTree', () => {
  test('collapses the parent split to the surviving sibling', () => {
    const tree = buildLinearSplitTree(['a', 'b', 'c'], 'vertical');
    const pruned = requireNode(removeLeafFromTree(tree, 'b'));
    expect(collectLeafSessionIds(pruned)).toEqual(['a', 'c']);
    const root = requireSplit(pruned);
    expect(root.ratio).toBeCloseTo(1 / 3, 6);
  });

  test('returns null when the root itself is removed', () => {
    expect(removeLeafFromTree(createLeafNode('A'), 'A')).toBeNull();
  });

  test('returns the same tree when the session is unknown', () => {
    const tree = buildLinearSplitTree(['a', 'b'], 'horizontal');
    expect(removeLeafFromTree(tree, 'missing')).toBe(tree);
  });

  test('preserves an untouched sibling branch', () => {
    const grid: TerminalSplitBranchNode = {
      kind: 'split',
      id: 'root',
      direction: 'horizontal',
      ratio: 0.5,
      first: {
        kind: 'split',
        id: 'left',
        direction: 'vertical',
        ratio: 0.5,
        first: createLeafNode('A'),
        second: createLeafNode('B'),
      },
      second: {
        kind: 'split',
        id: 'right',
        direction: 'vertical',
        ratio: 0.5,
        first: createLeafNode('C'),
        second: createLeafNode('D'),
      },
    };
    const pruned = requireSplit(requireNode(removeLeafFromTree(grid, 'B')));
    expect(collectLeafSessionIds(pruned)).toEqual(['A', 'C', 'D']);
    expect(pruned.second).toBe(grid.second);
    expect(pruned.first).toEqual(createLeafNode('A'));
  });
});

function branchTree(): TerminalSplitBranchNode {
  return {
    kind: 'split',
    id: 'root',
    direction: 'horizontal',
    ratio: 0.5,
    first: {
      kind: 'split',
      id: 'left',
      direction: 'vertical',
      ratio: 0.5,
      first: createLeafNode('A'),
      second: createLeafNode('B'),
    },
    second: createLeafNode('C'),
  };
}

describe('toggleFocusedSplitDirection', () => {
  test('flips only the focused pane parent split', () => {
    const tree = branchTree();
    const toggled = requireSplit(toggleFocusedSplitDirection(tree, 'B'));
    expect(toggled.direction).toBe('horizontal');
    const left = requireSplit(toggled.first);
    expect(left.id).toBe('left');
    expect(left.direction).toBe('horizontal');
    expect(toggled.second).toEqual(createLeafNode('C'));
  });

  test('flips the root when the focused pane sits directly under it', () => {
    const tree = branchTree();
    const toggled = requireSplit(toggleFocusedSplitDirection(tree, 'C'));
    expect(toggled.direction).toBe('vertical');
    const left = requireSplit(toggled.first);
    expect(left.direction).toBe('vertical');
  });

  test('flips the root when the focused session is unknown', () => {
    const toggled = requireSplit(toggleFocusedSplitDirection(branchTree(), 'missing'));
    expect(toggled.direction).toBe('vertical');
  });

  test('leaves a lone leaf unchanged', () => {
    const leaf = createLeafNode('A');
    expect(toggleFocusedSplitDirection(leaf, 'A')).toBe(leaf);
  });
});

describe('findParentSplitDirection', () => {
  const tree: TerminalSplitBranchNode = {
    kind: 'split',
    id: 'root',
    direction: 'horizontal',
    ratio: 0.5,
    first: {
      kind: 'split',
      id: 'left',
      direction: 'vertical',
      ratio: 0.5,
      first: createLeafNode('A'),
      second: createLeafNode('B'),
    },
    second: createLeafNode('C'),
  };

  test('returns the immediate parent split direction', () => {
    expect(findParentSplitDirection(tree, 'A', 'horizontal')).toBe('vertical');
    expect(findParentSplitDirection(tree, 'B', 'horizontal')).toBe('vertical');
  });

  test('falls back to the root direction when the parent is the root', () => {
    expect(findParentSplitDirection(tree, 'C', 'vertical')).toBe('horizontal');
  });

  test('falls back to the provided direction for a lone leaf', () => {
    expect(findParentSplitDirection(createLeafNode('A'), 'A', 'vertical')).toBe('vertical');
  });

  test('falls back to the root direction for an unknown session', () => {
    expect(findParentSplitDirection(tree, 'missing', 'vertical')).toBe('horizontal');
  });
});

describe('updateSplitRatio', () => {
  test('clamps the updated ratio', () => {
    const tree = buildLinearSplitTree(['a', 'b'], 'horizontal');
    const root = requireSplit(tree);
    expect(requireSplit(updateSplitRatio(tree, root.id, 4)).ratio).toBe(MAX_TERMINAL_SPLIT_RATIO);
    expect(requireSplit(updateSplitRatio(tree, root.id, -1)).ratio).toBe(MIN_TERMINAL_SPLIT_RATIO);
    expect(requireSplit(updateSplitRatio(tree, root.id, Number.NaN)).ratio).toBe(0.5);
  });

  test('updates nested splits without touching the root', () => {
    const tree = buildLinearSplitTree(['a', 'b', 'c'], 'vertical');
    const root = requireSplit(tree);
    const nested = requireSplit(root.second);
    const updated = requireSplit(updateSplitRatio(tree, nested.id, 0.75));
    expect(updated.ratio).toBe(root.ratio);
    expect(requireSplit(updated.second).ratio).toBe(0.75);
  });

  test('returns the same tree for an unknown split id', () => {
    const tree = buildLinearSplitTree(['a', 'b'], 'horizontal');
    expect(updateSplitRatio(tree, 'missing', 0.3)).toBe(tree);
  });
});

describe('replaceLeafInTree', () => {
  test('replaces the matching leaf in place', () => {
    const tree = buildLinearSplitTree(['a', 'b', 'c'], 'vertical');
    const replaced = replaceLeafInTree(tree, 'b', 'b2');
    expect(collectLeafSessionIds(replaced)).toEqual(['a', 'b2', 'c']);
    expect(requireSplit(replaced).ratio).toBe(requireSplit(tree).ratio);
  });

  test('works on a lone leaf', () => {
    expect(replaceLeafInTree(createLeafNode('a'), 'a', 'z')).toEqual(createLeafNode('z'));
  });

  test('returns the same tree for an unknown session', () => {
    const tree = buildLinearSplitTree(['a', 'b'], 'horizontal');
    expect(replaceLeafInTree(tree, 'missing', 'z')).toBe(tree);
  });
});

describe('remapTreeLeaves', () => {
  test('applies the mapping and keeps unmapped leaves', () => {
    const tree = buildLinearSplitTree(['a', 'b', 'c'], 'vertical');
    const mapping = new Map([
      ['a', 'a2'],
      ['c', 'c2'],
    ]);
    expect(collectLeafSessionIds(remapTreeLeaves(tree, mapping))).toEqual(['a2', 'b', 'c2']);
  });

  test('returns the same tree for an empty mapping', () => {
    const tree = buildLinearSplitTree(['a', 'b'], 'horizontal');
    expect(remapTreeLeaves(tree, new Map())).toBe(tree);
  });
});

describe('normalizeTerminalLayout', () => {
  test('builds a legacy tree when no layout exists', () => {
    const layout = normalizeTerminalLayout(undefined, ['a', 'b', 'c'], 'vertical');
    expect(collectLeafSessionIds(layout)).toEqual(['a', 'b', 'c']);
    const root = requireSplit(layout);
    expect(root.direction).toBe('vertical');
    expect(root.ratio).toBeCloseTo(1 / 3, 6);
  });

  test('migrates legacy flat panes with equal proportions', () => {
    const layout = normalizeTerminalLayout(undefined, ['a', 'b', 'c'], 'horizontal');
    const geometry = computeSplitGeometry(layout);
    expect(rectFor(geometry, 'a').width).toBeCloseTo(100 / 3, 6);
    expect(rectFor(geometry, 'b').width).toBeCloseTo(100 / 3, 6);
    expect(rectFor(geometry, 'c').width).toBeCloseTo(100 / 3, 6);
  });

  test('returns a ratio-clamped copy when the session set matches', () => {
    const layout: TerminalSplitBranchNode = {
      kind: 'split',
      id: 'root',
      direction: 'horizontal',
      ratio: 0.95,
      first: createLeafNode('a'),
      second: {
        kind: 'split',
        id: 'nested',
        direction: 'vertical',
        ratio: 0.02,
        first: createLeafNode('b'),
        second: createLeafNode('c'),
      },
    };
    const normalized = normalizeTerminalLayout(layout, ['a', 'b', 'c'], 'vertical');
    const root = requireSplit(normalized);
    expect(root.ratio).toBe(MAX_TERMINAL_SPLIT_RATIO);
    expect(requireSplit(root.second).ratio).toBe(MIN_TERMINAL_SPLIT_RATIO);
    expect(collectLeafSessionIds(normalized)).toEqual(['a', 'b', 'c']);
  });

  test('treats the session set as order independent', () => {
    const layout: TerminalSplitBranchNode = {
      kind: 'split',
      id: 'root',
      direction: 'horizontal',
      ratio: 0.5,
      first: createLeafNode('a'),
      second: createLeafNode('b'),
    };
    const normalized = normalizeTerminalLayout(layout, ['b', 'a'], 'vertical');
    expect(requireSplit(normalized).id).toBe('root');
  });

  test('rebuilds when the layout does not match the flat panes', () => {
    const layout: TerminalSplitBranchNode = {
      kind: 'split',
      id: 'root',
      direction: 'horizontal',
      ratio: 0.5,
      first: createLeafNode('a'),
      second: createLeafNode('b'),
    };
    const normalized = normalizeTerminalLayout(layout, ['a', 'b', 'c'], 'vertical');
    expect(collectLeafSessionIds(normalized)).toEqual(['a', 'b', 'c']);
    expect(requireSplit(normalized).direction).toBe('vertical');
    expect(requireSplit(normalized).id).not.toBe('root');
  });

  test('ignores empty session ids when comparing sets', () => {
    const layout: TerminalSplitBranchNode = {
      kind: 'split',
      id: 'root',
      direction: 'horizontal',
      ratio: 0.5,
      first: createLeafNode('a'),
      second: createLeafNode(''),
    };
    const normalized = normalizeTerminalLayout(layout, ['a'], 'vertical');
    expect(collectLeafSessionIds(normalized)).toEqual(['a', '']);
  });

  test('resolveTerminalLayout normalizes the tab fields', () => {
    const tree = buildLinearSplitTree(['a', 'b'], 'horizontal');
    const resolved = resolveTerminalLayout({
      layout: tree,
      panes: ['a', 'b'],
      splitDirection: 'vertical',
    });
    expect(resolved).toEqual(tree);
    const legacy = resolveTerminalLayout({ panes: ['a', 'b'], splitDirection: 'vertical' });
    expect(requireSplit(legacy).direction).toBe('vertical');
  });
});
