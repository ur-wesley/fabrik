# Chat Parity 3: Worktree Threads, Ship from Chat, Honest Access Modes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A thread can run on its own git worktree and branch. Commit, push and PR creation happen from the chat header. The access-mode picker only offers modes the selected provider can really honour.

**Architecture:** A small `cli/internal/gitwt` package holds the worktree lifecycle for chat threads (create / dirty / merge / remove). Sessions gain `worktree_*` columns. `hydrateHandle` points the agent at the worktree when one is set. Shipping reuses `gui/internal/gitdiff` (commit, push, AI commit message) and adds `gh pr create`. Access honesty is a capability function in `canvasacp`, mirrored by a static table in the frontend.

**Tech Stack:** Go + git + GitHub CLI (`gh`), SQLite, Wails v3, SolidJS/TS.

**Spec:** `.fabrik/specs/chat-parity.md` (R3.1–R3.6)

## Global Constraints

- Gates, codegen and commit rules: as in Plan 1 (`chat-parity-1-queue-plan.md`, Global Constraints).
- Migration number: next free one (this plan assumes `027`).
- Worktree location: `<repo>/.fabrik/worktrees/chat-<sessionID>`. Branch: `fabrik/chat-<slug>-<first 8 chars of sessionID>`. `slug` = lowercased session title, non `[a-z0-9-]` → `-`, trimmed, max 32 chars, fallback `thread`.
- git commands: hidden-window helper as in `cli/internal/scheduler/worktree.go:137` (`gitCmd`). `gh` the same way, with a 60 s timeout.
- Access-mode tooltip copy, verbatim: `Not supported by <Provider> — use Auto or Read-only`. Provider labels: `Cursor`, `Antigravity`.
- Do not change the scheduler's job worktrees (`cli/internal/scheduler/worktree.go`).

## Review Focus

