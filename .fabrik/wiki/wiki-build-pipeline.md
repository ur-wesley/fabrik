---
wiki_schema: 2
slug: wiki-build-pipeline
title: Wiki Build Pipeline
kind: subsystem
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/wiki/build.go
    - cli/internal/wiki/facts.go
    - cli/internal/wiki/synthesis.go
    - cli/internal/wiki/render.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Wiki Build Pipeline

This page covers how the wiki build turns code-graph facts and subsystem structure into a validated set of Markdown pages, indexes, and machine artifacts with traceable provenance. For the end-to-end command workflow that triggers a build, see [Generating a Wiki](generating-a-wiki.md); for how readers navigate and query the result, see [Wiki Site Search](wiki-site-search.md); for where this pipeline fits in the overall output, see [Generated Wiki](generated-wiki.md).

## Overview

The Wiki Build Pipeline is what the user meets when they run `fabrik wiki build` in a repository. One invocation produces a complete, browsable wiki directory: human-readable Markdown pages (`index.md`, `getting-started.md`, `architecture.md`, per-section and per-subsystem pages, `development.md`), plus `manifest.json`, `llms.txt`, `llms-full.txt`, a fuzzy full-text index (`wiki.db`), and optionally a static `site/` bundle and a root-level `llms.txt` copy. A failed or missing build is explicit: reading a page before building returns `wiki not built yet in <outDir> (run: fabrik wiki build)`.

The build has three modes, selected through the `mode` build option (falling back to config `Mode`): `deterministic`, `ai`, and `auto`. In `deterministic` mode every page body comes from local renderers with no network synthesis. In `ai` mode the pipeline requires an available synthesizer and fails fast with `fabrik wiki: AI mode requested but no ACP provider is configured/available` when none is present. In `auto` mode it probes the injected `Synthesizer` and uses it when `Available` returns true, otherwise it stays deterministic. The effective generator string (`deterministic` or the synthesizer name) is recorded and travels with every page.

Users observe the build as a staged progress stream: `graph` (indexing the code graph and extracting facts), `planning` (AI outline, or `Reusing the existing outline` on update builds), `outline` (planned page count), `writing` (per-page `writing` / `cached` / `updated` / `reanchored` / `kept` / `done` / `failed` states), `indexing` (fuzzy search indexing), `site` (static export), and `done` (partitioned counts `PagesWritten` plus `PagesCached` plus `PagesUpdated` plus `PagesReanchored` plus `PagesKept` plus `PagesFailed` equals total). Rebuilds are incremental by default: a current-schema manifest feeds outline reuse (`OutlineFromManifest`) and per-page tiers (`reuse` / `reanchor` / `edit` / `write`) driven by `SourceHashes`, `BodyHash` hand-edit detection, and content-addressed snapshots, while `Fresh` forces regeneration and `Replan` forces a new outline before updating pages. The files on this page expose no GUI screen or MCP tool of their own; the integration surface is `Build`, `ReadPage`, and `ListManifest`, with configuration keys `Mode`, `Site`, and `RootLLMsTxt` plus `BuildOpts.Fresh`, `Replan`, and `Concurrency` controlling mode, site export, and root `llms.txt` duplication.

