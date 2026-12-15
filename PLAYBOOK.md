# Fabrik Method

Structured AI workflow for Cursor, OpenCode, Pi, Antigravity, Gemini, and DeepSeek Harness. One session loop everywhere. Fabrik issues (`.fabrik/issues.db`) are the task store.

---

## 1. Skills

Installed by `fabrik setup` (or added per-app):

| Step | Skill | Command | Output |
|------|-------|---------|--------|
| Align | `grill-with-docs` | `/grill-with-docs` | Stress-test plan, update `.fabrik/CONTEXT.md` |
| PRD | `to-prd` | `/to-prd` | `.fabrik/docs/PRD.md` |
| Plan | plan agent | (default session) | `.fabrik/specs/<slug>.md` for review |
| Land | `to-issues` / planner | after APPROVE | `fabrik issue create` issues (not markdown backlog files) |
| Build | `tdd` | `/tdd` | Vertical slices only |
| Style | `i-have-adhd` | `/i-have-adhd` | ADHD-friendly output: next action first, numbered steps, Done/Next |

---

## 2. Directory layout

```
project-root/
├── .fabrik/                # Fabrik repo hub
│   ├── docs/PRD.md
│   ├── specs/
│   ├── config.yaml         # or config.toml
│   ├── issues.db           # repo issue store (SQLite)
│   ├── graph.db            # optional code graph
│   └── flows/              # optional workflow blueprints
├── cli/                    # Standalone Go CLI
└── install/                # Pinned dependencies & templates
```

Tasks live in `.fabrik/issues.db`. `.fabrik/` holds specs, PRDs, and config — hub content is served directly by the Go CLI (`fabrik show`). Machine memory lives in `~/.fabrik/memory.db`.

---

## 3. Session loop

1. **Orient** — `fabrik mem context` and `fabrik mem search "<query>"`; optional `fabrik graph smart "<question>"` when `.fabrik/graph.db` is indexed.
2. **Plan** — plan agent writes `.fabrik/specs/` + chat; user APPROVE or REVIEW.
3. **Land** — after APPROVE: planner runs `fabrik issue create` and `fabrik issue dep` (skip if issue exists).
4. **Build** — orchestrator: builder + tester → `fabrik issue ready` → `fabrik issue claim <id>` → backpressure → `fabrik issue close <id>`.
5. **Remember** — `fabrik mem save` / `fabrik mem session summary` (or MCP `mem_save` / `mem_session_summary`).

### AFK orchestrator

- Run workflow: `fabrik run [--auto -p "goals"]`
- Run loops: `fabrik loop plan` / `fabrik loop build [--max N]`

```mermaid
sequenceDiagram
    participant Dev as Developer
    participant Orch as Go CLI (fabrik)
    participant OC as OpenCode
    participant ISS as Fabrik issues (.fabrik/issues.db)

    Dev->>Orch: fabrik run
    Orch->>OC: grill TUI
    Dev->>OC: /grill-with-docs /to-prd /exit
    Orch->>OC: plan loop
    Dev->>OC: APPROVE
    OC->>ISS: fabrik issue create + fabrik issue dep
    loop until fabrik issue ready is empty
        Orch->>OC: build loop
        OC->>ISS: fabrik issue claim + fabrik issue close
    end
```

---

## 4. Machine setup

Run once per machine:

```bash
go install github.com/ur-wesley/fabrik/cli/cmd/fabrik@latest
fabrik setup
```

Per target repo:

```bash
fabrik init .
```

Maintainers: GUI releases are signed for in-app updates. Keep an offline backup of the update signing key; losing it stops auto-updates. Set up or rotate the key with `bun run update-key -- --env release` (see [docs/RELEASING-UPDATES.md](docs/RELEASING-UPDATES.md#key-script-reference)).

---

## 5. Terminal layout

| Pane | Purpose |
|------|---------|
| Factory | `fabrik loop build` — watch the loop |
| Control | Manual `git diff`, inspect code |
| Backpressure | Project test watcher (project-specific) |

Use whatever test/lint/build commands the target repo defines in `AGENTS.md`.
