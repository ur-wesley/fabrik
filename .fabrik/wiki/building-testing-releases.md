---
wiki_schema: 2
slug: building-testing-releases
title: Building Testing Releases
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
    - mise.toml
    - package.json
    - cli/cmd/fabrik/check_updatedeps_version.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Building Testing Releases

This page covers how to build `fabrik` binaries, run the Go and frontend verification gates, and keep versions consistent for a release. It is the hands-on companion to the contributor workflow: build, test, then check versions before publishing. For the overall contributor loop and session rules, see [Development Guide](development.md). For how the desktop shell is structured at runtime, see [Desktop GUI Shell](desktop-gui-shell.md).

## Overview

For a user of the repository — a new engineer or a maintainer cutting a release — building, testing, and releasing means three concrete actions: produce a runnable `fabrik` binary, prove it passes all gates, and prove the version numbers agree everywhere.

You meet this feature entirely in the terminal, not in a dedicated GUI screen. The everyday entry points are the built CLI verbs and the task runner:

```bash
fabrik version
fabrik check
fabrik check --json
fabrik update-deps --dry-run
fabrik update-deps --deps install/deps.json --yes
cd cli && go test ./...
cd cli && go vet ./...
cd cli && go build ./cmd/fabrik
mise run cli:check
mise run gui:check
mise run check
mise run versions:check
mise run release:check
node scripts/sync-versions.mjs --check
```

`fabrik version` prints the compiled-in version, for example `fabrik 2.1.0`. `fabrik check` reports repo, issues, and graph store health in human-readable form, while `fabrik check --json` emits the same report for scripts and agents with a non-zero exit wrapped as `check.ExitError` on failure. `fabrik update-deps` refreshes pinned tool versions in `install/deps.json` from upstream registries, with `--dry-run` to resolve without writing and `--yes` or `--non-interactive` for CI. Around those verbs sits the `mise` gate system: `cli:check` runs vet plus tests plus build, `gui:check` runs guard plus lint plus vet plus tests, `check` runs both stacks, and `release:check` runs `versions:check` plus `check`. There is no MCP tool that builds binaries and no extra config key that changes build output in the files covered here; the surrounding MCP memory tools (`mem_current_project`, `mem_context`, `mem_search`, `mem_save`) and issue tools (`issue_ready`, `issue_claim`) track the work, while the build itself is driven by `CGO_ENABLED=0`, Go `1.27`, and Node `>=18`.

