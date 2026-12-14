# Chat HTML Render (T3-style inline visuals) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every chat agent, on every provider and every turn policy, can call one direct tool, `chat_render_html`, to show a chart, diagram, dashboard or mockup inline in the Fabrik GUI chat. The page renders the way T3 Code renders it: borderless, theme-aware, auto-sized, and above the final reply. Nobody has to name a subagent, type `/visualize` or write a special fence.

**Architecture:** There is a single path. `chat_render_html` is a Fabrik MCP tool that is exposed **directly** in every MCP mode: full, `chat`, and the restricted/agent-turn bindings. It is not reached through `fabrik_search`/`fabrik_call`. The tool stores the page in canvas.db and returns a `fabrik_html_render` reference. The GUI finds that reference in any tool step and renders an `HtmlFrame` above the turn's final text. `HtmlFrame` builds a sandboxed `srcdoc` document using T3's theme-variable contract, and talks to the page only through the MCP-Apps JSON-RPC postMessage protocol. The old `fabrik-widget` fence, the `window.fabrik` bridge, the legacy palette names, the `visualize` subagent and the `/visualize` / `@visualize` routing are **deleted**. External MCP-App `ui://` resources reuse `HtmlFrame`.

**Tech Stack:** Go 1.27 (`cli/internal/mcpserver`, `canvasstore`, `sqlmigrate`, `canvasacp`, `chatintent`, `canvasapi`), Wails v3 RPC (`gui/rpc_chat.go`), SolidJS 1.9 with Bun test, oxlint and oxfmt.

**Spec:** the **Findings** section below. It holds the reverse-engineered T3 Code contract and the gaps in Fabrik's current code.

---

## Findings (the spec)

### How T3 Code does it (read from the `T3 Code (Beta)` `server.asar` build dated 2026-12-12)

| Piece | T3 behaviour |
|---|---|
| Agent tool | The agent calls `html_render({path\|html, title, height})` itself, as a normal tool. The page is published as a thread attachment and the call returns `{htmlRender:{attachmentId,title,height}}`. The HTML may be up to 512,000 chars. `html_preview` is an optional companion that returns a headless screenshot. |
| Placement | The page appears **inline above the agent's final reply**. The tool description says: "Do not announce or restate the page". |
| System prompt | *"Answer data with a trend or comparison with a chart and show any visual the user asks for here: pass … to html_preview, then html_render. A screenshot on disk or a text description doesn't show it. Never start a server for it."* No subagent or slash command is involved. |
| Layout rules (in the tool description) | The frame is the reply width (728px on desktop, about 360px on phones) and sits on the thread background. `html`, `body` and the outer element have no background, no outer card or border, no banner title and no side padding. The host adds an 8px html gutter that the page can override. Widths are fluid, wide tables go inside `overflow-x:auto` wrappers, and a box with its own background gets 16px padding and `var(--radius)`. Charts use fixed pixel heights. `vh` or `height:100%` on `html`/`body` is rejected. |
| Theme rules | Pages use `:root` variables: `--background --foreground --muted --card --popover --secondary --border --ring --primary --accent --destructive --warning --success --info --code-background`. Most have a `-foreground` pair, and accent, destructive and warning also have `-surface`. On top of those come `--chart-1..6 --radius --font-sans --font-mono`. A base sheet sets background, text colour and font. |
| Frame doc | A `<style id="t3-theme">` element holds `:root{color-scheme;vars}` plus this base sheet: `html{box-sizing:border-box;padding:8px;background:var(--background);color:var(--foreground);font-family:var(--font-sans);font-size:14px;line-height:1.5;scrollbar-width:none} body{margin:0} code,pre{font-family:var(--font-mono)} :focus-visible{outline:2px solid var(--ring)}`. `--chart-1` is the accent colour, adjusted until it has at least 3:1 contrast against the canvas. |
| Bootstrap script | A ResizeObserver on `documentElement` and `body` sends `ui/notifications/size-changed {height}`. When the page receives `ui/notifications/host-context-changed {theme, styles.variables}` it re-themes in place. Clicks on `http(s)` links send `ui/open-link {url}`. The Escape key is forwarded to the host. |
| Isolation | The page runs in an opaque origin, using CSP `sandbox allow-scripts allow-forms …` and an iframe with `sandbox="allow-scripts allow-forms"`. Height is clamped to 80–2000px. |

### What Fabrik has today and why it fails

| Area | Current state | Problem |
|---|---|---|
| Invocation | Visuals are triggered only by `/visualize`, `@visualize`, or the `visualize` OpenCode subagent. `chatintent` classifies visual verbs as target `visualize`, and `gateChatRequest` (`cli/canvasapi/chat_intent.go:136`) then downgrades that to policy `read`. | Users have to know the subagent. Worse, a turn with policy `read` on Claude runs `--tools "" --disallowedTools *` with **no MCP server at all** (`cli/internal/canvasacp/claude_args.go:237`). On OpenCode, the restricted permission map allows only `fabrik_search`/`fabrik_call` (`turn_policy.go:136`). The result is that "draw me a chart" is exactly the turn type that cannot call any tool. |
| Output format | A ` ```fabrik-widget ` fence rendered by `WidgetBlock` (`gui/frontend/src/components/markdown/widget-block.tsx`). | The widget gets a bordered card with a header, 10px padding, 13px text and a 720px height cap. Its CSP blocks every remote resource. The theme has only 9 custom variables (`--bg --fg …`), so agents that write T3/shadcn variable names get no styling. |
| Tool output placement | MCP-App `ui://` results render inside the collapsed tool step (`stream-step-rows.tsx:229`). | The user doesn't see the visual unless they expand the step. |

