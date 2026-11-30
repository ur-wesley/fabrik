# GUI UI Polish — modern, uniform look

Status: implemented · 2026-11-26 · scope: `gui/frontend/src` · epic `f-d8cd118f` (31/33 child tickets done, label `ui-polish`)

## Next action

1. Visual QA in the running app, light + dark: `f-0acf56b2`. The dev gallery is at `#/gallery` and opens from the palette via "Open UI gallery".
2. Clear the class-guard warnings and promote those rules to errors: `f-c2c17aee`.

**Decisions taken:** (1) Plex Sans for the UI, Condensed only for dense data, Serif only for the wordmark · (2) content text at 13px · (3) radius as role variables (`--radius-control/card/floating/dialog/pill` → `rounded-control` …) · (4) one floating glass surface. Also: hard-coded text and surface combos become reusable utilities (`text-body`, `text-meta`, `text-label`, `text-title`, …), Puppertino is removed, and keyboard shortcuts are unified (`ui/kbd` + hotkey catalog).

---

## 0. Findings (audit snapshot)

`bun run guard` is clean (792 files), and the token layer (`@theme inline`, OKLCH, dark mode) is solid. The drift is **above** the token layer: there are no shared primitives for common patterns, so each feature hand-rolls its own version.

| Area | What the code shows | Effect |
| --- | --- | --- |
| Raw buttons | 307 raw `<button>` vs 416 `<Button>`. Most in `features/graph/*` (graph-card-actions 14, inspector-post-build-card 10, inspector-header-actions 10, gantt-toolbar 9) | Hover, focus and size differ per screen; many raw buttons probably have no visible keyboard focus (only 51 `focus-visible:ring` in the whole tree) |
| Popovers | 11 files style Kobalte `Popover.Content` themselves: `rounded-lg` vs `rounded-xl`, `border-line` vs `border-pop-line`, `p-2.5` vs `p-3`, `chrome-card + shadow-lg` | Floating panels look slightly different everywhere |
| Floating surfaces | 3 recipes: `chrome-card`(+shadow-lg), `glass-popover` (menus), `glass-dialog` | Menus and popovers next to each other don't match |
| Dialogs | 3 hand-built `Dialog.Content` (quick-reach, runtime-errors, workspace-launcher). `DESIGN.md` names a `ui/dialog/` folder that **does not exist** | Each dialog has its own width, height and header |
| Pane headers | ~20 toolbars/headers: `h-9` vs `h-10` / `min-h-10`; `bg-transparent` vs `bg-panel/40` vs `chrome-toolbar`; `border-line` vs `border-card-line`; `px-2/2.5/3` | Panel tops don't line up when split side by side (lattice) |
| Tabs | `ui/tabs` exists, but 17 files roll their own `role="tab"` (project-tabs, terminal-tab-bar, providers-pane-tabs, right-workbench-sidebar, diff-toolbar, …) | 17 tab styles |
| Radius | 149× bare `rounded` (4px) and 38× `rounded-xl` (32 files): neither is in the DESIGN.md scale. Fields are `rounded-lg`, buttons `rounded-md` at the same height | Inputs and buttons side by side have different corners |
| Type | 1409× `text-xs` vs 146× `text-sm`, 4× `text-base`; Condensed for UI + Serif for titles/labels + Sans for prose + Mono | Very dense and small; 3 sans/serif voices read as "themed", not modern |
| Status colours | `statusVariant`/`statusBadgeVariant` copied in 5 files (tracker-view, parallel-workers-pane, flow-run-controls, machine-ci-flows-card, gantt-inspector), plus `priorityPipColor`, `kindColor`, `kindBadgeClass` | The same status can get different colours on different screens |
| Badges | Coloured badges use the neutral `border-line` | Washed-out edges; tinted borders look cleaner |
| Loading | 63 `animate-spin`, mixing `i-mdi-loading` (50) and `i-mdi-refresh` (31); 41 `animate-pulse`; one skeleton (memory-list) | Loading looks different on every screen |
| Empty states | 35 files with inline `"No …"` text, each styled differently | No shared empty state (icon + message + action) |
| Kbd / tooltips | 5 different `<kbd>` class strings; 59 native `title=` next to `FastTip`/`ActionTipButton` | Mixed native and custom tooltips |
| Motion | `duration-75/100/150/200` and `transition-all` (25×) | Feels uneven, and `transition-all` is costly |
| Control heights | `h-5 … h-11` all used as control heights (h-7 175, h-6 96, h-8 90, h-9 44) | No clear size scale |
| Scrollbars | `thin-scrollbar-x` used 2×; 136 other scroll areas use the WebView2 default | Thick native Windows scrollbars inside glass panels |
| CSS weight | `@codedgar/puppertino/desktop/min` is imported, but **no** Puppertino classes are used (only `--p-*` var overrides). Built CSS is 759 KB | Dead CSS plus base-layer styles you don't control |

