# Fabrik desktop UI review

17 December 2026 · SolidJS desktop frontend · Working tree based on `e15a9e97`

**Start with the right workbench.** A failed Git request can look like a clean working tree. A failed file search can look like a successful search with no matches. Those two states can change what a developer decides to do next. Fix them before adjusting visual density.

This is a source review of the local desktop checkout, including its pending edits. No desktop window was running. The findings below distinguish behavior visible in the code from layout risks that need a live check. The suggested widths are test cases, not measurements. Mobile is outside this review.

## What to change first

| Order | Surface | Improvement | Effort |
|---|---|---|---|
| 1 | Checks | Distinguish unavailable data from a verified clean result | Medium |
| 2 | Files | Explain search scope, result limits and failures | Medium |
| 3 | Tasks | Give each empty state one useful next action | Medium |
| 4 | Chat | Combine the two Diff actions and protect the thread title | Small |
| 5 | Tasks and Checks | Adapt to the width of the pane | Medium |
| 6 | Settings | Let Enter move through search results | Medium |
| 7 | Terminal | Separate tab selection from renaming | Small |
| 8 | Workspace | Keep the layout steady while views load | Medium |

Small means a local interaction or presentation change. Medium means coordinating data, rendering and tests across components. The order reflects likely impact on everyday work. No usage telemetry was available for this review.

## 1. Reserve zero for a successful check

**Confirmed in source.** Checks maps failed Git reads to null, failed queue reads to an empty list and failed board resolution to a missing board. The view falls back to zero files and zero additions and deletions. The refresh icon can be busy while those numbers remain visible. A developer deciding whether to switch branches needs to know whether Git actually answered.

| Situation | Suggested display | Action |
|---|---|---|
| First request | Checking working tree… | Keep the space for the result |
| Successful, empty diff | Working tree clean | Refresh |
| Refresh underway | 3 files · Updating… | Keep the previous same-repository result |
| Refresh failed | 3 files · Last checked 14:32 · Update failed | Retry Git |
| No usable result | Git status unavailable | Retry Git |
| Board genuinely absent | Queue needs a board | Choose board, if permitted |

Keep Git, queue and task discovery independent. Display a compact inline warning beside the failing section. Keep working commands available. Use a single status line with text and a status icon so color is supplementary.

**Verify** by failing Git while the queue succeeds, then switching repositories before retry completes. The new repository must never inherit the old repository’s totals. A genuine zero remains visible after a successful response.

Source — [Checks data and rendering](../gui/frontend/src/components/right-sidebar/workbench-checks-panel.tsx) lines 58–107, 210–278 and 293–342.

## 2. Make Files counts match the rows

**Confirmed in source.** All requests up to 500 files using the search query. Changed filters diff paths locally, but its count uses every changed path. With 12 changed files and two matching paths, the button can say “Changed (12)” above two results. Failed reads also become empty collections.

Use **Changed · 2 of 12** while filtering. For All, say **Showing first 500 · Refine search** at the limit unless the backend supplies a definitive total or a continuation token. Give the active mode a programmatic selected state as well as a visual one.

| Result | Suggested copy |
|---|---|
| Successful query without matches | No files match “router” · Clear search |
| Successful empty diff, no query | No changed files · Show all files |
| File listing failed | Couldn’t load files · Retry |
| Git failed but file listing worked | Changed files unavailable · Retry Git |

**Verify** with a large repository, a query matching a subset of changed paths, an empty query and each endpoint failing independently. Change queries rapidly and confirm the count, list and preview refer to the current scope.

Source — [Files panel](../gui/frontend/src/components/right-sidebar/workbench-files-panel.tsx) lines 83–97, 248–266, 304–375 and 404–410.

## 3. Make an empty task list actionable

**Confirmed in source.** The list receives filtered issues. An empty array gets the same “No tasks match” message whether the project is new or a filter excludes everything. Without a repository the view offers a shortcut hint, while the toolbar still presents New task based on edit permission. The existing load-error banner already has a useful Retry button.

Choose the body state in the parent, where repository, loading, error and filter state are available. Use the same decision for board and list.

| State | Primary action |
|---|---|
| No repository | **Choose project** beside the configured shortcut |
| Initial fetch | Show a few row placeholders and suppress empty copy |
| First load failed | Keep the existing **Retry** banner and suppress “No tasks match” |
| Empty project | **Create first task** for editors, explanatory text for viewers |
| Active filters hide all results | **Clear all filters** with the number of hidden tasks |

**Verify** that one click clears the search and all four filter groups without resetting the chosen view. A read-only user should never be invited to create a task they cannot save.

Source — [Tasks view](../gui/frontend/src/features/tasks/tasks-view.tsx) lines 39–118, [empty list](../gui/frontend/src/features/tasks/task-list.tsx) lines 301–305 and [toolbar](../gui/frontend/src/features/tasks/tasks-toolbar.tsx) lines 100–122 and 145–209.

## 4. Give the chat header a clear reading order

**Confirmed duplication, layout impact to verify.** When changes exist, the clickable additions/deletions pill and the compare icon can both be labelled “Open Diff workbench”. They compete with the thread title, live phase, navigation back to the parent or Canvas, worktree, shipping, terminal and thread actions.

Use the count pill as the only Diff trigger when it has numbers. Otherwise keep the icon. Announce the counts in its accessible name. Keep the title, live phase and Stop visible. In narrow panes move secondary workspace actions into the existing menu and preserve direct keyboard commands. Show the rename pencil on keyboard focus as well as hover.

Suggested narrow header while running

> **Fix checkout retry**　·　Running　　 **+18 −6**　　 **Stop**　　 **•••**

