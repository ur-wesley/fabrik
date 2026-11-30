# UI Primitives Audit — correct use of `components/ui`

Status: draft · 2026-11-26 · scope: `gui/frontend/src` · extends epic `f-d8cd118f` (`gui-ui-polish.md`)

## Next action

1. Approve **Wave 0** (section 3). It has 6 small tickets that fix misuse of primitives that **already exist**, and none of them waits on the blocked polish tickets.
2. Fold the **scope additions** (section 4) into the existing `ui-polish` tickets.
3. Note: the installed `fabrik` cannot read `.fabrik/issues.db` (schema 3 > max 2). Build `cli/` before you file tickets.

---

## 0. How this relates to `gui-ui-polish.md`

`gui-ui-polish.md` plans **missing** primitives (Popover, Dialog, IconButton, Switch, …) and a feature sweep. This audit looks at the other half: **is each existing primitive correct, and do features use it when it exists?** Where a finding is already a ticket, it is listed as a scope addition, not as a new ticket.

Epic progress as of today: Puppertino removal and radius tokens are **done** (0 bare `rounded*` left). Typography, size/motion, surfaces and focus/scrollbars are **active**. Everything else is **blocked** on those.

Baseline: `bun run guard` is clean (797 files). `bun run lint` **fails** (`src/features/chats/model-picker-data.ts:87`, no-non-null-assertion), so `bun run check` is red.

---

## 1. Scorecard: each primitive

Adoption = number of feature imports (tests excluded).

| Primitive | Adoption | Verdict | Main issue |
| --- | --- | --- | --- |
| `action-tooltip` (FastTip, ActionTipButton, Truncate*) | 151 | ⚠️ works, flawed | 4 copies of the tooltip tree; FastTip's trigger is a span that can't take focus (B1, B2) |
| `button` | 120 | ⚠️ | When disabled and given a title, it gets wrapped in a span, so `w-full` and `flex-1` break (B3) |
| `input` | 66 | ❌ misused | Used as a checkbox in 4 places (A1) |
| `badge` | 64 | ⚠️ bypassed | 6 `*BadgeClass()` helpers paint raw spans instead (A5) |
| `select` | 31 | ⚠️ | Its own popover surface; item classes copied from Combobox (B5) |
| `section-label` | 31 | ✅ | Five hand-written tag branches; could be `<Dynamic>` (B9) |
| `textarea` | 18 | ✅ | `min-h-[76px]` is an arbitrary value (B8) |
| `context-menu` | 11 | ✅ | Correct; every feature goes through the wrapper |
| `checkbox` | 9 | ⚠️ a11y | `aria-checked` set on a native input; `indeterminate` never set on the DOM; disabled state kills the title (B6) |
| `dropdown-menu` | 7 | ❌ bypassed | 3 menus rebuilt on raw Kobalte (A2) |
| `combobox` | 5 | ⚠️ | Its own size map with raw `h-7`/`h-8`; raw clear `<button>`; no empty state (B4) |
| `glass-sheet` | 3 | ⚠️ | Floating content uses `rounded-card`, but DESIGN.md says `rounded-floating` (B7) |
| `command` | 2 | ✅ | — |
| `error-fallback` | 2 | ✅ | — |
| `tabs` | **1** | ❌ bypassed | The workspace launcher uses raw Kobalte Tabs; 10 hand-rolled tablists (A3, C1) |
| `card` | **1** | ❓ | Effectively unused; keep it or delete it (A6) |
| `form-field` | **0** | ❌ dead | Never used; labels are hand-rolled and `GlassSheetField` duplicates it (A4) |

---

## 2. Findings

### A. Existing primitives misused or bypassed (unblocked: fix now)

**A1. `<Input type="checkbox">` instead of `<Checkbox>`.** These four controls get full field styling (h-control, w-full, border) plus an editable-text context-menu trigger, and then undo it with `size-4 px-0 accent-accent`.
- `components/graph/rollup-preview-modal.tsx:162`
- `features/board/detail-ops.tsx:163`
- `features/lookup/lookup-ops-popovers.tsx:332`
- `features/lookup/lookup-status.tsx:192`

Fix: switch to `Checkbox` with `label`. Then make `Input` reject `checkbox`/`radio` types (narrow the `type` union) so this can't happen again.

**A2. Dropdown menus rebuilt on raw Kobalte**, although `ui/dropdown-menu` exists. All three use `chrome-card rounded-card bg-pop text-xs`, which doesn't match `MENU_CONTENT_CLASS` (`surface-floating rounded-floating text-sm`):
- `features/chats/chat-center-header.tsx:180`
- `features/terminal/terminal-shell-menu.tsx:73`
- `features/terminal/terminal-tab-bar.tsx:289`

Fix: switch to `DropdownMenuContent`/`DropdownMenuItem` (with `iconClass` and `shortcut`).

