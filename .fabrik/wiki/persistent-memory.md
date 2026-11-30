---
wiki_schema: 2
slug: persistent-memory
title: Persistent Memory
kind: section
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/memory/context.go
    - cli/internal/memory/project.go
    - cli/cmd/fabrik/mem.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Persistent Memory

This page covers how `fabrik` remembers durable knowledge across sessions and machines: observations, sessions, and per-project context with full-text search. For task state and actionable work items, see [Issue Tracking](issue-tracking.md). For step-by-step save and recall workflows, see [Saving Recalling Memories](saving-recalling-memories.md), and for query syntax and agent context loading, see [Memory Search Context](memory-search-context.md).

## Overview

Persistent Memory is the user-facing answer to "don't make me re-explain this repo every session." You save a short, titled note once — a decision, a bugfix story, a pattern, a discovery, or a handoff — and later you, another agent, or another checkout on another machine can list it, search it, or load it as session-start context filtered to the current project.

You meet it almost entirely through `fabrik mem`:

```sh
fabrik mem save --title "Why retries use backoff" --body "Explored gateway timeouts; chosen exponential backoff with jitter to avoid thundering herd." --kind decision
fabrik mem list --limit 40 --project "C:/Arbeit/fabrik"
fabrik mem search "retry backoff" --limit 20 --kind decision
fabrik mem context --project "C:/Arbeit/fabrik"
fabrik mem context --scope project --json
fabrik mem get o-a1b2c3 --json
fabrik mem check
fabrik mem export --json
```

Every command accepts `--json` for machine-readable output. `list` pages with `--limit` (default `40`) and `--offset` (default `0`); `search` takes a free-text `<query>` built from all positional args and defaults to `--limit 20` and `--all-projects=true`. `save` requires `--title` and `--body`, optionally takes `--kind decision|bugfix|pattern|discovery|handoff` (default `discovery`), `--symbol-id`, `--topic-key`, and `--capture-prompt`. `get` requires an id matching `o-<hex>` (for example `o-3f9a`), enforced by `observationIDRe`, and `context` optionally takes `--project` plus `--scope project|personal`. There are no GUI screens, MCP tool names, or config keys in the reviewed sources; all verified behaviour below is CLI plus the `memory` package that backs it.

What is stored in memory versus issues: memory holds *knowledge* — `observations` rows with `id, session_id, project, kind, title, body, symbol_id, created_at` and `sessions` rows with `id, actor, started_at, ended_at, goal, discoveries, accomplished, next_steps, files`. Issues hold *work* — actionable, stateful tickets with blockers and lifecycle. If it needs claiming, reviewing, or closing, it is an issue. If it needs remembering, quoting, or re-loading next month — the reason a retry strategy was chosen, how a flaky failure was fixed, where a pattern lives — it is an observation. Sessions bridge the two by recording the open or most-recent agent goal and next steps alongside the observations created during that session.

