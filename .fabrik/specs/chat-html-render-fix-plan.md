# Chat HTML Render — Fix Plan ("tool runs, nothing renders")

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When any agent calls `chat_render_html`, the page appears above that turn's reply, both while the turn is live and after a reload, for every provider. This must not depend on how a provider formats or truncates tool output.

**Architecture:** The backend becomes the source of truth for renders. The chat stream loop emits a dedicated `html_render` PatchEvent for every row that was written to `canvas_chat_html_renders` for this session during this turn. The event is persisted in `activity_json`, and the GUI builds frames from these events and nothing else. Separately, the OpenCode v2 SSE decoder learns to read `content[]`, which restores tool output for **all** OpenCode tools.

**Tech Stack:** Go 1.27 (`cli/internal/canvasacp`, `cli/canvasapi`, `cli/internal/canvasstore`) and SolidJS + Bun test (`gui/frontend`).

**Spec:** the **Investigation** section below. The original feature plan is `.fabrik/specs/chat-html-render-plan.md`.

---

## Investigation (evidence, 2026-12-14, session `cas-97d78060`)

| # | Check | Evidence | Verdict |
|---|---|---|---|
| 1 | Is the running GUI the new build? | `C:\arbeit\fabrik\bin\fabrik-gui.exe` was built 17:40 and started 17:41. Its embedded `frontend/dist/dist.tar.gz` contains `fabrik_html_render` and `ui/notifications/size-changed`. | ✅ New frontend is running |
| 2 | Did the agent call the tool? | The transcript shows `[fabrik_chat_render_html]`, and the agent's reasoning follows the new tool description. It ran on a restricted turn (`provider_session_id=''`, `replay_pending=1`), and the tool was allowed. | ✅ Tool exposure and Task 5 work |
| 3 | Did the tool succeed? | `%APPDATA%\io.w4y.fabrik\canvas.db` → `canvas_chat_html_renders` has `hr_feabda2e3feb`, session `cas-97d78060`, turn `2026-12-14T16:42:00.9641097Z`, 8,669 bytes, height 1250. | ✅ Backend storage works |
| 4 | What did OpenCode return? | In `~/.local/share/opencode/opencode.db` → `session_part`, the part shows `state.status=completed` and `state.content=[{"type":"text","text":"{\"fabrik_html_render\":{\"height\":1250,\"id\":\"hr_feabda2e3feb\",…}}"}]`. There is **no `output` field**. | ✅ Result is correct and lives in `content[]` |
| 5 | What does OpenCode 2.5.1 send over SSE? | From the binary's schema: `session.tool.success = {…, content: Content[], metadata?, executed, native?}` and `session.tool.failed = {…, error, content?, metadata?, …}`. Again **no `output`**. | ❗ Wire format changed |
| 6 | What did Fabrik persist? | `canvas_chat_messages.activity_json` of `ccm-77aaec54`: the `tool_end` for `fabrik_chat_render_html` has **no `detail`**. The `tool_start` detail is the 9,003-char raw HTML input. | ❌ **Root cause 1** |
| 7 | Why is the detail empty? | `handleSSEToolSuccess` (`cli/internal/canvasacp/opencode_sse.go:421`) reads only `d.Output`, and `mergeToolState` reads only `st.Output`. So `outputStr` is `""` and the `tool_end` detail is `""`. This hits **every OpenCode tool**, not just this one. | ❌ **Root cause 1** (wide blast radius) |
| 8 | Would the GUI have found the reference anyway? | The ref scanner (`html-render-ref.ts`) only works if the marker JSON is in `outputBody`/`body`. Tool detail is free text built differently by each provider (`combineToolDetail`, `acpToolDetail`, the Claude `tool_result` path), with caps of 1000/1400 runes, and the input summary goes first. The scanner tries at most 24 `{` per string, and a CSS-heavy input has more than 24 `{` before any output. | ❌ **Root cause 2** (fragile by design) |
| 9 | Turn binding | Stored `turn_id` = `turn.startedAt` RFC3339Nano (`canvasapi/acp_chat.go:166`). Warm or shared MCP daemons can carry a stale `FABRIK_TURN_ID`, so matching on turn id alone is unsafe. | ⚠️ Match by session + time window |

