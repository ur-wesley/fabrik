import { describe, expect, test } from 'bun:test';
import {
  appendPathSeparator,
  formatDisplayPath,
  normalizeRepoPath,
  parentOf,
  repoPathKey,
  shortName,
  tabLabel,
  toRecentRepo,
} from './repo';

describe('repo path normalization', () => {
  test('normalizes Windows drive paths, slashes, casing, quotes, and dot segments', () => {
    expect(normalizeRepoPath('  "c:/arbeit/"  ')).toBe('C:\\arbeit');
    expect(normalizeRepoPath('c:\\arbeit\\fabrik\\..\\calplan\\')).toBe('C:\\arbeit\\calplan');
    expect(normalizeRepoPath('c:/')).toBe('C:\\');
    expect(normalizeRepoPath('c:')).toBe('C:\\');
    expect(normalizeRepoPath('C:\\\\Arbeit//fabrik///')).toBe('C:\\Arbeit\\fabrik');
  });

  test('normalizes Windows UNC paths cross-platform', () => {
    expect(normalizeRepoPath('//wsl$/Ubuntu/home/alice/repo/')).toBe(
      '\\\\wsl$\\Ubuntu\\home\\alice\\repo',
    );
    expect(normalizeRepoPath('\\\\server\\share\\proj\\')).toBe('\\\\server\\share\\proj');
  });

  test('normalizes POSIX and tilde paths', () => {
    expect(normalizeRepoPath(' /Users/alice/dev/fabrik/ ')).toBe('/Users/alice/dev/fabrik');
    expect(normalizeRepoPath('/Users/alice/../bob/./proj//')).toBe('/Users/bob/proj');
    expect(normalizeRepoPath('/')).toBe('/');
    expect(normalizeRepoPath('~/dev/fabrik/')).toBe('~/dev/fabrik');
    expect(normalizeRepoPath('~\\dev\\fabrik\\')).toBe('~\\dev\\fabrik');
    expect(normalizeRepoPath('~')).toBe('~');
  });

  test('builds cross-platform equality keys', () => {
    expect(repoPathKey('c:/arbeit/fabrik/')).toBe(repoPathKey('C:\\Arbeit\\fabrik'));
    expect(repoPathKey('/Users/Alice/Repo/')).toBe('/Users/Alice/Repo');
    expect(repoPathKey('/Users/Alice/Repo/')).not.toBe('/Users/alice/Repo');
  });

  test('extracts shortName, parentOf, toRecentRepo, and tabLabel cleanly after trailing slash', () => {
    expect(shortName('c:/arbeit/')).toBe('arbeit');
    expect(parentOf('c:/arbeit/')).toBe('C:\\');
    expect(toRecentRepo('c:/arbeit/')).toEqual({
      name: 'arbeit',
      parent: 'C:\\',
      path: 'C:\\arbeit',
    });

    expect(shortName('C:\\')).toBe('C:\\');
    expect(parentOf('C:\\')).toBe('');
    expect(shortName('/arbeit/')).toBe('arbeit');
    expect(parentOf('/arbeit/')).toBe('/');
    expect(shortName('/')).toBe('/');
    expect(parentOf('/')).toBe('');

    expect(tabLabel(['C:\\work\\a\\app', 'C:\\work\\b\\app'], 'c:/work/a/app/')).toBe(
      'app — C:/work/a',
    );
    expect(tabLabel(['C:\\work\\a\\app', 'C:\\work\\b\\app'], 'c:/work/a/app/', 'native')).toBe(
      'app — C:\\work\\a',
    );
  });

  test('formats display paths cleanly in Unix style by default with native opt-out', () => {
    expect(formatDisplayPath('  "c:\\Arbeit\\fabrik\\..\\calplan\\"  ')).toBe('C:/Arbeit/calplan');
    expect(formatDisplayPath('C:\\')).toBe('C:/');
    expect(formatDisplayPath('\\\\server\\share\\proj\\')).toBe('//server/share/proj');
    expect(formatDisplayPath('~\\dev\\fabrik\\')).toBe('~/dev/fabrik');
    expect(formatDisplayPath('/Users/alice/dev/fabrik/')).toBe('/Users/alice/dev/fabrik');
    expect(formatDisplayPath('c:/Arbeit/fabrik', 'native')).toBe('C:\\Arbeit\\fabrik');
    expect(formatDisplayPath('')).toBe('');
  });

  test('appends the platform-appropriate separator', () => {
    expect(appendPathSeparator('c:/arbeit')).toBe('C:\\arbeit\\');
    expect(appendPathSeparator('c:/')).toBe('C:\\');
    expect(appendPathSeparator('/Users/alice/dev')).toBe('/Users/alice/dev/');
    expect(appendPathSeparator('/')).toBe('/');
    expect(appendPathSeparator('~')).toBe('~/');
  });
});
