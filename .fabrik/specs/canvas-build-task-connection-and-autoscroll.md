# Spec: Canvas-Connected Builds, Task Tracking Sync & Live Terminal Auto-Scroll

## Problem
1. **Disconnected Execution Graph:** Enqueueing builds from Tracker, Tasks, Next, or Right Workbench Checks creates `canvas_queue_jobs` rows without creating or connecting corresponding nodes on the Canvas (`graph`) or linking a Fabrik issue (`issues.db`). Conversely, builds launched from Canvas nodes show only a transient running dot (`queueThoughts`) with no persistent Build node, finished/failed status, token telemetry, inspector history, or real-time event sync (`canvas-queue-updated`). Task Tracking (`TasksView`, `TaskTable`, `TaskBoard`, `IssueDetailModal`) only tracks coarse `queuedIds` without build/canvas links or live updates.
2. **Broken Live Terminal Auto-Scroll:** `AgentStreamConsole` relies on synchronous `element.scrollTop = element.scrollHeight` in a Solid `createEffect` watching `displayItems()`. Because DOM height updates asynchronously (`RichMarkdown`, step groups, `LiveActivityBar`), in-place stream chunks don't change array length, `first !== prevFirstId` misses switches cleanly, and large frame growth triggers false `isNearBottom = false` unpinning, the Live Terminal fails to tail incoming build output.

## Design Summary
1. **Backend Auto-Linking on Enqueue (`cli/internal/scheduler/queue.go`, `cli/canvasapi/scheduler.go`, `gui/canvas_scheduler.go`):**
   - When `Enqueue` persists a sequential `build` or `verify` job with a board + resolved repo:
     - Resolve/create a Fabrik issue if `IssueID` is empty (or reuse the source thought's `IssueID`), and link `sourceThought.IssueID` if missing.
     - Resolve a source Canvas thought if `ThoughtID == "" && IssueID != ""` via existing board match or `OpenIssueAsRoot`.
     - Create or reuse **one** Canvas node of `kind = "build"` connected from the source thought (`EdgeKindLeadsTo`), linked to the same `IssueID`, placed cleanly next to its parent in `canvas_layout`, and point `QueueJob.ThoughtID` at that Build node (or reuse directly when enqueued from a `build` node).
   - Include `ThoughtID` and `IssueID` on `CanvasQueueUpdatedEvent` (`wails3 generate bindings` for TS bindings if model/event fields change).
2. **Live Canvas Build & Task Integration (`frontend/src/features/graph/`):**
   - Pure helper `graph-build-links.ts` aggregates `CanvasQueueJob[]` + `Issue[]` onto both `build` cards and parent thoughts (`latestJob`, counts, live tokens, issue status).
   - `GraphView` subscribes to `canvas-queue-updated` & `canvas-queue-stream`, renders clickable **Issue** + **Build status/model/tokens** chips on `GraphCard`, highlights active build edges in `GraphEdgeLayer`, and adds a **Launched Builds** section in `GraphInspectorDrawer` with jump actions to Tracker & Issues.
3. **Live Task Tracking Sync (`frontend/src/features/tasks/`, `board/`, `tracker/`):**
   - `TasksView` subscribes to `canvas-queue-updated`, fetches board `thoughts` + `queueJobs`, passes build summaries & canvas links to `TaskTable`, `TaskBoard` / `IssueCard`, and `IssueDetailModal` / `DetailSidebar` (with 1-click jump to Graph node, jump to Tracker build, or Enqueue Build/Verify).
   - Make Issue & Thought badges in `TrackerView` / `BuildQueuePreview` clickable deep-links (`openEntity`).
4. **Live Terminal Auto-Scroll (`agent-stream-console.tsx`, `ghostty-surface.tsx`):**
   - Add `scrollKey?: string` + explicit `followTail` pin state, direction-aware `onScroll` (only un-pin when user actually scrolls upward), `ResizeObserver` on the inner stream list + `requestAnimationFrame` snap-to-bottom, and clear `Auto-scroll` / `Jump to bottom` controls. Pass `scrollKey={job().id}` from `TrackerView`.