**A3. `ui/tabs` bypassed in the place it fits best.** `components/workspace-launcher/workspace-launcher-dialog.tsx:87` imports `@kobalte/core/tabs` and styles `Tabs.List`/`Tabs.Trigger` by hand. Fix: use `TabsList`/`TabsTrigger`/`TabsContent`.

**A4. `FormField` has zero users.** Forms hand-roll `<label class={FIELD_LABEL_CLASS}>` or use `GlassSheetField` (`glass-sheet-parts.tsx:58`), which does the same job. `FormField` also doesn't wire `aria-describedby` to the helper or error text. Fix: add auto ids plus `aria-describedby`/`aria-invalid` passthrough (a render-prop or context giving `{id, describedBy, invalid}`), make `GlassSheetField` a thin alias, and adopt it in the TanStack forms (create-issue, create-memory, new-root, thought-editor, rollup-preview).

**A5. Badge colours computed outside `Badge`.** Six helpers return raw class strings for `<span>`s:
- `stepBadgeClass` (`agent-stream/stream-step-rows.tsx:36`)
- `statusBadgeClass` (`diff-inspector/diff-file-tree.tsx:25`)
- `kindBadgeClass` (`graph/graph-card-meta.ts:45`)
- `issueStatusClass` (`graph/graph-card-status.tsx:10`)
- `taskStatusClass` (`tasks/task-model.ts:88`)
- `scopeBadgeClass` (`tracker/orchestrator-picker-layout.ts:29`)

There are also about 119 raw `rounded-pill px-*` spans. Fix: each helper returns a `BadgeVariant` (tone) and the call sites render `<Badge>`. This belongs in `f-c79d3eb9` (see section 4).

**A6. `Card` is effectively unused (1 import).** DESIGN.md names it the issue-card primitive, but issue-card doesn't use it. Decide: either adopt it for flat cards (issue-card, graph-card, rollup list rows, settings cards) or delete `card/` and update DESIGN.md. *Recommended: adopt it.* `SettingCard` (`settings-ui.tsx:139`) and the graph cards are the same pattern.

**A7. Re-export shim.** `features/chats/action-tooltip.tsx` re-exports `components/ui/action-tooltip`, so chat files import primitives from a feature path. Delete it and point imports at `components/ui`.

### B. Defects inside primitives

**B1. Tooltip tree copied 4×.** `ActionTipButton` (`action-tip-button.tsx:36-118`) and `FastTip` (`fast-tip.tsx:18-66`) each render the full `Tooltip/Trigger/Portal/Content` twice (enabled and disabled branches). Fix: when doing `f-7d7e77b8`, extract one `TooltipBody` (label plus `Kbd`) and wrap only the disabled case in the title span.

**B2. `FastTip` trigger is a `<span>`.** `Tooltip.Trigger as="span"` (`fast-tip.tsx:30`) wraps an already-focusable control (SelectField trigger, TabsTrigger, Combobox clear). Keyboard focus lands on the inner button, so the tooltip **never opens from the keyboard**. The extra `inline-flex shrink-0` span also forces `triggerClass="w-full"` workarounds (`select.tsx:85`). Fix: the merged Tooltip should accept the trigger element (`as` or a render-prop) so the focusable control *is* the trigger.

