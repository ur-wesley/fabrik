import type { Idea, IdeaLink, IdeaPosition, IdeaSnapshot } from '../../../types/ideas';
import {
  foldText,
  firstTagName,
  ideaDegrees,
  ideaNodeDimensions,
  type MapPoint,
  type MapRect,
} from './map-model';

const GAP_X = 32;
const GAP_Y = 26;
const MAX_GROWTH_STEPS = 4;

interface Size {
  readonly width: number;
  readonly height: number;
}

interface PlacedEntry {
  readonly pos: MapPoint;
  readonly rect: MapRect;
  readonly tag: string;
}

const STEP_X = ideaNodeDimensions(MAX_GROWTH_STEPS).width + GAP_X;
const STEP_Y = ideaNodeDimensions(MAX_GROWTH_STEPS).height + GAP_Y;

function roundPoint(point: MapPoint): MapPoint {
  return { x: Math.round(point.x), y: Math.round(point.y) };
}

function overlaps(a: MapRect, b: MapRect): boolean {
  return (
    a.x < b.x + b.width + GAP_X &&
    a.x + a.width + GAP_X > b.x &&
    a.y < b.y + b.height + GAP_Y &&
    a.y + a.height + GAP_Y > b.y
  );
}

function rectAt(spot: MapPoint, size: Size): MapRect {
  return { x: spot.x, y: spot.y, width: size.width, height: size.height };
}

function collides(spot: MapPoint, size: Size, occupied: readonly MapRect[]): boolean {
  const candidate = rectAt(spot, size);
  return occupied.some((rect) => overlaps(candidate, rect));
}

function ringSpot(
  preferred: MapPoint,
  ring: number,
  size: Size,
  occupied: readonly MapRect[],
): MapPoint | null {
  for (let dy = -ring; dy <= ring; dy += 1) {
    for (let dx = -ring; dx <= ring; dx += 1) {
      if (Math.max(Math.abs(dx), Math.abs(dy)) !== ring) {
        continue;
      }
      const spot = {
        x: preferred.x + dx * STEP_X,
        y: preferred.y + dy * STEP_Y,
      };
      if (!collides(spot, size, occupied)) {
        return spot;
      }
    }
  }
  return null;
}

/** Nearest spot to `preferred` that keeps clear of every occupied box. */
export function findFreeSpot(
  preferred: MapPoint,
  size: Size,
  occupied: readonly MapRect[],
): MapPoint {
  if (!collides(preferred, size, occupied)) {
    return preferred;
  }
  const maxRing = occupied.length + 4;
  for (let ring = 1; ring <= maxRing; ring += 1) {
    const spot = ringSpot(preferred, ring, size, occupied);
    if (spot !== null) {
      return spot;
    }
  }
  let maxRight = preferred.x;
  for (const rect of occupied) {
    maxRight = Math.max(maxRight, rect.x + rect.width);
  }
  return { x: maxRight + GAP_X, y: preferred.y };
}

function preferredNear(anchors: readonly MapRect[], size: Size): MapPoint {
  let minY = Number.POSITIVE_INFINITY;
  let maxY = Number.NEGATIVE_INFINITY;
  let maxRight = Number.NEGATIVE_INFINITY;
  for (const rect of anchors) {
    minY = Math.min(minY, rect.y);
    maxY = Math.max(maxY, rect.y + rect.height);
    maxRight = Math.max(maxRight, rect.x + rect.width);
  }
  return roundPoint({
    x: maxRight + GAP_X,
    y: (minY + maxY) / 2 - size.height / 2,
  });
}

function outerEdge(occupied: readonly MapRect[]): MapPoint {
  if (occupied.length === 0) {
    return { x: 0, y: 0 };
  }
  let minY = Number.POSITIVE_INFINITY;
  let maxRight = Number.NEGATIVE_INFINITY;
  for (const rect of occupied) {
    minY = Math.min(minY, rect.y);
    maxRight = Math.max(maxRight, rect.x + rect.width);
  }
  return roundPoint({ x: maxRight + GAP_X, y: minY });
}

