---
wiki_schema: 2
slug: code-graph
title: Code Graph
kind: section
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/graph/build.go
    - cli/internal/graph/cypher.go
    - cli/cmd/fabrik/graph.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Code Graph
This page covers what the `fabrik` code graph indexes, how it stays fresh, and how to query it to answer architecture questions quickly. For the system-wide role of the graph, see [System Architecture](architecture.md). For hands-on lookup recipes, see [Exploring Code Graph](exploring-code-graph.md). For the incremental build internals, see [Graph Build Index](graph-build-index.md). For blast-radius work, see [Context Impact Analysis](context-impact-analysis.md).

## Overview
The code graph is a repo-local SQLite index (`graph.db`, schema v3) that turns the working tree into queryable symbols, files, dependencies, and communities. For a user it answers questions like “where is this symbol defined, who calls it, what package does this file belong to, and what community does it move with?” without re-grepping the tree. You meet it entirely through `fabrik graph` subcommands in the CLI. The three files reviewed here define no GUI screens, no MCP tool wrappers, and no config keys — all behaviour is flags and subcommands on `fabrik graph`.
The root command documents the shared contract for every read:

```text
fabrik graph status --json
fabrik graph build
fabrik graph build --check
fabrik graph build --fresh --json
fabrik graph build --jobs 8
fabrik graph smart "where is auth enforced?" --budget 4000 --nodes 40 --json
fabrik graph context360 MySymbol --snip --json
fabrik graph snapshot --json
fabrik graph snapshot --include-external --json
fabrik graph repair-fts --json
fabrik graph cypher 'MATCH (a)-[e]->(b) RETURN a,b LIMIT 20'
```

