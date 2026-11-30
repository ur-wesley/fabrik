---
wiki_schema: 2
slug: development
title: Development Guide
kind: development
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - AGENTS.md
    - CLAUDE.md
    - mise.toml
    - package.json
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Development Guide

This page covers how to contribute to `fabrik` day to day: running the `mise` gates, following the spec-to-issue workflow, and keeping release versions in sync. For the big picture, see [Overview](index.md); for component layout, see [System Architecture](architecture.md). For deeper issue semantics, see [Issue Tracking](issue-tracking.md) and for memory conventions, see [Persistent Memory](persistent-memory.md); for build, test, and packaging detail, see [Building Testing Releases](building-testing-releases.md) and for frontend and backend GUI work, see [Desktop GUI Shell](desktop-gui-shell.md). For thinking-surface and automation context, see [Thinking Canvas](thinking-canvas.md), [Code Graph](code-graph.md), and [Generated Wiki](generated-wiki.md).

## Overview

As a contributor you meet development through three surfaces: the `fabrik` CLI for task tracking, `mise` tasks and raw `go` / `bun` / `node` commands for verification, and persistent memory tools at session start and close.

Task tracking is the entry point. The canonical loop is:

```bash
fabrik issue ready --json
fabrik issue show <id>
fabrik issue claim <id> --json
fabrik issue close <id> --reason "Completed" --json
fabrik sync
```

Discovery and triage extend that loop with creation, linking, notes, and sync variants verified in the contributor instructions:

```bash
fabrik issue create "Issue title" --body="Detailed context" --kind task --priority 2 --json
fabrik issue create "Found bug" --body="Details about what was found" --priority 1 --json
fabrik issue dep <new-id> <parent-id>
fabrik issue list --status <status>
fabrik issue note <id>
fabrik issue unclaim <id>
fabrik sync push
fabrik sync pull
fabrik show workflow
fabrik issue --help
```

Verification is the second surface. The fast local gates are the `cli` directory Go checks:

```bash
cd cli && go test ./...
cd cli && go vet ./...
cd cli && go build ./cmd/fabrik
```

Those three commands are wrapped as `mise` tasks `cli:test`, `cli:vet`, and `cli:build`, with aliases `test`, `vet`, and `build`, plus the aggregate `cli:check` gate that depends on `cli:vet`, `cli:test`, and `cli:build`, and the top-level `check` gate that depends on `cli:check` and `gui:check`. Frontend verification in `gui/frontend` is `bun run guard` for class and token hygiene, `bun run check` for typecheck plus lint and format checks, and `bun test` for unit tests, wrapped as `gui:guard`, `gui:lint`, and `gui:test:frontend`. Backend GUI verification in `gui` is `go vet ./...` and `go test ./...`, wrapped as `gui:vet` and `gui:test:backend`. Release hygiene is `node scripts/sync-versions.mjs --check` wrapped as `versions:check`, and the pre-release gate `release:check` which depends on `versions:check` plus `check`.

The third surface is memory and context at session boundaries. Session start calls `mem_current_project`, then `mem_context` and `mem_search` as needed, consults `graphify-out/graph.json` when present, and calls `issue_ready` or `fabrik issue ready` for unblocked work. Session close persists decisions with `mem_save` and `mem_session_summary`. Configuration you touch directly is small: `mise.toml` sets `[tools] go = "1.27"` and per-task `dir` and `env = { CGO_ENABLED = "0" }`, while `package.json` sets `name`, `version`, `bin.fabrik`, `optionalDependencies`, `engines`, and `scripts`.

