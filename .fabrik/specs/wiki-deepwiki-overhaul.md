# Wiki DeepWiki Overhaul Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the Overview → Wiki produce DeepWiki-quality docs (like deepwiki.com/microsoft/vscode), show live build progress, keep the scroll position when switching Docs ↔ Wiki, and give the wiki one clean header.

**Architecture:** Four phases, each one shippable alone. (A) Progress: fix event matching, move build state into a store that survives unmounts, and send per-page status. (B) Toggle: stop the layout from reflowing when the mode changes, keep both panes mounted, and pin the card's position on screen. (C) Header: merge the 3–4 stacked bars into one header that has the same layout in Docs and Wiki mode. (D) Quality: plan pages around real code subsystems (package/feature dirs) instead of Leiden communities. The AI writer reads the source files and writes cited prose. Citations are checked, and bad pages are retried or reported, never cached in silence.

**Tech Stack:** Go 1.x (`cli/internal/wiki`, `cli/canvasapi`), SolidJS + Tailwind/UnoCSS + bun:test (`gui/frontend`), Wails v3 events.

**Spec:** This document (user request 2026-11-27) + prior context in `.fabrik/specs/code-wiki.md` and `.fabrik/specs/wiki-reader-polish.md`.

## Root causes (verified in code)

| # | Symptom | Root cause |
|---|---|---|
| 1 | No progress during DeepWiki build | `handleProgressEvent` drops every event: `ev.repo_path !== local.repo.trim()` (`overview-wiki-reader.tsx:132`). Go's `ResolveRepo` → `store.RepoRoot` → `git rev-parse --show-toplevel` returns `C:/arbeit/fabrik` (forward slashes), while the GUI repo is `C:\arbeit\fabrik`. So the banner stays on "Starting…" and `done` never arrives. Also, build state lives in the reader component, which unmounts on every Docs/Wiki toggle. |
| 2 | Very bad wiki content | (a) The default **Rebuild** button is deterministic and turns out stats tables. (b) Module pages come from graph communities with nonsense names (`frontend/api · Date`) that mix Go and TS. (c) The AI writer is told to "enrich" a stats-table draft, which steers it to rewrite the tables. (d) When AI fails, the page quietly falls back to deterministic output **but is stamped with the AI generator name** (`build.go:216`), so later AI builds cache the bad page forever (`build.go:168`). (e) Outline depth is capped at 2 and has only 4–10 chapters. DeepWiki uses 20–40 hierarchical pages. |
| 3 | Docs → Wiki jumps to top | `isDocsWide()` returns `true` in wiki mode (`overview-layout-store.ts:285`), so `overview-view.tsx:136` moves the docs card into a different DOM slot. That remounts the card, and the wiki reader shows a short spinner. The page height collapses and the browser clamps `scrollTop`. |
| 4 | Messy header | Card header + a two-row `WikiHeaderToolbar` + search row + ask row. Two "refresh" buttons, a bare "Fresh" checkbox, and the model picker floating between them. Docs mode and Wiki mode have different right-hand clusters. |

## Global Constraints

- Go: `cd cli && go test ./... && go vet ./...` and `cd gui && go test ./...` must pass.
- Frontend: `cd gui/frontend && bun test && bun run check && bun run lint` must pass.
- Compare repo paths only with `repoPathKey()` from `gui/frontend/src/lib/repo.ts`, never with `===` on raw strings.
- Use existing UI primitives only (`components/ui/*`: `Button`, `IconButton`, `SegmentedControl`, `dropdown-menu`, `popover`, `Badge`, `Spinner`, `FastTip`). No new UI libraries.
- Wails bindings: after changing Go RPC/struct signatures, regenerate bindings (`wails3 generate bindings` per repo task) and commit them together with the Go change.
- `manifest.json` `schema_version` goes from `1` → `2` (nested slugs, `kind` values change). Status/reads must still load a v1 manifest without crashing (it shows as stale).
- ADHD-friendly copy: buttons say what they do ("Generate with AI", "Quick build (no AI)"). Avoid the jargon labels "DeepWiki AI" and "Deterministic".
- Issue tracking: one `bd` issue per task (`bd create`), closed as each task lands.

## Review Focus

1. **Build started, then the user navigates away from Overview and back** → progress is still visible and `done` still reloads the wiki (store-owned state, Task A2).
2. **ACP provider returns non-JSON or a tiny outline** → one repair retry, then the deterministic subsystem outline is used and the reason shows in the warnings (Task D2).
3. **AI writes a citation to a path or line range that doesn't exist** → the link is turned into plain text and the page is not dropped. A page with zero valid citations is retried once, then marked failed (Task D4).
4. **Incremental build after a partly failed AI build** → failed pages are regenerated and successful ones are cached (Task A3 test `TestFallbackPagesAreNotCachedAsAI`).
5. **Old v1 wiki on disk (current `.fabrik/wiki`)** → the reader still opens it, shows "Stale", and the next build replaces `modules/*.md` and prunes the obsolete files (Task D1 prune test).

