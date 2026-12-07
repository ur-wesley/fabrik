import type {
  LatticeDockEdge,
  LatticeFloatingWindow,
  LatticeNode,
  LatticeSplitDirection,
  LatticeTabsNode,
  LatticeWorkspaceState,
  LatticeZoomBreadcrumb,
} from './lattice-types';

/**
 * Pure, UI-free lattice entry point. Consumers that only need tree shapes or
 * helpers (route outlets, stores, tests) import from here so `lattice-workspace.tsx`
 * and `@dnd-kit/*` stay out of the module graph until a lattice actually renders.
 */
export type {
  LatticeNode,
  LatticeSplitNode,
  LatticeTabsNode,
  LatticeViewDefinition,
  LatticeViewRenderContext,
  LatticeWorkspaceState,
} from './lattice-types';

let idCounter = 0;
const instanceNonce = Math.random().toString(36).slice(2, 6);

export function createLatticeId(prefix: string): string {
  idCounter += 1;
  return `${prefix}-${instanceNonce}-${idCounter.toString(36)}`;
}

export function normalizeSizes(sizes: readonly number[], count: number): number[] {
  if (count <= 0) {
    return [];
  }
  if (count === 1) {
    return [100];
  }
  const valid = sizes.length === count && sizes.every((n) => Number.isFinite(n) && n > 0);
  if (!valid) {
    const each = 100 / count;
    return Array.from({ length: count }, () => each);
  }
  const total = sizes.reduce((sum, value) => sum + value, 0);
  if (!Number.isFinite(total) || total <= 0) {
    const each = 100 / count;
    return Array.from({ length: count }, () => each);
  }
  return sizes.map((value) => (value / total) * 100);
}

export function findNodeById(node: LatticeNode, nodeId: string): LatticeNode | null {
  if (node.id === nodeId) {
    return node;
  }
  if (node.kind === 'tabs') {
    return null;
  }
  for (const child of node.children) {
    const found = findNodeById(child, nodeId);
    if (found !== null) {
      return found;
    }
  }
  return null;
}

export type LatticeNodeLocation =
  | { readonly container: 'root'; readonly node: LatticeNode }
  | { readonly container: 'float'; readonly floatId: string; readonly node: LatticeNode };

function searchWorkspaceTrees<T>(
  state: LatticeWorkspaceState,
  matcher: (tree: LatticeNode) => T | null,
): { readonly hit: T; readonly floatId: string | null } | null {
  const rootHit = matcher(state.root);
  if (rootHit !== null) {
    return { hit: rootHit, floatId: null };
  }
  for (const win of state.floating) {
    const floatHit = matcher(win.node);
    if (floatHit !== null) {
      return { hit: floatHit, floatId: win.id };
    }
  }
  return null;
}

export function findNodeLocation(
  state: LatticeWorkspaceState,
  nodeId: string,
): LatticeNodeLocation | null {
  const found = searchWorkspaceTrees(state, (tree) => findNodeById(tree, nodeId));
  if (found === null) {
    return null;
  }
  return found.floatId === null
    ? { container: 'root', node: found.hit }
    : { container: 'float', floatId: found.floatId, node: found.hit };
}

function findTabsNodeInSubtree(node: LatticeNode, viewId: string): LatticeTabsNode | null {
  if (node.kind === 'tabs') {
    return node.tabs.includes(viewId) ? node : null;
  }
  for (const child of node.children) {
    const found = findTabsNodeInSubtree(child, viewId);
    if (found !== null) {
      return found;
    }
  }
  return null;
}

export function findTabsNodeForView(
  state: LatticeWorkspaceState,
  viewId: string,
): { readonly tabs: LatticeTabsNode; readonly floatId: string | null } | null {
  const found = searchWorkspaceTrees(state, (tree) => findTabsNodeInSubtree(tree, viewId));
  return found === null ? null : { tabs: found.hit, floatId: found.floatId };
}

export function findFirstTabsNode(node: LatticeNode): LatticeTabsNode | null {
  if (node.kind === 'tabs') {
    return node;
  }
  for (const child of node.children) {
    const found = findFirstTabsNode(child);
    if (found !== null) {
      return found;
    }
  }
  return null;
}

