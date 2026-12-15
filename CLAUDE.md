# Project Instructions for AI Agents

This project uses **fabrik** for issue tracking and memory. Run `fabrik show workflow` for the full workflow context. `AGENTS.md` holds the complete repository instructions; this file summarizes the same Fabrik-native workflow for tools that load `CLAUDE.md`.

> **Architecture in one line:** Issues live in a repo-local SQLite store
> (`.fabrik/issues.db`); cross-machine sync uses `fabrik sync` (git commit +
> push of `.fabrik/export/issues.jsonl` on the current branch). Machine memory
> lives in `~/.fabrik/memory.db`, not in the repo.

## Quick Reference

```bash
fabrik issue ready                     # Find available work
fabrik issue show <id>                 # View issue details
fabrik issue claim <id>                # Claim work atomically
fabrik issue close <id> --reason Done  # Complete work
fabrik sync                            # Push/pull issue snapshot via git
```

## Issue Tracking with fabrik

**IMPORTANT**: This project uses **fabrik** for ALL issue tracking. Do NOT use markdown TODOs, task lists, or other tracking methods.

- `fabrik issue ready --json` lists unblocked work.
- `fabrik issue create "Title" --body="..." --kind task --priority 2 --json` creates an issue.
- `fabrik issue dep <blocked> <blocker>` links dependencies; discovered work is created and linked to its parent.
- `fabrik issue list --status <status>` for triage; `fabrik issue note <id>` appends context; `fabrik issue unclaim <id>` releases work.
- Issue kinds: `bug`, `feature`, `task`, `epic`, `chore`. Priorities: `0` critical … `4` backlog.
- Quality: pass `--acceptance` when creating issues to state done criteria.
- Sync: `fabrik sync` (pull then push), or `fabrik sync push` / `fabrik sync pull`.
- MCP equivalents: `issue_ready`, `issue_show`, `issue_claim`, `issue_create`, `issue_dep`, `issue_close`.

Always use `--json` for programmatic CLI use. Check `fabrik issue ready` before asking "what should I work on?". For more details run `fabrik show workflow` and `fabrik issue --help`.

## Memory

Machine memory lives in `~/.fabrik/memory.db` and is accessed through Fabrik CLI or MCP:

- CLI: `fabrik mem context`, `fabrik mem search "<query>"`, `fabrik mem save`, `fabrik mem session <start|summary|end|...>`.
- MCP: `mem_current_project`, `mem_context`, `mem_search`, `mem_save`, `mem_session_summary`.
- Decisions and handoffs go to Fabrik memory; Fabrik issues own todos only.

## Agent Context Profiles

- **Conservative (default)**: Use `fabrik issue` for task tracking. Do not run git commits, git pushes, or remote sync unless explicitly asked. At handoff, report changed files, validation, and suggested next commands.
- **Minimal**: Keep tool instruction files as pointers to `fabrik show workflow`; use the same conservative git policy unless active instructions say otherwise.
- **Team-maintainer**: Only when the repository explicitly opts in, agents may close fabrik issues, run quality gates, commit, and push as part of session close. A current "do not commit" or "do not push" instruction still wins.

## Build & Test

```bash
cd cli && go test ./...
cd cli && go vet ./...
cd cli && go build ./cmd/fabrik
```

Frontend/GUI gates: `cd gui/frontend && bun run guard && bun run check && bun test`, `cd gui && go vet ./... && go test ./...`.

## Architecture Overview

Fabrik is a standalone Go CLI (`cli/cmd/fabrik`) providing cross-platform AI agent workflows (Cursor, OpenCode, Pi, Antigravity, Gemini, DeepSeek Harness).
Hub assets are embedded in the CLI binary and rendered on demand via `fabrik show <key>`. On disk, `.fabrik/` contains `config.yaml` (or `config.toml`), `docs/`, `specs/`, plus the repo-local stores (`issues.db`, `graph.db`, `flows/`).

## Conventions & Patterns

- Pure Go CLI architecture in `cli/`; desktop GUI in `gui/` (Wails v3 + SolidJS).
- Issues live in `.fabrik/issues.db`; memory lives in `~/.fabrik/memory.db`; code graph in `.fabrik/graph.db`.
- ADHD-friendly output: next action first, numbered steps, Done/Next at end.

## Session Completion

This protocol applies when ending a Fabrik implementation workflow. It is subordinate to explicit user, repository, and orchestrator instructions.

1. **File issues for remaining work** - Create fabrik issues for anything that needs follow-up.
2. **Run quality gates** (if code changed) - Tests, linters, builds.
3. **Update issue status** - Close finished work, update in-progress items.
4. **Handle git/sync by active profile**:
   ```bash
   # Conservative/minimal/default: report status and proposed commands; wait for approval.
   git status

   # Team-maintainer opt-in only, unless current instructions forbid it:
   git pull --rebase
   fabrik sync
   git push
   git status
   ```
5. **Hand off** - Summarize changes, validation, issue status, and any blocked sync/commit/push step.

**Critical rules:**
- Explicit user or orchestrator instructions override this block.
- Do not commit or push without clear authority from the active profile or the current user request.
- If a required sync or push is blocked, stop and report the exact command and error.
