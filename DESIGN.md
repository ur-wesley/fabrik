---
version: alpha
name: Fabrik
description: Agent workbench GUI (Wails + SolidJS + Tailwind v4). Calplan-style Cupertino liquid glass, IBM Plex type, OKLCH colour, System / Light / Dark theme.
colors:
  accent: 'oklch(0.606 0.185 257.7)'
  accent-text: 'oklch(0.349 0.127 257.7)'
  on-accent: 'oklch(1 0 0)'
  btn-primary: 'oklch(0.55 0.19 257.7)'
  btn-primary-hover: 'oklch(0.49 0.19 257.7)'
  fg: 'oklch(0.232 0.004 286.1)'
  muted: 'oklch(0.515 0.009 286.1)'
  field-ph: 'oklch(0.661 0.006 286.2)'
  line: 'oklch(0.86 0 0)'
  line-subtle: 'oklch(0.9 0 0)'
  base: 'oklch(0.915 0.008 286.3)'
  surface: 'oklch(0.97 0 0)'
  panel: 'color-mix(in oklch, oklch(0.99 0 0) 72%, transparent)'
  card: 'color-mix(in oklch, oklch(0.99 0 0) 82%, transparent)'
  field: 'color-mix(in oklch, oklch(0.99 0 0) 80%, transparent)'
  pop: 'oklch(0.99 0 0)'
  success: 'oklch(0.627 0.194 149.2)'
  warning: 'oklch(0.769 0.188 70.1)'
  danger: 'oklch(0.627 0.258 29.5)'
  purple: 'oklch(0.625 0.219 292.7)'
  info: 'oklch(0.48 0.12 205)'
  scrim: 'rgb(0 0 0 / 0.5)'
typography:
  body:
    fontFamily: IBM Plex Sans
    fontSize: 13px
    fontWeight: 400
    lineHeight: 1.45
  body-strong:
    fontFamily: IBM Plex Sans
    fontSize: 13px
    fontWeight: 500
    lineHeight: 1.45
  meta:
    fontFamily: IBM Plex Sans
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.35
  label:
    fontFamily: IBM Plex Sans
    fontSize: 12px
    fontWeight: 600
    lineHeight: 1.35
    letterSpacing: 0.05em
  title:
    fontFamily: IBM Plex Sans
    fontSize: 14px
    fontWeight: 600
    lineHeight: 1.3
  heading:
    fontFamily: IBM Plex Sans
    fontSize: 16px
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: -0.01em
  dense:
    fontFamily: IBM Plex Sans Condensed
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.3
  code:
    fontFamily: JetBrains Mono Variable
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.3
rounded:
  control: 6px
  card: 8px
  floating: 12px
  dialog: 16px
  pill: 9999px
spacing:
  control-sm: 24px
  control-md: 28px
  control-lg: 32px
  row: 32px
  pane-header: 36px
components:
  button-primary:
    backgroundColor: '{colors.btn-primary}'
    textColor: '{colors.on-accent}'
    rounded: '{rounded.control}'
  button-secondary:
    backgroundColor: '{colors.panel}'
    textColor: '{colors.fg}'
    rounded: '{rounded.control}'
  surface-toolbar:
    surfaceClass: surface-toolbar
    rounded: '{rounded.control}'
  surface-card:
    surfaceClass: surface-card
    backgroundColor: '{colors.card}'
    textColor: '{colors.fg}'
    rounded: '{rounded.card}'
  surface-floating:
    surfaceClass: surface-floating
    backgroundColor: '{colors.pop}'
    textColor: '{colors.fg}'
    rounded: '{rounded.floating}'
  surface-dialog:
    surfaceClass: surface-dialog
    backgroundColor: '{colors.surface}'
    textColor: '{colors.fg}'
    rounded: '{rounded.dialog}'
  section-label:
    component: SectionLabel
    typography: label
---

## Overview

Fabrik is a desktop agent workbench (Wails) for Fabrik projects: kanban issues, machine memory, graph lookup and settings. Its visual language is the Calplan Cupertino liquid-glass style: IBM Plex typography, OKLCH blues, hairline borders, and glass only on floating chrome. It does not carry Calplan's calendar ambience (no sun/sky wash, now-line or event glow). Puppertino is removed; do not reintroduce it.

**Theme** is a user setting with three values: **System / Light / Dark**.

