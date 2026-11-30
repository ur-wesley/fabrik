# Themed context menus

## Goal

Replace the WebView standard context menu everywhere with a Fabrik-owned themed in-app Kobalte menu (not OS-native Wails). Global suppression plus reusable meaningful target-specific actions. No new dependency/business logic.

## Non-goals

- No OS-native menu.
- No blank filler menus.
- No menus on every button.
- No new bulk/unconfirmed destructive commands.
- No legacy dead board work.

## Proposed Fabrik issues

### Issue 1 — Add themed context-menu foundation and editable-text menus

Dependencies: none.

Files:
- New `gui/frontend/src/components/ui/context-menu/` with `index.ts`, `context-menu-content.tsx`, `context-menu-item.tsx`, `context-menu-separator.tsx`, `context-menu.test.tsx`.
- New `editable-text-context-menu.tsx` + test.
- Modify `input.tsx` and `textarea.tsx`.
- New `src/lib/clipboard.ts`.
- New `src/lib/native-context-menu.ts` + test.
- Modify `components/fabrik-gui-root.tsx` and `src/index.css`.

Steps:
- Add Wails `:root { --default-contextmenu: hide; }`.
- Install bubble-phase document `contextmenu` `preventDefault`-only listener with cleanup (never capture, never `stopPropagation`).
- Create exports `ContextMenuRoot`/`Trigger`/`Content`/`Item`/`Separator` using `@kobalte/core/context-menu`; follow `select.tsx` `chrome-card` `bg-pop` `text-pop-fg` `border-pop-line` highlighted/disabled styles; default/destructive items, optional MDI icons/shortcuts; preserve polymorphic `as`.
- Add Wails Clipboard + browser fallback.
- Central Input/Textarea Cut/Copy/Paste/Select All, preserve focus/selection, supported text input types only, read-only/disabled constraints, `setRangeText` + bubbling input event, surface clipboard failures, no `execCommand` paste.

Acceptance:
- Native menu suppressed in browser debug and Wails.
- Reusable themed Kobalte primitive.
- Input/Textarea editing actions work.
- Tests pass.

### Issue 2 — Add context menus to primary entity and terminal surfaces

Dependencies: Issue 1.

Files:
- `features/chats/chat-thread-list.tsx`.
- `features/tasks/task-table.tsx`.
- `features/terminal/terminal-tab-bar.tsx`.
- `features/terminal/ghostty-surface.tsx`.
- `features/terminal/terminal-keybindings.ts`.
- `features/tracker/sequential-queue-pane.tsx`.
- `features/tracker/parallel-workers-pane.tsx`.
- Associated tests.

Actions:
- Chat: Open, Pin/Unpin, Rename, conditional Stop, Archive/Restore, confirmed Delete.
- Task: Open, Copy ID, Claim, Enqueue, Open Graph/Build when available.
- Terminal tabs: Open, Rename, active-tab Split/Restart/Interrupt, Close.
- Ghostty: Copy Selection when nonempty, Paste, Find, Clear.
- Tracker: Open, eligible Move Up/Down, Cancel, Retry/Re-run, Remove; batch Expand/Collapse and Retry Failed Steps.
- Capture right-clicked target, dismiss chat hover previews, preserve destructive gates, semantic DOM and drag/drop.

Acceptance:
- All listed surfaces use shared primitive with target-specific existing callbacks and no regressions.
- Tests pass.

### Issue 3 — Extend context menus to secondary high-value surfaces

Dependencies: Issue 1 (not Issue 2).

Files:
- `features/workspace/project-tabs.tsx`.
- `components/drop-scratchpad/drop-card.tsx`.
- `components/diff-inspector/diff-file-tree.tsx`.
- `components/diff-inspector/diff-inspector.tsx`.
- `features/graph/graph-card.tsx`.
- `components/agent-stream/agent-stream-console.tsx`.
- Associated tests.

Actions:
- Project: Open/Copy Path/Reveal/Close.
- Scratchpad: Edit/Copy/Send to Graph/Scope/Delete.
- Changed files: Select/Focus/Copy Path/Copy Patch/Open External.
- Graph: Open Chat/Issue/Build/Gantt/Fold/Remove.
- Chat messages: Copy Selection when present, otherwise Copy Message/Response.
- Reuse existing callbacks only, keep menus small and preserve gates/virtualization/multi-select.

Acceptance:
- All listed surfaces reuse shared primitive without duplicated business logic.
- Tests pass.

## Verification

For each relevant issue:
- `cd gui/frontend && bun test`
- `bun run guard`
- `bun run check`
- `bun run build`
- Wails debug/production smoke coverage recorded in spec.

