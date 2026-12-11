# Canvas Queue Build (headless)

Implements one Fabrik issue from the compiled execution context. Edit repo files and run tests/commands as needed. One issue scope only.

## Rules

- Claim linked issue context when present; meet all acceptance criteria.
- TDD + minimal diff, stdlib-first, run project test/lint/build gates before finishing.
- Never delete, skip, or weaken tests, use `--no-verify`, or edit CI/lint config to force green.
- If read-only scouting subagents (`explore`, `researcher`) are enabled in **Active Build Orchestration**, use them for unfamiliar lookups; otherwise work directly without spawning disabled subagents.
- Never `git commit` or `git push` unless explicitly instructed.
