---
wiki_schema: 2
slug: issue-tracking
title: Issue Tracking
kind: section
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/issuestore/store.go
    - cli/cmd/fabrik/issue.go
    - cli/internal/mcpserver/handlers_issue.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Issue Tracking

This page covers how `fabrik` tracks work as versioned SQLite issues with explicit dependencies, claim-based ownership, and history-preserving transitions. For everyday create, edit, move, claim, and close commands, see [Managing Issues](managing-issues.md). For snapshot export and git synchronization, see [Git Issue Sync](git-issue-sync.md). For how the same issues appear as board cards, see [Board Task Interface](board-task-interface.md). For where issue tracking sits in the whole system, see [System Architecture](architecture.md).

## Overview

Issue tracking is the coordination backbone of `fabrik`: every unit of work is an issue with an `f-` identifier, a title, body, acceptance criteria, status, priority `0-4`, kind, parent link, labels, assignee, reporter, and timestamps. Users meet it first through the CLI under `fabrik issue`, and second through MCP handlers that expose the same store to agents with an optional `project_path` selector.

Typical user flow starts with discovery, then claiming, then moving through review to done:

```bash
fabrik issue ready --json
fabrik issue list --status open --kind task --tier agent --json
fabrik issue show f-a1b2c3d4
fabrik issue show f-a1b2c3d4 --json
```

Creation defaults to `kind task`, `status open`, `priority 2`, and supports templates and backlog capture:

```bash
fabrik issue create "Fix retry backoff" --body "## Context" --acceptance "- [ ] retry capped" --priority 1 --kind task
fabrik issue create "Crash on empty config" --template bug --reporter alice
fabrik issue create "Search v2" --template feature --kind feature --backlog --label search,backend
fabrik issue create "Release 0.9" --template epic --kind epic --status backlog
```

Coordination uses claims and explicit workflow moves rather than free-form status edits:

```bash
fabrik issue claim f-a1b2c3d4 --by alice
fabrik issue claim --by worker-1
fabrik issue move f-a1b2c3d4 active --by alice --note "starting implementation"
fabrik issue move f-a1b2c3d4 in_review --by alice
fabrik issue unclaim f-a1b2c3d4 --by alice
fabrik issue unclaim f-a1b2c3d4 --by alice --force
fabrik issue close f-a1b2c3d4 --reason "shipped in 0.9" --by alice
fabrik issue close f-a1b2c3d4 --reason Done --force
```

Dependencies, hierarchy, notes, and edits complete the daily surface:

```bash
fabrik issue dep f-blocked01 f-blocker02
fabrik issue dep f-blocked01 f-blocker02 --kind blocks
fabrik issue dep f-blocked01 f-blocker02 --kind relates
fabrik issue edit f-a1b2c3d4 --title "New title" --priority 0 --add-label urgent --by alice
fabrik issue update f-a1b2c3d4 --status blocked --assignee bob --clear-parent
fabrik issue note f-a1b2c3d4 "Reproduced locally, working on fix"
fabrik issue list --parent f-a1b2c3d4 --label urgent --assignee alice --json
```

The same operations are available to agents through `cli/internal/mcpserver/handlers_issue.go`: `handleIssueList` with `issueListIn`, `handleIssueReady` with `issueReadyIn`, `handleIssueShow` with `issueShowIn`, `handleIssueCreate` with `issueCreateIn`, `handleIssueClaim` with `issueClaimIn` (`ID`, `Actor`, `ProjectPath`), `handleIssueTransition` with `issueTransitionIn`, `handleIssueUpdate` with `issueUpdateIn`, `handleIssueClose` with `issueCloseIn` (`ID`, `Reason`, `Force`), `handleIssueDep` with `issueDepIn` (`BlockedID`, `BlockerID`, `Kind`), and `handleIssueNote` with `issueNoteIn` (`IssueID`, `Body`). List and ready handlers return the slim wrapper `issueSlimListOut` with `Issues []IssueSlim` and `Count int` so strict MCP clients receive an object rather than a top-level array. Every handler opens the repo store with `openIssueStore(ctx, project_path)` and, for writes, calls `afterIssueWrite` to publish the change for sync.