---

## Phase A — Live build progress

### Task A1: Robust progress event matching

**Files:**
- Modify: `gui/frontend/src/lib/api/wiki.ts`
- Test: `gui/frontend/src/lib/api/wiki.test.ts` (create)

**Interfaces:**
- Produces: `export function matchesWikiBuild(ev: WikiBuildProgressEvent, repo: string, runId: string): boolean`. Returns true when `runId !== '' && ev.run_id === runId`, else when `repoPathKey(ev.repo_path) === repoPathKey(repo)`.

- [ ] **Step 1: Write failing tests**

```ts
it('matches forward-slash Go paths to backslash GUI paths', () => {
  expect(matchesWikiBuild(ev({ repo_path: 'C:/Arbeit/fabrik', run_id: 'r1' }), 'c:\\arbeit\\fabrik', '')).toBe(true);
});
it('prefers run id when known', () => {
  expect(matchesWikiBuild(ev({ repo_path: 'D:/other', run_id: 'r1' }), 'C:\\Arbeit\\fabrik', 'r1')).toBe(true);
  expect(matchesWikiBuild(ev({ repo_path: 'C:/Arbeit/fabrik', run_id: 'r2' }), 'C:\\Arbeit\\fabrik', 'r1')).toBe(false);
});
```

- [ ] **Step 2:** `cd gui/frontend && bun test src/lib/api/wiki.test.ts` → FAIL (not exported).
- [ ] **Step 3:** Implement `matchesWikiBuild` in `wiki.ts`.
- [ ] **Step 4:** Re-run → PASS.
- [ ] **Step 5:** Commit `fix(gui): match wiki progress events by run id / normalized repo path`.

### Task A2: Build-state store that survives unmounts

**Files:**
- Create: `gui/frontend/src/features/overview/wiki-build-store.ts`
- Modify: `gui/frontend/src/features/overview/overview-wiki-reader.tsx` (remove `building`, `buildRunId`, `buildProgress` signals and the `Events.On` block, read from store instead)
- Test: `gui/frontend/src/features/overview/wiki-build-store.test.ts`

**Interfaces:**
- Consumes: `matchesWikiBuild` (A1), `api.wikiStartBuild`, `api.wikiBuild`, `api.wikiCancelBuild`.
- Produces:

```ts
export type WikiPageStatus = 'queued' | 'writing' | 'done' | 'cached' | 'failed';
export interface WikiBuildPageState { readonly slug: string; readonly title: string; readonly status: WikiPageStatus; readonly error?: string }
export interface WikiBuildState {
  readonly runId: string; readonly mode: 'ai' | 'deterministic';
  readonly stage: WikiBuildStage; readonly provider: string; readonly model: string;
  readonly startedAt: number;            // Date.now() at start
  readonly pages: readonly WikiBuildPageState[];
  readonly activity: readonly string[];  // newest last, capped at 50
  readonly currentSlug: string; readonly error: string; readonly warnings: readonly string[];
}
export function useWikiBuild(repo: () => string): {
  state: () => WikiBuildState | null;   // null = idle
  active: () => boolean;
  elapsedMs: () => number;              // ticks every 1s while active
  startAI(opts: { provider: string; model: string; fresh: boolean }): Promise<void>;
  startQuick(opts: { fresh: boolean }): Promise<void>;
  cancel(): Promise<void>;
  onFinished(cb: (s: WikiBuildState) => void): void; // fires once on done/error/cancelled
};
```

The store is module-level and keyed by `repoPathKey(repo)`. It holds one `Events.On(WIKI_EVENT_BUILD_PROGRESS)` subscription, registered lazily and never torn down by components. A finished state stays in the store for 10s (so the summary can render), then resets to `null`.

- [ ] **Step 1: Failing tests** (drive with `Events.Emit` like `overview-wiki-reader.test.tsx` does):
  - `keeps progress after the consuming component unmounts and remounts`: start → emit `writing` 2/5 → dispose component → render again → text contains `2 / 5`.
  - `elapsed ticks without events`: start, advance 3s with fake timers → `elapsedMs() >= 3000`.
  - `outline event populates page list as queued` (uses A3 `pages` payload).
