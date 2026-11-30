import { createLatticeId, normalizeSizes, normalizeWorkspace } from './lattice-tree-helpers';
import type {
  LatticeFloatingWindow,
  LatticeNode,
  LatticeRect,
  LatticeSplitNode,
  LatticeTabsNode,
  LatticeViewDefinition,
  LatticeWorkspaceState,
} from './lattice-types';

export interface LatticeTabsOptions {
  readonly id?: string;
  readonly activeTab?: string | null;
  readonly pinnedTabs?: readonly string[];
}

export function latticeTabs(
  tabs: readonly string[],
  opts: LatticeTabsOptions = {},
): LatticeTabsNode {
  return {
    id: opts.id ?? createLatticeId('tabs'),
    kind: 'tabs',
    tabs,
    activeTab: opts.activeTab !== undefined ? opts.activeTab : (tabs[0] ?? null),
    ...(opts.pinnedTabs !== undefined && opts.pinnedTabs.length > 0
      ? { pinnedTabs: opts.pinnedTabs }
      : {}),
  };
}

export function latticeRow(
  children: readonly LatticeNode[],
  sizes?: readonly number[],
  id?: string,
): LatticeSplitNode {
  return {
    id: id ?? createLatticeId('split'),
    kind: 'split',
    direction: 'row',
    children,
    sizes: normalizeSizes(sizes ?? [], children.length),
  };
}

export function latticeCol(
  children: readonly LatticeNode[],
  sizes?: readonly number[],
  id?: string,
): LatticeSplitNode {
  return {
    id: id ?? createLatticeId('split'),
    kind: 'split',
    direction: 'col',
    children,
    sizes: normalizeSizes(sizes ?? [], children.length),
  };
}

const DEFAULT_FLOAT_RECT: LatticeRect = { x: 48, y: 48, width: 440, height: 320 };

export interface LatticeFloatOptions {
  readonly id?: string;
  readonly title?: string;
  readonly zIndex?: number;
  readonly minimized?: boolean;
}

export function latticeFloat(
  node: LatticeNode,
  rect: LatticeRect = DEFAULT_FLOAT_RECT,
  opts: LatticeFloatOptions = {},
): LatticeFloatingWindow {
  return {
    id: opts.id ?? createLatticeId('float'),
    rect,
    zIndex: opts.zIndex ?? 21,
    node,
    ...(opts.title !== undefined ? { title: opts.title } : {}),
    ...(opts.minimized !== undefined ? { minimized: opts.minimized } : {}),
  };
}

export interface LatticeLayoutInput {
  readonly root: LatticeNode;
  readonly floating?: readonly LatticeFloatingWindow[];
  readonly focusedNodeId?: string | null;
  readonly hiddenViewIds?: readonly string[];
}

export function latticeLayout(input: LatticeLayoutInput): LatticeWorkspaceState {
  return normalizeWorkspace({
    version: 1,
    root: input.root,
    floating: input.floating ?? [],
    zoomStack: [],
    focusedNodeId: input.focusedNodeId ?? null,
    hiddenViewIds: input.hiddenViewIds ?? [],
  });
}

export function createAutoLayout(views: readonly LatticeViewDefinition[]): LatticeWorkspaceState {
  const viewIds = views.map((view) => view.id);
  return latticeLayout({
    root: latticeTabs(viewIds, { id: 'tabs-root' }),
  });
}
