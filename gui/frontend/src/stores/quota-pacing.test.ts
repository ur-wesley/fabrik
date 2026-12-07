import { describe, expect, test } from 'bun:test';
import type { CanvasQuotaSnapshot, CanvasQuotaWindow } from '../types/canvas';
import {
  burnRatePerHour,
  currentCycleUsedSeries,
  formatCountdown,
  formatDuration,
  paceDelta,
  paceStatus,
  previousCycleEnd,
  projectExhaustion,
  snapshotsForWindowLabel,
  windowElapsedFraction,
} from './quota-pacing';

const MIN = 60_000;
const HOUR = 60 * MIN;
const NOW = Date.parse('2026-12-06T12:00:00Z');
const FIVE_HOURS_S = 5 * 3600;
const DAY_MS = 24 * HOUR;
const WEEK_S = 7 * 86_400;
const MONTH_S = 30 * 86_400;

function iso(offsetMs: number): string {
  return new Date(NOW + offsetMs).toISOString();
}

function window(overrides: Partial<CanvasQuotaWindow> = {}): CanvasQuotaWindow {
  return {
    label: '5h',
    percent_left: 40,
    resets_at: iso(HOUR),
    window_seconds: FIVE_HOURS_S,
    ...overrides,
  };
}

function snap(
  overrides: Partial<CanvasQuotaSnapshot> & { readonly minutes: number },
): CanvasQuotaSnapshot {
  const { minutes, ...rest } = overrides;
  return {
    id: 1,
    provider_id: 'anthropic',
    window_label: '5h',
    percent_left: 50,
    resets_at: iso(HOUR),
    window_seconds: FIVE_HOURS_S,
    captured_at: iso(minutes * MIN),
    ...rest,
  };
}

describe('windowElapsedFraction', () => {
  test('derives the elapsed share from resets_at and window_seconds', () => {
    // 5h window, resets in 1h: 4h have elapsed.
    expect(windowElapsedFraction(window(), NOW)).toBeCloseTo(0.8, 5);
  });

  test('returns null for non-time windows, missing or past resets_at', () => {
    expect(windowElapsedFraction(window({ window_seconds: 0 }), NOW)).toBeNull();
    expect(windowElapsedFraction(window({ window_seconds: undefined }), NOW)).toBeNull();
    expect(windowElapsedFraction(window({ resets_at: undefined }), NOW)).toBeNull();
    expect(windowElapsedFraction(window({ resets_at: 'not-a-date' }), NOW)).toBeNull();
    expect(windowElapsedFraction(window({ resets_at: iso(-MIN) }), NOW)).toBeNull();
  });

  test('clamps to 0 when the window has not started yet', () => {
    // 1h window resetting in 3h starts in 2h.
    expect(
      windowElapsedFraction(window({ window_seconds: 3600, resets_at: iso(3 * HOUR) }), NOW),
    ).toBe(0);
  });
});

describe('paceDelta and paceStatus', () => {
  test('delta is used percent minus elapsed percent', () => {
    // 60% used at 80% elapsed is 20 points under pace.
    expect(paceDelta(window({ percent_left: 40 }), NOW)).toBeCloseTo(-20, 5);
  });

  test('delta is null when the elapsed fraction is unknown', () => {
    expect(paceDelta(window({ window_seconds: 0 }), NOW)).toBeNull();
  });

  test('buckets deltas at the documented boundaries', () => {
    expect(paceStatus(null)).toBeNull();
    expect(paceStatus(-10.5)).toBe('under');
    expect(paceStatus(-10)).toBe('on-track');
    expect(paceStatus(10)).toBe('on-track');
    expect(paceStatus(10.5)).toBe('ahead');
    expect(paceStatus(25)).toBe('ahead');
    expect(paceStatus(25.5)).toBe('way-ahead');
  });
});

