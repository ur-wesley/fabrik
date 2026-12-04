# Chat Parity 4: Chat as Home, Rich Mentions, Repo Commands, Todo Checklist Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make Chats the place you start. Let `@` pull in Fabrik's own data (issues, memory, code symbols, diff, URLs). Expose repo slash commands and skills in `/`. Show the agent's todo list live in the chat.

**Architecture:** The default screen and nav order change in the frontend. Mention and slash-command *expansion* happens in the backend at send time, next to where `ScopeContext` is rebuilt per turn, so it works for queued turns (Plan 1) and remote clients. The persisted user message stays as typed. Todo lists are normalized in the shared stream decoders into one new `todos` patch event.

**Tech Stack:** Go, SolidJS/TS, Wails v3, `bun:test`, testify.

**Spec:** `.fabrik/specs/chat-parity.md` (R4.1–R4.4)

## Global Constraints

- Gates, codegen and commit rules: as in Plan 1 (`chat-parity-1-queue-plan.md`, Global Constraints).
- Expansion caps: each mention block ≤ 4,000 chars except `@diff` ≤ 20,000. Total expansion per turn ≤ 32,000 (later mentions get a one-line `[skipped: context budget]` note). Unknown id → `[@issue:<id> not found]` (same shape for each kind), never an error.
- Expansion block format, verbatim header per item: `### Referenced <kind>: <id>`. Blocks are appended to `entry.handle.ScopeContext` for that turn only.
- Repo command sources, in priority order: `.claude/commands/*.md`, `.cursor/commands/*.md`, `.opencode/command/*.md`, then Fabrik skills (`tmpl.List("skills")`, as used by `cli/cmd/fabrik/list.go:65`). The name is the file stem, lowercased. Built-in ids from `SLASH_COMMANDS` always win.
- Todo statuses: `pending | in_progress | completed` (map OpenCode `cancelled` → `completed` with `cancelled: true`).

## Review Focus

1. **A message that only looks like a mention** (an email address `me@issue.com`, or `@issue:` with no id) is left alone. Test: `TestExpandMentionsIgnoresEmailsAndEmptyIds` (Task 2).
2. **Graph not indexed** (`.fabrik/graph.db` missing) gives `@symbol:X` → `[@symbol:X not found — graph not indexed]`, and the turn still runs. Test: `TestExpandSymbolWithoutGraph` (Task 2).
3. **A repo command with the same name as a built-in** (`/plan`) never shadows the built-in. Test: `TestListChatCommandsDropsBuiltinClashes` (Task 4) + frontend merge test (Task 5).
4. **A huge command file or huge diff** stays within caps. Tests: `TestExpandDiffCapped` (Task 2), `TestExpandCommandStripsFrontmatterAndCaps` (Task 4).
5. **Todo updates arriving after the turn ends** (late SSE) don't reopen a finished checklist. Test: `applyTodosEvent ignores events for a finished turn` (Task 7).

---

### Task 1: Chats as the home screen

**Files:**
- Modify: `gui/frontend/src/core/constants.ts:99` (`DEFAULT_SCREEN: Screen = 'chats'`)
- Modify: `gui/frontend/src/features/workspace/header-bar.tsx:161` (`primaryNav`: move `chats` to index 0, `overview` to index 1, rest unchanged)
- Modify: `gui/frontend/src/components/command-palette/palette-filters.ts:22` (put the Chats entry first)
- Test: extend `gui/frontend/src/features/workspace/header-bar.test.tsx`; update any test asserting `DEFAULT_SCREEN === 'overview'` (`grep -rn "DEFAULT_SCREEN\|'overview'" src --include=*.test.*`)

- [ ] **Step 1: Failing test**: the first primary nav button has the accessible name `Chats`, and `DEFAULT_SCREEN === 'chats'`.
- [ ] **Step 2: Run** `bun test src/features/workspace/header-bar.test.tsx` → FAIL.
- [ ] **Step 3: Implement.** A saved last screen (persisted GUI state) must still win over the default. Check that path is untouched.
- [ ] **Step 4: Run all frontend tests touching screens** (`bun test src/features/workspace src/app`) → PASS.
- [ ] **Step 5: Commit** — `feat(gui): open on Chats by default`

