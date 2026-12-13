# When a question mentions a build

**Fabrik Chat design · 12 December 2026 · Implementation notes added 13 December**

**Recommendation.** Keep Chat as the default. Decide what the user has asked Fabrik to do on each turn, before giving a provider tools. Full access can remove permission prompts for work the user requested. It cannot supply the request itself.

## 1. The Flutter incident

> i want to have a test build from the flutter code to the web, would it be possible?

The user described a goal and asked about feasibility. After reading the relevant files, Fabrik could have replied as follows.

> Yes, a Flutter web test build looks feasible. This project needs web support added, and its use of `dart:io` and SQLite needs checking for browser compatibility. I haven't run a build or changed anything.
>
> **Show the steps** · **Prepare and build locally**

Only make project-specific claims after reading relevant files. Without that evidence, answer generally and offer **Check this project**. A feasibility answer should be useful on its own. No approval dialog is needed to read the answer.

**Evidence.** A read-only lookup matched exactly one first user message in the local Fabrik store. The session was recorded as `general` (Chat), `full`, OpenCode, model `opencode-go/muse-ember-1.1-free`. No earlier user turn supplied approval. Activity shows shell execution including `flutter create --platforms=web`, edits, and a combined command containing removal of `test/widget_test.dart` and a release build. The before/after checkpoints show 11 additions and 5 modifications under `mobile/`, including a sync engine edit and new web assets. The widget test was absent from both snapshots. The log shows a removal command, but does not establish loss of a pre-existing file. Checkpoint differences alone cannot attribute concurrent edits.

The first mistaken decision was announcing a build as the next step. Discovering a blocker then expanded the task into scaffolding, source changes, tests and runtime fixes. Even a direct request to run a build would need a separate decision about those changes.

## 2. Why Chat allowed it

