---
wiki_schema: 2
slug: graph-build-index
title: Graph Build Index
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/graph/build.go
    - cli/internal/graph/build_index.go
    - cli/internal/graph/build_persist.go
    - cli/cmd/fabrik/graph.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Graph Build Index

This page covers how the code graph is built from source files, persisted to `graph.db`, and kept fresh with incremental rebuilds. It explains the on-disk tables, the two-phase persist, and the staleness contract. For the overall model and schema, see [Code Graph](code-graph.md). For how to query the built index, see [Exploring Code Graph](exploring-code-graph.md). For how callers and dependents are derived from the built edges, see [Context Impact Analysis](context-impact-analysis.md).

## Overview

For the user, the build index is the thing that makes every other graph answer fast and trustworthy: it parses the repository once, stores symbols and edges in SQLite, and then re-parses only what changed. You meet it as a CLI workflow, not a background daemon. The normal loop is `fabrik graph build` after editing, `fabrik graph build --check` in CI to fail when stale, and `fabrik graph repair-fts` plus `fabrik graph build --fresh` when the search index or store itself needs repair.

Concrete invocations verified in the command layer:

```sh
fabrik graph build
fabrik graph build --jobs 8
fabrik graph build --jobs 0
fabrik graph build --json
fabrik graph build --fresh --json
fabrik graph build --check
fabrik graph build --check --json
fabrik graph repair-fts
fabrik graph repair-fts --json
fabrik graph status
fabrik graph status --json
```

`fabrik graph build` is incremental by default: the long help states it uses `mtime+size, hash on change`, re-parses only the dirty closure of changed files plus reverse-import and call dependents, and degrades to a full rebuild with `full:true` when more than 30% of the repo is dirty. `--jobs N` tunes the parse worker pool where `0` means auto-detect clamped to `4-16`. `--fresh` deletes `graph.db` and rebuilds from zero through `FreshBuild`, described as a v3 gate repair. `--check` performs no writes; it reports stale files and exits with code `2` when stale. `repair-fts` rebuilds the `FTS5 + trigram` seed tables from `nodes`. The read commands in the same `graph` group share a token-budget envelope of `--budget` tokens default `4000` max `16000` plus `--nodes` max node rows default `40` max `200`, with source snippets only when `--snip` is passed, but build itself does not take those read flags.

There is no GUI screen, MCP tool name, or config key defined in the files covered here; the entire user-visible contract for building is the `graph build`, `graph status`, and `graph repair-fts` commands and the flags above. Reads never auto-heal the store: staleness surfaces as a warning or a `--check` failure, never as a hidden write during a query.

