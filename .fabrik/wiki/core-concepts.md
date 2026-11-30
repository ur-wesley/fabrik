---
wiki_schema: 2
slug: core-concepts
title: Core Concepts
kind: topic
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - README.md
    - DESIGN.md
    - PLAYBOOK.md
    - .fabrik/config.yaml
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Core Concepts

This page explains the six core objects — issues, memory, graphs, canvas boards, flows, and wikis — and how they form one loop from vague idea to tracked work to durable knowledge. For hands-on setup and first commands, see [Getting Started](getting-started.md). For a high-level tour of what the system is, see [Overview](index.md).

## Overview

For the user, `fabrik` feels like one workflow with several faces: you sketch ideas on a board, land them as tracked work, build them in order, and keep what you learned for next time. You meet issues in the **Tasks** screen, which shows a Kanban view and a table view backed by `.fabrik/issues.db`. You meet memory in the **Memory** screen backed by `~/.fabrik/memory.db`. You meet code understanding in the **Lookup** screen backed by `.fabrik/graph.db`. You meet ideation in the **Canvas** screen backed by `~/.fabrik/canvas.db`, repeatable automation in the **Flows** screen backed by `.fabrik/flows/` and `~/.fabrik/flows/`, progress watching in **Tracker**, inbox triage in **Next**, follow-ups in **Improve**, conversation in **Chats**, project status in **Overview**, a global **Drop** scratchpad drawer on `Ctrl+D` plus an integrated terminal dock, and diagnostics in **Settings**.

The same objects are reachable from the command line and from agents. Typical invocations you can copy are:

```bash
fabrik check --json
fabrik issue ready --json
fabrik issue create "Slice vertical feature" --kind task --priority 2
fabrik issue show <id>
fabrik issue claim <id>
fabrik issue move <id> in_review
fabrik issue close <id> --reason "Done"
fabrik issue dep <blocked> <blocker>
fabrik issue note <id> "found edge case"
fabrik mem context
fabrik mem search "<query>"
fabrik mem save
fabrik graph smart "<question>"
fabrik graph context360 <symbol>
fabrik graph impact <symbol>
fabrik canvas board list
fabrik canvas thought create
fabrik canvas promote run
fabrik canvas handoff
fabrik flow list
fabrik flow run
fabrik run --auto -p "goals"
fabrik loop build --max 5
fabrik mcp
```

Agents use the same stores through the `fabrik mcp` server with tool families `mem_*`, `issue_*`, `graph_*`, `canvas_*`, and `mcp_*`, including `mem_current_project`, `mem_context`, `mem_search`, `mem_save`, `mem_session_summary`, `graph_smart`, `graph_context360`, `issue_ready`, `issue_create`, `issue_dep`, `issue_claim`, and `issue_close`. Configuration that controls which capabilities and helpers are on lives in `.fabrik/config.yaml` under keys `apps`, `agent`, `models.default`, `session.auto_lock`, `session.auto_commit`, `tools.rtk`, `tools.fabrik_mcp`, `tools.ponytail`, `tools.jev`, `skills`, and `subagents`.