- [ ] **Step 2:** `bun test src/features/overview/wiki-build-store.test.ts` → FAIL.
- [ ] **Step 3:** Implement the store and rewire the reader to it. On `done`, the reader reloads the wiki via `onFinished`.
- [ ] **Step 4:** Re-run store + `overview-wiki-reader.test.tsx` → PASS.
- [ ] **Step 5:** Commit `feat(gui): wiki build store survives unmount, ticks elapsed time`.

### Task A3: Per-page progress + honest fallback in the Go engine

**Files:**
- Modify: `cli/internal/wiki/types.go` (`BuildProgressEvent`), `cli/internal/wiki/build.go`
- Modify: `gui/frontend/src/lib/api/wiki.ts` (mirror fields, add `'outline'` to `WikiBuildStage` + `WIKI_STAGES`)
- Regenerate: Wails bindings
- Test: `cli/internal/wiki/wiki_test.go`

**Interfaces:**
- Produces (Go, JSON):

```go
type ProgressPage struct { Slug string `json:"slug"`; Title string `json:"title"`; ParentSlug string `json:"parent_slug,omitempty"` }
// added to BuildProgressEvent:
Pages        []ProgressPage `json:"pages,omitempty"`        // only on stage "outline"
PageStatus   string         `json:"page_status,omitempty"`  // queued|writing|done|cached|failed (with CurrentSlug)
Warning      string         `json:"warning,omitempty"`
PagesWritten int            `json:"pages_written,omitempty"` // on "done"
PagesCached  int            `json:"pages_cached,omitempty"`
PagesFailed  int            `json:"pages_failed,omitempty"`
```

- Stage order: `graph → planning → outline → writing → indexing → site → done`. `outline` is emitted once, after specs are final (AI or deterministic).
- When AI synthesis fails for a page: content = deterministic fallback, `rec.Generator = "deterministic"`, emit `PageStatus:"failed"` + `Warning`, and count it in `PagesFailed`.

- [ ] **Step 1: Failing tests** using the existing fake synthesizer from `TestAIModeStampsAuthoritativeProvenanceAndIncrementallySkips`:
  - `TestFallbackPagesAreNotCachedAsAI`: the synth fails for slug X → manifest record X has `Generator == "deterministic"` → second AI build calls `SynthesizePage` for X again and not for the others.
  - `TestProgressEmitsOutlineAndPerPageStatus`: collect events. Exactly one `outline` event, with `len(Pages) == len(manifest.Pages)`. Every slug gets a terminal `PageStatus` (`done|cached|failed`). The `done` event has `PagesWritten+PagesCached+PagesFailed == PagesTotal`.
- [ ] **Step 2:** `cd cli && go test ./internal/wiki -run 'Fallback|Outline' -v` → FAIL.
- [ ] **Step 3:** Implement in `build.go`, mirror the types in `wiki.ts`, regenerate bindings.
- [ ] **Step 4:** Go tests + `bun test src/features/overview` → PASS.
- [ ] **Step 5:** Commit `feat(wiki): per-page progress events; never cache failed AI pages`.

### Task A4: Progress panel UI

**Files:**
- Modify: `gui/frontend/src/features/overview/overview-wiki-panels.tsx` (replace `WikiBuildProgressBanner` with `WikiBuildPanel`)
- Test: `gui/frontend/src/features/overview/overview-wiki-reader.test.tsx`

**Interfaces:**
- Consumes: `useWikiBuild` (A2).
- Produces: `WikiBuildPanel(props: { state: WikiBuildState; elapsedMs: number; onCancel: () => void; onRetryFailed: () => void })`.

Layout (sits directly under the header):
- Row 1: stage stepper `Scan · Plan · Write · Index` (current one highlighted, done ones checked), `provider / model` badge, `12 / 31 pages`, `mm:ss`, **Cancel**.
- Row 2: progress bar (indeterminate stripe while `total == 0`).
- Row 3: last activity line (mono, truncated, full text on hover).
- Collapsible "Pages" list (collapsed by default): one row per page with a status icon (queued ○, writing spinner, done ✓, cached ↺, failed ⚠ + error tooltip).
- After it finishes: a summary line for 10s, e.g. `Done in 4:12 · 28 written · 2 cached · 1 failed [Retry failed]`. Retry = `startAI({ fresh:false })`; only failed pages regenerate because of A3.

