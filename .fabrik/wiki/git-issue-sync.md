---
wiki_schema: 2
slug: git-issue-sync
title: Git Issue Sync
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/issuestore/git_sync.go
    - cli/internal/issuestore/sync.go
    - cli/internal/issuestore/snapshot.go
    - cli/cmd/fabrik/sync_cmd.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Git Issue Sync

This page covers how fabrik shares issue state between machines by committing a file snapshot to git and merging it back on pull. For the issue data model and lifecycle, see [Issue Tracking](issue-tracking.md). For creating, editing, and linking issues, see [Managing Issues](managing-issues.md); for how synced tasks appear on boards, see [Board Task Interface](board-task-interface.md).

## Overview

Git Issue Sync lets two or more checkouts of the same repository converge on the same issue list without a central server. The local SQLite issue store remains the source of truth for daily work, while `.fabrik/export/issues.jsonl` is the portable, git-tracked snapshot that moves between machines. A user edits issues normally, then runs a sync command to publish their snapshot or absorb someone else's; after a successful pull the local database is updated in place, so the next `list` or board view already reflects the merged state.

All user interaction in the reviewed code is through the `fabrik sync` command family:

| Command | Example invocation | What the user gets |
|---|---|---|
| `fabrik sync` | `fabrik sync --json` | Pull-then-push in one step; human text or a `SyncResult` JSON object |
| `fabrik sync push` | `fabrik sync push --json` | Export, commit, and `git push` local issue state; returns `PushResult` |
| `fabrik sync pull` | `fabrik sync pull --json` | `git pull` then merge remote snapshot into SQLite; returns `PullResult` |
| `fabrik sync remote add <name> <url>` | `fabrik sync remote add origin git@example:team/repo.git` | Registers a git remote via `git remote add` |
| `fabrik sync remote list` | `fabrik sync remote list --json` | Lists remotes as `name<TAB>url` lines or `RemoteInfo[]` JSON |

Human-readable output uses fixed sentences: `pulled %d commits from %s`, `pushed to %s`, `pushed %d commits to %s`, `already up to date`, and `nothing to push`. With `--json` each command encodes its result struct directly (`SyncResult`, `PushResult`, `PullResult`, or `[]RemoteInfo`). No GUI screen, MCP tool, or config key is defined in these four files; remote selection, snapshot path, commit identity, and merge rules are all hard-coded in the store and CLI layer described below.

