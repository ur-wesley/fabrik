import { describe, expect, it } from 'bun:test';
import type {
  CanvasQuotaSnapshot,
  CanvasUsageDailyPoint,
  CanvasUsageModelStat,
  CanvasUsageSourceStat,
  CanvasUsageTotals,
} from '../../../types/canvas';
import {
  BAR_MAX_WIDTH_PX,
  STACK_GAP_PX,
  buildDailyBarChart,
  buildDayKeys,
  buildSeriesPlan,
  linearScale,
  niceScale,
  parseUsageRangeHours,
  roundedTopRectPath,
  stackedBarGeometry,
} from './usage-insights-math';
import {
  DEFAULT_MODEL_SORT,
  buildModelRows,
  buildProviderShares,
  buildUsageKpis,
  sortModelRows,
} from './usage-breakdown-math';
import { buildQuotaWindowSeries, nearestPointIndex } from './usage-quota-math';
import { formatCompactNumber, formatRatioPercent, formatUsd } from './usage-format';

const DAY_MS = 86_400_000;

function daily(
  day: string,
  provider: string,
  tokensIn: number,
  tokensOut: number,
): CanvasUsageDailyPoint {
  return {
    day,
    provider,
    tokens_in: tokensIn,
    tokens_out: tokensOut,
    cache_read: 0,
    cache_write: 0,
    cost_usd: 0,
  };
}

function snapshot(
  label: string,
  percentLeft: number,
  resetsAt: string,
  capturedAt: string,
): CanvasQuotaSnapshot {
  return {
    id: 0,
    provider_id: 'claude',
    window_label: label,
    percent_left: percentLeft,
    resets_at: resetsAt,
    window_seconds: 18_000,
    captured_at: capturedAt,
  };
}

describe('parseUsageRangeHours', () => {
  it('accepts the four presets and falls back to 7 days', () => {
    expect(parseUsageRangeHours('24')).toBe(24);
    expect(parseUsageRangeHours('2160')).toBe(2160);
    expect(parseUsageRangeHours('5')).toBe(168);
    expect(parseUsageRangeHours('nope')).toBe(168);
  });
});

describe('buildDayKeys', () => {
  it('covers every UTC day in the window, inclusive', () => {
    const now = Date.parse('2026-12-06T12:00:00Z');
    expect(buildDayKeys(168, now)).toEqual([
      '2026-11-29',
      '2026-11-30',
      '2026-12-01',
      '2026-12-02',
      '2026-12-03',
      '2026-12-04',
      '2026-12-05',
      '2026-12-06',
    ]);
  });

  it('returns two keys for a 24h window that crosses UTC midnight', () => {
    const now = Date.parse('2026-12-06T01:00:00Z');
    expect(buildDayKeys(24, now)).toEqual(['2026-12-05', '2026-12-06']);
  });

  it('returns one key when the window sits inside a single UTC day', () => {
    const now = Date.parse('2026-12-06T23:59:59Z');
    expect(buildDayKeys(24, now)).toHaveLength(2);
    expect(buildDayKeys(1, now - DAY_MS / 2)).toHaveLength(1);
  });
});

describe('buildDailyBarChart', () => {
  it('fills missing days with zero bars and stacks providers in fixed order', () => {
    const keys = ['2026-12-01', '2026-12-02', '2026-12-03'];
    const model = buildDailyBarChart(
      [
        { ...daily('2026-12-01', 'cursor', 100, 50), cost_usd: 0.5 },
        { ...daily('2026-12-01', 'claude', 300, 100), cost_usd: 2 },
      ],
      keys,
    );
    expect(model.bars.map((bar) => bar.day)).toEqual(keys);
    expect(model.bars[1]?.total).toBe(0);
    expect(model.bars[1]?.segments).toEqual([]);
    const first = model.bars[0];
    expect(first?.segments.map((s) => s.seriesKey)).toEqual(['claude', 'cursor']);
    expect(first?.total).toBe(550);
    expect(first?.cost).toBeCloseTo(2.5);
    expect(model.maxTotal).toBe(550);
  });

  it('adds tokens_in and tokens_out, and ignores points outside the day keys', () => {
    const model = buildDailyBarChart([daily('2026-11-01', 'claude', 10, 5)], ['2026-12-01']);
    expect(model.bars[0]?.total).toBe(0);
  });

  it('folds providers beyond the validated slot cap into Other', () => {
    const providers = ['claude', 'opencode', 'cursor', 'antigravity', 'acp', 'zeta', 'alpha'];
    const plan = buildSeriesPlan(providers);
    expect(plan.map((entry) => entry.key)).toEqual([
      'claude',
      'opencode',
      'cursor',
      'antigravity',
      'acp',
      'other',
    ]);
    expect(plan[5]?.colorIndex).toBe(-1);
  });
});

