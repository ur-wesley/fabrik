import { describe, expect, test } from 'bun:test';
import { extractErrorSummary, formatAppError, isBenignGlobalError } from './app-error';

describe('app-error', () => {
  test('formatAppError prefers stack on Error', () => {
    const err = new Error('boom');
    expect(formatAppError(err)).toContain('boom');
  });

  test('extractErrorSummary extracts concise message across error shapes', () => {
    expect(extractErrorSummary(new Error('boom'))).toBe('boom');
    expect(extractErrorSummary('first line\nsecond line')).toBe('first line');
    expect(extractErrorSummary({ message: 'rpc failed' })).toBe('rpc failed');
    expect(extractErrorSummary('')).toBe('Unexpected error');
  });

  test('isBenignGlobalError ignores ResizeObserver loop noise', () => {
    expect(isBenignGlobalError('ResizeObserver loop limit exceeded')).toBe(true);
    expect(
      isBenignGlobalError('ResizeObserver loop completed with undelivered notifications'),
    ).toBe(true);
    expect(isBenignGlobalError('TypeError: x is not a function')).toBe(false);
  });
});