**Verify** with a long title, a parent thread, live output and a nonzero diff. Tab through the header. There should be one Diff stop, a readable title and a reachable Stop action. Retain the same Diff destination for both display variants.

Source — [Chat header](../gui/frontend/src/features/chats/chat-center-header.tsx) lines 88–100, 152–263 and 376–391, [pane wiring](../gui/frontend/src/features/chats/chat-center-pane.tsx) lines 466–518 and [Chats view](../gui/frontend/src/features/chats/chats-view.tsx) line 422.

## 5. Design for a narrow pane inside a large window

**Layout risk.** The Tasks toolbar places four non-shrinking filter chips, a fixed-width search field and a count on one line. The Checks command grid switches to two columns at the viewport’s small breakpoint even when the resizable sidebar stays narrow. A large monitor can still contain a very small pane.

- **Tasks** — Keep search visible. When space runs out, consolidate the four groups into **Filters (3)** with an active count and Clear all. Keep the selected filters intact as the pane grows again.
- **Checks** — Use a container query or an auto-fitting grid with a minimum readable command width. Give Git and queue status a shared flat background with section headings and spacing. Reserve a stronger surface for a failed check or an action requiring attention. This reduces the three competing bordered sections.
- **Terminal** — Keep the active tab and interrupt control visible. Move split direction, placement and restart into a labelled overflow menu when the tab strip loses room.

**Verify** at 320, 480 and 760 CSS pixels of available pane width inside the same wide window. Repeat at 125% zoom. Search, active filter count and recovery actions should stay reachable without horizontal page scrolling.

Source — [Task filters](../gui/frontend/src/features/tasks/task-filter-chip.tsx) line 52, [toolbar](../gui/frontend/src/features/tasks/tasks-toolbar.tsx) lines 145–209, [Checks](../gui/frontend/src/components/right-sidebar/workbench-checks-panel.tsx) lines 236–376, [resizable sidebar](../gui/frontend/src/components/right-sidebar/right-workbench-sidebar.tsx) lines 329–334 and [terminal controls](../gui/frontend/src/features/terminal/terminal-tab-bar.tsx) lines 297–430.

## 6. Turn Settings search into keyboard navigation

**Confirmed in source.** Settings already indexes sections, highlights matches and shows counts. Enter scrolls to the first match in the current section or opens the first matching section. Further presses return to the same target. Each query update can also request smooth scrolling.

Add **2 of 7** with previous and next buttons. Enter advances, Shift+Enter reverses and Escape keeps its current clear behavior. Highlight the active result distinctly, keep focus in search while stepping, and offer a direct way to focus the matched field. Respect reduced motion. Wait for a lazy section to mount before locating its target.

**Verify** with a term spanning several sections. Visit every result in both directions, including one in a previously unopened section. A query change should reset the index and never jump to a hidden pane.

Source — [Settings search](../gui/frontend/src/features/settings/settings-view.tsx) lines 272–330, 377–437 and 448–455.

## 7. Let users rename an inactive terminal without switching

**Confirmed event overlap.** A terminal tab selects on click and starts editing on double-click. The click happens first. Renaming an inactive shell this way can replace the output the user was watching.

Keep single-click selection. Promote the existing context-menu Rename command and add F2 for the focused tab when focus is on the tab strip. Leave shell keystrokes alone. If double-click is retained, limit it to the already active tab and document that behavior.

**Verify** by watching output in A while renaming B through its menu. A should keep its selection and scroll position. Escape cancels the draft. Enter commits once.

Source — [Terminal tab events and menu](../gui/frontend/src/features/terminal/terminal-tab-bar.tsx) lines 129–148, 218–226 and 277–283.

## 8. Keep the workspace steady during slow transitions

**Confirmed fallback design, frequency unmeasured.** The screen outlet, Files, Checks and Settings use generic loading text while modules resolve. Each replaces a different layout with a similar message.

Keep the frame and heading in place. Show a short row skeleton in Files, section-shaped placeholders in Checks and a label/control pair in Settings after a short delay. Skip placeholders for fast cached transitions. Announce loading once with an accessible status and keep decorative skeletons out of the accessibility tree. Avoid displaying stale content from another project.

**Verify** with instant, 500 ms and three-second loads. Switch panes during the slow request. The final pane should own focus and content, with no delayed loading announcement from the previous view.

Source — [Screen outlet](../gui/frontend/src/app-screen-outlet.tsx) lines 176–188 and 489–506, [workbench fallbacks](../gui/frontend/src/components/right-sidebar/right-workbench-sidebar.tsx) lines 470–494 and [Settings](../gui/frontend/src/features/settings/settings-view.tsx) line 455.

## Delivery and visual QA

1. **Trust pass** — Implement findings 1–3. Keep the existing async decision presets. Model each independent result as pending, ready, stale or failed. Key cached values by repository and query. Reuse a small presentation component for status, explanation and recovery. Keep fetching in the feature.
2. **Space pass** — Implement findings 4–5 together. Compare the same workspace with both docks open and closed. Capture light and dark screenshots at 1280 × 800 and 1920 × 1080, including one long project name and one live chat.
3. **Keyboard and motion pass** — Implement findings 6–8. Test keyboard-only use, reduced motion, large text and back-to-back navigation. Preserve the existing labelled controls, resizable separators, scoped error boundaries and configured shortcuts.

Keep the [desktop design system](../DESIGN.md) as the visual baseline. IBM Plex, semantic color tokens and glass on floating controls already provide a recognizable identity. Spend the next design effort on what the user sees when data is missing, space is tight or an operation is still running.
