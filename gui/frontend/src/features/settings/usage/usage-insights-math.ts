import type { CanvasUsageDailyPoint } from '../../../types/canvas';

/**
 * Pure aggregation and geometry for the Usage insights pane. No Solid imports, so the
 * chart maths can be unit tested and reused by the SVG components. Formatting lives in
 * usage-format.ts and quota history maths in usage-quota-math.ts.
 */

// ---------------------------------------------------------------------------
// Range
// ---------------------------------------------------------------------------

export const USAGE_RANGE_HOURS = [24, 168, 720, 2160] as const;
export type UsageRangeHours = (typeof USAGE_RANGE_HOURS)[number];
export const DEFAULT_USAGE_RANGE_HOURS: UsageRangeHours = 168;

export const USAGE_RANGE_OPTIONS: readonly { readonly value: string; readonly label: string }[] = [
  { value: '24', label: '24h' },
  { value: '168', label: '7d' },
  { value: '720', label: '30d' },
  { value: '2160', label: '90d' },
];

export function parseUsageRangeHours(value: string): UsageRangeHours {
  const parsed = Number(value);
  return USAGE_RANGE_HOURS.find((hours) => hours === parsed) ?? DEFAULT_USAGE_RANGE_HOURS;
}

const MS_PER_HOUR = 3_600_000;
const MS_PER_DAY = 86_400_000;

function utcDayKeyFromDayIndex(dayIndex: number): string {
  return new Date(dayIndex * MS_PER_DAY).toISOString().slice(0, 10);
}

/**
 * UTC day keys (YYYY-MM-DD) covering [now - rangeHours, now] inclusive. The backend
 * buckets usage by UTC day, so a 24h window can span two keys.
 */
export function buildDayKeys(rangeHours: number, nowMs: number): string[] {
  const startDay = Math.floor((nowMs - rangeHours * MS_PER_HOUR) / MS_PER_DAY);
  const endDay = Math.floor(nowMs / MS_PER_DAY);
  const keys: string[] = [];
  for (let day = startDay; day <= endDay; day += 1) {
    keys.push(utcDayKeyFromDayIndex(day));
  }
  return keys;
}

// ---------------------------------------------------------------------------
// Series colour and order
// ---------------------------------------------------------------------------

/**
 * Categorical slots from the dataviz reference palette (blue, orange, aqua, yellow,
 * magenta), validated with `scripts/validate_palette.js` for the light and dark chart
 * surfaces. Only the first five are used, because five is the validated cap for the
 * adjacent-pair gate here. Providers beyond that fold into "Other".
 */
export const CATEGORICAL_SERIES_LIGHT: readonly string[] = [
  '#257de0',
  '#f47230',
  '#00b894',
  '#f2a600',
  '#ee7fac',
];

export const CATEGORICAL_SERIES_DARK: readonly string[] = [
  '#338ced',
  '#e76624',
  '#00a888',
  '#d28e05',
  '#e24d8b',
];

/** Neutral for the folded "Other" series. Chrome grey, not a categorical slot. */
export const OTHER_SERIES_LIGHT = '#8c8c8c';
export const OTHER_SERIES_DARK = '#6e6e6e';

/** Fixed provider order. Colour follows the provider, not its rank in the data. */
export const PROVIDER_SERIES_ORDER: readonly string[] = [
  'claude',
  'opencode',
  'cursor',
  'antigravity',
  'acp',
];

export const MAX_PROVIDER_SERIES = CATEGORICAL_SERIES_LIGHT.length;
export const OTHER_SERIES_KEY = 'other';

const PROVIDER_LABELS: Readonly<Record<string, string>> = {
  claude: 'Claude Code',
  opencode: 'OpenCode',
  cursor: 'Cursor',
  antigravity: 'Antigravity',
  acp: 'ACP (Generic)',
};

export function providerDisplayName(provider: string): string {
  return PROVIDER_LABELS[provider] ?? provider;
}

/** Known providers first in fixed order, then any others alphabetically. */
export function orderProviders(providers: readonly string[]): string[] {
  const unique = [...new Set(providers)];
  const known = PROVIDER_SERIES_ORDER.filter((id) => unique.includes(id));
  const extra = unique.filter((id) => !PROVIDER_SERIES_ORDER.includes(id)).toSorted();
  return [...known, ...extra];
}

