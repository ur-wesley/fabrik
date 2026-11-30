---
wiki_schema: 2
slug: reusable-ui-kit
title: Reusable UI Kit
kind: section
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - gui/frontend/src/components/ui/action-tooltip/action-tip-button.tsx
    - gui/frontend/src/components/ui/action-tooltip/fast-tip.tsx
    - gui/frontend/src/components/ui/action-tooltip/index.ts
    - gui/frontend/src/components/ui/action-tooltip/truncate-tip.tsx
    - gui/frontend/src/components/ui/action-tooltip/truncate-tooltip.tsx
    - gui/frontend/src/components/ui/app-icon.tsx
    - gui/frontend/src/components/ui/badge.tsx
    - gui/frontend/src/components/ui/button.tsx
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Reusable UI Kit

This page covers the shared primitives for buttons, badges, tooltips, and the app icon used across the desktop interface. For window framing, shell hosting, and where these primitives are mounted, see [Desktop GUI Shell](desktop-gui-shell.md). For spacing scales, grid placement, and page-level arrangement of these primitives, see [Lattice Layout System](lattice-layout-system.md).

## Overview

For the user, this kit is the reason every action looks and behaves the same: a toolbar icon shows a short hint on hover, a truncated file name or label reveals its full text only when it is actually cut off, buttons share the same heights and emphasis levels, status pills share the same colors, and the app mark renders identically in headers, dialogs, and about surfaces.

There are no command-line commands, background tools, or configuration keys for this kit — it is purely a set of interface components imported by screens and dialogs. A screen that needs an action uses `Button` with a `variant` and `size`; a screen that needs a count or state pill uses `Badge` with a `variant` and optional `dot`; a screen that needs a hover hint wraps its control in `FastTip`, `TruncateTip`, or `TruncateTooltip`, or uses `ActionTipButton` for an icon button with a tooltip and accessible name; a screen that needs branding renders `AppIcon` and optionally overrides its size through `class`.

The four tooltip helpers cover distinct user moments: `FastTip` for quick icon or label hints with optional shortcut text, `TruncateTip` for text that should always explain itself on hover, `TruncateTooltip` for text that should explain itself only when visually truncated, and `ActionTipButton` for a clickable icon button that already bundles tooltip, shortcut, disabled state, and accessibility attributes. Buttons preserve layout and disabled tooltips through a wrapper technique, badges enforce a single pill shape with seven color meanings, and the icon isolates its gradient definitions per instance so multiple copies on one page never collide.