1. **Deleting a thread whose worktree has uncommitted work** never loses it silently: `Close` refuses unless `force`. Test: `TestCloseChatRefusesDirtyWorktree` (Task 2).
2. **Merge with a dirty base checkout** (the user's main working tree has edits) is refused with a clear message, not a half-merge. Test: `TestMergeRefusesDirtyBase` (Task 1).
3. **Project without git / without HEAD** + "Isolated" requested: thread creation fails with `fabrik: isolated threads need a git repository with at least one commit`. No session row is left behind. Test: `TestStartIsolatedChatNonGitFails` (Task 2).
4. **`gh` missing or logged out**: Create PR is disabled with the reason, and no crash. Test: `TestGitHubStatusReportsMissingGh` (Task 4).
5. **Stored `ask` on a Cursor session** (created before this change) runs as Auto and the picker shows Auto. Tests: `TestEffectiveAccessModeCursorAskIsAuto` (Task 6), `access-mode-popover` "shows effective mode" (Task 7).

---

### Task 1: `gitwt` worktree package

**Files:**
- Create: `cli/internal/gitwt/gitwt.go`
- Test: `cli/internal/gitwt/gitwt_test.go`

**Interfaces:**
- Produces:
  ```go
  var ErrNotGit = errors.New("fabrik: isolated threads need a git repository with at least one commit")
  type Info struct {
      Path   string `json:"path"`
      Branch string `json:"branch"`
      Base   string `json:"base"`   // branch checked out in the main repo at creation time
      Dirty  bool   `json:"dirty"`
      Ahead  int    `json:"ahead"`  // commits on Branch not on Base
  }
  func Create(ctx context.Context, repo, path, branch string) (Info, error) // git worktree add -b branch path HEAD
  func Status(ctx context.Context, repo string, info Info) (Info, error)    // refreshes Dirty/Ahead
  func Merge(ctx context.Context, repo string, info Info) (string, error)   // in repo: refuses dirty worktree or dirty repo; `git merge --no-edit <branch>`; returns merge summary
  func Remove(ctx context.Context, repo string, info Info, force bool) error // refuses dirty unless force; removes worktree, keeps branch if Ahead>0
  func BranchSlug(title, sessionID string) string
  ```

- [ ] **Step 1: Failing tests** (git temp repo with one commit; skip if git missing)
  - `TestCreateAndStatus`: after Create, `Info.Base=="main"` (or whatever `git branch --show-current` reported) and the path exists. Writing a file in the worktree makes `Status.Dirty==true`. Committing it there gives `Ahead==1`, `Dirty==false`.
  - `TestMergeFastForwards`: commit in the worktree, then Merge. The main repo has the file and HEAD contains the commit.
  - `TestMergeRefusesDirtyBase`: an uncommitted edit in the main repo makes Merge return an error containing `main working tree has uncommitted changes`.
  - `TestMergeRefusesDirtyWorktree`.
  - `TestRemoveRefusesDirtyUnlessForced`: Remove(force=false) errors. Remove(force=true) succeeds and the path is gone.
  - `TestRemoveKeepsBranchWithCommits`: `git branch --list <branch>` is non-empty after Remove.
  - `TestBranchSlug`: `BranchSlug("Add dark mode!!", "abcdef1234")=="fabrik/chat-add-dark-mode-abcdef12"`. `BranchSlug("", "abcdef1234")=="fabrik/chat-thread-abcdef12"`.
- [ ] **Step 2: Run** `cd cli && go test ./internal/gitwt/ -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run tests + vet** → PASS.
- [ ] **Step 5: Commit** — `feat(gitwt): worktree lifecycle for chat threads`

---

### Task 2: Isolated sessions in store and `canvasapi`

**Files:**
- Create: `cli/internal/sqlmigrate/sql/canvas/027_chat_worktree.sql` (`ALTER TABLE canvas_acp_sessions ADD COLUMN worktree_path TEXT NOT NULL DEFAULT ''`, same for `worktree_branch`, `worktree_base`)
- Modify: `cli/internal/canvasstore/types.go` (`ACPSession`: `WorktreePath`, `WorktreeBranch`, `WorktreeBase string`, json `worktree_path` etc.), `acpsessions.go` (scan + `SetACPSessionWorktree(ctx, id, path, branch, base string) error`)
- Modify: `cli/canvasapi/acp_chat.go` (`StartChatOptions` line 233: add `Isolated bool \`json:"isolated,omitempty"\``. `StartChatWithOptions`: after the row is created, if `Isolated`, resolve the project repo, `gitwt.Create`, then `SetACPSessionWorktree`. On failure, delete the row and return the error. `CloseChat` line 403: new signature below.)
- Modify: `cli/canvasapi/acp_context.go` (`hydrateHandle` line 43: when `sess.WorktreePath != ""`, `handle.RepoPath = sess.WorktreePath`)
- Create: `cli/canvasapi/acp_chat_worktree.go`
- Test: `cli/canvasapi/acp_chat_worktree_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces:
  ```go
  type ChatWorkspace struct {
      WorkDir  string      `json:"work_dir"`  // worktree path when isolated, else project repo path
      Isolated bool        `json:"isolated"`
      Worktree *gitwt.Info `json:"worktree,omitempty"`
  }
  func GetChatWorkspace(sessionID string) (ChatWorkspace, error)
  func MergeChatWorktree(sessionID string) (string, error)
  func RemoveChatWorktree(sessionID string, force bool) error // clears worktree_* columns on success
  // CloseChatWithOptions replaces the body of CloseChat; CloseChat(id) keeps calling it with force=false.
  func CloseChatWithOptions(sessionID string, force bool) (ACPSession, error)
  var ErrWorktreeDirty = errors.New("fabrik: thread worktree has uncommitted changes")
  ```
  Archiving (`ArchiveChat`) never touches the worktree.

- [ ] **Step 1: Failing tests** (board whose project `RepoPath` is a git repo with one commit):
  - `TestStartIsolatedChatCreatesWorktree`: `StartChatWithOptions(..., StartChatOptions{Isolated:true})` gives a session whose `WorktreePath` ends with `.fabrik/worktrees/chat-<id>` and exists. The scripted provider's `handle.RepoPath` equals that path.
  - `TestStartIsolatedChatNonGitFails`: non-git repo returns an error, and `ListACPSessions(board)` is unchanged.
  - `TestCloseChatRefusesDirtyWorktree`: write a file in the worktree; `CloseChat` gives `errors.Is(err, ErrWorktreeDirty)`; `CloseChatWithOptions(id,true)` succeeds and the worktree is removed.
  - `TestArchiveKeepsWorktree`.
  - `TestGetChatWorkspaceNonIsolated`: `WorkDir == project repo`, `Isolated == false`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./canvasapi/... ./internal/canvasstore/...` → PASS.