- Stored in `localStorage` under `fabrik.theme.v1` (`STORAGE_THEME_PREF_KEY`). Default is `system`.
- `lib/theme.ts` owns it. `initTheme()` runs in `src/index.tsx` before the first render. `applyTheme()` sets `data-theme` on `<html>` to `light` or `dark`, and removes the attribute for `system`.
- With no attribute, the OS `prefers-color-scheme` decides. The `:root:not([data-theme='light'])` dark block covers that path; the `:root[data-theme='dark']` block covers an explicit pick. Both carry identical token values, so keep them in sync.
- JS consumers (Sigma graph, Ghostty terminal, Pierre diffs, widget iframes) read `resolvedTheme()` or `isDarkTheme()` from `lib/theme.ts`. Do not call `matchMedia` directly.
- Where the user changes it: Settings → Workspace → Appearance → Theme, and the command palette "Theme: …" actions.

**Appearance & Rendering** is a separate, persisted settings group.

- Owned by `lib/appearance.ts`. Stored in `localStorage` under `fabrik.appearance.v1` and mirrored to `settings.toml` under `[appearance]`.
- It sets attributes on `<html>`: `data-accent` (`cobalt` default, `indigo`, `emerald`, `amber`, `rose`, `graphite`), `data-dither` (`off` default, `bayer`, `grain`, `halftone`), `data-reduce-transparency`, `data-reduce-motion`, `data-ligatures`, and `data-density`.
- `data-accent` overrides `--accent-hue` (and the graphite monochrome token set); `data-dither` draws the fixed viewport dither overlay; `data-reduce-transparency` drops glass to opaque washes; `data-reduce-motion` mirrors `prefers-reduced-motion`; `data-ligatures="off"` swaps to plain IBM Plex; `data-density` (`compact` / `comfortable`) switches the size and text token set.
- Where the user changes it: Settings → Workspace → Appearance.

Runtime tokens live in `gui/frontend/src/index.css` (`--theme-*`, `--cp-*`, `--fabrik-*`). The `@theme inline` block maps them to Tailwind utilities (`bg-base`, `text-fg`, `border-line`, and so on). **When this file and the CSS disagree, the CSS wins.**

## Colors

Neutral ink on a cool wash, with one interactive accent. Status colours have a single owner (see below). Purple is a badge and kind hue, not a second primary.

Use the semantic utilities. Do not write `var(--theme-*)` or hex values in components.

| Role | Utilities | Token source |
| --- | --- | --- |
| App frame (recessed chrome) | `bg-base` | `--theme-bg-app` (light `oklch(0.922 0.007 270)`, dark `oklch(0.188 0.006 275)`) |
| Recessed sidebar / lane | `bg-sunken` | `--theme-bg-sunken` (light `oklch(0.948 0.005 270)`, dark `oklch(0.212 0.006 275)`) |
| Primary workspace sheet | `bg-surface`, `surface-workspace` | `--theme-surface` (light `oklch(0.988 0.002 270)`, dark `oklch(0.244 0.006 275)`) |
| Text | `text-fg`, `text-muted` (secondary) | `--theme-text-primary`, `--theme-text-secondary` |
| Placeholder | `text-field-ph` | `--theme-text-tertiary` |
| Hairlines | `border-line`, `border-line-subtle` | `--theme-border`, `--theme-border-subtle` |
| Glass panel | `bg-panel`, `bg-glass` | `--cp-glass-surface` |
| Toolbar wash | `bg-raised` | `--cp-toolbar-bg` |
| Card | `bg-card`, `border-card-line`, `text-card-fg` | `--cp-card-surface` |
| Field | `bg-field`, `border-field-line`, `text-field-fg` | `--fabrik-field-bg`, `--fabrik-field-line` |
| Popover | `bg-pop`, `border-pop-line`, `text-pop-fg` | `--fabrik-pop-bg` |
| Accent (selection, focus, links) | `bg-accent`, `text-accent`, `border-accent-border`, `text-accent-text`, `bg-accent-bg`, `text-on-accent` | `--theme-accent*`; `accent-text` is the readable ink |
| Filled primary button | `bg-btn-primary`, `hover:bg-btn-primary-hover`, `text-btn-primary-fg` | `--fabrik-btn-primary-*` |
| Status | `text-success`, `bg-success-bg`, `text-warning`, `bg-warning-bg`, `text-danger`, `text-danger-fg`, `bg-danger-bg`, `text-purple`, `bg-purple-bg`, `text-info`, `bg-info` | `--theme-success*`, `--theme-warning*`, `--theme-danger*`, `--theme-purple*`, `--theme-info` |
| Scrim | `bg-scrim` | `--theme-scrim` (0.5 light, 0.65 dark) |

