# Chat Parity 2: Checkpoints, Turn Diff, Rewind, Fork, Provider Switch Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every turn records what it changed. The user can review and undo it per turn, per file or per hunk, edit or retry an earlier message, fork a thread, and switch provider mid-thread without the agent losing context.

**Architecture:** A new git-plumbing package `cli/internal/checkpoint` snapshots the working tree into commits under `refs/fabrik/checkpoints/…`, using a temporary index, so the user's index/HEAD are never touched. `canvasapi.StreamChatWithAttachments` takes a snapshot before and after each turn and stores the pair per user message. Rewind/fork/provider-switch all clear the provider session and set `replay_pending`. The next turn then prepends a bounded transcript. The frontend adds a Changes card, a review dialog built on the existing `DiffInspector`, and message actions.

**Tech Stack:** Go + git CLI, SQLite (`sqlmigrate`), Wails v3, SolidJS/TS, `bun:test`, testify.

**Spec:** `.fabrik/specs/chat-parity.md` (R2.1–R2.10)

## Global Constraints

- Same gates, codegen and commit rules as Plan 1 (`chat-parity-1-queue-plan.md`, Global Constraints). Repeated here in short: Go `go test`/`go vet`/`go build ./cmd/fabrik` in `cli`; `go test ./...` in `gui`; frontend `bun test`, oxlint `--deny-warnings`, oxfmt, `bun run typecheck`, class-guard. After new `ChatService` methods: `go generate ./...` → `wails3 generate bindings -clean=true -ts -i` → `bun run gen:remote-services`, then verify caps.
- Migration number: next free one (this plan assumes `026`).
- All git invocations go through one helper that sets `iexec.HideWindow(cmd)` (copy `gitCmd` from `cli/internal/scheduler/worktree.go:137`), uses `exec.CommandContext` with `-C <repo>`, and never takes raw user input as an argument except validated paths after `--`.
- Ref names: `refs/fabrik/checkpoints/<sessionID>/<userMessageID>/before` and `/after`. Commit message: `fabrik checkpoint <sessionID> <userMessageID> <before|after>`. Author/committer: `GIT_AUTHOR_NAME=fabrik`, `GIT_AUTHOR_EMAIL=fabrik@localhost` (same for committer) set via env, so it works without user git config.
- Replay budget (R2.10): last 30 messages, 2,000 chars per body, 24,000 chars total, oldest dropped first. Preamble header, verbatim: `Conversation so far (restored by Fabrik after a rewind, fork or provider switch). Continue from here.`
- Tests that need git call `t.Skip("git not installed")` when `exec.LookPath("git")` fails.

## Review Focus

1. **Non-git or HEAD-less repo**: the turn runs, no checkpoint row, UI hides Undo. Tests: `TestSnapshotNonGitReturnsErrNotGit`, `TestTurnWithoutGitStoresNoCheckpoint` (Tasks 1, 3).
2. **Untracked and ignored files**: untracked files are captured and restored; ignored files (`node_modules/`, `.fabrik/`) are neither captured nor deleted on undo. Test: `TestRestoreRespectsGitignoreAndUntracked` (Task 1).
3. **User's staged changes survive a snapshot and an undo** (the index is never touched). Test: `TestSnapshotLeavesIndexAndHeadUntouched` (Task 1).
4. **Rewind while a turn runs** is refused with `ErrTurnInFlight`, and the UI disables the actions. Test: `TestRewindRefusedDuringTurn` (Task 5).
5. **Replay overflow**: a 200-message thread yields a preamble ≤ 24,000 chars that ends with the newest kept message. Test: `TestReplayPreambleBudget` (Task 4).

---

### Task 1: `checkpoint` package (git plumbing)

**Files:**
- Create: `cli/internal/checkpoint/checkpoint.go`
- Test: `cli/internal/checkpoint/checkpoint_test.go`

