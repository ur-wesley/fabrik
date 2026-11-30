---
wiki_schema: 2
slug: context-impact-analysis
title: Context Impact Analysis
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/graph/context360.go
    - cli/internal/graph/community.go
    - cli/internal/graph/cypher.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Context Impact Analysis

This page explains how to assess blast radius before editing `fabrik` code: what `context360` bundles around one symbol, and how precomputed communities plus targeted Cypher-lite queries reveal who calls what and what else will move. For how the graph itself is built and refreshed, see [Graph Build Index](graph-build-index.md). For day-to-day lookup and navigation, see [Exploring Code Graph](exploring-code-graph.md); for the parent model, see [Code Graph](code-graph.md).

## Overview

When you are about to rename, delete, or refactor a function, method, file, or route handler, you want one question answered first: if I touch this, what else feels it? Impact analysis in `fabrik` answers that with two CLI-verified entry points. The first is a fixed neighbourhood bundle:

```sh
fabrik graph context360 HandleRequest
fabrik graph context360 cli/internal/graph.DB.Context360
```

The comment on the implementation names it `graph context360 <symbol>` and notes it replaces the older `context`/`explain` commands. Given one symbol, it returns the symbol row itself plus file siblings, the top callers and callees, file imports, community membership, owning processes, and HTTP routes, all trimmed to depth 1. It is the fastest way to see direct blast radius without writing a query.

The second is an ad-hoc, read-only graph query:

```sh
fabrik graph cypher "MATCH (a)-[:calls]->(b) RETURN a, b"
fabrik graph cypher "MATCH (a:func)-[:calls]->(b:func) RETURN a, b LIMIT 50"
```

The comment on the implementation names it `graph cypher <query>`. It implements a small Cypher-lite subset for `MATCH ... RETURN ...` with optional `WHERE` prefix filters. Use it when `context360` is too narrow: for example, list every caller of every function in one directory, or every `calls` edge into one handler, without opening each file.

Both paths enforce the same safety rails verified in the code read for this page: they call `requireIndexed` first so they fail instead of answering from an empty graph, call `RefreshStale` so a stale index is refreshed before the read, record the read with `logRead`, and surface a `StaleWarn` flag when the underlying data may be out of date. `context360` additionally honours a token/node budget and an opt-in snippet switch (`Snip` in `ReadOpts`): when set, the result includes source snippets per kept node via `collectSnippets`; when unset, it returns only compact metadata. No GUI screens, MCP tools, or config keys are referenced by the three files that implement this feature; everything below is CLI plus result shapes (`C360Result`, `C360Extra`, `CypherResult`) that callers render.

| Command | Example | What you get |
|---|---|---|
| `graph context360 <symbol>` | `fabrik graph context360 HandleRequest` | Symbol + siblings + top-10 callers/callees + imports + community + processes + routes, depth-1 only |
| `graph cypher <query>` | `fabrik graph cypher "MATCH (a)-[:calls]->(b) RETURN a, b"` | Projected rows plus compact nodes and edge tuples for exactly the pattern you asked for |

