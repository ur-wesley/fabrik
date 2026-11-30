import {
  dockFloatingWindow,
  floatNodeWithRect,
  floatViewWithRect,
  moveNodeToTarget as moveNodeToTargetBase,
  moveViewToTarget as moveViewToTargetBase,
  splitPanelWithView as splitPanelWithViewBase,
} from './lattice-drop-ops';
import {
  createLatticeId,
  findFirstTabsNode,
  findNodeLocation,
  findTabsNodeForView,
  mapNode,
  normalizeSizes,
  normalizeWorkspace,
  removeViewFromTree,
} from './lattice-tree-helpers';
import type {
  LatticeDockEdge,
  LatticeDropTarget,
  LatticeNode,
  LatticeRect,
  LatticeWorkspaceState,
} from './lattice-types';
import { focusFloatingWindow, nextFloatZIndex } from './lattice-window-ops';

export {
  buildZoomBreadcrumbs,
  collectMountedViewIds,
  collectNodeIds,
  createLatticeId,
  findFirstTabsNode,
  findNodeById,
  findNodeLocation,
  findTabsNodeForView,
  normalizeSizes,
  normalizeWorkspace,
} from './lattice-tree-helpers';

export { dockFloatingWindow, moveNodeToTargetBase as moveNodeToTarget };

export {
  focusFloatingWindow,
  moveFloatingWindow,
  resetZoom,
  toggleMinimizeFloat,
  zoomIntoNode,
  zoomOutOneLevel,
  zoomToBreadcrumb,
} from './lattice-window-ops';

function updateRootAndFloats(
  state: LatticeWorkspaceState,
  fn: (tree: LatticeNode) => LatticeNode,
): LatticeWorkspaceState {
  return normalizeWorkspace({
    ...state,
    root: fn(state.root),
    floating: state.floating.map((win) => ({ ...win, node: fn(win.node) })),
  });
}

function removeViewFromWorkspace(
  state: LatticeWorkspaceState,
  viewId: string,
  keepHidden: boolean,
): LatticeWorkspaceState {
  let hiddenViewIds: readonly string[];
  if (keepHidden) {
    hiddenViewIds = state.hiddenViewIds.includes(viewId)
      ? state.hiddenViewIds
      : [...state.hiddenViewIds, viewId];
  } else {
    hiddenViewIds = state.hiddenViewIds.filter((id) => id !== viewId);
  }

  return normalizeWorkspace({
    ...state,
    root: removeViewFromTree(state.root, viewId),
    floating: state.floating.map((win) => ({ ...win, node: removeViewFromTree(win.node, viewId) })),
    hiddenViewIds,
  });
}

export function focusNode(
  state: LatticeWorkspaceState,
  nodeId: string | null,
): LatticeWorkspaceState {
  if (nodeId === null) {
    return state.focusedNodeId === null ? state : { ...state, focusedNodeId: null };
  }
  const loc = findNodeLocation(state, nodeId);
  if (loc === null) {
    return state;
  }
  const withFloatFocus =
    loc.container === 'float' ? focusFloatingWindow(state, loc.floatId) : state;
  if (withFloatFocus.focusedNodeId === nodeId) {
    return withFloatFocus;
  }
  return { ...withFloatFocus, focusedNodeId: nodeId };
}

export function activateTab(
  state: LatticeWorkspaceState,
  tabsId: string,
  viewId: string,
): LatticeWorkspaceState {
  const updated = updateRootAndFloats(state, (tree) =>
    mapNode(tree, (node) => {
      if (node.kind !== 'tabs' || node.id !== tabsId || !node.tabs.includes(viewId)) {
        return node;
      }
      return { ...node, activeTab: viewId };
    }),
  );
  return focusNode(updated, tabsId);
}

export function reorderTab(
  state: LatticeWorkspaceState,
  input: { readonly tabsId: string; readonly viewId: string; readonly toIndex: number },
): LatticeWorkspaceState {
  return updateRootAndFloats(state, (tree) =>
    mapNode(tree, (node) => {
      if (node.kind !== 'tabs' || node.id !== input.tabsId) {
        return node;
      }
      const fromIndex = node.tabs.indexOf(input.viewId);
      if (fromIndex < 0) {
        return node;
      }
      const next = [...node.tabs];
      next.splice(fromIndex, 1);
      const clamped = Math.max(0, Math.min(next.length, input.toIndex));
      next.splice(clamped, 0, input.viewId);
      return { ...node, tabs: next, activeTab: input.viewId };
    }),
  );
}

