# Spec: Local GitHub Actions — Real Triggers & Visual Flow Studio

Status: IMPLEMENTED (2026-12-01)

Aligned decisions:
- **Triggers (all 6):** `trigger.manual` (typed dispatch inputs), `trigger.git_hook` (and `trigger.git_diff` alias), `trigger.file_watch`, `trigger.schedule`, `trigger.webhook_event`, `trigger.fabrik_event` (unifying `trigger.issue_ready` and `trigger.canvas_thought`).
- **Runtime:** Dual-host — embedded inside the Fabrik Desktop GUI (`gui/app.go`) plus headless CLI (`fabrik flow daemon` and direct `fabrik flow trigger git-hook` when the GUI is closed).
- **Visual Studio:** Upgraded visual DAG canvas + live YAML tab + GitHub-Actions-style Runs & live streaming logs explorer.
- **Zero dependency bloat:** Strictly Go stdlib + existing `gopkg.in/yaml.v3` (YAML round-trip via Wails RPC) and existing frontend primitives (`@kobalte/core`, `solid-sonner`, `@iconify/tailwind4`, `createDecisionMachine`). No new Go or npm dependencies.

---

## 1. Problem & Current Gaps

Fabrik's Flow Studio and workflow engine execute linear/branching DAGs manually, but lack real event-driven triggers, GitHub-Actions execution semantics, and visual authoring for triggers/runs:

1. **Triggers are no-op stubs:**
   - `cli/internal/scheduler/workflow.go` (`runTrigger`, lines 721–758) only fetches the first ready issue for `trigger.issue_ready` and echoes `Triggered <kind> on <repo_path>`. Nothing listens for git hooks, file saves, cron schedules, webhooks, or Fabrik events.
   - `cli/canvasapi/workflows.go` (`CanvasStartWorkflowRun`, line 163) hardcodes `triggerKind = "manual"` and passes no inputs or trigger event payload.
2. **No trigger daemon or hook integration:**
   - There is no background trigger manager in `gui/app.go`, no git hook installer (`pre-commit`, `post-commit`, `pre-push`, `post-checkout`, `post-merge`), no file watcher, no cron evaluator, and no loopback webhook endpoint.
3. **Zero visual trigger/execution authoring:**
   - `gui/frontend/src/features/flows/flow-node-config-fields.tsx` handles gates, conditions, MCP, HTTP, CLI, memory, issues, and sandboxes, but has zero configuration UI for any `trigger.*` node.
   - Workflows cannot be toggled `enabled` / paused, have no workflow-level `env`, `concurrency`, or `timeout_sec`, and nodes lack `if` conditions, `working_directory`, `timeout_sec`, or `continue_on_error`.
   - `gui/frontend/src/features/flows/flows-view.tsx` only shows a JSON textarea in `flow-overview-inspector.tsx` — no live YAML editor and no Actions-style run/log explorer.
4. **Broken shell variable flattening & buffered logs:**
   - `cli/internal/scheduler/workflow.go` (lines 1103–1109) tries `json.Unmarshal(b, &strVars)` directly into `map[string]string` where `vars` values are JSON objects (such as `trigger.issue` or `steps.<id>`), causing `json.Unmarshal` to fail and drop variables for shell interpolation.
   - `cli/internal/connectors/exec.go` (`RunShell`) buffers stdout/stderr until command completion, so long-running CI/build commands give no live output in Flow Studio.

---

## 2. Blueprint Schema & GitHub-Actions Semantics (Backward-Compatible)

All additions to `flowcatalog.PresetDefinition` and `flowcatalog.PresetNode` (`cli/internal/flowcatalog/presets.go`) use `omitempty` tags so every existing `.fabrik/flows/*.yaml` and SQLite blueprint remains valid without migration.

### 2.1 Workflow-Level Fields (`PresetDefinition`)

```go
type FlowConcurrency struct {
    Group string `yaml:"group" json:"group"` // e.g. "${{ trigger.repo }}-${{ trigger.branch }}"
    Mode  string `yaml:"mode" json:"mode"`   // "cancel" | "queue" | "skip"
}

type PresetDefinition struct {
    // ...existing fields (ID, Slug, Title, Description, Category, Nodes, Edges)...
    Enabled     bool              `yaml:"enabled,omitempty" json:"enabled,omitempty"`
    Env         map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
    Concurrency *FlowConcurrency  `yaml:"concurrency,omitempty" json:"concurrency,omitempty"`
    TimeoutSec  int               `yaml:"timeout_sec,omitempty" json:"timeout_sec,omitempty"`
}
```