- [ ] **Step 1: Failing test** `shows stage, page counter, live elapsed and per-page list during AI build`: emit `outline` (3 pages), `writing` slug a=writing, then a=done → expects `1 / 3 pages`, the stepper shows `Write` as current, and expanding Pages shows 1 ✓ + 2 ○.
- [ ] **Step 2:** `bun test src/features/overview/overview-wiki-reader.test.tsx` → FAIL.
- [ ] **Step 3:** Implement `WikiBuildPanel`.
- [ ] **Step 4:** → PASS.
- [ ] **Step 5:** Commit `feat(gui): wiki build panel with stages, per-page status, retry failed`.

---

## Phase B — Docs ↔ Wiki toggle keeps position

### Task B1: Stable layout + scroll anchoring on toggle

**Files:**
- Modify: `gui/frontend/src/features/overview/overview-layout-store.ts` (`isDocsWide` no longer depends on `docsViewMode`; default override `'wide'`, persisted under the existing overview layout key)
- Modify: `gui/frontend/src/features/overview/overview-markdown-card.tsx` (lazy-mount the wiki pane once, then toggle with the `hidden` class. Wrap the mode change in the anchor helper)
- Create: `gui/frontend/src/lib/scroll-anchor.ts`
- Test: `gui/frontend/src/lib/scroll-anchor.test.ts`, `gui/frontend/src/features/overview/overview-layout.test.tsx`

**Interfaces:**
- Produces: `export function preserveViewportAnchor(anchor: HTMLElement | undefined, mutate: () => void): void`. Records `anchor.getBoundingClientRect().top`, runs `mutate()`, then after two `requestAnimationFrame`s finds the nearest scrollable ancestor (`overflow-y: auto|scroll`) and adds `(newTop - oldTop)` to its `scrollTop`. It does nothing if `anchor` is undefined or has no scroll ancestor.

Decision (needs user OK, see handoff): Docs and Wiki share one width setting (default **wide**). The expand/collapse button keeps working in both modes, and switching mode never moves the card.

- [ ] **Step 1: Failing tests**
  - `scroll-anchor.test.ts`: a fake scroll container with `scrollTop = 800` and an anchor whose rect top goes from 120 → 40 after `mutate` → `scrollTop === 720`.
  - `overview-layout.test.tsx`: `setDocsViewMode('wiki')` leaves `isDocsWide()` unchanged. `setDocsViewMode('docs')` after toggling wide off keeps it off.
  - `overview-layout.test.tsx`: toggling Docs → Wiki → Docs keeps the same `section[aria-label="Markdown document reader"]` element (identity check, no remount).
- [ ] **Step 2:** `bun test src/lib/scroll-anchor.test.ts src/features/overview/overview-layout.test.tsx` → FAIL.
- [ ] **Step 3:** Implement the helper, the store change, and the lazy-mounted panes. Give the wiki loading fallback `min-h-[24rem]` so the first load doesn't collapse the height.
- [ ] **Step 4:** → PASS. Manual check in `bun run dev`: scroll halfway down Overview, toggle Docs/Wiki several times, and confirm the card header stays at the same screen position.
- [ ] **Step 5:** Commit `fix(gui): docs/wiki toggle keeps scroll position and pane state`.

---

## Phase C — One uniform header

### Task C1: Unified card header for Docs and Wiki

**Files:**
- Create: `gui/frontend/src/features/overview/overview-doc-header.tsx`
- Modify: `overview-markdown-card.tsx` (use the new header in both modes), `overview-wiki-header.tsx` (delete `WikiHeaderToolbar`, keep the scroll helpers), `overview-wiki-reader.tsx` (pass the header slots up via props/context instead of rendering its own toolbar + search row), `overview-wiki-panels.tsx` (`WikiSearchSection` → popover results, `WikiEmptyState` copy)
- Test: `overview-wiki-reader.test.tsx`, `overview-layout.test.tsx`

**Interfaces:**
- Produces:

```tsx
export interface DocHeaderProps {
  readonly leading: JSX.Element;      // Docs: file tabs · Wiki: breadcrumb "Wiki › Parent › Page"
  readonly actions?: JSX.Element;     // mode-specific cluster
  readonly mode: 'docs' | 'wiki';
  readonly onModeChange: (m: 'docs' | 'wiki') => void;
  readonly wide: boolean; readonly onToggleWide: () => void; readonly showWide: boolean;
}
```

Fixed anatomy, one 40px row, same in both modes:
`[icon] leading ……… actions │ [Docs|Wiki] [⇔]`. Mode switch + width are always last, in the same pixel position. All controls are `size="sm"`, icon buttons `size-7`, and a 1px `border-line` divider sits before the mode switch.