---

### Task 2: Backend mention expansion

**Files:**
- Create: `cli/canvasapi/acp_chat_mentions.go`
- Modify: `cli/canvasapi/acp_chat_stream.go` (right after `entry.handle.ScopeContext = buildScopedContext(...)`, line ~130: append `expandChatMentions(turnCtx, entry.handle.RepoPath, message)` when non-empty)
- Test: `cli/canvasapi/acp_chat_mentions_test.go`

**Interfaces:**
- Produces:
  ```go
  type chatMention struct{ Kind, ID string } // Kind: issue|memory|symbol|url|diff
  func parseChatMentions(message string) []chatMention // dedupes, keeps first-seen order
  // mentionLookups is a test seam; production values call issuestore/memory/graph/git.
  type mentionLookups struct {
      issue  func(ctx context.Context, repo, id string) (string, error)
      memory func(ctx context.Context, id string) (string, error)
      symbol func(ctx context.Context, repo, name string) (string, error)
      diff   func(ctx context.Context, repo string) (string, error)
  }
  func expandChatMentionsWith(ctx context.Context, repo, message string, l mentionLookups) string
  func expandChatMentions(ctx context.Context, repo, message string) string // uses defaultMentionLookups
  ```
  Token grammar (regex): `(^|\s)@(issue|memory|symbol|url):([^\s,;)]+)` and `(^|\s)@diff\b`. Production lookups:
  - issue: `issuestore.Open(ctx, repo)` then `(*Store).Show(ctx, id)`, rendered with `issuestore.PrintShowText`.
  - memory: `memory.Get(ctx, id)` rendered with `memory.PrintGet`.
  - symbol: open the repo graph DB the same way the `fabrik graph context360` command does (find it with `grep -n Context360 cli/cmd/fabrik/*.go`), then `(*graph.DB).Context360(ctx, name, graph.ReadOpts{...})` rendered with `graph.PrintC360`.
  - diff: `git -C repo diff --no-color HEAD`.
  - url: no fetch, the block is `Referenced URL: <url>`.

- [ ] **Step 1: Failing tests** (fake lookups):
  - `TestParseChatMentions`: `"fix @issue:FAB-1 and @symbol:StreamChat, see @diff"` gives `[{issue FAB-1} {symbol StreamChat} {diff ""}]`.
  - `TestExpandMentionsIgnoresEmailsAndEmptyIds`: `"mail me@issue.com @issue:"` gives `""`.
  - `TestExpandMentionsFormatsBlocks`: the output contains `### Referenced issue: FAB-1` followed by the fake body.
  - `TestExpandMentionNotFound`: a lookup error gives `[@issue:X not found]`.
  - `TestExpandSymbolWithoutGraph`: `os.ErrNotExist` from the symbol lookup gives `[@symbol:X not found — graph not indexed]`.
  - `TestExpandDiffCapped`: a 50,000-char diff gives a block ≤ 20,000 chars ending with `\n[diff truncated]`.
  - `TestExpandTotalBudget`: 10 issues × 4,000 chars gives total ≤ 32,000, and the overflow lines read `[skipped: context budget]`.
  - `TestStreamChatAppendsMentionContext`: the scripted provider sees `handle.ScopeContext` containing `### Referenced url: https://x.dev`, and the persisted user body is unchanged.
- [ ] **Step 2: Run** `cd cli && go test ./canvasapi/ -run 'Mention|ExpandDiff|ExpandTotal|AppendsMentionContext' -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./canvasapi/...` → PASS.
- [ ] **Step 5: Commit** — `feat(chat): expand @issue/@memory/@symbol/@diff/@url mentions per turn`

---

### Task 3: Mention picker for the new kinds

**Files:**
- Modify: `gui/frontend/src/features/chats/chat-mentions.ts` (extend `ComposerMentionOption` union, line 20; extend `filterMentionOptions`, line 76)
- Modify: `gui/frontend/src/features/chats/composer-overlays.tsx` (row rendering per kind: icons `i-mdi-checkbox-marked-outline` issue, `i-mdi-brain` memory, `i-mdi-code-braces` symbol, `i-mdi-file-compare` diff, `i-mdi-link-variant` url)
- Modify: `gui/frontend/src/features/chats/use-composer-controller.ts` (load issue/memory/symbol candidates for the active query, debounced 200 ms)
- Modify: `gui/frontend/src/features/chats/composer-mention-tokens.ts` (highlight the new token shapes)
- Test: extend `chat-composer.test.ts`, `composer-mention-tokens.test.ts`; new `chat-mentions.test.ts`