export function collectNodeIds(node: LatticeNode, out: Set<string> = new Set()): Set<string> {
  out.add(node.id);
  if (node.kind === 'split') {
    for (const child of node.children) {
      collectNodeIds(child, out);
    }
  }
  return out;
}

function collectSubtreeViewsInto(node: LatticeNode, seen: Set<string>): void {
  if (node.kind === 'tabs') {
    for (const id of node.tabs) {
      seen.add(id);
    }
    return;
  }
  for (const child of node.children) {
    collectSubtreeViewsInto(child, seen);
  }
}

export function collectSubtreeViewIds(node: LatticeNode): string[] {
  const seen = new Set<string>();
  collectSubtreeViewsInto(node, seen);
  return [...seen];
}

export function collectMountedViewIds(state: LatticeWorkspaceState): string[] {
  const seen = new Set<string>();
  collectSubtreeViewsInto(state.root, seen);
  for (const win of state.floating) {
    collectSubtreeViewsInto(win.node, seen);
  }
  for (const hidden of state.hiddenViewIds) {
    seen.add(hidden);
  }
  return [...seen];
}

export function mapNode(node: LatticeNode, fn: (current: LatticeNode) => LatticeNode): LatticeNode {
  if (node.kind === 'tabs') {
    return fn(node);
  }
  const nextChildren = node.children.map((child) => mapNode(child, fn));
  return fn({ ...node, children: nextChildren });
}

export function removeNodeFromTree(node: LatticeNode, targetId: string): LatticeNode | null {
  if (node.id === targetId) {
    return null;
  }
  if (node.kind === 'tabs') {
    return node;
  }
  const nextChildren: LatticeNode[] = [];
  const nextSizes: number[] = [];
  for (let i = 0; i < node.children.length; i += 1) {
    const child = node.children[i];
    if (child === undefined) {
      continue;
    }
    const updated = removeNodeFromTree(child, targetId);
    if (updated !== null) {
      nextChildren.push(updated);
      nextSizes.push(node.sizes[i] ?? 100 / Math.max(1, node.children.length));
    }
  }
  if (nextChildren.length === 0) {
    return null;
  }
  return {
    ...node,
    children: nextChildren,
    sizes: normalizeSizes(nextSizes, nextChildren.length),
  };
}

export function removeViewFromTree(node: LatticeNode, viewId: string): LatticeNode {
  return mapNode(node, (current) => {
    if (current.kind !== 'tabs' || !current.tabs.includes(viewId)) {
      return current;
    }
    const nextTabs = current.tabs.filter((id) => id !== viewId);
    const nextPinned = current.pinnedTabs?.filter((id) => id !== viewId);
    const nextActive = current.activeTab === viewId ? (nextTabs[0] ?? null) : current.activeTab;
    return {
      ...current,
      tabs: nextTabs,
      activeTab: nextActive,
      ...(nextPinned !== undefined ? { pinnedTabs: nextPinned } : {}),
    };
  });
}

function dedupeStrings(items: readonly string[]): string[] {
  return [...new Set(items)];
}

function appendNormalizedSplitChild(input: {
  readonly parentDirection: LatticeSplitDirection;
  readonly cleanChild: LatticeNode;
  readonly weight: number;
  readonly children: LatticeNode[];
  readonly sizes: number[];
}): void {
  if (input.cleanChild.kind === 'split' && input.cleanChild.direction === input.parentDirection) {
    const childSizes = normalizeSizes(input.cleanChild.sizes, input.cleanChild.children.length);
    for (let j = 0; j < input.cleanChild.children.length; j += 1) {
      const grand = input.cleanChild.children[j];
      if (grand !== undefined) {
        input.children.push(grand);
        input.sizes.push((input.weight * (childSizes[j] ?? 0)) / 100);
      }
    }
    return;
  }
  input.children.push(input.cleanChild);
  input.sizes.push(input.weight);
}

