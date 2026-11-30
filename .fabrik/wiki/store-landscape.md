---
wiki_schema: 2
slug: store-landscape
title: Store Landscape
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/issuestore/open.go
    - cli/internal/memory/open.go
    - cli/internal/graph/build.go
    - cli/internal/canvasstore/boards.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Store Landscape

This page maps fabrik's five persistent stores, which files live where, and what crosses a repository or machine boundary. For the surrounding services and process layout, see [System Architecture](architecture.md). For how agents and tools read these stores, see [MCP Server Tools](mcp-server.md). For the user-facing commands that open and mutate them, see [CLI Command Surface](cli-entry.md).

## Overview

For the user, stores are invisible until they matter: issues keep per-repository work so a clone carries its own task list, memory keeps cross-repository facts and session continuity so a new checkout still knows prior decisions, the code graph keeps a derived index of the current checkout so navigation stays fast, canvas keeps planning boards outside any single checkout, and the wiki keeps generated documentation inside the repository it describes.

The concrete files are deliberately split. A repository owns `.fabrik/issues.db` for issues, `.fabrik/graph.db` for the derived code index, and `.fabrik/wiki/` for rendered pages plus `manifest.json`, `llms.txt`, `llms-full.txt`, and the fuzzy search index. The machine owns `~/.fabrik/memory.db` for long-lived memory and `~/.fabrik/canvas.db` for canvas projects and boards. Two environment overrides move the global side: `FABRIK_MEMORY_DIR` relocates the `~/.fabrik` directory used for memory, and `FABRIK_CANVAS_DIR` relocates the directory holding `canvas.db`. The one command string verified in the code read for this page is the recovery hint emitted when the wiki has never been built in the target directory: `fabrik wiki build`.

| Component | Location | Responsibility |
|---|---|---|
| Issue store | `.fabrik/issues.db` under repo root | Authoritative per-repo tasks, dependencies, and history |
| Code graph | `.fabrik/graph.db` under repo root | Derived file, symbol, import, and edge index of that checkout |
| Wiki output | `.fabrik/wiki/` under repo root | Generated pages, manifest, `llms.txt`, search index, optional static site |
| Memory | `~/.fabrik/memory.db` or `FABRIK_MEMORY_DIR/memory.db` | Global facts, sessions, and actor-scoped continuity |
| Canvas | `~/.fabrik/canvas.db` or `FABRIK_CANVAS_DIR/canvas.db` | Global canvas projects, boards, thoughts, and edges |

