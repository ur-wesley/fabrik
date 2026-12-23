import type { MapPoint, MapRect } from './map-model';

export interface MapNodeBox extends MapRect {
  readonly id: string;
}

export interface CullLink {
  readonly a_id: string;
  readonly b_id: string;
}

const DEFAULT_MARGIN = 96;

function overlaps(a: MapRect, b: MapRect): boolean {
  return (
    a.x <= b.x + b.width && a.x + a.width >= b.x && a.y <= b.y + b.height && a.y + a.height >= b.y
  );
}

function expand(viewport: MapRect, margin: number): MapRect {
  return {
    x: viewport.x - margin,
    y: viewport.y - margin,
    width: viewport.width + margin * 2,
    height: viewport.height + margin * 2,
  };
}

/** Keeps only nodes that are inside the viewport plus a one-screen margin. */
export function cullNodes(
  nodes: readonly MapNodeBox[],
  viewport: MapRect,
  margin = DEFAULT_MARGIN,
): readonly MapNodeBox[] {
  const view = expand(viewport, margin);
  return nodes.filter((node) => overlaps(node, view));
}

function centerOf(box: MapNodeBox): MapPoint {
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

/** Liang-Barsky segment-vs-rect test: true when the line touches the rectangle. */
function segmentHitsRect(start: MapPoint, end: MapPoint, rect: MapRect): boolean {
  const dx = end.x - start.x;
  const dy = end.y - start.y;
  const p: readonly number[] = [-dx, dx, -dy, dy];
  const q: readonly number[] = [
    start.x - rect.x,
    rect.x + rect.width - start.x,
    start.y - rect.y,
    rect.y + rect.height - start.y,
  ];
  let t0 = 0;
  let t1 = 1;
  for (let i = 0; i < 4; i += 1) {
    const pi = p[i];
    const qi = q[i];
    if (pi === undefined || qi === undefined) {
      continue;
    }
    if (pi === 0) {
      if (qi < 0) {
        return false;
      }
      continue;
    }
    const t = qi / pi;
    if (pi < 0) {
      t0 = Math.max(t0, t);
      continue;
    }
    t1 = Math.min(t1, t);
  }
  return t0 <= t1;
}

/** Keeps links whose line passes through the expanded viewport. */
export function cullLinks<T extends CullLink>(
  links: readonly T[],
  boxes: ReadonlyMap<string, MapNodeBox>,
  viewport: MapRect,
  margin = DEFAULT_MARGIN,
): readonly T[] {
  const view = expand(viewport, margin);
  return links.filter((link) => {
    const a = boxes.get(link.a_id);
    const b = boxes.get(link.b_id);
    if (a === undefined || b === undefined) {
      return false;
    }
    return segmentHitsRect(centerOf(a), centerOf(b), view);
  });
}

export function findNodeAtPoint(
  boxes: ReadonlyMap<string, MapNodeBox>,
  point: MapPoint,
): MapNodeBox | undefined {
  for (const box of boxes.values()) {
    if (
      point.x >= box.x &&
      point.x <= box.x + box.width &&
      point.y >= box.y &&
      point.y <= box.y + box.height
    ) {
      return box;
    }
  }
  return undefined;
}
