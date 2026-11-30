---
name: guardrails
description: Implementation guardrails. Non-interactive shells, backpressure, fabrik-issues-only todos, no destructive git without approval.
---

# Guardrails

1. **Non-interactive shells**: `cp -f`, `mv -f`, `rm -rf`, `apt-get -y`, `ssh -o BatchMode=yes`. Never hang on prompt.
2. **Backpressure**: before `fabrik issue close`, run test + lint + build from AGENTS.md. Fix first.
3. **Fabrik issues only**: `fabrik issue ready/show/claim/close` (or MCP `issue_ready`/`issue_claim`/`issue_close`). No markdown TODOs. Decisions live in Fabrik Memory (`mem_save`).
4. **Git safety**: no `push`, `reset --hard`, `clean -fd`, `branch -D` without explicit user approval.
5. **Minimal diffs**: touch only needed lines. No speculative abstractions.
