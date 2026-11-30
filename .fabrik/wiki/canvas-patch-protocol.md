---
wiki_schema: 2
slug: canvas-patch-protocol
title: Patch Protocol
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/mcpserver/canvas_patch.go
    - cli/internal/mcpserver/canvas_patch_apply.go
    - gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Patch Protocol

This page covers how Thinking Canvas turns a proposed board change into a validated, placed, and reported write without overlapping nodes or half-applied batches. For the board model and thought lifecycle, see [Thinking Canvas](thinking-canvas.md). For everyday move, create, and organize actions, see [Using Thinking Canvas](using-thinking-canvas.md). For how proposals appear during streaming, see [Chat Streaming Sessions](chat-streaming-sessions.md). For provider setup behind assisted patches, see [Configuring Providers](configuring-providers.md).

## Overview

A canvas patch is a small batch of declarative operations — `create`, `split`, `merge`, `move`, `link`, `update`, `delete`, `branch`, `cluster`, `sort` — applied to one board in order. The user meets it in two places: as an agent-proposed card in the chat stream with **Apply to Canvas** and **Refine** buttons, and as the resulting board change where new nodes appear already spaced, moved nodes jump to explicit coordinates, and reorganized boards reflow to a grid or flow layout.

The verified entry point in the code read for this page is the MCP-service function `CanvasApplyPatch(ctx, boardID, events)`, fronted by `handleCanvasPatch` for the `canvas_patch` tool shape `{ board_id, events }`. Each input event is a `CanvasPatchEventIn{ Op, Payload, ClientEventID }`; each result is a `CanvasPatchOut{ Applied, Skipped }` where `Applied` carries per-op `Index`, `Op`, `ID`, and optional final `X`/`Y`, and `Skipped` carries `Index` and `Reason` for idempotent replays. The interactive proposal surface is `CanvasPatchProposalCard` with props `eventId`, `patchOp`, `label`, `body`, `rawPatchJSON`, `applied`, `disabled`, `onApply(rawPatchJSON, eventId)`, and `onRefine(prompt)`. No CLI command string, screen name beyond this card, or config key was verified in the three files read, so this page names only what those files prove.

In short: propose JSON, validate everything before writing anything, place through the store so coordinates never collide, then report what stuck and what was safely skipped.

