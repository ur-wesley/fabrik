---
wiki_schema: 2
slug: chat-streaming-sessions
title: Chat Streaming Sessions
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/canvasapi/acp_chat.go
    - cli/canvasapi/acp_chat_stream.go
    - cli/internal/canvasstore/chat.go
    - cli/internal/canvasstore/acpsessions.go
    - gui/frontend/src/lib/api/canvas-chat.ts
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Chat Streaming Sessions

This page traces an ACP chat session from creation through streaming turns to persisted transcripts and token totals. For the board model that chat operates on, see [Thinking Canvas](thinking-canvas.md). For everyday chat use, see [Using Thinking Canvas](using-thinking-canvas.md). For the event shapes that modify cards, see [Patch Protocol](canvas-patch-protocol.md). For enabling providers and models, see [Configuring Providers](configuring-providers.md).

## Overview

A chat session lets a user talk to an agent about one board. The user picks a provider, model, scope, agent, thinking level, and access mode, starts a session, then sends messages with optional file or image attachments. While the agent runs, the user sees a live stream of activity events, text deltas, and board patch operations; when the turn ends the full transcript, patch record, and updated token counters are already saved and reloadable through history.

There are no shell commands in the files read for this page. The verified programmatic entry points are Go functions in `cli/canvasapi`:

- `StartChat(boardID, provider, model, scopeJSON)` — start with defaults.
- `StartChatWithOptions(boardID, provider, model, scopeJSON, StartChatOptions{Agent: "build", ThinkingLevel: "high", AccessMode: "full"})` — start with overrides in one round trip.
- `StreamChat(sessionID, message, emit)` and `StreamChatWithAttachments(sessionID, message, attachmentsJSON, emit)` — send one turn; `emit` is called per event with the event index.
- `SendChat(sessionID, message)` — same pipeline without a streaming callback.
- `ChatHistory(sessionID, limit)`, `ListACPSessions(boardID)`, `GetACPSession(id)`, `CloseChat(sessionID)` — read and close sessions.
- `WarmupChat(boardID, provider)` — best-effort background warmup.

The verified GUI entry points are methods on `canvasChatApi` in `gui/frontend/src/lib/api/canvas-chat.ts`, backed by Wails bindings on `ChatService`:

- `canvasChatApi.canvasChatStart(boardID, provider, model, scopeJSON)` → `ChatService.Start`.
- `canvasChatApi.canvasChatStartWithOptions({boardID, provider, model, scopeJSON, agent, thinkingLevel, accessMode})` → `ChatService.StartWithOptions`.
- `canvasChatApi.canvasChatSend(sessionID, message)` → `ChatService.Send`.
- `canvasChatApi.canvasChatSendStream(sessionID, message)` → `ChatService.SendStream`.
- `canvasChatApi.canvasChatSendStreamWithAttachments(sessionID, message, attachmentsJSON)` → `ChatService.SendStreamWithAttachments`.
- `canvasChatApi.canvasChatHistory(sessionID, limit)` → `ChatService.History`, `canvasChatSetThinking` → `SetThinking`, `canvasChatSetAgent` → `SetAgent`, `canvasChatSetAccessMode` → `SetAccessMode`, plus `Interrupt`, `Cancel`, `ReplyQuestion`, `RejectQuestion`, `ReplyPermission`, `RecommendQuestion`, `Archive`, `GenerateTitle`, `Rename`, `SetScope`, `ListSessions`, `GetSession`, `Close`.
- Configuration comes from `CanvasConfig` fields `ACP.Providers`, `ACP.DefaultAgent`, and `ACP.DefaultAccessMode`, plus per-provider `Enabled`, `DefaultModel`, and model enablement checked with `IsModelEnabled`.

| Component | Location | Responsibility |
|---|---|---|
| `ChatSendOut` | `cli/canvasapi/acp_chat.go` | Turn result: `Session`, `Events`, `Replies` |
| `StartChatOptions` | `cli/canvasapi/acp_chat.go` | Start overrides: `Agent`, `ThinkingLevel`, `AccessMode` |
| `chatSessionStore`, `defaultChatStore` | `cli/canvasapi/acp_chat.go` | In-memory live provider handles keyed by session ID |
| `StreamChatWithAttachments` | `cli/canvasapi/acp_chat_stream.go` | Append user message, stream events, persist assistant message and tokens |
| `canvas_acp_sessions`, `canvas_chat_messages` | `cli/internal/canvasstore` | Durable session rows and ordered message transcript |
| `canvasChatApi` | `gui/frontend/src/lib/api/canvas-chat.ts` | Frontend wrapper around `ChatService` bindings |