Notes:

- Make tints with opacity modifiers: `bg-fg/6`, `border-fg/14`, `bg-accent/12`. Do not use `color-mix()` in components.
- `info` has no `-bg` token. Tinted info chips use `bg-accent/12 text-accent-text`.

### Status colour has one owner

Status, priority, kind and diff-status colours come only from `lib/status-tone.ts`. Do not add status-to-colour switches elsewhere.

- Tones: `success | warning | danger | info | neutral | purple | accent`.
- Resolvers: `issueStatusTone`, `runStatusTone`, `priorityTone` (P0 danger, P1 warning, P2 accent, P3+ neutral), `kindTone`, `diffStatusTone` (A and ? success, D danger, M and R warning).
- Renderers: `toneTextClass`, `toneDotClass`, `toneTintClass`, `toneBadgeVariant`. In components, render through `Badge`, `StatusBadge` or `StatusDot`, not by hand.

## Typography

Self-hosted `@fontsource` families only (no Google Fonts requests). Each family has one role:

| Role | Family and weights | Token | Use |
| --- | --- | --- | --- |
| UI and body | IBM Plex Sans (400, 500, 600; 400 italic) | `--font-sans`; `--font-prose` (same family, for Markdown) | all UI text |
| Dense data | IBM Plex Sans Condensed (400, 500, 600) | `--font-dense`, `text-dense` | tables, id columns, footer |
| Wordmark | IBM Plex Serif (600) | `--font-display` | the brand wordmark in `header-bar.tsx` only; never `font-display` elsewhere |
| Code and ids | JetBrains Mono Variable | `--font-mono`, `text-code` | ids, repo paths, graph symbols, kbd, code |

Ligatures are on everywhere, inputs included (`:root` sets `liga` and `calt`). Plex itself only has `fi`, so `--font-sans`, `--font-prose` and `--font-dense` start with **Fabrik Ligatures**: Plex punctuation plus Fira Code's ~120 programming ligatures (`->` `=>` `!=` `<=` `::` `//` `...`), patched in with [Ligaturizer](https://github.com/ToxicFrog/Ligaturizer) and limited by `unicode-range` to the 20 punctuation characters they use (~15 KB per weight). Letters and digits stay Plex; the stored text is unchanged. It is generated by `gui/frontend/scripts/build-ligature-fonts.py` (FontForge + fontTools) into `gui/frontend/src/assets/fonts/`. JetBrains Mono brings its own code ligatures. Do not add body-level `letter-spacing`: Chromium drops ligatures on letter-spaced text.

Weights: use `font-semibold` (600) for emphasis. Do not use `font-bold` or 700; those weights are not loaded, so the browser would synthesize bold.

### Text utilities

Use these instead of ad-hoc `text-xs font-semibold uppercase tracking-wider text-muted` combos. They are `@utility` blocks in `index.css`. `cn()` in `lib/utils.ts` lists them in the font-size group so they merge correctly.

| Utility | Size / line-height | Weight | Colour | Use |
| --- | --- | --- | --- | --- |
| `text-body` | 13px / 1.45 | 400 | inherit | default content: lists, cards, detail bodies |
| `text-body-strong` | 13px / 1.45 | 500 | inherit | emphasis inside body text |
| `text-composer` | 15px / 1.55 | 400 | inherit | chat composer input and draft highlight mirror; scales with density (14px compact / 16px comfortable) |
| `text-meta` | 12px / 1.35 | 400 | muted | timestamps, descriptions, secondary info |
| `text-label` | 12px / 1.35 | 600 | muted, uppercase, 0.05em | section and field labels (`SectionLabel`) |
| `text-title` | 14px / 1.3 | 600 | inherit | pane, card and popover titles |
| `text-heading` | 16px / 1.25 | 600 | inherit | dialog titles, page headers |
| `text-code` | 12px / 1.3 | mono | inherit | ids, paths, kbd |
| `text-dense` | 12px / 1.3 | condensed | inherit | tables and footer |

