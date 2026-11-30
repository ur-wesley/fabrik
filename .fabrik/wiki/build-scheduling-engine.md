---
wiki_schema: 2
slug: build-scheduling-engine
title: Build Scheduling Engine
kind: subsystem
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/scheduler/build_links.go
    - cli/internal/scheduler/coordinator.go
    - cli/internal/scheduler/gantt_bars.go
    - cli/internal/scheduler/gantt_build.go
    - cli/internal/scheduler/gantt_critical.go
    - cli/internal/scheduler/gantt_tree.go
    - cli/internal/scheduler/gantt_types.go
    - cli/internal/scheduler/improve.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Build Scheduling Engine

This page explains how `fabrik` turns a board of thoughts and issues into an ordered build queue with a live Gantt projection and a follow-up improve pass. For persistent queue, thought, and issue tables, see [Store Landscape](store-landscape.md). For command wrappers around these operations, see [CLI Command Surface](cli-entry.md). For automation exposure, see [MCP Server Tools](mcp-server.md), and for the overall placement of the scheduler, see [System Architecture](architecture.md).

## Overview

For the user, the build scheduling engine answers three questions: what is queued or running right now, what will happen next and how long will it take, and what cleanup is worth doing after the build. A board can be paused and resumed without losing queued work, a whole feature subtree can be enqueued as one dependency-ordered batch ending in a verify job, and the same board can render a feature Gantt with past, live, queued, and planned bars plus milestones and a critical path. The improve pass then scans the linked repository for missing tests, leftover markers, risky secret handling, and slow paths, and promotes selected findings back onto the board as new work.

The verified surface in the required reading is Go, not command strings: `scheduler.EnqueueAuto`, `scheduler.PlanAndEnqueueSubtreeBuild`, `scheduler.PauseBoard`, `scheduler.ResumeBoard`, `scheduler.GetBoardQueueState`, `scheduler.CancelActiveJob`, `scheduler.RecoverOrphanedRunningJobs`, `scheduler.ShutdownAllActiveJobs`, `scheduler.BuildFeatureGantt`, `scheduler.ScanImproveItems`, and `scheduler.ImportImproveAsRoot`, exposed to the app layer as `canvasapi.SchedulerEnqueue`, `SchedulerPauseBoard`, `SchedulerResumeBoard`, `SchedulerGetBoardQueueState`, `SchedulerEnqueueSubtreeBuild`, `SchedulerFeatureGantt`, `SchedulerScanImprove`, and `SchedulerImportImprove`. No `cobra.Use` command string, GUI control ID, or MCP tool name is defined inside `cli/internal/scheduler/` itself; the only GUI contract verified here is that `FeatureGanttSnapshot` is the backend payload for `FeatureGanttView`. The queue vocabulary verified in code is `build` and `verify` on the sequential lane versus `thread`, `discuss`, `improve`, and `drop-triage` on the parallel lane, with job statuses `queued`, `running`, `done`, `failed`, `cancelled`, and the Gantt-only `planned` and `blocked_instant` states.

```go
state, _ := scheduler.GetBoardQueueState(ctx, boardID)
snap, _ := scheduler.BuildFeatureGantt(ctx, boardID, rootThoughtID)
items, _ := scheduler.ScanImproveItems(ctx, boardID, repoPath)
```