**Interfaces:**
- Produces:
  ```go
  var ErrNotGit = errors.New("fabrik: checkpoint requires a git repository with a HEAD commit")
  type ChangedFile struct {
      Path   string `json:"path"`
      Status string `json:"status"` // "A" | "M" | "D"
      Adds   int    `json:"adds"`
      Dels   int    `json:"dels"`
  }
  func Available(ctx context.Context, repo string) bool
  // Snapshot captures tracked+untracked (gitignore respected) into a commit pointed to by ref; returns the commit sha.
  func Snapshot(ctx context.Context, repo, ref string) (string, error)
  func Changes(ctx context.Context, repo, fromSHA, toSHA string) ([]ChangedFile, error)
  func Diff(ctx context.Context, repo, fromSHA, toSHA string, paths []string) (string, error) // unified, --no-color, --binary
  // RestorePaths sets each path to its content in sha; a path absent in sha is deleted from disk. nil paths = every path in Changes(sha, current).
  func RestorePaths(ctx context.Context, repo, sha string, paths []string) ([]string, error) // returns restored paths
  func DropRefs(ctx context.Context, repo, refPrefix string) error
  ```

- [ ] **Step 1: Write the failing tests** (helper `initRepo(t) string`: `git init`, set user.name/email locally, commit `a.txt`="1")

  ```go
  func TestSnapshotNonGitReturnsErrNotGit(t *testing.T)            // errors.Is(err, ErrNotGit) for t.TempDir()
  func TestSnapshotLeavesIndexAndHeadUntouched(t *testing.T) {
      // stage edit to a.txt; record `git rev-parse HEAD` and `git diff --cached`
      // Snapshot(..., "refs/fabrik/checkpoints/s/m/before")
      // HEAD and cached diff unchanged; `git rev-parse <ref>` == returned sha
  }
  func TestChangesAndDiffBetweenSnapshots(t *testing.T) {
      // before; modify a.txt, add b.txt (untracked), delete nothing; after
      // Changes == [{a.txt M 1 1} {b.txt A 1 0}] (sorted by path)
      // Diff(before, after, []string{"b.txt"}) contains "+++ b/b.txt" and not "a.txt"
  }
  func TestRestoreRespectsGitignoreAndUntracked(t *testing.T) {
      // .gitignore "ignored/" committed; before snapshot
      // modify a.txt, add new.txt, add ignored/x.txt; after snapshot
      // RestorePaths(before, nil) -> restored == [a.txt new.txt]
      // a.txt == "1", new.txt gone, ignored/x.txt still exists
  }
  func TestRestoreSinglePath(t *testing.T)                          // only the named path changes back
  func TestDropRefsRemovesPrefix(t *testing.T)                      // `git for-each-ref refs/fabrik/checkpoints/s/` empty after DropRefs
  ```

- [ ] **Step 2: Run to verify failure** — `cd cli && go test ./internal/checkpoint/ -v` → FAIL (package has no Go files).

- [ ] **Step 3: Implement.** The snapshot algorithm is not obvious from the signatures, so here it is:

  ```text
  tmpIdx := os.CreateTemp("", "fabrik-ckpt-*.idx"); defer remove
  env GIT_INDEX_FILE=tmpIdx:
    git read-tree HEAD
    git add -A -- .            # untracked included, .gitignore respected
    tree := git write-tree
  commit := git commit-tree <tree> -p HEAD -m "<message>"   (author/committer env from Global Constraints)
  git update-ref <ref> <commit>
  ```
  `RestorePaths`: take a throw-away snapshot `cur` (no ref, skip `update-ref`). For each path in `Changes(sha, cur)` (or the given paths): if the path is missing in `sha` (`git cat-file -e sha:path` fails), `os.Remove` it. Otherwise run `git read-tree sha` + `git checkout-index -f -- <path>` with a temp `GIT_INDEX_FILE`. `Changes` = `git diff --name-status` + `--numstat` between the two shas (reuse the parsing idea from `gui/internal/gitdiff/parse.go`).

- [ ] **Step 4: Run tests** — `go test ./internal/checkpoint/ -v -count=1` → PASS. Also `go vet ./internal/checkpoint/`.

- [ ] **Step 5: Commit** — `feat(checkpoint): git-plumbing working-tree snapshots`

---

### Task 2: Checkpoint, replay and rewind storage

**Files:**
- Create: `cli/internal/sqlmigrate/sql/canvas/026_chat_checkpoints.sql`
- Create: `cli/internal/canvasstore/chat_checkpoints.go`
- Modify: `cli/internal/canvasstore/chat.go` (add `DeleteChatMessagesFrom`, `CopyChatMessagesUpTo`)
- Modify: `cli/internal/canvasstore/types.go` (`ACPSession`: `ReplayPending bool \`json:"replay_pending"\``)
- Modify: `cli/internal/canvasstore/acpsessions.go` (scan `replay_pending`; add setters)
- Test: `cli/internal/canvasstore/chat_checkpoints_test.go`