- Colour is separate: add `text-fg` or `text-muted` alongside. `text-meta` and `text-label` already carry `text-muted`.
- Content text is 13px (`text-sm`, set on `body`). Issue titles and body copy never use `text-xs` (12px); `text-xs` is for chrome and meta.
- `text-2xs` (9px) exists for tiny badges only.

## Sizes & motion

Sizes and durations are `@theme` tokens. Use them instead of raw heights or `duration-*` values.

| Utility | Size | Use |
| --- | --- | --- |
| `h-control-sm` / `size-control-sm` | 24px | chips, tags, close buttons |
| `h-control-md` / `size-control-md` | 28px | small buttons and fields, icon buttons, menu item minimum |
| `h-control-lg` | 32px | default buttons and fields, doc tabs |
| `h-row` | 32px | list rows |
| `h-pane-header` / `min-h-pane-header` | 36px | pane and panel headers (`PaneHeader`; the `toolbar` variant uses min-height) |

| Utility | Timing | Use |
| --- | --- | --- |
| `transition-fast` | 100ms, `--ease-standard` | hover, press, focus colour |
| `transition-base` | 160ms, `--ease-standard` | open/close, reveal, drop overlays |

- Both utilities transition `color, background-color, border-color, box-shadow, opacity, transform, translate, scale, rotate`.
- `duration-fast` / `duration-base` and `ease-standard` / `ease-exit` resolve to the same tokens for named transitions (`transition-[width] duration-base ease-standard`).
- Kobalte parts animate through keyframe recipes keyed off `data-expanded` / `data-closed` / `data-selected`, because Kobalte waits for `animationend` (not `transitionend`) before unmounting: `motion-pop` (menus, popovers, listboxes, dialog panel), `motion-fade` (tooltips, dialog scrim), `motion-panel` (tab panel fade-in), `motion-collapse` (collapsible height, pair with `overflow-hidden`). The primitives already apply them.
- Tabs and `SegmentedControl` mark the selection with one sliding Kobalte `Indicator`, not per-item `data-[selected]` backgrounds.
- Under `prefers-reduced-motion` the motion tokens drop to 0ms and the recipes are removed (global guard in `index.css`).
- Never `transition-all`. Name the properties instead: `transition-[width]`, `transition-[width,background-color]`.
- Decorative motion gets `motion-reduce:transition-none` (or `motion-reduce:animate-none`). Global `prefers-reduced-motion` rules already cover the graph and lattice animations.
- `animate-spin` is used only by `Spinner`. Skeletons pulse with `animate-pulse`.

## Shapes

One radius scale, named by role. These are `--radius-*` variables in `@theme`, so Tailwind generates the utilities (and directional forms such as `rounded-t-card`).

| Utility | Radius | Use |
| --- | --- | --- |
| `rounded-control` | 6px | buttons, icon buttons, inputs, selects, toolbar chips, menu items, small tags |
| `rounded-card` | 8px | cards, row backgrounds, code blocks, panels |
| `rounded-floating` | 12px | popovers, menus, hover cards, command palette, tooltips |
| `rounded-dialog` | 16px | dialogs, sheets |
| `rounded-pill` | 9999px | badges, pills, avatars, dots, scrollbar thumbs |

- Set the radius on the element. Surface utilities do not set it.
- Components do not use bare `rounded`, `rounded-sm/md/lg/xl/2xl/3xl/full`, or `rounded-[…]`. Tailwind's default radius utilities still generate, but they are outside this scale. `rounded-none` is fine.
- Fields use `rounded-control`, the same corner as buttons at the same height.

## Elevation & surfaces

Surfaces are `@utility` recipes in `index.css`. Each bundles background, border, glass edge or shadow, and blur. Set the radius yourself.

| Class | Use |
| --- | --- |
| `surface-floating` | menus, popovers, hover cards, tooltips, command palette (pop-tinted glass, 1px border, shadow, 24px blur) |
| `surface-dialog` | dialogs and sheets (28px blur) |
| `surface-toolbar` | toolbars and pills: segmented nav, project tabs, lookup and graph toolbars, footer wash (18px blur) |
| `surface-subheader` | sticky page/overview sub-headers below the window bar (tinted frosted glass, 22px blur) |
| `surface-banner` | banners only: setup, CLI status, error screens (18px blur) |
| `surface-workspace` | lifted primary content pane (solid `--theme-surface` plus subtle top edge highlight; no blur) |
| `surface-card` | tactile cards: card wash, `line-subtle` hairline, and soft specular rim; no blur |
| `chrome-header` | top bar gradient (`--cp-header-surface`) and bottom hairline; kept |
| `chrome-prominent` | primary-button rim (`--cp-prominent-rim`); kept |