Sources: [cli/internal/scheduler/coordinator.go:L162-L193](cli/internal/scheduler/coordinator.go#L162-L193), [cli/internal/scheduler/gantt_types.go:L111-L136](cli/internal/scheduler/gantt_types.go#L111-L136), [cli/internal/scheduler/queue_worker.go:L148-L163](cli/internal/scheduler/queue_worker.go#L148-L163), [cli/internal/scheduler/pool.go:L12-L37](cli/internal/scheduler/pool.go#L12-L37)

## How it works

The scheduler is split into coordination state, enqueue planning, execution dispatch, Gantt projection, and improve scanning. `Coordinator` owns all in-memory runtime state so queue dispatch never relies on package-global maps directly: `activeCancels` plus `activeJobBoards` for live cancellation, `boardStates` for per-board `running` and `paused` flags with a buffered `wakeCh`, and `repoLocks` for per-repository exclusion. `SequentialQueue` owns the dispatch loop and delegates parallel work to `ParallelPool`. Gantt code never mutates the queue; it loads board data into `ganttData` and derives `FeatureGanttSnapshot` purely for display.

```mermaid
flowchart TD
  Coordinator --> SequentialQueue
  SequentialQueue --> EnqueueAuto
  EnqueueAuto --> Enqueue
  EnqueueAuto --> EnqueueParallel
  Enqueue --> ensureQueueBuildLinks
  PlanAndEnqueueSubtreeBuild --> Enqueue
  SequentialQueue --> ProcessBoard
  ProcessBoard --> partitionReadyJobs
  partitionReadyJobs --> dispatchParallelBatch
  partitionReadyJobs --> dispatchSequentialBatch
  ParallelPool --> dispatchParallelBatch
  BuildFeatureGantt --> buildFeatureGanttAt
  buildFeatureGanttAt --> appendExecutedBars
  buildFeatureGanttAt --> appendQueuedBars
  buildFeatureGanttAt --> appendPlannedBarsAndDeps
  buildFeatureGanttAt --> markCriticalPath
  ScanImproveItems --> ImportImproveAsRoot
  Coordinator --> GetBoardQueueState
  Coordinator --> PauseBoard
  Coordinator --> ResumeBoard
```

`NewCoordinator` allocates empty maps for cancels, boards, and repo locks, and the package keeps one `defaultCoordinator` used by `Enqueue`, `ProcessBoard`, pause, resume, recovery, and shutdown. `tryBeginBoardProcess` sets `running=true` under lock so only one `ProcessBoard` loop runs per board; late callers only `notifyBoard` and return. `notifyBoard` does a non-blocking send on `wakeCh`, so enqueue, pause, and resume wake a sleeping loop without blocking. `normalizeRepoKey` makes locking stable by trimming, absolutizing, cleaning, and lowercasing on Windows, falling back to `_default` for empty repos. `ProcessBoard` first recovers orphaned running jobs, then enters `runBoardLoop`: list jobs, partition ready jobs whose `DependsOnJobIDs` are all `done`, dispatch parallel work up to pool concurrency, dispatch at most one sequential worker per repo key, then wait on `workerDoneCh`, `wakeCh`, or context cancellation. Worktree-isolated jobs bypass the repo lock with a synthetic `wt:jobID` key.

Sources: [cli/internal/scheduler/coordinator.go:L21-L71](cli/internal/scheduler/coordinator.go#L21-L71), [cli/internal/scheduler/queue_worker.go:L16-L55](cli/internal/scheduler/queue_worker.go#L16-L55), [cli/internal/scheduler/queue_dispatch.go:L33-L128](cli/internal/scheduler/queue_dispatch.go#L33-L128), [cli/internal/scheduler/gantt_build.go:L271-L297](cli/internal/scheduler/gantt_build.go#L271-L297)

## Build links and coordination sequencing

Build links answer where each queue job belongs on the board. `ensureQueueBuildLinks` runs on every sequential `Enqueue` before the row is persisted. It first resolves the repository with `resolveBoardRepoPath`: an explicit `RepoPath` wins, otherwise the board's project `RepoPath` is used. If the job already carries a `ThoughtID`, the source thought is loaded and must belong to the same board; its linked `IssueID` is reused when the job has none, a new tracked issue is created for non-verify builds when the thought has no issue, missing titles are filled by `ResolveQueueJobTitle` from issue title then thought title then `Verify gates` or `Build ready work` plus repo label, and the thought-issue link is repaired if absent. If only `IssueID` is present, the code reuses an existing `build` thought reached by `leads_to` or `implements` edges, or any `build` thought already carrying that issue, or opens the issue as a root thought. Only when neither identifier resolves does it create a fresh `ThoughtKindBuild` node titled `Build` or `Verify` and place it to the right of the board.

`createTrackedIssueForBuild` deliberately skips `verify` jobs, requires an existing repository directory, opens the issue store, maps `root`, `feature`, or `spec` thoughts to a `feature` issue and everything else to a `task`, and returns an empty ID on any failure rather than failing the enqueue. `findReusableBuildThought` prefers edge-linked build children over issue-matched build thoughts, which keeps repeated builds of the same task from spawning duplicate lanes. `ResolveQueueJobTitle` and `EnrichQueueJobTitles` give the same treatment to historic rows with blank titles.

| Component | Location | Responsibility |
|---|---|---|
| `Coordinator` | `cli/internal/scheduler/coordinator.go` | Pause flags, active cancels, per-repo locks, board wakeups |
| `SequentialQueue` | `cli/internal/scheduler/queue_worker.go` | Dual-lane enqueue routing and `ProcessBoard` dispatch |
| `ParallelPool` | `cli/internal/scheduler/pool.go` | Bounded concurrency for `thread`, `discuss`, `improve`, `drop-triage` |
| `ensureQueueBuildLinks` | `cli/internal/scheduler/build_links.go` | Bind each build job to one source thought and one tracked issue |

`PlanAndEnqueueSubtreeBuild` is the batch counterpart. `prepareSubtreeEnqueue` collects the buildable subtree, loads existing jobs and issue dependencies, maps each thought to active versus done via `mapSubtreeThoughtQueueStates` including build-node indirection and closed issue states, filters out active and done thoughts, and fails with `all subtree tasks are already done or active` when nothing remains. `planBuildableDAG` preserves true multi-parent dependencies with wave numbers; `enqueueSubtreeBuildJobs` writes one `build` job per ordered thought with `DependsOnJobIDs` pointing at predecessor job IDs or already-active job IDs and shares one `cqr-` run ID. `enqueueSubtreeVerifyJob` joins all leaf jobs into a single trailing `verify` job at `maxBuildWave+1`, titled `Verify: <root title>` and linked to the root issue when present. If the ordered list is empty it still enqueues the verify job alone.

Sources: [cli/internal/scheduler/build_links.go:L163-L248](cli/internal/scheduler/build_links.go#L163-L248), [cli/internal/scheduler/orchestrate.go:L45-L71](cli/internal/scheduler/orchestrate.go#L45-L71), [cli/internal/scheduler/orchestrate.go:L259-L354](cli/internal/scheduler/orchestrate.go#L259-L354), [cli/internal/scheduler/queue_worker.go:L86-L163](cli/internal/scheduler/queue_worker.go#L86-L163)

## Gantt bars, trees and critical paths

`BuildFeatureGantt(ctx, boardID, rootThoughtID)` calls `buildFeatureGanttAt` with `time.Now().UTC()` and returns a `FeatureGanttSnapshot` containing `board_id`, `root_thought`, `available_roots`, `nodes`, `bars`, `milestones`, `dependencies`, `runs`, `estimated_build_sec`, `estimated_verify_sec`, `ahead_in_queue_count`, `ahead_estimated_sec`, `critical_path_sec`, `projected_finish_at`, `has_dependency_cycle`, `cycle_warning`, and `generated_at`. `loadGanttBoardData` validates the board, picks the root with `pickRootThought` preferring an explicit ID, then an unarchived `root`, `feature`, or `spec`, then any unarchived thought, then the first thought, and returns an empty snapshot with default estimates when the board has no thoughts. It then loads thoughts, edges, queue jobs with enriched titles, layout positions, outcomes, chat sessions, and issue data, and indexes the feature scope with `collectFeatureSubtree`, `indexSubtreeSets`, and `matchFeatureJobs`.

Trees are lanes. `collectFeatureSubtree` does a breadth-first walk from the root over `leads_to`, `implements`, `branch_of`, and `blocks` edges, follows `implements` backwards from buildable or build nodes, and attaches `rollup` and `context` neighbors as extra depth-plus-one nodes. `buildParent` collapses `ThoughtKindBuild` targets of `leads_to` or `implements` into their source lane so builds do not create duplicate lanes. `matchFeatureJobs` keeps jobs whose thought or issue is inside the subtree and expands by `RunID` so retries of the same run stay in the same feature view. `buildAvailableRoots` lists every `root`, `feature`, or `spec` candidate with archived entries sorted last. `initNodes` emits one `FeatureGanttNode` per traversed thought with `id`, `parent_id`, `kind`, `title`, `issue_id`, `archived`, `depth`, and `created_at`, plus synthetic `orphan:jobID` lanes when a job points outside the thought set.

Bars are time. Estimated durations come from `medianDurationByKind` over `done` jobs with valid `started_at` and `finished_at`, clamped to `5`–`7200` seconds with fallbacks `60` for build and `30` for verify and a `median` versus `fallback` source label. `appendExecutedBars` emits one bar per non-queued feature job: running jobs are marked `is_live` with `duration_source=running` and their end extended to at least `now+5s`, finished jobs use actual start and finish with clock-skew repair to at least one second, and a job with only a finish timestamp becomes an instant `blocked_instant` milestone. `appendQueuedBars` sorts board-wide sequential queued jobs by wave, step, position, creation, and ID, advances a cursor from the latest running end, counts jobs ahead of the feature as `aheadCount` and `aheadSec`, and honors `depends_on_job_id` by pushing start past the dependency end. Each bar carries `id`, `lane_id`, `title`, `kind`, `status`, `run_id`, `step_index`, `job_id`, `thought_id`, `issue_id`, `provider`, `model`, `start_at`, `end_at`, `duration_sec`, live, projected, milestone, critical, duration-source, token, diff, dependency, and archived flags.

Planned work and dependencies close the future. `topoSortTasksCycleSafe` merges Canvas `blocks` edges and issue `blocks` dependencies mapped through `issue_id` to thought lanes, emits a cycle-safe order with `blockerMap`, and on cycles picks the lowest layout-ordered remainder and records `Dependency cycle detected among tasks (...)`. `appendPlannedBarsAndDeps` skips lanes already done, running, or queued and issues already `done`, `closed`, or `verified`, then emits `planned:thoughtID` bars chained by `sequence` edges and blocker edges, plus one `planned-verify:rootID` bar depending on the last planned bar. `wireGanttDependencies` adds `depends_on` edges from explicit job dependencies and `blocks` edges between lane-final bars. `markCriticalPath` runs a start-time-ordered Kahn traversal with cycle fallback, computes longest-path distance as the sum of `duration_sec`, backtracks from the maximum through parent pointers, sets `is_critical` on bars and on dependencies whose both ends are critical, and returns `critical_path_sec` and the maximum `end_at` as `projected_finish_at`.

Milestones and runs explain the timeline. `buildLifecycleMilestones` emits `thought_created`, `decision`, `issue_created`, `issue_claimed`, `issue_closed`, `chat_session` matched by `thought_ids` or substring scope, and `outcome` rollups, sorted by start. `summarizeGanttRunSummary` groups bars by `run_id` into `adhoc`, `planned`, or real runs with `step_count`, `done_count`, `failed_count`, `running_count`, `queued_count`, `planned_count`, token sums, and status precedence `running` over `failed` over `queued` over `planned` over `done`.

Sources: [cli/internal/scheduler/gantt_tree.go:L161-L230](cli/internal/scheduler/gantt_tree.go#L161-L230), [cli/internal/scheduler/gantt_bars.go:L119-L213](cli/internal/scheduler/gantt_bars.go#L119-L213), [cli/internal/scheduler/gantt_critical.go:L13-L125](cli/internal/scheduler/gantt_critical.go#L13-L125), [cli/internal/scheduler/gantt_build.go:L119-L184](cli/internal/scheduler/gantt_build.go#L119-L184), [cli/internal/scheduler/gantt_types.go:L42-L92](cli/internal/scheduler/gantt_types.go#L42-L92)

## Improve pass

The improve pass runs after or beside builds to turn repository hygiene signals into board work. `ScanImproveItems` validates the board, normalizes the repository path, collects deterministic findings with `collectRepoImproveFindings`, and writes up to ten `canvas_improve_items` rows in `tests`, `security`, `tech-debt`, or `performance` categories with `open` status. `walkRecentGoFiles` skips `.git`, `node_modules`, `vendor`, `dist`, and `.fabrik`, ignores `_test.go` files, caps traversal at sixty files, sorts alphabetically, then stable-sorts git-diff files first so recent changes are scanned first. `scanGoFileForImprovements` skips files larger than one megabyte and applies four heuristics: no sibling `_test.go` suggests adding tests, `TODO`, `FIXME`, `XXX`, or `HACK` with its line number and snippet suggests tech-debt resolution, `password`, `secret`, `api_key`, `apikey`, `insecure`, or `os.Exec` suggests secret-handling review, and `time.Sleep`, more than four hundred lines, or `perf` suggests profiling. When nothing matches, two deterministic fallbacks are emitted for tech-debt review and test coverage so the pass never returns an empty silent result.

`ImportImproveAsRoot` materializes one finding. It reloads the improve item, rejects cross-board imports, builds the thought body from rationale plus `File:` plus a fenced code snippet, encodes `file_refs` as a single-element JSON path array, creates a `root` thought, places it with a default hint, and only then optionally creates a linked `task` issue. Issue creation requires a repository path from the call or the stored item and fails explicitly when absent; on success it links thought to issue, reloads the thought, and marks the item `imported` with `root_thought_id` and `issue_id`. Parallel improve queue jobs execute the same scan path: the parallel runner calls `ScanImproveItems` with the job board and repository, which is why `improve` is a parallel kind alongside `thread`, `discuss`, and `drop-triage` rather than a sequential build kind.

Sources: [cli/internal/scheduler/improve.go:L28-L97](cli/internal/scheduler/improve.go#L28-L97), [cli/internal/scheduler/improve.go:L126-L174](cli/internal/scheduler/improve.go#L126-L174), [cli/internal/scheduler/improve.go:L194-L265](cli/internal/scheduler/improve.go#L194-L265), [cli/internal/scheduler/pool.go:L12-L28](cli/internal/scheduler/pool.go#L12-L28)

## Configuration, pause semantics and edge cases

Coordination has no file-based tuning inside the required files; its configuration is the queue row itself: `kind`, `lane`, `isolation`, `fail_policy`, `wave`, `step_index`, `position`, `depends_on_job_id`, and `run_id`. `IsSequentialKind` accepts only `build` and `verify` on the `sequential` lane, while `IsParallelKind` accepts `thread`, `discuss`, `improve`, and `drop-triage` on the `parallel` lane with shared isolation. The parallel pool defaults to four slots when constructed with zero or through `NewSequentialQueue`, and sequential dispatch allows one active worker per normalized repository key unless the job requests worktree isolation. `GetBoardQueueState` returns `board_id`, `paused`, `running`, `running_count`, and `queued_count` by counting stored `running` and `queued` jobs plus the in-memory controller flag.

Pause, cancel, recovery, and shutdown cover the failure modes. `PauseBoard` requires a board ID and an existing board, sets `paused=true`, wakes the loop, and when `cancelActive` is true copies all active job IDs for that board under lock before cancelling them. `ResumeBoard` clears the flag and wakes the loop so queued work resumes without re-enqueue. `CancelActiveJob` returns false for blank or unknown IDs and otherwise invokes the stored cancel function. `RecoverOrphanedRunningJobs` lists globally running jobs, keeps only those absent from `activeCancels`, groups by board, and delegates to `recoverOrphanedRunning` to mark them failed and cascade blockers. `ShutdownAllActiveJobs` cancels every active handle, waits up to two seconds for graceful exit with twenty-five millisecond polls, then marks any lingering rows `cancelled: application shutdown` and returns the number cancelled. Common edge behavior includes archived thoughts and closed issues being excluded from planned bars, orphan jobs getting synthetic lanes instead of disappearing, dependency cycles falling back to creation order with `has_dependency_cycle` and `cycle_warning`, zero-duration executions repaired to one second, and running Gantt bars projected forward so live work never collapses to zero width.

Sources: [cli/internal/scheduler/coordinator.go:L140-L160](cli/internal/scheduler/coordinator.go#L140-L160), [cli/internal/scheduler/coordinator.go:L195-L269](cli/internal/scheduler/coordinator.go#L195-L269), [cli/internal/scheduler/coordinator.go:L271-L324](cli/internal/scheduler/coordinator.go#L271-L324), [cli/internal/scheduler/queue_dispatch.go:L136-L190](cli/internal/scheduler/queue_dispatch.go#L136-L190), [cli/internal/scheduler/gantt_tree.go:L264-L366](cli/internal/scheduler/gantt_tree.go#L264-L366)