**Interfaces:**
- Produces (added union members):
  ```ts
  | { readonly kind: 'issue'; readonly id: string; readonly title: string; readonly handle: string }   // handle `@issue:<id>`
  | { readonly kind: 'memory'; readonly id: string; readonly title: string; readonly handle: string }  // `@memory:<id>`
  | { readonly kind: 'symbol'; readonly name: string; readonly file: string; readonly handle: string } // `@symbol:<name>`
  | { readonly kind: 'diff'; readonly handle: '@diff' }
  | { readonly kind: 'url'; readonly url: string; readonly handle: string }                            // only when query starts with http(s)://
  export interface MentionCandidates {
    readonly issues: readonly { readonly id: string; readonly title: string }[];
    readonly memories: readonly { readonly id: string; readonly title: string }[];
    readonly symbols: readonly { readonly name: string; readonly file: string }[];
  }
  export function filterMentionOptions(rawQuery: string, files: readonly CanvasProjectFile[], mcpServers: readonly MCPServerMention[], candidates?: MentionCandidates): ComposerMentionOption[]
  ```
  Sources: `api.listIssues(repo, …)` (open issues, first 50), `api.searchMemory(repo, query)` (first 10), `api.graphSmart(repo, query)` node names (first 10, only when `query.length >= 3`). Result order: agents, diff, issues, symbols, memories, MCP, files, url. Cap 8 per kind except files (20).

- [ ] **Step 1: Failing tests**:
  - Query `iss` with one issue candidate returns an issue option with handle `@issue:FAB-1`.
  - Query `` (empty) includes `@diff`.
  - Query `https://a.b` returns a url option `@url:https://a.b`.
  - Token highlight recognises `@issue:FAB-1` and `@diff` as mention tokens and does not recognise `me@issue.com`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.** Picking an option inserts `handle + ' '`, the same as files today.
- [ ] **Step 4: Gates** → PASS.
- [ ] **Step 5: Commit** — `feat(chat-ui): mention issues, memories, symbols, diff and urls`

---

### Task 4: Repo commands and skills (backend)

**Files:**
- Create: `cli/canvasapi/acp_chat_commands.go`
- Modify: `cli/canvasapi/acp_chat_stream.go` (before `sendChatToProvider`: `message = expandChatCommand(repo, message)` for the provider-bound text only. Apply it before the Plan 2 replay preamble if that exists.)
- Create: `gui/rpc_chat_commands.go` with `func (s *ChatService) ListCommands(sessionID string) ([]canvasapi.ChatCommand, error)` (view cap) + codegen
- Test: `cli/canvasapi/acp_chat_commands_test.go`

**Interfaces:**
- Produces:
  ```go
  type ChatCommand struct {
      Name        string `json:"name"`
      Description string `json:"description"` // frontmatter `description:` or first non-empty body line, ≤ 80 chars
      Source      string `json:"source"`      // "claude" | "cursor" | "opencode" | "skill"
      Path        string `json:"path,omitempty"`
  }
  // builtinSlashIDs mirrors gui/frontend/src/features/chats/slash-commands.ts SLASH_COMMANDS ids.
  var builtinSlashIDs = []string{"general","idea","discuss","visualize","plan","accept","build","status","verify","ship","canvas","tracker","skip","mode","why","flow","spec","tangent","rename","copy","clear"}
  func ListChatCommands(repo string) ([]ChatCommand, error) // sorted by name, first source wins, builtins removed
  func expandChatCommand(repo, message string) string       // returns message unchanged unless it starts with /<known repo command>
  ```
  Command body cap: 16,000 chars.