Rules:

- Glass (blur) is for floating chrome only: toolbars, dialogs, popovers, banners. Never on scroll-plane rows.
- Issue cards, comment bubbles, memory list rows and kanban lanes are flat: `surface-card` or `bg-card` with `border-card-line`. Do not nest bordered cards inside cards.
- Kanban lanes are tonal (`bg-panel/40` plus a hairline), not glass.
- Where `backdrop-filter` is unsupported (`@supports not`), every glass surface falls back to an opaque wash.

### Removed legacy classes

`.glass-dialog`, `.chrome-toolbar`, `.chrome-card`, and `.glass-sheet` have been removed from `index.css` — the `no-legacy-surface` guard rule rejects them in code. Use the utilities above instead:

| Removed class | Replace with |
| --- | --- |
| `.glass-dialog` | `surface-dialog` |
| `.chrome-toolbar` | `surface-toolbar` |
| `.chrome-card` | `surface-banner` (banners) or `surface-card` (cards) |
| `.glass-sheet` | no utility equivalent (no blur); use the `GlassSheet*` parts for in-pane hints, and `surface-dialog` for sheets |

`.glass-popover` is no longer defined. Use `surface-floating`.

## Focus & scrollbars

- **Focus ring:** a global `:focus-visible` rule in `@layer base` gives buttons, links, `[role=button|tab|menuitem|option]`, `summary` and focusable `[tabindex]` a `2px solid var(--theme-accent)` outline with 1px offset. Fields keep their own ring from `ui/field-classes.ts` (`FIELD_FOCUS_CLASS`). Doc tabs use `focus-visible:ring-2 ring-accent`.
- **Scrollbars:** thin everywhere. `*` sets `scrollbar-width: thin` with a 45% tertiary thumb colour. The WebKit fallback is 8px with a pill thumb. `.no-scrollbar` hides them.

## Components

Primitives live in `gui/frontend/src/components/ui/`. Multi-export modules are folders (`card/`, `dialog/`, `command/`, `tabs/`, and others) with one file per export and an `index.ts` barrel. Import from the barrel.