| 10 | Shared MCP daemon (found during Task 4) | `%APPDATA%\io.w4y.fabrik\mcp-daemon.json` points to PID 21780, `io.w4y.fabrik\bin\fabrik.exe mcp serve`, a Dec 10 build at v3.3.0 that does not contain `chat_render_html`. `canvasDaemonServesTurn` gated only agent turns, so regular, read and tools turns of every provider registered on it and lost the tool. | ❌ **Root cause 3**, fixed: the `DaemonInfo.ChatRenderHTML` capability is required for every turn, otherwise the turn falls back to stdio `--standalone` (`TestTurnsAvoidDaemonWithoutRenderTool`) |

**Conclusion:** The tool works and the frame works. The bridge between them is broken. Today the GUI only learns about a render by parsing the tool output text, and (a) OpenCode v2 output never reaches Fabrik because of a decoder gap, and (b) even with output, free-text tool details are an unreliable channel. The fix is to stop depending on tool output for renders, and to repair the OpenCode decoder for everyone.

---

## Global Constraints

- **Single source of truth.** Frames come only from `html_render` events. Delete the text scanner (`extractHtmlRenderRef`, `findHtmlRenderRefs` and similar). No backward compatibility.
- **Event kind** `EventKindHTMLRender = "html_render"`, payload `HTMLRender *HTMLRenderRef` with JSON `html_render: {id, title, height}`.
- **Render match rule:** the row's `session_id` is the chat session, and `created_at >= turn.startedAt`. The row is emitted at most once per turn, de-duplicated by id. Ordering is `created_at ASC`.
- **Emission points:**
  - (a) Immediately after any `tool_end` whose normalized tool name ends with `chat_render_html`, for example `chat_render_html`, `fabrik_chat_render_html` or `mcp__fabrik__chat_render_html`.
  - (b) One final sweep in turn finalization, before `activity_json` is persisted. This catches providers whose tool events are missing or renamed.
- **OpenCode v2 output:** use `content[]` text parts joined with `"\n"`, and fall back to `output` only when `content` is absent. The same rule applies to `session.tool.success`, `session.tool.failed` (prefer `error.message`, then `content`), and `message.part.updated` (`state.content`).
- The tool-step detail for `chat_render_html` must not carry the HTML input. Its input summary is the `title`.
- **Gates:**
  - `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`
  - `cd gui && go test ./...`
  - `cd gui/frontend && bun test && bun run typecheck && bun run check`
- **Manual acceptance (required before closing):**
  1. Rebuild with `bin/fabrik-gui.exe` and restart the GUI.
  2. On OpenCode, ask "show issue counts per status as a chart". The frame must appear live, above the reply.
  3. Reload the chat. The frame must still be there.
  4. Repeat on Claude.

## Review Focus

1. **A warm, regular (non-restricted) OpenCode turn whose shared MCP daemon carries an older `FABRIK_TURN_ID` or the wrong `FABRIK_SESSION_ID`.** The render must still bind to the right chat. Pinned in Task 2 by `TestRenderSweepIgnoresStaleTurnID`. Also verify manually that the stored `session_id` is correct on a non-restricted turn. If it is wrong, Task 2's step 6 applies.
2. **Two renders in one turn, plus a render created by a parallel chat session.** Both of this turn's renders must show in order, and the other session's render must not. Pinned in Task 2 by `TestRenderSweepOrdersAndScopesBySession`.
3. **The provider never emits a `tool_end`,** for example when the turn is cancelled after the tool ran. The final sweep must still attach the render. Pinned in Task 2 by `TestFinalizeSweepsRendersWithoutToolEnd`.
4. **Reloading a chat whose `activity_json` holds `html_render`.** The frame must render without any tool-output parsing. Pinned in Task 3 by `renders frames from persisted html_render activity`.
5. **The OpenCode tool failed** (for example `root_height_rejected`). The step must show the error text from `content[]` or `error`, and no frame. Pinned in Task 1 by `TestOpenCodeToolFailedUsesContent`.

---

### Task 1: OpenCode v2 tool output from `content[]` (fixes output for all OpenCode tools)

