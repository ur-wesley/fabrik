---
wiki_schema: 2
slug: generating-a-wiki
title: Generating a Wiki
kind: topic
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/cmd/fabrik/wiki.go
    - cli/internal/wiki/build.go
    - cli/internal/wiki/outline.go
    - gui/frontend/src/features/overview/overview-hero.tsx
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Generating a Wiki

This page shows how to generate a wiki, preview it locally, and control what it contains through configuration and outline repair. It sits under [Generated Wiki](generated-wiki.md). For the internals of facts, synthesis, and site export, see [Wiki Build Pipeline](wiki-build-pipeline.md); for querying a finished wiki, see [Wiki Site Search](wiki-site-search.md).

## Overview

For the user, generating a wiki turns the current repository into a browsable set of Markdown pages plus `llms.txt`, `llms-full.txt`, `manifest.json`, a search index (`wiki.db`), and an optional static HTML site under `site/`. You run one command and get a version-stamped, git-aware document set you can read in the terminal, preview in a browser, or open inside the overview screen in `wiki` mode.

The CLI entry point is `fabrik wiki`, defined as a parent command with eight subcommands. The commands you will use most are:

| Task | Example invocation |
|------|--------------------|
| Full or incremental build | `fabrik wiki build --mode auto --concurrency 3` |
| Plan a new outline, then update incrementally | `fabrik wiki build --replan` |
| Force full rebuild | `fabrik wiki build --fresh --mode deterministic` |
| Build without static site | `fabrik wiki build --site=false` |
| Also write `llms.txt` at repo root | `fabrik wiki build --root-llms-txt` |
| Custom output dir, machine output | `fabrik wiki build --out .fabrik/wiki --json` |
| Check freshness | `fabrik wiki status` |
| List pages and capabilities | `fabrik wiki list` |
| Print one page | `fabrik wiki show generating-a-wiki` |
| Print machine summaries | `fabrik wiki show llms` / `fabrik wiki show llms-full` |
| Export site only | `fabrik wiki site --site-out ./public-wiki` |
| Preview with live search and ask API | `fabrik wiki serve --port 4321 --open` |

`fabrik wiki build` accepts `--mode auto|deterministic|ai` (default from config or `auto`), `--fresh`, `--replan`, `--site` (default `true`), `--root-llms-txt`, `--out`, `--provider`, `--model`, `--concurrency` (default `3`), and `--json`. By default an update build changes only what the code changes affected: it keeps the outline, rewrites only the pages whose cited sources changed (editing them in place), shifts citation line numbers without AI where it can, and keeps the previous page when an update fails. Pages you edited by hand are used as the base for the update. `fabrik wiki status` exits with code `2` when the wiki is missing or stale. `fabrik wiki search <query>` defaults to `--limit 15`. `fabrik wiki serve` defaults to `127.0.0.1:4321` and optionally opens the system browser via `rundll32` on Windows, `open` on macOS, or `xdg-open` elsewhere.

In the GUI you meet the same wiki on the overview screen. The top `OverviewHero` header shows the repository display name, its parent path, and badges for `Fabrik`, `Not initialized`, `No .git`, and `Graph`, plus actions for `Open Terminal`, `Open in Code Editor`, `Reveal in Explorer`, `Refresh project overview`, and `Initialize Fabrik`. Below the header, the `Tabs` row switches the overview subroute between `Code` and `Wiki`, showing a page-count `Badge` and a stale dot on the `Wiki` tab when the cached status reports stale. Configuration lives in the `wiki:` block of `.fabrik/config.yaml` with keys `dir`, `mode`, `site`, and `root_llms_txt`; defaults are `dir: .fabrik/wiki`, `mode: auto`, `site: true`, `root_llms_txt: false`.