export interface SeriesEntry {
  /** Provider id, or OTHER_SERIES_KEY for the folded tail. */
  readonly key: string;
  readonly label: string;
  /** Index into the categorical palette, or -1 for the neutral "Other" series. */
  readonly colorIndex: number;
}

/**
 * Maps providers to fixed series slots. The first MAX_PROVIDER_SERIES providers in
 * canonical order keep their slot; the rest share one "Other" series.
 */
export function buildSeriesPlan(providers: readonly string[]): SeriesEntry[] {
  const ordered = orderProviders(providers);
  const entries: SeriesEntry[] = ordered
    .slice(0, MAX_PROVIDER_SERIES)
    .map((key, index) => ({ key, label: providerDisplayName(key), colorIndex: index }));
  if (ordered.length > MAX_PROVIDER_SERIES) {
    entries.push({ key: OTHER_SERIES_KEY, label: 'Other', colorIndex: -1 });
  }
  return entries;
}

export function seriesColor(entry: SeriesEntry, dark: boolean): string {
  if (entry.colorIndex < 0) {
    return dark ? OTHER_SERIES_DARK : OTHER_SERIES_LIGHT;
  }
  const palette = dark ? CATEGORICAL_SERIES_DARK : CATEGORICAL_SERIES_LIGHT;
  return palette[entry.colorIndex] ?? (dark ? OTHER_SERIES_DARK : OTHER_SERIES_LIGHT);
}

/** Maps a provider id to its plan key, folding unplanned providers into "Other". */
export function seriesKeyFor(provider: string, plan: readonly SeriesEntry[]): string {
  if (plan.some((entry) => entry.key === provider)) {
    return provider;
  }
  return OTHER_SERIES_KEY;
}

// ---------------------------------------------------------------------------
// Daily stacked bars
// ---------------------------------------------------------------------------

export interface DailyBarSegment {
  readonly seriesKey: string;
  readonly tokens: number;
  readonly cost: number;
}

export interface DailyBar {
  readonly day: string;
  readonly total: number;
  readonly cost: number;
  /** Bottom to top, in plan order. Zero-token series are omitted. */
  readonly segments: readonly DailyBarSegment[];
}

export interface DailyBarChartModel {
  readonly plan: readonly SeriesEntry[];
  readonly bars: readonly DailyBar[];
  readonly maxTotal: number;
}

function tokensOf(point: Pick<CanvasUsageDailyPoint, 'tokens_in' | 'tokens_out'>): number {
  return finiteOr0(point.tokens_in) + finiteOr0(point.tokens_out);
}

export function finiteOr0(value: number): number {
  return Number.isFinite(value) ? value : 0;
}

/**
 * Builds one bar per day key (zero bars for days without usage), stacked by provider.
 * Tokens are tokens_in + tokens_out. tokens_in already includes cache reads.
 */
export function buildDailyBarChart(
  points: readonly CanvasUsageDailyPoint[],
  dayKeys: readonly string[],
): DailyBarChartModel {
  const plan = buildSeriesPlan(points.map((point) => point.provider));
  const dayIndex = new Map(dayKeys.map((day, index) => [day, index] as const));
  const perDay: { tokens: Map<string, number>; cost: Map<string, number> }[] = dayKeys.map(() => ({
    tokens: new Map<string, number>(),
    cost: new Map<string, number>(),
  }));

  for (const point of points) {
    const index = dayIndex.get(point.day);
    if (index === undefined) {
      continue;
    }
    const key = seriesKeyFor(point.provider, plan);
    const bucket = perDay[index];
    if (bucket === undefined) {
      continue;
    }
    bucket.tokens.set(key, (bucket.tokens.get(key) ?? 0) + tokensOf(point));
    bucket.cost.set(key, (bucket.cost.get(key) ?? 0) + finiteOr0(point.cost_usd));
  }

  const bars: DailyBar[] = dayKeys.map((day, index) => {
    const bucket = perDay[index];
    const segments: DailyBarSegment[] = [];
    let total = 0;
    let cost = 0;
    for (const entry of plan) {
      const tokens = bucket?.tokens.get(entry.key) ?? 0;
      if (tokens <= 0) {
        continue;
      }
      const segmentCost = bucket?.cost.get(entry.key) ?? 0;
      segments.push({ seriesKey: entry.key, tokens, cost: segmentCost });
      total += tokens;
      cost += segmentCost;
    }
    return { day, total, cost, segments };
  });

  const maxTotal = bars.reduce((max, bar) => Math.max(max, bar.total), 0);
  return { plan, bars, maxTotal };
}

