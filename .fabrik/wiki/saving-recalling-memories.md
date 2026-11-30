---
wiki_schema: 2
slug: saving-recalling-memories
title: Saving Recalling Memories
kind: topic
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/memory/save.go
    - cli/internal/memory/get.go
    - cli/cmd/fabrik/mem_session.go
    - cli/internal/mcpserver/handlers_mem.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Saving Recalling Memories

This page covers how to durably save decisions and discoveries as observations, retrieve a single memory by its `o-` id, and preserve session handoffs with structured summaries. For the storage model, projects, and retention behind these records, see [Persistent Memory](persistent-memory.md). For full-text and scoped lookup across many memories, see [Memory Search Context](memory-search-context.md).

## Overview

Saving and recalling is the write-then-read half of `fabrik` memory. A user or agent saves a titled note once — a decision, bugfix, pattern, discovery, handoff, or prompt — and later fetches that exact note or carries the whole working session forward into the next session. It is deliberately small: one observation is one title plus one body, optionally tagged with a kind, topic key, and symbol, and automatically stamped with project, session, and creation time.

From the CLI you meet this in the `mem session` group and its sibling `mem` verbs defined alongside it in the same package:

```bash
fabrik mem session start --json
fabrik mem session summary --goal "Ship login fix" --discoveries "Retry loop was unbounded" --accomplished "Added backoff" --next "Add regression test" --files "cli/internal/memory/save.go"
fabrik mem session end --json
fabrik mem update --id o-abc123 --title "New title" --body "Corrected detail"
fabrik mem delete --id o-abc123
fabrik mem timeline --id o-abc123 --limit 5 --project /repo/root
fabrik mem save-prompt --title "Release checklist" --capture-prompt "List steps to cut a release..."
fabrik mem suggest-topic-key --title "Retry Backoff Decision"
fabrik mem stats --json
fabrik mem current-project --json
```

Saving itself validates `--title` and `--body` (title is capped at 200 runes, body at 16000 runes) and accepts `--kind`, `--topic-key`, `--symbol-id`, and `--capture-prompt` as alternate or annotating inputs. Recalling is `Get` by id plus human and JSON printers: the human form prints `[kind] title`, then `project:` when present, then the body.

From MCP clients the same capabilities are exposed through thin handlers in `cli/internal/mcpserver/handlers_mem.go`: `handleMemSave` with input `memSaveIn{title, content, kind, topic_key, capture_prompt, symbol_id}`, `handleMemGetObservation` with input `memGetIn{id}`, and `handleMemSessionSummary` with input `memSessionSummaryIn{goal, discoveries, accomplished, next_steps, files}` plus `handleMemSessionStart`, `handleMemSessionEnd`, `handleMemUpdate`, `handleMemDelete`, `handleMemTimeline`, `handleMemSavePrompt`, `handleMemSuggestTopicKey`, `handleMemStats`, and `handleMemCurrentProject`. The MCP save path maps `content` to `Body` and fills `Cwd` from `os.Getwd()`; the session-summary path maps each non-nil field to a `*Set` flag and rejects an empty summary.

