---
wiki_schema: 2
slug: architecture
title: System Architecture
kind: architecture
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - DESIGN.md
    - cli/cmd/fabrik/root.go
    - cli/cmd/fabrik/mcp.go
    - cli/internal/mcpserver/server.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# System Architecture

This page explains how `fabrik` composes a Go CLI, SQLite-backed stores, a stdio MCP server, and a SolidJS GUI into one agent workbench. For task workflows, see [Issue Tracking](issue-tracking.md); for memory behavior, see [Persistent Memory](persistent-memory.md); for graph lookup, see [Code Graph](code-graph.md). For the full tool catalog, see [MCP Server Tools](mcp-server.md), for store files and repo versus machine placement, see [Store Landscape](store-landscape.md), and for the command reference, see [CLI Command Surface](cli-entry.md).

## Overview

For the user, `fabrik` is one binary with two faces: a terminal CLI for setup and per-repo work, and a desktop workbench for kanban issues, machine memory, graph lookup, and settings. A new user meets the CLI first to initialize a repo and check native stores for machine memory, repo issues, and repo code graph, then either keeps working in the terminal or opens the GUI and the MCP server to let an agent do the same operations programmatically.

The CLI entry point is `fabrik`, built with Cobra. Verified invocations from the code are:

- `fabrik mcp` — start the stdio MCP server.
- `fabrik --version` or `fabrik -v` — print the CLI version via the shared version template `fabrik {{.Version}}`.
- `fabrik -C /path/to/repo mcp` — run any subcommand against an explicit repo directory instead of walking up for the issue store.

The root command registers subcommand constructors for the whole surface: setup, init, reset, check, update-deps, version, self-update, show, list, run, loop, migrate, listen, mem, issue, graph, wiki, mcp, usage, vc, sync, history, export, canvas, and flow. Of those, only `mcp` spelling is verified on this page; the full spelling and flags live on the child page. The persistent `-C`/`--C` flag takes a repo directory and defaults to walking up for the issue store when empty.

The GUI face is a desktop agent workbench for `fabrik` projects whose four named areas are kanban issues, machine memory, graph lookup, and settings. In daily use that means kanban lanes with flat issue cards, memory list rows, lookup and graph toolbars, project tabs, a command palette with `Theme: …` actions, and `Settings → Workspace → Appearance → Theme`. Theme is a three-value user setting (`System / Light / Dark`) stored in `localStorage` under `fabrik.theme.v1` (`STORAGE_THEME_PREF_KEY`, default `system`); `lib/theme.ts` owns it, `initTheme()` runs in `src/index.tsx` before first render, and `applyTheme()` sets `data-theme` on `<html>`. Runtime tokens live in `gui/frontend/src/index.css`, mapped to Tailwind utilities such as `bg-base`, `text-fg`, and `border-line`.

The MCP face exposes the same stores to agents as tools over stdio. By default the server enables 14 tools: `mem_current_project`, `mem_context`, `mem_search`, `mem_get_observation`, `mem_save`, `mem_session_summary`, `issue_ready`, `issue_show`, `issue_claim`, `issue_transition`, `issue_close`, `graph_smart`, `wiki_read`, and `wiki_search`. An operator widens or narrows that set with one config key, the `FABRIK_MCP_TOOLS` environment variable: empty means defaults, `all` means defaults plus extras, and a comma-separated list means only the known names in that list.