describe('burnRatePerHour', () => {
  test('uses the least-squares slope over recent points in the current cycle', () => {
    // 10% used at -60min, 20% at -30min, 30% at now: 20 points per hour.
    const rate = burnRatePerHour(
      [
        snap({ id: 1, minutes: -60, percent_left: 90 }),
        snap({ id: 2, minutes: -30, percent_left: 80 }),
        snap({ id: 3, minutes: 0, percent_left: 70 }),
      ],
      NOW,
    );
    expect(rate).toBeCloseTo(20, 5);
  });

  test('ignores snapshots from earlier cycles', () => {
    const earlierCycle = snap({ id: 1, minutes: -90, percent_left: 5, resets_at: iso(-HOUR) });
    const rate = burnRatePerHour(
      [
        earlierCycle,
        snap({ id: 2, minutes: -30, percent_left: 80 }),
        snap({ id: 3, minutes: 0, percent_left: 70 }),
      ],
      NOW,
    );
    expect(rate).toBeCloseTo(20, 5);
  });

  test('falls back to the average since window start when the span is under 15 minutes', () => {
    // Only 5 minutes apart: average of 30% used over 4h elapsed = 7.5 per hour.
    const rate = burnRatePerHour(
      [
        snap({ id: 1, minutes: -5, percent_left: 75 }),
        snap({ id: 2, minutes: 0, percent_left: 70 }),
      ],
      NOW,
    );
    expect(rate).toBeCloseTo(7.5, 5);
  });

  test('falls back to the average for a single snapshot', () => {
    expect(burnRatePerHour([snap({ minutes: 0, percent_left: 70 })], NOW)).toBeCloseTo(7.5, 5);
  });

  test('returns null right after a weekly reset instead of projecting from minutes of data', () => {
    // Weekly window reset 30 minutes ago with 5% already used; the minimum is 5% of 168h.
    const resetsAt = iso(WEEK_S * 1000 - 30 * MIN);
    const rate = burnRatePerHour(
      [snap({ minutes: 0, percent_left: 95, window_seconds: WEEK_S, resets_at: resetsAt })],
      NOW,
    );
    expect(rate).toBeNull();
  });

  test('uses the average since window start for a monthly window, ignoring a recent spike', () => {
    // 30% used in the last hour, but the monthly window started 4 days ago (96h):
    // average 30 / 96 = 0.3125 per hour. The 3h slope would be 20 per hour.
    const monthlyReset = iso(26 * DAY_MS);
    const rate = burnRatePerHour(
      [
        snap({
          id: 1,
          minutes: -60,
          percent_left: 90,
          window_seconds: MONTH_S,
          resets_at: monthlyReset,
        }),
        snap({
          id: 2,
          minutes: -30,
          percent_left: 80,
          window_seconds: MONTH_S,
          resets_at: monthlyReset,
        }),
        snap({
          id: 3,
          minutes: 0,
          percent_left: 70,
          window_seconds: MONTH_S,
          resets_at: monthlyReset,
        }),
      ],
      NOW,
    );
    expect(rate).toBeCloseTo(0.3125, 4);
  });

  test('uses the average since window start for a weekly window', () => {
    // Weekly window started 4 days ago (96h): 30% used gives 0.3125 per hour, not the slope.
    const weeklyReset = iso(3 * DAY_MS);
    const rate = burnRatePerHour(
      [
        snap({
          id: 1,
          minutes: -60,
          percent_left: 90,
          window_seconds: WEEK_S,
          resets_at: weeklyReset,
        }),
        snap({
          id: 2,
          minutes: 0,
          percent_left: 70,
          window_seconds: WEEK_S,
          resets_at: weeklyReset,
        }),
      ],
      NOW,
    );
    expect(rate).toBeCloseTo(0.3125, 4);
  });

  test('returns null when there are no snapshots or the rate is not positive', () => {
    expect(burnRatePerHour([], NOW)).toBeNull();
    const flat = [
      snap({ id: 1, minutes: -60, percent_left: 70 }),
      snap({ id: 2, minutes: 0, percent_left: 70 }),
    ];
    expect(burnRatePerHour(flat, NOW)).toBeNull();
    const recovering = [
      snap({ id: 1, minutes: -60, percent_left: 50 }),
      snap({ id: 2, minutes: 0, percent_left: 70 }),
    ];
    expect(burnRatePerHour(recovering, NOW)).toBeNull();
  });
});