**Files:**
- Modify: `cli/internal/canvasacp/opencode_sse.go` (`handleSSEToolSuccess`, `handleSSEToolFailed`, `openCodeToolState`, `mergeToolState`)
- Modify: `cli/internal/canvasacp/stream_format.go` (new helper)
- Modify: `cli/internal/canvasacp/stream_format.go` (`inputSummaryForDetail`): for a `chat_render_html` input, return the `title` only. Better: add a `tool` parameter where callers already have it, or special-case an `html` key. Either way, never dump the HTML.
- Test: `cli/internal/canvasacp/opencode_sse_test.go` (or the existing SSE test file), with fixtures copied from the Investigation row 4/5 shapes.

**Interfaces:**
- Produces: `func openCodeContentText(raw json.RawMessage) string`. It joins `type=="text"` parts' `text` with `"\n"`, ignores other part types, and returns `""` for null or malformed input.
- `handleSSEToolSuccess` decodes `Content json.RawMessage \`json:"content"\`` and uses `outputSnippetString(firstNonEmpty(openCodeContentText(d.Content), rawToDisplayString(d.Output)))`.
- `openCodeToolState` gains `Content json.RawMessage \`json:"content"\``, and `mergeToolState` applies the same fallback.

- [ ] **Step 1: Write failing tests.**
  - `TestOpenCodeToolSuccessUsesContent`: a `session.tool.success` event with `content:[{"type":"text","text":"{\"fabrik_html_render\":{…}}"}]` and no `output` yields a `tool_end` whose `Detail` contains `fabrik_html_render`.
  - `TestOpenCodeToolSuccessPrefersContentOverOutput`.
  - `TestOpenCodeToolFailedUsesContent`: the detail contains `root_height_rejected`.
  - `TestOpenCodePartUpdatedReadsStateContent`.
  - `TestRenderHTMLInputSummaryIsTitle`: `inputSummaryForDetail` for `{"title":"X","html":"<style>{…}</style>","height":300}` returns `X`.
- [ ] **Step 2: Run them and confirm they fail.** Command: `cd cli && go test ./internal/canvasacp/ -run 'OpenCodeTool|OpenCodePartUpdated|RenderHTMLInputSummary'`. Expected: FAIL.
- [ ] **Step 3: Implement** the changes above.
- [ ] **Step 4: Run** `cd cli && go test ./internal/canvasacp/ && go vet ./internal/canvasacp/`. Expected: PASS.
- [ ] **Step 5: Commit:** `fix(acp): read OpenCode v2 tool results from content[]`

### Task 2: Backend `html_render` events (source of truth)

**Files:**
- Modify: `cli/internal/canvasacp/provider.go` (`EventKindHTMLRender`, `PatchEvent.HTMLRender`, persistable-kind lists at lines ~213/234/409/411)
- Modify: `cli/internal/canvasstore/chat_html_renders.go`, adding `ListChatHTMLRendersSince`
- Create: `cli/canvasapi/acp_chat_html_renders.go` (the sweeper), plus `_test.go`
- Modify: `cli/canvasapi/acp_chat_stream.go` (the stream loop that records `activity` around line 1100–1155, and `finalizeChatTurn`)
- Regenerate: the Wails bindings, if `PatchEvent` is a bound model (`gui/frontend/bindings/.../canvasacp/models.ts`), and `bun run gen:remote-services` if affected.

**Interfaces:**
- canvasacp: `const EventKindHTMLRender = "html_render"`. `type HTMLRenderRef struct { ID string \`json:"id"\`; Title string \`json:"title"\`; Height int \`json:"height"\` }`. `PatchEvent.HTMLRender *HTMLRenderRef \`json:"html_render,omitempty"\``.
- canvasstore: `func ListChatHTMLRendersSince(ctx context.Context, sessionID string, since time.Time) ([]ChatHTMLRender, error)`. It selects metadata columns only (no `html`), ordered by `created_at ASC`. `created_at` is compared as parsed time, not as a string. If the stored format makes a SQL comparison unsafe, filter in Go.
- canvasapi: `type renderSweeper struct { sessionID string; since time.Time; seen map[string]bool }` and `func (s *renderSweeper) sweep(ctx context.Context) []PatchEvent`. `sweep` returns new `html_render` events and marks them seen. It returns nil when there is no change.
- canvasapi: `func isRenderHTMLTool(tool string) bool`, which is true when the lowercased, trimmed name ends with `chat_render_html`.
- Stream loop: right after the loop records a `tool_end` that matches `isRenderHTMLTool`, call `sweep` and emit and record each returned event in arrival order. `finalizeChatTurn` calls `sweep` once more before `collectRepliesAndPatches`.

