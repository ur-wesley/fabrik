---
wiki_schema: 2
slug: desktop-gui-shell
title: Desktop GUI Shell
kind: subsystem
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - gui/app.go
    - gui/main.go
    - gui/rpc_chat.go
    - gui/frontend/src/App.tsx
    - gui/frontend/src/router.tsx
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Desktop GUI Shell

This page covers the desktop app shell in `gui/`: how the Go host boots, registers RPC services, hosts terminal and scheduler lifetimes, and renders SolidJS screens. For building installers and running checks, see [Building Testing Releases](building-testing-releases.md). For repo layout and contributor workflows, see [Development Guide](development.md).

## Overview

The user meets this subsystem as the `Fabrik` desktop window: a frameless 1280×800 window with file-drop enabled, titled `Fabrik`, described in code as `Fabrik Desktop GUI — Kanban, Memory, and Code Lookup`. On launch they land in the `overview` screen inside `FabrikShell`; `settings` always resolves to `/settings/$section` with a default `workspace` section, and a `gallery` screen exists only in dev builds. The shell is a SolidJS single-page app served from embedded `frontend/dist` assets: `App` mounts `AppProvider`, `RouterLocationSync`, and `FabrikShell`, while `fabrikRouter` uses hash history and an `app-shell` layout route with `AppScreenOutlet` and error screens.

All privileged work happens behind twelve Go RPC services registered on that window: `Workspace`, `Issues`, `Memory`, `Graph`, `Git`, `Terminal`, `Desktop`, `Canvas`, `Chat`, `Scheduler`, `Workflows`, and `QuickReach`. From the chat screen the user picks an ACP provider and model, starts a session scoped to a board, and streams turns with live patch events, board-refresh hints, interrupt/cancel, question forms, permission approvals, history, rename, archive, thinking/agent/access-mode switches, and title generation. Terminal users get persistent PTY sessions from a shared manager; scheduler users get recovered orphan jobs on startup and clean shutdown on exit; file drops, native open-folder dialogs, browser opening, and OS notifications are all bridged through the same host. No literal CLI invocation strings, MCP tool names, or config keys are defined in the five files read here — backend delegation is represented by `clirunner.Runner` clients and `canvasapi` calls, so this page names only the screens, services, and methods actually verified.