export function togglePinTab(
  state: LatticeWorkspaceState,
  tabsId: string,
  viewId: string,
): LatticeWorkspaceState {
  return updateRootAndFloats(state, (tree) =>
    mapNode(tree, (node) => {
      if (node.kind !== 'tabs' || node.id !== tabsId || !node.tabs.includes(viewId)) {
        return node;
      }
      const current = node.pinnedTabs ?? [];
      const pinned = current.includes(viewId);
      const nextPinned = pinned ? current.filter((id) => id !== viewId) : [...current, viewId];
      return { ...node, pinnedTabs: nextPinned };
    }),
  );
}

export function closeView(state: LatticeWorkspaceState, viewId: string): LatticeWorkspaceState {
  return removeViewFromWorkspace(state, viewId, false);
}

export function hideView(state: LatticeWorkspaceState, viewId: string): LatticeWorkspaceState {
  return removeViewFromWorkspace(state, viewId, true);
}

export function insertViewIntoTabs(
  state: LatticeWorkspaceState,
  input: { readonly viewId: string; readonly tabsId?: string; readonly index?: number },
): LatticeWorkspaceState {
  const cleaned = closeView(state, input.viewId);
  const resolvedTabsId =
    input.tabsId !== undefined && findNodeLocation(cleaned, input.tabsId) !== null
      ? input.tabsId
      : findFirstTabsNode(cleaned.root)?.id;

  if (resolvedTabsId === undefined) {
    return normalizeWorkspace({
      ...cleaned,
      root: {
        id: createLatticeId('tabs'),
        kind: 'tabs',
        tabs: [input.viewId],
        activeTab: input.viewId,
      },
    });
  }
  return updateRootAndFloats(cleaned, (tree) =>
    mapNode(tree, (node) => {
      if (node.kind !== 'tabs' || node.id !== resolvedTabsId) {
        return node;
      }
      const next = [...node.tabs];
      const idx =
        input.index === undefined ? next.length : Math.max(0, Math.min(next.length, input.index));
      next.splice(idx, 0, input.viewId);
      return { ...node, tabs: next, activeTab: input.viewId };
    }),
  );
}

export function restoreView(
  state: LatticeWorkspaceState,
  viewId: string,
  targetTabsId?: string,
): LatticeWorkspaceState {
  const existing = findTabsNodeForView(state, viewId);
  if (existing !== null) {
    return activateTab(state, existing.tabs.id, viewId);
  }
  return insertViewIntoTabs(state, { viewId, tabsId: targetTabsId });
}

export function resizeSplitPair(
  state: LatticeWorkspaceState,
  input: { readonly splitId: string; readonly sizes: readonly number[] },
): LatticeWorkspaceState {
  return updateRootAndFloats(state, (tree) =>
    mapNode(tree, (node) => {
      if (node.kind !== 'split' || node.id !== input.splitId) {
        return node;
      }
      return { ...node, sizes: normalizeSizes(input.sizes, node.children.length) };
    }),
  );
}

export function moveViewToTarget(
  state: LatticeWorkspaceState,
  viewId: string,
  target: LatticeDropTarget,
): LatticeWorkspaceState {
  return moveViewToTargetBase(state, viewId, target, closeView);
}

export function splitPanelWithView(
  state: LatticeWorkspaceState,
  input: {
    readonly targetNodeId: string;
    readonly viewId: string;
    readonly edge: LatticeDockEdge;
  },
): LatticeWorkspaceState {
  return splitPanelWithViewBase(state, input, closeView);
}

export function floatView(
  state: LatticeWorkspaceState,
  viewId: string,
  rect: LatticeRect,
): LatticeWorkspaceState {
  return floatViewWithRect(state, viewId, rect, closeView);
}

export function floatNode(
  state: LatticeWorkspaceState,
  nodeId: string,
  rect: LatticeRect,
): LatticeWorkspaceState {
  return floatNodeWithRect(state, nodeId, rect);
}

export { nextFloatZIndex };
