import { describe, expect, test } from 'bun:test';
import { computeQuotaAlert, type ProviderQuotaLeftSummary } from './provider-usage-math';

function summary(overrides: Partial<ProviderQuotaLeftSummary>): ProviderQuotaLeftSummary {
  return {
    id: 'anthropic',
    name: 'Anthropic',
    supported: true,
    percentLeft: 80,
    level: 'ok',
    windowLabel: '5h',
    note: null,
    authExpired: false,
    stale: false,
    ...overrides,
  };
}

describe('computeQuotaAlert', () => {
  test('is ok with no summaries', () => {
    expect(computeQuotaAlert([])).toEqual({ ratio: null, level: 'ok', reason: null });
  });

  test('reports the worst level and names the provider window behind it', () => {
    const alert = computeQuotaAlert([
      summary({ id: 'a', name: 'A', level: 'warn', percentLeft: 25, windowLabel: 'Weekly' }),
      summary({ id: 'b', name: 'B', level: 'over', percentLeft: 4, windowLabel: '5h' }),
      summary({ id: 'c', name: 'C', level: 'warn', percentLeft: 30 }),
    ]);
    expect(alert.level).toBe('over');
    expect(alert.reason).toBe('B: 5h');
    expect(alert.ratio).toBeCloseTo(0.96, 5);
  });

  test('a warning outranks ok and ignores summaries without a percentage', () => {
    const alert = computeQuotaAlert([
      summary({ level: 'ok', percentLeft: 60 }),
      summary({ id: 'x', name: 'X', level: 'warn', percentLeft: null, windowLabel: null }),
    ]);
    expect(alert.level).toBe('warn');
    expect(alert.reason).toBe('X');
    expect(alert.ratio).toBeCloseTo(0.4, 5);
  });
});
