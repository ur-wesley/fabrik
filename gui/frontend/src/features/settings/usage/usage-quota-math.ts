import type { CanvasQuotaSnapshot } from '../../../types/canvas';

/**
 * Quota history maths: cycles per window, reset boundaries, nearest-sample lookup and
 * SVG path output. No Solid imports.
 */

// ---------------------------------------------------------------------------
// Quota history
// ---------------------------------------------------------------------------

export interface QuotaPoint {
  readonly t: number;
  readonly usedPercent: number;
}

export interface QuotaWindowSeries {
  readonly label: string;
  /** Points split into reset cycles. Each cycle is drawn as its own polyline. */
  readonly cycles: readonly (readonly QuotaPoint[])[];
  /** Timestamps where a new cycle starts (resets_at changed). */
  readonly resetTimes: readonly number[];
}

function usedPercentOf(percentLeft: number): number {
  return Math.min(100, Math.max(0, 100 - percentLeft));
}

/**
 * Groups snapshots by window label into cycles. A cycle ends when resets_at changes;
 * the reset itself is reported as a boundary time. Snapshots before sinceMs are dropped.
 */
export function buildQuotaWindowSeries(
  snapshots: readonly CanvasQuotaSnapshot[],
  sinceMs: number,
): QuotaWindowSeries[] {
  const sorted = snapshots
    .map((snap) => ({ snap, t: Date.parse(snap.captured_at) }))
    .filter(
      ({ snap, t }) => Number.isFinite(t) && t >= sinceMs && Number.isFinite(snap.percent_left),
    )
    .toSorted((a, b) => a.t - b.t);

  const labels: string[] = [];
  const byLabel = new Map<
    string,
    { cycles: QuotaPoint[][]; resets: number[]; lastResetsAt: string | null }
  >();
  for (const { snap, t } of sorted) {
    let bucket = byLabel.get(snap.window_label);
    if (bucket === undefined) {
      bucket = { cycles: [[]], resets: [], lastResetsAt: null };
      byLabel.set(snap.window_label, bucket);
      labels.push(snap.window_label);
    }
    if (bucket.lastResetsAt !== null && bucket.lastResetsAt !== snap.resets_at) {
      bucket.resets.push(t);
      bucket.cycles.push([]);
    }
    bucket.lastResetsAt = snap.resets_at;
    bucket.cycles[bucket.cycles.length - 1]?.push({
      t,
      usedPercent: usedPercentOf(snap.percent_left),
    });
  }

  return labels.map((label) => {
    const bucket = byLabel.get(label);
    return {
      label,
      cycles: (bucket?.cycles ?? []).filter((cycle) => cycle.length > 0),
      resetTimes: bucket?.resets ?? [],
    };
  });
}

/** Index of the point whose time is nearest to target, or -1 when there are none. */
export function nearestPointIndex(times: readonly number[], target: number): number {
  if (times.length === 0) {
    return -1;
  }
  let low = 0;
  let high = times.length - 1;
  while (low < high) {
    const mid = Math.floor((low + high) / 2);
    if ((times[mid] ?? 0) < target) {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  const candidate = times[low] ?? 0;
  const before = low > 0 ? (times[low - 1] ?? candidate) : candidate;
  return Math.abs(before - target) < Math.abs(candidate - target) ? low - 1 : low;
}

/** SVG polyline path ("M x y L x y ...") for already-projected points. */
export function linePath(points: readonly { readonly x: number; readonly y: number }[]): string {
  return points
    .map((point, index) => `${index === 0 ? 'M' : 'L'} ${round2(point.x)} ${round2(point.y)}`)
    .join(' ');
}

function round2(value: number): number {
  return Math.round(value * 100) / 100;
}