Sources: [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [cli/cmd/fabrik/mcp.go:L8-L16](cli/cmd/fabrik/mcp.go#L8-L16), [cli/internal/mcpserver/server.go:L61-L76](cli/internal/mcpserver/server.go#L61-L76), [DESIGN.md:L115-L127](DESIGN.md#L115-L127)

## How it works

The architecture is a thin-command, thick-store design: Cobra commands parse flags and pick a repo directory, the MCP server adapts the same internal packages as agent tools, SQLite stores hold the durable state, and the SolidJS GUI renders that state with a strict token and primitive system. No business logic lives in the transport; `fabrik mcp`, direct CLI subcommands, and GUI actions converge on the same memory, issue, graph, wiki, canvas, and flow implementations.

```mermaid
graph TD
  newRootCmd["newRootCmd()<br/>cli/cmd/fabrik/root.go"]
  newMCPCmd["newMCPCmd()<br/>cli/cmd/fabrik/mcp.go"]
  Run["Run(ctx)<br/>cli/internal/mcpserver/server.go"]
  NewServer["NewServer()<br/>cli/internal/mcpserver/server.go"]
  EnabledToolNames["EnabledToolNames()<br/>cli/internal/mcpserver/server.go"]
  allTools["allTools()<br/>cli/internal/mcpserver/server.go"]
  defaultTools["defaultTools<br/>cli/internal/mcpserver/server.go"]
  extraTools["extraTools<br/>cli/internal/mcpserver/server.go"]
  knownTools["knownTools<br/>cli/internal/mcpserver/server.go"]
  serverInstructions["serverInstructions<br/>cli/internal/mcpserver/server.go"]

  newRootCmd --> newMCPCmd
  newMCPCmd --> Run
  Run --> NewServer
  NewServer --> EnabledToolNames
  NewServer --> serverInstructions
  EnabledToolNames --> defaultTools
  EnabledToolNames --> allTools
  EnabledToolNames --> knownTools
  allTools --> defaultTools
  allTools --> extraTools
```

Startup for the agent path is a short chain. The Cobra root created by `newRootCmd()` registers `newMCPCmd()` alongside the other subcommands and defines the global `--version` and `-C` flags. Selecting `fabrik mcp` runs `RunE`, which calls `mcpserver.Run(cmd.Context())`. `Run` first calls `memory.EnableSharedPool(true)` so concurrent stdio tool calls share the underlying pool, then starts stdio serving with `runStdio(ctx, NewServer(), os.Stdin, os.Stdout)`. `NewServer()` builds an `mcp.Implementation{Name: "fabrik", Version: version.Get()}`, attaches `serverInstructions` as server instructions, registers the enabled tools via `registerTools(srv, EnabledToolNames())`, and registers static wiki resources via `registerWikiResources(srv)`.

Tool selection is pure string filtering with no network or config-file lookup. `EnabledToolNames()` reads `FABRIK_MCP_TOOLS`, trims whitespace, and branches three ways: empty returns a copy of `defaultTools`; case-insensitive `all` returns `allTools()` (defaults plus every entry in `extraTools`); anything else splits on commas, trims each part, drops empties, and keeps only names present in `knownTools`. The `out []string` accumulator is the only mutable state in that function. `allTools()` copies `defaultTools` and appends `extraTools` in order, so `all` is deterministic and additive rather than a separate list that can drift.

The `serverInstructions` constant is the workflow contract agents see on connect. It prescribes five behaviors in order: start with `mem_current_project` then `mem_context` (current working directory project gets full bodies, other projects get titles) and treat `mem_search` as machine-wide; answer code and architecture questions from `wiki_read`/`wiki_search` when `.fabrik/wiki` exists and `graph_smart` when `.fabrik/graph.db` exists instead of grepping the whole repo; run the work queue as `issue_claim` (omit id for claim-next) then `issue_show`, implement, then `issue_transition` to `in_review` or `needs_testing` or `issue_close` as assignee; hand off with `mem_session_summary` and `mem_save`; and never auto-sync in a shared repo — a human or script runs `fabrik sync`.

The GUI path does not go through `Run` or `NewServer`, but it renders the same conceptual stores. The design file frames the GUI as panes, panels, and docked sheets over issues, memory, graph, and settings, with primitives in `gui/frontend/src/components/ui/` (`Button`, `Input`, `Textarea`, `SelectField`, `ComboboxField`, `Badge`, `Card`, `Dialog*`, `Tabs*`, `GlassHint`), status color resolved only through `lib/status-tone.ts` (`issueStatusTone`, `runStatusTone`, `priorityTone`, `kindTone`, `diffStatusTone` plus `toneTextClass`, `toneDotClass`, `toneTintClass`, `toneBadgeVariant`), and every shortcut hint routed through `Kbd` and the `lib/hotkey-catalog.ts` catalog so labels follow user rebinds.

Sources: [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [cli/cmd/fabrik/mcp.go:L8-L16](cli/cmd/fabrik/mcp.go#L8-L16), [cli/internal/mcpserver/server.go:L13-L59](cli/internal/mcpserver/server.go#L13-L59), [DESIGN.md:L273-L327](DESIGN.md#L273-L327)

## Layering: CLI, MCP server, stores, and GUI

The layers separate parsing, agent adaptation, durability, and presentation. The CLI owns argument parsing and repo scoping; the MCP server owns agent-tool adaptation and instruction; the stores own durability and querying; the GUI owns rendering, theming, and interaction primitives. A user command, an agent tool call, and a GUI action that touch the same issue or memory end up in the same underlying state even though they enter through different doors.

| Component | Location | Responsibility |
|---|---|---|
| Root command | `cli/cmd/fabrik/root.go` (`newRootCmd`) | Define `fabrik` usage, version template, persistent `--version` and `-C` flags, register all subcommand constructors |
| MCP subcommand | `cli/cmd/fabrik/mcp.go` (`newMCPCmd`) | Expose `fabrik mcp` as a stdio MCP server via `mcpserver.Run` |
| Server factory | `cli/internal/mcpserver/server.go` (`NewServer`, `Run`) | Build `mcp.Server` with implementation name/version, instructions, tool registration, wiki resources, shared pool + stdio transport |
| Tool gate | `cli/internal/mcpserver/server.go` (`EnabledToolNames`, `allTools`, `defaultTools`, `extraTools`, `knownTools`) | Decide which tool names are registered from `FABRIK_MCP_TOOLS` |
| Agent workflow contract | `cli/internal/mcpserver/server.go` (`serverInstructions`) | Tell agents the memory-first, wiki/graph-first, claim-to-close, save-and-summarize order of operations |
| Store families | Root long description + `mem`/`issue`/`graph`/`wiki`/`canvas`/`flow` constructors | Hold machine memory, repo issues, repo code graph, generated wiki, canvas boards, and flows as native stores |
| Workbench shell | `DESIGN.md` overview + `gui/frontend/src/index.tsx`, `lib/theme.ts` | Render kanban issues, machine memory, graph lookup, settings; own `System / Light / Dark` theme lifecycle |
| Design tokens | `gui/frontend/src/index.css` (`@theme inline`) | Map `--theme-*`, `--cp-*`, `--fabrik-*` to utilities (`bg-base`, `text-fg`, `bg-panel`, `bg-card`, `bg-accent`, status tones) |
| Interaction primitives | `gui/frontend/src/components/ui/` | Provide `Button`, `IconButton`, `Dialog`, `Popover`, `Tabs`, `Command`, `Badge`/`StatusBadge`/`StatusDot`, fields, menus, tooltips |

A concrete trace helps. An agent connected over stdio calls `mem_context` to learn the current project, `graph_smart` or `wiki_search` to locate code before editing, `issue_claim` with no id to take the next ready issue, `issue_show` to read acceptance criteria, then `issue_transition` or `issue_close` after implementing, and finally `mem_save` plus `mem_session_summary` to persist decisions. A human doing the same task in the GUI opens the kanban lane, clicks the issue card to read the same fields, uses the lookup/graph toolbar instead of `graph_smart`, and relies on the same store state the agent would have claimed. A terminal-only user runs the corresponding `mem`, `issue`, `graph`, and `wiki` subcommand families registered on the root; the MCP server exists so the agent path does not need to shell out to those subcommands.

The layering decision that matters most is that the MCP server registers tools but does not duplicate store logic. `registerTools(srv, EnabledToolNames())` is a binding step: the allowlist decides visibility, the underlying `mem_*`, `issue_*`, `graph_*`, `wiki_*`, `canvas_*`, and `flow_*` implementations decide behavior. That is why `defaultTools` can stay small (14 everyday memory, queue, graph, and wiki reads) while `extraTools` carries the long tail of mutations, history, deep graph queries, canvas operations, flow runs, and MCP passthrough (`mcp_discover`, `mcp_list_tools`, `mcp_call_tool`) without changing the server lifecycle.

Sources: [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [cli/internal/mcpserver/server.go:L19-L51](cli/internal/mcpserver/server.go#L19-L51), [cli/internal/mcpserver/server.go:L78-L128](cli/internal/mcpserver/server.go#L78-L128), [DESIGN.md:L115-L149](DESIGN.md#L115-L149)

## State placement: repo-local versus machine-global

State placement answers where data lives when the user switches repos or machines. The rule verified in the code is two-sided: repo-local state travels with the checkout and is scoped by the `-C` directory or upward store discovery; machine-global state stays on the workstation and spans projects. The root long description names both sides in one sentence — native stores for machine memory, repo issues, and repo code graph — and the MCP instructions enforce the split at query time by distinguishing current-project full bodies from other-project titles and by calling `mem_search` machine-wide.

Repo-local state is what a teammate gets after cloning and initializing. The two explicit filesystem markers in the required code are `.fabrik/wiki` (consult `wiki_read`/`wiki_search` when it exists) and `.fabrik/graph.db` (consult `graph_smart` when it exists). The `-C`/`--C` repo directory flag exists so commands and the MCP server can be pointed at an explicit checkout; when it is empty, the issue store is found by walking up from the current directory. The practical consequence is that issue queues, code graphs, generated wikis, canvas boards, and flow definitions follow the repo: checking out a different branch or opening a different folder changes what `issue_ready`, `graph_smart`, `wiki_search`, and canvas tools see.

Machine-global state is what follows the user across repos on one machine. Memory tools (`mem_current_project`, `mem_context`, `mem_search`, `mem_save`, `mem_session_summary`, `mem_get_observation` and the session, stats, timeline, and prompt extras) operate at machine scope: `mem_context` returns full bodies for the current working directory project but only titles for other projects, and `mem_search` searches machine-wide. That lets an agent recall a decision made in repo A while working in repo B without copying memory files between checkouts. The desktop GUI mirrors the split: project tabs and per-repo panes show repo-local issues and graph results, while memory views and the command palette surface cross-project recall.

The sync boundary follows the same split. `serverInstructions` states that in a shared repo a human or script runs `fabrik sync` and MCP does not auto-sync. In other words, repo-local stores converge through an explicit user-invoked sync operation (registered on the root as the sync family), while machine memory never needs repo sync because it never lived in the repo. Agents must therefore treat repo reads as potentially stale until the user syncs, and must never attempt to push repo state themselves.

For storage details beyond this page — exact SQLite filenames, export formats, and per-store lifecycles — the child pages are authoritative. The takeaway here is the placement mental model: if losing the repo checkout would lose it, it is repo-local (issues, graph, wiki, canvas, flows); if it survives switching checkouts on the same machine, it is machine-global (memory, observations, session summaries).

Sources: [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [cli/internal/mcpserver/server.go:L13-L17](cli/internal/mcpserver/server.go#L13-L17), [cli/internal/mcpserver/server.go:L61-L76](cli/internal/mcpserver/server.go#L61-L76), [DESIGN.md:L115-L127](DESIGN.md#L115-L127)

## Configuration and operational edge cases

There are only two operator-facing knobs verified on this page, and both fail closed. The first is `FABRIK_MCP_TOOLS`. When unset or blank, the server registers exactly `defaultTools` — the safe everyday set that can read memory, claim and close queued work, consult the graph and wiki, and hand off session summaries. When set to `all` (any casing), the server registers `allTools()`, which is defaults plus every `extraTools` entry including destructive or broad operations such as `mem_delete`, `issue_create`, `issue_update`, `issue_dep`, `graph_build`, `graph_rename`, `graph_cypher`, `canvas_patch`, `canvas_promote`, `canvas_queue`, `flow_run`, `flow_save`, and `wiki_build`. When set to a comma-separated list, the server registers only entries that appear in `knownTools`; unknown names, empty segments from trailing commas, and surrounding whitespace are silently dropped. A typo therefore narrows the server rather than crashing it, but it can also confuse an agent that expects a tool the allowlist filtered out — the fix is to correct the variable and reconnect, since tool registration happens once in `NewServer()`.

The second knob is theme preference. `fabrik.theme.v1` in `localStorage` holds `system`, `light`, or `dark` (default `system`); `initTheme()` applies it before first render to avoid a flash, `applyTheme()` maps it to `data-theme` on `<html>` (`light`/`dark`, removed for `system` so `prefers-color-scheme` decides), and JS consumers such as graph, terminal, diff, and widget frames must read `resolvedTheme()` or `isDarkTheme()` rather than calling `matchMedia` directly. The two dark selectors (`:root:not([data-theme='light'])` for system-dark and `:root[data-theme='dark']` for explicit dark) carry identical token values and must be kept in sync; when the CSS and the design file disagree, the CSS wins. Users change the value in `Settings → Workspace → Appearance → Theme` or via the command palette `Theme: …` actions.

Three edge cases follow from the layering. First, running `fabrik -C /wrong/dir mcp` scopes every repo-local tool to the wrong checkout while machine memory still answers correctly, which looks like the agent forgetting the project when it is actually scoped elsewhere. Second, asking code questions in a fresh clone before the graph or wiki exist means `graph_smart` and `wiki_read`/`wiki_search` have nothing to consult; the instructions say to consult them when the backing files exist, so agents should check existence rather than treating an empty answer as authoritative. Third, GUI class hygiene is enforced by `bun run guard` (run after `oxlint` and `oxfmt` via `bun run check`): raw CSS variables, arbitrary hex colors, `color-mix()` in components, bare radius and text sizes, raw Kobalte imports outside `components/ui/`, raw `<button>` elements, and legacy surface classes fail or warn with per-rule severities, with a one-spot `guard-allow <rule-id>: <reason>` escape hatch. New GUI work that ignores the token and primitive rules will break the build even when the underlying stores are healthy.

| Option / key | Location | Effect |
|---|---|---|
| `FABRIK_MCP_TOOLS=""` (unset/blank) | `cli/internal/mcpserver/server.go` (`EnabledToolNames`) | Register `defaultTools` (14 tools) |
| `FABRIK_MCP_TOOLS="all"` | `cli/internal/mcpserver/server.go` (`EnabledToolNames`, `allTools`) | Register defaults plus all `extraTools` |
| `FABRIK_MCP_TOOLS="mem_context,issue_ready,..."` | `cli/internal/mcpserver/server.go` (`EnabledToolNames`, `knownTools`) | Register only listed known tools; unknowns ignored |
| `-C` / `--C <dir>` | `cli/cmd/fabrik/root.go` (`newRootCmd`) | Scope repo directory; empty walks up for issue store |
| `-v` / `--version` | `cli/cmd/fabrik/root.go` (`newRootCmd`) | Print `fabrik {{.Version}}` |
| `fabrik.theme.v1` (`STORAGE_THEME_PREF_KEY`) | `DESIGN.md` + `lib/theme.ts` | Persist `system`/`light`/`dark` theme preference |

Sources: [cli/internal/mcpserver/server.go:L32-L59](cli/internal/mcpserver/server.go#L32-L59), [cli/internal/mcpserver/server.go:L130-L151](cli/internal/mcpserver/server.go#L130-L151), [cli/cmd/fabrik/root.go:L19-L22](cli/cmd/fabrik/root.go#L19-L22), [DESIGN.md:L119-L127](DESIGN.md#L119-L127)
