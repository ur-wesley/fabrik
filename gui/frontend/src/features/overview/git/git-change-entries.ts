import type { GitRepoStatus } from '../../../lib/api/git';
import type { GitDiffFile } from './git-hunks';

/** Checkbox state of a changed file: whether it goes into the next commit. */
export type GitSelection = 'all' | 'partial' | 'none';

/**
 * One changed path in the commit list. A file can be staged and still have
 * unstaged edits (partially selected), so both sides are tracked.
 */
export interface GitChangeEntry {
  readonly path: string;
  readonly origPath: string;
  /** Status letter shown in the row (M, A, D, R, U for untracked, ! for conflicts). */
  readonly letter: string;
  readonly staged: boolean;
  readonly unstaged: boolean;
  readonly untracked: boolean;
  readonly conflicted: boolean;
  readonly selection: GitSelection;
}

interface Acc {
  path: string;
  origPath: string;
  indexStatus: string;
  worktreeStatus: string;
  staged: boolean;
  unstaged: boolean;
  untracked: boolean;
  conflicted: boolean;
}

function selectionOf(e: Acc): GitSelection {
  if (e.staged && !e.unstaged && !e.untracked) {
    return 'all';
  }
  return e.staged ? 'partial' : 'none';
}

function letterOf(e: Acc): string {
  if (e.conflicted) {
    return '!';
  }
  if (e.untracked) {
    return 'U';
  }
  return (e.staged ? e.indexStatus : e.worktreeStatus) || e.indexStatus || e.worktreeStatus || 'M';
}

/** Merges the staged / unstaged / untracked / conflicted lists into one sorted list. */
export function buildChangeEntries(status: GitRepoStatus | null): GitChangeEntry[] {
  if (status === null) {
    return [];
  }
  const byPath = new Map<string, Acc>();
  const get = (path: string, origPath: string | undefined): Acc => {
    let e = byPath.get(path);
    if (e === undefined) {
      e = {
        path,
        origPath: origPath ?? '',
        indexStatus: '',
        worktreeStatus: '',
        staged: false,
        unstaged: false,
        untracked: false,
        conflicted: false,
      };
      byPath.set(path, e);
    }
    if (e.origPath === '' && origPath !== undefined && origPath !== '') {
      e.origPath = origPath;
    }
    return e;
  };
  for (const f of status.staged) {
    const e = get(f.path, f.orig_path);
    e.staged = true;
    e.indexStatus = f.index_status;
  }
  for (const f of status.unstaged) {
    const e = get(f.path, f.orig_path);
    e.unstaged = true;
    e.worktreeStatus = f.worktree_status;
  }
  for (const f of status.untracked) {
    get(f.path, f.orig_path).untracked = true;
  }
  for (const f of status.conflicted) {
    get(f.path, f.orig_path).conflicted = true;
  }
  return [...byPath.values()]
    .toSorted((a, b) => a.path.localeCompare(b.path))
    .map((e) => ({
      path: e.path,
      origPath: e.origPath,
      letter: letterOf(e),
      staged: e.staged,
      unstaged: e.unstaged,
      untracked: e.untracked,
      conflicted: e.conflicted,
      selection: selectionOf(e),
    }));
}

/** Header checkbox state for the whole list. */
export function overallSelection(entries: readonly GitChangeEntry[]): GitSelection {
  if (entries.length === 0) {
    return 'none';
  }
  if (entries.every((e) => e.selection === 'all')) {
    return 'all';
  }
  return entries.some((e) => e.selection !== 'none') ? 'partial' : 'none';
}

/**
 * Identity of the staged change set. It changes whenever a file or hunk is
 * selected or deselected, which is when an AI message draft goes stale.
 */
export function stagedSignature(stagedDiff: readonly GitDiffFile[]): string {
  return stagedDiff
    .map(
      (f) =>
        `${f.path}:${f.hunks.map((h) => `${h.header}#${h.additions}/${h.deletions}`).join(',')}`,
    )
    .join('|');
}
