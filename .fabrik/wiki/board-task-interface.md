---
wiki_schema: 2
slug: board-task-interface
title: Board Task Interface
kind: topic
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - gui/frontend/src/features/board/board-model.tsx
    - gui/frontend/src/features/tasks/task-board.tsx
    - gui/frontend/src/lib/api/issues-memory.ts
    - cli/internal/issuestore/format.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Board Task Interface

This page covers how engineers and users work issues from Kanban lanes and task tables: lane mapping, in-place mutation, dependency editing, and build-queue previews. It is a child of [Issue Tracking](issue-tracking.md) and focuses on the presentation and mutation layer rather than storage internals. For the full create-to-close lifecycle, see [Managing Issues](managing-issues.md); for how those records replicate across machines, see [Git Issue Sync](git-issue-sync.md).

## Overview

The board task interface is where an issue stops being an abstract record and becomes daily work. A user sees seven lanes — Backlog, Ready, In Progress, In Review, Needs Testing, Blocked, Done — each with a count badge, an empty-state placeholder, and a stack of flat issue cards. Selecting a card highlights and selects it for the detail pane; right-click or the `⋯` button opens the same mutation menu; a small status pill appears on the card when a build job for that issue is running or has failed.

There are two closely related views over the same issue list. The generic board model in `board-model.tsx` defines lanes, filter chips, status/kind/priority dropdown options, and the `laneOfIssue(status, isReady)` mapping. The `TaskBoard` component in `task-board.tsx` renders a seven-column grid (`repeat(7, minmax(14.5rem, 1fr))`, minimum width `104rem`) and groups its `issues` prop by a task-specific classifier that also considers assignee and queue membership. Quick-add inputs at the top of the Backlog and Ready lanes let a user type a title and press Enter to create an issue directly in that lane. View mode (`list` versus `kanban`) and collapsed-lane sets persist locally so a returning user finds the board as they left it.

Mutation never edits the card in place as local state. Every change goes through the `issuesMemoryApi` object in `issues-memory.ts`: listing, showing detail, creating, transitioning status, updating fields, claiming and unclaiming, closing, adding a `blocks` dependency, and adding a comment. Mutating calls are wrapped so that after the backend promise resolves, subscribers are notified that issues changed for that repository and all lists and ready-sets refresh. Read-only text rendering for terminal users is handled by two functions in `format.go`: a one-line summary and a multi-section detail view showing parent, labels, reporter, body, acceptance criteria, children, blockers, blocking issues, and notes.

