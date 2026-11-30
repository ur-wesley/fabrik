# Chat Media, File Attachments & Large-Paste-as-File

## Goal

Enable attaching images and files in `ChatComposer`, and automatically convert large pasted text into file attachments (matching OpenChamber's UX), with full persistence in chat history and delivery to both OpenCode and Cursor backends.

## Proposed Changes

### 1. Storage & Backend Attachment Staging
- **`cli/internal/sqlmigrate/sql/canvas/011_chat_attachments.sql`**:
  - Add `attachments_json TEXT` column to `canvas_chat_messages`.
- **`cli/internal/canvasstore/chat.go`**:
  - Add `AttachmentsJSON string` (`json:"attachments_json,omitempty"`) to `ChatMessage` and `AppendChatMessageWithAttachments` (keeping `AppendChatMessage` backwards-compatible).
- **`cli/internal/canvasacp/provider.go` & `opencode_server.go` / `opencode.go` / `cursor.go`**:
  - Add `Attachment` struct (`Name`, `MimeType`, `Size`, `Kind`, `Path`, `DataBase64`) and optional `AttachmentProvider` interface (`SendWithAttachments(ctx, handle, userMsg, attachments)`).
  - In `OpenCodeAdapter`: stage attachments to `<runtimeDir>/attachments/<id>-<safeName>`; send `parts` (`type: "text"` + `type: "file"` with `data:<mime>;base64,...` for images and staged path context for files) to `/api/session/{id}/prompt`.
  - In `CursorAdapter`: stage attachments to `<workDir>/.fabrik/attachments/<id>-<safeName>` and append `@<path>` references to the prompt.
- **`cli/canvasapi/acp.go` & `gui/service.go`**:
  - Add `StreamChatWithAttachments(sessionID, message, attachmentsJSON, emit)` and `CanvasChatSendStreamWithAttachments(sessionID, message, attachmentsJSON)`.
  - Regenerate Wails TypeScript bindings (`wails3 generate bindings -d frontend/bindings`).

### 2. Frontend Composer, Paste Interception & Rendering
- **`gui/frontend/src/features/chats/chat-attachments.ts`** (pure helpers + tests):
  - `LARGE_PASTE_CHARS = 4000`, `LARGE_PASTE_LINES = 80`, `MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024`.
  - `isLargePaste(text)`, `buildPastedAttachment(text, index)`, `formatAttachmentSize(bytes)`, `readFileAsAttachment(file)`.
- **`gui/frontend/src/features/chats/chat-composer.tsx`**:
  - Add **Attach** button (`i-mdi-paperclip` + hidden `<input type="file" multiple>`), clipboard **paste** handler (intercepts pasted images/files and large text > 4000 chars or > 80 lines into removable attachment chips), and **drag-and-drop** support on `.composer-surface`.
  - Render compact attachment strip above the textarea (image thumbnails + file/paste chips with size and `×` remove).
  - Allow sending when `draft.trim() !== '' || attachments.length > 0`.
- **`gui/frontend/src/components/agent-stream/agent-stream-console.tsx` & `chat-center-pane.tsx`**:
  - Render persisted/live user message attachments as compact chips/thumbnails inside the user message bubble.

## Verification
- Go: `cd cli && go test ./canvasapi/... ./internal/canvasacp/... ./internal/canvasstore/... ./internal/sqlmigrate/...`, `go vet ./...`, `go build ./cmd/fabrik`, `cd gui && go test -run TestCanvas .`
- Frontend: `cd gui/frontend && bun run fmt && bun run check && bun run guard && bun test && bun run build`