Wiki `actions` (left → right):
1. **Search**: compact `Input` (w-48, expands to w-72 on focus, placeholder `Search wiki  Ctrl K`). Results open in a `popover` anchored under the input (replaces the full-width search row). `Ctrl/Cmd+K` focuses it while the wiki is visible.
2. **Status chip**: `● Up to date · 2h ago` (success dot) or `● Outdated · 5 files` (warning dot). The `FastTip` shows version, `branch@commit`, the exact generated time, the generator (AI model or "quick build"), and up to 8 changed files. Clicking it when outdated = **Update** (AI if a model was used last time, else quick).
3. **Ask**: `Button ghost` that toggles the Ask panel (the panel itself stays under the header).
4. **Generate** group (joined controls): `[ModelPickerPopover compact] [✨ Generate]` + `[▾]` `dropdown-menu` with: `Regenerate all pages (fresh)`, `Quick build (no AI)`, separator, `Export static site`, `Open llms.txt`. The "Fresh" checkbox and the duplicate Rebuild/Refresh buttons are removed.

While a build runs, Generate becomes `Building… 12/31` and opens the build panel (A4) when clicked.

Docs `actions`: `[Preview|Raw]` + open-in-viewer `IconButton`. Same sizes and divider.

Empty state (`WikiEmptyState`): headline `No wiki yet`, one sentence ("Fabrik reads your code and writes a browsable, cited guide to it, like DeepWiki."), primary `[model ▾][✨ Generate with AI]`, secondary text button `Quick build without AI`.

- [ ] **Step 1: Update/failing tests**
  - Header has exactly one `role="toolbar"`/row, and no element with the text `Fresh` or `DeepWiki AI`.
  - In both modes, the `Documentation source mode` segmented control is the last-but-one control in the header (same position).
  - Typing in `[aria-label="Search wiki"]` opens a popover listing hits. Selecting one navigates and closes it (adapt the existing search test).
  - Clicking the outdated status chip triggers a build (spy `api.wikiBuild` / `wikiStartBuild`).
- [ ] **Step 2:** `bun test src/features/overview` → FAIL.
- [ ] **Step 3:** Implement `DocHeader` and move the wiki controls into it.
- [ ] **Step 4:** → PASS; `bun run check && bun run lint`.
- [ ] **Step 5:** Commit `feat(gui): unified docs/wiki header with search popover, status chip, generate menu`.

---

## Phase D — DeepWiki-quality content

### Task D1: Subsystem discovery replaces community modules

**Files:**
- Create: `cli/internal/wiki/subsystems.go`, `cli/internal/wiki/subsystems_test.go`
- Modify: `cli/internal/wiki/facts.go` (`RepoFacts.Subsystems`, drop `Modules` from page planning), `render.go` (`BuildPageSpecs` → `DefaultOutline`), `build.go` (`pruneObsolete` covers all `*.md` under outDir except `site/`; `relPrefix = strings.Repeat("../", strings.Count(RelPath, "/"))`), `types.go` (`ManifestSchemaVersion = 2`)

**Interfaces:**
- Produces:

```go
type SymbolRef struct { Name, Kind, Path, Signature, Doc string; Line, EndLine int }
type Subsystem struct {
    ID, Dir, Title, Lang string
    Files      []string     // repo-relative, forward slashes, generated paths excluded
    KeySymbols []SymbolRef  // top 12 exported by pagerank
    DocComment string       // Go package doc / first README paragraph in Dir
    DependsOn, UsedBy []string // Subsystem IDs, from graph edges, sorted by weight
    Score      float64      // sum pagerank + 0.1*len(Files)
}
func DiscoverSubsystems(g graph.WikiGraphData, repoRoot string) []Subsystem
func DefaultOutline(f *RepoFacts) []PageSpec
```

Grouping rules (in this order):
1. Go: the package dir of each `.go` file.
2. TS/JS: `src/features/<x>`, `src/components/<x>`, `src/lib/<x>`, `src/<x>`, otherwise the parent dir.
3. Other languages: parent dir, depth ≤ 3.

Groups with fewer than 3 files merge into their parent dir. Keep the top 40 by `Score`. `Title` is a humanized last path segment (`canvasapi` → `Canvas API` only when it is a known acronym map entry, else `Canvasapi` → title-case; `issue-store` → `Issue Store`). Test files are excluded from `Files` but counted.

`DefaultOutline` (used for quick builds and as the AI fallback) produces DeepWiki-shaped pages:
`overview` (README) → `getting-started` (capabilities: tasks/CLI) → `architecture` (top-level-dir mermaid) → one section page per top-level dir (`cli`, `gui`, …), with one child page per subsystem (`cli/wiki`, `gui/overview`) → `development` (build/test/lint/flows).

