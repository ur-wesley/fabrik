import type { Idea } from '../../../types/ideas';
import { firstTagName, IDEA_NODE_HEIGHT, IDEA_NODE_WIDTH, type MapPoint } from './map-model';

export interface IdeaIsland {
  readonly tag: string;
  readonly count: number;
  readonly center: MapPoint;
  readonly hull: readonly MapPoint[];
}

const ISLAND_PADDING = 16;

/** Ideas of one tag further apart than this get separate islands, so no island spans the map. */
const ISLAND_REACH = 160;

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

function cornersOf(point: MapPoint): readonly MapPoint[] {
  const left = point.x - ISLAND_PADDING;
  const top = point.y - ISLAND_PADDING;
  const right = point.x + IDEA_NODE_WIDTH + ISLAND_PADDING;
  const bottom = point.y + IDEA_NODE_HEIGHT + ISLAND_PADDING;
  return [
    { x: left, y: top },
    { x: right, y: top },
    { x: right, y: bottom },
    { x: left, y: bottom },
  ];
}

function areClose(a: MapPoint, b: MapPoint): boolean {
  return (
    Math.abs(a.x - b.x) <= IDEA_NODE_WIDTH + ISLAND_REACH &&
    Math.abs(a.y - b.y) <= IDEA_NODE_HEIGHT + ISLAND_REACH
  );
}

function clusterByDistance(points: readonly MapPoint[]): readonly (readonly MapPoint[])[] {
  let clusters: MapPoint[][] = [];
  for (const point of points) {
    const near = clusters.filter((cluster) => cluster.some((other) => areClose(point, other)));
    const merged = [...near.flat(), point];
    clusters = [...clusters.filter((cluster) => !near.includes(cluster)), merged];
  }
  return clusters;
}

/** One area per group of neighbouring ideas that share their first tag. */
export function ideaIslands(ideas: readonly Idea[]): readonly IdeaIsland[] {
  const byTag = new Map<string, MapPoint[]>();
  for (const idea of ideas) {
    const { x, y } = idea;
    const tag = firstTagName(idea);
    if (tag === '' || x === null || y === null || !Number.isFinite(x) || !Number.isFinite(y)) {
      continue;
    }
    byTag.set(tag, [...(byTag.get(tag) ?? []), { x, y }]);
  }
  const islands: IdeaIsland[] = [];
  for (const [tag, points] of byTag) {
    for (const cluster of clusterByDistance(points)) {
      if (cluster.length < 2) {
        continue;
      }
      const middle = average(cluster);
      islands.push({
        tag,
        count: cluster.length,
        center: { x: middle.x + IDEA_NODE_WIDTH / 2, y: middle.y + IDEA_NODE_HEIGHT / 2 },
        hull: convexHull(cluster.flatMap(cornersOf)),
      });
    }
  }
  return islands.toSorted((a, b) => a.tag.localeCompare(b.tag));
}
