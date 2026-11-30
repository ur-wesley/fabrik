# Git workbench on the overview page

Source: canvas thought `ct-7c0a0133` (board `cb-211596fd`, project Fabrik).

## Goal

A modern git tool inside the overview page at the sub-page `/overview/git`, plus a
compact Git summary section in the classic overview layout.

## Scope

- Changed files with stage / unstage / discard, per file and per hunk.
- Commit box: message, amend (prefills the last message).
- Branches: list, switch, create, delete.
- Sync: fetch, pull, push, ahead/behind, force push (with lease).
- Commit history with a detail view (files + patch).
- Stash: push, apply, pop, drop.

Out of scope: merge-conflict resolution, interactive rebase.

## Constraints

1. No new Go or npm dependencies.
2. Confirmation dialog before discard, branch delete, force push and dropping a
   stash. A timeout on every git call.
3. `GIT_TERMINAL_PROMPT=0` on every git call; remote URLs go through
   `sanitizeRemoteURL`; git error text is shown as-is.
4. Non-git folders and the existing code/wiki tabs keep working.

## State at start (2026-11-30)

Already built:

- `gui/internal/gitdiff`: `runGit` with a 10s timeout, diff snapshot, file pair,
  stage/unstage/discard file, `ApplyPatch`, `RepoStatus` (porcelain v2, ahead/behind),
  `Log` (paged), `CommitDetail`, stash list/push/pop/apply/drop. All tested.
- `gui/rpc_git*.go` expose the above; bindings are generated.
- Route `/overview/git`, `overviewSubrouteFromPath`, and an `OverviewGitPage` shell
  with stub sync bar, changes and history sections.

Missing:

- Backend: `GIT_TERMINAL_PROMPT=0`; longer timeout for network calls; commit
  (amend), last commit message; branches (list/switch/create/delete); remotes;
  fetch/pull/push/force push; `sanitizeRemoteURL` shared with gitdiff.
- Frontend API: wrappers + mocks for status, log, commit detail, stash, commit,
  branches and sync.
- UI: every section of the workbench, hunk staging, confirm dialog, classic
  layout Git summary section.

## Design

### Backend (`gui/internal/gitdiff`)

- `runGit` sets `GIT_TERMINAL_PROMPT=0` (plus `GCM_INTERACTIVE=never`) and keeps
  the 10s local timeout. `runGitTimeout` takes an explicit timeout; network calls
  (fetch/pull/push) use 2 minutes.
- `remote.go`: `SanitizeRemoteURL` (moved from `workspace`, which now calls it),
  `Remotes()`.
- `commit.go`: `Commit(repo, message, amend)`, `LastCommitMessage(repo)`.
  An empty message is rejected unless amending.
- `branches.go`: `Branches(repo)` (local with upstream + ahead/behind, remote
  branches), `SwitchBranch(repo, name)` (a remote branch creates a tracking local
  branch), `CreateBranch(repo, name, startPoint, checkout)`,
  `DeleteBranch(repo, name, force)`. Names are validated with
  `git check-ref-format --branch` and must not start with `-`.
- `sync.go`: `Fetch(repo, remote)` (`--prune`, all remotes when empty),
  `Pull(repo)` (`--ff-only`: no merge conflicts, which are out of scope),
  `Push(repo, force)` (`--force-with-lease` when forced; `-u origin <branch>` when
  there is no upstream).

### RPC

`gui/rpc_git_branches.go` and `gui/rpc_git_sync.go` add methods to
`GitService`; bindings regenerated with `wails3 generate bindings`.

### Frontend

- `lib/api/workspace.ts`: `gitRepoStatus`, `gitLog`, `gitCommitDetail`, `gitStash*`,
  `gitCommit`, `gitLastCommitMessage`, `gitBranches`, `gitSwitchBranch`,
  `gitCreateBranch`, `gitDeleteBranch`, `gitRemotes`, `gitFetch`, `gitPull`,
  `gitPush`, each with mock handlers in `mock-workspace.ts`.
- `features/overview/git/`:
  - `use-git-workbench.ts`: one controller (status, branches, log, stash,
    busy flags, refresh, actions with toasts showing git error text as-is).
  - `git-hunks.ts`: parse a unified diff into files/hunks and build a single-hunk
    patch for `ApplyPatch` (stage = cached, unstage = cached+reverse,
    discard = reverse on the worktree).
  - `git-confirm-dialog.tsx`: reusable confirmation dialog.
  - `overview-git-sync-bar.tsx`: branch menu (switch/create/delete), ahead/behind,
    fetch / pull / push / force push.
  - `overview-git-changes.tsx`: staged / unstaged / untracked groups, per-file
    actions, expandable hunks with per-hunk actions, "open full diff" via
    `DiffReviewPanel`, commit box with amend.
  - `overview-git-history.tsx`: paged log, commit detail (files + patch), stash
    panel.
  - Non-git repo: an empty state instead of the workbench.
- Classic layout: new `git` section (`OverviewGitSummary`): branch, ahead/behind,
  change counts, last commits, "Open git workbench" link.

## Issues

1. Backend: env, timeouts, commit, branches, remotes, sync (+ tests).
2. RPC + bindings.
3. Frontend API + mocks.
4. Workbench UI (sync bar, changes + hunks + commit, history + stash).
5. Classic-layout Git summary section.