---

## Global Constraints

- **No backward compatibility.** Delete these instead of aliasing them: `fabrik-widget` fences, `window.fabrik`, the `fabrik-widget-resize` / `fabrik-mcp-call` / `fabrik-chat-action` / `fabrik-theme-update` messages, the `--bg --surface --fg --danger` variables, `WidgetBlock`, the `visualize` subagent, `/visualize`, `@visualize`, and the `visualize` intent target. Stored chats that contain old fences will show them as plain code blocks, and that is accepted.
- **Tool name** is `chat_render_html`. It must be a **direct** tool in every Fabrik MCP mode and every turn policy (regular, `read`, `tools`, `agent`). It is never reachable only through `fabrik_search`/`fabrik_call`.
- **HTML limit** is 512,000 chars. A larger payload returns error code `html_too_large`.
- **Frame height** is clamped to 80–2000px. Before the first measurement the frame uses the tool's `height`, which defaults to 220.
- **Frame chrome:** an 8px html gutter that the page can override, a transparent html/body background, no border and no card, and base text of 14px / 1.5 in `var(--font-sans)`.
- **iframe:** `sandbox="allow-scripts allow-forms"`. Never add `allow-same-origin` or `allow-top-navigation`.
- **Frame CSP (meta tag):** `default-src 'none'; script-src 'unsafe-inline' https://cdn.jsdelivr.net https://cdnjs.cloudflare.com https://unpkg.com; style-src 'unsafe-inline' https://fonts.googleapis.com; font-src data: https://fonts.gstatic.com; img-src data: blob: https:; connect-src 'none'`.
- **postMessage protocol (MCP-Apps JSON-RPC only):**
  - frame → host: `ui/notifications/size-changed`, `ui/open-link`, `ui/message`, `tools/call`, `ui/initialize`, `ui/notifications/initialized`, `fabrik/notifications/keydown`
  - host → frame: `ui/notifications/host-context-changed`, `ui/notifications/tool-input`, `ui/notifications/tool-result`
- **Theme variable names:** exactly the T3 list in Findings, with no extras.
- **Tool result marker:** the key is `fabrik_html_render`, with fields `id` (string, `hr_` followed by 12 hex characters), `title` (string, 1–200 chars) and `height` (int, already clamped).
- `chat_render_html` is a **display** tool. Add it to `chatReadTool` and to `restrictedToolNames`. Never add it to `claudeFabrikWriteTools`.
- **Gates:**
  - `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`
  - `cd gui && go test ./...`
  - `cd gui/frontend && bun test && bun run typecheck && bun run check`

## Review Focus

1. **A Claude user types "show the issue counts per status as a chart".** The turn should keep `chat_render_html` and render the chart. Pinned in Task 5 by `TestClaudeRestrictedArgsKeepDisplayTool` and in Task 6 by `TestVisualWordingKeepsDefaultRouting`.
2. **The agent passes a full document (`<!doctype html><html><head>…`).** The theme should still apply, and the result must contain only one `<html>`. Pinned in Task 2 by `injects theme into existing head of full document`.
3. **The page sets `height:100vh` or `100%` on `html` or `body`.** The page must not get into a resize loop. Pinned in Task 4 by `TestChatRenderHTML_RejectsVhHeightOnRoot`, and in Task 3 by `clamps runaway size-changed loop`: after 20 growth messages within 1s, the height freezes.
4. **The user toggles light/dark while a frame is mounted.** The page should recolour in place, without a reload and without losing state. Pinned in Task 3 by `re-themes via host-context-changed without srcdoc change`.
5. **The provider wraps the tool output differently** (for example `mcp__fabrik__chat_render_html` or an MCP `content[0].text` envelope), or the chat is reopened after a restart. The frame should still render. Pinned in Task 4 by `TestChatHTMLRenderRoundTrip` and in Task 4b by `detects reference regardless of tool name` and `fetches html by id on mount`.

---

## File Structure