- `enabled`: Default `false` for newly created/imported trigger flows until armed in the UI or YAML (explicit manual runs work regardless of `enabled`).
- `env`: Merged into all child shell commands and subagent prompts; node-level `env` overrides workflow-level `env`.
- `concurrency`: Enforced in `cli/canvasapi/workflows.go` before launching a run:
  - `cancel`: cancels any active `running`/`queued` run with the same interpolated `group`, then starts the new run.
  - `queue`: marks the new run `queued` and starts it once the active run in `group` finishes.
  - `skip`: records a skipped trigger audit row (`canvas_workflow_trigger_events`) without creating a new run.
- `timeout_sec`: Bounds the entire `WorkflowEngine.Run` context via `context.WithTimeout` (default `0` = no workflow-wide cap).

### 2.2 Step/Node-Level Fields (`PresetNode`)

```go
type PresetNode struct {
    // ...existing fields (ID, Kind, Title, Description, Position, Config, Provider, Skills)...
    If               string            `yaml:"if,omitempty" json:"if,omitempty"`
    Env              map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
    WorkingDirectory string            `yaml:"working_directory,omitempty" json:"working_directory,omitempty"`
    TimeoutSec       int               `yaml:"timeout_sec,omitempty" json:"timeout_sec,omitempty"`
    ContinueOnError  bool              `yaml:"continue_on_error,omitempty" json:"continue_on_error,omitempty"`
}
```

- **`if` expression evaluator** (evaluated before executing a non-trigger node):
  - Functions: `success()` (no prior error in run), `failure()` (upstream/run error recorded), `always()` (run even after failure/cancellation unless parent cancelled).
  - Comparisons & logical ops: `==`, `!=`, `contains(a, b)`, `startsWith(a, b)`, `&&`, `||`, `!`, parentheses, string/bool literals, and context paths (`trigger.branch == 'main'`, `inputs.deploy == 'true'`, `steps.n_gate.exit_code == '0'`).
  - When `if` evaluates to `false`, the engine emits `StepStatusSkipped` (`"skipped"`), writes `steps.<id>.status = "skipped"`, and cascades forward edges unless the downstream node itself has `if: always()` or `failure()`.
- **`working_directory`**: Resolved relative to active `RepoPath` (with path-traversal containment check inside `RepoPath` unless absolute cross-repo node explicitly changed `activeRepo`).
- **`timeout_sec`**: Per-node execution timeout passed to `RunShell` / `RunHTTP` / `RunWorkflowSubagent`.
- **`continue_on_error`**: When `true`, a failing step records `StepStatusFailed` in telemetry/step output (`steps.<id>.status = "failed"`), does not abort the run, and still routes outgoing `out` / `pass` / `fail` edges cleanly.

### 2.3 Unified Context & Interpolation

Fix `cli/internal/scheduler/workflow.go` (`flatVars`) and extend `cli/internal/connectors/exec.go` (`Interpolate`):

- **Syntax:** Support both `{{path}}` and GitHub-Actions `${{ path }}` in commands, HTTP URLs/headers/bodies, notify messages, `concurrency.group`, `if` expressions, and subagent prompt templates.
- **Recursive JSON Flattening:** Recursively flatten nested JSON objects/arrays in `st.vars` into dot-notation (`trigger.branch`, `trigger.payload.ref`, `inputs.target`, `steps.n_gate.exit_code`, `env.FOO`, `run.id`, `run.workflow_slug`).
- **Standard Context Keys:**
  - `trigger.kind`, `trigger.ref`, `trigger.repo`, `trigger.branch`, `trigger.sha`, `trigger.commit_message`, `trigger.files` (comma-joined & JSON array), `trigger.hook`, `trigger.payload.*`
  - `inputs.<name>` (from `trigger.manual` dispatch)
  - `env.<KEY>` (merged workflow + node env)
  - `steps.<node_id>.{status,port,exit_code,stdout,stderr,error,payload.*}`
  - `run.{id,workflow_slug,attempt}`

### 2.4 Example Upgraded `.fabrik/flows/example-ci.yaml`

```yaml
id: flow-local-pr-ci
slug: local-pr-ci
title: Local Branch CI & Hygiene
description: Runs hygiene checks on pre-push and full test gates on main or manual dispatch.
category: Machine CI
enabled: true
env:
  CI: "true"
concurrency:
  group: ci-${{ trigger.repo }}-${{ trigger.branch }}
  mode: cancel
timeout_sec: 900
nodes:
  - id: n_hook
    kind: trigger.git_hook
    title: On Pre-Push
    position: { x: 64, y: 128 }
    config:
      events: ["pre-push"]
      branches: ["main", "feat/*"]
      paths_ignore: ["docs/**", "*.md"]
      blocking: true
  - id: n_manual
    kind: trigger.manual
    title: Manual Dispatch
    position: { x: 64, y: 288 }
    config:
      inputs:
        - name: profile
          label: Gate Profile
          type: choice
          default: fast
          options: ["fast", "full", "lint"]
          required: true
  - id: n_gate
    kind: control.quality_gate
    title: Repo Quality Gate
    position: { x: 384, y: 208 }
    timeout_sec: 600
    config:
      auto_detect: true
      profile: "${{ inputs.profile }}"
  - id: n_notify_fail
    kind: connector.notify
    title: Notify Failure
    if: failure()
    position: { x: 704, y: 208 }
    config:
      level: error
      title: "CI Failed on ${{ trigger.branch }}"
      message: "Step n_gate failed (exit ${{ steps.n_gate.exit_code }})"
edges:
  - id: e1
    from: n_hook
    from_port: out
    to: n_gate
    to_port: in
  - id: e2
    from: n_manual
    from_port: out
    to: n_gate
    to_port: in
  - id: e3
    from: n_gate
    from_port: fail
    to: n_notify_fail
    to_port: in
```

