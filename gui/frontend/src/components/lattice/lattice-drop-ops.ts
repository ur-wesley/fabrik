import {
  collectSubtreeViewIds,
  createLatticeId,
  directionForEdge,
  findFirstTabsNode,
  findNodeById,
  findNodeLocation,
  findTabsNodeForView,
  mapNode,
  normalizeWorkspace,
  removeNodeFromTree,
  sideForEdge,
} from './lattice-tree-helpers';
import type {
  LatticeDockEdge,
  LatticeDropTarget,
  LatticeFloatingWindow,
  LatticeNode,
  LatticeRect,
  LatticeSplitDirection,
  LatticeTabsNode,
  LatticeWorkspaceState,
} from './lattice-types';
import { nextFloatZIndex } from './lattice-window-ops';

function mapWorkspaceTrees(
  state: LatticeWorkspaceState,
  fn: (tree: LatticeNode) => LatticeNode,
): LatticeWorkspaceState {
  return normalizeWorkspace({
    ...state,
    root: fn(state.root),
    floating: state.floating.map((win) => ({ ...win, node: fn(win.node) })),
  });
}

function splitNodeWith(
  state: LatticeWorkspaceState,
  input: {
    readonly targetNodeId: string;
    readonly direction: LatticeSplitDirection;
    readonly inserted: LatticeNode;
    readonly side: 'before' | 'after';
    readonly ratio?: number;
  },
): LatticeWorkspaceState {
  const ratio = Math.min(80, Math.max(20, input.ratio ?? 50));
  const targetWeight = 100 - ratio;
  const wrap = (tree: LatticeNode): LatticeNode => {
    if (tree.id === input.targetNodeId) {
      const children = input.side === 'before' ? [input.inserted, tree] : [tree, input.inserted];
      const sizes = input.side === 'before' ? [ratio, targetWeight] : [targetWeight, ratio];
      return {
        id: createLatticeId('split'),
        kind: 'split',
        direction: input.direction,
        children,
        sizes,
      };
    }
    if (tree.kind === 'tabs') {
      return tree;
    }
    return { ...tree, children: tree.children.map(wrap) };
  };

  return mapWorkspaceTrees(state, wrap);
}

export function applyDropNode(
  state: LatticeWorkspaceState,
  inserted: LatticeNode,
  target: LatticeDropTarget,
): LatticeWorkspaceState {
  if (target.kind === 'float-new') {
    const win: LatticeFloatingWindow = {
      id: createLatticeId('float'),
      rect: target.rect,
      zIndex: nextFloatZIndex(state.floating),
      node: inserted,
    };
    return normalizeWorkspace({
      ...state,
      floating: [...state.floating, win],
      focusedNodeId: inserted.id,
    });
  }

  if (target.kind === 'root-edge') {
    const direction = directionForEdge(target.edge);
    const side = sideForEdge(target.edge);
    const rootIsEmpty = state.root.kind === 'tabs' && state.root.tabs.length === 0;
    if (rootIsEmpty) {
      return normalizeWorkspace({ ...state, root: inserted, focusedNodeId: inserted.id });
    }
    const children = side === 'before' ? [inserted, state.root] : [state.root, inserted];
    const sizes = side === 'before' ? [32, 68] : [68, 32];
    return normalizeWorkspace({
      ...state,
      root: {
        id: createLatticeId('split'),
        kind: 'split',
        direction,
        children,
        sizes,
      },
      focusedNodeId: inserted.id,
    });
  }

  if (target.kind === 'tab-insert') {
    const viewIds = collectSubtreeViewIds(inserted);
    const updated = mapWorkspaceTrees(state, (tree) =>
      mapNode(tree, (node) => {
        if (node.kind !== 'tabs' || node.id !== target.tabsId) {
          return node;
        }
        const nextTabs = [...node.tabs];
        const idx = Math.max(0, Math.min(nextTabs.length, target.index));
        nextTabs.splice(idx, 0, ...viewIds);
        return { ...node, tabs: nextTabs, activeTab: viewIds[0] ?? node.activeTab };
      }),
    );
    return { ...updated, focusedNodeId: target.tabsId };
  }

  if (target.zone === 'center') {
    const targetNode = findNodeLocation(state, target.nodeId)?.node;
    const targetTabs = targetNode !== undefined ? findFirstTabsNode(targetNode) : null;
    if (targetTabs === null) {
      return state;
    }
    return applyDropNode(state, inserted, {
      kind: 'tab-insert',
      tabsId: targetTabs.id,
      index: targetTabs.tabs.length,
    });
  }

  const split = splitNodeWith(state, {
    targetNodeId: target.nodeId,
    direction: directionForEdge(target.zone),
    inserted,
    side: sideForEdge(target.zone),
  });
  return { ...split, focusedNodeId: inserted.id };
}

function adjustTargetAfterRemoval(
  before: LatticeWorkspaceState,
  viewId: string,
  target: LatticeDropTarget,
): LatticeDropTarget {
  if (target.kind !== 'tab-insert') {
    return target;
  }
  const sourceTabs = findTabsNodeForView(before, viewId)?.tabs;
  if (sourceTabs === undefined || sourceTabs.id !== target.tabsId) {
    return target;
  }
  const oldIndex = sourceTabs.tabs.indexOf(viewId);
  if (oldIndex >= 0 && oldIndex < target.index) {
    return { ...target, index: Math.max(0, target.index - 1) };
  }
  return target;
}

