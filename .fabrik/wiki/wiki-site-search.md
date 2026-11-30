---
wiki_schema: 2
slug: wiki-site-search
title: Wiki Site Search
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/wiki/search.go
    - cli/internal/wiki/site.go
    - cli/internal/wiki/ask.go
    - cli/internal/mcpserver/handlers_wiki.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Wiki Site Search

This page covers how the generated wiki becomes a browsable static site, how full-text search finds heading-scoped sections, and how question-answering returns grounded answers with citations. For how pages are created, see [Generating a Wiki](generating-a-wiki.md); for indexing, caching, and provenance during builds, see [Wiki Build Pipeline](wiki-build-pipeline.md); for the parent concepts of manifest, capabilities, and machine files, see [Generated Wiki](generated-wiki.md).

## Overview

After `fabrik wiki build`, the user already has three usable artifacts under the wiki output directory (default `.fabrik/wiki`): `wiki.db` for server-side search, `site/search-index.json` for offline search, and `site/*.html` for reading. The site is a sidebar, article, and right-hand table-of-contents layout with a top bar showing repository name, version badge, and generation provenance. Search is met in three places with the same ranking idea: the `Ctrl+K` / `Cmd+K` search modal in the browser, the terminal, and agent tools.

Concrete invocations verified in the CLI:

```bash
fabrik wiki search "incremental build" --limit 15
fabrik wiki search "graph smart" --json --out .fabrik/wiki
fabrik wiki ask "How does incremental rebuild decide what is stale?"
fabrik wiki site --site-out .fabrik/wiki/site
fabrik wiki serve --port 4321 --open
fabrik wiki serve --port 0 --out .fabrik/wiki
```

`fabrik wiki search <query>` prints lines like `[fts] Page Title > Heading (slug#anchor)` followed by a 220-character snippet. `fabrik wiki ask <question>` prints only the answer Markdown (or JSON with `--json`), including citations. `fabrik wiki site` re-exports HTML without regenerating pages. `fabrik wiki serve` starts an HTTP server on `127.0.0.1:4321` by default, prints `Fabrik Wiki serving at http://127.0.0.1:4321/ (Ctrl+C to stop)`, and optionally opens the browser with `--open`.

In the browser, the controls are literal element IDs in the template and client script: `#search-trigger` opens `#search-modal` with `#search-input` and `#search-results`; `#ask-trigger` opens `#ask-modal` with `#ask-input`, `#ask-submit`, and `#ask-output`; `#theme-toggle` flips `dark`/`light` persisted as `fabrik.wiki.theme`; `#menu-toggle` toggles `#sidebar` on narrow screens. The pager at the bottom of each article links to the previous and next pages in manifest order, while the `Machine Context` nav group links to `llms.txt`, `llms-full.txt`, and `manifest.json` copied into the site directory.

Agents use the same engine through MCP tools `wiki_search` (`query`, optional `limit`, `out_dir`, `project_path`) and `wiki_ask` (`question`, `out_dir`, `project_path`), plus companion tools `wiki_status`, `wiki_list`, `wiki_read`, and `wiki_build` (`mode`, `fresh`, `site`, `out_dir`, `project_path`) and resources `fabrik://wiki/index`, `fabrik://wiki/manifest`, and `fabrik://wiki/page/{slug}`. There are no separate configuration file keys for site/search; all tuning is via CLI flags (`--out`, `--limit`, `--port`, `--open`, `--site-out`, provider/model overrides for ask) and the equivalent MCP input fields.