| File | Responsibility |
|---|---|
| `gui/frontend/src/components/markdown/html-frame-theme.ts` (create) | Host CSS vars → T3 variable set, plus the `--chart-1` contrast fix |
| `gui/frontend/src/components/markdown/html-frame-document.ts` (create) | `srcdoc` builder for a fragment or a full document: CSP, base sheet, bootstrap script |
| `gui/frontend/src/components/markdown/html-frame.tsx` (create) | Borderless auto-sized iframe, hover toolbar, MCP-Apps host loop, confirm banner |
| `gui/frontend/src/components/markdown/mcp-app-tools.ts` (create) | Moved from `widget-bridge.ts`: `isReadOnlyMCPTool`, `tokenizeToolName`, `formatToolArgsPreview` |
| `widget-block.tsx`, `widget-block-helpers.ts`, `widget-bridge.ts`, and their tests (delete) | Replaced by the files above |
| `widget-block-banner.tsx` → `html-frame-banner.tsx` (rename) | Confirm bar for `tools/call` (mutating), `ui/message` send and `ui/open-link` |
| `markdown-sanitize.ts`, `markdown-segments.ts`, `rich-markdown.tsx` (modify) | Remove the `fabrik-widget` placeholder, segment and rendering |
| `mcp-app-resource-block.tsx` (modify) | Render with `HtmlFrame` and `chrome="card"` (server badge) |
| `cli/internal/sqlmigrate/sql/canvas/039_chat_html_renders.sql` (create) | Table |
| `cli/internal/canvasstore/chat_html_renders.go` (create) | Insert and get |
| `cli/internal/mcpserver/handlers_html_render.go` (create) | Tool handler and agent-facing description |
| `cli/internal/mcpserver/register.go`, `server.go`, `chat_tools.go` (modify) | Direct registration in every mode |
| `cli/canvasapi/chat_html_renders.go` (create), `gui/rpc_chat.go` (modify) | `ChatService.ReadHTMLRender` |
| `gui/frontend/src/components/agent-stream/html-render-ref.ts`, `turn-html-renders.tsx` (create); `assistant-turn-parts.tsx`, `stream-step-rows.tsx` (modify) | Detect the reference and place the frame above the reply |
| `cli/internal/canvasacp/turn_policy.go`, `claude_args.go`, `runtime.go` (modify) | Keep the display tool on restricted and agent turns |
| `cli/internal/chatintent/*`, `cli/canvasapi/chat_intent.go`, `acp_chat_stream.go` (modify) | Remove the `visualize` target, `/visualize` and the `visualRequest` prefix |
| `cli/internal/canvasacp/runtime.go`, `runtime_opencode.go`, `cli/internal/tmpl/agents/visualize.md`, `install/templates/agents/visualize.md` (modify/delete) | Remove the `visualize` subagent |
| `cli/internal/canvasacp/agent_prompts.go`, `chat_tools.go` (`chatInstructions`), `restrictedTurnGuard`, `cli/internal/tmpl/agents/*.md` and `install/templates/agents/*.md` (modify) | The "Visuals" directive |
| `gui/frontend/src/features/chats/chat-mentions.ts`, slash-command list, `lib/api/mock/mock-workspace.ts`, `lib/chat-agent-badges*` (modify) | Remove `@visualize` and `/visualize` from the UI |

---

### Task 1: T3 theme contract

**Files:**
- Create: `gui/frontend/src/components/markdown/html-frame-theme.ts`
- Test: `gui/frontend/src/components/markdown/html-frame-theme.test.ts`

**Interfaces:**
- Produces: `export interface HtmlFrameTheme { readonly appearance: 'light' | 'dark'; readonly variables: Readonly<Record<string, string>> }`
- Produces: `export function buildHtmlFrameTheme(dark: boolean, read?: (hostVar: string) => string): HtmlFrameTheme`. When `read` is omitted it reads `getComputedStyle(document.documentElement)`.
- Produces: `export function graphicColorOn(color: string, canvas: string): string`, the T3 algorithm. If contrast is below 3:1, step toward white or black in at most 20 increments.
- Produces: `export const HTML_FRAME_THEME_KEYS: readonly string[]`

Host mapping (exact):

| Frame variable | Source |
|---|---|
| `--background` | `--theme-bg-app` |
| `--foreground` | `--theme-text-primary` |
| `--muted` | `--theme-bg-sunken` |
| `--muted-foreground` | `--theme-text-secondary` |
| `--card` | `--theme-surface` |
| `--card-foreground` | `--theme-text-primary` |
| `--popover` | `--theme-surface` |
| `--popover-foreground` | `--theme-text-primary` |
| `--secondary` | `--theme-bg-sunken` |
| `--secondary-foreground` | `--theme-text-primary` |
| `--border` | `--theme-border` |
| `--input` | `--theme-border` |
| `--ring` | `--theme-accent` |
| `--primary` | `--theme-accent-solid` |
| `--primary-foreground` | `--theme-on-accent` |
| `--accent` | `graphicColorOn(--theme-accent, --theme-bg-app)` |
| `--accent-foreground` | `--theme-on-accent` |
| `--accent-surface` | `--theme-accent-subtle` |
| `--accent-surface-foreground` | `--theme-accent-ink` |
| `--destructive` | `--theme-danger` |
| `--destructive-foreground` | `--theme-on-accent` |
| `--destructive-surface` | `--theme-danger-bg` |
| `--warning` | `--theme-warning` |
| `--warning-foreground` | `--theme-text-primary` |
| `--warning-surface` | `--theme-warning-bg` |
| `--success` | `--theme-success` |
| `--success-foreground` | `--theme-success` |
| `--info` | `--theme-info` |
| `--info-foreground` | `--theme-info` |
| `--code-background` | `--theme-bg-sunken` |
| `--code-foreground` | `--theme-text-primary` |
| `--chart-1` | the computed `--accent` |

Fixed values:
- `--chart-2..6`: light mode `#0d9488 #d97706 #9333ea #e11d48 #65a30d`, dark mode `#2dd4bf #fbbf24 #c084fc #fb7185 #a3e635`.
- `--radius: 0.5rem`
- `--font-sans: 'IBM Plex Sans', system-ui, sans-serif`
- `--font-mono: 'JetBrains Mono Variable', Consolas, monospace`

