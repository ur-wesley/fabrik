import { describe, expect, it } from 'bun:test';
import { formatSentAgo } from './stream-console-helpers';

const NOW = Date.parse('2026-12-03T12:00:00Z');
const at = (msBefore: number): string => new Date(NOW - msBefore).toISOString();

describe('formatSentAgo', () => {
  it('shows just now under a minute', () => {
    expect(formatSentAgo(at(20_000), NOW)).toBe('just now');
  });

  it('shows minutes, hours and days with ago', () => {
    expect(formatSentAgo(at(5 * 60_000), NOW)).toBe('5m ago');
    expect(formatSentAgo(at(2 * 3_600_000 + 10_000), NOW)).toBe('2h ago');
    expect(formatSentAgo(at(3 * 86_400_000), NOW)).toBe('3d ago');
  });

  it('falls back to a date after a week', () => {
    const label = formatSentAgo(at(10 * 86_400_000), NOW);
    expect(label).not.toContain('ago');
    expect(label.length).toBeGreaterThan(0);
  });

  it('returns a placeholder for missing or invalid timestamps', () => {
    expect(formatSentAgo(undefined, NOW)).toBe('--');
    expect(formatSentAgo('', NOW)).toBe('--');
    expect(formatSentAgo('not a date', NOW)).toBe('--');
  });

  it('never shows a negative age for clock skew', () => {
    expect(formatSentAgo(new Date(NOW + 60_000).toISOString(), NOW)).toBe('just now');
  });
});
