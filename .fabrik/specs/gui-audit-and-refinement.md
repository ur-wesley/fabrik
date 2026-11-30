# Fabrik GUI — Comprehensive Audit, Gap Analysis & Refinement Specification

> **Status:** `APPROVED — Landed in Fabrik (8 Epics, 35 Issues)`
> **Date:** 2026-11-24
> **Scope:** `gui/` (Go backend + SolidJS/Tailwind v4 frontend), `cli/canvasapi/`, `cli/internal/canvas*`, `cli/internal/scheduler/`, `cli/internal/sqlmigrate/sql/canvas/`
> **Standards Checked Against:** [`docs/CANVAS.md`](../../docs/CANVAS.md), [`DESIGN.md`](../../DESIGN.md), and the `solidjs-ui` skill (`SKILL.md` + `STYLEGUIDE.md`)

---

## Executive Summary & Baseline Diagnostics

A full codebase audit of the Fabrik Wails v3 + SolidJS desktop workbench against [`docs/CANVAS.md`](../../docs/CANVAS.md), [`DESIGN.md`](../../DESIGN.md), and `solidjs-ui` found:

1. **Broken Build/Quality Gates:** `bunx tsc --noEmit` fails with **64 non-test errors (103 total)**, `bunx oxlint --deny-warnings` fails with **7,102 errors and 20,857 warnings**, `gui` `go test ./...` panics in `TestParityGraphV3ParsesRealRepo`, and there are **0 `.test.tsx` Solid component tests** (no `bunfig.toml` / TSX test preload).
2. **Active Runtime Bugs & Silent Failures:** Broken Solid reactivity (`<Index>` eager signal read in `RichMarkdown`, non-reactive `Button`/`ToggleSwitch` wrappers, `<Show>` boolean callback bug in `EntityPreviewBody`, `LiveActivityBar` timer reset per token, `InteractiveQuestionCard` stuck on step 1, `MemoryView` frozen filters/search/CRUD, inverted zoom + full WebGL teardown on click in `Lookup`), plus Go concurrency/leak/Windows hazards (`SequentialQueue` repo lock recreated per call, broken thought `update` patches, missing `HideWindow: true` causing console flashes, leaked `opencode serve` daemons).
3. **Major Gaps vs `docs/CANVAS.md`:** Missing `constraint` card type across both Go store and TS types; missing AI/LLM logic behind Triage/Rollup/Improve (all deterministic heuristics/truncation or naive Go-only grep); unused `@tanstack/ai` / `@tanstack/ai-solid`; unvirtualized `AgentStreamConsole`; unused `ParallelPool`; missing Verify-to-Build fix-loop; missing `CanvasProjectTabs`, global OS hotkey, system tray, and native OS file drag-and-drop; 10-screen nav vs 6-tab spec (including an extra unspecified `FlowsView` with a largely stubbed `WorkflowEngine`).
4. **`solidjs-ui` & Architectural Smells:** 43 non-test frontend files > 400 LOC (36 > 500 LOC, led by `api.ts` at 3,833 and `graph-view.tsx` at 2,433), `FabrikService` god struct (207 exported methods including 4 internal lifecycle methods), dead `@utility tnum` CSS (16+ call sites), card-in-card nesting, overloaded click/dblclick targets, orphaned `features/board/`, and ~306 MB of compiled `.exe` binaries (`gui.exe` un-gitignored).

### Baseline Verification Results (Observed)

| Check | Command | Result | Details |
| --- | --- | --- | --- |
| **GUI Go Tests** | `cd gui && go test ./...` | **FAIL (PANIC)** | `TestParityGraphV3ParsesRealRepo` (`gui/service_test.go:141,149,151`): `expected c360 processes`, `expected impact depths`, panic `index out of range [0] with length 0`. |
| **GUI Go Vet** | `cd gui && go vet ./...` | **PASS** | Exit code 0. |
| **CLI Canvas & Scheduler Tests** | `cd cli && go test ./canvasapi/... ./internal/scheduler/... ./internal/canvas*` | **PASS** | `canvasapi`, `scheduler`, `canvasacp`, `canvasdecide`, `canvashandoff`, `canvaslink`, `canvaspromote`, `canvasstore`, `canvasthink` all passed. *(Full `cli/...` outside canvas/scheduler not run.)* |
| **Class Guard** | `cd gui/frontend && bun run guard` | **CLEAN** | `scripts/class-guard.ts src`: clean across 268 files. |
| **Frontend Unit Tests** | `cd gui/frontend && bun test` | **PASS (TS only)** | **227 pass, 0 fail** across 39 `.test.ts` files (`720 expect()`). **0 `.test.tsx` files** exist; no `bunfig.toml` / TSX preload. |
| **TypeScript Check** | `cd gui/frontend && bunx tsc --noEmit` | **FAIL** | **64 non-`bun:test` errors** (**103 total** including 39 `bun:test` missing-type errors). |
| **Oxlint Check** | `cd gui/frontend && bun run lint` | **BROKEN** | **7,102 errors, 20,857 warnings** across 270 files (577 rules). `eslint-plugin-solid` is not installed/configured. |
| **Vite Production Build** | `cd gui/frontend && bun run build` | **PASS (bloated)** | Built in 35.70s; emits **3.09 MB** (`884 kB` gzip) main bundle `index-*.js`, **1.46 MB** `elk.bundled-*.js`, unused Shiki grammars (`cpp`, `emacs-lisp`, `wolfram`), `cytoscape` (`441 kB`), and `> 500 kB` chunk warning. |

---

## 1. Broken & Potentially Non-Working Functionality

### 1.1 P0 — Frontend Crashes, Broken Flows & Silent Failures

1. **Runtime Crash on File Hover Preview (`src/components/entity-links/entity-preview-body.tsx:252-256`)**
   - `<Show when={fileDetail() !== null}>` omits `keyed` and expects `(detail) => <FileCodePreview detail={detail()} ... />`. Because `when` evaluates to `boolean`, `detail()` is `true` at runtime (`tsc` error TS2322). Clicking/hovering a file link crashes the preview body.
2. **Router Forward Navigation Type/Runtime Error (`src/context/app-context.tsx:622`)**
   - Calls `fabrikRouter.history.canGoForward()`, which does not exist on TanStack `RouterHistory` (`tsc` TS2339), breaking keyboard/UI forward navigation when invoked.
3. **Unkernel Sandbox Events Never Unwrapped (`src/lib/unkernel-runner.ts:70-71`)**
   - `Events.On(FLOW_EVENT_SANDBOX_EXEC, async (raw) => { const payload = raw as SandboxExecPayload; ... })` casts Wails `{ name, data }` directly instead of reading `raw.data`. `payload.step_id`, `config`, and `files` are `undefined`. `runUnkernelStep` (`39-63`) also ignores `payload.files` / `mount_paths` and leaks the 512 MiB VM instance.
4. **`MemoryView` Filters, Search, Repo-Switch & CRUD Never Refresh List (`src/features/memory/memory-view.tsx:42,179-181,431-450`, `memory-list.tsx:69-97`, `memory-infinite-scroll.ts:41-61`)**
   - `listRevision` getter is discarded (`const [, setListRevision] = createSignal(0)`) and never passed to `<MemoryList />`.
   - `createInfiniteScroll` fetches page 0 **once on mount** without tracking `props.repo`, `props.project`, `props.kind`, or `props.query`.
   - `IntersectionObserver` omits `root` (observes `window` instead of the `overflow-y-auto` pane at `memory-view.tsx:407`), and a failed fetch permanently wedges pagination (`last.content().length === 0`).
5. **`InteractiveQuestionCard` Wizard Stuck on Step 1 Forever (`src/features/chats/interactive-prompt-card.tsx:204-206`)**
   - `<Show when={activeField()}>{(fieldAccessor) => { const field = fieldAccessor(); ... }}` omits `keyed` and reads `fieldAccessor()` once at top level. Advancing steps updates the `2 / N` header counter while keeping step 0 inputs rendered.
6. **Streaming Markdown Broken at Existing Indices (`src/components/markdown/rich-markdown.tsx:150-158`)**
   - `<Index each={rendered()}>{(segment) => { const item = segment(); ... }}</Index>` evaluates `segment()` once outside a reactive tracking scope, freezing rendered segments during streaming updates.
7. **`Button` & `ToggleSwitch` Freeze Disabled/Wrapper State on Mount**
   - `src/components/ui/button.tsx:42-63`: Builds `const button = (<button ...>)` and executes `return disabledWithTitle() ? <span>{button}</span> : button` once outside reactive JSX.
   - `src/features/settings/provider-card.tsx:164-187`: `ToggleSwitch` branches on `local.disabled === true` outside JSX; lines `638-674` reuse a single `makeDefaultBtn` DOM node across both `Show` branches.
8. **`LiveActivityBar` Timer Resets to `0.0s` on Every Token (`src/components/agent-stream/live-activity-bar.tsx:74-87`)**
   - `createEffect` tracks `props.status.active`, reading a fresh `props.status` object on each chunk and resetting `startedAt = Date.now()` and `elapsedMs = 0` on every streamed token.
9. **`GraphView` Stale/Empty `repoPath()` Signal (`src/features/graph/graph-view.tsx:173,369-374,2072-2093`)**
   - `repoPath` is copied once into a local signal; when `local.boardId` is already set or repos switch, the effect at `2072` executes `void repo;` without calling `setRepoPath(repo)`. Breaks `enqueueBuild` (`1532`), `enqueueVerify` (`1559`), linked issue loading (`graph-inspector-drawer.tsx:313`), `FlowRunMenu` (`2112`), and `DiffFullscreenDialog` (`2537`).
10. **`Lookup` `GraphCanvas` Inverted Zoom & WebGL Destroy/Rebuild on Click (`src/features/lookup/graph-canvas.tsx:236,265-280,411,463-489,525`)**
    - `zoomIn` calls `zoomBy(0.8)` (calls `camera.zoomOut()`); `zoomOut` calls `zoomBy(1.25)` (calls `camera.zoomIn()`).
    - `createEffect` tracks `props.selectedId` & `props.highlightIds` and runs `teardown()` + `new Sigma(...)` on every node click, destroying WebGL and resetting the camera.
    - `refine` is never reset to `false`, re-running ForceAtlas2 on every click and ignoring subsequent clicks on the Refine button.
11. **`CommandPalette` `> drop: <text>` Filtered Out by `cmdk-solid` (`src/components/command-palette/command-palette.tsx:169-203`, `components/ui/command/command-dialog.tsx:21-30`)**
    - `CommandDialog` does not pass `shouldFilter={false}`. Typing `> drop: hello` fails `cmdk-solid` scoring against `value="drop-hello"` (`>` and `:` fail fuzzy match), hiding the quick-drop command.
