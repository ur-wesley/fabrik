# Overview GitHub-Style Docs & Full-Size Wiki Subroute Relayout

## Goal

Decouple **Docs (Markdown files)** and **Wiki** inside the Overview workspace so each gets its natural layout:
1. **GitHub-style Code Overview (`/overview`)**: Place the Markdown document reader (`OverviewMarkdownCard`) directly **below `Files`** (`OverviewFileExplorer`) inside the main column, alongside the right-hand `About` metadata rail (`About`, `Languages`, `Issues`, `Graph & Canvas`, `Projects`, `Activity`).
2. **Dedicated Full-Size Wiki Subroute (`/overview/wiki`)**: Promote **Wiki** from an embedded card inside `OverviewMarkdownCard` into its own first-class Overview subroute (`/overview/wiki`) utilizing the full viewport height and width below `OverviewHero`, with independent scrolling across its 3 panes (`WikiNavSidebar`, article reader, `WikiTocAside`).

---

## Current-State Gaps

1. **Docs & Wiki are coupled in [overview-markdown-card.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-markdown-card.tsx)** via [overview-doc-header.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-doc-header.tsx) (`Docs | Wiki` `SegmentedControl` + `wide`/`split` toggle).
2. **`isDocsWide()` defaults to `true` in [overview-layout-store.ts](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-layout-store.ts)**, which causes [overview-view.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-view.tsx#L136-L142) to hoist `OverviewMarkdownCard` **above** `Files` and the `About` rail, inverting GitHub's `Files -> README.md` reading order.
3. **`DEFAULT_CLASSIC_SECTIONS`** places `tasks` between `files` and `docs` (`files`, `tasks`, `docs`), instead of `files` -> `docs` -> `tasks`.
4. **Wiki is boxed inside an Overview card** (`max-w-[1680px]` container + `rounded-card border border-line`) sharing the outer page scroll, forcing `WikiNavSidebar` and `WikiTocAside` in [overview-wiki-panels.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-panels.tsx) to rely on `lg:max-h-[calc(100vh-11rem)]` and crowding `WikiHeaderActions` with `DocHeader`'s `Docs | Wiki` + `wide` controls.

---

## Target Architecture & Inputs / State

### 1. Subroute & Navigation Model (`/overview` vs `/overview/wiki`)

Following the existing `/settings/$section` pattern in [router.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/router.tsx), [canvas-route-search.ts](file:///c:/arbeit/fabrik/gui/frontend/src/lib/canvas-route-search.ts), [router-sync.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/lib/router-sync.tsx), and [use-app-navigation.ts](file:///c:/arbeit/fabrik/gui/frontend/src/context/app-context/use-app-navigation.ts):

- **Routes (`router.tsx`)**:
  - Keep `/overview` (matching `overviewIndexRoute` or `/$screen` when `screen === 'overview'`) as the **Code** subroute so all existing `#/overview?repo=...` links and `DEFAULT_SCREEN = 'overview'` continue working unchanged.
  - Add `/overview/$section` (and optionally `/overview/wiki/$` splat or `?wikiPage=<slug>` search param in `screenSearchSchema` so multi-segment slugs such as `modules/frontend-graph` round-trip cleanly without path-encoding issues).
  - Normalize `overviewSection` to `'code' | 'wiki'` (`'code'` for `/overview` and `/overview/code`, `'wiki'` for `/overview/wiki`).
- **App Context & History**:
  - Add `overviewSection: OverviewSectionMode` (`'code' | 'wiki'`) to `AppState` in [context/app-context/types.ts](file:///c:/arbeit/fabrik/gui/frontend/src/context/app-context/types.ts), defaulting to `'code'`.
  - Add `setOverviewSectionState` and `openOverview(section?: 'code' | 'wiki', wikiSlug?: string)` to `AppActions`.
  - Extend `NavSnapshot` and `formatNavLabel` in [nav-history.ts](file:///c:/arbeit/fabrik/gui/frontend/src/lib/nav-history.ts) with `overviewSection?: 'code' | 'wiki'` (`'Overview'` vs `'Overview · Wiki'`) so Header Back/Forward and mouse buttons 3/4 restore the exact subroute.
  - Update `screenFromLocation` and add `overviewSectionFromPath` in [canvas-route-search.ts](file:///c:/arbeit/fabrik/gui/frontend/src/lib/canvas-route-search.ts) and wire sync inside [router-sync.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/lib/router-sync.tsx).
- **Overview Hero Sub-Nav ([overview-hero.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-hero.tsx))**:
  - Keep `OverviewHero` as the persistent compact `chrome-header` at the top of `OverviewView` (`shrink-0` in Wiki subroute; `sticky top-0 z-20` in Classic Code subroute).
  - Add a GitHub-style sub-navigation tab strip (`Code` | `Wiki`, using `Tabs` or `SegmentedControl` / underline tabs matching repo conventions; show subtle stale/page badge on `Wiki` when `status()?.exists` or `status()?.stale`) inside `OverviewHero` (or right-aligned / second compact sub-row inside `OverviewHero`) so switching between `/overview` and `/overview/wiki` is one click.
  - Show `OverviewConfigPopover` only on the `Code` subroute (it configures Classic Grid vs Interactive Splits for Code sections).
- **Command Palette ([palette-filters.ts](file:///c:/arbeit/fabrik/gui/frontend/src/components/command-palette/palette-filters.ts) / `palette-actions.ts`)**:
  - Add a context/navigation action (`Overview: Open Wiki` / `Go to Wiki`) that calls `actions.openOverview('wiki')`.

### 2. GitHub-Style Code Overview (`/overview`)

- **`overview-layout-store.ts` & `core/constants.ts`**:
  - Reorder `DEFAULT_CLASSIC_SECTIONS` main column to:
    1. `files` (`main`)
    2. `docs` (`main`) — directly below `files`
    3. `tasks` (`main`) — below `docs`
    Side column remains: `about`, `languages`, `issues`, `graph`, `projects`, `activity`.
  - Remove the `isDocsWide` / `docsViewMode` state and retire `STORAGE_OVERVIEW_DOCS_WIDTH_KEY` (no longer hoisting `docs` above the 2-column grid).
  - Clean migration: in `loadInitialOverviewConfig()`, if persisted `classicSections` still has `tasks` before `docs` from the old default order (or bump `version: 2` on `PERSIST_CONFIG` with a legacy parser that preserves custom visibility/column choices while placing `files -> docs -> tasks`), existing users get the new GitHub order automatically without breaking customized visibility.
- **`overview-view.tsx`**:
  - Remove the full-width `layout.isDocsWide()` branch above the grid.
  - Render all visible `mainSections` in order (`Files` -> `Docs` -> `Tasks`) inside the left `minmax(0,1fr)` column, with `sideSections` in the right `19rem` / `21rem` (`lg:` / `xl:`) rail.
- **`overview-markdown-card.tsx` & `overview-doc-header.tsx`**:
  - Simplify `OverviewMarkdownCard` to be purely the **Markdown Document Reader**:
    - Remove `OverviewWikiReader`, `WikiHeaderActions`, `WikiBreadcrumb`, `acp`, `wikiMounted`, and `viewMode` switching.
    - Replace `DocHeader` usage (or simplify `overview-doc-header.tsx` / inline the clean single-row header inside `OverviewMarkdownCard`) with:
      - Leading: file icon + quick-doc tabs (`README.md`, `AGENTS.md`, `docs/...`, `specs/...`, active `.md` file from `OverviewFileExplorer`).
      - Trailing: `Preview | Raw` `SegmentedControl` + `Open in File Viewer` `IconButton`.
  - Keep `OverviewFileExplorer` -> `selectMarkdownFile(entry.path)` behavior intact so clicking any `.md`/`.mdx`/`.markdown` file in `Files` updates the Markdown card right below it.

### 3. Full-Size Wiki Subroute (`/overview/wiki`)

- **Dedicated `OverviewWikiPage` / Subroute Shell (inside `features/overview/overview-wiki-page.tsx` or integrated into `overview-view.tsx` + `overview-wiki-reader.tsx`)**:
  - When `overviewSection === 'wiki'` (on `/overview/wiki`), `OverviewView` renders a full-bleed flex-column workspace (`flex-1 min-h-0 flex flex-col overflow-hidden`) instead of the `max-w-[1680px]` padded card grid.
  - Mount-once-visited (`wikiMounted` kept with `hidden` class when switching back to `Code` so active builds/scroll/state persist without flicker, or via `wiki-build-store` + `wikiPageCache`).
- **Full-Width Wiki Subheader**:
  - Full-bleed `border-b border-line bg-panel/30 px-4 py-1.5 shrink-0` bar directly below `OverviewHero`:
    - Left: `WikiBreadcrumb` (`Wiki › Parent › Page`) + `WikiStatusChip` (freshness/stale badge + changed files tooltip + inline refresh).
    - Right: `WikiSearchBox` (`Ctrl+K` active when `screen === 'overview' && overviewSection === 'wiki'`), `Ask` toggle button, `WikiModelPicker` + `Generate / Update` split button + `More build options` dropdown.
- **Full-Viewport 3-Pane Reader (`overview-wiki-reader.tsx` & `overview-wiki-panels.tsx`)**:
  - Replace outer-scrolling + `max-h-[calc(100vh-11rem)]` with true full-height independent scroll panes (`min-h-0 flex-1 grid grid-cols-1 lg:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[16rem_minmax(0,1fr)_14rem] overflow-hidden`):
    - **Left (`WikiNavSidebar`)**: `h-full min-h-0 overflow-y-auto border-r border-line bg-panel/15 p-3` (full height edge-to-edge on desktop; collapsible/top section on `< lg`).
    - **Center (Article Surface)**: `h-full min-h-0 overflow-y-auto px-6 py-6 sm:px-10` with comfortable prose reading width (`mx-auto w-full max-w-4xl`, allowing wide tables and Mermaid diagrams to use available center width) + `WikiBuildPanel`, `WikiAskSection`, `Relevant source files`, `RichMarkdown`, and `WikiPrevNextFooter`.
    - **Right (`WikiTocAside`)**: `hidden xl:block h-full min-h-0 overflow-y-auto border-l border-line p-3` ("On This Page" outline, independent scroll).
  - Ensure `observeWikiHeadings` in [overview-wiki-header.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-header.tsx) uses `articleContainer` as the `IntersectionObserver` `root` when `articleContainer` is the scroll container (since previously the outer page scrolled!).

---

## Invariants

1. **No `OverviewMarkdownCard` <-> `Wiki` coupling**: `OverviewMarkdownCard` only renders repository `.md` files; Wiki lives solely in the `/overview/wiki` subroute (and Lattice mode if desired, though `OVERVIEW_SECTION_META` in Classic/Lattice for `Code` keeps `files`, `docs`, `tasks`, `about`, `languages`, `issues`, `graph`, `projects`, `activity`).
2. **GitHub vertical order on `/overview`**: `Files` always appears above `Docs` (README/Markdown) in the default Classic main column, beside the right `About` rail.
3. **Full-size Wiki viewport**: On `/overview/wiki`, no `max-w-[1680px]` container, outer card border, or `calc(100vh-11rem)` clamp constrains the Wiki reader; all 3 panes utilize the full available height and width below `OverviewHero`.
4. **SolidJS & DESIGN.md compliance**: Single return per component, `splitProps` (no prop destructuring), semantic tokens (`bg-base`, `bg-panel`, `border-line`, `text-fg`, `text-muted`, `text-accent-text`), no `font-bold`, and `bun run guard` + `bun run check` pass cleanly.
5. **Back/Forward & Deep-link integrity**: Navigating between `/overview` and `/overview/wiki` updates browser hash location, `AppState.overviewSection`, and `NavHistoryState` without breaking `Screen` lattice or repo switching.

---

## Tracer-Bullet Implementation Plan

1. **Slice 1 — Routing & Navigation Subroute Plumbing**:
   - Update [canvas-route-search.ts](file:///c:/arbeit/fabrik/gui/frontend/src/lib/canvas-route-search.ts), [router.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/router.tsx), [router-sync.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/lib/router-sync.tsx), [nav-history.ts](file:///c:/arbeit/fabrik/gui/frontend/src/lib/nav-history.ts), [context/app-context/types.ts](file:///c:/arbeit/fabrik/gui/frontend/src/context/app-context/types.ts), and [use-app-navigation.ts](file:///c:/arbeit/fabrik/gui/frontend/src/context/app-context/use-app-navigation.ts) to support `/overview` (`'code'`) and `/overview/wiki` (`'wiki'`).
   - Verify with [use-app-navigation.test.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/context/app-context/use-app-navigation.test.tsx).
2. **Slice 2 — GitHub-Style Code Overview (`Files` -> `Docs`)**:
   - Update [overview-layout-store.ts](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-layout-store.ts), [core/constants.ts](file:///c:/arbeit/fabrik/gui/frontend/src/core/constants.ts), [overview-view.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-view.tsx), and [overview-markdown-card.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-markdown-card.tsx) (retire `overview-doc-header.tsx` or simplify to Docs-only header, put `docs` below `files`, remove `isDocsWide` hoist).
   - Verify with [overview-view.test.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-view.test.tsx) and [overview-layout.test.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-layout.test.tsx).
3. **Slice 3 — Overview Hero Sub-Nav & Full-Size Wiki Subroute**:
   - Add `Code | Wiki` sub-navigation tabs to [overview-hero.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-hero.tsx), add Command Palette entry, and render the dedicated full-bleed Wiki workspace in `OverviewView` when `overviewSection === 'wiki'`.
   - Update [overview-wiki-reader.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-reader.tsx), [overview-wiki-panels.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-panels.tsx), [overview-wiki-header.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-header.tsx), and [overview-wiki-search.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-search.tsx) for independent full-height 3-pane scrolling, `IntersectionObserver` root on the center scroll pane, and subroute-aware `Ctrl+K` search focus.
   - Verify with [overview-wiki-reader.test.tsx](file:///c:/arbeit/fabrik/gui/frontend/src/features/overview/overview-wiki-reader.test.tsx).

---

## Verification

- `cd gui/frontend && bun test src/features/overview src/context/app-context src/lib/nav-history.test.ts`
- `cd gui/frontend && bun run check && bun run guard && bun run build`
