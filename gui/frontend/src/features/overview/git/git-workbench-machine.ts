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
  cancelEffect,
  createDecisionMachine,
  errorMessageOf,
  invokeTask,
  notifyEffect,
  type MachineSnapshot,
  type TransitionReduction,
} from '../../../lib/decision-machine';
import { parseUnifiedDiff, type GitDiffFile } from './git-hunks';

export const LOG_PAGE = 50;

export type GitRepoState = 'loading' | 'ready' | 'not-git' | 'no-repo';

type GitLoadState = 'idle' | 'loading' | 'ready';

export interface GitLoadContext {
  readonly repo: string;
  readonly state: GitRepoState;
  readonly status: GitRepoStatus | null;
  readonly branches: GitBranchList | null;
  readonly remotes: readonly GitRemote[];
  readonly stashes: readonly GitStashEntry[];
  readonly unstagedDiff: readonly GitDiffFile[];
  readonly stagedDiff: readonly GitDiffFile[];
  readonly diffTruncated: boolean;
  readonly commits: readonly GitCommitInfo[];
  readonly hasMoreCommits: boolean;
  readonly loadingLog: boolean;
}

interface GitLogPage {
  readonly commits: readonly GitCommitInfo[];
  readonly hasMore: boolean;
}

type GitRefreshResult =
  | { readonly kind: 'no-repo' }
  | { readonly kind: 'not-git' }
  | { readonly kind: 'status-error'; readonly message: string }
  | {
      readonly kind: 'ok';
      readonly status: GitRepoStatus;
      readonly branches: GitBranchList | null;
      readonly remotes: readonly GitRemote[];
      readonly stashes: readonly GitStashEntry[];
      readonly unstagedDiff: readonly GitDiffFile[];
      readonly stagedDiff: readonly GitDiffFile[];
      readonly diffTruncated: boolean;
      readonly logKey: string;
      readonly log: GitLogPage | null;
    };

type GitLoadEvent =
  | { readonly type: 'REFRESH'; readonly repo: string }
  | { readonly type: 'LOAD_MORE'; readonly repo: string }
  | { readonly type: 'RESET'; readonly repo: string }
  | { readonly type: '$REFRESH'; readonly result: GitRefreshResult }
  | {
      readonly type: '$LOG_OK';
      readonly repo: string;
      readonly skip: number;
      readonly commits: readonly GitCommitInfo[];
      readonly hasMore: boolean;
    }
  | { readonly type: '$LOG_ERR'; readonly repo: string; readonly skip: number };

const EMPTY_COMMITS: readonly GitCommitInfo[] = [];
const EMPTY_DIFF: readonly GitDiffFile[] = [];
const EMPTY_REMOTES: readonly GitRemote[] = [];
const EMPTY_STASHES: readonly GitStashEntry[] = [];

function emptyGitContext(repo: string, state: GitRepoState): GitLoadContext {
  return {
    repo,
    state,
    status: null,
    branches: null,
    remotes: EMPTY_REMOTES,
    stashes: EMPTY_STASHES,
    unstagedDiff: EMPTY_DIFF,
    stagedDiff: EMPTY_DIFF,
    diffTruncated: false,
    commits: EMPTY_COMMITS,
    hasMoreCommits: false,
    loadingLog: false,
  };
}

