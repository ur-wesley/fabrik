import type { ChatOutlineHeading } from '../../components/agent-stream/chat-outline';
import {
  activateTab,
  findNodeById,
  findTabsNodeForView,
  resetZoom,
  restoreView,
} from '../../components/lattice/lattice-tree-ops';
import type {
  LatticeNode,
  LatticeTabsNode,
  LatticeWorkspaceState,
} from '../../components/lattice/lattice-types';
import { getOverviewSectionMeta } from './overview-sections';
import type {
  OverviewClassicSectionEntry,
  OverviewSectionId,
  OverviewViewMode,
} from './overview-layout-store';

export interface OverviewSectionAvailability {
  readonly hasTasks: boolean;
  readonly isGit: boolean;
  readonly hasActivity: boolean;
}

export function isOverviewSectionRenderedInClassic(
  id: OverviewSectionId,
  availability: OverviewSectionAvailability,
): boolean {
  if (id === 'tasks') {
    return availability.hasTasks;
  }
  if (id === 'git') {
    return availability.isGit;
  }
  if (id === 'activity') {
    return availability.hasActivity;
  }
  return true;
}

export function overviewDocsOutlineScope(activeMdPath: string): string {
  const trimmed = activeMdPath.trim();
  return trimmed === '' ? '' : `overview-doc:${trimmed}`;
}

export interface ClassicOutlineSectionBox {
  readonly id: OverviewSectionId;
  readonly top: number;
  readonly bottom: number;
}

export interface ClassicOutlineHeadingBox {
  readonly anchorId: string;
  readonly top: number;
  readonly bottom: number;
}

export interface ClassicVisibleOutlineState {
  readonly visibleSectionIds: readonly OverviewSectionId[];
  readonly visibleHeadingIds: readonly string[];
  readonly activeSectionId: OverviewSectionId | null;
  readonly activeHeadingId: string | null;
}

const DEFAULT_EDGE_TOLERANCE_PX = 4;
const READING_ANCHOR_MAX_PX = 48;
const READING_ANCHOR_RATIO = 0.15;

export function computeClassicVisibleOutline(input: {
  readonly viewportTop: number;
  readonly viewportBottom: number;
  readonly sections: readonly ClassicOutlineSectionBox[];
  readonly headings: readonly ClassicOutlineHeadingBox[];
  readonly edgeTolerancePx?: number;
}): ClassicVisibleOutlineState | null {
  const tolerance = input.edgeTolerancePx ?? DEFAULT_EDGE_TOLERANCE_PX;
  const viewportHeight = input.viewportBottom - input.viewportTop;
  if (viewportHeight <= tolerance * 2) {
    return null;
  }
  const innerTop = input.viewportTop + tolerance;
  const innerBottom = input.viewportBottom - tolerance;

  const visibleSectionIds: OverviewSectionId[] = [];
  const seenSectionIds = new Set<OverviewSectionId>();
  const visibleSections: ClassicOutlineSectionBox[] = [];
  for (const section of input.sections) {
    if (section.bottom <= innerTop || section.top >= innerBottom) {
      continue;
    }
    if (!seenSectionIds.has(section.id)) {
      seenSectionIds.add(section.id);
      visibleSectionIds.push(section.id);
    }
    visibleSections.push(section);
  }

  const visibleHeadingIds: string[] = [];
  const seenHeadingIds = new Set<string>();
  for (const heading of input.headings) {
    if (heading.bottom <= innerTop || heading.top >= innerBottom) {
      continue;
    }
    if (!seenHeadingIds.has(heading.anchorId)) {
      seenHeadingIds.add(heading.anchorId);
      visibleHeadingIds.push(heading.anchorId);
    }
  }

  const anchorY =
    input.viewportTop + Math.min(READING_ANCHOR_MAX_PX, viewportHeight * READING_ANCHOR_RATIO);

  let activeSectionId: OverviewSectionId | null = null;
  if (visibleSections.length > 0) {
    const covering = visibleSections.filter(
      (section) => section.top <= anchorY && section.bottom > anchorY,
    );
    const pool = covering.length > 0 ? covering : visibleSections;
    const targetTop = covering.length > 0 ? input.viewportTop : anchorY;
    let best: ClassicOutlineSectionBox | null = null;
    let bestDistance = Number.POSITIVE_INFINITY;
    for (const section of pool) {
      const distance = Math.abs(section.top - targetTop);
      if (best === null || distance < bestDistance) {
        best = section;
        bestDistance = distance;
      }
    }
    activeSectionId = best === null ? null : best.id;
  }

  let activeHeadingId: string | null = null;
  if (activeSectionId === 'docs' && input.headings.length > 0) {
    const docsCoversAnchor = visibleSections.some(
      (section) => section.id === 'docs' && section.top <= anchorY && section.bottom > anchorY,
    );
    if (visibleHeadingIds.length > 0 || docsCoversAnchor) {
      for (const heading of input.headings) {
        if (heading.top <= anchorY) {
          activeHeadingId = heading.anchorId;
        }
      }
    }
    if (activeHeadingId === null) {
      activeHeadingId = visibleHeadingIds[0] ?? null;
    }
  }

  return { visibleSectionIds, visibleHeadingIds, activeSectionId, activeHeadingId };
}