Sources: [cli/cmd/fabrik/wiki.go:L188-L249](cli/cmd/fabrik/wiki.go#L188-L249), [cli/cmd/fabrik/wiki.go:L251-L298](cli/cmd/fabrik/wiki.go#L251-L298), [cli/internal/wiki/assets/page.html:L9-L54](cli/internal/wiki/assets/page.html#L9-L54), [cli/internal/mcpserver/register.go:L192-L199](cli/internal/mcpserver/register.go#L192-L199)

## How it works

The subsystem has two indexes built from the same chunking function and two serving paths that share the same `Search` implementation. `IndexWiki` writes the authoritative SQLite index, `BuildStaticSearchEntries` writes the offline JSON index, `ExportSite` writes HTML, and `NewSiteHandler` / `ServeSite` plus `Search` / `Ask` serve live traffic.

```mermaid
graph TD
  PageRecord["PageRecord<br/>cli/internal/wiki"] --> ExtractSectionChunks["ExtractSectionChunks<br/>search.go"]
  Capability["Capability<br/>search.go"] --> ExtractSectionChunks
  ExtractSectionChunks --> sectionChunk["sectionChunk<br/>search.go:46"]
  sectionChunk --> IndexWiki["IndexWiki<br/>search.go"]
  sectionChunk --> BuildStaticSearchEntries["BuildStaticSearchEntries<br/>search.go"]
  IndexWiki --> WikiDBPath["wiki.db<br/>WikiDBPath search.go"]
  BuildStaticSearchEntries --> StaticSearchEntry["StaticSearchEntry<br/>search.go:58"]
  Manifest["Manifest<br/>site.go"] --> ExportSite["ExportSite<br/>site.go:53"]
  StaticSearchEntry --> ExportSite
  ExportSite --> siteNavItem["siteNavItem<br/>site.go:26"]
  ExportSite --> sitePageData["sitePageData<br/>site.go:35"]
  ExportSiteFromRepo["ExportSiteFromRepo<br/>site.go:218"] --> ExportSite
  NewSiteHandler["NewSiteHandler<br/>site.go:258"] --> Search["Search<br/>search.go:254"]
  NewSiteHandler --> Ask["Ask<br/>ask.go:14"]
  NewSiteHandler --> ServeSite["ServeSite<br/>site.go:308"]
  Search --> SearchResult["SearchResult/SearchHit<br/>search.go"]
  Ask --> Search
  Ask --> Synthesizer["Synthesizer<br/>site.go:253"]
  handleWikiSearch["handleWikiSearch<br/>handlers_wiki.go:88"] --> Search
  handleWikiAsk["handleWikiAsk<br/>handlers_wiki.go:118"] --> Ask
```

The lifecycle is: build produces `manifest.json` plus per-page Markdown; `IndexWiki` splits each page with `ExtractSectionChunks` into heading-scoped `sectionChunk` rows (`Slug`, `Title`, `Heading`, `Anchor`, `Kind`, `Body`, `Keywords`) and writes `wiki_sections`, `fts_wiki_sections`, and `wiki_trigrams`; `BuildStaticSearchEntries` reuses the same chunks to emit `StaticSearchEntry` records (`Slug`, `Title`, `Heading`, `Anchor`, `Kind`, `Snippet`, `Keywords`, `Tokens`); `ExportSite` embeds that JSON both as `search-index.json` and inline as `window.__WIKI_SEARCH_INDEX__` in every page; `ServeSite` serves static files and adds `/api/status`, `/api/manifest`, `/api/search?q=&limit=`, and `POST /api/ask`. The browser first tries `/api/search` for ranked server hits and falls back to client-side fuzzy matching over the embedded index when opened as plain files. `Ask` always starts from `Search`, then optionally enriches with graph context and synthesis, but never invents citations: `Citations` are exactly the `Search` hits.

| Component | Location | Responsibility |
|---|---|---|
| `ExportSite` | `cli/internal/wiki/site.go` | Render `page.html` template per page, copy `app.css`/`app.js`, emit `search-index.json`, copy `llms.txt`/`llms-full.txt`/`manifest.json` |
| `ExportSiteFromRepo` | `cli/internal/wiki/site.go` | Load manifest + Markdown from `OutDir`, resolve `siteDir` default `<outDir>/site`, call `ExportSite` |
| `NewSiteHandler` / `ServeSite` | `cli/internal/wiki/site.go` | Build mux with static files + `/api/*`, listen on `ServeOpts.Addr`, shut down on context cancel |
| `Search` | `cli/internal/wiki/search.go` | Hybrid exact, FTS5 BM25, trigram plus edit-distance ranking over `wiki.db` |
| `Ask` | `cli/internal/wiki/ask.go` | Retrieve top hits, read page excerpts, add graph context, synthesize or format deterministic answer |
| `handleWikiSearch` / `handleWikiAsk` | `cli/internal/mcpserver/handlers_wiki.go` | Resolve repo, delegate to `wiki.Search` / `wiki.Ask` |

Sources: [cli/internal/wiki/site.go:L52-L155](cli/internal/wiki/site.go#L52-L155), [cli/internal/wiki/search.go:L151-L251](cli/internal/wiki/search.go#L151-L251), [cli/internal/wiki/ask.go:L14-L80](cli/internal/wiki/ask.go#L14-L80), [cli/internal/mcpserver/handlers_wiki.go:L88-L125](cli/internal/mcpserver/handlers_wiki.go#L88-L125)

## Static site rendering and serving

`ExportSite(_ context.Context, manifest Manifest, pageContents map[string]string, siteDir string)` is deterministic: it reads embedded `assets/page.html`, `assets/app.css`, and `assets/app.js` via `embed.FS`, writes `app.css` and `app.js` atomically, marshals `BuildStaticSearchEntries` output to `search-index.json`, copies machine files from the wiki directory into the site directory so relative links resolve, then renders one HTML file per page as `<siteDir>/<slug>.html`. Nested slugs such as `gui/features/graph` become `site/gui/features/graph.html`, and `siteRelRoot` computes the prefix back to the root by counting `/` characters (`""` for top-level pages, `"../../"` for two levels deep). This prefix is threaded into `sitePageData.RelRoot` and used for stylesheet, script, nav `Href`, pager links, and `fetch(relRoot + 'search-index.json')`.

Each page receives `sitePageData` with `PageTitle`, `RepoName`, `Version`, `GitBadge` (`branch@shortCommit` plus `*` when dirty), `GeneratedAt`, `Generator`, `FabrikVersion`, `RelRoot`, `Nav`, `BodyHTML`, `TOC`, `Prev`, `Next`, and `SearchIndexJSON`. `BodyHTML` comes from `RenderMarkdownHTML(StripFrontmatterAndBanner(markdown), relRoot)` and `TOC` from `ExtractHeadings`. `Prev` and `Next` are minimal `siteNavItem` pointers holding only `Title` and `Href` for the adjacent pages in `Order` sequence. `Generator` records which pipeline produced the page, useful when diagnosing mixed deterministic and assisted content.

Navigation is built by `siteNavTree(ordered, activeSlug, relRoot)`: pages are grouped by `ParentSlug`, roots are numbered `1, 2, ...`, children are numbered `2.1, 2.2`, and `Title` is shown with a `Module:` prefix stripped. Each `siteNavItem` carries `Number`, `Title`, `Href`, `Active` (true only for the current slug), `Open` (true for the active page and each ancestor, driving `<details open>`), and `Children`. Defensive rules prevent lost pages: unknown parents, self-parents, and parent cycles fall back to root level, and a second sweep appends any slug never visited. The template renders this as nested `<ul class="nav-tree">` with `aria-current="page"` on the active link.

Serving is configured by `ServeOpts{RepoPath, OutDir, Addr, Synth, Runner}`. `NewSiteHandler` resolves the repo and output directory, checks for `site/index.html`, and auto-exports via `ExportSiteFromRepo` when missing so `serve` works immediately after `build --site=false` or a partial checkout. It then mounts `/api/status` (`CheckStatus`), `/api/manifest` (`ListManifest`), `/api/search?q=&limit=` (`Search`), and `POST /api/ask {"question": "..."}` (`Ask` with `opts.Synth`), falling through to `http.FileServer` for everything else. `ServeSite` defaults an empty `Addr` to `127.0.0.1:4321`, listens with `net.Listen`, reports the concrete URL via `onListen`, and shuts down gracefully when the passed context is cancelled, returning `nil` on `http.ErrServerClosed`.

Sources: [cli/internal/wiki/site.go:L24-L50](cli/internal/wiki/site.go#L24-L50), [cli/internal/wiki/site.go:L157-L246](cli/internal/wiki/site.go#L157-L246), [cli/internal/wiki/site.go:L248-L334](cli/internal/wiki/site.go#L248-L334), [cli/internal/wiki/assets/page.html:L56-L120](cli/internal/wiki/assets/page.html#L56-L120)

## Search: index and hybrid ranking

Indexing starts in `ExtractSectionChunks(page PageRecord, markdown string, caps []Capability)`: frontmatter and banners are stripped, the body is split on lines, fenced code blocks are preserved verbatim without treating `#` inside them as headings, and each Markdown heading starts a new chunk with a GitHub-like anchor (lowercased, punctuation removed, spaces to `-`, suffixed `-2`, `-3` on repeats). Bodies are truncated to 4000 characters per chunk. `Keywords` for normal chunks join `page.SourceFiles`; for `getting-started` pages, each discovered `Capability` adds an extra `kind: capability` chunk whose body is `How + " — " + Description` and whose keywords are `Category + " " + SourceRef`, which is why symbols, commands, and flows are searchable even when they only appear in capability metadata.

`IndexWiki` deletes any prior `wiki.db`, `wiki.db-wal`, and `wiki.db-shm`, applies `wikiSearchSchema` (table `wiki_sections`, virtual table `fts_wiki_sections` with `tokenize="porter unicode61"`, and table `wiki_trigrams` with an index on `trigram`), then inserts in one transaction. Each chunk yields one `wiki_sections` row, one FTS row carrying `title, heading, keywords, body, section_id UNINDEXED`, and one `wiki_trigrams` row per unique trigram of `title + heading + keywords + body`. `BuildStaticSearchEntries` mirrors this without SQLite: `Snippet` collapses whitespace and caps at 220 characters (`217 + "..."`), `Tokens` holds up to 40 `uniqueTokens` from title, heading, keywords, and snippet for the browser fallback.

`Search(ctx, repoPath, outOverride, query, limit)` resolves the repo and output directory, clamps `limit` to `[1,100]` defaulting to `20` when non-positive (the CLI passes `15` by default, the browser passes `15`, MCP passes whatever `Limit` was supplied), and includes `Stale` and `Provenance` from `CheckStatus` so callers can warn about outdated results. If `wiki.db` is absent it returns an error telling the user to run `fabrik wiki build`. Tokenization via `searchTokens` keeps letters, digits, `_`, and `-` of length two or more, lowercased. Ranking is three stages with deduplication by section ID: exact title/heading substring match with `Score 100`, `Fuzzy false`, `MatchKind exact`; FTS5 BM25 with quoted prefix queries (`"token"*` joined by space, falling back to `OR` when the `AND` yields nothing) weighted `bm25(..., 4.0, 4.0, 3.0, 1.0)` so title and heading outrank keywords and body, reported as `MatchKind fts` with `Score -rank`; and, only when fewer than five hits exist, trigram plus edit-distance fuzzy search over the top 60 trigram-overlap candidates, scored `overlap*0.6 + bestTokenSimilarity*0.4` and kept when `overlap >= 0.25` or similarity `>= 0.65`, reported as `MatchKind fuzzy` with `Fuzzy true`. Every hit returns `Slug`, `Title`, `Heading`, `Anchor`, `Kind`, `Snippet` centered on the first query token (`...60 chars before...` windowed to 220), plus score metadata; the browser renders `slug.html#anchor` via `relRoot + slug + '.html' + anchor`.

Sources: [cli/internal/wiki/search.go:L18-L67](cli/internal/wiki/search.go#L18-L67), [cli/internal/wiki/search.go:L74-L149](cli/internal/wiki/search.go#L74-L149), [cli/internal/wiki/search.go:L254-L332](cli/internal/wiki/search.go#L254-L332), [cli/internal/wiki/search.go:L375-L520](cli/internal/wiki/search.go#L375-L520)

## Ask: grounded answers with citations

`Ask(ctx, runner, repoPath, outOverride, question, synth Synthesizer) (AskResult, error)` answers a natural-language question in two modes that share retrieval. It trims the question and errors on empty input, resolves the repo, and calls `Search` with `limit 6`. For each hit it de-duplicates by `Slug` and reads the full page with `ReadPage`, truncating each body to 3000 characters and formatting excerpts as `### Title (path)\nbody`. In parallel conceptually, it opens the code graph with `graph.Open` and runs `Smart` with a tight budget (`Budget 2500`, `Nodes 20`, `Snip false`); graph failures are ignored so ask still works in repos without `.fabrik/graph.db`.

If a `Synthesizer` is supplied and `Available`, `Ask` calls `AnswerQuestion` with `AskRequest{RepoPath, RepoName, Question, Hits, Excerpts, GraphSmart, Provenance}`. When synthesis returns non-empty text, the result is `AskResult{Question, Answer, Citations: sr.Hits, ModeUsed: "ai", Provenance}`. The CLI wires the ACP provider/model flags into this synthesizer; the HTTP `POST /api/ask` path wires `ServeOpts.Synth`; the MCP `wiki_ask` handler passes `nil`, so it always takes the deterministic path. The deterministic fallback in `formatDeterministicAnswer` never hallucinates prose: it emits `## Answer Summary for: <question>`, then `### Matching Wiki Sections` with bullets `- **Title — Heading** (`slug#anchor`, matchKind): snippet`, then `### Relevant Code Symbols` with up to 10 bullets ``- `ID` (`Kind`) at `Path:Line` ``, or `No matching wiki sections or code graph symbols were found.` when both sources are empty. In both modes `Citations` are the raw `SearchHit` array and `Provenance` is the build provenance from search, so every sentence can be traced to `slug#anchor` and every answer can be checked for staleness.

Sources: [cli/internal/wiki/ask.go:L13-L80](cli/internal/wiki/ask.go#L13-L80), [cli/internal/wiki/ask.go:L82-L111](cli/internal/wiki/ask.go#L82-L111), [cli/internal/wiki/site.go:L257-L300](cli/internal/wiki/site.go#L257-L300), [cli/internal/mcpserver/handlers_wiki.go:L43-L47](cli/internal/mcpserver/handlers_wiki.go#L43-L47)

## Interfaces, options and edge cases

The CLI, HTTP, and MCP surfaces expose the same fields with different defaults. The table below lists only flags and inputs verified in code.

| Interface | Inputs | Defaults and behavior |
|---|---|---|
| `fabrik wiki search <query>` | `--out`, `--limit`, `--json` | `--limit 15`; server clamps to max 100, defaults to 20 when non-positive; `--json` prints full `SearchResult` |
| `fabrik wiki ask <question>` | `--out`, `--provider`, `--model`, `--json` | Prints `Answer` only unless `--json`; provider/model select the `Synthesizer`, otherwise deterministic |
| `fabrik wiki site` | `--out`, `--site-out`, `--json` | Defaults to `<outDir>/site`; relative `--site-out` resolves under repo root; `--json` prints `{"site_dir": dir}` |
| `fabrik wiki serve` | `--out`, `--port`, `--open`, `--provider`, `--model` | `--port 4321`, `0` picks a random free port; binds `127.0.0.1:<port>`; `--open` launches the system browser |
| `GET /api/search?q=&limit=` | `q`, `limit` | Delegates to `Search`; empty token list returns zero hits; missing index returns HTTP 500 JSON `{"error": ...}` |
| `POST /api/ask` | `{"question": "..."}` | Rejects non-POST with 405; bad JSON returns 400; uses server `Synth` or deterministic fallback |
| `wiki_search` MCP | `query`, `limit`, `out_dir`, `project_path` | `Limit *int`, `OutDir *string`, `ProjectPath *string`; empty `project_path` resolves to process cwd |
| `wiki_ask` MCP | `question`, `out_dir`, `project_path` | Always deterministic (`nil` synthesizer); graph context best-effort |
| `wiki_build` MCP | `mode`, `fresh`, `site`, `out_dir`, `project_path` | `Mode *string` defaults to `deterministic`; `Fresh *bool`; `Site *bool` defaults to true when omitted |

Staleness is surfaced, not hidden: `Search` copies `Stale` and `Generated` provenance into every response, `wiki show` warns on `StaleReasons`, and `serve` exposes the same via `/api/status`. Common failures are actionable: missing `wiki.db` suggests `fabrik wiki build`; `ExportSiteFromRepo` errors `wiki not built yet in <outDir>` when `manifest.json` is absent and propagates the first unreadable page path; ask with an empty question returns `fabrik wiki ask: question required`. Opening `site/*.html` directly from disk still works because the embedded `__WIKI_SEARCH_INDEX__` and `search-index.json` fallback do not require the server, but the Ask drawer then shows `Ask Wiki requires running via fabrik wiki serve` since `/api/ask` is unavailable. Fuzzy search tolerates typos by design (porter stemming, trigrams, Levenshtein), but single-character tokens are ignored and very long bodies are truncated before snippet and excerpt construction, so exact quoted phrases should be verified by opening the cited `slug#anchor`.

Sources: [cli/cmd/fabrik/wiki.go:L188-L298](cli/cmd/fabrik/wiki.go#L188-L298), [cli/internal/wiki/search.go:L253-L287](cli/internal/wiki/search.go#L253-L287), [cli/internal/wiki/site.go:L217-L246](cli/internal/wiki/site.go#L217-L246), [cli/internal/mcpserver/handlers_wiki.go:L17-L47](cli/internal/mcpserver/handlers_wiki.go#L17-L47)
