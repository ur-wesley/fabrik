---
wiki_schema: 2
slug: index
title: Overview
kind: index
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - README.md
    - AGENTS.md
    - .fabrik/config.yaml
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Overview

This page explains what `fabrik` does, who it serves, and how its command line, local stores, and desktop app fit together. For component decomposition, see [System Architecture](architecture.md); for day-to-day use, see [Getting Started](getting-started.md) and [Core Concepts](core-concepts.md). For deep dives, see [Issue Tracking](issue-tracking.md), [Persistent Memory](persistent-memory.md), [Code Graph](code-graph.md), [Thinking Canvas](thinking-canvas.md), [Generated Wiki](generated-wiki.md), and [Development Guide](development.md).

## Overview

`fabrik` is a single cross-platform workflow binary that gives engineers and agent-assisted teams one consistent way to orient, plan, build, and remember work across repositories. For the user, it behaves as three connected surfaces: a command line for setup and all state mutations, a set of local embedded stores that own issues, memory, code index, canvas thoughts, and workflow blueprints, and an optional desktop app workbench for visual review and triage.

The first meeting point is setup. A new user or agent runs:

```bash
fabrik setup --dry-run
fabrik setup
fabrik init --apps <selected-apps>
```

`fabrik setup` initializes machine-wide resources and prompts for which agent applications to wire, while `fabrik init [PATH]` creates the per-repository `.fabrik/` directory with `config.yaml`, `docs/`, `specs/`, `flows/`, `issues.db`, and `graph.db`. `fabrik check --json` verifies `.fabrik/issues.db`, `.fabrik/graph.db`, and the machine memory store, `fabrik reset [PATH]` removes wiring from a repo, and `fabrik self-update` and `fabrik self-update --check` update the binary in place. Hub content — workflow method, context text, configuration template, skills index, styleguide, plan and build prompts, named skills and agents — is embedded in the binary and printed on demand without external scripts:

```bash
fabrik show workflow
fabrik show prompt plan
fabrik show skill grill-with-docs
fabrik show agent planner
fabrik list skills
fabrik list agents
fabrik list all
```

The second meeting point is daily work. Issues are the unit of execution:

```bash
fabrik issue ready --json
fabrik issue create "Title" --kind task --priority 2 --acceptance "Done when..."
fabrik issue show <id>
fabrik issue claim <id> --json
fabrik issue move <id> in_review
fabrik issue dep <blocked> <blocker>
fabrik issue note <id> "context"
fabrik history <id>
fabrik issue close <id> --reason "Done"
fabrik sync
fabrik sync push
fabrik sync pull
fabrik vc status
```

`fabrik issue ready` lists only unblocked work, `claim` takes ownership atomically, `move` transitions through `backlog, open, active, in_review, needs_testing, blocked, done, cancelled`, and `sync` exchanges a JSONL snapshot at `.fabrik/export/issues.jsonl` through version control. Agents use the same operations through message-protocol tools such as `issue_ready`, `issue_create`, `issue_dep`, and `issue_claim`, always with `--json` or structured output for programmatic use.

Memory, code understanding, ideation, and orchestration have parallel commands. Memory centers on `fabrik mem check`, `fabrik mem context`, `fabrik mem search "<query>"`, `fabrik mem list`, `fabrik mem save`, `fabrik mem get <id>`, `fabrik mem export`, and `fabrik mem session <start|summary|end|update|delete|timeline|save-prompt|suggest-topic-key|stats|current-project>`, mirrored by tools such as `mem_current_project`, `mem_context`, `mem_search`, `mem_save`, and `mem_session_summary`. Code lookup centers on `fabrik graph build`, `fabrik graph status`, `fabrik graph smart "<question>"`, `fabrik graph context360 <symbol>`, `fabrik graph impact <symbol>`, `fabrik graph trace <from> <to>`, `fabrik graph detect-changes`, `fabrik graph rename <symbol>`, `fabrik graph route-map`, `fabrik graph cypher "<query>"`, `fabrik graph god-nodes`, and `fabrik graph repair-fts`. Ideation centers on `fabrik canvas project <list|create|link|unlink>`, `fabrik canvas board <list|create|cluster|sort>`, `fabrik canvas thought <list|create|update|delete|split|move>`, `fabrik canvas edge <create|delete>`, `fabrik canvas branch <list|create|compare|merge>`, `fabrik canvas decide <classify|score|upsert|commit>`, `fabrik canvas autolink`, `fabrik canvas promote <plan|run>`, `fabrik canvas chat send`, `fabrik canvas handoff`, and `fabrik canvas sync-status`, plus `fabrik flow <list|show|run|connectors>`. Long-running orchestration centers on `fabrik run [--auto -p "goals"]`, `fabrik loop plan`, `fabrik loop build --max 5`, `fabrik mcp` for the stdio message-protocol server, `fabrik listen` for local interface refresh, and `fabrik usage <summary|providers|record|hook>`.

