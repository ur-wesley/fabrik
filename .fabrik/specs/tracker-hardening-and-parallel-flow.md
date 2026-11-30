# Spec: Tracker Hardening, Task-Flow / Dependency Separation & Parallel Work

## Problem
The Tracker (Build Dashboard) and its backing scheduler (`cli/internal/scheduler`, `cli/internal/canvasstore`, `cli/canvasapi`, `gui/frontend/src/features/tracker`) currently conflate dependency graphs, batch flow, and execution concurrency, and parallel queue execution is disconnected:
1. `ParallelPool` (`cli/internal/scheduler/pool.go`) is never wired to `canvas_queue_jobs`; `Enqueue` rejects parallel kinds/lanes and `ProcessBoard` skips `discuss|thread|improve|drop-triage`.
2. `PlanAndEnqueueSubtreeBuild` (`orchestrate.go`) discards true DAG structure and forces a single linear `DependsOnJobID` chain, while `cascadeFailRun` fails every job sharing `run_id` regardless of dependency edges.
3. `ProcessBoard` snapshots `queuedCount` once (stranding mid-run enqueues), runs single-threaded even across independent repos, treats `CancelActiveJob` inside a batch as an upstream failure, and has no real board-level Pause/Resume.
4. `UpdateQueueJob` and `ReorderQueueJobs` lack transactional guards and dependency validation; `TrackerView` sorts by `(run_id, step_index, position)` while only mutating `position`, causing drag-and-drop snap-backs and zero visibility into dependencies/blockers.
5. `queue-store.ts` lacks board filtering and refresh sequence guards, and `WorkbenchChecksPanel` invokes blocking `canvasSchedulerProcessBoard`.

## Architecture & Scope
1. **Migration `017_queue_dag_and_parallel.sql` + Store Hardening (`canvasstore/loop_factory.go`)**:
   - Add `depends_on_job_ids_json`, `wave`, `fail_policy`, `isolation`, `worktree_path`, `blocked_by_job_id`.
   - Derive default lane from kind (`DefaultLaneForKind`), validate dependency DAG (no self/missing/cross-board/cycles), wrap mutations in SQLite transactions (`UpdateQueueJob`, `ClaimQueueJobForRun`, `CheckpointQueueJob`, `CancelQueueJobIfActive`, `ReorderQueueJobs`, dependency-safe `DeleteQueueJob`).
2. **DAG Planner, Dual-Lane & Worktree Execution (`cli/internal/scheduler`)**:
   - `PlanAndEnqueueSubtreeBuild`: preserve true multi-parent `DependsOnJobIDs`, wave indices, and leaf-joined trailing `verify`.
   - `BoardCoordinator` / `ProcessBoard`: dynamic dispatch loop with board-level Pause/Resume, wake-on-enqueue, per-`effectiveRepoPath` locking for `build|verify` (allowing multi-repo and opt-in `worktree` parallelism), `ParallelPool` (concurrency 4) for `discuss|thread|improve|drop-triage`, distinct cancel vs fail cascade, DAG-preserving `RetryRun`, startup orphan recovery, and shutdown cleanup.
3. **Wails Bindings & Frontend Stores (`cli/canvasapi`, `gui`, `stores/queue-store.ts`, `App.tsx`)**:
   - Expose Pause/Resume/BoardState RPCs, wire parallel executor (`executeQueueJob` read-only ACP for `discuss|thread`, `TriageDropItems` for `drop-triage`, `ScanImproveItems` for `improve`), add board-scoped event filtering and sequence-guarded coalesced refreshes in `queue-store.ts`, fix `WorkbenchChecksPanel` to use non-blocking `canvasSchedulerStartBoard`.
4. **Modular Tracker UI (`gui/frontend/src/features/tracker`)**:
   - Split into `tracker-model.ts` (+ tests), `sequential-queue-pane.tsx`, `parallel-workers-pane.tsx`, hardened `build-queue-preview.tsx`, `queue-progress-header.tsx`, and `tracker-view.tsx`.
   - Run-batch grouping, dependency/blocker chips, wave & worktree badges, working Pause/Resume, parallel enqueue/run controls, Gantt jump link, and consistent English copy.

## Verification
- `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`
- `cd gui && wails3 generate bindings -clean=true -ts -i && go test ./... && go vet ./...`
- `cd gui/frontend && bun test && bun run guard && bun run check && bun run build`
