# Agent Instructions

This project uses **fabrik** for issue tracking and memory. Run `fabrik show workflow` for full workflow context.

> **Architecture in one line:** Issues live in a repo-local SQLite store
> (`.fabrik/issues.db`); cross-machine sync uses `fabrik sync` (git commit +
> push of `.fabrik/export/issues.jsonl` on the current branch). Machine memory
> lives in `~/.fabrik/memory.db`, not in the repo.

## Quick Reference

```bash
fabrik issue ready                   # Find available work
fabrik issue show <id>               # View issue details
fabrik issue claim <id>              # Claim work atomically
fabrik issue close <id> --reason Done # Complete work
fabrik sync                          # Push/pull issue snapshot via git
```

## Non-Interactive Shell Commands

**ALWAYS use non-interactive flags** with file operations to avoid hanging on confirmation prompts.

Shell commands like `cp`, `mv`, and `rm` may be aliased to include `-i` (interactive) mode on some systems, causing the agent to hang indefinitely waiting for y/n input.

**Use these forms instead:**
```bash
# Force overwrite without prompting
cp -f source dest           # NOT: cp source dest
mv -f source dest           # NOT: mv source dest
rm -f file                  # NOT: rm file

# For recursive operations
rm -rf directory            # NOT: rm -r directory
cp -rf source dest          # NOT: cp -r source dest
```

**Other commands that may prompt:**
- `scp` - use `-o BatchMode=yes` for non-interactive
- `ssh` - use `-o BatchMode=yes` to fail instead of prompting
- `apt-get` - use `-y` flag
- `brew` - use `HOMEBREW_NO_AUTO_UPDATE=1` env var

<!-- BEGIN FABRIK INTEGRATION -->
## Issue Tracking with fabrik

**IMPORTANT**: This project uses **fabrik** for ALL issue tracking. Do NOT use markdown TODOs, task lists, or other tracking methods.

### Why fabrik?

- Dependency-aware: Track blockers and relationships between issues
- Git-friendly: SQLite-backed store with git-based sync
- Agent-optimized: JSON output, ready work detection, dependency links
- Machine memory via Fabrik MCP (`mem_current_project`, `mem_context`, `mem_search`, `mem_save`, `mem_session_summary`)
- Prevents duplicate tracking systems and confusion

### Quick Start

**Check for ready work:**

```bash
fabrik issue ready --json
```

(MCP: `issue_ready`)

**Create new issues:**

```bash
fabrik issue create "Issue title" --body="Detailed context" --kind task --priority 2 --json
fabrik issue create "Found bug" --body="Details about what was found" --priority 1 --json
fabrik issue dep <new-id> <parent-id>   # link discovered work to its parent
```

**Claim and update:**

```bash
fabrik issue claim <id> --json
```

**Complete work:**

```bash
fabrik issue close <id> --reason "Completed" --json
```

### Issue Types

- `bug` - Something broken
- `feature` - New functionality
- `task` - Work item (tests, docs, refactoring)
- `epic` - Large feature with subtasks
- `chore` - Maintenance (dependencies, tooling)

### Priorities

- `0` - Critical (security, data loss, broken builds)
- `1` - High (major features, important bugs)
- `2` - Medium (default, nice-to-have)
- `3` - Low (polish, optimization)
- `4` - Backlog (future ideas)

### Workflow for AI Agents

1. **Check ready work**: `fabrik issue ready` (or MCP `issue_ready`) shows unblocked issues
2. **Claim your task atomically**: `fabrik issue claim <id>` (or MCP `issue_claim`)
3. **Work on it**: Implement, test, document
4. **Discover new work?** Create linked issue:
   - `fabrik issue create "Found bug" --body="Details about what was found" --priority 1 --json`, then `fabrik issue dep <new-id> <parent-id>`
5. **Complete**: `fabrik issue close <id> --reason "Done"`

### Quality
- Use `--acceptance` when creating issues to state done criteria

### Lifecycle
- `fabrik issue list --status <status>` for triage
- `fabrik issue note <id>` to append context
- `fabrik issue unclaim <id>` to release work
- `fabrik issue dep <blocked> <blocker>` for dependencies

### Sync

fabrik stores issue history in SQLite:

- Each write is versioned in store history
- Use `fabrik sync` (pull then push) or `fabrik sync push` / `fabrik sync pull` for remote sync

### Important Rules

- ✅ Use fabrik (`fabrik issue` CLI or `issue_*` MCP tools) for ALL task tracking
- ✅ Always use `--json` flag for programmatic CLI use
- ✅ Link discovered work with `fabrik issue dep`
- ✅ Check `fabrik issue ready` before asking "what should I work on?"
- ❌ Do NOT create markdown TODO lists
- ❌ Do NOT use external issue trackers
- ❌ Do NOT duplicate tracking systems

For more details, run `fabrik show workflow` and `fabrik issue --help`.

## Agent Context Profiles

The managed Fabrik block is task-tracking guidance, not permission to override repository, user, or orchestrator instructions.

- **Conservative (default)**: Use `fabrik issue` for task tracking. Do not run git commits, git pushes, or remote sync unless explicitly asked. At handoff, report changed files, validation, and suggested next commands.
- **Minimal**: Keep tool instruction files as pointers to `fabrik show workflow`; use the same conservative git policy unless active instructions say otherwise.
- **Team-maintainer**: Only when the repository explicitly opts in, agents may close fabrik issues, run quality gates, commit, and push as part of session close. A current "do not commit" or "do not push" instruction still wins.

