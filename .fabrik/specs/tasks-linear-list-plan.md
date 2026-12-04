# Tasks Linear-Style List Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the Tasks view's `TaskTable` with a Linear-style grouped list, dashed multi-select filter chips, and in-place status/priority edits.

**Architecture:** Pure helpers in `task-list-model.ts` (grouping, filtering, priority bars, persisted collapse state) feed a new `TaskList` component and a rewritten `TasksToolbar`. `useTasksController` swaps its single-select status/tier filters for one `TaskFilters` object. Board view, detail panel, and mutations are unchanged.

**Tech Stack:** SolidJS, Kobalte (via `src/components/ui/*` wrappers only), UnoCSS-style classes with semantic tokens, `bun:test` + happy-dom preload.

**Spec:** `.fabrik/specs/tasks-linear-list.md`

## Global Constraints

- All paths below are relative to `gui/frontend/`. Run every command from `gui/frontend/`.
- **Do NOT `git commit` or `git push`.** The working tree has many unrelated uncommitted changes; leave all git state alone.
- Only import Kobalte through `src/components/ui/*` wrappers (`DropdownMenu*`, `ContextMenu*`, `Button`, `IconButton`, `Input`, `FastTip`, `TruncateTooltip`, `SegmentedControl`, `PaneHeader`). No raw `<button>`, no native checkboxes, no ARIA widget `role=` attributes in feature code, no template literals in `class` (use `cn()` from `src/lib/utils`), no hex colors. Use semantic tokens (`bg-base`, `bg-panel`, `bg-raised`, `text-fg`, `text-muted`, `border-line`, `border-line-subtle`, `bg-accent`, `text-dense`, `text-code`, `text-label`, `rounded-pill`, `rounded-card`).
- Quality gate per task (all must pass):
  - `bun test src/features/tasks`
  - `bun run typecheck`
  - `bunx oxfmt src/features/tasks` (formats in place), then `bunx oxlint --deny-warnings src/features/tasks`
  - `bun scripts/class-guard.ts src/features/tasks`
- Baseline before work: `bun test src/features/tasks` → 12 pass, 0 fail.
- `Issue`, `IssuePriority`, `IssueTier`, `UpdateIssueInput` come from `src/types/issue.ts`. `TASK_LANES`, `TaskLane`, `TaskLaneConfig`, `taskLaneOf`, `compareIssues`, `priorityLabel` come from `src/features/tasks/task-model.ts`. `tierOfKind` comes from `src/components/issues/issue-form-model.ts`.

## Review Focus

1. **localStorage unavailable/corrupt** (private mode, JSON garbage): collapse state must fall back to "nothing collapsed" without throwing — test in Task 1.
2. **Filters that match nothing** (e.g. label filter after that label disappears): list shows the empty message, chip stays clearable — test in Task 1 (`matchesTaskFilters`) and Task 3 (empty state).
3. **Issues with no labels / no assignee / P4**: row renders without chips/avatar and with zero filled bars — tests in Task 1 (`assigneeInitials('')`, `priorityBarLevel(4)`) and Task 3.
4. **S/P keys while typing in the search input** must not open menus — test in Task 4.
5. **Keyboard nav skips collapsed groups**: J/K only moves through visible rows — test in Task 4.

---

### Task 1: Pure list model

**Files:**
- Create: `src/features/tasks/task-list-model.ts`
- Test: `src/features/tasks/task-list-model.test.ts`

**Interfaces:**
- Produces (exact exports):
  ```ts
  export interface TaskFilters {
    readonly lanes: ReadonlySet<TaskLane>;
    readonly priorities: ReadonlySet<IssuePriority>;
    readonly labels: ReadonlySet<string>;
    readonly tiers: ReadonlySet<IssueTier>;
  }
  export const EMPTY_TASK_FILTERS: TaskFilters;          // all four sets empty
  export function hasActiveFilters(f: TaskFilters): boolean;
  export function toggleInSet<T>(set: ReadonlySet<T>, value: T): ReadonlySet<T>; // returns a NEW set
  export function matchesTaskFilters(issue: Issue, lane: TaskLane, f: TaskFilters): boolean;
  export interface TaskGroup { readonly lane: TaskLaneConfig; readonly issues: readonly Issue[] }
  export function groupIssuesByLane(issues: readonly Issue[], laneOf: (issue: Issue) => TaskLane): readonly TaskGroup[];
  export function collectLabels(issues: readonly Issue[]): readonly string[];
  export function priorityBarLevel(p: IssuePriority): 0 | 1 | 2 | 3;
  export function assigneeInitials(name: string | undefined): string;
  export function chipSummary(selected: readonly string[]): string;
  export const PRIORITY_OPTIONS: readonly { readonly value: IssuePriority; readonly label: string }[];
  export const COLLAPSED_LANES_KEY = 'fabrik.tasks.collapsedLanes';
  export function loadCollapsedLanes(): ReadonlySet<TaskLane>;
  export function saveCollapsedLanes(lanes: ReadonlySet<TaskLane>): void;
  ```

