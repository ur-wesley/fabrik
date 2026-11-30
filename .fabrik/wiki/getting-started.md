---
wiki_schema: 2
slug: getting-started
title: Getting Started
kind: getting-started
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - README.md
    - cli/cmd/fabrik/setup_init.go
    - cli/cmd/fabrik/root.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Getting Started

This page shows how to install the `fabrik` binary, initialize a repository, and confirm the setup with a first issue, memory, and graph lookup. For the product tour and where each store fits in daily work, see [Overview](index.md). For the mental model behind issues, memory, graph, canvas, and flows, see [Core Concepts](core-concepts.md).

## Overview

`fabrik` is a single local binary that owns setup, health checks, issue tracking, long-term memory, code lookup, canvas ideation, and assistant integration. A new user meets it first in a terminal: install the binary, change into a working repository, and run `fabrik setup` to prepare machine state and the current repository, or `fabrik init [PATH] --apps ...` to initialize only one repository. The companion desktop workbench offers the same stores through screens named Overview, Canvas, Flows, Chats, Tasks, Tracker, Next, Improve, Memory, Lookup, Drop, and Settings, with Settings containing a CLI and MCP diagnostics view that can install the binary into `~/.fabrik/bin/` when it is missing or outdated.

The commands a beginner uses most are the setup group and one smoke-test command per store. Setup and health are:

```bash
fabrik setup --dry-run
fabrik setup --repo /path/to/repo --apps opencode --yes
fabrik init ./my-repo --yes
fabrik check --json
fabrik show workflow
fabrik list all
```

Once initialized, the per-store smoke tests that prove the wiring works are:

```bash
fabrik issue create "First walking-skeleton task" --kind task --priority 2
fabrik issue ready --json
fabrik issue show <id>
fabrik mem save --help
fabrik mem search "getting started"
fabrik mem context
fabrik graph build
fabrik graph status
fabrik graph smart "where is setup wired?"
fabrik mcp
```

Assistant integrations reach the same stores through the stdio server started by `fabrik mcp`, with tools such as `mem_current_project`, `mem_context`, `mem_search`, `mem_save`, `mem_session_summary`, `graph_smart`, `graph_context360`, `issue_create`, `issue_dep`, `issue_ready`, `issue_claim`, and `issue_close`. The on-disk result of a successful start is a repository directory `.fabrik/` containing `config.yaml`, `docs/`, `specs/`, `flows/`, `issues.db`, and `graph.db`, plus machine-wide files `~/.fabrik/memory.db` and `~/.fabrik/canvas.db` that can be relocated with `FABRIK_MEMORY_DIR` and `FABRIK_CANVAS_DIR`. The session loop taught by the built-in workflow text is orient with memory and graph, align and ideate, land issues, build with claim and close, and remember with saved observations.