All read tools share one compact JSON shape `{nodes,edges,extra,budget}` and one token-budget envelope: `--budget` tokens (default `4000`, max `16000`) plus `--nodes` max node rows (default `40`, max `200`). Source snippets appear only with `--snip`. Human text prints one line per node or edge; `--json` switches to machine-readable output. Build is incremental by default (`mtime+size`, with hash on change): only the dirty closure — changed files plus their reverse-import and call dependents — is re-parsed, and a repo that is more than 30% dirty degrades to a full rebuild (`full:true`). `--jobs N` tunes the parse worker pool (`0` means auto, clamped to `4-16`). `--check` reports stale files and exits `2` when stale with no writes, so it is safe as a CI hook. `repair-fts` rebuilds the FTS5 and trigram seed tables from `nodes` when search drifts or tables were dropped.
The available subcommands registered on the root are `build`, `repair-fts`, `status`, `smart`, `context360`, `impact`, `trace`, `detect-changes`, `rename`, `route-map`, `cypher`, `god-nodes`, and `snapshot`. The detailed flag handling verified here is `addReadFlags` and `graphReadFlags` for `--budget/--nodes/--snip/--json`, plus `--fresh/--check/--jobs/--json` on `build` and `--include-external/--json` on `snapshot`.
Sources: [cli/cmd/fabrik/graph.go:L13-L47](cli/cmd/fabrik/graph.go#L13-L47), [cli/cmd/fabrik/graph.go:L83-L95](cli/cmd/fabrik/graph.go#L83-L95), [cli/cmd/fabrik/graph.go:L97-L139](cli/cmd/fabrik/graph.go#L97-L139), [cli/internal/graph/cypher.go:L11-L13](cli/internal/graph/cypher.go#L11-L13)

## How it works
The graph is a thin CLI layer over a `graph.DB` handle that owns SQLite reads and incremental writes. The CLI never touches SQL directly: `openGraph` resolves the repo start directory and calls `graph.Open`, then each subcommand calls one `DB` method (`BuildWithOptions`, `FreshBuild`, `Smart`, `Context360`, `Cypher`, `Snapshot`, `CheckStale`, `RepairFTS`, `RepoStatus`) and prints with a matching `Print*` or `Print*JSON` helper.

```mermaid
flowchart TD
  newGraphCmd["newGraphCmd()"]
  openGraph["openGraph()"]
  DB["DB"]
  BuildWithOptions["DB.BuildWithOptions()"]
  FreshBuild["FreshBuild()"]
  loadFileRows["DB.loadFileRows()"]
  initImportMapWithWarn["initImportMapWithWarn()"]
  buildImportMapFromExtracts["buildImportMapFromExtracts()"]
  upsertFileRow["DB.upsertFileRow()"]
  purgePath["DB.purgePath()"]
  deleteFile["DB.deleteFile()"]
  stampLastBuild["DB.stampLastBuild()"]
  Cypher["DB.Cypher()"]
  matchCypherPairs["DB.matchCypherPairs()"]
  joinCypherEdgePairs["DB.joinCypherEdgePairs()"]
  projectCypherRows["projectCypherRows()"]
  cypherMatchNodes["DB.cypherMatchNodes()"]
  fileRowInput["fileRowInput"]
  cypherPair["cypherPair"]

  newGraphCmd --> openGraph
  openGraph --> DB
  DB --> BuildWithOptions
  DB --> FreshBuild
  BuildWithOptions --> loadFileRows
  FreshBuild --> buildImportMapFromExtracts
  BuildWithOptions --> initImportMapWithWarn
  BuildWithOptions --> upsertFileRow
  upsertFileRow --> fileRowInput
  DB --> deleteFile
  deleteFile --> purgePath
  BuildWithOptions --> stampLastBuild
  DB --> Cypher
  Cypher --> matchCypherPairs
  matchCypherPairs --> cypherMatchNodes
  matchCypherPairs --> joinCypherEdgePairs
  matchCypherPairs --> cypherPair
  joinCypherEdgePairs --> cypherPair
  Cypher --> projectCypherRows
```

A build starts from `loadFileRows`, which reads `SELECT path, mtime, size, hash, pkg FROM files` into a `map[string]fileState` where `fileState` is `{mtime, size, hash, pkg}`. If the store is pre-fresh and lacks `pkg` or `file_imports`, it falls back to the hash-less shape `SELECT path, mtime, size, hash FROM files` instead of failing. That fallback is what lets an old `graph.db` still open for a fresh rebuild. The scanner then compares the live tree against those states: unchanged `mtime+size` means clean, changed `mtime+size` triggers a hash check, and only the resulting dirty set plus reverse dependents is re-parsed.
Resolution uses a single in-memory `importMap` built once per build. `initImportMap` seeds empty tables (`byDir`, `byName`, `byPkg`, `byNS`, `symInFile`, `pkgOf`, `fileAliasTarget`, `goPkg`, `fileSymKind`, `symRet`, `tsAlias`, `tsReExport`, `pyPkg`, `rsMod`) and reads `go.mod` for the module path plus TypeScript path aliases with a warning string. `initImportMapWithWarn` then runs two passes over the indexed paths: first it records Go directory and basename indexes and calls `indexExtractIntoImportMap` to store `goPkg`, per-symbol return types (`symRet`), and sorted symbol-kind lists (`fileSymKind`); second it calls `applyExtractBindsToImportMap` to bind Java, Kotlin, and C# packages and namespaces (`byPkg`, `byNS`, `pkgOf`, `symInFile` including the file basename as a symbol), per-file import alias targets (`fileAliasTarget` keyed by `Alias` or `Path`, plus `Orig`, plus Go package-name fallbacks), TypeScript re-export edges (`tsReExport`), Python package markers for `__init__.py`, and Rust module paths (`rsMod`). `buildImportMapFromExtracts` is the full-build variant that reuses the already-parsed `map[string]fileExtract` from the parse pass so alias and re-export binds do not re-read sources; `buildPersistIndex` separately flattens all `fileExtract.Symbols` into `persistSym{ID, Path, Short, Qualified, Kind, Ret}` rows for the resolve index.
Writes go through `upsertFileRow` for `fileRowInput{rel, lang, mtime, size, hash, pkg, dirty}` with an `ON CONFLICT(path) DO UPDATE` on `lang, mtime, size, hash, dirty, pkg`, and through `deleteFile` plus `purgePath` for removals. `purgePath` opens a transaction, collects `SELECT id FROM nodes WHERE path = ?`, deletes matching rows from `edge_candidates` (`src = ? OR dst = ?`), `edges`, and `trigrams`, then deletes `file_imports` and `nodes` for that path before committing and deleting the `files` row. `stampLastBuild` records the Unix time under `meta.key = 'last_build'`. Reads deliberately never auto-heal: `RefreshStale` is a no-op that returns `nil` by design, so staleness surfaces as a `stale_warn` flag on results rather than a hidden write; callers use `Build`, `CheckStale`, or `RepairFTS` explicitly.
Sources: [cli/cmd/fabrik/graph.go:L79-L88](cli/cmd/fabrik/graph.go#L79-L88), [cli/internal/graph/build.go:L49-L79](cli/internal/graph/build.go#L49-L79), [cli/internal/graph/build.go:L81-L144](cli/internal/graph/build.go#L81-L144), [cli/internal/graph/build.go:L253-L263](cli/internal/graph/build.go#L253-L263), [cli/internal/graph/cypher.go:L55-L78](cli/internal/graph/cypher.go#L55-L78)

## What the graph stores
The durable shape is relational, not a separate graph server. `files` tracks one row per indexed path with language, fingerprint, package, and dirtiness. `nodes` tracks one row per symbol with a qualified ID such as `path:Name`, plus kind, display name, and owning path. `edges` tracks directed relationships with confidence, numeric weight, candidate counts, and line numbers. `edge_candidates` holds ambiguous resolutions before they are promoted. `file_imports` holds per-file import rows. `trigrams` plus FTS5 tables hold the fuzzy-search seed data rebuilt by `repair-fts`. `meta` holds singletons like `last_build`.

| Component | Location | Responsibility |
|---|---|---|
| `fileState{mtime,size,hash,pkg}` | `cli/internal/graph/build.go` | In-memory fingerprint of a previously indexed file for change detection |
| `fileRowInput{rel,lang,mtime,size,hash,pkg,dirty}` | `cli/internal/graph/build.go` | Write shape for `upsertFileRow` into `files` |
| `nodes(id,kind,name,path)` | SQLite via `cypherMatchNodes`, `purgePath` | One row per symbol; matched by exact `kind`, `id`, or `name` |
| `edges(src,dst,kind,confidence,weight,candidates,line)` | SQLite via `joinCypherEdgePairs` | Directed dependency or call edge with provenance |
| `importMap{byDir,byName,byPkg,byNS,symInFile,pkgOf,fileAliasTarget,goPkg,fileSymKind,symRet,tsAlias,tsReExport,pyPkg,rsMod,goModule}` | `cli/internal/graph/build.go` | Repo-wide resolver so imports bind to the right file without re-reading sources |
| `SnapshotOpts{IncludeExternal}` + stats `{nodes,edges,communities}` | `cli/cmd/fabrik/graph.go` | Full-repo layout snapshot; `include-external` retains dangling `ext:*` edges |

Node kinds are lowercased on write and matched with `strings.EqualFold(pat.kind, "node")` treated as “any kind” alongside an explicit `any` flag. Edge kinds are domain strings such as imports, calls, or re-exports; a `*` edge pattern in cypher means “any kind”. Confidence maps to a PageRank and community weight through `edgeWeight`: `extracted` is `1.0`, `ambiguous` is `0.5`, `imported` is `1.0` for Graphify parity, and anything unknown (spec section 1.3 default, for example an inferred edge) is `0.75`. That half-weight for `ambiguous` is what keeps uncertain resolutions from dominating community detection while still letting them influence routing.
Language scoping matters for correctness. Go files populate `byDir` and `byName` (directory slash path and trimmed `.go` basename) plus `goPkg[rel]`. Java, Kotlin, and C# populate `byPkg` or `byNS` and `pkgOf[rel]`; C# uses namespaces (`byNS`), the JVM languages use packages (`byPkg`). Every file also records `symInFile[rel]` as a set of short symbol names plus its own basename, so an import of a bare filename can still resolve. Symbol-kind tracking in `fileSymKind[rel][short]` keeps all kinds per short name sorted via `sortFileSymKinds`, with `method` and `field` additionally indexed under their full dotted name. Return types ride along in `symRet[qid]` where `qid` is `symID(rel, s.Name)`. TypeScript alias tables (`tsAlias`) come from `loadTSAliases` and re-export targets resolve through `resolveTSPath`; Go import paths resolve through `resolveFileImport` with the repo root, importing path, and the full `importMap`.
Sources: [cli/internal/graph/build.go:L16-L47](cli/internal/graph/build.go#L16-L47), [cli/internal/graph/build.go:L146-L225](cli/internal/graph/build.go#L146-L225), [cli/internal/graph/build.go:L265-L322](cli/internal/graph/build.go#L265-L322), [cli/internal/graph/cypher.go:L116-L143](cli/internal/graph/cypher.go#L116-L143), [cli/internal/graph/cypher.go:L183-L213](cli/internal/graph/cypher.go#L183-L213)

## Querying the graph
Use `smart` when you have a question, `context360` when you have a symbol, `cypher` when you need an exact structural join, `snapshot` when you need layout-scale counts, and `status` when you need health. `smart` is documented as the one-call lookup grouped by process and community that replaces older query, explore, and overview flows; `context360` is the symbol bundle of file, callers, callees, community, processes, and routes that replaces older context and explain flows. Both take the shared read flags:

| Flag | Default | Max | Effect |
|---|---|---|---|
| `--budget` | `4000` | `16000` | Token budget envelope; returned as `TrimBudget{Asked, UsedEst, Trimmed}` |
| `--nodes` | `40` | `200` | Max node rows returned before trimming |
| `--snip` | `false` | — | Include source snippets; off by default to save budget |
| `--json` | `false` | — | Machine-readable `{nodes,edges,extra,budget}` instead of one-line-per-row text |

`Cypher` is the escape hatch for architecture questions that keyword search cannot express. Its lifecycle is `Cypher -> parseCypherLite -> execCypher -> matchCypherPairs -> projectCypherRows`, with node hydration and budget accounting at the end. Concretely, `Cypher(ctx, query, limit, opts)` normalizes the budget with `NormReadOpts`, enforces `requireIndexed` (fail fast when no index exists instead of returning empty rows), calls the no-op `RefreshStale` for API compatibility, parses with `parseCypherLite(query, limit)`, executes, coerces nil slices to empty slices, and returns `CypherResult{Nodes, Edges, Extra{Query, Rows, Limit, StaleWarn}, Budget{Asked, UsedEst: len(rows)*16, Trimmed:false}}` while logging with `logRead(ctx, "cypher", query, sinceMS(start), len(rows))`. Every result therefore tells you the query it ran, the row limit that was enforced, whether the underlying index was stale, and roughly how much budget it consumed.
The supported subset is intentionally tiny. `matchCypherPairs` binds side `a` with `cypherMatchNodes`, which builds `SELECT id FROM nodes WHERE 1=1` plus optional `AND kind = ?` (lowercased, skipped for empty or `node`), `AND id = ?`, and `AND name = ?`, ordered by `id`. If the pattern has no `b` side, each `a` becomes a `cypherPair{a}` with no edge. If both sides exist but `edge == ""`, the engine does a cartesian fallback only when both sides are tiny (`len(aIDs)*len(bIDs) <= 400`, otherwise it returns no pairs rather than exploding). Otherwise `joinCypherEdgePairs` fans out from each `a` with `SELECT src, dst, kind, confidence, weight, candidates, line FROM edges WHERE src = ?` and keeps only rows whose `Kind` matches the requested kind (or any kind when `edgeKind == "*"`) and whose `Dst` is in the precomputed `b` set. `projectCypherRows` then validates every `RETURN` variable against the bound `a` and `b` variables (unknown variables error with `unsupported cypher subset`), builds `{var: id}` rows, applies the `WHERE` prefix filter, collects the node set and `[]Edge` list, and stops at `p.limit`. `cypherWhereOK` supports only conjunctions of `var.prop = "lit"` and `var.prop CONTAINS "lit"` split on `AND` over `id/name/kind/path`; anything else fails the row. In practice this means queries like `MATCH (a)-[*]->(b) WHERE a.name CONTAINS "Auth" RETURN a,b LIMIT 20` work, while arithmetic, disjunctions, multi-hop variable-length paths beyond the parser’s patterns, and computed properties do not — use `smart` or `context360` for those.
Sources: [cli/cmd/fabrik/graph.go:L211-L269](cli/cmd/fabrik/graph.go#L211-L269), [cli/internal/graph/cypher.go:L13-L53](cli/internal/graph/cypher.go#L13-L53), [cli/internal/graph/cypher.go:L80-L181](cli/internal/graph/cypher.go#L80-L181), [cli/internal/graph/cypher.go:L217-L250](cli/internal/graph/cypher.go#L217-L250)

## Build, staleness, and repair
Treat the graph as a build artifact: build it after checkout or branch switch, check it in CI, and repair search tables when they drift. `fabrik graph build` does the incremental path through `BuildWithOptions`; `fabrik graph build --fresh` deletes `graph.db` and rebuilds from zero through `FreshBuild` (the v3 gate repair); `fabrik graph build --check` calls `CheckStale` with no writes and, when any stale paths exist, prints them with `PrintCheck` or `PrintCheckJSON` and exits `2` via a typed exit error with the message `fabrik: graph is stale (run fabrik graph build)`. `fabrik graph status` calls `RepoStatus` and prints index health with `PrintStatus` or `PrintStatusJSON`. `fabrik graph repair-fts` calls `RepairFTS` and prints with `PrintRepair` or `PrintRepairJSON`.
Incremental correctness rests on three small functions. `loadFileStates` delegates to `loadFileRows` so callers do not care about schema age. `upsertFileRow` makes every parse result idempotent: re-parsing the same file simply overwrites its `files` row. `deleteFile` plus `purgePath` makes removals and renames exact: all `nodes` for the path, plus every incident row in `edges` and `edge_candidates`, plus `trigrams` and `file_imports` entries, disappear in one transaction before the `files` row is deleted. `collectWarn` deduplicates alias and import warnings so a repeated `tsAlias` problem appears once, not once per file, and `sortFileSymKinds` sorts every kind list so output and tests are deterministic. `stampLastBuild` advances `meta.last_build` only on a successful build, which is what `status` and `stale_warn` compare against.
Two edge cases surprise newcomers. First, reads never fix staleness for you: `Cypher` calls `RefreshStale`, but that method is a documented no-op, so a query over a dirty tree returns rows plus `StaleWarn` instead of blocking or rebuilding — run `build` or `build --check` if you need freshness guarantees. Second, very large dirty sets intentionally give up on incrementality: beyond the 30% threshold the build reports `full:true` and re-parses everything, which is slower once but avoids cascading mis-resolutions from a half-built `importMap`. If fuzzy search returns nothing after a crash or manual SQLite edit, run `repair-fts` before `build --fresh`; it is cheaper and usually sufficient because it only rebuilds the derived search tables from the surviving `nodes`.
Sources: [cli/cmd/fabrik/graph.go:L97-L209](cli/cmd/fabrik/graph.go#L97-L209), [cli/internal/graph/build.go:L219-L255](cli/internal/graph/build.go#L219-L255), [cli/internal/graph/build.go:L257-L330](cli/internal/graph/build.go#L257-L330)