Sources: [gui/main.go:L41-L76](gui/main.go#L41-L76), [gui/app.go:L24-L47](gui/app.go#L24-L47), [gui/frontend/src/App.tsx:L1-L13](gui/frontend/src/App.tsx#L1-L13), [gui/frontend/src/router.tsx:L20-L38](gui/frontend/src/router.tsx#L20-L38)

## How it works

Boot is linear and owned by `main()` in `gui/main.go`. It calls `NewApp(nil)`, defers `Shutdown()`, recovers scheduler orphans, adds the notification service to the RPC set, creates a Wails `application.App` named `Fabrik` with `AssetFileServerFS(assets)` serving the embedded frontend, opens one `WebviewWindow` at `/` with `Frameless: true` and `EnableFileDrop: true`, wires `BindRuntime`, then blocks in `app.Run()`.

`NewApp(emitter)` in `gui/app.go` builds the shared backend graph before any window exists. It calls `canvasapi.Init()`, creates a cancellable `context.Context`, an `events.Hub`, a `clirunner.Runner`, a `terminal.Manager`, a `desktop.Notifier`, a `launcher.Manager`, and a `quickreach.Store`. It then wires Canvas flow emitters into that hub — `SetFlowSandboxEmitter`, `SetWikiProgressEmitter`, and `SetFlowNotifyHandler` which turns workflow events into OS notifications with IDs like `flow-<runID>-<nodeID>` — and constructs the twelve domain services, passing the runner to workspace/issues/memory/graph clients, the terminal manager to `TerminalService`, the notifier to `DesktopService`, and the hub to `Chat`, `Scheduler`, `Workflows`, and `QuickReach`.

RPC exposure is `App.Services()`, which wraps each service with `application.NewService`. `BindRuntime` connects the hub to `wailsApp.Event.Emit`, plugs `Browser.OpenURL` into desktop and QuickReach file opening, installs three native dialog helpers (`QuickReach.pickPaths` for files versus dirs, `Workspace.pickDir` for project folders, `Workspace.pickCLIFile` for locating the CLI binary), subscribes to `WindowFilesDropped` and re-emits it as `desktop:files-dropped` with a deduplicated `desktopFilesDroppedPayload`, and attaches the notifier runtime plus window focus/raise. `Shutdown()` cancels the context, shuts down terminals and launcher, closes the QuickReach store, and calls `canvasapi.SchedulerShutdown()`.

```mermaid
graph TD
  main["gui/main.go:main()"] --> NewApp["gui/app.go:NewApp()"]
  NewApp --> Hub["events.Hub"]
  NewApp --> Runner["clirunner.Runner"]
  NewApp --> TermMgr["terminal.Manager"]
  NewApp --> LaunchMgr["launcher.Manager"]
  NewApp --> ChatSvc["ChatService"]
  NewApp --> SchedSvc["SchedulerService"]
  NewApp --> TermSvc["TerminalService"]
  main --> Services["App.Services(): application.NewService()"]
  Services --> WailsApp["application.App: AssetFileServerFS(assets)"]
  WailsApp --> Win["WebviewWindow: / + Frameless + EnableFileDrop"]
  Win --> BindRuntime["App.BindRuntime()"]
  BindRuntime --> Hub
  Hub --> Frontend["FabrikShell + fabrikRouter"]
  ChatSvc --> CanvasAPI["canvasapi.StreamChatWithAttachments"]
  TermMgr --> TermSvc
  main --> Shutdown["App.Shutdown()"]
  Shutdown --> TermMgr
  Shutdown --> CanvasAPI
```

The key design decision is that the frontend never touches SQLite, PTYs, or ACP subprocesses directly. It calls typed `ChatService`, `TerminalService`, and `SchedulerService` methods over RPC and subscribes to hub events re-emitted as Wails events. That keeps streaming, cancellation, and cross-service notifications — chat patches, board-changed hints, file drops, workflow progress — on one event bus with concrete payload types.

Sources: [gui/app.go:L50-L117](gui/app.go#L50-L117), [gui/app.go:L119-L219](gui/app.go#L119-L219), [gui/main.go:L50-L76](gui/main.go#L50-L76), [gui/frontend/src/App.tsx:L6-L12](gui/frontend/src/App.tsx#L6-L12)

## Chat RPC bridge

`ChatService` in `gui/rpc_chat.go` is a thin, JSON-safe adapter over `canvasapi`. Discovery and provisioning come first: `ACPDiscovery()` returns `DiscoverACP()` results, `ListModels(provider)` lists models per provider, `CheckProviderVersions(force)`, `InstallOrUpdateProvider(provider)`, and `UpdateAllProviders()` manage provider binaries, and `ACPUsage(force, includeQuota)` reports usage with a non-nil `Providers` slice guarantee. The frontend typically calls discovery, then `ListModels`, then `Start` or `StartWithOptions`.

Session creation takes `boardID, provider, model, scopeJSON` plus, in the options variant, `agent, thinkingLevel, accessMode`, delegating to `StartChat` or `StartChatWithOptions`. `Warmup(boardID, provider)` is fire-and-forget pre-warming. Sends are split: `Send` is a single request/response that normalizes `Events` and `Replies` to non-nil slices, while `SendStream` delegates to `SendStreamWithAttachments(sessionID, message, attachmentsJSON)` for progressive UI.

`SendStreamWithAttachments` is the lifecycle to understand. It trims the session ID, calls `StreamChatWithAttachments` with a per-step callback, and for each `CanvasPatchEvent` emits `CanvasEventChatPatch` with `{session_id, index, event}`. It tracks two flags via `isDelegationTool` — matching `subagent`, `task`, `execute`, `delegate` — and via `BoardDirty` or non-empty `Op`. Any board-dirty step also emits `CanvasEventChatBoardChanged`. On error it emits `CanvasEventChatError` and returns the error; on success it normalizes slices, emits a synthetic board-changed event if delegation happened without an explicit refresh, then emits `CanvasEventChatDone` with the replies and returns the full `CanvasChatSend`. Interruption is separate from cancellation: `Interrupt` pauses the turn, `Cancel` aborts it.

Human-in-the-loop turns use `ReplyQuestion(sessionID, formID, answerJSON)` which parses the JSON string into `map[string]any` and rejects malformed input with `fabrik: invalid answer json`, `RejectQuestion`, and `ReplyPermission(sessionID, requestID, decision, message)`. `RecommendQuestion` returns field-level recommendations with a non-nil `Fields` map. Session maintenance is `History(sessionID, limit)`, `ListSessions(boardID)`, `GetSession(id)`, `Close`, `SetThinking`, `SetAgent`, `SetAccessMode`, `Archive(sessionID, archived)`, `Rename`, `SetScope`, and `GenerateTitle(sessionID, userMessageOverride, heuristicTitle)` which falls back to the first user message in history and then the stored session title before calling `GenerateTitle`.

| Method | Location | Responsibility |
|---|---|---|
| `ACPDiscovery`, `ListModels`, `CheckProviderVersions`, `InstallOrUpdateProvider`, `UpdateAllProviders` | `gui/rpc_chat.go:L42-L71` | Provider discovery, model listing, install/update |
| `Start`, `StartWithOptions`, `Warmup` | `gui/rpc_chat.go:L73-L87` | Create scoped chat session, pre-warm provider |
| `Send`, `SendStream`, `SendStreamWithAttachments` | `gui/rpc_chat.go:L89-L146` | Send turn, stream patch/board-changed/done/error events |
| `Interrupt`, `Cancel` | `gui/rpc_chat.go:L148-L154` | Pause versus abort in-flight turn |
| `ReplyQuestion`, `RejectQuestion`, `ReplyPermission`, `RecommendQuestion` | `gui/rpc_chat.go:L156-L186` | Answer forms, approve/deny tool permission |
| `History`, `ListSessions`, `GetSession`, `Close`, `SetThinking`, `SetAgent`, `SetAccessMode`, `Archive`, `Rename`, `SetScope`, `GenerateTitle` | `gui/rpc_chat.go:L188-L248` | History, lookup, lifecycle, and display metadata |

Sources: [gui/rpc_chat.go:L37-L87](gui/rpc_chat.go#L37-L87), [gui/rpc_chat.go:L99-L154](gui/rpc_chat.go#L99-L154), [gui/rpc_chat.go:L156-L226](gui/rpc_chat.go#L156-L226), [gui/rpc_chat.go:L228-L248](gui/rpc_chat.go#L228-L248)

## Scheduler, terminal, and desktop runtime hosting

Scheduler and terminal sessions are hosted as long-lived Go objects owned by `App`, not by the window. `terminal.NewManager(hub)` owns all PTY sessions and is injected into `TerminalService{mgr: termMgr}`; `launcher.NewManager(hub)` owns launcher jobs; `SchedulerService{emit: hub}` fronts `canvasapi` scheduler state. On startup `main()` calls `Scheduler.RecoverOrphans()` before the window opens, so jobs orphaned by a prior crash reappear. On exit `Shutdown()` cancels the shared context, calls `terminals.Shutdown()` to close PTYs, `launcher.Shutdown()` to stop launch jobs, closes `quickReachStore`, and calls `canvasapi.SchedulerShutdown()` to stop active scheduler jobs. The context created in `NewApp` is also passed to `GitService` and `QuickReachService`, so cancellation propagates to diff and lookup work.

The desktop runtime adds three capabilities around those sessions. First, notifications: `desktop.NewNotifier(hub)` is attached via `AttachRuntime(ns, focusWin)` where `focusWin` un-minimises, shows, and focuses the window, and `ns.OnNotificationResponse` routes clicks back to the notifier; flow events become OS notifications through the handler installed in `NewApp`. Second, native dialogs and browser: `BindRuntime` sets `Desktop.browserOpen` to `wailsApp.Browser.OpenURL` and reuses it for QuickReach, with `pickPaths`, `pickDir`, and `pickCLIFile` configuring titles, file-versus-directory filters, initial directories via `ResolveInitialDialogDir`, and `repopath.CleanAbs` normalization. Third, file drop: `EnableFileDrop: true` plus the `WindowFilesDropped` handler builds a `desktopFilesDroppedPayload{zone, group_id, pin_to_rail, files}` by deduplicating and cleaning absolute paths and copying `data-drop-zone`, `data-group-id`, and `data-pin-to-rail` attributes from `DropTargetDetails`, then emits `desktop:files-dropped` only when at least one file survives.

| Component | Location | Responsibility |
|---|---|---|
| `terminal.Manager` + `TerminalService` | `gui/app.go:L30-L40` | Own PTY sessions, expose terminal RPC |
| `launcher.Manager` | `gui/app.go:L32-L58` | Own launcher jobs, shutdown on exit |
| `SchedulerService` + `RecoverOrphans` | `gui/main.go:L45-L45` | Recover orphan jobs on boot, stop on shutdown |
| `desktop.Notifier` + `focusWin` | `gui/app.go:L201-L218` | OS notifications, raise window on response |
| `desktopFilesDroppedPayload` + `buildFilesDroppedPayload` | `gui/app.go:L232-L260` | Deduplicated file-drop event with zone/group/rail |

Edge cases are handled where drops and dialogs meet the filesystem: empty clean paths are skipped, duplicate drops are collapsed via a `seen` map, missing `DropTargetDetails` yields an empty zone rather than an error, cancelled dialogs return empty strings or nil without emitting, and shutdown is idempotent through nil-checked cancel and ignored close errors.

Sources: [gui/app.go:L24-L47](gui/app.go#L24-L47), [gui/app.go:L201-L230](gui/app.go#L201-L230), [gui/app.go:L232-L260](gui/app.go#L232-L260), [gui/main.go:L41-L48](gui/main.go#L41-L48)

## Routing and screens

The frontend shell in `gui/frontend/src/router.tsx` is a hash router so the embedded `file://`-style asset server never needs server rewrites. `createHashHistory()` plus `createRouter({routeTree, history: hashHistory, defaultPreload: false})` defines navigation; `App` in `App.tsx` wraps everything in `AppProvider` for shared context, mounts `RouterLocationSync` to keep location state in sync, and renders `FabrikShell` as the persistent chrome.

Routes form a small tree. `rootRoute` validates root search via `parseRootSearch` and lazy-loads `App`. `indexRoute` at `/` immediately redirects to `/$screen` with `screen: 'overview'`. `app-shell` validates screen search via `parseScreenSearch` and renders `AppScreenOutlet` with `OutletErrorScreen`. `screenRoute` at `/$screen` parses `raw.screen` through `isScreen`, falling back to `overview` for unknown values, and redirects `settings` to `/settings/$section` with `section: 'workspace'`. `overview` adds three child routes under `app-shell`: `/overview`, `/overview/wiki`, and `/overview/$section` which parses `raw.section` through `normalizeOverviewSubroute`; `/overview/$section` redirects `wiki` to `/overview/wiki` and any other section back to `/overview`. `/settings` redirects the same way, while `/settings/$section` normalizes via `normalizeSettingsSection` and self-corrects mismatched URL segments. `gallery` at `#/gallery` is compiled in only when `import.meta.env.DEV` is true, so release builds drop both the route and its lazy import.

| Route | Location | Responsibility |
|---|---|---|
| `/` → `/$screen=overview` | `gui/frontend/src/router.tsx:L20-L30` | Default landing redirect |
| `/$screen` in `app-shell` | `gui/frontend/src/router.tsx:L40-L63` | Canonical screen outlet, unknown screens fall back to `overview` |
| `/overview` in `app-shell` | `gui/frontend/src/router.tsx:L65-L68` | Overview index route |
| `/overview/wiki` in `app-shell` | `gui/frontend/src/router.tsx:L70-L73` | Overview wiki subroute |
| `/overview/$section` in `app-shell` | `gui/frontend/src/router.tsx:L75-L96` | Normalized overview section, redirects `wiki` to `/overview/wiki` and others to `/overview` |
| `/settings` → `/settings/$section=workspace` | `gui/frontend/src/router.tsx:L98-L109` | Settings default section |
| `/settings/$section` | `gui/frontend/src/router.tsx:L111-L129` | Normalized settings section with segment correction |
| `/gallery` (dev only) | `gui/frontend/src/router.tsx:L133-L139` | UI gallery, stripped from release builds |

Versioning follows the same embedded-asset logic: `GetAppVersion()` prefers the `-ldflags`-stamped `AppVersion`, then `frontend/package.json` `version`, then `dev`. `WorkspaceService` receives that version at construction so the settings/workspace screen can display it.

Sources: [gui/frontend/src/router.tsx:L15-L38](gui/frontend/src/router.tsx#L15-L38), [gui/frontend/src/router.tsx:L40-L96](gui/frontend/src/router.tsx#L40-L96), [gui/frontend/src/router.tsx:L98-L129](gui/frontend/src/router.tsx#L98-L129), [gui/frontend/src/router.tsx:L133-L161](gui/frontend/src/router.tsx#L133-L161), [gui/main.go:L22-L39](gui/main.go#L22-L39)
