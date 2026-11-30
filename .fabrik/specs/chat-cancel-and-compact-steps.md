# Fix Running Task Cancellation & Compact Agent Step Timeline

## Goal

1. **Fix stuck `running` tasks & enable non-destructive Stop**:
   - Deduplicate `tool_start` events sharing the same `taskId` (e.g. OpenCode's `session.tool.input.started` + `session.tool.called`) in `stream-coalescer.ts` so `tool_end` never leaves a phantom `running` row behind.
   - Reconcile any leftover `running` steps to `done` / `cancelled` when a turn is no longer streaming.
   - Add non-destructive `Interrupt` (`InterruptChat` / `CanvasChatInterrupt`) so stopping an active run aborts the in-flight provider turn without permanently marking the session `cancelled` (allowing follow-up messages in the same thread).
2. **Make agent activity easy to follow**:
   - Extract concise 1-line input summaries from JSON tool inputs (`command`, `filePath`/`path`, `pattern`/`query`, `questions`, etc.) in `parseStepBody` / `ToolStepView` so each row shows *what* the tool is doing inline (e.g. `shell  rg -n "wiki" cli/`).
3. **Display steps nicer and smaller**:
   - Replace nested bordered cards (`rounded-xl` group card wrapping `rounded-lg` tool/thinking cards with pill badges on every row) with a compact, flat timeline layout (`text-xs`, ~24px per row, `border-l border-line` indentation, no nested boxes) modeled after Claude Code / Cursor / T3 Code.
   - Auto-collapse completed step groups (`autoOpen = group.running || group.hasError`).

## Proposed Changes

1. **Backend (`cli/internal/canvasacp/`, `cli/canvasapi/acp.go`, `gui/service.go`, Wails bindings)**:
   - Add `Interrupt(handle SessionHandle) error` on `OpenCodeAdapter` (aborts `active[handle.ID]` + calls `srv.interruptSession` synchronously with 3s timeout, without setting `cancelled[handle.ID] = true`) and `CursorAdapter` (aborts `active[handle.ID]` without setting `cancelled[handle.ID] = true`).
   - Expose `InterruptChat(sessionID string) error` in `cli/canvasapi/acp.go` and `CanvasChatInterrupt(sessionID string) error` on `FabrikService` in `gui/service.go` (plus `api.canvasChatInterrupt` in `gui/frontend/src/lib/api.ts`).
2. **Stream Coalescing & Parsing (`stream-coalescer.ts`, `stream-live-status.ts`, `agent-stream-console.tsx`)**:
   - In `coalesceStreamItems(events, options?: { streaming?: boolean })`:
     - On `tool_start`, merge into any existing open step with matching `taskId` instead of pushing a duplicate `MutableStep`.
     - When `options?.streaming === false`, finalize any remaining `running` steps (and children) to `'cancelled'` or `'done'`.
   - In `parseStepBody` (`stream-live-status.ts`): parse JSON tool input objects (`command`, `filePath`/`path`, `pattern`/`query`, `questions`, `title`/`description`) into concise 1-line `inputSummary`.
3. **Compact Timeline UI (`stream-step-group.tsx`)**:
   - Flatten `StreamStepGroupView`, `ToolStepView`, `ThinkingStepView`, `SubagentStepView`, and `ErrorStepView` into compact `text-xs` timeline rows without nested bordered cards or per-row pill badges.
   - Render `inputSummary` inline on `ToolStepView` rows.
   - Set `autoOpen` to `props.group.running || props.group.hasError`.
4. **Stop Action Wiring (`chat-center-pane.tsx`, `chats-view.tsx`)**:
   - Route `handleCancel` / `handleStop` to `api.canvasChatInterrupt(sessionId)` so stopping a running turn keeps the thread usable for follow-ups.

## Verification
- Go: `cd cli && go test ./canvasapi/... ./internal/canvasacp/...`, `cd cli && go vet ./...`, `cd cli && go build ./cmd/fabrik`, `cd gui && go test -run TestCanvas .`
- Frontend: `cd gui/frontend && bun run fmt && bun run check && bun run guard && bun test && bun run build`