- [ ] **Step 1: Failing tests** (temp repo with `.claude/commands/review.md` = `---\ndescription: Review code\n---\nReview $ARGUMENTS carefully`, `.cursor/commands/review.md` (shadowed), `.opencode/command/plan.md` (builtin clash)):
  - `TestListChatCommandsPrecedence`: `review` comes from `claude` with description `Review code`.
  - `TestListChatCommandsDropsBuiltinClashes`: no `plan`.
  - `TestListChatCommandsIncludesSkills`: at least one `Source=="skill"` entry whose name is in `tmpl.List("skills")` stems.
  - `TestExpandCommandStripsFrontmatterAndCaps`: `/review main.go` gives `Review main.go carefully`, and a 40,000-char body is cut to 16,000.
  - `TestExpandSkillCommand`: `/<skill> do x` gives `Follow the Fabrik skill "<skill>" (load it with `fabrik show skill <skill>`).\n\ndo x`.
  - `TestExpandUnknownCommandUnchanged`: `/nope hi` is returned unchanged.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement + RPC + codegen.** Add a short comment on `builtinSlashIDs` saying it must stay in sync with `SLASH_COMMANDS`. Task 5 adds a frontend test that guards it.
- [ ] **Step 4: Run** `go test ./canvasapi/...` and `cd gui && go test ./...` → PASS.
- [ ] **Step 5: Commit** — `feat(chat): repo slash commands and skills`

---

### Task 5: Repo commands in the `/` menu

**Files:**
- Modify: `gui/frontend/src/lib/api/canvas-chat.ts` + mock (`canvasChatListCommands(sessionID): ResultAsync<CanvasChatCommand[], Error>`)
- Modify: `gui/frontend/src/features/chats/slash-commands.ts` (add `mergeSlashCommands`)
- Modify: `gui/frontend/src/features/chats/composer-overlays.tsx` (render the merged list; repo items get a source badge `claude` / `cursor` / `opencode` / `skill`)
- Modify: `gui/frontend/src/features/chats/use-composer-controller.ts` (load commands on session change and after `subscribeEnvResync`)
- Test: extend `slash-commands.test.ts`, `composer-overlays.test.tsx`

**Interfaces:**
- Produces:
  ```ts
  export interface RepoSlashCommand extends SlashCommand { readonly source: 'claude' | 'cursor' | 'opencode' | 'skill' }
  export function mergeSlashCommands(builtins: readonly SlashCommand[], repo: readonly CanvasChatCommand[]): readonly (SlashCommand | RepoSlashCommand)[]
  // builtins first (unchanged order), then repo commands not clashing with a builtin id; hint `/<name> [args]`, desc = description
  ```
  `slashSubmitDecision` stays unchanged. Repo commands fall through to `{ kind: 'send' }`, and the backend expands them.

- [ ] **Step 1: Failing tests**:
  - `mergeSlashCommands(SLASH_COMMANDS, [{name:'plan',…},{name:'review',…}])` drops `plan` and appends `review` with `source`.
  - Guard: the Go `builtinSlashIDs` list (copy it into the test as a literal) equals `SLASH_COMMANDS.map(c => c.id)`.
  - The overlay shows the `skill` badge for a skill command.
  - `slashSubmitDecision('/review x')` gives `{kind:'send'}`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Gates** → PASS.
- [ ] **Step 5: Commit** — `feat(chat-ui): repo commands and skills in the slash menu`

---

### Task 6: Normalized `todos` event (backend)

**Files:**
- Create: `cli/internal/canvasacp/stream_todos.go`
- Modify: `cli/internal/canvasacp/provider.go` (add `EventKindTodos = "todos"` at line ~149 and include it in `patchEventKinds` and `validActivityKind`. `todos` carries a Payload, so add it to whatever allow-list lets activity kinds carry payload, around line 290.)
- Modify: `cli/internal/canvasacp/stream_claude.go` (`case "tool_use"`, line 272: after computing `tool`/`inputMap`, if `todosEventFromTool` returns ok, append that event too. This decoder also serves Cursor.)
- Modify: `cli/internal/canvasacp/opencode_sse.go` (`session.tool.called` handler, line 80: same hook)
- Test: `cli/internal/canvasacp/stream_todos_test.go`