Semantics:
- `matchesTaskFilters`: an empty set means "no constraint" for that dimension. Lanes: `lanes.has(lane)`. Priorities: `priorities.has(issue.priority)`. Labels: issue has **any** selected label. Tiers: `tiers.has(tierOfKind(issue.kind))`. All non-empty dimensions must match (AND).
- `groupIssuesByLane`: groups in `TASK_LANES` order, issues within a group sorted by `compareIssues`, groups with zero issues omitted.
- `collectLabels`: unique, sorted with `localeCompare`.
- `priorityBarLevel`: P0→3 (rendered as urgent icon, but level 3), P1→3, P2→2, P3→1, P4→0.
- `assigneeInitials`: trim; empty → `''`; split on whitespace, `-`, `_`, `.`, `@` (take part before `@` first); 2+ parts → first letters of first two parts; 1 part → first two chars. Uppercase.
- `chipSummary`: 0 → `''`; 1–2 → joined with `', '`; 3+ → `` `${n} selected` ``.
- `PRIORITY_OPTIONS`: `[{0,'Urgent'},{1,'High'},{2,'Medium'},{3,'Low'},{4,'No priority'}]`.
- `loadCollapsedLanes` / `saveCollapsedLanes`: JSON array of lane keys in localStorage under `COLLAPSED_LANES_KEY`; every access wrapped in try/catch; unknown keys and non-array JSON are ignored → empty set.

- [ ] **Step 1: Write failing tests** in `task-list-model.test.ts` (`import { describe, expect, test, beforeEach } from 'bun:test'`):
  - `matchesTaskFilters`: with `EMPTY_TASK_FILTERS` → true; `lanes={'ready'}` with lane `'backlog'` → false; `labels={'ui'}` and issue labels `['ui','x']` → true, issue with no labels → false; `tiers={'human'}` with kind `'bug'` → true, kind `'task'` → false; `priorities={0}` with priority 2 → false.
  - `groupIssuesByLane`: issues in lanes done/backlog/backlog (priorities 2 and 1) → groups `['backlog','done']` in that order, backlog issues sorted P1 then P2, no `ready` group.
  - `toggleInSet`: adds then removes, original set unchanged.
  - `collectLabels([{labels:['b','a']},{labels:['a']},{}])` → `['a','b']`.
  - `priorityBarLevel`: 0→3, 1→3, 2→2, 3→1, 4→0.
  - `assigneeInitials`: `'Wes Urb'`→`'WU'`, `'ur-wesley'`→`'UW'`, `'claude'`→`'CL'`, `'a.b@x.com'`→`'AB'`, `''`→`''`, `undefined`→`''`.
  - `chipSummary`: `[]`→`''`, `['Backlog']`→`'Backlog'`, `['A','B']`→`'A, B'`, `['A','B','C']`→`'3 selected'`.
  - `hasActiveFilters(EMPTY_TASK_FILTERS)` → false; with one label → true.
  - Collapse persistence (`beforeEach(() => localStorage.clear())`): save `{'done','backlog'}` then load → set equal to `{'done','backlog'}`; `localStorage.setItem(COLLAPSED_LANES_KEY, '{garbage')` → load returns empty set; `'["done","nope"]'` → `{'done'}`.
- [ ] **Step 2:** `bun test src/features/tasks/task-list-model.test.ts` → FAIL (module not found).
- [ ] **Step 3:** Implement `task-list-model.ts` per the interfaces/semantics above.
- [ ] **Step 4:** `bun test src/features/tasks/task-list-model.test.ts` → all pass; then full quality gate.

---

### Task 2: Controller filters + new toolbar (header + filter chips)

