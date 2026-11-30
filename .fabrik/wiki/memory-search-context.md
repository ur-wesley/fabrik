---
wiki_schema: 2
slug: memory-search-context
title: Memory Search Context
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/memory/search.go
    - cli/internal/memory/fts.go
    - cli/internal/memory/context.go
    - gui/frontend/src/lib/api/issues-memory.ts
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Memory Search Context

This page explains how `fabrik` finds past knowledge with full-text search and how it bundles recent knowledge into an agent-ready context packet. It covers ranking with SQLite FTS5 and BM25, project and kind filtering, cwd-aware context assembly, and how the frontend lists, searches, and inspects the same data. For how observations are created, updated, and deleted, see [Saving Recalling Memories](saving-recalling-memories.md). For the overall storage model, sessions, and lifecycle, see [Persistent Memory](persistent-memory.md).

## Overview

For the user, search answers "what did we already learn about X?" and context answers "what should the agent know right now before it starts?" Search takes a free-text query such as `retry backoff` and returns the best matching observations with titles, bodies, projects, and kinds. Context returns a ready-to-paste bundle: the current open session with its goal and next steps, the N most recent observations, and store-wide counts such as how many observations and sessions exist and which projects are known.

Agents and power users meet this through two MCP tools: `mem_search` for full-text search across observations and `mem_context` for the assembled context packet. The same behavior is shared by the Go library and the desktop GUI. In Go, callers use `Search(ctx, SearchOptions{Query: "retry backoff", Limit: 20, Offset: 0, Kind: "decision"})` and `Context(ctx, ContextOptions{Project: "fabrik", Limit: 20, Actor: "agent", Cwd: "/repo/root"})`, then render with `PrintSearch`, `PrintSearchJSON`, `PrintContext`, or `PrintContextJSON`. In the frontend, the same store is reached through `issuesMemoryApi.searchMemory(repo, query, opts)`, `issuesMemoryApi.getMemContext(repo)`, `issuesMemoryApi.listMemory(repo, opts)`, `issuesMemoryApi.memDetail(repo, id)`, and `issuesMemoryApi.memTimeline(repo, id, limit, project)`, backed by `MemoryService.Search`, `MemoryService.GetContext`, `MemoryService.List`, `MemoryService.Detail`, and `MemoryService.Timeline`.

The key user-visible guarantees are simple. Search is prefix-tolerant and relevance-ranked, not just chronological: `retry` also matches `retries` and `retrying` because every token becomes a quoted prefix term. Empty queries, over-long queries, and queries containing `"` are rejected early with a clear error rather than hitting SQLite. Context never fails just because the store is empty: a fresh machine returns an empty observation list with zeroed stats, while an unknown explicit project fails fast with `ErrProjectNotFound` and a list of known projects so the caller can correct the filter.

