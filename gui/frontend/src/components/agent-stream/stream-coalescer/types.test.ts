import { describe, expect, test } from 'bun:test';
import { isErrorStatus, isRunningStatus, normalizeStatus } from './types';

describe('normalizeStatus', () => {
  test.each([
    ['start', 'running'],
    ['running', 'running'],
    ['in_progress', 'running'],
    ['progress', 'running'],
    ['finish', 'completed'],
    ['done', 'completed'],
    ['completed', 'completed'],
    ['compacted', 'completed'],
    ['error', 'failed'],
    ['failed', 'failed'],
    ['failure', 'failed'],
    ['cancelled', 'cancelled'],
    ['canceled', 'cancelled'],
    ['pending', 'pending'],
    ['updated', 'info'],
    ['info', 'info'],
    ['unknown', 'info'],
  ] as const)('status %s maps to %s', (status, expected) => {
    expect(normalizeStatus('activity', status)).toBe(expected);
  });

  test('status is trimmed and case-insensitive', () => {
    expect(normalizeStatus('', '  RUNNING ')).toBe('running');
    expect(normalizeStatus('', 'Done')).toBe('completed');
  });

  test('kind error is always failed, whatever the status', () => {
    expect(normalizeStatus('error', '')).toBe('failed');
    expect(normalizeStatus('error', 'done')).toBe('failed');
    expect(normalizeStatus('error', 'running')).toBe('failed');
  });

  test('empty status falls back on kind: tool_start, tool_end, else info', () => {
    expect(normalizeStatus('tool_start', '')).toBe('running');
    expect(normalizeStatus('tool_end', '')).toBe('completed');
    expect(normalizeStatus('activity', '')).toBe('info');
    expect(normalizeStatus(undefined, undefined)).toBe('info');
  });

  test('unrecognized non-empty status is info', () => {
    expect(normalizeStatus('tool_start', 'weird')).toBe('info');
    expect(normalizeStatus('', 'failure-ish')).toBe('info');
  });
});

describe('isRunningStatus (unchanged for legacy values)', () => {
  test.each([
    ['running', true],
    ['start', true],
    ['pending', true],
    ['in_progress', true],
    ['progress', true],
    [' Running ', true],
    ['finish', false],
    ['done', false],
    ['completed', false],
    ['error', false],
    ['cancelled', false],
    ['updated', false],
    ['', false],
    [undefined, false],
  ] as const)('isRunningStatus(%p) is %p', (status, expected) => {
    expect(isRunningStatus(status)).toBe(expected);
  });
});

describe('isErrorStatus (unchanged for legacy values)', () => {
  test('stepKind error is always an error', () => {
    expect(isErrorStatus(undefined, 'error')).toBe(true);
    expect(isErrorStatus('done', 'error')).toBe(true);
  });

  test.each([
    ['error', true],
    ['failed', true],
    ['failure', true],
    [' FAILED ', true],
    ['running', false],
    ['done', false],
    ['cancelled', false],
    ['', false],
    [undefined, false],
  ] as const)('isErrorStatus(%p, "tool") is %p', (status, expected) => {
    expect(isErrorStatus(status, 'tool')).toBe(expected);
  });
});