*Note on multi-trigger DAGs:* A workflow may have multiple `trigger.*` nodes (just like GitHub Actions `on: [push, workflow_dispatch]`). When triggered by event X, only the matching trigger node(s) emit `"out"` and non-matching trigger nodes are marked `"skipped"`. `nextReadyBatch` in `workflow.go` only cascades `"skipped"` to a downstream node when **all** incoming forward edges were skipped (`anyTaken == false`), so shared downstream nodes (like `n_gate` above) still execute when triggered by either `n_hook` or `n_manual`.

---

## 3. Real Trigger Specifications (All 6 Kinds)

| Kind | Title | Replaces / Aliases | Primary Config Keys | Trigger Context Emitted |
|---|---|---|---|---|
| `trigger.manual` | Manual Dispatch | — | `inputs[]` (`name`, `label`, `type`, `default`, `required`, `options`, `description`) | `inputs.<name>`, `trigger.kind="manual"` |
| `trigger.git_hook` | Git Hook | Aliases `trigger.git_diff` | `events[]`, `branches[]`, `branches_ignore[]`, `paths[]`, `paths_ignore[]`, `blocking` | `trigger.hook`, `trigger.branch`, `trigger.sha`, `trigger.commit_message`, `trigger.files` |
| `trigger.file_watch` | File Watcher | — | `paths[]`, `ignore[]`, `events[]`, `debounce_ms` | `trigger.files`, `trigger.event` (`write`/`create`/`remove`) |
| `trigger.schedule` | Schedule / Cron | — | `cron`, `timezone`, `skip_if_dirty` | `trigger.schedule`, `trigger.scheduled_at` |
| `trigger.webhook_event` | Local Webhook | — | `path`, `secret`, `methods[]` | `trigger.method`, `trigger.headers.*`, `trigger.payload.*` |
| `trigger.fabrik_event` | Fabrik Event | Unifies `trigger.issue_ready` & `trigger.canvas_thought` | `events[]`, `issue_kind`, `max_priority`, `board_id` | `trigger.event`, `trigger.issue.*`, `trigger.thought.*` |

### 3.1 `trigger.manual` (`workflow_dispatch`)
- Supports typed input definitions: `string`, `boolean`, `choice` (dropdown `options`), `number`.
- Defaults are applied when inputs are omitted; missing `required` inputs fail validation before run start.
- CLI: `fabrik flow run <slug> --input profile=full --input dry=true`.
- GUI: Clicking `Run` opens `FlowDispatchDialog` whenever the active flow's `trigger.manual` node defines ≥1 input (or runs immediately if no inputs are defined).

### 3.2 `trigger.git_hook` (and `trigger.git_diff` compatibility)
- Supported git hook events: `pre-commit`, `post-commit`, `pre-push`, `post-checkout`, `post-merge`.
- Filters (all optional, glob-matched via stdlib / lightweight glob matcher supporting `**`):
  - `branches` / `branches_ignore` (matched against current branch `git rev-parse --abbrev-ref HEAD`).
  - `paths` / `paths_ignore` (matched against staged files on `pre-commit`, pushed/HEAD diff files on `pre-push`/`post-commit`/`post-merge`).
- **Hook installation (`cli/internal/flowtrigger/githooks.go`):**
  - Resolves hooks directory via `git rev-parse --git-path hooks` (respects `core.hooksPath`, e.g., `.lefthook` or `.husky` coexistence).
  - Appends/updates a delimited managed block (`# BEGIN FABRIK FLOW HOOK` … `# END FABRIK FLOW HOOK`) with `0755` permissions on POSIX and `#!/bin/sh` shebang (works with Git for Windows Bash too) invoking:
    `fabrik flow trigger git-hook <event> --repo "$PWD" -- "$@" || exit $?`
  - Uninstalling removes only the delimited Fabrik block, restoring non-Fabrik hooks intact.
