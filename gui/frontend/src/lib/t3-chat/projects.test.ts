import { describe, expect, test } from 'bun:test';
import {
  ensureT3ProjectForUserOpen,
  mergeProjectPaths,
  parseT3ShellChanged,
  shellTouchesThread,
  shouldEnsureT3Project,
  t3ProjectPaths,
} from './projects';

describe('parseT3ShellChanged', () => {
  test('parses direct and Wails { data } envelopes', () => {
    const payload = {
      projects: [{ id: 'p1', title: 'One', path: 'C:\\One' }],
      threadIds: ['t1', 't2'],
    };
    expect(parseT3ShellChanged(payload)).toEqual({
      projects: [{ id: 'p1', title: 'One', path: 'C:\\One' }],
      threadIds: ['t1', 't2'],
    });
    expect(parseT3ShellChanged({ data: payload })?.projects).toHaveLength(1);
    expect(parseT3ShellChanged({ data: JSON.stringify(payload) })?.threadIds).toEqual(['t1', 't2']);
  });

  test('drops malformed entries and rejects missing arrays', () => {
    expect(parseT3ShellChanged(null)).toBeNull();
    expect(parseT3ShellChanged({ projects: [], threadIds: 'x' })).toBeNull();
    const parsed = parseT3ShellChanged({
      projects: [
        { id: 'p1', title: 'One' },
        { id: 'p2', title: 'Two', path: '  ' },
      ],
      threadIds: ['t1', 5, ' '],
    });
    expect(parsed).toEqual({ projects: [], threadIds: ['t1'] });
  });
});

describe('shellTouchesThread', () => {
  test('only matches when the selected thread is in threadIds', () => {
    const event = { projects: [], threadIds: ['t1', 't3'] };
    expect(shellTouchesThread(event, 't1')).toBe(true);
    expect(shellTouchesThread(event, 't2')).toBe(false);
    expect(shellTouchesThread(event, null)).toBe(false);
    expect(shellTouchesThread(null, 't1')).toBe(false);
  });
});

describe('project merging', () => {
  test('dedupes by repoPathKey and keeps existing entries first', () => {
    const merged = mergeProjectPaths(
      ['C:\\Repo\\Alpha', '/home/dev/beta'],
      ['c:/repo/alpha', 'C:\\Repo\\Gamma', '/home/dev/beta', '/home/dev/delta'],
    );
    expect(merged).toEqual([
      'C:\\Repo\\Alpha',
      '/home/dev/beta',
      'C:\\Repo\\Gamma',
      '/home/dev/delta',
    ]);
  });

  test('t3ProjectPaths drops empty and duplicate paths', () => {
    expect(
      t3ProjectPaths([{ path: 'C:\\One' }, { path: 'c:/one' }, { path: '   ' }, { path: '/two' }]),
    ).toEqual(['C:\\One', '/two']);
  });
});

describe('EnsureT3Project rules', () => {
  test('only a user open on the local desktop creates T3 projects', () => {
    expect(
      shouldEnsureT3Project({ localDesktop: true, reason: 'user-open', path: 'C:\\Repo' }),
    ).toBe(true);
    expect(
      shouldEnsureT3Project({ localDesktop: false, reason: 'user-open', path: 'C:\\Repo' }),
    ).toBe(false);
    expect(
      shouldEnsureT3Project({ localDesktop: true, reason: 'startup-restore', path: 'C:\\Repo' }),
    ).toBe(false);
    expect(
      shouldEnsureT3Project({ localDesktop: true, reason: 'host-selection', path: 'C:\\Repo' }),
    ).toBe(false);
    expect(shouldEnsureT3Project({ localDesktop: true, reason: 'remote', path: 'C:\\Repo' })).toBe(
      false,
    );
    expect(shouldEnsureT3Project({ localDesktop: true, reason: 'user-open', path: '  ' })).toBe(
      false,
    );
  });

  test('calls EnsureT3Project for allowed opens and swallows failures', async () => {
    const calls: string[] = [];
    const ok = await ensureT3ProjectForUserOpen('C:\\Repo', 'user-open', {
      localDesktop: true,
      ensure: async (path) => {
        calls.push(path);
      },
    });
    expect(ok).toBe(true);
    expect(calls).toEqual(['C:\\Repo']);

    const skipped = await ensureT3ProjectForUserOpen('C:\\Repo', 'startup-restore', {
      localDesktop: true,
      ensure: async (path) => {
        calls.push(path);
      },
    });
    expect(skipped).toBe(false);
    expect(calls).toEqual(['C:\\Repo']);

    const failed = await ensureT3ProjectForUserOpen('C:\\Repo', 'user-open', {
      localDesktop: true,
      ensure: async () => {
        throw new Error('T3 not running');
      },
    });
    expect(failed).toBe(false);
  });
});