| Component | File | When to use |
| --- | --- | --- |
| `Button` | `button.tsx` | Variants `default` (accent tint), `primary` (filled CTA), `secondary`, `outline`, `ghost`, `danger`; sizes `sm`, `md`, `lg`, `icon`. One primary per view. |
| `ActionBar` | `action-bar/` | Width-aware horizontal row for actions and toolbars (`ActionBar`, `ActionBarButton`, `ActionBarGroup`, `ActionBarSeparator`, `ActionBarSpacer`). Variants `plain`, `bar`, `footer`, `tray`, `floating`, `attached`; `joined` puts declarative items into one divider-separated capsule; densities `sm` (24px) and `md` (28px); auto-collapses secondary labels below `compactBelow` and moves overflowing `items` to a `···` menu when `layout="overflow"`. |
| `IconButton` | `icon-button.tsx` | Icon-only action. `label` is required (becomes `aria-label` and the tooltip text). Variants `ghost`, `toolbar`, `danger`; sizes `sm`, `md`. `active` for toggles. `shortcut` or `hotkey` shows in the tooltip. |
| `RowButton` | `row-button.tsx` | Whole-row click target in lists (`h-row`). |
| `Tooltip` | `tooltip/` | The one tooltip implementation (Kobalte). Props: `content`, `shortcut` or `hotkey`, `placement`, `delay`, `triggerAs` (`span` or `button`). Open delay 400ms. |
| `FastTip` | `action-tooltip/fast-tip.tsx` | Tooltip wrapper for controls, including disabled ones (the trigger is a wrapper span). |
| `ActionTipButton` | `action-tooltip/action-tip-button.tsx` | Older call-site API: a thin wrapper over `IconButton` (`label`, `ariaLabel`, `kbd`). Use `IconButton` in new code. |
| `TruncateTip` | `action-tooltip/truncate-tip.tsx` | Always-on hint for a text element. |
| `TruncateTooltip` | `action-tooltip/truncate-tooltip.tsx` | Hover hint shown only when the text is actually truncated. |
| `Kbd` | `kbd/kbd.tsx` | Every shortcut hint. Pass `combo` (raw, e.g. `Mod+Shift+P`) or `hotkey` (catalog id, reflects user rebinds). `variant="cap"` for standalone key caps, `"inline"` inside menus and tooltips. |
| `PaneHeader` | `pane-header.tsx` | Top row of a pane, panel or docked sheet. Slots: `leading`, `title`, `subtitle`, `actions`, children. Variants `default` (36px) and `toolbar` (wraps). |
| `Popover` | `popover/` | Anchored floating panel: `PopoverRoot`, `PopoverTrigger`, `PopoverAnchor`, `PopoverContent` (size `sm` w-72, `md` w-80, `lg` 420px), with `PopoverHeader`, `PopoverBody`, `PopoverFooter`. |
| `Dialog` | `dialog/` | Modal (Kobalte). `DialogContent` sizes `sm`, `md`, `lg`, `xl`, plus `DialogHeader`, `DialogTitle` (`text-heading`), `DialogDescription`, `DialogBody`, `DialogFooter`. |
| `DockedPanel` | `components/layout/docked-panel.tsx` | Non-modal slide-over (`edge`) or wide inset overlay (`peek`). Not a `ui/` primitive. Use when the user must keep working beside it. |
| `Tabs` | `tabs/` | Content switcher: `TabsList`, `TabsTrigger`, `TabsContent`. Variant `underline` (default) or `pill`. |
| `DOC_TAB_CLASS` / `docTabClass()` | `tabs/doc-tab-classes.ts` | Document-style tab strips (project tabs, terminal tabs, lattice tabs) that open, close and drag. Not for content switching. |
| `SegmentedControl` | `segmented-control.tsx` | Small mutually exclusive option group in a toolbar. Sizes `sm`, `md`. |
| `EmptyState` | `empty-state.tsx` | No-data placeholder. Variants `default` (centred) and `compact` (inline). |
| `Spinner` | `spinner.tsx` | Inline loading indicator. Sizes `xs`, `sm`, `md`. Default accessible name "Loading". |
| `Skeleton` / `SkeletonList` | `skeleton.tsx` | Loading placeholders while content fetches. Variants `line`, `block`, `row`. |
| `ErrorFallback` | `error-fallback.tsx` | Error UI. Variants `panel`, `compact`. |
| `Badge` | `badge.tsx` | Tinted chip. Variants `default`, `neutral`, `success`, `warning`, `danger`, `info`, `purple`; `dot` adds a leading dot. |
| `StatusBadge` | `status-badge.tsx` | Status, priority, kind or diff chip resolved through `lib/status-tone.ts`. Kinds `issue`, `run`, `priority`, `kind`, `diff`. |
| `StatusDot` | `status-dot.tsx` | Coloured dot for a tone. Pass `label` for an accessible name; omit it for decorative dots. |
| `Switch` | `switch.tsx` | Single on/off boolean setting. Sizes `sm`, `md`. Use `Checkbox` for multi-select lists. |
| `Checkbox` | `checkbox.tsx` | Multi-select and checklists. Sizes `sm`, `md`, `lg`; shape `rounded` or `circle`. |
| `Input` | `input.tsx` | Single-line text field. Uses the shared field classes. |
| `Textarea` | `textarea.tsx` | Multi-line text field. |
| `SelectField` | `select.tsx` | Single choice from a short list. Variants `default`, `pill`. |
| `ComboboxField` | `combobox.tsx` | Searchable single choice. Variants `default`, `ghost`. |
| `FormField` | `form-field.tsx` | Label, control, and hint or error wrapper for settings and dialog forms. |
| `Listbox` | `listbox/` | Keyboard-navigable list of selectable items, with groups. |
| `DropdownMenu` | `dropdown-menu/` | Menu anchored to a trigger: actions, radio and checkbox items, submenus. Items take variant `default` or `destructive`. |
| `ContextMenu` | `context-menu/` | Right-click menu with the same item, separator and submenu parts. |
| `EditableTextMenuItems` | `editable-text-context-menu.tsx` | Standard cut, copy, paste and select-all items for editable-text menus. |
| `Command` | `command/` | Command palette and project picker (`cmdk-solid`): `CommandDialog`, `CommandInput`, `CommandList`, `CommandGroup`, `CommandItem`, `CommandEmpty`. |
| `SectionLabel` | `section-label.tsx` | Uppercase section title (`text-label`). Renders as `h2` to `h5` or `p` via `as`. |
| `Card` | `card/` | Flat card (`surface-card`): `CardHeader`, `CardTitle`, `CardDescription`, `CardContent`, `CardFooter`. |
| `GlassSurface` | `glass-surface.tsx` | Single base component (`floating` or `dialog`) for all frosted-glass popups, tooltips, menus, popovers, dialogs, drawers, and floating overlays (`glassSurfaceClass` for string-only portals). |
| `GlassSheet*` | `glass-sheet/` | Floating glass hint and form parts: `GlassSheetHeader`, `GlassSheetPurpose`, `GlassSheetCommand`, `GlassSheetFields`, `GlassSheetField`, `GlassSheetFooter`, `GlassSheetBody`, `GlassHint`. |
| `AppIcon` | `app-icon.tsx` | App icon image. |

