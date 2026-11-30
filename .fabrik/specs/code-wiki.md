# Spec: Fabrik Auto-Wiki (`fabrik wiki`) — OpenWiki / DeepWiki for All Fabrik Projects

## Summary

Add a native, zero-external-runtime **Auto-Wiki (`fabrik wiki`)** system to Fabrik so every Fabrik-initialized project can automatically document its codebase for both **humans** and **machines**, with **GitBook-style web browsing**, **fuzzy full-text search**, and live **timestamp / version / git provenance**.

## Architecture

1. **Core Wiki Engine (`cli/internal/wiki`)**:
   - **Provenance & Staleness (`provenance.go`)**: Collects RFC3339 UTC timestamp, resolved project version (`package.json`, `VERSION`, `Cargo.toml`, `pyproject.toml`, `git describe --tags --always --dirty`), git branch/commit/dirty/remote, and Fabrik CLI version. Computes live per-page staleness by comparing `manifest.json` file SHA-256 hashes against current workspace files (`wiki status` exits `2` when stale).
   - **Deterministic Fact Extractor (`facts.go`)**: Queries `.fabrik/graph.db` (`communities`, `processes`, `routes`, `godnode=1`, top exported symbols/signatures/docs) + repo task runners/manifests (`package.json`, `go.mod`, `Cargo.toml`, `pyproject.toml`, `mise.toml`, `Makefile`, `Taskfile`, `.fabrik/flows/*.yaml`, CLI subcommands) to generate deterministic Mermaid diagrams (`flowchart LR`, `sequenceDiagram`) and structured **Capabilities ("What can be done & how")**.
   - **Two-Tier Hybrid Synthesis (`build.go`, `render.go`)**:
     - Manifest schema v2 (`manifest.json`, `ManifestSchemaVersion = 2`): each page record carries `parent_slug` (nesting) and `source_files`, alongside `slug`, `path`, `kind`, `order`, `generator`, `source_hashes`, and `headings`.
     - Outline planning (`outline.go`): the AI planner (`PlanOutline`) proposes the page tree, then `ValidateOutline` repairs it: `index` is moved first, slugs are at most 3 segments, titles are unique (duplicates renamed), unknown source files are dropped, and the outline is capped at 45 pages. An invalid or thin outline is retried once with a repair hint (`planOutlineWithRepair`); transport errors are not retried.
     - `DefaultOutline` (`render.go`, deterministic fallback): grouped as section → category → subsystem. Large sections are split into category pages by role folder; non-product dirs (fixtures, vendored, generated) and container dirs (`internal`, `lib`, `src`, `pkg`, ...) never become section pages.
     - Page kinds: `index` (slug `index`, title "Overview"), `getting-started`, `architecture`, `section`, `subsystem`, `development`, `topic`.
     - Tier 1 (Deterministic): Instant offline baseline (`index.md`, `getting-started.md`, `architecture.md`, section and subsystem pages, `llms.txt`, `llms-full.txt`, `manifest.json`).
     - Tier 2 (DeepWiki AI via `Synthesizer`): Bounded-concurrency page writing using the configured ACP provider (`wiki-writer` read-only subagent grounded in the page's source files + file reads), incremental regeneration on stale pages only, and authoritative provenance frontmatter + banner stamping.
     - Quality gate (`synthesizeGatedPage`, `CheckPage` in `validate.go`): an AI page must have at least 250 words and at least 1 valid citation (`path:L12-L48` or `[x](path#L12-L48)` to an existing file within its line count). A rejected page gets one retry with the gate's issues as feedback. If the retry also fails, the page keeps the deterministic body and a warning "<Title>: written without AI (reason)" is recorded. Failed pages are stamped `generator: deterministic`, so the cache never treats them as AI pages.
     - `extractPageMarkdown`: unwraps a page from agent chatter. It takes the H1-led Markdown from a whole-text or ```markdown/```md/bare fence, or from the first such fence after a preamble.
     - Incremental cache: a page is reused only when its source hashes, path and (in AI mode) generator match, and the previous manifest is schema v2. A v1 manifest forces a full regeneration.
     - Progress events (`BuildProgressEvent`): stages `graph` → `planning` → `outline` → `writing` → `indexing` → `site` → `done`, plus `error` and `cancelled`. The `outline` event lists the planned pages; each `writing` event carries a per-page status (`writing`, `cached`, `done`, `failed`). The `done` event's counts partition the pages: written + cached + failed = total, and `PagesWritten` excludes failed fallback pages.
     - Safe pruning (`pruneObsoletePages`): only paths listed in the previous manifest and missing from the new one are deleted. Unlisted files are never touched, so user files in a custom `--out` (for example `docs/README.md`) survive. Paths that are absolute or contain `..` after `filepath.Clean` are ignored, and `site/` is skipped. Directories are removed only when they are empty after pruning. With no previous manifest, nothing is pruned.
   - **Dual-Engine Fuzzy Full-Text Search (`search.go`)**:
     - SQLite `.fabrik/wiki/wiki.db` (`wiki_sections`, `fts_wiki_sections` FTS5 `porter unicode61`, `wiki_trigrams` 3-gram fallback + Levenshtein tiebreaker).
     - Client-side static `site/search-index.json` emitted alongside the static site bundle.
   - **Zero-Runtime GitBook-Style Site Stack (`site.go`, `assets/`)**:
     - Embedded HTML/CSS/JS via `go:embed` with 3-column GitBook layout (hierarchical left nav tree with numbered pages, top header with provenance + `Cmd/Ctrl+K` fuzzy search modal + light/dark toggle, center Markdown + Mermaid + Prev/Next footer, right "On This Page" TOC).
     - `fabrik wiki site` exports static HTML; `fabrik wiki serve` serves locally with `/api/search`, `/api/status`, and `/api/ask`.
2. **ACP Adapter (`cli/canvasapi/wiki.go`) & Templates (`cli/internal/tmpl/`)**:
   - Wires `wiki.Synthesizer` via `resolveQueueProviderAndModel` + `providerFor` (`AccessModeReadOnly`).
   - Adds `wiki-writer` agent (`cli/internal/tmpl/agents/wiki-writer.md`) + `wiki` skill (`skills/wiki/SKILL.md` & `cli/internal/tmpl/skills/wiki.md`), synced to `install/templates/`, `plugins/fabrik/`, `cli/internal/plugin/fabrik/`, and `install/deps.json`.
3. **CLI, Init, MCP, Flows (`cli/cmd/fabrik/wiki.go`, `cli/internal/initer`, `cli/internal/mcpserver`, `cli/internal/flowcatalog`, `cli/internal/scheduler`)**:
   - `fabrik wiki <build|status|list|show|search|ask|site|serve>`.
   - `config.yaml` `wiki:` block + `.gitignore` rules for `.fabrik/wiki/wiki.db*` and `.fabrik/wiki/site/`.
   - MCP tools (`wiki_status`, `wiki_list`, `wiki_read`, `wiki_search`, `wiki_build`, `wiki_ask`) and MCP resources (`fabrik://wiki/index`, `fabrik://wiki/manifest`, `fabrik://wiki/page/{slug}`).
   - Flow Studio `fabrik.wiki_ops` node + `auto-wiki` built-in preset.
4. **Desktop GUI (`gui/`)**:
   - `WorkspaceService` / `WikiService` RPCs + `Overview` GitBook-style Wiki Reader (`overview-wiki-reader.tsx`, `wiki` Lattice view) reusing `RichMarkdown`, `MermaidBlock`, `outlineScopeId`, fuzzy search, provenance badges, Refresh/Ask Wiki, and Export/Open Static Site.
   - Numbered tree navigation mirrors the page hierarchy. Each page shows source-file chips, and the build panel shows per-page status from the progress events.

## Incremental updates

An AI build updates only what changed. Full rebuilds are opt-in.

- **Modes:**
  - **Update** (default when a wiki exists): reuses the outline and updates only the affected pages.
  - `--replan`: plans a new outline, then updates pages incrementally.
  - `--fresh`: rebuilds every page from scratch, ignoring the cache.
- **Outline reuse:** the previous manifest's outline is kept, with source files that no longer exist dropped.
  A page whose sources are all gone is kept and marked stale (`source files missing`) until `--replan` or `--fresh`.
  If a subsystem with 3 or more files is cited by no page, the AI adds pages for it only (extension mode).
  Existing slugs never change.
- **Tiers per page** (AI update build):
  - `reuse`: sources and page unchanged. Status `cached`.
  - `reanchor`: sources changed, but no changed hunk touches a cited range, no file was added or removed,
    and at most 30 lines changed. Citation line numbers shift without AI. Status `reanchored`.
  - `edit`: the AI updates the current page from the per-file diffs. The result must keep at least 50% of the
    previous non-blank lines, unless more than 200 lines changed. Status `updated`.
  - `write`: full synthesis. Used only for new pages, pages without a previous AI body, or `--fresh`.
- **Snapshots:** after a successful build, each cited source file is stored at `.fabrik/wiki/.sources/<sha256>`.
  Blobs are content-addressed, so identical files are stored once. The manifest is written first, then the
  snapshots are saved and blobs no longer referenced by the manifest are garbage-collected. The directory
  contains a `.gitignore` with `*`, so it is never committed.
- **Hand edits:** each page records `body_hash` (sha256 of the written file). If the file on disk no longer
  matches, the user edited it. The current text becomes the base for `edit`, and the page is never rewritten
  unless `--fresh` is used.
- **Keep on failure:** if an edit fails the gate twice, the previous body is kept with re-anchored citations.
  Status `kept`, with the warning `<Title>: update failed, kept previous version (<reason>)`.
  A cancelled build writes nothing new, so the next update still diffs against the old snapshots.
- **Deterministic builds:** a deterministic or quick build never overwrites an AI page. It re-anchors the page
  if possible and marks it stale.
- **Statuses:** `queued | writing | done | cached | updated | reanchored | kept | failed`.
- **Counters:** `pages_updated` (AI edits applied), `pages_reanchored` (citations shifted without AI) and
  `pages_kept` (update failed, previous page kept), reported on the `done` event and in `BuildResult`.