Sources: [cli/internal/wiki/build.go:L31-L58](cli/internal/wiki/build.go#L31-L58), [cli/internal/wiki/build.go:L91-L133](cli/internal/wiki/build.go#L91-L133), [cli/internal/wiki/build.go:L331-L365](cli/internal/wiki/build.go#L331-L365)

## How it works

The pipeline is a single orchestrator, `Build`, operating on one shared `RepoFacts` through outline planning, concurrent page workers, and serial artifact assembly.

```mermaid
flowchart TB
  Build["Build<br/>build.go:21"] --> GatherFacts["GatherFacts<br/>facts.go:125"]
  GatherFacts --> RepoFacts["RepoFacts<br/>facts.go:24"]
  RepoFacts --> outlineSpecs["outlineSpecs<br/>render.go:215"]
  outlineSpecs --> DefaultOutline["DefaultOutline<br/>render.go:15"]
  DefaultOutline --> PageSpec["PageSpec<br/>outline plan"]
  PageSpec --> OutlineFromManifest["OutlineFromManifest<br/>outline_reuse.go:6"]
  OutlineFromManifest --> planOutlineExtension["planOutlineExtension<br/>build_page.go:348"]
  planOutlineExtension --> pageBuilder["pageBuilder.processPage<br/>build_page.go:192"]
  PageSpec --> pageBuilder
  pageBuilder --> RenderDeterministicPage["RenderDeterministicPage<br/>render.go:274"]
  RenderDeterministicPage --> StampProvenance["StampProvenance<br/>render.go:300"]
  pageBuilder --> synthesizeGatedPage["synthesizeGatedPage<br/>AI path"]
  pageBuilder --> editGatedPage["editGatedPage<br/>AI edit path"]
  pageBuilder --> ReanchorCitations["ReanchorCitations<br/>re-anchor path"]
  synthesizeGatedPage --> StampProvenance
  editGatedPage --> StampProvenance
  ReanchorCitations --> StampProvenance
  StampProvenance --> Manifest["Manifest<br/>+ manifest.json"]
  StampProvenance --> RenderLLMsTxt["RenderLLMsTxt<br/>render.go:408"]
  Manifest --> SaveSnapshots["SaveSnapshots+GCSnapshots<br/>sources.go:22"]
  SaveSnapshots --> IndexWiki["IndexWiki"]
  SaveSnapshots --> ExportSite["ExportSite"]
```

`Build` starts by deferring `invalidateWikiCaches` so a rewrite never serves stale status or manifest afterwards, then resolving the repository and output directory (`ResolveRepo`, `ResolveOutDir`, `LoadConfig`), normalizing `mode`, and resolving `wantSite` and `wantRootLLMs` from explicit options over config. It then calls `CollectProvenance` once with the chosen generator, so every later page carries the same build identity. Progress emission is serialized with a mutex because page workers run concurrently; each event is stamped with `RunID`, `RepoPath`, `Provider`, `Model`, and elapsed milliseconds.

Fact gathering always runs first under the `graph` stage. `GatherFacts` opens or builds the code graph, takes a `WikiSnapshot`, filters non-product paths, and fills `RepoFacts` with repository name, summary, languages, top directories, key files, capabilities, subsystems, modules, god nodes, and lookup maps (`SymbolByID`, `CommByID`). The outline starts as `facts.outlineSpecs()`, which memoizes `DefaultOutline` behind a `sync.Once` and hands each caller a copy so concurrent workers cannot mutate the shared plan. When a current-schema manifest exists and neither `Fresh` nor `Replan` is set and the manifest already holds AI pages (`manifestHasAIPages`), the build rebuilds specs with `OutlineFromManifest` (dropping source files that no longer exist, marking pages left with no files as `missing`), emits `Reusing the existing outline`, reuses `RepoSummary`, and asks `planOutlineExtension` to cover `UncoveredSubsystems` (subsystems with at least 3 files none of the reused specs cite) via `MergeExtension`. Only when AI is enabled and the outline was not reused does `planOutlineWithRepair` replace the structural specs and optionally refresh `RepoSummary`; on planner failure the build appends an `outline planning fallback to structural layout` warning and continues deterministically rather than aborting.

Page rendering fans out over the specs with a semaphore-bounded worker pool (default concurrency `3` when `Concurrency <= 0`) coordinated by `pageBuilder.processPage`. Each worker computes `HashFiles(root, spec.SourceFiles)`, derives a `relPrefix` of repeated `../` from the slash count in `RelPath` for correct nested `llms.txt` links, and loads the previous record by slug when its stored `Path` equals the current `RelPath` and the file still exists non-blank on disk. A page whose slug is in `missing` (all source files gone) is kept as `cached` and marked stale with `source files missing`. Otherwise the worker diffs hashes against snapshots with `pageChanges` (`SnapshotPath` plus diff), detects hand edits by comparing `BodyHash` of the on-disk body against the stored `BodyHash` (a hand-edited page is treated as AI so a deterministic build never overwrites it), and classifies the update with `ClassifyPageUpdate` (`TierReuse` / `TierReanchor` / `TierEdit` / `TierWrite`). `reuse` clears `Stale`, refreshes only `ParentSlug` and `Order`, and emits `Unchanged` without rewriting. `reanchor` shifts citations deterministically with `ReanchorCitations` only when every change carries usable hunks and no hunk overlaps a cited range, otherwise it falls back to edit (or to `kept` with `sources changed; AI page kept as written` in deterministic mode). `edit` calls `editGatedPage` with `CurrentBody` plus `Changes`; on failure it leaves file, hashes, and body hash untouched so the next build retries, marks the record stale with `update failed: <reason>`, and warns `<title>: update failed, kept previous version (<reason>)`. `write` renders `RenderDeterministicPage` then optionally calls `synthesizeGatedPage` with the page spec, full outline, up to 40 ranked symbols from `pageSymbols`, facts, and provenance. A failed AI page keeps its deterministic body but is stamped `deterministic` so the next build retries it instead of caching it as valid AI output; successful AI bodies pass through `ensureValidMermaidFences` to close an unbalanced fence. Every written body is then sealed with `StampProvenance` via `record` (headings extracted, tokens estimated as `len(bytes)/4`), and the outcome (record plus content plus `cached` / `reanchored` / `updated` / `kept` / `done` / `failed` status) is stored by index.

Assembly is serial after `Wait` and cancellation checks. Workers never write directly; the main goroutine iterates outcomes in outline order, performs atomic writes (`writeAtomic` via temp file plus rename), counts `cached` / `updated` / `reanchored` / `kept` / `failed` / written, prunes obsolete pages listed by the prior manifest but dropped from the new outline, and then writes `llms.txt`, root `llms.txt` when requested, `llms-full.txt`, and `manifest.json`. Snapshots come only after the manifest is on disk via `SaveSnapshots` plus `GCSnapshots`, so a cancelled or failed build leaves the previous manifest and the snapshots it references untouched, with failures demoted to `source snapshot warning` and `source snapshot cleanup warning`. Only then do `IndexWiki` and `ExportSite` run, with failures demoted to warnings (`search index warning`, `site export warning`) so a good wiki is never discarded because an auxiliary index failed. The final `BuildResult` reports `OutDir`, `SiteDir`, `ModeUsed`, `Generator`, `PagesTotal`, `PagesWritten`, `PagesSkipped`, `PagesFailed`, `PagesUpdated`, `PagesReanchored`, `PagesKept`, capability count, indexed chunks, provenance, warnings, and elapsed time.

| Component | Location | Responsibility |
|---|---|---|
| `Build` | `cli/internal/wiki/build.go:L21-L366` | Resolve config, gather facts, reuse or plan outline, coordinate workers, assemble artifacts |
| `pageBuilder.processPage` | `cli/internal/wiki/build_page.go:L192-L256` | Decide per-page `reuse` / `reanchor` / `edit` / `write` via hashes, `BodyHash`, and snapshots |
| `OutlineFromManifest` / `UncoveredSubsystems` / `MergeExtension` | `cli/internal/wiki/outline_reuse.go:L6-L33`, `cli/internal/wiki/outline_reuse.go:L36-L63`, `cli/internal/wiki/outline_reuse.go:L68-L88` | Rebuild stable outline, find uncovered subsystems, merge extension pages |
| `RepoFacts` | `cli/internal/wiki/facts.go:L24-L44` | Shared immutable-after-outline fact store plus memoized outline |
| `DefaultOutline` / `outlineSpecs` | `cli/internal/wiki/render.go:L15-L117`, `cli/internal/wiki/render.go:L215-L221` | Deterministic page plan shared by build and render workers |
| `RenderDeterministicPage` | `cli/internal/wiki/render.go:L274-L291` | Tier-1 body per page `Kind` without frontmatter or banner |
| `SaveSnapshots` / `GCSnapshots` | `cli/internal/wiki/sources.go:L22-L54`, `cli/internal/wiki/sources.go:L65-L84` | Store content-addressed source blobs after manifest write and GC unreferenced blobs |
| `IndexWiki` / `ExportSite` | `cli/internal/wiki/build.go:L314-L329` | Post-write search index and optional static site bundle |

Sources: [cli/internal/wiki/build.go:L98-L171](cli/internal/wiki/build.go#L98-L171), [cli/internal/wiki/render.go:L213-L221](cli/internal/wiki/render.go#L213-L221), [cli/internal/wiki/build_page.go:L192-L256](cli/internal/wiki/build_page.go#L192-L256), [cli/internal/wiki/build.go:L228-L312](cli/internal/wiki/build.go#L228-L312)

## Fact extraction and synthesis

Facts are the only input synthesis is allowed to use, and subsystems plus modules are how those facts become pages.

`GatherFacts` builds the fact base in a fixed order. It opens the graph database and, on an unsupported schema, attempts `FreshBuild` before reopening; if the database reports not-indexed or stale status it rebuilds, collecting warnings instead of failing when the graph is degraded. `WikiSnapshot` output is immediately passed through `filterNonProductGraph`, which drops files, symbols, edges, routes, and process steps under non-product folders from the in-memory snapshot without touching the database itself, so every downstream wiki claim describes product code only. The function then indexes symbols by ID, collects god nodes (`Godnode == 1`), and indexes communities by ID for later joins.

Textual and structural facts come next. `RepoSummary` is the first prose paragraph of `README.md` (headings, badges, HTML, and fenced code skipped), truncated to 280 runes, with a generated fallback sentence when no README paragraph exists. `summarizeFiles` counts indexed files by language (empty language becomes `other`) and by top-level directory (`(root)` for path-less files), sorting by descending count then name. `discoverKeyFiles` checks a fixed candidate list — `README.md`, `AGENTS.md`, `CLAUDE.md`, `DESIGN.md`, `PLAYBOOK.md`, `package.json`, `go.mod`, `Cargo.toml`, `pyproject.toml`, `mise.toml`, `Makefile`, `Taskfile.yml`, `Taskfile.yaml`, `justfile`, `.fabrik/config.yaml` — and keeps only paths that exist as files. `DiscoverSubsystems` and `buildModuleSummaries` provide the two complementary decompositions: subsystems by directory structure and modules by Louvain community.

Module synthesis is fully deterministic and capped. `buildModuleSummaries` groups symbols with `Community > 0` by community, collects distinct non-generated file paths per community, derives a human title from the community label (or `Community <id>`), slugifies it (`[^a-z0-9]+` to hyphens, lowercased, trimmed, with `module-<id>` fallback and `-<id>` disambiguation), computes a dominant directory by majority vote over file parent directories, and stops after `maxModulePages` (14) communities. These `ModuleSummary` values carry `Community`, `Slug`, `Title`, `Dir`, `Files`, and `Symbols`, and they feed both outline-adjacent navigation and the `ArchitectureMermaid` diagram, which ranks modules by `degree*3 + symbol count`, shows at most 12 nodes plus an `other` rollup, and keeps at most 16 cross-community edges with numeric labels on the top 8.

Capability discovery turns runnable reality into user-facing recipes across seven sources:

| # | Source | Example `How` | Category |
|---|---|---|---|
| 1 | `package.json` scripts (root and `gui/frontend`) | `bun run check` with `cd` prefix for nested manifests | `task` |
| 2 | Go modules (`go.mod`, `cli/go.mod`, `gui/go.mod`) | `go test ./... && go vet ./...` | `task` |
| 3 | `Makefile` targets (non-indented `name:` lines) | `make <target>` with `Makefile:<line>` ref | `task` |
| 4 | `mise.toml` `[tasks.<name>]` sections | `mise run <name>` with `mise.toml:<line>` ref | `task` |
| 5 | `.fabrik/flows/*.yaml` with `slug`/`title` | `fabrik flow run <slug>` | `flow` |
| 6 | Graph routes (`Method`, `Pattern`, `Handler`, `Framework`) | `GET /path -> handlerID` | `route` |
| 7 | Graph processes (first 15) | `Starts at <entryID>` with `path:line` ref | `entry` |

Page-level synthesis narrows this global fact set per page. `pageSymbols` filters graph symbols to those whose `Path` appears in the page `SourceFiles`, sorts exported symbols first, then by descending pagerank, then path and line, and caps the result at `maxPageSymbols` (40) lightweight `SymbolRef` records (`Name`, `Kind`, `Path`, `Signature`, `Doc`, `Line`, `EndLine`). `DefaultOutline` assigns each page its `SourceFiles` budget by importance: the `index` page gets key files plus the top 10 pagerank-ranked non-generated files, `architecture` gets the top 25, each subsystem page gets up to 40 of its own files, and section pages get up to 25 of their aggregated subsystem files ordered by file score. Outline slugs are at most three segments; lone self-named sections collapse to one page, container folders fold away, and `subsystemPageSlugs` guarantees uniqueness against fixed slugs (`index`, `getting-started`, `architecture`, `development`) with numeric suffixes. Cross-page links use `RelLink`, which computes forward-slash relative paths (for example from `cli/wiki.md` to `index.md`) by stripping the common directory prefix and emitting the required `../` segments.

Sources: [cli/internal/wiki/facts.go:L125-L180](cli/internal/wiki/facts.go#L125-L180), [cli/internal/wiki/facts.go:L302-L359](cli/internal/wiki/facts.go#L302-L359), [cli/internal/wiki/facts.go:L389-L551](cli/internal/wiki/facts.go#L389-L551), [cli/internal/wiki/synthesis.go:L16-L32](cli/internal/wiki/synthesis.go#L16-L32), [cli/internal/wiki/synthesis.go:L40-L76](cli/internal/wiki/synthesis.go#L40-L76)

## Provenance, caching, and incremental rebuilds

Every page carries machine-checkable provenance so readers and agents can tell what generated it, from which commit, and from which sources.

`StampProvenance` first strips any existing frontmatter and banner with `StripFrontmatterAndBanner` (removing a leading `---` YAML block and a leading `> **Fabrik Wiki**` quote line), making stamping idempotent across rebuilds and safe to apply to AI bodies that echo the template. It then marshals fresh YAML frontmatter with `wiki_schema` (current `ManifestSchemaVersion`), `slug`, `title`, `kind`, `generated_at`, `version`, `git_branch`, `git_commit`, `git_dirty`, `fabrik_version`, `generator`, and `source_files`, followed by a one-line banner quoting version, `branch@shortCommit (clean|dirty)` or `no-git`, generation timestamp, generator name, and a depth-correct relative link to `llms.txt` (for example `llms.txt` from the root versus `../llms.txt` from a nested page). Because the frontmatter schema version is shared with the manifest, a schema change invalidates the entire incremental cache: only a previous manifest with matching `SchemaVersion` may supply reusable page records, preventing old layouts or fallback bodies stamped with a stale AI generator from being treated as current.

Staleness and headings are tracked separately from bodies. `ExtractHeadings` scans the stripped body for `#` through `####` headings outside fenced code blocks, normalizes anchors to lowercase alphanumerics and hyphens (`section` fallback, `-2`/`-3` suffixes for duplicates), and stores level, title, and anchor for table-of-contents and search anchors. `ReadPage` and `ListManifest` never execute graph or file hashing; they load the manifest through an mtime-keyed cache and overlay staleness flags from the last cached status check, which may lag edits until the next status run. `ReadPage` also serves the special slugs `llms` and `llms-full` directly from `llms.txt` and `llms-full.txt`, and resolves ordinary pages by slug or by path without the `.md` suffix.

The incremental cache is tiered per page. A previous record is usable only when its stored `Path` equals the current `RelPath` and the page file still exists non-blank; `missing` slugs (all source files gone) stay `cached` but stale with `source files missing`. Otherwise `pageChanges` diffs every hash that differs against its `.sources` snapshot, hand edits are detected via `BodyHash`, and `ClassifyPageUpdate` picks `TierReuse` (no changes, `Unchanged`, `Stale` cleared, `ParentSlug`/`Order` refreshed without rewriting, counting toward `PagesSkipped`), `TierReanchor` (shift citations with `ReanchorCitations` when hunks are usable and avoid cited ranges, counting toward `PagesReanchored`, marked stale with `sources changed; AI page only re-anchored` in deterministic builds), or `TierEdit` (update the current body from diffs via `editGatedPage`, counting toward `PagesUpdated`; on failure the file, hashes, and body hash are left untouched so the next build retries, the record stays stale with `update failed: <reason>`, and the build warns `<title>: update failed, kept previous version (<reason>)` counting toward `PagesKept`). New pages, pages without a previous body, and `Fresh` builds take the `write` path. Obsolete pages are pruned only when the previous manifest listed them and the new outline dropped them; `safeRelPagePath` rejects empty, absolute, and `..`-escaping paths, anything under `site/` is never touched, and ancestor directories are removed deepest-first only when they become empty, with the output directory itself always kept.

Sources: [cli/internal/wiki/render.go:L300-L364](cli/internal/wiki/render.go#L300-L364), [cli/internal/wiki/render.go:L370-L405](cli/internal/wiki/render.go#L370-L405), [cli/internal/wiki/build_page.go:L192-L262](cli/internal/wiki/build_page.go#L192-L262), [cli/internal/wiki/build.go:L493-L552](cli/internal/wiki/build.go#L493-L552)

## Configuration, outputs, and edge cases

Build behavior is controlled by a small set of options layered over repository config, and every stage has a defined degradation path.

`BuildOpts` fields observed in the orchestrator are `RepoPath`, `OutDir`, `Mode`, `Site` plus `SiteSet`, `RootLLMsTxt`, `Concurrency`, `Fresh`, `Replan`, `Progress`, `RunID`, `Provider`, and `Model`. Repository defaults come from `LoadConfig`: `Mode` supplies the mode when the option is empty (with `auto|deterministic|ai` enforced and any other value rejected), `Site` supplies the static-export flag when `SiteSet` is false, and `RootLLMsTxt` ORs with the option to also write `llms.txt` at the repository root. `Fresh` forces regeneration while `Replan` forces a new outline before updating pages. Output resolution creates the directory eagerly, and all page writes go through `writeAtomic` so an interrupted build never leaves a half-written Markdown file. Token estimates use integer division of byte length by four with a minimum of one for non-empty pages, which keeps `llms.txt` cost annotations stable without a tokenizer dependency.

| Output | Path | Contents |
|---|---|---|
| Wiki pages | `<outDir>/**/*.md` | Stamped Markdown per `PageSpec.RelPath` with frontmatter, banner, deterministic or AI body |
| Catalog | `<outDir>/manifest.json` | `SchemaVersion`, `RepoName`, `RepoSummary`, `Provenance`, ordered `Pages`, `Capabilities`, optional `SiteDir` |
| Agent map | `<outDir>/llms.txt` (optionally `<root>/llms.txt`) | Repo header, ordered page index with token estimates, top 30 capabilities, machine artifact links |
| Agent corpus | `<outDir>/llms-full.txt` | Header plus every page body concatenated behind `FILE: <path>` separators |
| Search index | `<outDir>/wiki.db` | Fuzzy full-text plus trigram chunks built by `IndexWiki` from page contents and capabilities |
| Static bundle | `<outDir>/site/` | Exported navigable site when site export is enabled |
| Source snapshots | `<outDir>/.sources/<sha256>` | Content-addressed blobs written by `SaveSnapshots` per `SourceHashes` and pruned by `GCSnapshots` to power diff-based updates |

Edge cases favor a usable wiki over a failed build. Missing or stale graph data becomes warnings (`graph open skipped`, `graph build warning`, `graph snapshot warning`) rather than errors. AI outline failures fall back to the structural layout with a warning, outline repairs surface as `outline: repaired <n> issue(s)`, and outline extensions degrade to `outline extension skipped: <reason>` without changing existing slugs. Per-page AI failures keep deterministic bodies while counting toward `PagesFailed` and emitting `AI synthesis failed; kept deterministic <title>` progress plus a `<title>: written without AI (<reason>)` warning; failed AI edits instead keep the previous version, mark it stale, and count toward `PagesKept`. Post-write failures in snapshots, search indexing, and site export are warnings only (`source snapshot warning`, `source snapshot cleanup warning`, `search index warning`, `site export warning`). Cancellation is honored at worker entry and after fan-out, mapping `context.Canceled` to a `cancelled` stage and other context errors to `error`. Empty page files on disk are never treated as cache hits, and `ensureValidMermaidFences` repairs an unbalanced fence by appending a closing fence instead of discarding an otherwise valid AI body.

Sources: [cli/internal/wiki/build.go:L29-L43](cli/internal/wiki/build.go#L29-L43), [cli/internal/wiki/build.go:L278-L347](cli/internal/wiki/build.go#L278-L347), [cli/internal/wiki/render.go:L408-L459](cli/internal/wiki/render.go#L408-L459), [cli/internal/wiki/facts.go:L561-L599](cli/internal/wiki/facts.go#L561-L599)
