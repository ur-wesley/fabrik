import { describe, expect, test } from 'bun:test';
import { normalizeQuotaGuardPercent, quotaGuardOptions } from './provider-config-helpers';

describe('normalizeQuotaGuardPercent', () => {
  test('treats missing and non-finite values as Off', () => {
    expect(normalizeQuotaGuardPercent(undefined)).toBe(0);
    expect(normalizeQuotaGuardPercent(Number.NaN)).toBe(0);
    expect(normalizeQuotaGuardPercent(Number.POSITIVE_INFINITY)).toBe(0);
  });

  test('clamps to 0..50 and rounds', () => {
    expect(normalizeQuotaGuardPercent(-5)).toBe(0);
    expect(normalizeQuotaGuardPercent(80)).toBe(50);
    expect(normalizeQuotaGuardPercent(12.4)).toBe(12);
    expect(normalizeQuotaGuardPercent(20)).toBe(20);
  });
});

describe('quotaGuardOptions', () => {
  test('offers the preset thresholds with Off first', () => {
    const options = quotaGuardOptions(0);
    expect(options.map((o) => o.label)).toEqual([
      'Off',
      '5%',
      '10%',
      '15%',
      '20%',
      '25%',
      '30%',
      '40%',
      '50%',
    ]);
    expect(options.map((o) => o.value)).toEqual([
      '0',
      '5',
      '10',
      '15',
      '20',
      '25',
      '30',
      '40',
      '50',
    ]);
  });

  test('keeps a non-preset stored value as its own sorted option', () => {
    const options = quotaGuardOptions(12);
    expect(options.map((o) => o.value)).toEqual([
      '0',
      '5',
      '10',
      '12',
      '15',
      '20',
      '25',
      '30',
      '40',
      '50',
    ]);
    expect(options.find((o) => o.value === '12')?.label).toBe('12%');
  });
});
