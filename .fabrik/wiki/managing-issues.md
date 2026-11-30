---
wiki_schema: 2
slug: managing-issues
title: Managing Issues
kind: topic
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/cmd/fabrik/issue.go
    - cli/internal/issuestore/store_claim.go
    - cli/internal/issuestore/store_update.go
    - cli/internal/mcpserver/handlers_issue.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Managing Issues

This page covers the full issue lifecycle in `fabrik` — create, list, query ready work, show, claim, move, edit, note, link dependencies, unclaim, and close — from the CLI, MCP, and automation callers. For repository synchronization and export of these writes, see [Git Issue Sync](git-issue-sync.md). For how the same issues appear as cards and columns in the board UI, see [Board Task Interface](board-task-interface.md). For the broader store, schema, and sync model, see [Issue Tracking](issue-tracking.md).

## Overview

For the user, issues are small trackable units of work with an ID like `f-1a2b3c4d`, a title, body, acceptance criteria, priority `0-4`, kind, status, parent, labels, assignee, and reporter. You create one, find unblocked work with `ready`, claim it so it becomes `active` under your name, append notes while working, move it through review states, and close it; closing the blocker automatically reopens eligible dependents.

The CLI surface is all under `fabrik issue`:

```bash
fabrik issue create "Fix login retry" --body "## Context" --acceptance "- [ ] retry once" --kind task --status open --priority 2 --json
fabrik issue create "Crash on empty cart" --template bug --backlog --label checkout --reporter alice --json
fabrik issue list --status open --kind task --label checkout --parent f-abc12345 --assignee bob --tier agent --json
fabrik issue ready --json
fabrik issue show f-abc12345 --json
fabrik issue claim f-abc12345 --by bob --json
fabrik issue claim --by bob --json
fabrik issue unclaim f-abc12345 --by bob --force --json
fabrik issue move f-abc12345 in_review --by bob --note "ready for review" --force --json
fabrik issue status f-abc12345 active --by bob --json
fabrik issue edit f-abc12345 --title "New title" --body "New body" --priority 1 --kind bug --add-label urgent --remove-label stale --assignee bob --by bob --force --json
fabrik issue update f-abc12345 --clear-assignee --clear-parent --json
fabrik issue close f-abc12345 --reason "shipped in 1.4" --by bob --force --json
fabrik issue dep f-blocked01 f-blocker02 --kind blocks --json
fabrik issue note f-abc12345 "reproduced locally, working on fix" --json
```

There is no GUI widget, screen name, or config key defined in the files covered here; board rendering and controls belong to the companion board page, while these files own the CLI verbs, store methods, and MCP handlers. The MCP surface mirrors the CLI one tool-for-verb: `issue_create`, `issue_list`, `issue_ready`, `issue_show`, `issue_claim`, `issue_update`, `issue_transition`, `issue_close`, `issue_dep`, and `issue_note`. Every MCP input carries an optional `project_path` to select the repository; mutating calls additionally accept `actor` and, where ownership matters, `force`, and all writes publish through the same export path as the CLI.