describe('niceScale', () => {
  it('rounds the maximum up to a clean step with 0 as the first tick', () => {
    const scale = niceScale(1234);
    expect(scale.ticks[0]).toBe(0);
    expect(scale.max).toBeGreaterThanOrEqual(1234);
    expect(scale.ticks.every((t, i) => i === 0 || t > (scale.ticks[i - 1] ?? 0))).toBe(true);
    expect(scale.ticks[1]).toBe(500);
  });

  it('handles zero and non-finite input with a unit scale', () => {
    expect(niceScale(0).max).toBeGreaterThan(0);
    expect(niceScale(Number.NaN).ticks[0]).toBe(0);
  });
});

describe('linearScale', () => {
  it('maps the domain onto the range and tolerates a degenerate domain', () => {
    const scale = linearScale([0, 10], [100, 0]);
    expect(scale(0)).toBe(100);
    expect(scale(5)).toBe(50);
    expect(linearScale([3, 3], [1, 9])(3)).toBe(1);
  });
});

describe('stackedBarGeometry', () => {
  it('insets neighbouring segments by a 2px gap and caps bar width', () => {
    const bar = {
      day: '2026-12-01',
      total: 100,
      cost: 0,
      segments: [
        { seriesKey: 'claude', tokens: 60, cost: 0 },
        { seriesKey: 'cursor', tokens: 40, cost: 0 },
      ],
    };
    // Y: 1px per token, baseline at 200.
    const geometry = stackedBarGeometry(bar, 0, 100, (v) => 200 - v);
    expect(geometry.width).toBe(BAR_MAX_WIDTH_PX);
    const [bottom, top] = geometry.segments;
    expect(bottom?.seriesKey).toBe('claude');
    expect(top?.seriesKey).toBe('cursor');
    // Bottom segment: baseline (200) down to value 60 (y 140) minus the 1px inset on its
    // top edge. Top segment: value 60 (y 140) plus 1px inset to value 100 (y 100).
    expect(bottom?.roundedTop).toBe(false);
    expect(top?.roundedTop).toBe(true);
    // Pixel y grows downwards, so the top segment sits above the bottom one.
    const gapBetween = (bottom?.y ?? 0) - ((top?.y ?? 0) + (top?.height ?? 0));
    expect(gapBetween).toBe(STACK_GAP_PX);
  });

  it('drops segments that collapse to zero height', () => {
    const bar = {
      day: '2026-12-01',
      total: 1,
      cost: 0,
      segments: [{ seriesKey: 'claude', tokens: 5, cost: 0 }],
    };
    // A flat scale maps every value to the same pixel, so nothing has height.
    expect(stackedBarGeometry(bar, 0, 50, () => 10).segments).toHaveLength(0);
  });
});

describe('roundedTopRectPath', () => {
  it('rounds the top corners and keeps the baseline square', () => {
    const path = roundedTopRectPath({ x: 0, y: 0, width: 20, height: 30 });
    expect(path.startsWith('M 0 30')).toBe(true);
    expect(path.endsWith('Z')).toBe(true);
    expect(path).toContain('A 4 4 0 0 1 4 0');
    expect(path).toContain('L 20 30');
  });
});

describe('buildUsageKpis', () => {
  const totals: CanvasUsageTotals = {
    tokens_in: 1000,
    tokens_out: 250,
    cache_read: 600,
    cache_write: 0,
    cost_usd: 4.2,
    cache_hit_rate: 0.6,
  };
  const sources: CanvasUsageSourceStat[] = [
    { provider: 'claude', source: 'chat', tokens_in: 1, tokens_out: 1, cost_usd: 0, events: 3 },
    { provider: 'claude', source: 'queue', tokens_in: 1, tokens_out: 1, cost_usd: 0, events: 2 },
  ];

  it('sums events over sources and keeps the backend cache hit rate', () => {
    const kpis = buildUsageKpis(totals, sources);
    expect(kpis.events).toBe(5);
    expect(kpis.cacheHitRate).toBe(0.6);
    expect(kpis.costUsd).toBe(4.2);
  });

  it('reports no cache hit rate when there were no input tokens', () => {
    expect(buildUsageKpis({ ...totals, tokens_in: 0 }, []).cacheHitRate).toBeNull();
  });
});

describe('buildProviderShares', () => {
  it('splits chat and queue tokens per provider, largest first', () => {
    const sources: CanvasUsageSourceStat[] = [
      { provider: 'cursor', source: 'chat', tokens_in: 10, tokens_out: 0, cost_usd: 0, events: 1 },
      { provider: 'claude', source: 'chat', tokens_in: 300, tokens_out: 0, cost_usd: 0, events: 1 },
      {
        provider: 'claude',
        source: 'queue',
        tokens_in: 100,
        tokens_out: 0,
        cost_usd: 0,
        events: 4,
      },
    ];
    const [first, second] = buildProviderShares(sources);
    expect(first?.provider).toBe('claude');
    expect(first?.chatShare).toBeCloseTo(0.75);
    expect(first?.queueShare).toBeCloseTo(0.25);
    expect(first?.queueJobs).toBe(4);
    expect(second?.queueShare).toBe(0);
  });
});

