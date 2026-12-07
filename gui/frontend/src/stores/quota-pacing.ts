import type { CanvasQuotaSnapshot, CanvasQuotaWindow } from '../types/canvas';

/**
 * Pure pacing math for quota windows. No Solid imports, so it is safe to unit test
 * and to call from memos. Callers are responsible for skipping projections when the
 * provider is stale or its session expired: the windows are then not fresh and the
 * math here cannot know that.
 */

export type PaceStatus = 'under' | 'on-track' | 'ahead' | 'way-ahead';

export interface ExhaustionProjection {
  readonly at: Date;
  /** True when exhaustion lands before the window resets. Only then is it worth showing. */
  readonly beforeReset: boolean;
}

const MS_PER_HOUR = 3_600_000;
const MS_PER_MINUTE = 60_000;
const RATE_LOOKBACK_MS = 3 * MS_PER_HOUR;
const RATE_MIN_SPAN_MS = 15 * MS_PER_MINUTE;
const RATE_MIN_POINTS = 2;
/** Windows longer than this (weekly, monthly) use the average rate since window start. */
const LONG_WINDOW_SECONDS = 86_400;
/** Below this much remaining quota a projection is noise, so none is reported. */
const PROJECTION_MIN_PERCENT_LEFT = 5;

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function parseTime(iso: string | null | undefined): number | null {
  if (iso === undefined || iso === null || iso === '') {
    return null;
  }
  const t = Date.parse(iso);
  return Number.isFinite(t) ? t : null;
}

function usedPercent(percentLeft: number): number {
  return clamp(100 - percentLeft, 0, 100);
}

/**
 * Fraction (0..1) of the window that has elapsed. Null when the window is not a time
 * window (window_seconds missing or 0) or when resets_at is missing, invalid or past.
 */
export function windowElapsedFraction(window: CanvasQuotaWindow, now: number): number | null {
  const seconds = window.window_seconds ?? 0;
  if (!(seconds > 0)) {
    return null;
  }
  const resetsAt = parseTime(window.resets_at);
  if (resetsAt === null || resetsAt <= now) {
    return null;
  }
  const start = resetsAt - seconds * 1000;
  return clamp((now - start) / (seconds * 1000), 0, 1);
}

/**
 * Used percent minus the percent that "on pace" usage would be at this point in the
 * window. Positive means burning faster than the window allows. Null when unknown.
 */
export function paceDelta(window: CanvasQuotaWindow, now: number): number | null {
  const elapsed = windowElapsedFraction(window, now);
  if (elapsed === null) {
    return null;
  }
  return usedPercent(window.percent_left) - elapsed * 100;
}

/** Buckets a pace delta. Boundaries: below -10 is under, up to 10 is on track, up to 25 ahead. */
export function paceStatus(delta: number | null): PaceStatus | null {
  if (delta === null) {
    return null;
  }
  if (delta < -10) {
    return 'under';
  }
  if (delta <= 10) {
    return 'on-track';
  }
  if (delta <= 25) {
    return 'ahead';
  }
  return 'way-ahead';
}

/**
 * Snapshots that belong to the cycle of the most recent snapshot (same resets_at),
 * sorted ascending by captured_at. Snapshots from earlier cycles are dropped.
 */
export function currentCycleSnapshots(
  snapshots: readonly CanvasQuotaSnapshot[],
  now: number = Number.POSITIVE_INFINITY,
): readonly CanvasQuotaSnapshot[] {
  const timed = snapshots
    .map((s) => ({ s, t: parseTime(s.captured_at) }))
    .filter((x): x is { s: CanvasQuotaSnapshot; t: number } => x.t !== null && x.t <= now)
    .toSorted((a, b) => a.t - b.t);
  const latest = timed[timed.length - 1];
  if (latest === undefined) {
    return [];
  }
  return timed.filter((x) => x.s.resets_at === latest.s.resets_at).map((x) => x.s);
}

/** Used percent per snapshot of the current cycle, ascending. Feeds the sparkline. */
export function currentCycleUsedSeries(
  snapshots: readonly CanvasQuotaSnapshot[],
  now: number = Number.POSITIVE_INFINITY,
): readonly number[] {
  return currentCycleSnapshots(snapshots, now).map((s) => usedPercent(s.percent_left));
}

/**
 * Least-squares slope in used-percent per hour over the cycle's snapshots from the last
 * 3 hours. Null when there are too few points or they span under 15 minutes (the caller
 * then falls back). Otherwise returns the slope, which may be zero or negative.
 */
function recentSlopePerHour(cycle: readonly CanvasQuotaSnapshot[], now: number): number | null {
  const points = cycle
    .map((s) => ({ t: parseTime(s.captured_at), used: usedPercent(s.percent_left) }))
    .filter((p): p is { t: number; used: number } => p.t !== null && p.t >= now - RATE_LOOKBACK_MS);

  const first = points[0];
  const last = points[points.length - 1];
  if (
    points.length < RATE_MIN_POINTS ||
    first === undefined ||
    last === undefined ||
    last.t - first.t < RATE_MIN_SPAN_MS
  ) {
    return null;
  }
  const meanT = points.reduce((sum, p) => sum + p.t, 0) / points.length;
  const meanUsed = points.reduce((sum, p) => sum + p.used, 0) / points.length;
  let num = 0;
  let den = 0;
  for (const p of points) {
    num += (p.t - meanT) * (p.used - meanUsed);
    den += (p.t - meanT) ** 2;
  }
  if (!(den > 0)) {
    return null;
  }
  return (num / den) * MS_PER_HOUR;
}