Sources: [cli/internal/store/paths.go:L21-L28](cli/internal/store/paths.go#L21-L28), [cli/internal/store/paths.go:L69-L82](cli/internal/store/paths.go#L69-L82), [cli/internal/store/paths.go:L84-L105](cli/internal/store/paths.go#L84-L105), [cli/internal/wiki/build.go:L462-L467](cli/internal/wiki/build.go#L462-L467)

## How it works

All five stores follow the same coarse shape: resolve a filesystem path from either a repository root or a global directory, apply pending schema migrations on open, hand back a narrowly scoped handle with a single-writer discipline, and leave synchronization to a layer above the open function. Issues, memory, graph, and canvas all open SQLite databases with `SetMaxOpenConns(1)` or an equivalent single-connection pool; the wiki instead reads and writes a directory tree of Markdown plus JSON with atomic file replacement. None of the `open` paths perform network I/O.

```mermaid
graph TD
  RepoRoot["store.RepoRoot<br/>store.IssuesDBPath<br/>store.GraphDBPath<br/>store.WikiDir"] --> IssueOpen["issuestore.Open<br/>issuestore.Store"]
  RepoRoot --> GraphOpen["graph.Open<br/>graph.DB"]
  RepoRoot --> WikiBuild["wiki.Build<br/>wiki.ReadPage<br/>wiki.ListManifest"]
  FabrikDir["store.FabrikDir<br/>store.MemoryDBPath<br/>store.CanvasDir<br/>store.CanvasDBPath"] --> MemOpen["memory.openDB<br/>memory.ensureDB<br/>memory.OpenReadOnly"]
  FabrikDir --> CanvasBoards["canvasstore.ensureDB<br/>canvasstore.CreateBoard<br/>canvasstore.GetBoard"]
  IssueOpen --> IssueMig["sqlmigrate.ApplySQLite issues<br/>checkMetaSchema"]
  MemOpen --> MemMig["sqlmigrate.ApplySQLite memory<br/>listen.SignalMemory"]
  GraphOpen --> GraphState["graph.loadFileRows<br/>graph.upsertFileRow<br/>graph.purgePath"]
  WikiBuild --> WikiCache["LoadManifest<br/>HashFiles<br/>pruneObsoletePages"]
  MemOpen --> MemSession["memory.NormalizeActor<br/>memory.OpenSessionID"]
  CanvasBoards --> BoardLife["scanBoard<br/>RenameBoard<br/>TouchBoard<br/>DeleteBoard"]
```

A typical lifecycle starts with path resolution, then migration, then use, then explicit release. `issuestore.Open(ctx, repoRoot)` computes `store.IssuesDBPath(repoRoot)`, runs the `issues` migrations, opens with the SQLite DSN helper, pings, and validates `meta.schema_version` against the binary's maximum before returning `Store{Repo, DB}`. `memory.openDB(ctx, create)` computes `store.MemoryDBPath()`, optionally skips creation when the caller only wants a read probe, runs the `memory` migrations, signals listeners when the schema changed, and either returns a shared singleton or a fresh handle. Canvas follows the same `ensureDB` plus `defer releaseDB(db)` pattern per board operation. Graph loading first snapshots `files(path, mtime, size, hash, pkg)` into `map[string]fileState`, then reuses in-memory extracts to rebuild the import map without re-reading sources twice. Wiki `Build` resolves the repo and output directory, gathers facts from the graph and repository, compares per-file hashes against the previous manifest, rewrites only changed pages atomically, prunes pages the new outline dropped, and finally rewrites `llms.txt`, `llms-full.txt`, `manifest.json`, and the search index.

Sources: [cli/internal/issuestore/open.go:L15-L41](cli/internal/issuestore/open.go#L15-L41), [cli/internal/memory/open.go:L38-L79](cli/internal/memory/open.go#L38-L79), [cli/internal/graph/build.go:L49-L79](cli/internal/graph/build.go#L49-L79), [cli/internal/wiki/build.go:L21-L42](cli/internal/wiki/build.go#L21-L42)

## Repo-local stores: issues, graph, and wiki

The issue store is the only repo-local store that is authoritative rather than derived. `Store` carries exactly two fields, `Repo string` and `DB *sql.DB`, so every query handle remembers which checkout owns it. `Open` creates the file on demand and applies `sql/issues` migrations before any SQL runs. `Close` is nil-safe and idempotent, `RepoPath` returns the owning root or empty string on a nil receiver, and `Commit` is an intentional no-op returning `nil`: durability comes from SQLite itself, not from a separate commit phase in this layer. Schema safety comes from `checkMetaSchema`, which reads `meta.value WHERE name = 'schema_version'`, tolerates a missing `meta` table on fresh databases, parses the stored integer with a strict digit-only `parseInt`, and rejects databases newer than the binary via `ErrSchemaNewer`. Worktree handling is resolved one layer below: repository discovery prefers the git main worktree root so linked worktrees share one `issues.db` instead of forking task state.

The graph store is a disposable derived cache over the same checkout. `loadFileRows` selects `path, mtime, size, hash, pkg` from `files` and falls back to a hash-less `path, mtime, size, hash` query for pre-fresh stores that lack newer columns, so an old `graph.db` degrades instead of failing the build. `fileRowInput` carries `rel, lang, mtime, size, hash, pkg, dirty` for each indexed file, and `upsertFileRow` persists it with `ON CONFLICT(path) DO UPDATE`, making re-indexing idempotent. Deletion is transactional: `deleteFile` opens a transaction, calls `purgePath` to remove matching `nodes`, `edges`, `edge_candidates`, `trigrams`, and `file_imports` rows, deletes the `files` row, and commits. `stampLastBuild` records wall-clock seconds in `meta(last_build)`. Crucially, `RefreshStale` is a documented no-op: reads never auto-heal stale data, and callers must invoke `Build`, `CheckStale`, or `RepairFTS` explicitly so staleness surfaces as a warning rather than a hidden write.

The wiki is a file tree, not a database connection. `Build` takes `BuildOpts` with `RepoPath`, `OutDir`, `Mode`, `Site`, `RootLLMsTxt`, `Fresh`, and `Concurrency`, plus an optional AI `Synthesizer`. It resolves the repo, loads wiki config for default mode and site flags, normalizes `auto|deterministic|ai`, gathers facts and outline specs, and reuses the previous manifest only when `ManifestSchemaVersion` matches and `Fresh` is false. Per-page workers compare `HashFiles(root, SourceFiles)` against `prev.SourceHashes` and reuse the on-disk page when hashes, relative path, and generator stamp all agree. New or changed pages render deterministically first, optionally attempt AI synthesis with repair and fallback, stamp provenance, extract headings, estimate tokens as `len/4`, and collect `PageRecord` entries. `writeAtomic` writes `dst.tmp` then renames, `pruneObsoletePages` deletes only manifest-listed paths that the new outline dropped while refusing absolute paths, `..` escapes, and anything under `site/`, `RenderLLMsTxt` and `RenderLLMsFullTxt` regenerate machine feeds, and `IndexWiki` rebuilds the fuzzy index. `ReadPage` and `ListManifest` never hash files or invoke git; they serve the cached manifest plus the last computed staleness flags.

Sources: [cli/internal/issuestore/open.go:L52-L62](cli/internal/issuestore/open.go#L52-L62), [cli/internal/graph/build.go:L253-L287](cli/internal/graph/build.go#L253-L287), [cli/internal/graph/build.go:L289-L330](cli/internal/graph/build.go#L289-L330), [cli/internal/wiki/build.go:L187-L206](cli/internal/wiki/build.go#L187-L206), [cli/internal/wiki/build.go:L310-L354](cli/internal/wiki/build.go#L310-L354)

## Global stores: memory and canvas

Memory is machine-global and actor-scoped. `store.MemoryDBPath` ignores any repository argument and resolves `FABRIK_MEMORY_DIR/memory.db` or `~/.fabrik/memory.db`, so two clones on one machine share facts unless the environment override points elsewhere. `openDB(ctx, create)` stats the path first when `create` is false and returns a nil handle without error if the file does not exist, which lets read probes distinguish missing state from failure. When creation is allowed it applies the `memory` migrations and calls `listen.SignalMemory()` only if the migration actually changed the schema. Connection handling has two modes behind `EnableSharedPool`: a process-wide singleton created once under `sync.Once` with `SetMaxOpenConns(1)`, or a fresh `sql.Open` plus `PingContext` per call that the caller must release. `ensureDB` forces creation, `OpenReadOnly` forbids it, `DB` is the create-path accessor, and `releaseDB`/`CloseDB` no-op when pooling is enabled or the handle is the shared singleton, preventing double-close of the global. Identity is normalized by `NormalizeActor`, which trims whitespace and maps empty to `"default"`, and continuity is looked up by `OpenSessionID`, which selects the single open `sessions.id WHERE ended_at IS NULL AND actor = ?` and returns empty string on `sql.ErrNoRows` rather than fabricating a session.

Canvas is also machine-global and explicitly never lives inside a repository. `store.CanvasDir` resolves `FABRIK_CANVAS_DIR` or `~/.fabrik`, and `store.CanvasDBPath` appends `canvas.db`; the source comment states the sidecar always lives there and never inside a repo, which keeps ephemeral planning boards, thoughts, and edges out of commits. Board operations all follow `ensureDB` then `defer releaseDB(db)`, so each call borrows the global handle briefly. `CreateBoard` trims the project id, rejects empty ids, verifies the parent row exists in `canvas_projects`, allocates `cb-` prefixed hash ids via `store.NewHashID`, stamps RFC3339 creation and update times, and inserts into `canvas_boards`. `GetBoard` validates the id shape with `requireID` and maps `sql.ErrNoRows` to a `canvas board %s not found` error. `ListBoards` filters by `project_id ORDER BY created_at ASC` and normalizes nil to an empty slice for stable encoding. `RenameBoard` trims the new title, bumps `updated_at`, checks `RowsAffected` to detect missing boards, and re-reads the row so the caller sees the fresh timestamp. `TouchBoard` bumps only `updated_at` for activity tracking. `DeleteBoard` deletes by id and relies on foreign-key cascades to remove child thoughts and edges, again verifying `RowsAffected` before reporting success.

Sources: [cli/internal/memory/open.go:L26-L36](cli/internal/memory/open.go#L26-L36), [cli/internal/memory/open.go:L81-L107](cli/internal/memory/open.go#L81-L107), [cli/internal/memory/open.go:L109-L123](cli/internal/memory/open.go#L109-L123), [cli/internal/canvasstore/boards.go:L35-L83](cli/internal/canvasstore/boards.go#L35-L83), [cli/internal/canvasstore/boards.go:L113-L192](cli/internal/canvasstore/boards.go#L113-L192)

## Versioning, staleness, and sync boundaries

Versioning means something different in each store, and that difference defines what may be synchronized. Issues and memory version their schemas with `sqlmigrate.ApplySQLite` under the `issues` and `memory` namespaces, plus a `meta.schema_version` row checked on open. The issue opener rejects a database newer than the binary instead of silently ignoring columns, while the memory opener broadcasts a listener signal when it actually migrates so watchers can refresh. Neither store versions individual rows in the open layer; history, if kept, lives in domain tables above it. Canvas ids are content-independent hash ids with human timestamps, not monotonic versions: ordering comes from `created_at`, freshness from `updated_at`, and containment from the `canvas_projects` foreign key. Graph rows version by content: `mtime`, `size`, and `hash` per path, with `pkg`, `lang`, and `dirty` as derived annotations. Wiki pages version by a triple of `SourceHashes`, relative output path, and generator stamp gated on `ManifestSchemaVersion`; a schema bump invalidates the entire incremental cache and forces full regeneration.

Staleness handling follows from that versioning. Issues fail fast on schema mismatch and otherwise trust SQLite reads. Memory distinguishes missing files from query errors in read-only opens and distinguishes no-open-session from failure in `OpenSessionID`. Graph refuses to self-heal on read: `RefreshStale` returns `nil` without touching the database so callers must choose an explicit rebuild or repair path, and stale state is expected to surface as a warning. Wiki separates build-time freshness from serve-time freshness: `Build` computes hashes and rewrites, while `ReadPage` and `ListManifest` serve whatever the last `CheckStatus` computed and default to not-stale when no status is cached, keeping reads cheap and side-effect free.

The sync boundary is therefore a filesystem boundary. Repo-local files under `.fabrik/` travel with the checkout when the user commits or pushes them and stay isolated per clone otherwise; worktree-aware root resolution prevents accidental forking of `issues.db`, atomic renames prevent half-written wiki pages from being committed, and prune logic never deletes unlisted or out-of-tree paths. Global files under `~/.fabrik/` or their `FABRIK_*_DIR` overrides never travel with a repository clone; they must be backed up, migrated, or shared at the machine level. Derived artifacts (`graph.db`, wiki pages, search indexes) are safe to delete and rebuild from sources, while authoritative artifacts (`issues.db` per repo, `memory.db` and `canvas.db` per machine) are not. The no-op `Commit` on the issue store and the no-op `RefreshStale` on the graph store both encode the same rule: persistence and freshness decisions happen explicitly in domain operations, not as side effects of opening or reading a store.

Sources: [cli/internal/issuestore/open.go:L64-L93](cli/internal/issuestore/open.go#L64-L93), [cli/internal/memory/open.go:L50-L56](cli/internal/memory/open.go#L50-L56), [cli/internal/graph/build.go:L16-L30](cli/internal/graph/build.go#L16-L30), [cli/internal/wiki/build.go:L500-L517](cli/internal/wiki/build.go#L500-L517), [cli/internal/wiki/build.go:L519-L560](cli/internal/wiki/build.go#L519-L560)