describe('sortModelRows', () => {
  const rows = buildModelRows([
    modelStat('claude', 'sonnet', 100, 0),
    modelStat('claude', 'opus', 900, 0),
    modelStat('cursor', 'auto', 0, 0),
  ]);

  it('sorts by tokens descending by default', () => {
    const sorted = sortModelRows(rows, DEFAULT_MODEL_SORT.key, DEFAULT_MODEL_SORT.dir);
    expect(sorted.map((r) => r.model)).toEqual(['opus', 'sonnet', 'auto']);
  });

  it('keeps null cache hit rates last in both directions', () => {
    const withCache = buildModelRows([
      modelStat('claude', 'a', 100, 50),
      modelStat('claude', 'b', 100, 10),
      modelStat('cursor', 'c', 0, 0),
    ]);
    expect(sortModelRows(withCache, 'cacheHitRate', 'asc').map((r) => r.model)).toEqual([
      'b',
      'a',
      'c',
    ]);
    expect(sortModelRows(withCache, 'cacheHitRate', 'desc').map((r) => r.model)).toEqual([
      'a',
      'b',
      'c',
    ]);
  });
});

function modelStat(
  provider: string,
  name: string,
  tokensIn: number,
  cacheRead: number,
): CanvasUsageModelStat {
  return {
    provider,
    model: name,
    tokens_in: tokensIn,
    tokens_out: 0,
    cache_read: cacheRead,
    cache_write: 0,
    cost_usd: 0,
    events: 1,
  };
}

describe('buildQuotaWindowSeries', () => {
  it('splits a window into cycles at each resets_at change and reports the reset time', () => {
    const snaps = [
      snapshot('5h', 80, '2026-12-06T05:00:00Z', '2026-12-06T01:00:00Z'),
      snapshot('5h', 40, '2026-12-06T05:00:00Z', '2026-12-06T02:00:00Z'),
      snapshot('5h', 95, '2026-12-06T10:00:00Z', '2026-12-06T06:00:00Z'),
      snapshot('7d', 50, '2026-12-10T00:00:00Z', '2026-12-06T01:00:00Z'),
    ];
    const [fiveHour, weekly] = buildQuotaWindowSeries(snaps, Date.parse('2026-12-06T00:00:00Z'));
    expect(fiveHour?.label).toBe('5h');
    expect(fiveHour?.cycles).toHaveLength(2);
    expect(fiveHour?.cycles[0]?.map((p) => p.usedPercent)).toEqual([20, 60]);
    expect(fiveHour?.resetTimes).toEqual([Date.parse('2026-12-06T06:00:00Z')]);
    expect(weekly?.label).toBe('7d');
    expect(weekly?.cycles).toHaveLength(1);
  });

  it('drops snapshots before the range start and clamps used percent', () => {
    const snaps = [
      snapshot('5h', -20, '2026-12-06T05:00:00Z', '2026-11-01T00:00:00Z'),
      snapshot('5h', 150, '2026-12-06T05:00:00Z', '2026-12-06T01:00:00Z'),
    ];
    const series = buildQuotaWindowSeries(snaps, Date.parse('2026-12-01T00:00:00Z'));
    expect(series[0]?.cycles[0]).toEqual([
      { t: Date.parse('2026-12-06T01:00:00Z'), usedPercent: 0 },
    ]);
  });
});

describe('nearestPointIndex', () => {
  it('returns the nearest index or -1 for an empty list', () => {
    const times = [10, 20, 40];
    expect(nearestPointIndex(times, 14)).toBe(0);
    expect(nearestPointIndex(times, 16)).toBe(1);
    expect(nearestPointIndex(times, 100)).toBe(2);
    expect(nearestPointIndex([], 5)).toBe(-1);
  });
});

describe('formatting', () => {
  it('formats counts in full under 10k and compact above', () => {
    expect(formatCompactNumber(1284)).toBe('1,284');
    expect(formatCompactNumber(12_900)).toBe('12.9K');
    expect(formatCompactNumber(123_400)).toBe('123K');
    expect(formatCompactNumber(4_200_000)).toBe('4.2M');
    expect(formatCompactNumber(Number.NaN)).toBe('—');
  });

  it('formats cost with cents for small amounts', () => {
    expect(formatUsd(0)).toBe('$0.00');
    expect(formatUsd(0.004)).toBe('<$0.01');
    expect(formatUsd(4.2)).toBe('$4.20');
    expect(formatUsd(12_000)).toBe('$12K');
  });

  it('formats ratios as whole percent and dashes unknown values', () => {
    expect(formatRatioPercent(0.6)).toBe('60%');
    expect(formatRatioPercent(null)).toBe('—');
  });
});