**Interfaces:**
- Produces:
  ```go
  type ChatCheckpoint struct {
      SessionID     string `json:"session_id"`
      UserMessageID string `json:"user_message_id"`
      RepoPath      string `json:"repo_path"`
      BeforeSHA     string `json:"before_sha"`
      AfterSHA      string `json:"after_sha"` // "" until the turn ends
      CreatedAt     string `json:"created_at"`
  }
  func PutChatCheckpointBefore(ctx context.Context, sessionID, userMessageID, repoPath, beforeSHA string) error
  func SetChatCheckpointAfter(ctx context.Context, sessionID, userMessageID, afterSHA string) error
  func GetChatCheckpoint(ctx context.Context, sessionID, userMessageID string) (ChatCheckpoint, bool, error)
  func ListChatCheckpoints(ctx context.Context, sessionID string) ([]ChatCheckpoint, error)
  // DeleteChatMessagesFrom deletes messageID and every later message (created_at, rowid order) plus their checkpoints.
  func DeleteChatMessagesFrom(ctx context.Context, sessionID, messageID string) (int, error)
  // CopyChatMessagesUpTo copies messages of from (up to and including the assistant reply that follows uptoID) into to, new ids, same order.
  func CopyChatMessagesUpTo(ctx context.Context, fromSessionID, toSessionID, uptoID string) (int, error)
  func SetACPSessionReplayPending(ctx context.Context, id string, pending bool) error
  func SetACPSessionProvider(ctx context.Context, id, provider, model string) (ACPSession, error) // also clears provider_session_id
  ```
  Migration: table `canvas_chat_checkpoints(session_id TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE, user_message_id TEXT NOT NULL, repo_path TEXT NOT NULL, before_sha TEXT NOT NULL, after_sha TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, PRIMARY KEY(session_id, user_message_id))` and `ALTER TABLE canvas_acp_sessions ADD COLUMN replay_pending INTEGER NOT NULL DEFAULT 0;`.

- [ ] **Step 1: Write the failing tests**
  - `TestCheckpointBeforeAfterRoundTrip`: Put → Get has `AfterSHA==""`; SetAfter → `AfterSHA=="b2"`.
  - `TestDeleteChatMessagesFromCutsTail`: messages u1,a1,u2,a2. `DeleteChatMessagesFrom(u2)` returns 2. The remaining ids are [u1 a1], and u2's checkpoint is gone while u1's stays.
  - `TestCopyChatMessagesUpToIncludesFollowingReply`: copy from u1 gives 2 messages (u1, a1) in the target with new ids and the same bodies.
  - `TestSetACPSessionProviderClearsProviderSession`: set provider id "p-1", then `SetACPSessionProvider(id,"claude","sonnet")` leaves `ProviderSessionID==""`, `Provider=="claude"`.
  - `TestReplayPendingRoundTrip`.

- [ ] **Step 2: Run to verify failure** — `go test ./internal/canvasstore/ -run 'Checkpoint|DeleteChatMessagesFrom|CopyChatMessages|SetACPSessionProvider|ReplayPending' -v` → FAIL.

- [ ] **Step 3: Implement** following `chat.go` conventions. Do the delete in one transaction: find the target's `(created_at, rowid)`, delete `>=` for the session, and delete checkpoints whose `user_message_id` is no longer present.

- [ ] **Step 4: Run tests** → PASS; full `go test ./internal/canvasstore/...` → PASS.

- [ ] **Step 5: Commit** — `feat(canvasstore): chat checkpoints, rewind and replay flags`

---

### Task 3: Snapshot every turn; turn changes and undo API

**Files:**
- Create: `cli/canvasapi/acp_chat_checkpoint.go`
- Modify: `cli/canvasapi/acp_chat_stream.go` (`StreamChatWithAttachments`: after `appendUserMessage` succeeds (line ~95, keep the returned `ChatMessage`), and once `liveEntry` resolves `entry.handle.RepoPath`, call `beginTurnCheckpoint`. In a `defer` registered right after, call `endTurnCheckpoint`, so it runs on success, error and cancel.)
- Modify: `cli/canvasapi/acp_chat.go` (`CloseChat`/delete path: `checkpoint.DropRefs(repo, "refs/fabrik/checkpoints/<sid>/")`, best-effort)
- Test: `cli/canvasapi/acp_chat_checkpoint_test.go`