**Files:**
- Modify: `src/features/tasks/use-tasks-controller.ts` (signals ~L38-40, `clearTasksForRepoSwitch`, `filtered` memo ~L196, returned object)
- Modify: `src/features/tasks/tasks-mutations.ts` (delete `matchesStatus` and the `StatusFilter` import)
- Rewrite: `src/features/tasks/tasks-toolbar.tsx`
- Create: `src/features/tasks/task-filter-chip.tsx`
- Modify: `src/features/tasks/tasks-view.tsx` (toolbar props only)
- Test: `src/features/tasks/task-filter-chip.test.tsx`

**Interfaces:**
- Consumes (Task 1): `TaskFilters`, `EMPTY_TASK_FILTERS`, `toggleInSet`, `matchesTaskFilters`, `collectLabels`, `chipSummary`, `PRIORITY_OPTIONS`, `hasActiveFilters`.
- Produces:
  - Controller returns (replacing `statusFilter`/`setStatusFilter`/`tierFilter`/`setTierFilter`): `filters: () => TaskFilters`, `setFilters: (next: TaskFilters) => void`, `laneOf: (issue: Issue) => TaskLane`, `allLabels: () => readonly string[]`, `handleSetPriority: (id: string, priority: IssuePriority) => void`.
    - `laneOf(issue) = taskLaneOf(issue.status, issue.assignee, queuedIds().has(issue.id), readyIds().has(issue.id))`.
    - `filtered` = issues where `matchesTaskFilters(issue, laneOf(issue), filters())` and `matchesQuery(issue, state.searchQuery)`.
    - `allLabels = createMemo(() => collectLabels(issues()))`.
    - `handleSetPriority = (id, priority) => void issueOps.handleUpdateIssue(id, { priority }).catch(() => {})`.
    - `clearTasksForRepoSwitch` resets filters to `EMPTY_TASK_FILTERS`.
  - `TaskFilterChip` component:
    ```ts
    export interface TaskFilterChipOption { readonly value: string; readonly label: string; readonly iconClass?: string }
    export interface TaskFilterChipProps {
      readonly label: string;            // 'Status' | 'Priority' | 'Label' | 'Type'
      readonly iconClass: string;
      readonly options: readonly TaskFilterChipOption[];
      readonly selected: ReadonlySet<string>;
      readonly onToggle: (value: string) => void;
      readonly onClear: () => void;
    }
    ```
    Renders a `DropdownMenuRoot` whose trigger is a `Button variant="ghost" size="sm"` with `data-filter-chip={label}`. Inactive: dashed border (`border border-dashed border-line text-muted`). Active (`selected.size > 0`): solid border + `bg-raised text-fg`, text `` `${label}: ${chipSummary(selectedLabels)}` ``, plus an `IconButton` × (`label={'Clear '.concat(label)}`) next to it calling `onClear`. Content: one `DropdownMenuCheckboxItem` per option (`checked={selected.has(value)}`, `onChange={() => onToggle(value)}`). Options empty → a disabled `DropdownMenuItem` "No options".
  - `TasksToolbarProps` (replaces old):
    ```ts
    readonly count: number; readonly filters: TaskFilters; readonly allLabels: readonly string[];
    readonly searchQuery: string; readonly view: TasksViewMode; readonly hasBoard: boolean; readonly loading: boolean;
    readonly onFiltersChange: (next: TaskFilters) => void; readonly onSearchChange: (q: string) => void;
    readonly onRefresh: () => void; readonly onViewChange: (v: TasksViewMode) => void; readonly onOpenCreate: () => void;
    ```
    Layout — two rows inside a `div` with `border-b border-line-subtle bg-base/80`:
    - Row 1 (`PaneHeader`): checklist icon + `Tasks` (`text-label`), then `ml-auto`: Refresh `IconButton`, existing "no board" badge, `Button variant="secondary" size="sm"` with plus icon and text **`New task`**, then the List/Board `SegmentedControl` (labels `List` and `Board`; values stay `'table'`/`'board'`).
    - Row 2 (`flex items-center gap-1.5 px-2 py-1.5`): four `TaskFilterChip`s — Status (options from `TASK_LANES`: value=key, label, iconClass=icon), Priority (`PRIORITY_OPTIONS`, value=`String(p)`), Label (`allLabels`), Type (`human`→`Product`, `agent`→`Agent`). Toggling maps back via `toggleInSet` into a new `TaskFilters` (priority: `Number(value) as IssuePriority`). Then the search `Input` (keep the current one incl. `data-search-input` and clear button). Right: `` `${count} tasks` `` in `text-dense text-muted ml-auto`.
  - `StatusFilter` type and the old `STATUS_FILTERS` strip are deleted.