export type OverviewOutlineGroupKind =
  | 'classic-column'
  | 'lattice-panel'
  | 'lattice-float'
  | 'lattice-hidden';

export interface OverviewOutlineItem {
  readonly id: OverviewSectionId;
  readonly title: string;
  readonly icon: string;
  readonly column?: 'main' | 'side';
  readonly panelId?: string;
  readonly isActiveTab?: boolean;
  readonly isFocused?: boolean;
  readonly isHidden?: boolean;
  readonly headings: readonly ChatOutlineHeading[];
}

export interface OverviewOutlineGroup {
  readonly id: string;
  readonly label: string;
  readonly kind: OverviewOutlineGroupKind;
  readonly items: readonly OverviewOutlineItem[];
}

export interface OverviewOutlineModel {
  readonly mode: OverviewViewMode;
  readonly groups: readonly OverviewOutlineGroup[];
}

const OVERVIEW_SECTION_IDS: readonly OverviewSectionId[] = [
  'files',
  'tasks',
  'docs',
  'about',
  'languages',
  'issues',
  'graph',
  'projects',
  'activity',
  'git',
];

const OVERVIEW_SECTION_ID_SET: ReadonlySet<string> = new Set(OVERVIEW_SECTION_IDS);

function isOverviewSectionId(value: string): value is OverviewSectionId {
  return OVERVIEW_SECTION_ID_SET.has(value);
}

function collectTabsNodesInOrder(node: LatticeNode): readonly LatticeTabsNode[] {
  if (node.kind === 'tabs') {
    return [node];
  }
  const out: LatticeTabsNode[] = [];
  for (const child of node.children) {
    for (const tabs of collectTabsNodesInOrder(child)) {
      out.push(tabs);
    }
  }
  return out;
}

function findWorkspaceNodeById(state: LatticeWorkspaceState, nodeId: string): LatticeNode | null {
  const inRoot = findNodeById(state.root, nodeId);
  if (inRoot !== null) {
    return inRoot;
  }
  for (const win of state.floating) {
    const hit = findNodeById(win.node, nodeId);
    if (hit !== null) {
      return hit;
    }
  }
  return null;
}

function toLatticeOutlineItem(
  id: OverviewSectionId,
  tabsNode: LatticeTabsNode,
  focusedNodeId: string | null,
  docsHeadings: readonly ChatOutlineHeading[],
): OverviewOutlineItem {
  const meta = getOverviewSectionMeta(id);
  return {
    id,
    title: meta.title,
    icon: meta.icon,
    panelId: tabsNode.id,
    isActiveTab: tabsNode.activeTab === id,
    isFocused: focusedNodeId === tabsNode.id && tabsNode.activeTab === id,
    headings: id === 'docs' ? docsHeadings : [],
  };
}

export function buildClassicOverviewOutline(
  classicSections: readonly OverviewClassicSectionEntry[],
  availability: OverviewSectionAvailability,
  docsHeadings: readonly ChatOutlineHeading[],
): OverviewOutlineModel {
  const mainItems: OverviewOutlineItem[] = [];
  const sideItems: OverviewOutlineItem[] = [];
  for (const entry of classicSections) {
    if (!entry.visible) {
      continue;
    }
    if (!isOverviewSectionRenderedInClassic(entry.id, availability)) {
      continue;
    }
    const meta = getOverviewSectionMeta(entry.id);
    const item: OverviewOutlineItem = {
      id: entry.id,
      title: meta.title,
      icon: meta.icon,
      column: entry.column,
      headings: entry.id === 'docs' ? docsHeadings : [],
    };
    if (entry.column === 'main') {
      mainItems.push(item);
    } else {
      sideItems.push(item);
    }
  }
  const groups: OverviewOutlineGroup[] = [];
  if (mainItems.length > 0) {
    groups.push({ id: 'classic-main', label: 'Main', kind: 'classic-column', items: mainItems });
  }
  if (sideItems.length > 0) {
    groups.push({ id: 'classic-side', label: 'Side', kind: 'classic-column', items: sideItems });
  }
  return { mode: 'classic', groups };
}