Helpers in `ui/` that are not components: `field-classes.ts` (`FIELD_*`, `FIELD_SIZE_CLASSES`, `FIELD_LABEL_CLASS`), `menu-classes.ts` (`menuItemClass`, `MENU_CONTENT_CLASS`, `LISTBOX_*`), `tabs/tabs-variant.ts`.

Libraries behind the primitives: Kobalte (`@kobalte/core`: Dialog, Popover, Tooltip, Select, Switch, Checkbox, menus), `cmdk-solid` (Command), `solid-sonner` (toasts, mounted at app root). Icons: `@iconify/tailwind4` with `i-mdi-*`. Decorative icons get `aria-hidden="true"`.

## Keyboard shortcuts

- Every shortcut hint goes through `Kbd` (`combo` or `hotkey`), or through a `shortcut` / `hotkey` prop on `Tooltip` or `IconButton`. Never hard-code a label such as `Ctrl+K`.
- The hotkey catalog is `lib/hotkey-catalog.ts`, the single list of actions. Labels come from `lib/hotkey-format.ts` (`formatHotkeyLabel`, `parseHotkey`) and `lib/hotkey-display.ts` (`displayHotkey`, `hotkeyCapGroups`, `formatHotkeyText`). `Mod` is Ctrl on Windows and Linux, Cmd on macOS.
- Labels reflect the user's rebinding, because `Kbd` resolves the effective binding through `useHotkeyPrefs`.

## Do's and Don'ts

### Enforced by `bun run guard`

`bun run guard` (or `bun scripts/class-guard.ts src`) runs `scripts/class-guard.ts` over `src`. `bun run check` runs it after oxlint and oxfmt. Severities:

- **error** fails the run (exit 1).
- **warn** prints and exits 0. `--strict` treats warnings as errors.

Rules with an `allowPaths` scope (listed below) are skipped under those path prefixes, relative to `gui/frontend`. Test files (`*.test.ts(x)`) are skipped by the markup rules.