Sources: [gui/frontend/src/components/ui/button.tsx:L60-L106](gui/frontend/src/components/ui/button.tsx#L60-L106), [gui/frontend/src/components/ui/badge.tsx:L31-L49](gui/frontend/src/components/ui/badge.tsx#L31-L49), [gui/frontend/src/components/ui/action-tooltip/fast-tip.tsx:L10-L30](gui/frontend/src/components/ui/action-tooltip/fast-tip.tsx#L10-L30), [gui/frontend/src/components/ui/app-icon.tsx:L10-L31](gui/frontend/src/components/ui/app-icon.tsx#L10-L31)

## How it works

All primitives follow the same composition pattern: split incoming props into local styling concerns and passthrough attributes, look up a variant map, merge classes with a `cn` utility, and render a native element (`button`, `span`, `svg`) or a shared tooltip wrapper. Variants are exhaustive `Record` lookups so an omitted prop falls back to a default (`default` for buttons and badges, `md` for button size) rather than branching. Tooltips are layered: the three lightweight helpers in `action-tooltip/` all delegate to a common `Tooltip`, differing only in when they render it and whether they control its `open` state.

```mermaid
graph TD
  Button --> variantClasses
  Button --> sizeClasses
  Button --> splitLayoutClasses
  Button --> titleText
  Button --> disabledWithTitle
  Badge --> BadgeVariant
  Badge --> variantStyles
  FastTip --> Tooltip
  TruncateTip --> Tooltip
  TruncateTooltip --> Tooltip
  TruncateTooltip --> isElementTruncated
  TruncateTooltip --> handleOpenChange
  ActionTipButton --> IconButton
  AppIcon --> AppIconProps
  ActionTipButtonProps --> ActionTipButton
```

The lifecycle for an interactive control is: caller passes semantic intent (`variant="danger"`, `label="Delete"`, `title="very-long-name"`), the primitive resolves visual tokens, and the rendered output preserves native behavior (focus rings, `disabled`, `title`, `aria-*`) while fixing two platform gaps. First, a disabled `button` does not fire hover, so `Button` mirrors a `title` onto a wrapper `span` when `disabled === true` and keeps layout utilities on that wrapper. Second, hover text for truncated labels must not appear when the full text already fits, so `TruncateTooltip` measures `scrollWidth` against `clientWidth` (plus a 1px tolerance, including the first child) at open time and only then allows the tooltip to open. The icon has no lifecycle beyond render: it generates unique gradient IDs with `createUniqueId`, paints layered rectangles and paths, and switches between decorative (`aria-hidden`) and meaningful (`role="img"` with `aria-label`) modes based on whether `title` is present.

| Component | Location | Responsibility |
|---|---|---|
| `Button` | `components/ui/button.tsx` | Variant/size action control with disabled-title wrapper |
| `Badge` | `components/ui/badge.tsx` | Pill status label with seven variants and optional dot |
| `FastTip` | `components/ui/action-tooltip/fast-tip.tsx` | Unconditional short hint with optional shortcut |
| `TruncateTip` | `components/ui/action-tooltip/truncate-tip.tsx` | Unconditional full-text hint for text elements |
| `TruncateTooltip` | `components/ui/action-tooltip/truncate-tooltip.tsx` | Conditional hint gated on measured truncation |
| `ActionTipButton` | `components/ui/action-tooltip/action-tip-button.tsx` | Icon button bundling tooltip and accessible name |
| `AppIcon` | `components/ui/app-icon.tsx` | Self-contained branded mark with per-instance gradients |

Sources: [gui/frontend/src/components/ui/button.tsx:L14-L58](gui/frontend/src/components/ui/button.tsx#L14-L58), [gui/frontend/src/components/ui/badge.tsx:L21-L29](gui/frontend/src/components/ui/badge.tsx#L21-L29), [gui/frontend/src/components/ui/action-tooltip/truncate-tooltip.tsx:L4-L16](gui/frontend/src/components/ui/action-tooltip/truncate-tooltip.tsx#L4-L16), [gui/frontend/src/components/ui/action-tooltip/index.ts:L1-L5](gui/frontend/src/components/ui/action-tooltip/index.ts#L1-L5)

## Button variants and layout handling

`Button` exposes six emphases through `ButtonVariant` and four sizes through `ButtonSize`. The `variantClasses` map is the single source of truth for emphasis: `default` is a tinted accent fill (`bg-accent/14`, `text-accent-text`, `border-accent/25` with stronger hover/border), `primary` is the solid call-to-action (`bg-btn-primary`, `text-btn-primary-fg`, `hover:bg-btn-primary-hover`), `secondary` and `outline` are progressively quieter bordered fills, `ghost` is borderless muted text that only fills on hover, and `danger` is transparent with red text and border that fills red on hover. The `sizeClasses` map fixes height and rhythm: `sm` uses the medium control height with `text-xs`, `md` uses the large control height with `text-sm`, `lg` is a taller `h-9` action, and `icon` is a square `size-control-md` centered container. Every button also carries the same base behavior: inline flex centering, medium weight, fast transition, hidden default outline with a visible accent focus ring, invalid-state ring, `disabled:cursor-not-allowed` with reduced opacity, pointer cursor, and a subtle press scale.

Composition is `splitProps(props, ['variant','size','class','children'])` plus `cn(base, variantClasses[variant ?? 'default'], sizeClasses[size ?? 'md'], ...)`, so a caller can add spacing or typography through `class` without redeclaring the variant. The subtle part is `splitLayoutClasses`: layout utilities matching `LAYOUT_TOKEN` (width, min/max width, grow/shrink, flex, self alignment, grid span) are separated from the rest, and width-like tokens matching `WIDTH_TOKEN` (`w-`, `min-w-`, `max-w-`, `grow`, `flex-1`, `flex-auto`) decide whether the inner button needs `w-full`. In the common enabled path the button renders directly and keeps the caller's full `class`. In the disabled-with-title path — `disabled === true` and a non-empty string `title` — the component renders `<span class="inline-flex + wrapperLayout" title={titleText}>` around the button, moving only layout tokens to the span and adding `w-full` to the inner button when the wrapper fills width. This keeps a `w-full` or `flex-1` button from collapsing when disabled, keeps hover alive on the span (a disabled button alone would never show `title`), and deliberately avoids disabling pointer events so the explanation remains discoverable. Variant-prefixed tokens such as `md:w-full` intentionally stay in `rest` and are not moved, so responsive widths continue to apply to the button itself.

Sources: [gui/frontend/src/components/ui/button.tsx:L4-L12](gui/frontend/src/components/ui/button.tsx#L4-L12), [gui/frontend/src/components/ui/button.tsx:L36-L58](gui/frontend/src/components/ui/button.tsx#L36-L58), [gui/frontend/src/components/ui/button.tsx:L60-L106](gui/frontend/src/components/ui/button.tsx#L60-L106)

## Badge variants and dot affordance

`Badge` is a fixed-shape pill: `inline-flex h-5 items-center gap-1 px-2 rounded-pill border text-xs font-medium`. Callers choose meaning through `BadgeVariant`, not through ad hoc colors. The `variantStyles` map pairs background, text, and border tokens per meaning: `default` is foreground text on a faint foreground wash with a line border, `neutral` is the same wash with muted text, `success`/`warning`/`danger` pair `*-bg` backgrounds with matching `text-*` and a translucent `*/25` border, `info` uses the accent scale (`bg-accent/12`, `text-accent-text`, `border-accent/25`), and `purple` uses the purple scale (`bg-purple-bg`, `text-purple`, `border-purple/25`). The default when `variant` is omitted is `default`.

The only structural option is `dot`: when true, a `size-1.5 rounded-pill bg-current` span is rendered before the children, using `bg-current` so the dot always inherits the badge's text color without a second color lookup. The dot is marked `aria-hidden="true"` because it is decorative — screen readers announce the badge text, not the dot. All remaining span attributes (`onClick`, `title`, `data-*`, `aria-*`) pass through via `...others` after `splitProps`, and caller `class` is appended last through `cn` so it can extend but not accidentally drop the pill shape unless explicitly overridden.

Use `default` for neutral counts, `neutral` for de-emphasized metadata, `success`/`warning`/`danger` for state that needs a verdict, `info` for accent-linked or selected state, and `purple` for a distinct category such as experimental or special scope. Add `dot` when the pill appears in a dense list and needs a scanning aid; omit it for plain counts where the dot would add noise.

Sources: [gui/frontend/src/components/ui/badge.tsx:L4-L19](gui/frontend/src/components/ui/badge.tsx#L4-L19), [gui/frontend/src/components/ui/badge.tsx:L21-L29](gui/frontend/src/components/ui/badge.tsx#L21-L29), [gui/frontend/src/components/ui/badge.tsx:L31-L49](gui/frontend/src/components/ui/badge.tsx#L31-L49)

## Tooltip choice: FastTip versus TruncateTip versus gated tooltips

The central decision is when the hint should appear. Use `FastTip` for short action hints on icons, buttons, or labels where the hint is always useful. It takes `label`, optional shortcut text `kbd`, optional `placement`, optional `triggerClass`, and `children`. When `label !== ''` it renders `Tooltip` with `content={label}` and `shortcut={kbd}` and forces the trigger to `inline-flex shrink-0` (plus caller `triggerClass`) so an icon trigger does not stretch or wrap; when `label === ''` it renders children untouched, which lets callers conditionally disable the hint by passing an empty string. The `disabled` prop exists only for call-site compatibility — the hint still shows on a disabled control because the trigger is a wrapper span that keeps receiving hover, unlike a disabled button.

Use `TruncateTip` for text elements where the full string should always be available on hover (for example a sidebar label that may ellipsize). It takes `title`, a required `triggerClass`, optional `placement`, and `children`, and when `title !== ''` it renders `Tooltip` with `content={title}`; otherwise it returns children directly. The header comment is explicit: this wrapper is always on — if the hint should appear only when the text is actually cut off, use `TruncateTooltip` instead.

Use `TruncateTooltip` for the gated case: same `title`/`triggerClass`/`placement`/`children` shape, but with controlled `open` state and measurement. It holds `open` and `triggerEl` signals, captures the trigger element through `triggerRef={setTriggerEl}`, and intercepts `onOpenChange` with `handleOpenChange`: closing always closes, but opening only sets `open(true)` when `isElementTruncated(triggerEl())` returns true. That helper returns false for a missing element, true when `scrollWidth > clientWidth + 1` or `scrollHeight > clientHeight + 1` on the trigger, and otherwise checks the first child with the same overflow test — covering both plain truncated text and a nested ellipsis child. Like the others, an empty `title` bypasses the tooltip entirely.

Use `ActionTipButton` when the control itself is an icon button rather than a wrapped child. It is a thin compatibility layer over `IconButton`: `label` is the tooltip text, `ariaLabel` is the accessible name, and `kbd` becomes the shortcut hint. It maps `label !== ''` to `tooltip={label !== ''}`, `kbd` to `shortcut`, `ariaPressed` to `active`, and forwards `id`, `placement`, `disabled`, `aria-expanded`, `aria-controls`, `aria-haspopup`, `data-testid`, click/pointer/keyboard handlers, `class`, and `style` to `IconButton`, rendering `children` (the icon) inside. An empty `label` turns the tooltip off while keeping the button accessible via `aria-label`. Prefer `ActionTipButton` for toolbar and header actions to keep tooltip text, shortcut, and accessible name in one place; prefer `FastTip` when wrapping an existing control without changing its element type.

Sources: [gui/frontend/src/components/ui/action-tooltip/fast-tip.tsx:L10-L30](gui/frontend/src/components/ui/action-tooltip/fast-tip.tsx#L10-L30), [gui/frontend/src/components/ui/action-tooltip/truncate-tip.tsx:L5-L18](gui/frontend/src/components/ui/action-tooltip/truncate-tip.tsx#L5-L18), [gui/frontend/src/components/ui/action-tooltip/truncate-tooltip.tsx:L19-L52](gui/frontend/src/components/ui/action-tooltip/truncate-tooltip.tsx#L19-L52), [gui/frontend/src/components/ui/action-tooltip/action-tip-button.tsx:L5-L26](gui/frontend/src/components/ui/action-tooltip/action-tip-button.tsx#L5-L26), [gui/frontend/src/components/ui/action-tooltip/action-tip-button.tsx:L32-L58](gui/frontend/src/components/ui/action-tooltip/action-tip-button.tsx#L32-L58)

## App icon theming

`AppIcon` is a self-contained 512-unit vector mark (`viewBox="0 0 512 512"`) that themes itself with fixed gradient stops rather than inheriting surrounding text or surface colors, so it looks identical on light and dark surfaces. The rounded-square base (`x=32 y=32 width=448 height=448 rx=108`) layers three fills: a diagonal navy gradient from `#1E40AF` through `#152C6B` to `#0B1536`, a blue radial glow (`#3B82F6` at 72% opacity fading to transparent) positioned upper-left, and a purple radial glow (`#8B5CF6` at 52% fading out) positioned lower-right. A top sheen path adds white at 24% fading to transparent, a thin rim stroke blends `#93C5FD` into `#60A5FA` and `#A78BFA`, the foreground mark blends white into `#F0F7FF` and `#CFE4FF` with a pale-blue bar (`#E0F2FE` to `#7DD3FC`), and a node circle blends `#A78BFA` into `#60A5FA` with a white stroke and white center. Small accent strokes and a translucent blue card (`#3B82F6` at 26% with a `#93C5FD` outline) complete the depth without adding outer shadows, keeping the mark legible at 20px and below.

Theming control for callers is intentionally narrow: `AppIconProps` exposes only `class` and `title`. Size and tone are adjusted through `class`, merged as `cn('size-5 shrink-0 select-none', local.class)` so the icon defaults to a 20px non-shrinking non-selectable asset but can be enlarged or recolored by utility overrides. Per-instance gradient safety comes from `createUniqueId`: each render builds suffixed IDs (`fabrik-bg-*`, `fabrik-glow-blue-*`, `fabrik-glow-purple-*`, `fabrik-sheen-*`, `fabrik-rim-*`, `fabrik-f-main-*`, `fabrik-f-bar-*`, `fabrik-node-*`) and references them as `url(#...)`, so rendering the icon twice on one page never creates duplicate-ID conflicts. Accessibility follows the `title` prop: when `title` is provided the svg gets `role="img"` and `aria-label={title}`; when omitted it gets `aria-hidden="true"` and no role, treating the mark as decorative next to adjacent text.

Sources: [gui/frontend/src/components/ui/app-icon.tsx:L5-L31](gui/frontend/src/components/ui/app-icon.tsx#L5-L31), [gui/frontend/src/components/ui/app-icon.tsx:L32-L112](gui/frontend/src/components/ui/app-icon.tsx#L32-L112), [gui/frontend/src/components/ui/app-icon.tsx:L115-L167](gui/frontend/src/components/ui/app-icon.tsx#L115-L167)

## Edge cases and accessibility

Empty strings are the universal off switch: `FastTip`, `TruncateTip`, and `TruncateTooltip` all render children unwrapped when `label` or `title` is `''`, and `ActionTipButton` disables its tooltip when `label === ''` while still requiring `ariaLabel` so the button stays named. This lets lists pass `item.name ?? ''` without branching and avoids empty tooltip bubbles. For disabled controls, never add pointer-event suppression or rely on native `title` on the `button` itself — `Button` already mirrors `title` to the wrapper span and `FastTip` already uses a hover-receiving span, which is why both keep `disabled:cursor-not-allowed` (hover alive) instead of killing hover.

Truncation gating has two sharp edges. First, the 1px tolerance in `isElementTruncated` avoids flicker from subpixel rounding, but callers must ensure the trigger actually ellipsizes (constrained width plus overflow hidden) or the tooltip will correctly never open and appear broken. Second, measurement happens at open time from `triggerEl`, so content that changes width after mount (async names, resized panes) needs no extra wiring — the next hover re-measures. For responsive buttons, remember that `md:w-full`-style prefixed tokens are not moved to the disabled wrapper, so test the disabled state at narrow and wide breakpoints when combining responsive widths with `title`. For the icon, always pass `title` when the icon is the only content conveying meaning, and omit it when adjacent text already names the surface, to avoid duplicate announcements.

Sources: [gui/frontend/src/components/ui/button.tsx:L60-L81](gui/frontend/src/components/ui/button.tsx#L60-L81), [gui/frontend/src/components/ui/action-tooltip/truncate-tooltip.tsx:L4-L36](gui/frontend/src/components/ui/action-tooltip/truncate-tooltip.tsx#L4-L36), [gui/frontend/src/components/ui/app-icon.tsx:L22-L31](gui/frontend/src/components/ui/app-icon.tsx#L22-L31)
