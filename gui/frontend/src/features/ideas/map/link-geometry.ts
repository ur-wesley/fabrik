import type { MapPoint, MapRect } from './map-model';

export interface LinkGeometry {
  readonly start: MapPoint;
  readonly end: MapPoint;
  readonly mid: MapPoint;
}

function centerOf(rect: MapRect): MapPoint {
  return { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 };
}

function borderPoint(rect: MapRect, toward: MapPoint): MapPoint {
  const center = centerOf(rect);
  const dx = toward.x - center.x;
  const dy = toward.y - center.y;
  if (dx === 0 && dy === 0) {
    return center;
  }
  const scaleX = dx === 0 ? Number.POSITIVE_INFINITY : rect.width / 2 / Math.abs(dx);
  const scaleY = dy === 0 ? Number.POSITIVE_INFINITY : rect.height / 2 / Math.abs(dy);
  const scale = Math.min(scaleX, scaleY);
  return { x: center.x + dx * scale, y: center.y + dy * scale };
}

/** Straight edge between the facing borders of two node boxes. */
export function linkGeometry(from: MapRect, to: MapRect): LinkGeometry {
  const fromCenter = centerOf(from);
  const toCenter = centerOf(to);
  const start = borderPoint(from, toCenter);
  const end = borderPoint(to, fromCenter);
  return { start, end, mid: { x: (start.x + end.x) / 2, y: (start.y + end.y) / 2 } };
}
