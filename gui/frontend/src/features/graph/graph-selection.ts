import { normalizeCardType, type CanvasEdge, type CanvasThought } from '../../types/canvas';
import type { CardRect } from './edge-geometry';
import { hasActiveChildren } from './graph-tree-ops';
import { isFormableToFeature, isTaskKind } from './inspector-header-actions';
import type { WorldPos } from './node-geometry-store';

export type CanvasInteractionMode = 'pan' | 'select';

export interface WorldRect {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export interface GroupDragInput {
  readonly leadId: string;
  readonly activeIds: readonly string[];
  readonly origins: ReadonlyMap<string, WorldPos>;
  readonly rawDelta: WorldPos;
  readonly snap: (pos: WorldPos) => WorldPos;
}

export interface SelectionCapabilitiesInput {
  readonly ids: readonly string[];
  readonly thoughtsById: ReadonlyMap<string, CanvasThought>;
  readonly thoughts: readonly CanvasThought[];
  readonly edges: readonly CanvasEdge[];
  readonly collapsedRootIds: ReadonlySet<string>;
}

export interface SelectionCapabilities {
  readonly count: number;
  readonly formableFeatureIds: readonly string[];
  readonly materializableIds: readonly string[];
  readonly buildableIds: readonly string[];
  readonly verifiableIds: readonly string[];
  readonly foldableIds: readonly string[];
  readonly unfoldableIds: readonly string[];
  readonly commonKind: string | null;
}

/** Normalizes any two corner points into a non-negative width/height rect. */
export function normalizeRect(start: WorldPos, end: WorldPos): WorldRect {
  const x = Math.min(start.x, end.x);
  const y = Math.min(start.y, end.y);
  const width = Math.abs(end.x - start.x);
  const height = Math.abs(end.y - start.y);
  return { x, y, width, height };
}

/** Returns true when two axis-aligned rectangles overlap (touching edges count). */
export function rectsIntersect(a: WorldRect, b: WorldRect): boolean {
  return (
    a.x <= b.x + b.width && a.x + a.width >= b.x && a.y <= b.y + b.height && a.y + a.height >= b.y
  );
}

/** Returns IDs of all thoughts whose card bounds intersect the marquee rect. */
export function findIntersectingThoughtIds(
  marquee: WorldRect,
  thoughts: readonly CanvasThought[],
  rectFor: (id: string) => CardRect,
): readonly string[] {
  const hits: string[] = [];
  for (const thought of thoughts) {
    if (rectsIntersect(marquee, rectFor(thought.id))) {
      hits.push(thought.id);
    }
  }
  return hits;
}

/**
 * Snaps the lead node to grid and applies the exact snapped delta to every
 * group member so relative spacing across selected cards never drifts.
 */
export function computeGroupDragPositions(input: GroupDragInput): ReadonlyMap<string, WorldPos> {
  const leadOrigin = input.origins.get(input.leadId) ?? { x: 0, y: 0 };
  const snappedLead = input.snap({
    x: leadOrigin.x + input.rawDelta.x,
    y: leadOrigin.y + input.rawDelta.y,
  });
  const dx = Math.round(snappedLead.x) - leadOrigin.x;
  const dy = Math.round(snappedLead.y) - leadOrigin.y;
  const positions = new Map<string, WorldPos>();
  for (const id of input.activeIds) {
    const origin = input.origins.get(id) ?? { x: 0, y: 0 };
    positions.set(id, {
      x: Math.round(origin.x + dx),
      y: Math.round(origin.y + dy),
    });
  }
  return positions;
}

/** Computes eligible bulk-action ID subsets and shared kind for a node selection. */
export function computeSelectionCapabilities(
  input: SelectionCapabilitiesInput,
): SelectionCapabilities {
  const formableFeatureIds: string[] = [];
  const materializableIds: string[] = [];
  const buildableIds: string[] = [];
  const verifiableIds: string[] = [];
  const foldableIds: string[] = [];
  const unfoldableIds: string[] = [];
  let commonKind: string | null = null;
  let mixedKind = false;
  let count = 0;

  for (const id of input.ids) {
    const thought = input.thoughtsById.get(id);
    if (thought === undefined) {
      continue;
    }
    count += 1;
    verifiableIds.push(id);
    const kind = normalizeCardType(thought.kind);
    if (commonKind === null && !mixedKind) {
      commonKind = kind;
    } else if (commonKind !== kind) {
      commonKind = null;
      mixedKind = true;
    }
    if (isFormableToFeature(kind)) {
      formableFeatureIds.push(id);
    }
    const hasIssue = (thought.issue_id ?? '').trim() !== '';
    if ((isTaskKind(kind) || kind === 'feature' || kind === 'spec') && !hasIssue) {
      materializableIds.push(id);
    }
    if (
      kind === 'idea' ||
      kind === 'feature' ||
      kind === 'spec' ||
      kind === 'task' ||
      kind === 'todo-draft' ||
      kind === 'note' ||
      kind === 'root' ||
      kind === 'build'
    ) {
      buildableIds.push(id);
    }
    if (input.collapsedRootIds.has(id)) {
      unfoldableIds.push(id);
    } else if (hasActiveChildren(id, input.thoughts, input.edges)) {
      foldableIds.push(id);
    }
  }

  return {
    count,
    formableFeatureIds,
    materializableIds,
    buildableIds,
    verifiableIds,
    foldableIds,
    unfoldableIds,
    commonKind: mixedKind ? null : commonKind,
  };
}
