import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { createEffect, createSignal, on, onCleanup, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../../lib/api';
import type {
  GitBranchList,
  GitCommitInfo,
  GitRemote,
  GitRepoStatus,
  GitStashEntry,
} from '../../../lib/api/git';
import {
  createGitLoadMachine,
  type GitLoadContext,
  type GitRepoState,
} from './git-workbench-machine';
import { buildHunkPatch, type GitDiffFile, type GitDiffHunk } from './git-hunks';

export type { GitRepoState };

/** A pending destructive action waiting for the user in the confirm dialog. */
export interface GitConfirmRequest {
  readonly title: string;
  readonly description: string;
  readonly confirmLabel: string;
  /** Optional opt-in shown as a checkbox (e.g. force delete). */
  readonly option?: { readonly label: string; readonly hint?: string };
  readonly run: (optionChecked: boolean) => Promise<void>;
}

export interface GitWorkbench {
  readonly repo: Accessor<string>;
  readonly state: Accessor<GitRepoState>;
  readonly status: Accessor<GitRepoStatus | null>;
  readonly branches: Accessor<GitBranchList | null>;
  readonly remotes: Accessor<readonly GitRemote[]>;
  readonly stashes: Accessor<readonly GitStashEntry[]>;
  readonly unstagedDiff: Accessor<readonly GitDiffFile[]>;
  readonly stagedDiff: Accessor<readonly GitDiffFile[]>;
  readonly diffTruncated: Accessor<boolean>;
  readonly commits: Accessor<readonly GitCommitInfo[]>;
  readonly hasMoreCommits: Accessor<boolean>;
  readonly loadingLog: Accessor<boolean>;
  /** Label of the running operation, or null when idle. */
  readonly busy: Accessor<string | null>;
  readonly confirm: Accessor<GitConfirmRequest | null>;
  readonly setConfirm: (req: GitConfirmRequest | null) => void;

  readonly refresh: () => Promise<void>;
  readonly loadMoreCommits: () => Promise<void>;

  readonly stageFile: (path: string) => Promise<void>;
  readonly unstageFile: (path: string) => Promise<void>;
  readonly stageAll: () => Promise<void>;
  readonly unstageAll: () => Promise<void>;
  readonly discardEntry: (entry: {
    readonly path: string;
    readonly origPath: string;
    readonly staged: boolean;
    readonly unstaged: boolean;
    readonly untracked: boolean;
  }) => void;
  readonly discardAll: () => void;
  readonly stageHunk: (file: GitDiffFile, hunk: GitDiffHunk) => Promise<void>;
  readonly unstageHunk: (file: GitDiffFile, hunk: GitDiffHunk) => Promise<void>;
  readonly discardHunk: (file: GitDiffFile, hunk: GitDiffHunk) => void;

  readonly commit: (message: string, amend: boolean) => Promise<boolean>;
  readonly lastCommitMessage: () => Promise<string>;

  readonly switchBranch: (name: string) => Promise<void>;
  readonly createBranch: (name: string, startPoint: string, checkout: boolean) => Promise<boolean>;
  readonly deleteBranch: (name: string) => void;

  readonly fetch: () => Promise<void>;
  readonly pull: () => Promise<void>;
  readonly push: () => Promise<void>;
  readonly forcePush: () => void;

  readonly stashPush: (message: string, includeUntracked: boolean) => Promise<boolean>;
  readonly stashApply: (index: number) => Promise<void>;
  readonly stashPop: (index: number) => Promise<void>;
  readonly stashDrop: (entry: GitStashEntry) => void;
}

export interface GitWorkbenchOptions {
  readonly repo: Accessor<string>;
  /** When it turns true the workbench reloads (page became visible). */
  readonly active?: Accessor<boolean>;
}

export function createGitWorkbench(opts: GitWorkbenchOptions): GitWorkbench {
  let loadedLogKey = '';
  const loadMachine = createGitLoadMachine(
    () => loadedLogKey,
    (key) => {
      loadedLogKey = key;
    },
  );
  const git = (): GitLoadContext => loadMachine.context();
  const state = (): GitRepoState => git().state;
  const status = (): GitRepoStatus | null => git().status;
  const branches = (): GitBranchList | null => git().branches;
  const remotes = (): readonly GitRemote[] => git().remotes;
  const stashes = (): readonly GitStashEntry[] => git().stashes;
  const unstagedDiff = (): readonly GitDiffFile[] => git().unstagedDiff;
  const stagedDiff = (): readonly GitDiffFile[] => git().stagedDiff;
  const diffTruncated = (): boolean => git().diffTruncated;
  const commits = (): readonly GitCommitInfo[] => git().commits;
  const hasMoreCommits = (): boolean => git().hasMoreCommits;
  const loadingLog = (): boolean => git().loadingLog;
  const [busy, setBusy] = createSignal<string | null>(null);
  const [confirm, setConfirm] = createSignal<GitConfirmRequest | null>(null);

  const refresh = async (): Promise<void> => {
    loadMachine.send({ type: 'REFRESH', repo: opts.repo().trim() });
    await loadMachine.tryWaitFor((s) => s.status !== 'loading');
  };

  const loadMoreCommits = async (): Promise<void> => {
    loadMachine.send({ type: 'LOAD_MORE', repo: opts.repo().trim() });
    await loadMachine.tryWaitFor((s) => !s.context.loadingLog);
  };

  /**
   * Runs one git operation: marks the workbench busy, shows git's error text
   * as-is on failure, and reloads state afterwards. Returns true on success.
   */
  const run = async (
    label: string,
    call: (repo: string) => ResultAsync<unknown, Error>,
    success?: string,
  ): Promise<boolean> => {
    const repo = opts.repo().trim();
    if (repo === '' || busy() !== null) {
      return false;
    }
    setBusy(label);
    const res = await call(repo);
    setBusy(null);
    if (res.isErr()) {
      toast.error(res.error.message);
    } else if (success !== undefined) {
      toast.success(success);
    }
    await refresh();
    return res.isOk();
  };

  const ask = (req: GitConfirmRequest): void => {
    setConfirm(req);
  };

  createEffect(
    on(opts.repo, () => {
      loadMachine.send({ type: 'RESET', repo: opts.repo().trim() });
      // A hidden workbench only resets; the active effect below reloads it once it is visible.
      if (opts.active !== undefined && !opts.active()) {
        return;
      }
      void refresh();
    }),
  );

  if (opts.active !== undefined) {
    const active = opts.active;
    createEffect(
      on(active, (isActive, wasActive) => {
        if (isActive && wasActive === false) {
          void refresh();
        }
      }),
    );
  }

  const onFocus = (): void => {
    if (opts.active === undefined || opts.active()) {
      void refresh();
    }
  };
  window.addEventListener('focus', onFocus);
  onCleanup(() => {
    window.removeEventListener('focus', onFocus);
  });

  return {
    repo: () => opts.repo().trim(),
    state,
    status,
    branches,
    remotes,
    stashes,
    unstagedDiff,
    stagedDiff,
    diffTruncated,
    commits,
    hasMoreCommits,
    loadingLog,
    busy,
    confirm,
    setConfirm,
    refresh,
    loadMoreCommits,

    stageFile: async (path) => {
      await run('Staging', (r) => api.gitStageFile(r, path));
    },
    unstageFile: async (path) => {
      await run('Unstaging', (r) => api.gitUnstageFile(r, path));
    },
    stageAll: async () => {
      await run('Staging all', (r) => api.gitStageFile(r, '.'));
    },
    unstageAll: async () => {
      await run('Unstaging all', (r) => api.gitUnstageFile(r, '.'));
    },
    discardEntry: (entry) => {
      const scope = entry.staged ? 'All staged and working-tree changes' : 'All local changes';
      ask({
        title: 'Discard changes?',
        description: `${scope} to ${entry.path} will be lost. The file returns to HEAD. This cannot be undone.`,
        confirmLabel: 'Discard',
        run: async () => {
          await run(
            'Discarding',
            (r) => api.gitDiscardEntry(r, entry.path, entry.origPath),
            `Discarded ${entry.path}`,
          );
        },
      });
    },
    discardAll: () => {
      const untrackedCount = status()?.untracked.length ?? 0;
      ask({
        title: 'Discard all changes?',
        description:
          'All staged and working-tree changes will be lost and files return to HEAD. This cannot be undone.',
        confirmLabel: 'Discard all',
        ...(untrackedCount > 0
          ? {
              option: {
                label: 'Also delete untracked files',
                hint: 'Removes new files that are not tracked by git.',
              },
            }
          : {}),
        run: async (includeUntracked) => {
          await run(
            'Discarding all',
            (r) => api.gitDiscardAll(r, includeUntracked),
            'Discarded all changes',
          );
        },
      });
    },
    stageHunk: async (file, hunk) => {
      await run('Staging hunk', (r) =>
        api.gitApplyPatch(r, buildHunkPatch(file, hunk), true, false),
      );
    },
    unstageHunk: async (file, hunk) => {
      await run('Unstaging hunk', (r) =>
        api.gitApplyPatch(r, buildHunkPatch(file, hunk), true, true),
      );
    },
    discardHunk: (file, hunk) => {
      ask({
        title: 'Discard this hunk?',
        description: `The selected change in ${file.path} will be removed from the working tree. This cannot be undone.`,
        confirmLabel: 'Discard hunk',
        run: async () => {
          await run('Discarding hunk', (r) =>
            api.gitApplyPatch(r, buildHunkPatch(file, hunk), false, true),
          );
        },
      });
    },

    commit: (message, amend) =>
      run(
        amend ? 'Amending' : 'Committing',
        (r) => api.gitCommit(r, message, amend),
        amend ? 'Amended last commit' : 'Committed',
      ),
    lastCommitMessage: async () => {
      const repo = opts.repo().trim();
      if (repo === '') {
        return '';
      }
      const res = await api.gitLastCommitMessage(repo);
      return res.isOk() ? res.value : '';
    },

    switchBranch: async (name) => {
      await run('Switching branch', (r) => api.gitSwitchBranch(r, name), `Switched to ${name}`);
    },
    createBranch: (name, startPoint, checkout) =>
      run(
        'Creating branch',
        (r) => api.gitCreateBranch(r, name, startPoint, checkout),
        `Created ${name}`,
      ),
    deleteBranch: (name) => {
      ask({
        title: `Delete branch ${name}?`,
        description:
          'The local branch is removed. Git refuses if it has commits that are not merged, unless you force it.',
        confirmLabel: 'Delete branch',
        option: {
          label: 'Force delete',
          hint: 'Also delete when the branch has unmerged commits (they become unreachable).',
        },
        run: async (force) => {
          await run(
            'Deleting branch',
            (r) => api.gitDeleteBranch(r, name, force),
            `Deleted ${name}`,
          );
        },
      });
    },

    fetch: async () => {
      await run('Fetching', (r) => api.gitFetch(r, ''), 'Fetched');
    },
    pull: async () => {
      await run('Pulling', (r) => api.gitPull(r), 'Pulled');
    },
    push: async () => {
      await run('Pushing', (r) => api.gitPush(r, false), 'Pushed');
    },
    forcePush: () => {
      const branch = status()?.branch ?? '';
      ask({
        title: 'Force push?',
        description: `Overwrites the remote ${branch === '' ? 'branch' : branch} with your local history (--force-with-lease: refused if the remote has commits you have not fetched).`,
        confirmLabel: 'Force push',
        run: async () => {
          await run('Force pushing', (r) => api.gitPush(r, true), 'Force pushed');
        },
      });
    },

    stashPush: (message, includeUntracked) =>
      run('Stashing', (r) => api.gitStashPush(r, message, includeUntracked), 'Changes stashed'),
    stashApply: async (index) => {
      await run('Applying stash', (r) => api.gitStashApply(r, index), 'Stash applied');
    },
    stashPop: async (index) => {
      await run('Popping stash', (r) => api.gitStashPop(r, index), 'Stash popped');
    },
    stashDrop: (entry) => {
      ask({
        title: `Drop ${entry.ref}?`,
        description: `"${entry.message}" is deleted from the stash list. This cannot be undone.`,
        confirmLabel: 'Drop stash',
        run: async () => {
          await run('Dropping stash', (r) => api.gitStashDrop(r, entry.index), 'Stash dropped');
        },
      });
    },
  };
}