Sources: [cli/cmd/fabrik/mem.go:L17-L40](cli/cmd/fabrik/mem.go#L17-L40), [cli/cmd/fabrik/mem.go:L116-L175](cli/cmd/fabrik/mem.go#L116-L175), [cli/cmd/fabrik/mem.go:L177-L234](cli/cmd/fabrik/mem.go#L177-L234), [cli/internal/memory/context.go:L166-L189](cli/internal/memory/context.go#L166-L189)

## How it works

The architecture is deliberately thin: Cobra command constructors in `cli/cmd/fabrik/mem.go` parse flags and delegate to pure data functions in `cli/internal/memory`, which open the machine-wide database, resolve project identity, run parameterised SQL, and print human or JSON output. No daemon, no network call, no background sync in this path — `export` produces a JSONL snapshot the user can move across machines to get cross-machine search.

```mermaid
flowchart TD
  newMemCmd --> newMemContextCmd
  newMemCmd --> newMemSaveCmd
  newMemCmd --> newMemSearchCmd
  newMemCmd --> newMemListCmd
  newMemCmd --> newMemGetCmd
  newMemContextCmd --> Context
  Context --> listProjects
  Context --> matchProjects
  Context --> loadContextSession
  Context --> loadRecentObservations
  Context --> loadAgentContextObservations
  loadAgentContextObservations --> projectFilterSQL
  loadAgentContextObservations --> normalizeProjectKey
  loadRecentObservations --> projectFilterSQL
  loadRecentObservations --> scanObservation
  loadContextSession --> scanSessionRow
  Context --> PrintContext
  Context --> PrintContextJSON
  CurrentProject --> normalizeProjectKey
```

`Context(ctx, opt ContextOptions)` in `cli/internal/memory/context.go` is the central lifecycle. It opens the store read-only via `openDB(ctx, false)`, returns an empty `Observations: []Observation{}` (not nil) if the database handle is absent, then: (1) loads all known project labels with `listProjects` (`SELECT DISTINCT project FROM observations WHERE project != '' ORDER BY project`); (2) if `opt.Project != ""`, resolves it with `matchProjects` and fails with `ErrProjectNotFound` plus a `known: ...` list if nothing matches; (3) counts totals into `ContextResult.Stats` (`ObservationCount` where `deleted_at IS NULL`, `SessionCount` over all sessions); (4) loads the session banner with `loadContextSession(ctx, db, opt.Actor)`; (5) loads observations either via `loadAgentContextObservations` when `AgentDefault && Project == ""` or via `loadRecentObservations(ctx, db, matchedProjects, limit)` otherwise, defaulting `limit` to `20` when `<= 0` and ordering by `created_at DESC LIMIT ?`.

Data shapes are small and explicit. `ContextOptions` carries `Project string`, `Limit int`, `AgentDefault bool`, `Cwd string`, `Actor string`, and `Scope string`. `CurrentProjectResult` carries `Project string` and `Source string`. `Observation` as scanned by `scanObservation` carries `ID`, optional `SessionID` and `SymbolID` (both `sql.NullString` in the row, pointers on the struct), `Project`, `Kind`, `Title`, `Body`, and `CreatedAt`, filtered throughout by `deleted_at IS NULL`. The agent-default path is the only place that deliberately mutates shape for privacy/cost: after loading the full `limit` rows for the current working-directory project, it peeks at `limit*3` global rows, appends foreign-project rows with `Body = ""` (title-only teasers) until `len(full) >= limit`, and skips duplicates by `ID` and same-project rows by `normalizeProjectKey` comparison.

Sources: [cli/internal/memory/context.go:L17-L83](cli/internal/memory/context.go#L17-L83), [cli/internal/memory/context.go:L109-L164](cli/internal/memory/context.go#L109-L164), [cli/internal/memory/context.go:L206-L255](cli/internal/memory/context.go#L206-L255), [cli/cmd/fabrik/mem.go:L87-L114](cli/cmd/fabrik/mem.go#L87-L114)

## Project scoping and identity

How memory is scoped per project: every observation carries a free-text `project` label that is conventionally a repository root path (for example `C:/Arbeit/fabrik`), and every read path filters on that label. Writes derive it from the current directory; reads either filter to one label or search across all labels. This is labelling, not access control — scoping selects relevance, it does not hide rows from `search --all-projects` or from the title-only teasers described above.

| Component | Location | Responsibility |
|---|---|---|
| `CurrentProject` | `cli/internal/memory/project.go:L16-L27` | Resolve effective project from `cwd` → repo root, else `FABRIK_PROJECT`, else `none` |
| `normalizeProjectKey` | `cli/internal/memory/project.go:L31-L46` | Canonicalise separators, cleaning, drive/UNC casing so `C:\Arbeit\fabrik` matches `C:/Arbeit/fabrik` |
| `matchProjects` | `cli/internal/memory/project.go:L49-L61` | Map a user query to stored labels after normalisation; empty query returns nil |
| `projectFilterSQL` | `cli/internal/memory/project.go:L64-L78` | Build `AND project = ?` or `AND project IN (?,?,…)` clause plus args; empty input yields no clause |
| `listProjects` | `cli/internal/memory/context.go:L206-L221` | Enumerate distinct non-empty project labels for validation and `Stats.Projects` |

Resolution order matters. `CurrentProject(cwd)` first falls back to `os.Getwd()` when `cwd == ""`, then asks `store.RepoRoot(cwd)` — if inside a repository it returns `{Project: root, Source: "cwd"}`. Only outside a repository does it consult the `FABRIK_PROJECT` environment variable (`{Project: v, Source: "env"}`), and otherwise returns `{Source: "none"}` with an empty project. `Context` and the agent-default loader reuse the same primitives: `matchProjects(known, query)` never does prefix or fuzzy matching, it requires `normalizeProjectKey(stored) == normalizeProjectKey(query)`, which is why `mem context --project` with a typo fails fast with `fabrik: project not found in memory` and prints the known list rather than silently returning global rows.

`normalizeProjectKey` exists because paths are typed by humans on different platforms. It trims whitespace, records whether the input was UNC (`\\` or `//` prefix), replaces `\` with `/`, applies `path.Clean`, restores the leading `//` for UNC, and lowercases drive-letter (`C:/…`) and UNC keys. `projectFilterSQL(col, projects)` then turns the matched slice into safe SQL: zero projects means no `AND` clause (global read), one project means `AND <col> = ?`, N projects means `AND <col> IN (?,…,?)`. Callers append `ORDER BY created_at DESC LIMIT ?` and pass the limit as the final arg, so pagination is always recency-ordered within the selected scope.

Practical implication: keep one canonical root per repository and always save from inside it. Saving from a subdirectory still labels the observation with the repository root (via `RepoRoot`), but saving with `FABRIK_PROJECT` set outside any repository creates a second label that will never `matchProjects`-equal the root path. If you see two near-identical entries in `Stats.Projects` differing only by separator or drive casing, they are already unified by normalisation at read time; if they differ by more than that, re-save under the canonical label.

Sources: [cli/internal/memory/project.go:L11-L46](cli/internal/memory/project.go#L11-L46), [cli/internal/memory/project.go:L49-L78](cli/internal/memory/project.go#L49-L78), [cli/internal/memory/context.go:L29-L55](cli/internal/memory/context.go#L29-L55)

## Sessions, observations, and search lifecycle

Sessions give observations a narrative home. `loadContextSession(ctx, db, actor)` normalises the actor string via `NormalizeActor`, then tries `SELECT … FROM sessions WHERE ended_at IS NULL AND actor = ? LIMIT 1`. If that hits, the open session for that actor becomes `ContextResult.Session`. If it misses with `sql.ErrNoRows`, it falls back to the single most recent session `ORDER BY started_at DESC LIMIT 1` regardless of actor; if even that misses, `Session` stays nil and `PrintContext` simply omits the banner. `scanSessionRow` maps the nine selected columns (`id, actor, started_at, ended_at, goal, discoveries, accomplished, next_steps, files`) and converts nullable `ended_at` into an optional timestamp that `PrintContext` renders as `session <id> (open|ended)` followed by `goal:` and `next:` lines.

Observations are the durable unit. `loadRecentObservations(ctx, db, projects, limit)` selects `id, session_id, project, kind, title, body, symbol_id, created_at` from `observations WHERE deleted_at IS NULL`, appends the `projectFilterSQL("project", projects)` clause, orders by recency, and scans each row with `scanObservation`, which preserves null `session_id` and `symbol_id` as nil pointers rather than empty strings. `loadAgentContextObservations(ctx, db, cwd, limit)` layers the working-directory heuristic on top: resolve `RepoRoot(cwd)`, `matchProjects` against known labels (falling back to the raw root if unknown so a fresh repo still gets its own rows), load the full-bodied project rows, then backfill with body-stripped global rows as described above. The result is that an agent starting in `C:/Arbeit/fabrik` sees full detail for that repo plus titles from other repos to aid discovery without flooding context.

Search and listing build on the same table but are separate entry points from `Context`. `mem list` pages through `memory.List` with `Project`, `Kind`, `Limit`, `Offset`; `mem search` joins its args into one query string and calls `memory.Search` with `Query, Limit, Offset, Project, Kind, AllProjects` where `AllProjects` defaults to `true` when `--project` is omitted — meaning an unscoped search is intentionally machine-wide. `mem save` writes via `memory.Save` with `Title, Body, Kind, SymbolID, Cwd: repoStartDir(), TopicKey, CapturePrompt`, prints `<id>  <title>` on success, and `mem get <id>` validates against `^o-[0-9a-f]+$` before calling `memory.Get`. The `Scope` field on `ContextOptions` (mirroring `--scope project|personal`) is accepted for compatibility but explicitly does not change filtering in v1 — both scopes read the same table, with `personal` reserved — and the CLI rejects anything other than `""|project|personal` with a usage error.

Sources: [cli/internal/memory/context.go:L85-L204](cli/internal/memory/context.go#L85-L204), [cli/cmd/fabrik/mem.go:L145-L208](cli/cmd/fabrik/mem.go#L145-L208), [cli/internal/memory/context.go:L15-L27](cli/internal/memory/context.go#L15-L27)

## Command surface and output modes

| Command | Key flags (defaults) | Behaviour |
|---|---|---|
| `mem check` | `--json` | Report store health via `memory.Check`; human or JSON |
| `mem context` | `--project ""`, `--scope ""`, `--json` | Agent context: session banner + recent observations; `--scope` must be `project\|personal` |
| `mem list` | `--limit 40`, `--offset 0`, `--project ""`, `--kind ""`, `--json` | Paged observation list |
| `mem search <query>` | `--limit 20`, `--offset 0`, `--project ""`, `--kind ""`, `--all-projects=true`, `--json` | Full-text search; global when `--project` omitted |
| `mem save` | `--title!`, `--body!`, `--kind discovery`, `--symbol-id ""`, `--topic-key ""`, `--capture-prompt ""`, `--json` | Save observation; `!` = required |
| `mem get <id>` | `--json` | Fetch one observation; id must match `o-<hex>` |
| `mem export` | `--json` | Export JSONL snapshot; prints `exported N observations` or `{"observations":N,"path_observations":…}` |

All seven constructors follow the same pattern in `newMem*Cmd`: declare local `asJSON`, `project`, `limit`, `offset`, `kind` variables, bind them with `cmd.Flags().BoolVar/StringVar/IntVar`, and in `RunE` call into `memory.*` then branch on `asJSON` between `Print*` (human) and `Print*JSON` (machine). `PrintContext` renders the session header if present, prints `no observations` for an empty set, and otherwise renders each observation as `[<kind>] <title>`, `project: <project>`, and body plus blank line. `PrintContextJSON` uses an indented encoder (`SetIndent("", "  ")`) over the full `ContextResult`, preserving `Stats.Projects`, counts, session, and observations for scripting. `newMemCmd` also wires `newMemSessionCmd`, `newMemUpdateCmd`, `newMemDeleteCmd`, `newMemTimelineCmd`, `newMemSavePromptCmd`, `newMemSuggestTopicKeyCmd`, `newMemStatsCmd`, and `newMemCurrentProjectCmd`, whose flags and bodies live outside the reviewed files and are therefore not documented here.

Choose the mode by consumer: humans run without `--json` for skimmable `mem context` or `mem search` output; agents and scripts pass `--json` to get stable field names (`project`, `source`, observation ids, counts) without parsing prose. For reproducible agent bootstrapping, prefer `mem context --project "<root>" --json` inside the repo over an unscoped `mem search`, and reserve unscoped search for cross-project discovery ("where did we solve this before?").

Sources: [cli/cmd/fabrik/mem.go:L42-L114](cli/cmd/fabrik/mem.go#L42-L114), [cli/cmd/fabrik/mem.go:L116-L143](cli/cmd/fabrik/mem.go#L116-L143), [cli/internal/memory/context.go:L223-L255](cli/internal/memory/context.go#L223-L255)

## Edge cases and operational limits

Unknown projects fail loudly. If `--project` normalises to nothing known, `Context` returns `ErrProjectNotFound` (`fabrik: project not found in memory`) with a newline-separated `known:` list drawn from `listProjects`. This is intentional: silent fallback to global rows would contaminate agent context with unrelated repos. Fix it by copying the exact label from `mem check`, `mem export --json`, or the error's `known:` list, remembering that matching is normalisation-equality, not substring.

Empty and soft-deleted states are quiet, not errors. A missing database handle yields zero observations rather than an error; a database with no sessions yields a nil `Session`; a filter matching nothing yields `no observations` in human mode or an empty array in JSON. `deleted_at IS NULL` appears in every observation read (`Context` counts, `loadRecentObservations`), so deleted rows never surface in context, list, or search counts, and `listProjects` ignores empty-string projects entirely.

Limits and truncation deserve attention. `Context` coerces any `Limit <= 0` to `20`; the CLI-level defaults differ (`40` for `list`, `20` for `search`), so the same underlying table can appear differently sized depending on entry point. The agent-default backfill caps foreign teasers so `len(full) >= limit` breaks early, and it strips `Body` on those rows — do not assume a missing body means a corrupt row; check `Project` first. `mem get` rejects malformed ids before any I/O (`o-` followed by lowercase hex only), and `mem context --scope` rejects unknown scopes before opening the database, so usage errors surface without side effects.

Sources: [cli/internal/memory/context.go:L29-L83](cli/internal/memory/context.go#L29-L83), [cli/internal/memory/context.go:L109-L149](cli/internal/memory/context.go#L109-L149), [cli/cmd/fabrik/mem.go:L87-L114](cli/cmd/fabrik/mem.go#L87-L114), [cli/cmd/fabrik/mem.go:L210-L234](cli/cmd/fabrik/mem.go#L210-L234)
