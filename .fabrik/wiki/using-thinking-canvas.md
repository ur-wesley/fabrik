---
wiki_schema: 2
slug: using-thinking-canvas
title: Using Thinking Canvas
kind: topic
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/cmd/fabrik/canvas_thoughts.go
    - cli/cmd/fabrik/canvas_decide.go
    - gui/frontend/src/features/graph/canvas-side-panel.tsx
    - gui/frontend/src/lib/api/canvas-board.ts
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Using Thinking Canvas

This page shows how to create boards, capture thoughts, run structured decisions, and carry the outcome into work from the GUI or CLI end to end. For the board mental model and vocabulary, see [Thinking Canvas](thinking-canvas.md). For atomic board mutations, see [Patch Protocol](canvas-patch-protocol.md); for model keys and test helpers, see [Configuring Providers](configuring-providers.md), and for live discussion tabs, see [Chat Streaming Sessions](chat-streaming-sessions.md).

## Overview

Thinking Canvas is a spatial workbench for early thinking: a board holds a graph of thoughts connected by typed edges, with optional branches for competing options and a decision record that explains which branch won and why. The user meets it in two places that stay in sync. In the GUI it is the graph view plus the docked right-hand workbench labelled `Canvas workbench`, with a `node` tab for the selected thought and one tab per live chat. In the CLI it is the `fabrik canvas thought`, `fabrik canvas edge`, `fabrik canvas branch`, and `fabrik canvas decide` command families, all of which accept machine-readable output for scripting.

A typical end-to-end pass looks like this:

```bash
fabrik canvas thought list --board cbd-01
fabrik canvas thought create --board cbd-01 --kind idea --title "Cache per project" --body "Keep parsed files per repo root"
fabrik canvas thought update --id ct-a1 --title "Cache per project root"
fabrik canvas edge create --board cbd-01 --from ct-a1 --to ct-a2 --kind leads_to
fabrik canvas branch create --board cbd-01 --name "option-b"
fabrik canvas decide classify --thought ct-dec1 --model local
fabrik canvas decide upsert --thought ct-dec1 --options '[{"branch_id":"cbr-a","label":"A","scores":{"Simplicity / KISS":3}}]'
fabrik canvas decide commit --thought ct-dec1 --branch cbr-a --by "ada"
```

In the GUI the same objects are manipulated through `canvasCreateBoard`, `canvasCreateThought`, `canvasCreateEdge`, `canvasUpdateThought`, `canvasDeleteThought`, and `canvasDeleteEdge` in `canvasBoardApi`, which forwards to `CanvasService` and falls back to mock handlers in tests. Layout is explicit: `canvasSetPosition` moves one thought, `canvasSetPositions` moves many, `canvasListLayout` reads the saved `x`/`y` pairs, and the side panel caps its width with `SIDE_PANEL_MAX_WIDTH = 820`. Configuration for decision models flows through `canvasGetConfig`, `canvasSaveConfig`, and `canvasTestDecisionModel`, so the GUI can read, persist, and probe the selected model without leaving the board.

| Task | GUI entry | CLI entry |
|---|---|---|
| List boards of a project | `canvasListBoards(projectID)` | use board id from GUI |
| Create board | `canvasCreateBoard(projectID, title)` | use board id from GUI |
| List thoughts | `canvasListThoughts(boardID)` | `fabrik canvas thought list --board BID [--branch BR]` |
| Create thought | `canvasCreateThought(boardID, input)` | `fabrik canvas thought create --board BID --kind K --title T [--body B]` |
| Update thought | `canvasUpdateThought(id, input)` | `fabrik canvas thought update --id ID [--title T] [--body B]` |
| Delete thought | `canvasDeleteThought(id)` | `fabrik canvas thought delete --id ID` |
| Connect thoughts | `canvasCreateEdge(boardID, fromID, toID, opts)` | `fabrik canvas edge create --board BID --from F --to T [--kind K]` |
| Branch options | `canvasListBranches(boardID)` | `fabrik canvas branch list --board BID`, `create`, `compare`, `merge` |
| Classify and commit | side-panel decision UI | `fabrik canvas decide classify|score|upsert|commit` |

