import { describe, expect, it } from 'bun:test';
import {
  activateTab,
  closeView,
  collectMountedViewIds,
  dockFloatingWindow,
  findNodeLocation,
  findTabsNodeForView,
  floatView,
  hideView,
  insertViewIntoTabs,
  moveNodeToTarget,
  moveViewToTarget,
  normalizeWorkspace,
  reorderTab,
  resetZoom,
  resizeSplitPair,
  restoreView,
  splitPanelWithView,
  zoomIntoNode,
  zoomOutOneLevel,
  zoomToBreadcrumb,
} from './lattice-tree-ops';
import { parseLatticeWorkspace } from './lattice-schema';
import {
  latticeCol,
  latticeFloat,
  latticeLayout,
  latticeRow,
  latticeTabs,
} from './lattice-builders';
import type { LatticeWorkspaceState } from './lattice-types';

function makeSampleState(): LatticeWorkspaceState {
  return {
    version: 1,
    focusedNodeId: 'tabs-a',
    zoomStack: [],
    hiddenViewIds: [],
    floating: [],
    root: {
      id: 'split-root',
      kind: 'split',
      direction: 'row',
      sizes: [50, 50],
      children: [
        {
          id: 'tabs-a',
          kind: 'tabs',
          tabs: ['v1', 'v2'],
          activeTab: 'v1',
          pinnedTabs: ['v1'],
        },
        {
          id: 'tabs-b',
          kind: 'tabs',
          tabs: ['v3'],
          activeTab: 'v3',
        },
      ],
    },
  };
}

describe('Lattice tree algebra & schema', () => {
  it('activates, reorders, hides, and restores keep-alive views', () => {
    let state = makeSampleState();
    state = activateTab(state, 'tabs-a', 'v2');
    expect(findTabsNodeForView(state, 'v2')?.tabs.activeTab).toBe('v2');

    state = reorderTab(state, { tabsId: 'tabs-a', viewId: 'v2', toIndex: 0 });
    expect(findTabsNodeForView(state, 'v2')?.tabs.tabs).toEqual(['v2', 'v1']);

    state = hideView(state, 'v3');
    expect(state.hiddenViewIds).toEqual(['v3']);
    // Unwrapping single-child split collapses root to tabs-a when tabs-b empties
    expect(state.root.kind).toBe('tabs');
    expect(collectMountedViewIds(state)).toEqual(['v2', 'v1', 'v3']);

    state = restoreView(state, 'v3', 'tabs-a');
    expect(state.hiddenViewIds).toEqual([]);
    expect(findTabsNodeForView(state, 'v3')?.tabs.activeTab).toBe('v3');
  });

  it('splits, merges, floats, and docks back cleanly', () => {
    let state = makeSampleState();

    // Split tabs-b downwards with v2
    state = splitPanelWithView(state, {
      targetNodeId: 'tabs-b',
      viewId: 'v2',
      edge: 'bottom',
    });
    expect(state.root.kind).toBe('split');
    if (state.root.kind === 'split') {
      expect(state.root.children[1]?.kind).toBe('split');
    }

    // Float v2 into a floating window
    state = floatView(state, 'v2', { x: 40, y: 50, width: 420, height: 300 });
    expect(state.floating.length).toBe(1);
    const floatWin = state.floating[0];
    expect(floatWin).toBeDefined();
    expect(findTabsNodeForView(state, 'v2')?.floatId).toBe(floatWin?.id ?? null);

    // Dock floating window onto outer left edge of workspace
    if (floatWin !== undefined) {
      state = dockFloatingWindow(state, floatWin.id, { kind: 'root-edge', edge: 'left' });
    }
    expect(state.floating.length).toBe(0);
    expect(findTabsNodeForView(state, 'v2')?.floatId).toBeNull();
  });

  it('moves tabs and panel groups across zones and normalizes split sizes', () => {
    let state = makeSampleState();
    state = moveViewToTarget(state, 'v2', {
      kind: 'panel-zone',
      nodeId: 'tabs-b',
      zone: 'center',
    });
    expect(findTabsNodeForView(state, 'v2')?.tabs.id).toBe('tabs-b');
    expect(findTabsNodeForView(state, 'v1')?.tabs.tabs).toEqual(['v1']);

    // Moving tabs-a to right of tabs-b swaps them inside root row split
    state = moveNodeToTarget(state, 'tabs-a', {
      kind: 'panel-zone',
      nodeId: 'tabs-b',
      zone: 'right',
    });
    expect(state.root.kind).toBe('split');
    if (state.root.kind === 'split') {
      expect(state.root.children.map((c) => c.id)).toEqual(['tabs-b', 'tabs-a']);
    }

    state = resizeSplitPair(state, { splitId: state.root.id, sizes: [30, 70] });
    if (state.root.kind === 'split') {
      expect(state.root.sizes).toEqual([30, 70]);
    }
  });

  it('manages zoom stack and prunes stale zoom IDs on close', () => {
    let state = makeSampleState();
    state = zoomIntoNode(state, 'split-root');
    state = zoomIntoNode(state, 'tabs-b');
    expect(state.zoomStack).toEqual(['split-root', 'tabs-b']);

    state = zoomOutOneLevel(state);
    expect(state.zoomStack).toEqual(['split-root']);

    state = zoomIntoNode(state, 'tabs-b');
    state = closeView(state, 'v3');
    // Closing v3 removes tabs-b and unwraps split-root, pruning stale zoom entries
    expect(findNodeLocation(state, 'tabs-b')).toBeNull();
    expect(state.zoomStack).toEqual([]);

    state = zoomIntoNode(state, 'tabs-a');
    state = zoomToBreadcrumb(state, -1);
    expect(state.zoomStack).toEqual([]);
    state = zoomIntoNode(state, 'tabs-a');
    state = resetZoom(state);
    expect(state.zoomStack).toEqual([]);
  });

  it('validates serialized workspace JSON via Zod schema', () => {
    const clean = normalizeWorkspace(makeSampleState());
    const okRes = parseLatticeWorkspace(JSON.parse(JSON.stringify(clean)));
    expect(okRes.ok).toBe(true);

    const badRes = parseLatticeWorkspace({ version: 2, root: {} });
    expect(badRes.ok).toBe(false);
  });

  it('guards against self-descendant drop, resolves fallback tabs post-cleanup, and builds valid states', () => {
    const built = latticeLayout({
      root: latticeRow(
        [
          latticeTabs(['v1'], { id: 'tabs-only-v1' }),
          latticeCol(
            [latticeTabs(['v2'], { id: 'tabs-top' }), latticeTabs(['v3'], { id: 'tabs-bottom' })],
            [50, 50],
            'split-nested',
          ),
        ],
        [50, 50],
        'split-outer',
      ),
      floating: [latticeFloat(latticeTabs(['v4'], { id: 'tabs-flt' }))],
    });
    expect(parseLatticeWorkspace(built).ok).toBe(true);

    // Dropping split-nested onto its own child tabs-bottom must be a safe no-op
    const unchanged = moveNodeToTarget(built, 'split-nested', {
      kind: 'panel-zone',
      nodeId: 'tabs-bottom',
      zone: 'right',
    });
    expect(unchanged).toBe(built);

    // Moving v1 without targetTabsId when tabs-only-v1 collapses resolves post-cleanup tabs cleanly
    const moved = insertViewIntoTabs(built, { viewId: 'v1' });
    expect(findTabsNodeForView(moved, 'v1')).not.toBeNull();
  });
});