**Interfaces:**
- Produces:
  ```go
  type TodoItem struct {
      Content   string `json:"content"`
      Status    string `json:"status"` // pending | in_progress | completed
      Cancelled bool   `json:"cancelled,omitempty"`
  }
  // todosEventFromTool recognises tool (lowercased) in {"todowrite","updatetodos","todo_write"} and input key "todos" ([]{content|title, status}).
  func todosEventFromTool(tool string, input map[string]any) (PatchEvent, bool) // Kind=todos, Payload={"items":[...]}
  ```

- [ ] **Step 1: Failing tests**:
  - Claude input `{"todos":[{"content":"a","status":"in_progress"},{"content":"b","status":"pending"}]}` gives a payload with items `[{a in_progress} {b pending}]`.
  - OpenCode `{"todos":[{"content":"c","status":"cancelled"}]}` gives `{c completed true}`.
  - Cursor `updateTodos` with `{"todos":[{"title":"d","status":"completed"}]}` gives `{d completed}`.
  - An unknown tool gives `ok == false`.
  - Decoder integration: feed a recorded Claude `tool_use` TodoWrite line through the existing decoder test harness. The events include one `todos` event after the `tool_start`.
- [ ] **Step 2: Run** `go test ./internal/canvasacp/ -run Todos -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/canvasacp/... ./canvasapi/...` → PASS (`hasSubstantiveTurnOutput` does not need `todos`, because a tool_start always precedes it).
- [ ] **Step 5: Commit** — `feat(acp): normalize agent todo lists into a todos event`

---

### Task 7: Live todo checklist above the composer

**Files:**
- Modify: `gui/frontend/src/types/canvas/*` (patch event kind union: add `'todos'`, find with `grep -rn "'suggested_actions'" src/types/canvas`)
- Create: `gui/frontend/src/features/chats/chat-todos.ts` (pure state)
- Create: `gui/frontend/src/features/chats/chat-todo-checklist.tsx`
- Modify: `gui/frontend/src/features/chats/use-chat-live-stream.ts` (route `todos` events into the state; don't render them as stream rows)
- Modify: `gui/frontend/src/components/agent-stream/stream-coalescer/step-helpers.ts` (skip `todos` events when building rows)
- Modify: `gui/frontend/src/features/chats/chat-center-pane.tsx` (render the checklist above the queue chips / composer)
- Test: `chat-todos.test.ts`, `chat-todo-checklist.test.tsx`

**Interfaces:**
- Produces:
  ```ts
  export interface ChatTodoItem { readonly content: string; readonly status: 'pending' | 'in_progress' | 'completed'; readonly cancelled?: boolean }
  export interface ChatTodosState { readonly turnId: string | null; readonly items: readonly ChatTodoItem[]; readonly finished: boolean }
  export function applyTodosEvent(prev: ChatTodosState, turnId: string, payload: unknown): ChatTodosState // replaces items; ignored when prev.finished && prev.turnId === turnId
  export function finishTodos(prev: ChatTodosState, turnId: string): ChatTodosState
  export function todosFromHistory(events: readonly AgentStreamEvent[]): ChatTodosState // last todos of the last turn, finished=true
  export function ChatTodoChecklist(props: { readonly state: ChatTodosState }): JSX.Element
  ```
  UI: expanded while `!finished`. It shows each item with `i-mdi-checkbox-blank-circle-outline` / `i-mdi-progress-clock` / `i-mdi-check-circle-outline` icons and strikes through cancelled items. When `finished`, it collapses to a single row `3/7 done` that expands on click. Nothing renders when `items` is empty.

- [ ] **Step 1: Failing tests**:
  - `applyTodosEvent` replaces items.
  - `applyTodosEvent ignores events for a finished turn`.
  - A new turn id resets `finished=false`.
  - Invalid payload returns `prev`.
  - The checklist shows the `3/7 done` label when finished, expands on click, and renders nothing for an empty list.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.** Call `finishTodos` from the existing done/error handlers. Hydrate from history on load.
- [ ] **Step 4: Gates** → PASS.
- [ ] **Step 5: Manual check:** ask Claude and OpenCode for a multi-step task. The checklist updates live, collapses after the turn, and survives a reload.
- [ ] **Step 6: Commit** — `feat(chat-ui): live agent todo checklist`