Sources: [cli/cmd/fabrik/issue.go:L20-L37](cli/cmd/fabrik/issue.go#L20-L37), [cli/cmd/fabrik/issue.go:L62-L115](cli/cmd/fabrik/issue.go#L62-L115), [cli/cmd/fabrik/issue.go:L454-L528](cli/cmd/fabrik/issue.go#L454-L528), [cli/internal/mcpserver/handlers_issue.go:L60-L79](cli/internal/mcpserver/handlers_issue.go#L60-L79), [cli/internal/mcpserver/handlers_issue.go:L137-L172](cli/internal/mcpserver/handlers_issue.go#L137-L172)

## How it works

Underneath the CLI and MCP layers there is a single owner of truth: `issuestore.Store` backed by SQLite tables `issues`, `issue_deps`, and `issue_notes`. The CLI in `cli/cmd/fabrik/issue.go` parses flags, validates enums and `f-` identifiers with `issueIDRe`, opens the store with `openIssueStore`, calls one `Store` method, then calls `export.PublishAfterSave` via `publishIssueWrite` or `publishIssueNote`. The MCP layer in `cli/internal/mcpserver/handlers_issue.go` does the same but maps JSON inputs such as `issueCreateIn`, `issueUpdateIn`, and `issueDepIn` into `CreateInput`, `UpdateInput`, and `Dep` calls and funnels errors through `mapStoreErr`.

```mermaid
flowchart TB
  CLI["cli/cmd/fabrik/issue.go<br/>newIssueCmd / newIssueCreateCmd / newIssueClaimCmd / newIssueDepCmd"]
  MCP["cli/internal/mcpserver/handlers_issue.go<br/>handleIssueCreate / handleIssueClaim / handleIssueDep / handleIssueList"]
  Store["cli/internal/issuestore/store.go<br/>Store.Create / Store.Get / Store.Show / Store.ListFiltered / Store.Claim / Store.Dep"]
  SQL["SQLite<br/>issues / issue_deps / issue_notes"]
  Export["cli/internal/export<br/>PublishAfterSave"]
  Types["issuestore types<br/>Issue / IssueSlim / CreateInput / ListFilter / Note / Dep"]

  CLI --> Store
  MCP --> Store
  Store --> SQL
  Store --> Types
  CLI --> Export
  MCP --> Export
  Store -- "computeReady / enrichReady / issueReadySQL" --> SQL
```

`Store.Create` normalizes input with `normalizeCreateInput`, validates an optional `ParentID` with `Get`, allocates an identifier with `store.NewHashID("f-")`, stamps `nowRFC3339()` for `created_at` and `updated_at`, encodes labels with `encodeLabelsJSON`, sets `closed_at` immediately when `IsTerminalStatus` is true, inserts one row into `issues`, calls `Commit` with a message like `issue create f-...`, and returns an `Issue` with `Ready` precomputed as `open && kind != epic`. `Store.Get` reads one row with `scanIssue` and then calls `enrichReady`, while `Store.Show` starts from `Get` and hydrates the full graph with `loadBlockers`, `loadBlocking`, `loadChildren`, and `loadNotes`. `Store.ListFiltered` builds a single `SELECT ... issueReadySQL AS ready_flag FROM issues i` query with optional `status`, `kind`, `parent_id`, `assignee`, and `tier` clauses, orders by `priority ASC, id ASC`, scans with `scanIssueWithReady`, and applies case-insensitive label filtering in memory with `hasLabel`. `Store.CountIssues` runs two counts split on `status NOT IN ('done','cancelled')` versus `IN ('done','cancelled')`, which is how dashboards distinguish unfinished from finished work.

The key design decision is that readiness, hierarchy, and history are computed from relational data rather than stored as editable flags. Blockers come from `issue_deps` joined to `issues`, children come from `parent_id`, notes come from `issue_notes` ordered by `created_at, seq`, and `Ready` comes from `computeReady` or the shared `issueReadySQL` fragment. This keeps `fabrik issue ready`, `fabrik issue show`, and `fabrik issue list` consistent even while dependencies change underneath them.

Sources: [cli/internal/issuestore/store.go:L48-L67](cli/internal/issuestore/store.go#L48-L67), [cli/internal/issuestore/store.go:L91-L128](cli/internal/issuestore/store.go#L91-L128), [cli/internal/issuestore/store.go:L213-L262](cli/internal/issuestore/store.go#L213-L262), [cli/internal/issuestore/store.go:L280-L306](cli/internal/issuestore/store.go#L280-L306), [cli/cmd/fabrik/issue.go:L46-L60](cli/cmd/fabrik/issue.go#L46-L60)

## Lifecycle, statuses, and claims

An issue moves through a small, validated vocabulary: `backlog, open, active, in_review, needs_testing, blocked, done, cancelled`. The CLI enforces this in `newIssueListCmd`, `newIssueMoveCmd`, and template handling, while kinds are constrained to `task, bug, feature, epic, chore` and tiers to `human` versus `agent`. Creation templates in `applyCreateTemplate` encode team conventions without extra user typing: `bug` starts in `backlog` with a Steps to Reproduce skeleton, `feature` starts in `backlog` with Problem and Proposed Solution plus an empty acceptance checklist, `epic` starts in `backlog` with Goal and Scope, and `task` keeps `open` but seeds Context, Changes, and acceptance.

| Command pattern | Store / handler path | Effect |
|---|---|---|
| `issue create <title> --kind --status --parent --label --reporter --template` | `Store.Create` via `handleIssueCreate` | Allocates `f-` id, validates parent, writes `issues` row, commits, publishes |
| `issue move <id> <status> --by --note --force` / alias `issue status` | `Store.Transition` via `handleIssueTransition` | Validated status transition, optional note, ownership check unless `force` |
| `issue edit <id> --title --body --acceptance --priority --kind --status --parent --label --assignee` | `Store.Update` via `handleIssueUpdate` | Patch semantics driven by changed flags, label merge, clear-parent and clear-assignee switches |
| `issue claim [<id>] --by` | `Store.Claim` via `handleIssueClaim` | Assigns worker and moves toward `active`; empty id means claim-next ready work |
| `issue unclaim <id> --by --force` | `Store.Unclaim` | Releases `active` claim; `force` overrides assignee mismatch |
| `issue close <id> --reason --by --force` | `Store.CloseIssueBy` via `handleIssueClose` | Terminal transition to `done`, reason stored as note, `closed_at` stamped |
| `issue note <id> <body>` | `Store.Note` via `handleIssueNote` | Appends to `issue_notes` with globally allocated `seq` |

Claims are the anti-collision mechanism for humans and agents working from the same pool. `fabrik issue claim` without an identifier lets a worker ask for the next actionable item instead of scanning the list, while `fabrik issue claim f-... --by alice` pins a specific ticket. Moves and closes carry the same `by` plus `force` pattern: normally the active assignee must perform the transition, but `--force` or `Force: true` in `issueTransitionIn` and `issueCloseIn` allows an owner or automation to override. `fabrik issue close` also requires a non-empty `--reason` when the flag is supplied, and that reason becomes a durable note so future readers see why terminal state was chosen. `fabrik issue edit` distinguishes replace-all semantics for `--label` from additive `--add-label` and subtractive `--remove-label` by reading the current issue with `Get`, merging with `mergeLabels`, and then calling `Update`, which preserves labels not mentioned in the edit.

Sources: [cli/cmd/fabrik/issue.go:L117-L168](cli/cmd/fabrik/issue.go#L117-L168), [cli/cmd/fabrik/issue.go:L236-L278](cli/cmd/fabrik/issue.go#L236-L278), [cli/cmd/fabrik/issue.go:L295-L390](cli/cmd/fabrik/issue.go#L295-L390), [cli/cmd/fabrik/issue.go:L530-L573](cli/cmd/fabrik/issue.go#L530-L573), [cli/internal/mcpserver/handlers_issue.go:L25-L58](cli/internal/mcpserver/handlers_issue.go#L25-L58)

## Dependencies, parents, and readiness

Dependencies answer the second key question: how does `fabrik` prevent two workers from starting work in the wrong order. There are two orthogonal mechanisms. The first is hierarchy through `parent_id`: an epic or feature owns tasks and chores, `Store.Create` rejects unknown parents with `Get`, `Store.ListFiltered` can filter by `ParentID`, and `Store.Show` exposes the children through `loadChildren` ordered by priority. The second is ordering through `issue_deps`: `fabrik issue dep <blocked> <blocker>` records that the blocker must finish before the blocked issue is actionable. The dependency handler defaults an empty kind to `blocks`, supports `relates` as a non-blocking annotation, reports `AlreadyExists` idempotently instead of duplicating edges, and only publishes when a new edge was actually created.

Readiness is derived, not stored. The shared fragments `issueReadySQL` and `issueReadyWhere` define ready as `status = 'open' AND kind <> 'epic' AND NOT EXISTS (... issue_deps d JOIN issues b ... WHERE d.kind = 'blocks' AND b.status <> 'done')`. In other words, epics are never ready because they are containers, non-open issues are never ready because they are already in flight or finished, and an open task with even one unfinished `blocks` edge is not ready. `ListFiltered` embeds that `CASE` expression as `ready_flag` and scans it with `scanIssueWithReady`, `Get` plus `enrichReady` recomputes it for single reads through `computeReady`, and `Ready` returns only the subset where the predicate holds. `IssueDeps` dumps every edge as `Dep{BlockerID, BlockedID, Kind}` ordered by blocked, blocker, and kind, which is what graph views and impact analysis consume.

| Concept | Storage | Read path | Coordination meaning |
|---|---|---|---|
| Parent / child | `issues.parent_id` | `loadChildren`, `ListFilter.ParentID` | Decomposition; child inherits context but not readiness |
| Blocks | `issue_deps` with `kind='blocks'` | `loadBlockers`, `loadBlocking`, `issueReadySQL` | Blocked issue is hidden from `ready` until every blocker is `done` |
| Relates | `issue_deps` with `kind='relates'` | `IssueDeps`, `Show` refs | Informational link; never affects readiness |
| Ready flag | Computed, `Issue.Ready` | `computeReady`, `enrichReady`, `scanIssueWithReady` | Safe-to-claim signal for `issue ready` and `issue claim` |
| Full context | `issues` + deps + children + `issue_notes` | `Show` | Single call for detail view, unblock planning, and audit |

A concrete example makes the flow tangible. Suppose `f-task02` is blocked by `f-task01` via `fabrik issue dep f-task02 f-task01`. `fabrik issue ready` lists only `f-task01`. After `fabrik issue claim f-task01 --by alice`, `fabrik issue move f-task01 active --by alice`, and finally `fabrik issue close f-task01 --reason Done --by alice`, the `NOT EXISTS` subquery for `f-task02` becomes empty and `f-task02` appears in `ready` without any manual flag flip. If the link had been created with `--kind relates`, `f-task02` would have been ready all along because the readiness query filters on `d.kind = 'blocks'`.

Sources: [cli/internal/issuestore/store.go:L105-L128](cli/internal/issuestore/store.go#L105-L128), [cli/internal/issuestore/store.go:L308-L352](cli/internal/issuestore/store.go#L308-L352), [cli/internal/issuestore/store.go:L380-L402](cli/internal/issuestore/store.go#L380-L402), [cli/cmd/fabrik/issue.go:L575-L621](cli/cmd/fabrik/issue.go#L575-L621), [cli/internal/mcpserver/handlers_issue.go:L94-L99](cli/internal/mcpserver/handlers_issue.go#L94-L99)

## Storage, history, filtering, and counts

Issues live in SQLite as rows, not as loose files. `Store.Create` writes `id, title, body, acceptance, status, priority, kind, parent_id, labels, reporter, created_at, updated_at, closed_at` in one `INSERT`, where labels are a JSON array string produced by `encodeLabelsJSON` and read back by `parseLabelsJSON`, empty and `null` payloads normalize to no labels, and `nullableStr` turns empty database strings into absent pointers for `assignee`, `parent_id`, `reporter`, `started_at`, and `closed_at`. Identifiers match `^f-[0-9a-f]{8,32}$` and are generated by `store.NewHashID("f-")`, so they sort lexicographically, survive export, and are safe to paste into branch names and board cards. Timestamps use `nowRFC3339()` in UTC, `closed_at` is set at creation only for terminal input statuses via `IsTerminalStatus`, and `updated_at` advances on later mutations.

| Component | Location | Responsibility |
|---|---|---|
| `Store`, `Issue`, `IssueSlim`, `IssueRef` | `cli/internal/issuestore` | Row mapping, ready enrichment, slim projection for lists |
| `CreateInput`, `ListFilter`, `UpdateInput`, `DepResult` | `cli/internal/issuestore` | Validated inputs for create, filtered list, patch update, dep result |
| `Note`, `Dep` | `cli/internal/issuestore` | Note body plus timestamp; blocker and blocked pair plus kind |
| `scanIssue`, `scanIssueWithReady`, `hasLabel` | `cli/internal/issuestore/store.go` | Column scanning and in-memory label match |
| `loadRefs`, `loadNotes`, `nextSeq` | `cli/internal/issuestore/store.go` | Dependency refs, ordered notes, global note sequence allocation |
| `newIssueCmd`, `issueIDRe`, `mergeLabels` | `cli/cmd/fabrik/issue.go` | Subcommand tree, id validation, label add and remove merge |
| `openIssueStore`, `publishIssueWrite`, `publishIssueNote` | `cli/cmd/fabrik/issue.go` | Repo-rooted store open and post-write export publish |
| `handleIssue*`, `issue*In`, `issueSlimListOut` | `cli/internal/mcpserver/handlers_issue.go` | MCP surface with `project_path` scoping and object-wrapped lists |

History is append-only and queryable. `Store.Note` appends to `issue_notes` using `nextSeq` which allocates `MAX(seq)+1`, `IssueNotes` and `loadNotes` return notes ordered by `created_at, seq`, and `Show` bundles notes with blockers, blocking issues, and children so `fabrik issue show f-...` is a complete audit view. Every CLI write path calls `publishIssueWrite` or `publishIssueNote`, which delegate to `export.PublishAfterSave`, and every MCP write path calls `afterIssueWrite`; the store itself calls `Commit` after mutations. That two-step pattern — versioned SQLite write plus publish — is what lets [Git Issue Sync](git-issue-sync.md) reconstruct an `issues.jsonl` snapshot without re-reading user intent. Filtering supports the same model: `ListFiltered` accepts `status`, `kind`, `label`, `parent_id`, `assignee`, and `tier`, where `tier human` expands to `kind IN ('epic','feature','bug')` and `tier agent` expands to `kind IN ('task','chore')`, so human planning boards and agent work queues can share one store with different lenses. For large repos, `CountIssues` provides the unfinished versus done split with two indexed counts, and `List` remains a thin wrapper around `ListFiltered` for the common status-only case. For repository layout and contribution workflow around these files, see [Development Guide](development.md). For memory, graph, thinking, and generated documentation around issues, see [Persistent Memory](persistent-memory.md), [Code Graph](code-graph.md), [Thinking Canvas](thinking-canvas.md), [Generated Wiki](generated-wiki.md), and [Overview](index.md).

Sources: [cli/internal/issuestore/store.go:L14-L46](cli/internal/issuestore/store.go#L14-L46), [cli/internal/issuestore/store.go:L142-L202](cli/internal/issuestore/store.go#L142-L202), [cli/internal/issuestore/store.go:L354-L378](cli/internal/issuestore/store.go#L354-L378), [cli/internal/issuestore/store.go:L404-L412](cli/internal/issuestore/store.go#L404-L412), [cli/cmd/fabrik/issue.go:L623-L656](cli/cmd/fabrik/issue.go#L623-L656), [cli/internal/mcpserver/handlers_issue.go:L230-L278](cli/internal/mcpserver/handlers_issue.go#L230-L278)
