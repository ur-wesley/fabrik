# Why Fabrik chat keeps steering toward Canvas

**Product and engineering review · 12 December 2026 · revision `4a38c332`**

## Implementation update

The findings and measurements below describe the starting revision. The working tree now opens new threads in **Chat**, preserves explicit mode and access choices, and keeps planning, implementation and publishing separate.

| What you want | How to do it |
|---|---|
| Discuss, plan or build | Ask directly or use `/discuss`, `/plan` or `/build`. Use **Build here** to continue in the same conversation or **Build in new chat** to pass the plan and links to a separate thread. |
| Approve a plan | `/accept` requests an acknowledgment. Building and publishing each need a separate action. |
| Open or publish to Canvas | `/canvas` opens it. `/canvas publish` or **Sync to Canvas** publishes the proposed changes or Markdown plan. `/link-files` explicitly links mentioned files to a card. |
| Draw a diagram | Use `/visualize` or `@visualize` with a subject. The request keeps the active mode and attachments. |
| Explore a tangent | `/tangent` forks the history and leaves the topic in the new draft. |
| Work with tickets | **Discuss in chat** reopens the existing linked conversation. **Fabrik issues** in the sidebar can link or unlink a ticket, add a progress note, and create an issue from the latest reply. Use `@issue:<id>` for one turn. |
| Reference project data | Use `@diff`, `@symbol:<name>` or `@memory:<observation-id>`. The original message stays in history. **Context used** reports the added references. |

**Tool discovery.** A local MCP handshake with the rebuilt CLI returned two chat operations, `fabrik_search` and `fabrik_call`, in 1,024 bytes. The full catalog on the same binary returned 86 tools in 130,706 bytes. These figures measure the serialized tool list only. An older daemon reporting the same release and database schema returned an empty chat catalog. New daemons advertise support for chat tools, and clients fall back to local stdio when that capability is missing.

**Parallel edits.** Separate contributors handled provider prompts, SolidJS controls, issue sessions, desktop RPC tests, and MCP discovery. Integration work covered thread switching, duplicate projects, explicit publishing, the Build template, visualization and daemon compatibility. No overlapping edits required conflict resolution. A temporary OpenCode default changed the mode of running contributors during an earlier handoff. This affected execution and required resuming work.

**Validation.** All 3,149 frontend tests passed, along with type checking, guard, lint, formatting and the production build. The full desktop Go suite passed. Both Go modules passed vet and build. The final uncached CLI run reported five local HTTP failures across four packages. All four passed in a separate uncached run. Fabrik issue `f-57b908ef` tracks these intermittent failures. All four generated OpenCode configurations match, including the repository's original Plan default. The separate Windows app and matching CLI are in `gui/bin/chat-first/`.

**Verification boundary.** Scripted providers check the exact turn payload, and isolated stores exercise real ticket creation, retry and reopening. These tests do not measure a live model's choice of tools or the appearance of rendered visuals in a running desktop session. The board and ticket checks recognize specific English requests, so unusual phrasing may need an explicit command or sidebar action. Ticket auto-tracking defaults to off and is a per-thread setting. Other write tools still depend on access mode and their individual permissions.

## Original assessment

**Start by separating a thread’s storage location from the user’s request.** Keep the board ID internally. Give new chats a neutral default, let a plan live in the conversation, and require a distinct request to publish cards. In the same release, make a Fabrik ticket a direct source of chat context.

The strongest explanation for the reported behavior is in the instructions. Discuss explicitly requires board lookup on every turn. Plan asks for cards. Even an unscoped first message starts with a board ID in the shared prompt builder. A separate set of UI actions can change the board without the model choosing any tool. Both paths need attention.

I traced the desktop composer through the Go streaming service, provider prompt builders and MCP registration. I also ran isolated prompt, tool-list and scripted-provider probes. These establish what Fabrik sends and what the app itself does. They cannot establish how often a live model suggests or calls Canvas tools in a particular installation.

## 1. What a good session should feel like

Imagine starting with “Why does login fail after refresh?” The agent inspects the relevant code and answers in the thread. “Make a plan” produces an editable reply. “Track the first two steps” creates two linked Fabrik issues. “Draw the flow” adds a diagram to the reply. “Fix the first one” continues with the same repository and linked issue. Only “Put this plan on Canvas” needs a board operation.

