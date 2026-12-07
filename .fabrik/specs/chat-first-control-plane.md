# Hardened Plan: Chat-First Control Plane & `t3code`-Inspired Agent/Provider Architecture (v2)

## Goal Description

Make **Chat** the single, end-to-end control plane ("cockpit") in Fabrik so every workflow—shaping, planning, delegating, dispatching builds, answering subagent prompts, inspecting diffs/logs, isolating worktrees, and shipping commits/PRs—can be run and supervised **entirely from a chat thread**, while **Canvas, Tracker, Tasks, Flows, and Overview** act as live visualization and control lenses over the exact same state.

This hardened v2 plan extends the initial design with an exhaustive audit of **failure modes, race conditions, security boundaries, remote-access codegen, crash recovery, Windows file-handle locking, all 5 provider adapters, and existing shell/workbench collisions**.

---

## Audit: Current Gaps in Fabrik vs. `t3code` (Verified Against Code)

| Area | Verified Current State in Fabrik | `t3code` Pattern (`pingdotgg/t3code`) | Hardened Target Design |
|---|---|---|---|
| **Dispatch from Chat** | `canvas_queue(action="process")` is hard-refused under `FABRIK_MCP_AGENT=1` (`cli/internal/mcpserver/canvas_think.go:272`). `canvas-dispatch.md:11-12` forbids pre-enqueueing and starting the queue. | `Orchestrator.ts` + `OrchestratorMcpService.ts` + `McpToolAccess.ts` route both UI commands and MCP calls through one serialized control plane with caller-scope checks. | **Authenticated Host IPC (`<canvasDir>/host.json`) + Unified Dispatcher**: MCP tools call the live GUI/headless host (in-process fallback for CLI-only), enforcing committed session policy under lock before starting/pausing/cancelling/retrying builds. |
| **Post-Dispatch Continuation** | Chat goes silent after `Build it`. `origin_session_id` exists only in `thought.meta_json` (`anchor-thread.ts:58`), not on `canvas_queue_jobs`. No automatic wake-up when builds finish. | `ProviderContinuationService.ts` dispatches idempotent wake turns on terminal child states with generation/disposition guards and retry backoff. | **`ChatContinuationService`**: Persist `origin_session_id` + `origin_turn_id` on `canvas_queue_jobs` and `canvas_delegated_tasks`; emit inline summary + idempotent auto-continue turn with circuit breaker (max 3 auto-turns without user input) and `queue_paused` respect. |
| **Subagent Questions & Permissions** | Headless queue hard-fails on any `EventKindQuestion` (`scheduler_executor.go:449-455`: `"interactive question not supported in headless queue"`). `subagent_run` blocks synchronously without UI streaming. | `DelegatedTaskQuestionReactor.ts` forwards pending child questions to the parent thread and cancels stale wakes once answered. | **Forwarded Prompt Reactor**: Surface pending child/job questions & permissions directly inside the parent Chat thread (with cancel-on-resolve) instead of aborting the job. |
| **Cross-Process Sync & Migrations** | GUI sniffs MCP tool names (`BoardDirty` in `stream_decoder.go:156`). Highest canvas migration is **`028_chat_artifacts.sql`** (not `024`). `sync_snapshot_test.go` asserts synced tables. | Event-sourced `EventStore` + `ProjectionStore` + `LiveStreamBudget.ts` (item + serialized byte caps). | **Migration `029_control_plane_and_worktrees.sql`**: Transactional `canvas_changes` outbox table (explicitly excluded from git sync snapshots) + host watcher + bounded live stream buffers (`maxItems` + `maxBytes`). |
| **Provider Capabilities & Expiry** | Fixed 5-provider singleton registry (`acp_discovery.go:58-68`). Ad-hoc provider checks in UI. Stale `--resume` / `-s` / `--conversation` IDs fail turns outright. | `ProviderInstanceRegistry.ts` (multi-instance + live presentation), `ProviderAdapterRegistry.ts` (version/compat gate + `Capabilities`), `CommandPolicy.ts`. | **`ProviderCapabilities` + `ProviderInstanceRegistry` + Auto-Replay on Stale Session**: Shared capability matrix over Wails bindings, multi-profile instances, pre-turn health gate, and transparent 1-shot retry via `replay_pending` if a native session ID expired. |
| **Agent Policy & Privilege Ceilings** | `claude_args.go:120` only adds `--disallowedTools` for `architect`. `cursor_args.go:36-53` and `antigravity_args.go:35-50` don't restrict `general`/`canvas`/`discuss`/`dispatch`. `/build` vs `/build <text>` splits `dispatch` vs `build`. | `DispatchModeLimit.ts` + `ProviderAdapterV2RuntimePolicy` enforce ceilings (`maxRuntimeMode`, `interactionMode`) uniformly across every adapter and delegated child. | **Uniform Tool Policy + Privilege Ceiling**: Enforce `NonCode` / `VerifyOnly` / `CodeEdit` across all 5 providers; prevent read-only/non-code sessions from escalating via `hostipc` or `thread_delegate`; unify `/build` routing. |
| **Crash Recovery & Checkpoint Safety** | `recoverOrphanedRunning` (`queue_recovery.go:81`) only runs when `ProcessBoard` is manually started. `UndoTurnFiles` (`acp_chat_checkpoint.go:247`) only checks `GetActiveChatTurn(sid)`, ignoring active scheduler jobs or sibling threads writing to the same repo! | `ProviderRuntimeRecoveryService.ts` reconciles all orphaned runs/sessions on startup & shutdown; `CheckpointRestoreSafety.ts` checks sibling writers sharing a worktree. | **Global Startup Reconciler + Shared-Tree Restore Guard**: Sweep all boards/delegates on startup (pausing auto-continuations like `PauseQueuedSessionsOnStartup`); refuse file restore/rewind when any active job or sibling thread owns the same working tree. |
| **Remote Host & Auth Codegen** | Every RPC method must match `remote_access_overrides.go` + `cmd/gen-remote-pathargs`, and every Wails event must be scoped in `remote_access_resolve.go` / `server_host.go`. | Explicit `McpToolAccess.ts` capability/environment checks + fail-closed scoping. | **Full Remote Parity**: Register all new RPCs in `remote_access_overrides.go`, regenerate pathargs, scope all new events by repo/session in `remoteEventScope`, and gate UI controls via `useRemotePermissions()`. |
| **Navigation & Workbench Collision** | `DEFAULT_SCREEN = 'overview'` (`constants.ts:103`), **AND** `router.tsx:82` hardcodes `'overview'`. `RightWorkbenchSidebar` (`fabrik-shell.tsx:301`) already exists alongside `ChatContextSidebar` (`chats-view.tsx`). | Root `_chat.tsx` layout + single unified `RightPanelSurfaceContent.tsx` (`diff`, `files`, `terminal`, `preview`, `issue`, `pull-request`, `thread`). | **Slot #1 Chat + Single Unified Right Workbench**: Update both `constants.ts` and `router.tsx:82` to `DEFAULT_SCREEN = 'chats'`; keep `RightWorkbenchSidebar` disabled on `'chats'` while extending `ChatContextSidebar` with `TerminalSurfaceArea` handoff + **Interactive Mini-Canvas** so there is never a duplicate right sidebar or PTY conflict. |