- [ ] **Step 5: Commit** — `feat(chat): isolated worktree threads`

---

### Task 3: Worktree RPCs and UI (new-thread toggle, branch chip)

**Files:**
- Modify: `gui/rpc_chat.go` (`StartWithToolsOptions` line 135: add trailing `isolated bool` param and pass it. `Close(sessionID)` → `Close(sessionID string, force bool)`.)
- Create: `gui/rpc_chat_worktree.go`:
  ```go
  func (s *ChatService) Workspace(sessionID string) (*canvasapi.ChatWorkspace, error) // view
  func (s *ChatService) MergeWorktree(sessionID string) (string, error)              // edit
  func (s *ChatService) RemoveWorktree(sessionID string, force bool) error           // edit
  ```
- Generated: bindings / `services.gen.ts` / remote access tables
- Modify: `gui/frontend/src/lib/api/canvas-chat.ts` + mock (new wrappers `canvasChatWorkspace(sessionID)`, `canvasChatMergeWorktree(sessionID)`, `canvasChatRemoveWorktree(sessionID, force)`; extend the start and close wrappers with the new params, default `false`)
- Modify: the new-thread entry point that calls `StartWithToolsOptions` (find with `grep -rn "StartWithToolsOptions" gui/frontend/src/lib/api`, then its caller in `features/chats/use-chats-threads.ts`). Add an "Isolated (worktree)" toggle to the new-thread menu in `chat-thread-list-header.tsx`.
- Create: `gui/frontend/src/features/chats/chat-branch-chip.tsx`
- Modify: `gui/frontend/src/features/chats/chat-center-header.tsx` (render the chip after the title, line ~146)
- Modify: thread delete flow (`chat-thread-row.tsx` / `use-chats-threads.ts`): on `ErrWorktreeDirty`, show a confirm `This thread's worktree has uncommitted changes. Delete anyway?`, then call close with `force=true`
- Test: `gui/rpc_chat_worktree_test.go`, `chat-branch-chip.test.tsx`, extend `use-chats-threads.test.tsx`

**Interfaces:**
- Produces:
  ```ts
  export interface ChatBranchChipProps {
    readonly workspace: CanvasChatWorkspace | null; // renders nothing unless isolated
    readonly onOpenFolder: () => void;
    readonly onMerge: () => void;
    readonly onRemove: () => void;
  }
  export function ChatBranchChip(props: ChatBranchChipProps): JSX.Element
  ```

- [ ] **Step 1: Failing tests**:
  - The chip shows the branch name and `↑2` when `ahead=2`, plus a dot with `aria-label="Uncommitted changes"` when dirty.
  - The menu items are `Open folder`, `Merge into main`, `Remove worktree`. Merge is disabled with tooltip `Commit or discard changes first` when dirty.
  - Deleting a dirty isolated thread asks for confirmation and then calls close with force.
  - Go: `TestChatServiceStartIsolated` round-trip.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement + codegen.** Open folder uses the existing `actions.revealFileInExplorer(path)`.
- [ ] **Step 4: Gates** → PASS.
- [ ] **Step 5: Commit** — `feat(chat-ui): isolated threads and branch chip`

---

### Task 4: `gh` integration in `gitdiff`

**Files:**
- Create: `gui/internal/gitdiff/github.go`
- Modify: `gui/rpc_git_workbench.go` (two new `GitService` methods)
- Generated: bindings, `services.gen.ts`, remote access tables
- Modify: `gui/frontend/src/lib/api/git.ts` + mock (`gitGitHubStatus(repo): ResultAsync<GitHubStatus, Error>`, `gitCreatePullRequest(repo, input: PullRequestInput): ResultAsync<string, Error>`; the wrapper JSON-encodes `input`)
- Test: `gui/internal/gitdiff/github_test.go`