12. **`constraint` Card Type Silently Corrupted to `note` (`src/types/canvas.ts:695-748`, `cli/internal/canvasstore/types.go:12-30,177-192`, `features/graph/graph-view.tsx:1413`)**
    - `constraint` is omitted from `LoopCardType`/`LOOP_CARD_TYPES`/`ALL_CARD_TYPES` and rejected by Go `NormalizeThoughtKind("constraint")`. Frontend `normalizeCardType('constraint')` returns `'note'`, and `handleNodeDrop` maps `constraint` drops to `'context'`.
13. **AI Auto-Sort Discards Suggestions During Drop → Next Handoff (`src/App.tsx:457-473`, `features/next/next-view.tsx:48`)**
    - `handleAutoSort` calls `api.canvasSchedulerTriage(bid)`, toasts the count, throws away `res.value`, and switches to `'next'`, where `suggestions()` initializes to `[]`.
14. **Build/Verify Jobs Enqueued from `Next`, `Tasks`, and `Graph` Verify Never Start Scheduler**
    - `features/next/next-view.tsx:334-348`, `features/tasks/tasks-view.tsx:532-546`, and `features/graph/graph-view.tsx:1558-1573` enqueue with `Status: 'queued'` without calling `api.canvasSchedulerStartBoard(board)`.
15. **`TasksView` Traps Open/Claimed Issues in `In Build-Queue` (`src/features/tasks/tasks-view.tsx:209`, `task-model.ts:54-60`)**
    - `queuedIds` collects `issue_id` from **all** jobs (including `done`, `failed`, `cancelled`) instead of active `queued`/`running` jobs only.
16. **`TriageList` & `TaskTable` Hijack `Ctrl+K` / `Cmd+K` (`src/features/next/triage-list.tsx:96-119`, `features/tasks/task-table.tsx:287-311`)**
    - `keydown` handlers check `event.key === 'k'` without guarding `!event.ctrlKey && !event.metaKey && !event.altKey` (and `TriageList` omits `[role="dialog"]` check), intercepting `Ctrl+K` and preventing the Command Palette from opening.
17. **`FooterBar` Drops `'k'` Suffix at >= 100k Tokens (`src/features/workspace/footer-bar.tsx:41-43`)**
    - `if (k >= 100) return Math.round(k).toString();` renders `142,000` tokens as `"142 tokens"` instead of `"142k tokens"`.
18. **`lib/api.ts` Broken HTTP Fallback, `null` Trap & DTO Drift (`src/lib/api.ts:285-305, 1608`)**
    - Line `305` falls back to non-existent Wails v2/custom route `POST /wails/service/FabrikService/${method}` (Wails v3 uses `POST /wails/runtime`).
    - Lines `285-299` throw `"${method} returned no data"` whenever a Go pointer-returning method returns `(nil, nil)` (e.g. `CanvasMostRecentProject`), tripping `isBindingServiceFailure`.
    - Mock `CanvasSchedulerEnqueueSubtreeBuild` reads `rawIn.RepoPath` (`tsc` TS2551; actual DTO field is `repo_path`).
    - Widespread TS contract drift against updated Go bindings (`DropItemInput` missing `ClearProject` in `App.tsx:60,357,421,444,574` & `next-view.tsx:370`; `QueueJobInput` missing `RunID`, `DependsOnJobID`, `StepIndex` in `workbench-checks-panel.tsx:140`, `next-view.tsx:334,442`, `tasks-view.tsx:532`, `tracker-view.tsx:567,599`, `graph-view.tsx:1558`; `CanvasProjectFile.source` missing in `chat-composer.tsx:427`; `ACPSession.updated_at` in `chats-types.test.ts:34`; `DropdownMenu.Trigger` in `flow-run-menu.tsx:39`; `QueueJob.step_index` & `jobs: null` in `tracker-view.tsx:555`).
19. **Dead / Unreachable Comparisons in Stream Helpers (`src/components/agent-stream/stream-coalescer.ts:461-468`, `work-summary.ts:267-270`)**
    - `stream-coalescer.ts:466` checks `s === 'cancelled' || s === 'canceled'` right after returning early at line `461` unless `s` is `'start' | 'running' | 'activity'` (`tsc` TS2367).
    - `work-summary.ts:267` type errors (`TS2367`/`TS2322`/`TS2366`) because `only` may be `undefined` when array indexing with `noUncheckedIndexedAccess: true`, and `summaryKindIconClass` lacks an exhaustive/fallback return for `tsc`.

---

### 1.2 P1 — Frontend Race Conditions, State Sync & Broken Interactions

- **Cross-Screen CustomEvent Races (`Ctrl+N` & Palette Issue Jump):** `context/app-context.tsx:484-489` + `App.tsx:332-337` (`fabrik:new-root`) and `App.tsx:600-603` (`fabrik:select-issue`) switch screen and immediately `dispatchEvent` before the target view (`GraphView` / `TasksView`) mounts, silently dropping the action when invoked from another tab.
- **`CommandPalette` `Spin up Discuss` Doesn't Refresh or Run Agent (`src/App.tsx:605-634`):** Creates a thought via `FabrikService.CanvasCreateThought` directly without updating `graph-store` / dispatching `fabrik:graph-changed` and without starting an ACP discuss session.
- **Chats View Races & Broken Slash Commands (`src/features/chats/`):**
  - `chats-view.tsx:248-321`: `handleSelect` never updates router `?sessionId=...`; mount resets `selectedSessionId(null)` wiping `initialSessionId` (flashing `rows[0]` history first) and double-fetches thread list.
  - `chat-center-pane.tsx:516-531, 873-889`: `loadHistory` & post-stream reload lack `sessionId() === target` checks — switching threads during a stream overwrites the active chat.
  - `chat-composer.tsx:277-297` + `chat-center-pane.tsx:1001-1044`: `/discuss <topic>` and `/spec <topic>` ignore `<topic>` and only start a plain chat session instead of spawning Graph `discuss`/`spec` nodes.
  - `chat-attachments.ts:64-96`: `parseAttachmentsJSON` omits `text_content`, dropping pasted text payloads on reload.
  - `chat-composer.tsx:598` & `chat-center-pane.tsx:362`: Hardcoded global `id="chats-composer-input"` collides between `ChatsView` and compact inspector/drawer composers.
  - `chat-mini-context.tsx:53-60, 88-127, 274-291`: Falls back to `nodes[0]` for any chat without `thoughtId` (showing wrong constraints/issue/files), renders linked issue as plain text instead of `EntityChip`, and never invalidates `fetchedBoardId` on `fabrik:graph-changed`.
- **Graph View Races & Broken Sub-Flows (`src/features/graph/`):**
  - `graph-view.tsx:1189-1192, 1916-1921`: Node drag `finish(true)` fires unawaited `canvasSetPosition` and immediately calls `emitGraphChanged()`, triggering `refreshBoard(board, true)` which snaps nodes back to stale DB coordinates.
  - `graph-view.tsx:1774-1829, 1888-1908`: `openRollup` double-fetches chat history, labels role as `user-0`, clears `rollupText('')` (never preloads outcome / AI summary), passes empty `sessionId: ''`, and reads `selectedThought()?.title` instead of `thoughtsById().get(id)?.title`.
  - `graph-inspector-drawer.tsx:294-351`: 4 async `createEffect`s (`canvasChatHistory`, `showIssue`, `canvasListOutcomes`, `canvasGetDecision`) lack staleness guards; `outcome()` is never cleared when switching to a thought without an outcome (line `338`).
  - `graph-inspector-drawer.tsx:565-567` vs `task-split-panel.tsx:246-249`: "Discuss split" drops the second `seedPrompt` argument.
  - `graph-view.tsx:2114` vs `graph-toolbar.tsx:207`: `FlowRunMenu` (`absolute top-2 right-2 z-20`) overlaps `GraphToolbar`'s right controls.
  - `graph-view.tsx:926-951`: `clearCanvasBoard` deletes only `visibleThoughts()` (leaving filtered/collapsed nodes orphaned) while deleting ALL `edges()`, with no Undo.
  - `elk-layout.ts:167-180`: `elkInit` caches a rejected promise forever if WebWorker load fails once.