- **Execution mode (`blocking: bool`):**
  - When `blocking: true` (typical for `pre-commit` / `pre-push`), `fabrik flow trigger git-hook` runs matching enabled workflows synchronously inline and exits non-zero if any workflow fails (blocking the commit/push). Also posts run start/completion events to the running daemon/GUI if reachable so the UI shows live progress.
  - When `blocking: false` (typical for `post-commit` / `post-checkout`), it dispatches to the running GUI/daemon over loopback `/internal/git-hook` if alive, else runs detached/background via CLI.

### 3.3 `trigger.file_watch`
- Zero-dependency stdlib stat-snapshot poller (`1s` scan interval per watched repo, ignoring `.git/**`, `node_modules/**`, `dist/**`, `build/**`, `.fabrik/**` by default plus user `ignore[]` globs).
- Matches `paths[]` globs and `events[]` (`write`, `create`, `remove`).
- Coalesces bursts using `debounce_ms` (default `1500ms`, min `250ms`, max `60000ms`) before firing a single run with `trigger.files` populated.
- Poller-based design avoids OS file-descriptor exhaustion on large Windows/macOS repositories and requires zero CGo or third-party watcher packages.

### 3.4 `trigger.schedule`
- Zero-dependency 5-field cron parser (`min hour dom month dow`) in `cli/internal/flowtrigger/cron.go`, supporting `*`, `*/n`, ranges `1-5`, lists `1,15`, month/weekday names, and `@hourly`, `@daily`, `@weekly`, `@every 15m` aliases.
- `timezone`: IANA zone (`time.LoadLocation`, defaults to `Local`).
- `skip_if_dirty`: when `true`, checks `git status --porcelain` and skips firing (logged to trigger audit table) if the working tree has uncommitted changes.
- Exposes `PreviewCron(expr, tz, count)` over Wails RPC so the inspector displays the next 3 scheduled run timestamps live.

### 3.5 `trigger.webhook_event`
- Loopback-only HTTP server (`127.0.0.1:<port>`, refusing any non-loopback bind — same security posture as `cli/internal/listen/server.go`).
- Routes `POST` (or configured `methods[]`) on `/hooks/<path>` (normalized, leading `/` enforced) to enabled workflows with a matching `trigger.webhook_event` node.
- Optional `secret`: verifies `X-Hub-Signature-256` (`sha256=<hmac>`, constant-time `hmac.Equal`) OR `Authorization: Bearer <secret>`. Invalid signatures return `401 Unauthorized` and log a rejected trigger audit row.
- Returns `202 Accepted` JSON `{ "ok": true, "runs": [{ "workflow_slug": ..., "run_id": ... }] }`.

### 3.6 `trigger.fabrik_event` (plus `trigger.issue_ready` & `trigger.canvas_thought` compatibility)
- Subscribes to internal Fabrik domain events:
  - `issue.created`, `issue.ready`, `issue.claimed`, `issue.closed`
  - `canvas.thought_created`, `canvas.decision_made`
- Filters: optional `issue_kind` (`task|bug|feature|chore|epic`), `max_priority` (`0..4`), `board_id`.
- Existing `trigger.issue_ready` and `trigger.canvas_thought` nodes continue to work natively: they remain valid in blueprints and automatically map to `issue.ready` and `canvas.thought_created` when a workflow is armed.
- Emitted in-process from `canvasapi` / GUI RPCs and relayed from headless `fabrik` CLI commands (`fabrik issue create/close`, `fabrik canvas ...`) via loopback `/internal/event` when a daemon is active.

---

## 4. Trigger Daemon, Concurrency, Safety & Database Schema

### 4.1 New Package `cli/internal/flowtrigger/`

- `manager.go`: Coordinates enabled workflows across registered repos/projects, runs reload on workflow save/delete/enable/sync, enforces per-trigger cooldowns & anti-loop depth checks, records `canvas_workflow_trigger_events`.
- `cron.go`: 5-field + `@every` cron parser and scheduler loop.
- `filewatch.go`: Debounced glob-filtered stat poller.
- `githooks.go`: Safe `git rev-parse --git-path hooks` marker-block installer, status checker, and hook payload builder.
- `webhook.go`: Loopback HTTP server serving `/hooks/*` plus token-authenticated `/internal/git-hook` and `/internal/event`.
- `events.go`: In-process pub/sub bus (`Publish(ctx, Event)`) for Fabrik issue/canvas events.
- `filter.go`: Glob (`**`, `*`, `?`) matcher for branch/path filters + `if` expression parser/evaluator.
- `daemon_lock.go`: Single-owner discovery file `~/.fabrik/flow-daemon.json` (`pid`, `port`, `token`, `started_at`, `host: "gui"|"cli"`) + `.lock` file (matching `cli/internal/listen`).

### 4.2 Dual-Host Lifecycle (GUI + CLI)