The useful T3 Code patterns here are [project and scratch threads with independent permissions](https://t3.codes/docs), [explicit context in the composer](https://t3.codes/docs/composer) and [inline visual replies](https://t3.codes/docs/html-renders). The routing recommendations below are specific to Fabrik.

## 2. Why the current experience drifts

### High priority · Ordinary chat has no neutral mode

- The picker offers Discuss, Plan and Build. The backend defaults to `general`, while the UI converts `general` to `build` and sends that choice when starting a session. An existing `general` session can also display as Build. The Build template assumes approved work, a ready issue or a small explicit task, and can redirect other requests to planning. The first unscoped project suggestion is “Explain the current board and suggest next steps.”
- Discuss says “Ground every turn in board state.” Its first-turn instructions explicitly request board reads and updates. Plan’s template makes card creation optional for scoped threads, while its first-turn instructions ask for spec, constraint and task cards. These instructions compete even when the user requested a report.
- Read-only access can resolve Build or General to Discuss. The first-turn suffix still uses the original agent. A probe of the Claude prompt for read-only Build produced both a Discuss mode label and an instruction to follow Build. Selecting a permission level can therefore change the task the model thinks it has.

**Change** — Use the existing `general` identity for a rewritten **Chat** default. Answer, inspect or implement according to the request and effective permissions. Keep Plan and Build available as deliberate choices. Make Discuss conversational and Plan return Markdown by default. Resolve one effective role for the UI, provider, template and suffix. Preserve existing explicit choices and keep queue jobs on their specialized prompts.

Evidence in [picker and aliases](../../gui/frontend/src/types/canvas/acp-chat.ts#L142), [default selection](../../gui/frontend/src/features/chats/use-chat-acp-catalog.ts#L91), [session creation](../../cli/canvasapi/acp_chat.go#L450), [starters](../../gui/frontend/src/features/chats/chat-center-helpers.ts#L162), [Discuss](../../cli/internal/tmpl/agents/canvas-discuss.md#L8), [Plan](../../cli/internal/tmpl/agents/canvas-architect.md#L8), [Build](../../cli/internal/tmpl/agents/build.md#L12), [role resolution](../../cli/internal/canvasacp/opencode_prompt.go#L37) and [prompt suffixes](../../cli/internal/canvasacp/agent_prompts.go#L27).

### High priority · A board ID becomes part of the task

New threads resolve a project or Scratch board. An empty scope correctly returns **no card contents**. Yet the shared first-turn builder opens with `Board "…".` and appends agent instructions after the user’s text. A scoped thread can repeatedly receive up to about 4,000 characters of targets, builds, related items, outcomes and even instructions on where to place new cards. A card attached for reference can look like a request to create more cards.

**Change** — Keep storage IDs in the host. Include card content only for a relevant reference, pinned scope or explicit board request. Treat attached cards as read context. Load placement guidance only for a layout or creation request. Keep the existing storage model initially. Replace the board-first starter with “Explain how this project works” and show attached context as removable chips.

Evidence in [thread bootstrap](../../gui/frontend/src/features/chats/chat-board-bootstrap.ts#L32), [scope construction](../../cli/canvasapi/acp_context.go#L126), [layout instructions](../../cli/canvasapi/acp_context.go#L374), [first prompt](../../cli/internal/canvasacp/opencode_prompt.go#L246) and [resumed prompt](../../cli/internal/canvasacp/opencode_prompt.go#L192).

### High priority · Some actions change Canvas independently of the prompt

| User action | Current path | Recommended behavior |
|---|---|---|
| Bare `/build`, Build here or Build in new chat | Calls the same pending-patch acceptance function as Sync to Canvas. A failed or partial apply can still be followed by a build. `/build fix it` takes a different path. | Build from the chat plan. Keep publishing separate. If the user explicitly chooses both, stop on a failed publish and show what succeeded. |
| Mention a file in a card-linked chat | The send handler can update the card’s file references before the provider replies. The file parser also classified `@symbol:Foo.Do` as a path in a probe. | Attach for this turn. Offer **Link to card** separately and use typed mentions. |
| `/tangent` | Creates a Discuss card, optionally links it to a parent, then starts a scoped session with the current agent. | Fork the conversation. Offer to publish the tangent if requested. |
| `/accept` or `/canvas` | The submit parser returns an Architect switch with no message for the former and ordinary send for the latter. The menu promises concrete actions. | Use explicit local handlers with visible results. Make “approve plan”, “show board” and “apply changes” distinct. |

Prompt edits alone cannot fix these paths. Also, the MCP `canvas_patch` handler applies changes directly. A pending-patch review UI covers only one route. Apply the same turn permissions to host operations and tool calls.

Evidence in [build handlers](../../gui/frontend/src/features/chats/chat-center-pane.tsx#L236), [patch application](../../gui/frontend/src/features/chats/use-chat-pane-actions.ts#L154), [file linking](../../gui/frontend/src/features/chats/chat-stream-helpers.ts#L82), [tangents](../../gui/frontend/src/features/chats/use-chat-stream.ts#L367), [command routing](../../gui/frontend/src/features/chats/slash-commands.ts#L160) and [MCP patch handler](../../cli/internal/mcpserver/canvas_patch.go#L151).

## 3. Make ticketing reliable from both directions

### High priority · Issue → chat needs a real session

“Discuss in chat” calls `OpenOrCreateIssueChat`. The RPC constructs `issue-<id>` and emits an update. It never looks up or creates a chat. The scheduler uses that string for jobs, while chat sessions normally get `cas-…` IDs. The chat selector looks for an exact match among loaded sessions. This explains why navigation can fail to land on the requested ticket.

**Change** — Validate the repository and issue, then atomically find or create a real linked thread. Return its board and session IDs and select it after refreshing the list. Reopening the same issue should return the same active conversation, including after restart. Keep links separate across repositories. Show status, acceptance criteria and an **Open issue** action inline. Opening a discussion leaves the ticket unclaimed.

Evidence in [issue action](../../gui/frontend/src/components/issues/use-issue-phase3.ts#L238), [RPC](../../gui/rpc_issues.go#L220), [queue identity](../../cli/internal/scheduler/issue_dispatch.go#L332), [session creation](../../cli/internal/canvasstore/acpsessions.go#L120) and [thread selection](../../gui/frontend/src/features/chats/use-chats-threads.ts#L366).

### High priority · Chat → issue loses the requested context

The composer advertises `@issue:`, `@memory:`, `@symbol:` and `@diff`. The backend has an expansion helper. In an isolated repository, it found a ticket titled “Fix login”. Sending the identical mention through `StreamChat` delivered the literal text to the scripted provider with no ticket title in the message or scope. A model could still look it up independently. The sidebar derives issue links from scoped cards, which reinforces the dependency on Canvas.

There is a second loss. Hydration adds the Home primer, optional inline skill text and output instructions. Immediately before send, the stream replaces that field with board context alone. A Scratch probe confirmed the primer existed during hydration and was absent at provider send. The primer itself currently suggests creating Canvas cards, so revise it before restoring it.

**Change** — Assemble context once, just before sending. Keep the original message and attachments intact. Add bounded, labeled reference blocks for the current turn. Cap the added material separately because the existing helper caps the entire expanded message. Resolve tickets against the linked project, including inside a worktree. Give missing IDs a precise inline warning. Align the `@memory:project` hint with the helper’s observation-ID lookup. Keep explicit ticket links independent of card scope.

Expose **Create issue from reply**, **Link existing issue** and **Add progress note** in chat. Reuse Fabrik’s issue operations, show the resulting ID and status, and prevent duplicate creates on retries. Claim, transition and close only for requested or explicitly configured workflows. Preserve repository tracking rules for implementation work.

Evidence in [mention UI](../../gui/frontend/src/features/chats/chat-mentions.ts#L87), [expansion helper](../../cli/canvasapi/acp_context_mentions.go#L47), [sidebar](../../gui/frontend/src/features/chats/context-sidebar/chat-context-links.tsx#L21), [hydration](../../cli/canvasapi/acp_context.go#L56), [send](../../cli/canvasapi/acp_chat_stream.go#L497) and [Home primer](../../cli/homeapi/primer.go#L23).

## 4. Load tools and visuals when useful

**Discovery is currently broad.** Both local and daemon configurations request `all`. An in-memory MCP client listed **86 tools**, including 10 Canvas and 14 issue tools. The serialized list was 130,730 bytes. This measures the server response, not billed tokens or what every provider inserts into context. The same server accepted a one-tool allowlist. Its fixed instructions still prescribe memory, queue and handoff workflows even with a narrow tool list.

**Prompt overhead recurs.** For “What is a mutex?” with board ID `board-1`, no repo, scope or overrides, the shared Build builder added 1,392 UTF-8 bytes on the first turn and 1,208 on resume. General added 1,399 and 904. The delegation block appeared even on the follow-up. Provider templates and tool definitions were excluded. [Cursor](../../cli/internal/canvasacp/cursor_args.go#L135) and [Antigravity](../../cli/internal/canvasacp/antigravity_args.go#L134) use the full builder in their argument paths. OpenCode server and [Claude](../../cli/internal/canvasacp/claude_args.go#L275) have shorter resume paths.

**Keep the useful optimizations.** The send path already avoids a blocking live probe on a cold cache. It still discovers skills and server configuration during hydration. Opening the mention picker can request live server checks when no list is available. The picker puts agents and servers ahead of issue hints and files.

1. **Start small.** Keep native coding tools available according to permissions. Give chat a short description of available Fabrik features and a narrow search operation. Resolve explicit mentions directly. Use an allowlist for the selected operation, such as `issue_show` for one ticket or `issue_list` for a status breakdown. The server’s default set still includes writes.
2. **Separate finding from running.** Search cached names and descriptions first. Load a selected schema or skill body on demand. Check live availability on first use or explicit refresh. Distinguish configured, verified, disabled and unavailable. A missing optional server should leave unrelated chat usable.
3. **Support provider differences.** Use deferred tools where supported. For providers with a fixed session catalog, expose a small search-and-call interface with host-side checks on each invocation. Recompute effective capabilities on mode, access or project changes. Keep disabled tools out of instructions. Preserve explicit delegation targets and permission limits.
4. **Make visualization a one-turn output choice.** `/visualize` currently switches to Discuss and persists the change. The slash handoff also sends override text, which skips draft attachments. Route natural requests, `@visualize` and `/visualize` through the same path, preserving files, mode and access. Use existing Mermaid and widget rendering. A chart of open issues should read issues directly. If rendering fails, retain the data and a text explanation.

Evidence in [local runtime](../../cli/internal/canvasacp/runtime.go#L492), [daemon](../../cli/internal/canvasacp/runtime_daemon.go#L114), [tool filtering](../../cli/internal/mcpserver/session_ctx.go#L65), [server instructions](../../cli/internal/mcpserver/server.go#L14), [delegation](../../cli/internal/canvasacp/subagent_contract.go#L48), [discovery](../../cli/canvasapi/acp_tools.go#L155), [probe behavior](../../cli/canvasapi/acp_tools_probe.go#L265), [mention picker](../../gui/frontend/src/features/chats/use-composer-controller.ts#L233), [slash mapping](../../gui/frontend/src/lib/slash-commands.ts#L49), [handoff](../../gui/frontend/src/features/chats/chat-center-handoff.ts#L49), [attachment selection](../../gui/frontend/src/features/chats/use-chat-stream.ts#L206) and [renderers](../../gui/frontend/src/components/markdown/markdown-segments.ts#L28).

## 5. Recommended delivery order and release checks

1. **Stop unsolicited board work.** Align the default role, prompts and starters. Separate Build from publishing, remove implicit card edits, and make visuals temporary. Keep explicit Canvas workflows working.
2. **Repair context and ticket links.** Unify first, resumed, queued and retried sends around one context assembly step. Verify actual provider input and persisted session selection.
3. **Narrow discovery and measure it.** Add a collapsible “Context used” detail with effective mode, attached references, enabled tool groups and why they were used. Record sizes, lookup times, tool names and outcomes locally without logging message bodies. Compare time to first useful output on cold and warm starts.

A short instruction can set the default for interactive Chat while preserving project rules and permissions.

> Address the user’s current request in this thread. Use only the context and tools the task requires. Treat linked cards and tickets as references. Keep plans in the reply until the user asks to publish or track them. Create visuals inline when requested. Preserve the current mode after a one-off action.

| Regression scenario | Expected result |
|---|---|
| “What is a mutex?” then “Give an example” | Two direct replies. No board reference, Canvas calls, ticket writes, delegation or external MCP probes caused by these messages. |
| “Explain how the board renderer works. Don’t change anything.” | Inspect code as needed. The word “board” alone activates no board operation. |
| “Plan a cache change” → “Build it here” | Plan stays in chat. Implementation honors repo rules. No patch acceptance or Canvas write. |
| “Summarize @issue:f-123” → “Draw its flow” | Correct ticket context, inline visual, unchanged ticket and mode. Repeat with an attachment and after a provider switch. |
| Open the same ticket twice, then restart | One real thread is selected. Identical IDs in another repo remain separate. |
| “Track steps 1 and 2” → retry | Exactly two linked issues. No duplicate creation or intermediate cards. |
| “Show the selected card” → “Add a child card” | First turn reads only. Second makes the requested change once, subject to permissions. |
| Home, read-only, disabled MCP, stale session or unavailable connector | Accurate scope and capability limits. Plain questions still work. No unrelated board fallback. |

**Verification performed.** All 83 targeted frontend tests across eight files passed. Focused Go tests passed in `canvasacp`, `mcpserver` and `canvasapi`. Temporary Go test overlays measured prompt overhead and MCP listings and captured the two streaming failures. Bun probes checked actual slash decisions and mention parsing. No live model or desktop interaction was measured. Existing [prompt snapshots](../../cli/internal/canvasacp/agent_prompts_test.go#L59) preserve current wording, so accompany changes with behavior tests that record tool calls, board writes and the final provider payload.

**Local compatibility note.** On this checkout, `fabrik issue ready --json` on PATH used 3.2.1 and rejected issue schema 5. The repository’s 3.3.0 binary succeeded. The [runtime binary resolver](../../cli/internal/canvasacp/runtime.go#L407) has its own precedence. Show the selected binary, version and store compatibility in diagnostics before attributing a ticket failure to model behavior.