describe('projectExhaustion', () => {
  test('projects when percent_left reaches 0 and flags it when before the reset', () => {
    // 50% left at 20 points per hour lasts 2.5h; reset is 4h away.
    const proj = projectExhaustion(window({ percent_left: 50, resets_at: iso(4 * HOUR) }), 20, NOW);
    expect(proj).not.toBeNull();
    expect(proj?.at.getTime()).toBe(NOW + 2.5 * HOUR);
    expect(proj?.beforeReset).toBe(true);
  });

  test('does not flag exhaustion that lands after the reset', () => {
    const proj = projectExhaustion(window({ percent_left: 50, resets_at: iso(HOUR) }), 20, NOW);
    expect(proj?.beforeReset).toBe(false);
  });

  test('returns null when the rate is unknown or the window is already exhausted', () => {
    expect(projectExhaustion(window(), null, NOW)).toBeNull();
    expect(projectExhaustion(window(), 0, NOW)).toBeNull();
    expect(projectExhaustion(window({ percent_left: 0 }), 20, NOW)).toBeNull();
  });

  test('returns null when fewer than 5 percent remain', () => {
    expect(
      projectExhaustion(window({ percent_left: 3, resets_at: iso(4 * HOUR) }), 20, NOW),
    ).toBeNull();
    expect(
      projectExhaustion(window({ percent_left: 5, resets_at: iso(4 * HOUR) }), 20, NOW),
    ).not.toBeNull();
  });
});

describe('previousCycleEnd', () => {
  test('returns used percent at the end of the previous cycle', () => {
    const used = previousCycleEnd([
      snap({ id: 1, minutes: -300, percent_left: 13, resets_at: iso(-HOUR) }),
      snap({ id: 2, minutes: -200, percent_left: 100, resets_at: iso(HOUR) }),
      snap({ id: 3, minutes: 0, percent_left: 60, resets_at: iso(HOUR) }),
    ]);
    expect(used).toBe(87);
  });

  test('returns null when there is no earlier cycle', () => {
    expect(previousCycleEnd([snap({ id: 1, minutes: 0 })])).toBeNull();
    expect(previousCycleEnd([])).toBeNull();
  });
});

describe('currentCycleUsedSeries', () => {
  test('returns used percent for the current cycle only, oldest first', () => {
    const series = currentCycleUsedSeries(
      [
        snap({ id: 2, minutes: -10, percent_left: 60 }),
        snap({ id: 1, minutes: -20, percent_left: 70, resets_at: iso(-HOUR) }),
        snap({ id: 3, minutes: -30, percent_left: 80 }),
      ],
      NOW,
    );
    expect(series).toEqual([20, 40]);
  });
});

describe('snapshotsForWindowLabel', () => {
  test('keeps only snapshots for the requested window', () => {
    const kept = snapshotsForWindowLabel(
      [
        snap({ id: 1, minutes: 0, window_label: '5h' }),
        snap({ id: 2, minutes: 0, window_label: 'Weekly' }),
      ],
      'Weekly',
    );
    expect(kept.map((s) => s.id)).toEqual([2]);
  });
});

describe('formatDuration', () => {
  test('formats whole days, days with hours, hours, minutes and sub-minute values', () => {
    expect(formatDuration(2 * DAY_MS + 4 * HOUR)).toBe('2d 4h');
    expect(formatDuration(2 * DAY_MS)).toBe('2d');
    expect(formatDuration(2 * HOUR + 14 * MIN)).toBe('2h 14m');
    expect(formatDuration(45 * MIN)).toBe('45m');
    expect(formatDuration(30_000)).toBe('<1m');
    expect(formatDuration(-MIN)).toBe('<1m');
  });
});

describe('formatCountdown', () => {
  test('formats days, hours, minutes and sub-minute remainders', () => {
    expect(formatCountdown(iso(3 * 86_400_000 + 4 * HOUR + 10 * MIN), NOW)).toBe('3d 4h');
    expect(formatCountdown(iso(2 * HOUR + 14 * MIN + 30_000), NOW)).toBe('2h 14m');
    expect(formatCountdown(iso(2 * HOUR), NOW)).toBe('2h');
    expect(formatCountdown(iso(45 * MIN + 30_000), NOW)).toBe('45m');
    expect(formatCountdown(iso(30_000), NOW)).toBe('<1m');
  });

  test('returns null for missing, invalid or past resets_at', () => {
    expect(formatCountdown(undefined, NOW)).toBeNull();
    expect(formatCountdown('', NOW)).toBeNull();
    expect(formatCountdown('nope', NOW)).toBeNull();
    expect(formatCountdown(iso(-MIN), NOW)).toBeNull();
  });
});
