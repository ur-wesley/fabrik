# Chat Parity 1: Message Queue and Steering Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let the user keep typing while an agent turn runs: messages queue in the backend, run in order, and can be edited, removed, or sent right away (steer).

**Architecture:** A persisted per-session queue table in `canvas.db` (`canvasstore`), thin queue operations in `canvasapi`, and the drain loop in the GUI `ChatService`, because only it owns the event emitter. The frontend subscribes to one new `canvas-chat-queue` event and renders chips above the composer.

**Tech Stack:** Go (SQLite via `sqlmigrate`), Wails v3 bindings, SolidJS + TypeScript, `bun:test`, testify.

**Spec:** `.fabrik/specs/chat-parity.md` (R1.1–R1.6)

## Global Constraints

- Go gates (from `cli`): `go test ./canvasapi/... ./internal/canvasstore/...`, `go vet ./...`, `go build ./cmd/fabrik`. From `gui`: `go test ./...` (needs `frontend/dist`; run `cd frontend && bun run build:dev` once if it is missing).
- Frontend gates (from `gui/frontend`): `bun test <changed tests>`, `bunx oxlint --deny-warnings <changed files>`, `bunx oxfmt <changed files>`, `bun run typecheck`, `bun scripts/class-guard.ts src` (0 errors).
- **Codegen after any new `ChatService` method** (from `gui`): `go generate ./...` (regenerates `remote_access_gen.go` + `remote_pathargs_gen.go`), then `wails3 generate bindings -clean=true -ts -i`, then `cd frontend && bun run gen:remote-services`. Check each new method's line in the review table at the top of `remote_access_gen.go`. If its cap is wrong, add an override in `remote_access_overrides.go` next to the other `ChatService` entries.
- Migrations: the next free number in `cli/internal/sqlmigrate/sql/canvas/`. This plan assumes `025`; renumber if another plan landed first.
- Frontend style: no `any`, `readonly` on interface fields, UI primitives from `src/components/ui/`, `cn()` for classes, tokens (`text-meta`, `text-muted`, `border-line`, `bg-panel`, `rounded-pill`). Icons are UnoCSS `i-mdi-*`.
- Errors: `fmt.Errorf("fabrik: ...")` prefix, as in the rest of `canvasapi`.
- Commits: only when the executing session has commit authority (Fabrik's default profile is conservative). Otherwise skip the commit step and list changed files at the end.

## Review Focus

1. **Enqueue right as a turn ends.** No turn is active and the queue is not paused, so the item must start at once, not sit forever. Test: `TestEnqueueWithNoActiveTurnSignalsStart` (Task 2).
2. **Steer interrupts must not pause the queue**, but a user Stop must. Test: `TestSteerDoesNotPauseButInterruptDoes` (Task 2).
3. **Restart with queued items** never auto-starts (R1.5). Test: `TestNextQueuedTurnRespectsPause` + the frontend chip "Resume" state test (Tasks 2, 5).
4. **Queued attachments** survive the round trip unchanged. Test: `TestChatQueueKeepsAttachmentsJSON` (Task 1).
5. **Deleting a session** removes its queue (FK cascade). Test: `TestChatQueueCascadesOnSessionDelete` (Task 1).

---

### Task 1: Queue store and migration

**Files:**
- Create: `cli/internal/sqlmigrate/sql/canvas/025_chat_queue.sql`
- Create: `cli/internal/canvasstore/chat_queue.go`
- Modify: `cli/internal/canvasstore/types.go` (add `QueuePaused bool \`json:"queue_paused"\`` to `ACPSession`, line ~151)
- Modify: `cli/internal/canvasstore/acpsessions.go` (add `s.queue_paused` to the SELECT/scan used by `GetACPSession` and `ListACPSessions`, lines ~156–207)
- Test: `cli/internal/canvasstore/chat_queue_test.go`

**Interfaces:**
- Produces:
  ```go
  type ChatQueueItem struct {
      ID              string `json:"id"`
      SessionID       string `json:"session_id"`
      Body            string `json:"body"`
      AttachmentsJSON string `json:"attachments_json"`
      Position        int    `json:"position"`
      CreatedAt       string `json:"created_at"`
  }
  func EnqueueChatMessage(ctx context.Context, sessionID, body, attachmentsJSON string) (ChatQueueItem, error)
  func ListChatQueue(ctx context.Context, sessionID string) ([]ChatQueueItem, error) // position ASC, never nil
  func UpdateChatQueueItem(ctx context.Context, id, body string) (ChatQueueItem, error)
  func DeleteChatQueueItem(ctx context.Context, id string) error
  func MoveChatQueueItemToFront(ctx context.Context, id string) error
  func PopChatQueue(ctx context.Context, sessionID string) (ChatQueueItem, bool, error) // deletes and returns head in one tx
  func SetChatQueuePaused(ctx context.Context, sessionID string, paused bool) error
  ```

- [ ] **Step 1: Write the migration**

  `025_chat_queue.sql`: table `canvas_chat_queue(id TEXT PRIMARY KEY, session_id TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE, body TEXT NOT NULL DEFAULT '', attachments_json TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL, created_at TEXT NOT NULL)`, index on `(session_id, position)`, and `ALTER TABLE canvas_acp_sessions ADD COLUMN queue_paused INTEGER NOT NULL DEFAULT 0;`.

- [ ] **Step 2: Write the failing tests**

  ```go
  func TestChatQueueOrderEditMoveAndPop(t *testing.T) {
      // enqueue "a","b","c"; ListChatQueue bodies == [a b c]
      // UpdateChatQueueItem(b.ID, "b2"); MoveChatQueueItemToFront(c.ID)
      // ListChatQueue bodies == [c a b2]
      // PopChatQueue -> c, true; ListChatQueue bodies == [a b2]
      // pop twice more, then PopChatQueue -> zero item, false, nil
  }
  func TestChatQueueRejectsEmptyBodyWithoutAttachments(t *testing.T) {
      // EnqueueChatMessage(ctx, sid, "  ", "") -> error containing "message is required"
  }
  func TestChatQueueKeepsAttachmentsJSON(t *testing.T) {
      // att := `[{"name":"a.png","mime":"image/png","size":3}]`
      // EnqueueChatMessage(ctx, sid, "", att); PopChatQueue -> AttachmentsJSON == att
  }
  func TestChatQueueCascadesOnSessionDelete(t *testing.T) {
      // enqueue 2, DeleteACPSession(sid), ListChatQueue(sid) -> empty slice, nil error
  }
  func TestSetChatQueuePausedRoundTrips(t *testing.T) {
      // SetChatQueuePaused(sid,true); GetACPSession(sid).QueuePaused == true; false again
  }
  ```
  Use the session/board setup the other `canvasstore` chat tests use (see `chat_test.go`).

- [ ] **Step 3: Run tests to verify they fail**

  Run: `cd cli && go test ./internal/canvasstore/ -run 'ChatQueue|QueuePaused' -v`
  Expected: FAIL (undefined: `EnqueueChatMessage`).

- [ ] **Step 4: Implement `chat_queue.go`**

  Position = `COALESCE(MAX(position),0)+1` for enqueue. Move-to-front = `MIN(position)-1`. `PopChatQueue` selects and deletes the head inside one transaction. Validate ids with the existing `requireID`. Follow `chat.go` for `ensureDB`/`releaseDB`.

- [ ] **Step 5: Run tests to verify they pass**

  Run: `cd cli && go test ./internal/canvasstore/... -v -run 'ChatQueue|QueuePaused'` then `go test ./internal/canvasstore/...`
  Expected: PASS, no regressions.

- [ ] **Step 6: Commit** — `feat(chat): persisted per-session message queue`

---

### Task 2: Queue operations and steering in `canvasapi`

**Files:**
- Create: `cli/canvasapi/acp_chat_queue.go`
- Modify: `cli/canvasapi/acp_chat_control.go` (`InterruptChat` line 138 and `CancelChat` line 166 pause the queue; add internal `interruptTurn`)
- Modify: `cli/canvasapi/acp_chat_stream.go` (`StreamChatWithAttachments`: on a returned error other than `ErrTurnInFlight`, call `canvasstore.SetChatQueuePaused(ctx, sid, true)`)
- Test: `cli/canvasapi/acp_chat_queue_test.go`

**Interfaces:**
- Consumes: Task 1 store functions.
- Produces:
  ```go
  type ChatQueueItem = canvasstore.ChatQueueItem
  // EnqueueChat stores the message. startNow is true when no turn is active and the queue is not
  // paused: the caller must start draining immediately.
  func EnqueueChat(sessionID, message, attachmentsJSON string) (item ChatQueueItem, startNow bool, err error)
  func ListChatQueue(sessionID string) ([]ChatQueueItem, error)
  func EditQueuedChat(sessionID, queueID, message string) (ChatQueueItem, error)
  func RemoveQueuedChat(sessionID, queueID string) error
  // SteerChat moves queueID to the head and interrupts the running turn WITHOUT pausing.
  // Returns startNow=true when no turn was running.
  func SteerChat(sessionID, queueID string) (startNow bool, err error)
  // ResumeChatQueue clears the pause; startNow as above.
  func ResumeChatQueue(sessionID string) (startNow bool, err error)
  // NextQueuedTurn pops the head when no turn is active and the queue is not paused.
  func NextQueuedTurn(sessionID string) (ChatQueueItem, bool, error)
  ```
  `EditQueuedChat`/`RemoveQueuedChat`/`SteerChat` return `fabrik: queued message <id> not found in session <sid>` when the item belongs to another session.

- [ ] **Step 1: Write the failing tests** (pattern: `setupToolsTestBoard`, `ResetForTest`, `StartChatWithOptions`, `scriptedChatProvider` from `acp_chat_turn_test.go`)

  ```go
  func TestEnqueueWithNoActiveTurnSignalsStart(t *testing.T) {
      // no turn running: EnqueueChat(sid,"hi","") -> startNow == true
  }
  func TestEnqueueDuringTurnDoesNotSignalStart(t *testing.T) {
      // provider blocks on ctx.Done(); StreamChat in goroutine; wait GetActiveChatTurn(sid).Active
      // EnqueueChat -> startNow == false; NextQueuedTurn -> ok == false (turn active)
      // InterruptChat; wait; NextQueuedTurn -> ok == false (paused by user interrupt)
  }
  func TestSteerDoesNotPauseButInterruptDoes(t *testing.T) {
      // running turn; enqueue a,b; SteerChat(sid,b.ID) -> startNow false
      // wait turn ends; GetACPSession(sid).QueuePaused == false
      // NextQueuedTurn -> b, true
  }
  func TestNextQueuedTurnRespectsPause(t *testing.T) {
      // enqueue a; SetChatQueuePaused(true); NextQueuedTurn ok == false
      // ResumeChatQueue -> startNow true; NextQueuedTurn -> a, true
  }
  func TestStreamErrorPausesQueue(t *testing.T) {
      // provider emits EventKindError; StreamChat returns error; QueuePaused == true
  }
  func TestQueueOpsRejectForeignSession(t *testing.T) {
      // item in sid1; RemoveQueuedChat(sid2, item.ID) -> error contains "not found in session"
  }
  ```

- [ ] **Step 2: Run tests to verify they fail**

  Run: `cd cli && go test ./canvasapi/ -run 'Enqueue|Steer|NextQueuedTurn|StreamErrorPauses|ForeignSession' -v`
  Expected: FAIL (undefined: `EnqueueChat`).

- [ ] **Step 3: Implement `acp_chat_queue.go` and the pause hooks**

  Split `InterruptChat` into a private `interruptTurn(sid string) error` (the current body). Public `InterruptChat` and `CancelChat` set paused=true, then interrupt. `SteerChat` calls `interruptTurn` only. "Turn active" = `GetActiveChatTurn(sid).Active`.

- [ ] **Step 4: Run tests to verify they pass**

  Run: `cd cli && go test ./canvasapi/... && go vet ./canvasapi/...`
  Expected: PASS. (Known flaky: `TestFetchConsoleBillingMicroCents`. Ignore it if it is the only failure.)

- [ ] **Step 5: Commit** — `feat(chat): queue, steer and resume operations`

---

### Task 3: Drain loop and RPCs in the GUI `ChatService`

**Files:**
- Create: `gui/rpc_chat_queue.go`
- Modify: `gui/helpers.go` (add `CanvasEventChatQueue = "canvas-chat-queue"` next to `CanvasEventChatPatch`, line 20, and payload type `CanvasChatQueueEvent`)
- Modify: `gui/rpc_chat.go` (`SendStreamWithAttachments` line 254: after it emits done **or** error, call `s.drainQueueAsync(sid)`)
- Generated: `gui/remote_access_gen.go`, `gui/remote_pathargs_gen.go`, `gui/frontend/bindings/**`, `gui/frontend/src/lib/api/services.gen.ts`
- Test: `gui/rpc_chat_queue_test.go`

**Interfaces:**
- Consumes: Task 2.
- Produces (Go, bound to the frontend):
  ```go
  type CanvasChatQueueEvent struct {
      SessionID string                     `json:"session_id"`
      Items     []canvasapi.ChatQueueItem  `json:"items"`
      Paused    bool                       `json:"paused"`
      StartedID string                     `json:"started_id,omitempty"` // set when the drain just started this item
  }
  func (s *ChatService) Enqueue(sessionID, message, attachmentsJSON string) (*canvasapi.ChatQueueItem, error)
  func (s *ChatService) ListQueue(sessionID string) (*CanvasChatQueueEvent, error)
  func (s *ChatService) EditQueued(sessionID, queueID, message string) (*canvasapi.ChatQueueItem, error)
  func (s *ChatService) RemoveQueued(sessionID, queueID string) error
  func (s *ChatService) Steer(sessionID, queueID string) error
  func (s *ChatService) ResumeQueue(sessionID string) error
  func (s *ChatService) drainQueueAsync(sessionID string) // unexported
  ```
  Every mutating method emits `CanvasEventChatQueue` with the full list after it succeeds. Expected remote caps: all `chat | resource | chat_session#0`, except `ListQueue` = `view`.

- [ ] **Step 1: Write the failing test**

  ```go
  func TestQueuedMessageRunsAfterTurnAndEmitsStartedID(t *testing.T) {
      // ChatService with a recording emitter; scripted provider replies "ok" per message
      // Enqueue(sid,"first","") (no active turn -> drain starts it)
      // Eventually: recorded CanvasEventChatQueue with StartedID == first.ID
      // Eventually: two CanvasEventChatDone after Enqueue(sid,"second","") during first turn
      // canvasapi.ChatHistory(sid) user bodies == [first second]
  }
  func TestDrainStopsWhenPaused(t *testing.T) {
      // provider errors on "boom"; Enqueue boom, then "after"; wait error event
      // ChatHistory has no "after"; ListQueue.Paused == true, Items == [after]
  }
  ```
  Reuse the emitter fake and canvas test setup from `rpc_chat_live_test.go`.

- [ ] **Step 2: Run to verify it fails**

  Run: `cd gui && go test -run 'QueuedMessageRuns|DrainStops' -v .`
  Expected: FAIL (undefined: `Enqueue`).

- [ ] **Step 3: Implement**

  `drainQueueAsync` runs in a goroutine guarded by a per-session `sync.Mutex` (map on `ChatService`), so two drains never overlap. It loops `canvasapi.NextQueuedTurn` → emit queue event with `StartedID` → `s.SendStreamWithAttachments(sid, item.Body, item.AttachmentsJSON)` without recursing into another drain. It stops when `ok == false` or the send returns an error. `Enqueue`, `Steer` and `ResumeQueue` call `drainQueueAsync` when `startNow` is true.

- [ ] **Step 4: Run codegen** (see Global Constraints), then verify each new method's caps in the `remote_access_gen.go` review table.

- [ ] **Step 5: Run tests**

  Run: `cd gui && go test ./... && go vet ./...`
  Expected: PASS.

- [ ] **Step 6: Commit** — `feat(gui): drain chat queue after each turn`

---

### Task 4: Frontend queue API and store

**Files:**
- Modify: `gui/frontend/src/types/canvas/events.ts` (add `CANVAS_EVENT_CHAT_QUEUE = 'canvas-chat-queue'`)
- Modify: `gui/frontend/src/lib/api/canvas-chat.ts` (wrappers next to `canvasChatSendStreamWithAttachments`, line 285)
- Modify: `gui/frontend/src/lib/api/mock/*` (mock handlers for the six calls, same pattern as `CANVAS_CHAT_MOCK_HANDLERS`)
- Create: `gui/frontend/src/features/chats/use-chat-queue.ts`
- Test: `gui/frontend/src/features/chats/use-chat-queue.test.ts`

**Interfaces:**
- Consumes: Task 3 bindings `ChatService.Enqueue/ListQueue/EditQueued/RemoveQueued/Steer/ResumeQueue`.
- Produces:
  ```ts
  canvasChatEnqueue(sessionID: string, message: string, attachmentsJSON: string): ResultAsync<CanvasChatQueueItem, Error>
  canvasChatListQueue(sessionID: string): ResultAsync<CanvasChatQueueState, Error>
  canvasChatEditQueued(sessionID: string, queueID: string, message: string): ResultAsync<CanvasChatQueueItem, Error>
  canvasChatRemoveQueued(sessionID: string, queueID: string): ResultAsync<void, Error>
  canvasChatSteer(sessionID: string, queueID: string): ResultAsync<void, Error>
  canvasChatResumeQueue(sessionID: string): ResultAsync<void, Error>

  // CanvasChatQueueItem / CanvasChatQueueEvent come from the generated bindings (Task 3).
  export type CanvasChatQueueState = Pick<CanvasChatQueueEvent, 'items' | 'paused'>;

  export interface ChatQueueView {
    readonly items: () => readonly CanvasChatQueueItem[];
    readonly paused: () => boolean;
    readonly enqueue: (text: string, attachments: readonly ChatAttachment[]) => Promise<void>;
    readonly edit: (queueID: string, text: string) => Promise<void>;
    readonly remove: (queueID: string) => Promise<void>;
    readonly steer: (queueID: string) => Promise<void>;
    readonly resume: () => Promise<void>;
  }
  export function useChatQueue(opts: {
    readonly sessionId: () => string | null;
    readonly onStarted: (sessionId: string) => void; // called when an event carries started_id
  }): ChatQueueView
  export function applyQueueEvent(prev: CanvasChatQueueState, ev: CanvasChatQueueEvent, sessionId: string | null): CanvasChatQueueState // pure; ignores other sessions
  ```

- [ ] **Step 1: Write the failing tests** for `applyQueueEvent`:
  - an event for another session returns `prev` unchanged (same reference);
  - an event for this session replaces `items` and `paused`;
  - an event with `started_id` reports it (return shape `{ state, startedId }` if you prefer, but keep it pure).

- [ ] **Step 2: Run to verify failure** — `cd gui/frontend && bun test src/features/chats/use-chat-queue.test.ts` → FAIL (module not found).

- [ ] **Step 3: Implement** the API wrappers with `callResult`, as the neighbouring methods do. The hook loads the list on session change, subscribes with `Events.On(CANVAS_EVENT_CHAT_QUEUE, …)` (copy the try/catch no-op pattern from `chat-resync.ts`), re-lists on `subscribeEnvResync`, and calls `onStarted` for `started_id`.

- [ ] **Step 4: Run tests + gates** — `bun test src/features/chats/use-chat-queue.test.ts`, `bun run typecheck`, oxlint/oxfmt on changed files. Expected: PASS.

- [ ] **Step 5: Commit** — `feat(chat-ui): queue api and store`

---

### Task 5: Queue chips and composer routing

**Files:**
- Create: `gui/frontend/src/features/chats/chat-queue-chips.tsx`
- Modify: `gui/frontend/src/features/chats/use-chat-stream.ts` (`sendMessage`, line 174: when `state.sending()` is true, call `queue.enqueue(text, attachments)` and clear the draft instead of returning)
- Modify: `gui/frontend/src/features/chats/chat-center-pane.tsx` (render `ChatQueueChips` directly above `ChatComposer`; `onStarted` → reload history for that session, the same way the done handler does via `loadHistory`)
- Modify: `gui/frontend/src/features/chats/chat-composer.tsx` (while running, the send button tooltip and `aria-label` read "Queue message (Enter)")
- Test: `gui/frontend/src/features/chats/chat-queue-chips.test.tsx`, extend `use-chat-stream.test.tsx`

**Interfaces:**
- Consumes: `ChatQueueView` (Task 4).
- Produces:
  ```ts
  export interface ChatQueueChipsProps {
    readonly items: readonly CanvasChatQueueItem[];
    readonly paused: boolean;
    readonly running: boolean;
    readonly onEdit: (queueID: string, text: string) => void;
    readonly onRemove: (queueID: string) => void;
    readonly onSteer: (queueID: string) => void;
    readonly onResume: () => void;
  }
  export function ChatQueueChips(props: ChatQueueChipsProps): JSX.Element
  ```

- [ ] **Step 1: Write the failing tests**
  - `ChatQueueChips` renders nothing for `items=[]`.
  - Renders one chip per item, each showing the first 80 chars of its body, plus buttons labelled `Edit queued message`, `Remove queued message`, `Send now`.
  - `paused && !running && items.length===2` shows the text `2 queued` and a `Resume` button that calls `onResume`.
  - Clicking `Send now` calls `onSteer(item.id)`.
  - Edit: clicking `Edit queued message` swaps in an `Input`; Enter calls `onEdit(id, newText)`, Escape cancels.
  - `use-chat-stream`: with `sending()` true, `sendMessage()` calls `canvasChatEnqueue` with the draft and clears the draft. It does **not** call `canvasChatSendStream`.

- [ ] **Step 2: Run to verify failure** — `bun test src/features/chats/chat-queue-chips.test.tsx src/features/chats/use-chat-stream.test.tsx` → FAIL.

- [ ] **Step 3: Implement.** Chips use `rounded-pill border-line bg-panel text-meta`, icons `i-mdi-pencil-outline`, `i-mdi-close`, `i-mdi-send-clock-outline`. Steering while not running calls `onSteer` too (the backend starts it).

- [ ] **Step 4: Run tests + all frontend gates.** Expected: PASS, class-guard 0 errors.

- [ ] **Step 5: Manual check** (`cd gui && task dev`): start a long turn, queue two messages, Send now on the second, and confirm it interrupts and runs before the first. Reload the window mid-queue and confirm the chips come back. Stop a turn and confirm "Resume" appears.

- [ ] **Step 6: Commit** — `feat(chat-ui): queue chips and send-while-running`