---

## 1. Decisions needed (before Phase 1)

1. **UI font**: switch UI body from *IBM Plex Sans Condensed* to *IBM Plex Sans* (Condensed kept only for dense tables, ids and the footer), and drop Serif from dialog titles and section labels (keep it only for the wordmark). *Recommended: yes.* This is the biggest single step toward a "modern" look.
2. **Base size**: raise content (lists, cards, detail bodies) from `text-xs` (12px) to `text-sm` (13px), and keep `text-xs` for meta and chrome. *Recommended: yes.*
3. **Radius scale**: control `rounded-md` (6) · field/card `rounded-lg` (8) · floating (popover/menu) `rounded-xl` (12) · dialog `rounded-2xl` (16) · pill `rounded-full`. Ban bare `rounded`. *Recommended: yes* (this also makes fields `rounded-md` to match buttons).
4. **Floating glass**: one recipe (`.surface-floating` = today's `glass-popover`) for menus, popovers, hover cards and the command palette; dialogs get `.surface-dialog`. `chrome-card` stays only for banners. *Recommended: yes.*

---

## 2. Plan

### Phase 1 — Foundations (tokens, CSS, base) · small, high leverage

1. **Remove Puppertino**: drop the `@import '@codedgar/puppertino/...'`, the `--p-*` / `--primary-col-ac` vars and the dependency. Check the built CSS size and look over every main screen in light and dark.
2. **Font roles** (decision 1/2): `--font-sans` → Plex Sans; add `--font-dense` (Condensed); `font-display` only for the wordmark. Trim the `@fontsource` imports to the weights actually used (400/500/600).
3. **Size scale tokens**: control heights `--control-sm: 24px` (h-6), `--control-md: 28px` (h-7, default), `--control-lg: 32px` (h-8); pane header `h-9` (36px). Use them in Button, field-classes and the new primitives.
4. **Motion tokens**: `--duration-fast: 100ms` (hover/press), `--duration-base: 160ms` (open/close), one easing curve; replace `transition-all` with specific properties.
5. **Global focus ring**: `@layer base { :where(button,[role=button],a,[tabindex]):focus-visible { outline: 2px solid var(--theme-accent); outline-offset: 1px; border-radius: inherit } }`. This fixes keyboard focus on all 307 raw buttons at once.
6. **Global thin scrollbars**: apply the `thin-scrollbar-x` styling to `*` (track transparent, 8px, rounded thumb) and delete the per-use class.
7. **Floating surfaces** (decision 4): `.surface-floating` and `.surface-dialog` in `index.css`; `chrome-card` only for banners.
8. **Update DESIGN.md** to match: fonts, radius scale, sizes, motion, surfaces; remove the Puppertino mention and the non-existent `dialog/` reference.

### Phase 2 — Missing primitives in `components/ui/` · the core of "uniform"

One file per export, following the existing folder rules. Each primitive ships with a test and is then migrated into features (Phase 4).

| Primitive | Replaces | Notes |
| --- | --- | --- |
| `Popover` (`popover/`: content, header, body, footer) | 11 hand-styled `Popover.Content` | `.surface-floating`, `rounded-xl`, `p-2.5`, a standard header row (title + close) |
| `Dialog` (`dialog/`: content, header, title, body, footer) | 3 hand-built dialogs (+ glass-sheet where it fits) | sizes `sm/md/lg/xl` = 34/46/58/72rem, `max-h-[88vh]`, scrim-blur |
| `IconButton` | most raw `<button>` with a single icon | `size sm/md`, `variant ghost/toolbar/danger`, a **required** `label` used for the tooltip and `aria-label` |
| `Toolbar` / `PaneHeader` | ~20 hand-written headers | fixed `h-9 px-2.5 gap-1.5 border-b border-line`, slots for leading, title, actions |
| `SegmentedControl` + use `ui/tabs` | 17 home-made tab bars | one active style (accent underline for tabs, raised pill for segmented) |
| `EmptyState` | 35 inline "No …" texts | icon, title, hint, optional action; `compact` variant for lists |
| `Spinner` + `Skeleton` | 63 `animate-spin`, 41 `animate-pulse` | one icon (`i-mdi-loading`), sizes; skeleton rows for lists/cards |
| `Kbd` | 5 kbd variants | `rounded border border-line bg-panel px-1 font-mono text-xs` |
| `Tooltip` (merge FastTip/ActionTip) | 59 native `title=` | one delay and one look; keep `title` only on disabled-span fallbacks |
| `StatusBadge` + `lib/status-tone.ts` | 5 copied `statusVariant` fns, `priorityPipColor`, `kindColor` | one map from issue/flow/run status and priority → tone → Badge variant/dot colour |
| `Badge` refresh | — | tinted borders (`border-success/25` …), `h-5` fixed, add a `dot` option |
| `Switch` | checkbox-as-toggle cases in settings | Kobalte Switch |

### Phase 3 — Shell & layout

1. **Header**: today it has 5 glass pills (brand, nav, caption, screens, quick actions). Merge into 3 zones: brand+nav · drag caption · actions+window controls. Use fewer pill outlines and let spacing separate the groups.
2. **Pane rhythm**: every lattice pane and sidebar uses `PaneHeader` (h-9), so split views line up exactly.
3. **Gutters**: one content padding (`p-3` panes, `p-4` dialogs/settings), one list-row height (`h-8`), one gap scale (1 / 1.5 / 2 / 3).
4. **Footer**: Condensed + `text-xs` is fine here; align pill heights to `h-5`.
5. **Optional**: an in-app theme toggle (system / light / dark), since tokens already allow it with a `[data-theme]` override.

### Phase 4 — Feature sweep (most-used screens first)

Per screen: swap in the Phase 2 primitives, apply the radius and type decisions, delete local copies of status, empty and loading code, and check light and dark.

1. Board (issue-card, kanban-lane/toolbar, issue detail modal)
2. Chats (center header, thread list, composer overlays, pickers)
3. Graph / inspector (most raw buttons: graph-card-actions, inspector-*, gantt-*)
4. Lookup (6 hand-written headers, ops popovers)
5. Overview (config popover, wiki panels, file explorer)
6. Settings (providers tabs, notifications, decision-models: Switch, Tabs)
7. Flows, Tracker, Improve, Memory, Terminal, right sidebar, quick-reach, launcher

### Phase 5 — Guardrails (keep it uniform)

Extend `scripts/class-guard.ts`:

- `no-bare-rounded`: bare `rounded` and `rounded-[` are banned
- `no-raw-popover` / `no-raw-dialog`: `Popover.Content` / `Dialog.Content` only inside `components/ui/`
- `no-raw-spinner`: `animate-spin` only in `Spinner`
- `no-raw-kbd`: `<kbd` only in `Kbd`
- `no-transition-all`
- `raw-button` (warning first, then error): `<button` outside `components/ui/` needs an allowlist comment
- Add a **UI gallery route** (mock mode, dev only) that shows every primitive and its variants in light and dark, for visual review and screenshots.

---

## 3. Suggested Beads breakdown

- epic: GUI UI polish
  - P1 foundations: Puppertino removal · font roles · size/motion tokens · global focus + scrollbars · floating surfaces · DESIGN.md sync
  - P2 one bead per primitive (12)
  - P3 shell header + PaneHeader rhythm
  - P4 one bead per feature area (7)
  - P5 guard rules + gallery route

## Done when

- `bun run guard` passes with the new rules, and the raw-button allowlist is under ~20.
- No `Popover.Content` / `Dialog.Content` / `animate-spin` / `<kbd` outside `components/ui/`.
- Status colours come from `lib/status-tone.ts` only.
- DESIGN.md matches `index.css`.
- Every main screen has been checked in light and dark via the gallery and mock mode.