Sources: [cli/cmd/fabrik/wiki.go:L16-L34](cli/cmd/fabrik/wiki.go#L16-L34), [cli/cmd/fabrik/wiki.go:L36-L100](cli/cmd/fabrik/wiki.go#L36-L100), [cli/cmd/fabrik/wiki.go:L286-L320](cli/cmd/fabrik/wiki.go#L286-L320), [cli/internal/wiki/config.go:L17-L46](cli/internal/wiki/config.go#L17-L46), [gui/frontend/src/features/overview/overview-hero.tsx:L65-L73](gui/frontend/src/features/overview/overview-hero.tsx#L65-L73), [gui/frontend/src/features/overview/overview-hero.tsx:L149-L177](gui/frontend/src/features/overview/overview-hero.tsx#L149-L177)

## How it works

`Build` is the orchestrator. It resolves paths and config, gathers repository facts, reuses or plans the page outline, renders pages in parallel with an incremental update cache, then writes derived artifacts, snapshots sources, indexes search, and optionally exports the site. Reads (`ReadPage`, `ListManifest`) never run git or hash files; they serve the cached `manifest.json` plus the last computed status.

```mermaid
graph TD
  CLI["newWikiBuildCmd<br/>cli/cmd/fabrik/wiki.go"]
  API["canvasapi.WikiBuild<br/>canvasapi.WikiServeSite"]
  Build["Build<br/>cli/internal/wiki/build.go"]
  BuildOpts["BuildOpts"]
  LoadConfig["LoadConfig"]
  GatherFacts["GatherFacts"]
  OutlineReuse["OutlineFromManifest / manifestHasAIPages"]
  Uncovered["UncoveredSubsystems"]
  PlanExt["planOutlineExtension"]
  PlanRepair["planOutlineWithRepair"]
  ValidateOutline["ValidateOutline"]
  PageBuilder["pageBuilder.processPage"]
  Reuse["reuse"]
  Reanchor["reanchor / ReanchorCitations"]
  Edit["edit / editGatedPage"]
  Write["write / synthesizeGatedPage"]
  Snapshots["SaveSnapshots / GCSnapshots"]
  Prune["pruneObsoletePages"]
  IndexWiki["IndexWiki"]
  ExportSite["ExportSite"]
  Manifest["Manifest / PageRecord"]
  ReadPage["ReadPage / ListManifest"]
  HeroTabs["OverviewHero Tabs Code/Wiki"]

  CLI --> API
  API --> Build
  BuildOpts --> Build
  LoadConfig --> Build
  Build --> GatherFacts
  GatherFacts --> OutlineReuse
  OutlineReuse --> Uncovered
  Uncovered --> PlanExt
  OutlineReuse --> PlanRepair
  PlanRepair --> ValidateOutline
  ValidateOutline --> PageBuilder
  PageBuilder --> Reuse
  PageBuilder --> Reanchor
  PageBuilder --> Edit
  PageBuilder --> Write
  Reuse --> Manifest
  Reanchor --> Manifest
  Edit --> Manifest
  Write --> Manifest
  Manifest --> Snapshots
  Snapshots --> Prune
  Prune --> IndexWiki
  IndexWiki --> ExportSite
  Manifest --> ReadPage
  ReadPage --> HeroTabs
```

The lifecycle in `Build` is strictly ordered. It records `start`, defers `invalidateWikiCaches`, resolves the repo root with `ResolveRepo`, loads config with `LoadConfig`, and normalizes `mode`. An empty `--mode` falls back to `cfg.Mode`; anything outside `auto|deterministic|ai` is rejected. `wantSite` prefers the explicit `--site` flag (`SiteSet`) and otherwise uses `cfg.Site`; `wantRootLLMs` is the OR of `--root-llms-txt` and `cfg.RootLLMsTxt`. Mode `ai` requires a non-nil, available `Synthesizer` or the build fails; mode `auto` uses AI only when the synthesizer reports available, otherwise it stays `deterministic` and records `generator` as either the synthesizer name or `"deterministic"`.

`CollectProvenance` stamps version, branch, commit, dirty flag, and generator before any page work. `GatherFacts` indexes the code graph and extracts `RepoFacts` (repo name, key files, capabilities, graph files). When a current-schema manifest exists and `--fresh` and `--replan` are both unset and the manifest has AI pages (`manifestHasAIPages`), the builder reuses the outline with `OutlineFromManifest(prevManifest, exists)`: source files that no longer exist are dropped, and a page left with no files is kept but marked in `missingSlugs` as `source files missing`. In AI mode the reused outline keeps `RepoSummary` from the previous manifest and is extended with `planOutlineExtension` for `UncoveredSubsystems(facts, specs, 3)` (subsystems with at least 3 files none of the pages cite), merged with `MergeExtension` without touching existing slugs. Only when the outline is not reused and `useAI` holds does the builder call `planOutlineWithRepair` with `OutlinePlanRequest{RepoPath, RepoName, Facts, Provenance}` and `knownOutlineFiles(facts)`; on planner error it appends `outline planning fallback to structural layout: ...` to `warnings` and keeps the structural `facts.outlineSpecs()`. On success it replaces `specs` with the planned specs, surfaces up to three repair notes as `outline: repaired N issue(s): ...`, and adopts a non-empty `planned.repoSummary` as `facts.RepoSummary`.

Page rendering is a bounded worker pool driven by `pageBuilder`. `concurrency` defaults to `3` when `opts.Concurrency <= 0`; a `sem` channel plus `WaitGroup` and an atomic `completed` counter drive progress events with stages `graph`, `planning`, `outline`, `writing`, `indexing`, `site`, `done`, `error`, or `cancelled`. Each worker runs `processPage(sp)`: it hashes sources with `HashFiles(root, sp.SourceFiles)`, reads the previous page file when the slug and `RelPath` match, and decides between `reuse` (unchanged, `cached`), `reanchor` (shift citations deterministically, `reanchored`), `edit` (AI edit from `CurrentBody` plus `Changes`, `updated`), and `write` (full `RenderDeterministicPage` plus gated synthesis, `done`/`failed`). Hand edits are detected with `BodyHash` versus the stored `BodyHash`; a hand-edited page is never replaced with a deterministic body. Diffs come from `pageChanges` against `.sources` snapshot blobs via `DiffFile`; `ClassifyPageUpdate` picks the tier, and `usableHunks` plus `CitedRanges`/`ReanchorCitations` guard the no-AI citation shift. A failed AI synthesis in `write` keeps the deterministic body but stamps `recGenerator = "deterministic"` so the next build retries it, and records `<Title>: written without AI (<reason>)`; a failed `edit` keeps the previous file, hashes, and body hash exactly as they were and records `<Title>: update failed, kept previous version (<reason>)` with `StaleReasons ["update failed: ..."]`. Every body is stamped with provenance and relative prefix (`../` per `/` in `RelPath`), headings are extracted after stripping frontmatter, tokens are estimated as `len(s)/4`, and results are held in `outcomes` until all workers join so file writes stay deterministic.

The commit phase is sequential: `writeAtomic` each new page via `<dst>.tmp` plus rename, count `written/cached/failed/updated/reanchored/kept`, then prune pages the previous manifest listed but the new outline dropped (never touching unlisted paths, absolute or `..` paths, or anything under `site/`), then write `llms.txt`, optional root `llms.txt`, `llms-full.txt`, and `manifest.json` with `SchemaVersion = 2`. Snapshots come only after the manifest is on disk: `SaveSnapshots` stores each cited source under `.sources/<sha256>` plus a `.gitignore`, and `GCSnapshots` removes unreferenced blobs. `IndexWiki` builds the fuzzy FTS index and `ExportSite` writes the static site when `wantSite` (setting `manifest.SiteDir = "site"`). Only a current-schema manifest feeds the cache; a schema change forces full regeneration. `ReadPage` and `ListManifest` load that manifest through an mtime-keyed cache and overlay staleness from `cachedStatusPeek`, which is why status may lag edits until the next `CheckStatus` or `wiki status`.

Sources: [cli/internal/wiki/build.go:L21-L58](cli/internal/wiki/build.go#L21-L58), [cli/internal/wiki/build.go:L98-L160](cli/internal/wiki/build.go#L98-L160), [cli/internal/wiki/build.go:L162-L218](cli/internal/wiki/build.go#L162-L218), [cli/internal/wiki/build.go:L228-L312](cli/internal/wiki/build.go#L228-L312), [cli/internal/wiki/build.go:L314-L365](cli/internal/wiki/build.go#L314-L365), [cli/internal/wiki/types.go:L48-L87](cli/internal/wiki/types.go#L48-L87)

## Generating and previewing the wiki

Start with `fabrik wiki build` from the repository root. `RepoPath` defaults to the discovery directory (`repoStartDir`), `OutDir` defaults to `.fabrik/wiki` via `ResolveOutDir`, and `Mode` defaults to the config value or `auto`. A typical first run is `fabrik wiki build --mode auto`; on a machine without an AI provider this deterministically renders the structural outline, while on a configured machine the same command plans a richer outline and synthesizes pages. Use `fabrik wiki build --mode deterministic` when you want reproducible output for review or tests, and `--mode ai --provider <name> --model <id>` when you want to force synthesis and pin the backend. Add `--fresh` to rebuild every page from scratch ignoring the incremental cache, or `--replan` to plan a new outline first and then update pages incrementally; add `--concurrency 6` on large repos to widen the page-worker semaphore.

The human-readable summary after a build is `wiki built (<modeUsed> / <generator>): <total> pages (<written> written, <skipped> skipped), <capabilities> capabilities, <chunks> search chunks (<ms>ms)` plus `version | git branch@short-commit | generated-at`, `output: <outDir>`, optional `site: <siteDir>`, and one `warn:` line per outline repair or per-page AI fallback. Pass `--json` for the full `BuildResult` (`out_dir`, `site_dir`, `mode_used`, `generator`, `pages_total/written/skipped/failed`, `pages_updated/reanchored/kept`, `capabilities`, `indexed_chunks`, `provenance`, `warnings`, `elapsed_ms`) when driving builds from scripts or the GUI progress listener (`BuildProgressEvent` with `run_id`, `stage`, `total_pages`, `completed_pages`, `current_slug/title`, `activity`, `page_status queued|writing|done|cached|updated|reanchored|kept|failed`, and final `pages_written/cached/failed/updated/reanchored/kept`).

Verify with `fabrik wiki status`, `fabrik wiki list`, and `fabrik wiki show`. `status` prints `wiki: current` or `stale (N pages, M files)` with page count, version, git, and timestamp, and exits `2` on missing or stale output so you can gate scripts. `list` prints `RepoName (version | branch@commit | generated-at)` followed by one line per `PageRecord` (`slug`, `kind`, `~tokens`, optional `[STALE]`, title). `show` resolves by `slug`, by `path` without `.md`, or by the specials `llms` and `llms-full`; it prints the stored Markdown including the provenance stamp, and warns on stderr when the cached status marks the page stale. These readers are cheap: `ListManifest` explicitly never runs git or hashes files, it just overlays the last status onto the cached manifest, which is why the GUI can poll status in the background.

Preview two ways. For a static review, run `fabrik wiki site --site-out ./dist-wiki` to re-export `site/` from the existing manifest without rebuilding pages. For interactive review, run `fabrik wiki serve --port 4321 --open`: the server binds `127.0.0.1:<port>` (`0` picks a random free port), prints `Fabrik Wiki serving at <url>`, optionally opens the browser, and serves the site with live fuzzy search and an ask API backed by `--provider`/`--model`. In the GUI, flip the `OverviewHero` `Tabs` from `Code` to `Wiki`; the `Wiki` tab shows the wiki page-count badge and stale dot, and the wiki view serves the same manifest, search, and ask backends as the CLI.

| Component | Location | Responsibility |
|-----------|----------|----------------|
| `newWikiBuildCmd` / `newWikiServeCmd` / `newWikiSiteCmd` | `cli/cmd/fabrik/wiki.go` | Flag parsing, `canvasapi.*` calls, human vs `--json` output |
| `OverviewHero` | `gui/frontend/src/features/overview/overview-hero.tsx` | Repo name, parent path, `Fabrik`/`Graph` badges, terminal/editor/reveal/refresh actions, `Code`/`Wiki` tabs with page-count and stale indicators |
| `Build` / `ReadPage` / `ListManifest` | `cli/internal/wiki/build.go` | Build orchestration with outline reuse and incremental page updates, single-page read, manifest list |

Sources: [cli/cmd/fabrik/wiki.go:L102-L170](cli/cmd/fabrik/wiki.go#L102-L170), [cli/cmd/fabrik/wiki.go:L262-L309](cli/cmd/fabrik/wiki.go#L262-L309), [cli/internal/wiki/build.go:L228-L257](cli/internal/wiki/build.go#L228-L257), [cli/internal/wiki/types.go:L89-L149](cli/internal/wiki/types.go#L89-L149), [gui/frontend/src/features/overview/overview-hero.tsx:L82-L146](gui/frontend/src/features/overview/overview-hero.tsx#L82-L146)

## Customizing the outline and configuration

There are two customization layers: persistent defaults in `.fabrik/config.yaml` and per-run flags, plus the AI outline planner and its validator.

The `wiki:` block mirrors `Config{Dir, Mode, Site, RootLLMsTxt}`. Set `dir` to relocate output (resolved by `ResolveOutDir`: explicit `--out` wins, then config `dir`, then the store default; absolute paths are used as-is, relative paths join the repo root). Set `mode: deterministic` to lock a repo to reproducible builds, `mode: ai` to require synthesis, or `mode: auto` to opportunistically upgrade when a synthesizer is available. Set `site: false` to skip the static bundle by default (overridable per run with `--site`/`--site=false` via `SiteSet`), and `root_llms_txt: true` to duplicate `llms.txt` at the repository root for agents that only look at the root. `LoadConfig` ignores a missing `config.yaml` or unparseable YAML by returning defaults (`auto`, site enabled), so a fresh checkout builds without any config edit.

```yaml
wiki:
  dir: .fabrik/wiki
  mode: auto            # auto|deterministic|ai
  site: true
  root_llms_txt: false
```

The outline is where page selection happens. Deterministic builds use the structural `outlineSpecs()` from `RepoFacts`; AI builds ask the synthesizer for an `OutlinePlan{RepoSummary, Pages[]}` where each `PlannedPage` carries `slug`, `parent_slug`, `title`, `kind`, `summary`, `source_files`, and `focus_questions`. `planOutlineWithRepair` allows exactly one retry: only `ErrOutlineParse` (unparseable JSON) or fewer than `MinOutlinePages = 8` valid pages triggers a second `PlanOutline` with `RepairHint` set to the parse error or the validation issues plus `Need at least 8 valid pages`. Transport or provider errors return immediately and fall back to the structural layout with a warning.

`ValidateOutline` is the guard that makes planner output safe. It sanitizes slugs with `sanitizePlannedSlug` (trim, strip `.md`, lowercase each segment, drop empties, keep at most three segments for `maxOutlineDepth = 3`), drops empty or duplicate slugs, keeps only `knownOutlineFiles` source files (indexed graph files and key files as-is, plus any repo-relative regular file that is not vendored/generated/fixture output and has no `..` segment, so `README.md` or `.fabrik/config.yaml` survive), and drops pages left with no known files. It forces `kind = index` for slug `index` and coerces unknown kinds to `topic`; the accepted kinds are `index`, `getting-started`, `architecture`, `section`, `subsystem`, `development`, and `topic`. It moves `index` first, caps at `maxOutlinePages = 45`, flattens self-parented, unknown-parent, or too-deep parents to top level, assigns `Order`, and finally calls `dedupeOutlineTitles` so titles are unique case-insensitively (`<Title> (<Parent title>)` when parented, otherwise `<Title> (2)`, `<Title> (3)`, using `parentQualifier` which shortens `section` parents to their folder base). Every repair is appended to `issues` and surfaced in build warnings.

In practice: to add a page, ensure its source files are indexed or exist on disk and let the AI planner propose it; to rename safely, keep slugs stable and edit titles because the incremental cache keys on `slug` plus `SourceHashes` and `Path`. If the planner keeps dropping a page, check `knownOutlineFiles` exclusions (generated, vendored, fixture paths) and the `..`/absolute-path guards shared with `safeRelPagePath`.

Sources: [cli/internal/wiki/config.go:L17-L61](cli/internal/wiki/config.go#L17-L61), [cli/internal/wiki/types.go:L81-L87](cli/internal/wiki/types.go#L81-L87), [cli/internal/wiki/outline.go:L13-L30](cli/internal/wiki/outline.go#L13-L30), [cli/internal/wiki/outline.go:L37-L166](cli/internal/wiki/outline.go#L37-L166), [cli/internal/wiki/outline.go:L171-L270](cli/internal/wiki/outline.go#L171-L270), [cli/internal/wiki/outline.go:L276-L317](cli/internal/wiki/outline.go#L276-L317)

## Incremental rebuilds and failure handling

Rebuilds are incremental by default. `Build` loads the previous `manifest.json` only when `--fresh` is unset and `SchemaVersion == 2`; older schemas are ignored to avoid reusing stale layouts or fallback bodies stamped with an AI generator name. When the previous manifest is usable and has AI pages and neither `--fresh` nor `--replan` is set, the outline is reused from `OutlineFromManifest` so slugs, paths, and hierarchy stay stable; otherwise a fresh or replanned outline is used. Each page then goes through `processPage`: `cached` when nothing relevant changed (hashes equal, or the deterministic fast path with no changes), `reanchored` when citation line numbers could be shifted without AI, `updated` when an AI edit from snapshots plus `Changes` succeeded, `kept` when an update failed and the previous body was preserved, and `done`/`failed` for full writes. Hand-edited pages are detected via `BodyHash` and are never overwritten with a deterministic body. Counts partition the total as `written + cached + failed + updated + reanchored + kept == total`, reported both in the final `done` event (`pages_written/cached/failed/updated/reanchored/kept`) and in `BuildResult{PagesWritten, PagesSkipped, PagesFailed, PagesUpdated, PagesReanchored, PagesKept}`.

Failures degrade gracefully. A per-page AI failure in `write` keeps the deterministic body but stamps `deterministic` as its generator so the next build retries synthesis, and adds a `warn:` line; a per-page failure in `edit` leaves the file, its source hashes, and its body hash untouched so the next build sees the same changes and retries, marks the record stale with `update failed: <reason>`, and adds `<Title>: update failed, kept previous version (<reason>)`. The build still succeeds and still writes `manifest.json`, `llms.txt`, the search index, and the site. Index or site errors likewise become `search index warning: ...` or `site export warning: ...` rather than build errors, as do `source snapshot warning: ...` and `source snapshot cleanup warning: ...` from `SaveSnapshots`/`GCSnapshots`. Cancellation via `ctx` aborts workers, emits `cancelled` or `error`, and returns the context error without writing partial manifests. `pruneObsoletePages` only deletes files the previous manifest listed and the new outline dropped, skipping unlisted paths, `site/` contents, and anything failing `safeRelPagePath` (empty, absolute, volume-prefixed, or containing `..`); it then removes newly empty ancestor directories deepest-first, never `outDir` itself. `writeAtomic` creates parent dirs, writes `<dst>.tmp`, and renames, falling back to a direct write if rename fails.

When a rebuild surprises you, check three things in order: `fabrik wiki status --json` for `stale_pages` and `stale_files`, `fabrik wiki build --json` warnings for outline repairs, outline-extension skips, and per-page AI fallbacks, and the `PageRecord` fields `generator`, `body_hash`, `source_hashes`, `source_files`, and `stale_reasons` via `fabrik wiki list` or `fabrik wiki show <slug> --json`. If slugs changed, expect a prune plus fresh writes; if only bodies changed without source changes, suspect a generator mismatch (deterministic vs AI) or a schema bump that correctly forced regeneration.

Sources: [cli/internal/wiki/build.go:L98-L160](cli/internal/wiki/build.go#L98-L160), [cli/internal/wiki/build.go:L162-L226](cli/internal/wiki/build.go#L162-L226), [cli/internal/wiki/build.go:L228-L257](cli/internal/wiki/build.go#L228-L257), [cli/internal/wiki/build.go:L489-L567](cli/internal/wiki/build.go#L489-L567)
