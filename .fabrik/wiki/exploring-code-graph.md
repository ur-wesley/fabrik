---
wiki_schema: 2
slug: exploring-code-graph
title: Exploring Code Graph
kind: topic
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - gui/frontend/src/features/lookup/graph-canvas.tsx
    - gui/frontend/src/features/lookup/lookup-columns.tsx
    - cli/internal/graph/context360.go
    - cli/internal/mcpserver/handlers_graph.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Exploring Code Graph

This page covers how to browse symbols and their dependencies with focused lookups and visual canvases: what you type, what you get back, and which views render the result. For the big picture of nodes, edges, and storage, see [Code Graph](code-graph.md). For how the index is built and refreshed, see [Graph Build Index](graph-build-index.md). For blast-radius and downstream change review, see [Context Impact Analysis](context-impact-analysis.md).

## Overview

Exploring starts from a symbol you already suspect is important: a function, type, method, file, or route handler. The fastest path is a depth-1 neighborhood read implemented by `DB.Context360`, documented in code as `graph context360 <symbol>`. For example:

```text
graph context360 "pkg.Server.Start"
```

That call returns the symbol row itself plus file siblings, top callers and callees, file imports, community membership, processes, and routes. It is deliberately depth-1 only, so you get an explainable page of context instead of a transitive flood. Adjacent explorations are exposed through the same read path: smart search by free-text query, symbol detail, caller and callee adjacency, path tracing between two symbols, route maps, rename impact lists, god-node lists, raw Cypher-style queries, change detection, build, and repo status. Each of those has a dedicated handler in the MCP layer: `handleGraphSmart`, `handleGraphContext360`, `handleGraphImpact`, `handleGraphTrace`, `handleGraphDetectChanges`, `handleGraphRename`, `handleGraphRouteMap`, `handleGraphCypher`, `handleGraphGodNodes`, `handleGraphBuild`, and `handleGraphStatus`.

Every read takes the same budgeting envelope. The shared input shape is `Budget`, `Nodes`, and `ProjectPath`, with per-operation extras such as `Query`, `Symbol`, `From` and `To`, `Via`, `Ref`, `Framework`, `Top`, `Limit`, `Depth`, `Snip`, and `IncludeGods`. In JSON form those appear as `budget`, `nodes`, `project_path`, `query`, `symbol`, `from`, `to`, `via`, `ref`, `framework`, `top`, `limit`, `depth`, `snip`, and `include_gods`. `Budget` bounds total response bytes, `Nodes` bounds returned node count, `ProjectPath` selects which repository database to open, and `Snip` opts into source snippets for the kept nodes.

In the GUI you meet results in two places. Tabular results use compact helpers for node titles, subtitles, signatures, and edge endpoints. Visual results use `GraphCanvas`, an interactive canvas with cluster and full-graph views, a toolbar, hover overlays, zoom controls, focus-selected, fit, and a force-layout refine action. When no nodes are loaded, the canvas shows a compact `EmptyState` titled `Build or load the repo graph to explore.` rather than an empty viewport. Selection is always by node id through `onSelect(id: string)`, so table rows and canvas nodes stay in sync.

| Exploration entry | Where you meet it | Input shape |
|---|---|---|
| Focused symbol neighborhood | `graph context360 <symbol>`, `handleGraphContext360` | `Symbol`, `Snip`, `Budget`, `Nodes`, `ProjectPath` |
| Free-text symbol search | `handleGraphSmart` | `Query`, `Snip`, `Budget`, `Nodes`, `ProjectPath` |
| Caller and callee impact | `handleGraphImpact` | `Symbol`, `Depth`, `Budget`, `Nodes`, `ProjectPath` |
| Path between symbols | `handleGraphTrace` | `From`, `To`, `Via`, `Budget`, `Nodes`, `ProjectPath` |
| Tabular node and edge lists | lookup column helpers | `CompactNode`, `EdgeTuple` |
| Visual cluster and full graph | `GraphCanvas`, toolbar, overlays | `nodes`, `edges`, `groups`, `communities`, `highlightIds`, `selectedId` |