// ---------------------------------------------------------------------------
// Scales and ticks
// ---------------------------------------------------------------------------

export interface NiceScale {
  readonly max: number;
  readonly ticks: readonly number[];
}

/** Rounds the maximum up to a clean step and returns 0..max ticks (about targetTicks). */
export function niceScale(maxValue: number, targetTicks = 4): NiceScale {
  const safeMax = Number.isFinite(maxValue) && maxValue > 0 ? maxValue : 1;
  const rawStep = safeMax / Math.max(1, targetTicks);
  const magnitude = 10 ** Math.floor(Math.log10(rawStep));
  const normalized = rawStep / magnitude;
  let niceNormalized = 10;
  if (normalized <= 1) {
    niceNormalized = 1;
  } else if (normalized <= 2) {
    niceNormalized = 2;
  } else if (normalized <= 2.5) {
    niceNormalized = 2.5;
  } else if (normalized <= 5) {
    niceNormalized = 5;
  }
  const step = niceNormalized * magnitude;
  const steps = Math.ceil(safeMax / step);
  const ticks: number[] = [];
  for (let i = 0; i <= steps; i += 1) {
    ticks.push(Number((i * step).toPrecision(12)));
  }
  return { max: ticks[ticks.length - 1] ?? step, ticks };
}

/** Linear map from a domain to a range. A degenerate domain maps to the range start. */
export function linearScale(
  domain: readonly [number, number],
  range: readonly [number, number],
): (value: number) => number {
  const [d0, d1] = domain;
  const [r0, r1] = range;
  if (d1 === d0) {
    return () => r0;
  }
  return (value: number) => r0 + ((value - d0) / (d1 - d0)) * (r1 - r0);
}

// ---------------------------------------------------------------------------
// Stacked bar geometry
// ---------------------------------------------------------------------------

/** The visual gap between touching stacked segments, in px (1px inset per side). */
export const STACK_GAP_PX = 2;
export const BAR_MAX_WIDTH_PX = 24;
export const BAR_CORNER_RADIUS_PX = 4;

export interface BarRect {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export interface BarSegmentRect extends BarRect {
  readonly seriesKey: string;
  /** True for the top segment only: the data end is rounded, the baseline stays square. */
  readonly roundedTop: boolean;
}

export interface BarGeometry {
  readonly x: number;
  readonly width: number;
  readonly segments: readonly BarSegmentRect[];
}

/**
 * Geometry for one stacked bar in a band. The bar is capped at BAR_MAX_WIDTH_PX and
 * centred in its band. Segments are inset so neighbours show a STACK_GAP_PX gap.
 */
export function stackedBarGeometry(
  bar: DailyBar,
  bandX: number,
  bandWidth: number,
  yForValue: (value: number) => number,
): BarGeometry {
  const width = Math.min(BAR_MAX_WIDTH_PX, bandWidth * 0.6);
  const x = bandX + (bandWidth - width) / 2;
  const half = STACK_GAP_PX / 2;
  const segments: BarSegmentRect[] = [];
  let cumulative = 0;
  bar.segments.forEach((segment, index) => {
    const bottomValue = cumulative;
    cumulative += segment.tokens;
    const isBottom = index === 0;
    const isTop = index === bar.segments.length - 1;
    const yBottom = yForValue(bottomValue) - (isBottom ? 0 : half);
    const yTop = yForValue(cumulative) + (isTop ? 0 : half);
    const height = Math.max(0, yBottom - yTop);
    if (height <= 0) {
      return;
    }
    segments.push({
      seriesKey: segment.seriesKey,
      x,
      y: yTop,
      width,
      height,
      roundedTop: isTop,
    });
  });
  return { x, width, segments };
}

/** SVG path for a rectangle with rounded top corners and a square bottom. */
export function roundedTopRectPath(rect: BarRect): string {
  const { x, y, width, height } = rect;
  const r = Math.max(0, Math.min(BAR_CORNER_RADIUS_PX, width / 2, height));
  const right = x + width;
  const bottom = y + height;
  return [
    `M ${x} ${bottom}`,
    `L ${x} ${y + r}`,
    `A ${r} ${r} 0 0 1 ${x + r} ${y}`,
    `L ${right - r} ${y}`,
    `A ${r} ${r} 0 0 1 ${right} ${y + r}`,
    `L ${right} ${bottom}`,
    'Z',
  ].join(' ');
}