1. **Fabrik Desktop GUI (`gui/app.go`):**
   - `NewApp` initializes and starts `flowtrigger.Manager` (binds loopback webhook/internal listener on `127.0.0.1:0` or configured port, writes `~/.fabrik/flow-daemon.json`, loads all enabled workflows across known repos).
   - `App.Shutdown` cleanly stops watchers, cron loop, and HTTP server and removes `~/.fabrik/flow-daemon.json` only if owned by the current process token.
   - `WorkflowService` (`gui/rpc_workflows.go`) calls `triggerMgr.Reload()` whenever a workflow is saved, toggled, deleted, or repo-synced.
2. **Headless CLI (`cli/cmd/fabrik/flow.go` + new `flow_trigger.go`):**
   - `fabrik flow daemon [--repo <path>] [--port <n>]` — runs the exact same `flowtrigger.Manager` headlessly when the GUI isn't running (`ErrDaemonAlreadyRunning` if GUI or another daemon owns the lock).
   - `fabrik flow hooks install|uninstall|status [--repo <path>]` — manages git hooks for enabled `trigger.git_hook` workflows in a repo.
   - `fabrik flow trigger git-hook <event> [--repo <path>]` — invoked by installed git hooks; evaluates filters, runs inline if `blocking: true` or no daemon is running, or forwards to active daemon.
   - `fabrik flow trigger webhook <slug-or-path> [--data <json>]` / `fabrik flow trigger event <event> [--repo <path>]` — simulates or dispatches trigger payloads from CLI/scripts.
   - `fabrik flow enable|disable <slug>` and `fabrik flow run <slug> --input key=value`.

### 4.3 Anti-Loop & Safety Guards

- Every shell command / subagent spawned by `WorkflowEngine` receives `FABRIK_FLOW_RUN_ID`, `FABRIK_FLOW_SLUG`, and `FABRIK_FLOW_DEPTH` (`depth + 1`).
- Any trigger fired with `FABRIK_FLOW_DEPTH >= 3` is rejected with reason `max_recursion_depth`.
- File watchers and git hooks default to suppressing self-generated writes while a flow run is actively executing in the same repo unless explicitly opted in, plus a configurable cooldown (default `2000ms` per workflow+trigger).

### 4.4 Streaming Step Logs

- Extend `connectors.ShellRequest` (`cli/internal/connectors/types.go` & `exec.go`) with `OnChunk func(stream, chunk string)` (called from goroutines reading `stdout`/`stderr` pipes via `bufio.Scanner` / chunked reader while still accumulating `ShellResult.Stdout`/`Stderr`).
- `WorkflowEngine` forwards chunks to `Emit(WorkflowEvent)` or a dedicated `OnLog func(WorkflowLogChunk)` callback.
- `cli/canvasapi/workflows.go` emits Wails event `canvas-workflow-step-log` (`{run_id, node_id, stream: "stdout"|"stderr", chunk, ts}`).

### 4.5 SQLite Migration `cli/internal/sqlmigrate/sql/canvas/024_workflow_triggers.sql`

```sql
ALTER TABLE canvas_workflows ADD COLUMN enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_workflow_runs ADD COLUMN inputs_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE canvas_workflow_runs ADD COLUMN trigger_payload_json TEXT NOT NULL DEFAULT '{}';

CREATE TABLE IF NOT EXISTS canvas_workflow_trigger_events (
  id TEXT PRIMARY KEY,
  workflow_id TEXT REFERENCES canvas_workflows(id) ON DELETE CASCADE,
  workflow_slug TEXT NOT NULL DEFAULT '',
  repo_path TEXT NOT NULL DEFAULT '',
  trigger_kind TEXT NOT NULL DEFAULT '',
  event_name TEXT NOT NULL DEFAULT '',
  outcome TEXT NOT NULL DEFAULT '', -- "fired" | "skipped" | "debounced" | "rejected" | "failed"
  reason TEXT NOT NULL DEFAULT '',
  run_id TEXT NOT NULL DEFAULT '',
  payload_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_wf_trigger_events_wf ON canvas_workflow_trigger_events(workflow_id, created_at DESC);
```

### 4.6 New Wails RPCs (`gui/rpc_workflows.go`) & Events