- [ ] **Step 1: Write failing tests.**
  - `TestListChatHTMLRendersSince`: rows before the cutoff are excluded, the order is ascending, and the result has no `HTML` field content.
  - `TestRenderSweepEmitsOncePerID`: calling `sweep` twice emits one event.
  - `TestRenderSweepOrdersAndScopesBySession`: two rows for this session come out in order, and a row for another session is never emitted.
  - `TestRenderSweepIgnoresStaleTurnID`: a row whose `turn_id` is an older turn but whose `created_at` falls within this turn is still emitted.
  - `TestStreamEmitsHTMLRenderAfterRenderToolEnd`: drive the stream with `FakeProvider` events `[tool_start chat_render_html, (insert row), tool_end fabrik_chat_render_html, text "—"]`. The live events contain `html_render` right after `tool_end`, and the persisted `activity_json` contains it.
  - `TestFinalizeSweepsRendersWithoutToolEnd`: a row is inserted, and no render `tool_end` arrives. The persisted activity still has the event.
  - `TestHTMLRenderIsPersistableKind`.
- [ ] **Step 2: Run them and confirm they fail.** Command: `cd cli && go test ./internal/canvasstore/ ./canvasapi/ ./internal/canvasacp/ -run 'HTMLRender|RenderSweep|Finalize'`. Expected: FAIL.
- [ ] **Step 3: Implement** the event kind, the store query, the sweeper and the two emission points. Use `turn.startedAt`, the same value behind `turn.turnID` (`acp_chat.go:166`), as `since`.
- [ ] **Step 4: Run** `cd cli && go test ./... && go vet ./...` and `cd gui && go test ./...`. Expected: PASS. Re-run Windows file-lock flakes alone before treating them as real.
- [ ] **Step 5: Commit:** `feat(chat): emit html_render events from stored renders`
- [ ] **Step 6: Manual check of Review Focus 1.** Start a regular (non-restricted, `access=full`) OpenCode turn that calls the tool, then query `canvas_chat_html_renders` and confirm `session_id` equals the chat id. If it does not match, the warm daemon is binding the wrong session. Stop and report with the evidence. Do not widen the sweep across sessions.

### Task 3: GUI builds frames from `html_render` events only

**Files:**
- Delete: `gui/frontend/src/components/agent-stream/html-render-ref.ts` and `html-render-ref.test.ts`. Replace them with `html-render-events.ts` plus a test.
- Modify:
  - the event/part model that maps PatchEvents into turn parts (find where `kind === 'patch'` and `'todos'` are mapped, for example `stream-coalescer/`, `chat-outline.ts` or `stream-console-helpers.ts`). Map `html_render` to a part `{kind:'html_render', ref}`, or collect it on the turn.
  - `assistant-turn-parts.tsx`: `htmlRenderRefs` comes from these parts, ordered and de-duplicated by id.
  - `turn-html-renders.tsx`: unchanged API.
  - `stream-step-rows.tsx`, `stream-step-group.tsx`, `html-render-step-body.tsx`: a `*chat_render_html` tool step shows "Rendered *title* ↓", with the title taken from the matching event or else from the step label. It never shows raw HTML input.
- Test: the new `html-render-events.test.ts`, `assistant-turn-parts.test.tsx`, `turn-html-renders.test.tsx`, and the coalescer test for the new kind.

**Interfaces:**
- Consumes: `PatchEvent.kind === 'html_render'` with `html_render: {id, title, height}` (Task 2).
- Produces: `export function htmlRenderRefsFromEvents(events: readonly { readonly kind: string; readonly html_render?: { readonly id?: unknown; readonly title?: unknown; readonly height?: unknown } }[]): readonly HtmlRenderRef[]`. It validates `hr_[0-9a-f]{12}`, a title of 1–200 chars and a height of 80–2000, then de-duplicates by id in order. `HtmlRenderRef` moves into this file.

