---
wiki_schema: 2
slug: mcp-server
title: MCP Server Tools
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/mcpserver/server.go
    - cli/internal/mcpserver/handlers_issue.go
    - cli/internal/mcpserver/canvas_state.go
    - cli/cmd/fabrik/mcp.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# MCP Server Tools

This page covers the stdio MCP server started by `fabrik mcp` and the tool surface it exposes to agents for memory, issues, graph, wiki, canvas, and flows. For where the server sits in the process model, see [System Architecture](architecture.md). For the stores those tools read and write, see [Store Landscape](store-landscape.md). For the human command-line equivalent of the same operations, see [CLI Command Surface](cli-entry.md).

## Overview

For the user, `fabrik mcp` turns the local project stores into callable agent tools over standard input and output. There is no window or button in the files covered here; you meet the feature by configuring an agent host to launch a command and then watching the agent call tools such as `issue_ready`, `issue_show`, `issue_claim`, `issue_transition`, `issue_close`, `graph_smart`, `wiki_read`, `wiki_search`, `mem_context`, or, when enabled, `canvas_state` and the wider opt-in set.

The entry point is minimal:

```sh
fabrik mcp
FABRIK_MCP_TOOLS=all fabrik mcp
FABRIK_MCP_TOOLS=issue_ready,issue_show,issue_claim,canvas_state fabrik mcp
```

The first form exposes the curated default of 15 tools. The second form exposes every known tool. The third form exposes only the named subset. The only configuration key involved in the code read here is the environment variable `FABRIK_MCP_TOOLS`.

On connection the server also publishes human-readable instructions that prescribe the expected agent loop: start with `mem_current_project` then `mem_context`, consult `wiki_read`/`wiki_search` and `graph_smart` for code questions instead of scanning the repository, work the queue as `issue_claim` with no identifier for claim-next followed by `issue_show` then implementation then `issue_transition` to `in_review` or `needs_testing` or `issue_close`, hand off with `mem_session_summary` and `mem_save`, and leave synchronization to a human or script because MCP never auto-syncs.

What the agent sees as tools, the code implements as typed Go handlers over shared stores. Issue tools open an issue store scoped by an optional `project_path` argument and return either a full issue, a slim list wrapper, a dependency result, or a note. Canvas tools read the canvas store for a given `board_id` and join thoughts with layout positions, edges, branches, decisions, sessions, and a layout summary. All of this reuses the same `issuestore` and `canvasstore` packages the CLI uses, so MCP is a second transport over identical state rather than a parallel implementation.