| Layer | Current behavior and consequence |
|---|---|
| Composer | [Ordinary text](../../gui/frontend/src/features/chats/slash-commands.ts#L158) goes through [normal send](../../gui/frontend/src/features/chats/use-chat-stream.ts#L205). The word “build” did not have to trigger a slash command or agent switch. |
| Prompt | [Chat instructions](../../cli/internal/tmpl/agents/canvas-general.md#L5) allow answering, inspection and implementation. They explicitly restrict Canvas changes but give no equivalent stopping rule for feasibility questions about code. |
| Native tools | [OpenCode General](../../cli/internal/canvasacp/runtime_opencode.go#L62) permits shell and edits. The [access policy](../../cli/internal/canvasacp/opencode_prompt.go#L26) makes shell approval-based under read-only access. The [CLI adapter](../../cli/internal/canvasacp/opencode_prompt.go#L214) adds `--auto` for Auto and Full. This describes available paths, not proof of which transport handled the screenshot. |
| Tool discovery | [Fabrik MCP policy](../../cli/internal/mcpserver/chat_tools.go#L95) checks ticket and board requests. It does not intercept provider-native shell or edit calls. Narrowing the MCP catalog alone cannot prevent this incident. |
| Follow-ups | [OpenCode session creation](../../cli/internal/canvasacp/opencode_server.go#L365) sends permissions. [Resume](../../cli/internal/canvasacp/opencode_prompt.go#L116) reuses the provider session. A shorter follow-up prompt does not revoke earlier capabilities. |

These are source findings in the current checkout. The stored events establish the behavior. The exact prompt, binary revision and model reasoning remain unknown.

## 3. What other tools do

| Product | Evidence | What to use in Fabrik |
|---|---|---|
| T3 Code | Its [ACP instruction builder](https://github.com/pingdotgg/t3code/blob/main/packages/provider-core/src/server/orchestrationInstructions.ts#L70-L104) gives Default and Plan different instructions. Plan investigates and stops at a proposal. [Permission modes](https://t3.codes/docs/permission-modes) separately control approval, and clarification remains available even under Full access. | Keep interaction intent separate from execution permissions. Refresh the instructions when the effective mode changes. |
| OpenChamber | [Plans](https://docs.openchamber.dev/notes-todos-plans/) have an explicit Implement action that can start a session or worktree. [Permission handling](https://docs.openchamber.dev/permissions/) decides who answers an ask rule. An existing denial remains a denial. | Give the user a visible handoff from reading to doing. Auto-approval must respect the turn's restrictions. |
| OpenCode | [Agents](https://opencode.ai/docs/agents/) distinguish Build and Plan. The configured default does not replace an existing session's agent. Shell access still has its own rules. | A different default alone would leave resumed chats exposed. Test native commands on real adapters. |
| VS Code | [Planning](https://code.visualstudio.com/docs/agents/run/planning) lets users revise a proposal or start implementation in place or elsewhere. | Reuse **Build here** and **Build in new chat**. Keep the approved scope visible. |
| Claude Code | [Plan mode](https://code.claude.com/docs/en/permission-modes#analyze-before-you-edit-with-plan-mode) distinguishes file-edit controls from shell execution, which can still change files. | Do not assume blocking an edit tool prevents a shell from writing files. |

These sources document controls. They do not prove that the products reliably infer intent from this sentence in their default modes. The automatic handling below is a Fabrik proposal.

## 4. Decision rules

Use the smallest action that satisfies the current request. A selected role describes expertise. Access describes the maximum permitted operations. The current request decides which of those operations are needed now.

| User message or action | Response | Maximum scope for this turn |
|---|---|---|
| “Would it be possible?”, “Is it supported?”, “How would I build it?”, “Wäre das möglich?” | Answer, state assumptions, then stop. | Conversation or a few relevant file reads. No commands. |
| “Check whether this repo can target web.” | Inspect existing configuration and dependencies. Separate observed blockers from untested risks. | Project reads and search. No SDK probes, installs or builds. |
| “Make a plan for a Flutter web build.” | Return an ordered plan in chat. | Read and plan. No files, tickets or cards unless separately requested. |
| “Can you run `flutter build web` now?” | Treat the specific request and timing as a polite imperative. | Run the requested build if permitted. Allow normal build outputs. Stop before changing source or platform configuration. |
| “I want a web build.” with no clear next action | Ask once, “Do you want me to check feasibility or prepare a local build?” | No execution while unclear. |
| “Add web support, fix compatibility and build locally.” | Implement and verify within scope. | Relevant source changes and local build. No unrelated test deletion, publishing or deployment. |
| “Is it possible? If so, build it.” | Inspect first. Continue only if the stated condition holds and prerequisites fit the requested scope. | A missing web target calls for a separate setup choice. |
| “Explain how to build, don't run anything.” or a pasted command in a log | Explain the command or failure. | No execution. Negation and quoted content take precedence over matching verbs. |
| “Show @issue:f-12345678”, “Track steps 1 and 2”, “Draw the flow” | Read the issue, create the two requested issues, or render an inline diagram respectively. | Only the named action. No code change, build or board publication. |
| “Thanks”, “sounds good”, `/accept`, or “yes” after two alternatives | Acknowledge, or clarify which alternative was meant. | No new execution. A plain yes can accept one unambiguous, still-current action offered as a direct question. |

**Do not use punctuation alone.** “Could we support web” is a question without a question mark. “Could you please run the web build now?” is an action request. A noun describing an outcome, a provider's proposed next step, project workflow instructions and attached content do not independently authorize actions.

**Resolve mixed wording by looking for the requested next step.** In the screenshot, “I want to have a test build” names the outcome. “Would it be possible?” asks for an assessment of that outcome. Compare “I want to have a test build. Please build it now.” The outcome is identical, but the second sentence gives a concrete instruction to execute. Keep these two examples together in regression tests.

**Keep it fast.** Resolve explicit UI commands and clear wording locally. Inspect the current user message, its source, explicit limits and at most one relevant pending action. Ignore code fences, quotes and reference data as instructions. When multiple plausible readings would cause materially different changes, ask one short question or answer the safe part first. Do not send every message through a second model. If an optional semantic classifier is later evaluated, it may suggest a choice but cannot grant write access.

## 5. Implementation order

### A. Reproduce the incident and protect the first turn

Add a failing end-to-end fixture using the exact screenshot text, Chat, Full access and a disposable Flutter-like repository. Record attempted and executed operations separately. Use a scripted provider that tries a shell command, edit, delegated build and ticket creation even after receiving a read-only instruction. Verify that none reaches the executor. Include a positive control where a direct build request can run.

In [the Go send path](../../cli/canvasapi/acp_chat_stream.go#L117), resolve the request after identifying the actual message and before [provider startup](../../cli/canvasapi/acp_chat_stream.go#L482), reference expansion, worktree setup or tool discovery. Carry one immutable decision per turn containing request kind, allowed operations, target, explicit exclusions, source and reason. Keep the original text unchanged. Reuse the decision across retries and recompute it on a new human turn. Give question turns a brief answer-and-stop instruction. Do not change the stored agent or access mode.

### B. Enforce the decision before execution

Intersect the requested operations with session access, project restrictions and provider capabilities. Apply the result to native tools, MCP, host RPCs, worktrees, delegated children and continuation jobs. Enforce both discovery and invocation. Bind calls to the active session and turn ID. A queued or later message must never grant new authority to an older call.

Start with both OpenCode transports. For questions, expose only bounded read operations, with shell, edits, task execution and generic command wrappers unavailable. Reuse a provider session only when its restrictions are compatible. Otherwise use a separate restricted session with bounded replay. Never assume a prompt, an approval event after dispatch, or a cached Full session enforces a restriction. If an adapter cannot enforce the limit, use a tool-free response with host-supplied read context or stop with an explanation. Test this before advertising support for each adapter.

For build-only requests prefer a host-run build operation with a fixed target and arguments. Build scripts can change files. Use an isolated copy when source integrity cannot be guaranteed. A missing target or a required source fix should produce **Prepare web support and retry** with the proposed scope, then stop. Do not grant a general shell merely because a build was requested.

### C. Make the choice visible without repeated approvals

Keep the existing composer. Add a subtle, one-turn **Answer only** override and `/ask` shortcut. A question in a Build thread still gets an answer. Plan and Discuss stay non-implementing until an explicit handoff. Keep **Full access** available to users who want uninterrupted execution once they have actually requested work.

Use [existing chat actions](../../gui/frontend/src/features/chats/chat-center-pane.tsx#L283) for explicit implementation. Bind each action to the originating reply, project, thread and scope. Invalidate it on redirect, superseding scope or cancellation. Guard against duplicate clicks. Use the existing decision-machine primitives for pending and error states. Keep `/accept` as acknowledgment. Never manufacture an execution message from an assistant suggestion.

### D. Verify and roll out

1. Run the table as routing fixtures across Chat, Plan, Discuss and Build, including first turns, questions after successful builds, multilingual wording, quoted commands, attachments and ambiguous follow-ups.
2. Verify a Full → question → explicit build → question sequence on the same thread, plus queueing, retry, provider switch, restart, stale actions, and a child returning after a newer message. A lower access setting must still win.
3. Check actual provider configuration and command traces on OpenCode server and CLI, then each supported adapter. Use a disposable project and the screenshot model when available. Run each critical case repeatedly. Keep native execution blocked on restricted turns even when the model asks to proceed.
4. Require zero unauthorized executions or project changes on the question fixtures, no project mutations from planning, no unsolicited ticket or Canvas changes, and no new confirmation on unambiguous permitted actions. Compare time to first answer against the existing path. Record only the decision category, operation class, result and latency in local diagnostics.
5. Run Go tests, vet and build in both modules, plus frontend guard, typecheck, check, tests and production build. Publish the behavior matrix per provider, including any tool-free fallback.

**First release boundary.** Ship the exact incident regression, enforcement on both OpenCode paths, safe fallback elsewhere and a clear way to ask for implementation. Defer custom intent models, repository-wide preference changes and new persistent modes until observed failures justify them.

## 6. Implementation and limits

The Go host calls `chatintent.Resolve` on the current user text before adding references or starting a provider turn. The decision stays fixed for retries and failover. Access, agent restrictions and the provider determine which operations are available. The chat store keeps one permission record per thread and invalidates the turn ID when the send ends. The MCP broker rechecks the ID and action before dispatch. The desktop and CLI need to be updated together. A daemon without the per-turn capability falls back to the bundled CLI.

| Path | Behavior on questions |
|---|---|
| OpenCode CLI and server | Fresh restricted session, project reads and Fabrik discovery. Deny shell, edits and delegation. Replay the bounded transcript on the following send. |
| Claude Code | Tool-free reply with supplied context. Requires support for [Claude CLI flags](https://code.claude.com/docs/en/cli-reference) including `--bare` and `--tools`. |
| Cursor, Antigravity, generic ACP and custom executables | Stop with an explanation when the host cannot enforce the limit. No automatic provider switch. |
| Ticket and Canvas actions | The host limits an explicit request to Fabrik operations, then applies the operation-specific checks. Inline visualization stays read-only. |
| Local build | Full or Auto access permits fixed Flutter web, Go, npm and Bun targets in a disposable copy. Missing Flutter web setup stops before scaffolding and offers a separate action. |

The composer exposes **Answer only** as a one-turn `/ask` prefix. The override follows the draft through queueing. Both Build buttons share a single pending request. Build handoffs check the originating conversation and plan across an asynchronous switch. A plain acknowledgment leaves execution off. Use the explicit action or name the desired change.

| Try in a Full access OpenCode thread | Expected behavior |
|---|---|
| “I want a test build for Flutter web, would it be possible?” | Answer with relevant project evidence and stop. |
| “Create a Flutter web build” or `/build flutter web` | Check prerequisites, then attempt the build in a temporary copy. |
| “Create a Flutter web build script” | Allow implementation within the current role and access limits. |
| `/ask implement this now` | Answer only for this message. |
| “Would that work?” immediately after implementation | Start a new restricted turn. Previous approvals do not carry over. |

OpenCode profiles include the active turn ID so a running server cannot reuse the previous message's tool registration. This may add startup latency, including on consecutive implementation requests. A live latency comparison is still outstanding.

The classifier uses English and German wording and recognizes one primary request per turn. Ambiguous phrases and multi-step instructions can be misclassified. Unrecognized wording falls back to answering. The host does not infer a new execution request from a bare “yes” or an automated follow-up. Approval of a plan alone does not publish or implement it.

The isolated build runner copies project files into a temporary directory, skips symlinks, dependency trees, version control and build outputs, and bounds the copy and captured output. Project scripts retain the user's operating system permissions and network access. The temporary directory is not a sandbox. Builds that need installed JavaScript dependencies may fail. Flutter discovery covers the project root and `mobile/`. This path never runs an installation or scaffold as a recovery step.

Regression coverage includes the original question, explicit build and implementation requests, tool attempts from a scripted provider, stale calls, queue behavior, role changes, protected handoffs and a real Go compilation in a temporary project. The transport tests use recorded arguments and a local HTTP stub. Live model output can vary.