| Rule id | Severity | Bans | Use instead | Allowed in |
| --- | --- | --- | --- | --- |
| `no-raw-var` | error | runtime-var class syntax: `(--p-…`, `(--theme-…`, `(--cp-…`, `(--primary-col-…` (and bracket forms) | a semantic `@theme` token (`bg-base`, `text-fg`, …) | |
| `no-var-fn` | error | `var(--p-…)`, `var(--theme-…)`, `var(--cp-…)`, `var(--primary-col-…)` in classes or styles | a semantic utility | |
| `no-arbitrary-hex` | error | `-[#rgb]` / `-[#rrggbb]` colour utilities | a token or palette utility | |
| `no-tiny-text` | error | `text-[Npx]` arbitrary sizes | `text-xs`, `text-sm`, `text-base`, or a text utility above | |
| `no-color-mix` | error | `color-mix(` in components | opacity modifiers (`bg-accent/12`) | |
| `no-class-template` | error | template literals in a `class` prop | `cn()` | |
| `no-direct-clsx` | error | `clsx(` or `twMerge(` calls | `cn()` from `lib/utils.ts` | `lib/utils.ts` |
| `no-direct-clsx-import` | error | importing `clsx` or `tailwind-merge` | `cn()` | `lib/utils.ts` |
| `no-join-classes` | error | `.filter(Boolean).join(` class lists | `cn()` | |
| `no-raw-radius` | error | `rounded-{xs…3xl,full}`, `rounded-{t,r,b,l}-*`, bare `rounded`, `rounded-[…]` | `rounded-control`, `rounded-card`, `rounded-floating`, `rounded-dialog`, `rounded-pill`, `rounded-none` | |
| `no-raw-text-size` | warn | `text-{xs,sm,base,lg,xl}` | the text utilities (`text-body`, `text-meta`, `text-label`, `text-title`, `text-heading`, `text-code`, `text-dense`) | `components/ui/` |
| `no-raw-popover` | error | `Popover.Content` | `PopoverContent` (`components/ui/popover/`) | `components/ui/` |
| `no-raw-dialog` | error | `Dialog.Content` | `DialogContent` (`components/ui/dialog/`) | `components/ui/` |
| `no-raw-kobalte` | warn | `from '@kobalte/core…'` | the wrapping primitive (`Tooltip`, `Dialog`, `Popover`, `Switch`, `Checkbox`, menus) | `components/ui/` |
| `no-raw-spinner` | error | `animate-spin` | `<Spinner>` | `components/ui/spinner.tsx` |
| `no-raw-kbd` | error | `<kbd`, and hard-coded `Ctrl+` / `Cmd+` strings | `<Kbd combo\|hotkey>` | `components/ui/kbd/`, `lib/hotkey*` |
| `no-transition-all` | error | `transition-all` | `transition-fast`, `transition-base`, or named properties (`transition-[width]`) | |
| `no-legacy-surface` | error | `glass-popover`, `glass-dialog`, `chrome-card`, `chrome-toolbar` | `surface-floating`, `surface-dialog`, `surface-toolbar`, `surface-banner`, `surface-card` | `index.css`, `components/ui/glass-sheet` |
| `no-raw-glass-surface` | error | `surface-floating`, `surface-dialog` | `<GlassSurface>` / `glassSurfaceClass` (`components/ui/glass-surface.tsx`) | `index.css`, `components/ui/glass-surface.tsx`, `features/gallery/gallery-surfaces.tsx` |
| `no-puppertino` | error | `--p-[a-z]…` custom properties, `puppertino` | the semantic `@theme` tokens | |
| `no-input-checkbox` | error | `<input type="checkbox">` | `Checkbox` (multi-select) or `Switch` (on/off) | `components/ui/` |
| `no-role-widgets` | warn | `role="tab"`, `tablist`, `listbox`, `switch` | `Tabs`, `Listbox`, `Switch` | `components/ui/` |
| `raw-button` | error | `<button` | `Button`, `IconButton`, `RowButton`, or a justified allow comment | `components/ui/` |

Only `lib/utils.ts` may call `clsx` and `tailwind-merge`. The guard strips comments before matching.

**Inline allow.** Any rule can be silenced for one spot with `guard-allow <rule-id>: <reason>` in a comment on the same line or the line above. The reason is required. JSX form: `{/* guard-allow raw-button: inline text link in a timeline row */}`. The remaining raw buttons and the terminal `Ctrl+C` interrupt hint each carry one. Keep reasons specific, and do not use an allow to avoid a primitive that exists.

Rule tests live in `gui/frontend/scripts/class-guard.test.ts` (run `bun test scripts`). Each rule has positive and negative fixtures. A new rule needs both.

### Conventions (not checked by the guard)

- DO read this file before changing `gui/frontend` layout, colour, type or `components/ui`.
- DO compose classes with `cn()` from `lib/utils.ts`. It knows the custom `text-*` and `rounded-*` utilities, so `text-meta text-fg` and `rounded-card` merge correctly.
- DO use the text utilities, radius roles, size tokens and motion utilities above. Do not use bare `rounded-*` or `transition-all`.
- DO render status colour through `Badge`, `StatusBadge` or `StatusDot`, with `lib/status-tone.ts` as the source.
- DO give every icon-only button an `IconButton` with a `label`.
- DO put glass on toolbars, dialogs, popovers and banners only.
- DO run `bun run guard` after changing class lists.
- DO split UI into one component per file once a module grows past a single export.
- DON'T use `shadow-xs` on fields; hairline borders carry inputs.
- DON'T use `font-bold` (700), `font-display` in components, or Google Fonts.
- DON'T put `surface-banner` or `chrome-card` on kanban issue cards, or nest bordered cards inside cards.
- DON'T hard-code shortcut text; use `Kbd`.
- DON'T hard-code CalPlan calendar tokens (now-line, twilight, journal paper) in Fabrik views.