- [ ] **Step 1: Failing tests** (fixture graph built in-test, as `wiki_test.go` does):
  - `TestDiscoverSubsystemsGroupsByPackageAndFeature`: files `cli/internal/wiki/{a,b,c}.go`, `gui/frontend/src/features/overview/{x,y,z}.tsx`, plus `gui/frontend/src/features/overview/x.test.tsx` → 2 subsystems with IDs `cli/internal/wiki` and `gui/frontend/src/features/overview`, and the test file is not in `Files`.
  - `TestDiscoverSubsystemsMergesTinyDirs`: a dir with 1 file merges into its parent.
  - `TestDefaultOutlineIsHierarchical`: has `overview` first, and every subsystem page has a `ParentSlug` equal to its top-level section. Slugs have ≤ 3 segments.
  - `TestBuildPrunesObsoletePagesFromV1`: pre-create `modules/old.md` + a v1 manifest → after build, `modules/old.md` is gone and `site/` is untouched.
- [ ] **Step 2:** `cd cli && go test ./internal/wiki -run 'Subsystem|DefaultOutline|Prune' -v` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** → PASS (and the existing wiki tests updated for the new slugs).
- [ ] **Step 5:** Commit `feat(wiki): subsystem discovery and DeepWiki-shaped default outline`.

### Task D2: AI outline planner with validation and repair

**Files:**
- Modify: `cli/canvasapi/wiki.go` (`buildWikiOutlinePrompt`, `PlanOutline`), `cli/internal/wiki/build.go` (`mergePlannedSpecs` → `ValidateOutline`)
- Create: `cli/internal/wiki/outline.go`, `cli/internal/wiki/outline_test.go`
- Test: `cli/canvasapi/wiki_test.go` (create if missing)

**Interfaces:**
- Produces:

```go
// ValidateOutline drops unknown files, dedups slugs, repairs parents (unknown parent → top level),
// caps depth at 3, caps pages at 45, and returns human-readable issues.
func ValidateOutline(plan *OutlinePlan, knownFiles map[string]bool) ([]PageSpec, []string)
const MinOutlinePages = 8
```

- `OutlinePlanRequest` gains `RepairHint string`. `PlanOutline` retries **once** with `RepairHint` = the parse error or ValidateOutline issues when the JSON is invalid or there are `< MinOutlinePages` valid pages. After that, `Build` uses `DefaultOutline` and adds a warning.
- Planner prompt contract (exact rules to include):
  1. "You are planning a DeepWiki-style wiki for `<repo>`, like deepwiki.com. Organize by what the system does (features, subsystems, data flow), not by folder statistics."
  2. "Produce 12–40 pages in up to 3 levels. Top-level sections first (Overview, then major subsystems, then Development/Operations); child pages explain one component or flow each."
  3. "Every page lists 3–15 real `source_files` from the digest; never invent paths."
  4. "`summary` = one sentence on what the reader learns."
  5. "Output JSON only."
- Digest = README excerpt (≤ 1500 chars), key files, capabilities (≤ 20), and the `Subsystems` (ID, title, file count, first 8 files, top 6 symbol names, first line of DocComment, DependsOn). No communities.

- [ ] **Step 1: Failing tests**
  - `TestValidateOutlineDropsUnknownFilesAndRepairsParents`
  - `TestValidateOutlineCapsDepthAndCount`
  - `TestPlanOutlineRetriesOnceWithRepairHint` (fake `runReadOnlyPrompt` returns `"not json"` then valid JSON → 2 calls, and the second prompt contains the parse error).
  - `TestBuildFallsBackToDefaultOutlineAfterFailedRepair` → warning contains `outline`, and specs == `DefaultOutline`.
- [ ] **Step 2:** `go test ./internal/wiki ./canvasapi -run 'Outline' -v` → FAIL.
- [ ] **Step 3:** Implement (make `runReadOnlyPrompt` injectable on `acpWikiSynthesizer` via a `run func(...)` field for tests).
- [ ] **Step 4:** → PASS.
- [ ] **Step 5:** Commit `feat(wiki): validated DeepWiki outline planner with one repair retry`.

### Task D3: Page writer prompt grounded in source files

**Files:**
- Modify: `cli/canvasapi/wiki.go` (`buildWikiSynthesisPrompt`), `cli/internal/wiki/types.go` (`PageSynthesisRequest`: drop `DraftMD`, add `Outline []PageSpec`, `Symbols []SymbolRef`, `RetryFeedback string`), `cli/internal/wiki/build.go` (stop sending the deterministic draft to the AI)
- Modify: `cli/internal/tmpl/agents/wiki-writer.md` and its synced copies (`install/templates/agents/wiki-writer.md`; `steps: 30` → `60`)
- Test: `cli/canvasapi/wiki_test.go`