**Interfaces:**
- Consumes: Task 1, Task 2.
- Produces:
  ```go
  type TurnChanges struct {
      Available bool                     `json:"available"` // false: no checkpoint (non-git) or turn still running
      Files     []checkpoint.ChangedFile `json:"files"`
      Diff      string                   `json:"diff"` // unified diff, capped at 400_000 bytes
      Truncated bool                     `json:"truncated"`
  }
  func beginTurnCheckpoint(ctx context.Context, sessionID, userMessageID, repo string) // best-effort, logs nothing to the stream
  func endTurnCheckpoint(ctx context.Context, sessionID, userMessageID, repo string)
  func GetTurnChanges(sessionID, userMessageID string) (TurnChanges, error)
  // UndoTurnFiles restores paths (nil = all changed) to the turn's before snapshot. Refused while a turn is active.
  func UndoTurnFiles(sessionID, userMessageID string, paths []string) ([]string, error)
  ```

- [ ] **Step 1: Write the failing tests** (git repo as the project `RepoPath`: create the board via `setupToolsTestBoard`, then `git init` + commit in the returned repo dir; scripted provider writes a file inside `onSend`)

  ```go
  func TestTurnRecordsBeforeAndAfterCheckpoint(t *testing.T) {
      // provider writes repo/new.txt="x" then replies "done"
      // after StreamChat: ChatHistory first user msg id = uid
      // GetTurnChanges(sid, uid): Available, Files == [{new.txt A 1 0}], Diff contains "+x"
  }
  func TestUndoTurnRestoresAllFiles(t *testing.T)   // UndoTurnFiles(sid, uid, nil) -> [new.txt]; file gone
  func TestUndoTurnSingleFile(t *testing.T)         // two files changed; undo one; other remains
  func TestTurnWithoutGitStoresNoCheckpoint(t *testing.T) // non-git repo: Available == false, no error
  func TestCancelledTurnStillRecordsAfter(t *testing.T)   // provider writes then blocks; InterruptChat; Available == true
  func TestUndoRefusedDuringTurn(t *testing.T)            // errors.Is(err, ErrTurnInFlight)
  ```

- [ ] **Step 2: Run to verify failure** — `cd cli && go test ./canvasapi/ -run 'Turn(Records|WithoutGit)|UndoTurn|CancelledTurnStill|UndoRefused' -v` → FAIL.

- [ ] **Step 3: Implement.** `begin` returns silently unless `checkpoint.Available(repo)` is true. Snapshot failures never fail the turn. `GetTurnChanges` uses `AfterSHA`. If that is empty and no turn is active (crash), take a fresh throw-away snapshot as `to`.

- [ ] **Step 4: Run tests** → PASS; `go test ./canvasapi/...` → PASS (ignore known flaky billing test).

- [ ] **Step 5: Commit** — `feat(chat): per-turn checkpoints with turn diff and undo`

---

### Task 4: Transcript replay

**Files:**
- Create: `cli/canvasapi/acp_chat_replay.go`
- Modify: `cli/canvasapi/acp_chat_stream.go` (before `sendChatToProvider`, line ~131: if `sess.ReplayPending`, prepend the preamble to the provider-bound message only. The persisted user message stays as typed. After a turn without error, call `SetACPSessionReplayPending(sid,false)`.)
- Test: `cli/canvasapi/acp_chat_replay_test.go`

**Interfaces:**
- Produces:
  ```go
  const replayMaxMessages, replayMaxPerMessage, replayMaxTotal = 30, 2000, 24000
  // BuildReplayPreamble renders prior messages (oldest→newest, excluding the current user message) as
  // "<header>\n\n[user] …\n\n[assistant] …\n\n---\n\n" within the budget; "" when msgs is empty.
  func BuildReplayPreamble(msgs []canvasstore.ChatMessage) string
  ```

- [ ] **Step 1: Write the failing tests**
  - `TestReplayPreambleEmpty`: nil → `""`.
  - `TestReplayPreambleFormat`: [user "hi", assistant "yo"] → starts with the verbatim header and contains `[user] hi` before `[assistant] yo`.
  - `TestReplayPreambleBudget`: 200 messages of 3,000 chars give `len ≤ 24000`, each body cut to ≤ 2,000 chars with suffix `…`, and the last rendered message is message #199.
  - `TestReplayPendingPrefixesProviderMessageOnce`: set `ReplayPending`, send "next". The scripted provider receives a `userMsg` that starts with the header and ends with `next`. The second send receives exactly `next`, and the persisted user body is `next`.