**B3. `Button` changes its DOM when disabled.** If `disabled && title`, the button is wrapped in `<span class="inline-flex">` (`button.tsx:67`). Any `w-full`, `flex-1`, or grid-child button changes size when it becomes disabled. `ActionTipButton` does the same. Fix: let the wrapper inherit layout (`display: contents` won't work, because a hover target is needed). Pass `class` layout tokens to the span, or render the span always and put the title on it only when disabled. Add a test for a `w-full` disabled button.

**B4. `ComboboxField` drifts from field tokens.**
- `combobox.tsx:38`: `CONTROL_SIZE_CLASSES` uses raw `h-7`/`h-8` instead of `FIELD_SIZE_CLASSES` (`h-control-md`/`h-control-lg`)
- `combobox.tsx:146`: the clear control is a raw `<button>` (it should become `IconButton` once that exists)
- No empty state when the filter matches nothing

**B5. Select and Combobox popovers aren't floating-surface primitives.**
- Both use `glass-popover … border border-pop-line` (`select.tsx:113`, `combobox.tsx:180`), while menus use `surface-floating`. In `index.css`, `@utility surface-floating` (`:325`) and `.glass-popover` (`:473`) have **identical** declarations.
- The item class string is copied between `select.tsx:74` and `combobox.tsx:119`.

Fix: move to `LISTBOX_CONTENT_CLASS`/`listboxItemClass()` in `menu-classes.ts` on `surface-floating`, and delete `.glass-popover` (part of `f-8b3034ef`).

**B6. `Checkbox` accessibility.**
- `aria-checked` is set on a native `<input type="checkbox">` (`checkbox.tsx:151`). ARIA-in-HTML forbids this. For the mixed state, set `el.indeterminate = true` in an effect instead.
- `pointer-events-none` on the disabled label (`checkbox.tsx:119`) hides its `title`, which goes against the rule written in `button.tsx`.
- Consider moving to `@kobalte/core/checkbox`, which handles both of the above.

**B7. Floating radius doesn't match DESIGN.md.** DESIGN.md says popovers, tooltips and hover cards use `rounded-floating`. The code differs:
- tooltip content uses `rounded-control` (`tooltip-classes.ts:7,10`)
- glass-sheet popover and hint use `rounded-card` (`glass-sheet-parts.tsx:4,7`)
- `TabsList` is a toolbar group but uses `rounded-card` (`tabs-list.tsx:13`)

Pick one rule and apply it in both places (`f-199cadc4`).

**B8. Arbitrary sizes inside primitives:** Button `lg: h-9`, Textarea `min-h-[76px]`, `TabsList h-9`, ErrorFallback `h-*`. Move them to the size tokens from `f-9b0f21d8`.

**B9. Minor:** `SectionLabel` has five hand-written tag branches (use `Dynamic`). `Select`/`Combobox` options don't support `disabled` or groups. `Card` padding `p-1.5` is tighter than every hand-rolled card (`p-2.5`/`p-3`).

### C. Hand-rolled widgets with incorrect ARIA (accessibility bugs, not only style)

**C1. `role="tab"` with no keyboard model.** Ten tablists. None has `aria-controls`, roving `tabindex`, or ←/→ handling, and four have no key handling at all:

| File | Fix |
| --- | --- |
| `settings/providers-pane-tabs.tsx:103` | `ui/tabs` |
| `settings/decision-models-card.tsx:235` | `ui/tabs` |
| `chats/context-sidebar/chat-context-sidebar.tsx:361` | `ui/tabs` |
| `right-sidebar/right-workbench-sidebar.tsx:267` | `ui/tabs` |
| `diff-inspector/diff-toolbar.tsx:102` | SegmentedControl (it's a mode switch) |
| `chats/chat-thread-list-header.tsx:127` | SegmentedControl |
| `chats/model-picker-popover.tsx:290` | SegmentedControl |
| `workspace/project-tabs.tsx:326`, `terminal/terminal-tab-bar.tsx:99`, `lattice/lattice-tabs-view.tsx:262` | closable, draggable strips: keep them custom, but add a shared `createRovingTabs()` helper (arrow keys, Home/End, roving tabindex) |

This is the existing `f-08daff27` (P2). It should be **P1**, because the tablists announce behaviour they don't have.

**C2. Hand-rolled switches.** `role="switch"` buttons with a custom `SwitchKnob` (`settings-ui.tsx:221`) appear at `notifications-pane.tsx:112,156,186,203` and `provider-models-card.tsx:69`. This is the existing `f-2d5c3d37` (P3). Raise it to **P2**: it's about 40 lines with Kobalte `Switch`, and it replaces 5 copies.

**C3. Hand-rolled popovers** (not covered by the Popover ticket, which only restyles Kobalte `Popover.Content`). Each uses `Portal` + `fixed` positioning + a `document` `mousedown` listener + `role="dialog"`:
- `chats/model-picker-popover.tsx:206,273-285`
- `chats/agent-picker-popover.tsx:147,211`
- `tracker/orchestrator-picker-popover.tsx:236-241`

None of them traps focus, returns focus on close, flips on collision, or sets `aria-modal`. Fix: rebuild them on the new `ui/popover` (Kobalte Popover with `anchorRef`). Add this to `f-4fd6d9f3`.

**C4. Hand-rolled listboxes.** `role="listbox"`/`"option"` without `aria-activedescendant` or roving focus:
- `chats/composer-overlays.tsx:37,66`: no key handling and no `aria-selected` at all
- `chats/model-picker-list.tsx:39`
- `chats/agent-picker-popover.tsx:216`
- `memory/memory-observation-table.tsx:138`
- `next/triage-list.tsx:195`
- `chats/chat-thread-list.tsx:327,351`

Fix: pickers (model, agent, composer mentions) move to `ui/command` (cmdk already handles active-descendant). Plain selectable lists (memory, triage, threads) get a new `ui/listbox` built on `@kobalte/core/listbox`, or drop `role="listbox"` and become plain lists of buttons. New ticket: **N5**.

**C5. Direct `@kobalte/core/tooltip` in 19 feature files** (chats ×9, agent-stream ×3, overview, …) and `@kobalte/core/collapsible` in 5 agent-stream files. Tooltips belong to `f-7d7e77b8`. For Collapsible, add a `ui/collapsible` wrapper only if the trigger and chevron styling repeats. *Recommended: yes.* The 5 files share the chevron-rotate pattern.

### D. Hygiene

- `@corvu/drawer` is in `package.json` but nothing imports it. Remove it.
- `gui/frontend/canvas-lint.txt` (172 KB) and `check-output.txt` (732 KB) are untracked dumps. Delete them, or add `*-output.txt` to `.gitignore`.
- `bun run lint` is red (`model-picker-data.ts:87`). Fix it first, so `check` can gate the work below.

---

## 3. Plan

### Wave 0: unblocked, small, do first (new tickets)

| # | Ticket | Findings | Size |
| --- | --- | --- | --- |
| N1 | Fix lint error; remove `@corvu/drawer` and the dump files | D | XS |
| N2 | Replace `Input type=checkbox` with `Checkbox`; narrow `Input.type`; fix Checkbox a11y (`indeterminate`, `aria-checked`, disabled title) | A1, B6 | S |
| N3 | Move 3 raw dropdown menus to `ui/dropdown-menu`; workspace launcher onto `ui/tabs`; delete the chats action-tooltip shim | A2, A3, A7 | S |
| N4 | Primitive internals: Combobox on `FIELD_SIZE_CLASSES`; shared listbox content and item classes for Select and Combobox; Button disabled wrapper keeps layout (with test); `SectionLabel` via `Dynamic` | B3, B4, B5 (classes only), B9 | S |
| N5 | `ui/listbox` (Kobalte) + move pickers to `ui/command`; fix the 7 hand-rolled listboxes | C4 | M |
| N6 | `FormField` a11y wiring (ids, `aria-describedby`); merge `GlassSheetField`; adopt it in the 5 TanStack forms. Decide on `Card` (adopt or delete) | A4, A6 | M |

N1 to N4 can ship in parallel and touch disjoint files. N5 and N6 come after N4.

### Wave 1: scope additions to existing tickets (section 4)

These go into the blocked epic tickets, so they're done when those tickets unblock.

### Wave 2: guardrails (add to `f-dc4fecb8`)

New `class-guard.ts` rules on top of those already planned:
- `no-raw-kobalte`: `@kobalte/core/*` may be imported only under `components/ui/` (allowlist: collapsible, until `ui/collapsible` exists)
- `no-input-checkbox`: `<Input` with `type="checkbox"|"radio"`
- `no-role-tab-outside-ui`: `role="tab"`/`"listbox"`/`"switch"` outside `components/ui/` needs an allowlist comment (the 3 tab strips)
- `no-badge-class-helper`: functions named `*BadgeClass`/`*StatusClass` returning class strings (use a tone map instead)

---

## 4. Scope additions to existing `ui-polish` tickets

| Ticket | Add |
| --- | --- |
| `f-7d7e77b8` Tooltip | B1 (one TooltipBody), B2 (the control itself is the trigger, so keyboard focus opens the tooltip), migrate the 19 direct-Kobalte tooltip files (C5) |
| `f-4fd6d9f3` Popover | C3: rebuild the 3 hand-positioned pickers on `ui/popover` (focus trap and return, flip) |
| `f-08daff27` Tabs/Segmented | C1 table + `createRovingTabs()` for the 3 custom strips. **Raise to P1** (a11y) |
| `f-2d5c3d37` Switch | C2: replace 5 `SwitchKnob` buttons and delete `SwitchKnob`. **Raise to P2** |
| `f-c79d3eb9` Status tone + Badge | A5: the 6 `*BadgeClass` helpers + raw pill spans → tone + `<Badge>` |
| `f-8b3034ef` Surfaces (active) | B5: delete `.glass-popover` (identical to `surface-floating`); Select and Combobox content on the shared surface |
| `f-9b0f21d8` Sizes (active) | B8: Button `lg`, Textarea min-height, TabsList, Combobox heights on tokens |
| `f-199cadc4` DESIGN.md sync | B7: one floating-radius rule; document FormField, Checkbox, Listbox and Collapsible; drop or keep `Card` according to A6 |
| `f-dc4fecb8` class-guard | Wave 2 rules |
| `f-c84515e7` Gallery | Include the Wave 0 primitives (Checkbox states incl. indeterminate, FormField error and helper, Listbox) |

---

## Done when

- No `@kobalte/core/*` import outside `components/ui/` (except allowlisted ones), enforced by guard.
- No `<Input type="checkbox">`, no `role="tab|listbox|switch"` outside `components/ui/` except the 3 allowlisted strips, enforced by guard.
- Every `role="tab"` supports ←/→/Home/End; every popover traps and returns focus (covered by tests).
- `FormField` is used by every form; its error and helper text are linked via `aria-describedby`.
- `bun run check` and `bun run guard` are green.
