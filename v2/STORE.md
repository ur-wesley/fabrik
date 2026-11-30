# Store

Three stores. Only the repo ones are per git checkout.

| Path | Scope | Engine | Holds |
| --- | --- | --- | --- |
| `~/.fabrik/memory.db` | **Machine** | SQLite + FTS5 | Sessions, observations ([MEMORY.sql](MEMORY.sql)) |
| `.fabrik/issues.db` | **Repo** | SQLite | Issues, deps, notes ([SCHEMA.sql](SCHEMA.sql)) |
| `.fabrik/graph.db` | **Repo** | SQLite | Code graph only |

Override memory directory with `FABRIK_MEMORY_DIR` (default `~/.fabrik`). Created on first `fabrik setup` or first `fabrik mem` / MCP mem tool.

`.fabrik/config.yaml`, `docs/`, `specs/` stay in the repo. [init.md](init.md) creates `issues.db` + `graph.db`. It does **not** create `memory.db` (machine store already exists or is created lazily).

`fabrik loop` / `fabrik run` need repo `.fabrik/config.yaml` + `.fabrik/issues.db`. **`fabrik mem` and MCP memory tools do not require a Fabrik-init repo** — only cwd for labeling.

Times are RFC3339 UTC text.

## Sync snapshot (repo issues)

Mutating `fabrik issue` commands write SQLite (WAL). Cross-machine sync:

1. [export.md](export.md) writes `.fabrik/export/issues.jsonl`.
2. `fabrik sync push` commits and pushes on the current git branch.
3. `fabrik sync pull` pulls and merges JSONL into `issues.db`.

Mutating memory (`fabrik mem` / MCP `mem_*`): SQLite transaction on `memory.db`. Not part of issue sync.

[graph-build.md](graph-build.md) writes only repo `graph.db`.

## Ids

| Row | Store | Prefix |
| --- | --- | --- |
| Issue, note | Issues SQLite | `f-`, `n-` |
| Session, observation | Machine SQLite | `s-`, `o-` |

Hash generation: same rule as before (SHA256 + nonce, 8+ hex chars after prefix).

## issues, issue_deps, issue_notes

Unchanged. See prior sections in this file.

## Memory (machine)

### sessions

One open session for the **whole machine** (`ended_at` null). `mem_session_start` returns it if already open.

### observations

Append-only rows tied to a session and optional project label. FTS index in the same file.
