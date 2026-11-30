# Plan: Quota popup restyle (quota-popup-restyle)

Status: IMPLEMENTED (2026-11-27) — footer-usage-pill.tsx + usage-quota-bar.tsx restyled per sections 3–5; 959 frontend tests pass, guard/oxlint clean on touched files.
Scope: visual/structural restyle of the live-quota popover only. No data, store, or API changes.

## 1. What exists today

- Trigger: footer pill `Quota` + status dot in
  `gui/frontend/src/features/workspace/footer-usage-pill.tsx`.
- Popup: Kobalte `Popover` (placement `top-start`) composed from repo primitives
  `PopoverContent` (default size `md` = `w-80`), `PopoverHeader` ("Live quota" +
  refresh icon-button + "Settings" text button), `PopoverBody` with a
  `divide-y divide-line` list of providers.
- Each provider block: name (`text-body-strong`) + `Badge` ("N% left" /
  "not supported" / "no data"), then one `UsageQuotaBar` per window
  (`gui/frontend/src/features/workspace/usage-quota-bar.tsx`).
- Each window row: label (truncated, tooltip) + value (`value_label` or `N%`),
  a thin `h-1.5` bar, and a meta line `X% left · resets in Y`.

## 2. Readability/cleanliness problems

1. **Narrow panel** (`w-80`): provider name + badge + bar compete for width;
   labels truncate early.
2. **Visual noise**: hairline `divide-y` between every provider, three stacked
   lines per window (label / bar / meta), and the badge "N% left" duplicates the
   per-window "X% left" meta text.
3. **Cluttered header**: icon refresh + text "Settings" crammed into the title row.
4. **Weak scannability**: bar is only `h-1.5`; no grouping of windows under a
   provider; numbers not aligned in a column.
5. **Mixed type scale**: `text-body` / `text-body-strong` / `text-meta` /
   `text-fg` / `text-muted` used inconsistently within one row.

## 3. Goals (done criteria)

- One glance = provider status; second glance = per-window detail.
- Each window renders as **one compact line**: label (left, truncate+tooltip),
  bar (flex-1 middle), `N%` + `resets in X` (right, `font-mono tabular-nums`).
- Provider block = header row (name + single badge) + window lines, separated by
  spacing (not hairlines) — or a subtle `bg-panel` section per provider.
- Header keeps title + refresh; "Settings" moves to a `PopoverFooter` row
  (right-aligned, quiet button) so the title row stays clean.
- Panel widened to `size="lg"` (`w-[420px]`) via existing `PopoverContent` prop.
- Bar slightly taller (`h-2`) with `bg-panel` track and `rounded-pill`, keeping
  success/warning/danger color logic in `barClass()` unchanged.
- Typography locked to: `text-title` (popover title, in primitive), `text-body`
  labels, `text-meta text-muted` secondary, tabular-nums for all numbers.

## 4. Proposed structure (after)

```
PopoverContent size="lg"
└─ PopoverHeader  title="Live quota"  actions={refresh icon-button only}
└─ PopoverBody    (no divide-y; flex flex-col gap-3)
   └─ per provider (data-testid="quota-popover-provider-<id>")
      ├─ row: <p text-body-strong text-fg>name</p>  <Badge>N% left</Badge>
      └─ per window (UsageQuotaBar):
         single row: label | bar (flex-1) | value + resets (tabular, right)
└─ PopoverFooter  [Settings →]  (data-testid="footer-quota-open-settings")
```

`UsageQuotaBar` changes: drop the third meta line into the same row as the
value (e.g. `72% · resets in 3h`, `exhausted` in `text-danger` when 0);
keep `value_label` mode (no bar) rendering label + value on one line.
Provider badge keeps min-across-windows percent (existing summary logic) —
now the *only* place percent-left appears besides the per-window bar/value.

## 5. Files to touch

1. `gui/frontend/src/features/workspace/footer-usage-pill.tsx`
   - `PopoverContent size="lg"`; header actions = refresh only.
   - Body: replace `divide-y divide-line` wrapper with `flex flex-col gap-3`
     (keep `data-testid="footer-quota-popover-list"` and provider testids).
   - Add `PopoverFooter` with the Settings button (keep testid
     `footer-quota-open-settings`, still closes popover via `Popover.CloseButton`).
2. `gui/frontend/src/features/workspace/usage-quota-bar.tsx`
   - Collapse to a single-line layout; bar `h-2`; move resets text inline.
3. Tests: `footer-usage-pill.test.tsx` — assert structure/testids still hold;
   add assertions for the new single-line window row if useful. No testid changes.

## 6. Invariants (must not break)

- All existing `data-testid`s: `footer-quota-trigger-text`,
  `footer-quota-popover-list`, `quota-popover-provider-<id>`,
  `footer-quota-open-settings`.
- Kobalte tooltip rules: no native `title=` on enabled triggers; `FastTip` /
  `TruncateTooltip` wrappers stay; icon-only refresh keeps `aria-label`.
- Color semantics: danger ≥90% used / 0 left, warning ≥70% used, else success —
  unchanged (`barClass`, `summaryBadgeVariant`, dot colors).
- Empty + loading states keep their copy; scroll behavior (`overflow-y-auto`,
  `max-h` from popover primitive) unchanged.
- SolidJS hygiene per AGENTS.md: no prop destructuring, `<For>`/`<Show>`,
  `cn()` + `@theme inline` tokens only (`bg-panel`, `border-line`, `text-fg`,
  `text-muted`, …), single return per component.

## 7. Verification

```bash
cd gui/frontend
bun test src/features/workspace/footer-usage-pill.test.tsx
bun run guard   # class/token hygiene on touched TSX
bun run check   # oxlint + oxfmt
bun test        # full suite
```

Manual: open footer Quota pill with several providers/windows; check 320→420px
width, alignment of numbers, empty state, loading spinner, and
warn/over/danger colors.