Sources: [cli/cmd/fabrik/check_updatedeps_version.go:L22-L54](cli/cmd/fabrik/check_updatedeps_version.go#L22-L54), [mise.toml:L101-L115](mise.toml#L101-L115), [AGENTS.md:L211-L219](AGENTS.md#L211-L219)

## How it works

The code behind `check`, `update-deps`, and `version` is deliberately thin. Each Cobra command in `cli/cmd/fabrik/check_updatedeps_version.go` is a small adapter that parses flags, resolves a repo root or file path, and delegates to an internal package that does the real work. There is no daemon, no GUI control, and no persistent state in this layer — just flag parsing, a function call, printing, and an exit code.

```mermaid
graph TD
  newCheckCmd["newCheckCmd()"]
  newUpdateDepsCmd["newUpdateDepsCmd()"]
  newVersionCmd["newVersionCmd()"]
  runCheckQuiet["runCheckQuiet()"]
  checkRun["check.Run()"]
  checkPrint["check.Print()"]
  checkPrintJSON["check.PrintJSONTo()"]
  updatedepsRefresh["updatedeps.Refresh()"]
  versionGet["version.Get()"]

  newCheckCmd --> checkRun
  checkRun --> checkPrint
  checkRun --> checkPrintJSON
  newUpdateDepsCmd --> updatedepsRefresh
  newVersionCmd --> versionGet
  runCheckQuiet --> checkRun
```

`newVersionCmd` is the simplest lifecycle: on `RunE` it calls `version.Get()` and writes `fabrik %s\n` to `cmd.OutOrStdout()`. The version string itself is injected at build or release time and synchronized by `scripts/sync-versions.mjs`, so the command never computes a version — it only reports what was compiled in. This is why `mise run cli:e2e` ends with `go run ./cmd/fabrik version` as a smoke test: if the binary starts and prints a version, packaging and linker flags did not break startup.

`newCheckCmd` adds repo discovery and dual output modes. It declares a local `asJSON bool` bound to `--json`. In `RunE` it starts from the global `repoDirFlag`; if empty, it calls `store.RepoRoot(repoStartDir())` to walk upward to the repository root. It then calls `check.Run(cmd.Context(), repoRoot)`, which returns a report value `r` and an integer `code`. If `asJSON` is set, it calls `check.PrintJSONTo(cmd.OutOrStdout(), r)`; otherwise it calls `check.Print(cmd.OutOrStdout(), r)` followed by `check.PrintPluginAdvisory(cmd.OutOrStdout())`. In either branch a non-zero `code` becomes `&check.ExitError{Code: code}` so shell and CI see failure. `runCheckQuiet` is a helper for other commands that need a silent health probe: it calls `check.Run(ctx, "")` with an empty root, ignores the report, and returns `fmt.Errorf("repo store not ready")` when `code != 0`.

`newUpdateDepsCmd` follows the same adapter pattern for dependency pins. It declares `depsPath string` defaulting to `install/deps.json` via `--deps`, plus `yes`, `nonInteractive`, and `dryRun` booleans bound to `--yes`, `--non-interactive`, and `--dry-run`. On execution, if `nonInteractive` is true it forces `yes = true`, then calls `updatedeps.Refresh(cmd.Context(), cmd.OutOrStdout(), &updatedeps.Fetcher{}, depsPath, yes, dryRun)`. The `Fetcher` resolves latest pins from remote registries, `dryRun` short-circuits before writing, and `yes` skips interactive confirmation. The design decision is consistent across all three commands: keep Cobra thin, keep side effects in `check`, `updatedeps`, and `version`, and make machine-readable and non-interactive modes explicit flags so agents and release pipelines never hang on a prompt.

Sources: [cli/cmd/fabrik/check_updatedeps_version.go:L14-L20](cli/cmd/fabrik/check_updatedeps_version.go#L14-L20), [cli/cmd/fabrik/check_updatedeps_version.go:L22-L54](cli/cmd/fabrik/check_updatedeps_version.go#L22-L54), [cli/cmd/fabrik/check_updatedeps_version.go:L56-L85](cli/cmd/fabrik/check_updatedeps_version.go#L56-L85)

## Building CLI and GUI artifacts

The build system has two halves with different toolchains but the same philosophy: pure, reproducible, stripped binaries by default, with an explicit opt-in for CGO or OS packaging.

For the CLI, `mise.toml` defines the canonical builds. `cli:build` runs `go build -trimpath -buildvcs=false -ldflags="-s -w" ./...` with `dir = "cli"` and `CGO_ENABLED = "0"`, which compiles all Go packages without C toolchain dependencies, strips file system paths with `-trimpath`, omits VCS stamps with `-buildvcs=false`, and strips symbol and debug tables with `-s -w` for smaller artifacts. `cli:build-release` narrows the same flags to `./cmd/fabrik` so the release artifact is exactly the `fabrik` binary placed into `cli/`. `cli:build-cgo` is the exception: it runs `node scripts/build-cgo.mjs` and requires `gcc`, for cases where SQLite or other native dependencies need CGO enabled. The root `package.json` mirrors the most common CLI operations for Node users: `cli:test` runs `cd cli && go test ./...`, `cli:build` runs the same stripped build with `-o fabrik ./cmd/fabrik`, and `cli:build-cgo` delegates to the same script.

For the GUI, the backend and packaging live in `gui/` while the frontend lives in `gui/frontend`. `gui:build` runs `wails3 task build` from `dir = "gui"` to produce the desktop binary from the SolidJS frontend plus Go backend, and `gui:package` runs `wails3 task package` to produce a production installer or bundle for the current OS. `gui:dev` runs `node scripts/dev-gui.mjs`, which rebuilds the checkout CLI, sets `FABRIK_BIN`, and launches the dev shell so the GUI under development talks to the freshly built CLI rather than a stale install.

| Component | Location | Responsibility |
|---|---|---|
| Pure-Go CLI build | `mise.toml:L20-L31` | `cli:build` builds all packages stripped; `cli:build-release` builds only `./cmd/fabrik` into `cli/` |
| CGO CLI build | `mise.toml:L33-L35`, `package.json:L30-L37` | `cli:build-cgo` via `node scripts/build-cgo.mjs`, requires `gcc` |
| CLI smoke test | `mise.toml:L37-L43` | `cli:e2e` runs `go run ./cmd/fabrik --help && go run ./cmd/fabrik version` |
| GUI binary and installer | `mise.toml:L84-L92` | `gui:build` via `wails3 task build`; `gui:package` via `wails3 task package` |
| GUI dev launcher | `mise.toml:L94-L97` | `gui:dev` via `node scripts/dev-gui.mjs`, rebuilds CLI and sets `FABRIK_BIN` |
| npm CLI shortcuts | `package.json:L30-L37` | `cli:test`, `cli:build`, `cli:version` for Node-driven contributors |

In practice, iterate with `mise run cli:build` or `mise run gui:dev`, and cut artifacts with `mise run cli:build-release` plus `mise run gui:package`. If you need to verify the binary without installing, use `go run ./cmd/fabrik --help` from `cli/` — it exercises Cobra registration for `check`, `update-deps`, and `version` including the `--json`, `--deps`, `--yes`, `--non-interactive`, and `--dry-run` flags.

Sources: [mise.toml:L20-L43](mise.toml#L20-L43), [mise.toml:L84-L97](mise.toml#L84-L97), [package.json:L30-L37](package.json#L30-L37)

## Testing and quality gates

Testing is layered so a fast local edit and a full pre-release gate share the same underlying commands. The rule stated in the contributor instructions is explicit: run the quality gates and fix all failures before closing the issue with `fabrik issue close`.

The CLI gate is `cli:check`, which depends on `cli:vet`, `cli:test`, and `cli:build`. Concretely that means `go vet ./...` for suspicious constructs, `go test ./...` for the full Go test suite, and the stripped `go build ./...` to prove everything still compiles. All three run with `dir = "cli"` and `CGO_ENABLED = "0"` so pure-Go contributors get identical results without a C toolchain. The same three commands are repeated as the backpressure checklist: `cd cli && go test ./...`, `cd cli && go vet ./...`, `cd cli && go build ./cmd/fabrik`.

The GUI gate is `gui:check`, which depends on `gui:guard`, `gui:lint`, `gui:vet`, and `gui:test`. `gui:guard` runs `bun run guard` from `gui/frontend` for class and token hygiene on touched interface files. `gui:lint` runs `bun run check` from the same directory for typecheck plus lint plus format checks. `gui:vet` runs `go vet ./...` from `gui/` for the desktop backend, `gui:test:backend` runs `go test ./...` there, `gui:test:frontend` runs `bun test` for SolidJS unit tests, and `gui:test` runs frontend plus backend together. The top-level `check` task depends on `cli:check` and `gui:check`, so `mise run check` is the single command that proves both stacks are green.

| Gate | Command | What it proves |
|---|---|---|
| `cli:vet` | `go vet ./...` in `cli/` with `CGO_ENABLED=0` | No vet failures in CLI packages |
| `cli:test` | `go test ./...` in `cli/` with `CGO_ENABLED=0` | Full Go CLI suite passes |
| `cli:build` | `go build -trimpath -buildvcs=false -ldflags="-s -w" ./...` | All CLI packages compile stripped |
| `gui:guard` | `bun run guard` in `gui/frontend` | Class and token hygiene passes |
| `gui:lint` | `bun run check` in `gui/frontend` | Typecheck, lint, and format check pass |
| `gui:test:frontend` | `bun test` in `gui/frontend` | SolidJS unit tests pass |
| `gui:vet` / `gui:test:backend` | `go vet ./...` / `go test ./...` in `gui/` | Desktop backend vets and tests clean |
| `check` | Depends on `cli:check` + `gui:check` | Whole repo verification gate |

If a gate fails, fix forward in the same stack: Go failures with `go vet` and `go test` from the owning directory (`cli/` or `gui/`), frontend style failures with `bun run guard` and `bun run check` from `gui/frontend`. Use `fabrik issue ready`, `fabrik issue claim`, and `fabrik issue close --reason Done` around the fix so the repair is tracked, and always use non-interactive file flags (`cp -f`, `mv -f`, `rm -f`, `rm -rf`) in scripts so automation never blocks on a prompt.

Sources: [mise.toml:L6-L47](mise.toml#L6-L47), [mise.toml:L51-L82](mise.toml#L51-L82), [AGENTS.md:L211-L219](AGENTS.md#L211-L219)

## Versions and release checks

Version truth lives in the root `package.json` and is fanned out to GUI metadata by a script. The package declares `"name": "@ur-wesley/fabrik"` at `"version": "2.1.0"`, exposes the `fabrik` binary via `"bin": { "fabrik": "bin/fabrik.js" }`, and pins per-platform optional dependencies to the same `2.1.0` (`fabrik-win32-x64`, `fabrik-linux-x64`, `fabrik-linux-arm64`, `fabrik-darwin-arm64`) so `npm` installs the matching native package on each OS. `engines` requires `node >= 18`, and `publishConfig` sets `access: public` for registry publishing.

The synchronization mechanism is `node scripts/sync-versions.mjs` with three modes. Bare `node scripts/sync-versions.mjs` (task `versions:sync`) writes the canonical version into `package.json` and GUI metadata. `node scripts/sync-versions.mjs --check` (task `versions:check`) verifies they are already in sync and fails if not, without writing. `node scripts/sync-versions.mjs --print-version` (script `cli:version`) prints the resolved version for scripts and release notes. The `mise` tasks wrap exactly these invocations so local and CI use the same path: `versions:check` runs the script with `--check`, `versions:sync` runs it without flags.

The pre-release gate composes versions with verification: `release:check` depends on `versions:check` plus `check`, which transitively means versions must agree and both CLI and GUI gates must pass. The recommended release sequence is therefore `mise run versions:sync` after bumping the version, then `mise run release:check` to prove sync plus vet plus tests plus builds, then `mise run cli:build-release` and `mise run gui:package` to produce the shippable CLI binary and desktop installer. Use `fabrik update-deps --dry-run` during preparation to preview pin refreshes in `install/deps.json`, and only run without `--dry-run` plus `--yes` when you intend to rewrite the file. Edge cases to watch: forgetting `versions:sync` after a manual `package.json` edit will fail `release:check` even when all tests pass; running `cli:build-cgo` without `gcc` will fail where pure-Go builds succeed; and running any `update-deps` refresh without `--non-interactive` in CI may block on confirmation, so prefer `--yes` or `--non-interactive` there.

Sources: [package.json:L1-L29](package.json#L1-L29), [mise.toml:L99-L115](mise.toml#L99-L115), [cli/cmd/fabrik/check_updatedeps_version.go:L56-L85](cli/cmd/fabrik/check_updatedeps_version.go#L56-L85)
