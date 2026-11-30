# Fix the Wiki & Docs Reader: Layout, Outline, Module Names, Diagrams & Staleness

![Current Wiki tab](C:/Users/parac/.gemini/antigravity/brain/3ceb8832-802a-4e4e-9c96-9dda939dbea0/.user_uploaded/media_1795725391479_b92e9afe.jpg)

## Goal

Fix all readability, navigation, and layout problems visible in the Overview **Docs / Wiki** area:

| # | Symptom | Exact Root Cause |
|---|---|---|
| 1 | **Entire Docs & Wiki area is cramped** | [overview-view.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-view.tsx#L135-L141) caps classic mode at `max-w-7xl` and squeezes `mainSections` into `lg:col-span-8` (`66%`), leaving only ~780–820px for the entire 3-pane Wiki (`3 / 7 / 2` grid cols) and `README.md` reader. |
| 2 | **Right-hand Outline ("On This Page") & `#anchor` jumps don't work** | [WikiTocAside](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-panels.tsx#L218-L243) calls `scrollToAnchor(h.anchor)` -> `#${CSS.escape(anchor)}` ([overview-wiki-reader.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-reader.tsx#L171)), **but [RichMarkdown](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/rich-markdown.tsx#L159-L172) never sets `id` attributes on rendered `<h1..h4>` headings** (it only sets `data-outline-anchor`). Queries for `#...` always return `null`. |
| 3 | **Module names have `\` paths & generic hubs** (`gui\frontend\src\features\g…`, `cli\cmd\fabrik · Error`) | [communityLabel](file:///c:/Arbeit/fabrik/cli/internal/graph/community.go#L255-L289) uses OS `filepath.Dir` (keeping `\`), preserves full deep paths, and always appends top PageRank symbol names even when generic (`Error`, `New`, `max`, `splitProps`). |
| 4 | **Dependency map is tiny & unreadable** | [ArchitectureMermaid](file:///c:/Arbeit/fabrik/cli/internal/wiki/facts.go#L437-L492) draws every module with 48-char path labels and 28 edges in `flowchart LR`, then [mermaid-block.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/mermaid-block.tsx) shrinks it to fit the narrow middle column. |
| 5 | **`Stale (18)` immediately after builds** | Overview pages track up to **80** files including generated `bindings/**` ([render.go](file:///c:/Arbeit/fabrik/cli/internal/wiki/render.go#L40)), so any edit flags all 18 pages stale with no changed-file list or quick refresh. |
| 6 | **Wrapped table headers (`PageR/ank`), crowded toolbar & redundant Doc tabs** | Single-row toolbar clips the model name; `README.md / AGENTS.md / ...` tabs stay visible in Wiki mode ([overview-markdown-card.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-markdown-card.tsx#L69-L156)); `.canvas-chat-prose table` has no horizontal scroll wrapper or `white-space: nowrap` on `th` ([index.css](file:///c:/Arbeit/fabrik/gui/frontend/src/index.css#L866-L883)). |

## User Review Required

> [!IMPORTANT]
> **Full-Width Theater Layout & Module Slugs:**
> 1. **Wide Docs / Wiki layout:** When **Wiki** mode is open (or when the user clicks the new **Expand / Full-width** toggle in **Docs** mode), `OverviewMarkdownCard` spans the full width of the Overview grid above the `Files` / `About repository` columns instead of being boxed inside 8/12 columns. Users can toggle between **Split** and **Wide** anytime.
> 2. **Module slug changes:** Shortening module titles (`gui\frontend\src\features\g...` -> `frontend/graph`) changes generated slugs (`modules/frontend-graph.md`). The next wiki build rebuilds `manifest.json` cleanly; any old external links/bookmarks to previous module slugs will change.

> [!WARNING]
> **Graph `communityLabel` Scope:** Cleaning up `communityLabel()` in `cli/internal/graph/community.go` fixes forward slashes, noisy directories, and generic hub suffixes everywhere (code graph CLI/GUI + wiki). If you prefer graph communities untouched and want clean names derived solely inside `cli/internal/wiki`, answer Open Question #1 accordingly.

## Open Questions

1. **Graph label scope:** Fix `communityLabel()` in `cli/internal/graph` (recommended: cleaner labels everywhere) or transform labels only inside `cli/internal/wiki`?
2. **Wide Docs default:** Promote **Wiki** mode to full-row width (`col-span-full`) automatically while keeping a **Split / Full-width** toggle button on both **Docs** and **Wiki**? (recommended)
3. **Staleness policy:** Track only key project/hub files on overview pages and ignore generated/output paths (`bindings/`, `dist/`, `node_modules/`, `.fabrik/`, `*.gen.*`, lockfiles)? (recommended)

---

## Proposed Changes

### 1. Overview & Reader Space Allocation (Desktop GUI)

#### [MODIFY] [overview-view.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-view.tsx)
- Widen classic container from `max-w-7xl` to `max-w-[1680px]` so wide monitors use screen real estate properly.
- Change the classic 2-column split from `lg:grid-cols-12` (`8 / 4`) to `lg:grid-cols-[minmax(0,1fr)_19rem] xl:grid-cols-[minmax(0,1fr)_21rem]` so the right-hand **About repository** sidebar stays a compact `19–21rem` metadata rail instead of consuming 33% of wide viewports.
- Support a full-row **Docs / Wiki Theater Slot** (`docsWide` state, auto-enabled in Wiki mode or toggled via header button in Docs mode): when active and `'docs'` is visible, render `OverviewMarkdownCard` across the full width (`col-span-full`) at the top of the Overview workspace, with the remaining main cards (`files`, `tasks`) and `About repository` arranged cleanly in the 2-column grid below it.

#### [MODIFY] [overview-markdown-card.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-markdown-card.tsx)
- Hide the `README.md / AGENTS.md / ...` quick-doc strip in `viewMode() === 'wiki'`, replacing it with a clean Wiki breadcrumb header (`i-mdi-book-open-variant` + **Auto-Wiki** + active page title) so tabs never collide with `Docs | Wiki`.
- Add a crisp **Full width / Split view** (`i-mdi-arrow-expand-horizontal` / `i-mdi-arrow-collapse-horizontal`) button next to `Docs | Wiki`, allowing users to expand `Docs` OR shrink `Wiki` on demand.
- Ensure inner scroll height / padding feels clean (`px-6 py-5` in Docs, edge-to-edge 3-column layout in Wiki).

#### [MODIFY] [overview-wiki-reader.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-reader.tsx)
- Split the cramped header bar into **two clean rows**:
  - **Row 1 (Status & Provenance):** Version badge, `branch@commit`, relative timestamp (`"12m ago"`, exact ISO time on tooltip hover), and interactive **Stale / Current** badge (`GlassHint` / `Tooltip` listing up to 8 changed files + `"+N more"` + inline **Refresh** action button when stale).
  - **Row 2 (Actions):** `Rebuild` · `[ModelPickerPopover max-w-60]` + `Fresh` + `DeepWiki AI` · right-aligned `Ask` + **Export site**. Wrap `ModelPickerPopover` trigger in `TruncateTooltip` so clipped model IDs show in full on hover.
- Update the 3-pane Wiki grid from `md:grid-cols-12` (`3 / 7 / 2`) to:
  ```tsx
  class="grid grid-cols-1 md:grid-cols-[14rem_minmax(0,1fr)] xl:grid-cols-[15rem_minmax(0,1fr)_13rem]"
  ```
  giving the centre reading pane all flexible width while keeping fixed, predictable nav & outline rails.
- Constrain center prose reading measure (`max-w-[78ch]` or fluid width with clean `px-6 py-5 sm:px-8`) so text lines stay scannable even in full-width mode while tables/diagrams can span wider (`max-w-full`).

#### [MODIFY] [overview-wiki-panels.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-panels.tsx)
- Make `WikiNavSidebar` and `WikiTocAside` sticky & independently scrollable (`md:sticky md:top-2 md:max-h-[calc(100vh-11rem)] md:overflow-y-auto`), preventing long nav/TOC lists from stretching or drifting out of sight.
- Render module sidebar entries with **clean title** on line 1 and **muted directory subtitle** (`gui/frontend/src/features/graph`) below (`TruncateTooltip` on full path).
- Highlight the currently active heading in `WikiTocAside` (`activeAnchor` prop) and strip duplicate `Module: ` prefixes / markdown inline code backticks from TOC labels.

---

### 2. Fixing the Outline ("On This Page") & Internal `#anchor` Navigation

#### [MODIFY] [rich-markdown.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/rich-markdown.tsx) & [index.css](file:///c:/Arbeit/fabrik/gui/frontend/src/index.css)
- **Root cause fix (`stampHeadingSlugs`):** Add deterministic GitHub/wiki-compatible heading `id` stamping across all `<h1..h4>` elements inside `rootRef` `.canvas-chat-prose` inside `RichMarkdown` (`stampHeadings()`), matching `cli/internal/wiki/render.go` `ExtractHeadings`:
  ```ts
  export function toHeadingSlug(text: string): string {
    const clean = text
      .toLowerCase()
      .replaceAll(/[^a-z0-9\- ]+/gu, '')
      .trim()
      .replaceAll(' ', '-');
    return clean === '' ? 'section' : clean;
  }
  ```
  Iterate headings across all segments in document order within `rootRef` (handling duplicate headings with `-2`, `-3` suffixes across Mermaid/widget segment boundaries) so `id="<slug>"` is present even immediately after synchronous render and after async Shiki hydration!
- Add `scroll-margin-top: 1rem` (`scroll-mt-4`) on `.canvas-chat-prose h1..h4` in `index.css` so scrolled headings never land flush against sticky headers.

#### [MODIFY] [overview-wiki-reader.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-reader.tsx)
- **Fix `scrollToAnchor(anchor)`:**
  1. First try `articleContainer?.querySelector<HTMLElement>(\`#${CSS.escape(anchor)}\`)`.
  2. Fallback: normalize heading `textContent` with `toHeadingSlug` and find matching `h1, h2, h3, h4` if minor markdown formatting differed.
  3. Scroll smoothly with `target.scrollIntoView({ behavior: 'smooth', block: 'start' })` AND set `activeAnchor(target.id || anchor)`.
- **Track active outline section on scroll** (via `IntersectionObserver` or scroll listener on the enclosing scroll container so "On This Page" follows your reading position).
- **Intercept `#anchor` links inside rendered wiki markdown** (`onClick` delegation on `articleContainer` checking `a[href^="#"]`) so in-page links jump to sections smoothly instead of triggering router hash changes.
- **Keep fuzzy search `#anchor` jumps working** via the same fixed `scrollToAnchor(anchor)` (retry via `requestAnimationFrame` + fallback timer until `RichMarkdown` finishes mounting the newly loaded page!).

---

### 3. Table Readability & Mermaid Diagram Sizing

#### [MODIFY] [rich-markdown.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/rich-markdown.tsx) & [index.css](file:///c:/Arbeit/fabrik/gui/frontend/src/index.css)
- Wrap rendered `<table>` nodes in `MarkdownHtmlBlock` (or post-process DOM in `onHtmlApplied` / lightweight rehype table wrapper in `markdown-pipeline.ts`) with `<div class="md-table-wrap">` (`overflow-x: auto; max-width: 100%;`), and set `.canvas-chat-prose th { white-space: nowrap; }` in `index.css` so headers like `PageRank` or `Symbol` never break mid-word (`PageR/ank`). Code paths in `<td>` wrap at `/` cleanly or scroll horizontally.

#### [MODIFY] [mermaid-block.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/mermaid-block.tsx)
- Set comfortable container height (`min-h-72`) and stop SVG shrink-to-unreadable (`max-width: none` / minimum 100% readable scale with clean horizontal scroll when wide instead of cramming a 20-node graph into tiny text).
- Add an **Expand** (`i-mdi-arrow-expand`) button in the Mermaid header bar that opens the rendered SVG diagram inside a large themed `Dialog` (`max-w-[90vw] h-[80vh]`) with interactive zoom (`+` / `-` / `Reset`).

---

### 4. Backend Graph Labels, Wiki Facts, Mermaid & Staleness (`cli/`)

#### [MODIFY] [community.go](file:///c:/Arbeit/fabrik/cli/internal/graph/community.go)
- Normalize paths with `filepath.ToSlash` before `path.Dir` (eliminating `\`).
- Implement `shortDirLabel(dir string)` stripping noisy structural folders (`src`, `internal`, `lib`, `pkg`, `app`, `features`, `components`) and keeping up to the last 2 meaningful segments (e.g. `gui/frontend/src/features/graph` -> `frontend/graph`, `cli/internal/scheduler` -> `cli/scheduler`).
- Implement `isDistinctiveHub(name string)` skipping generic symbols (`Error`, `New`, `max`, `min`, `String`, `init`, `main`, `splitProps`, `hasWindow`, ≤2 chars); append ` · <hub>` only when distinctive and different from `shortDirLabel`, disambiguating collisions deterministically.

#### [MODIFY] [facts.go](file:///c:/Arbeit/fabrik/cli/internal/wiki/facts.go)
- Populate `ModuleSummary.Dir` (full normalized directory path) alongside clean `ModuleSummary.Title` & clean slug.
- Cap `ArchitectureMermaid()` to `flowchart TB`, **max 12 top modules** (by symbols + cross-edges) plus an aggregated `other (N modules)` node if needed, **max 16 edges** (labels on top 8), two-line node labels (`frontend/graph<br/>1,260 symbols`), and rune-safe `mermaidLabel(..., 32)`.

#### [MODIFY] [render.go](file:///c:/Arbeit/fabrik/cli/internal/wiki/render.go)
- Render `# <short title>` with a clear directory/stat subtitle line (`Directory: \`...\``).
- Architecture **Subsystems** headings/list use clean short titles so the Outline stops repeating `gui\frontend\src\...`.
- God-node table uses compact columns (`Symbol`, `Kind`, `Location`, `PR`) with short location formatting.
- Overview `SourceFiles`: replace `capFiles(allFiles, 80)` with `keySourceFiles(facts)` (manifest/doc/config files + top 10 ranked hub files), excluding generated files.

#### [MODIFY] [provenance.go](file:///c:/Arbeit/fabrik/cli/internal/wiki/provenance.go)
- Filter out generated/output paths (`bindings/`, `dist/`, `build/`, `node_modules/`, `.fabrik/`, `*.gen.*`, `go.sum`, `bun.lock`) in both `HashFiles` and `pageStaleReasons` so existing manifests also become accurate immediately.

---

## Verification Plan

### Automated Tests
```bash
cd cli && go test ./internal/graph/... ./internal/wiki/... && go test ./... && go vet ./... && go build ./cmd/fabrik
cd gui && go vet ./... && go test -count=1 -skip "TestParityGraph(Status|V3)ParsesRealRepo" . ./internal/...
cd gui/frontend && bun run guard && bunx oxlint --deny-warnings <touched files> && bunx oxfmt --check <touched files> && bun test && bun run build
```
- **Go unit tests (`community_test.go`, `wiki_test.go`):** Assert `/` separators, noise-segment trimming, generic-hub filtering, duplicate disambiguation, Mermaid node/edge caps (`<= 12` nodes, `<= 16` edges, rune-safe truncation), and generated-file exclusion in `CheckStatus`.
- **Frontend tests (`rich-markdown.test.tsx`, `overview-wiki-reader.test.tsx`, `overview-layout.test.tsx`):**
  - Assert `RichMarkdown` stamps deterministic slug `id`s on `h1..h4` across Mermaid segment boundaries and wraps `<table>` in `.md-table-wrap`.
  - Assert clicking a `WikiTocAside` item calls `scrollIntoView` on the matching heading `id` and marks that outline entry active.
  - Assert clicking `#anchor` inside rendered wiki prose jumps to the heading without mutating `window.location.hash`.
  - Assert Wiki mode hides `README.md` doc tabs, renders wide (`col-span-full`) layout + wide toggle, and Stale badge tooltip lists changed files + Refresh trigger.

### Manual & Live Smoke Verification
```bash
.\cli\fabrik.exe graph build
.\cli\fabrik.exe wiki build --mode deterministic --site --fresh
.\cli\fabrik.exe wiki status    # Expect "current"
.\cli\fabrik.exe wiki list      # Clean short forward-slash titles, zero generic "· Error"
```
1. Open **Overview → Wiki** in the desktop app: verify **Wiki** spans full width cleanly above the sidebar/files section, with comfortable reading width.
2. Click headings in **"On This Page"**: confirm smooth scrolling, active highlight, and `#section` link clicks work; test fuzzy search result click jumping straight to a heading.
3. Click **Expand** on the Mermaid Architecture map and verify full-screen readability; check `God Nodes` table headers never wrap mid-word.
4. Touch a generated file (`bindings/...`) vs `README.md` to confirm stale accuracy, hover tooltip, and 1-click **Refresh**.