---

## User Review Required

> [!IMPORTANT]
> **1. Navigation & Default Screen (`DEFAULT_SCREEN = 'chats'` + `router.tsx:82`)**
> Moves `Chat` to slot #1 in `HeaderBar` and sets `DEFAULT_SCREEN = 'chats'` in both `core/constants.ts` and the fallback parser in `router.tsx:82`. Existing deep links (`#/graph`, `#/tracker`, etc.) continue to work. For returning users who already have `STORAGE_ACTIVE_SCREEN_KEY = 'overview'` saved in `localStorage`, their last-visited screen is preserved unless they reset workspace prefs (no jarring forced hijack of an open session).

> [!IMPORTANT]
> **2. Unified `/build` vs Direct `/do` Routing**
> Bare `/build` and `/build <scope|note>` both route through `dispatch` + Host Scheduler (producing a tracked `BuildRunCard` + Canvas linkage). Quick single-turn code edits without Canvas/Queue overhead use **`/do <edit>`** or selecting the **`Build`** agent explicitly.

> [!WARNING]
> **3. Security & Privilege Ceiling on Agent Dispatch (`hostipc` + `DispatchModeLimit`)**
> Giving chat agents the ability to start builds, spawn async subagents, create worktrees, and ship commits requires strict server-side authorization:
> - Every MCP subprocess receives a host-minted per-session HMAC token (`FABRIK_HOST_TOKEN`) bound to `(session_id, board_id)`.
> - The host re-reads the session's **committed** `access_mode`, `agent`, `archived_at`, and repo binding from SQLite under lock before running any mutating host action.
> - A `read-only` session or a Home/Scratch board (no `repo_path`) is **hard-denied** from escalating into code-writing builds, worktrees, or git ship actions.
> - `git_ship` (`push`, `pr`) respects project/thread approval gates: in `manual` or `guided` flow modes, `push`/`pr` require explicit user confirmation (inline interactive confirm card) before executing.

> [!WARNING]
> **4. Windows Worktree Cleanup & Lock Release**
> On Windows, open `opencode serve` daemons, PTY shells (`TerminalDock`), or `fabrik mcp` processes lock worktree directories and break `git worktree remove`. Removing a thread worktree will gracefully stop any terminal tab and OpenCode server bound to that worktree path before running `git worktree remove` + `git worktree prune`.

---

## Architecture & Failure-Mode Control Flow

```mermaid
flowchart TB
    subgraph UI ["Chat Cockpit (Slot #1 / Default Screen)"]
        Header["ChatCenterHeader\n(Worktree Chip · Ship Menu · Workbench Toggles)"]
        Stream["AgentStreamConsole\n(LivingPlanCard · BuildRunCard · DelegatedThreadCard · Forwarded Prompts)"]
        Composer["ChatComposer\n(Capabilities-Gated Modes · Queue/Steer · Rich @ & /)"]
        WB["Chat Right Workbench (Single Right Pane)\n(Mini-Canvas | Builds | Diff | Files | Terminal | Context | Dynamic Tabs)"]
    end

    subgraph Host ["Unified Host Control Plane (GUI + Headless Server)"]
        IPC["Host IPC Server\n(<canvasDir>/host.json · Loopback HTTP + Session HMAC)"]
        Gate["Policy & Safety Gate\n(DispatchModeLimit · CheckpointRestoreSafety · RemoteAccess)"]
        Cont["ChatContinuationService & QuestionReactor\n(Idempotent Wake · Circuit Breaker · Startup Reconciler)"]
        Sched["Loop Factory Scheduler\n(Sequential/Parallel DAG · Worktree Manager)"]
        Store["SQLite (Migration 029)\n(canvas.db + canvas_changes Outbox)"]
    end

    subgraph Providers ["Normalized Provider Layer (cli/internal/canvasacp)"]
        Reg["ProviderInstanceRegistry + Capabilities Matrix\n(OpenCode · Claude · Cursor · Antigravity · ACP)"]
        Recov["Stale-Session Auto-Replay\n(Clear ProviderSessionID -> replay_pending -> 1x Retry)"]
    end

    UI <-->|"Wails RPC + Scoped Remote Events"| Gate
    Gate --> Reg
    Reg --> Recov
    Reg -->|"MCP: fabrik + FABRIK_HOST_TOKEN"| IPC
    IPC --> Gate
    Gate --> Sched
    Gate --> Store
    Sched -->|"Terminal Run / Prompt Events"| Cont
    Cont -->|"Idempotent Queue/Wake"| Gate
    Store -->|"canvas_changes (seq)"| UI
```

