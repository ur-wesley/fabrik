import { findNodeById, normalizeWorkspace } from './lattice-tree-helpers';
import type { LatticeFloatingWindow, LatticeRect, LatticeWorkspaceState } from './lattice-types';

export function nextFloatZIndex(floating: readonly LatticeFloatingWindow[]): number {
  let maxZ = 20;
  for (const win of floating) {
    if (win.zIndex >= maxZ) {
      maxZ = win.zIndex + 1;
    }
  }
  return maxZ;
}

function isTopFloatWindow(floating: readonly LatticeFloatingWindow[], floatId: string): boolean {
  const maxZ = floating.reduce((max, win) => Math.max(max, win.zIndex), 0);
  const current = floating.find((win) => win.id === floatId);
  return current !== undefined && current.zIndex >= maxZ && maxZ > 0;
}

export function moveFloatingWindow(
  state: LatticeWorkspaceState,
  floatId: string,
  rect: LatticeRect,
): LatticeWorkspaceState {
  const current = state.floating.find((w) => w.id === floatId);
  if (current === undefined) {
    return state;
  }
  const z = isTopFloatWindow(state.floating, floatId)
    ? current.zIndex
    : nextFloatZIndex(state.floating);
  return {
    ...state,
    floating: state.floating.map((w) => (w.id === floatId ? { ...w, rect, zIndex: z } : w)),
  };
}

export function focusFloatingWindow(
  state: LatticeWorkspaceState,
  floatId: string,
): LatticeWorkspaceState {
  if (isTopFloatWindow(state.floating, floatId)) {
    return state;
  }
  const z = nextFloatZIndex(state.floating);
  return {
    ...state,
    floating: state.floating.map((w) => (w.id === floatId ? { ...w, zIndex: z } : w)),
  };
}

export function toggleMinimizeFloat(
  state: LatticeWorkspaceState,
  floatId: string,
): LatticeWorkspaceState {
  return {
    ...state,
    floating: state.floating.map((w) =>
      w.id === floatId ? { ...w, minimized: w.minimized !== true } : w,
    ),
  };
}

export function zoomIntoNode(state: LatticeWorkspaceState, nodeId: string): LatticeWorkspaceState {
  const inRoot = findNodeById(state.root, nodeId);
  if (inRoot === null) {
    return state;
  }
  if (state.zoomStack.at(-1) === nodeId) {
    return state;
  }
  const existingIdx = state.zoomStack.indexOf(nodeId);
  const nextStack =
    existingIdx >= 0 ? state.zoomStack.slice(0, existingIdx + 1) : [...state.zoomStack, nodeId];
  return normalizeWorkspace({
    ...state,
    zoomStack: nextStack,
    focusedNodeId: nodeId,
  });
}

export function zoomOutOneLevel(state: LatticeWorkspaceState): LatticeWorkspaceState {
  if (state.zoomStack.length === 0) {
    return state;
  }
  return {
    ...state,
    zoomStack: state.zoomStack.slice(0, -1),
  };
}

export function zoomToBreadcrumb(
  state: LatticeWorkspaceState,
  depthIndex: number,
): LatticeWorkspaceState {
  if (depthIndex < 0) {
    return { ...state, zoomStack: [] };
  }
  return {
    ...state,
    zoomStack: state.zoomStack.slice(0, depthIndex + 1),
  };
}

export function resetZoom(state: LatticeWorkspaceState): LatticeWorkspaceState {
  if (state.zoomStack.length === 0) {
    return state;
  }
  return { ...state, zoomStack: [] };
}
