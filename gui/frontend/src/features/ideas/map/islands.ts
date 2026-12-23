import type { Idea } from '../../../types/ideas';
import { firstTagName, IDEA_NODE_HEIGHT, IDEA_NODE_WIDTH, type MapPoint } from './map-model';

export interface IdeaIsland {
  readonly tag: string;
  readonly count: number;
  readonly center: MapPoint;
  readonly hull: readonly MapPoint[];
}

const ISLAND_PADDING = 16;

interface IslandGroup {
  readonly centers: MapPoint[];
  readonly corners: MapPoint[];
}

function cross(o: MapPoint, a: MapPoint, b: MapPoint): number {
  return (a.x - o.x) * (b.y - o.y) - (a.y - o.y) * (b.x - o.x);
}

function hullTurn(points: readonly MapPoint[], index: number, next: MapPoint): number {
  const a = points[index - 2];
  const b = points[index - 1];
  if (a === undefined || b === undefined) {
    return 1;
  }
  return cross(a, b, next);
}

function uniqueSorted(points: readonly MapPoint[]): readonly MapPoint[] {
  const sorted = [...points].toSorted((a, b) => a.x - b.x || a.y - b.y);
  const out: MapPoint[] = [];
  for (const point of sorted) {
    const last = out[out.length - 1];
    if (last === undefined || last.x !== point.x || last.y !== point.y) {
      out.push(point);
    }
  }
  return out;
}

/** Convex hull (monotone chain), counter-clockwise, first point not repeated. */
export function convexHull(points: readonly MapPoint[]): readonly MapPoint[] {
  const sorted = uniqueSorted(points);
  if (sorted.length <= 2) {
    return sorted;
  }
  const lower: MapPoint[] = [];
  for (const point of sorted) {
    while (lower.length >= 2 && hullTurn(lower, lower.length, point) <= 0) {
      lower.pop();
    }
    lower.push(point);
  }
  const upper: MapPoint[] = [];
  for (let i = sorted.length - 1; i >= 0; i -= 1) {
    const point = sorted[i];
    if (point === undefined) {
      continue;
    }
    while (upper.length >= 2 && hullTurn(upper, upper.length, point) <= 0) {
      upper.pop();
    }
    upper.push(point);
  }
  lower.pop();
  upper.pop();
  return [...lower, ...upper];
}

function average(points: readonly MapPoint[]): MapPoint {
  let x = 0;
  let y = 0;
  for (const point of points) {
    x += point.x;
    y += point.y;
  }
  return { x: x / points.length, y: y / points.length };
}

function addIdeaToGroup(group: IslandGroup, x: number, y: number): void {
  group.centers.push({ x: x + IDEA_NODE_WIDTH / 2, y: y + IDEA_NODE_HEIGHT / 2 });
  const left = x - ISLAND_PADDING;
  const top = y - ISLAND_PADDING;
  const right = x + IDEA_NODE_WIDTH + ISLAND_PADDING;
  const bottom = y + IDEA_NODE_HEIGHT + ISLAND_PADDING;
  group.corners.push(
    { x: left, y: top },
    { x: right, y: top },
    { x: right, y: bottom },
    { x: left, y: bottom },
  );
}

export function ideaIslands(ideas: readonly Idea[]): readonly IdeaIsland[] {
  const groups = new Map<string, IslandGroup>();
  for (const idea of ideas) {
    const x = idea.x;
    const y = idea.y;
    if (x === null || y === null || !Number.isFinite(x) || !Number.isFinite(y)) {
      continue;
    }
    const tag = firstTagName(idea);
    if (tag === '') {
      continue;
    }
    let group = groups.get(tag);
    if (group === undefined) {
      group = { centers: [], corners: [] };
      groups.set(tag, group);
    }
    addIdeaToGroup(group, x, y);
  }
  const islands: IdeaIsland[] = [];
  for (const [tag, group] of groups) {
    if (group.centers.length < 2) {
      continue;
    }
    const hull = convexHull(group.corners);
    if (hull.length < 3) {
      continue;
    }
    islands.push({ tag, count: group.centers.length, center: average(group.centers), hull });
  }
  return islands.toSorted((a, b) => a.tag.localeCompare(b.tag));
}
