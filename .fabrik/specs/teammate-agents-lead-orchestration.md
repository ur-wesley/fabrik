# Fabrik Teammate Agents, Lead Agent & Autonomous Issue Execution — Bulletproof Plan

## Goal Description

Bring [multica-ai/multica](https://github.com/multica-ai/multica)'s strongest agent-handling and orchestration patterns into **Fabrik (`v3.2.1`)** as one cohesive, local-first system — **without adding new providers** (staying strictly on Fabrik's existing 5 ACP providers: `opencode`, `cursor`, `antigravity`, `claude`, and stdio `acp`, plus existing `ProviderInstanceConfig`) and **without introducing Postgres or Redis**.

Everything rides on Fabrik's existing pure-Go SQLite stores (`~/.fabrik/canvas.db` + `.fabrik/issues.db`), unified `QueueJob` scheduler, `hostipc` control plane, `fabrik-server` pinned-TLS remote layer, and Wails v3 + SolidJS workbench — closing every UX and architectural gap so **Team (Agents / Squads / Skills)**, **Tasks**, **Chats**, **Tracker**, **Canvas**, **Flows**, **Next**, **Usage**, **CLI**, and **MCP** work hand in hand.

---

## Locked Scope Decisions

1. **Existing 5 Providers Only (No Provider Expansion):** Keep `opencode`, `cursor`, `antigravity`, `claude`, `acp` + `ProviderInstanceConfig` (`claude:work`, etc.). Close existing provider gaps instead: migrate `fabrik run` / `fabrik loop` ([flow.go](file:///d:/projects/fabrik/cli/internal/flow/flow.go)) off hardcoded `"opencode"` onto `canvasacp`, add live PATH/version re-probing, and implement provider-aware live steering with graceful fallbacks.
2. **All 4 Phases Included:** Deliver the full end-to-end loop:
   - **Phase 1:** First-Class Teammate Agents, Skills Manager & Context Receipts
   - **Phase 2:** Lead Agent & Squads **plus** Project Lead (working together via one router)
   - **Phase 3:** Issue-Centric Dispatch, Threaded `@mention` Comments, Live Steering, Quick Actions & Per-Issue Execution Log
   - **Phase 4:** Kanban Column Handoffs, Issue Wakeups & System Stage/Blocker Barriers, Structured Failure Taxonomy + Smart Auto-Retry, and Per-Agent / Per-Squad / Per-Issue Usage & Error Analytics
3. **Zero-Gap UX Principle:** No parallel config models, no read-only assignees, no disconnected execution logs, and full parity across Desktop GUI, `fabrik-server` remote clients, CLI, and MCP.

---

## User Review Required

> [!IMPORTANT]
> **Single Execution Engine Invariant (No Split-Brain)**
> Every agent run — whether triggered by Issue Assign, `@mention`, Quick Action, Column Handoff, Issue Wakeup, Squad Delegation, Canvas Build, or `fabrik loop` — creates a `QueueJob` in `canvas_queue_jobs` (linked to `issue_id`, `agent_profile_id`, `squad_id`, and `session_id`). **Tasks**, **Tracker**, **Team**, **Chats**, **Next**, and **Usage** all subscribe to the exact same live stream and run history.

> [!WARNING]
> **SQLite Schema Migrations**
> - `canvas.db` advances from migration `031` → `032` (Agents, Squads, Skills, Context Receipts), `033` (QueueJob attribution, Live Steering supplements, Quick Actions, Wakeups), `034` (Usage attribution & Failure codes).
> - `issues.db` advances from migration `004` → `005` (`assignee_type`, `stage`, `issue_comments` table, backward-compatible with `notes` & JSONL `fabrik sync`).
> - Upgrading `.fabrik/issues.db` requires matching `fabrik` CLI + MCP binaries (`mise run build` / CLI parity check).

> [!CAUTION]
> **Safe Defaults & Loop Prevention**
> - Issues in `backlog` **never** auto-start an agent or squad (Backlog is always a parking lot).
> - Lead Agents **never** auto-close issues to `done`; delivery stops at `in_review` / `needs_testing` for human approval.
> - Direct squad handoffs enforce hard server-side escalation back to the Lead Agent on **3 back-and-forth rounds**, **20 handoffs / 24h**, **worker failure**, or **unresolvable/missing next owner**.
> - Repeating Issue Wakeups auto-pause on **>12 fires/hour** or **3 consecutive agent-to-agent wakeup cycles** without human intervention.

---

## End-to-End Architecture & Seamless Userflow

### Unified System Architecture

```mermaid
flowchart TB
  subgraph UI["SolidJS Workbench (Local Wails + Remote fabrik-server)"]
    U_TEAM["Team Screen (Agents · Squads · Skills)"]
    U_TASK["Tasks (Kanban/List · Assignee · Comments · Exec Log · Quick Actions · Wakeups)"]
    U_CHAT["Chats (Modes + Teammates + Squads · Starters · Steering)"]
    U_TRK["Tracker (Live Queue · Diff · Terminal · Checks)"]
    U_NEXT["Next (Escalations · Failed Runs · Snooze)"]
    U_USE["Settings -> Usage & Errors (By Agent · Squad · Issue)"]
  end

  subgraph CORE["Fabrik Control Plane (Go · canvas.db + issues.db + config.toml)"]
    EV["Unified Event Bus (issue.assigned / commented / status_changed / closed / run.ended)"]
    REG["AgentProfile & Skill Registry"]
    ROUTER["Squad & Project-Lead Router (leader | direct + Guardrails)"]
    BRIEF["Briefing Compiler (Cache-Warm Static Brief + Volatile Turn Context)"]
    WAKE["Wakeup & Column-Handoff Engine (Cron · Events · Stage & Blocker Barriers)"]
    SCHED["Unified Queue Scheduler (Per-Repo Lock · Worktree · Parallel Pool · Smart Retry)"]
    STEER["Live Steering Bus (task_supplements -> stdin / hook / queue fallback)"]
  end

  subgraph ACP["Existing 5 canvasacp Providers + Provider Instances"]
    P1["Claude (NDJSON stdin steer)"]
    P2["Stdio ACP (JSON-RPC stdin steer)"]
    P3["OpenCode (live server msg steer)"]
    P4["Cursor & Antigravity (worktree hook steer / queue fallback)"]
  end

  UI <-->|"Wails RPC + events.Hub + Remote RBAC"| CORE
  EV --> ROUTER & WAKE
  REG --> ROUTER & BRIEF
  ROUTER --> BRIEF --> SCHED
  WAKE --> ROUTER
  SCHED --> ACP
  STEER -.->|"ActiveSteering"| ACP
  ACP -->|"Stream · Context Receipt · Failure Code · Usage · Comments"| CORE
```

### Seamless Cross-Screen Userflow (Zero Dead Ends)

```mermaid
flowchart LR
  A["1. Team Screen<br/>Configure Agents, Skills & Delivery Squad (Lead)"] --> B["2. Tasks / Canvas / Palette<br/>Create Issue & Assign to Agent, Squad, or Project Lead"]
  B -->|"status = backlog"| B0["Parked safely<br/>(Move to Open to start)"]
  B -->|"status != backlog"| C["3. Lead Agent Wakes<br/>Records squad activity, posts @mention or staged sub-issues, stops"]
  C --> D["4. Specialist Executes<br/>Worktree isolated; live chip on Task + live stream in Tracker"]
  D -->|"Mid-run correction"| E["5. Live Steer / @mention<br/>Trigger Preview + Add to run / Queue / Restart / /note"]
  D -->|"Stage children done"| F["6. System Wakeup<br/>Wakes Lead to promote next stage or review"]
  D -->|"Moves to in_review"| G["7. Column Handoff<br/>Auto-runs Reviewer (on_done / on_reject + stale-step guard)"]
  G --> H["8. Human Review & Ship<br/>Inspect Diff in Tracker or Chat -> Close Issue (auto-ends wakeups)"]
  D -->|"Non-retryable failure or Escalation"| I["9. Next Inbox + Errors Tab<br/>Surfaced with failure class & 1-click Retry / Switch Model"]
```

### Existing UX Gaps Explicitly Eliminated

| Current Fabrik Gap (Verified in Code) | Bulletproof Fix in This Plan |
| --- | --- |
| `DetailSidebar` (`detail-sidebar.tsx:137-139`) renders **Assignee read-only** | Interactive **AssigneePicker** supporting Human, Agent (with online/working status), Squad (with Lead badge), or Project Lead |
| Tasks has **no "Discuss in Chat" action** (`task-menu-model.ts`, `detail-sidebar.tsx`) | Add **Open / Discuss in Chat** action on task cards and `IssueDetailPanel` (links or creates an issue-scoped chat session with the assignee/lead) |
| `NormalizeCanvasAgent` (`cli/internal/canvasstore/types.go:277`) & `NormalizeBuildAgent` (`loop_factory_shared.go:72`) reject anything outside hardcoded names | Accept built-in modes + `agent:<slug>` + `squad:<slug>` seamlessly across Chats, QueueJobs/Tracker, and Flows |
| Queue jobs drop `CacheRead`/`CacheWrite`/`CostUSD` (`queue_execute.go:370`), don't save `provider_session_id`, and only register `CancelFunc` (`queue_execute.go:108`) | Persist `provider_session_id`, `cache_read`, `cache_write`, `cost_usd` on `canvas_queue_jobs`, fix `recordQueueJobUsage`, and register live `(provider, handle)` in `Coordinator` for mid-run steering & resume |
| `IssueService.Transition`, `Update`, `AddComment` (`gui/rpc_issues.go:59-101`) don't emit events; no `issue-*` real-time GUI topics exist | Emit `issue.assigned`, `issue.status_changed`, `issue.commented` + `issue-updated` / `issue-comment-added` GUI events carrying `repo_path` (required by `remoteEventKeys`) |
| `ProjectSettingsPane` (`project-settings-pane.tsx:416`) uses a raw `<Input>` for `Default agent` | Replace with **Project Lead & Default Agent** picker + `Auto-triage unassigned non-backlog issues` toggle backed by `.fabrik/config.toml` |
| `BuildOrchestrationCard` (`build-orchestration-card.tsx`) manages a separate static subagent map | Unify with `AgentProfile` defaults + quick link to `Team → Squads` so configuration lives in one place |
| `FabrikShell` (`fabrik-shell.tsx:78`) mounts `LazyCreateIssuePanel` without a global Command Palette trigger | Wire **`Issue: Create New`** globally in Command Palette (`>`) & `HeaderBar` `+` menu with AssigneePicker |
| `cli/internal/flow/flow.go` hardcodes `"opencode"` for `fabrik run` / `fabrik loop` | Route through `canvasacp` + selected `AgentProfile` / `Squad` |
| `UsagePane` (`features/settings/usage-pane.tsx`) has no agent/squad/issue breakdown or error taxonomy | Upgrade to **`Usage` \| `Errors` tabs** with attribution filter (`All / Standalone / Squad`), per-agent/squad/issue rollups, and failure class breakdown |

---

## Proposed Changes

---

### Phase 1: First-Class Teammate Agents, Skills Manager & Context Receipts

#### [NEW] `cli/internal/sqlmigrate/sql/canvas/032_teammate_agents_and_squads.sql`
Creates persistent tables in `~/.fabrik/canvas.db` (extending migration `031`):
- `canvas_agents`: `id, slug UNIQUE, name, avatar, description, instructions, conversation_starters_json, role ('teammate'|'lead'|'system'), builtin_template, provider, model, thinking_level, access_mode, max_concurrent_runs, custom_env_json, extra_args_json, mcp_overrides_json, disabled_local_skills_json, archived_at, created_at, updated_at`
- `canvas_skills`: `id, slug UNIQUE, name, description, content, source_kind ('manual'|'local'|'url'|'embedded'), source_url, revision, created_at, updated_at`
- `canvas_skill_files`: `id, skill_id, rel_path, content, sha256, updated_at, UNIQUE(skill_id, rel_path)` (enforces `<= 1 MiB` UTF-8 per file, `<= 512` files / `8 MiB` total)
- `canvas_agent_skills`: `agent_id, skill_id, enabled INTEGER DEFAULT 1, PRIMARY KEY(agent_id, skill_id)`
- `canvas_squads`: `id, slug UNIQUE, name, description, leader_id, instructions, handoff_mode ('leader'|'direct'), archived_at, created_at, updated_at`
- `canvas_squad_members`: `id, squad_id, member_type ('agent'|'human'), member_id, role, UNIQUE(squad_id, member_type, member_id)`
- `canvas_squad_activity`: `id, squad_id, issue_id, repo_path, run_id, verdict ('action'|'no_action'|'failed'|'escalated'|'handoff'), reason, from_member_id, to_member_id, round, created_at`
- `canvas_run_context_receipts`: `job_id PRIMARY KEY, agent_id, squad_id, brief_sha256, skills_json, materialized_paths_json, created_at`

#### [NEW] `cli/internal/canvasstore/agents.go` & `cli/internal/canvasstore/skills.go`
- CRUD + Archive/Restore + Duplicate using existing `beginWriteTx`/`commitWriteTx` serialization (`db.go:67-90`).
- **Idempotent Built-in Seeding (`EnsureDefaultAgentsAndSquads`)**: On first startup after migration `032`, seeds editable `AgentProfile` rows from embedded `agentdef` (`lead`, `plan`, `explore`, `builder`, `tester`, `reviewer`, `security`, `researcher`) and one default **Delivery Squad** (`leader: lead`, members: `explore`, `builder`, `tester`, `reviewer`), plus registers embedded Fabrik skills as read-copyable entries. User edits are never overwritten.
- **Archiving invariants**: Archiving an `AgentProfile` cancels its queued/running `QueueJob`s and blocks archiving if it is currently the active `leader_id` of an unarchived Squad (returns actionable error telling the user to reassign the Squad's Lead first).

#### [MODIFY] [types.go](file:///d:/projects/fabrik/cli/internal/canvasstore/types.go), [loop_factory_shared.go](file:///d:/projects/fabrik/cli/internal/canvasstore/loop_factory_shared.go), [runtime.go](file:///d:/projects/fabrik/cli/internal/canvasacp/runtime.go), [acp_discovery.go](file:///d:/projects/fabrik/cli/canvasapi/acp_discovery.go), [flow.go](file:///d:/projects/fabrik/cli/internal/flow/flow.go)
- `NormalizeCanvasAgent` ([types.go](file:///d:/projects/fabrik/cli/internal/canvasstore/types.go#L277-L298)) & `NormalizeBuildAgent` ([loop_factory_shared.go](file:///d:/projects/fabrik/cli/internal/canvasstore/loop_factory_shared.go#L72-L79)): accept built-in modes (`general|canvas|discuss|architect|dispatch|build`, `orchestrator|queue-build|build|queue-verify`), plus any registered `agent:<slug>` and `squad:<slug>`.
- **Cache-Warm Prompt Materialization (`runtime.go`)**: Separate durable instructions + attached skills into the provider-native runtime brief file fenced with `<!-- BEGIN FABRIK-RUNTIME -->` / `<!-- END FABRIK-RUNTIME -->` (rolled back byte-exact in `in_place` mode), while keeping per-turn volatile metadata (issue snapshot, branch, parent issue, joined wakeups) in the user turn prompt.
- **Provider-Native Skill Injection & Context Receipts**: Materialize enabled `canvas_agent_skills` into each of the 5 existing providers' native skill paths (`.claude/skills/`, `.opencode/skills/`, `.cursor/skills/`, `.agents/skills/`, or `.fabrik-runtime/skills/` for generic `acp`) without clobbering repo skills; write a `ContextReceipt` row per run.
- **Live Re-Probe (`acp_discovery.go`)**: Support periodic/on-demand re-probing of the 5 existing providers + `ProviderInstanceConfig` without restarting `fabrik-gui` or `fabrik-server`.
- **Unify `fabrik loop` / `fabrik run` (`flow.go`)**: Replace hardcoded `"opencode"` exec with `canvasacp` driven by the project's default agent or `--agent <slug>` / `--squad <slug>` flag.

#### [NEW] `gui/rpc_team.go` & [MODIFY] [core_services.go](file:///d:/projects/fabrik/gui/core_services.go), [server_host.go](file:///d:/projects/fabrik/gui/server_host.go), [main.go](file:///d:/projects/fabrik/gui/cmd/gen-remote-pathargs/main.go), [remote_access_overrides.go](file:///d:/projects/fabrik/gui/remote_access_overrides.go), [remote_access_filters.go](file:///d:/projects/fabrik/gui/remote_access_filters.go)
- Register `TeamService` (Agents, Squads, Skills, Quick Actions) in `coreServices.remoteServiceMap` (`server_host.go:109`), `remoteServices` + `serviceCap` (`cmd/gen-remote-pathargs/main.go`), and `remote_access_overrides.go` (`CapView` for reads, `CapEdit` for agent/squad/skill/quick-action mutations, `CapMachineSetup` for env/MCP secrets; list any non-resource IDs in `remoteAccessIDExemptions`), then run `go run ./cmd/gen-remote-pathargs`.
- Emit real-time events over `events.Hub`: whitelist `fabrik-team-updated` in `remoteGlobalEvents`, and ensure every issue/wakeup/steering event (`issue-updated`, `issue-comment-added`, `issue-wakeup-fired`) includes top-level `repo_path` so `remoteEventScope` (`remote_access_filters.go:75-177`) forwards it cleanly to authorized remote clients.

#### [NEW] `gui/frontend/src/features/team/` & [MODIFY] [workspace.ts](file:///d:/projects/fabrik/gui/frontend/src/types/workspace.ts), [router.tsx](file:///d:/projects/fabrik/gui/frontend/src/router.tsx), [app-screen-outlet.tsx](file:///d:/projects/fabrik/gui/frontend/src/app-screen-outlet.tsx), [header-bar.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/workspace/header-bar.tsx)
- Add `'team'` screen to `Screen` (`LOOP_SCREENS`), `router.tsx`, `app-screen-outlet.tsx`, and `HeaderBar` primary nav (with sub-tabs: **Agents** | **Squads** | **Skills**).
- **`AgentsTab`**: Grid/list with dual status badges (**Availability**: `online | offline` from provider discovery; **Workload**: `idle | queued | working` from active `QueueJob`s), quick actions (`Chat`, `Edit`, `Duplicate`, `Archive/Restore`), plus **"Draft with AI"** drawer that generates an `AgentProfile` draft from a plain-English description using the user's configured provider.
- **`AgentEditorDrawer`**: Tabs for `Identity & Instructions` (name, slug, avatar, description, instructions, up to 3 conversation starters), `Provider & Model` (existing 5 providers + Instances, model, thinking level, access mode, max concurrent runs), `Skills` (workspace + local runtime skill toggles), `MCP & Env`, and `Recent Runs` (clickable into Tracker/Issue).
- **`SkillsTab`**: Manual `SKILL.md` + supporting files editor, Import from Local Folder / `.zip` / URL (with 1-click **Refresh from source**), Copy from local runtime roots (`~/.claude/skills`, `~/.agents/skills`, `~/.config/opencode/skills`), and an "Attached Agents" toggle list.

---

### Phase 2: Lead Agent & Squads + Project Lead

#### [NEW] `cli/internal/canvasstore/squads.go` & [MODIFY] [project_config.go](file:///d:/projects/fabrik/cli/internal/store/project_config.go)
- Squad CRUD, leader reassignment (auto-adds new leader to members; blocks removing current leader until reassigned), archiving (transfers open squad-assigned issues & column handoffs to the former leader agent so work never becomes orphaned), and `RecordSquadActivity` / `ListSquadActivity`.
- Extend `.fabrik/config.toml` (`store.ProjectConfig`) with a new `[lead]` section:
  ```go
  type LeadConfig struct {
      Type                 string `toml:"type,omitempty" json:"type,omitempty"` // "" | "agent" | "squad"
      ID                   string `toml:"id,omitempty" json:"id,omitempty"`     // agent or squad slug/id
      AutoTriageUnassigned bool   `toml:"auto_triage_unassigned" json:"auto_triage_unassigned"`
  }
  ```

#### [NEW] `cli/internal/scheduler/squad_briefing.go` & `cli/internal/scheduler/squad_router.go`
- **System-Managed Lead Briefing (`BuildLeaderBriefing`)**: Appends 3 deterministic blocks to the Lead Agent's run:
  1. **Squad Operating Protocol** (system-managed, non-editable):
     - Read issue + comments; do **not** implement directly unless the squad has no matching member.
     - Delegate via exact mention token `[@Name](mention://agent/<slug>)` or staged sub-issues — never both for the same unit of work.
     - Record every evaluation via `fabrik squad activity <issue-id> action|no_action|failed --reason "..."` (or MCP `squad_activity`).
     - On `no_action`, stay **silent** (server rejects posting a comment after `no_action` within the same run).
     - Stop immediately after dispatch; leave parent `active`. Only move to `in_review` once the overall goal is met (never `done`).
     - **Status-ownership scope**: If woken as a guest `@squad` mention on an issue assigned to someone else, explicitly forbid modifying issue status.
  2. **Squad Roster**: Leader self-row + every active member with `Role`, attached skill names, and exact mention markdown (`[@Builder](mention://agent/builder)` or `[@Human](mention://human/me)`).
  3. **Squad Instructions**: Custom routing/escalation rules from `Squad.Instructions`.
- **Member Briefing (`BuildMemberBriefing`)**: Appends role, peer roster with mention tokens, squad instructions, and handoff instructions matching `Squad.HandoffMode` (`leader` vs `direct`).
- **Deterministic Routing & Guardrails (`EvaluateSquadCommentRouting`)**:
  - Suppress Lead self-triggers (`source_run.agent_id == squad.leader_id`).
  - Explicit `@agent` / `@squad` routes **only** to named targets (no duplicate implicit leader wake).
  - `/note` suppresses all agent triggers.
  - **`leader` mode (default):** Any non-leader member comment without explicit `@agent`/`@squad` re-wakes the Squad Lead to pick the next step.
  - **`direct` mode ("Members hand off directly"):** A member's `@peer` mention triggers the peer directly without waking the Lead; mentioning Human waits for the human. Server automatically escalates back to the Lead Agent (logging `verdict = 'escalated'` with exact reason & round) when ANY guardrail triggers:
    1. Same pair exchanged **3 rounds** (`SquadHandoffRoundLimit = 3`),
    2. Issue reached **20 direct handoffs in 24 hours** (`SquadHandoffDailyLimit = 20`),
    3. A member run fails, or
    4. Member reply names no next owner (or every named target is archived/invalid).
- **Project Lead Integration**:
  - When a non-`backlog` issue is created without an assignee and `[lead].auto_triage_unassigned = true`, automatically assign it to `[lead]` (`agent` or `squad`) and trigger its run.
  - Kanban Column Handoffs (Phase 4) can target `"project_lead"`, dynamically resolving to `.fabrik/config.toml` `[lead]`.

#### [NEW] `cli/cmd/fabrik/team.go` & [MODIFY] [register.go](file:///d:/projects/fabrik/cli/internal/mcpserver/register.go)
- CLI commands: `fabrik agent list|show|create|update|archive|restore`, `fabrik squad list|show|create|update|archive|member add|member rm|briefs|activity`, `fabrik skill list|import|refresh`.
- MCP tools: `agent_list`, `squad_list`, `squad_briefs`, `squad_activity` (enabled by default in `FABRIK_MCP_TOOLS` for agent runs so Lead Agents work identically in GUI, CLI, and external IDEs).

#### [NEW] `gui/frontend/src/features/team/squad-detail.tsx` & [MODIFY] [project-settings-pane.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/settings/project-settings-pane.tsx), [build-orchestration-card.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/settings/build-orchestration-card.tsx), [agent-picker-popover.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/chats/agent-picker-popover.tsx)
- **`SquadsTab` & `SquadDetail`**: Leader selector, Member & Role table, Squad Instructions editor, Collaboration Mode (`Leader assigns` vs `Members hand off directly` with guardrail summary), and live **Brief Preview** tab calling `TeamService.PreviewSquadBriefs(squadID)` so users see the exact Leader & Member briefs before assigning a single issue.
- **`ProjectSettingsPane`**: Replace raw `Default agent` `<Input>` (`project-settings-pane.tsx:416`) with **Project Lead** picker (`None | Agent | Squad`) + `Auto-triage unassigned issues` toggle + default agent picker.
- **`BuildOrchestrationCard`**: Sync per-subagent defaults directly with `AgentProfile` rows and link to **Team → Squads**.
- **`Chats` `AgentPickerPopover`**: Group picker into **Modes**, **Teammates**, and **Squads**; render the selected Agent's **Conversation Starters** as clickable chips in an empty thread composer.

---

### Phase 3: Issue-Centric Execution, `@mentions`, Live Steering & Quick Actions

#### [NEW] `cli/internal/sqlmigrate/sql/issues/005_teammate_assignees_comments_stage.sql` & `cli/internal/sqlmigrate/sql/canvas/033_issue_runs_steering_wakeups.sql`
- **`issues.db` (`005`)**:
  - `ALTER TABLE issues ADD COLUMN assignee_type TEXT NOT NULL DEFAULT '';` (`"" | "human" | "agent" | "squad"`)
  - `ALTER TABLE issues ADD COLUMN stage INTEGER NOT NULL DEFAULT 0;`
  - `CREATE TABLE issue_comments (id TEXT PRIMARY KEY, issue_id TEXT NOT NULL, thread_id TEXT NOT NULL DEFAULT '', author_type TEXT NOT NULL, author_id TEXT NOT NULL DEFAULT '', author_name TEXT NOT NULL DEFAULT '', body TEXT NOT NULL, is_note INTEGER NOT NULL DEFAULT 0, source_run_id TEXT NOT NULL DEFAULT '', mentions_json TEXT NOT NULL DEFAULT '[]', delivery_mode TEXT NOT NULL DEFAULT '', steer_status TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);`
  - Preserve existing `issue_notes` table and map legacy `Notes` into read views; wire `assignee_type`, `stage`, and `issue_comments` through `ExportIssue`/`Record` (`cli/internal/issuestore/snapshot.go`, `sync.go`, `cli/internal/export/issues.go`) so `fabrik sync` JSONL export/import preserves them losslessly.
- **`canvas.db` (`033`)**:
  - Extend `canvas_queue_jobs` with: `agent_profile_id`, `squad_id`, `is_leader_run`, `trigger_kind ('assign'|'mention'|'reply'|'quick_action'|'column_handoff'|'wakeup'|'canvas'|'cli')`, `trigger_ref_id`, `workflow_step`, `session_id`, `provider_session_id`, `failure_code`, `attempt`, `max_attempts`, `retry_of_job_id`, `cache_read`, `cache_write`, `cost_usd`, `coalesced_comment_ids_json`.
  - Update `scheduler.Coordinator` (`cli/internal/scheduler/coordinator.go`) & `executeQueueJob` (`cli/canvasapi/scheduler_executor.go:310-339`) to register live `(provider, handle)` alongside `cancel`, persist `provider_session_id`, and fix `recordQueueJobUsage` (`queue_execute.go:370-384`) to record `CacheRead`, `CacheWrite`, and `CostUSD`.
  - Partial unique index for atomic comment coalescing: `CREATE UNIQUE INDEX idx_queue_one_queued_per_issue_agent ON canvas_queue_jobs(repo_path, issue_id, agent_profile_id) WHERE status = 'queued' AND issue_id IS NOT NULL AND agent_profile_id != '';`
  - `canvas_task_supplements`: `id, job_id, session_id, comment_id, body, status ('pending'|'delivered'|'read'|'failed'), created_at, read_at`
  - `canvas_quick_actions`: `id, name, target_type ('none'|'agent'|'squad'), target_id, prompt, archived_at, created_at, updated_at`
  - `canvas_issue_wakeups` & `canvas_issue_wakeup_runs` (used in Phase 4).

#### [NEW] `cli/internal/scheduler/issue_dispatch.go` & `cli/internal/scheduler/steering.go` & [MODIFY] [capabilities.go](file:///d:/projects/fabrik/cli/internal/canvasacp/capabilities.go), [claude.go](file:///d:/projects/fabrik/cli/internal/canvasacp/claude.go), [acp_stdio.go](file:///d:/projects/fabrik/cli/internal/canvasacp/acp_stdio.go), [opencode.go](file:///d:/projects/fabrik/cli/internal/canvasacp/opencode.go), [cursor.go](file:///d:/projects/fabrik/cli/internal/canvasacp/cursor.go), [antigravity.go](file:///d:/projects/fabrik/cli/internal/canvasacp/antigravity.go)
- **Live Steering Interface (`SteerProvider`)** across Fabrik's 5 existing providers:
  ```go
  type SteerProvider interface {
      InjectSupplement(ctx context.Context, sessionID, text string) error
  }
  ```
  | Existing Provider | Mid-Run Steering Mechanism | Fallback When Unavailable |
  | --- | --- | --- |
  | **`claude`** | Write `buildClaudeUserInputEnvelope` (`{"type":"user",...}`) onto open `claudeActiveTurn.writeJSON` NDJSON stdin (`claude.go:63, 467-490`) | Queue after / Stop & restart (`--resume <psid>`) |
  | **`acp` (stdio)** | Send JSON-RPC supplement over open `stdioProcessTransport.WriteMessage` (`acp_stdio.go:79`) after relaxing `a.active` guard for concurrent steering when agent advertises support | Instant `session/cancel` + reprompt (same subprocess) or Queue after |
  | **`opencode`** | Post follow-up on live `openCodeServerClient` (`POST /api/session/<psid>/prompt` when serve mode supports mid-turn queue, or instant `POST /api/session/<psid>/interrupt` + immediate reprompt with zero process restart) | Queue after / Stop & restart (`-s <psid>`) |
  | **`cursor` / `antigravity`** | One-shot CLIs (`-p` / `--print=`, no open stdin); optional per-run hook relay (`.cursor/hooks.json` / `.agents/hooks.json`) **only** in isolated worktree mode on non-Windows when no user hooks file exists, cleaned up on exit | Automatically hides `Add to current run`; defaults to **Start after this run** or **Stop & start over** (`--resume` / `--conversation <psid>`) |
- **Unified Comment & Assign Dispatcher (`issue_dispatch.go`)**:
  - `PreviewCommentTriggers(repo, issueID, body, isNote)`: pure dry-run resolver powering the UI **Trigger Preview** bar (returns exact targets, reason `mention|reply|assignee|squad_leader`, availability, and whether `Add to current run` is supported for each target!).
  - `DispatchIssueAssigned`, `DispatchIssueComment` (with atomic pending-slot coalescing into `coalesced_comment_ids_json`), and `RunQuickAction(actionID, repo, issueID)`.
  - Session resume per `(issue_id, agent_profile_id)`: continues the agent's prior `ProviderSessionID` + worktree branch when safe; starts fresh automatically on session-poison errors (`context_overflow` / `api_invalid_request`) with a continuity note.
  - **Retry-Same-Agent**: Retrying a failed/cancelled run in Execution Log invokes the **original `agent_profile_id`** and preserves its worktree directory whenever still present (never silently switching to a reassigned owner).

#### [MODIFY] [rpc_issues.go](file:///d:/projects/fabrik/gui/rpc_issues.go), [rpc_chat_queue.go](file:///d:/projects/fabrik/gui/rpc_chat_queue.go), [host_dispatch.go](file:///d:/projects/fabrik/cli/canvasapi/host_dispatch.go)
- Add `Assign(repo, id, assigneeType, assigneeID)`, `PostComment(repo, id, CommentInput)` (supporting `is_note`, `skip_targets`, `delivery_mode`), `PreviewCommentTriggers(...)`, `ListIssueRuns(repo, id)`, `RetryIssueRun(jobID, fresh bool)`, and `SteerRun(jobID, commentID, body)` to `IssueService` / `SchedulerService`.
- Publish `issue.assigned`, `issue.status_changed`, `issue.commented` from `IssueService` **and** bridge external CLI/MCP writes through `hostipc` + `changesWatcher` so CLI `fabrik issue assign` / `fabrik issue comment` wakes agents identically to GUI clicks.
- Upgrade `ChatService.Steer` (`rpc_chat_queue.go:65`) to use in-turn `InjectSupplement` when `ActiveSteering` is true, falling back cleanly to existing interrupt-and-drain (`Stop & start over`).

#### [MODIFY] [detail-sidebar.tsx](file:///d:/projects/fabrik/gui/frontend/src/components/issues/detail-sidebar.tsx), [detail-comments.tsx](file:///d:/projects/fabrik/gui/frontend/src/components/issues/detail-comments.tsx), [task-board.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/tasks/task-board.tsx), [task-menu-model.ts](file:///d:/projects/fabrik/gui/frontend/src/features/tasks/task-menu-model.ts), [fabrik-shell-palette.tsx](file:///d:/projects/fabrik/gui/frontend/src/components/fabrik-shell-palette.tsx) & [NEW] `issue-execution-log.tsx`, `issue-trigger-preview.tsx`, `quick-actions-strip.tsx`
- **AssigneePicker** in `DetailSidebar` & `CreateIssuePanel` (replacing read-only assignee at `detail-sidebar.tsx:137-139`), plus **Open / Discuss in Chat** button in `DetailSidebar` & `task-menu-model.ts`.
- **Live Working Chip** on Kanban cards (`task-board.tsx`), List rows (`task-list-row.tsx`), and `DetailModalHeader` (e.g. pulsing dot `"Builder is working"` with hover popover showing active runs).
- **Rich Comment Composer (`detail-comments.tsx`)**:
  - `@` popover for Agents, Squads, and Human; `/` popover for Quick Actions & Skills; `/note` toggle.
  - **Trigger Preview** strip (`issue-trigger-preview.tsx`) showing who will wake with per-target checkboxes and, when a target is actively running, a **Delivery selector** (`Add to current run` | `Start after this run` | `Stop & start over` | `Won't start this time`).
  - Live steering badge on posted comments (`Waiting for Builder to read…` → `Read by Builder`) and Squad Activity timeline entries (`Lead evaluated: action — Dispatching Builder`).
- **Execution Log (`issue-execution-log.tsx`)** in `DetailSidebar`: active runs pinned at top, latest 3 finished runs + **Open timeline** dialog (per-issue Spent / Tokens / Agent Time chart + full run list), **View transcript**, **Context Received** receipt popover, **Stop**, and **Retry** buttons.
- **Quick Actions Strip (`quick-actions-strip.tsx`)**: 1-click saved agent prompt buttons in `DetailSidebar` + header dropdown when collapsed.
- **Global Command Palette**: Add `Issue: Create New`, `Team: Agents & Squads`, and Quick Action execution.

---

### Phase 4: Kanban Column Handoffs, Issue Wakeups & Reliability Analytics

#### [MODIFY] [project_config.go](file:///d:/projects/fabrik/cli/internal/store/project_config.go) & [NEW] `cli/internal/scheduler/column_handoff.go`
- Extend `.fabrik/config.toml` with `[workflow]` column handoff rules:
  ```go
  type ColumnHandoffRule struct {
      Status         string `toml:"status" json:"status"`                   // e.g. "open", "active", "in_review", "needs_testing"
      HandlerType    string `toml:"handler_type" json:"handler_type"`       // "none" | "agent" | "squad" | "project_lead" | "human"
      HandlerID      string `toml:"handler_id,omitempty" json:"handler_id,omitempty"`
      Prompt         string `toml:"prompt,omitempty" json:"prompt,omitempty"`
      OnDoneStatus   string `toml:"on_done_status,omitempty" json:"on_done_status,omitempty"`
      OnRejectStatus string `toml:"on_reject_status,omitempty" json:"on_reject_status,omitempty"`
  }
  ```
- Moving an issue into a column with a configured handoff reassigns (optional confirmation to cancel any previous agent's active run, checked by default) and enqueues a run bound to `workflow_step = rule.Status` with `[Project workflow]` step instructions (`on_done` / `on_reject`).
- **Stale-Step Guard**: If another actor moves the issue away from `run.workflow_step`, any status transition attempted by that stale run is rejected with `workflow_step_moved` (never overwriting manual human board moves).

#### [NEW] `cli/internal/scheduler/wakeups.go` & `cli/cmd/fabrik/wakeup.go`
- **Issue Wakeups Engine** (runs inside `coreServices` + `fabrik-server` under `AcquireEngineLock`, reusing Fabrik's existing `flowtrigger` cron parser):
  - **Trigger kinds**: `at` (`--after 10m` / RFC3339), `every` (`>= 1m`), `cron` (5-field + IANA TZ), `event` (`comment.created`, `status.changed`, `run.ended`), `until_status`, `until_children_done [--stage N]`, `until_blockers_cleared`.
  - **Built-in System Wakeups** (zero manual setup):
    1. *Sub-issues / Stage barrier:* Wakes parent assignee (or Squad Lead) when all sub-issues in a stage close while the next stage has `backlog` children to promote, and once more when all sub-issues close.
    2. *Blocker cleared:* Automatically wakes a non-`backlog` issue's Agent/Squad assignee once all blocking dependencies close.
  - **Agent Self-Scheduling & Silent Check-Ins**: CLI `fabrik issue wakeup create|list|disable|trigger|delete|checkin` + MCP `issue_wakeup` / `issue_wakeup_checkin`. Consecutive silent check-ins collapse into a single timeline row.
  - **Lifecycle & Safety Limits**: Closing/cancelling an issue turns off all its wakeups and withdraws queued runs; repeating rules enforce `max_fires`, `expires_at` + `on_timeout` (`wake` | `end`), `<= 12 fires/hour`, and pause on 3 self-referential wakeup cycles with no human in between.

#### [NEW] `cli/internal/scheduler/failure_classify.go` & [NEW] `cli/internal/sqlmigrate/sql/canvas/034_usage_attribution_and_failures.sql`
- **Failure Taxonomy**: Map provider/process/runtime errors into canonical `failure_code` values across 7 analytics classes:
  - `auth` (`agent_error.provider_auth_or_access`, `agent_error.missing_config`)
  - `rate_limit` (`agent_error.provider_quota_limit`, `agent_error.provider_capacity_or_rate_limit`)
  - `timeout` (`platform.timeout`, `agent_error.agent_timeout`)
  - `provider` (`agent_error.provider_server_error`, `agent_error.provider_network`, `agent_error.model_not_found_or_unavailable`, `agent_error.api_invalid_request`)
  - `runtime` (`platform.runtime_offline`, `platform.runtime_recovery`, `platform.environment_prepare_failed`, `platform.workflow_step_moved`)
  - `agent` (`agent_error.context_overflow`, `agent_error.process_failure`, `agent_error.agent_blocked`)
  - `other` (`platform.cancelled`, `agent_error.unknown`)
- **Smart Auto-Retry Policy**: Auto-retry **only** transient faults (`runtime_offline`, `runtime_recovery`, `timeout` → max 2 attempts; `provider_network` → max 3 attempts with 5s backoff). Never auto-retry `auth`, `quota_limit`, `context_overflow`, `missing_config`, or `workflow_step_moved`; instead surface immediately in **Next** + **Execution Log** and move `active` back to `open` when no retry remains.
- **Usage Attribution (`034`)**: Add `agent_profile_id`, `squad_id`, `issue_id`, `job_id`, `duration_ms` columns to `canvas_token_usage_events` (`token_usage_events.go`) so every chat turn and queue job attributes cost, tokens, cache hit rate, and duration to Agent, Squad (Lead + delegated members), and Issue.

#### [MODIFY] [usage-pane.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/settings/usage-pane.tsx), [triage-list.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/next/triage-list.tsx), [task-board.tsx](file:///d:/projects/fabrik/gui/frontend/src/features/tasks/task-board.tsx) & [NEW] `usage-errors-tab.tsx`, `column-handoff-popover.tsx`, `issue-wakeups-panel.tsx`
- **`TaskBoard` Column Headers**: Add subtle **"Hand to…"** indicator/popover on each Kanban column header (and full Workflow Handoffs editor in `Settings → Project`) showing who owns each stage.
- **`IssueWakeupsPanel`** in `DetailSidebar` + System Stage-Barrier chip next to `DetailSubtasks` (toggleable per issue, editable instruction, Wake Now, history).
- **`Next` Triage Inbox (`triage-list.tsx`)**: Add `escalation` / `failed_run` triage items (with failure class badge + 1-click Retry / Open Issue / Open Chat) and **Snooze** (`1h | Tomorrow 9am | Custom`) on triage items.
- **`UsagePane` (`usage-pane.tsx`)**: Upgrade into **`Usage` \| `Errors` tabs** with `Project` & `Attribution` (`All | Standalone | <Squad>`) filters, **Agents / Squads Leaderboard** (expandable squad breakdown with Lead badge), and **Errors tab** (Failed runs, Failure rate, Daily errors stacked by class, Failure mix + raw codes toggle, Errors by Agent/Squad).

---

## Bulletproof Edge-Case Matrix (Verified Before Code)

| Edge Case | Guaranteed Behavior |
| --- | --- |
| Assigning an issue in `backlog` to an Agent or Squad | Saved as assignee; **0 runs enqueued**. Moving out of `backlog` starts the run immediately. |
| Rapidly posting 3 comments while an agent's run is `queued` | Partial unique index merges all 3 into `coalesced_comment_ids_json` on the **single queued run**. |
| User edits an Agent's instructions/model mid-run | Running job finishes with its snapshotted brief & `ContextReceipt`; next run picks up the updated config. |
| Archiving a Squad that owns open issues or column handoffs | Open issues & column handoffs transfer to the Squad's former `leader_id`; history & activity logs remain intact. |
| Lead Agent writes a comment after logging `no_action` | Server rejects the comment (`squad_no_action_silent`), keeping the thread noise-free. |
| Two members in `direct` handoff mode ping-pong endlessly | Automatically escalates to Squad Lead on round 3 (or 20 handoffs / 24h) with timeline entry explaining why. |
| Human drags card from `active` to `blocked` while an agent run is mid-flight | Stale run's attempt to move status to `in_review` fails with `workflow_step_moved` and asks the agent to leave a comment instead. |
| Two agents work on two issues in the same repo simultaneously | Each edit job runs in its own `jobWorktree` + `Coordinator.repoLock` protects main working-tree operations; Windows PTY locks released via `RegisterWorktreeReleaseHook`. |
| App or `fabrik-server` crashes mid-run | `ReconcileRuntimeOnStartup` marks interrupted jobs `platform.runtime_recovery`, respects smart retry ceiling, and pauses overdue queued chat turns safely. |
| Remote client connected via `fabrik-server` | Every `TeamService` / `IssueService` / `SchedulerService` RPC passes `remote_access_overrides.go` RBAC (`CapView`/`CapEdit`/`CapRun`) and receives live `events.Hub` fan-out. |

---

## Verification Plan

### Automated Tests
1. **Go CLI, Stores, Scheduler & MCP Gates**:
   ```bash
   cd cli && go test ./internal/sqlmigrate/... ./internal/canvasstore/... ./internal/issuestore/... ./internal/canvasacp/... ./internal/scheduler/... ./internal/flow/... ./internal/mcpserver/... ./canvasapi/...
   cd cli && go vet ./...
   cd cli && go build ./cmd/fabrik
   ```
   - Migration tests: upgrade fresh + populated `canvas.db` (`031 → 034`) and `issues.db` (`004 → 005`), plus `fabrik sync` JSONL round-trip compatibility.
   - Squad & Lead tests: golden prompt snapshots for `BuildLeaderBriefing` & `BuildMemberBriefing`, `no_action` silent enforcement, self-trigger suppression, `direct` mode escalation at round 3 / 20-per-24h / worker failure / missing target, and `ProjectLead` auto-triage.
   - Dispatch & Steering tests: Backlog parking-lot guard, comment coalescing under concurrent posts, `FakeProvider` mid-run `InjectSupplement` (`Waiting → Read`), retry-same-agent preservation, `workflow_step_moved` stale guard, wakeup stage-barrier & loop circuit breaker, and failure classifier auto-retry matrix.
2. **GUI Go Backend & Remote-Server RBAC Gates**:
   ```bash
   cd gui && go test ./...
   cd gui && go vet ./...
   ```
   - Regenerate and validate `remote_access_gen.go` / `remote_pathargs_gen.go` (`remote_access_test.go`, `remote_e2e_test.go`) confirming zero unclassified remote methods.
3. **SolidJS Frontend Gates**:
   ```bash
   cd gui/frontend && bun run guard && bun run check && bun test
   ```
   - Unit & component tests for `Team` screen (`Agents`, `Squads`, `Skills`, `BriefPreview`), `AssigneePicker`, `IssueTriggerPreview`, `IssueExecutionLog`, `QuickActionsStrip`, `ColumnHandoffPopover`, `IssueWakeupsPanel`, and `UsagePane` (`Usage` + `Errors` tabs).

### Manual End-to-End Walkthrough
1. Start `mise run dev:gui` on a test repo (plus verify against a paired `fabrik-server` instance).
2. Open **Team**: inspect seeded Agents & **Delivery Squad**, create a custom specialist agent using one of the 5 existing providers, attach a Skill, and verify **Brief Preview** on the Squad.
3. Open **Settings → Project**: set **Project Lead** to **Delivery Squad** and toggle auto-triage.
4. From Command Palette (`>`), run **Issue: Create New** in `backlog` assigned to Delivery Squad → verify **0 runs start**. Move card to `open` → verify Lead Agent wakes, logs `squad activity`, delegates via `@builder`, and stops while issue stays `active`.
5. Click live `"Builder is working"` chip → verify **Issue Execution Log**, **Context Received** receipt, and seamless jump to **Tracker** (diff/terminal) and **Chats** (Discuss in Chat).
6. While Builder runs on Claude/OpenCode/ACP, post a steering comment (`Add to current run`) → verify `Waiting to read` → `Read by Builder`. Verify Cursor/Antigravity cleanly offer `Start after` / `Stop & restart` when hook steering is unavailable.
7. Toggle Squad to **Members hand off directly**: verify direct `@builder` → `@reviewer` handoff, and trigger forced escalation back to Lead on simulated failure / round 3.
8. Configure a **Column Handoff** on `in_review` → move card → verify handoff triggers Reviewer; manually move card mid-run → verify stale-step guard prevents clobbering.
9. Create staged sub-issues (`stage 1` + `stage 2` in `backlog`) → close stage 1 → verify **System Wakeup** wakes Squad Lead.
10. Open **Settings → Usage** → verify **Usage** (By Agent / By Squad / By Issue) and **Errors** tabs reflect the runs accurately, and verify **Next** surfaces failed runs & escalations with Snooze.
