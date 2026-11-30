# `visualize` Subagent + Inline HTML/Graph Rendering (Fabrik GUI Only)

## Goal Description
Add a **`visualize`** subagent exclusively for **Fabrik GUI** (`gui` + `canvasacp` runtime) that turns repository code, Canvas boards, Fabrik issues, or user data into **inline visual artifacts** — ranging from single UI/data elements and Mermaid diagrams to full interactive multi-card dashboards — rendered directly inside chat messages and subagent output cards.

Today, Fabrik GUI already renders `mermaid` fenced blocks inline via [MermaidBlock](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/mermaid-block.tsx) inside [RichMarkdown](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/rich-markdown.tsx), but has no way to render rich HTML/SVG/CSS/JS elements or dashboards inline, and no dedicated subagent for visual synthesis.

Crucially, `visualize` must **not** be added to [deps.json](file:///c:/Arbeit/fabrik/cli/internal/deps/deps.json) (`subagents`), so `fabrik init` and `plugins/fabrik` never install it into external CLI/IDE harnesses (Cursor CLI, OpenCode CLI, Pi, Antigravity, Gemini CLI). It lives strictly in Fabrik GUI's isolated `~/.fabrik/canvas-runtime` via [runtime.go](file:///c:/Arbeit/fabrik/cli/internal/canvasacp/runtime.go).

---

## Open Questions

> [!IMPORTANT]
> **Q1 — Which markdown fence should trigger inline HTML rendering?**
> - **(A, recommended)** Dedicated ```` ```fabrik-widget ```` fence. Normal ```` ```html ```` blocks in coding chats stay syntax-highlighted copyable code, while `visualize` emits ```` ```fabrik-widget ```` (for HTML/SVG/dashboards) or ```` ```mermaid ```` (for diagrams).
> - **(B)** Render all ```` ```html ```` blocks inline with a Code/Preview toggle. Risk: unexpected iframe rendering when discussing HTML snippets in normal chats.

> [!IMPORTANT]
> **Q2 — Sandbox level for inline HTML?**
> - **(A, recommended)** `<iframe sandbox="allow-scripts" srcdoc="...">` (no `allow-same-origin`, no `allow-top-navigation`, CSP `default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data: blob:;`). Allows interactive tabs, filters, SVG/Canvas charts, and hover tooltips while completely isolating the widget from Wails IPC, cookies, and parent DOM.
> - **(B)** Static HTML/SVG only (strip `<script>`). Safer, but prevents interactive dashboards.

> [!IMPORTANT]
> **Q3 — Invocation surface in GUI?**
> - **(A, recommended)** Subagent-only (`@visualize` or auto-delegated by `canvas`, `discuss`, `architect`, `agent` when the user asks for a chart/diagram/dashboard/UI visual). Keeps the primary agent picker focused on workflow modes.
> - **(B)** Also expose `visualize` in `CANVAS_CHAT_AGENTS` (`agent-picker-popover.tsx`) as a top-level selectable mode.

---

## Architecture

```mermaid
flowchart LR
  U["User in Fabrik GUI Chat"] --> P["Primary GUI Agent (canvas / discuss / architect / agent)"]
  P -->|"delegates via task"| V["visualize subagent (canvas-runtime only)"]
  V -->|"reads repo / graph / issues / board"| D["Data Sources (read-only)"]
  V -->|"emits ```mermaid or ```fabrik-widget"| RM["RichMarkdown"]
  RM -->|"mermaid"| MB["MermaidBlock (existing)"]
  RM -->|"fabrik-widget"| WB["WidgetBlock (sandboxed iframe + auto-height + theme tokens)"]
```

---

## Proposed Changes

### Component 1: GUI-Only `visualize` Subagent & Runtime Wiring (`cli/`)

#### [NEW] [visualize.md](file:///c:/Arbeit/fabrik/cli/internal/tmpl/agents/visualize.md) (and `install/templates/agents/visualize.md`)
- Defines the `visualize` subagent (read-only on repo/board, no `edit`, no `bash`, no `task` delegation).
- Rules:
  - Choose the right format: **`mermaid`** for structural/flow/sequence/ER/state/XY diagrams; **`fabrik-widget`** for single elements (KPI card, status badge, sparkline, comparison table) or full responsive dashboards (CSS Grid, SVG charts, interactive filters/tabs).
  - Self-contained output: inline CSS using injected theme variables (`--bg`, `--surface`, `--fg`, `--muted`, `--border`, `--accent`, `--success`, `--warning`, `--danger`), zero external CDN/network imports (works offline in Wails CSP), clean typography, accessible contrast in both dark and light mode.
  - Data grounding: inspect real repo files (`read`/`glob`/`grep`), `.fabrik/graph.db` (`graph_smart`, `graph_context360`), `issues.db` (`issue_ready`, `issue_list`), or board (`canvas_state`) when asked about project state — never fabricate metrics.
  - Return the fenced ```` ```fabrik-widget ```` or ```` ```mermaid ```` block directly with a 1–2 line summary + `Done/Next` so `SubagentStepView` and the parent chat both render it inline.

#### [MODIFY] [runtime.go](file:///c:/Arbeit/fabrik/cli/internal/canvasacp/runtime.go)
- Add `"visualize"` to `CanvasSubagents`, `allowedSubagents` in `openCodeCanvasPermissions()`, and `openCodeCanvasAgentSpecs()` (using `subagentReadPerm`).
- **Do NOT** add `"visualize"` to `cli/internal/deps/deps.json` so CLI `fabrik init` and external host plugins remain untouched.

#### [MODIFY] [canvas.md](file:///c:/Arbeit/fabrik/cli/internal/tmpl/agents/canvas.md), [agent.md](file:///c:/Arbeit/fabrik/cli/internal/tmpl/agents/agent.md), [opencode.go](file:///c:/Arbeit/fabrik/cli/internal/canvasacp/opencode.go)
- Document `visualize` in the primary GUI agents' delegation list: when the user asks to visualize data, draw a graph/diagram, or build an inline element/dashboard, delegate to `visualize` and include its ```` ```fabrik-widget ```` / ```` ```mermaid ```` output in the response.

#### [MODIFY] [catalog.go](file:///c:/Arbeit/fabrik/cli/internal/flowcatalog/catalog.go), [tmpl_test.go](file:///c:/Arbeit/fabrik/cli/internal/tmpl/tmpl_test.go), [runtime_test.go](file:///c:/Arbeit/fabrik/cli/internal/canvasacp/runtime_test.go)
- Register `"visualize"` metadata in `flowcatalog.agentMeta` (icon `i-mdi-view-dashboard-outline`).
- Add `agents/visualize.md` to `tmpl_test.go` sync pairs and assert `visualize` is materialized in `canvasacp/runtime_test.go` (and absent from `deps.json`).

---

### Component 2: Sandboxed Inline Widget Renderer (`gui/frontend/`)

#### [MODIFY] [markdown-pipeline.ts](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/markdown-pipeline.ts)
- Extend `MarkdownSegment` and `RenderedSegment` with `{ readonly kind: 'widget'; readonly html: string }`.
- Add `rehypeWidgetPlaceholder` (mirroring `rehypeMermaidPlaceholder`) to detect ```` ```fabrik-widget ```` code blocks, base64-encode their payload into `<div data-fabrik-widget="..."></div>`, and allow `data-fabrik-widget` through `rehypeSanitize` (note: the widget's inner HTML is **not** injected into the host DOM — it only travels as an encoded attribute into the sandboxed `iframe` `srcdoc`).
- Update `splitRenderedHtml` to emit `widget` segments alongside `html` and `mermaid` segments.

#### [NEW] [widget-block.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/widget-block.tsx)
- SolidJS component (`WidgetBlock`) following repo UI rules (`splitProps`, `@iconify/tailwind4`, `FastTip`, `bg-raised`, `border-line`):
  - Header bar with icon (`i-mdi-widgets-outline`), `"Visual"` / `"Dashboard"` label, **Source / Preview** toggle, **Copy source** button, and **Expand** (fullscreen modal or taller height) toggle.
  - Renders `<iframe sandbox="allow-scripts" srcdoc={wrappedDoc()} ... />` where `wrappedDoc()` wraps the agent's HTML fragment in a minimal document with:
    - Strict `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data: blob:; font-src data:;">`
    - Base reset + Fabrik theme CSS custom properties synced to `prefers-color-scheme: dark` / light.
    - A tiny `ResizeObserver` script using `window.parent.postMessage({ type: 'fabrik-widget-resize', id, height }, '*')` (validated by widget instance `id` and clamped e.g. `80px..720px`) so single elements stay compact and full dashboards size cleanly without double scrollbars.
  - While `props.streaming === true` and the block is still incomplete, show a clean skeleton/streaming indicator (avoiding iframe reload flicker on every token).

#### [MODIFY] [rich-markdown.tsx](file:///c:/Arbeit/fabrik/gui/frontend/src/components/markdown/rich-markdown.tsx)
- Dispatch `segment().kind === 'widget'` to `<WidgetBlock html={segment().html} streaming={local.streaming} />` (alongside `mermaid` -> `<MermaidBlock />`).

---

## Verification Plan

### Automated Tests
```powershell
# Go CLI & canvasacp runtime tests
cd cli; go test ./...; go vet ./...; go build ./cmd/fabrik

# Frontend unit tests, lint, class-guard, and production build
cd gui/frontend; bun test; bun run check; bun run guard; bun run build
```
New tests to add:
- `cli/internal/canvasacp/runtime_test.go`: verify `visualize` is present in both OpenCode and Cursor canvas runtimes, has `edit: deny` and `bash: deny`, and is **not** in `deps.json`.
- `gui/frontend/src/components/markdown/markdown-pipeline.test.ts`: verify ```` ```fabrik-widget ```` splits into `{ kind: 'widget', html }` while regular ```` ```html ```` stays a highlighted `<pre><code>` block.
- `gui/frontend/src/components/markdown/widget-block.test.tsx`: verify `<iframe sandbox="allow-scripts">` renders `srcdoc` with CSP meta tag and toggles Source/Preview cleanly.

### Manual Verification
1. Open Fabrik GUI (`gui`) and start a Canvas or Workspace chat.
2. Ask: `"@visualize show a dashboard of our open issues by priority"` and `"@visualize draw an architecture diagram of canvasacp"`.
3. Confirm the `fabrik-widget` dashboard renders inline with theme-matched colors and auto-height, `mermaid` renders inline via `MermaidBlock`, and Source/Copy toggles work.
4. Run `fabrik init --dry-run` in a temp dir to verify `visualize` is **not** emitted for CLI/IDE harnesses.