**Interfaces:**
- Consumes: `Subsystem.KeySymbols` (D1), the validated outline (D2).
- The prompt must contain these parts, in order:
  1. Role: "Write one page of a DeepWiki-style wiki for `<repo>`. Readers are engineers new to the codebase."
  2. Page context: title, summary, parent title, sibling + child titles **with their relative links** (`[Title](../cli/wiki.md)`) so cross-links resolve.
  3. Required reading: "Read every file below with your file tools before writing" + the source file list + key symbols with `path:line-endline`.
  4. Format contract:
     - Start with `# <Title>`, then a 2–4 sentence **purpose & scope** intro that links related pages.
     - `##` sections that explain *how it works* in prose (what calls what, data shapes, lifecycle, design decisions), not file inventories.
     - At least one `mermaid` diagram whose nodes are real identifiers (types/functions/files) from the code.
     - A "Key components" table: `Component | Location | Responsibility`.
     - End every `##` section with `Sources: [path:L12-L48](path#L12-L48), …` using repo-relative paths.
     - No YAML frontmatter, no provenance banner, no "Relevant source files" list (the reader renders that itself).
  5. If `RetryFeedback != ""`: "Your previous attempt was rejected: <feedback>. Fix that."

- [ ] **Step 1: Failing test** `TestSynthesisPromptContainsGroundingContract`: build a prompt from a fixture request → contains each source path, a `path:12-48` symbol ref, a sibling relative link, `Sources:`, `mermaid`, and does **not** contain `## Snapshot Metadata` (the old draft).
- [ ] **Step 2:** `go test ./canvasapi -run SynthesisPrompt -v` → FAIL.
- [ ] **Step 3:** Implement and sync the agent template copies (`go test ./internal/tmpl` covers the sync).
- [ ] **Step 4:** → PASS.
- [ ] **Step 5:** Commit `feat(wiki): source-grounded DeepWiki page writer prompt`.

### Task D4: Validate pages, fix citations, retry once

**Files:**
- Create: `cli/internal/wiki/validate.go`, `cli/internal/wiki/validate_test.go`
- Modify: `cli/internal/wiki/build.go`

**Interfaces:**
- Produces:

```go
type PageCheck struct { Words, Citations, Broken int; HasMermaid bool; Issues []string }
// CheckPage counts words, finds links/`path:N(-M)` refs, verifies each path exists under root and lines ≤ file length,
// and returns md with broken citation links unwrapped to plain `code` text.
func CheckPage(md, root string) (fixed string, chk PageCheck)
func (c PageCheck) Acceptable() bool // Words >= 250 && Citations-Broken >= 1
```

- In `Build`: after `SynthesizePage`, run `CheckPage`. If not `Acceptable()`, call `SynthesizePage` once more with `RetryFeedback = strings.Join(chk.Issues, "; ")`. If it still fails, mark the page failed (A3 path).

- [ ] **Step 1: Failing tests**
  - `TestCheckPageUnwrapsBrokenCitations`: `[x](missing.go#L1-L5)` → plain `` `missing.go:1-5` ``, `Broken == 1`.
  - `TestCheckPageRejectsOutOfRangeLines`: a 10-line file cited at `#L50` → counted as broken.
  - `TestCheckPageAcceptsGroundedPage`: 300 words + 2 valid citations + mermaid → `Acceptable()`.
  - `TestBuildRetriesThinPageOnceWithFeedback`: fake synth returns 20 words, then a good page → 2 calls, and the second request has non-empty `RetryFeedback`.
- [ ] **Step 2:** `go test ./internal/wiki -run 'CheckPage|RetriesThin' -v` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** → PASS.
- [ ] **Step 5:** Commit `feat(wiki): validate AI pages, repair citations, retry once`.

### Task D5: Readable quick (no-AI) pages

**Files:**
- Modify: `cli/internal/wiki/render.go` (render bodies for the `DefaultOutline` page kinds: `overview`, `getting-started`, `architecture`, `section`, `subsystem`, `development`)
- Test: `cli/internal/wiki/wiki_test.go`

Rules:
- `overview`: README intro (first 2 paragraphs), "What's in this wiki" list linking sections. Stats go to a final `## Repository statistics` section, never at the top.
- `subsystem`: DocComment as the intro. "Key components" table (`Component | Location | Responsibility` = symbol name | `[path:line](path#Lline)` | first sentence of `Doc` or signature). "Depends on / Used by" links to sibling subsystem pages. A small `flowchart LR` of DependsOn/UsedBy (≤ 8 nodes).
- `section`: one-paragraph description + a table of child subsystem pages with their one-line summaries.
- No PageRank/cohesion numbers anywhere in prose pages.