- **Tracker & Improve State Bugs (`src/features/tracker/`, `src/features/improve/`):**
  - `tracker-view.tsx:351-353, 715-722` & `improve-view.tsx:238-240, 389-396`: When `local.boardId` is unset, `resolveBoard()` sets `autoBoardId`, triggering the `boardId()` effect which calls `clear*ForBoardSwitch()` -> `setAutoBoardId(null)` in a loop.
  - `App.tsx:90, 636-676`: Queue Pause is fake local state (`pausedBoardIds` `Set`); Resume calls blocking `canvasSchedulerProcessBoard` (also in `workbench-checks-panel.tsx:168`) instead of async `canvasSchedulerStartBoard`.
  - `tracker-view.tsx:208-221, 383-434, 436-445, 551-621`: DnD reorder snaps back for multi-run jobs because UI sorts by `(run_id, step_index, position)` while backend only updates `position`; dropping on non-queued rows sends non-queued IDs; `handleRunQueue` toasts success before calling API; `handleEnqueueBuild` creates unlinked blank jobs.
  - `improve-view.tsx:287-303, 607-642`: Re-clicking Adopt/Issue duplicates imports (`status === 'imported'` doesn't disable buttons); switching to `'graph'` omits `navigateCanvas` to focus the new root and doesn't emit `fabrik:graph-changed` / `FABRIK_ISSUES_CHANGED`.
- **DiffInspector & Right Workbench Sidebar (`src/components/diff-inspector/`, `src/components/right-sidebar/`):**
  - `right-workbench-sidebar.tsx:307-318` + `diff-inspector.tsx:87`: `defaultScope` is read only on mount, leaving `DiffInspector` stuck on stale scope when moving between Tracker jobs and working tree.
  - `pierre-file-diff.tsx:134,139` & `workbench-files-panel.tsx:117`: Cache keys use `.length`, serving stale diffs on equal-length edits.
  - `diff-inspector.tsx:678`: Blocks discarding deleted files (`doc.status !== 'D'`).
  - `workbench-checks-panel.tsx:38-57`: Hardcodes Fabrik's own repo checks (`cd cli && go test ./...`, `cd gui/frontend && bun test`, `bun run guard`) for **all** repositories.
- **Terminal & Ghostty (`src/features/terminal/ghostty-surface.tsx`, `src/stores/terminal-store.ts`):**
  - `ghostty-surface.tsx:199-214`: Awaits `api.terminalBuffer()` **before** `store.subscribeOutput()`, dropping PTY bytes emitted during the IPC roundtrip.
  - `terminal-store.ts:172, 669`: `setPlacement('right')` sets `dock.open = false`, causing `markTabUnread` to mark the active visible right-docked terminal unread on every output chunk. `createTab`/`splitTab`/`restartSession` (`373,416,569`) swallow errors without toasts.
- **Settings / Providers (`src/features/settings/providers-pane.tsx`):**
  - `providers-pane.tsx:710-782`: `onToggleModel`, `onSaveCli`, `onEnableAll`, `onDisableAll` read `config()` outside `persistAcp`, causing rapid edits to clobber each other; `saveTimeout` (`497-499`) toasts `'Timeout saved'` even on API failure.
- **Next & Tasks Bugs (`src/features/next/`, `src/features/tasks/`):**
  - `triage-model.ts:98-101`: `isReviewJob` filters `queued`/`running` instead of completed `done` builds awaiting Verify.
  - `triage-model.ts:135-145`: Priority sort (`136`) is overwritten 9 lines later (`145`) by `a.title.localeCompare(b.title)`.
  - `next-view.tsx:179-206`: `issueDetail` async fetch lacks an `id` staleness check; `restoreOutcome`/`restoreDrop` (`355-379`) re-insert deleted IDs into local state while DB creates new IDs; missing Wails live listeners.
  - `tasks-view.tsx:125-141, 228-229, 307-314, 477-493`: Triple-fetches issues on mount; silently drops `by` and `force` parameters from `IssueDetailModal`; `context/app-context.tsx:874-890` still dispatches `fabrik:board-nav` to deleted/unmounted `KanbanBoard`.
- **Router, URL & Persistence Sync (`src/router.tsx`, `src/lib/router-sync.tsx`, `src/features/lookup/lookup-view.tsx`):**
  - `router.tsx:22`: `/` redirects to `/next`, causing `RouterLocationSync` to override persisted `STORAGE_ACTIVE_SCREEN_KEY` (`DEFAULT_SCREEN = 'graph'`) on boot.
  - `router-sync.tsx:21-28, 35-57`: `withRouterSyncMuted` unmutes synchronously before async `fabrikRouter.navigate` finishes; `toggleDropDrawer` (`app-context.tsx:472-474`) never updates `?drop=`.
  - `lookup-view.tsx:107, 636-648`: Calls `window.history.replaceState` directly against hash routing and lacks `lookupSeq` staleness checks (`326-443`) on repo switch.
- **Drop & Notifications & Shortcuts Misc:**
  - `graph-view.tsx:127-143, 1384-1435`: Dragging a Drop card onto the Canvas creates a node without deleting/marking the Drop item sorted.
  - `drop-card.tsx:159-160`: Clicking/double-clicking triggers clipboard copy twice before entering edit mode.
  - `drop-scratchpad-drawer.tsx:224, 389-446`: `Clear` button shows whenever `items.length > 0` even with 0 unsorted items (`App.tsx:543` no-ops silently).
  - `alert-coordinator.ts:295-301`: Notification click navigates to `data.screen` but ignores `data.thread_id`.
  - `calm-sounds.ts:324-335`: Schedules Web Audio oscillators while `AudioContext` is `suspended` without awaiting `ctx.resume()`.
  - `App.tsx:75, 898-902`: `<CreateIssueModal open={createIssueOpen()} ...>` is unreachable dead code.
  - `project-setup-banner.tsx:34` + `app-context.tsx:944`: `initProject()` errors go to `state.error`, which is never rendered or toasted.
  - `lib/shortcuts.ts:7, 81, 88-96, 103`: Documents `Ctrl+R`/`F5` (unbound in `shortcuts.ts`, handled globally in `index.tsx`), omits `g then f`, and documents `[data-search-input]` in `HeaderBar` (missing on `Next`, `Graph`, `Tracker`, `Improve`).
  - Duplicate background fetching/polling: `App.tsx` runs its own `graph-store` alongside `GraphView`'s separate state; `HeaderBar:152` and `FooterBar:73` run separate `createStoreStatus` polling loops.

---

### 1.3 P0/P1 — Go Backend Bugs, Concurrency Races, Windows Issues, Leaks & Stubs

- **Broken Repo Concurrency Lock (`cli/canvasapi/scheduler.go:184-186` + `cli/internal/scheduler/queue.go:149-203`):**
  - `SchedulerProcessBoard` instantiates a new `SequentialQueue` (with a fresh empty `locks` map) on every call, completely defeating the 1-active-worker-per-repo guarantee across boards targeting the same repository.
  - `normalizeRepoKey` (`queue.go:185-191`) only calls `strings.TrimSpace` (no `filepath.Abs`/`Clean`/case folding on Windows).
- **Broken Thought `update` Patches (`cli/canvasapi/patch.go:62-70, 330-380`):**
  - `updatePayload` fields lack `omitempty`, yet `rawFieldPresent` marshals the struct and checks JSON key presence. `"title"` and `"body"` are always present: updating `body` or `kind` without `title` always fails (`title must not be empty`), and updating `title` without `body` silently overwrites `cur.Body` with `""`.
- **Windows Console Flashes & Broken Paths/Quoting:**
  - Only `gui/editor_windows.go:9-14` sets `HideWindow: true`. Missing across `gui/service.go:803,857,1486`, `git_diff.go:57,498`, `terminal.go:394`, `canvasacp/opencode_server.go:61`, `scheduler/loop_ops.go:622`, and `cli/internal/exec/exec.go`.
  - `ImportImproveAsRoot` (`cli/internal/scheduler/loop_ops.go:682-685`) hand-builds JSON string with Windows backslashes (`["cli\main.go"]`), failing `json.Valid` inside `canvasstore.CreateThought`.
  - `gui/editor.go:176-192, 220-221`: `cmd /C start "" <command>` breaks when `command` has args, and unquoted `{path}` substitution is fragile.
  - `cli/internal/canvasacp/cursor_launch.go:19-87`: Fragile regex lookup of `versions/<date>/node.exe` + `index.js` to bypass `cursor-agent.cmd` `%*` bug.
- **Data Races & `sync.Once` Poisoning:**
  - Unsynchronized `canvasEmit`, `notifier`, `mainWindow`, and `termManager()` lazy init in `gui/` across concurrent goroutines.
  - `opencode_server.go:67-70,76-78,85,106,136,144,161-170`: Concurrent `stderr` write/read and unlocked `cmd.ProcessState` reads.
  - `opencode.go:216,300-301,344`: Reads `a.opts` without `a.mu` lock during streaming.
  - `cursor.go:174`, `opencode.go:215`: Concurrent `Send` calls overwrite `active[handle.ID]` without cancelling the prior turn.
  - `canvasstore/db.go:19-74`: `sharedDBOnce.Do` captures first caller's `ctx`; an initial cancellation/failure permanently poisons `sharedDBErr`.
  - `canvasstore/loop_factory.go:981-988, 1207-1241`: `ReorderQueueJobs` & `CreateQueueJob` are non-transactional; multiple `Update*` helpers open nested DB connections while holding outer `releaseDB` defers (`thoughts.go:267`, `loop_factory.go:547,596,860,1177,1447`).
- **Subprocess, Daemon & Zombie Leaks:**
  - `OpenCodeAdapter.Close()` (`opencode.go:537-548`) is never wired to `cli/canvasapi` or `gui/main.go`, leaving `opencode serve` daemons orphaned on app exit.
  - `ExecuteHandoff` (`cli/internal/canvashandoff/handoff.go:225-261`) spawns a new `OpenCodeAdapter(nil)` per execution, never calls `Close()`, ignores Canvas ACP config, and leaves `handle.RepoPath` empty.
  - `canvasapi.CloseChat` (`acp.go:1416-1433`) and `executeQueueJob` (`scheduler.go:412-605`) drop/finish sessions without calling `Cancel`; `OpenCodeAdapter` and `CursorAdapter` internal maps grow monotonically.
  - `gui/editor.go:194-211` (`startDetached`) never reaps child processes (`cmd.Wait()`) on macOS/Linux.
- **Provider Bugs (`cli/internal/canvasacp/` & `cli/canvasapi/`):**
  - OpenCode ignores `AccessMode` (`opencode.go:389-390`: `_ = accessMode`).
  - Cursor hardcodes `readonly: true` on all generated agent files including `queue-build` (`runtime.go:521-526`), and omits `FABRIK_CANVAS_DIR` from `cursorCanvasMCPJSON` (`runtime.go:501-519`).
  - OpenCode SSE (`opencode_server.go:486-500,826-835`) can stall until the hardcoded 5-minute `agentSendTimeout` after child sessions finish if no follow-up event arrives after 45s.
  - `ACPConfig.TimeoutSeconds` (`canvasstore/config.go:39,239`) is persisted in SQLite but never read (`agentSendTimeout = 5m` hardcoded in `opencode.go:14`).
  - `GenerateTitle` (`acp.go:949-957`) joins streamed deltas with `" "`, splitting words (`"Auth entication"`).
  - `StreamChatWithAttachments` (`acp.go:1180-1223`) inserts an empty/partial assistant row even when `streamErr != nil`.
  - `OpenCodeAdapter.ListModels` (`opencode.go:124-130`) retries the exact same command on `isUnrecognizedFlagErr`.
- **Service, Terminal, Git Diff & Unkernel Bugs:**
  - `TestParityGraphV3ParsesRealRepo` (`service_test.go:141-151`) fails + panics against this repo.
  - `service.go:800-885`: Uncached `resolveFabrikBin` spawns `fabrik graph snapshot --help` on every CLI call (twice on error) and `runFabrik` uses `exec.Command` with no timeout.
  - `service.go:921-926`: `DiscoverRepos` `sort.Slice` comparator checks `i == 0 || j == 0`, breaking strict weak ordering.
  - `git_diff.go:262-263,310-316`: Swallows `--numstat`/`--name-status` errors and calls `diffBuf.String()` twice per file inside loop (`O(N * diffSize)`).
  - `editor.go:510-519`: `PreviewRepoFile` reads the entire file into RAM before slicing to 32 KB.
  - `terminal.go:579-584,629,653`: Arbitrary 150ms sleep before initial command, missing nil check on `ptmx` in `TerminalWrite`, UTF-8 corruption on byte backspace slice (`cur[:len(cur)-1]`).
  - `loop_ops.go:619-624` (`gitDiffFiles`): Creates a 5s context, discards it (`_ = ctx`), and runs `exec.Command` without timeout.
  - `canvas_scheduler.go:356`: `CanvasSchedulerOpenIssueAsRoot` emits `CanvasEventQueueUpdated` with `JobID: th.ID` (thought ID) and `Status: "root"`.
  - `unkernel_assets.go:15-65`: Dead/unwired handler with `WriteHeader` called before `Header().Set("Content-Range", ...)` (`58-59`) and sibling-dir prefix traversal (`!strings.HasPrefix(full, cacheDir)` at `25`).
  - `canvasdecide/models.go:168`: Unbounded `io.ReadAll(resp.Body)` ignoring read error.
- **`WorkflowEngine` (`cli/internal/scheduler/workflow.go`, `cli/canvasapi/workflows.go`) Mostly Stubbed:**
  - `subagent.*` nodes only compile a prompt string and immediately pass without invoking any agent (`workflow.go:234-244`).
  - Conditional routing (`nextPorts`) is discarded (`_ = nextPorts`, `114-118`); retry/loopback is a no-op (`98-101`); `runNode` blocks with `wg.Wait()` forcing concurrency=1 (`208-224`); `Vars` map unmarshals JSON objects into `map[string]string` silently failing (`309-310,340-341`); `canvas_workflow_runs`/`step_runs` DB status is never updated (`workflows.go:132-193`); resume restarts from node 0 with empty `IssueID` (`175-180`).

---

## 2. Feature Gap Matrix vs `docs/CANVAS.md`

### 2.1 Window Shell, Navigation & Global Controls

| Requirement (`docs/CANVAS.md`) | Status | Evidence & Specific Gaps |
| --- | --- | --- |
| Frameless Wails v3 window + `.chrome-header` (`h-11`) + `.chrome-toolbar` FooterBar (`h-6`) | **Implemented (with bugs)** | `gui/main.go:55`, `header-bar.tsx:200`, `footer-bar.tsx:157`. `FooterBar` drops `'k'` at >= 100k tokens; `issueCount` shows all issues instead of open count. |
| **6-Tab Segmented Nav**: `[Next] [Tasks] [Chats] [Graph] [Tracker] [Improve]` + live badges | **Partial (Scope Drift)** | `header-bar.tsx:120-134` shows **7 primary tabs** in custom order (`Canvas`, `Flows`, `Chats`, `Tasks`, `Tracker`, `Next`, `Improve`) + 3 utility tabs (`Memory`, `Lookup`, `Settings`). `Flows` is unspecified in `CANVAS.md`. `chats`/`graph`/`improve` badges are omitted (`App.tsx:761-766`); `next` badge counts outcomes only. |
| **HeaderBar Right Controls**: Drop counter, Quick Capture (`⌘D`), New Root (`⌘N`), Provider dot, `WindowChrome` | **Partial** | Present (`header-bar.tsx:299-383`), but `⌘D` only toggles rail (no quick-capture focus/modal); `WindowChrome` lacks macOS traffic-lights mode (`window-chrome.tsx:56-100`). |
| **Project-Tab-Strip (`h-9`, `.chrome-toolbar`)**: `RepoProjectTabs` + `CanvasProjectTabs`, `Ctrl+P` | **Partial** | `project-tabs.tsx:110-120` uses `h-8 bg-base`. **`CanvasProjectTabs` (Canvas board/project switcher) is Missing** (repos only). |
| **Wails Global OS Hotkey**, **System Tray**, **OS File Drop** (§3.1, §5.1, §7.1) | **Missing** | None implemented in `gui/main.go`. |
| **Command Palette (`⌘K`)** (`cmdk-solid` + `.chrome-card`, `> drop:`, discuss, pause queue, provider) | **Partial (Broken)** | `> drop:` hidden by `cmdk-solid` default filter; `Pause Build queue` is fake local state; `Spin up Discuss` doesn't start an ACP session or refresh `GraphView`. |

### 2.2 Drop Scratchpad & AI Auto-Triage

| Requirement (`docs/CANVAS.md`) | Status | Evidence & Specific Gaps |
| --- | --- | --- |
| Collapsible/Pinnable `280px` Left Drawer (`@corvu/drawer`) | **Partial** | `@corvu/drawer` (`drop-scratchpad-drawer.tsx:389-405`) is dead code because `App.tsx:870-886` never passes `overlay`. No pin/unpin toggle. |
| Quick capture input & SQLite persistence (`~/.fabrik/canvas.db`) | **Implemented** | `drop-scratchpad-drawer.tsx:247-283`, `004_loop_factory.sql`, `008_drop_optional_project.sql`. |
| OS File / Image / Text Drag-and-Drop | **Stub** | `drop-scratchpad-drawer.tsx:149-165` only saves `file.name` for dropped files (no file path, contents, or image attachment). Missing drop handlers on collapsed rail & overlay drawer. |
| Manual DnD onto Canvas (`note`/`root`) & Thread/Discuss (`constraint`/`context`) | **Partial (Buggy)** | Creates `note`/`root` on canvas (`graph-view.tsx:1384-1397`), `context` on nodes (`1399-1435`), **never `constraint`**, and **never deletes/marks sorted** the source Drop item. |
| AI Auto-Sort & Clustering (`TriageDropItems` + Apply UI) | **Stub / Broken** | Backend `TriageDropItems` (`loop_ops.go:232-461`) is keyword-overlap heuristics only (no LLM). `App.tsx:464-472` discards results on Drop → Next handoff. `ApplyTriageSuggestions` only creates `new_root` thoughts (never `constraint`/`context`/`task` cards), and `group_with` clustering UI is missing. |

### 2.3 Graph View & The 10-Card System

| Card Type (`CANVAS.md` §4) | Create | Render | Edit | Connect | Execute / Special Action | Gap Summary |
| --- | --- | --- | --- | --- | --- | --- |
| `root` (`i-mdi-source-commit-start`) | Yes | Yes | Yes | Yes | Issue link (`issue_id`) | Works (`NewRootDialog`, promote drop, `OpenIssueAsRoot`). |
| `thread` (`i-mdi-message-text-outline`) | **No** | Yes | Yes | Yes | Chat / Split / Roll-up | Missing from `STAGE_KINDS` and all creation flows; only renders if pre-existing in DB. |
| `discuss` (`i-mdi-call-split`) | Yes | Yes | Yes | Yes | Chat + Roll-up | Works (`+ Discuss`), though Roll-up summary is raw truncation without LLM. |
| `task` (`i-mdi-clipboard-check-outline`) | Partial | Yes | Yes | Yes | Materialize + Build | Card quick-button `onTask` is **dead code** (`graph-card.tsx:29,163` never rendered). Bidirectional `issue_deps` sync relies on manual action (`SyncIssueDep`). |
| `build` (`i-mdi-hammer-wrench`) | **No** | Yes | Yes | Yes | Queue Job | Cannot create `build` nodes; builds only attach as `CanvasQueueJob` badges on `task`/`spec` cards. |
| `spec` (`i-mdi-file-document-edit-outline`) | Partial | Yes | Yes | Yes | Split / Materialize | Convert via stage dropdown only; no direct spec doc (`.fabrik/specs/<slug>.md`) file linkage/editor. |
| `constraint` (`i-mdi-shield-lock-outline`) | **Broken** | **Broken** | **No** | **No** | Prompt steering | **Missing** from Go `canvasstore/types.go` & TS `LoopCardType`; normalized to `note` or `context`; `acp.go:481` check is unreachable dead code. |
| `verify` (`i-mdi-check-decagram-outline`) | **No** | Yes | Yes | Yes | Queue Job | Cannot create `verify` nodes; verify only enqueues a job. No auto fix-loop on failure. |
| `context` (`i-mdi-folder-pound-outline`) | Partial | Yes | Yes | Yes | Repo/Graph refs | Only creatable via Drop DnD onto a node after editing drop kind; missing `.fabrik/graph.db` symbol/file picker & `STAGE_KINDS` entry. |
| `note` (`i-mdi-note-text-outline`) | Yes | Yes | Yes | Yes | Convert to Feature | Works via canvas DnD / stage dropdown. |

Other Graph View gaps:
- **Path-Isolation Focus:** `graph-view.tsx:496-508` shows 1-hop direct neighbors only, not full root-to-leaf ancestor/descendant branch isolation.
- **Filter by Card Type:** `graph-toolbar.tsx:281-335` omits `constraint` and legacy types (`idea`/`feature`/`decision`/`todo-draft`).
- **`RollupPreviewModal`:** Never runs AI `SummarizeOutcome` (`summarizeSession` truncates raw text at 2,000 runes); `openRollup` has double-fetch, role-label, empty-`sessionId`, and wrong-title bugs.
- **Right Inspector (`420-600px`, `?nodeId=`):** Implemented via `CanvasSidePanel` (`200-820px`; `GraphInspectorDrawer` standalone wrapper at line `1106` is dead code); node click/deselect never updates `?nodeId=` in router search params.

### 2.4 `Next`, `Tasks`, `Chats`, `Tracker`, `Improve` Views & Backend Stack

| Area (`docs/CANVAS.md`) | Status | Evidence & Specific Gaps |
| --- | --- | --- |
| **`Next` View (§3.2, §5.4)** | **Partial (Buggy)** | 45/55 split works (not persisted). Missing Improve suggestions (`triage-model.ts:14`); `isReviewJob` picks `queued`/`running` instead of `done` builds; priority sort wiped by title sort; Undo breaks IDs; `Roll up & Continue` hardcodes `saveMemory = false`. |
| **`Tasks` View (§3.2)** | **Partial (Buggy)** | Table (`@tanstack/solid-table`) + tonal board (`TaskBoard`) exist, but `queuedIds` traps non-closed historical-job issues, `TaskBoard` has no keyboard nav, `J/K` hijacks `Ctrl+K`, `Enqueue` never starts scheduler, `by`/`force` ops args dropped, and `features/board/kanban-board.tsx` remains as dead duplicate code. |
| **`Chats` View (§3.2, §7.3)** | **Partial (Major Gaps)** | Layout uses `[20, 56, 24]` % instead of `260px` / flex / `300px`; no `thread` vs `discuss` badge or `Done` dot in `ChatThreadList`; no `?sessionId=` outbound URL sync; `ChatMiniContext` falls back to `nodes[0]`; **`@tanstack/ai` & `@tanstack/ai-solid` are 0% used**; `AgentStreamConsole` has **0% virtual scrolling**. |
| **`Tracker` View (§3.2, §5.3)** | **Partial (Broken)** | Only **2 columns** (`[32, 68]`), missing inline 3rd Diff column (`RightWorkbenchSidebar` took it); no Pause/Resume control in Tracker; multi-run DnD reorder snaps back; sequential 1-worker-per-repo lock broken across boards; `ParallelPool` unused; subtree verify leaves individual task issues open; Verify Fix-Loop missing. |
| **`Improve` View (§3.2, §5.4)** | **Stub** | `ScanImproveItems` (`loop_ops.go:483-609`) is a synchronous naive string grep (`TODO`, `password`, `os.Exec` typo, `time.Sleep`) over max 60 `.go` files + 2 hardcoded fake fallback items. Zero LLM analysis, zero `.fabrik/graph.db` usage, zero post-build trigger, duplicate rows on re-scan, plain `<pre>` without editor jump link. |
| **Provider Registry & Go Stack (§6.1, §7.2)** | **Partial / Missing** | `AgentProvider` Go interface (`Supports`, `RunSession`, `SummarizeOutcome`, `TriageDropItems`, `ExecuteBuild`) does not exist. Only `opencode` (`serve` HTTP/SSE) and `cursor` (`cursor-agent` CLI shell-out — not SDK) exist. **Missing:** Pi adapter, TanStack AI / `langchaingo` adapter, Claude Code CLI adapter, `dominikbraun/graph`, `x/sync/errgroup`. |

---

## 3. Code Smell & Compliance Audit (`solidjs-ui`, `DESIGN.md`, Frontend & Go)

### 3.1 Tooling, Testing & Bundle Hygiene (`gui/frontend/`)

- **Broken `.oxlintrc.json`:** Wholesale `"categories"` (`correctness`/`suspicious`/`pedantic`/`style`/`restriction`) without disabling conflicting rules triggers **7,102 errors and 20,857 warnings** (`one-var`: 3,861; `no-magic-numbers`: 2,746; `no-unsafe-call`: 1,705; `no-ternary`: 1,467; `id-length`: 1,368; `import/no-named-export`: 1,290; `sort-keys`: 1,191; `prefer-readonly-parameter-types`: 1,174; `func-style`: 1,035; `import/group-exports`: 1,015; `unicorn/no-null`: 838; `no-relative-parent-imports`: 761).
  - **Missing `eslint-plugin-solid`:** Not in `package.json`, no `"jsPlugins": ["eslint-plugin-solid"]`, none of the 16 `solid/*` rules enabled.
  - **Copy-paste artifact:** `.oxlintrc.json:53` contains `"files": ["apps/web/src/locales/**"]`; `**/*.tsx` `max-lines` is `warn` at `400` instead of `error` at `500` (`STYLEGUIDE.md:106`).
- **Missing SolidJS Component Test Setup (`STYLEGUIDE.md` §3.3):** No `bunfig.toml`, no `test/solid-tsx-preload.ts`, missing devDependencies (`happy-dom`, `@babel/core`, `@babel/plugin-syntax-jsx`, `@babel/preset-typescript`, `babel-preset-solid`, `@types/bun`), and **0 `.test.tsx` tests**.
- **`tsconfig.json` Gap:** Missing `"lib": ["ESNext", "DOM", "DOM.Iterable"]`.
- **Unused / Misplaced `package.json` Dependencies:**
  - `@tanstack/ai` (`^1.7.0`) and `@tanstack/ai-solid` (`^1.1.0`): **0 imports** in `src/` (plus orphan `optimizeDeps: { include: ['partial-json'] }` in `vite.config.ts:8`).
  - `marked` (`^18.2.1`): **0 imports** in `src/` (duplicate of `unified` + `remark-*` + `rehype-*`).
  - `@types/katex` (`^0.16.8`): in `dependencies` instead of `devDependencies` (0 TS imports).
- **Bundle Bloat:** Vite emits a **3.09 MB** main bundle + **1.46 MB** `elk.bundled` + unused Shiki grammars (`cpp` 785 kB, `emacs-lisp` 790 kB, `wolfram` 262 kB) + Mermaid `cytoscape` (441 kB).
- **Stray Artifacts & Binaries:**
  - `gui/gui.exe` (**99.6 MB**, **NOT in `gui/.gitignore`**!), `gui/fabrik-gui.exe` (99.5 MB), `gui/bin/fabrik-gui.exe` (106.9 MB).
  - `gui/frontend/check-output.txt` (749 KB) and `canvas-lint.txt` (176 KB).

### 3.2 `solidjs-ui` & `DESIGN.md` Compliance Checklist

| Rule / Check | Status | Findings (`file:line`) |
| --- | --- | --- |
| **`solid/components-return-once` / Reactivity** | **FAIL** | `rich-markdown.tsx:150-158`, `button.tsx:42-63`, `glass-sheet.tsx:88,124-147`, `drop-scratchpad-drawer.tsx:224-385`, `entity-preview-body.tsx:252-256`, `live-activity-bar.tsx:74-87`, `interactive-prompt-card.tsx:204-206`, `provider-card.tsx:164-187,638-674`. |
| **`solid/no-destructure`** | **PASS** | 0 hits across `src/**/*.tsx`. |
| **`solid/prefer-for` (`.map()` in JSX)** | **FAIL** | `workbench-checks-panel.tsx:314`, `tasks-view.tsx:86`. |
| **`solid/no-react-specific-props`** | **FAIL** | 10 hits: `tabIndex` in `issue-card.tsx:147`, `kanban-board.tsx:350`, `flow-card.tsx:93`, `compact-node-table.tsx:104`, `smart-symbol-table.tsx:133`, `memory-observation-table.tsx:132`, `triage-list.tsx:190`, `task-table.tsx:316`; `htmlFor` in `glass-sheet.tsx:62`, `lookup-status.tsx:184,196`. |
| **`solid/no-innerhtml` & Sanitization** | **FAIL** | 3 sites (`rich-markdown.tsx:113`, `mermaid-block.tsx:140`, `entity-preview-body.tsx:130`). `markdown-pipeline.ts:52,75-80` permits raw `style` attrs through `rehypeSanitize` on `div/p/span/code/pre`. |
| **`no-explicit-any`** | **FAIL** | 23 `any`s in `markdown-pipeline.ts:137-405`. |
| **Per-Route `<ErrorBoundary>`** | **FAIL** | Only 1 root `<ErrorBoundary>` (`index.tsx:149`); 0 wrappers around 10 screens in `app-screen-outlet.tsx:29-74`. |
| **Effect Hygiene & Listener Cleanups** | **FAIL** | Unowned signals in `flow-store.ts:18-30`; unsubscribed `Events.On` in `unkernel-runner.ts:70` & `terminal-store.ts:243,256`; N×3 global `document` listeners in `entity-hover-portal.tsx:152-159`; duplicate persistence effects in `app-context.tsx:951-967`; heavy `createEffect` state-mirroring in `diff-inspector.tsx` (7), `graph-view.tsx` (6), `tracker-view.tsx` (5), `tasks-view.tsx` (5). |
| **Semantic HTML & Primitives** | **FAIL** | Clickable `<div>`/`<tr>` controls (`terminal-tab-bar.tsx:109`, `project-tabs.tsx:60`, `issue-card.tsx:144`, `tracker-view.tsx:902`, `terminal-search-bar.tsx:128`, 4 table rows); `<Input type="checkbox">` in `rollup-preview-modal.tsx:154`; hand-rolled popovers/hover-cards in `model-picker-popover.tsx`, `agent-picker-popover.tsx`, `chat-thread-list.tsx:161-232`. |
| **No Overloaded Click / `0ms pointerdown` / Undo** | **FAIL** | Overloaded `onClick`+`onDblClick` in `drop-card.tsx:159-160` and `terminal-tab-bar.tsx:113-117`. `Button` lacks `active:`/`pointerdown` feedback; 0 `HoldToConfirmButton` implementations (3s `"Sure?"` timers used instead). |
| **Dead `@utility tnum` & Reduced Motion** | **FAIL** | `@utility tnum` is **missing from `src/index.css`** despite 16+ usages (silent no-op where `tabular-nums` isn't also present). **0 `@media (prefers-reduced-motion: reduce)`** rules anywhere in `index.css`/`src`. `h-screen` instead of `h-dvh` (`App.tsx:855`, `index.tsx:105`). |
| **Flat Containment (No Card-in-Card)** | **FAIL** | 3 violations: `workbench-checks-panel.tsx:240-264,301-328`, `rollup-preview-modal.tsx:79,106,113`, `stream-step-group.tsx:296,459`. |
| **Tokens, Elevation, Radii & Copy** | **PARTIAL** | `class-guard` passes; 0 `rounded-[Npx]`; glass properly excluded from scroll-planes. **Violations:** hardcoded dark hex in `lookup/graph-canvas.tsx:41-86,354,373-395`, raw Tailwind palette (`bg-cyan-400`/`bg-zinc-500`) in `task-model.ts:28,37`, string `style` props in `entity-hover-portal.tsx:176,187` & `graph-view.tsx:2252`, `shadow-xs` on `flow-card.tsx:97`, mixed German/English copy in `rollup-preview-modal.tsx:90,107,143` & `tracker-view.tsx:796,808`. |
| **Icon Hygiene (`i-mdi-*`)** | **PARTIAL** | 0 `iconify mdi--*`, 0 missing `aria-label` on icon buttons; 1 missing `aria-hidden` (`model-picker-popover.tsx:370`). |
| **Storage Contract (`constants.ts`/`storage.ts`)** | **FAIL** | Direct `localStorage` + key outside `constants.ts` in `chats-types.ts:271-274,310-340`; ad-hoc key concat in `graph-view.tsx:1590`; raw `storageKey` strings in `tracker-view.tsx:802,1078`, `improve-view.tsx:455`, `workbench-files-panel.tsx:396`. |
| **`@ur-wesley/ts-prelude/<subpath>`** | **PASS (with bypass)** | 0 direct `neverthrow`/`ts-pattern`/`remeda` or root `@ur-wesley/ts-prelude` imports. `lib/api.ts` uses `ResultAsync` on all 178 methods, but `App.tsx`, `flow-store.ts`, `unkernel-runner.ts`, `graph-view.tsx` call raw `FabrikService` directly. |

### 3.3 Architecture, Naming, Import Boundaries & Mega-Files

- **Naming & Multi-Export Violations:**
  - `src/App.tsx` violates `kebab-case` (`app.tsx`).
  - `src/components/ui/glass-sheet.tsx` exports 8 components + 2 constants in 1 file (should be `components/ui/glass-sheet/` folder per `DESIGN.md:148,168`).
  - `src/context/main-layout-props.tsx` returns a flat object rather than `readonly [state, actions]`.
- **Import Boundary Violations:**
  - **6 files in `components/agent-stream/*`** import `ActionTipButton`/`FastTip`/`TruncateTip` & `chat-attachments` from `features/chats/*`.
  - **`components/right-sidebar/right-workbench-sidebar.tsx:17`** imports `TerminalSurfaceArea` from `features/terminal/`.
  - **Shared components calling `lib/api`, `stores/*`, or `core/storage` directly:** `diff-inspector.tsx`, `workbench-checks-panel.tsx`, `workbench-files-panel.tsx`, `right-workbench-sidebar.tsx`, `entity-preview-body.tsx`, `resizable-panel.tsx`, `resizable-split-pane.tsx`.
  - **3 stores importing from `features/*`:** `flow-store.ts:4`, `terminal-store.ts:3-6`, `chat-activity-store.ts:10`.
  - **Orphaned `features/board/`:** `kanban-board.tsx` (542 lines) and `board-model.tsx` (61 lines) are unused dead code, while `tasks/*`, `memory-detail.tsx`, `next-preview.tsx`, and `App.tsx` cross-import modals/cards/markdown helpers from `features/board/`.
  - **Duplicate State Stores:** `App.tsx` instantiates `graph-store` and `queue-store`, while `GraphView` and `TrackerView` keep parallel independent signals + fetches + event listeners.
  - **Competing Right Panels:** `RightWorkbenchSidebar`, `GraphInspectorDrawer`, `FlowInspectorDrawer`, and `ChatMiniContext` each duplicate collapse/resize/header chrome.
- **Mega-Files Inventory:**
  - **Frontend (`src/`, 43 files > 400 LOC, 36 > 500 LOC — Top 15):**
    `lib/api.ts` (**3,833**), `graph-view.tsx` (**2,433**), `chat-center-pane.tsx` (**1,586**), `agent-stream-console.tsx` (**1,378**), `tracker-view.tsx` (**1,282**), `graph-inspector-drawer.tsx` (**1,123**), `lookup-view.tsx` (**1,032**), `app-context.tsx` (**1,026**), `App.tsx` (**981**), `stream-coalescer.ts` (**914**), `types/canvas.ts` (**910**), `lookup-status.tsx` (**898**), `lookup-panels.tsx` (**896**), `graph-toolbar.tsx` (**818**), `chat-thread-list.tsx` (**810**).
  - **Backend Go (Top 6):**
    `gui/service.go` (**2,625**), `cli/internal/canvasacp/stream.go` (**1,692**), `cli/internal/canvasstore/loop_factory.go` (**1,387**), `cli/canvasapi/acp.go` (**1,365**), `cli/cmd/fabrik/canvas.go` (**1,181**), `gui/terminal.go` (**978**).
- **Go Architecture & God Struct Smells:**
  - `FabrikService` exports **207 methods** including **4 internal lifecycle methods** (`HandleNotificationResponse`, `SetMainWindow`, `SetNotifier`, `ShutdownTerminals`) exposed to JS WebView, plus **15 unused exported bindings**.
  - **Split-brain architecture:** `gui/service.go` shells out via `exec.Command` to `fabrik` and duplicates 400+ lines of DTOs for Issues/Memory/Graph, while calling `cli/canvasapi` in-process for Canvas.
  - **Duplicated Go logic:** binary discovery (`service.go:755-797` vs `canvasacp/runtime.go:82-135`), untracked diff synthesizer (`git_diff.go:99-130` vs `canvasapi/scheduler.go:319-349`), 35-line scheduler event mapper (`canvas_scheduler.go:194-229` vs `291-326`), `modernc.org/sqlite` version skew (`cli` `v1.34.5` vs `gui` `v1.44.3`).
  - **Dead Go code:** `unkernel_assets.go` (unmounted), `SchedulerIsParallelKind`/`NewSchedulerParallelPool` (`canvasapi/scheduler.go:71,78`), `cursorRunArgs` (`cursor.go:379-398`), `var _ = sort.Strings` (`terminal.go:1051`), unused `TimeoutSeconds` (`canvasstore/config.go:39`).

---

## 4. Refinement Decisions Required Before Ticket Creation

Resolve these 8 product/architecture decisions before converting Section 5 into Fabrik issues:

1. **Navigation Scope (6 Tabs vs 10 Tabs + `FlowsView` Fate):**
   - *Context:* `docs/CANVAS.md` specifies 6 primary tabs (`Next`, `Tasks`, `Chats`, `Graph`, `Tracker`, `Improve`), while the app has 7 primary (`Canvas`, `Flows`, `Chats`, `Tasks`, `Tracker`, `Next`, `Improve`) + 3 utility (`Memory`, `Lookup`, `Settings`). `FlowsView` duplicates a second ELK canvas and its `WorkflowEngine` is mostly stubbed.
   - *Recommendation:* Keep `Memory`/`Lookup`/`Settings` in a compact right utility cluster (or `⌘K` + Settings modal), confirm whether to keep `Flows` as a separate epic or park/hide it behind a flag until `WorkflowEngine` is built, and standardize the primary 6-tab labels/order (`Next`, `Tasks`, `Chats`, `Graph`, `Tracker`, `Improve`).
2. **Orphaned `features/board/` & Shared Issue Modals:**
   - *Context:* `KanbanBoard` and `board-model.tsx` are dead code, while `Tasks`, `Memory`, `Next`, and `App` import modals/cards/markdown from `features/board/`.
   - *Recommendation:* Delete `kanban-board.tsx` & `board-model.tsx`, remove `fabrik:board-nav` / `activeLaneFilter` / `collapsedLanes`, and move `IssueDetailModal`, `CreateIssueModal`, `IssueCard`, and `detail-*` into `features/tasks/` (or shared `components/issues/`).
3. **`@tanstack/ai` & `@tanstack/ai-solid` Strategy:**
   - *Context:* Both packages (plus `marked`) are unused dependencies; `ai/client.ts` wraps Wails ACP events (`Events.On`), and `AgentStreamConsole` has no virtual scrolling.
   - *Recommendation:* Remove unused `@tanstack/ai`, `@tanstack/ai-solid`, and `marked` (unless direct browser-side LLM calls are desired over Go `canvasacp`), and build lightweight virtual scrolling directly into `AgentStreamConsole`.
4. **`TrackerView` 3rd Column vs `RightWorkbenchSidebar`:**
   - *Context:* `docs/CANVAS.md` specifies a 3-column `Tracker` with an integrated `380px` Live Git Diff Viewer, whereas current code uses a 2-column `Tracker` + global `RightWorkbenchSidebar`. Also `WorkbenchChecksPanel` hardcodes Fabrik's own test/lint commands.
   - *Recommendation:* Decide whether `RightWorkbenchSidebar` replaces the 3rd column on `Tracker` (and `Improve`) or if `Tracker` renders its own 3rd Diff pane; either way, make `WorkbenchChecksPanel` auto-detect repo commands (from `package.json`/`go.mod`/`mise.toml`) instead of hardcoding Fabrik's repo layout.
5. **AI Intelligence Scope for Drop Triage, Outcome Roll-up & Improve Loop:**
   - *Context:* Currently Triage = keyword overlap, Roll-up = 2,000-rune string truncation, Improve = Go-only `strings.Contains` grep + fake fallbacks.
   - *Recommendation:* Route `TriageDropItems`, `SummarizeOutcome`, and `ScanImproveItems` through a lightweight headless ACP provider call (`canvasacp`) with structured JSON output, `.fabrik/graph.db` context, and post-build async trigger, keeping deterministic logic only as an offline fallback (never fabricating dummy items).
6. **Provider Expansion (`AgentProvider`, Pi, Claude Code, Cursor SDK):**
   - *Context:* Only `opencode` and `cursor` CLI exist today (`CANVAS.md` also lists Pi, TanStack AI / `langchaingo`, and `AgentProvider` interface).
   - *Recommendation:* Define the unified `AgentProvider` Go interface first, fix OpenCode `AccessMode` + Cursor `readonly`/`FABRIK_CANVAS_DIR` bugs, then add Pi / Claude Code adapters as separate tickets.
7. **Wails Native Desktop Features (Global OS Hotkey, System Tray, OS File Drop) & Unkernel:**
   - *Context:* All three OS-level desktop features from `CANVAS.md` are missing in `main.go`; `unkernel` sandbox listener is broken.
   - *Recommendation:* Prioritize `EnableFileDrop` + global quick-drop shortcut (P2), defer System Tray if not immediately needed, and decide whether to fix `unkernel_assets.go` + `unkernel-runner.ts` or remove experimental `unkernel` until `Flows` is prioritized.
8. **Copy Language Standardization (English vs German):**
   - *Context:* The UI is English everywhere except stray German strings in `rollup-preview-modal.tsx` and `tracker-view.tsx`.
   - *Recommendation:* Standardize all in-app UI copy in English (matching `DESIGN.md` and most views).

---

## 5. Ticket-Ready Epic & Issue Blueprint

> Ready to land via `fabrik issue create` once Section 4 decisions are confirmed. Dependencies follow `blocker -> blocked` order.

### Epic E1 (`f-ed8d98ba`) — Toolchain, Type Safety, Testing & Repo Hygiene (P0 Blocker Gate)
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E1-1` (`f-6e89b90e`) | Fix `TestParityGraphV3ParsesRealRepo` panic & Go test gate | `bug` | `P0` | — | `gui/service_test.go:141-151`. Diagnose why `c360.Extra.Processes` & `imp.Extra.Depths` are empty on this repo; restore non-panicking passing `go test ./...` in `gui/`. |
| `E1-2` (`f-809304f5`) | Fix all 64 non-`bun:test` TypeScript errors & `DropItemInput`/`QueueJobInput` drift | `bug` | `P0` | — | `App.tsx`, `lib/api.ts:1608`, `context/app-context.tsx:622`, `entity-preview-body.tsx:253-256`, `stream-coalescer.ts:466`, `work-summary.ts:267-270`, `workbench-checks-panel.tsx:140`, `chat-composer.tsx:427`, `flow-run-menu.tsx:39`, `graph-minimap.tsx:203`, `graph-view.tsx`, `next-view.tsx`, `tasks-view.tsx`, `tracker-view.tsx`, `provider-card.tsx`, `lookup/*-table.tsx`, `memory-observation-table.tsx`. `bunx tsc --noEmit` exits 0 (once `@types/bun` added). |
| `E1-3` (`f-7a1bc6f7`) | Repair `.oxlintrc.json`, install `eslint-plugin-solid` & `@types/bun` | `chore` | `P0` | `E1-2` (`f-809304f5`) | `gui/frontend/.oxlintrc.json`, `package.json`, `tsconfig.json`. Replace conflicting wholesale categories with SolidJS skill ruleset + `eslint-plugin-solid` (`solid/*` rules), add `lib` in `tsconfig.json`, remove `apps/web/src/locales/**` override, enforce `max-lines: ["error", 500]` on `*.tsx`. `bun run lint` runs cleanly as an actionable gate. |
| `E1-4` (`f-309b6393`) | Add `bunfig.toml` + `test/solid-tsx-preload.ts` (`happy-dom` + `dev.js`) | `task` | `P1` | `E1-3` (`f-7a1bc6f7`) | `gui/frontend/bunfig.toml`, `test/solid-tsx-preload.ts`, `package.json`. Wire Solid TSX transform & unowned-root warnings; add first `.test.tsx` reactive-leak & render tests for `Button`, `RichMarkdown`, `EntityPreviewBody`, `InteractiveQuestionCard`. |
| `E1-5` (`f-f1dbd2d9`) | Remove stray lint dumps, gitignore `gui.exe`, clean unused/bloated deps | `chore` | `P1` | `E1-3` (`f-7a1bc6f7`) | `gui/.gitignore`, `gui/gui.exe`, `frontend/check-output.txt`, `frontend/canvas-lint.txt`, `package.json`, `vite.config.ts`. Remove/ignore binaries & dumps; move `@types/katex` to `devDependencies`; remove `marked` (and `@tanstack/ai*`/`partial-json` per decision); split lazy Shiki languages & Mermaid/Cytoscape chunks to cut main bundle `< 1 MB`. |

### Epic E2 (`f-a1a1684f`) — P0 Frontend Reactivity, Crash & Keyboard Fixes
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E2-1` (`f-e93909d9`) | Fix Solid reactivity bugs (`RichMarkdown`, `Button`, `GlassSheet`, `ToggleSwitch`, `InteractiveQuestionCard`, `LiveActivityBar`) | `bug` | `P0` | `E1-4` (`f-309b6393`) | `rich-markdown.tsx:150-158`, `button.tsx:42-63`, `glass-sheet.tsx:88,124-147`, `provider-card.tsx:164-187,638-674`, `interactive-prompt-card.tsx:204-206`, `live-activity-bar.tsx:74-87`, `drop-scratchpad-drawer.tsx:224`. All dynamic props/signals stay inside reactive JSX tracking scopes; add regression `.test.tsx` tests for each. |
| `E2-2` (`f-c0dcf692`) | Fix `MemoryView` reactive list refresh, search, CRUD sync & infinite scroll root | `bug` | `P0` | `E1-4` (`f-309b6393`) | `memory-view.tsx:42,179-181,407,431-450`, `memory-list.tsx:69-97`, `memory-infinite-scroll.ts:41-61`. Filter/repo/query/CRUD changes trigger immediate re-fetch; `IntersectionObserver` uses scroll container root and recovers after fetch error. |
| `E2-3` (`f-ce753064`) | Fix `Lookup` `GraphCanvas` inverted zoom, WebGL rebuild-on-click, `refine` flag & router conflict | `bug` | `P0` | — | `features/lookup/graph-canvas.tsx:236,265-280,411,463-489,525`, `lookup-view.tsx:107,326-443,636-648`. Zoom in/out match button labels; selecting nodes updates Sigma reducers without tearing down WebGL; `refine` resets cleanly; eliminate `history.replaceState` fighting hash router; guard async lookups with `lookupSeq`. |
| `E2-4` (`f-f675cdf6`) | Fix `TriageList`/`TaskTable` `Ctrl+K` hijack, `CommandPalette` `> drop:` filter & cross-screen hotkey races | `bug` | `P0` | — | `triage-list.tsx:96-119`, `task-table.tsx:287-311`, `command-dialog.tsx:21-30`, `command-palette.tsx:169-203`, `app-context.tsx:484-489`, `App.tsx:332-337,600-603`, `shortcuts.ts`. Ignore modified keys in list handlers; enable `shouldFilter={false}` for `> drop:` command; resolve cross-screen `Ctrl+N` / issue jump via reactive route/context state rather than transient CustomEvents. |
| `E2-5` (`f-3e250f43`) | Fix `lib/api.ts` Wails v3 fallback, `null` trap & `FooterBar` token suffix | `bug` | `P0` | `E1-2` (`f-809304f5`) | `lib/api.ts:285-305`, `features/workspace/footer-bar.tsx:41-43,916`. Use Wails v3 `/wails/runtime` or explicit transport; allow nullable returns for optional Go pointers without throwing fatal errors; preserve `'k'` suffix on `>= 100k` tokens; align FooterBar issue count with open count. |

### Epic E3 (`f-c4683f5c`) — Go Backend Reliability, Concurrency, Windows & Leak Fixes
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E3-1` (`f-4beefa1d`) | Fix `SequentialQueue` global per-repo mutex & canonical Windows repo keys | `bug` | `P0` | — | `cli/canvasapi/scheduler.go:184-186`, `cli/internal/scheduler/queue.go:149-203`. Share a single `locks` registry per repo across all `ProcessBoard` calls; canonicalize repo paths with `filepath.Abs` + `Clean` + Windows `strings.ToLower`. Add multi-board same-repo concurrency test. |
| `E3-2` (`f-4d6bffe0`) | Fix `mergeThoughtPatch` `update` payload wiping/failing on partial updates | `bug` | `P0` | — | `cli/canvasapi/patch.go:62-70,330-380`. Add `omitempty` or explicit pointer/presence tracking on `updatePayload` so partial updates of `body`, `kind`, or `title` preserve unspecified fields. Add unit tests. |
| `E3-3` (`f-bcebd5ca`) | Fix Windows `HideWindow: true` across all subprocess runners & Windows path JSON bugs | `bug` | `P0` | — | `cli/internal/exec/exec.go`, `gui/service.go`, `git_diff.go`, `terminal.go`, `opencode_server.go`, `scheduler/loop_ops.go:622,682-685`, `gui/editor.go`. Centralize platform `SysProcAttr` helper (`HideWindow: true` on Windows); use `json.Marshal` for `file_refs` in `ImportImproveAsRoot`; fix `editor.go` quoting & `cmd /C start`. |
| `E3-4` (`f-64559a96`) | Eliminate Go data races, `sync.Once` DB poisoning & non-transactional SQLite mutations | `bug` | `P1` | — | `gui/service.go`, `terminal.go`, `canvasacp/opencode_server.go`, `opencode.go`, `cursor.go`, `canvasstore/db.go:19-74`, `canvasstore/loop_factory.go`. Protect shared globals & adapter fields with mutexes; retry DB open on transient error instead of permanent `sync.Once` poison; wrap `ReorderQueueJobs` & `CreateQueueJob` in transactions; fix nested DB opens; pass `go test -race`. |
| `E3-5` (`f-d469cf9e`) | Fix subprocess/daemon/session leaks, `ExecuteHandoff` & Unix process reaping | `bug` | `P1` | `E3-4` (`f-64559a96`) | `cli/canvasapi/canvasapi.go`, `acp.go:1416-1433`, `scheduler.go:412-605`, `canvashandoff/handoff.go:225-261`, `canvasacp/opencode.go:537-548`, `gui/main.go`, `editor.go:194-211`. Expose `canvasapi.Shutdown()` wired into `main.go` to kill `opencode serve` on exit; pass Canvas config & `RepoPath` in `ExecuteHandoff` and close its adapter; cancel active sessions on `CloseChat`/`executeQueueJob`; reap detached Unix children. |
| `E3-6` (`f-af3a56f8`) | Fix `FabrikService` internal exports, caching, diff perf, terminal PTY race & small Go bugs | `bug` | `P1` | — | `gui/service.go`, `git_diff.go`, `editor.go:510-519`, `terminal.go:579-653`, `notifications.go`, `canvas_scheduler.go:356`, `canvasacp/acp.go:949,1213`. Unexport `SetMainWindow`/`SetNotifier`/`HandleNotificationResponse`/`ShutdownTerminals` (re-gen bindings); cache `resolveFabrikBin` + add context timeout; fix `DiscoverRepos` comparator, `PreviewRepoFile` bounded read, `GitGetDiff` O(N) allocs, `GenerateTitle` delta concat, `StreamChatWithAttachments` error persistence, `CanvasSchedulerOpenIssueAsRoot` event `JobID`. |

### Epic E4 (`f-2620ce74`) — Card System Parity (`constraint` + 10 Cards), Graph Canvas & Roll-up
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E4-1` (`f-31011063`) | Add first-class `constraint` card type across SQLite/Go/TS & prompt injection | `feature` | `P0` | `E3-2` (`f-4d6bffe0`) | `cli/internal/canvasstore/types.go`, `cli/canvasapi/canvasapi.go`, `acp.go:481`, `types/canvas.ts:695-748`, `graph-card.tsx`, `graph-toolbar.tsx`, `graph-inspector-drawer.tsx`, `graph-view.tsx:1413`. Support `constraint` in store, types, filters, `STAGE_KINDS`, Drop-to-node DnD, and verify downstream ACP prompts receive active branch constraints. |
| `E4-2` (`f-b6809bac`) | Complete 10-Card creation/editing (`thread`, `build`, `verify`, `context`, dead `onTask`) | `feature` | `P1` | `E4-1` (`f-31011063`) | `graph-card.tsx:29,163`, `graph-inspector-drawer.tsx`, `new-root-dialog.tsx`, `graph-view.tsx`. Render `+ Task` quick-handle on `GraphCard`; allow creating/converting `thread`, `spec`, `context` (with `.fabrik/graph.db` file/symbol picker), `build`, `verify`, `constraint`; implement full ancestor-to-descendant path isolation in `GraphView`. |
| `E4-3` (`f-a97eab96`) | Fix `GraphView` `repoPath`, drag snap-back race, `FlowRunMenu` overlap, `?nodeId=` sync & `openRollup` | `bug` | `P1` | `E1-2` (`f-809304f5`) | `graph-view.tsx`, `graph-inspector-drawer.tsx`, `rollup-preview-modal.tsx`, `router-sync.tsx`. Keep `repoPath` derived from props/context; await `canvasSetPosition` or update geometry optimistically without stale reload; move `FlowRunMenu` into toolbar flow; sync `?nodeId=` bidirectionally; fix `openRollup` double-fetch/role/`sessionId`/title and stale inspector effects. |
| `E4-4` (`f-46b2fb51`) | Implement LLM-backed `SummarizeOutcome` & `memory.db` persistence in Roll-up | `feature` | `P2` | `E4-3` (`f-a97eab96`), `E8-1` (`f-6cc1dc62`) | `cli/internal/scheduler/loop_ops.go:34-168`, `cli/canvasapi/`, `rollup-preview-modal.tsx`. Generate distilled outcome summary via configured ACP provider (with offline truncation fallback) before opening `RollupPreviewModal`. |

### Epic E5 (`f-d44ee509`) — Drop Scratchpad, AI Auto-Triage & `Next` Triage Inbox
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E5-1` (`f-fe9badb9`) | Fix Drop-to-Next AI Auto-Sort handoff, DnD item consumption & Drop UX | `bug` | `P0` | `E2-4` (`f-f675cdf6`) | `stores/drop-store.ts`, `App.tsx:457-473`, `components/drop-scratchpad/*`, `graph-view.tsx:127-143,1384-1435`. Persist triage suggestions in `drop-store`; consume/mark `triaged` after dropping onto Graph; separate Copy and Edit targets on `DropCard` (remove `onClick`+`onDblClick` collision); wire `@corvu/drawer` overlay or pin toggle; support OS file/image/text drops beyond filename. |
| `E5-2` (`f-33090364`) | Fix `NextView` bugs (Review filter, Priority sort, Undo IDs, Improve feed, live Wails events) | `bug` | `P1` | `E5-1` (`f-fe9badb9`) | `features/next/next-view.tsx`, `triage-model.ts`, `next-preview.tsx`. Fix `isReviewJob` to target `done` builds awaiting Verify with `Run Verify` + `Inspect Diff`; remove title re-sort overriding priority; store real newly-created IDs on Undo; surface `Improve` items in Next; subscribe to live Wails events; persist split size via `splitPaneKey`. |
| `E5-3` (`f-adc69ebc`) | Implement real LLM clustering & full card materialization in `TriageDropItems` / `ApplyTriageSuggestions` | `feature` | `P2` | `E4-1` (`f-31011063`), `E5-1` (`f-fe9badb9`), `E8-1` (`f-6cc1dc62`) | `cli/internal/scheduler/loop_ops.go:232-461`, `next-preview.tsx`. Route triage through ACP provider when enabled; materialize `constraint`, `context`, `task`, and `new_root` thoughts/edges on apply; render `group_with` clusters in UI. |

### Epic E6 (`f-cce1cb4a`) — `Tasks` Consolidation, Sequential Build Queue, `Tracker` & `Improve`
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E6-1` (`f-b1b1131c`) | Remove dead `features/board/` & unify issue modals/stores under `Tasks` | `task` | `P1` | `E2-4` (`f-f675cdf6`) | `features/board/*`, `features/tasks/*`, `context/app-context.tsx`, `memory-detail.tsx`, `next-preview.tsx`, `App.tsx`. Delete `kanban-board.tsx` & `board-model.tsx`, strip `fabrik:board-nav` & `collapsedLanes`, move shared issue UI components cleanly; fix `queuedIds` filter, `TasksView` triple-fetch, `by`/`force` forwarding, TaskBoard keyboard nav, and auto-start scheduler on enqueue. |
| `E6-2` (`f-fcfb4162`) | Fix `TrackerView` queue bugs, multi-run reorder, real backend Pause/Resume & 3rd Diff column | `bug` | `P1` | `E3-1` (`f-4beefa1d`) | `cli/canvasapi/scheduler.go`, `cli/internal/scheduler/queue.go`, `features/tracker/tracker-view.tsx`, `stores/queue-store.ts`, `App.tsx:636-676`, `workbench-checks-panel.tsx`. Add real backend board pause/resume state; make `ReorderQueueJobs` update ordering columns cleanly; eliminate duplicate `queue-store` vs `TrackerView` polling; fix `autoBoardId` reset loop, premature toast, unlinked `Enqueue`, and repo-specific checks in `WorkbenchChecksPanel`. |
| `E6-3` (`f-0e8ad1c4`) | Implement Verify-to-Build Fix-Loop, subtree task closing & Parallel Discuss/Improve Worker Pool | `feature` | `P2` | `E3-1` (`f-4beefa1d`), `E6-2` (`f-fcfb4162`) | `cli/internal/scheduler/pool.go`, `queue.go`, `orchestrate.go:270-316`. Close individual task issues after subtree build+verify passes; auto-enqueue bounded fix-loop Build on Verify failure; run `discuss`/`improve`/`triage` jobs via `ParallelPool` instead of unused/serial execution. |
| `E6-4` (`f-521f9de7`) | Upgrade `Improve` Loop to async ACP + `.fabrik/graph.db` analysis & post-build trigger | `feature` | `P2` | `E6-3` (`f-0e8ad1c4`), `E8-1` (`f-6cc1dc62`) | `cli/internal/scheduler/loop_ops.go:483-609`, `features/improve/improve-view.tsx`. Replace Go-only grep & fake fallback items with real `.fabrik/graph.db` + diff analysis via ACP provider; trigger after `build`/`verify` completes; deduplicate items; disable re-import on `imported` rows; navigate to newly created root node. |

### Epic E7 (`f-762cc492`) — `Chats`, `Terminal`, `DiffInspector` & `solidjs-ui` Architecture Refactoring
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E7-1` (`f-c6902e53`) | Fix `ChatsView` deep-linking, cross-thread race, mini-context fallback & `/discuss`/`/spec` commands | `bug` | `P1` | `E4-1` (`f-31011063`) | `features/chats/chats-view.tsx`, `chat-center-pane.tsx`, `chat-composer.tsx`, `chat-attachments.ts`, `chat-mini-context.tsx`, `chat-thread-list.tsx`. Sync `?sessionId=`; guard async history/stream writes by active session; eliminate `nodes[0]` fallback; wire `/discuss` and `/spec` to real Graph nodes; distinguish `thread` vs `discuss` + `Done` status in thread list; fix `text_content` drop & duplicate composer DOM ID. |
| `E7-2` (`f-06616a82`) | Fix `Terminal` PTY output race, right-dock unread bug & `DiffInspector` scope/cache bugs | `bug` | `P1` | — | `features/terminal/ghostty-surface.tsx`, `terminal-store.ts`, `terminal-tab-bar.tsx`, `components/diff-inspector/*`, `right-workbench-sidebar.tsx`. Subscribe to PTY output before reading buffer; fix right-dock visibility check in `markTabUnread`; toast PTY spawn errors; make `DiffInspector` react to `defaultScope` changes; hash diff content instead of `.length`; allow discarding deleted files. |
| `E7-3` (`f-2f7d96cb`) | Virtualize `AgentStreamConsole` & clean `Chats`/`Stream` mega-files & import boundaries | `task` | `P2` | `E7-1` (`f-c6902e53`) | `components/agent-stream/*`, `features/chats/*`, `components/ui/glass-sheet/`, `stores/*`. Virtualize long turn lists in `AgentStreamConsole` (using `lib/virtual-list.ts`); move `action-tooltip` out of `features/chats` into `components/ui`; split `glass-sheet.tsx` into sub-files; eliminate `stores/*` -> `features/*` and `components/*` -> `features/*` reverse imports; rename `App.tsx` -> `app.tsx`; decompose >500 LOC mega-files (`graph-view.tsx`, `chat-center-pane.tsx`, `api.ts`, `service.go`, `loop_factory.go`, `acp.go`). |
| `E7-4` (`f-375ece9a`) | Complete `solidjs-ui` & `DESIGN.md` polish pass (a11y, `@utility tnum`, per-route `<ErrorBoundary>`, storage & tokens) | `task` | `P2` | `E1-3` (`f-7a1bc6f7`), `E2-1` (`f-e93909d9`) | `index.css`, `app-screen-outlet.tsx`, `core/constants.ts`, `chats-types.ts`, `graph-view.tsx`, `lookup/graph-canvas.tsx`, `task-model.ts`, `workbench-checks-panel.tsx`, `rollup-preview-modal.tsx`, `tracker-view.tsx`, `model-picker-popover.tsx`, `agent-picker-popover.tsx`. Define `@utility tnum` + `prefers-reduced-motion` + `h-dvh`; wrap all 10 routes in `<ErrorBoundary>`; flatten card-in-card nesting; replace raw `<div onClick>` / `.map()` / `tabIndex` / Kobalte-replaced hand-rolled popovers; move all storage keys to `constants.ts` + `storage.ts`; standardize UI copy in English; add `0ms` `pointerdown` feedback & `HoldToConfirmButton`. |

### Epic E8 (`f-a5d9838d`) — Provider Registry (`AgentProvider`, Cursor/OpenCode Fixes, Pi) & Wails Desktop Integration
| ID | Title | Kind | Priority | Dependencies | Affected Files & Acceptance Criteria |
| --- | --- | --- | --- | --- | --- |
| `E8-1` (`f-6cc1dc62`) | Fix OpenCode `AccessMode`, Cursor `readonly`/`FABRIK_CANVAS_DIR`, `TimeoutSeconds` & SSE hang | `bug` | `P0` | `E3-5` (`f-d469cf9e`) | `cli/internal/canvasacp/opencode.go`, `opencode_server.go`, `runtime.go`, `canvasstore/config.go`, `features/settings/providers-pane.tsx`. Honor `AccessMode` in OpenCode; stop marking `queue-build` agents `readonly: true` in Cursor; propagate `FABRIK_CANVAS_DIR` to Cursor MCP; wire `TimeoutSeconds` config; guard OpenCode SSE parent-idle timeout; fix `ProvidersPane` stale-closure clobbering & false `'Timeout saved'` toast. |
| `E8-2` (`f-de35b1ec`) | Introduce unified `AgentProvider` interface & extensible Pi / CLI adapters | `feature` | `P2` | `E8-1` (`f-6cc1dc62`) | `cli/internal/canvasacp/`, `cli/canvasapi/acp.go`, `features/settings/providers-pane.tsx`. Define `AgentProvider` (`Supports`, `RunSession`, `SummarizeOutcome`, `TriageDropItems`, `ExecuteBuild`); stop hardcoding only `'opencode' | 'cursor'`; add Pi CLI adapter & provider discovery. |
| `E8-3` (`f-44814990`) | Add Wails v3 native desktop features (`CanvasProjectTabs`, OS File Drop, Global Hotkey, System Tray) | `feature` | `P2` | `E5-1` (`f-fe9badb9`) | `gui/main.go`, `features/workspace/project-tabs.tsx`, `header-bar.tsx`, `window-chrome.tsx`. Wire `EnableFileDrop` + OS quick-drop global hotkey + `CanvasProjectTabs` switcher + macOS traffic-light detection + optional System Tray. |
| `E8-4` (`f-5ee6b341`) | Resolve `FlowsView` / `WorkflowEngine` & `Unkernel` scope (Complete or Park) | `task` | `P3` | — | `cli/internal/scheduler/workflow.go`, `cli/canvasapi/workflows.go`, `gui/unkernel_assets.go`, `lib/unkernel-runner.ts`, `features/flows/*`. Based on Decision #1 & #7: either implement real `subagent.*` execution, branching, persistence, resume, and fixed `unkernel` asset serving, or hide `/flows` behind an experimental feature flag. |