Sources: [README.md:L31-L52](README.md#L31-L52), [README.md:L120-L136](README.md#L120-L136), [.fabrik/config.yaml:L1-L22](.fabrik/config.yaml#L1-L22)

## How it works

Architecturally, `fabrik` is a single binary plus an optional desktop workbench that both read and write the same on-disk stores. There is no remote service in the loop: per-repository state lives under `.fabrik/`, machine-wide state lives under `~/.fabrik/`, and hub content such as workflows, prompts, skills, and agents is embedded in the binary and printed on demand with `fabrik show <key> [name]` and listed with `fabrik list <skills|agents|all>`. `fabrik check --json` reports the health of `.fabrik/issues.db`, `.fabrik/graph.db`, and `~/.fabrik/memory.db`; `fabrik mem check` reports the health of the memory store; `fabrik graph status` reports index health; and the workbench shows a non-blocking banner with **Settings → CLI & MCP** diagnostics when the binary is missing or out of date.

```mermaid
graph TD
  specs[".fabrik/specs/<slug>.md"]
  docs[".fabrik/docs/PRD.md"]
  config[".fabrik/config.yaml"]
  issues[".fabrik/issues.db"]
  export[".fabrik/export/issues.jsonl"]
  memory["~/.fabrik/memory.db"]
  graphdb[".fabrik/graph.db"]
  canvasdb["~/.fabrik/canvas.db"]
  repoflows[".fabrik/flows/"]
  machineflows["~/.fabrik/flows/"]
  cli["cli/cmd/fabrik"]
  mcp["fabrik mcp"]

  cli --> config
  cli --> issues
  issues --> export
  cli --> graphdb
  cli --> memory
  cli --> canvasdb
  cli --> specs
  cli --> docs
  cli --> repoflows
  cli --> machineflows
  mcp --> issues
  mcp --> memory
  mcp --> graphdb
  mcp --> canvasdb
  specs --> issues
  canvasdb --> issues
  graphdb --> canvasdb
  memory --> specs
```

The lifecycle is orient, align and ideate, land, build, remember. Orient loads machine memory with `fabrik mem context` and `fabrik mem search "<query>"` and, when the repository index exists, code facts with `fabrik graph smart "<question>"`, `fabrik graph context360 <symbol>`, `fabrik graph impact <symbol>`, `fabrik graph trace <from> <to>`, and `fabrik graph route-map`. Align and ideate produces `.fabrik/specs/<slug>.md` for review and optionally `.fabrik/docs/PRD.md`, or explores alternatives on a canvas board with `fabrik canvas board <list|create|cluster|sort>`, `fabrik canvas thought <list|create|update|delete|split|move>`, `fabrik canvas edge <create|delete>`, and `fabrik canvas branch <list|create|compare|merge>`. Land turns the approved plan into a dependency-aware tree with `fabrik issue create` and `fabrik issue dep <blocked> <blocker>`. Build drains that tree with `fabrik issue ready`, `fabrik issue claim <id>`, work, then `fabrik issue move <id> <status>` or `fabrik issue close <id> --reason "Done"`, where status is one of `backlog, open, active, in_review, needs_testing, blocked, done, cancelled`. Remember writes durable decisions with `fabrik mem save` and session summaries, never by duplicating facts into issue notes.

Data shapes follow scope on purpose. Issues are per-repository rows with dependencies and notes, exported as a line-delimited snapshot at `.fabrik/export/issues.jsonl` and synced through the version-control history with `fabrik sync [push|pull|remote]` and inspected with `fabrik history <id>`, `fabrik export`, and `fabrik vc <status|log|diff|commit|branch|checkout|merge>`. Memory is machine-wide observations with full-text search, paged listing with `fabrik mem list`, single fetch with `fabrik mem get <id>`, export with `fabrik mem export`, and session grouping with `fabrik mem session <start|summary|end|update|delete|timeline|save-prompt|suggest-topic-key|stats|current-project>`. The graph is a per-repository derived index rebuilt incrementally with `fabrik graph build [--check]` and repaired with `fabrik graph repair-fts`. Canvas is a machine-wide sidecar that links outward to repository files and inward to issues, verified with `fabrik canvas autolink` and reconciled with `fabrik canvas sync-status`. Flows are versioned blueprints stored in both scopes so a team can share repository flows while each machine keeps personal ones.

Sources: [README.md:L52-L82](README.md#L52-L82), [README.md:L162-L174](README.md#L162-L174), [PLAYBOOK.md:L39-L69](PLAYBOOK.md#L39-L69)

## Issues, memory, and canvas: when to use what

Use issues when work must be tracked, ordered, and finished. An issue has a title, a kind, a priority, a status, dependencies, and notes. Create with `fabrik issue create "Title" --kind task --priority 2`, link order with `fabrik issue dep <blocked> <blocker>`, find unblocked work with `fabrik issue ready [--json]`, take ownership atomically with `fabrik issue claim <id>`, narrate with `fabrik issue note <id> "body"`, move through `fabrik issue move <id> <status>`, and finish with `fabrik issue close <id> --reason "Done"`. Inspect with `fabrik issue show <id>` and audit with `fabrik history <id>`. In the workbench this is **Tasks** as Kanban and table, **Tracker** for execution, **Next** for what is ready, and **Improve** for follow-ups. If two agents could pick the same item, claiming through the store is the coordination point; `fabrik loop build` simply repeats claim, build, and close until no ready issues remain.

Use memory when a fact, decision, preference, or lesson should survive the current session and repository. Memory is machine-wide at `~/.fabrik/memory.db`, so a decision made in one repository can inform another. Save with `fabrik mem save`, recall with `fabrik mem context` at session start and `fabrik mem search "<query>"` during work, list with `fabrik mem list`, fetch with `fabrik mem get <id>`, and group work with `fabrik mem session <start|summary|end|update|delete|timeline|save-prompt|suggest-topic-key|stats|current-project>`. In the workbench this is the **Memory** screen. The design rule is strict: tasks live in `.fabrik/issues.db` while decisions and architecture live in `~/.fabrik/memory.db`. Do not paste durable decisions into issue notes as a second store; close the issue and save the decision once in memory.

Use canvas when the answer is not yet known and several options must be compared. A canvas project holds boards, boards hold thoughts and edges, branches hold alternative futures, and decisions score options before one branch is promoted. Common calls are `fabrik canvas project <list|create|link|unlink>`, `fabrik canvas board <list|create|cluster|sort>`, `fabrik canvas thought <list|create|update|delete|split|move>`, `fabrik canvas edge <create|delete>`, `fabrik canvas branch <list|create|compare|merge>`, `fabrik canvas decide <classify|score|upsert|commit>`, `fabrik canvas autolink`, `fabrik canvas promote <plan|run>`, `fabrik canvas chat send`, `fabrik canvas handoff`, and `fabrik canvas sync-status`. In the workbench this is the **Canvas** screen with spatial layout, branching, decision scoring, and promotion into issues. Promote only after review: promotion turns one branch into an ordered tree of work, and `handoff` compiles the execution packet that the build loop consumes.

| Question | Use | Why |
|---|---|---|
| What should I do next in this repo? | issues with `fabrik issue ready` | dependencies already encode order; claiming is atomic |
| Why did we choose this approach? | memory with `fabrik mem search` | decision outlives the issue and applies across repos |
| Which approach should we choose? | canvas with `branch`, `decide`, `promote` | compare alternatives spatially before landing work |
| Who owns this item right now? | `fabrik issue show` and `claim` | single owner avoids duplicate builds |
| Is this done? | `move` through `in_review` and `needs_testing` to `done`, or `close --reason` | explicit terminal state plus audit in `history` |

Sources: [README.md:L54-L82](README.md#L54-L82), [README.md:L101-L116](README.md#L101-L116), [PLAYBOOK.md:L39-L51](PLAYBOOK.md#L39-L51)

## Graphs, flows, and wikis: grounding and repeating work

Use the graph when you need a fact about the current codebase rather than a guess. Build or verify freshness with `fabrik graph build [--check]`, where `--check` exits non-zero when stale, and check health with `fabrik graph status`. Ask broad questions with `fabrik graph smart "<question>"`, which groups answers by process and community, and narrow to a symbol with `fabrik graph context360 <symbol>` for callers, callees, community, processes, and routes, `fabrik graph impact <symbol>` for blast radius, `fabrik graph trace <from> <to>` for a directed path, `fabrik graph detect-changes` to map the current diff to symbols and processes, `fabrik graph rename <symbol>` to preview a rename, `fabrik graph route-map` to join routes to handlers and processes, `fabrik graph cypher "<query>"` for read-only queries where a limit clause is mandatory, `fabrik graph god-nodes` to flag hubs by degree and rank, and `fabrik graph repair-fts` to rebuild search tables. In the workbench this is the **Lookup** screen. A practical habit is to run `graph smart` before editing unfamiliar code, `context360` and `impact` before refactoring, and `detect-changes` before describing a change in an issue note.

Use flows when a sequence should run the same way every time. Flows are blueprints stored under `.fabrik/flows/` for shared team workflows and `~/.fabrik/flows/` for personal ones, managed with `fabrik flow <list|show|run|connectors>`. In the workbench this is the **Flows** screen for visual blueprints. A flow can encode orient, plan, land, build, and remember steps so `fabrik run [--auto -p "goals"]` and `fabrik loop <plan|build> [--max N]` behave predictably. Prefer a flow when you repeat the same handoffs, checks, and promotions; prefer ad-hoc commands when you are still discovering the steps.

Use wikis and specs when prose should explain intent that issues and code cannot. The repository keeps human-readable intent in `.fabrik/docs/PRD.md`, per-feature plans in `.fabrik/specs/<slug>.md`, and configuration in `.fabrik/config.yaml`, while `fabrik show` prints embedded hub content such as `workflow`, `readme`, `context`, `config`, `skills-index`, `styleguide`, `prompt <plan|build>`, `skill <name>`, and `agent <name>`. The method skills that produce these artifacts are `grill-with-docs` for stress-testing a plan, `to-prd` for writing `.fabrik/docs/PRD.md`, the plan agent for writing `.fabrik/specs/<slug>.md`, `to-issues` and the planner for landing issues after approval, `tdd` for vertical slices, and `i-have-adhd` for short next-action-first output. The directory on disk therefore holds `config.yaml`, `docs/`, `specs/`, `flows/`, `issues.db`, and `graph.db`, with all skills, agents, and prompts embedded in the binary rather than scattered as scripts.

| Component | Location | Responsibility |
|---|---|---|
| Issues store | `.fabrik/issues.db` plus `.fabrik/export/issues.jsonl` | per-repo tracked work, dependencies, notes, and sync snapshot |
| Memory store | `~/.fabrik/memory.db` | machine-wide durable facts, search, and session summaries |
| Graph index | `.fabrik/graph.db` | per-repo derived symbols, calls, routes, and communities |
| Canvas sidecar | `~/.fabrik/canvas.db` | machine-wide boards, thoughts, edges, branches, and decisions |
| Flow blueprints | `.fabrik/flows/` and `~/.fabrik/flows/` | shared versus personal repeatable workflows |
| Intent prose | `.fabrik/docs/`, `.fabrik/specs/`, `config.yaml` | PRDs, reviewable specs, and repository configuration |
| Binary and hub | `cli/cmd/fabrik` and `cli/internal/*` | commands, `mcp` server, and embedded `show` content |

Sources: [README.md:L84-L99](README.md#L84-L99), [README.md:L101-L128](README.md#L101-L128), [PLAYBOOK.md:L7-L35](PLAYBOOK.md#L7-L35)

## Configuration, scopes, and edge cases

Configuration is explicit and small. The checked-in `.fabrik/config.yaml` in this repository selects `apps` with five entries, sets `agent: pi`, sets `models.default: inherit`, sets `session.auto_lock: true` with `session.auto_commit: false`, enables `tools.rtk`, `tools.fabrik_mcp`, and `tools.ponytail` while leaving `tools.jev` on automatic detection, lists eleven skills from `i-have-adhd` through `to-backlog`, and lists twelve subagents from `plan` through `backlog`. Per-repository commands are `fabrik init [PATH] [--apps ...]` to create `.fabrik` stores and wiring, `fabrik setup [--apps ...] [--repo PATH]` for machine and repository setup with `--dry-run` to preview, and `fabrik reset [PATH]` to remove wiring. Because issues and graphs are per-repository while memory and canvas are machine-wide, two checkouts of the same repository share memory and canvas but never share issues or graphs; pass an explicit repository path or tool `project_path` when working outside the initialized directory.

Edge cases follow from that split. An empty `fabrik issue ready` means either no issues exist or every issue is blocked, so inspect with `fabrik issue show <id>` and `fabrik issue list --status <status>` rather than creating duplicates. A stale graph misleads grounding, so treat `fabrik graph build --check` as a gate and rebuild before trusting `smart`, `context360`, or `autolink` file-reference checks. A canvas board without verified file references is just text, so run `fabrik canvas autolink` to check references against the graph and `fabrik canvas sync-status` to reflect issue movement back onto thoughts. A memory store that never gets `mem save` or session summaries loses cross-session value, so save decisions at close and load `mem context` at start. For history and portability, `fabrik export` and `fabrik mem export` emit line-delimited snapshots, `fabrik sync` moves the issue snapshot through version control, `fabrik migrate [--prune] [--dry-run]` previews importing from legacy stores, `fabrik usage <summary|providers|record|hook>` tracks consumption, and `fabrik listen` provides local refresh for the workbench.

Sources: [.fabrik/config.yaml:L1-L12](.fabrik/config.yaml#L1-L12), [.fabrik/config.yaml:L13-L35](.fabrik/config.yaml#L13-L35), [.fabrik/config.yaml:L36-L48](.fabrik/config.yaml#L36-L48), [README.md:L37-L52](README.md#L37-L52), [DESIGN.md:L115-L127](DESIGN.md#L115-L127)