Sources: [cli/internal/graph/context360.go:L9-L48](cli/internal/graph/context360.go#L9-L48), [cli/internal/mcpserver/handlers_graph.go:L10-L52](cli/internal/mcpserver/handlers_graph.go#L10-L52), [gui/frontend/src/features/lookup/graph-canvas.tsx:L21-L46](gui/frontend/src/features/lookup/graph-canvas.tsx#L21-L46)

## How it works

The backend read and the frontend render are deliberately decoupled. The backend produces small, budgeted `CompactNode` and edge-tuple payloads; the frontend decides whether to show them as tables, columns, clusters, or a full-graph canvas. The `context360` path is the clearest example of that contract.

```mermaid
graph TD
  A["handleGraphContext360"] --> B["DB.Context360"]
  B --> C["resolveSymbolID"]
  B --> D["loadNode"]
  B --> E["loadContext360Extra"]
  E --> F["loadContext360Siblings"]
  E --> G["loadContext360Adj"]
  E --> H["loadContext360Imports"]
  E --> I["loadContext360Routes"]
  B --> J["trimContext360Nodes"]
  B --> K["filterContext360Edges"]
  B --> L["collectSnippets"]
  B --> M["C360Result"]
  M --> N["GraphCanvas"]
  M --> O["compactTitle / compactSubtitle / edgeSrc / edgeDst"]
  N --> P["useGraphCanvasRuntime"]
```

`DB.Context360` runs a fixed lifecycle. It normalizes `Budget` and `Nodes` with `NormReadOpts`, rejects reads when the index is missing via `requireIndexed`, refreshes stale data with `RefreshStale`, and only then resolves the requested symbol string to an internal node id with `resolveSymbolID`. The resolved id is loaded as a full `Node` with `loadNode`, which becomes `C360Result.Symbol`.

`loadContext360Extra` fans out to the neighborhood loaders. `loadContext360Siblings` selects all non-file nodes with the same `path`, ordered by `id`, and drops the center node itself so `File` means true siblings. `loadContext360Adj` selects all edges where the center is either `src` or `dst`, records every edge for later filtering, classifies the opposite endpoint as caller or callee with `context360OtherNode`, looks up PageRank with `nodePR`, sorts each side by PageRank descending with a stable id tiebreak in `sortContext360Adj`, and keeps only the top 10 of each side as `CompactNode` values via `compactAdjNodes`. Only `calls`, `references`, and `member` edges count as outgoing callees; any incoming edge counts as a caller. `loadContext360Imports` reads `imports` edges from the synthetic `file:<path>` source. `loadContext360Routes` reads `method`, `path_pattern`, and `framework` rows where the center symbol is the handler. Community, processes, and routes are attached in the same step, so one round trip yields file context, structural context, ownership context, and runtime context together.

Trimming happens after collection, not during. `trimContext360Nodes` builds candidate rows for the center node plus all file, caller, and callee neighbors, scores the center at `1e18` so it can never be dropped, scores everyone else by PageRank, estimates each row as `len(sig) + 64` bytes, and calls `TrimNodes` with the caller budget. Only kept ids survive; the output is de-duplicated and sorted with the center first, then by id. `filterContext360Edges` then drops any edge whose endpoints did not survive trimming, and sorts the survivors by `src`, `dst`, and `kind`. If `Snip` is set, `collectSnippets` loads a code snippet per kept node with `snippetForNode`. The result also carries `StaleWarn` from `staleFlag` and a `TrimBudget` receipt, and the read is recorded with `logRead` under the name `context360`.

The MCP layer in `handlers_graph.go` is a thin open-query-close wrapper around that core. Each `handleGraph*` opens the graph database for `project_path`, converts nullable JSON pointers into a `ReadOpts` with `intVal`, `strVal`, and `boolVal`, calls the matching `DB` method, defers close, and returns the typed result such as `SmartResult`, `C360Result`, `ImpactResult`, `TraceResult`, or `CypherResult`. The Cypher handler adds one parity rule: when `limit` is absent it defaults to `50` before delegating to `db.Cypher`, while an explicit limit, even zero, passes through to the subset parser that applies minimum-of-query-limit-and-flag semantics.

Sources: [cli/internal/graph/context360.go:L50-L130](cli/internal/graph/context360.go#L50-L130), [cli/internal/graph/context360.go:L211-L287](cli/internal/graph/context360.go#L211-L287), [cli/internal/mcpserver/handlers_graph.go:L100-L140](cli/internal/mcpserver/handlers_graph.go#L100-L140)

## Symbol lookup tables and dependency columns

Not every exploration needs a canvas. Lookup tables answer how do I explore symbols and dependencies when you want to scan names, files, signatures, and edge kinds quickly. The helpers in `lookup-columns.tsx` define that tabular contract over two shared shapes: `CompactNode` for symbols and `EdgeTuple` for dependencies.

`compactTitle` returns the node id verbatim, so table titles are stable symbol identities rather than display nicknames. `compactSubtitle` returns `path:line` when a path exists and falls back to the id when `path` is empty, which keeps file-less or synthetic nodes readable. `compactSig` returns the truncated signature string or an empty string, so signature columns never render null or undefined. On the edge side, `edgeSrc` reads tuple slot `0`, `edgeDst` reads slot `1`, `edgeKind` reads slot `2` with empty-string fallbacks, and `edgeLabel` currently renders the edge kind. That means a dependency row is always source, destination, and relationship in three predictable slots.

`SmartColumn` and `NodeColumn` both carry a `label` plus a read-only `nodes` list. They are grouping primitives: a smart search can return labeled columns such as exact matches, prefix matches, or related community members, while a symbol detail can group file siblings separately from callers and callees. The canvas consumes the same `CompactNode` and `EdgeTuple` arrays, so switching from table to canvas never re-resolves symbols; it only changes rendering.

In practice, use tables when you are hunting: search for a substring, scan `compactSubtitle` for the right file and line, check `compactSig` to disambiguate overloads, then follow `edgeSrc` and `edgeDst` to step one hop. Use the `context360` result when you have already chosen a center and want its curated neighborhood: `File` for siblings in the same file, `Callers` and `Callees` for the top-10 PageRank-ranked neighbors on each side, and `Imports` for the file-level dependencies of the owning path.

| Component | Location | Responsibility |
|---|---|---|
| `compactTitle`, `compactSubtitle`, `compactSig` | `gui/frontend/src/features/lookup/lookup-columns.tsx` | Render stable node identity, file location, and signature |
| `edgeSrc`, `edgeDst`, `edgeKind`, `edgeLabel` | `gui/frontend/src/features/lookup/lookup-columns.tsx` | Read edge-tuple slots for source, destination, and relationship |
| `SmartColumn`, `NodeColumn` | `gui/frontend/src/features/lookup/lookup-columns.tsx` | Group node lists under a label for search and detail views |
| `handleGraphSmart`, `handleGraphContext360` | `cli/internal/mcpserver/handlers_graph.go` | Serve table-ready `CompactNode` and edge payloads over budgeted reads |

Sources: [gui/frontend/src/features/lookup/lookup-columns.tsx:L1-L32](gui/frontend/src/features/lookup/lookup-columns.tsx#L1-L32), [cli/internal/graph/context360.go:L70-L90](cli/internal/graph/context360.go#L70-L90), [cli/internal/mcpserver/handlers_graph.go:L30-L44](cli/internal/mcpserver/handlers_graph.go#L30-L44)

## Budgets, trimming, snippets, and query controls

Large codebases make unbounded graph reads unusable, so every exploration input carries budget controls. Understanding them is the difference between a fast focused answer and a truncated dump.

`Budget` is a byte budget and `Nodes` is a node-count cap. Both flow through `graphReadIn.opts` and the per-operation input structs into `graph.ReadOpts`, then into `NormReadOpts` inside each `DB` method. `trimContext360Nodes` shows the intended semantics: estimate bytes per candidate, keep the highest PageRank candidates that fit both caps, always keep the center symbol, and return how much budget was consumed as `TrimBudget`. `filterContext360Edges` enforces referential closure afterward: no dangling edges to nodes that were trimmed away.

| JSON key | Go field | Meaning and behavior |
|---|---|---|
| `query` | `graphSmartIn.Query`, `graphCypherIn.Query` | Free-text search string or subset query string |
| `symbol` | `graphSymbolIn.Symbol`, `graphImpactIn.Symbol`, `graphRenameIn.Symbol` | Center symbol identity resolved with `resolveSymbolID` |
| `from`, `to`, `via` | `graphTraceIn.From`, `graphTraceIn.To`, `graphTraceIn.Via` | Trace endpoints and optional intermediate constraint |
| `depth` | `graphImpactIn.Depth` | How many hops impact analysis may expand |
| `limit` | `graphCypherIn.Limit` | Row cap for subset queries; defaults to `50` when absent |
| `top` | `graphGodsIn.Top` | How many god nodes to return by centrality |
| `framework` | `graphRouteMapIn.Framework` | Optional route-map filter such as a web framework name |
| `ref` | `graphDetectIn.Ref` | Optional revision or reference for change detection |
| `include_gods` | `graphRenameIn.IncludeGods` | Whether rename analysis includes high-degree god nodes |
| `snip` | `graphSmartIn.Snip`, `graphSymbolIn.Snip` | When true, attach `Snippets` keyed by node id |
| `budget`, `nodes` | `graphReadIn.Budget`, `graphReadIn.Nodes` | Byte and count caps applied by `TrimNodes` |
| `project_path` | `graphReadIn.ProjectPath` | Selects which repository database `openGraphDB` opens |

`Snip` deserves special care. It is off by default because snippets multiply payload size. When enabled, `Context360` calls `collectSnippets` only for nodes that survived trimming, keyed by node id with `snippetForNode`. That ordering matters: you never pay snippet bytes for nodes that trimming would have dropped anyway. The Cypher `limit` rule is the other sharp edge. An omitted limit becomes `50` for CLI parity, but an explicit `0` is honored and passed through, so clients that want count-only or empty-probe behavior must send the field explicitly rather than omitting it.

`ProjectPath` is the multi-repo control. Every MCP handler resolves it with `strVal` and passes it to `openGraphDB`. Omit it when the server already knows the active project; set it when tooling drives several checkouts from one client. `StaleWarn` and the `TrimBudget` receipt travel back in the result so callers can decide whether to rebuild, widen the budget, or accept a top-10 PageRank slice for callers and callees.

Sources: [cli/internal/mcpserver/handlers_graph.go:L10-L28](cli/internal/mcpserver/handlers_graph.go#L10-L28), [cli/internal/mcpserver/handlers_graph.go:L85-L98](cli/internal/mcpserver/handlers_graph.go#L85-L98), [cli/internal/mcpserver/handlers_graph.go:L198-L217](cli/internal/mcpserver/handlers_graph.go#L198-L217)

## GUI canvas views and interaction states

Which GUI views render graph results comes down to one component with three visual modes: `GraphCanvas`. It receives `nodes`, `edges`, `groups`, and optional `communities`, plus `layoutSeeds` for stable placement, `highlightIds` for emphasis, `selectedId` for current selection, `fullBleed` for layout, and `onSelect` for click-through. All interactive behavior is delegated to `useGraphCanvasRuntime`, which exposes the state the toolbar and overlays render.

The toolbar shows `renderedCount`, `viewMode`, `layoutNote`, `focusedClusterLabel`, `hasClusters`, `canRefine`, and `refining`. Its actions are `handleBackToClusters`, `handleToggleFullGraph`, `runRefine`, and `resetView`. The typical journey is clusters first, then drill in: the canvas compresses outliers and groups dense neighborhoods into supernodes or community clusters, the toolbar labels the focused cluster, and `BackToClusters` returns to the overview. `ToggleFullGraph` expands to every kept node and edge when you need the uncompressed picture. Overlays add hover detail with `hoveredInfo`, plus `zoomIn`, `zoomOut`, `handleFocusSelected`, and `resetView`, guarded by `canFocusSelected` so focus actions only enable when a selection exists.

Layout refinement is the most constrained action. The canvas computes a refine reason from `renderedCount` against `GRAPH_CANVAS_REFINE_LIMIT`: under `5,000` nodes it offers force-layout refinement, at or above that count it explains that refinement supports under `5,000` nodes and directs you to use clusters or click a cluster first. That message appears as the disabled reason on the refine control, so large-repo users learn the intended workflow without hitting a freeze. The container itself is an accessible application region labeled `Code graph canvas`, sized at `min(70vh,560px)` by default or `flex-1` when `fullBleed` is true, with a minimum height of `260px`.

Selection and highlight are id-based, not index-based. `highlightIds` marks result sets such as callers, callees, or trace paths without changing selection; `selectedId` marks the single focused node; `onSelect` reports clicks upward by id so side panels, tables, and detail loaders can fetch `context360` for exactly that symbol. `layoutSeeds` pins repeat visits to stable coordinates, which prevents the disorientation of a new random layout on every query.

| Component | Location | Responsibility |
|---|---|---|
| `GraphCanvas` | `gui/frontend/src/features/lookup/graph-canvas.tsx` | Own layout shell, empty state, canvas mount, toolbar and overlay wiring |
| `GraphCanvasToolbar` | `gui/frontend/src/features/lookup/graph-canvas.tsx` | Render counts, view mode, cluster label, back, full-graph, refine, and fit |
| `GraphCanvasOverlays` | `gui/frontend/src/features/lookup/graph-canvas.tsx` | Render hover info, zoom, focus-selected, and reset controls |
| `useGraphCanvasRuntime` | `gui/frontend/src/features/lookup/graph-canvas.tsx` | Provide view mode, counts, refine gating, and viewport handlers |
| `EmptyState` | `gui/frontend/src/features/lookup/graph-canvas.tsx` | Explain unbuilt or unloaded graph with a compact prompt |

Sources: [gui/frontend/src/features/lookup/graph-canvas.tsx:L36-L73](gui/frontend/src/features/lookup/graph-canvas.tsx#L36-L73), [gui/frontend/src/features/lookup/graph-canvas.tsx:L74-L109](gui/frontend/src/features/lookup/graph-canvas.tsx#L74-L109)

## Empty graphs, stale indexes, and large results

Exploration fails gracefully when the index is missing, stale, or simply too large for one screen. Each case has a visible signal; learning them saves repeated rebuilds.

When no nodes are present, `GraphCanvas` does not mount an empty viewport. Its `Show` guard on `props.nodes.length` renders a compact `EmptyState` with the title `Build or load the repo graph to explore.` That is your cue to run a build or status check first: `handleGraphBuild` invokes `db.Build`, while `handleGraphStatus` calls `RepoStatus` for the `project_path`. Tables behave the same way conceptually: zero `CompactNode` values means no resolved symbols, not a rendering bug.

When the index exists but the working tree moved on, `DB.Context360` sets `StaleWarn` via `staleFlag` after attempting `RefreshStale`. A stale warning alongside otherwise good results means the neighborhood is readable but may miss the newest siblings, callers, or routes; rebuild or refresh before making rename or deletion decisions. When results feel incomplete for a different reason, check the trim receipt. If callers stop at 10, that is not a bug: `compactAdjNodes` caps each side at 10 after PageRank sorting, and `trimContext360Nodes` may drop lower-ranked file siblings to fit `budget` and `nodes`. Widen `nodes`, raise `budget`, or set `snip` to false to keep more structural neighbors in the same byte budget.

For canvas overload, follow the refine gate. If refinement is disabled with the `5,000`-node message, stay in cluster view, click the cluster that contains your symbol, and refine only that focused subgraph. Use `highlightIds` to mark the trace or impact set instead of expanding the full graph, and use `selectedId` plus `handleFocusSelected` to center the current symbol without re-laying out everything. For query overload in subset reads, remember the Cypher default: an absent `limit` returns up to `50` rows, so paginate or narrow `query` rather than assuming the result is exhaustive.

Sources: [gui/frontend/src/features/lookup/graph-canvas.tsx:L48-L82](gui/frontend/src/features/lookup/graph-canvas.tsx#L48-L82), [cli/internal/graph/context360.go:L157-L190](cli/internal/graph/context360.go#L157-L190), [cli/internal/mcpserver/handlers_graph.go:L233-L252](cli/internal/mcpserver/handlers_graph.go#L233-L252)
