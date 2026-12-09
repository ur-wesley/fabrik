import { describe, expect, test } from 'bun:test';
import { formatElapsedFromStart, formatTokenCount, shortModelLabel } from './format-metrics';

describe('format-metrics', () => {
  test('shortModelLabel strips provider prefix', () => {
    expect(shortModelLabel('anthropic/claude-sonnet-4-5')).toBe('claude-sonnet-4-5');
    expect(shortModelLabel('  ')).toBe('default');
    expect(shortModelLabel('mock-default')).toBe('mock-default');
  });

  test('formatTokenCount compacts thousands', () => {
    expect(formatTokenCount(0)).toBe('0');
    expect(formatTokenCount(999)).toBe('999');
    expect(formatTokenCount(1500)).toBe('1.5k');
    expect(formatTokenCount(2000)).toBe('2k');
    expect(formatTokenCount(150_000)).toBe('150k');
  });

  test('formatElapsedFromStart renders s and m/ss', () => {
    expect(formatElapsedFromStart(null)).toBe('');
    expect(formatElapsedFromStart('not-a-date')).toBe('');
    const now = Date.parse('2026-12-09T12:01:05Z');
    expect(formatElapsedFromStart('2026-12-09T12:00:30Z', now)).toBe('35s');
    expect(formatElapsedFromStart('2026-12-09T11:59:00Z', now)).toBe('2m 05s');
  });
});
