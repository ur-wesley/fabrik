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
import { buildHunkPatch, parseUnifiedDiff, type GitDiffFile, type GitDiffHunk } from './git-hunks';

const LOG_PAGE = 50;

/** A pending destructive action waiting for the user in the confirm dialog. */
export interface GitConfirmRequest {
  readonly title: string;
  readonly description: string;
  readonly confirmLabel: string;
  /** Optional opt-in shown as a checkbox (e.g. force delete). */
  readonly option?: { readonly label: string; readonly hint?: string };
  readonly run: (optionChecked: boolean) => Promise<void>;
}

export type GitRepoState = 'loading' | 'ready' | 'not-git' | 'no-repo';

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
  readonly discardFile: (path: string) => void;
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
  const [state, setState] = createSignal<GitRepoState>('loading');
  const [status, setStatus] = createSignal<GitRepoStatus | null>(null);
  const [branches, setBranches] = createSignal<GitBranchList | null>(null);
  const [remotes, setRemotes] = createSignal<readonly GitRemote[]>([]);
  const [stashes, setStashes] = createSignal<readonly GitStashEntry[]>([]);
  const [unstagedDiff, setUnstagedDiff] = createSignal<readonly GitDiffFile[]>([]);
  const [stagedDiff, setStagedDiff] = createSignal<readonly GitDiffFile[]>([]);
  const [diffTruncated, setDiffTruncated] = createSignal(false);
  const [commits, setCommits] = createSignal<readonly GitCommitInfo[]>([]);
  const [hasMoreCommits, setHasMoreCommits] = createSignal(false);
  const [loadingLog, setLoadingLog] = createSignal(false);
  const [busy, setBusy] = createSignal<string | null>(null);
  const [confirm, setConfirm] = createSignal<GitConfirmRequest | null>(null);

  // Drops results of a refresh that a newer refresh (or repo switch) superseded.
  let generation = 0;
  let loadedLogKey = '';

  const loadLog = async (repo: string, gen: number, skip: number): Promise<void> => {
    setLoadingLog(true);
    const res = await api.gitLog(repo, '', skip, LOG_PAGE);
    if (gen !== generation) {
      return;
    }
    setLoadingLog(false);
    if (res.isErr()) {
      if (skip === 0) {
        setCommits([]);
      }
      setHasMoreCommits(false);
      return;
    }
    setCommits((prev) => (skip === 0 ? res.value.commits : [...prev, ...res.value.commits]));
    setHasMoreCommits(res.value.has_more);
  };

  const refresh = async (): Promise<void> => {
    const repo = opts.repo().trim();
    const gen = ++generation;
    if (repo === '') {
      setState('no-repo');
      return;
    }
    const isGit = await api.isGitRepo(repo);
    if (gen !== generation) {
      return;
    }
    if (isGit.isErr() || !isGit.value) {
      setState('not-git');
      setStatus(null);
      return;
    }
    const [st, br, rem, stash, unstaged, staged] = await Promise.all([
      api.gitRepoStatus(repo),
      api.gitBranches(repo),
      api.gitRemotes(repo),
      api.gitStashList(repo),
      api.gitGetDiff(repo, 'unstaged', false),
      api.gitGetDiff(repo, 'staged', false),
    ]);
    if (gen !== generation) {
      return;
    }
    if (st.isErr()) {
      toast.error(st.error.message);
      setState('ready');
      return;
    }
    setStatus(st.value);
    setBranches(br.isOk() ? br.value : null);
    setRemotes(rem.isOk() ? rem.value : []);
    setStashes(stash.isOk() ? stash.value : []);
    setUnstagedDiff(unstaged.isOk() ? parseUnifiedDiff(unstaged.value.raw_diff) : []);
    setStagedDiff(staged.isOk() ? parseUnifiedDiff(staged.value.raw_diff) : []);
    setDiffTruncated(
      (unstaged.isOk() && unstaged.value.truncated) || (staged.isOk() && staged.value.truncated),
    );
    setState('ready');
    // History only moves with HEAD or the upstream position; skip the log
    // reload for selection toggles and other working-tree-only refreshes.
    const s = st.value;
    const logKey = `${repo}|${s.head_sha}|${s.branch}|${s.upstream}|${s.ahead}|${s.behind}`;
    if (logKey !== loadedLogKey || commits().length === 0) {
      loadedLogKey = logKey;
      await loadLog(repo, gen, 0);
    }
  };

  const loadMoreCommits = async (): Promise<void> => {
    const repo = opts.repo().trim();
    if (repo === '' || loadingLog() || !hasMoreCommits()) {
      return;
    }
    await loadLog(repo, generation, commits().length);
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
      setStatus(null);
      setCommits([]);
      setState('loading');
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
    generation++;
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
    discardFile: (path) => {
      ask({
        title: 'Discard changes?',
        description: `All local changes to ${path} will be lost. Untracked files are deleted. This cannot be undone.`,
        confirmLabel: 'Discard',
        run: async () => {
          await run('Discarding', (r) => api.gitDiscardFile(r, path), `Discarded ${path}`);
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