---

## Comprehensive Edge-Case & Hardening Matrix

Every phase below explicitly addresses these verified edge cases:

| # | Edge Case / Failure Mode | Concrete Hardening Behavior |
|---|---|---|
| **E1** | **Multiple Fabrik instances or `go test` running concurrently** | `host.json` lives inside `<canvasDir>/host.json` (honoring `FABRIK_CANVAS_DIR`), never a hardcoded `~/.fabrik/host.json`. File written atomically (`tmp` + `rename`, `0600`) with `{ pid, url, secret, started_at }`. Client checks PID + `GET /v1/health` (250ms timeout) before falling back to headless CLI mode. |
| **E2** | **Stale `host.json` after GUI crash (SIGKILL / power loss)** | Health probe fails fast (≤250ms); stale file is overwritten cleanly on next GUI boot; `Shutdown()` removes `host.json` only if its own `pid` matches. |
| **E3** | **Orphaned `running` queue jobs & delegated threads after crash** | `ReconcileRuntimeOnStartup()` runs once on GUI/headless boot across **all** boards: marks orphaned `running` jobs & delegates `failed/interrupted`, pauses any pending continuations (matching `PauseQueuedSessionsOnStartup`), and emits a resumable banner instead of silently leaving stuck spinners or firing surprise LLM calls on launch. |
| **E4** | **Privilege escalation via MCP (`read-only` session calling `canvas_queue start` or `thread_delegate builder`)** | `hostipc` verifies `FABRIK_HOST_TOKEN` HMAC for `session_id`, loads the session from SQLite, and checks `DispatchModeLimit`: `read-only` denies write builds, write subagents, worktree mutations, and git ship; `non-code` agents cannot spawn `builder` unless dispatching a planned/approved Canvas task or user explicitly triggered `/build`. |
| **E5** | **Home / Scratch board (no `repo_path`)** | `thread_worktree`, `git_ship`, `canvas_promote` (materialize issues), and repo `verify` jobs return clear typed guidance (`"Link a repository to this project first"`) and disable corresponding UI chips with explanatory tooltips. |
| **E6** | **Non-git directory or HEAD-less git repo** | Worktree isolation, checkpoints, and Ship/PR menus check `checkpoint.Available` / `git rev-parse --verify HEAD`; gracefully hide/disable with tooltip reason (`"Initialize git and make an initial commit to enable worktrees & checkpoints"`). |
| **E7** | **Undo Turn / Rewind while another job or sibling thread writes to the same repo** | `CheckpointRestoreSafety` guard in `cli/canvasapi/acp_chat_checkpoint.go` checks: (a) active chat turns on any session sharing the same `RepoRoot` (non-worktree), (b) active `Scheduler` sequential/parallel jobs targeting that `RepoRoot`, and (c) active `thread_delegate` children sharing that `RepoRoot`. Refuses destructive file restore with the exact blocking job/thread ID. |
| **E8** | **Windows file locks when deleting a thread worktree** | `RemoveThreadWorktree` sequence: (1) check dirty status unless `force=true`, (2) cancel active turn/jobs on that worktree, (3) close `TerminalService` sessions whose `cwd` is under `wtPath`, (4) call `defaultACPRegistry.releaseWorkDir(wtPath)` (kills OpenCode server for that cwd), (5) `git worktree remove` + `git worktree prune`, returning actionable error if an external process (e.g. VS Code) still locks the folder. |
| **E9** | **Continuation infinite loop (failing build → auto-continue → retries → fails forever)** | `ChatContinuationService` tracks `(session_id, consecutive_auto_turns)` persisted on the session/run; hard cap at **3 consecutive auto-continuations** without a human user message (reset on any human send), plus deterministic dedupe key `(run_id, generation)` so duplicate events or restarts never double-post. |
| **E10** | **Continuation racing active user turn or paused queue** | If `session.QueuePaused == true` or user clicked **Stop**, `ChatContinuationService` posts only the passive `BuildRunSummary` event (never resumes the agent). If a user turn is in flight, it enqueues at the tail of `canvas_chat_queue` with `source = 'continuation'` (never interrupts the user). |
| **E11** | **Autopilot double-enqueueing a build the agent already started** | `PlanAndEnqueueSubtreeBuild` and `canvas_queue(action="enqueue")` share an atomic active-run check for `(board_id, root_id)` under board lock; `useFlowAutopilot` cancels its countdown immediately upon receiving `canvas-changed` or `canvas-queue-updated` for the root subtree. |
| **E12** | **Stale native provider session (`--resume` / `-s` / `--conversation` rejected)** | Detect provider-specific "session not found / invalid conversation id" error patterns in `acp_chat_stream.go`; on first occurrence per turn (before any assistant output was emitted), clear `provider_session_id`, set `replay_pending = true`, drop cached live handle, and retry ONCE transparently with bounded transcript replay (`acp_chat_replay.go`). |
| **E13** | **Child/Queue job emits `EventKindQuestion` or `EventKindPermission`** | Instead of failing the job (`scheduler_executor.go:454`), `PromptBridge` registers the pending prompt against `origin_session_id`, emits `CanvasEventChatPromptForwarded`, renders an interactive card inside the parent Chat thread, and resolves/unblocks the child/job when the user replies (or rejects cleanly on timeout/cancel). |
| **E14** | **Noisy build logs / huge diffs OOMing WebView or flooding remote clients** | Adopt `t3code`'s `LiveStreamBudget`: cap per-job live stream buffer (`500` events / `2 MB`), coalesce consecutive text deltas on the Go side before emitting Wails events, and truncate `BuildRunCard` log tail to last 200 lines with on-demand full-log fetch. |
| **E15** | **Forking a thread that owns a worktree** | `ForkChat` copies transcript + metadata + `replay_pending = true`, but **never** aliases `worktree_path` (prevents two threads colliding in one worktree); UI offers "Fork on main repo" vs "Fork into new worktree". |
| **E16** | **Remote client permissions & event isolation** | All new RPCs have explicit `remote_access_overrides.go` entries (`CapChat` / `CapRun` / `CapEdit` / `CapGitWrite`) + `go generate` regenerated `remote_pathargs_gen.go` & `remote_access_gen.go`. All new events are scoped by `ResBoard` / `ResChatSession` in `remote_access_resolve.go`. |
| **E17** | **Duplicate Right Sidebar / Terminal Mount Conflict on `ChatsView`** | Keep `WORKBENCH_SCREEN_POLICIES` in `workbench-prefs.ts` disabled for `'chats'`. Extend `useTerminalStore` placement to `'bottom' | 'right' | 'chat'` so switching to the **Terminal** tab inside `ChatsView`'s Right Workbench cleanly moves `TerminalSurfaceArea` without dual-mounting Ghostty. |
| **E18** | **Git Sync (`fabrik sync`) contamination** | `canvas_changes` and `canvas_delegated_tasks` are machine-local runtime tables; explicitly verify `cli/internal/canvasstore/sync_snapshot.go` & `sync_snapshot_test.go` do NOT export them to git snapshots. |