/**
 * Burn rate in used-percent per hour for the current cycle.
 *
 * For windows up to 24 hours, uses a least-squares slope over the snapshots from the last
 * 3 hours when they span at least 15 minutes and there are at least 2 points. Longer
 * windows (weekly, monthly) skip the slope: a recent spike would be extrapolated over
 * days. Otherwise falls back to the average rate since the window started, derived from
 * the latest snapshot's resets_at and window_seconds. Null when unknown or when the rate
 * is not positive.
 */
export function burnRatePerHour(
  snapshots: readonly CanvasQuotaSnapshot[],
  now: number,
): number | null {
  const cycle = currentCycleSnapshots(snapshots, now);
  const latest = cycle[cycle.length - 1];
  if (latest === undefined) {
    return null;
  }

  if ((latest.window_seconds ?? 0) <= LONG_WINDOW_SECONDS) {
    const slope = recentSlopePerHour(cycle, now);
    if (slope !== null) {
      return slope > 0 ? slope : null;
    }
  }

  const resetsAt = parseTime(latest.resets_at);
  const seconds = latest.window_seconds;
  if (resetsAt === null || !(seconds > 0) || resetsAt <= now) {
    return null;
  }
  const elapsedHours = (now - (resetsAt - seconds * 1000)) / MS_PER_HOUR;
  // Right after a reset the average is built on minutes of data and projects wildly.
  // Require at least 1h, or 5% of the window, whichever is longer.
  const minElapsedHours = Math.max(1, (seconds / 3600) * 0.05);
  if (!(elapsedHours >= minElapsedHours)) {
    return null;
  }
  const perHour = usedPercent(latest.percent_left) / elapsedHours;
  return perHour > 0 ? perHour : null;
}

/**
 * Time at which percent_left reaches 0 at the given burn rate. Null when the rate is
 * unknown or not positive, or when fewer than 5 percent remain (near-empty windows are
 * too noisy to project from).
 */
export function projectExhaustion(
  window: CanvasQuotaWindow,
  ratePerHour: number | null,
  now: number,
): ExhaustionProjection | null {
  if (ratePerHour === null || !(ratePerHour > 0)) {
    return null;
  }
  const left = clamp(window.percent_left, 0, 100);
  if (left < PROJECTION_MIN_PERCENT_LEFT) {
    return null;
  }
  const at = now + (left / ratePerHour) * MS_PER_HOUR;
  const resetsAt = parseTime(window.resets_at);
  return {
    at: new Date(at),
    beforeReset: resetsAt !== null && at < resetsAt,
  };
}

/**
 * Used percent at the end of the cycle before the current one: the last snapshot whose
 * resets_at differs from the latest snapshot's. Null when there is no earlier cycle.
 */
export function previousCycleEnd(snapshots: readonly CanvasQuotaSnapshot[]): number | null {
  const timed = snapshots
    .map((s) => ({ s, t: parseTime(s.captured_at) }))
    .filter((x): x is { s: CanvasQuotaSnapshot; t: number } => x.t !== null)
    .toSorted((a, b) => a.t - b.t);
  const latest = timed[timed.length - 1];
  if (latest === undefined) {
    return null;
  }
  const previous = timed.filter((x) => x.s.resets_at !== latest.s.resets_at).pop();
  return previous === undefined ? null : usedPercent(previous.s.percent_left);
}

/**
 * Compact duration: "3d 4h", "2d", "2h 14m", "2h", "45m", "<1m". Negative or sub-minute
 * values read as "<1m".
 */
export function formatDuration(ms: number): string {
  if (!(ms >= MS_PER_MINUTE)) {
    return '<1m';
  }
  const totalMinutes = Math.floor(ms / MS_PER_MINUTE);
  const days = Math.floor(totalMinutes / 1440);
  const hours = Math.floor((totalMinutes % 1440) / 60);
  const minutes = totalMinutes % 60;
  if (days > 0) {
    return hours > 0 ? `${days}d ${hours}h` : `${days}d`;
  }
  if (hours > 0) {
    return minutes > 0 ? `${hours}h ${minutes}m` : `${hours}h`;
  }
  return `${minutes}m`;
}

/**
 * Countdown from now until resets_at, formatted by formatDuration. Null when resets_at is
 * missing, invalid, or already past.
 */
export function formatCountdown(resetsAt: string | null | undefined, now: number): string | null {
  const t = parseTime(resetsAt);
  if (t === null || t <= now) {
    return null;
  }
  return formatDuration(t - now);
}

/** Keeps only the snapshots recorded for one window of a provider (matched by label). */
export function snapshotsForWindowLabel(
  snapshots: readonly CanvasQuotaSnapshot[],
  label: string,
): readonly CanvasQuotaSnapshot[] {
  return snapshots.filter((s) => s.window_label === label);
}