Sources: [cli/internal/mcpserver/canvas_patch.go:L16-L46](cli/internal/mcpserver/canvas_patch.go#L16-L46), [cli/internal/mcpserver/canvas_patch.go:L57-L103](cli/internal/mcpserver/canvas_patch.go#L57-L103), [gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx:L13-L23](gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx#L13-L23)

## How it works

A patch travels from a proposal card to a planned, membership-checked, replay-aware sequential write. The server never trusts client coordinates as final except for an explicit `move`; creation goes through a placement hint and the store assigns the collision-free position.

```mermaid
flowchart TD
  A[CanvasPatchProposalCard] -->|rawPatchJSON, eventId| B[handleCanvasPatch]
  B --> C[CanvasApplyPatch]
  C --> D[buildPatchPlan]
  D --> E[checkPatchMembership]
  E --> F[scanAppliedClientEvents]
  F --> G[applyOnePatch]
  G --> H[applyCreatePatch]
  G --> I[canvasstore.PlaceThought]
  G --> J[canvasstore.SetPosition]
  G --> K[canvasthink.SplitThought]
  G --> L[canvasthink.MergeBranch]
  G --> M[canvasthink.ClusterThoughts]
  G --> N[canvasthink.SortBoard]
  H --> O[mergeClientEvent]
  G --> P[markThoughtClientEvent]
  C --> Q[CanvasPatchOut]
  Q --> R[CanvasAppliedItem]
  Q --> S[CanvasSkippedItem]
```

The lifecycle is four phases inside `CanvasApplyPatch`. First it trims and requires `board_id` and verifies the board exists via `canvasstore.GetBoard`; an empty event list returns an empty `Applied`/`Skipped` result immediately. Second `buildPatchPlan` normalizes each `Op` to lowercase, rejects unknown ops, requires a non-empty JSON-marshalable `Payload`, and runs `PatchEvent.Validate()`; it preserves the original index as `patchPlanItem{ idx, op, payload, eventID }` so later errors can say `event 2: ...`. Third it loops over the whole plan calling `checkPatchMembership` — title present for `create`, referenced thoughts and branches actually on this board, numeric `x`/`y` where required, valid `kind` values — and aborts with no writes if any check fails. Fourth it builds a `seen` set of already-applied `client_event_id` values with `scanAppliedClientEvents`, then applies one op at a time with `applyOnePatch`, appending to `Applied` or `Skipped` and marking the in-batch `seen` map so a duplicated ID later in the same batch also skips.

Data shapes stay deliberately loose on input and strict on output. Input payloads are `map[string]any` with tolerant aliases resolved by helpers like `patchStr(p, "thought_id", "thought")` or `patchStr(p, "winner_id", "winner", "winner_branch_id")`, while output is strongly typed: `CanvasAppliedItem` echoes the final row ID plus, only when the store returns a position, the resolved `X`/`Y`. The key design decision is validate-all-before-write-anything plus sequential apply with partial-result return: membership failures are all-or-nothing, but mid-apply failures return whatever `Applied` succeeded before the error with `event N` context, letting the caller retry or refine without guessing what stuck.

Sources: [cli/internal/mcpserver/canvas_patch.go:L48-L103](cli/internal/mcpserver/canvas_patch.go#L48-L103), [cli/internal/mcpserver/canvas_patch.go:L105-L143](cli/internal/mcpserver/canvas_patch.go#L105-L143), [cli/internal/mcpserver/canvas_patch_apply.go:L14-L94](cli/internal/mcpserver/canvas_patch_apply.go#L14-L94)

## Validation before anything is written

Validation is split into shape validation and board-membership validation, and both run before the first write. `buildPatchPlan` handles shape: it lowercases and trims `Op`, checks `op.Valid()` against the ten allowed verbs `create|split|merge|move|link|update|delete|branch|cluster|sort`, rejects empty or non-JSON payloads with `patch op "x" needs a JSON payload`, and delegates field-level rules to `PatchEvent.Validate()`. This catches malformed proposals early with an indexed error such as `event 0: invalid patch op "created"`.

`checkPatchMembership` then grounds every ID and enum against the target board. `requireThoughtOnBoard` loads each referenced thought with `canvasstore.GetThought` and rejects cross-board references with `thought <id> belongs to another board`; `requireBranchOnBoard` does the same for branches via `canvasstore.GetBranch`, with an `optional` flag so `create` and `update` can omit `branch_id` but `merge` cannot. Per-op rules are explicit: `create` needs a non-empty `title`, a normalizable `kind` via `NormalizeThoughtKind`, numeric `x`/`y` if present, and an on-board anchor if `parent_id`/`near_thought_id`/`after_thought_id` is given; `split` needs an on-board `thought_id` plus at least one decoded `parts[]` entry with title and kind; `move` needs an on-board thought plus numeric `x` and `y`; `link` needs `from` and `to` on-board thoughts plus a normalizable edge kind via `NormalizeEdgeKind`; `update` forbids empty-string titles and validates optional `kind`; `delete` just checks thought membership; `branch`/`cluster`/`sort` require `board_id` to match the target board, `branch` additionally needs `name`, and `sort` accepts only `grid|flow` via `normalizeSortModePatch` (empty defaults to `grid`).

| Op group | What is checked | Failure example |
|---|---|---|
| `create` | title, kind, optional anchor on board, numeric x/y, optional branch on board | `create needs a title` |
| `split` | thought on board, `parts` decodes, each part has title + kind | `split part 1 needs a title` |
| `merge` | `winner_id` + `loser_id` on board, `rationale` present | `merge rationale is required` |
| `move` | thought on board, numeric `x`/`y` | `move needs numeric x/y` |
| `link` | `from`/`to` on board, edge kind valid | `from and to are required` |
| `update` | thought on board, kind valid, title not blanked | `update title must not be empty` |
| `branch/cluster/sort` | payload `board_id` equals target, name/mode rules | `sort` mode must be `grid\|flow` |

Because the membership loop completes before `scanAppliedClientEvents` and the apply loop, a bad reference in event 4 prevents events 0–3 from writing, which is what keeps batches atomic at validation time.

Sources: [cli/internal/mcpserver/canvas_patch.go:L105-L126](cli/internal/mcpserver/canvas_patch.go#L105-L126), [cli/internal/mcpserver/canvas_patch.go:L194-L297](cli/internal/mcpserver/canvas_patch.go#L194-L297), [cli/internal/mcpserver/canvas_patch.go:L348-L383](cli/internal/mcpserver/canvas_patch.go#L348-L383)

## Idempotent replay with client event IDs

Retried streams and double-clicked **Apply** buttons must not duplicate nodes. That guarantee comes from `ClientEventID`, an optional opaque string per event that is persisted into thought metadata and consulted before each idempotent op.

Only `create`, `split`, and `move` are idempotent per `idempotentOp`; `update`, `link`, `delete`, `merge`, `branch`, `cluster`, and `sort` always re-execute because skipping them would hide intended state changes. `needsSeenScan` avoids a store read when no event both carries an ID and uses an idempotent op. When a scan is needed, `scanAppliedClientEvents` lists all thoughts on the board with `canvasstore.ListThoughts` and collects IDs via `metaClientEvents`, which reads both the singular `client_event_id` string and the plural `client_event_ids` string array from each thought's `MetaJSON`, trimming whitespace and ignoring malformed JSON.

During apply, `CanvasApplyPatch` checks `if p.eventID != "" && seen[p.eventID] && idempotentOp(p.op)` and emits `CanvasSkippedItem{ Index, Reason: "client_event_id \"abc\" already applied" }` instead of calling `applyOnePatch`. New IDs are recorded two ways: `applyCreatePatch` folds the ID into the new thought's `meta` via `mergeClientEvent`, which unmarshals the meta JSON (or starts from `{}`), sets `m["client_event_id"]`, and re-marshals; `split` and `move` stamp the existing thought afterwards via `markThoughtClientEvent`, which reloads the thought, merges the ID, and rewrites it with `UpdateThought` preserving branch, kind, title, body, and file refs. The in-memory `seen` map is also updated after each applied event, so a duplicated ID within the same batch skips on its second occurrence without another store scan.

Example input and output for a retried create:

```json
{ "board_id": "b-abc", "events": [{ "op": "create", "payload": { "title": "Retry-safe node", "kind": "idea" }, "client_event_id": "evt-001" }] }
```

```json
{ "applied": [{ "index": 0, "op": "create", "id": "ct-123", "x": 312, "y": 216 }], "skipped": [] }
```

A second submission with the same `evt-001` returns `{ "applied": [], "skipped": [{ "index": 0, "reason": "client_event_id \"evt-001\" already applied" }] }`.

Sources: [cli/internal/mcpserver/canvas_patch.go:L128-L192](cli/internal/mcpserver/canvas_patch.go#L128-L192), [cli/internal/mcpserver/canvas_patch.go:L82-L101](cli/internal/mcpserver/canvas_patch.go#L82-L101), [cli/internal/mcpserver/canvas_patch_apply.go:L200-L228](cli/internal/mcpserver/canvas_patch_apply.go#L200-L228)

## Collision-free placement

Node placement stays collision-free because the patch layer never writes coordinates directly for new nodes — it proposes a hint and lets `canvasstore.PlaceThought` choose the final position. `applyCreatePatch` builds a `PlacementHint{ AnchorThoughtID, PreferredX, PreferredY }` where the anchor comes from `parent_id`/`near_thought_id`/`after_thought_id` and the preferred coordinates are set only when both `x` and `y` parse as numbers via `patchFloat`. It first creates the thought with `CreateThought` (branch, kind, title, body, `file_refs`, `meta`), then calls `PlaceThought(boardID, thoughtID, hint)` and returns the resulting `Position`. The caller copies that resolved position into `CanvasAppliedItem.X/Y`, so the client learns where the node actually landed rather than assuming the hint was honored verbatim.

This yields three placement modes with different overlap behavior. Anchored or hinted creates delegate overlap avoidance to the store: an explicit `x`/`y` is a preference, not a forced cell, and the store can nudge to the nearest free slot while keeping the anchor relationship. Unhinted creates (no anchor, no coordinates) let the store pick a free region on its own. Explicit `move` is the exception — `applyOnePatch` for `PatchOpMove` reads numeric `x`/`y` and calls `canvasstore.SetPosition` directly, returning the stored position — because a move is an intentional relocation and should land exactly where asked. Whole-board `cluster` (`ClusterThoughts`) and `sort` (`SortBoard` with `mode` from the payload, defaulting to grid behavior in `normalizeSortModePatch`) relayout the board in one pass rather than placing nodes individually, which is how bulk overlap is resolved after many inserts.

| Path | Store call | Overlap rule |
|---|---|---|
| `create` with anchor and/or x/y | `CreateThought` then `PlaceThought` with `PlacementHint` | Hint is advisory; store returns collision-free `Position` echoed as `X`/`Y` |
| `create` with no hint | `PlaceThought` with empty anchor | Store selects a free region |
| `move` | `SetPosition(thought, x, y)` | Exact coordinates; caller intent wins |
| `cluster` / `sort` | `ClusterThoughts(board)` / `SortBoard(board, mode)` | Board-wide relayout (`grid` or `flow`) |
| `split` / `update` / `link` | `SplitThought`, `UpdateThought`, `CreateEdge` | Children and edits inherit or compute positions; no raw coordinate write in patch layer |

For implementers the takeaway is: always read back `applied[].x`/`applied[].y` after a `create`, never cache the requested `x`/`y` as truth, and use `sort` or `cluster` to heal a crowded region instead of issuing many manual `move` ops.

Sources: [cli/internal/mcpserver/canvas_patch_apply.go:L96-L135](cli/internal/mcpserver/canvas_patch_apply.go#L96-L135), [cli/internal/mcpserver/canvas_patch_apply.go:L43-L53](cli/internal/mcpserver/canvas_patch_apply.go#L43-L53), [cli/internal/mcpserver/canvas_patch_apply.go:L81-L90](cli/internal/mcpserver/canvas_patch_apply.go#L81-L90)

## Proposal card and human approval

Streaming agents do not write directly; they render a `CanvasPatchProposalCard` that shows what would happen and waits for a human to apply or refine it. The card receives `eventId` (used as `data-patch-event-id` for correlation), `patchOp` (pill badge, humanized by `opLabel` to `Patch · create` or fallback `Canvas Patch`), `label` (truncated title via `TruncateTip`), `body` (whitespace-preserving description, hidden when blank), and `rawPatchJSON` (the exact payload forwarded on apply). State flags `applied` and `disabled` drive the buttons: the primary button reads **Apply to Canvas** with icon `i-mdi-check-circle-outline` until success, then **Applied to Canvas** with `i-mdi-check` in `secondary` variant and disabled; `disabled` also blocks **Refine** while an apply is in flight.

| Component | Location | Responsibility |
|---|---|---|
| `CanvasPatchProposalCard` | `canvas-patch-proposal-card.tsx` | Render proposal, guard double-apply, forward apply/refine |
| `opLabel` | `canvas-patch-proposal-card.tsx` | Humanize op string for title and refine hint |
| `applyButtonIconClass` | `canvas-patch-proposal-card.tsx` | Swap apply icon after success |
| `EntityChip` | entity-links surface | Show created-entity link after apply |
| `Button`, `TruncateTip`, `Spinner` | shared UI primitives | Consistent actions, truncation, loading state |

Apply and refine follow distinct callbacks. `onApply(rawPatchJSON, eventId)` returns a promise of the created ID or `null`; the card sets an `applying` signal, shows a `Spinner`, ignores clicks while applying or when `applied` is already true, then parses a non-empty result with `parseEntityId` into an `AppEntityRef` shown as an `EntityChip`. A `createEffect` also derives the chip from `extractCreatedEntitiesFromText('canvas_patch', rawPatchJSON)` once `applied` flips true, so server-confirmed patches still link even if the callback returned null. `onRefine(prompt)` never writes; `handleRefine` builds `Refine "<label or opLabel>": ` from `label` or `patchOp` and hands it back to the chat input, letting the user steer the next proposal without touching the board.

Sources: [gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx:L41-L92](gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx#L41-L92), [gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx:L93-L149](gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx#L93-L149), [gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx:L25-L39](gui/frontend/src/components/agent-stream/canvas-patch-proposal-card.tsx#L25-L39)

## Edge cases and failure modes

Patches fail loudly with an event index so callers can fix and resubmit. An unknown op, empty payload, or `PatchEvent.Validate()` failure aborts in `buildPatchPlan` before any membership check; a cross-board thought, missing title, bad kind, non-numeric coordinate, or mismatched `board_id` aborts in `checkPatchMembership` with the full plan discarded and an empty `CanvasPatchOut`. Failures inside the apply loop are different: `applyOnePatch` errors return the accumulated `out` plus `event N: ...`, so earlier events in the batch may already be applied — callers should read `applied[].id` before retrying and reuse `client_event_id` values for the idempotent ops to make the retry safe.

Several aliases and tolerances reduce spurious failures but have sharp edges. Payload keys accept variants (`thought_id`/`thought`, `winner_id`/`winner`/`winner_branch_id`, `branch_id`/`branch`, `file_refs`/`files`/`refs`, `meta`/`meta_json`), ops are case-insensitive via lowercase normalization, and `sort` with no `mode` defaults to `grid`. Conversely `update` with `"title": ""` explicitly fails even though omitting `title` keeps the current value; `move` requires both `x` and `y` numeric, not just one; `merge` requires both branch IDs plus a `rationale`/`reason`; and `branch`/`cluster`/`sort` payloads must repeat the target `board_id` or they are rejected as mismatched. `decodeSplitParts` round-trips `parts` through JSON into `SplitPart` structs, so a malformed parts array fails with `invalid split parts` rather than creating a half-split thought.

For recovery, follow the result shape: on validation errors fix the indexed event and resubmit the whole batch (nothing was written); on mid-apply errors keep the returned `applied` IDs, fix the failed event, and resubmit only the remainder with the original `client_event_id` values so replayed creates, splits, and moves skip instead of duplicating.

Sources: [cli/internal/mcpserver/canvas_patch.go:L57-L103](cli/internal/mcpserver/canvas_patch.go#L57-L103), [cli/internal/mcpserver/canvas_patch.go:L299-L346](cli/internal/mcpserver/canvas_patch.go#L299-L346), [cli/internal/mcpserver/canvas_patch.go:L385-L398](cli/internal/mcpserver/canvas_patch.go#L385-L398)