---

## Open Questions

> [!NOTE]
> Please confirm before execution starts (defaults in parentheses will be used if you simply reply `APPROVE`):
> 1. **Chat Tab Label**: Rename `Chats` → **`Chat`** (singular) in the top nav pill while keeping route key `'chats'` internally? *(Default: `Chat` in nav pill, `'chats'` route preserved).*
> 2. **`/build <text>` Routing**: Unify `/build` + `/build <text>` to always dispatch via `dispatch` + Queue, and use **`/do <text>`** (or `Build` agent) for direct single-turn non-queued edits? *(Default: unify `/build` for tracked dispatch; `/do` for direct edits).*
> 3. **Codex Driver Scope**: Build the `t3code`-style `ProviderInstanceRegistry` + `ProviderCapabilities` abstraction over the 5 existing providers (`opencode`, `claude`, `cursor`, `antigravity`, `acp`) in this wave and add `codex` as a follow-up plugin issue, or include a `CodexAdapter` inside this wave? *(Default: harden & unify the 5 existing providers first, with clean driver seam for `codex` next).*

---

## Proposed Changes

Ordered strictly by dependency layer so every wave builds, passes all tests, and is independently shippable.

---

### Wave 1: Unified Control Plane, Migration `029`, Host IPC & Crash Recovery

#### [NEW] [029_control_plane_and_worktrees.sql](file:///d:/projects/fabrik/cli/internal/sqlmigrate/sql/canvas/029_control_plane_and_worktrees.sql)
- `canvas_changes(seq INTEGER PRIMARY KEY AUTOINCREMENT, board_id TEXT NOT NULL, entity TEXT NOT NULL, entity_id TEXT NOT NULL, op TEXT NOT NULL, payload_json TEXT NOT NULL DEFAULT '{}', at TEXT NOT NULL)` + index `(board_id, seq)` + automatic pruning beyond last 5,000 rows per board.
- `canvas_delegated_tasks(id TEXT PRIMARY KEY, parent_session_id TEXT NOT NULL, parent_turn_id TEXT NOT NULL DEFAULT '', child_session_id TEXT NOT NULL, board_id TEXT NOT NULL, agent TEXT NOT NULL, provider TEXT NOT NULL, model TEXT NOT NULL, isolation TEXT NOT NULL DEFAULT 'shared', worktree_path TEXT NOT NULL DEFAULT '', worktree_branch TEXT NOT NULL DEFAULT '', status TEXT NOT NULL, summary TEXT NOT NULL DEFAULT '', error_text TEXT NOT NULL DEFAULT '', delivered_generation INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`.
- `ALTER TABLE canvas_queue_jobs ADD COLUMN origin_session_id TEXT NOT NULL DEFAULT '';`
- `ALTER TABLE canvas_queue_jobs ADD COLUMN origin_turn_id TEXT NOT NULL DEFAULT '';`
- `ALTER TABLE canvas_acp_sessions ADD COLUMN worktree_path TEXT NOT NULL DEFAULT '';`
- `ALTER TABLE canvas_acp_sessions ADD COLUMN worktree_branch TEXT NOT NULL DEFAULT '';`
- `ALTER TABLE canvas_acp_sessions ADD COLUMN base_branch TEXT NOT NULL DEFAULT '';`
- `ALTER TABLE canvas_acp_sessions ADD COLUMN auto_continue INTEGER NOT NULL DEFAULT 1;`
- `ALTER TABLE canvas_acp_sessions ADD COLUMN auto_continue_count INTEGER NOT NULL DEFAULT 0;`
- `ALTER TABLE canvas_chat_queue ADD COLUMN source TEXT NOT NULL DEFAULT 'user';` (`user | continuation`)
- `ALTER TABLE canvas_chat_queue ADD COLUMN dedupe_key TEXT NOT NULL DEFAULT '';` + unique partial index `WHERE dedupe_key != ''` to guarantee idempotent continuation queuing.