export function buildLatticeOverviewOutline(
  latticeState: LatticeWorkspaceState,
  docsHeadings: readonly ChatOutlineHeading[],
): OverviewOutlineModel {
  const groups: OverviewOutlineGroup[] = [];

  const rootTabsNodes = collectTabsNodesInOrder(latticeState.root).filter((tabsNode) =>
    tabsNode.tabs.some(isOverviewSectionId),
  );
  for (const [index, tabsNode] of rootTabsNodes.entries()) {
    const items: OverviewOutlineItem[] = [];
    for (const tab of tabsNode.tabs) {
      if (!isOverviewSectionId(tab)) {
        continue;
      }
      items.push(toLatticeOutlineItem(tab, tabsNode, latticeState.focusedNodeId, docsHeadings));
    }
    if (items.length === 0) {
      continue;
    }
    groups.push({
      id: `lattice-panel-${tabsNode.id}`,
      label: rootTabsNodes.length === 1 ? 'Workspace' : `Panel ${index + 1}`,
      kind: 'lattice-panel',
      items,
    });
  }

  const floatingCount = latticeState.floating.length;
  for (const [index, win] of latticeState.floating.entries()) {
    const tabsNodes = collectTabsNodesInOrder(win.node).filter((tabsNode) =>
      tabsNode.tabs.some(isOverviewSectionId),
    );
    if (tabsNodes.length === 0) {
      continue;
    }
    const items: OverviewOutlineItem[] = [];
    for (const tabsNode of tabsNodes) {
      for (const tab of tabsNode.tabs) {
        if (!isOverviewSectionId(tab)) {
          continue;
        }
        items.push(toLatticeOutlineItem(tab, tabsNode, latticeState.focusedNodeId, docsHeadings));
      }
    }
    if (items.length === 0) {
      continue;
    }
    const rawTitle = win.title?.trim() ?? '';
    let floatLabel = rawTitle;
    if (floatLabel === '') {
      floatLabel = floatingCount === 1 ? 'Floating' : `Floating ${index + 1}`;
    }
    groups.push({
      id: `lattice-float-${win.id}`,
      label: floatLabel,
      kind: 'lattice-float',
      items,
    });
  }

  const hiddenIds = latticeState.hiddenViewIds.filter(isOverviewSectionId);
  if (hiddenIds.length > 0) {
    const items: OverviewOutlineItem[] = hiddenIds.map((id) => {
      const meta = getOverviewSectionMeta(id);
      return {
        id,
        title: meta.title,
        icon: meta.icon,
        isHidden: true,
        headings: [],
      };
    });
    groups.push({ id: 'lattice-hidden', label: 'Hidden', kind: 'lattice-hidden', items });
  }

  return { mode: 'lattice', groups };
}

export function focusLatticeOverviewSection(
  state: LatticeWorkspaceState,
  sectionId: OverviewSectionId,
): LatticeWorkspaceState {
  const found = findTabsNodeForView(state, sectionId);
  if (found !== null) {
    let next = state;
    if (next.zoomStack.length > 0) {
      const topId = next.zoomStack.at(-1);
      let contains = false;
      if (topId !== undefined && found.floatId === null) {
        const zoomed = findWorkspaceNodeById(next, topId);
        if (zoomed !== null) {
          contains = findNodeById(zoomed, found.tabs.id) !== null;
        }
      }
      if (found.floatId !== null || !contains) {
        next = resetZoom(next);
      }
    }
    if (found.floatId !== null) {
      const floatId = found.floatId;
      const win = next.floating.find((entry) => entry.id === floatId);
      if (win !== undefined && win.minimized === true) {
        next = {
          ...next,
          floating: next.floating.map((entry) =>
            entry.id === floatId ? { ...entry, minimized: false } : entry,
          ),
        };
      }
    }
    return activateTab(next, found.tabs.id, sectionId);
  }
  let next = state;
  if (next.zoomStack.length > 0) {
    next = resetZoom(next);
  }
  return restoreView(next, sectionId);
}