Sources: [README.md:L7-L22](README.md#L7-L22), [README.md:L37-L52](README.md#L37-L52), [README.md:L130-L136](README.md#L130-L136), [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25)

## How it works

The entry point builds one root command and attaches every subcommand to it, so `fabrik setup`, `fabrik init`, `fabrik check`, `fabrik issue`, `fabrik mem`, `fabrik graph`, `fabrik canvas`, `fabrik flow`, `fabrik run`, and `fabrik mcp` all share global flags such as `-C` for the repository directory and `-v` for the version. The two onboarding commands are thin wrappers: `newSetupCmd` collects an `installer.Config` plus a `nonInteractive` alias flag and delegates to `installer.Setup`, while `newInitCmd` collects an `initer.Config` plus the same alias and delegates to `initer.Init`. Both pass an `exec.OSRunner` for running external processes and the command output stream for progress, which keeps prompting, dry-run rendering, and real mutation in one place and makes the commands scriptable in automation.

```mermaid
flowchart TD
  newRootCmd["newRootCmd()"] --> newSetupCmd["newSetupCmd()"]
  newRootCmd --> newInitCmd["newInitCmd()"]
  newSetupCmd --> installerConfig["installer.Config"]
  newInitCmd --> initerConfig["initer.Config"]
  newSetupCmd --> installerSetup["installer.Setup()"]
  newInitCmd --> initerInit["initer.Init()"]
  installerSetup --> initerInit
  installerConfig --> execRunner["exec.OSRunner"]
  initerConfig --> execRunner
  initerConfig --> runCheckQuiet["runCheckQuiet()"]
  newRootCmd --> repoDirFlag["repoDirFlag -C"]
```

A setup run first resolves machine-level state and then reuses the per-repository initializer for the target repository, passing through the answered-yes flag, the dry-run flag, and the selected application list. The initializer writes the `.fabrik/` hub, writes assistant instruction and skill files from templates embedded in the binary, registers the `fabrik mcp` server entry in each selected application, and leaves existing user files untouched outside its managed markers. An init run skips the machine step and calls the initializer directly, optionally running a quiet health check first unless `--skip-checks` is given. Dry-run mode threads the same `DryRun` boolean through both configs so the code prints every file write and registration it would perform without changing anything, which is why `--dry-run` is the safe way to preview `--apps` selection, `--repo` resolution, and `--full` versus thin hub layout before committing.

Sources: [cli/cmd/fabrik/setup_init.go:L12-L45](cli/cmd/fabrik/setup_init.go#L12-L45), [cli/cmd/fabrik/setup_init.go:L47-L79](cli/cmd/fabrik/setup_init.go#L47-L79), [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [README.md:L52-L52](README.md#L52-L52)

## Installing the binary

There are two release lanes and both converge on the same `fabrik` on the path. The terminal-only lane installs the single binary that contains every command plus the `fabrik mcp` server, with no post-install scripts and no separate runtime to manage. The desktop lane adds a multi-pane workbench bundle on top; on first launch it checks for the binary, its server and snapshot capability, and version parity, then shows a non-blocking banner with one-click repair in the Settings diagnostics view if anything is missing or outdated. Version numbers are mirrored across the root manifest, the terminal package, the desktop package, and the per-platform packages by a version-sync script, and releases are tagged `v<version>`.

Prefer a checksum-verified flow from the start. After placing the binary on the path, run:

```bash
fabrik --version
fabrik self-update --check
fabrik show workflow
fabrik list skills
```

`fabrik --version` confirms the version template `fabrik {{.Version}}` resolves, `fabrik self-update --check` reports whether a newer signed build exists without applying it, and `fabrik show workflow` proves the embedded hub content is present because skills, agents, and prompts ship inside the binary and print on demand. If the binary came from the desktop repair flow, confirm the same three commands in a fresh terminal so the `~/.fabrik/bin/` location is on the path. Keep `fabrik self-update` for later in-place updates rather than reinstalling by hand, and use `fabrik migrate --dry-run` only if the machine holds data from an older layout that should be previewed before import.

| Component | Location | Responsibility |
|---|---|---|
| Binary | on path, or `~/.fabrik/bin/` when installed by desktop | Runs all commands and the assistant server |
| Embedded hub | inside binary, printed by `fabrik show <key> [name]` | Supplies workflow, prompts, skills, and agents without extra files |
| Desktop workbench | separate installable bundle | Visual access to Tasks, Memory, Lookup, Canvas, and Flows |
| Release metadata | version tag `v<version>` | Drives parity checks and `self-update` decisions |

Sources: [README.md:L7-L22](README.md#L7-L22), [README.md:L37-L52](README.md#L37-L52), [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25)

## Initializing a repository

Use `fabrik setup` when preparing a machine and a repository together, and `fabrik init` when the binary is already installed and only one repository needs wiring. `setup` initializes stores and prompts for applications, accepting `--repo PATH` to target a directory other than the current one and `--apps` with a comma-separated list to limit wiring. `init` takes an optional positional path, as in `fabrik init [PATH]`, and writes the per-repository hub plus selective application wiring. Both default to interactive prompts; pass `--yes` or its alias `--non-interactive` in automation so they do not block waiting for input.

A minimal first run looks like this:

```bash
cd /path/to/your-repo
fabrik setup --dry-run
fabrik setup --yes
fabrik check
```

The dry run lists the directories, instruction files, skill files, and server registrations it would create. The real run creates `.fabrik/config.yaml`, `.fabrik/docs/`, `.fabrik/specs/`, `.fabrik/flows/`, `.fabrik/issues.db`, and `.fabrik/graph.db`, writes the root instruction file and per-skill files from embedded templates, and registers `fabrik mcp` with the selected applications using the initialized repository as the working directory. Re-running either command updates managed blocks in place and preserves user entries outside those markers. To scope wiring to one assistant, pass `--apps` explicitly; to restore the older full-hub dump instead of the default thin layout, pass `fabrik init --full` as a one-release rollback.

The flags that control both commands are intentionally parallel. `installer.Config` backs `setup` and `initer.Config` backs `init`, with the same meanings for `RepoPath`, `Apps`, `Yes`, and `DryRun`.

| Flag | Backing field | Effect |
|---|---|---|
| `--repo PATH` | `installer.Config.RepoPath` | Repository to initialize; defaults to current directory |
| `[PATH]` positional | `initer.Config.RepoPath` | Repository to initialize for `init` |
| `--apps a,b,c` | `Config.Apps` string slice | Limit wiring to named applications |
| `--yes`, `--non-interactive` | `Config.Yes` via `nonInteractive` | Answer yes to all prompts; required in automation |
| `--dry-run` | `Config.DryRun` | Print actions without changing anything |
| `--skip-checks` (`init` only) | `initer.Config.SkipChecks` | Skip advisory tool check |
| `--full` (`init` only) | `initer.Config.Full` | Restore full-hub dump instead of thin default |
| `--json` (`init` only) | `initer.Config.JSON` | Emit machine-readable result |

Sources: [cli/cmd/fabrik/setup_init.go:L12-L45](cli/cmd/fabrik/setup_init.go#L12-L45), [cli/cmd/fabrik/setup_init.go:L47-L79](cli/cmd/fabrik/setup_init.go#L47-L79), [README.md:L42-L52](README.md#L42-L52)

## Verifying setup with first issue, memory, and graph commands

Do not stop at `fabrik check`. That command reports the health of `.fabrik/issues.db`, `.fabrik/graph.db`, and `~/.fabrik/memory.db`, but a true smoke test writes and reads each store. Work through the three stores in order so a failure points at exactly one layer.

Start with issues, which live per repository in `.fabrik/issues.db` with a versioned snapshot at `.fabrik/export/issues.jsonl` for synchronization:

```bash
fabrik check --json
fabrik issue create "Walking skeleton: create, claim, close" --kind task --priority 2
fabrik issue ready --json
fabrik issue show <id>
fabrik issue claim <id>
fabrik issue note <id> "Setup verified on first run"
fabrik issue close <id> --reason "Done"
fabrik history <id>
fabrik export
```

Status transitions use `fabrik issue move <id> <status>` with the fixed vocabulary `backlog`, `open`, `active`, `in_review`, `needs_testing`, `blocked`, `done`, and `cancelled`, and ordering uses `fabrik issue dep <blocked> <blocker>`. If `issue ready` hides the new card, inspect its blockers with `issue show`; if `export` produces no snapshot, the store was never created and `init` needs to be re-run.

Next verify machine-wide memory, which assistants use for durable decisions and session context:

```bash
fabrik mem check
fabrik mem save "Verified getting-started flow on <repo> with issue <id>"
fabrik mem search "getting started"
fabrik mem list
fabrik mem get <observation-id>
fabrik mem context
fabrik mem export
```

`mem check` reports file health, `mem search` exercises full-text lookup, `mem get` fetches one observation by identifier, and `mem context` renders the context block assistants load at session start. Session subcommands under `fabrik mem session <start|summary|end|update|delete|timeline|save-prompt|suggest-topic-key|stats|current-project>` track the current project and rolling summaries. Keep decisions and architecture in memory and keep per-task progress in issue notes; duplicating the same fact in both places makes later searches noisy.

Finish with the repository code graph, which parses the working tree into `.fabrik/graph.db`:

```bash
fabrik graph build
fabrik graph status
fabrik graph smart "where is repository initialization implemented?"
fabrik graph context360 newInitCmd
fabrik graph impact newSetupCmd
fabrik graph trace newRootCmd initer.Init
```

`graph build` is incremental and `graph build --check` exits with code 2 when the index is stale, so automation can gate on freshness. `graph status` reports index health, `graph smart` groups one lookup by process and community, `context360` shows callers, callees, community, processes, and routes for one symbol, `impact` estimates blast radius, and `trace` finds a directed path between two symbols. Further read-only tools include `route-map`, `cypher` with a mandatory limit clause, `god-nodes` for hub detection, `detect-changes` for mapping a diff to symbols, `rename` as a dry-run occurrence finder, and `repair-fts` for rebuilding lookup tables.

Sources: [README.md:L54-L68](README.md#L54-L68), [README.md:L71-L82](README.md#L71-L82), [README.md:L84-L99](README.md#L84-L99), [cli/cmd/fabrik/root.go:L22-L22](cli/cmd/fabrik/root.go#L22-L22)

## Configuration, automation, and edge cases

Three mechanisms control behavior after the first run: flags for one-shot choices, files and environment variables for durable locations, and the desktop diagnostics view for repair. The global `-C` flag overrides the repository directory for any command and defaults to walking upward to find the issue store, so `fabrik -C /path/to/repo issue ready` works without changing directories. The persistent `--version` flag prints the binary version for parity checks. Per-command `--json` flags on `check`, `init`, and `issue ready` emit machine-readable output for scripts.

| Setting | Default | Override |
|---|---|---|
| Repository hub | `./.fabrik/` with `config.yaml`, `docs/`, `specs/`, `flows/`, `issues.db`, `graph.db` | Positional `[PATH]`, `--repo PATH`, or global `-C` |
| Machine memory | `~/.fabrik/memory.db` | `FABRIK_MEMORY_DIR` |
| Canvas sidecar | `~/.fabrik/canvas.db` | `FABRIK_CANVAS_DIR` |
| Flow blueprints | `.fabrik/flows/` and `~/.fabrik/flows/` | Edit or add blueprint files in either scope |
| Issue snapshot | `.fabrik/export/issues.jsonl` | Managed by `fabrik export` and `fabrik sync [push\|pull\|remote]` |
| Non-interactive runs | Interactive prompts | `--yes` or `--non-interactive` plus `--dry-run` for previews |

Common edge cases follow from this layout. Running `setup` or `init` in the wrong directory creates a second `.fabrik/` hub; delete the stray directory or run `fabrik reset [PATH]` to remove wiring, then re-run in the intended repository. Re-running with a different `--apps` list only rewrites managed blocks, so stale registrations from an earlier selection persist until the deselected wiring is explicitly removed. A healthy `fabrik check` paired with an empty `graph smart` result usually means `graph build` was never run after `init`, because the graph file is created lazily. A healthy check paired with missing assistant tools usually means the server registration points at a different working directory; re-run `init` in the repository that should be the default so the managed server entry picks up the correct path, and pass an explicit project path to tools when working in a second checkout. For automation, sequence `init --non-interactive --dry-run`, then the real `init`, then `check --json`, then `graph build --check`, and fail the pipeline on any non-zero exit before creating issues.

Sources: [cli/cmd/fabrik/setup_init.go:L35-L44](cli/cmd/fabrik/setup_init.go#L35-L44), [cli/cmd/fabrik/setup_init.go:L70-L78](cli/cmd/fabrik/setup_init.go#L70-L78), [README.md:L162-L174](README.md#L162-L174), [cli/cmd/fabrik/root.go:L20-L22](cli/cmd/fabrik/root.go#L20-L22)