Sources: [cli/cmd/fabrik/issue.go:L20-L37](cli/cmd/fabrik/issue.go#L20-L37), [cli/cmd/fabrik/issue.go:L222-L232](cli/cmd/fabrik/issue.go#L222-L232), [cli/internal/mcpserver/register.go:L54-L82](cli/internal/mcpserver/register.go#L54-L82)

## How it works

The store is the authority; the CLI and MCP layers are thin adapters over `issuestore.Store` methods. Both open the repository-local store, call one method, commit and publish, then print or return the resulting `Issue`, `IssueSlim` list, `Note`, or `DepResult`.

```mermaid
graph TD
  newIssueCmd["newIssueCmd<br/>cli/cmd/fabrik/issue.go"]
  newIssueClaimCmd["newIssueClaimCmd<br/>cli/cmd/fabrik/issue.go"]
  newIssueMoveCmd["newIssueMoveCmd<br/>cli/cmd/fabrik/issue.go"]
  handleIssueClaim["handleIssueClaim<br/>handlers_issue.go"]
  handleIssueTransition["handleIssueTransition<br/>handlers_issue.go"]
  handleIssueClose["handleIssueClose<br/>handlers_issue.go"]
  Store["Store<br/>issuestore"]
  Ready["Ready()"]
  Claim["Claim()"]
  ClaimNext["ClaimNext()"]
  Transition["Transition()"]
  CloseIssueBy["CloseIssueBy()"]
  Update["Update()"]
  Unclaim["Unclaim()"]
  ReclaimStaleActive["ReclaimStaleActive()"]
  unblockDependents["unblockDependents()"]
  firstIncompleteBlocker["firstIncompleteBlocker()"]

  newIssueCmd --> Store
  newIssueClaimCmd --> Claim
  newIssueMoveCmd --> Transition
  handleIssueClaim --> Claim
  handleIssueTransition --> Transition
  handleIssueClose --> CloseIssueBy
  ClaimNext --> Claim
  CloseIssueBy --> Transition
  Update --> Transition
  Claim --> firstIncompleteBlocker
  Claim --> ReclaimStaleActive
  Transition --> unblockDependents
  Claim --> Store
  Transition --> Store
```

`Store.Ready` runs a single ordered query over `issues` filtered by the shared `issueReadyWhere` predicate and returns rows ordered by `priority ASC, id ASC`, scanning each row with `scanIssueWithReady` and normalizing a nil slice to an empty slice. `Store.Claim` validates the `f-hex` ID, defaults an empty `by` to `fabrik`, rejects epics with an instruction to break them into tasks, rejects any current status other than `open` or `blocked`, and rejects non-ready rows by looking up the first incomplete `blocks` dependency. The winning update is a guarded `UPDATE issues SET status='active', assignee=?, started_at=?, updated_at=? WHERE id=? AND status='open'`; zero affected rows becomes `ErrClaimLost`, which is how concurrent claimants lose safely. `Store.Transition` is the general state machine: it validates the target status, validates the optional note as a close reason, enforces the assignee guard, optionally inserts a note in the same transaction via `insertNoteTx`, preserves or sets `started_at`, `assignee`, and `closed_at` with `sql.NullString` semantics, flips `blocked` dependents back to `open` when the target is `done`, commits with a message like `issue transition <id> <status>`, and returns both the refreshed issue and the new note ID. `Store.Update` handles field-only edits and delegates to `Transition` only when `status` actually changed; `Store.CloseIssueBy` is a thin wrapper that forces the target to `done`.

| Component | Location | Responsibility |
|---|---|---|
| `newIssueCmd`, `newIssue*Cmd` | `cli/cmd/fabrik/issue.go` | Parse flags/IDs, validate enums, call `Store`, publish, print text or `--json` |
| `Store`, `Ready`, `Claim`, `ClaimNext`, `Unclaim`, `CloseIssueBy` | `cli/internal/issuestore/store_claim.go` | Ready query, atomic claim/unclaim/close, stale reclaim, blocker lookups |
| `Transition`, `Update`, `insertNoteTx`, `checkAssigneeGuard` | `cli/internal/issuestore/store_update.go` | Guarded status machine, partial-field edits, audit notes, dependent unblocking |
| `handleIssue*`, `issue*In`, `issueSlimListOut` | `cli/internal/mcpserver/handlers_issue.go` | Map MCP JSON inputs to the same `Store` calls and `afterIssueWrite` publish |

Sources: [cli/internal/issuestore/store_claim.go:L11-L34](cli/internal/issuestore/store_claim.go#L11-L34), [cli/internal/issuestore/store_claim.go:L114-L179](cli/internal/issuestore/store_claim.go#L114-L179), [cli/internal/issuestore/store_update.go:L46-L126](cli/internal/issuestore/store_update.go#L46-L126)

## Finding ready work

Ready means claimable now: no incomplete `blocks` edge and a status the claim path accepts, sorted so the lowest numeric priority wins and ID breaks ties. `fabrik issue ready` takes no filter flags and prints one line per issue or a JSON array; it is the intended entry point for humans triaging and for agents polling for work. `fabrik issue list` is the complementary filtered view over `status`, `kind`, `label`, `parent`, `assignee`, and `tier`, where `tier` is restricted to `human` or `agent` and `status`/`kind` are validated against the known enums before the store is even opened. `fabrik issue show <id>` returns the full record including body, acceptance, notes, and dependency state for one validated `f-hex` ID.

In MCP the same three reads are `issue_ready` with only an optional `project_path`, `issue_list` with optional `status`, `kind`, `label`, `parent_id`, `assignee`, and `tier`, and `issue_show` with a required `id`. List and ready handlers deliberately wrap slices in `issueSlimListOut` with `issues` and `count` fields because strict clients reject top-level array output schemas; they also normalize nil to an empty slice. Under the hood both CLI and MCP call `ListFiltered` or `Ready` on the store opened for the resolved `project_path`, then map store errors through `mapStoreErr` on the MCP side or `StoreErr` and a friendly `fabrik: issue <id> not found` on the CLI side.

A typical loop is `fabrik issue ready --json` to pick the highest-priority candidate, `fabrik issue show f-<hex> --json` to read acceptance and blockers, then `fabrik issue claim` with or without an explicit ID. Omitting the ID claims the same first-ready row the ready query would return, which is why automation usually calls claim-next rather than parsing ready output and racing another worker.

Sources: [cli/cmd/fabrik/issue.go:L62-L115](cli/cmd/fabrik/issue.go#L62-L115), [cli/cmd/fabrik/issue.go:L425-L452](cli/cmd/fabrik/issue.go#L425-L452), [cli/internal/mcpserver/handlers_issue.go:L107-L135](cli/internal/mcpserver/handlers_issue.go#L107-L135), [cli/internal/mcpserver/handlers_issue.go:L230-L252](cli/internal/mcpserver/handlers_issue.go#L230-L252)

## Claiming, releasing, and reclaiming stale work

Claiming moves an issue from `open` to `active` and records who holds it. `fabrik issue claim [<id>] --by <name>` defaults `by` to `fabrik` when omitted; with no ID it delegates to `ClaimNext`, which first runs `ReclaimStaleActive` with the default TTL, selects `firstReadyID` in priority order, and then runs the normal `Claim` path. Explicit-ID claims validate the ID against `^f-[0-9a-f]{8,32}$` and the assignee string, load the current row, and fail fast if the kind is `epic`, if the status is anything other than `open` or `blocked`, or if the computed `Ready` flag is false. When not ready, the error names the first incomplete blocker found via `issue_deps` where `kind='blocks'` and blocker status is not `done`, falling back to any blocker ID or a generic blocked-status error so the caller knows what to unblock first. The `started_at` timestamp is preserved if already set, otherwise stamped with the claim time, and `assignee`, `updated_at`, and the in-memory `Ready=false` flag are updated together with the commit message `issue claim <id>`.

`Unclaim` is the inverse: it requires `active` status, checks that the releasing `by` matches the stored assignee unless `--force` is passed, and runs `UPDATE issues SET status='open', assignee=NULL` guarded by `WHERE status='active'` so a concurrent transition surfaces as `ErrClaimLost`. `ReclaimStaleActive` sweeps `active` rows whose `updated_at` is older than the TTL back to `open` with a cleared assignee and commits `issue reclaim stale active`; `ClaimNext` invokes it opportunistically so crashed or abandoned workers do not pin the queue forever. In MCP, `issue_claim` accepts an optional `id` plus optional `actor` and `project_path`, resolving the actor from the explicit field or the request context, calling `Claim`, and then running `afterIssueWrite` to publish the change.

| Action | Status change | Guard |
|---|---|---|
| `claim` / `ClaimNext` | `open` → `active`, set `assignee`, preserve or set `started_at` | Must be `open` or `blocked` plus ready; epics rejected; race yields `ErrClaimLost` |
| `unclaim` | `active` → `open`, clear `assignee` | Caller must equal assignee unless `force`; non-`active` rejected |
| `ReclaimStaleActive` | stale `active` → `open`, clear `assignee` | `updated_at` older than TTL, default TTL when non-positive |

Sources: [cli/internal/issuestore/store_claim.go:L72-L112](cli/internal/issuestore/store_claim.go#L72-L112), [cli/internal/issuestore/store_claim.go:L114-L214](cli/internal/issuestore/store_claim.go#L114-L214), [cli/cmd/fabrik/issue.go:L454-L528](cli/cmd/fabrik/issue.go#L454-L528), [cli/internal/mcpserver/handlers_issue.go:L137-L155](cli/internal/mcpserver/handlers_issue.go#L137-L155)

## Moving, editing, and closing

`fabrik issue move <id> <status>` with alias `status` is the explicit state machine step; `fabrik issue edit <id>` with alias `update` is the field editor that can also change status as a side effect. Valid statuses are `backlog`, `open`, `active`, `in_review`, `needs_testing`, `blocked`, `done`, and `cancelled`; valid kinds are `task`, `bug`, `feature`, `epic`, and `chore`. Move requires both a valid `f-hex` ID and a valid status string, accepts `--note`, `--by`, `--force`, and `--json`, and prints the updated one-line issue plus `note <n-id>` when a note was stored. Edit accepts `--title`, `--body`, `--acceptance`, `--priority`, `--kind`, `--status`, `--parent`, `--label` for full replacement versus `--add-label`/`--remove-label` for merges via `mergeLabels`, `--assignee`, `--reporter`, `--clear-parent`, `--clear-assignee`, `--by`, and `--force`; only flags actually changed on the command line populate `UpdateInput`, except label adds/removes which first load the current labels and merge case-insensitively.

`Transition` implements the safety rules both commands share. `checkAssigneeGuard` does nothing unless the issue is currently `active` with a non-empty `by` and no `force`; otherwise a mismatched assignee yields `ErrNotAssignee`. The optional note is trimmed and validated as a close reason, then inserted with a fresh `n-` hash ID and sequence by `insertNoteTx` before the issue row is updated, so the audit trail and state change commit together. Moving to `active` without an assignee adopts `by` and stamps `started_at` if unset; moving to a terminal status stamps `closed_at` unless the row is already in that terminal status with a timestamp. When the target is `done`, `unblockDependents` scans `issue_deps` for rows where this issue is the blocker, and for each `blocked` dependent whose blockers are all now `done`, flips it to `open` and clears its `started_at`. `Update` validates each supplied field — title length, priority range, kind enum, parent existence and acyclicity via `parentWouldCycle`, label normalization, assignee format, reporter length — applies the field update, and if `status` differs from the current value delegates to `Transition` instead of committing directly.

`fabrik issue close <id> --reason "..." --by <name> --force` is a specialization of move: `CloseIssueBy` rejects an already-`done` issue and delegates to `Transition` with target `done`, storing the reason as the audit note and returning the same `CloseResult` shape with the refreshed issue and note ID. `CloseIssue` without an actor is the same call with empty `by` and no force. In MCP the equivalents are `issue_transition` with required `id` and `status` plus optional `note`, `actor`, `force`, `issue_update` with optional `title`, `body`, `acceptance`, `priority`, `kind`, `status`, `parent_id`, `clear_parent`, `labels`, `assignee`, `clear_assignee`, `reporter`, `actor`, `force`, and `issue_close` with required `id` plus optional `reason` and `force`.

Sources: [cli/internal/issuestore/store_update.go:L13-L42](cli/internal/issuestore/store_update.go#L13-L42), [cli/internal/issuestore/store_update.go:L46-L126](cli/internal/issuestore/store_update.go#L46-L126), [cli/internal/issuestore/store_update.go:L153-L279](cli/internal/issuestore/store_update.go#L153-L279), [cli/internal/issuestore/store_claim.go:L268-L284](cli/internal/issuestore/store_claim.go#L268-L284), [cli/cmd/fabrik/issue.go:L236-L278](cli/cmd/fabrik/issue.go#L236-L278), [cli/cmd/fabrik/issue.go:L530-L573](cli/cmd/fabrik/issue.go#L530-L573)

## Creating, noting, and linking

Creation defaults to `kind task`, `status open`, and `priority 2` unless overridden; `--backlog` is shorthand for initial status `backlog` when `--status` was not explicitly changed. `fabrik issue create <title>` joins all positional args into a trimmed title and accepts `--body`, `--acceptance`, `--priority`, `--kind`, `--status`, `--parent`, repeatable or comma-separated `--label`, `--reporter`, and `--template`. Templates fill in kind, status, body, and acceptance only when the caller did not set them: `bug` seeds a reproduce/expected/actual body in `backlog`, `feature` seeds problem/solution plus a checklist item, `epic` seeds goal/scope in `backlog`, and `task` seeds context/changes plus a checklist item. The store validates the parent link on create, and every successful write is followed by `PublishAfterSave` with mode `write` before the new line or JSON object is emitted.

Notes are append-only context: `fabrik issue note <id> <body...>` joins trailing args into the body, calls `Note`, and publishes with mode `note` rather than `write`. The text printer emits `<note-id> <issue-id> <created-at>` followed by the body; `--json` returns the note object. In MCP `issue_note` takes required `issue_id` and `body`, while `issue_create` takes required `title` plus optional `body`, `acceptance`, `priority`, `kind`, `status`, `parent_id`, `labels`, and `reporter`.

Dependencies express ordering without changing status directly. `fabrik issue dep <blocked> <blocker> --kind blocks|relates` validates both IDs, defaults `kind` to `blocks`, distinguishes a duplicate edge by printing `<blocker> already blocks <blocked>` and skipping publish versus `<blocker> blocks <blocked>` with publish on a fresh edge, and always prints the refreshed blocked issue. Only `blocks` edges affect readiness and unblocking: `firstIncompleteBlocker` and `allBlockersDone` filter on `kind='blocks'` and blocker status not equal to `done`, and `unblockDependents` only inspects `blocks` rows. In MCP `issue_dep` takes required `blocked_id` and `blocker_id` with the same default, returns a `DepResult` with the refreshed issue and an already-exists flag, and publishes only when the edge is new.

Sources: [cli/cmd/fabrik/issue.go:L117-L168](cli/cmd/fabrik/issue.go#L117-L168), [cli/cmd/fabrik/issue.go:L170-L234](cli/cmd/fabrik/issue.go#L170-L234), [cli/cmd/fabrik/issue.go:L575-L656](cli/cmd/fabrik/issue.go#L575-L656), [cli/internal/issuestore/store_claim.go:L36-L70](cli/internal/issuestore/store_claim.go#L36-L70), [cli/internal/issuestore/store_claim.go:L224-L266](cli/internal/issuestore/store_claim.go#L224-L266), [cli/internal/mcpserver/handlers_issue.go:L254-L314](cli/internal/mcpserver/handlers_issue.go#L254-L314)