**Interfaces:**
- Produces:
  ```go
  type GitHubStatus struct {
      Available bool   `json:"available"`
      Reason    string `json:"reason,omitempty"` // "GitHub CLI (gh) is not installed" | "Run `gh auth login` to create pull requests" | "No GitHub remote"
  }
  type PullRequestInput struct {
      Title string `json:"title"`
      Body  string `json:"body"`
      Base  string `json:"base"` // "" = repo default
      Draft bool   `json:"draft"`
  }
  func (s *Service) GitHubStatus(ctx context.Context, repo string) GitHubStatus
  func (s *Service) CreatePullRequest(ctx context.Context, repo string, in PullRequestInput) (string, error) // pushes current branch with -u first if it has no upstream; returns PR URL
  func (s *GitService) GitHubStatus(repoPath string) (*gitdiff.GitHubStatus, error)                 // view
  func (s *GitService) CreatePullRequest(repoPath, inputJSON string) (string, error)               // edit
  ```
  Use an injectable runner (`lookPath`, `run`) on `Service` for tests, matching how `exec.go` in this package already runs git.

- [ ] **Step 1: Failing tests** (fake runner):
  - `TestGitHubStatusReportsMissingGh`: lookPath error gives `Available=false` and the first Reason string above.
  - `TestGitHubStatusNotAuthed`: `gh auth status` exit 1 gives the second Reason.
  - `TestCreatePullRequestArgs`: the recorded args are `gh pr create --title T --body B --base main --draft`, run in the repo dir, and the last stdout line is returned as the URL.
  - `TestCreatePullRequestPushesWhenNoUpstream`: `git rev-parse @{u}` fails, so `git push -u origin <branch>` runs before `gh`.
- [ ] **Step 2: Run** `cd gui && go test ./internal/gitdiff/ -run 'GitHub|PullRequest' -v` → FAIL.
- [ ] **Step 3: Implement + RPCs + codegen.**
- [ ] **Step 4: Gates** → PASS.
- [ ] **Step 5: Commit** — `feat(git): GitHub CLI status and pull request creation`

---

### Task 5: Ship menu in the chat header

**Files:**
- Create: `gui/frontend/src/features/chats/chat-ship-menu.tsx`
- Create: `gui/frontend/src/features/chats/chat-commit-dialog.tsx`
- Create: `gui/frontend/src/features/chats/chat-pr-dialog.tsx`
- Create: `cli/canvasapi/acp_chat_note.go` with `func AppendChatNote(sessionID, body string) (ChatMessage, error)` (role `assistant`, body as given), plus `gui` RPC `func (s *ChatService) AppendNote(sessionID, body string) error` (chat cap) + codegen
- Modify: `gui/frontend/src/features/chats/chat-center-header.tsx` (Ship menu button next to Stop, line ~296)
- Test: `chat-ship-menu.test.tsx`, `chat-pr-dialog.test.tsx`, `cli/canvasapi/acp_chat_note_test.go`

**Interfaces:**
- Consumes: `api.canvasChatWorkspace(sid)` (Task 3) for `work_dir`. Existing `api.gitCommit(repo, msg, false)`, `api.gitPush(repo, false)`, `api.gitGenerateCommitMessage(repo, provider, model)`, `api.gitRepoStatus(repo)`. Task 4 `api.gitGitHubStatus(repo)`, `api.gitCreatePullRequest(repo, input)`.
- Produces:
  ```ts
  export interface ChatShipMenuProps {
    readonly sessionId: string;
    readonly provider: string;
    readonly model: string;
    readonly threadTitle: string;
    readonly planMarkdown: string | null; // from the context sidebar Plan tab data, if any
  }
  export function ChatShipMenu(props: ChatShipMenuProps): JSX.Element
  ```
  Behaviour:
  - Commit… opens a dialog prefilled from `GenerateCommitMessage` (a spinner while it loads, editable) and commits all changes in `work_dir`. Disabled when `RepoStatus` shows no changes.
  - Push runs `gitPush`.
  - Create PR… opens a dialog prefilled with title = thread title and body = plan markdown (or empty), plus a Draft toggle. On success it calls `AppendNote(sid, "Pull request opened: <url>")` and opens the URL.