Fallback hex values for each mode are used when the host variable is empty. Copy them from today's `FALLBACK_DARK_PALETTE` and `FALLBACK_LIGHT_PALETTE` before deleting `widget-bridge.ts`.

- [ ] **Step 1: Write failing tests**
  - `exposes every key in both modes`: for each `dark`, every entry of `HTML_FRAME_THEME_KEYS` is non-empty with `read = () => ''`.
  - `no legacy names`: `'--bg' in v` and `'--fg' in v` are both false.
  - `values are injection-safe`: with `read = () => 'red;}</style>'`, no value matches `/[;{}<>]/`.
  - `graphicColorOn lifts low-contrast accent`: `graphicColorOn('#222222', '#18181b')` gives a contrast of at least 3.
  - `appearance follows dark flag`.
- [ ] **Step 2: Run** `cd gui/frontend && bun test src/components/markdown/html-frame-theme.test.ts`. Expect FAIL (module missing).
- [ ] **Step 3: Implement** `html-frame-theme.ts`.
- [ ] **Step 4: Re-run.** Expect PASS.
- [ ] **Step 5: Commit** with message `feat(gui): T3 theme contract for inline HTML frames`.

### Task 2: Frame document builder

**Files:**
- Create: `gui/frontend/src/components/markdown/html-frame-document.ts`
- Test: `gui/frontend/src/components/markdown/html-frame-document.test.ts`