/** Refresh, log pagination and repo switching for the git workbench, with stale results dropped. */
export function createGitLoadMachine(
  getLoadedLogKey: () => string,
  setLoadedLogKey: (key: string) => void,
) {
  const refreshTask = () =>
    invokeTask<GitLoadContext, GitLoadEvent, GitRefreshResult>({
      id: 'git-workbench:refresh',
      cancelPrevious: true,
      run: async (ctx): Promise<GitRefreshResult> => {
        const repo = ctx.repo;
        if (repo === '') {
          return { kind: 'no-repo' };
        }
        const isGit = await api.isGitRepo(repo);
        if (isGit.isErr() || !isGit.value) {
          return { kind: 'not-git' };
        }
        const [st, br, rem, stash, unstaged, staged] = await Promise.all([
          api.gitRepoStatus(repo),
          api.gitBranches(repo),
          api.gitRemotes(repo),
          api.gitStashList(repo),
          api.gitGetDiff(repo, 'unstaged', false),
          api.gitGetDiff(repo, 'staged', false),
        ]);
        if (st.isErr()) {
          return { kind: 'status-error', message: st.error.message };
        }
        const s = st.value;
        const logKey = `${repo}|${s.head_sha}|${s.branch}|${s.upstream}|${s.ahead}|${s.behind}`;
        const needsLog = logKey !== getLoadedLogKey() || ctx.commits.length === 0;
        let log: GitLogPage | null = null;
        if (needsLog) {
          const logRes = await api.gitLog(repo, '', 0, LOG_PAGE);
          log = logRes.isOk()
            ? { commits: logRes.value.commits, hasMore: logRes.value.has_more }
            : { commits: EMPTY_COMMITS, hasMore: false };
        }
        return {
          kind: 'ok',
          status: s,
          branches: br.isOk() ? br.value : null,
          remotes: rem.isOk() ? rem.value : EMPTY_REMOTES,
          stashes: stash.isOk() ? stash.value : EMPTY_STASHES,
          unstagedDiff: unstaged.isOk() ? parseUnifiedDiff(unstaged.value.raw_diff) : EMPTY_DIFF,
          stagedDiff: staged.isOk() ? parseUnifiedDiff(staged.value.raw_diff) : EMPTY_DIFF,
          diffTruncated:
            (unstaged.isOk() && unstaged.value.truncated) ||
            (staged.isOk() && staged.value.truncated),
          logKey,
          log,
        };
      },
      onOk: (result) => ({ type: '$REFRESH', result }),
      onErr: (err) => ({
        type: '$REFRESH',
        result: { kind: 'status-error', message: errorMessageOf(err) },
      }),
    });

  const loadMoreTask = () =>
    invokeTask<GitLoadContext, GitLoadEvent, GitLogPage>({
      id: 'git-workbench:log-more',
      cancelPrevious: true,
      run: async (ctx) => {
        const res = await api.gitLog(ctx.repo, '', ctx.commits.length, LOG_PAGE);
        if (res.isErr()) {
          throw res.error;
        }
        return { commits: res.value.commits, hasMore: res.value.has_more };
      },
      onOk: (page, ctx) => ({
        type: '$LOG_OK',
        repo: ctx.repo,
        skip: ctx.commits.length,
        commits: page.commits,
        hasMore: page.hasMore,
      }),
      onErr: (_err, ctx) => ({ type: '$LOG_ERR', repo: ctx.repo, skip: ctx.commits.length }),
    });

  const refreshRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      snap: MachineSnapshot<GitLoadState, GitLoadContext>,
      ev: Extract<GitLoadEvent, { readonly type: 'REFRESH' }>,
    ) => ({
      context: { ...snap.context, repo: ev.repo, state: 'loading' as const, loadingLog: false },
      effects: [refreshTask()],
    }),
  };

  const applyRefresh = (
    snap: MachineSnapshot<GitLoadState, GitLoadContext>,
    result: GitRefreshResult,
  ): TransitionReduction<GitLoadState, GitLoadContext, GitLoadEvent> => {
    if (result.kind === 'no-repo') {
      return { target: 'ready', context: emptyGitContext(snap.context.repo, 'no-repo') };
    }
    if (result.kind === 'not-git') {
      return { target: 'ready', context: emptyGitContext(snap.context.repo, 'not-git') };
    }
    if (result.kind === 'status-error') {
      return {
        target: 'ready',
        context: { ...snap.context, state: 'ready', loadingLog: false },
        effects: [notifyEffect(() => toast.error(result.message), 'git-workbench:status-error')],
      };
    }
    return {
      target: 'ready',
      context: {
        ...snap.context,
        state: 'ready',
        status: result.status,
        branches: result.branches,
        remotes: result.remotes,
        stashes: result.stashes,
        unstagedDiff: result.unstagedDiff,
        stagedDiff: result.stagedDiff,
        diffTruncated: result.diffTruncated,
        commits: result.log !== null ? result.log.commits : snap.context.commits,
        hasMoreCommits: result.log !== null ? result.log.hasMore : snap.context.hasMoreCommits,
        loadingLog: false,
      },
      effects:
        result.log !== null
          ? [notifyEffect(() => setLoadedLogKey(result.logKey), 'git-workbench:remember-log-key')]
          : [],
    };
  };

  return createDecisionMachine<GitLoadState, GitLoadContext, GitLoadEvent>({
    id: 'git-workbench:load',
    initial: 'idle',
    initialContext: () => emptyGitContext('', 'loading'),
    states: {
      idle: {
        on: {
          REFRESH: refreshRule,
        },
      },
      loading: {
        on: {
          REFRESH: refreshRule,
          $REFRESH: {
            reduce: (snap, ev: Extract<GitLoadEvent, { readonly type: '$REFRESH' }>) =>
              applyRefresh(snap, ev.result),
          },
        },
      },
      ready: {
        on: {
          REFRESH: refreshRule,
          LOAD_MORE: {
            guard: (snap, ev: Extract<GitLoadEvent, { readonly type: 'LOAD_MORE' }>) =>
              ev.repo === snap.context.repo &&
              !snap.context.loadingLog &&
              snap.context.hasMoreCommits,
            reduce: (snap) => ({
              context: { ...snap.context, loadingLog: true },
              effects: [loadMoreTask()],
            }),
          },
        },
      },
    },
    onAny: {
      RESET: {
        target: 'idle',
        reenter: true,
        reduce: (
          _snap: MachineSnapshot<GitLoadState, GitLoadContext>,
          ev: Extract<GitLoadEvent, { readonly type: 'RESET' }>,
        ) => ({
          context: emptyGitContext(ev.repo, ev.repo === '' ? 'no-repo' : 'loading'),
          effects: [cancelEffect('git-workbench:refresh'), cancelEffect('git-workbench:log-more')],
        }),
      },
      $LOG_OK: {
        reduce: (
          snap: MachineSnapshot<GitLoadState, GitLoadContext>,
          ev: Extract<GitLoadEvent, { readonly type: '$LOG_OK' }>,
        ) =>
          ev.repo !== snap.context.repo
            ? {}
            : {
                context: {
                  ...snap.context,
                  loadingLog: false,
                  commits: ev.skip === 0 ? ev.commits : [...snap.context.commits, ...ev.commits],
                  hasMoreCommits: ev.hasMore,
                },
              },
      },
      $LOG_ERR: {
        reduce: (
          snap: MachineSnapshot<GitLoadState, GitLoadContext>,
          ev: Extract<GitLoadEvent, { readonly type: '$LOG_ERR' }>,
        ) =>
          ev.repo !== snap.context.repo
            ? {}
            : {
                context: {
                  ...snap.context,
                  loadingLog: false,
                  commits: ev.skip === 0 ? EMPTY_COMMITS : snap.context.commits,
                  hasMoreCommits: false,
                },
              },
      },
    },
  });
}