#### [NEW] [hostipc](file:///d:/projects/fabrik/cli/internal/hostipc/server.go) (`server.go`, `client.go`, `token.go`, `hostipc_test.go`)
- Loopback HTTP server bound to `127.0.0.1:0` owned by the GUI / headless server (`gui/core_services.go` + `gui/main_headless.go`).
- Descriptor file `<canvasDir>/host.json` (`0600`, atomic temp+rename) storing `{ pid, url, secret_hex, canvas_dir, started_at }`.
- Scoped per-session HMAC bearer token (`MintSessionToken(secret, sessionID, boardID)`) injected into MCP subprocess env as `FABRIK_HOST_TOKEN`, `FABRIK_SESSION_ID`, `FABRIK_TURN_ID`, `FABRIK_BOARD_ID`.
- Endpoints:
  - `GET /v1/health` (250ms client probe; verifies live host)
  - `POST /v1/queue/dispatch` (`enqueue_subtree | start | pause | resume | cancel | retry | status`) — verifies session token + `DispatchModeLimit` against SQLite before executing on the host's live `Scheduler`.
  - `POST /v1/delegate/start|status|cancel` — creates/manages async child threads via host `ChatService`.
  - `POST /v1/worktree/create|status|merge|remove` — manages thread worktree on host with Windows lock teardown.
  - `POST /v1/notify/changes` — wakes host `canvas_changes` watcher immediately.

#### [MODIFY] [canvas_think.go](file:///d:/projects/fabrik/cli/internal/mcpserver/canvas_think.go)
- Remove the hard refusal on `canvas_queue(action="process")` (lines 271–276) when `hostipc.ClientAvailable()` is true.
- Support `action: "list" | "enqueue" | "enqueue_subtree" | "start" | "process" | "pause" | "resume" | "cancel" | "retry"`.
- Always attach `origin_session_id` and `origin_turn_id` from verified env when enqueueing.
- Keep headless CLI fallback (`ProcessBoard` in-process) ONLY when no live host is reachable and `FABRIK_MCP_AGENT != "1"` (or when explicitly running headless CLI automation).

#### [NEW] [changes_watcher.go](file:///d:/projects/fabrik/gui/changes_watcher.go) & [recovery.go](file:///d:/projects/fabrik/cli/canvasapi/recovery.go)
- `changes_watcher.go`: Tails `canvas_changes` by `seq` (woken instantly by `hostipc`, plus 1s `PRAGMA data_version` fallback), batches mutations within 50ms, and emits `CanvasEventBoardChanged` (`canvas-changed`) scoped to `board_id` (and filtered in `remoteEventScope`).
- `recovery.go` (`ReconcileRuntimeOnStartup`): Called during `coreServices` initialization alongside `PauseQueuedSessionsOnStartup()`. Sweeps all boards for orphaned `running` queue jobs & `canvas_delegated_tasks`, marks them `failed` (`"interrupted: app restarted"`), cascades dependent queued jobs, and leaves `queue_paused = true` on affected sessions so restarts never fire unsolicited turns.

---

### Wave 2: `t3code`-Style Provider Capabilities, Instances, Uniform Policy & Auto-Recovery

#### [NEW] [capabilities.go](file:///d:/projects/fabrik/cli/internal/canvasacp/capabilities.go) & [instance_registry.go](file:///d:/projects/fabrik/cli/internal/canvasacp/instance_registry.go)
- Explicit `ProviderCapabilities` struct returned in `ACPDiscovery`:
  ```go
  type ProviderCapabilities struct {
      QueuedMessages       bool `json:"queued_messages"`
      ActiveSteering       bool `json:"active_steering"`
      InterruptTurn        bool `json:"interrupt_turn"`
      InteractiveAsk       bool `json:"interactive_ask"`
      InteractiveQuestions bool `json:"interactive_questions"`
      NativeFork           bool `json:"native_fork"`
      Compact              bool `json:"compact"`
      NonCodeToolBoundary  bool `json:"non_code_tool_boundary"`
      StrongTerminalStatus bool `json:"strong_terminal_status"`
      ResumeSession        bool `json:"resume_session"`
  }
  ```
- Exact per-provider matrix:
  - `opencode`: `InteractiveAsk: true`, `InteractiveQuestions: true`, `Compact: true`, `NonCodeToolBoundary: true`, `ResumeSession: true`
  - `claude`: `InteractiveAsk: true`, `InteractiveQuestions: true`, `NonCodeToolBoundary: true`, `ResumeSession: true`
  - `cursor`: `InteractiveAsk: false`, `InteractiveQuestions: false`, `NonCodeToolBoundary: true` (via `--mode ask`/`--mode plan`), `ResumeSession: true`
  - `antigravity`: `InteractiveAsk: false`, `InteractiveQuestions: false`, `NonCodeToolBoundary: true` (via `--mode plan`), `ResumeSession: true`
  - `acp`: populated dynamically from JSON-RPC `initialize` capability handshake.
- `ProviderInstanceRegistry`: Supports named provider instances (`CanvasConfig.ACP.Instances`, backwards-compatible with existing `CanvasConfig.ACP.Providers` map), live presentation metadata (`display_name`, `accent_color`), and a pre-turn health/compatibility gate (`CheckProviderCompatibility`) returning structured setup errors.

#### [NEW] [policy.go](file:///d:/projects/fabrik/cli/internal/canvasacp/policy.go)
- Single source of truth for agent execution tiers & privilege ceilings (`DispatchModeLimit` from `t3code`):
  - `ToolPolicyNonCode`: `general`, `canvas`, `discuss`, `architect`, `dispatch` (read repo + Fabrik MCP; NO file edits or shell execution).
  - `ToolPolicyVerifyOnly`: `queue-verify`, `tester` (read + bash gates; NO file edits).
  - `ToolPolicyCodeEdit`: `build`, `queue-build`, `builder` (edits + bash per `AccessMode`).
  - `ToolPolicyOrchestrator`: `orchestrator` (read + delegate to allowed subagents; NO direct file edits).