- RPCs:
  - `SetEnabled(id string, enabled bool) (canvasapi.CanvasWorkflow, error)`
  - `ToYAML(def canvasapi.FlowPresetDefinition) (string, error)` / `ParseYAML(raw string) (canvasapi.FlowPresetDefinition, error)`
  - `PreviewCron(expr, tz string, count int) ([]string, error)`
  - `TriggerStatus(repoPath string) (canvasapi.FlowTriggerStatus, error)` (daemon running/port/webhook base URL, armed trigger count, git hooks status, next cron ticks)
  - `ListTriggerEvents(workflowID string, limit int) ([]canvasapi.WorkflowTriggerEventRecord, error)`
  - `TestFireTrigger(workflowID, nodeID string, payloadJSON string) (canvasapi.FlowStartResult, error)`
  - `InstallGitHooks(repoPath string) (canvasapi.GitHooksStatus, error)` / `UninstallGitHooks(repoPath string) (canvasapi.GitHooksStatus, error)` / `GitHooksStatus(repoPath string) (canvasapi.GitHooksStatus, error)`
  - `StartRun` accepts optional `Inputs map[string]any` in `FlowStartInput`.
- Events:
  - `canvas-workflow-step-log`
  - `canvas-workflow-trigger-status`
  - `canvas-workflow-trigger-fired`

---

## 5. Visual Flow Studio Overhaul (`gui/frontend/src/features/flows/`)

Strictly adheres to `DESIGN.md` and `solidjs-ui`: Kobalte primitives (`Tabs`, `Dialog`, `Popover`, `SelectField`, `Checkbox`, `Switch`), max 1 container level (no card-in-card), `.chrome-*` glass only on floating overlays, `@theme inline` tokens (`bg-base`, `bg-panel`, `bg-card`, `text-fg`, `text-muted`, `border-line`), `splitProps` on all components, and `createDecisionMachine` for async trigger/hook mutations.

### 5.1 Toolbar, Arm Toggle & View Switcher (`flow-toolbar.tsx`, `flows-view.tsx`)
- Segmented `Tabs` in toolbar/subbar: **Canvas** | **YAML** | **Runs** (keyboard-accessible, persists per session).
- **Arm / Pause switch** (`Switch` / toggle badge) next to workflow selector showing `Armed` (live triggers active) vs `Paused` (manual runs only), calling `WorkflowService.SetEnabled`.
- **Trigger Runtime Popover** (`flow-trigger-status-popover.tsx`): status pill (`Triggers: N armed` + webhook loopback URL e.g. `127.0.0.1:49210`) opening a floating popover showing:
  - Armed triggers for active repo, next cron fire times, webhook URL, and git hooks installed/out-of-sync status with one-click `Install / Sync Git Hooks`.
  - Recent trigger audit log (`fired` / `skipped` / `rejected` + reason + jump to run).

### 5.2 Triggers-First Palette (`flow-palette-drawer.tsx`)
- Split `Tools & Control` into two clear sections at the top:
  1. **Triggers (`on:`)** — `Manual Dispatch`, `Git Hook`, `File Watcher`, `Schedule (Cron)`, `Local Webhook`, `Fabrik Event`.
  2. **Actions & Control** — `Quality Gate`, `Human CTA`, `Condition`, `For Each Issue`, `Parallel Roll-up`, `Graph Context`, `Wiki Ops`, `Issue Ops`, `Memory Ops`, `Git Worktree`, `MCP Tool`, `App CLI`, `HTTP Request`, `Cross Repo`, `Notify`, `Unkernel Sandbox`.
  3. **Agents** & **Skills** below (unchanged behavior).

### 5.3 Visual Trigger & Execution Badges on Cards (`flow-card.tsx`)
- `trigger.*` nodes render a distinct visual accent (left accent border stripe + `TRIGGER` meta pill) and live config summary pills:
  - `trigger.git_hook`: e.g., `pre-commit · main · blocking`
  - `trigger.file_watch`: e.g., `watch: **/*.go · 1.5s`
  - `trigger.schedule`: e.g., `cron: 0 2 * * *`
  - `trigger.webhook_event`: e.g., `POST /hooks/deploy`
  - `trigger.manual`: e.g., `2 inputs`
  - `trigger.fabrik_event`: e.g., `issue.ready`
- Non-trigger action nodes show compact metadata chips when configured: `if: failure()`, `continue-on-error`, `timeout: 5m`.
- Trigger context menu / selected quick action includes **Test Fire Trigger** (`TestFireTrigger`).