Sources: [cli/internal/memory/search.go:L15-L42](cli/internal/memory/search.go#L15-L42), [cli/internal/memory/context.go:L17-L36](cli/internal/memory/context.go#L17-L36), [gui/frontend/src/lib/api/issues-memory.ts:L201-L239](gui/frontend/src/lib/api/issues-memory.ts#L201-L239)

## How it works

Search and context are two thin query layers over the same two tables: `observations` for durable facts and `sessions` for the current working envelope. Search joins `observations` against its FTS5 shadow table `observations_fts` and orders by relevance. Context skips FTS entirely and orders by recency, then adds session and statistics around the rows so an agent can inject the result directly into a system prompt.

```mermaid
graph TD
  SearchOptions --> Search
  Search --> buildFTSQuery
  buildFTSQuery --> ftsQuoteToken
  Search --> observations_fts
  observations_fts --> scanObservation
  Search --> Observation
  ContextOptions --> Context
  Context --> listProjects
  Context --> loadContextSession
  Context --> loadRecentObservations
  Context --> loadAgentContextObservations
  loadAgentContextObservations --> loadRecentObservations
  loadRecentObservations --> scanObservation
  loadContextSession --> scanSessionRow
  Context --> ContextResult
  replaceFTS --> observations_fts
  removeFTS --> observations_fts
  searchMemory --> MemoryService_Search[MemoryService.Search]
  getMemContext --> MemoryService_GetContext[MemoryService.GetContext]
  listMemory --> MemoryService_List[MemoryService.List]
  memTimeline --> MemoryService_Timeline[MemoryService.Timeline]
```

The lifecycle is deliberately boring so every surface stays consistent. A save or update writes `observations.title` and `observations.body` and then calls `replaceFTS` to delete and re-insert the matching `observations_fts` row by `rowid`; a delete calls `removeFTS` for the same row. This keeps the FTS index exactly in sync without triggers. At read time `Search` builds a sanitized FTS `MATCH` string, runs a single `SELECT ... INNER JOIN observations_fts ... WHERE observations_fts MATCH ? AND o.deleted_at IS NULL` query with optional project and kind predicates, and scans each row with `scanObservation`, which maps nullable `session_id` and `symbol_id` into pointers. `Context` opens the same database read-only, resolves the project filter with `listProjects` plus fuzzy `matchProjects`, counts live observations and total sessions for `ContextStats`, loads the session envelope with `loadContextSession`, and then loads observations either by straightforward recency or by the cwd-aware agent path. The GUI does not reimplement any ranking: `searchMemory`, `listMemory`, `getMemContext`, `memDetail`, and `memTimeline` are thin `callResult` wrappers around the backend `MemoryService` that normalize the wire shape for display.

The `Observation` shape is the contract between all of these paths: `id`, optional `session_id`, `project`, `kind`, `title`, `body`, optional `topic_key` and `symbol_id`, and `created_at`. `ContextResult` wraps a list of those plus an optional `Session` pointer with `goal`, `discoveries`, `accomplished`, `next_steps`, and `files`, and a `ContextStats` block with `observation_count`, `session_count`, and the sorted `projects` list. That is why the same row can appear as a search hit, a context item, a list page entry, and a timeline node without transformation.

Sources: [cli/internal/memory/fts.go:L8-L27](cli/internal/memory/fts.go#L8-L27), [cli/internal/memory/search.go:L68-L99](cli/internal/memory/search.go#L68-L99), [cli/internal/memory/context.go:L29-L83](cli/internal/memory/context.go#L29-L83)

## Full-Text Search and Ranking

`Search` ranks in two keys: relevance first, recency second. The SQL tail is always `ORDER BY bm25(observations_fts), o.created_at DESC LIMIT ? OFFSET ?`, so among equally relevant rows the newest wins, and pagination is stable through `Limit` and `Offset`. BM25 here is SQLite's built-in FTS5 ranker over the indexed `title` and `body` columns: rows that mention the terms more often, in shorter fields, and with rarer terms score lower (better) and sort first. There is no vector score, no topic boost, and no per-project boost in this path — filtering is exact, ranking is lexical.

Query construction lives in `buildFTSQuery`. It trims whitespace, rejects an empty query with a usage error, rejects any query containing `"` to prevent FTS syntax injection, rejects queries longer than 200 runes, splits on whitespace with `strings.Fields`, and then turns every token into a quoted prefix term via `ftsQuoteToken`. For example, the user input `retry backoff` becomes `"retry"* "backoff"*`. Quoting disables FTS operators and makes tokens literal, while the trailing `*` gives forgiving autocomplete behavior. `ftsQuoteToken` additionally doubles any embedded quote before wrapping, as defense in depth even though the caller already rejects quotes upstream.

Filtering composes on top of the `MATCH` without affecting the rank expression. If `SearchOptions.Project` is set, `Search` first calls `listProjects`, which runs `SELECT DISTINCT project FROM observations WHERE project != '' ORDER BY project`, then fuzzy-matches the requested string with `matchProjects`. Zero matches return `ErrProjectNotFound` with the known list joined into the message. Matched projects become an `IN`-style predicate via `projectFilterSQL("o.project", matchedProjects)`. If `Project` is empty, the `AllProjects` flag documents the MCP `all_projects` default: results span every project. If `Kind` is set, an additional `AND o.kind = ?` predicate narrows to that kind, which is how callers implement topic-like slicing such as `decision`, `fact`, or `preference` without a separate topic index. Limits default to 20 when unset and are enforced to 1–100; negative offsets are rejected.

| Component | Location | Responsibility |
|---|---|---|
| `SearchOptions` | `cli/internal/memory/search.go` | Carries `Query`, `Limit`, `Offset`, `Project`, `Kind`, `AllProjects` from CLI, MCP, and GUI |
| `buildFTSQuery` + `ftsQuoteToken` | `cli/internal/memory/search.go` | Sanitizes, quotes, and prefix-expands user text into an FTS5 `MATCH` string |
| `observations_fts` join + `bm25(observations_fts)` | `cli/internal/memory/search.go`, `cli/internal/memory/fts.go` | Lexical relevance ranking with recency tiebreak; kept in sync by `replaceFTS` / `removeFTS` |
| `searchMemory` | `gui/frontend/src/lib/api/issues-memory.ts` | Forwards `query`, `project`, `limit`, `offset`, `kind` to `MemoryService.Search` with 20/0 defaults |
| `PrintSearch` / `PrintSearchJSON` | `cli/internal/memory/search.go` | Human rendering as `id title` lines or `no matches`, versus indented JSON array for agents |

A concrete example helps. Searching `SearchOptions{Query: "queue retry", Project: "fabrik", Kind: "", Limit: 20, Offset: 0}` compiles to `MATCH '"queue"* "retry"*'`, filters `o.project` to the fuzzy match for `fabrik`, excludes soft-deleted rows via `o.deleted_at IS NULL`, sorts by BM25 then `created_at DESC`, and scans each hit with `scanObservation`. The frontend equivalent is `searchMemory(repo, "queue retry", {project: "fabrik", limit: 20, offset: 0, kind: ""})`, which defaults missing `limit` to 20 and `offset` to 0 before delegating to the same backend.

Sources: [cli/internal/memory/search.go:L101-L142](cli/internal/memory/search.go#L101-L142), [gui/frontend/src/lib/api/issues-memory.ts:L49-L54](gui/frontend/src/lib/api/issues-memory.ts#L49-L54), [gui/frontend/src/lib/api/issues-memory.ts:L226-L239](gui/frontend/src/lib/api/issues-memory.ts#L226-L239)

## Context Assembly for Agents and Prompts

`Context` builds the "what should I know right now" packet in four steps: resolve scope, count the store, pick the session, and pick the observations. `ContextOptions` carries `Project`, `Limit`, `AgentDefault`, `Cwd`, `Actor`, and `Scope`. `Scope` accepts `project|personal` for MCP compatibility but intentionally changes nothing in v1: both scopes read the same table, with `personal` reserved for future separation. `Limit` defaults to 20 when zero or negative. An explicit `Project` goes through the same `listProjects` plus `matchProjects` resolution as search and fails with `ErrProjectNotFound` when unknown. When the database file does not exist yet, `openDB` returns a nil handle and `Context` short-circuits to an empty `ContextResult` instead of erroring, so first-run agents get valid empty context.

Session selection in `loadContextSession` prefers continuity. It normalizes the actor string, then looks for a single open session for that actor with `WHERE ended_at IS NULL AND actor = ? LIMIT 1`. If none exists, it falls back to the most recently started session of any actor with `ORDER BY started_at DESC LIMIT 1`, and returns nil when the table is empty. `scanSessionRow` maps the row into `Session` with `ended_at` as a nullable string pointer so printers can distinguish `open` from `ended`. `PrintContext` renders exactly that envelope first: `session <id> (open|ended)` followed by `goal:` and `next:` lines when present, then a blank line before observations. This is the piece agents paste above recent facts so follow-up turns recover intent without replaying the whole log.

Observation selection branches on `AgentDefault && Project == ""`. The explicit-project path calls `loadRecentObservations(ctx, db, matchedProjects, limit)`, which is a filtered `SELECT ... FROM observations WHERE deleted_at IS NULL ... ORDER BY created_at DESC LIMIT ?`. That path is chronological, not ranked: it answers recency, while `Search` answers relevance. The agent-default path in `loadAgentContextObservations` is cwd-aware. It resolves `store.RepoRoot(cwd)` to a repository root, fuzzy-matches that root against known projects, loads up to `limit` recent rows for just that project, and then peeks at `limit*3` recent rows across all projects to fill any remaining slots with cross-project titles only. Crucially, those filler rows have `Body` blanked to `""` before appending, and duplicates are skipped with a `seen` map keyed by observation ID. The effect matches the session instruction baked into the MCP server: the current working-directory project arrives with full bodies, other projects arrive as titles so the prompt stays small but still hints at what else exists to `mem_search` for.

The stats block makes the packet self-describing. `Context` fills `ContextStats.Projects` from `listProjects`, `ObservationCount` from `SELECT COUNT(*) FROM observations WHERE deleted_at IS NULL`, and `SessionCount` from `SELECT COUNT(*) FROM sessions`. The GUI surfaces the same packet through `getMemContext`, which calls `MemoryService.GetContext(repo)` and normalizes it with `normalizeMemContext`, and through `listMemory` for paged browsing with explicit `limit`, `offset`, `project`, and `kind`. Detail drill-down uses `memDetail` for a single observation and `memTimeline` for its neighbors, so a context item that arrives body-stripped or truncated can be expanded on demand.

Sources: [cli/internal/memory/context.go:L85-L149](cli/internal/memory/context.go#L85-L149), [cli/internal/memory/context.go:L166-L221](cli/internal/memory/context.go#L166-L221), [gui/frontend/src/lib/api/issues-memory.ts:L201-L224](gui/frontend/src/lib/api/issues-memory.ts#L201-L224)

## Limits, Validation, and Empty States

Both entry points fail early on bad input and degrade gracefully on empty stores. The table below is the contract callers and UI copy should rely on rather than reimplementing.

| Case | Behavior | Where |
|---|---|---|
| Empty query | `clierr.Usage("fabrik: search query is required")` | `cli/internal/memory/search.go` |
| Query contains `"` | `errors.New("fabrik: search query must not contain ...")` | `cli/internal/memory/search.go` |
| Query over 200 runes | `errors.New("fabrik: search query must be at most 200 runes")` | `cli/internal/memory/search.go` |
| `Limit` outside 1–100 | `clierr.Usage("fabrik: --limit must be between 1 and 100")`; zero defaults to 20 | `cli/internal/memory/search.go` |
| `Offset` below 0 | `clierr.Usage("fabrik: --offset must be >= 0")` | `cli/internal/memory/search.go` |
| Unknown `Project` | `ErrProjectNotFound` plus `known: a, b, c` list | `cli/internal/memory/context.go`, `cli/internal/memory/search.go` |
| No database yet | Search returns `[]Observation{}`; context returns empty `ContextResult` | `cli/internal/memory/search.go`, `cli/internal/memory/context.go` |
| No rows matched | CLI prints `no matches` or `no observations`; JSON paths emit empty arrays | `cli/internal/memory/search.go`, `cli/internal/memory/context.go` |

Two subtleties deserve attention. First, soft deletion is enforced in both read paths with `o.deleted_at IS NULL`, and FTS rows are removed eagerly by `removeFTS` on delete, so deleted observations disappear from both search and context without a reindex step. Second, `Scope` is accepted but ignored: passing `personal` does not subset the table today. Callers that need per-user separation should not rely on it yet and should instead filter client-side or wait for the reserved v1 successor. The frontend already models this honestly by exposing `project` and `kind` on `ListMemoryOptions` and `SearchMemoryOptions` but no scope field: `listMemory` and `searchMemory` coerce missing `project` and `kind` to `""` and missing `limit` and `offset` to `20` and `0` before calling the backend, so an unset filter always means "all".

Sources: [cli/internal/memory/search.go:L27-L66](cli/internal/memory/search.go#L27-L66), [cli/internal/memory/context.go:L223-L255](cli/internal/memory/context.go#L223-L255), [gui/frontend/src/lib/api/issues-memory.ts:L42-L54](gui/frontend/src/lib/api/issues-memory.ts#L42-L54)
