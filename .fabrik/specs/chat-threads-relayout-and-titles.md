# Chat Threads Relayout, Auto-Titling & Cleaner Actions

## Goal

Redesign the chat thread sidebar (`ChatThreadList`), thread header/actions (`ChatCenterPane`), and `ChatsView` framing so chat threads:
1. Receive a **proper title** automatically from the first user prompt (persisted in SQLite via `canvasstore.RenameACPSession` and reflected immediately in the UI), with clean fallbacks instead of `provider · model` or `Focus chat`.
2. Use a **modern, spacious 2-line thread list layout** (similar to Claude, ChatGPT, T3 Code, and Cursor) with flat list rows, relative timestamps, and hover-revealed actions instead of 3-line boxed cards with permanent vertical icon stacks.
3. Have **cleaner header and thread actions** using an overflow menu (`⋯` via `@kobalte/core/dropdown-menu` styled with `chrome-card`), removing redundant toolbars, duplicate rename buttons, and noisy status/provider badge clutter.

## Proposed Changes

### 1. Auto-Titling (Go Backend + Frontend)
- **`cli/canvasapi/acp.go`**:
  - Add `deriveChatTitle(message string) string` to convert the first user prompt into a clean, single-line title (strip leading `@mentions`, collapse whitespace/newlines, trim markdown prefixes `#`/`>`/`-`/`*`, smart-truncate at word boundary to <= 52 runes + `…`).
  - In `StreamChat(sessionID, message, emit)`: if `strings.TrimSpace(sess.Title) == ""`, derive `title := deriveChatTitle(message)` and persist via `canvasstore.RenameACPSession(ctx, sid, title)`.
  - Add unit tests in `cli/canvasapi/acp_title_test.go`.
- **`gui/frontend/src/features/chats/chats-types.ts`**:
  - Add `deriveChatTitle(message: string): string` (matching backend logic for instant optimistic UI update) and `formatRelativeChatTime(raw: string): string` (`now`, `3m`, `2h`, `Yesterday`, `Nov 22`).
  - Update `chatSessionTitle(entry)` fallback from `${provider} · ${model}` to `'Untitled thread'`.
- **`gui/frontend/src/features/chats/chat-center-pane.tsx` & `chats-view.tsx`**:
  - Update `headerTitle()` fallback from `'Focus chat'` to `'Untitled thread'`.
  - In `handleSend()`, when the active session has no title yet, optimistically set the derived title via `onAutoTitle(target, derived)` so the sidebar and header update immediately on send.

### 2. Thread Sidebar Relayout (`chat-thread-list.tsx` & `chats-view.tsx`)
- **`chats-view.tsx`**:
  - Remove the redundant 36px outer `Chats  N / N` top bar above the 3-pane split; surface `loadError` inline in `ChatThreadList`.
- **`chat-thread-list.tsx`**:
  - Compact 2-row sidebar header:
    - Row 1: `Threads` (`SectionLabel`) + count + `Refresh` icon button + compact `+ New` button.
    - Row 2: `Filter threads…` search input + compact `Active / Archived` segmented pill toggle (and inline `Clear all` when viewing archived threads).
  - Omit redundant board group header (`main · fabrik`) when `groups().length <= 1`.
  - Flat 2-line thread rows (no `border-card-line bg-card` box per row, no permanent 3-button vertical column, no `Waiting for Input` / `Done` text, no provider pill badge on every row):
    - Line 1: pulsing accent dot (only when streaming) + truncated title + right slot showing relative timestamp (`2m`, `Nov 22`) that swaps on `group-hover` / `group-focus-within` (or delete confirmation) to compact inline actions (`Rename`, `Archive/Restore`, `Delete` / `Confirm`).
    - Line 2: subtle muted `model` (shortened) or `board · model` when multi-board.

### 3. Cleaner Center Header & Overflow Actions (`chat-center-pane.tsx`)
- Simplify the 44px `chrome-toolbar` header:
  - Left: clickable thread title (hover reveals subtle pencil icon; click enters inline rename) + live phase pill only when streaming.
  - Right: subtle `N turns · ~Xk` telemetry text, single compact `agent · provider` muted label, `Copy` transcript button, and a `⋯` overflow menu (`@kobalte/core/dropdown-menu` with `chrome-card` surface) for `Rename`, `Archive / Restore`, and `Delete` (with two-step confirmation).

## Verification
- Go: `cd cli && go test ./...`, `cd cli && go vet ./...`, `cd cli && go build ./cmd/fabrik`, `cd gui && go test ./...`
- Frontend: `cd gui/frontend && bun run check && bun run guard && bun run build`
- Unit tests for `deriveChatTitle` and `formatRelativeChatTime` via `bun test`.