### 5.4 No-Code Trigger Config Editors (`flow-trigger-config-fields.tsx`)
Rendered inside `FlowNodeConfigFields` when a `trigger.*` node is selected:
- **`trigger.manual`:** Interactive **Inputs Builder** list (add/remove/reorder rows: `name`, `label`, `type` select `string|boolean|choice|number`, `default`, `required` checkbox, comma-separated `options` when `choice`).
- **`trigger.git_hook` (and `trigger.git_diff`):** Multi-checkboxes for `pre-commit`, `post-commit`, `pre-push`, `post-checkout`, `post-merge`; `branches` & `branches_ignore` tag/comma inputs; `paths` & `paths_ignore` glob inputs; `blocking` toggle with helper note; inline Git Hook status badge + `Install / Sync Hooks` button.
- **`trigger.file_watch`:** `paths` glob list, `ignore` glob list (with sensible defaults chip), `events` (`write`, `create`, `remove`) checkboxes, `debounce_ms` numeric input.
- **`trigger.schedule`:** Quick preset chips (`Every 15m`, `Hourly`, `Daily 02:00`, `Weekdays 09:00`), 5-field `cron` input, `timezone` input/select (`Local`, `UTC`, common zones), `skip_if_dirty` checkbox, and live **Next 3 Runs** preview backed by `PreviewCron` RPC.
- **`trigger.webhook_event`:** `path` input, HTTP `methods` checkboxes, `secret` masked input + `Generate Secret` button, copyable live loopback URL (`http://127.0.0.1:<port>/hooks/<path>`), copyable `curl` test snippet, and `Test Fire` button.
- **`trigger.fabrik_event` (and `trigger.issue_ready`/`trigger.canvas_thought`):** Event checkboxes (`issue.created`, `issue.ready`, `issue.claimed`, `issue.closed`, `canvas.thought_created`, `canvas.decision_made`) plus optional `issue_kind`, `max_priority`, `board_id` filters.

### 5.5 Step Execution & Workflow Overview Config
- **Step Execution section (`flow-inspector-drawer.tsx`):** Collapsible `Execution & Conditions` group on non-trigger nodes for `if` (with quick chips: `success()`, `failure()`, `always()`), `working_directory`, `timeout_sec`, `continue_on_error`, and key-value `env` editor.
- **Workflow Overview (`flow-overview-inspector.tsx`):** Workflow `enabled` toggle, `env` key-value pairs, `concurrency` (`group` + `mode`: `cancel|queue|skip`), `timeout_sec`, and **Trigger Audit Log** list alongside **Recent Runs**.

### 5.6 Live YAML Tab (`flow-yaml-editor.tsx`)
- Clean two-way sync between Canvas and `.fabrik/flows/<slug>.yaml` using `WorkflowService.ToYAML` and `WorkflowService.ParseYAML` (preserving `gopkg.in/yaml.v3` formatting).
- Shows live `ValidateDefinition` errors/warnings as clickable banners; clicking `Apply to Canvas` (or debounced valid parse) updates the visual graph immediately without leaving the tab.

### 5.7 Actions-Style Runs & Live Streaming Logs (`flow-runs-view.tsx`)
- Replaces the cramped sidebar-only run output when viewing **Runs** tab:
  - **Left column:** Filterable run history list showing status icon, workflow run ID, trigger kind + ref (`git_hook · pre-push · main`), duration, and timestamp.
  - **Right column:** Run header (Trigger payload preview, inputs, `Re-run`, `Cancel`, and inline Human CTA `Approve / Review / Stop` bar when `waiting_human`) + ordered **Step Accordion / Timeline** where clicking any step displays live streaming stdout/stderr (`canvas-workflow-step-log`) in a JetBrains Mono log pane with auto-scroll and copy-log action.

### 5.8 Manual Dispatch Dialog (`flow-dispatch-dialog.tsx`)
- Kobalte `Dialog` triggered by `Run` when the workflow's `trigger.manual` node defines `inputs`:
  - Renders typed fields (`Input`, `Checkbox`, `SelectField`, number `Input`), validates `required`, and submits `{ inputs }` to `StartRun`.

### 5.9 Upgraded Built-in Presets (`cli/internal/flowcatalog/presets.go`)
- Upgrade `pre-push-hygiene` to use `trigger.git_hook` (`events: ["pre-push"]`, `blocking: true`) while preserving its graph structure.
- Add 2 new built-in presets showcasing real triggers:
  - `watch-test-loop`: `trigger.file_watch` (`**/*.go`, `**/*.ts`, `**/*.tsx`, `debounce_ms: 1500`) → `control.quality_gate` (`profile: fast`) → `connector.notify` (on fail).
  - `nightly-repo-health`: `trigger.schedule` (`0 2 * * *`, `skip_if_dirty: true`) → `fabrik.graph_explore` + `fabrik.wiki_ops` (`status`) → `connector.notify`.

---

## 6. Phased Delivery Waves & Proposed Fabrik Issues

1. **Wave 1 — Core Schema, Interpolation, Conditions, Streaming Logs & Migration (`cli` + `gui` bindings):**
   - Extend `PresetDefinition` & `PresetNode` (`enabled`, `env`, `concurrency`, `timeout_sec`, `if`, `working_directory`, `continue_on_error`) + validation rules (`validateTriggerConfig`, `concurrency.mode`, cron validation).
   - Fix recursive `flatVars` + `${{ ... }}` interpolation in `connectors/exec.go` and `scheduler/workflow.go`.
   - Implement `if` evaluator, node/workflow timeouts, `continue_on_error`, multi-trigger cascade semantics, and `OnChunk` streaming shell logs (`canvas-workflow-step-log`).
   - Add `024_workflow_triggers.sql` + `canvasstore` helpers + `canvasapi` concurrency enforcement & YAML RPCs.