- [ ] **Step 1: Failing test** `TestQuickBuildPagesAreReadable`: build the fixture in deterministic mode → `overview.md` starts (after the banner) with README text, not a table. The subsystem page contains `Key components` and a `#L` link, and the strings `PageRank`/`cohesion` are absent.
- [ ] **Step 2:** `go test ./internal/wiki -run QuickBuild -v` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** → PASS.
- [ ] **Step 5:** Commit `feat(wiki): readable quick-build pages from subsystems`.

### Task D6: Reader shows the DeepWiki shape

**Files:**
- Modify: `cli/internal/wiki/types.go` (`PageContent.SourceFiles []string`), `build.go` (`ReadPage` fills it), regenerate bindings
- Modify: `overview-wiki-panels.tsx` (`WikiNavSidebar`: one numbered, collapsible tree from `parent_slug`; remove the Pages/Modules split; "Machine" links move into the Generate menu, see C1), `overview-wiki-reader.tsx` (collapsible "Relevant source files" chip list above the article. Clicks on repo-relative links / `path#Lnn` call `onOpenFile(path)`; this prop exists today but is unused)
- Test: `overview-wiki-reader.test.tsx`

**Interfaces:**
- Produces: `export function buildWikiTree(pages: readonly PageRecord[]): readonly WikiTreeNode[]` with `interface WikiTreeNode { page: PageRecord; number: string; children: readonly WikiTreeNode[] }` (numbers like `1`, `2.3`; ordered by `order`; orphans become roots).
- Produces: `export function repoLinkTarget(href: string): string | null`. Returns the repo-relative path for `path`, `path#L12`, `path#L12-L40`. Returns null for `http(s):`, `#anchor`, and `*.md` wiki links (those go to `selectPage`).

- [ ] **Step 1: Failing tests**
  - `buildWikiTree numbers nested pages` (`overview`→`1`, `cli`→`2`, `cli/wiki`→`2.1`).
  - `repoLinkTarget` table test for the 5 href shapes above.
  - Clicking `[x](cli/internal/wiki/build.go#L20-L40)` in the article calls `onOpenFile('cli/internal/wiki/build.go')`. Clicking `[Wiki](../cli/wiki.md)` loads page `cli/wiki`.
  - The "Relevant source files" toggle lists `page.source_files`.
- [ ] **Step 2:** `bun test src/features/overview` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** → PASS; full gates: `cd cli && go test ./... && go vet ./...`, `cd gui && go test ./...`, `cd gui/frontend && bun test && bun run check && bun run lint`.
- [ ] **Step 5:** Commit `feat(gui): numbered wiki tree, source-file chips, clickable code citations`.

### Task D7: End-to-end check on this repo

- [ ] **Step 1:** `cd cli && go build ./cmd/fabrik && ./fabrik wiki build --mode deterministic --fresh` → check `.fabrik/wiki/manifest.json`: `schema_version: 2`, ≥ 15 pages, no `modules/`.
- [ ] **Step 2:** In the GUI (`mise run gui:dev` or the repo's dev task): Overview → Wiki → Generate with AI on a real provider. Confirm the stages advance, the page list fills, elapsed ticks, and toggling Docs/Wiki mid-build keeps both the progress and the scroll position.
- [ ] **Step 3:** Spot-read 3 AI pages (overview, one CLI subsystem, one GUI feature). Each has a purpose intro, a mermaid diagram with real identifiers, a key-components table, and `Sources:` links that open the right file.
- [ ] **Step 4:** Update `.fabrik/specs/code-wiki.md` (Architecture §1–4) to describe subsystems, the outline/validation passes, and the progress protocol. Commit `docs(wiki): document DeepWiki overhaul`.

---

## Self-review notes

- Coverage: progress (A1–A4), scroll jump (B1), header (C1), quality (D1–D6), verification (D7). All 4 user complaints are mapped.
- Types used across tasks: `WikiBuildState`/`useWikiBuild` (A2 → A4, C1), `ProgressPage`/`PageStatus` (A3 → A2/A4), `Subsystem`/`SymbolRef`/`DefaultOutline` (D1 → D2, D3, D5), `ValidateOutline`/`MinOutlinePages` (D2), `CheckPage`/`PageCheck` (D4), `PageContent.SourceFiles` (D6).
- Order: A and B are independent and can ship first (fast wins). C depends on A2 (build state in the header). D1 → D2 → D3 → D4 are sequential; D5 needs D1; D6 needs D1 (nested slugs).
