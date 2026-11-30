# Stack

## Monorepo

See [REPO.md](REPO.md). One Go binary in `cli/`. Desktop GUI in `gui/`. Spec in `v2/`.

## Issue store (repo)

| Piece | Library | Why |
| --- | --- | --- |
| Issues, deps, notes | `modernc.org/sqlite` | `.fabrik/issues.db`. WAL. Cross-machine sync via git-tracked `.fabrik/export/issues.jsonl` (`fabrik sync`). |

Migrations: [MIGRATE.md](MIGRATE.md), `cli/internal/sqlmigrate/sql/issues/`.

## Machine memory

| Piece | Library | Why |
| --- | --- | --- |
| Sessions + observations + FTS | `modernc.org/sqlite` | `~/.fabrik/memory.db` ([MEMORY.sql](MEMORY.sql)). WAL. Not synced via git. |

Override path with `FABRIK_MEMORY_DIR`. Migrations: `sqlmigrate/sql/memory/`.

## Repo graph index

| Piece | Library | Why |
| --- | --- | --- |
| Code graph | `modernc.org/sqlite` | `.fabrik/graph.db` ([GRAPH.sql](GRAPH.sql)). |
| Code parsing | `github.com/odvcencio/gotreesitter` | **All** grammar blobs embedded (~20MB). v1 parses Go, Rust, TS, TSX, JS, JSX, Python only. |

## MCP

| Piece | Library |
| --- | --- |
| Stdio server | `github.com/modelcontextprotocol/go-sdk` |

`fabrik mcp` subcommand. [setup.md](setup.md) registers it.

## Git sync (issues snapshot)

Issue data sync uses normal git on the current branch: export JSONL, commit, push/pull, import merge. See [export.md](export.md) and `fabrik sync`.

## GUI

Wails v3 + SolidJS in `gui/`. Shares canvas/board code with the `fabrik` CLI via Go bindings.

## Quality gates

```bash
cd cli && go test ./...
cd cli && go vet ./...
cd cli && go build ./cmd/fabrik
cd gui && cargo test
```