function linkedAnchors(
  ideaId: string,
  links: readonly IdeaLink[],
  placed: ReadonlyMap<string, PlacedEntry>,
): readonly MapRect[] {
  const found: { readonly id: string; readonly rect: MapRect }[] = [];
  for (const link of links) {
    if (link.a_id !== ideaId && link.b_id !== ideaId) {
      continue;
    }
    const otherId = link.a_id === ideaId ? link.b_id : link.a_id;
    const entry = placed.get(otherId);
    if (entry === undefined) {
      continue;
    }
    found.push({ id: otherId, rect: entry.rect });
  }
  found.sort((a, b) => a.id.localeCompare(b.id));
  return found.map((item) => item.rect);
}

function tagAnchors(tag: string, placed: ReadonlyMap<string, PlacedEntry>): readonly MapRect[] {
  if (tag === '') {
    return [];
  }
  const wanted = foldText(tag);
  const found: { readonly id: string; readonly rect: MapRect }[] = [];
  for (const [id, entry] of placed) {
    if (entry.tag !== '' && foldText(entry.tag) === wanted) {
      found.push({ id, rect: entry.rect });
    }
  }
  found.sort((a, b) => a.id.localeCompare(b.id));
  return found.map((item) => item.rect);
}

interface PreferenceInput {
  readonly id: string;
  readonly tag: string;
  readonly links: readonly IdeaLink[];
  readonly placed: ReadonlyMap<string, PlacedEntry>;
  readonly occupied: readonly MapRect[];
  readonly size: Size;
}

function preferredFor(input: PreferenceInput): MapPoint {
  const linked = linkedAnchors(input.id, input.links, input.placed);
  if (linked.length > 0) {
    return preferredNear(linked, input.size);
  }
  const tagged = tagAnchors(input.tag, input.placed);
  if (tagged.length > 0) {
    return preferredNear(tagged, input.size);
  }
  return outerEdge(input.occupied);
}

function isPlaced(idea: Idea): boolean {
  return (
    typeof idea.x === 'number' &&
    typeof idea.y === 'number' &&
    Number.isFinite(idea.x) &&
    Number.isFinite(idea.y)
  );
}

/**
 * Places all ideas that have no position yet: near a linked idea first, else near
 * ideas sharing the first tag, else at the outer edge. Deterministic, gap-free.
 */
export function placeNewIdeas(snapshot: IdeaSnapshot): readonly IdeaPosition[] {
  const degrees = ideaDegrees(snapshot.links);
  const placed = new Map<string, PlacedEntry>();
  const occupied: MapRect[] = [];
  const unplaced: Idea[] = [];
  for (const idea of snapshot.ideas) {
    if (!isPlaced(idea)) {
      unplaced.push(idea);
      continue;
    }
    const x = idea.x ?? 0;
    const y = idea.y ?? 0;
    const dims = ideaNodeDimensions(degrees.get(idea.id) ?? 0);
    const rect = rectAt({ x, y }, dims);
    placed.set(idea.id, { pos: { x, y }, rect, tag: firstTagName(idea) });
    occupied.push(rect);
  }
  const results: IdeaPosition[] = [];
  for (const idea of unplaced) {
    const size = ideaNodeDimensions(degrees.get(idea.id) ?? 0);
    const preferred = preferredFor({
      id: idea.id,
      tag: firstTagName(idea),
      links: snapshot.links,
      placed,
      occupied,
      size,
    });
    const spot = findFreeSpot(preferred, size, occupied);
    const rect = rectAt(spot, size);
    placed.set(idea.id, { pos: spot, rect, tag: firstTagName(idea) });
    occupied.push(rect);
    results.push({ id: idea.id, x: spot.x, y: spot.y, pinned: false });
  }
  return results;
}