- [ ] **Step 2: Run to verify failure** → FAIL.
- [ ] **Step 3: Implement.** Keep the newest messages that fit, then render them oldest-first.
- [ ] **Step 4: Run tests** → PASS.
- [ ] **Step 5: Commit** — `feat(chat): transcript replay after session reset`

---

### Task 5: Rewind, fork, provider switch (`canvasapi`)

**Files:**
- Create: `cli/canvasapi/acp_chat_rewind.go`
- Test: `cli/canvasapi/acp_chat_rewind_test.go`

**Interfaces:**
- Consumes: Tasks 2–4.
- Produces:
  ```go
  type RewindResult struct {
      Session         ACPSession `json:"session"`
      Body            string     `json:"body"`             // the removed user message, for the composer
      AttachmentsJSON string     `json:"attachments_json"`
      RestoredPaths   []string   `json:"restored_paths"`
  }
  // RewindChat removes userMessageID and everything after it. restoreFiles restores that turn's before snapshot
  // (when one exists). Resets the provider session (defaultChatStore.delete + provider id "") and sets replay_pending.
  func RewindChat(sessionID, userMessageID string, restoreFiles bool) (RewindResult, error)
  func ForkChat(sessionID, messageID string) (ACPSession, error)        // title "Fork: <title>", replay_pending
  func SetChatProvider(sessionID, provider, model string) (ACPSession, error) // NormalizeProvider; refuses during a turn
  ```
  All three return `ErrTurnInFlight` while `GetActiveChatTurn(sid).Active`. `RewindChat` on a non-user message returns `fabrik: rewind target must be a user message`.

- [ ] **Step 1: Write the failing tests**
  - `TestRewindChatCutsHistoryAndReturnsBody`: two turns, rewind to u2 without restore. History == [u1 a1], `Body=="second"`, `Session.ReplayPending`, `ProviderSessionID==""`.
  - `TestRewindChatRestoresFiles`: turn 2 wrote `f.txt`. Rewind with restore gives `RestoredPaths==[f.txt]`, and the file is gone.
  - `TestRewindRefusedDuringTurn`.
  - `TestRewindRejectsAssistantMessage`.
  - `TestForkChatCopiesUpToTurn`: fork at u1 gives a new id with history [u1 a1], the title prefix `Fork: `, the same provider/model/agent/access mode, and `ReplayPending`.
  - `TestSetChatProviderResetsSession`: switch to `claude` gives `Provider=="claude"`, `ReplayPending`, and the live entry is gone (`defaultChatStore.get` false).

- [ ] **Step 2: Run to verify failure** → FAIL.
- [ ] **Step 3: Implement.** Fork reuses `CreateACPSessionWithOptions` with the source's options, then `CopyChatMessagesUpTo`.
- [ ] **Step 4: Run tests** → PASS.
- [ ] **Step 5: Commit** — `feat(chat): rewind, fork and provider switch`

---

### Task 6: GUI RPCs

**Files:**
- Create: `gui/rpc_chat_rewind.go`
- Generated: bindings, `services.gen.ts`, `remote_access_gen.go`, `remote_pathargs_gen.go`
- Modify: `gui/remote_access_overrides.go` (only if the generated caps differ from those listed below)
- Test: `gui/rpc_chat_rewind_test.go`

**Interfaces:**
- Produces:
  ```go
  func (s *ChatService) TurnChanges(sessionID, userMessageID string) (*canvasapi.TurnChanges, error)          // view
  func (s *ChatService) UndoTurn(sessionID, userMessageID string, pathsJSON string) ([]string, error)         // edit; pathsJSON "" or "[]" = all
  func (s *ChatService) Rewind(sessionID, userMessageID string, restoreFiles bool) (*canvasapi.RewindResult, error) // edit
  func (s *ChatService) Fork(sessionID, messageID string) (*CanvasACPSession, error)                        // chat
  func (s *ChatService) SetProvider(sessionID, provider, model string) (*CanvasACPSession, error)           // chat
  ```
  `UndoTurn` and `Rewind` emit `HomeEventChanged{Namespaces: ["*"]}` after files change, so open file views refresh (same event `SendStreamWithAttachments` uses for home exec tools).