Sources: [cli/cmd/fabrik/mem_session.go:L12-L16](cli/cmd/fabrik/mem_session.go#L12-L16), [cli/cmd/fabrik/mem_session.go:L39-L83](cli/cmd/fabrik/mem_session.go#L39-L83), [cli/internal/memory/save.go:L35-L59](cli/internal/memory/save.go#L35-L59), [cli/internal/mcpserver/handlers_mem.go:L152-L163](cli/internal/mcpserver/handlers_mem.go#L152-L163)

## How it works

The code path is intentionally shallow: Cobra command or MCP handler → `memory` package function → SQLite `observations` row plus full-text row → returned `Observation` struct.

```mermaid
flowchart TD
  A[newMemSessionSummaryCmd<br/>cli/cmd/fabrik/mem_session.go] --> B[SessionSummary<br/>SessionSummaryOptions]
  C[handleMemSave<br/>cli/internal/mcpserver/handlers_mem.go] --> D[Save<br/>cli/internal/memory/save.go]
  E[handleMemGetObservation] --> F[Get<br/>cli/internal/memory/get.go]
  D --> G[SaveOptions<br/>Title Body Kind TopicKey CapturePrompt SymbolID Cwd]
  F --> H[scanObservationRow]
  D --> I[(observations + observations_fts)]
  F --> I
  D --> J[PrintObservationJSON]
  F --> K[PrintGet<br/>PrintGetJSON]
  B --> L[PrintSession<br/>PrintSessionJSON]
```

A save starts in `Save(ctx, SaveOptions)` with trimming and fallback: if `Body` is empty but `CapturePrompt` is present, the capture text becomes the body. Title and body are then required, length-checked in runes (not bytes, so multibyte titles behave predictably), and `Kind` defaults to `discovery` when unset. Only six kinds pass validation: `decision`, `bugfix`, `pattern`, `discovery`, `handoff`, and `prompt`. This closed set keeps later filtering and rendering meaningful — callers cannot invent ad-hoc kinds that downstream UI or search would have to guess about.

Context enrichment happens inside `Save` rather than by the caller. `Cwd` defaults to `os.Getwd()` when empty, then `store.RepoRoot(cwd)` derives the `project` label (empty string when outside a repo). The currently open session is discovered with `SELECT id FROM sessions WHERE ended_at IS NULL LIMIT 1`; if a session is open the observation is linked to it, otherwise it is saved unlinked. Optional `SymbolID` and `TopicKey` are stored as nullable strings. The write itself is a transaction: insert into `observations (id, session_id, project, kind, title, body, topic_key, symbol_id, created_at)` with a fresh `store.NewHashID("o-")` id and UTC `RFC3339` timestamp, look up the `rowid` for that id, insert the matching `observations_fts (rowid, title, body)` full-text entry, then commit. On commit `listen.SignalMemory()` notifies watchers, and the function returns a populated `Observation` including the assigned session, symbol, and topic when set. `PrintObservationJSON` emits that struct as indented JSON.

A recall via `Get(ctx, id)` is a single-row read: `openDB`, then `SELECT id, session_id, project, kind, title, body, topic_key, symbol_id, created_at FROM observations WHERE id = ? AND deleted_at IS NULL`. Soft-deleted rows are invisible by construction. `scanObservationRow` maps the three nullable columns (`session_id`, `topic_key`, `symbol_id`) onto pointer fields only when valid, so absent metadata stays nil rather than empty-string. Missing or deleted ids return `fabrik: observation <id> not found`. `PrintGetJSON` and `PrintGet` are the two renderers callers choose between with `--json`.

Session summaries reuse the same `Cwd`-derived project logic but write session-level fields (`goal`, `discoveries`, `accomplished`, `next_steps`, `files`) instead of observation rows. Both the Cobra path and the MCP path enforce the same invariant — at least one summary field must be set — and both build an options struct with explicit `GoalSet` / `DiscoveriesSet` / `AccomplishedSet` / `NextStepsSet` / `FilesSet` booleans so that an intentionally empty string can be distinguished from an unset flag.

Sources: [cli/internal/memory/save.go:L35-L144](cli/internal/memory/save.go#L35-L144), [cli/internal/memory/get.go:L12-L34](cli/internal/memory/get.go#L12-L34), [cli/internal/mcpserver/handlers_mem.go:L165-L196](cli/internal/mcpserver/handlers_mem.go#L165-L196)

## Saving observations: kinds, limits, and options

Use `Save` whenever an agent or user wants to remember something that should survive the current process: an architecture choice, a root cause, a reusable pattern, or the exact prompt that produced a good result. The MCP entry point takes `title` and `content` as the required pair; the CLI enforces `title` and `body` (or `capture-prompt` as a body substitute). Good titles are short, searchable noun phrases under 200 runes; bodies carry the reasoning, evidence, or reproduction steps up to 16000 runes.

| Field | CLI flag / MCP key | Meaning | Source of truth |
|---|---|---|---|
| `Title` | `--title` / `title` | Required, trimmed, max 200 runes | [cli/internal/memory/save.go:L25-L27](cli/internal/memory/save.go#L25-L27), [cli/internal/mcpserver/handlers_mem.go:L26-L26](cli/internal/mcpserver/handlers_mem.go#L26-L26) |
| `Body` | `--body` / `content` | Required unless capture text fills it, max 16000 runes | [cli/internal/memory/save.go:L27-L27](cli/internal/memory/save.go#L27-L27), [cli/internal/mcpserver/handlers_mem.go:L27-L27](cli/internal/mcpserver/handlers_mem.go#L27-L27) |
| `Kind` | `--kind` / `kind` | One of `decision, bugfix, pattern, discovery, handoff, prompt`; defaults to `discovery` | [cli/internal/memory/save.go:L19-L23](cli/internal/memory/save.go#L19-L23), [cli/internal/memory/save.go:L53-L59](cli/internal/memory/save.go#L53-L59) |
| `TopicKey` | `--topic-key` / `topic_key` | Optional grouping key, trimmed | [cli/internal/memory/save.go:L29-L29](cli/internal/memory/save.go#L29-L29), [cli/internal/mcpserver/handlers_mem.go:L29-L29](cli/internal/mcpserver/handlers_mem.go#L29-L29) |
| `CapturePrompt` | `--capture-prompt` / `capture_prompt` | Falls back to body when body is empty; `save-prompt` requires it | [cli/internal/memory/save.go:L30-L30](cli/internal/memory/save.go#L30-L30), [cli/cmd/fabrik/mem_session.go:L212-L216](cli/cmd/fabrik/mem_session.go#L212-L216) |
| `SymbolID` | `--symbol-id` / `symbol_id` | Optional code-symbol anchor | [cli/internal/memory/save.go:L31-L31](cli/internal/memory/save.go#L31-L31), [cli/internal/mcpserver/handlers_mem.go:L31-L31](cli/internal/mcpserver/handlers_mem.go#L31-L31) |
| `Cwd` | implicit | Working directory used to derive `project`; defaults to `os.Getwd()` | [cli/internal/memory/save.go:L32-L32](cli/internal/memory/save.go#L32-L32), [cli/internal/mcpserver/handlers_mem.go:L153-L158](cli/internal/mcpserver/handlers_mem.go#L153-L158) |

Three behaviors deserve attention. First, the `CapturePrompt`-as-body fallback means prompt-capture flows can call the generic saver without duplicating text into two fields; `save-prompt` builds on this with a dedicated `SavePromptOptions{Title, CapturePrompt, Cwd}` path that requires `--capture-prompt`. Second, project attribution is automatic and forgiving: inside a repository the observation is labeled with the repo root, outside one it saves with an empty project rather than failing. Third, session linkage is opportunistic: if any session row has `ended_at IS NULL`, the new observation points at it; if none exists the save still succeeds and simply returns no `SessionID`. This lets quick one-shot saves work without an explicit `session start`.

Failures are explicit usage errors, not silent truncation: missing title or body, over-length title or body, and unknown kind each return a `fabrik: ...` error before any database handle is opened. Only after validation does `Save` call `ensureDB`, mint the `o-` hash id, and open the insert transaction, so invalid input never creates partial rows or orphan full-text entries.

Sources: [cli/internal/memory/save.go:L19-L33](cli/internal/memory/save.go#L19-L33), [cli/internal/memory/save.go:L35-L83](cli/internal/memory/save.go#L35-L83), [cli/cmd/fabrik/mem_session.go:L192-L217](cli/cmd/fabrik/mem_session.go#L192-L217)

## Recalling one memory, updating it, and looking around it

Retrieval answers "how do I save and retrieve memories?" in its simplest form: keep the returned id and fetch it later. `Save` and the MCP `handleMemSave` return the full `Observation` including `ID` (an `o-` hash), `Project`, `Kind`, `Title`, `Body`, timestamps, and any session, topic, or symbol linkage. `PrintObservationJSON` writes that struct as indented JSON for `--json` callers; human CLI output for updates and prompt saves prints the compact `%s  %s` form of id plus title.

`Get` is the exact-point lookup. It takes only an id string (`memGetIn` marks it required as `observation id o-…`), filters out soft-deleted rows, and returns either the row or a not-found error naming the id. The two printers serve different consumers: `PrintGetJSON` re-emits the struct for scripting, while `PrintGet` renders `[kind] title`, an optional `project:` line, and the raw body for terminal reading. Because `scanObservationRow` preserves nullability, callers can tell "no topic" (nil) apart from "empty topic" without string sniffing.

| Operation | Command / handler | Input | Effect |
|---|---|---|---|
| Read one | `fabrik mem timeline --id` requirement pattern; MCP `handleMemGetObservation` | `ID string` with `jsonschema:"required observation id o-…"` | Returns single `Observation` or not-found error |
| Human render | `PrintGet` | `Observation` | `[kind] title`, `project:`, body |
| JSON render | `PrintGetJSON`, `PrintObservationJSON` | `Observation` | Indented JSON to writer |
| Correct | `fabrik mem update --id --title/--body/--kind/--topic-key/--symbol-id` via `memory.Update` | `UpdateOptions{ID, Title, Body, Kind, TopicKey, SymbolID}` with per-flag changed detection | Patches fields, returns updated observation |
| Remove | `fabrik mem delete --id` via `memory.Delete`; MCP `handleMemDelete` returns `{id, deleted: true}` | `ID string` | Soft-deletes so `Get` hides it |
| Neighbors | `fabrik mem timeline --id --limit 5 --project` via `memory.Timeline`; MCP `handleMemTimeline` | `TimelineOptions{ID, Limit, Project}` | Observations around an id |

`update`, `delete`, and `timeline` complete the recall loop. Updates use `cmd.Flags().Changed(...)` so only explicitly passed flags overwrite stored values — omitting `--body` leaves the body untouched rather than blanking it. Deletes are soft, which is why `Get` must keep its `deleted_at IS NULL` predicate; this preserves history for audit or undelete while keeping normal reads clean. Timelines take the same id plus a per-side neighbor limit (default 5) and optional project filter, and return the focal observation with its surrounding context for "what else was recorded around this decision?" narratives. Suggesting a `topic_key` from a title (`fabrik mem suggest-topic-key --title`, MCP `handleMemSuggestTopicKey` returning `{topic_key}`) helps keep that grouping vocabulary consistent at write time.

Sources: [cli/internal/memory/get.go:L36-L66](cli/internal/memory/get.go#L36-L66), [cli/cmd/fabrik/mem_session.go:L106-L190](cli/cmd/fabrik/mem_session.go#L106-L190), [cli/internal/mcpserver/handlers_mem.go:L198-L204](cli/internal/mcpserver/handlers_mem.go#L198-L204)

## Session summaries: preserving handoffs across sessions

Session summaries answer "how do session summaries preserve handoffs?" They are the mechanism for ending one working session with enough structured context that the next session — possibly days later or on another machine — can resume without re-reading the whole repository. `fabrik mem session start` opens the session that subsequent `Save` calls auto-attach to; `fabrik mem session summary` records progress into named fields; `fabrik mem session end` closes it. `stats` (`observations`, `sessions`, `projects`) and `current-project` (`project` plus `source`) help agents confirm where they are before summarizing.

The summary schema is fixed at five optional-but-at-least-one fields:

| Summary field | CLI flag | MCP key | Intended content |
|---|---|---|---|
| `Goal` | `--goal` | `goal` | What this session set out to do |
| `Discoveries` | `--discoveries` | `discoveries` | Facts, root causes, or constraints learned |
| `Accomplished` | `--accomplished` | `accomplished` | Work completed with file or behavior evidence |
| `NextSteps` | `--next` (CLI) / `next_steps` (MCP) | `next_steps` | Ordered follow-ups for the next session |
| `Files` | `--files` | `files` | Newline-separated file paths touched or relevant |

Both surfaces build the same `SessionSummaryOptions{Cwd, GoalSet/Goal, DiscoveriesSet/Discoveries, AccomplishedSet/Accomplished, NextStepsSet/NextSteps, FilesSet/Files}` shape. The CLI sets each `*Set` boolean only when the corresponding flag was changed, so `--goal ""` explicitly clears while an absent flag leaves the stored goal alone. The MCP handler mirrors this by checking each pointer for nil before setting `opt.*Set = true`. If no field is set (CLI) or all fields are empty strings (MCP), the call fails fast with `fabrik: session summary needs at least one of --goal/--discoveries/--accomplished/--next/--files` and writes nothing. On success `memory.SessionSummary` returns a `Session`, rendered by `PrintSession` for humans or `PrintSessionJSON` for `--json` automation; the MCP handler returns the `Session` struct directly and stamps `Cwd` from the server working directory plus `Actor` from the MCP client name (defaulting to `agent` when unavailable).

In practice a handoff looks like: start a session at the beginning of autonomous work, save `decision` and `discovery` observations as you go (they auto-link to the open session), then before stopping write one summary naming the goal, what was accomplished, and what remains. The next session opens with the prior summary plus targeted `Get` or search lookups for the referenced observation ids, rather than guessing. Because summaries live in the same project-scoped store as observations and carry the acting client identity, they compose with project detection and memory statistics instead of existing as stray markdown files.

Sources: [cli/cmd/fabrik/mem_session.go:L18-L37](cli/cmd/fabrik/mem_session.go#L18-L37), [cli/cmd/fabrik/mem_session.go:L39-L104](cli/cmd/fabrik/mem_session.go#L39-L104), [cli/internal/mcpserver/handlers_mem.go:L62-L68](cli/internal/mcpserver/handlers_mem.go#L62-L68), [cli/internal/mcpserver/handlers_mem.go:L165-L196](cli/internal/mcpserver/handlers_mem.go#L165-L196)