Sources: [cli/cmd/fabrik/sync_cmd.go:L13-L50](cli/cmd/fabrik/sync_cmd.go#L13-L50), [cli/internal/issuestore/git_sync.go:L10-L38](cli/internal/issuestore/git_sync.go#L10-L38), [cli/internal/issuestore/snapshot.go:L59-L62](cli/internal/issuestore/snapshot.go#L59-L62)

## How it works

The subsystem has two halves that meet at one file. The snapshot half (`snapshot.go`, `sync.go`) serializes SQLite rows to `.fabrik/export/issues.jsonl` and merges that file back into SQLite. The transport half (`git_sync.go`) wraps plain git operations — `pull`, `push`, `add`, `commit`, `remote` — and calls the snapshot half at the right moment. The CLI (`sync_cmd.go`) only opens the store, invokes one store method, prints the result, and, for pull, refreshes the derived export.

```mermaid
flowchart TB
    Sync["Store.Sync()"] --> SyncPull["Store.SyncPull()"]
    Sync["Store.Sync()"] --> SyncPush["Store.SyncPush()"]
    SyncPull --> ImportFile["Store.ImportFile()"]
    SyncPush --> commitSnapshot["Store.commitSnapshot()"]
    commitSnapshot --> ExportIssues["Store.ExportIssues()"]
    ImportFile --> ImportRecords["Store.ImportRecords()"]
    ImportRecords --> importIssue["Store.importIssue()"]
    importIssue --> newerThan["newerThan()"]
    ImportRecords --> applyImportedBlock["applyImportedBlock()"]
    ExportIssues --> ExportPath["Store.ExportPath()"]
    SyncPull --> PullResult["PullResult"]
    SyncPush --> PushResult["PushResult"]
    Sync --> SyncResult["SyncResult"]
```

A full `fabrik sync` therefore executes this lifecycle:

1. `Sync` calls `SyncPull`, then `SyncPush`, and sums their commit counts into a single `SyncResult` with `Remote`, `Pulled`, `Pushed`, `Commits`, and `Conflicts` fields.
2. `SyncPull` records the current `gitHead`, runs `git pull --no-rebase <remote> <branch>`, determines whether anything moved by comparing output and HEAD, then unconditionally calls `ImportFile` on `ExportPath()` to merge the freshly pulled `issues.jsonl` into SQLite.
3. `SyncPush` calls `commitSnapshot("sync: export issues")`, which re-exports the database, stages the snapshot, commits with `user.name=fabrik` and `user.email=fabrik@local`, and reports whether a commit was created. It then measures how far ahead the branch is with `aheadCount` (`git rev-list --count <remote>/<branch>..HEAD`), runs `git push <remote> <branch>`, and derives `Pushed` and `Commits` from the `committed` flag, the ahead count, and `isUpToDate` detection.
4. Export and import never talk to the network directly; git carries the bytes, SQLite carries the semantics. That split is why history replay works: any older commit's `issues.jsonl` can be checked out and re-imported, and last-write-wins plus set-union rules decide what survives.

The key design decision is that export is destructive-full (rewrite the whole file from `List`, `IssueDeps`, and `IssueNotes` on every push) while import is conservative-merge (never delete local rows, only insert or overwrite newer fields and union edges). This avoids distributed locking at the cost of requiring timestamp discipline and leaving conflicted git merges to the user.

Sources: [cli/internal/issuestore/git_sync.go:L93-L112](cli/internal/issuestore/git_sync.go#L93-L112), [cli/internal/issuestore/git_sync.go:L201-L214](cli/internal/issuestore/git_sync.go#L201-L214), [cli/internal/issuestore/snapshot.go:L12-L57](cli/internal/issuestore/snapshot.go#L12-L57), [cli/cmd/fabrik/sync_cmd.go:L85-L119](cli/cmd/fabrik/sync_cmd.go#L85-L119)

## Snapshot export and import

Export is implemented by `ExportIssues`, which returns the number of issues written. It loads all issues with `List(ctx, "")`, loads all dependency edges with `IssueDeps`, groups edges by `BlockedID` into `byBlocked[d.BlockedID]`, ensures `.fabrik/export` exists, creates (truncates) `issues.jsonl`, and encodes one `Record` per issue with a streaming `json.Encoder`. Each `Record` bundles `ExportIssue: iss.Export()` (id, title, body, acceptance, status, priority, kind, assignee, parent, labels, reporter, created/updated/started/closed timestamps), `Deps: byBlocked[iss.ID]` (defaulting a nil slice to `[]Dep{}`), and `Notes: IssueNotes(iss.ID)` (defaulting nil to `[]Note{}`, with each note's `IssueID` forced to the owning issue id). `ExportPath` simply joins `s.Repo/.fabrik/export/issues.jsonl`, and every pull and push resolves the file through that helper rather than hard-coding the string twice.

Import reverses the process in three ordered passes inside `ImportRecords`, so that foreign-key-like dependencies exist after issues and notes can attach to either side. `ImportFile` handles only file mechanics: open the path, scan with a `bufio.Scanner` enlarged to a 1 MiB line buffer, skip blank lines, unmarshal each line into a `Record`, reject lines with invalid JSON (`fabrik: import %s line %d: %w`) or empty `rec.ID` (`record without id`), then delegate the decoded slice to `ImportRecords`.

The merge rules, documented on `ImportFile` itself, are:

| Data | Key | Rule | Counters |
|---|---|---|---|
| issue row | `Record.ID` / `ExportIssue.ID` | Upsert by id, last-write-wins on `max(updated_at)` via `newerThan`; missing row inserts, newer row replaces all columns, older-or-equal row is skipped | `Issues` vs `IssuesPresent` |
| dependency edge | `(blocker_id, blocked_id, kind)` triple, defaulting empty `kind` to `blocks` | Union: `SELECT COUNT(*)` first; existing triple counts as present, new triple inserts and, for `blocks`, may flip the blocked issue to `blocked` via `applyImportedBlock` | `Deps` vs `DepsPresent` |
| note | `Note.ID` | Union by id; empty body or empty id is skipped, empty `Note.IssueID` falls back to the enclosing `Record.ID`, missing `CreatedAt` falls back to import time, new rows allocate a sequence via `nextSeq` | `Notes` vs `NotesPresent` |

`importIssue` normalizes nullable columns before comparing: `Assignee`, `ParentID`, `Reporter`, `StartedAt`, and `ClosedAt` become `sql.NullString` only when non-blank after `TrimSpace`, and `Labels` pass through `NormalizeLabels` (falling back to nil on error) and `encodeLabelsJSON`. If `SELECT id, updated_at ... WHERE id = ?` returns `sql.ErrNoRows`, it inserts the full row and returns `applied=true`. Otherwise it calls `newerThan(e.UpdatedAt, haveUpdated)`; false means `applied=false` with no write, true means a full `UPDATE ... WHERE id = ?` overwriting title, body, acceptance, status, priority, kind, assignee, parent, labels, reporter, and all three timestamps.

`newerThan` parses both strings as RFC3339 and uses `After` when both parse, otherwise falls back to lexicographic `a > b` so unparsable or differently formatted stamps still order deterministically. `applyImportedBlock` mirrors the live `Dep` behavior for newly imported `blocks` edges: it looks up both endpoint statuses, and if the blocker is anything other than `done` and the blocked issue is `open`, it sets the blocked issue to `blocked` with `updated_at=now`. Missing endpoints return nil early — the edge row is kept for the union even when the issues have not arrived yet, which allows out-of-order delivery across machines.

A concrete example helps: machine A closes `f-abc123` at `2026-11-27T10:00:00Z` and machine B edits its title at `09:55:00Z`. Both export full snapshots and push. Whichever pulls second sees two records for `f-abc123`; the `10:00` row wins the `UPDATE`, so the title edit from B is lost unless B re-applies it after syncing. Deps and notes from both sides survive because they union rather than overwrite. The returned `ImportResult` (`issues`, `issues_present`, `deps`, `deps_present`, `notes`, `notes_present`) tells automation exactly how many rows in each category were new versus already present.

Sources: [cli/internal/issuestore/snapshot.go:L12-L57](cli/internal/issuestore/snapshot.go#L12-L57), [cli/internal/issuestore/sync.go:L31-L60](cli/internal/issuestore/sync.go#L31-L60), [cli/internal/issuestore/sync.go:L64-L143](cli/internal/issuestore/sync.go#L64-L143), [cli/internal/issuestore/sync.go:L147-L218](cli/internal/issuestore/sync.go#L147-L218)

## Push, pull, and full sync

`SyncPush` never pushes raw SQLite; it always goes through `commitSnapshot`. That helper first calls `ExportIssues` so the working tree file reflects the current database, then runs `git add -- .fabrik/export/issues.jsonl` followed by `git add -u -- .fabrik` to stage both the snapshot rewrite and any deletions under `.fabrik`. It commits with `-c user.name=fabrik -c user.email=fabrik@local commit -m <message>` (push uses `sync: export issues`) so sync commits are identifiable and do not depend on the user's git identity. If the commit fails with `isNothingToCommitErr`, it returns `committed=false, nil`; any other error propagates wrapped as `fabrik: sync push: %w`.

After staging, `SyncPush` resolves the current branch via `gitBranch`, computes `aheadCount` with `git rev-list --count <remote>/<branch>..HEAD` (returning -1 on any git or parse failure), and runs `git push <remote> <branch>`. If push reports an up-to-date message via `isUpToDate`, it returns `PushResult{Remote, Pushed: false, Commits: 0}`. If nothing was committed and ahead was already zero, it likewise reports nothing to push. Otherwise it computes `commits = ahead` (clamped from -1 to 0), adds one for the just-created commit, forces a minimum of 1 when a push actually happened, and returns `PushResult{Remote, Pushed: true, Commits}`. The CLI prints `pushed %d commits to %s` only when both `Pushed` and `Commits > 0` are true, else `nothing to push`.

`SyncPull` is the mirror: resolve remote and branch, snapshot `before = gitHead()`, run `git pull --no-rebase <remote> <branch>` (merge, never rebase, so history replay preserves the snapshot lineage), and inspect failures by message. A message containing `conflict` or `automatic merge failed` (case-insensitive) lists conflicting paths via `listConflicts` and returns `PullResult{Remote, Pulled: false, Commits: 0, Conflicts}` with the git error wrapped as `fabrik: sync pull: %w`. A message containing `couldn't find remote ref` — the first-push case where the upstream branch does not exist yet — returns success with `Pulled: false` and an empty conflict list. Any other pull error is wrapped generically. On success, `pulled = !isUpToDate(out) || gitHead() != before` distinguishes a real fetch-merge from an already-current no-op, `commits` is 1 or 0 accordingly, and `ImportFile(ExportPath())` merges the on-disk snapshot. A post-import `listConflicts` check converts a lingering merge state into `fabrik: sync pull: merge has conflicts`.

`Sync` composes them in pull-first order (`SyncPull` then `SyncPush`) and returns `SyncResult{Remote: pull.Remote, Pulled, Pushed, Commits: pull.Commits + push.Commits, Conflicts: pull.Conflicts}`. Pull-first matters: remote changes are merged into SQLite before the local export is rebuilt and committed, so a single `fabrik sync` both absorbs and republishes without clobbering the remote snapshot. The `pull` CLI additionally calls `export.Issues` after `SyncPull` succeeds to refresh any derived human-readable export alongside the JSONL snapshot.

| Result | Fields | Produced by |
|---|---|---|
| `PushResult` | `Remote string`, `Pushed bool`, `Commits int` | `SyncPush` |
| `PullResult` | `Remote string`, `Pulled bool`, `Commits int`, `Conflicts []string` | `SyncPull` |
| `SyncResult` | `Remote`, `Pulled`, `Pushed`, `Commits` (sum), `Conflicts` (from pull) | `Sync` |

Sources: [cli/internal/issuestore/git_sync.go:L93-L160](cli/internal/issuestore/git_sync.go#L93-L160), [cli/internal/issuestore/git_sync.go:L162-L214](cli/internal/issuestore/git_sync.go#L162-L214), [cli/cmd/fabrik/sync_cmd.go:L52-L119](cli/cmd/fabrik/sync_cmd.go#L52-L119)

## Remotes, conflicts, and edge cases

Remote handling is deliberately thin: fabrik delegates authentication, URLs, and refspecs to git itself. `ListRemotes` runs `git remote -v`, keeps only lines whose third field is `(fetch)`, deduplicates by name while preserving first-seen order, and always returns a non-nil slice (`[]RemoteInfo{}` when empty). Each entry is a `RemoteInfo{Name, URL}` pair. `RemoteAdd` validates non-blank name and url (else `fabrik: usage: fabrik sync remote add <name> <url>`) and runs `git remote add <name> <url>`. `defaultRemote` lists remotes, returns `ErrNoGitRemote` (`fabrik: no git remote (fabrik sync remote add origin <url>)`) when none exist, prefers `origin` when present, and otherwise picks the first remote in `git remote -v` order. Both the CLI and store surface `ErrNoGitRemote` unwrapped so `errors.Is` can match it; the sync commands return it directly without attempting pull or push.

| Situation | Detection | Behavior |
|---|---|---|
| No git remote configured | `len(remotes) == 0` in `defaultRemote` | Return `ErrNoGitRemote`; CLI prints the `remote add` hint |
| Multiple remotes, no `origin` | First entry in `ListRemotes` order | Use that first remote silently |
| Nothing to commit or push | `isNothingToCommitErr`, `ahead == 0`, `isUpToDate` | `Pushed: false, Commits: 0`; CLI prints `nothing to push` / `already up to date` |
| Upstream branch missing | Pull stderr contains `couldn't find remote ref` | Treat as success with `Pulled: false`; next push creates it |
| Merge conflict during pull | Pull stderr contains `conflict` / `automatic merge failed`, or leftover `listConflicts` non-empty | Return `Conflicts []string` paths plus a `sync pull` error; database merge is skipped or flagged until the user resolves the git merge and re-runs sync |
| Malformed snapshot line | `json.Unmarshal` fails or `rec.ID` blank | `ImportFile` aborts with `fabrik: import <path> line <n>: ...`; no partial `ImportRecords` runs from that file load |
| Divergent edits to same issue | Competing `updated_at` values | Newer timestamp wins wholesale; older field-level edits are discarded, deps and notes still union |
| Imported `blocks` edge | New triple with `kind == "blocks"` | `applyImportedBlock` flips `open` blocked issue to `blocked` when blocker is not `done`; missing endpoints keep the edge but skip the flip |

Practically, the conflict workflow is: run `fabrik sync` or `fabrik sync pull`; if it reports conflicts, resolve `.fabrik/export/issues.jsonl` with normal git mergetools (`git status` shows the paths from `Conflicts`), commit the resolution, then run `fabrik sync pull` again so `ImportFile` re-merges the resolved snapshot. Because export always rewrites the full file, a resolved merge commit re-exports cleanly on the next push. Operators scripting this should prefer `--json` and branch on `pulled`/`pushed`/`conflicts` rather than parsing the human sentences, and should ensure clocks are reasonably synchronized since issue arbitration depends on `updated_at` ordering with only a lexicographic fallback.

Sources: [cli/internal/issuestore/git_sync.go:L38-L91](cli/internal/issuestore/git_sync.go#L38-L91), [cli/internal/issuestore/git_sync.go:L162-L199](cli/internal/issuestore/git_sync.go#L162-L199), [cli/internal/issuestore/sync.go:L209-L237](cli/internal/issuestore/sync.go#L209-L237), [cli/cmd/fabrik/sync_cmd.go:L130-L177](cli/cmd/fabrik/sync_cmd.go#L130-L177)