Sources: [AGENTS.md:L10-L18](AGENTS.md#L10-L18), [AGENTS.md:L190-L195](AGENTS.md#L190-L195), [mise.toml:L1-L18](mise.toml#L1-L18), [package.json:L1-L12](package.json#L1-L12)

## How it works

`mise.toml` is the dispatcher, not the implementation. Each task declares a working directory and a shell command, so `cli:test` means run `go test ./...` with `CGO_ENABLED = "0"` in `cli`, `gui:guard` means run `bun run guard` in `gui/frontend`, and `versions:check` means run `node scripts/sync-versions.mjs --check` at the repo root. Dependencies between tasks encode gates: `cli:check` fans in to `cli:vet`, `cli:test`, and `cli:build`; `gui:check` fans in to `gui:guard`, `gui:lint`, `gui:vet`, and `gui:test`; `check` fans in to `cli:check` and `gui:check`; `release:check` fans in to `versions:check` and `check`. The smoke task `cli:e2e` explicitly depends on `cli:build` and then runs `go run ./cmd/fabrik --help && go run ./cmd/fabrik version` in `cli`.

```mermaid
graph TD
  miseToml["mise.toml"]
  cliTest["cli:test<br/>go test ./..."]
  cliVet["cli:vet<br/>go vet ./..."]
  cliBuild["cli:build<br/>go build ./..."]
  cliCheck["cli:check"]
  guiGuard["gui:guard<br/>bun run guard"]
  guiLint["gui:lint<br/>bun run check"]
  guiVet["gui:vet<br/>go vet ./..."]
  guiTest["gui:test"]
  topCheck["check"]
  releaseCheck["release:check"]
  cliBin["cli/cmd/fabrik"]
  specFile[".fabrik/specs/<slug>.md"]
  issueDb[".fabrik/issues.db"]
  exportJsonl[".fabrik/export/issues.jsonl"]
  versionScript["scripts/sync-versions.mjs"]
  pkgJson["package.json"]

  miseToml --> cliTest
  miseToml --> cliVet
  miseToml --> cliBuild
  cliVet --> cliCheck
  cliTest --> cliCheck
  cliBuild --> cliCheck
  cliBuild --> cliBin
  miseToml --> guiGuard
  miseToml --> guiLint
  miseToml --> guiVet
  miseToml --> guiTest
  guiGuard --> topCheck
  cliCheck --> topCheck
  specFile --> issueDb
  issueDb --> exportJsonl
  pkgJson --> versionScript
  versionScript --> releaseCheck
  topCheck --> releaseCheck
```

The lifecycle behind those nodes is plan, land, build. Planning writes a spec file at `.fabrik/specs/<slug>.md` and discusses it with no issues landed yet. Approval lands issues as needed, then build and test work proceeds one claimed issue at a time with a minimal diff. Review stays in planning and amends the spec rather than landing or building. On disk `.fabrik/` holds only `config.yaml`, `docs/`, and `specs/`; hub content such as workflow and prompt text is embedded in the `cli/cmd/fabrik` binary and rendered on demand via `fabrik show <key>`, for example `fabrik show workflow`. Runtime issue state lives in the repo-local SQLite store `.fabrik/issues.db`, where each write is versioned in store history, while cross-machine sync commits and pushes the export snapshot `.fabrik/export/issues.jsonl` on the current branch via `fabrik sync`. Machine memory lives outside the repo in `~/.fabrik/memory.db`, not in `.fabrik/`. Release data flows sideways: `package.json` holds the canonical `version` plus per-platform `optionalDependencies` entries, and `scripts/sync-versions.mjs` checks or rewrites GUI metadata to match; `mise` exposes that as `versions:check` and `versions:sync`. All CLI builds are pure Go and stripped with `-trimpath -buildvcs=false -ldflags="-s -w"`, with a separate CGO path that requires `gcc` and runs `node scripts/build-cgo.mjs`.

Sources: [mise.toml:L20-L47](mise.toml#L20-L47), [AGENTS.md:L176-L179](AGENTS.md#L176-L179), [CLAUDE.md:L69-L73](CLAUDE.md#L69-L73), [AGENTS.md:L197-L204](AGENTS.md#L197-L204)

## Running tests, vet, and lint

Run the smallest gate that covers your change, then widen to the aggregate before closing an issue. Failures must be fixed before `fabrik issue close`.

| Task | Directory | Responsibility |
|---|---|---|
| `cli:test` / alias `test` | `cli` | Run Go CLI test suite via `go test ./...` with `CGO_ENABLED = "0"` |
| `cli:vet` / alias `vet` | `cli` | Run `go vet ./...` on the Go CLI with `CGO_ENABLED = "0"` |
| `cli:build` / alias `build` | `cli` | Build all Go CLI packages stripped via `go build -trimpath -buildvcs=false -ldflags="-s -w" ./...` |
| `cli:build-release` | `cli` | Build stripped pure-Go binary via `go build -trimpath -buildvcs=false -ldflags="-s -w" ./cmd/fabrik` |
| `cli:build-cgo` | repo root | Build CGO-enabled binary via `node scripts/build-cgo.mjs`, requires `gcc` |
| `cli:e2e` / alias `e2e` | `cli` | Depends on `cli:build`, then `go run ./cmd/fabrik --help && go run ./cmd/fabrik version` |
| `cli:check` | repo root | Full CLI gate, depends on `cli:vet`, `cli:test`, `cli:build` |
| `gui:guard` | `gui/frontend` | Run frontend class and token guard via `bun run guard` |
| `gui:lint` | `gui/frontend` | Run typecheck, lint, and format check via `bun run check` |
| `gui:test:frontend` | `gui/frontend` | Run frontend unit tests via `bun test` |
| `gui:vet` | `gui` | Run `go vet ./...` on the GUI backend |
| `gui:test:backend` | `gui` | Run `go test ./...` for the GUI backend |
| `gui:test` | repo root | All GUI tests, depends on `gui:test:frontend` and `gui:test:backend` |
| `gui:check` | repo root | Full GUI gate, depends on `gui:guard`, `gui:lint`, `gui:vet`, `gui:test` |
| `check` | repo root | All code verification, depends on `cli:check` and `gui:check` |
| `gui:build` | `gui` | Build GUI binary via `wails3 task build` |
| `gui:package` | `gui` | Package production installer via `wails3 task package` |
| `gui:dev` / alias `dev:gui` | repo root | Rebuild checkout CLI, set `FABRIK_BIN`, launch dev via `node scripts/dev-gui.mjs` |

Concrete examples keep you inside the verified commands. For a CLI-only change run `mise run cli:vet`, `mise run cli:test`, and `mise run cli:build`, or the single `mise run cli:check`; the raw equivalents are `cd cli && go vet ./...`, `cd cli && go test ./...`, and `cd cli && go build ./cmd/fabrik`. For a frontend change run `mise run gui:guard`, `mise run gui:lint`, and `mise run gui:test:frontend` from the repo root, which map to `bun run guard`, `bun run check`, and `bun test` with `dir = "gui/frontend"`. For everything, run `mise run check`. Shell hygiene matters for automation: always use non-interactive flags such as `cp -f`, `mv -f`, `rm -f`, `rm -rf`, and `cp -rf`, use `scp -o BatchMode=yes` and `ssh -o BatchMode=yes` to fail instead of prompting, pass `-y` to `apt-get`, and set `HOMEBREW_NO_AUTO_UPDATE=1` for `brew`, so scripts never hang on confirmation.

Sources: [mise.toml:L6-L82](mise.toml#L6-L82), [AGENTS.md:L20-L42](AGENTS.md#L20-L42), [AGENTS.md:L211-L219](AGENTS.md#L211-L219), [CLAUDE.md:L61-L67](CLAUDE.md#L61-L67)

## Spec and issue workflow

Specs come before issues. The plan phase explores, writes `.fabrik/specs/<slug>.md`, and discusses it; no issue landing happens yet. An optional grill pass and writing to `.fabrik/docs/PRD.md` may happen before or during planning. Approval switches to landing issues when needed and then building and testing only. Review stays in planning and amends the spec with no landing and no building.

| Kind | Meaning |
|---|---|
| `bug` | Something broken |
| `feature` | New functionality |
| `task` | Work item such as tests, docs, or refactoring |
| `epic` | Large feature with subtasks |
| `chore` | Maintenance such as dependencies or tooling |

| Priority | Meaning |
|---|---|
| `0` | Critical such as security, data loss, or broken builds |
| `1` | High such as major features or important bugs |
| `2` | Medium default |
| `3` | Low such as polish or optimization |
| `4` | Backlog future ideas |

The steady-state loop is dependency-aware. Start with `fabrik issue ready` or `fabrik issue ready --json` to list work with no open blockers, inspect with `fabrik issue show <id>`, claim atomically with `fabrik issue claim <id> --json`, implement with one issue and a minimal diff, run the quality gates for touched code, then complete with `fabrik issue close <id> --reason "Completed" --json`. When work uncovers follow-up, create a linked issue with `fabrik issue create "Found bug" --body="Details" --priority 1 --json` and link it with `fabrik issue dep <new-id> <parent-id>`; state done criteria at creation with `--acceptance`, request machine-readable output with `--json`, and set `--kind` and `--priority` explicitly rather than relying on defaults. Triage uses `fabrik issue list --status <status>`, context appends with `fabrik issue note <id>`, and release uses `fabrik issue unclaim <id>`. Sync with `fabrik sync` for pull-then-push or `fabrik sync push` and `fabrik sync pull` separately.

Three context profiles govern git authority. Conservative is the default: use `fabrik issue` for tracking, do not run commits, pushes, or remote sync unless asked, and at handoff report changed files, validation, and suggested next commands. Minimal keeps instruction files as pointers to `fabrik show workflow` with the same conservative git policy unless instructions say otherwise. Team-maintainer may, only when the repository explicitly opts in, close issues, run gates, commit, and push as part of session close, and even then a current do-not-commit or do-not-push instruction wins. Session completion always follows five steps: file issues for remaining work, run gates if code changed, update issue status, handle git and sync by active profile with `git status` by default or `git pull --rebase`, `fabrik sync`, `git push`, and `git status` only on opt-in, then hand off with a summary of changes, validation, issue status, and any blocked sync, commit, or push step including the exact command and error.

Sources: [AGENTS.md:L57-L119](AGENTS.md#L57-L119), [AGENTS.md:L140-L166](AGENTS.md#L140-L166), [AGENTS.md:L197-L204](AGENTS.md#L197-L204), [package.json:L30-L37](package.json#L30-L37)

## Versioning and release gates

The npm wrapper is the version source of truth that installers and platform packages follow. `package.json` declares `name` as `@ur-wesley/fabrik`, `version` as `2.1.0`, `description` for the scoped session orchestrator and task workflow CLI, `license` as `MIT`, `repository` pointing at the git URL, `type` as `commonjs`, and `bin.fabrik` pointing at `bin/fabrik.js` with `files` including `bin/fabrik.js` and `README.md`. Platform delivery is pinned by `optionalDependencies` with four entries at the same `2.1.0`: `@ur-wesley/fabrik-win32-x64`, `@ur-wesley/fabrik-linux-x64`, `@ur-wesley/fabrik-linux-arm64`, and `@ur-wesley/fabrik-darwin-arm64`. The runtime floor is `engines.node >= 18`.

| Component | Location | Responsibility |
|---|---|---|
| Version declaration | `package.json` | Holds `version`, `bin`, `optionalDependencies`, `engines`, `scripts` |
| Version reconciler | `scripts/sync-versions.mjs` | Syncs or checks versions across `package.json` and GUI metadata |
| Check task | `mise.toml` task `versions:check` | Runs `node scripts/sync-versions.mjs --check` |
| Sync task | `mise.toml` task `versions:sync` | Runs `node scripts/sync-versions.mjs` without flags to rewrite |
| Release gate | `mise.toml` task `release:check` | Depends on `versions:check` plus `check` |
| Print helper | `package.json` script `cli:version` | Runs `node scripts/sync-versions.mjs --print-version` |
| Pure-Go release build | `mise.toml` task `cli:build-release` | Builds `./cmd/fabrik` stripped into `cli/` |
| CGO release build | `mise.toml` task `cli:build-cgo` | Runs `node scripts/build-cgo.mjs`, requires `gcc` |

The pre-release sequence is fixed. First run `node scripts/sync-versions.mjs --check` or `mise run versions:check`; if it fails, run `node scripts/sync-versions.mjs` or `mise run versions:sync` to rewrite and re-check. Then run the full verification gate `mise run check`, or equivalently the `release:check` task that depends on both `versions:check` and `check`. Common edge cases are version drift where one `optionalDependencies` entry lags `version`, CGO versus pure-Go confusion where the CGO path needs `gcc` but the default `CGO_ENABLED = "0"` path does not, and GUI metadata lag that only `versions:sync` repairs. Use `cli:build-release` for the standard stripped pure-Go binary into `cli/`, `cli:build-cgo` only when a CGO-enabled binary is required, `gui:build` via `wails3 task build` for the GUI binary, `gui:package` via `wails3 task package` for the production installer, and `gui:dev` via `node scripts/dev-gui.mjs` which rebuilds the checkout CLI, sets `FABRIK_BIN`, and launches dev. The `package.json` scripts mirror the root tasks for Node users: `cli:test` maps to `cd cli && go test ./...`, `cli:build` maps to the stripped `go build` with `-o fabrik ./cmd/fabrik`, `cli:build-cgo` maps to `node scripts/build-cgo.mjs`, and `versions:sync` and `versions:check` map to the sync script with and without `--check`.

Sources: [package.json:L1-L37](package.json#L1-L37), [mise.toml:L99-L115](mise.toml#L99-L115), [mise.toml:L27-L35](mise.toml#L27-L35), [mise.toml:L84-L98](mise.toml#L84-L98)
