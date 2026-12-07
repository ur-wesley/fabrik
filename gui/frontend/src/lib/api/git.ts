import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { GitService } from './services.gen';
import type {
  Branch,
  BranchList,
  CommitDetail,
  CommitInfo,
  CommitPage,
  FileStat,
  Remote,
  RepoStatus,
  RepoStatusFile,
  StashEntry,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/gitdiff/models';
import { GIT_MOCK_HANDLERS } from './mock/mock-git';
import { callResult, requireNonNull, voidMock } from './runtime';

export type GitBranch = Branch;
export type GitRemote = Remote;
export type GitRepoStatusFile = RepoStatusFile;
export type GitStashEntry = StashEntry;
export type GitFileStat = FileStat;

/** Binding types with Go's nullable slices normalized to arrays. */
export type GitBranchList = Omit<BranchList, 'local' | 'remote'> & {
  local: Branch[];
  remote: Branch[];
};
export type GitCommitInfo = Omit<CommitInfo, 'parents' | 'refs'> & {
  parents: string[];
  refs: string[];
};
export type GitCommitPage = { commits: GitCommitInfo[]; has_more: boolean };
export type GitCommitDetail = Omit<CommitDetail, 'commit' | 'files'> & {
  commit: GitCommitInfo;
  files: FileStat[];
};
export type GitRepoStatus = Omit<RepoStatus, 'staged' | 'unstaged' | 'untracked' | 'conflicted'> & {
  staged: RepoStatusFile[];
  unstaged: RepoStatusFile[];
  untracked: RepoStatusFile[];
  conflicted: RepoStatusFile[];
};

export function normalizeCommit(c: CommitInfo): GitCommitInfo {
  return { ...c, parents: c.parents ?? [], refs: c.refs ?? [] };
}

export function normalizeRepoStatus(s: RepoStatus): GitRepoStatus {
  return {
    ...s,
    staged: s.staged ?? [],
    unstaged: s.unstaged ?? [],
    untracked: s.untracked ?? [],
    conflicted: s.conflicted ?? [],
  };
}

export function normalizeCommitPage(p: CommitPage): GitCommitPage {
  return {
    commits: (p.commits ?? []).map(normalizeCommit),
    has_more: p.has_more,
  };
}

export function normalizeCommitDetail(d: CommitDetail): GitCommitDetail {
  return {
    ...d,
    commit: normalizeCommit(d.commit),
    files: d.files ?? [],
  };
}

export function normalizeBranchList(b: BranchList): GitBranchList {
  return {
    ...b,
    local: b.local ?? [],
    remote: b.remote ?? [],
  };
}

/** Git workbench calls (status, history, stash, commit, branches, sync). */
export const gitApi = {
  gitRepoStatus(repoPath: string): ResultAsync<GitRepoStatus, Error> {
    return callResult<GitRepoStatus>(
      async () =>
        normalizeRepoStatus(
          requireNonNull(await GitService.GetRepoStatus(repoPath), 'GitRepoStatus'),
        ),
      'GitRepoStatus',
      () => normalizeRepoStatus(GIT_MOCK_HANDLERS.GitRepoStatus()),
    );
  },

  gitLog(
    repoPath: string,
    ref: string,
    skip: number,
    limit: number,
  ): ResultAsync<GitCommitPage, Error> {
    return callResult<GitCommitPage>(
      async () =>
        normalizeCommitPage(
          requireNonNull(await GitService.GetLog(repoPath, ref, skip, limit), 'GitLog'),
        ),
      'GitLog',
      () => normalizeCommitPage(GIT_MOCK_HANDLERS.GitLog([repoPath, ref, skip, limit])),
    );
  },

  gitCommitDetail(repoPath: string, sha: string): ResultAsync<GitCommitDetail, Error> {
    return callResult<GitCommitDetail>(
      async () =>
        normalizeCommitDetail(
          requireNonNull(await GitService.GetCommitDetail(repoPath, sha), 'GitCommitDetail'),
        ),
      'GitCommitDetail',
      () => normalizeCommitDetail(GIT_MOCK_HANDLERS.GitCommitDetail([repoPath, sha])),
    );
  },

  gitStashList(repoPath: string): ResultAsync<StashEntry[], Error> {
    return callResult<StashEntry[]>(
      async () => (await GitService.StashList(repoPath)) ?? [],
      'GitStashList',
      GIT_MOCK_HANDLERS.GitStashList,
    );
  },

  gitStashPush(
    repoPath: string,
    message: string,
    includeUntracked: boolean,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.StashPush(repoPath, message, includeUntracked),
      'GitStashPush',
      voidMock,
    );
  },

  gitStashPop(repoPath: string, index: number): ResultAsync<void, Error> {
    return callResult<void>(() => GitService.StashPop(repoPath, index), 'GitStashPop', voidMock);
  },

  gitStashApply(repoPath: string, index: number): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.StashApply(repoPath, index),
      'GitStashApply',
      voidMock,
    );
  },

  gitStashDrop(repoPath: string, index: number): ResultAsync<void, Error> {
    return callResult<void>(() => GitService.StashDrop(repoPath, index), 'GitStashDrop', voidMock);
  },

  gitCommit(repoPath: string, message: string, amend: boolean): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.Commit(repoPath, message, amend),
      'GitCommit',
      voidMock,
    );
  },

  /**
   * Drafts a commit message for the staged changes. Empty provider/model use the
   * canvas defaults (the provider's title model when one is set).
   * `cancel()` aborts the provider run (the backend context is cancelled).
   */
  gitGenerateCommitMessage(
    repoPath: string,
    provider: string,
    model: string,
  ): {
    readonly result: ResultAsync<string, Error>;
    readonly cancel: () => void;
  } {
    let pending: { cancel: () => unknown } | null = null;
    const result = callResult<string>(
      () => {
        const call = GitService.GenerateCommitMessage(repoPath, provider, model);
        pending = call;
        return call;
      },
      'GitGenerateCommitMessage',
      GIT_MOCK_HANDLERS.GitGenerateCommitMessage,
    );
    return {
      result,
      cancel: () => {
        pending?.cancel();
      },
    };
  },

  gitLastCommitMessage(repoPath: string): ResultAsync<string, Error> {
    return callResult<string>(
      () => GitService.LastCommitMessage(repoPath),
      'GitLastCommitMessage',
      GIT_MOCK_HANDLERS.GitLastCommitMessage,
    );
  },

  gitBranches(repoPath: string): ResultAsync<GitBranchList, Error> {
    return callResult<GitBranchList>(
      async () =>
        normalizeBranchList(requireNonNull(await GitService.GetBranches(repoPath), 'GitBranches')),
      'GitBranches',
      () => normalizeBranchList(GIT_MOCK_HANDLERS.GitBranches()),
    );
  },

  gitSwitchBranch(repoPath: string, name: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.SwitchBranch(repoPath, name),
      'GitSwitchBranch',
      voidMock,
    );
  },

  gitCreateBranch(
    repoPath: string,
    name: string,
    startPoint: string,
    checkout: boolean,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.CreateBranch(repoPath, name, startPoint, checkout),
      'GitCreateBranch',
      voidMock,
    );
  },

  gitDeleteBranch(repoPath: string, name: string, force: boolean): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.DeleteBranch(repoPath, name, force),
      'GitDeleteBranch',
      voidMock,
    );
  },

  gitRemotes(repoPath: string): ResultAsync<Remote[], Error> {
    return callResult<Remote[]>(
      async () => (await GitService.GetRemotes(repoPath)) ?? [],
      'GitRemotes',
      GIT_MOCK_HANDLERS.GitRemotes,
    );
  },

  gitFetch(repoPath: string, remote: string): ResultAsync<void, Error> {
    return callResult<void>(() => GitService.Fetch(repoPath, remote), 'GitFetch', voidMock);
  },

  gitPull(repoPath: string): ResultAsync<void, Error> {
    return callResult<void>(() => GitService.Pull(repoPath), 'GitPull', voidMock);
  },

  gitPush(repoPath: string, force: boolean): ResultAsync<void, Error> {
    return callResult<void>(() => GitService.Push(repoPath, force), 'GitPush', voidMock);
  },

  gitDiscardEntry(repoPath: string, filePath: string, origPath: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.DiscardEntry(repoPath, filePath, origPath),
      'GitDiscardEntry',
      voidMock,
    );
  },

  gitDiscardAll(repoPath: string, includeUntracked: boolean): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.DiscardAll(repoPath, includeUntracked),
      'GitDiscardAll',
      voidMock,
    );
  },
};