Sources: [cli/internal/graph/context360.go:L12-L48](cli/internal/graph/context360.go#L12-L48), [cli/internal/graph/cypher.go:L13-L47](cli/internal/graph/cypher.go#L13-L47), [cli/internal/graph/context360.go:L279-L287](cli/internal/graph/context360.go#L279-L287)

## How it works

`context360`, communities, and Cypher-lite are three views over the same `nodes` and `edges` tables. Communities are precomputed at index time and stored as `nodes.community` plus a `communities` row with `label`, `size`, `cohesion`, and `godnode_id`. `context360` assembles a depth-1 neighbourhood at read time and trims it to budget. Cypher-lite matches node patterns, joins them over one edge hop, filters, and projects, without mutating anything.

```mermaid
flowchart TD
  Context360["DB.Context360"]
  loadContext360Extra["DB.loadContext360Extra"]
  loadContext360Siblings["DB.loadContext360Siblings"]
  loadContext360Adj["DB.loadContext360Adj"]
  compactAdjNodes["DB.compactAdjNodes"]
  trimContext360Nodes["DB.trimContext360Nodes"]
  filterContext360Edges["filterContext360Edges"]
  collectSnippets["DB.collectSnippets"]
  detectCommunities["DB.detectCommunities"]
  buildFinalCommunities["buildFinalCommunities"]
  Cypher["DB.Cypher"]
  matchCypherPairs["DB.matchCypherPairs"]
  joinCypherEdgePairs["DB.joinCypherEdgePairs"]
  projectCypherRows["projectCypherRows"]
  cypherMatchNodes["DB.cypherMatchNodes"]

  Context360 --> loadContext360Extra
  loadContext360Extra --> loadContext360Siblings
  loadContext360Extra --> loadContext360Adj
  loadContext360Adj --> compactAdjNodes
  Context360 --> trimContext360Nodes
  Context360 --> filterContext360Edges
  Context360 --> collectSnippets
  detectCommunities --> buildFinalCommunities
  loadContext360Extra --> communityInfo
  Cypher --> matchCypherPairs
  matchCypherPairs --> cypherMatchNodes
  matchCypherPairs --> joinCypherEdgePairs
  Cypher --> projectCypherRows
```

A `Context360` call follows a fixed lifecycle. It normalises `Budget` and `Nodes` through `NormReadOpts`, rejects unindexed graphs, refreshes stale data, and resolves the user-typed symbol to a canonical node id via `resolveSymbolID`. It then loads the full `Node` row for that id with `loadNode`, gathers extras with `loadContext360Extra`, trims the candidate node list with `trimContext360Nodes`, drops edges whose endpoints did not survive trimming with `filterContext360Edges`, optionally attaches snippets, stamps `StaleWarn`, and packs `C360Result{Symbol, Nodes, Edges, Extra, Budget}`. Every edge scanned comes from one query: `SELECT src, dst, kind, confidence, weight, candidates, line FROM edges WHERE src = ? OR dst = ?`. The split into callers versus callees happens in memory: if `e.Dst == sid` the other endpoint is a caller; if `e.Src == sid` and `e.Kind` is one of `calls`, `references`, or `member` the other endpoint is a callee, decided by `context360OtherNode`. That hard-coded triple is a deliberate design decision: `contains` or `imports` edges do not make something a callee in the behavioural sense, so they are excluded from the caller/callee lists even though they remain visible as siblings or imports.

Siblings, imports, routes, and community fill out the remaining axes. `loadContext360Siblings` selects `id, kind, path, line, signature FROM nodes WHERE path = ? AND kind != 'file' ORDER BY id` and drops the focal `sid` itself, so you see every other symbol defined in the same file with a truncated signature (`cn.Sig` via `truncSig`). `loadContext360Imports` resolves `file:<path>` as a synthetic source id and selects `dst FROM edges WHERE src = ? AND kind = 'imports' ORDER BY dst`. `loadContext360Routes` selects `method, path_pattern, framework FROM routes WHERE handler_id = ? ORDER BY path_pattern, method`, which is how you discover that changing a handler also changes `GET /api/items` in a given framework. `loadContext360Extra` appends `procsForNode` results and `communityInfo` for the node's stored community id, so operational and architectural blast radius travel with the code neighbourhood.

Sources: [cli/internal/graph/context360.go:L50-L68](cli/internal/graph/context360.go#L50-L68), [cli/internal/graph/context360.go:L98-L130](cli/internal/graph/context360.go#L98-L130), [cli/internal/graph/context360.go:L211-L254](cli/internal/graph/context360.go#L211-L254), [cli/internal/graph/community.go:L43-L58](cli/internal/graph/community.go#L43-L58)

## Communities: precomputed blast-radius neighbourhoods

Communities answer a different question than `context360`: not who directly touches this symbol, but which cluster of symbols moves together. `detectCommunities` runs at index time over rank-flow edges with fixed weights defined in `communityFlowKinds`: `calls` 1.0, `imports` 1.0, `references` 1.0, `member` 1.0, `contains` 0.25, `inherits` 0.75, `implements` 0.75. The loader `loadCommunityNodes` reads `id, name, kind, path, pagerank, godnode FROM nodes ORDER BY id` into `nodeCommInfo{name, kind, path, pr, god}` keyed by id, counting every `kind != 'file'` row toward `totalSymbols`. `louvainGraph` then loads `src, dst, kind, weight FROM edges WHERE kind IN (...)` for just those seven kinds, multiplies the stored weight by the kind weight (falling back to the kind weight when the stored weight is non-positive), and inserts it as an undirected edge via `cg.addEdge`. Single-level Louvain with modularity optimisation produces the initial partition via `louvainMultilevel`.

Three post-passes make the result usable for impact review. First, any community holding more than 25% of all symbols is split by re-running Louvain on its induced subgraph (`splitOversize`), which prevents one giant utility cluster from swallowing the whole codebase. Second, `attachOrphanSymbols` re-attaches lone symbols: if a partition holds exactly one non-file symbol and a `contains` edge maps that symbol to a file in a different partition, the symbol is moved to the file's partition and partitions are renumbered. Third, `buildFinalCommunities` groups ids by partition, sorts members, computes `communityCohesion`, picks leaders with `communityLeaders`, labels with `communityLabel`, and disambiguates duplicates with `disambiguateCommunityLabels` before persisting with `persistCommunities`, which rewrites `nodes.community` and replaces the `communities` table inside one transaction (`UPDATE nodes SET community = ? WHERE id = ?`, `DELETE FROM communities`, then `INSERT INTO communities (id, label, size, cohesion, godnode_id)`).

Cohesion, leaders, and labels are where blast-radius intuition comes from. `communityCohesion` sums internal versus external adjacency weight (counting each undirected pair once by halving the double-stored adjacency and adding self-loops twice) and returns `internal / (internal + external)`, or `0` when isolated. A cohesion near 1.0 means the cluster is self-contained: changing a member is unlikely to ripple outward. A low cohesion with many external edges means the opposite. `communityLeaders` picks `best` as the member with highest `pr` (breaking ties by smallest id) and `god` as the highest-`pr` member flagged `god == 1` in `nodeCommInfo`, so `finCommunity{members, label, cohesion, god}` records both the most central symbol (`name`, `kind`, `path`, `pr`) and the risky hub (`god` string) if one exists. Labels combine geography and hub: `dominantDir` counts the parent directory of every non-file member path and picks the most common (lexicographically smallest on ties), `shortDirLabel` strips noise segments like `src`, `internal`, `lib`, `pkg`, `app`, `features`, `components`, `modules`, `utils`, `helpers`, `shared` and keeps the last two meaningful segments, and `communityLabel` returns `short · hub` when the hub name `isDistinctiveHub` (longer than two runes and not in the `genericHubNames` stop-list containing `get`, `set`, `handler`, `config`, `error`, `index`, and dozens more) and differs from the directory, otherwise just the directory or hub. If two clusters collide on a label, `disambiguateCommunityLabels` appends the next-best distinctive symbol via `bestDistinctiveSymbol` (highest-`pr` non-file distinctive name) or a `#2`, `#3` suffix, guaranteeing unique, human-scannable neighbourhood names like `graph · Context360`.

| Component | Location | Responsibility |
|---|---|---|
| `nodeCommInfo` | `cli/internal/graph/community.go` | Per-node `name`, `kind`, `path`, `pr`, `god` snapshot used for weighting, leadership, and labelling |
| `finCommunity` | `cli/internal/graph/community.go` | Final cluster `members`, `label`, `cohesion`, `god` persisted to `communities` |
| `detectCommunities` | `cli/internal/graph/community.go` | Louvain + oversize split + orphan attach + persist pipeline |
| `communityCohesion` / `communityLeaders` | `cli/internal/graph/community.go` | Containment score and central/risky-hub election |

Sources: [cli/internal/graph/community.go:L11-L24](cli/internal/graph/community.go#L11-L24), [cli/internal/graph/community.go:L85-L112](cli/internal/graph/community.go#L85-L112), [cli/internal/graph/community.go:L147-L186](cli/internal/graph/community.go#L147-L186), [cli/internal/graph/community.go:L320-L353](cli/internal/graph/community.go#L320-L353), [cli/internal/graph/community.go:L401-L414](cli/internal/graph/community.go#L401-L414)

## Cypher-lite: targeted impact queries

When the fixed `context360` neighbourhood is not enough, Cypher-lite lets you state the impact pattern explicitly. `Cypher` parses the query string with `parseCypherLite(query, limit)`, binds node patterns with `matchCypherPairs`, projects rows with `projectCypherRows`, hydrates compact nodes, and returns `CypherResult{Nodes, Edges, Extra{Query, Rows, Limit, StaleWarn}, Budget}` with `UsedEst: len(rows) * 16`. The supported shape verified in this code is `MATCH (a[:Kind] ...)-[:edge]->(b[:Kind] ...) RETURN a, b` with an optional `WHERE` conjunction and `LIMIT`. Single-node `MATCH (a:func) RETURN a` also works: when `hasB` is false, each matched `a` id becomes its own `cypherPair{a}` with no edge.

Node matching is deliberately narrow and predictable. `cypherMatchNodes` builds `SELECT id FROM nodes WHERE 1=1` plus `AND kind = ?` (lowercased, skipped when the pattern is empty or `node`), `AND id = ?`, and `AND name = ?`, ordered by `id`. That means you can filter by exact symbol name or node kind, but not by substring or path prefix at match time; substring work belongs in `WHERE`. Edge joining is directional and kind-checked in `joinCypherEdgePairs`: for each `a` id it scans `SELECT src, dst, kind, confidence, weight, candidates, line FROM edges WHERE src = ?` and keeps the edge only when it matches the requested `edgeKind` (or any kind when the pattern uses `*`) and `e.Dst` is a member of the precomputed `b` set. Each kept join becomes `cypherPair{a, b, e}` where `a` and `b` are string node ids and `e` is a pointer to a copied `Edge`. When the pattern has two node variables but no edge (`p.edge == ""`), the engine falls back to a Cartesian product, but aborts and returns no pairs when `len(aIDs) * len(bIDs) > 400`, a guard against accidental cross joins over the whole graph.

Projection and filtering are where row-level blast radius is decided. `projectCypherRows` iterates pairs in order, builds `row[var] = id` for each variable in `p.ret`, rejects unknown `RETURN` variables with an `unsupported cypher subset` error, applies `cypherWhereOK(p.where, row)` before appending, accumulates the distinct `nodeSet` and `edgeList`, and stops once `len(out) >= p.limit`. `cypherWhereOK` supports only `AND` conjunctions of `var.prop = "lit"` or `var.prop CONTAINS "lit"` over `id`/`name`/`kind`/`path` shapes: it splits on `AND`, handles `CONTAINS` by checking `strings.Contains(cypherProp(row, lhs), lit)` after stripping surrounding single or double quotes, handles `=` by exact string equality, and rejects anything else by returning false. `cypherProp` resolves the left-hand side by splitting on the first `.` and looking up the variable's bound id in the row, so `WHERE a.name CONTAINS "Handle" AND b.kind = "func"` filters the already-joined pairs rather than pushing down into SQL. Practical impact recipes follow directly: all callers of one handler via `MATCH (a)-[:calls]->(b) RETURN a, b` plus a `WHERE b.name = "HandleRequest"` filter, all `imports` edges out of one area, or all `implements` edges that would break if an interface changes. The returned `Nodes` are `CompactNode` rows hydrated via `loadNode` in sorted id order, and `Edges` are `edgeTuples` in `src, dst, kind` order, so callers can render without extra lookups.

Sources: [cli/internal/graph/cypher.go:L49-L53](cli/internal/graph/cypher.go#L49-L53), [cli/internal/graph/cypher.go:L80-L143](cli/internal/graph/cypher.go#L80-L143), [cli/internal/graph/cypher.go:L145-L181](cli/internal/graph/cypher.go#L145-L181), [cli/internal/graph/cypher.go:L183-L250](cli/internal/graph/cypher.go#L183-L250)

## Trimming, ranking, and edge cases

Both read paths trim, but they trim differently, and the difference matters when you judge completeness. `context360` ranks by importance and then cuts to budget; Cypher-lite preserves match order and cuts to `LIMIT`. Understanding which one you are looking at prevents the classic mistake of treating a trimmed neighbourhood as exhaustive.

In `context360`, `loadContext360Adj` collects every incident edge into `context360Adj{e, pr}` where `pr` is the PageRank of the neighbour (`nodePR`), then `sortContext360Adj` orders each side by descending `pr` with a stable id tiebreak (`e.Src` for callers, `e.Dst` for callees). `compactAdjNodes` then keeps only the first 10 of each side and hydrates them with `loadNode` into `CompactNode` values, silently skipping ids that fail to load. File siblings are not PageRank-limited at this stage: every `CompactNode{ID, Kind, Path, Line, Sig}` in the same file is a candidate. `trimContext360Nodes` builds `candRow{n, score, depth}` rows where the focal node gets sentinel score `1e18` at `depth 0` and every sibling/caller/callee gets `score = prOf(cn.ID)` at `depth 1`, converts each to `TrimNode{ID, Bytes: len(sig)+64, Score, Depth}`, and calls `TrimNodes(tn, budget, maxNodes)`. The `sid` is always pinned via `keep[sid] = true`, survivors are de-duplicated by id, and the focal node sorts first with the rest in id order. `filterContext360Edges` then keeps only edges where `keepSet[e.Src]` is true and `e.Dst` is empty or also kept, sorted by `src, dst, kind`, so the returned edge list never dangles off the trimmed node set. The `dst string` local in `loadContext360Imports` and the `n CompactNode`, `score float64`, `depth int` fields of the trim candidate are the units being budgeted: long signatures cost more bytes, high-`pr` neighbours survive longer, and depth is currently always 0 or 1 because the feature is depth-1 only by design.

Cypher-lite has no PageRank ranking and no byte budget: `projectCypherRows` stops at `p.limit`, and `Cypher` reports `TrimBudget{Asked: budget, UsedEst: len(rows)*16, Trimmed: false}` without ever setting `Trimmed`. The 400-cell Cartesian guard, the `ORDER BY id` in `cypherMatchNodes`, and the sorted hydration in `execCypher` make results deterministic but not importance-ordered. Common edge cases follow from these mechanics: resolving an unknown symbol fails in `resolveSymbolID` before any neighbourhood is built; a symbol with more than ten callers shows only the ten highest-`pr` callers, so low-`pr` callers are invisible until you run a Cypher query without that cap; a file with many siblings may lose low-`pr` siblings during `TrimNodes` under a tight budget; `WHERE` clauses referencing unsupported operators silently filter everything out because `cypherWhereOK` returns false for unrecognised conjuncts; and requesting an unknown `RETURN` variable fails fast instead of returning partial rows. When `Snip` is false, `Extra.Snippets` stays empty and you must fetch source separately; when true, `collectSnippets` calls `snippetForNode` per kept node and omits empty snippets without error.

Sources: [cli/internal/graph/context360.go:L93-L96](cli/internal/graph/context360.go#L93-L96), [cli/internal/graph/context360.go:L157-L172](cli/internal/graph/context360.go#L157-L172), [cli/internal/graph/context360.go:L211-L287](cli/internal/graph/context360.go#L211-L287), [cli/internal/graph/cypher.go:L217-L243](cli/internal/graph/cypher.go#L217-L243)
