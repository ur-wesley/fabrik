# Spec: Feature Build Integration Gantt View

## Problem
Fabrik already plans and executes dependency-ordered subtree builds (`cli/internal/scheduler/orchestrate.go`, `canvas_queue_jobs`, `SequentialQueue`), links build nodes onto the Canvas (`build_links.go`), and shows a live flat queue in `TrackerView`. However, there is **no time-axis Gantt view** for a single feature (`root` / `feature` / `spec` node) to inspect:
1. **Past execution**: completed, failed, cancelled, and cascade-blocked build/verify runs (`started_at` -> `finished_at`), archived descendants, retries (`RetryRun`), and pre-build lifecycle milestones (node creation, ACP chat spans, decision gate, rollup outcomes, issue claim/close).
2. **Present live execution**: active `running` jobs growing up to `now`, live token counts, and live streaming phase.
3. **Future planned schedule**: `queued` jobs serialized on the per-repo FIFO queue (including queue wait ahead on the same board/repo) and unqueued buildable `task` / `todo-draft` nodes projected via topological dependency order and historical median durations.

## Scope & Architecture

### 1. Backend Snapshot & Scheduling Engine (`cli/internal/scheduler/gantt.go`, `cli/canvasapi/gantt.go`, `gui/canvas_scheduler.go`)
- Add `BuildFeatureGantt(ctx, boardID, rootThoughtID string) (FeatureGanttSnapshot, error)` (exposed via `canvasapi.SchedulerFeatureGantt` -> `FabrikService.CanvasFeatureGantt`).
- **Subtree & Orphan Recovery**:
  - Collect all active + archived descendants from `rootThoughtID` over outgoing structural edges (`leads_to`, `implements`, `branch_of`, `blocks`) plus legacy reverse `implements` (`Task --implements--> Spec`) and attached `discuss`/`context` nodes via `rollup`/`context` edges.
  - Match `canvas_queue_jobs` by `thought_id` in subtree, `issue_id` in subtree, OR shared `run_id` touching the subtree (so deleted-thought jobs whose `thought_id` became `NULL` stay linked).
- **Duration Baseline & Clock-Skew Hardening**:
  - Compute median completed job duration per `kind` (`build`, `verify`) on the board, clamped to `[5s, 7200s]`, falling back to `60s` (`build`) / `30s` (`verify`).
  - Clamp `end >= start + 1s` on clock skew; render `cascadeFailRun` jobs (`started_at == nil && finished_at != nil`) as `instant_blocked` milestones with dependency link to the failing upstream job instead of invalid durations.
  - Never fail on virtual projects (empty `repo_path`), missing `issues.db`, or cyclic `blocks` edges (detect cycles, set `has_dependency_cycle: true` + `cycle_warning`, and fall back to creation/layout order).
- **FIFO Queue + Topological Projection & Critical Path**:
  - Account for queued jobs on the same board/repo ahead of this feature's queued jobs (`ahead_in_queue_count`, `ahead_estimated_sec`).
  - Project `queued` jobs sequentially after `max(now, runningEnd)` + upstream `depends_on_job_id`, then project unqueued buildable tasks (`status: "planned"`, `is_projected: true`) + trailing `verify`.
  - Compute longest-path `is_critical` flags, `critical_path_sec`, and `projected_finish_at`.
- **Lifecycle Milestones Track**:
  - Include deterministic timeline events for root/child creation, ACP chat session spans (`created_at` -> `last_turn_at || last_message_at`), decision timestamps, rollup outcomes, and linked issue lifecycle (`created_at`, `started_at`, `closed_at`).

### 2. Frontend Routing & Canvas Navigation (`types/canvas.ts`, `lib/canvas-route-search.ts`, `features/graph/`)
- Add `'gantt'` to `CanvasSub` and sync `view=gantt` <-> `sub: 'gantt'` in `canvas-route-search.ts` (`#/graph?repo=...&boardId=...&nodeId=<rootId>&view=gantt`).
- Add navigation entry points on:
  - `GraphCard` quick handles for `root` / `feature` / `spec` (and nodes with build jobs/children): **Gantt** (`i-mdi-chart-gantt`) button.
  - `NodeInspectorBody` action bar: **Build Gantt** button.
  - `GraphToolbar`: quick feature-Gantt selector / jump.
- Render `FeatureGanttView` inside `GraphView` when `appState.canvas.sub === 'gantt'`, with `<- Back to Canvas` breadcrumb and Feature Switcher dropdown.

### 3. Hardened Feature Gantt UI (`gui/frontend/src/features/graph/gantt/`)
- Pure client-side layout & projection helper (`gantt-model.ts` + `.test.ts`) for time-axis scaling, tick generation, live `now` expansion, grouping (`By Task` vs `By Run`), filtering (`Milestones`, `Planned`, `Archived`), and SVG dependency connector coordinates.
- `FeatureGanttView` (`feature-gantt-view.tsx`, `gantt-timeline.tsx`, `gantt-inspector.tsx`):
  - `DESIGN.md` compliant: `@theme inline` tokens only, `cn()`, `tnum` / `font-mono` for durations & timestamps, flat scroll lanes, `.chrome-toolbar` floating header.
  - Synchronized sticky left lane tree + horizontally scrollable time grid with sticky ruler, live pulsing `NOW` vertical cursor, and dependency arrows.
  - Live subscriptions to `canvas-queue-updated`, `canvas-queue-stream` (live tokens & phase on active bar), `fabrik:graph-changed`, and `fabrik:issues-changed` with request-sequence race protection.
  - Detail inspector panel for selected bar/milestone with 1-click actions: **Open in Tracker**, **Inspect Diff**, **Retry Run**, **Cancel Job**, **Build Subtree**, **Open Canvas Node**, **Open Issue**.

## Verification
- Go tests (`cli/internal/scheduler`, `cli/canvasapi`, `gui`): `go test ./...` and `go vet ./...`
- Wails bindings regeneration: `wails3 generate bindings -clean=true -ts -i` (in `gui`)
- Frontend checks (in `gui/frontend`): `bun test`, `bun run guard`, `bun run check`, `bun run build`