Sources: [gui/frontend/src/features/board/board-model.tsx:L19-L37](gui/frontend/src/features/board/board-model.tsx#L19-L37), [gui/frontend/src/features/tasks/task-board.tsx:L84-L139](gui/frontend/src/features/tasks/task-board.tsx#L84-L139), [gui/frontend/src/lib/api/issues-memory.ts:L56-L80](gui/frontend/src/lib/api/issues-memory.ts#L56-L80), [cli/internal/issuestore/format.go:L9-L15](cli/internal/issuestore/format.go#L9-L15)

## How it works

The data flow is deliberately one-directional: backend services own truth, the memory API normalizes it, lane helpers classify it, and presentational components render it and route user gestures back through the same API.

```mermaid
graph TD
  IssueService --> issuesMemoryApi
  issuesMemoryApi --> listIssues
  issuesMemoryApi --> readyIssues
  issuesMemoryApi --> showIssue
  listIssues --> TaskBoard
  readyIssues --> laneOfIssue
  showIssue --> PrintShowText
  TaskBoard --> laneIssues
  laneIssues --> taskLaneOf
  laneIssues --> compareIssues
  TaskBoard --> IssueCard
  IssueCard --> JobPill
  JobPill --> latestJobByIssueId
  TaskBoard --> TaskActionsButton
  TaskBoard --> TaskContextMenu
  TaskActionsButton --> transitionIssue
  TaskActionsButton --> updateIssue
  TaskActionsButton --> claimIssue
  TaskActionsButton --> closeIssue
  TaskContextMenu --> addDependency
  transitionIssue --> withIssuesChanged
  updateIssue --> withIssuesChanged
  addDependency --> withIssuesChanged
  withIssuesChanged --> notifyIssuesChanged
  PrintShowText --> Blockers
  PrintShowText --> Blocking
  PrintShowText --> Children
```

On load, a container calls `listIssues(repo)` to fetch normalized `Issue` records and `readyIssues(repo)` to fetch the list of IDs that currently have no open blockers. Those two inputs plus `queuedIds` (issues already placed in the build queue) and `latestJobByIssueId` (the most recent queue job per issue) are passed as props into `TaskBoard`. Inside `TaskBoard`, the `laneIssues(lane)` helper filters `props.issues` by the task classifier and sorts the result with `compareIssues`, so each lane renders in a stable priority-aware order with a live count. The generic `laneOfIssue(status, isReady)` helper performs the parallel job for the full board: explicit statuses map to explicit lanes, and any `open`-family status falls back to `ready` when `isReady` is true and to `backlog` otherwise.

Detail and text output take a different path. `showIssue(repo, id)` returns a normalized `IssueDetail` that carries nested `Children`, `Blockers`, `Blocking`, and `Notes` arrays in addition to the base `Issue` fields. `PrintShowText` renders that shape section by section — header line, parent, labels, reporter, title, body, acceptance, children, blocked-by, blocks, notes — printing `(none)` for any empty section so scripts and humans can rely on stable headings. `PrintIssueLine` renders the compact row used by lists: ID, left-justified 13-character status, `pN` priority, 7-character kind, title, and an optional `[label1,label2]` suffix.

The key design decision is that readiness is derived, not stored. No lane field is persisted on the issue; the lane is recomputed from `status` plus the derived ready-set on every render. That means a dependency edit that unblocks an issue automatically promotes it from Backlog to Ready without a second status write, and a transition to `blocked`, `in_review`, or `needs_testing` immediately moves it regardless of readiness.

Sources: [gui/frontend/src/lib/api/issues-memory.ts:L32-L80](gui/frontend/src/lib/api/issues-memory.ts#L32-L80), [gui/frontend/src/features/board/board-model.tsx:L227-L238](gui/frontend/src/features/board/board-model.tsx#L227-L238), [gui/frontend/src/features/tasks/task-board.tsx:L89-L118](gui/frontend/src/features/tasks/task-board.tsx#L89-L118), [cli/internal/issuestore/format.go:L17-L40](cli/internal/issuestore/format.go#L17-L40)

## Board lanes, filters, and classification

The board vocabulary is fixed in three exported constants. `LANES` defines the seven columns in display order, each with a `key`, human `label`, icon class, and dot color. `FILTERS` mirrors those keys plus an `all` chip for narrowing the board to one lane. `LANE_KEYS` is the canonical key tuple used for validation and persistence.

| Lane key | Label | Meaning |
|---|---|---|
| `backlog` | Backlog | New or not-yet-ready work; also the fallback for plain `open` when not ready |
| `ready` | Ready | `open` work whose blockers are all closed |
| `wip` | In Progress | `active`, `in_progress`, or `wip` status, or claimed work in the task view |
| `review` | In Review | `in_review` status |
| `testing` | Needs Testing | `needs_testing` status |
| `blocked` | Blocked | Explicit `blocked` status |
| `done` | Done | `done`, `closed`, or `cancelled` terminal states |

`laneOfIssue` implements that table with case-insensitive matching. Terminal states are checked first, then `blocked`, `in_review`, `needs_testing`, the in-progress family, and literal `backlog`. Only at the end does it consult `isReady`: `open` and unknown statuses become `ready` when the ID appears in the ready-set and `backlog` otherwise. This ordering matters because it lets an explicit workflow status override derived readiness — a ready issue that moves to `in_review` leaves the Ready lane even though it is still technically unblocked.

The task table uses the same seven labels but classifies with more inputs. Its `laneIssues` helper calls the task classifier with four arguments per issue: `issue.status`, `issue.assignee`, whether `queuedIds` contains the ID, and whether `readyIds` contains the ID. The practical effect is that assignment and queue membership can pull an issue out of Backlog/Ready into a working lane, matching how agent operators scan for claimable versus already-dispatched work. Within each lane, `compareIssues` provides the ordering so P0 items surface above P4 items without manual sorting.

Filtering, tiering, and view persistence sit alongside classification. `tierOfKind` maps `epic`, `feature`, and `bug` to the `human` (product) tier and everything else to the `agent` tier, which is how the `TierFilter` (`all` plus the tier union) separates product planning from agent-executable tasks. `BoardViewMode` is either `list` or `kanban`, loaded with a default of `kanban` and saved under a dedicated storage key. Collapsed lanes persist as a versioned array validated against the seven-key enum, with a legacy fallback that filters any stored strings through `LANE_KEYS` so old or hand-edited values cannot break the layout.

Sources: [gui/frontend/src/features/board/board-model.tsx:L19-L64](gui/frontend/src/features/board/board-model.tsx#L19-L64), [gui/frontend/src/features/board/board-model.tsx:L93-L101](gui/frontend/src/features/board/board-model.tsx#L93-L101), [gui/frontend/src/features/board/board-model.tsx:L187-L238](gui/frontend/src/features/board/board-model.tsx#L187-L238), [gui/frontend/src/features/tasks/task-board.tsx:L89-L100](gui/frontend/src/features/tasks/task-board.tsx#L89-L100)

## How board and task views mutate issues

Both views are thin over `issuesMemoryApi`. They do not maintain a writable copy of the issue; they invoke an API method and rely on the `withIssuesChanged` wrapper to broadcast a refresh once the backend confirms the write.

| Operation | API method | What the user does |
|---|---|---|
| Quick create | `createIssue(repo, input)` | Types a title into the Backlog (`+ Quick feature/idea (Enter)…`) or Ready (`+ Quick agent task (Enter)…`) input and submits |
| Full create | `createIssue(repo, input)` with `body`, `acceptance`, `kind`, `priority`, `status`, `parent_id`, `labels`, `reporter` | Uses the create dialog; `parent_id` attaches hierarchy at birth |
| Move lane | `transitionIssue(repo, id, status, { note, by, force })` | Picks a status from the context or `⋯` menu; drag or menu maps to a status string |
| Edit fields | `updateIssue(repo, id, input)` with `title`, `body`, `acceptance`, `priority`, `kind`, `status`, `parent_id` / `clear_parent`, `labels`, `assignee` / `clear_assignee`, `reporter` | Edits title, description, acceptance, priority, kind, labels, parent, or assignee |
| Claim / unclaim | `claimIssue(repo, id, by, force)` / `unclaimIssue(repo, id, by, force)` | Takes or releases ownership before starting work |
| Finish | `closeIssue(repo, id, reason, { by, force })` | Closes with a reason string that becomes part of history |
| Discuss | `addComment(repo, id, body)` | Appends a note without changing status |
| Depend | `addDependency(repo, blocked, blocker, kind)` | Declares that one issue blocks another; `kind` defaults to `blocks` |

In `TaskBoard`, the wiring is explicit in props and local signals. `quickBacklog` and `quickReady` hold the two inline input values, `quickBusy` guards against double-submit while the `onQuickCreate(lane, title)` promise is in flight, and `submitQuick` trims the title, awaits the callback, then clears only the submitted field. Card-level actions come from the injected `actions: TaskTableActions` object, rendered twice per card: once as a compact `TaskActionsButton` in the card trailing area (dimmed until hover or focus via the `opacity-45 group-hover:opacity-100` treatment) and once as the full `TaskContextMenu` on right-click. Both receive the same `issue`, `hasBoard`, `latestJob`, and `linkedThought` context so the menu and the button can never disagree about what is allowed. Selection is split into `onSelect` (persistent selection for the detail pane) and `onHighlight` (transient highlight on right-click), which is why opening a context menu highlights without stealing selection.

Dropdown values are constrained by exported option lists so the UI cannot send a misspelled status. `ISSUE_STATUS_OPTIONS` offers Backlog, Open (Ready), In Progress, In Review, Needs Testing, Blocked, Done, and Cancelled, mapping to the stored values `backlog`, `open`, `active`, `in_review`, `needs_testing`, `blocked`, `done`, `cancelled`. `ISSUE_KIND_OPTIONS` offers Task, Chore, Bug, Feature, and Epic with the product versus agent grouping noted in the label (`Task (Agent)`, `Bug (Product)`, and so on). `ISSUE_PRIORITY_OPTIONS` offers `0` through `4` labeled P0 Critical through P4 Backlog. Parsing helpers enforce the same domain on the way back in: unknown kinds fall back to `task`, unknown statuses to `open`, unknown priorities to `2`, and label input is split on commas, trimmed, lowercased, deduplicated, and stripped of empties.

Sources: [gui/frontend/src/lib/api/issues-memory.ts:L82-L199](gui/frontend/src/lib/api/issues-memory.ts#L82-L199), [gui/frontend/src/features/tasks/task-board.tsx:L20-L34](gui/frontend/src/features/tasks/task-board.tsx#L20-L34), [gui/frontend/src/features/tasks/task-board.tsx:L102-L174](gui/frontend/src/features/tasks/task-board.tsx#L102-L174), [gui/frontend/src/features/board/board-model.tsx:L66-L91](gui/frontend/src/features/board/board-model.tsx#L66-L91)

## Dependencies and hierarchy

Dependencies answer two questions the board must make obvious: what is stopping this issue, and what will this issue unblock. Hierarchy answers a third: what is the parent or child breakdown of this piece of work. The code keeps those concepts separate — `parent_id` and `children` for decomposition, blocker/blocking edges for ordering — and surfaces both in the same detail view.

Creating a dependency is a single call: `addDependency(repo, blocked, blocker, kind)` with `kind` defaulting to `blocks`. The first argument is the waiting issue, the second is the prerequisite. Like all mutations it runs inside `withIssuesChanged`, so the ready-set recomputes immediately after the edge is written. Removing or closing the blocker is what flips the waiting issue from Backlog to Ready on the next render, with no extra transition needed unless the team also wants an explicit status change.

Visualizing the graph happens in two places. In the terminal, `PrintShowText` prints three distinct sections after the body and acceptance text. `Children:` lists each child as `ID  STATUS  pN  KIND  TITLE`. `Blocked by:` lists each prerequisite as `ID  STATUS  TITLE`. `Blocks:` lists each dependent in the same `ID  STATUS  TITLE` shape. Each section prints `(none)` when empty, so a user can distinguish at a glance between an issue with no dependencies and one whose dependency data failed to load. The header of the same view shows `Parent: <id>` when `ParentID` is set, plus `Labels:` and `Reporter:` lines only when those fields are non-empty.

In the GUI, dependency state is ambient rather than drawn as graph edges. An issue whose ID is absent from `readyIds` stays in Backlog even if its status is `open`; the card itself does not need a lock icon because the lane placement is the signal. `showIssue` backs the detail pane with the same `Blockers`, `Blocking`, `Children`, and `Notes` arrays the terminal prints, so reviewers can confirm ordering constraints before claiming or queueing. Parent edits go through `updateIssue` with either a new `parent_id` or `clear_parent`, which keeps reparenting an ordinary field update rather than a special workflow action.

A concrete example helps. Suppose `f-104` (ship login) is blocked by `f-101` (migrate auth tables). The text view shows `Blocked by:` containing `f-101  active  Migrate auth tables`, and the board keeps `f-104` in Backlog despite its `open` status because `f-104` is missing from `readyIds`. Closing `f-101` removes that edge from the ready computation, `readyIssues` starts returning `f-104`, and the card moves to Ready. If `f-104` instead had status `blocked` explicitly, it would render in the Blocked lane rather than Backlog, signaling that a human triaged it as stuck rather than merely waiting.

Sources: [gui/frontend/src/lib/api/issues-memory.ts:L73-L80](gui/frontend/src/lib/api/issues-memory.ts#L73-L80), [gui/frontend/src/lib/api/issues-memory.ts:L183-L195](gui/frontend/src/lib/api/issues-memory.ts#L183-L195), [cli/internal/issuestore/format.go:L17-L65](cli/internal/issuestore/format.go#L17-L65), [gui/frontend/src/features/board/board-model.tsx:L227-L238](gui/frontend/src/features/board/board-model.tsx#L227-L238)

## Build queue previews

The `JobPill` is the bridge between issue tracking and execution. `TaskBoard` receives `latestJobByIssueId`, a map from issue ID to the most recent queue job for that issue, and resolves it per card alongside the linked thought. When a job exists and its status is `running`, `failed`, or `error`, the card shows a small pill labeled with that status; jobs in any other state render nothing, keeping healthy or queued-but-idle cards visually quiet.

The pill is intentionally minimal and safe inside a draggable card. It stops pointer-down propagation so a click on the pill does not start a drag, stops click propagation so it does not toggle selection, and then invokes `onOpenJob(job.id)` to jump to that build in the Tracker view. Its tooltip and accessible name both read `Open <kind> build (<status>) in Tracker`, for example `Open build build (failed) in Tracker`. Styling comes from `jobPillClass`: running jobs use success tones, failed or error jobs use danger tones, and any other status that ever becomes visible falls back to a muted panel treatment with a foreground hover.

| Component | Location | Responsibility |
|---|---|---|
| `TaskBoard` | `gui/frontend/src/features/tasks/task-board.tsx` | Groups issues into seven lanes, sorts with `compareIssues`, wires quick-create, selection, jobs, and thoughts |
| `JobPill` | `gui/frontend/src/features/tasks/task-board.tsx` | Previews the latest build job per issue; visible only for `running`, `failed`, `error`; opens the job in Tracker |
| `IssueCard` | `gui/frontend/src/features/board/issue-card` (used by `TaskBoard`) | Renders the card surface, selection state, readiness, and trailing controls |
| `TaskActionsButton` / `TaskContextMenu` | `gui/frontend/src/features/tasks/task-action-menu` (used by `TaskBoard`) | Exposes the shared `TaskTableActions` mutations in the `⋯` button and right-click menu |
| `issuesMemoryApi` | `gui/frontend/src/lib/api/issues-memory.ts` | Normalizes backend results and broadcasts `notifyIssuesChanged` after every mutation |

For operators, the pattern to learn is: lane tells you schedulability, pill tells you execution health. A Ready card with no pill is claimable. A card with a green `running` pill is already dispatched — opening the pill shows live progress instead of claiming duplicate work. A card with a red `failed` or `error` pill needs triage of the job output before retry; the issue itself may still be Ready, but requeueing without reading the failure repeats it.

Sources: [gui/frontend/src/features/tasks/task-board.tsx:L36-L82](gui/frontend/src/features/tasks/task-board.tsx#L36-L82), [gui/frontend/src/features/tasks/task-board.tsx:L175-L211](gui/frontend/src/features/tasks/task-board.tsx#L175-L211), [gui/frontend/src/lib/api/issues-memory.ts:L32-L40](gui/frontend/src/lib/api/issues-memory.ts#L32-L40)

## Configuration and edge cases

Most board state is either derived or locally persisted, with explicit fallbacks for unexpected input. `loadViewMode` reads the view-mode key and returns `list` only when the stored string is exactly `list`, otherwise `kanban`; `saveViewMode` writes the chosen mode. `loadCollapsed` validates the stored array against the seven-key enum at version 2 and falls back to an empty array, while its legacy parser accepts any stored array and filters it through `LANE_KEYS`. The practical result is that clearing storage, upgrading versions, or hand-editing a stored value collapses nothing and selects Kanban rather than rendering a broken board.

Field parsing follows the same forgiving philosophy. `parseIssueKind` accepts only the five known kinds and returns `task` for anything else. `parseIssueStatus` accepts only the eight known statuses and returns `open` for anything else, which combined with `laneOfIssue` means a typoed status degrades to Backlog or Ready instead of vanishing. `parseIssuePriority` coerces with `Number(raw)` and returns `2` for non-numeric or out-of-range input. `parseLabelsInput` normalizes `Auth, UI, auth` to `["auth", "ui"]`, preserving first-seen order while dropping duplicates and blanks. `formatIssueStatusLabel` additionally aliases legacy or shorthand values — `in_progress`, `wip`, and `active` all display as In Progress, `closed` displays as Done — so older records and alternate writers still read sensibly.

Two edge cases deserve explicit attention. First, `cancelled` issues classify into the Done lane in `laneOfIssue`, so the Done column is really a terminal-states column; filtering for Done includes work that was abandoned, not just shipped. Second, `updateIssue` distinguishes between omitting a field (leave it unchanged) and explicitly clearing it (`clear_parent`, `clear_assignee`), so detaching a parent or unassigning an owner requires the clear flag rather than sending an empty string. Text output mirrors that precision: `PrintIssueLine` always shows labels in brackets only when labels exist, and `PrintShowText` prints `(none)` for empty body, acceptance, children, blockers, blocking, and notes sections rather than omitting headings.

Sources: [gui/frontend/src/features/board/board-model.tsx:L103-L185](gui/frontend/src/features/board/board-model.tsx#L103-L185), [gui/frontend/src/features/board/board-model.tsx:L187-L225](gui/frontend/src/features/board/board-model.tsx#L187-L225), [gui/frontend/src/lib/api/issues-memory.ts:L130-L156](gui/frontend/src/lib/api/issues-memory.ts#L130-L156), [cli/internal/issuestore/format.go:L66-L75](cli/internal/issuestore/format.go#L66-L75)