- [ ] **Step 1: Write failing tests.**
  - `htmlRenderRefsFromEvents validates and dedupes`.
  - `renders frames from persisted html_render activity`: hydrate a turn from activity JSON that contains `tool_start`, `tool_end` (with no detail, exactly as persisted in the Investigation) and `html_render`. One iframe is placed before the final text.
  - `live html_render event mounts frame mid-turn`.
  - `render tool step shows title note, not html input`.
- [ ] **Step 2: Run them and confirm they fail.** Command: `cd gui/frontend && bun test src/components/agent-stream`. Expected: FAIL.
- [ ] **Step 3: Implement** the changes above, and delete the text scanner.
- [ ] **Step 4: Run** `bun test && bun run typecheck && bun run check`. Expected: PASS. Also confirm that `grep -rn "extractHtmlRenderRef\|findHtmlRenderRefs" src` returns nothing.
- [ ] **Step 5: Commit:** `fix(gui): build inline frames from html_render events`

### Task 4: End-to-end acceptance + provider fixtures

**Files:**
- Test: `cli/canvasapi/chat_html_render_e2e_test.go` (create). It uses the in-process MCP server and `FakeProvider` to run a full turn: tool call → row stored → `html_render` emitted → persisted. It then reads the history and asserts that `ChatHistory` returns activity containing the event.
- Test: provider-decoder fixtures that pin the result text reaching `tool_end.Detail` for each provider:
  - Claude: the `tool_result` content-array block in `stream_claude_test.go`
  - ACP: `tool_call_update` with a content array in `acp_stdio_test.go`
  - OpenCode v2: covered by Task 1

These protect tool output display generally. Rendering no longer depends on them.

- **All-provider exposure audit (user requirement: must work for every provider).** For each adapter, check and pin with a test that `chat_render_html` reaches the agent on both a regular and a restricted turn, and that its tool result reaches `tool_end.Detail`:
  - Claude (`claude.go`, `claude_args.go`, `runtime_claude.go`)
  - OpenCode (`opencode*.go`, `runtime_opencode.go`)
  - Cursor (`cursor*.go`, `cursorCanvasMCPJSON`)
  - Antigravity (`antigravity*.go`, `runtime_antigravity.go`, `stream_antigravity.go`)
  - ACP stdio (`acp_stdio*.go`)
  - Exec adapters (`exec_*.go`, `stream_structured.go`)

  For each one, also check how the Fabrik MCP server is attached: stdio `fabrikMCPEntryWithProfile`, or the shared daemon via `registerCanvasMCPSession` / `rebindDaemonSessionTurn`, where the handler resolves the session through `sessionConfigOrEnv`. Then check that the stored row's `session_id` is the chat session.
  - Fix gaps in the owning adapter.
  - Record a provider × (regular, restricted) × (tool exposed, output decoded) matrix in the report.
- [ ] **Step 1: Write the tests.** Each one should pass on the current code or reveal a real gap. Fix any gap in the decoder that owns it.
- [ ] **Step 2: Run all the gates.** Expected: PASS.
- [ ] **Step 3: Manual acceptance from Global Constraints.** Rebuild `bin/fabrik-gui.exe` (repo build task), restart the GUI, and test OpenCode and Claude, both live and after a reload. Record the outcome in the issue.
- [ ] **Step 4: Commit:** `test(chat): end-to-end html_render acceptance`

---

## Self-review notes

- **Coverage:**
  - Root cause 1 (OpenCode `content[]`) → Task 1.
  - Root cause 2 (fragile text channel) → Tasks 2 and 3.
  - Stale turn binding → the Task 2 match rule plus Review Focus 1.
  - Proof → Task 4.
- **Type consistency:** `EventKindHTMLRender` / `"html_render"`, `HTMLRenderRef{ID,Title,Height}` ↔ TS `{id,title,height}`, `ListChatHTMLRendersSince`, `renderSweeper.sweep`, `isRenderHTMLTool`, `htmlRenderRefsFromEvents`.
- **Order:** Task 1 and Task 2 are independent (different files) and can run in parallel. Task 3 needs Task 2's event shape. Task 4 runs last.