**Interfaces:**
- Consumes: `HtmlFrameTheme` (Task 1).
- Produces: `export function buildHtmlFrameDocument(input: { readonly html: string; readonly theme: HtmlFrameTheme }): string`
- Produces: `export const HTML_FRAME_CSP: string` (the exact value from Global Constraints) and `export const HTML_FRAME_BASE_CSS: string` (T3's base sheet with `background:transparent` on `html`).

Behaviour:
- **Full document.** If the input matches `/<html[\s>]/i`, insert `<meta http-equiv="Content-Security-Policy">`, `<style id="fabrik-theme">` and the bootstrap `<script>` right after the opening `<head>` tag. If there is no `<head>`, create one right after `<html …>`.
- **Fragment.** Otherwise wrap the input in `<!DOCTYPE html><html><head>…</head><body>FRAGMENT</body></html>`.
- **Bootstrap script.** It is one IIFE with no host-specific tokens, and it posts with `window.parent.postMessage(msg,'*')`.
  - Size: a ResizeObserver on `documentElement` and `body` posts `ui/notifications/size-changed {height: ceil(max(scrollHeight, getBoundingClientRect().height))}`, de-duplicated.
  - Theme: `ui/notifications/host-context-changed` rewrites `#fabrik-theme`. It keeps only keys matching `/^--[a-z0-9-]+$/` and strips `[;{}<>]` from values.
  - Links: during the capture phase, a click on an `a[href]` with an `http(s)` URL calls preventDefault and posts `ui/open-link {url}`.
  - Escape: posts `fabrik/notifications/keydown`.

- [ ] **Step 1: Write failing tests**
  - `wraps fragment in themed document`: the output starts with `<!DOCTYPE html>`, contains `id="fabrik-theme"` and `--foreground:`, and contains the fragment exactly once.
  - `injects theme into existing head of full document`: with input `<!doctype html><html><head><title>x</title></head><body><p>hi</p></body></html>`, `/<html/gi` matches once and `fabrik-theme` comes before `<title>`.
  - `adds head when full document lacks one`.
  - `embeds exact CSP`: the output includes `HTML_FRAME_CSP`, and that string contains `connect-src 'none'`.
  - `bootstrap speaks MCP-Apps only`: the output contains `ui/notifications/size-changed`, `ui/open-link` and `ui/notifications/host-context-changed`. It does not contain `fabrik-widget-resize` or `window.fabrik`.
- [ ] **Step 2: Run** `bun test src/components/markdown/html-frame-document.test.ts`. Expect FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Re-run.** Expect PASS.
- [ ] **Step 5: Commit** with message `feat(gui): T3-style frame document with MCP-Apps bootstrap`.

### Task 3: `HtmlFrame` replaces `WidgetBlock`, fence path removed

**Files:**
- Create: `gui/frontend/src/components/markdown/html-frame.tsx` and `html-frame.test.tsx`, and `mcp-app-tools.ts` (move `isReadOnlyMCPTool`, `tokenizeToolName` and `formatToolArgsPreview` there together with their tests out of `widget-bridge.test.ts`).
- Rename: `widget-block-banner.tsx` → `html-frame-banner.tsx`.
- Delete: `widget-block.tsx`, `widget-block-helpers.ts`, `widget-bridge.ts`, `widget-block.test.ts`, `widget-block-bridge.test.tsx`, `widget-bridge.test.ts`.
- Modify:
  - `mcp-app-protocol.ts`: `buildMcpAppInitializeResult` uses `buildHtmlFrameTheme`.
  - `mcp-app-resource-block.tsx`: render `<HtmlFrame chrome="card" serverName=…>`.
  - `markdown-sanitize.ts`, `markdown-segments.ts`, `rich-markdown.tsx`: drop the `fabrik-widget` placeholder, the `widget` segment kind and the `WidgetBlock` branch.
  - Every importer listed by `grep -rl "WidgetBlock\|widget-bridge\|widget-block" src`: rename the prop `onWidgetChatAction` → `onFrameChatAction` and import from the new modules.

**Interfaces:**
- Consumes: `buildHtmlFrameDocument`, `buildHtmlFrameTheme`, `parseMcpAppRpcMessage`, `isReadOnlyMCPTool`.
- Produces: `export interface HtmlFrameProps { readonly html: string; readonly title?: string; readonly heightHint?: number; readonly chrome?: 'bare' | 'card'; readonly serverName?: string; readonly initialToolInput?: Readonly<Record<string, unknown>>; readonly initialToolResult?: unknown; readonly streaming?: boolean; readonly repoPath?: string | null; readonly actionsDisabled?: boolean; readonly chatActionsDisabled?: boolean; readonly disabledMcpServers?: ReadonlySet<string>; readonly onChatAction?: (prompt: string, mode: 'send' | 'draft') => void; readonly class?: string }`
- Produces: `export function HtmlFrame(props: HtmlFrameProps): JSX.Element`

Behaviour:
- **Chrome.** `chrome` defaults to `'bare'`: no border or background, with a hover/focus-within toolbar in the top right holding Source, Copy and Expand (Expand lets the height go to the 2000px cap). `'card'` adds a header that shows the MCP server badge.
- **Height.** Initial height is `clamp(heightHint ?? 220)`. On `size_changed`, height becomes `clamp(h)` within 80–2000.
- **Runaway guard.** More than 20 increasing `size_changed` messages within 1000ms freeze the height and show the meta line `Frame stopped resizing`.
- **Theme changes** post `host-context-changed`, and `srcdoc` stays untracked.
- **Confirmations.** `tools/call`, `ui/message` (send) and `ui/open-link` keep today's confirm and read-only rules, ported verbatim from `widget-block.tsx`.
- **Streaming.** While `streaming` is true, show a 220px skeleton.

- [ ] **Step 1: Write failing tests**
  - `renders bare frame without border by default`.
  - `applies size-changed height within clamp`: 5000 gives `2000px` and 10 gives `80px`.
  - `clamps runaway size-changed loop`: 25 increasing messages; the height stops after the 20th and `Frame stopped resizing` is shown.
  - `re-themes via host-context-changed without srcdoc change`.
  - `ignores messages from other windows`.
  - `mutating tools/call waits for confirm`: port the case from `widget-block-bridge.test.tsx`.
  - `fabrik-widget fence renders as plain code`: in `rich-markdown.test.tsx`, a ` ```fabrik-widget ` block produces a `pre` and no `iframe`.
- [ ] **Step 2: Run** `bun test src/components/markdown`. Expect FAIL.
- [ ] **Step 3: Implement**, delete the old files and fix the importers.
- [ ] **Step 4: Run** `bun test && bun run typecheck && bun run check`. Expect PASS, and `grep -rn "fabrik-widget\|window.fabrik\|WidgetBlock" src` returns nothing.
- [ ] **Step 5: Commit** with message `refactor(gui)!: replace WidgetBlock and fabrik-widget fence with HtmlFrame`.

### Task 4: `chat_render_html` tool, storage and RPC (direct in every MCP mode)

**Files:**
- Create: `cli/internal/sqlmigrate/sql/canvas/039_chat_html_renders.sql`, `cli/internal/canvasstore/chat_html_renders.go` plus `_test.go`, and `cli/internal/mcpserver/handlers_html_render.go` plus `_test.go`.
- Modify:
  - `cli/internal/mcpserver/register.go`: add `registerHTMLRenderTools(s, enabled, cfg)`.
  - `server.go`: add `"chat_render_html"` to the default list and to `knownTools`.
  - `chat_tools.go`: `registerChatTools` also calls `addTool(... "chat_render_html" ...)` directly, and add the tool to `chatReadTool`.
- Create: `cli/canvasapi/chat_html_renders.go`. Modify `gui/rpc_chat.go` and add an override in `gui/remote_access_overrides.go` (view, `chat_session#0`, modelled on `ChatService.ReadArtifact`). Then run `go generate ./...` in `gui`, regenerate the Wails bindings with the repo's bindings task, and add `api.chatReadHtmlRender` in `gui/frontend/src/lib/api`.

**Interfaces:**
- SQL: `CREATE TABLE IF NOT EXISTS canvas_chat_html_renders (id TEXT PRIMARY KEY, session_id TEXT NOT NULL, turn_id TEXT NOT NULL DEFAULT '', title TEXT NOT NULL, html TEXT NOT NULL, height INTEGER NOT NULL, created_at TEXT NOT NULL); CREATE INDEX IF NOT EXISTS idx_chat_html_renders_session ON canvas_chat_html_renders(session_id, created_at);`
- canvasstore:
  - `type ChatHTMLRender struct { ID, SessionID, TurnID, Title, HTML, CreatedAt string; Height int }`
  - `func InsertChatHTMLRender(ctx context.Context, r ChatHTMLRender) (ChatHTMLRender, error)`: generates an ID of the form `hr_` + 12 hex characters when it is empty.
  - `func GetChatHTMLRender(ctx context.Context, sessionID, id string) (ChatHTMLRender, error)`: returns `ErrNotFound` when the session does not match.
- MCP tool `chat_render_html`:
  - Args: `{html?: string, path?: string, title: string, height?: int}`.
  - Result text: the JSON `{"fabrik_html_render":{"id":"hr_…","title":"…","height":N},"message":"Shown inline above your reply. Do not restate, describe or link it."}`.
  - Description, the agent-facing contract (exact intent, final wording is up to the implementer): *"Show a finished HTML page — chart, diagram, dashboard, table, mockup — inline in this chat above your reply. Call it yourself whenever an answer compares numbers, shows a trend, or the user asks for any visual; never describe a visual in text instead, never write it to a file to show it, never start a server. Self-contained: inline `<style>`/`<script>`; scripts only from cdn.jsdelivr.net, cdnjs.cloudflare.com or unpkg.com; no fetch/XHR. Frame is the reply width (~728px desktop, ~360px phone) on the chat background: leave html/body/outer element without background, border, card, banner title or side padding; Fabrik adds an 8px gutter. Use theme variables on :root, not fixed colors: <T3 list>. Fluid widths; wrap wide tables in overflow-x:auto. A box needing its own background gets 16px padding and var(--radius). Give charts fixed pixel heights. Let content set height; vh or 100% height on html/body is rejected. Pass height ≈ expected content height (80–2000)."*
- Validation, in order:
  1. Exactly one of `html` or `path` must be given, otherwise `invalid_request`.
  2. The content must be at most 512,000 chars, otherwise `html_too_large`.
  3. `path` must be absolute and lie under `cfg.RepoPath`, `cfg.Cwd` or `os.TempDir()`, otherwise `path_denied`.
  4. Content matching `/(html|body)[^{]*\{[^}]*height\s*:\s*(100vh|100%)/i` is rejected with `root_height_rejected`.
  5. `title` is trimmed to 1–200 chars, otherwise `invalid_request`.
  6. `height` is clamped to 80–2000, with 220 as the default.
  7. An empty `cfg.SessionID` returns `no_session` with the message "Only available in Fabrik GUI chat".
- RPC: `func (s *ChatService) ReadHTMLRender(sessionID, id string) (*CanvasChatHTMLRender, error)`.

- [ ] **Step 1: Write failing Go tests**
  - `TestChatHTMLRenderRoundTrip`: insert, close and reopen the store via the canvas test helper, then get. The fields match. A get with a different session returns `ErrNotFound`.
  - `TestChatRenderHTML_StoresAndReturnsRef`: the ID has the `hr_` prefix and the height is 220.
  - `TestChatRenderHTML_RejectsBoth`, `TestChatRenderHTML_TooLarge` (512,001 chars), `TestChatRenderHTML_RejectsVhHeightOnRoot` (`<style>body{height:100vh}</style>`), `TestChatRenderHTML_PathOutsideRepoDenied`, `TestChatRenderHTML_NoSession`.
  - `TestChatModeListsRenderHTMLDirectly`: a server built with `RawTools:"chat"` lists exactly `fabrik_search`, `fabrik_call` and `chat_render_html`.
  - `TestDefaultToolsIncludeRenderHTML`.
  - `TestChatReadToolIncludesRenderHTML`.
- [ ] **Step 2: Run** `cd cli && go test ./internal/canvasstore/ ./internal/mcpserver/ -run 'HTMLRender|RenderHTML'`. Expect FAIL.
- [ ] **Step 3: Implement** the migration, store, handler and registrations, then the canvasapi layer, the RPC, the remote-access codegen and the bindings.
- [ ] **Step 4: Run** `cd cli && go test ./... && go vet ./...` and `cd gui && go test ./...` (this includes `remote_pathargs_invariants_test.go`). Expect PASS.
- [ ] **Step 5: Commit** with message `feat(mcp): chat_render_html direct display tool`.

### Task 4b: Show renders above the final reply

**Files:**
- Create: `gui/frontend/src/components/agent-stream/html-render-ref.ts` plus `.test.ts`, and `turn-html-renders.tsx` plus `.test.tsx`.
- Modify:
  - `assistant-turn-parts.tsx`: insert `<TurnHtmlRenders>` immediately before the **last** `text` part. If there is no text part yet, put it at the end.
  - `stream-step-rows.tsx`: a step carrying a reference shows the one-line note "Rendered *title* ↓" instead of its JSON body.

**Interfaces:**
- Consumes: `api.chatReadHtmlRender` (Task 4) and `HtmlFrame` (Task 3).
- Produces: `export interface HtmlRenderRef { readonly id: string; readonly title: string; readonly height: number }`
- Produces: `export function extractHtmlRenderRef(step: { readonly tool?: string; readonly label?: string; readonly body?: string; readonly outputBody?: string }): HtmlRenderRef | null`. It scans `outputBody`, then `body`, for the first JSON object containing `"fabrik_html_render"`, including one nested in an MCP `content[].text` string. It validates the types, the `hr_` prefix and a height between 80 and 2000.
- Produces: `export function TurnHtmlRenders(props: { readonly sessionId: string; readonly refs: readonly HtmlRenderRef[]; readonly streaming: boolean } & Pick<HtmlFrameProps, 'actionsDisabled' | 'chatActionsDisabled' | 'disabledMcpServers' | 'onChatAction'>): JSX.Element`. It fetches each ID once (module-level `Map` cache) and renders `<HtmlFrame chrome="bare" title heightHint>`.

- [ ] **Step 1: Write failing tests**
  - `detects reference regardless of tool name`: the same output is detected for `chat_render_html`, `mcp__fabrik__chat_render_html` and `fabrik_chat_render_html`, and inside a `{"content":[{"type":"text","text":"…"}]}` envelope.
  - `rejects malformed ref`: a missing ID, height 5000, or an ID without the `hr_` prefix all return null.
  - `fetches html by id on mount`: `srcdoc` contains the fetched HTML, and the fetch runs once across two mounts.
  - `places renders above final text`: in `assistant-turn-parts.test.tsx`, the DOM order is frame, then text.
- [ ] **Step 2: Run** `bun test src/components/agent-stream`. Expect FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `bun test && bun run typecheck && bun run check`. Expect PASS.
- [ ] **Step 5: Commit** with message `feat(gui): show chat_render_html pages above the reply`.

### Task 5: Display tool survives every turn policy and provider

**Files:**
- Modify:
  - `cli/internal/canvasacp/turn_policy.go`: append `"chat_render_html"` and `"fabrik_chat_render_html"` to `restrictedToolNames`, and add one sentence to `restrictedTurnGuard`: "You may still show a visual with chat_render_html."
  - `cli/internal/canvasacp/claude_args.go` (the restricted branch at line 237).
  - `cli/internal/canvasacp/runtime.go`: add a writer for `mcp-display.json`.
- Test: `cli/internal/canvasacp/claude_args_test.go`, `claude_restricted_test.go`, `policy_test.go`, `runtime_test.go`

**Interfaces:**
- Produces: `func writeDisplayMCPConfig(runtimeDir, repoPath string, profile RuntimeProfile) (string, error)`. It writes `<runtimeDir>/mcp-display.json` containing only the `fabrik` server. When `isFabrikMCPEnabled(profile)` is false, it writes nothing and returns "".
  - Without the HTTP session, the entry is `standardFabrikMCPServerEntry(repoPath, profile)` with env `FABRIK_MCP_TOOLS=chat_render_html`.
  - With the HTTP session, the same tool restriction is passed through the session's tools parameter, using whatever per-session tool scoping `resolveCanvasMCPSession` already supports. If it supports none, fall back to the stdio entry.
- Claude restricted args become `--bare --strict-mcp-config --mcp-config <runtimeDir>/mcp-display.json --tools "" --allowedTools mcp__fabrik__chat_render_html --output-format stream-json --verbose --include-partial-messages`. `--disallowedTools *` is dropped because a deny overrides the allow. When the display config path is "", the args fall back to today's tool-free args.

- [ ] **Step 1: Write failing tests**
  - `TestClaudeRestrictedArgsKeepDisplayTool`: the args contain `--mcp-config` ending in `mcp-display.json` and `--allowedTools mcp__fabrik__chat_render_html`, and do not contain `--disallowedTools`.
  - `TestClaudeRestrictedArgsFabrikDisabledStaysToolFree`.
  - `TestDisplayMCPConfigOnlyRenderTool`: the written JSON has one server, and its env holds `FABRIK_MCP_TOOLS=chat_render_html`.
  - `TestOpenCodeRestrictedPermissionAllowsRenderHTML`: both `openCodeRestrictedPermission()` and `openCodeRestrictedSessionPermission()` set `fabrik_chat_render_html` to `"allow"`.
- [ ] **Step 2: Run** `cd cli && go test ./internal/canvasacp/ -run 'Restricted|DisplayMCP'`. Expect FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `cd cli && go test ./... && go vet ./...`. Expect PASS.
- [ ] **Step 5: Commit** with message `feat(acp): keep chat_render_html on restricted and agent turns`.

### Task 6: Remove the visualize subagent and routing, and teach every agent the tool

**Files:**
- Modify:
  - `cli/internal/chatintent/{classify.go,commands.go,vocabulary.go}`: delete `visualizeNouns`, `visualizeVerbs`, the `/visualize` command and the `visualize` target, so visual wording is classified like any other answer request.
  - `cli/canvasapi/chat_intent.go`: delete the `r.target == "visualize"` branch.
  - `cli/canvasapi/acp_chat_stream.go`: delete `visualRequest` and its provider-message prefix (lines 24 and 738–741).
  - `cli/internal/canvasacp/runtime.go:59` and `runtime_opencode.go`: delete the `visualize` agent spec and its permission entries (lines 37, 79 and 326–331).
  - Delete `cli/internal/tmpl/agents/visualize.md` and `install/templates/agents/visualize.md`.
  - `cli/internal/flowcatalog/catalog.go`: remove `visualize` references.
  - `gui/frontend/src/features/chats/chat-mentions.ts`, the slash-command list, `features/flows/flow-icons.ts`, `features/graph/gantt/feature-gantt-view.tsx`, `lib/api/mock/mock-workspace.ts`: remove `@visualize` / `/visualize`, then fix the tests that list them.
  - `cli/internal/canvasacp/agent_prompts.go`: append `visualsDirective` to the `Suffix` of every entry in `agentPromptSpecs` that talks to the user (`general canvas discuss architect dispatch build`, plus `openCodeAgentTurnAgent`). Drop "or visualize" from the `canvas` suffix.
  - `cli/internal/mcpserver/chat_tools.go`: append a one-line form of `visualsDirective` to `chatInstructions`, so every provider receives it through the MCP server instructions.
  - `cli/internal/tmpl/agents/{agent,canvas,canvas-general,canvas-discuss,canvas-architect,canvas-dispatch}.md` and their `install/templates/agents/` mirrors: replace every `fabrik-widget` and `visualize` instruction with the directive. Keep ` ```mermaid ` for flow and structure diagrams.
- Test: `cli/internal/chatintent/chatintent_test.go`, `cli/canvasapi/chat_intent_test.go`, `cli/internal/canvasacp/agent_prompts_test.go`, `cli/internal/mcpserver/chat_tools_test.go`, `cli/internal/tmpl/tmpl_test.go`

**Interfaces:**
- Produces: `const visualsDirective = "Visuals: when an answer compares numbers, shows a trend or structure, or the user asks for a chart, diagram, dashboard, table or mockup, call chat_render_html yourself with a self-contained page (theme variables, no outer card, fixed chart heights). Use a fenced mermaid block only for small flow/structure diagrams. Never describe a visual instead of drawing it, never write it to a file to show it, never start a server, and do not restate the rendered page."`

- [ ] **Step 1: Write failing tests**
  - `TestVisualWordingKeepsDefaultRouting`: for "show the issue counts as a chart" and "draw a diagram of the auth flow", `Classify` returns a decision whose target is not `visualize`. In `gateChatRequest`, Claude and OpenCode both reach a policy whose provider args keep `chat_render_html`, which is covered by Task 5.
  - `TestNoVisualizeSlashCommand`: `/visualize foo` is classified as unknown/answer.
  - `TestAgentSuffixesIncludeVisualsDirective`: every user-facing agent's `agentPromptSuffix` contains `chat_render_html`.
  - `TestChatInstructionsMentionRenderHTML`.
  - `TestTemplatesHaveNoFabrikWidget`: no embedded template contains `fabrik-widget` or `@visualize`.
  - `TestRuntimeHasNoVisualizeAgent`.
- [ ] **Step 2: Run** `cd cli && go test ./internal/chatintent/ ./canvasapi/ ./internal/canvasacp/ ./internal/mcpserver/ ./internal/tmpl/`. Expect FAIL.
- [ ] **Step 3: Implement the deletions and the directive**, then update the existing tests that asserted `visualize` behaviour (`chat_intent_test.go`, `chat_references_test.go`, `subagent_run_test.go`, `opencode_test.go`, `runtime_test.go`, `agent_prompts_test.go`, and the frontend `chat-composer.test.ts`, `slash-commands.test.ts`, `use-composer-controller.test.ts`, `chat-agent-badges.test.ts`).
- [ ] **Step 4: Run all the gates** from Global Constraints. Expect PASS, and `grep -rn "visualize\|fabrik-widget" cli gui/frontend/src install --include=*.go --include=*.ts --include=*.tsx --include=*.md` returns nothing outside `.fabrik/`.
- [ ] **Step 5: Commit** with message `feat(agents)!: visuals via chat_render_html tool, drop visualize subagent`.

### Task 7 (optional, after 1–6): `chat_preview_html` self-check

**Files:**
- Create: `cli/internal/htmlframe/frame.go`, the Go source of truth for `HTML_FRAME_CSP` and `HTML_FRAME_BASE_CSS`. Add a parity test that reads the TS file and checks the strings are identical.
- Create: `cli/internal/mcpserver/handlers_html_preview.go` plus `_test.go`.

**Interfaces:**
- Produces: the tool `chat_preview_html({html?|path?, width?: 240..1600 = 728, appearance?: 'light'|'dark'})`. It builds the frame document in Go, writes it to a temp file, and runs the first browser found among `msedge`, `chrome` and `chromium` with `--headless=new --hide-scrollbars --window-size=<w>,2000 --screenshot=<png> file://…`. It returns MCP image content plus `{width}`. If no browser is found it returns `preview_unavailable`, and the tool description says to go straight to `chat_render_html` in that case. Register it directly next to `chat_render_html` in every mode, and add it to `restrictedToolNames`.
- [ ] Tests:
  - `TestPreviewUnavailableWithoutBrowser`: stub `exec.LookPath`.
  - `TestPreviewArgs`: checks the exact argument vector.
  - `TestFrameCSSParityWithFrontend`.
  Then implement, run the gates, and commit with message `feat(mcp): chat_preview_html headless self-check`.

---

## Self-review notes

- **Spec coverage:**
  - T3 tool contract → Task 4.
  - Placement above the reply → Task 4b.
  - Theme → Task 1.
  - Frame doc and bootstrap → Task 2.
  - Bare chrome and height → Task 3.
  - Agents call the tool unprompted, with no subagent → Tasks 5 and 6.
  - Preview → Task 7.
  - Per-width height memo dropped (YAGNI): live ResizeObserver plus `heightHint` is enough.
- **Type consistency:** `HtmlFrameTheme`, `buildHtmlFrameDocument`, `HtmlFrame`/`HtmlFrameProps`, `HtmlRenderRef`, `extractHtmlRenderRef`, `TurnHtmlRenders`, `writeDisplayMCPConfig`, `visualsDirective`. The marker `fabrik_html_render` is the same in Go and TS.
- **Beads:** after approval, create one bead per task with these dependencies:
  - Task 2 depends on 1, Task 3 on 2.
  - Task 4b depends on 3 and 4.
  - Task 5 depends on 4.
  - Task 6 depends on 4b and 5.
  - Optional Task 7 depends on 2 and 4.