Sources: [cli/canvasapi/acp_chat.go:L15-L75](cli/canvasapi/acp_chat.go#L15-L75), [cli/canvasapi/acp_chat_stream.go:L32-L94](cli/canvasapi/acp_chat_stream.go#L32-L94), [gui/frontend/src/lib/api/canvas-chat.ts:L126-L216](gui/frontend/src/lib/api/canvas-chat.ts#L126-L216)

## How it works

A session has two halves that must stay in sync: a durable SQLite row plus transcript, and an ephemeral live provider handle held in memory. Starting creates both. Sending reuses the live handle when present, recreates it when the process restarted, streams a channel of `PatchEvent` values to the caller while persisting both sides of the conversation, and folds token usage back into the session row.

```mermaid
flowchart TD
  StartChatWithOptions-->CreateACPSessionWithOptions
  CreateACPSessionWithOptions-->defaultChatStore
  defaultChatStore-->chatEntry
  StreamChatWithAttachments-->liveEntry
  liveEntry-->hydrateHandle
  liveEntry-->defaultChatStore
  StreamChatWithAttachments-->AppendChatMessageWithAttachments
  StreamChatWithAttachments-->drainChatEvents
  drainChatEvents-->UpdateACPSessionProviderID
  drainChatEvents-->collectRepliesAndPatches
  collectRepliesAndPatches-->AppendChatMessage
  AppendChatMessage-->AddACPSessionTokens
  StreamChatWithAttachments-->ChatSendOut
  ChatHistory-->ListChatMessages
  CloseChat-->DeleteACPSession
```

`ChatSendOut` is the central data shape for a turn:

```go
type ChatSendOut struct {
  Session ACPSession   `json:"session"`
  Events  []PatchEvent `json:"events"`
  Replies []string     `json:"replies"`
}
```

`StartChatOptions` carries only three optional overrides: `Agent`, `ThinkingLevel`, and `AccessMode`. The frontend mirror is `StartChatWithOptionsInput`, which adds the required `boardID`, `provider`, `model`, and `scopeJSON` fields. An empty `scopeJSON` is normalized to `"{}"` before anything else. A persisted `ACPSession` carries `ID`, `BoardID`, `Provider`, `Model`, `ScopeJSON`, `ProviderSessionID`, `ThinkingLevel`, `Agent`, `AccessMode`, `ArchivedAt`, `Title`, `TokensIn`, `TokensOut`, timestamps, `MessageCount`, and `LastMessageAt`. A `ChatMessage` carries `ID`, `SessionID`, `Role`, `Body`, nullable `PatchJSON`, `ActivityJSON`, `AttachmentsJSON`, and `CreatedAt`.

The lifecycle is: validate provider and model against canvas config, resolve defaults, insert the session row, open the provider session, cache the handle in `defaultChatStore`, and return the row. On send: validate IDs and payload, load the session, resolve or rebuild the live entry, refresh scoped board context, persist the user message, ensure a title, emit a synthetic `Starting agent` activity event, open the provider channel, drain it while invoking `emit`, compact events into reply body plus patch and activity JSON, persist the assistant message, add turn tokens, and return `ChatSendOut` even when the stream ended in an error so the caller keeps partial `Events` and `Replies`.

Sources: [cli/canvasapi/acp_chat.go:L17-L35](cli/canvasapi/acp_chat.go#L17-L35), [cli/canvasapi/acp_chat.go:L66-L126](cli/canvasapi/acp_chat.go#L66-L126), [cli/canvasapi/acp_chat_stream.go:L13-L94](cli/canvasapi/acp_chat_stream.go#L13-L94), [gui/frontend/src/lib/api/canvas-chat.ts:L17-L25](gui/frontend/src/lib/api/canvas-chat.ts#L17-L25)

## Starting, resuming, and closing sessions

`StartChatWithOptions` normalizes blank scope to `"{}"`, trims provider and model, and calls `NormalizeProvider`. It loads canvas config with `GetCanvasConfig`, looks up `cfg.ACP.Providers`, and rejects unknown providers and providers where `Enabled` is false. Model resolution prefers the explicit model, falls back to the provider config `DefaultModel`, and finally falls back to the first entry from `ListModels(provider)`; if no enabled model exists it fails. It then rejects models where `IsModelEnabled(model)` is false, so a disabled model cannot be started even if named explicitly.

Agent and access-mode defaults come from `resolveChatDefaults`. An explicit trimmed `opts.Agent` wins, then `cfg.ACP.DefaultAgent`, then `DefaultCanvasAgent`. Likewise explicit `opts.AccessMode` wins, then `cfg.ACP.DefaultAccessMode`, then `AccessModeFull`. `ThinkingLevel` passes through as-is and is validated later as an optional override. The resolved values go into `CreateACPSessionWithOptions` with the trimmed board ID, provider, model, and scope.

`CreateACPSessionWithOptions` requires a board ID, normalizes the provider with `NormalizeACPProvider`, requires a model, normalizes scope with `normalizeJSONDoc(scopeJSON, "{}")`, and validates the three overrides with `NormalizeCanvasAgent`, `NormalizeOptionalThinkingLevel`, and `NormalizeOptionalAccessMode`. It checks that the board exists in `canvas_boards`, generates an ID with prefix `cas-`, timestamps with `nowRFC3339()`, and inserts into `canvas_acp_sessions` with empty `provider_session_id`, empty `archived_at`, and empty `title`. The returned struct initializes `MessageCount` to zero and `LastMessageAt` to creation time.

After the insert, `StartChatWithOptions` resolves a provider with `providerFor(sess.Provider, sess.Model)`, opens a live session with `StartSession(boardID, model, scopeList(scopeJSON))`, hydrates the handle with `hydrateHandle`, and caches it with `defaultChatStore.set(sess.ID, chatEntry{provider, handle})`. The in-memory store itself is a mutex-guarded `map[string]chatEntry` with `get`, `set`, `delete`, and `update` helpers.

`liveEntry` is the resume path used on every send. If `defaultChatStore.get(sess.ID)` hits, it re-hydrates the cached handle against the latest persisted session and returns it. On a miss — for example after a restart — it rebuilds the provider with `providerFor`, calls `StartSession` with the persisted board, model, and scope list, hydrates, caches, and returns the new entry. This is why `StreamChatWithAttachments` always loads the session with `GetACPSession` first: the persisted row is the source of truth for resuming.

Reads and teardown are thin wrappers. `ListACPSessions(boardID)` trims the board ID and returns sessions ordered by creation time. `GetACPSession(id)` fetches one session with joined message counts. `ChatHistory(sessionID, limit)` verifies the session exists, calls `ListChatMessages`, keeps only the trailing `limit` messages when `limit >= 0`, and normalizes nil to an empty slice. `CloseChat(sessionID)` loads the session, deletes it with `DeleteACPSession` so messages cascade by foreign key, drops the live handle with `defaultChatStore.delete`, and returns the pre-delete session. Related mutations are `RenameACPSession`, `SetACPSessionArchived` which writes `nowRFC3339()` or `""`, `SetACPSessionThinking` which allows `""` to inherit the provider default, `UpdateACPSessionProviderID`, and `DeleteChatMessage`.

`WarmupChat(boardID, provider)` is a fire-and-forget optimization for one provider family. It returns immediately when `FABRIK_CANVAS_FAKE=1`, when the board ID is blank, when normalization fails, when the provider is not the OpenCode provider, or when the provider is not enabled. Otherwise it type-asserts to `OpenCodeAdapter` and launches a goroutine with a 20-second timeout that resolves the board repo path through `GetBoard` and `GetProject` and calls `Warmup`. Failures are ignored by design.

Sources: [cli/canvasapi/acp_chat.go:L37-L63](cli/canvasapi/acp_chat.go#L37-L63), [cli/canvasapi/acp_chat.go:L128-L198](cli/canvasapi/acp_chat.go#L128-L198), [cli/canvasapi/acp_chat_stream.go:L13-L30](cli/canvasapi/acp_chat_stream.go#L13-L30), [cli/internal/canvasstore/acpsessions.go:L49-L114](cli/internal/canvasstore/acpsessions.go#L49-L114)

## Streaming a turn end to end

`SendChat` delegates to `StreamChat`, which delegates to `StreamChatWithAttachments` with an empty attachments payload. The full function requires a non-blank session ID and requires either a non-blank message or at least one attachment; otherwise it returns `fabrik: session id is required` or `fabrik: message is required`.

Attachments go through `parseAndCompactAttachments`. Empty input returns no attachments and no persisted JSON. Non-empty input must unmarshal as `[]Attachment`; invalid JSON fails the whole turn. The function returns two representations: the full in-memory attachments including file text and image bytes for sending to the provider, and a compacted metadata JSON for persistence that always clears `TextContent` and clears `DataBase64` unless the MIME type starts with `image/` and the payload is at most 90 KiB. Empty attachment lists persist as `""`, which later becomes SQL NULL.

The turn then loads the session, resolves the live entry, refreshes `entry.handle.ScopeContext` with `buildScopedContext(boardID, scopeList(scopeJSON))`, and persists the user side with `AppendChatMessageWithAttachments(sid, "user", message, "", "", persistedAttJSON)`. Title handling happens through `ensureSessionTitle`: if the session already has a title it does nothing; otherwise it seeds from the message or the first attachment name, derives a heuristic with `deriveChatTitle`, persists it with `RenameACPSession`, and kicks off an asynchronous model-generated title with `maybeGenerateTitleAsync`.

Streaming starts with a synthetic `PatchEvent{Kind: EventKindActivity, Title: "Starting agent", Status: "running"}` emitted at index zero when `emit` is non-nil. `sendChatToProvider` prefers `SendWithAttachments` when attachments exist and the provider implements `AttachmentProvider`; otherwise it uses `Send`. Both return a channel of `PatchEvent` that `drainChatEvents` consumes until close.

`drainChatEvents` seeds both `events` and `activity` with the start event. For each event it persists a non-blank `ProviderSessionID` with `UpdateACPSessionProviderID` and mirrors it into the cached handle with `defaultChatStore.update`. It invokes `emit(ev, len(events))` so indices count the start event as zero. The first `EventKindError` becomes `streamErr`, using `Detail`, then `Title`, then `agent run failed`. Events with a non-empty `Kind` or `BoardDirty=true` are added to the compacted `activity` list, coalescing consecutive non-dirty `EventKindText` replies by appending to the previous `Reply`. All events are appended to the full `events` list regardless.

`collectRepliesAndPatches` builds the durable assistant payload. Text events append their `Reply` to a body buffer, inserting a newline when switching between text and non-text segments. Non-empty replies are also appended to the `replies` slice. Events with a non-empty `Op` are collected as board patches and marshalled to `patchJSON`; the compacted `activity` list is marshalled to `activityJSON`. A nil reply list is normalized to an empty slice. The assistant side is then persisted with `AppendChatMessage(sid, "assistant", body, patchJSON, activityJSON)`, turn tokens are computed with `computeChatTurnTokens(message, body, events)` and added with `AddACPSessionTokens` when either direction is positive, and the function returns `ChatSendOut{Session, Events, Replies}` plus `streamErr` when present. Partial transcripts are therefore saved even on failure.

| Step | Function | Persisted effect |
|---|---|---|
| Compact attachments | `parseAndCompactAttachments` | Metadata-only JSON, image bytes capped at 90 KiB |
| Save user turn | `AppendChatMessageWithAttachments` | `role=user` row with attachments JSON |
| Track provider session | `UpdateACPSessionProviderID` | `provider_session_id` on the session row |
| Save assistant turn | `AppendChatMessage` | `role=assistant` row with body, patch JSON, activity JSON |
| Account tokens | `AddACPSessionTokens` | Updated `TokensIn`, `TokensOut` on returned session |

Sources: [cli/canvasapi/acp_chat_stream.go:L44-L94](cli/canvasapi/acp_chat_stream.go#L44-L94), [cli/canvasapi/acp_chat_stream.go:L96-L189](cli/canvasapi/acp_chat_stream.go#L96-L189), [cli/canvasapi/acp_chat_stream.go:L191-L231](cli/canvasapi/acp_chat_stream.go#L191-L231)

## Transcripts, titles, and token accounting

Transcripts live in `canvas_chat_messages`. `AppendChatMessage` is a thin wrapper that forwards to `AppendChatMessageWithAttachments` with no attachments. The full function trims the session ID, lowercases and trims the role such as `user`, `assistant`, or `system`, and rejects blank values. Non-blank `patchJSON`, `activityJSON`, and `attachmentsJSON` are validated with `normalizeJSONDoc` using defaults `"{}"`, `"[]"`, and `"[]"`; invalid JSON fails with `invalid patch_json`, `invalid activity_json`, or `invalid attachments_json`. Empty inputs stay as SQL NULL rather than empty strings. The function verifies the parent exists in `canvas_acp_sessions`, generates an ID with prefix `ccm-`, inserts `id`, `session_id`, `role`, `body`, the three nullable JSON columns, and `created_at`, and returns the constructed `ChatMessage`.

`ListChatMessages` selects all columns for one session ordered by `created_at ASC, rowid ASC`, so insertion order is stable even when timestamps collide. It normalizes a nil result to an empty slice. `ChatHistory` layers session existence and tail slicing on top: a non-negative limit keeps only the last `limit` messages. `DeleteChatMessage` deletes by ID and reports `chat message <id> not found` when nothing was removed.

Session rows aggregate transcript metadata on read. Both `GetACPSession` and `ListACPSessions` join `canvas_acp_sessions` to `canvas_chat_messages` to compute `COALESCE(MAX(m.created_at), s.created_at)` as `last_message_at` and `COUNT(m.id)` as `message_count`; listing additionally filters by `board_id` and orders by `created_at ASC`. Scans cover seventeen columns including `provider`, `model`, `scope_json`, `provider_session_id`, `thinking_level`, `agent`, `access_mode`, `archived_at`, `title`, `tokens_in`, `tokens_out`, and `last_turn_at`. `DeleteACPSession` deletes the session row and relies on cascading foreign keys to remove messages.

Titles have two stages. `ensureSessionTitle` derives an immediate heuristic title from the first user message or attachment name and saves it with `RenameACPSession`, which trims the title and rewrites the row. It then asks for a better model-generated title asynchronously with `maybeGenerateTitleAsync`, seeded by the message text. The GUI exposes both paths explicitly as `canvasChatRename` and `canvasChatGenerateTitle(sessionID, userMessage, heuristicTitle)`.

Token accounting closes the loop. After the assistant message is saved, `computeChatTurnTokens(message, body, events)` estimates input and output for the turn; when either is positive, `AddACPSessionTokens(sid, turnIn, turnOut)` accumulates them into `tokens_in` and `tokens_out` and refreshes `last_turn_at`. The updated session replaces the one returned in `ChatSendOut`, so callers and the GUI usage views observe the new totals without a second fetch.

Sources: [cli/internal/canvasstore/chat.go:L42-L132](cli/internal/canvasstore/chat.go#L42-L132), [cli/internal/canvasstore/acpsessions.go:L117-L165](cli/internal/canvasstore/acpsessions.go#L117-L165), [cli/internal/canvasstore/acpsessions.go:L289-L314](cli/internal/canvasstore/acpsessions.go#L289-L314), [cli/canvasapi/acp_chat_stream.go:L79-L93](cli/canvasapi/acp_chat_stream.go#L79-L93)

## Frontend wiring and edge cases

The frontend never touches SQLite directly. Every `canvasChatApi` method wraps a `ChatService` binding with `callResult`, a result label, and usually a mock handler. Starts map one-to-one: `canvasChatStart` passes board, provider, model, and scope through, while `canvasChatStartWithOptions` unpacks `StartChatWithOptionsInput` into seven positional arguments. Sends come in three flavors: `canvasChatSend` for a non-streaming send, `canvasChatSendStream` for streamed events, and `canvasChatSendStreamWithAttachments` for streamed sends with an `attachmentsJSON` string. History defaults to `limit = -1`, meaning no tail slicing on the backend. Session controls map to `Interrupt`, `Cancel`, `ReplyQuestion`, `RejectQuestion`, `ReplyPermission`, `RecommendQuestion`, `History`, `Close`, `Archive`, `GenerateTitle`, `Rename`, `SetScope`, `ListSessions`, and `GetSession`, plus provider-level `ACPDiscovery`, `ACPUsage`, `CheckProviderVersions`, `InstallOrUpdateProvider`, `UpdateAllProviders`, and `ListModels`.

Important edge cases follow directly from the backend validation order:

- Blank session IDs fail before any provider work in `StreamChatWithAttachments`, `ChatHistory`, and `CloseChat`.
- Blank message plus zero attachments fails as `message is required`, even when the session exists.
- Malformed `attachmentsJSON` fails before the user message is saved, so no partial user row is left behind.
- Unknown, disabled, or model-disabled providers fail during start; warmup for the same configuration is silently skipped.
- A first `EventKindError` does not discard the turn: user and assistant rows and token increments are already saved, and the caller receives the partial `Events` and `Replies` alongside the error.
- Provider-native session IDs arriving mid-stream update both SQLite and the cached handle, so a later process restart can still resume the same remote session.
- `CloseChat` returns the session as it looked before deletion, while `DeleteACPSession` on an already deleted ID reports not found.

When debugging a stuck or empty chat, check in order: the `ChatService` binding arguments in `canvas-chat.ts`, the session row from `GetACPSession`, the ordered rows from `ListChatMessages` or `ChatHistory`, and whether `defaultChatStore` still holds a live entry or must rebuild through `liveEntry`.

Sources: [gui/frontend/src/lib/api/canvas-chat.ts:L182-L271](gui/frontend/src/lib/api/canvas-chat.ts#L182-L271), [gui/frontend/src/lib/api/canvas-chat.ts:L273-L332](gui/frontend/src/lib/api/canvas-chat.ts#L273-L332), [cli/canvasapi/acp_chat.go:L200-L249](cli/canvasapi/acp_chat.go#L200-L249), [cli/internal/canvasstore/acpsessions.go:L168-L222](cli/internal/canvasstore/acpsessions.go#L168-L222)
