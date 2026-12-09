# T3 Code-Style Inline Build Chat, Canvas-to-Chat Spawning & Tracker Retirement

## Goal Description

Unify Fabrik around **one execution primitive — the inline Chat Thread (`CanvasACPSession`)** — combining T3 Code's thread-first cockpit with Fabrik's spatial Canvas as the optional visual idea/plan workbench, while hard-deleting the GUI Tracker screen and 6-gate FlowStageBar ceremony.

## Locked Decisions

1. **Canvas → Build Navigation (`1a`):** Clicking **Build** on a Canvas card generates a new Build chat and navigates straight into **Chat** with that thread focused, showing a 1-click **`← Back to Canvas`** breadcrumb pill in the thread header (plus the scoped Mini-Canvas in the right pane).
2. **Worktree Isolation (`2a` — Smart Auto):** Newly spawned Build threads run on the local checkout when no other Build thread is active on that repo, and **automatically provision an isolated git worktree** (`fabrik/build-<slug>-<short>`) whenever another Build thread is already running on the same repo (or whenever the user toggles **Worktree** on).
3. **Hard-Delete `features/tracker/` (`3b`):** Permanently delete `gui/frontend/src/features/tracker/`, `BuildRunCard`, `ChatContextBuilds`, and the 6-gate `FlowStageBar` / `useChatFlow` / `useStageAgent` / `useAgentHandoff` stack. Remove `'tracker'` from `Screen`, routing, hotkeys, Lattice presets, command palette, and footer/header chrome. Extract pure formatters (`formatTokenCount`, `shortModelLabel`, `formatElapsedFromStart`) to `gui/frontend/src/lib/format-metrics.ts`. Coerce legacy `#/tracker` URLs to `'chats'` in `screenFromLocation`. Keep headless Go `cli/internal/scheduler` intact for CLI/Flows.
4. **Multi-Select Build on Canvas (`4a`):** Selecting 2+ Canvas cards and clicking **Build** spawns 1 combined Build chat scoped to all selected cards; the split-button caret offers **"Build each in parallel worktree chats"** to fan out N isolated Build threads.

## Waves

- **Wave 1:** Migration `035_inline_build_threads.sql` (`thread_kind`, `parent_session_id`, `build_status`), `canvasstore` CRUD, `canvasapi.SpawnBuildChat` + `ListSessionDiffStats` + `build_status` lifecycle transitions, `gui/rpc_chat_control.go` RPCs + `remote_access_overrides.go` + `go generate` + `wails3 generate bindings` + frontend `lib/api` wrappers.
- **Wave 2:** 3-mode composer (`Discuss` / `Plan` / `Build`, `Shift+Tab`), T3 Code composer worktree toggle, simplified empty state, updated slash commands, upgraded ping-pong/plan/build prompt templates, upgraded `LivingPlanCard` (`Build in new chat` / `Build here` / `Sync to Canvas`), `Pin to Canvas` message action, inline `Verify`/`Ship` on `ChangeSetCard`, remove `ChatFlowBars`/`useStageAgent`/`useAgentHandoff` from `ChatCenterPane`.
- **Wave 3:** Extract `lib/format-metrics.ts`, wire Canvas single & multi-select Build/Verify to `SpawnBuildChat` (with Smart Auto worktree + jump to Chat with breadcrumb), remove rigid kind/issue Build gates on Canvas cards, replace `CanvasQueueJob` status badges on Canvas cards with live Build-thread status + diff stats.
- **Wave 4:** Upgrade `ChatThreadList` into T3 Code live fleet monitor (`All | Builds | Archived` filter, Active/Needs-Input pinned section, role badge + worktree branch + `+add -del` diff pill), clean `ChatCenterHeader` (`← Canvas` / `← Plan` breadcrumb, diff stat pill, no Tracker button), consolidate `ChatContextSidebar` from 8 tabs to 5 (`Diff | Files | Terminal | Canvas | Info`) and delete `ChatContextBuilds`.
- **Wave 5:** Hard-delete `gui/frontend/src/features/tracker/**`, `BuildRunCard`, dead `features/chats/build-flow/*` ceremony files, remove `'tracker'` from `Screen` and all shell/router/hotkey/Lattice/palette/footer/notification/`features/next` files.