- [ ] **Step 1: Write failing test** `task-filter-chip.test.tsx` (pattern: `render` from `solid-js/web` into a host div, like `tasks-actions.test.tsx`):
  - `'inactive chip shows only the label'`: selected empty → trigger `[data-filter-chip="Status"]` textContent is `'Status'`, no element with `aria-label="Clear Status"`.
  - `'active chip shows summary and clears'`: options Backlog/Ready/Done, selected `{'backlog','ready'}` → trigger text contains `'Status: Backlog, Ready'`; clicking `[aria-label="Clear Status"]` calls `onClear` once.
  - `'toggling an option calls onToggle'`: click trigger (dispatch `pointerdown` + `click`, then poll for `[role="menuitemcheckbox"]` like `waitForMenuItems`), click the `Ready` item → `onToggle` called with `'ready'`.
- [ ] **Step 2:** `bun test src/features/tasks/task-filter-chip.test.tsx` → FAIL (module not found).
- [ ] **Step 3:** Implement `task-filter-chip.tsx`, rewrite `tasks-toolbar.tsx`, update the controller and `tasks-mutations.ts`, update the `<TasksToolbar …/>` props in `tasks-view.tsx` (`filters={ctrl.filters()}`, `allLabels={ctrl.allLabels()}`, `onFiltersChange={ctrl.setFilters}`). Keep `TaskTable` rendering as-is for now.
- [ ] **Step 4:** Full quality gate passes (13+ files' tests, typecheck clean).

---

### Task 3: `TaskList` grouped rows, wired into the view

**Files:**
- Create: `src/features/tasks/task-list.tsx`, `src/features/tasks/task-list-row.tsx`
- Modify: `src/features/tasks/tasks-view.tsx` (replace `<TaskTable …/>` with `<TaskList …/>`)
- Delete: `src/features/tasks/task-table.tsx` (move the `TaskTableActions` re-export users to `./task-menu-model`; `use-tasks-controller.ts` imports `TaskTableActions` from `./task-table` — change to `./task-menu-model`)
- Modify: `src/features/tasks/tasks-actions.test.tsx` (port the `TaskTable` test to `TaskList`)
- Test: `src/features/tasks/task-list.test.tsx`

**Interfaces:**
- Consumes: Task 1 (`groupIssuesByLane`, `priorityBarLevel`, `assigneeInitials`, `loadCollapsedLanes`, `saveCollapsedLanes`), Task 2 controller (`laneOf`, `handleSetPriority`), existing `TaskContextMenu`, `TaskActionsButton` (`task-action-menu.tsx`), `TaskTableActions` (`task-menu-model.ts`).
- Produces:
  ```ts
  export interface TaskListProps {
    readonly issues: readonly Issue[];               // already filtered
    readonly laneOf: (issue: Issue) => TaskLane;
    readonly hasBoard: boolean;
    readonly latestJobByIssueId?: ReadonlyMap<string, CanvasQueueJob>;
    readonly thoughtsByIssueId?: ReadonlyMap<string, readonly CanvasThought[]>;
    readonly selectedId: string | null;
    readonly onSelect: (id: string) => void;
    readonly onHighlight: (id: string) => void;
    readonly onOpenJob?: (jobId: string) => void;
    readonly onOpenThought?: (thoughtId: string) => void;
    readonly onQuickCreate?: (lane: 'backlog' | 'ready', title: string) => Promise<void>;
    readonly onSetPriority: (id: string, priority: IssuePriority) => void;
    readonly actions: TaskTableActions;
  }
  export function TaskList(props: TaskListProps): JSX.Element;
  ```
  `TaskListRow` props: `issue`, `lane: TaskLaneConfig`, `selected: boolean`, `latestJob?`, `linkedThought?`, plus the handler props above (it owns its `ContextMenuRoot` / `TaskContextMenu`, like the old table row).

Rendering details:
- Scroll container: `min-h-0 flex-1 overflow-auto outline-none`, `tabIndex={0}`, `aria-label="Task list — J/K move, Enter opens, S status, P priority"`.
- Group header (`data-lane={key}`, sticky `top-0 z-1 bg-panel`, `h-8 px-3 flex items-center gap-2 border-b border-line-subtle`): a ghost `Button` toggling collapse containing chevron (`i-mdi-chevron-down` / `i-mdi-chevron-right`), lane `icon` colored with lane `dot`'s text equivalent (use `text-muted` if unsure), lane `label` in `text-dense font-semibold text-fg`, count in `text-dense text-muted`. Right side: for `backlog`/`ready` only and when `onQuickCreate` is set, an `IconButton icon="i-mdi-plus" label={'Add to '.concat(label)}` that reveals an inline `Input` row at the top of the group; Enter submits trimmed non-empty title via `onQuickCreate(lane, title)` then hides; Escape hides.
- Collapse state: `createSignal(loadCollapsedLanes())`; toggling calls `saveCollapsedLanes`. Collapsed group renders header only.
- Row (`id={'task-row-'.concat(issue.id)}`, `data-task-row`, `h-9 px-3 flex items-center gap-2.5 border-b border-line-subtle cursor-pointer`): selected → `bg-accent/10` + `border-l-2 border-l-accent`, else `border-l-2 border-l-transparent hover:bg-fg/4`. Left→right:
  1. Priority bars (`data-priority-bars`, w-4): P0 → `i-mdi-alert-box size-3.5 text-danger`; else three 3px-wide bars of heights 4/7/10px, the first `priorityBarLevel` filled `bg-fg/70`, rest `bg-fg/15`. Tooltip via `FastTip` `` `Priority ${priorityLabel(p)}` ``.
  2. ID: `text-code text-muted w-20 shrink-0 truncate`.
  3. Status icon: lane `icon`, `size-3.5`, tooltip lane label.
  4. Title: `TruncateTooltip`, `min-w-0 flex-1 truncate text-dense text-fg`.
  5. Right cluster (`flex shrink-0 items-center gap-1.5`): build pill (copy the `latestJob` button from the old `ActionCell` in `task-table.tsx`, shown only when job status is `running`, `failed`, or `error`), kind chip + each label chip (`h-5 px-1.5 rounded-pill border border-line text-dense text-muted capitalize` with a leading `size-1.5 rounded-pill bg-purple` dot for kind / `bg-accent` dot for labels), assignee avatar (`size-5 rounded-pill bg-raised text-dense flex items-center justify-center`, initials, `FastTip` full name; omitted when initials are `''`), then `TaskActionsButton` (`buttonClass="size-6"`).
- Row click → `onSelect`; contextmenu → `onHighlight` (same as old table row).
- Empty (`issues.length === 0`): `<p class="px-2 py-10 text-center text-dense text-muted">No tasks match — adjust filters or create one.</p>`.
- In `tasks-view.tsx`: `<TaskList issues={ctrl.filtered()} laneOf={ctrl.laneOf} onSetPriority={ctrl.handleSetPriority} onQuickCreate={ctrl.handleQuickCreate} …same remaining props as old TaskTable/>`.

- [ ] **Step 1: Write failing tests** `task-list.test.tsx`:
  - `'renders one header per non-empty lane with counts'`: issues A(open, ready via laneOf→'ready'), B(backlog), C(done) with `laneOf` stub → `[data-lane]` order `['backlog','ready','done']`, header text of backlog contains `'1'`.
  - `'collapsing a group hides its rows and persists'`: click the backlog header toggle → `#task-row-B` absent; `localStorage.getItem('fabrik.tasks.collapsedLanes')` contains `"backlog"`. (`localStorage.clear()` in `beforeEach`.)
  - `'row shows initials and labels, omits avatar when unassigned'`: issue with `assignee:'Wes Urb'`, `labels:['ui']` → row text contains `'WU'` and `'ui'`; issue without assignee has no avatar element (`[data-avatar]` absent — add `data-avatar` to the avatar span).
  - `'P0 renders urgent icon, P4 renders zero filled bars'`: query inside `[data-priority-bars]`: P0 contains `.i-mdi-alert-box`; P4 has 0 elements with class `bg-fg/70`.
  - `'empty list shows message'`: `issues=[]` → text contains `'No tasks match'`.
  - `'clicking a row selects it'`: click `#task-row-B` → `onSelect` called with `'B'`.
- [ ] **Step 2:** `bun test src/features/tasks/task-list.test.tsx` → FAIL.
- [ ] **Step 3:** Implement `task-list.tsx` + `task-list-row.tsx`, wire into `tasks-view.tsx`, delete `task-table.tsx`, fix imports. Port the `TaskTable` test in `tasks-actions.test.tsx` (`'TaskTable opens context menu on right-click…'`) to render `TaskList` and dispatch `contextmenu` on `#task-row-f-100` (keep its assertions: menu items appear, `onSelect` not called, `onHighlight` called).
- [ ] **Step 4:** Full quality gate passes; `grep -r "task-table" src` returns nothing.

---

### Task 4: In-place status/priority menus + keyboard

**Files:**
- Modify: `src/features/tasks/task-list.tsx`, `src/features/tasks/task-list-row.tsx`
- Test: `src/features/tasks/task-list-keyboard.test.tsx`

**Interfaces:**
- Consumes: Task 3 `TaskListProps` (`actions.onTransition`, `onSetPriority`), `STATUS_MOVE_OPTIONS`-equivalent list — export it from `task-menu-model.ts` as `export const STATUS_MOVE_OPTIONS` (currently module-private) plus add `{ status: 'done', label: 'Done', iconClass: 'i-mdi-check-all' }` **only in the row menu list** (build as `[...STATUS_MOVE_OPTIONS, DONE_OPTION]` in `task-list-row.tsx`; selecting `done` calls `actions.onClose(id)` instead of `onTransition`). `isCurrentIssueStatus` from `task-menu-model.ts` marks the current item.
- Produces: in `TaskList`, `const [openMenu, setOpenMenu] = createSignal<{ readonly id: string; readonly kind: 'status' | 'priority' } | null>(null)`; `TaskListRow` gets `statusMenuOpen: boolean`, `priorityMenuOpen: boolean`, `onMenuOpenChange: (kind: 'status' | 'priority', open: boolean) => void`.

Behavior:
- The status icon and the priority bars each become the trigger of a controlled `DropdownMenuRoot` (`open` / `onOpenChange` props). Trigger is a ghost `IconButton`-sized `Button` with `aria-label="Change status"` / `"Change priority"`; its `onClick` / `onPointerDown` call `event.stopPropagation()` so the row isn't selected.
- Status menu: `DropdownMenuItem` per option (iconClass, label, a trailing `i-mdi-check` when current). Select → `actions.onTransition(id, status)` (or `actions.onClose(id)` for done).
- Priority menu: `DropdownMenuItem` per `PRIORITY_OPTIONS` (label; current gets trailing check). Select → `onSetPriority(id, value)`.
- Keyboard on the list container (ignore when `ctrlKey/metaKey/altKey`, or `isEditable(event.target)` from `src/lib/shortcuts`, or target is a `BUTTON`):
  - `j`/`J`/`ArrowDown`, `k`/`K`/`ArrowUp`: move highlight through **visible** rows only (issues in non-collapsed groups, in rendered order), wrapping; call `onHighlight` and `scrollIntoView({ block: 'nearest' })`. Port `moveHighlight` from the old table.
  - `Enter`: `onSelect(selectedId)`.
  - `s`/`S`: `setOpenMenu({ id: selectedId, kind: 'status' })`; `p`/`P`: same with `'priority'`. `preventDefault()` in all handled cases; no-op when `selectedId` is null or not visible.

- [ ] **Step 1: Write failing tests** `task-list-keyboard.test.tsx`:
  - `'J moves highlight to next visible row, skipping collapsed groups'`: issues B1, B2 (backlog), D1 (done); collapse `backlog` by pre-seeding `localStorage` with `'["backlog"]'`; `selectedId="D1"`, press `j` on the container → `onHighlight` called with `'D1'` (only visible row; wraps to itself). Second case without collapse, `selectedId="B1"` → `'B2'`.
  - `'S opens the status menu and selecting calls onTransition'`: `selectedId="B1"`, keydown `s` → poll for `[role="menuitem"]`, click the one whose text includes `'In Review'` → `actions.onTransition` called with `('B1','in_review')`.
  - `'P opens priority menu and selecting calls onSetPriority'`: keydown `p`, click `'Urgent'` → `onSetPriority('B1', 0)`.
  - `'S typed in an input does not open a menu'`: pass `onQuickCreate`, click `[aria-label="Add to Backlog"]` to reveal the quick-create `Input`, dispatch a bubbling keydown `s` on that input element → no `[role="menuitem"]` after 100ms.
  - `'clicking the status icon does not select the row'`: click `[aria-label="Change status"]` in `#task-row-B1` → `onSelect` not called, menu items appear.
  - Clean up menu portals after each test (copy `cleanupMenuPortals` from `tasks-actions.test.tsx`).
- [ ] **Step 2:** `bun test src/features/tasks/task-list-keyboard.test.tsx` → FAIL.
- [ ] **Step 3:** Implement per Behavior.
- [ ] **Step 4:** Full quality gate passes (all `src/features/tasks` tests, typecheck, oxfmt, oxlint, class-guard).