## Session Completion

This protocol applies when ending a Fabrik implementation workflow. It is subordinate to explicit user, repository, and orchestrator instructions.

1. **File issues for remaining work** - Create fabrik issues for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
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
5. **Hand off** - Summarize changes, validation, issue status, and any blocked sync/commit/push step

**Critical rules:**
- Explicit user or orchestrator instructions override this Fabrik block.
- Do not commit or push without clear authority from the active profile or the current user request.
- If a required sync or push is blocked, stop and report the exact command and error.

<!-- END FABRIK INTEGRATION -->


## Fabrik workflow

Run `fabrik show workflow|skill|agent|prompt ...` for hub content — `.fabrik/` on disk holds only `config.yaml` + `docs/` + `specs/`. Apps: Cursor, OpenCode, Pi, Antigravity, Gemini, DeepSeek Harness.

## GUI design & SolidJS UI

Load the **`solidjs-ui`** skill (wins for all SolidJS/UI work) and read [DESIGN.md](DESIGN.md) before touching `gui/frontend`.

- **Primitives first (`gui/frontend/src/components/ui/`)**: Compose `@kobalte/core` (dialog, select, combobox, tabs, tooltip, popover, dropdown-menu), `@corvu/drawer`, `cmdk-solid`, `solid-sonner`, and `@iconify/tailwind4` (`i-mdi-*`, decorative `aria-hidden="true"`, icon-only controls need `aria-label`) via repo primitives (`Button`, `Input`, `Textarea`, `SelectField`, `ComboboxField`, `Badge`, `Card`, `Dialog*`, `Tabs*`, `GlassHint`). Keep `components/ui/**` domain-agnostic (no `features/*`, storage, or fetching).
- **Tooltips & disabled controls**: Use Kobalte `<Tooltip openDelay={400} closeDelay={0} gutter={6} flip>` (`ActionTipButton`, `FastTip`, `TruncateTip`, `GlassHint`, `ComposerTooltip`) — never stack native `title=` on an enabled Kobalte trigger. Instantiate `<Tooltip.Trigger>`/`<Tooltip.Content>` inline under `<Tooltip>` (never hoist into an outside `const`, or `useTooltipContext` throws). Never use `disabled:pointer-events-none` (kills hover); use `disabled:cursor-not-allowed` and wrap an outer `<span class="inline-flex shrink-0" title={...}>` **outside** `<Tooltip>`/`<Button>` (built into `Button`, `TabsTrigger`, `GlassHint`, `ActionTipButton`).
- **Layout, tokens & SolidJS hygiene**: Max 1 container level (no card-in-card); `.chrome-*` glass on floating chrome only, scroll planes stay flat. Use `@theme inline` utilities from `gui/frontend/src/index.css` (`bg-base`, `text-fg`, `border-line`) + `cn()` from `src/lib/utils.ts`. Never destructure `props` (use `splitProps`), use `<For>`/`<Show>`, single return per component, `kebab-case` files.
- **Decision state machines (`gui/frontend/src/lib/decision-machine/`)**: For async mutations, stale-request cancellation, retries/cooldowns, offline/degraded fallbacks, confirm/undo grace windows with optimistic rollback, multi-step conditional wizards, or Zod-validated storage/URL persistence, use `createDecisionMachine` + `invokeTask` (or `createAsyncDecisionPreset` / `createConfirmUndoPreset` / `createWizardDecisionPreset`) instead of ad-hoc `createSignal` + raw timers/fetch race guards.
- **Gates (`gui/frontend`)**: `bun run guard` (class/token hygiene on touched TSX), `bun run check` (`oxlint` + `oxfmt`), and `bun test`.

## Session start

1. ADHD output: next action first, numbered steps, Done/Next at end. Reply in the same language as the user's input.
2. `mem_current_project`, then `mem_context` (all projects) and `mem_search` when needed — Fabrik MCP memory tools.
3. If `graphify-out/graph.json` exists, query the graph before grepping.
4. `issue_ready` (or `fabrik issue ready`) for work with no open blockers.

## Plan, land, build

1. **Plan** — plan agent (default in OpenCode): explore, write `.fabrik/specs/<slug>.md`, discuss. No issues yet.
2. **APPROVE** — orchestrator: planner lands issues (if needed), then builder + tester only.
3. **REVIEW** — stay in plan; amend spec. No land, no build.
4. Optional: grill (`grill-with-docs`), `to-prd` into `.fabrik/docs/PRD.md`.
5. Implement: `fabrik issue show`, `fabrik issue claim`, one issue, minimal diff, ponytail stdlib-first.
6. Subagents on demand: `explore`/`researcher` for study, `briefer` only for new repos, `reviewer`/`style-smells`/`security` when asked or high-risk.

## Tokens

- i-have-adhd output style only: next action first, numbered steps, Done/Next at end. rtk-usage on: `rtk exec` for noisy output.
- Never truncate code, paths, commands, errors.

## Backpressure

Quality gates:
```bash
cd cli && go test ./...
cd cli && go vet ./...
cd cli && go build ./cmd/fabrik
```
Fix all failures before `fabrik issue close`.

## Memory

- Decisions and handoffs go to Fabrik MCP (`mem_save`, `mem_session_summary`).
- Fabrik issues own todos only.