- [ ] **Step 1: Write the failing test** `TestChatServiceRewindRoundTrip`: through `ChatService`, run a turn, then `Rewind(…, false)`. `Body` matches, and `History` is shorter by 2.
- [ ] **Step 2: Run to verify failure** → FAIL.
- [ ] **Step 3: Implement + codegen** (Global Constraints). Check the caps against the comments above.
- [ ] **Step 4: Run** `cd gui && go test ./... && go vet ./...` → PASS.
- [ ] **Step 5: Commit** — `feat(gui): rewind, fork, undo-turn and provider RPCs`

---

### Task 7: Message ids on stream events and assistant turns

**Files:**
- Modify: `gui/frontend/src/components/agent-stream/stream-console-helpers.ts` (`AgentStreamEvent`, line ~24: add `readonly messageId?: string`)
- Modify: `gui/frontend/src/features/chats/canvas-chat-text.ts` (history mapping, line ~108: set `messageId: message.id` on the body event and on activity-derived events)
- Modify: `gui/frontend/src/components/agent-stream/stream-coalescer/types.ts` (`AssistantTurn`: add `readonly userMessageId?: string`)
- Modify: `gui/frontend/src/components/agent-stream/stream-coalescer/index.ts` (when building an assistant turn, set `userMessageId` from the most recent preceding event with `role === 'user'`)
- Test: extend `gui/frontend/src/features/chats/canvas-chat-text.test.ts` and `gui/frontend/src/components/agent-stream/stream-coalescer.test.ts`

- [ ] **Step 1: Failing tests**: a history user message `{id:'m1',role:'user'}` maps to an event with `messageId === 'm1'`. Coalescing [user(m1), assistant text] gives an `AssistantTurn` with `userMessageId === 'm1'`. A live user event without `messageId` gives `userMessageId === undefined`.
- [ ] **Step 2: Run** `bun test src/features/chats/canvas-chat-text.test.ts src/components/agent-stream/stream-coalescer.test.ts` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run tests + typecheck** → PASS.
- [ ] **Step 5: Commit** — `feat(chat-ui): carry message ids through the stream`

---

### Task 8: Changes card and turn review dialog

**Files:**
- Modify: `gui/frontend/src/lib/api/canvas-chat.ts` + mock (wrappers for `TurnChanges`, `UndoTurn`, `Rewind`, `Fork`, `SetProvider`)
- Create: `gui/frontend/src/components/agent-stream/turn-changes-card.tsx`
- Create: `gui/frontend/src/features/chats/turn-review-dialog.tsx`
- Modify: `gui/frontend/src/components/agent-stream/assistant-turn-parts.tsx` (`AssistantTurnParts`, line 247: render `TurnChangesCard` after the parts when `!turn.isLive && turn.userMessageId`)
- Modify: `gui/frontend/src/components/agent-stream/agent-stream-console.tsx` (new optional prop `onReviewTurn?: (userMessageId: string) => void`, passed down)
- Test: `turn-changes-card.test.tsx`, `turn-review-dialog.test.tsx`

**Interfaces:**
- Consumes: `api.canvasChatTurnChanges(sessionID, userMessageID)`, `api.canvasChatUndoTurn(sessionID, userMessageID, paths: readonly string[])`, existing `api.gitApplyPatch(repo, patch, cached=false, reverse=true)`, `parseUnifiedDiff` / `buildHunkPatch` from `features/overview/git/git-hunks.ts`, and `DiffInspector` (`diff` prop, `defaultScope="job"`, `hasJob`).
- Produces:
  ```ts
  export interface TurnChangesCardProps {
    readonly sessionId: string;
    readonly userMessageId: string;
    readonly onReview: (userMessageId: string) => void;
  }
  export function TurnChangesCard(props: TurnChangesCardProps): JSX.Element // renders nothing when !available or files empty
  export interface TurnReviewDialogProps {
    readonly open: boolean;
    readonly sessionId: string;
    readonly userMessageId: string;
    readonly repoPath: string;
    readonly onClose: () => void;
  }
  export function TurnReviewDialog(props: TurnReviewDialogProps): JSX.Element
  ```

- [ ] **Step 1: Failing tests** (mock api):
  - The card shows `2 files changed`, `+3 −1`, and buttons `Review changes` and `Undo turn`. It renders nothing when `available:false`.
  - `Undo turn` opens a confirm listing both paths plus the text `Edits you made during this turn are reverted too.` Confirm calls `canvasChatUndoTurn(sid, uid, [])`.
  - In the dialog, each file row has `Keep` (collapses the row) and `Undo file` (calls `canvasChatUndoTurn(sid, uid, [path])`). Each hunk has `Reject hunk`, which calls `gitApplyPatch(repo, buildHunkPatch(file,hunk), false, true)`. On a reverse-apply error, a toast reads `Hunk changed since this turn — undo the file instead`.
