# Spec: Context-Specific Right Workbench Sidebar

## Problem
Currently `RightWorkbenchSidebar` mounts globally across every screen (`graph`, `chats`, `next`, `tasks`, `memory`, `lookup`, `settings`, `tracker`, `improve`), and `HeaderBar` displays a permanent top-level `Toggle Right Workbench` (`i-mdi-dock-right`) icon everywhere. On screens that already own right-hand panes (`Graph` has `<CanvasSidePanel>`, `Chats` has 3 panes, `Next` has preview) or non-code screens (`Memory`, `Lookup`, `Settings`, `Tasks`), the global right sidebar and top-level icon add visual clutter.

## Design Summary
1. **Per-Screen Policy (`src/stores/workbench-prefs.ts`):**
   - Add pure `getWorkbenchPolicy(screen: Screen)` returning `{ enabled, allowedTabs, defaultOpen, defaultTab }`:
     - `'tracker'`: `enabled: true`, `allowedTabs: ['diff', 'terminal', 'files', 'checks']`, `defaultOpen: true`, `defaultTab: 'diff'`.
     - `'improve'`: `enabled: true`, `allowedTabs: ['files', 'diff', 'checks', 'terminal']`, `defaultOpen: false`, `defaultTab: 'files'`.
     - `'graph' | 'chats' | 'next' | 'tasks' | 'memory' | 'lookup' | 'settings'`: `enabled: false`.
   - Persist per-screen overrides `{ open, railVisible, activeTab }` under `byScreen` alongside shared `widthPx`, while keeping `screen: Screen` passed cleanly to `RightWorkbenchSidebar` and action helpers (`toggleForScreen(screen)`, `openTabForScreen(screen, tab)`, `minimizeForScreen(screen)`, `hideRailForScreen(screen)`).
2. **Remove Top-Level Header Icon (`src/features/workspace/header-bar.tsx`):**
   - Remove the global `Toggle Right Workbench` (`i-mdi-dock-right`) button and unused `useWorkbenchStore` import from `HeaderBar`.
3. **Screen-Local Toggle Triggers & Eligibility Gate (`App.tsx`, `right-workbench-sidebar.tsx`, `tracker-view.tsx`, `improve-view.tsx`):**
   - Render `<RightWorkbenchSidebar>` inside `App.tsx` `<main>` only with `screen={state.screen}` when `getWorkbenchPolicy(screen).enabled` (returns `null` on ineligible screens — neither expanded panel nor 36px rail renders).
   - Filter rendered tabs inside `RightWorkbenchSidebar` using `policy.allowedTabs`.
   - Host context-local **Workbench / Diff / Files** toggle buttons in `TrackerView`'s header bar and `ImproveView`'s header bar.
   - Gate `Ctrl+Alt+B` (`app-context.tsx`) and `CommandPalette` right-workbench items by `getWorkbenchPolicy(state.screen)`.
   - Clear `liveJobContext` cleanly when leaving `'tracker'` (`onCleanup` in `TrackerView` already clears it).
