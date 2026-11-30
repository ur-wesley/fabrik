import { describe, expect, it } from 'bun:test';
import type { GitRepoStatus, GitRepoStatusFile } from '../../../lib/api/git';
import { buildChangeEntries, overallSelection, stagedSignature } from './git-change-entries';
import { parseUnifiedDiff } from './git-hunks';

function file(path: string, over: Partial<GitRepoStatusFile> = {}): GitRepoStatusFile {
  return {
    path,
    index_status: '',
    worktree_status: '',
    staged: false,
    unstaged: false,
    untracked: false,
    conflicted: false,
    ...over,
  };
}

function status(over: Partial<GitRepoStatus>): GitRepoStatus {
  return {
    is_git: true,
    branch: 'main',
    detached: false,
    head_sha: '',
    upstream: '',
    ahead: 0,
    behind: 0,
    staged: [],
    unstaged: [],
    untracked: [],
    conflicted: [],
    clean: false,
    ...over,
  };
}

describe('buildChangeEntries', () => {
  it('merges groups into one sorted list with selection state', () => {
    const entries = buildChangeEntries(
      status({
        staged: [
          file('b.ts', { index_status: 'M' }),
          file('c.ts', { index_status: 'A' }),
          file('new.ts', { index_status: 'R', orig_path: 'old.ts' }),
        ],
        unstaged: [file('a.ts', { worktree_status: 'M' }), file('c.ts', { worktree_status: 'M' })],
        untracked: [file('z.md')],
        conflicted: [file('m.go')],
      }),
    );
    expect(entries.map((e) => [e.path, e.letter, e.selection])).toEqual([
      ['a.ts', 'M', 'none'],
      ['b.ts', 'M', 'all'],
      ['c.ts', 'A', 'partial'],
      ['m.go', '!', 'none'],
      ['new.ts', 'R', 'all'],
      ['z.md', 'U', 'none'],
    ]);
    expect(entries.find((e) => e.path === 'new.ts')?.origPath).toBe('old.ts');
  });

  it('returns nothing without status', () => {
    expect(buildChangeEntries(null)).toEqual([]);
  });
});

describe('overallSelection', () => {
  it('reports none / partial / all', () => {
    const none = buildChangeEntries(status({ unstaged: [file('a', { worktree_status: 'M' })] }));
    const all = buildChangeEntries(status({ staged: [file('a', { index_status: 'M' })] }));
    expect(overallSelection([])).toBe('none');
    expect(overallSelection(none)).toBe('none');
    expect(overallSelection(all)).toBe('all');
    expect(overallSelection([...none, ...all.map((e) => ({ ...e, path: 'b' }))])).toBe('partial');
  });
});

describe('stagedSignature', () => {
  it('changes when the staged hunks change', () => {
    const one = parseUnifiedDiff(
      ['diff --git a/a b/a', '--- a/a', '+++ b/a', '@@ -1 +1 @@', '-x', '+y', ''].join('\n'),
    );
    const two = parseUnifiedDiff(
      ['diff --git a/a b/a', '--- a/a', '+++ b/a', '@@ -1 +1,2 @@', '-x', '+y', '+z', ''].join(
        '\n',
      ),
    );
    expect(stagedSignature([])).toBe('');
    expect(stagedSignature(one)).not.toBe(stagedSignature(two));
    expect(stagedSignature(one)).toBe(
      stagedSignature(
        parseUnifiedDiff(
          ['diff --git a/a b/a', '--- a/a', '+++ b/a', '@@ -1 +1 @@', '-x', '+y', ''].join('\n'),
        ),
      ),
    );
  });
});