- [ ] **Step 2: Run to verify failure** → FAIL.
- [ ] **Step 3: Implement.** Use `Dialog` / `GlassSheet` primitives from `components/ui`. The dialog reuses `DiffFullscreenDialog`'s layout. Re-fetch `TurnChanges` after every undo.
- [ ] **Step 4: Tests + all frontend gates** → PASS.
- [ ] **Step 5: Commit** — `feat(chat-ui): per-turn changes card with keep/undo review`

---

### Task 9: Edit, rewind, retry, fork actions and provider switch UI

**Files:**
- Create: `gui/frontend/src/features/chats/rewind-dialog.tsx`
- Modify: `gui/frontend/src/components/agent-stream/stream-display-rows.tsx` (`CenteredUserTurnBubble`, line 250: next to the copy button, show `Edit`, `Rewind to here`, `Fork from here` when `event.messageId` is set. Add the same items to `StreamMessageContextMenu`.)
- Modify: `gui/frontend/src/components/agent-stream/stream-message-context-menu.tsx` (optional `extraItems` prop)
- Modify: `gui/frontend/src/components/agent-stream/assistant-turn-parts.tsx` (`Retry` and `Fork from here` buttons in the turn footer next to `CopyTurnFooterButton`, line 65)
- Modify: `gui/frontend/src/features/chats/use-chat-pane-actions.ts` (handlers `handleEditMessage`, `handleRewind`, `handleRetry`, `handleFork`)
- Modify: `gui/frontend/src/features/chats/chat-center-pane.tsx` (line 471: `providerLocked={sending()}` instead of `sessionId !== null`. Provider change on an existing session calls `api.canvasChatSetProvider`.)
- Test: `rewind-dialog.test.tsx`, extend `use-chat-pane-actions` / `chats-view.test.tsx`

**Interfaces:**
- Produces:
  ```ts
  export interface RewindDialogProps {
    readonly open: boolean;
    readonly mode: 'edit' | 'rewind' | 'retry';
    readonly initialText: string;      // edit: editable textarea; others: read-only preview
    readonly hasCheckpoint: boolean;   // shows "Also restore files" checkbox (default checked)
    readonly onConfirm: (text: string, restoreFiles: boolean) => void;
    readonly onClose: () => void;
  }
  export function RewindDialog(props: RewindDialogProps): JSX.Element
  ```
  Handler behaviour:
  - edit: `Rewind(uid, restore)`, then `sendMessage(text)`
  - rewind: `Rewind(uid, restore)`, then put `Body` into the draft (and attachments from `attachments_json`)
  - retry: `Rewind(turn.userMessageId, restore)`, then `sendMessage(result.body)`
  - fork: `Fork(sid, messageId)`, then select the new session in the thread list

  After every rewind, reload history. All actions are disabled while `sending()`.

- [ ] **Step 1: Failing tests**:
  - The dialog hides the checkbox when `hasCheckpoint=false`.
  - Edit mode confirm passes the edited text.
  - The edit handler calls `canvasChatRewind(sid,'m2',true)` then `canvasChatSendStream(sid,'new text')`, in that order.
  - The rewind handler sets the draft to the returned body.
  - The fork handler selects the returned session id.
  - The provider picker is enabled on an existing idle session, and changing it calls `canvasChatSetProvider`.
- [ ] **Step 2: Run to verify failure** → FAIL.
- [ ] **Step 3: Implement.** `hasCheckpoint` comes from `canvasChatTurnChanges(sid, uid).available`, fetched when the dialog opens.
- [ ] **Step 4: Tests + all gates** → PASS.
- [ ] **Step 5: Manual check** (`task dev`, git-backed project):
  - Agent edits two files. The Changes card appears; Review → Reject one hunk, Undo one file; Undo turn on the next turn.
  - Edit an earlier message and confirm the files roll back and the new answer knows the earlier context.
  - Fork, then switch provider in the fork and ask "what did we decide?". The answer uses the replayed transcript.
- [ ] **Step 6: Commit** — `feat(chat-ui): edit, rewind, retry, fork and provider switch`