export function normalizeNode(node: LatticeNode): LatticeNode | null {
  if (node.kind === 'tabs') {
    const tabs = dedupeStrings(node.tabs);
    if (tabs.length === 0) {
      return null;
    }
    const pinned = node.pinnedTabs?.filter((id) => tabs.includes(id));
    const activeTab =
      node.activeTab !== null && tabs.includes(node.activeTab) ? node.activeTab : (tabs[0] ?? null);
    return {
      ...node,
      tabs,
      activeTab,
      ...(pinned !== undefined && pinned.length > 0 ? { pinnedTabs: dedupeStrings(pinned) } : {}),
    };
  }

  const rawSizes = normalizeSizes(node.sizes, node.children.length);
  const children: LatticeNode[] = [];
  const sizes: number[] = [];

  for (let i = 0; i < node.children.length; i += 1) {
    const rawChild = node.children[i];
    if (rawChild === undefined) {
      continue;
    }
    const cleanChild = normalizeNode(rawChild);
    if (cleanChild === null) {
      continue;
    }
    const weight = rawSizes[i] ?? 100 / Math.max(1, node.children.length);
    appendNormalizedSplitChild({
      parentDirection: node.direction,
      cleanChild,
      weight,
      children,
      sizes,
    });
  }

  if (children.length === 0) {
    return null;
  }
  if (children.length === 1) {
    return children[0] ?? null;
  }
  return {
    ...node,
    children,
    sizes: normalizeSizes(sizes, children.length),
  };
}

export function normalizeWorkspace(state: LatticeWorkspaceState): LatticeWorkspaceState {
  const normalizedRoot = normalizeNode(state.root) ?? {
    id: state.root.kind === 'tabs' ? state.root.id : createLatticeId('tabs'),
    kind: 'tabs' as const,
    tabs: [],
    activeTab: null,
  };

  const floating: LatticeFloatingWindow[] = [];
  for (const win of state.floating) {
    const cleanNode = normalizeNode(win.node);
    if (cleanNode !== null) {
      floating.push({ ...win, node: cleanNode });
    }
  }

  const validIds = collectNodeIds(normalizedRoot);
  for (const win of floating) {
    collectNodeIds(win.node, validIds);
  }

  const zoomStack = state.zoomStack.filter((id) => validIds.has(id));
  const firstTabs = findFirstTabsNode(normalizedRoot);
  const focusedNodeId =
    state.focusedNodeId !== null && validIds.has(state.focusedNodeId)
      ? state.focusedNodeId
      : (firstTabs?.id ?? null);

  const activeViewIds = new Set<string>(collectSubtreeViewIds(normalizedRoot));
  for (const win of floating) {
    collectSubtreeViewsInto(win.node, activeViewIds);
  }
  const hiddenViewIds = dedupeStrings(state.hiddenViewIds).filter((id) => !activeViewIds.has(id));

  return {
    version: 1,
    root: normalizedRoot,
    floating,
    zoomStack,
    focusedNodeId,
    hiddenViewIds,
    ...(state.camera !== undefined ? { camera: state.camera } : {}),
  };
}

export function directionForEdge(edge: LatticeDockEdge): LatticeSplitDirection {
  return edge === 'left' || edge === 'right' ? 'row' : 'col';
}

export function sideForEdge(edge: LatticeDockEdge): 'before' | 'after' {
  return edge === 'left' || edge === 'top' ? 'before' : 'after';
}

export function describeNodeLabel(
  node: LatticeNode,
  resolveTitle: (viewId: string) => string,
): string {
  if (node.kind === 'tabs') {
    if (node.activeTab !== null) {
      return resolveTitle(node.activeTab);
    }
    const first = node.tabs[0];
    return first !== undefined ? resolveTitle(first) : 'Empty Panel';
  }
  return node.direction === 'row' ? 'Row Split' : 'Column Split';
}

export function buildZoomBreadcrumbs(
  state: LatticeWorkspaceState,
  resolveTitle: (viewId: string) => string,
): LatticeZoomBreadcrumb[] {
  const out: LatticeZoomBreadcrumb[] = [];
  for (const nodeId of state.zoomStack) {
    const loc = findNodeLocation(state, nodeId);
    if (loc !== null) {
      out.push({ nodeId, label: describeNodeLabel(loc.node, resolveTitle) });
    }
  }
  return out;
}