Sources: [cli/cmd/fabrik/mcp.go:L8-L16](cli/cmd/fabrik/mcp.go#L8-L16), [cli/internal/mcpserver/server.go:L13-L30](cli/internal/mcpserver/server.go#L13-L30), [cli/internal/mcpserver/server.go:L61-L76](cli/internal/mcpserver/server.go#L61-L76)

## How it works

The server is built from three cooperating pieces: a Cobra command that bridges the CLI process to stdio, a server constructor that selects and registers tools, and a set of handler functions that translate JSON tool arguments into store calls.

```mermaid
flowchart TD
  newMCPCmd["newMCPCmd<br/>cli/cmd/fabrik/mcp.go"]
  Run["Run<br/>cli/internal/mcpserver/server.go"]
  NewServer["NewServer<br/>cli/internal/mcpserver/server.go"]
  EnabledToolNames["EnabledToolNames<br/>cli/internal/mcpserver/server.go"]
  defaultTools["defaultTools"]
  allTools["allTools()"]
  knownTools["knownTools"]
  handleIssueReady["handleIssueReady"]
  handleIssueClaim["handleIssueClaim"]
  handleIssueShow["handleIssueShow"]
  CanvasState["CanvasState()"]
  CanvasStateOut["CanvasStateOut"]
  runStdio["runStdio()"]

  newMCPCmd --> Run
  Run --> NewServer
  NewServer --> EnabledToolNames
  EnabledToolNames --> defaultTools
  EnabledToolNames --> allTools
  EnabledToolNames --> knownTools
  NewServer --> handleIssueReady
  NewServer --> handleIssueClaim
  NewServer --> handleIssueShow
  NewServer --> CanvasState
  CanvasState --> CanvasStateOut
  Run --> runStdio
```

`newMCPCmd` declares `Use: "mcp"` with short help `Stdio MCP server` and its `RunE` calls `mcpserver.Run` with the command context. `Run` enables the shared memory pool via `memory.EnableSharedPool(true)` and then calls `runStdio` with `NewServer()`, `os.Stdin`, and `os.Stdout`. This is why `fabrik mcp` blocks on stdio: it is speaking the MCP framing protocol on those two descriptors until the host disconnects.

`NewServer` constructs an `mcp.Implementation` named `fabrik` versioned by `version.Get()`, attaches the `serverInstructions` text as server instructions, calls `registerTools` with the result of `EnabledToolNames()`, and calls `registerWikiResources`. The instruction string is load-bearing for agent behaviour; it encodes project scoping, read-before-grep, the claim-to-close queue discipline, session handoff, and the no-auto-sync rule.

Tool selection is purely a function of `FABRIK_MCP_TOOLS`. When unset or blank after trimming whitespace, `EnabledToolNames` returns a copy of `defaultTools`. When case-insensitively equal to `all`, it returns `allTools()`, which is `defaultTools` plus `extraTools` in declared order. Otherwise it splits on commas, trims each part, drops empties, and keeps only names present in `knownTools`. Unknown names are silently ignored, so a typo narrows rather than errors. The caller `NewServer` then registers exactly that list, which means two hosts launching with different values see different capabilities from the same binary.

Each handler follows the same signature shape: `func(ctx context.Context, _ *mcp.CallToolRequest, in SomeIn) (*mcp.CallToolResult, SomeOut, error)`. The middle parameter is used only when actor attribution is needed. Inputs always carry an optional `ProjectPath *string`; canvas inputs carry a required `BoardID string`. Handlers resolve the project path with `strVal`, open the appropriate store with `openIssueStore` or `canvasstore.GetBoard`, defer `Close`, call one store method, map storage errors with `mapStoreErr`, run post-write bookkeeping with `afterIssueWrite` for mutating issue calls, and return the store type directly as the tool output. Issue reads that return collections use the `issueSlimListOut` wrapper with `Issues` and `Count` so the output schema stays a JSON object; canvas reads return `CanvasStateOut`.

Sources: [cli/cmd/fabrik/mcp.go:L8-L16](cli/cmd/fabrik/mcp.go#L8-L16), [cli/internal/mcpserver/server.go:L19-L51](cli/internal/mcpserver/server.go#L19-L51), [cli/internal/mcpserver/handlers_issue.go:L107-L135](cli/internal/mcpserver/handlers_issue.go#L107-L135), [cli/internal/mcpserver/canvas_state.go:L51-L60](cli/internal/mcpserver/canvas_state.go#L51-L60)

## Issue tools

Issue tools are the work-queue surface. The default set exposes the read-and-advance path — `issue_ready`, `issue_show`, `issue_claim`, `issue_transition`, `issue_close` — while the opt-in set adds management operations — `issue_list`, `issue_create`, `issue_update`, `issue_dep`, `issue_note`. Every input struct embeds the same optional scoping field:

| Tool | Input type | Key inputs | Store call | Output |
|---|---|---|---|---|
| `issue_ready` | `issueReadyIn` | `project_path?` | `Ready` | `issueSlimListOut` with `Issues`, `Count` |
| `issue_show` | `issueShowIn` | `id`, `project_path?` | `Show` | full `issuestore.Issue` |
| `issue_claim` | `issueClaimIn` | `id?`, `actor?`, `project_path?` | `Claim` | full `issuestore.Issue` |
| `issue_close` | `issueCloseIn` | `id`, `reason?`, `force?`, `project_path?` | `CloseIssueBy` | full `issuestore.Issue` |
| `issue_transition` | `issueTransitionIn` | `id`, `status`, `note?`, `actor?`, `force?`, `project_path?` | `Transition` | full `issuestore.Issue` |
| `issue_list` | `issueListIn` | `status?`, `kind?`, `label?`, `parent_id?`, `assignee?`, `tier?` | `ListFiltered` | `issueSlimListOut` |
| `issue_create` | `issueCreateIn` | `title`, `body?`, `acceptance?`, `priority?`, `kind?`, `status?`, `parent_id?`, `labels?`, `reporter?` | `Create` | full `issuestore.Issue` |
| `issue_update` | `issueUpdateIn` | `id` plus `title?`, `body?`, `acceptance?`, `priority?`, `kind?`, `status?`, `parent_id?`, `clear_parent?`, `labels?`, `assignee?`, `clear_assignee?`, `reporter?`, `actor?`, `force?` | `Update` | full `issuestore.Issue` |
| `issue_dep` | `issueDepIn` | `blocked_id`, `blocker_id`, `kind?` defaults to `blocks` | `Dep` | `issuestore.DepResult` |
| `issue_note` | `issueNoteIn` | `issue_id`, `body`, `project_path?` | `Note` | `issuestore.Note` |

The lifecycle mirrors the server instructions. An agent discovers unblocked work with `handleIssueReady`, which calls `st.Ready` and converts to slim issues with `issuestore.SlimIssues`. It inspects one item with `handleIssueShow` via `st.Show`. It takes ownership with `handleIssueClaim` via `st.Claim`; omitting `id` means claim-next, and the effective actor is the explicit `Actor` field or, when empty, `actorFrom(req)` derived from the MCP session. It advances state with `handleIssueTransition` via `st.Transition`, passing `Status`, optional `Note`, actor, and `Force`, or finishes with `handleIssueClose` via `st.CloseIssueBy` with optional `Reason` and `Force`. Every mutating handler calls `afterIssueWrite` before returning so secondary indexes or notifications stay consistent; `handleIssueDep` passes `!res.AlreadyExists` so re-adding an identical edge does not trigger redundant work.

Filtering and editing are expressive but guarded. `handleIssueList` maps six optional filters — `Status`, `Kind`, `Label`, `ParentID`, `Assignee`, `Tier` — into `issuestore.ListFilter` and calls `st.ListFiltered`; like `Ready`, it normalizes a nil slice to an empty `Issues` array and sets `Count` to the slim length. `handleIssueCreate` requires only `Title`; `Body`, `Acceptance`, `Kind`, `Status`, `ParentID`, and `Reporter` are dereferenced with `strVal` so absent pointers become empty strings, while `Priority` stays a nullable `*int` and `Labels` stays a nullable slice. `handleIssueUpdate` is the widest: scalar pointers mean patch-only when non-nil, with two explicit clear flags — `ClearParent` and `ClearAssignee` — dereferenced as `!= nil && *flag` so the agent can detach a parent or assignee without sending an empty string. All three write paths funnel through `mapStoreErr` so missing identifiers or constraint violations surface as MCP errors rather than panics.

Sources: [cli/internal/mcpserver/handlers_issue.go:L10-L105](cli/internal/mcpserver/handlers_issue.go#L10-L105), [cli/internal/mcpserver/handlers_issue.go:L137-L193](cli/internal/mcpserver/handlers_issue.go#L137-L193), [cli/internal/mcpserver/handlers_issue.go:L230-L298](cli/internal/mcpserver/handlers_issue.go#L230-L298)

## Canvas state

`canvas_state` is the read-only board snapshot for planning, layout, and grounding. Its input is deliberately narrow — `canvasStateIn` with a single `BoardID string` — and its output `CanvasStateOut` aggregates eight sections: `project`, `board`, `branches`, `thoughts`, `edges`, `decisions`, `acp_sessions`, and `layout_summary`.

`CanvasState(ctx, boardID)` trims the identifier and rejects an empty value with `fabrik: board id is required`. It then loads in dependency order: `canvasstore.GetBoard` by board identifier, `canvasstore.GetProject` by the board's project identifier, `ListBranches`, `ListThoughts`, `ListLayout`, `ListEdges`, and `ListACPSessions`. Positions are indexed by thought identifier into `posByThought`, then each thought is projected into a `CanvasThoughtView` that joins content with geometry. The view carries `id`, `board_id`, optional `branch_id`, `kind`, `title`, `body`, optional `issue_id` and `issue_repo`, `file_refs_json` and `meta_json` as encoded strings, timestamps, `x` and `y` coordinates, and a `position_default` flag that is true unless a layout row was found. For each thought the function probes `canvasstore.GetDecision`; on success it records the entry in `decisions[thoughtID]`, on error it skips, so a board with no decisions yields an initialized empty map rather than a failure. Nil `branches`, `edges`, and `sessions` are normalized to empty slices before `BoardLayoutSummary` computes the bounding `layout_summary`, and the whole assembly is returned as one object.

This design answers two practical needs. First, spatial awareness: because every thought arrives with `x`, `y`, and `position_default`, a planner can place new cards with at least 312 pixels of horizontal or 216 pixels of vertical separation by consulting `layout_summary` instead of stacking. Second, traceability: `issue_id` plus `file_refs_json` link a thought to tracked work and to verified repository paths, while `decisions` preserves committed outcomes keyed by thought. The handler `handleCanvasState` is a thin wrapper that delegates to `CanvasState` and propagates errors unchanged, keeping the tool side-effect free; mutation belongs to the sibling canvas tools (`canvas_patch`, `canvas_decide`, `canvas_promote`, `canvas_chat`, `canvas_think`, `canvas_autolink`, `canvas_handoff`, `canvas_sync_status`, `canvas_queue`) which are registered from the same package but implemented outside the two files covered in depth here.

Sources: [cli/internal/mcpserver/canvas_state.go:L14-L48](cli/internal/mcpserver/canvas_state.go#L14-L48), [cli/internal/mcpserver/canvas_state.go:L51-L127](cli/internal/mcpserver/canvas_state.go#L51-L127), [cli/internal/mcpserver/canvas_state.go:L129-L135](cli/internal/mcpserver/canvas_state.go#L129-L135)

## Tool catalog, configuration, and edge cases

The full catalog is split to keep default agent sessions focused while leaving power operations one variable away. Defaults are memory context and search, session summary, the five queue operations, one smart graph entry, and two wiki reads:

`mem_current_project`, `mem_context`, `mem_search`, `mem_get_observation`, `mem_save`, `mem_session_summary`, `issue_ready`, `issue_show`, `issue_claim`, `issue_transition`, `issue_close`, `graph_smart`, `wiki_read`, `wiki_search`.

Opt-in extras cover session lifecycle and maintenance (`mem_session_start`, `mem_session_end`, `mem_stats`, `mem_update`, `mem_delete`, `mem_timeline`, `mem_save_prompt`, `mem_suggest_topic_key`), issue management (`issue_list`, `issue_create`, `issue_update`, `issue_dep`, `issue_note`), deeper graph analysis and builds (`graph_context360`, `graph_impact`, `graph_trace`, `graph_detect_changes`, `graph_rename`, `graph_route_map`, `graph_cypher`, `graph_god_nodes`, `graph_build`, `graph_status`), the full canvas and queue surface (`canvas_state`, `canvas_patch`, `canvas_decide`, `canvas_promote`, `canvas_chat`, `canvas_think`, `canvas_autolink`, `canvas_handoff`, `canvas_sync_status`, `canvas_queue`), downstream tool passthrough (`mcp_discover`, `mcp_list_tools`, `mcp_call_tool`), flows (`flow_catalog`, `flow_list`, `flow_get`, `flow_validate`, `flow_save`, `flow_delete`, `flow_sync`, `flow_run`, `flow_runs`), and wiki management and question answering (`wiki_status`, `wiki_list`, `wiki_build`, `wiki_ask`).

| Component | Location | Responsibility |
|---|---|---|
| `FABRIK_MCP_TOOLS` | `cli/internal/mcpserver/server.go:32-51` | Selects tool subset; blank means defaults, `all` means defaults plus extras, otherwise comma-separated allowlist |
| `defaultTools` | `cli/internal/mcpserver/server.go:61-76` | Curated 15-tool surface for routine agent work |
| `extraTools` | `cli/internal/mcpserver/server.go:78-128` | Opt-in management, graph, canvas, flow, and wiki tools |
| `knownTools` | `cli/internal/mcpserver/server.go:130-151` | Validation map; unknown names are dropped silently |
| `project_path` fields | `cli/internal/mcpserver/handlers_issue.go:10-29` | Optional per-call project scoping for every issue operation |
| `BoardID` field | `cli/internal/mcpserver/canvas_state.go:46-48` | Required board selector for `canvas_state` |
| `issueSlimListOut` | `cli/internal/mcpserver/handlers_issue.go:76-79` | Object wrapper with `issues` and `count` for strict clients |

Edge cases are handled by normalization rather than new error types. An empty or whitespace-only `FABRIK_MCP_TOOLS` behaves as unset; `all` is matched case-insensitively; list entries are trimmed and empty segments skipped. A list containing only unknown names yields an empty registration rather than falling back to defaults, so operators should verify spelling against `knownTools`. On the data path, `Ready` and `ListFiltered` convert nil results to `Issues: []issuestore.IssueSlim{}` with no `Count` field set beyond zero-length handling, which keeps strict output-schema validation passing. `CanvasState` rejects a blank board identifier before any store access, normalizes nil branches, edges, and sessions to empty slices, and tolerates missing per-thought decisions. Helpers in the same file — `mustJSON`, `patchStr`, `patchFloat`, `jsonValueString`, `firstPresent` — support the mutating canvas patch path by coercing loosely typed JSON numbers, extracting first-present string keys, and validating embedded JSON documents with `json.Valid` before persisting.

Sources: [cli/internal/mcpserver/server.go:L32-L60](cli/internal/mcpserver/server.go#L32-L60), [cli/internal/mcpserver/server.go:L78-L128](cli/internal/mcpserver/server.go#L78-L128), [cli/internal/mcpserver/canvas_state.go:L137-L201](cli/internal/mcpserver/canvas_state.go#L137-L201)
