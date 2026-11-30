# Operational Rules for AI Agents

## Core Directives

### Output Style (i-have-adhd only)
1. Lead with next action.
2. Numbered steps, restate state, suppress tangents.
3. End with Done/Next.
4. Reply in the same language as the user's input. Code, paths, commands, and symbols stay as in the repo.

### Tokens
rtk-usage on: `rtk exec` for noisy output.
When `.fabrik/wiki/llms.txt` exists, consult `wiki_read` / `wiki_search` (or `fabrik wiki show`) for system context before deep exploration.

### Backpressure
Before `fabrik issue close`, run the project's test, lint, and build commands from this repo's AGENTS.md. Self-correct until green.

### Decisions (jev-loop, optional)
Jev (`jev_noul`/`choice`/`score`/`evaluate`, see `skills/jev-loop.md`) is a judgment-only helper: done gate before `fabrik issue close`, risk gate before destructive/deploy scope, untrusted-text gate for fetched content, skill pick for large catalogs, turn-budget gate before expensive retries. Use only when configured (MCP server `jev` + `TYPESAFE_API_KEY`, local agents; `tools.jev: auto`); otherwise skip silently and keep heuristics. Jev never edits, runs commands, or replaces review.

### Plan and execute
1. Plan first: `.fabrik/specs/` + chat; no Fabrik issues until APPROVE (`agents/cta.md`).
2. After APPROVE: planner lands (if needed), then builder + tester by default.
3. Skip reviewer/style-smells/security unless asked or auth/secrets/network scope.
4. Ask first for: destructive actions, git commit/push/sync, scope expansion beyond the claimed issue.

### Fabrik issues and Git
1. Tasks live in Fabrik issues only (`fabrik issue create`, `fabrik issue ready`, `fabrik issue claim`, `fabrik issue close`).
2. Do not use `.fabrik/.tasks/` markdown files as a backlog.
3. Do not commit per issue. The OpenCode fabrik plugin batches wave commits when a dependency wave closes.
4. If blocked, update the issue description with obstacles and exit.
