# Spec: Chat-First Build Workflow (Chat = Cockpit, Canvas = Map, Tracker = Engine Room)

Status: PARTIALLY IMPLEMENTED (2026-11-29). Plan: `chat-first-build-workflow-plan.md`.
- Done: G1 auto board, G2 one-click Accept plan (frontend batch apply, without a draft-node mirror on the Canvas), G4 typed action chips, G7 Builds tab and build results in the agent context, G8 Plan and Builds tabs, G9 stage bar, G11/G12 Open chat from Tracker (via `meta_json.origin_session_id`), G13 Build it, G14 slash commands, and an agent template update.
- Hardened (2026-11-29): auto-link threads to agent-created plans, Claude no plan-mode for chat agents, `canvas_state` size budget + `focus_ids`, no duplicated Claude replies, scoped context re-sent on resumed turns, verify jobs can run Bash, plan-only subtree for build/stage/archive (no `relates`, legacy task→feature `implements` tolerated), G5 mitigated (agents' `canvas_queue process` is refused).
- Deferred: G5 full fix (wake the host scheduler on MCP enqueue), G6 (`canvas_changes` feed), G10 server-side stage guard (prompt-only for now), draft nodes on the Canvas before Accept, Ship → memory outcome, Chats as the landing screen.
Related: `canvas-overview-chat-loop.md`, `canvas-build-task-connection-and-autoscroll.md`,
`tracker-hardening-and-parallel-flow.md`, `feature-build-gantt.md`, `post-build-node-and-tree-handling.md`,
`context-specific-right-workbench.md`.

## Next action

1. Ship **Phase 0** (no schema changes): auto-board on first chat, navigation action chips, and `Plan` + `Builds` tabs in the chat context sidebar.

---

## 1. Problem

Today the whole "idea → working code" loop is split across three screens, and the hand-offs are manual:

1. You **think in Chats**: the agent answers in prose, sometimes with patch proposals you apply one by one.
2. You **switch to Canvas** to turn the idea into a feature and tasks (`TaskSplitPanel`), materialize issues, and enqueue builds.
3. You **switch to Tracker** to watch the builds, then go back to Canvas or Chat when something fails.

The plan already exists in the chat, but you have to rebuild it in the Canvas before you can build it. That feels backwards.

**Target model:** you can do everything in **one chat thread**, from the first message to a shipped feature. Canvas and Tracker show and control **the same state** from another angle. Neither one is a required step.

| Surface | Role | Answers |
|---|---|---|
| **Chat** | Cockpit: intent, decisions, approvals, all actions | "What do we build, and what next?" |
| **Canvas** | Map: structure, dependencies, spatial edits | "What is the shape of the plan?" |
| **Tracker** | Engine room: queue, runs, logs, retries | "What is running, and what broke?" |

Rule: **any action you can take in Canvas or Tracker, you can also take from chat**, either as a typed action chip or as an agent tool call. The result shows up live in all three surfaces.

---

## 2. Target workflow (one thread, end to end)

A **Build Thread** is a chat session anchored to one **feature root** thought. The anchor is created lazily on the first planning turn.

```
 Chat stage bar:  Shape ── Plan ── Approve ── Build ── Verify ── Ship
                    │        │        │         │         │        │
 Canvas mirror:   idea   feature+  drafts→   build     verify   archived
                  node   task drafts tasks   nodes     node     tree
 Tracker mirror:   –        –      issues    queued/   verify    done
                                   created   running   job
```

1. **Shape**: the user types an idea in a fresh chat, with no board or Canvas visit needed. The agent asks clarifying questions as interactive question cards (`question-wizard-machine.ts`). If it finds a one-way (Type-1) decision, it opens a decision gate card (`canvas_decide`).
2. **Plan**: the agent keeps **one living Plan card** in the thread: the feature, its tasks, dependencies and acceptance criteria. Each turn revises the card instead of appending new prose. Canvas shows the plan live as **draft nodes** (dashed). Edits made in Canvas (drag, split, link) flow back into the card.
3. **Approve**: one button, **Accept plan**, commits every draft at once (one batch, not one Apply per patch) and materializes the issues (`MaterializeThought`).
4. **Build**: one button, **Build it**, runs `PlanAndEnqueueSubtreeBuild` and then starts the board with `SchedulerStartBoard`. A **Build status card** in the thread shows the jobs, phase, tokens and failures live.
5. **Verify**: when the builds finish, the card offers **Verify**, **Review diff** and **Retry failed**. Failure context (logs and diff) is attached to the next turn automatically.
6. **Ship**: **Ship & archive** closes the issues, archives the tree (`ArchiveThoughtSubtree`), and writes the outcome to memory.

Canvas and Tracker are always one click away through chips such as **Show on Canvas** (focused on the root) and **Open in Tracker** (filtered to this run), but you never need them to make progress.

---

## 3. Gaps (current state, with evidence)

### G1: You can't start a chat without a board
`use-chats-threads.ts:165` shows `"No canvas board yet — open Graph once to create one"`. The first chat is blocked on a Canvas visit.
**Fix:** create the project and board automatically on the first send. Link the repo when the workspace has one; otherwise create a virtual project (the G03 guard already exists).

### G2: Planning produces prose, not structure
Patch events are preview-only and applied **one event at a time** (`cli/canvasapi/patch.go`: "Streamed PatchEvents are preview-only until the user presses Apply"). A 10-task plan means 10+ Apply clicks, or rebuilding the plan in Canvas by hand.
**Fix:** add a **Plan draft** that collects patch events into one changeset per thread (`draft_changeset_id`). It renders as one Plan card, mirrors to Canvas as draft nodes, and is accepted with one batch apply in one transaction.

### G3: Two planning paths that don't know about each other
`TaskSplitPanel` (Canvas inspector → `CanvasThinkSuggestSplit` → `CanvasThinkSplit`) and agent `canvas_patch`/`canvas_think` in chat both produce tasks. Neither feeds the other.
**Fix:** route both through the same Plan draft. "Split into tasks" in Canvas just asks the thread's agent to revise the draft.

### G4: Action chips can only send prompts
`SuggestedAction{Label, Prompt, Kind}` (`canvasacp/provider.go:184`) and `suggested-action-chips.tsx` only handle `slash` and `confirm`, so every chip costs an LLM round trip. Even "open the Canvas" has to go through the model.
**Fix:** add `kind: "action"` with a typed `action` field that the GUI runs directly with no LLM call:
`open_canvas{node_id}`, `open_tracker{run_id}`, `open_gantt{root_id}`, `accept_plan`, `build_subtree{root_id}`, `verify{root_id}`, `retry_run{run_id}`, `archive_tree{root_id}`, `review_diff{job_id}`.

### G5: Builds started from chat can run in the wrong process
MCP `canvas_queue action=process` (`mcpserver/canvas_think.go:232`) calls `ProcessBoard` **inside the agent's `fabrik mcp` subprocess**. Those runs bypass the GUI's scheduler and its `canvas-queue-updated` / `canvas-queue-stream` events. The Tracker then shows them stale or not at all, and they can race with the GUI's own `ProcessBoard`.
**Fix:** the GUI host owns execution. When a GUI host is alive (a lockfile or local IPC under `~/.fabrik`), MCP `process` only **wakes** the host scheduler. It executes in-process only for headless CLI use.

### G6: Changes made in another process are detected by guesswork
Changes the agent's MCP subprocess makes to `canvas.db` reach the GUI only through `BoardDirty`, which comes from sniffing tool names (`stream_decoder.go:124`: string markers such as `"canvas_patch"`, `"mcp__fabrik__canvas_patch"`). Tracker and Canvas only refresh on events from inside the GUI process.
**Fix:** add a real change feed: a `canvas_changes(seq, board_id, entity, entity_id, op, at)` table written in the same transaction as each mutation. The GUI tails it (or polls `PRAGMA data_version` and then reads it) and emits one `canvas-changed` event that Chat, Canvas and Tracker all subscribe to.

### G7: Chat goes silent once a build starts
After an enqueue, the only live view is the Tracker. The chat has no build card, and the agent doesn't learn the outcome unless the user pastes it in.
**Fix:**
- An inline **Build status card** in the thread, subscribed to queue events, with per-job rows: status, phase, tokens, duration, and Retry/Debug.
- Build outcomes (pass/fail, short log tail, changed files) injected into the **next turn's scoped context**, next to the existing `writeScopedOutcomes` in `canvasapi/acp_context.go`.

### G8: Two chat UIs for the same session
The Canvas side panel (`canvas-side-panel.tsx` + `canvas-chat-tabs.ts`) and the Chats screen (`chats-view.tsx`) both host ACP sessions, each with its own chrome.
**Fix:** one `ChatThread` component used in both places. The Chats screen gets companion tabs in its context sidebar, which today has only `context | outline | files | diff` (`chat-context-sidebar.tsx:49`):
- **Plan**: a mini Canvas of the thread's root subtree (read and quick-edit; click → full Canvas focused on that node).
- **Builds**: a mini Tracker filtered to this thread's runs (reuse `BuildQueuePreview` and `queue-progress-header`).

### G9: No visible stage, so you don't know what's next
Nothing tells the user "you are in Plan; next is Approve".
**Fix:** a stage bar in `chat-center-header.tsx`, computed by a pure function `deriveBuildStage(rootSubtree, issues, queueJobs)` with unit tests. It shows the next action as the primary button, in line with the ADHD-friendly "next action first" rule.

### G10: No "plan-only until approved" guard
The access modes `full | auto | ask | read-only` apply to the whole session. While planning, the agent can already edit code or enqueue builds.
**Fix:** permissions based on the stage. In Shape and Plan the agent can write Canvas drafts only. Code writes and enqueueing open up after Approve, unless the user turns on **auto-approve** for the project.

### G11: Links between thread, nodes, issues and jobs go one way
Sessions know their scoped thoughts, and jobs know their `ThoughtID`/`IssueID`, but a Tracker job, Gantt bar or issue can't lead back to the chat that started it.
**Fix:** persist `origin_session_id` on the root thought and on queue jobs. Add **Open chat** to the Tracker job row, the Gantt inspector, the Canvas card and the issue detail.

### G12: Fixing a failure starts a new conversation
`Debug in Chat` (post-build bar) opens a node-scoped chat instead of returning to the thread that planned the work.
**Fix:** route `Debug` to `origin_session_id` with the failure context attached (see G7). Fall back to a new thread only when there is no origin.

### G13: Too many manual steps between "plan" and "running"
Today: split → apply → materialize → enqueue → start board. That is four or five separate actions on two screens.
**Fix:** **Build it** = `accept_plan` (if pending) → `MaterializeThought(subtree)` → `PlanAndEnqueueSubtreeBuild` → `SchedulerStartBoard`, all idempotent and safe to retry. Verify whether `PlanAndEnqueueSubtreeBuild` already materializes missing issues before adding a step.

### G14: No composer commands for the flow
**Fix:** slash commands that map 1:1 to the G4 actions: `/plan`, `/accept`, `/build`, `/status`, `/verify`, `/ship`, `/canvas`, `/tracker`. Mirror them in the command palette.

---

## 4. Phases

### Phase 0: Quick wins (frontend plus small RPCs, no migrations)
1. **G1** Auto-create the project and board on the first send in `use-chats-threads.ts`.
2. **G4 (navigation subset)** Typed chips `open_canvas`, `open_tracker`, `open_gantt` → `openEntity` / route search.
3. **G8 (tabs only)** `Plan` and `Builds` tabs in the chat context sidebar, reusing `graph-tree-ops.ts`, `graph-build-links.ts` and `BuildQueuePreview`.
4. **G14 (navigation subset)** `/canvas`, `/tracker`, `/status`.

### Phase 1: Living plan
1. **G2/G3** Plan draft changeset (`canvas` migration: `canvas_draft_changesets`, plus `draft_changeset_id` on thoughts and edges), Plan card, draft rendering on Canvas, `AcceptPlan` batch apply.
2. **G9** `deriveBuildStage` and the stage bar.
3. **G10** Stage-based permission guard (prompt policy plus a server-side check in `ApplyPatchEvent` and `canvas_queue enqueue`).

### Phase 2: Build from chat
1. **G13** `BuildIt` RPC and the `build_subtree` action.
2. **G7** Build status card in the thread.
3. **G5** Execution owned by the GUI host, with MCP `process` → wake.
4. **G6** `canvas_changes` feed and a single `canvas-changed` event (then remove the tool-name sniffing).

### Phase 3: Closed loop
1. **G7** Build outcomes in the next turn's context.
2. **G11/G12** `origin_session_id`, **Open chat** everywhere, Debug returns to the origin thread.
3. `verify`, `retry_run`, `review_diff`, `archive_tree` chips and slash commands.

### Phase 4: One chat surface
1. **G8** Single `ChatThread` component in both the Canvas side panel and the Chats screen. Remove the duplicate chrome.
2. Consider making **Chats** the default landing screen (today `DEFAULT_SCREEN = 'graph'`).

---

## 5. Open questions

1. **One thread = one feature root?** Recommended: yes by default. A thread can "fork a feature" into a child thread for side work.
2. **Auto-approve builds?** Recommended: off by default, toggled per project, and never for Type-1 decisions.
3. **Default landing screen:** Chats or Canvas? Recommended: Chats once Phase 1 has landed.
4. **Draft nodes vs separate branch:** Should drafts be `canvas_branches` (which already exist) instead of a new changeset table? Check before Phase 1; reuse branches if accepting a plan can map to merging a branch.

## 6. Verification (per phase)

- `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`
- `cd gui && wails3 generate bindings -clean=true -ts -i && go test ./... && go vet ./...`
- `cd gui/frontend && bun run fmt && bun run check && bun run guard && bun test && bun run build`
- Manual end-to-end test on a fresh workspace: type an idea in a new chat → answer questions → Accept plan → Build it → watch the Build card → Verify → Ship, **without opening Canvas or Tracker**. Then repeat while editing the plan in Canvas mid-way and confirm the Plan card follows.

---

**Done:** the gap analysis and phased plan are written.
**Next:** review the open questions (§5), then split Phase 0 into issues.