- [ ] **Step 1: Failing tests**:
  - Menu items `Commit…`, `Push`, `Create PR…`. `Create PR…` is disabled with the `reason` tooltip when GitHubStatus is unavailable.
  - The commit dialog calls `gitCommit(workDir, editedMessage, false)`.
  - The PR dialog submits `{title, body, base:'', draft:true}` and then `canvasChatAppendNote(sid, 'Pull request opened: https://x/pr/1')`.
  - Go: `AppendChatNote` adds an assistant message visible in `ChatHistory`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Gates** → PASS.
- [ ] **Step 5: Manual check:** isolated thread → agent edits → Commit (AI message) → Create PR (draft). The PR URL appears in the thread. The branch chip shows `↑1` before the merge.
- [ ] **Step 6: Commit** — `feat(chat-ui): ship menu with commit, push and pull request`

---

### Task 6: Provider access capabilities (backend)

**Files:**
- Modify: `cli/internal/canvasacp/provider.go` (next to `SupportsAutoAccess`, line 35)
- Modify: `cli/internal/canvasacp/cursor_args.go` (`cursorAccessFlags`, line 24) and `antigravity_args.go` (`antigravityAccessFlags`, line 23): normalize through `EffectiveAccessMode` before the switch
- Test: `cli/internal/canvasacp/access_mode_test.go`

**Interfaces:**
- Produces:
  ```go
  // SupportsInteractivePermissions reports whether the adapter implements InteractiveProvider.ReplyPermission end to end.
  func SupportsInteractivePermissions(p Provider) bool // claude, opencode: true; cursor, antigravity: false
  // EffectiveAccessMode maps a requested mode to what the provider will actually run.
  // "ask" on a provider without interactive permissions → "auto"; empty → "full"; "readonly" → "read-only".
  func EffectiveAccessMode(p Provider, requested string) string
  ```

- [ ] **Step 1: Failing tests**:
  - Table test `TestEffectiveAccessModeCursorAskIsAuto` covering all 4 providers × {"", "ask", "auto", "full", "read-only", "readonly"}.
  - `TestCursorAskRunsAsAutoReview`: `cursorAccessFlags("general","ask")` equals `[]string{"--auto-review"}` (unchanged).
  - `TestAntigravityAskRunsAsAuto`: `antigravityAccessFlags("general","ask")` equals `[]string{"--mode","auto"}`. This was `nil` before and is the behavior change.
- [ ] **Step 2: Run** `go test ./internal/canvasacp/ -run 'AccessMode|AskRuns' -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/canvasacp/...` → PASS.
- [ ] **Step 5: Commit** — `fix(acp): ask mode only where providers support permission prompts`

---

### Task 7: Honest access-mode picker (frontend)

**Files:**
- Modify: `gui/frontend/src/types/canvas/acp-chat.ts` (after `CANVAS_ACCESS_MODES`, line 211)
- Modify: `gui/frontend/src/features/chats/access-mode-popover.tsx` (new `provider` prop; disable unsupported segments; show the effective mode)
- Modify: `gui/frontend/src/features/chats/chat-composer.tsx` (line 348: pass `provider={props.provider}`)
- Test: `gui/frontend/src/features/chats/access-mode-popover.test.tsx`, `gui/frontend/src/types/canvas/acp-chat.test.ts`

**Interfaces:**
- Produces:
  ```ts
  export function providerSupportsAsk(provider: string): boolean; // 'claude' | 'opencode' → true
  export function effectiveAccessMode(provider: string, mode: CanvasAccessMode): CanvasAccessMode; // mirrors Task 6
  export function unsupportedAccessReason(provider: string, mode: CanvasAccessMode): string | null;
  // 'cursor','ask' → 'Not supported by Cursor — use Auto or Read-only'
  ```

- [ ] **Step 1: Failing tests**:
  - The helper table mirrors the Go table test.
  - The popover with `provider="cursor"` and `accessMode="ask"` has its trigger icon matching Auto (`i-mdi-shield-check-outline`). The Ask segment is disabled and its tooltip is the verbatim copy.
  - With `provider="claude"`, all four segments are enabled.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Gates** → PASS.
- [ ] **Step 5: Commit** — `fix(chat-ui): access picker reflects provider capabilities`