- Enforce uniformly across:
  - [claude_args.go](file:///d:/projects/fabrik/cli/internal/canvasacp/claude_args.go): disallow `claudeCodeTools` for **all** `ToolPolicyNonCode` agents (fixing line 120 where only `architect` was restricted).
  - [cursor_args.go](file:///d:/projects/fabrik/cli/internal/canvasacp/cursor_args.go): force `--mode ask` / `--mode plan` for `ToolPolicyNonCode`.
  - [antigravity_args.go](file:///d:/projects/fabrik/cli/internal/canvasacp/antigravity_args.go): force `--mode plan` for `ToolPolicyNonCode`.
  - [runtime_opencode.go](file:///d:/projects/fabrik/cli/internal/canvasacp/runtime_opencode.go): unify `build` agent registration + pass `FABRIK_HOST_TOKEN`, `FABRIK_SESSION_ID`, `FABRIK_TURN_ID`, `FABRIK_BOARD_ID` in `applyProfileMCPEnv` ([runtime.go](file:///d:/projects/fabrik/cli/internal/canvasacp/runtime.go)).

#### [MODIFY] [acp_chat_stream.go](file:///d:/projects/fabrik/cli/canvasapi/acp_chat_stream.go) & [acp_chat_checkpoint.go](file:///d:/projects/fabrik/cli/canvasapi/acp_chat_checkpoint.go)
- **Stale Provider Session Auto-Replay**: If a provider returns a session-not-found / expired-resume error with zero substantive events emitted, automatically clear `provider_session_id`, set `replay_pending = true`, drop the live handle, and retry the turn ONCE transparently with transcript replay.
- **Checkpoint Restore Safety (`CheckpointRestoreSafety`)**: Add `checkSharedRepoWriters(ctx, repoRoot, excludeSessionID)` before `UndoTurnFiles` and `RewindChat(..., restoreFiles=true)` — refuses restore if any other active chat turn, delegated child, or running scheduler job owns the same working tree!
- **Live Stream Budget**: Enforce both event count (`500`) and serialized byte budget (`2 MB`) in `activeTurnStore` (`acp_chat.go`) so runaway output cannot bloat memory.

---

### Wave 3: Continuation Service, Prompt Forwarding, Async Delegation, Worktrees & Ship

#### [NEW] [continuation.go](file:///d:/projects/fabrik/cli/canvasapi/continuation.go) & [prompt_bridge.go](file:///d:/projects/fabrik/cli/canvasapi/prompt_bridge.go)
- **`ChatContinuationService`** (modeled on `t3code`'s `ProviderContinuationService.ts`):
  - Listens to `Scheduler` run completion/failure events and `canvas_delegated_tasks` terminal transitions.
  - Persists an idempotent system summary event (`build_run_summary` / `delegate_result`) on `origin_session_id`.
  - Checks `auto_continue`, `!queue_paused`, `!archived`, and `auto_continue_count < 3`.
  - Enqueues a `source='continuation'` turn with unique `dedupe_key` (`"cont:" + runID + ":" + gen`) containing per-job statuses, first error lines, and `git diff --stat`, and triggers `drainQueueAsync` if the thread is idle.
  - Resets `auto_continue_count = 0` on every human user message (`sendFromUser`).
- **`PromptBridge`** (modeled on `t3code`'s `DelegatedTaskQuestionReactor.ts`):
  - Replaces the hard error in [scheduler_executor.go](file:///d:/projects/fabrik/cli/canvasapi/scheduler_executor.go#L449-L455) when a job with `origin_session_id != ""` emits `EventKindQuestion` or `EventKindPermission`: registers a pending forwarded request, emits `CanvasEventChatPromptForwarded` to the parent chat thread, blocks with a configurable timeout (default 10m), and delivers the user's answer back to `interactive.ReplyQuestion` / `interactive.ReplyPermission`! Falls back to reject only when no `origin_session_id` exists (true headless CLI).

#### [NEW] [thread_delegate.go](file:///d:/projects/fabrik/cli/canvasapi/thread_delegate.go), [thread_worktree.go](file:///d:/projects/fabrik/cli/canvasapi/thread_worktree.go), [thread_ship.go](file:///d:/projects/fabrik/cli/canvasapi/thread_ship.go), & [mcpserver/thread_tools.go](file:///d:/projects/fabrik/cli/internal/mcpserver/thread_tools.go)
- **Async Delegation (`thread_delegate`, `thread_status`, `thread_cancel`, `thread_read`)**:
  - Spawns a real tracked child `ACPSession` linked via `canvas_delegated_tasks` with optional `provider`, `model`, `isolation: "worktree" | "shared"`.
  - Enforces `maxSubagentDepth = 2` and `DispatchModeLimit` (cannot exceed parent's access ceiling).
  - Non-blocking by default; wakes parent via `ChatContinuationService`.
- **Per-Thread Git Worktrees (`thread_worktree`)** (implements `chat-parity-3` R3.1–R3.3):
  - Creates `<repo>/.fabrik/worktrees/chat-<sessionID>` on branch `fabrik/chat-<slug>-<short>` from HEAD (rejects non-git / HEAD-less / Home boards).
  - `hydrateHandle` (`acp_context.go`) and `EnqueueSubtreeBuild` automatically resolve `sess.WorktreePath` when set.
  - Safe Windows removal: stops bound `TerminalService` tabs + calls `defaultACPRegistry.releaseWorkDir(wtPath)` + cancels active turns before `git worktree remove` + `git worktree prune`.
  - `ForkChat` (`acp_chat_rewind.go`) clears `worktree_path` on the fork (never aliases two threads to one worktree).
- **Ship from Chat (`git_ship`)** (implements `chat-parity-3` R3.4–R3.5):
  - `Commit` (prefilled via `GenerateCommitMessage`), `Push`, `CreatePR` (`gh pr create`, disabled with tooltip if `gh` missing/unauthenticated), `MergeWorktree` (fast-forward or merge commit into `base_branch`, refused when dirty).
  - Posts PR URL / commit SHA back into the thread as a system event.
- **Agent Templates Update**: Update [canvas-general.md](file:///d:/projects/fabrik/cli/internal/tmpl/agents/canvas-general.md), [canvas-architect.md](file:///d:/projects/fabrik/cli/internal/tmpl/agents/canvas-architect.md), [canvas-dispatch.md](file:///d:/projects/fabrik/cli/internal/tmpl/agents/canvas-dispatch.md), and [canvas-queue.md](file:///d:/projects/fabrik/cli/internal/tmpl/agents/canvas-queue.md) so `dispatch` uses the new host-backed tools directly instead of refusing to start builds.

#### [MODIFY] [rpc_chat.go](file:///d:/projects/fabrik/gui/rpc_chat.go), [rpc_scheduler.go](file:///d:/projects/fabrik/gui/rpc_scheduler.go), [remote_access_overrides.go](file:///d:/projects/fabrik/gui/remote_access_overrides.go), [remote_access_resolve.go](file:///d:/projects/fabrik/gui/remote_access_resolve.go)
- Expose Wails RPCs for worktree lifecycle, thread ship, delegated tasks, forwarded prompt replies, and `auto_continue` toggle.
- Register every new RPC in `remote_access_overrides.go` (`CapChat`, `CapRun`, `CapEdit`, `CapGitWrite`) and run `go generate` for `remote_pathargs_gen.go` / `remote_access_gen.go`.
- Scope new events (`canvas-changed`, `canvas-chat-continuation`, `canvas-chat-prompt-forwarded`, `canvas-delegate-updated`) in `remoteEventScope` (`remote_access_resolve.go`).

---

### Wave 4: Reposition Chat Tab & Right Workbench ("Canvas Sugar")

#### [MODIFY] [constants.ts](file:///d:/projects/fabrik/gui/frontend/src/core/constants.ts), [router.tsx](file:///d:/projects/fabrik/gui/frontend/src/router.tsx), [header-bar.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/workspace/header-bar.tsx), [route-lattice-presets.ts](file:///d:/projects/fabrik/gui/frontend/src/stores/route-lattice-presets.ts)
- Set `DEFAULT_SCREEN: Screen = 'chats'` in `constants.ts:103` **and** fix `router.tsx:82` fallback from `'overview' as const` to `DEFAULT_SCREEN`.
- Reposition `Chat` (`id: 'chats'`) to **Slot #1** in `primaryNav` (`header-bar.tsx:170-179`) and `ROUTE_SCREEN_LIST` (`route-lattice-presets.ts:18-30`), followed by a `headerDividerClass` separator and the Visualization & Control lenses (`Canvas`, `Tasks`, `Tracker`, `Flows`, `Overview`, `Next`, `Improve`).
- Add `'cockpit-chat'` Lattice preset (`Chat` 64% primary left + `Canvas`/`Tracker` split right).

#### [NEW] [living-plan-card.tsx](file:///d:/projects/fabrik/gui/frontend/src/components/agent-stream/living-plan-card.tsx), [build-run-card.tsx](file:///d:/projects/fabrik/gui/frontend/src/components/agent-stream/build-run-card.tsx), [delegated-thread-card.tsx](file:///d:/projects/fabrik/gui/frontend/src/components/agent-stream/delegated-thread-card.tsx)
Inline interactive cards inside [agent-stream-console.tsx](file:///d:/projects/fabrik/gui/frontend/src/components/agent-stream/agent-stream-console.tsx) (all adhering to `solidjs-ui` + `DESIGN.md` tokens, `i-mdi-*` icons, Kobalte tooltips, max 1 container level):
- **`LivingPlanCard`**: Single updating card for a thread's draft plan (feature + ordered tasks + deps + acceptance), 1-click **Accept Plan**, **Accept & Build**, and **Focus on Mini-Canvas**.
- **`BuildRunCard`**: Live subscription to `CanvasEventQueueUpdated` + `CanvasEventQueueStream` for the thread's runs; shows wave/DAG progress, per-job rows (`status`, `phase`, `tokens`, `duration`), inline **Pause/Resume**, **Cancel**, **Retry failed**, **Inspect Diff** (opens Diff tab in Right Workbench), and **Auto-continue toggle** (gated by `useRemotePermissions()`).
- **`DelegatedThreadCard`**: Live child subagent card showing provider/model, status, activity tail, **Inspect in Workbench**, and **Cancel**.
- **Forwarded Prompt Card**: Reuses `InteractiveQuestionCard` / `InteractivePermissionCard` tagged with source job/child badge so headless jobs and child threads can ask the user directly in Chat.

#### [MODIFY] [chat-context-sidebar.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/chats/context-sidebar/chat-context-sidebar.tsx), [chat-context-tabs.ts](file:///d:/projects/fabrik/gui/frontend/src/features/chats/context-sidebar/chat-context-tabs.ts), [terminal-store](file:///d:/projects/fabrik/gui/frontend/src/stores/terminal-store/index.ts), [chat-center-header.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/chats/chat-center-header.tsx)
- Keep `WORKBENCH_SCREEN_POLICIES` in [workbench-prefs.ts](file:///d:/projects/fabrik/gui/frontend/src/stores/workbench-prefs.ts) disabled for `'chats'` so `RightWorkbenchSidebar` never collides with `ChatContextSidebar`.
- Upgrade `ChatContextSidebar` into the **Chat Right Workbench** with tabs:
  1. **`Canvas`** (`[NEW] chat-context-mini-canvas.tsx`): Embedded **interactive scoped Mini-Canvas** reusing `GraphCanvasStage` / `GraphCard` / `GraphEdgeLayer` / `elk-layout.ts` filtered to the thread's feature subtree + dashed draft nodes from `LivingPlanCard`. Pan/zoom, node click to inspect/edit, live build status rings, and 1-click **"Open Full Canvas"**.
  2. **`Builds`**: Enhanced live mini-Tracker (`chat-context-builds.tsx`) with Pause/Resume/Retry/Cancel and expandable log tail.
  3. **`Diff`**: Turn checkpoint diff (`Keep` / `Undo file` / `Reject hunk`) + full worktree diff via `DiffInspector`, disabled gracefully with reason when `CheckpointRestoreSafety` detects another active writer.
  4. **`Files`**: Workspace/worktree file explorer with quick `@mention`.
  5. **`Terminal`**: Scoped `TerminalSurfaceArea` bound to the thread's `worktree_path || repo_path` using `placement: 'chat'` in `useTerminalStore` (prevents dual Ghostty mount with bottom dock!).
  6. **`Context` & `Outline`**: Scope, constraints, memory, MCP/skill toggles, tokens, jump outline.
  7. **Dynamic Peer Tabs**: Clicking a `DelegatedThreadCard` or MCP App / `fabrik-widget` opens it as a closeable peer tab inside the Right Workbench (inspired by `t3code`'s `RightPanelSurfaceContent.tsx`).
- Upgrade `ChatCenterHeader` with:
  - **Worktree / Branch Chip** (`New worktree`, `Open folder`, `Merge into <base>`, `Remove worktree`),
  - **Ship Menu** (`Commit…`, `Push`, `Create PR…`),
  - **Quick Workbench Rail Toggles** (`Canvas`, `Builds`, `Diff`, `Terminal` with live count/status dots).
- Upgrade `ChatComposer` & `slash-commands.ts`:
  - Capability-driven `AccessModePopover` (reads `discovery[provider].capabilities.interactive_ask` instead of hardcoded provider names).
  - New commands: `/build [scope]`, `/do <edit>`, `/delegate <agent> <task>`, `/worktree`, `/ship`, `/pause`, `/resume`, `/retry`, `/verify`.
  - Rich `@` mentions (`@issue:<id>`, `@memory:<id>`, `@symbol:<name>`, `@diff`) expanded server-side in [acp_context.go](file:///d:/projects/fabrik/cli/canvasapi/acp_context.go).

---

## Verification Plan

### Automated Tests (Quality Gates per Wave)
1. **CLI & Backend (`cli/`)**:
   ```bash
   cd cli && go test -race ./...
   cd cli && go vet ./...
   cd cli && go build ./cmd/fabrik
   ```
   - Dedicated tests for every edge case in the Hardening Matrix:
     - `hostipc`: scoped HMAC auth, stale `host.json` recovery, `FABRIK_CANVAS_DIR` isolation, `DispatchModeLimit` refusal for `read-only` & Home boards.
     - `canvasstore` / `sqlmigrate`: migration `029` up + idempotency + `sync_snapshot_test.go` verifying `canvas_changes` and `canvas_delegated_tasks` are excluded from git sync.
     - `canvasacp`: `ProviderCapabilities` matrix, `ProviderInstanceRegistry`, uniform `ToolPolicyNonCode` flags across `claude`, `cursor`, `antigravity`, `opencode`, `acp`.
     - `canvasapi`: stale `--resume` 1-shot `replay_pending` recovery; `CheckpointRestoreSafety` blocking undo/rewind while a scheduler job or sibling thread writes the same repo; `ChatContinuationService` dedupe, `queue_paused` respect, and 3-turn circuit breaker; `PromptBridge` forwarding & timeout; `ReconcileRuntimeOnStartup` orphan cleanup; `RemoveThreadWorktree` handle release + dirty check.
2. **GUI Backend, Remote Codegen & Wails Bindings (`gui/`)**:
   ```bash
   cd gui && go generate ./...
   cd gui && wails3 generate bindings -clean=true -ts -i
   cd gui && go test ./... && go vet ./...
   ```
   - Verify `remote_access_test.go`, `remote_pathargs_test.go`, `remote_e2e_test.go`, and `rpc_chat*_test.go` all pass with every new RPC and event properly scoped.
3. **Frontend (`gui/frontend/`)**:
   ```bash
   cd gui/frontend && bun run fmt && bun run check && bun run guard && bun test && bun run build
   ```
   - Unit/component tests covering:
     - `header-bar.test.tsx`, `router` fallback (`DEFAULT_SCREEN === 'chats'`), `route-lattice-presets`.
     - `build-run-card.test.tsx`, `living-plan-card.test.tsx`, `delegated-thread-card.test.tsx`.
     - `chat-context-mini-canvas.test.tsx` + `workbench-prefs.test.ts` (confirming single right sidebar on `'chats'` and `terminal` placement handoff).
     - `access-mode-popover.test.tsx` (capability-driven Ask gating).
     - `slash-commands.test.ts` (`/build`, `/do`, `/delegate`, `/worktree`, `/ship`, `/pause`, `/resume`, `/retry`).

### Manual End-to-End Verification Matrix
1. **Fresh Repo Full Loop (Zero Screen Switches)**: Open Fabrik → lands on **Chat** (slot #1) → toggle **Isolated (worktree)** → type an idea → verify `LivingPlanCard` + dashed nodes in **Mini-Canvas** → say *"accept, build, and verify this"* → verify agent starts host scheduler via `hostipc` → watch inline `BuildRunCard` → answer a forwarded question if asked → verify `ChatContinuationService` wakes thread on completion → inspect **Diff** & **Terminal** in Right Workbench → **Ship** (Commit + PR / Merge worktree).
2. **Failure & Safety Cases**:
   - Trigger a failing verify job → confirm `BuildRunCard` shows failure, continuation wakes once with error digest, and circuit breaker stops after 3 auto-turns.
   - Kill GUI mid-build & restart → confirm `ReconcileRuntimeOnStartup` marks orphaned job `interrupted` without auto-firing turns, and `Resume` works cleanly.
   - Try Undo Turn while a shared-repo build is running → confirm `CheckpointRestoreSafety` refuses with the active job ID.
   - Switch to `read-only` mode and ask agent to dispatch/build → confirm `DispatchModeLimit` blocks it.
   - Run on a Home/Scratch board → confirm worktree/ship/promote degrade gracefully with tooltips.
   - Delete a worktree thread on Windows while its Terminal tab & OpenCode server were active → confirm clean handle teardown and `git worktree remove` success.