export function moveViewToTarget(
  state: LatticeWorkspaceState,
  viewId: string,
  target: LatticeDropTarget,
  stripView: (current: LatticeWorkspaceState, targetViewId: string) => LatticeWorkspaceState,
): LatticeWorkspaceState {
  if (target.kind === 'panel-zone' && target.zone !== 'center') {
    const loc = findNodeLocation(state, target.nodeId);
    if (
      loc !== null &&
      loc.node.kind === 'tabs' &&
      loc.node.tabs.length === 1 &&
      loc.node.tabs[0] === viewId
    ) {
      return state;
    }
  }
  const withoutView = stripView(state, viewId);
  const adjustedTarget = adjustTargetAfterRemoval(state, viewId, target);
  const newTabs: LatticeTabsNode = {
    id: createLatticeId('tabs'),
    kind: 'tabs',
    tabs: [viewId],
    activeTab: viewId,
  };
  if (
    adjustedTarget.kind === 'panel-zone' &&
    findNodeLocation(withoutView, adjustedTarget.nodeId) === null
  ) {
    const fallbackTabs = findFirstTabsNode(withoutView.root);
    if (fallbackTabs === null) {
      return applyDropNode(withoutView, newTabs, { kind: 'root-edge', edge: 'right' });
    }
    return applyDropNode(withoutView, newTabs, { ...adjustedTarget, nodeId: fallbackTabs.id });
  }
  return applyDropNode(withoutView, newTabs, adjustedTarget);
}

export function moveNodeToTarget(
  state: LatticeWorkspaceState,
  sourceNodeId: string,
  target: LatticeDropTarget,
): LatticeWorkspaceState {
  const loc = findNodeLocation(state, sourceNodeId);
  if (loc === null) {
    return state;
  }
  if (target.kind === 'panel-zone' && findNodeById(loc.node, target.nodeId) !== null) {
    return state;
  }
  if (target.kind === 'tab-insert' && findNodeById(loc.node, target.tabsId) !== null) {
    return state;
  }

  const nextRoot = removeNodeFromTree(state.root, sourceNodeId) ?? {
    id: createLatticeId('tabs'),
    kind: 'tabs' as const,
    tabs: [],
    activeTab: null,
  };
  const nextFloats: LatticeFloatingWindow[] = [];
  for (const win of state.floating) {
    if (win.node.id === sourceNodeId) {
      continue;
    }
    const pruned = removeNodeFromTree(win.node, sourceNodeId);
    if (pruned !== null) {
      nextFloats.push({ ...win, node: pruned });
    }
  }
  const stripped = normalizeWorkspace({
    ...state,
    root: nextRoot,
    floating: nextFloats,
  });
  return applyDropNode(stripped, loc.node, target);
}

export function splitPanelWithView(
  state: LatticeWorkspaceState,
  input: {
    readonly targetNodeId: string;
    readonly viewId: string;
    readonly edge: LatticeDockEdge;
  },
  stripView: (current: LatticeWorkspaceState, targetViewId: string) => LatticeWorkspaceState,
): LatticeWorkspaceState {
  const newTabs: LatticeTabsNode = {
    id: createLatticeId('tabs'),
    kind: 'tabs',
    tabs: [input.viewId],
    activeTab: input.viewId,
  };
  const cleaned = stripView(state, input.viewId);
  if (findNodeLocation(cleaned, input.targetNodeId) === null) {
    const fallbackTabs = findFirstTabsNode(cleaned.root);
    return fallbackTabs !== null
      ? applyDropNode(cleaned, newTabs, {
          kind: 'tab-insert',
          tabsId: fallbackTabs.id,
          index: fallbackTabs.tabs.length,
        })
      : applyDropNode(cleaned, newTabs, { kind: 'root-edge', edge: 'right' });
  }
  return splitNodeWith(cleaned, {
    targetNodeId: input.targetNodeId,
    direction: directionForEdge(input.edge),
    inserted: newTabs,
    side: sideForEdge(input.edge),
  });
}

export function floatViewWithRect(
  state: LatticeWorkspaceState,
  viewId: string,
  rect: LatticeRect,
  stripView: (current: LatticeWorkspaceState, targetViewId: string) => LatticeWorkspaceState,
): LatticeWorkspaceState {
  return moveViewToTarget(state, viewId, { kind: 'float-new', rect }, stripView);
}

export function floatNodeWithRect(
  state: LatticeWorkspaceState,
  nodeId: string,
  rect: LatticeRect,
): LatticeWorkspaceState {
  return moveNodeToTarget(state, nodeId, { kind: 'float-new', rect });
}

export function dockFloatingWindow(
  state: LatticeWorkspaceState,
  floatId: string,
  target: LatticeDropTarget,
): LatticeWorkspaceState {
  const win = state.floating.find((w) => w.id === floatId);
  if (win === undefined) {
    return state;
  }
  const withoutFloat = normalizeWorkspace({
    ...state,
    floating: state.floating.filter((w) => w.id !== floatId),
  });
  return applyDropNode(withoutFloat, win.node, target);
}