The desktop app mirrors all of this visually. Its workbench provides **Overview**, **Canvas** for spatial ideation with branching, decision scoring, and issue promotion, **Flows** for visual workflow blueprints, **Chats**, **Tasks** as Kanban and table backed by `.fabrik/issues.db`, **Tracker**, **Next**, **Improve**, **Memory** over the machine memory store, **Lookup** over the repository code index, a global **Drop** scratchpad drawer toggled with `Ctrl+D`, an integrated terminal dock, and **Settings** including a **Settings → CLI & MCP** diagnostics view that checks binary presence, message-protocol and snapshot capability, and version parity and offers one-click verified installation into the user-local binary directory.

Sources: [README.md:L3-L5](README.md#L3-L5), [README.md:L31-L33](README.md#L31-L33), [README.md:L42-L49](README.md#L42-L49), [AGENTS.md:L10-L18](AGENTS.md#L10-L18)

## How it works

`fabrik` keeps orchestration, stores, and hub content inside one pure-Go binary with no external runtime dependencies. Templates that `init` and `show` rely on live as embedded sources, the per-repository and machine-wide embedded relational stores hold all durable state, and the desktop app is a thin visual client that shells out to or speaks the same protocol as the command line rather than owning state itself.

```mermaid
flowchart TD
  CLI["cli/cmd/fabrik"] --> ISSUES[".fabrik/issues.db"]
  CLI --> GRAPH[".fabrik/graph.db"]
  CLI --> MEM["memory.db"]
  CLI --> CANVAS["canvas.db"]
  CLI --> FLOWS[".fabrik/flows/"]
  TPL["install/templates/"] --> CLI
  CLI --> SHOW["fabrik show"]
  CLI --> MCP["fabrik mcp"]
  MCP --> AGENTS["mem_context / issue_ready / graph_smart"]
  GUI["fabrik-gui Tasks / Memory / Lookup"] --> CLI
```

`cli/cmd/fabrik` is the entry point and `cli/internal/*` holds the command implementations. On `setup` and `init`, the binary writes instruction files for the selected agent applications, writes `.fabrik/config.yaml`, creates empty `docs/`, `specs/`, and `flows/` directories, initializes `issues.db` and `graph.db`, and ensures machine stores exist. On `show` and `list`, it reads from `install/templates/` embedded at build time, so `workflow`, `readme`, `context`, `config`, `skills-index`, `styleguide`, `prompt plan`, `prompt build`, `skill <name>`, and `agent <name>` are always consistent with the running binary version. Version identity itself lives in a single version file mirrored to command-line, desktop, and packaging manifests through a version-sync script, with releases tagged `v<version>`.

The lifecycle for a unit of work flows through four stores. An idea starts as canvas thoughts and edges in the machine-wide canvas sidecar, optionally organized into branches and scored with `classify|score|upsert|commit`. `canvas autolink` verifies file references against the repository code index and auto-links thoughts, `canvas promote plan` or `canvas promote run` converts a branch into an Epic, Features, and Tasks tree, and `canvas handoff` builds an execution context packet for dispatch. Landing creates linked rows in `.fabrik/issues.db` with kinds `bug, feature, task, epic, chore`, priorities `0` critical through `4` backlog, dependency edges via `issue dep`, and acceptance text via `--acceptance`. Building is `issue ready` to find work with no open blockers, `issue claim` to take it, implementation with quality gates, then `issue move` or `issue close --reason`. Remembering writes durable decisions to the machine memory store via `mem save` and session summaries rather than duplicating prose into issue notes.

Data shapes stay small and explicit. Issues carry identifiers, titles, bodies, kind, priority, status, dependency links, notes, and versioned history visible through `history <id>` and `export`. Memory carries observations with full-text search, paged listing, per-identifier fetch, JSONL export, and session records with `start, summary, end, update, delete, timeline, save-prompt, suggest-topic-key, stats, current-project`. The code index carries symbols, callers and callees, communities, processes, routes joined to handlers, degree and rank signals for hub detection, and a mandatory-`LIMIT` read-only query path for ad hoc inspection. The central design decision is locality: tasks live in the repository so they travel with the branch, decisions and durable context live machine-wide so they accumulate across repositories, and synchronization exchanges plain JSONL snapshots through version control rather than requiring a hosted service.

Sources: [README.md:L52-L52](README.md#L52-L52), [README.md:L166-L174](README.md#L166-L174), [README.md:L180-L188](README.md#L180-L188), [AGENTS.md:L5-L8](AGENTS.md#L5-L8)

## Stores and entry points

Each surface has one authoritative location. Users mutate state through the command line or message-protocol tools; files on disk and the desktop panes are views over those stores.

| Component | Location | Responsibility |
|---|---|---|
| Issues and versioned history | `.fabrik/issues.db` + `.fabrik/export/issues.jsonl` | Per-repository tasks, dependencies, notes, statuses, history; `ready, create, show, claim, move, close, dep, note, history, export, sync` |
| Version-control helper | `fabrik vc <status\|log\|diff\|commit\|branch\|checkout\|merge>` | Repository operations adjacent to issue sync |
| Machine memory | `memory.db` in user-local directory, `FABRIK_MEMORY_DIR` override | Cross-repository observations, session summaries, full-text search; `mem check, context, search, list, save, get, export, session` |
| Repository code index | `.fabrik/graph.db` | Incremental symbol, caller, community, process, and route index; `graph build, status, smart, context360, impact, trace, detect-changes, rename, route-map, cypher, god-nodes, repair-fts` |
| Thinking canvas | `canvas.db` in user-local directory, `FABRIK_CANVAS_DIR` override | Machine-wide boards, thoughts, edges, branches, decisions, promotions, handoffs; `canvas project, board, thought, edge, branch, decide, autolink, promote, chat send, handoff, sync-status` |
| Flow blueprints | `.fabrik/flows/` and user-local `flows/` | Repository and machine-wide executable workflow blueprints; `flow list, show, run, connectors` |
| Desktop workbench | Desktop app panes **Overview, Canvas, Flows, Chats, Tasks, Tracker, Next, Improve, Memory, Lookup, Drop, Settings** | Visual triage over the same stores; **Tasks** over issues store, **Memory** over memory store, **Lookup** over code index, **Settings → CLI & MCP** for binary health |
| Hub content source | `install/templates/` embedded in binary | Single source for `show` and `init` wiring; no shell scripts or external runtimes |

For newcomers the practical order is `check` to confirm health, `mem context` plus `mem search` to orient, `graph smart` or `graph context360` when the repository is indexed, canvas or grill plus an optional product-requirements document at `.fabrik/docs/PRD.md` to align, `issue create` plus `issue dep` to land, `issue ready` through `issue close` to build, and `mem save` plus session summary to remember. Migration from older layouts uses `fabrik migrate --dry-run` to preview and `fabrik migrate --prune` to import legacy issue, graph, and memory data into the native stores.

Sources: [README.md:L54-L68](README.md#L54-L68), [README.md:L71-L82](README.md#L71-L82), [README.md:L84-L99](README.md#L84-L99), [README.md:L101-L116](README.md#L101-L116)

## Configuration and lifecycle controls

Per-repository behavior is driven by `.fabrik/config.yaml`. The file selects which agent applications are wired, which default agent composition is used, how model selection is inherited, whether sessions lock and commit automatically, which tool integrations are enabled, which skills are published, and which named subagent compositions are available.

| Key | Example value | Effect |
|---|---|---|
| `apps` | list of wired application identifiers | Controls which application instruction files `setup` and `init` write and maintain |
| `agent` | default composition name | Selects the default agent path used by orchestration |
| `models.default` | `inherit` | Keeps model choice in each application's picker; orchestration and stores stay model-agnostic |
| `session.auto_lock` | `true` | Locks session context automatically at start |
| `session.auto_commit` | `false` | Prevents implicit commits; handoff reports files and suggests commands instead |
| `tools.rtk` | `true` | Enables noisy-output handling helper |
| `tools.fabrik_mcp` | `true` | Enables message-protocol access to memory, issues, graph, and canvas stores |
| `tools.ponytail` | `true` | Enables standard-library-first minimal-diff implementation helper |
| `tools.jev` | `auto` | Uses decision gates only when the supporting server and key are configured; `true` requires, `false` never uses |
| `skills` | `i-have-adhd, ponytail, rtk-usage, jev-loop, tdd, diagnose, guardrails, grill-with-docs, to-prd, to-issues, to-backlog` | Publishes interview, planning, diagnosis, and backlog skills to wired applications |
| `subagents` | `plan, orchestrator, explore, researcher, briefer, planner, builder, tester, reviewer, style-smells, security, backlog` | Declares available compositions for study, planning, building, testing, review, and backlog grooming |

Lifecycle profiles refine commit and synchronization authority. The default conservative profile uses `fabrik issue` for tracking, reports `git status` and proposed `sync` and `push` commands, and waits for approval. A minimal profile keeps instruction files as pointers and follows the same conservative version-control policy. An explicitly opted-in maintainer profile may close issues, run quality gates, pull with rebase, synchronize, and push as part of session close, but an explicit do-not-commit or do-not-push instruction still wins. Session close always follows the same order: file follow-up issues for remaining work, run quality gates if code changed (`go test ./...`, `go vet ./...`, `go build ./cmd/fabrik` for the command line; guard, check, and test for the desktop frontend, or the single release check task), update issue status, handle version control by active profile, then hand off with changed files, validation, issue status, and any blocked synchronization step.

Sources: [.fabrik/config.yaml:L1-L22](.fabrik/config.yaml#L1-L22), [.fabrik/config.yaml:L23-L35](.fabrik/config.yaml#L23-L35), [.fabrik/config.yaml:L36-L48](.fabrik/config.yaml#L36-L48), [AGENTS.md:L140-L172](AGENTS.md#L140-L172)

## Edge cases and operational notes

Health and staleness are explicit. `fabrik check --json` reports on all three primary stores at once, `fabrik mem check` isolates memory health, and `fabrik graph status` isolates index health. `fabrik graph build --check` exits non-zero when the index is stale so automation can rebuild before answering questions, `fabrik graph detect-changes` maps the working-tree diff to affected symbols, processes, and communities after edits, and `fabrik graph repair-fts` rebuilds full-text and trigram seed tables when search degrades. `canvas sync-status` reconciles linked thoughts with issue status after promotion so the board does not drift from execution truth.

Concurrency and scale favor small, claim-based steps. `issue ready` is the only safe scheduler because it filters out blocked work, `issue claim` is atomic so two workers do not take the same task, and `issue unclaim` releases work without losing history. Priorities default to `2` medium, with `0` reserved for security, data loss, and broken builds, `1` for major features and important defects, `3` for polish, and `4` for backlog ideas. Kinds separate `bug` and `feature` from `task` for tests, docs, and refactoring, `epic` for large decompositions, and `chore` for maintenance. `--acceptance` is the lightweight contract that lets a builder and reviewer agree on completion before implementation starts.

Non-interactive use requires discipline. File operations in automation use forced non-interactive flags so copy, move, and remove never prompt, remote operations use batch mode so they fail fast instead of hanging, and programmatic callers pass `--json` to every read and mutation. Orchestration reflects the same caution: `fabrik run --auto -p "goals"` performs grill, plan, and build without interaction for unattended operation, `fabrik loop plan` runs only the planning wave for review before building, and `fabrik loop build --max 5` caps build iterations so a misconfigured dependency chain cannot loop indefinitely.

Sources: [README.md:L87-L87](README.md#L87-L87), [README.md:L154-L160](README.md#L154-L160), [AGENTS.md:L20-L36](AGENTS.md#L20-L36), [AGENTS.md:L95-L120](AGENTS.md#L95-L120)
