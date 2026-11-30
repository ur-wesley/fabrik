import type {
  BranchList,
  CommitDetail,
  CommitInfo,
  CommitPage,
  Remote,
  RepoStatus,
  StashEntry,
} from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/gitdiff/models';
import { numArg, strArg } from './helpers';

const MOCK_COMMITS: readonly CommitInfo[] = Array.from({ length: 12 }, (_, i) => {
  const sha = `${(0xabc1230 + i).toString(16)}${'0'.repeat(33)}`;
  return {
    sha,
    short_sha: sha.slice(0, 7),
    parents: i === 11 ? [] : [`${(0xabc1231 + i).toString(16)}${'0'.repeat(33)}`],
    subject: i === 0 ? 'feat(gui): git workbench sync bar' : `chore: mock commit ${12 - i}`,
    body: i === 0 ? 'Adds fetch, pull and push buttons.' : '',
    author: 'Mock Author',
    author_email: 'mock@example.com',
    committed_at: new Date(Date.UTC(2026, 10, 30 - i, 12)).toISOString(),
    relative_time: i === 0 ? '2 hours ago' : `${i} days ago`,
    refs: i === 0 ? ['HEAD -> main', 'origin/main'] : [],
  };
});

const FIRST_COMMIT: CommitInfo = MOCK_COMMITS[0] ?? {
  sha: '',
  short_sha: '',
  parents: [],
  subject: '',
  body: '',
  author: '',
  author_email: '',
  committed_at: '',
  relative_time: '',
  refs: [],
};

const MOCK_PATCH = [
  'diff --git a/src/example.ts b/src/example.ts',
  'index 1111111..2222222 100644',
  '--- a/src/example.ts',
  '+++ b/src/example.ts',
  '@@ -1,3 +1,4 @@',
  ' export function greet(name: string): string {',
  '-  return `Hello, ${name}`;',
  '+  const clean = name.trim();',
  '+  return `Hello, ${clean}!`;',
  ' }',
].join('\n');

export const GIT_MOCK_HANDLERS = {
  GitRepoStatus: (): RepoStatus => ({
    is_git: true,
    branch: 'main',
    detached: false,
    head_sha: MOCK_COMMITS[0]?.sha ?? '',
    upstream: 'origin/main',
    ahead: 1,
    behind: 2,
    staged: [
      {
        path: 'src/staged.ts',
        index_status: 'M',
        worktree_status: '',
        staged: true,
        unstaged: false,
        untracked: false,
        conflicted: false,
      },
    ],
    unstaged: [
      {
        path: 'src/example.ts',
        index_status: '',
        worktree_status: 'M',
        staged: false,
        unstaged: true,
        untracked: false,
        conflicted: false,
      },
    ],
    untracked: [
      {
        path: 'notes/todo.md',
        index_status: '?',
        worktree_status: '?',
        staged: false,
        unstaged: false,
        untracked: true,
        conflicted: false,
      },
    ],
    conflicted: [],
    clean: false,
  }),
  GitLog: (args: readonly unknown[]): CommitPage => {
    const skip = numArg(args, 2, 0);
    const limit = numArg(args, 3, 50) || 50;
    return {
      commits: MOCK_COMMITS.slice(skip, skip + limit),
      has_more: skip + limit < MOCK_COMMITS.length,
    };
  },
  GitCommitDetail: (args: readonly unknown[]): CommitDetail => {
    const sha = strArg(args, 1, MOCK_COMMITS[0]?.sha ?? '');
    const commit = MOCK_COMMITS.find((c) => c.sha === sha || c.short_sha === sha) ?? FIRST_COMMIT;
    return {
      commit,
      files: [
        {
          path: 'src/example.ts',
          status: 'M',
          staged: false,
          additions: 2,
          deletions: 1,
          binary: false,
        },
      ],
      patch: MOCK_PATCH,
      truncated: false,
    };
  },
  GitStashList: (): StashEntry[] => [
    {
      index: 0,
      ref: 'stash@{0}',
      message: 'wip: try new layout',
      branch: 'main',
      created_at: new Date(Date.UTC(2026, 10, 29, 9)).toISOString(),
    },
  ],
  GitGenerateCommitMessage: (): string =>
    [
      'feat(gui): trim names before greeting',
      '',
      '- trim whitespace from the name',
      '- end the greeting with an exclamation mark',
    ].join('\n'),
  GitLastCommitMessage: (): string =>
    `${MOCK_COMMITS[0]?.subject ?? ''}\n\n${MOCK_COMMITS[0]?.body ?? ''}`.trim(),
  GitBranches: (): BranchList => ({
    current: 'main',
    detached: false,
    local: [
      {
        name: 'feature/git-workbench',
        short_sha: 'def4567',
        upstream: 'origin/feature/git-workbench',
        ahead: 0,
        behind: 0,
        gone: false,
        current: false,
        remote: false,
        subject: 'wip: workbench',
        committed_at: new Date(Date.UTC(2026, 10, 28, 15)).toISOString(),
      },
      {
        name: 'main',
        short_sha: MOCK_COMMITS[0]?.short_sha ?? '',
        upstream: 'origin/main',
        ahead: 1,
        behind: 2,
        gone: false,
        current: true,
        remote: false,
        subject: MOCK_COMMITS[0]?.subject ?? '',
        committed_at: MOCK_COMMITS[0]?.committed_at ?? '',
      },
    ],
    remote: [
      {
        name: 'origin/main',
        short_sha: 'aaa0001',
        ahead: 0,
        behind: 0,
        gone: false,
        current: false,
        remote: true,
        subject: 'chore: upstream work',
        committed_at: new Date(Date.UTC(2026, 10, 30, 8)).toISOString(),
      },
      {
        name: 'origin/release',
        short_sha: 'bbb0002',
        ahead: 0,
        behind: 0,
        gone: false,
        current: false,
        remote: true,
        subject: 'release: 1.2.0',
        committed_at: new Date(Date.UTC(2026, 10, 20, 8)).toISOString(),
      },
    ],
  }),
  GitRemotes: (): Remote[] => [
    {
      name: 'origin',
      fetch_url: 'https://github.com/example/repo.git',
      push_url: 'https://github.com/example/repo.git',
    },
  ],
} as const;