Sources: [cli/cmd/fabrik/canvas_thoughts.go:L31-L64](cli/cmd/fabrik/canvas_thoughts.go#L31-L64), [cli/cmd/fabrik/canvas_decide.go:L137-L146](cli/cmd/fabrik/canvas_decide.go#L137-L146), [gui/frontend/src/lib/api/canvas-board.ts:L88-L103](gui/frontend/src/lib/api/canvas-board.ts#L88-L103), [gui/frontend/src/features/graph/canvas-side-panel.tsx:L249-L261](gui/frontend/src/features/graph/canvas-side-panel.tsx#L249-L261)

## How it works

The board is a persisted graph with four primary records: project, board, thought, and edge, plus branches, layout positions, and decision metadata. The CLI writes through a store layer; the GUI writes through a service API. Both converge on the same identifiers: boards (`cbd-` style ids in examples), thoughts (`ct-` style ids), branches (`cbr-` style ids), and edges with `fromID`/`toID` pairs. Thoughts carry `kind`, `title`, `body`, `fileRefsJSON`, `metaJSON`, and an optional `branchID`; edges carry `kind`, `autoLinked`, and `confidence`.

```mermaid
graph TD
  canvasCreateBoard --> canvasListThoughts
  canvasCreateThought --> canvasCreateEdge
  canvasCreateThought --> canvasListEdges
  canvasCreateThought --> CanvasSidePanel
  CanvasSidePanel --> NodeInspectorBody
  NodeInspectorBody --> newCanvasThoughtCreateCmd
  newCanvasThoughtCreateCmd --> newCanvasDecideClassifyCmd
  newCanvasDecideClassifyCmd --> newCanvasDecideScoreCmd
  newCanvasDecideScoreCmd --> newCanvasDecideUpsertCmd
  newCanvasDecideUpsertCmd --> newCanvasDecideCommitCmd
  newCanvasDecideCommitCmd --> newCanvasBranchMergeCmd
```

`CanvasSidePanel` is the GUI composition root for this flow. It receives `boardId`, `repoPath`, `selectedThought`, `thoughtsById`, `edges`, `sessions`, `chatTabs`, and `activeTabId` via `CanvasSidePanelProps`, then decides visibility with `isVisible`: visible when a thought is selected or at least one chat tab exists. Inside a docked, resizable `Sidebar` it renders `CanvasSidePanelTabs` on top and either `NodeInspectorBody` for the `node` tab or `ChatCenterPane` plus an optional `ChatContextSidebar` for chat tabs. Actions on the selected node are not implemented in the panel itself; they are callbacks such as `onSelectTab`, `onOpenChatForThought`, `onSpinDiscuss`, `onConvertKind`, `onMaterialize`, `onEnqueue`, `onVerify`, `onUpdateThought`, `onDeleteThought`, and `onDeleteEdge`, so the parent graph view owns mutation and refresh via `onBoardMutated`.

The CLI mirrors that split. `newCanvasThoughtCreateCmd` validates `--board` and `--title`, calls the store `CreateThought` with a `ThoughtInput` of `BranchID`, `Kind`, `Title`, `Body`, `FileRefsJSON`, and `MetaJSON`, then calls `PlaceThought` with a `PlacementHint` built from `--parent` or explicit `--x`/`--y`. `newCanvasThoughtUpdateCmd` first loads the current thought with `GetThought`, copies its fields into a fresh input, overlays only the flags the user passed, and writes it back with `UpdateThought`. `newCanvasEdgeCreateCmd` and `newCanvasEdgeDeleteCmd` are thin wrappers over `CreateEdge` and `DeleteEdge`. Decision commands resolve the repository context first with `decideRepoPath`, which walks thought to board to project to extract `RepoPath`, loads the canvas config with a fallback to defaults, and then delegates to evaluation, scoring, upsert, or commit helpers.

| Component | Location | Responsibility |
|---|---|---|
| `CanvasSidePanel` | `gui/frontend/src/features/graph/canvas-side-panel.tsx:87-404` | Docked workbench, tab routing, chat versus node display |
| `CanvasSidePanelProps` | `gui/frontend/src/features/graph/canvas-side-panel.tsx:22-78` | Typed contract for board, selection, sessions, jobs, callbacks |
| `canvasBoardApi` | `gui/frontend/src/lib/api/canvas-board.ts:25-331` | GUI facade over `CanvasService` for projects, boards, thoughts, edges, layout, config |
| `newCanvasThoughtCmd` | `cli/cmd/fabrik/canvas_thoughts.go:18-29` | Groups `list`, `create`, `update`, `delete`, `split`, `move` |
| `newCanvasDecideCmd` | `cli/cmd/fabrik/canvas_decide.go:137-146` | Groups `classify`, `score`, `upsert`, `commit` |
| `newCanvasBranchCmd` | `cli/cmd/fabrik/canvas_decide.go:19-28` | Groups `list`, `create`, `compare`, `merge` |

Sources: [gui/frontend/src/features/graph/canvas-side-panel.tsx:L22-L78](gui/frontend/src/features/graph/canvas-side-panel.tsx#L22-L78), [gui/frontend/src/lib/api/canvas-board.ts:L203-L230](gui/frontend/src/lib/api/canvas-board.ts#L203-L230), [cli/cmd/fabrik/canvas_thoughts.go:L66-L109](cli/cmd/fabrik/canvas_thoughts.go#L66-L109), [cli/cmd/fabrik/canvas_decide.go:L148-L167](cli/cmd/fabrik/canvas_decide.go#L148-L167)

## Creating boards and thoughts

Create a project and board in the GUI first, then add thoughts from either surface. `canvasListProjects` and `canvasCreateProject(title, repoPath)` establish the repo link; `canvasTouchProject(id)` refreshes recency, while `canvasGetProject(id)` reads one entry. `canvasListBoards(projectID)` and `canvasCreateBoard(projectID, title)` scope boards to that project, and `canvasGetBoard(boardID)` resolves a single board for headers and breadcrumbs. `canvasListProjectFiles(boardID, repoPath, query, limit)` with a default `limit = 40` powers file attachment search so a thought can reference real paths without pasting them by hand.

Thought creation accepts four kinds: `idea`, `decision`, `feature`, and `todo-draft`. The CLI spells this out on both create and update:

```bash
fabrik canvas thought create --board BID --kind decision --title "Use per-repo cache" --body "Why, alternatives, risks"
fabrik canvas thought create --board BID --branch cbr-1 --parent ct-9 --kind idea --title "Follow-up" --body "..."
fabrik canvas thought create --board BID --x 120 --y 340 --kind feature --title "Pinned node" --body "..."
```

`--board` and `--title` are required; `--branch`, `--parent`, `--body`, `--file-refs`, and `--meta` are optional. `--file-refs` takes a JSON array and `--meta` takes a JSON object. Placement follows a simple rule: if both `--x` and `--y` changed, they become `PreferredX`/`PreferredY`; otherwise the store places the new node relative to `--parent` via `PlacementHint{AnchorThoughtID: parent}`. Listing is symmetric: `canvasListThoughts(boardID)` in the GUI and `fabrik canvas thought list --board BID [--branch BR]` in the CLI, where the `--branch` variant delegates to `ListThoughtsByBranch`. Updates preserve unspecified fields by design, so `fabrik canvas thought update --id ct-1 --title "New title"` keeps kind, body, file refs, and meta intact unless their flags are also passed. `body` uses `Changed("body")` semantics, meaning an explicit empty string clears it while an omitted flag leaves it alone.

Edges give the graph its meaning. The allowed edge kinds are `leads_to`, `branch_of`, `implements`, `relates` (the default), and `blocks`, with optional `--auto` and `--confidence 0..1` for generated links:

```bash
fabrik canvas edge create --board BID --from ct-1 --to ct-2 --kind leads_to
fabrik canvas edge create --board BID --from ct-1 --to ct-2 --kind relates --auto --confidence 0.82
fabrik canvas edge delete --id ce-1
```

In the GUI the same path is `canvasCreateEdge(boardID, fromID, toID, { kind, autoLinked, confidence })`, which defaults `autoLinked` to `false` and `confidence` to `1` before calling the service, plus `canvasListEdges(boardID)` and `canvasDeleteEdge(id)` for reads and removals. Position is stored separately from content: `canvasSetPosition(thoughtID, x, y)` for drags and `canvasSetPositions(positions)` for bulk layout passes, both returning `CanvasPosition` records that the canvas replays on load via `canvasListLayout(boardID)`.

Two local-only structuring helpers keep large thoughts manageable. `fabrik canvas thought split --thought TID --parts '[{"kind":"idea","title":"A","body":"..."}]'` breaks one node into child thoughts and returns both `children` and `edges` so the caller can render the new subtree. `fabrik canvas thought move --thought TID [--branch BR]` reassigns branch membership, where omitting `--branch` clears it and prints `(none)`. Both are useful before a decision: split a vague `idea` into testable options, move each option onto its branch, then link them back to the parent decision thought.

Sources: [cli/cmd/fabrik/canvas_thoughts.go:L66-L109](cli/cmd/fabrik/canvas_thoughts.go#L66-L109), [cli/cmd/fabrik/canvas_thoughts.go:L194-L258](cli/cmd/fabrik/canvas_thoughts.go#L194-L258), [cli/cmd/fabrik/canvas_thoughts.go:L270-L322](cli/cmd/fabrik/canvas_thoughts.go#L270-L322), [gui/frontend/src/lib/api/canvas-board.ts:L117-L201](gui/frontend/src/lib/api/canvas-board.ts#L117-L201)

## Recording and committing decisions

Decisions use a four-step pipeline: `classify`, `score`, `upsert`, `commit`, with branches as the options under test. Start by marking the question as a `decision` thought, creating one branch per alternative, and moving or creating thoughts onto those branches. Then classify reversibility:

```bash
fabrik canvas decide classify --thought ct-dec1
fabrik canvas decide classify --thought ct-dec1 --model local
```

`newCanvasDecideClassifyCmd` accepts `--model local|jev|gemini-decision-1` as an override, resolves the linked repo path, loads the stored config with a default fallback, and calls the evaluator. Text output prints the reversibility class (`type-1` versus `type-2` style values surfaced as `Reversibility`) plus a numeric `Confidence` and a bullet list of `Reasons`. This step is read-only; it never writes the board.

Scoring produces suggestions without persisting them. `fabrik canvas decide score --thought TID [--model jev|gemini-decision-1] [--options JSON]` either uses the supplied `[{"branch_id":"cbr-..","label":"A"}]` array or defaults to all non-archived branches on the same board, skipping any branch whose status is archived. Output is one line per option with its suggested score map, which the user can edit before persisting. Upsert is where the trade-off matrix becomes durable:

```bash
fabrik canvas decide upsert --thought ct-dec1 --options '[{"branch_id":"cbr-a","label":"A","scores":{"Simplicity / KISS":3}}]'
fabrik canvas decide upsert --thought ct-dec1 --reversibility type1 --confidence 70 --criteria '[]' --options '[...]' --wb '{"problem":"..."}'
```

If `--criteria` is omitted, `DefaultCriteria` supplies the rubric; if supplied, it must parse as a criteria array. `--reversibility` defaults to `type2`; `--confidence` is `0..100`. `WorkingBackwards` is the gate: a `type1` decision requires the `--wb` document, while `type2` may omit it. Success prints `winner <branch>` plus per-option totals formatted to two decimals, so a script can pick the winner or a human can sanity-check the math.

Commit is the only step that finalizes. `fabrik canvas decide commit --thought TID --branch BR [--disagree T] [--by U] [--decided-at TIMESTAMP]` runs gate checks, writes the decision note, and records memory. `--disagree` captures an explicit disagree-and-commit rationale when the decider overrules the matrix winner; `--by` records who decided; `--decided-at` defaults to now when omitted. Text output confirms `committed <thought> -> <branch>` followed by any `Warnings`, which should be read carefully: a warning does not necessarily fail the command, but it signals missing context, low confidence, or an overridden winner.

Branches have their own lifecycle around decisions:

```bash
fabrik canvas branch list --board BID
fabrik canvas branch create --board BID --name "sqlite-cache" --parent cbr-base
fabrik canvas branch compare --a cbr-a --b cbr-b
fabrik canvas branch merge --winner cbr-a --loser cbr-b --rationale "Simpler eviction, keeps tests green"
```

`compare` is read-only and prints `added N removed M same K`. `merge` requires `--rationale`, archives the loser, and reports `winner <id> loser <id> archived copied N`. In the GUI the same states surface through `canvasListBranches(boardID)` and branch status updates, so reviewers can see which options are still live before committing.

| Flag | Command | Meaning |
|---|---|---|
| `--model` | `decide classify`, `decide score` | Override: `local`, `jev`, or `gemini-decision-1` |
| `--options` | `decide score`, `decide upsert` | JSON array of `{branch_id, label, scores}`; score defaults to live branches |
| `--criteria` | `decide upsert` | JSON criteria; defaults to built-in rubric when omitted |
| `--reversibility`, `--confidence`, `--wb` | `decide upsert` | `type1` requires Working Backwards document; confidence is `0..100` |
| `--disagree`, `--by`, `--decided-at` | `decide commit` | Rationale for overruling, decider name, timestamp |

Sources: [cli/cmd/fabrik/canvas_decide.go:L30-L131](cli/cmd/fabrik/canvas_decide.go#L30-L131), [cli/cmd/fabrik/canvas_decide.go:L169-L267](cli/cmd/fabrik/canvas_decide.go#L169-L267), [cli/cmd/fabrik/canvas_decide.go:L269-L360](cli/cmd/fabrik/canvas_decide.go#L269-L360)

## Working from the side panel

The side panel is where capture turns into action without losing spatial context. Selecting a node opens the `node` tab backed by `NodeInspectorBody`; starting or resuming a chat opens a scoped chat tab backed by `ChatCenterPane` with `compact={true}`. `visibleTabIds` always lists `node` first when a thought is selected, then one entry per chat tab, and hotkeys step through that order, open a board chat, close the current tab, or reopen the last closed tab. The panel itself stays hidden until `isVisible` is true, so an empty selection with no chats leaves the full canvas width to the graph.

`NodeInspectorBody` receives the selected `thought`, the full `thoughtsById` map, `edges`, `sessions`, `jobs`, layout flags such as `hasChildren`, `isFolded`, and `foldedCount`, plus the action callbacks. The important promotion-oriented callbacks are `onSpinDiscuss` (start a focused discussion on this thought), `onConvertKind` (change `idea` to `decision`, `feature`, or `todo-draft` as understanding sharpens), `onMaterialize` (turn the thought into tracked work), `onEnqueue` (send it to the build queue), and `onVerify` (check the result). Supporting callbacks keep the graph tidy: `onAddFollowUp`, `onDebugFailed`, `onToggleFold`, `onArchive` with `includeSubtree`, `closeIssues`, `archiveChats`, and optional `ship`, plus `onOpenJob`, `onOpenIssue`, `onOpenGantt`, `onDelete`, `onUpdateThought`, `onDeleteEdge`, and `onSelectThought` for navigation. Every mutation ends with `onBoardMutated` and, after structural splits, `onAfterTaskSplit`, so counts, badges, and queue state refresh.

Chat tabs are scoped, not global. `activeChatTab` resolves the current tab by `activeTabId`; `activeScopedSummaries` maps its `scopeThoughtIds` through `thoughtsById` into `{id, kind, title}` chips, and `activeChatThread` builds a thread object linking `session`, `boardId`, `thoughtId`, `thoughtTitle`, and `thoughtKind`. `ChatCenterPane` is given `boardId`, `repoPath`, the first scope id as `thoughtId`, the full `scopeThoughtIds`, and the summary list, so follow-ups stay anchored to the nodes that spawned them. Toggling context swaps in `ChatContextSidebar` in compact mode with the same board and repo, the live event snapshot when session ids match, and an outline jump helper that closes context and scrolls the chat to the chosen anchor. Session creation reports back through `onSessionCreated(tabId, boardId, session)`, auto-titles flow through `onAutoTitle`, and popping a chat out uses `onPopOutChat`.

Practical habits that work well: keep the decision thought selected while scoring so `thoughtsById` and `edges` stay in view; use `onConvertKind` to graduate an `idea` to `decision` before running `classify`; use `onSpinDiscuss` when reasons are thin rather than editing the matrix blind; and prefer `onArchive` with subtree and chat archiving over manual deletes when an option loses, since the CLI `merge` path also archives the loser with a rationale.

| Control | Location | Responsibility |
|---|---|---|
| `CanvasSidePanelTabs` | side panel header | Switch between `node` and chat tabs, show activity, open board chat |
| `NodeInspectorBody` | `node` tab body | Edit title and body, convert kind, discuss, materialize, enqueue, verify, fold, archive |
| `ChatCenterPane` | chat tab body | Scoped discussion with `scopeThoughtIds` and live event snapshot |
| `ChatContextSidebar` | chat context toggle | Compact file and outline context for the active session |

Sources: [gui/frontend/src/features/graph/canvas-side-panel.tsx:L87-L147](gui/frontend/src/features/graph/canvas-side-panel.tsx#L87-L147), [gui/frontend/src/features/graph/canvas-side-panel.tsx:L196-L247](gui/frontend/src/features/graph/canvas-side-panel.tsx#L196-L247), [gui/frontend/src/features/graph/canvas-side-panel.tsx:L292-L404](gui/frontend/src/features/graph/canvas-side-panel.tsx#L292-L404)

## Configuration, placement, and edge cases

Decision behaviour is configurable, but the page contract is narrow: read with `canvasGetConfig`, write with `canvasSaveConfig(req)`, reset with `canvasResetConfig`, and probe a model with `canvasTestDecisionModel(modelKey)`, which returns `model_key`, `ok`, and `latency_ms` with a safe `ok: false` fallback when the service returns nothing. The CLI resolves the same config on every `classify` and `score` call and falls back to defaults when no stored config exists, so a fresh checkout behaves like `local` until the user saves a choice. Pass `--model` explicitly when demonstrating or testing a different path; omit it when the saved config should win. Keep `--options` explicit in scripts: the implicit default of all non-archived branches is convenient interactively but can shift underfoot as branches are added or archived.

Placement and identity have three edge cases worth knowing. First, `--x` requires `--y` and vice versa; passing only one leaves placement to the parent anchor. The GUI equivalent is to call `canvasSetPosition` after creation rather than guessing coordinates up front. Second, thought updates are merge-preserving except for `body`, which is the only field that distinguishes omitted from explicitly empty. To clear a body from the CLI, pass `--body ""` with the flag present; to leave it alone, omit the flag entirely. Third, moving a thought with `--branch ""` (flag omitted or empty) clears branch membership rather than failing, which is the sanctioned way to pull a thought back to the main board before deletion or re-scoping.

Deletion is immediate and unscoped in the surfaces covered here: `canvasDeleteThought(id)` and `fabrik canvas thought delete --id ID` remove the node, while `canvasDeleteEdge(id)` and `fabrik canvas edge delete --id ID` remove a single link. Archiving from the side panel is the gentler alternative because it can include the subtree, close linked issues, and archive chats in one gesture. For branches, prefer `merge --rationale` over delete when the work mattered: the rationale becomes the audit trail for why the winner won, matching the `commitRationale` carried on branch status updates in the GUI. When scripting, request machine output explicitly where supported so `children`, `edges`, totals, and `Warnings` parse reliably instead of scraping the human-readable lines.

Sources: [gui/frontend/src/lib/api/canvas-board.ts:L179-L201](gui/frontend/src/lib/api/canvas-board.ts#L179-L201), [gui/frontend/src/lib/api/canvas-board.ts:L247-L293](gui/frontend/src/lib/api/canvas-board.ts#L247-L293), [gui/frontend/src/lib/api/canvas-board.ts:L295-L331](gui/frontend/src/lib/api/canvas-board.ts#L295-L331), [cli/cmd/fabrik/canvas_thoughts.go:L111-L169](cli/cmd/fabrik/canvas_thoughts.go#L111-L169), [cli/cmd/fabrik/canvas_decide.go:L107-L131](cli/cmd/fabrik/canvas_decide.go#L107-L131)