Sources: [cli/cmd/fabrik/graph.go:L13-L47](cli/cmd/fabrik/graph.go#L13-L47), [cli/cmd/fabrik/graph.go:L97-L139](cli/cmd/fabrik/graph.go#L97-L139), [cli/cmd/fabrik/graph.go:L141-L162](cli/cmd/fabrik/graph.go#L141-L162)

## How it works

Architecturally the build is a scan-compare-parse-persist pipeline backed by four tables plus two search seed tables. The `files` table is the high-water mark, `nodes` and `edges` are the graph, `file_imports` is the incremental-build cache, and `fts_symbols` plus `trigrams` are derived search accelerators rebuilt from `nodes` after every build phase.

```mermaid
graph TD
  newGraphCmd["newGraphCmd()"]
  newGraphBuildCmd["newGraphBuildCmd()"]
  openGraph["openGraph()"]
  loadFileRows["DB.loadFileRows()"]
  initImportMapWithWarn["initImportMapWithWarn()"]
  buildPersistIndex["buildPersistIndex()"]
  persistFile["DB.persistFile()"]
  persistCalls["DB.persistCalls()"]
  rebuildSearchIndex["DB.rebuildSearchIndex()"]
  stampLastBuild["DB.stampLastBuild()"]
  purgePath["DB.purgePath()"]
  deleteFile["DB.deleteFile()"]
  upsertFileRow["DB.upsertFileRow()"]

  newGraphCmd --> newGraphBuildCmd
  newGraphBuildCmd --> openGraph
  openGraph --> loadFileRows
  loadFileRows --> initImportMapWithWarn
  initImportMapWithWarn --> buildPersistIndex
  buildPersistIndex --> persistFile
  persistFile --> purgePath
  persistFile --> persistCalls
  persistCalls --> rebuildSearchIndex
  rebuildSearchIndex --> stampLastBuild
  deleteFile --> purgePath
  upsertFileRow --> loadFileRows
```

The lifecycle in prose is: `newGraphBuildCmd` opens the store for the repository start directory with `openGraph`, which calls `graph.Open`. The builder loads prior state with `loadFileRows`, which runs `SELECT path, mtime, size, hash, pkg FROM files` into a `map[string]fileState` where `fileState` holds `mtime int64`, `size int64`, `hash string`, and `pkg string`. That map is the baseline for dirty detection. If the store predates the current schema and lacks `pkg` or related columns, `loadFileRows` falls back to the hash-less-tolerant shape `SELECT path, mtime, size, hash FROM files` rather than failing the build, which is how pre-fresh stores remain readable.

Parsing produces a `map[string]fileExtract` keyed by slash-relative path plus an `indexed []string` list. The extracts feed two in-memory indexes before anything is written. First `initImportMapWithWarn` builds an `importMap` with repo-wide tables `byDir`, `byName`, `byPkg`, `byNS`, `symInFile`, `pkgOf`, `fileAliasTarget`, `goPkg`, `fileSymKind`, `symRet`, `tsAlias`, `tsReExport`, `pyPkg`, and `rsMod`, seeded from `go.mod` module path parsing and TypeScript path-alias loading. Full builds reuse the already-parsed extracts via `buildImportMapFromExtracts` so repo-wide tables need only file-exists probes and per-file alias binds do not trigger a second source read. Second, `buildPersistIndex` flattens every `fileExtract.Symbols` entry into a `persistSym` with `ID`, `Path`, `Short`, `Qualified`, `Kind`, and `Ret`, then calls `buildResolveIndex` to produce the `resolveIndex` used for call and reference resolution.

Persistence is deliberately two-phase so resolution sees every file. Phase one is per-file `persistFile`: open a transaction, call `purgePath` for that relative path, insert the `file` node with `fileID(rel)`, insert symbols with `persistFileSymbols`, capture import binds with `persistFileImportBinds`, then commit. Phase two is repo-wide `persistCalls`: clear old `calls` and `references` edges for the scope, resolve every `Calls` and `Refs` entry against the full `resolveIndex` and `importMap`, and write `edges` plus `edge_candidates` in one transaction. After both phases `rebuildSearchIndex` refreshes derived search tables and `stampLastBuild` writes the current Unix time into `meta` under key `last_build`.

A key design decision is that reads never mutate. `RefreshStale` exists only for API compatibility and is an intentional no-op that returns `nil`; the comment cites the spec that stale surfaces as `stale_warn`, never as a hidden write, and callers must use `Build`, `CheckStale`, or `RepairFTS` explicitly. That keeps queries reproducible and pushes freshness policy to the explicit build and check commands.

Sources: [cli/internal/graph/build.go:L32-L79](cli/internal/graph/build.go#L32-L79), [cli/internal/graph/build.go:L81-L144](cli/internal/graph/build.go#L81-L144), [cli/internal/graph/build.go:L239-L263](cli/internal/graph/build.go#L239-L263), [cli/internal/graph/build_persist.go:L12-L38](cli/internal/graph/build_persist.go#L12-L38)

## Incremental rebuild detection

Incremental detection rests on the `files` row plus the `file_imports` cache. Each tracked file has a `fileRowInput` with `rel`, `lang`, `mtime`, `size`, `hash`, `pkg`, and `dirty`, written with `upsertFileRow` as an `INSERT ... ON CONFLICT(path) DO UPDATE` over `path, lang, mtime, size, hash, dirty, pkg`. On the next build the scanner stats the working tree and compares `mtime+size` first; only when those differ does it hash the content to confirm a real change. That two-tier check is what the `build` long help summarizes as incremental `mtime+size, hash on change`: fast stat for the common clean case, content hash to avoid rebuilding on timestamp-only churn such as checkout or `touch`.

Changed files do not rebuild in isolation. The builder expands them into a dirty closure that includes reverse-import and call dependents, because editing an exported symbol can invalidate resolution in importers without those importers themselves changing on disk. Only that closure is re-parsed and re-persisted. When the dirty set exceeds roughly 30% of the repo the builder degrades to a full rebuild and reports `full:true`, since at that point the cost of dependency expansion, scoped edge deletion, and per-file transactions approaches a clean parse and a full pass produces a more consistent import map and resolve index.

Deletion and rename are handled by removal, not by tombstoning. `deleteFile` opens a transaction, calls `purgePath` for the relative path, deletes the `files` row for that path, and commits. `purgePath` collects all `nodes.id` values for the path, deletes `edge_candidates` and `edges` rows where either endpoint matches each id, deletes `trigrams` rows for each symbol id, deletes `file_imports` rows for the path, and finally deletes the `nodes` rows for the path. That ordering matters: edges and trigram seeds must go before nodes, otherwise dangling `src` or `dst` references and orphaned fuzzy entries would survive a file delete.

The `file_imports` table is what lets incremental rebuilds avoid re-parsing unchanged files to reconstruct the import map. `persistFileImportBinds` stores one row per import bind with `path, alias, orig, target, kind`, where `target` is either a resolved `fileID(target)` with `extracted/file` confidence or an `ext:importPath` marker with `inferred/external` confidence, plus `reexport` rows for TypeScript re-exports resolved through `resolveTSPath`. Special import kinds `blank`, `sideeffect`, and `dot` are recorded as `extracted/external` rather than unresolved, so side-effect-only imports do not inflate the unresolved-call metric. On an incremental pass the builder can reload those binds from the database to rebuild alias tables without re-reading sources for clean files.

`--check` is the non-destructive face of the same logic. `runGraphCheckCmd` opens the graph, calls `CheckStale`, prints with `PrintCheck` or `PrintCheckJSON`, and returns a `check.ExitError` with code `2` and message `fabrik: graph is stale (run fabrik graph build)` when the stale list is non-empty. It performs no `upsertFileRow`, no `persistFile`, and no `rebuildSearchIndex`, which makes it safe as a CI hook.

Sources: [cli/internal/graph/build.go:L253-L287](cli/internal/graph/build.go#L253-L287), [cli/internal/graph/build.go:L289-L330](cli/internal/graph/build.go#L289-L330), [cli/cmd/fabrik/graph.go:L141-L162](cli/cmd/fabrik/graph.go#L141-L162), [cli/internal/graph/build_persist.go:L68-L109](cli/internal/graph/build_persist.go#L68-L109)

## Persistence details and search index

The persisted shape is a small set of SQLite tables with string ids. `persistFile` inserts the file node as `INSERT INTO nodes (id, kind, name, path, lang, line, endline) VALUES (?, 'file', ?, ?, ?, 1, 0)` where the id is `fileID(rel)` and the name is the file base name. `persistFileSymbols` then inserts one row per extracted symbol with `id, kind, name, path, lang, line, endline, signature, doc, ret, qname`, where the id is `symID(rel, qualifiedName)` and the kind is normalized by `symbolKind`. The normalizer passes through `func, method, class, struct, enum, interface, trait, type, const, var, field, route, command, test, fixture`, maps generic `symbol` to `func`, and defaults anything unknown to `func`. Duplicate qualified names in one file are disambiguated by appending `_<line>` until unique, tracked in a per-file `seenQ` map, so overloaded or repeated local names do not collide on `symID`.

Edges use a uniform confidence and weight model. `persistFileSymbols` links each file to its symbols with `kind='contains'`, `confidence='extracted'`, `weight=1.0`. `persistFileImportBinds` links files to imports with `kind='imports'` and delegates weight to `edgeWeight`: `extracted` maps to `1.0`, `ambiguous` to `0.5`, `imported` to `1.0`, and anything else including `inferred` to `0.75`. `persistCalls` and reference persistence follow the same function: `calls` edges carry the resolver confidence and `edgeWeight(confidence)` with `candidates` set to the candidate count, while `references` edges use `inferred` weight `0.75` unless the target is in the same file and matches exactly, in which case they are promoted to `extracted` weight `1.0`. Ambiguous calls additionally fan out into `edge_candidates` with descending scores `len(candidates)-i`, preserving the full candidate set for later ranking instead of collapsing to a single winner.

Call and reference resolution are repo-wide by necessity. `persistCalls` takes the full `files` list, the full `extracts` map, the shared `resolveIndex`, the shared `importMap`, per-language stats, and a `scope` set. It first calls `clearCallRefEdges`: with a nil scope it deletes all `edge_candidates` and `edges` rows of kind `calls` and `references`; with a non-nil scope it deletes only scoped edges through `deleteScopedEdges`. It then prepares three statements for `calls`, `edge_candidates`, and `references` inserts, sorts calls and refs deterministically by line and qualified name so rebuilds are stable, and walks every file. For each call it computes the caller as the enclosing symbol at that line with `enclosingSym`, defaulting to the file id when outside any symbol, resolves with `resolveCall`, counts `unresolved` and `ambiguous` both globally and into `LangStats.UnresolvedCalls` and `LangStats.AmbiguousEdges`, and writes the edge. For each ref it calls `resolveRefTarget`, which prefers an exact `byQualified` hit, then a file-scoped short-name hit `rel:lastSegment`, then `rel::name`, then a global short-name hit, returning empty to skip when nothing matches.

The search index is derived, never hand-edited. `rebuildSearchIndex` opens a transaction, deletes all rows from `fts_symbols`, repopulates with `INSERT INTO fts_symbols (name, signature, doc, path, node_id) SELECT name, signature, doc, path, id FROM nodes WHERE kind != 'file'`, deletes all rows from `trigrams`, selects `id, name` from non-file nodes, and inserts the distinct trigram set per symbol with `INSERT OR IGNORE`. `trigramsOf` lowercases the name to runes, returns nil for empty, returns the whole string when shorter than three characters, and otherwise emits the distinct sliding 3-character windows. Because the rebuild runs after every build phase, `repair-fts` is simply the same function exposed as a command: `db.RepairFTS` fixes drift or dropped tables by regenerating both seed tables from current `nodes` without re-parsing sources.

Sources: [cli/internal/graph/build_persist.go:L40-L66](cli/internal/graph/build_persist.go#L40-L66), [cli/internal/graph/build_persist.go:L124-L205](cli/internal/graph/build_persist.go#L124-L205), [cli/internal/graph/build_persist.go:L253-L305](cli/internal/graph/build_persist.go#L253-L305), [cli/internal/graph/build_index.go:L11-L81](cli/internal/graph/build_index.go#L11-L81)

## Commands, options and maintenance

The command wiring lives in `newGraphCmd` and its subcommand constructors. The root `graph` command documents the SQLite schema version, the shared read envelope, and the incremental policy in one place so `fabrik graph --help` is the authoritative summary. `openGraph` is a two-line helper that calls `graph.Open` with the repository start directory, which means every subcommand operates on the `graph.db` found by walking up from the current directory rather than a user-supplied path. `graphReadFlags` and `addReadFlags` define the read envelope used by `smart` and `context360`; build does not use them, which is intentional because build output is a build report with JSON via `PrintBuildJSON`, not a budgeted node list.

| Command | Flags | Responsibility |
|---|---|---|
| `fabrik graph build` | `--jobs N`, `--json`, `--fresh`, `--check` | Incremental parse and persist; `--jobs` sizes worker pool, `--json` machine output |
| `fabrik graph build --fresh` | `--fresh`, `--json` | Delete store and `FreshBuild` from zero; v3 gate repair path |
| `fabrik graph build --check` | `--check`, `--json` | Read-only staleness report; exit `2` when stale for CI |
| `fabrik graph repair-fts` | `--json` | Rebuild `FTS5 + trigram` tables from `nodes` without re-parsing |
| `fabrik graph status` | `--json` | Index health via `RepoStatus` without opening a write transaction |

| Component | Location | Responsibility |
|---|---|---|
| `edgeWeight` | `cli/internal/graph/build.go` | Map `extracted/ambiguous/imported` confidences to `1.0/0.5/1.0`, default `0.75` |
| `fileState`, `fileRowInput` | `cli/internal/graph/build.go` | In-memory prior state and writable row shape `rel/lang/mtime/size/hash/pkg/dirty` |
| `initImportMap`, `initImportMapWithWarn` | `cli/internal/graph/build.go` | Seed alias, package, and symbol tables from `go.mod` and TS aliases plus extracts |
| `indexExtractIntoImportMap`, `applyExtractBindsToImportMap` | `cli/internal/graph/build.go` | Per-file symbol kinds, return types, package binds, and import alias targets |
| `persistFile`, `persistFileImportBinds` | `cli/internal/graph/build_persist.go` | Transactional file node, symbol, import edge, and bind-cache write |
| `persistCalls`, `clearCallRefEdges` | `cli/internal/graph/build_persist.go` | Scoped clearing plus repo-wide `calls` and `references` resolution |
| `rebuildSearchIndex`, `trigramsOf` | `cli/internal/graph/build_index.go` | Regenerate `fts_symbols` and fuzzy trigram seeds from non-file nodes |
| `openGraph`, `runGraphCheckCmd` | `cli/cmd/fabrik/graph.go` | Store opening and read-only stale check with exit-code contract |

Edge cases worth knowing follow directly from the code. Renames appear as a delete plus an add because identity is the slash-relative path; there is no rename tracking in `purgePath` or `upsertFileRow`. Case-only or extension-only renames on case-insensitive filesystems can therefore briefly double-count until the delete side is processed. Very short symbol names produce a single trigram equal to the whole lowercased name, so fuzzy search on one- or two-character names is exact-ish rather than partial. Unknown extractor kinds collapse to `func`, which keeps the graph queryable when a new language emitter adds kinds before the normalizer is updated. Pre-fresh databases without `pkg` or `file_imports` still build through the `loadFileRows` fallback, but the first build after upgrade should be `--fresh` to backfill package columns and the bind cache so later incremental passes are accurate.

For day-to-day maintenance: run plain `build` after edits, gate merges on `build --check`, use `repair-fts` when symbol search returns stale hits but structural queries look correct, and use `--fresh` when the store version changes or when `status` shows persistent drift. Keep `--jobs 0` unless profiling shows parse contention; the auto range `4-16` is chosen to saturate extraction without starving SQLite commit.

Sources: [cli/cmd/fabrik/graph.go:L79-L95](cli/cmd/fabrik/graph.go#L79-L95), [cli/cmd/fabrik/graph.go:L164-L209](cli/cmd/fabrik/graph.go#L164-L209), [cli/internal/graph/build.go:L19-L47](cli/internal/graph/build.go#L19-L47), [cli/internal/graph/build.go:L146-L225](cli/internal/graph/build.go#L146-L225)