2. **Wave 2 — `cli/internal/flowtrigger` Runtime, Daemon & CLI (`cli` + `gui/app.go`):**
   - Implement `flowtrigger.Manager`, cron parser/scheduler, stat-snapshot file watcher, loopback webhook/internal HTTP server, git hook marker-block installer/runner, and Fabrik event bus.
   - Wire `flowtrigger.Manager` into `gui/app.go` and `gui/rpc_workflows.go` + emit Wails trigger events.
   - Add CLI subcommands: `fabrik flow daemon`, `fabrik flow hooks install|uninstall|status`, `fabrik flow trigger git-hook|webhook|event`, `fabrik flow enable|disable`, and `--input` on `fabrik flow run`.
3. **Wave 3 — Visual Flow Studio Builder (`gui/frontend/src/features/flows/`):**
   - Regenerate Wails TS bindings (`wails3 generate bindings`) and extend `types/flow.ts` + `flow-store.ts`.
   - Upgrade palette (`Triggers (on:)` group), trigger card styling/badges, and `FlowTriggerConfigFields` for all 6 trigger kinds + step `Execution & Conditions` + workflow overview `enabled`/`env`/`concurrency`/`timeout_sec`.
   - Build `FlowDispatchDialog` (typed manual inputs) and `FlowYamlEditor` (`Canvas | YAML | Runs` tabs).
4. **Wave 4 — Actions-Style Runs, Trigger Runtime Popover, Presets & E2E Verification:**
   - Build `FlowRunsView` (run list + step timeline + live streaming log viewer + re-run/CTA controls).
   - Build `FlowTriggerStatusPopover` (armed triggers, webhook URL, cron next-run preview, git hook install CTA, trigger audit history).
   - Upgrade `pre-push-hygiene` and add `watch-test-loop` + `nightly-repo-health` presets; run full Go + Frontend + manual E2E verification.

---

## 7. Verification & Backpressure Gates

### Automated Gates (required before closing issues)
```bash
cd cli && go test -race ./...
cd cli && go vet ./...
cd cli && go build ./cmd/fabrik
cd gui && wails3 generate bindings
cd gui && go vet ./...
cd gui && go test -count=1 -skip "TestParityGraph(Status|V3)ParsesRealRepo" . ./internal/...
cd gui && go build . ./internal/...
cd gui/frontend && bun run guard
cd gui/frontend && bun run check
cd gui/frontend && bun test
cd gui/frontend && bun run build
```

### Targeted Unit & Integration Tests
- **Go (`cli/internal/flowtrigger` & `scheduler`):**
  - Cron parser (5-field, step, ranges, `@daily`, `@every`, timezone, `PreviewCron`).
  - `if` expression evaluator (`always()`, `failure()`, `success()`, `==`, `!=`, `contains`, boolean combinators).
  - Recursive `flatVars` + `${{ ... }}` and `{{ ... }}` interpolation.
  - Concurrency modes (`cancel`, `queue`, `skip`) and anti-loop `FABRIK_FLOW_DEPTH` guard.
  - Git hook marker-block install/uninstall preserving existing non-Fabrik hooks, branch/path filtering, and blocking exit-code propagation.
  - File watcher debounce & ignore globs using temp dir writes.
  - Loopback webhook HMAC verification (`401` on bad signature, `202` on valid payload).
- **Frontend (`gui/frontend`):**
  - Store & validator tests for new trigger configs, `ToYAML`/`ParseYAML` round-trip, `FlowTriggerConfigFields` editors, `FlowDispatchDialog` required-input validation, and `FlowRunsView` streaming log append.

### Manual End-to-End Smoke Scenarios
1. **Git hook (`blocking: true`):** Arm a `pre-commit` flow, click `Install Hooks` in Flow Studio, commit a file failing the gate → commit is blocked and the failed run + logs appear in Flow Studio.
2. **File watch:** Arm `watch-test-loop`, edit and save a `.go` or `.ts` file → single debounced run fires after ~1.5s.
3. **Schedule:** Configure `*/1 * * * *` or `@every 1m`, verify live next-3-runs preview, wait 1 tick → run triggers automatically.
4. **Webhook:** Copy loopback `curl` command from the Webhook trigger card, run it → `202 Accepted` returns `run_id` and `trigger.payload.*` interpolates in downstream steps.
5. **Manual dispatch & Live YAML:** Add typed inputs visually, switch to YAML tab to confirm bidirectional sync, click `Run`, fill the dispatch modal, and watch live streaming logs in the **Runs** tab.
