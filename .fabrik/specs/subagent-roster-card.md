# Subagent roster card (chat stream)

## Goal

Replace the stack of per-subagent purple cards inside a chat step group with one
compact, collapsible **roster card**. It shows every subagent in the group at a
glance: who is working, who is done, and what each one is doing or reported.

Reference layout:

```
┌────────────────────────────────────────────────────────────────┐
│ (🤖)(🤖)  2 subagents                               3m 10s  ˄  │
│           1 working · 1 done                                   │
├────────────────────────────────────────────────────────────────┤
│ (🤖)● Remove Puppertino  @builder                       55s  › │
│       Puppertino is removed from the GUI frontend. The built…  │
│ (🤖)● Radius tokens  @builder                 Running 2m 57s  › │
│       Running Find whole-string radius tokens and failing tests │
├────────────────────────────────────────────────────────────────┤
│ 🧠 Waiting on a subagent                                       │
└────────────────────────────────────────────────────────────────┘
```

## Where

- `gui/frontend/src/components/agent-stream/stream-step-group.tsx`: the step
  list (the `<For each={props.group.steps}>` fallback around line 390) renders
  every step with `StepRow`. Subagent steps then render one big
  `SubagentStepView` card each.
- `gui/frontend/src/components/agent-stream/stream-step-rows.tsx`:
  `SubagentStepView` (line ~219) and `SubagentChildren`.
- `live-activity-bar.tsx` is **not mounted anywhere**. Leave it alone.

## Design

### 1. Pure helpers: `subagent-roster.ts` (new, same folder)

```ts
export type StepListItem =
  | { readonly kind: 'step'; readonly step: StreamWorkStep }
  | { readonly kind: 'roster'; readonly steps: readonly StreamWorkStep[] };

/** Groups every `stepKind === 'subagent'` step into ONE roster item, placed at
 *  the index of the first subagent step. Other steps keep their order. */
export function partitionSubagentSteps(steps: readonly StreamWorkStep[]): StepListItem[];

export type RosterStatus = 'running' | 'done' | 'error';
export function rosterStatus(step: StreamWorkStep): RosterStatus;
// isRunningStatus / isErrorStatus from ./stream-coalescer/types

export interface RosterCounts { running: number; done: number; error: number; total: number }
export function rosterCounts(steps: readonly StreamWorkStep[]): RosterCounts;

/** "1 working · 1 done" / "2 done" / "1 working · 1 failed". Omit zero parts. */
export function rosterSubtitle(counts: RosterCounts): string;

/** "1 subagent" / "2 subagents" */
export function rosterTitle(total: number): string;

/** Line 2 of a row.
 *  running → "Running " + label of the LAST child step (fallback: inputSummary,
 *            then "Running…")
 *  done    → first non-empty line of outputBody (fallback: preview, body)
 *  error   → first non-empty line of outputBody/body, fallback "Failed" */
export function rosterRowSummary(step: StreamWorkStep): string;

/** Agent handle: step.agent ?? step.tool ?? 'subagent' (trimmed). */
export function rosterAgentName(step: StreamWorkStep): string;

/** Parse step.timestamp (ISO) → ms epoch, or undefined. */
export function stepStartMs(step: StreamWorkStep): number | undefined;
```

Also export `formatElapsed(ms)`: `<60s → "42s"`, else `"3m 10s"` (whole
seconds, no decimals).

### 2. Component: `subagent-roster-card.tsx` (new, same folder)

`SubagentRosterCard(props: { steps; streaming?; actionsDisabled?; onWidgetChatAction? })`

**Header**: a Kobalte `Collapsible.Trigger`. Open by default while any row is
running. Manual toggle wins after the user clicks (same `manual` signal pattern
as `StreamStepGroupView`).
- Avatar stack: up to 3 overlapping circles (`-space-x-2`, `size-7
  rounded-pill border-2 border-card bg-purple-bg`), each holding
  `i-mdi-robot-outline text-purple`. Add a `+N` circle if there are more than 3.
- Title `rosterTitle(n)`: `text-sm font-medium text-fg`.
- Subtitle `rosterSubtitle(counts)`: `text-xs`, `text-accent-text` while any
  row runs, else `text-muted`.
- Right side: elapsed time. While running, tick live (1s interval with
  `onCleanup`) from the earliest `stepStartMs`. When all are done, show the
  longest `step.duration` string. Hide it if nothing is known. Then a
  chevron that rotates on `group-data-[expanded]`.

**Rows** (`Collapsible.Content`, `divide-y divide-line/60`): each row is its
own small `Collapsible`. Clicking it expands the row and shows the existing
details: `SubagentChildren` plus the report markdown. Reuse code from
`stream-step-rows.tsx`. Export what you need from there, and move the
report/children body out of `SubagentStepView` into an exported
`SubagentStepDetails` so both use it. Do not duplicate it.
- Avatar `size-7` robot circle with a `size-2.5` status dot at the bottom right
  (`ring-2 ring-card`): running `bg-accent animate-pulse`, done `bg-success`,
  error `bg-danger`.
- Line 1: `step.label` (`text-sm font-medium text-fg`, truncated with
  `TruncateTooltip`), then muted mono `@{rosterAgentName}`.
- Line 2: `rosterRowSummary(step)`, `text-xs text-muted truncate` (tooltip
  with the full text).
- Right: running → `Running` + live elapsed from `stepStartMs` (fallback
  `step.duration`). Done or error → `step.duration`. Error adds the
  `stepBadgeClass('error')` pill.
- Trailing `i-mdi-chevron-right` that rotates 90° when expanded.

**Footer**: shown only when `props.streaming` is true and some row is running.
`i-mdi-brain animate-pulse text-purple`, then "Waiting on a subagent", or
"Waiting on N subagents" when N > 1. `text-sm text-muted`, with a top border.

Card shell: `rounded-card border border-card-line bg-card/60`.

### 3. Wire-up

In `stream-step-group.tsx`, the steps list maps
`partitionSubagentSteps(props.group.steps)`. A `step` item renders `StepRow`.
A `roster` item renders `SubagentRosterCard`. `StepRow` keeps rendering
`SubagentStepView` for subagent steps wherever else it is used, such as nested
children.

## Constraints

- SolidJS + Tailwind semantic tokens only. Compose classes with `cn()`.
  `bun run guard` must pass (no raw vars or hex, no template literals in
  `class`).
- Tooltips use the existing `TruncateTooltip` / `FastTip` from
  `../ui/action-tooltip`.
- Keep files below ~300 lines.

## Tests (`subagent-roster.test.ts`, bun:test)

- `partitionSubagentSteps`: no subagents → all `step`. Mixed `[tool, sub,
  tool, sub]` → `[step, roster(2), step]`.
- `rosterCounts` and `rosterSubtitle`: `1 working · 1 done`, `2 done`,
  `1 working · 1 failed`. Zero parts are omitted.
- `rosterTitle(1)` = `1 subagent`, `rosterTitle(2)` = `2 subagents`.
- `rosterRowSummary` for running (last child label), done (first output line)
  and error.
- `formatElapsed`: 5000 → `5s`, 190000 → `3m 10s`.

## Verification

```bash
cd gui/frontend
bun test src/components/agent-stream
bunx tsc --noEmit -p .
bun run check
bun run guard
```
