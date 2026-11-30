# Top-Level Notification Center & Unread Tab Indicators (`ct-7cc788e4`)

## Goal

Provide a persistent (SQLite-backed, zero `localStorage`) top-level Notification Center in the Fabrik desktop GUI (`gui/`) and clear unread indicators for completed work, errors, and awaiting user input across inactive tabs (Project tabs, Header screen nav, Canvas chat tabs, Chat thread rows, and Terminal tabs).

## Architecture

1. **SQLite Persistence (`canvas_notifications` in `~/.fabrik/canvas.db`)**:
   - Migration `cli/internal/sqlmigrate/sql/canvas/021_notifications.sql` creates `canvas_notifications` with indexes on `created_at DESC`, non-empty `dedupe_key`, and `(read_at, resolved_at)`.
   - `cli/internal/canvasstore/notifications.go` implements `CreateNotification` (dedupe + auto-prune to 200 rows), `ListNotifications`, `MarkNotificationRead`, `MarkAllNotificationsRead`, `MarkNotificationsReadByScope`, `ResolveNotificationByDedupeKey`, `DismissNotification`, and `ClearNotifications`.
   - `cli/canvasapi/notifications.go` exposes the public façade and `gui/rpc_notifications.go` exposes Wails RPC methods on `DesktopService`.
   - Frontend `notification-center-store.ts` hydrates from SQLite on mount and applies 0ms optimistic updates synced to the RPCs without any `localStorage` usage.

2. **Enriched Event Attribution**:
   - Chat (`rpc_chat.go`), Queue (`rpc_scheduler.go`), and Workflow (`cli/canvasapi/workflows.go`) events carry `repo_path` / `board_id` / `title` metadata so background completions are attributed to the correct inactive Project tab and support direct deep-linking.

3. **Unfocused Terminal Notifications**:
   - Global `terminal-state` listener detects `running_task: true -> false` and `status: running -> exited` transitions.
   - Notifications, sounds, and OS alerts are suppressed when the window is focused, the active project tab matches `repo_path`, the terminal dock/panel is open on that tab, and focus is inside `[data-testid="terminal-dock"]`.

4. **Top-Level Notification Center UI & Unread Tab Indicators**:
   - `HeaderBar` Zone 3 houses the Notification Center bell trigger + unread severity badge inside the existing `surface-toolbar` pill (`Mod+Shift+N` hotkey + Command Palette actions), opening a `PopoverContent` inbox with `All | Unread | Needs input | Done` filters and click-to-jump deep navigation.
   - Unread indicators appear on inactive Project tabs, inactive Header screen nav icons, Canvas chat tabs, Chat thread rows, and inactive Terminal tabs, clearing automatically when the user visits or resolves the source.
