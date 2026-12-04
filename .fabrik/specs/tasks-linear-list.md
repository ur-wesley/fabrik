# Tasks view: Linear-style grouped list

Status: approved 2026-12-01

## Intent

Replace the spreadsheet-like `TaskTable` in the Tasks view with a dense, Linear-style
grouped list (status groups, priority bars, right-aligned chips, dashed filter chips),
so the backlog scans fast and common edits (status, priority) happen in place.

## Goals

- Grouped list by the 7 existing lanes (`TASK_LANES` in `features/tasks/task-model.ts`):
  icon + label + count header, collapsible (persisted per viewer in localStorage),
  empty groups hidden, `+` on a group header quick-creates into that lane
  (backlog/ready only — the existing `onQuickCreate` contract).
- Row (~36px): priority bars (P0 = urgent icon), ID, status icon, title (truncate),
  right side: build pill (running/failed job), kind chip + label chips, assignee initials.
  Same highlight style, right-click `TaskContextMenu`, and `⋯` actions as today.
- Filter bar: dashed chips Status / Priority / Label / Type (Product/Agent), each a
  multi-select popover; active chips render solid with a summary and a clear ×.
  Search stays. "N tasks" count right-aligned.
- Header: "Tasks" title, `+ New task`, List/Board toggle, refresh.
- Inline edits: clicking the status icon opens a status menu (`actions.onTransition`);
  clicking the priority bars opens a priority menu (`handleUpdateIssue` with priority).
  Keyboard on highlighted row: `J/K`/arrows move, `Enter` opens, `S` status menu, `P` priority menu.

## Non-goals

- Attachment / comment counts on rows (not in the list payload; deferred).
- Grouping by anything other than status; drag-to-reorder; backend changes.

## Approaches

1. **New `TaskList` component, replace `TaskTable`** (chosen): grouped rows don't fit
   a fixed column grid; reuses controller, actions, detail panel unchanged.
2. Restyle the `@tanstack/solid-table` table with group rows: fights the column layout,
   and right-aligned variable chips don't fit columns. Rejected.
3. Restyle the Board: different interaction model from the reference. Rejected.

## Design calls (builder's)

- Pure, unit-tested model in `features/tasks/task-list-model.ts`: grouping into lanes,
  multi-select filter predicate, priority-bar levels, initials.
- Filters become multi-select sets (status lanes, priorities, labels, tier); the old
  single-select `StatusFilter` segmented strip is removed from the toolbar.
- View mode `'table'` is renamed in the UI to "List"; internal value may stay.
- Existing `tasks-actions.test.tsx` updated for the new list.
