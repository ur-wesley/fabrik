# fabrik init

## Purpose

Create the v2 SQLite issue store, SQLite graph shell, and thin `.fabrik` hub in one repo. Machine install is [setup.md](setup.md).

## Who calls it

A person, once per repo. Agents do not init unless asked.

## Invocation

```text
fabrik init [path] [--apps cursor,pi,antigravity,opencode] [--json]
```

`path` defaults to the current directory. Warns on stderr when the directory is not a git repo. Does not run `git init`.

## Inputs

| Input | Rule |
| --- | --- |
| `path` | Target directory. |
| `--apps` | Subset of `cursor`, `pi`, `antigravity`, `opencode`. |

## Stored rows

When `.fabrik/issues.db` is absent, create/open the SQLite issue store
`.fabrik/issues.db` (issues schema via issuestore; `created` is true only
when the file did not exist yet).

Create empty `.fabrik/graph.db` with **code graph** tables only when missing (no observation FTS).

Also writes `.fabrik/config.yaml`, `docs/`, `specs/`, app shims, and gitignore lines for `.fabrik/issues.db` (plus `-wal`/`-shm`), `.fabrik/graph.db`.

Legacy `.fabrik/issues.db/` SQLite issue store database is no longer created; `issues` remains only as a deprecated JSON alias of `issues` (same path).

Registers `fabrik mcp` for selected apps ([setup.md](setup.md)). No network downloads. Does not create `~/.fabrik/memory.db` (that is [setup.md](setup.md) or first mem use).

Schema version lives in the SQLite `meta` table in `issues.db` (`schema_version`). Newer schema than the binary understands is an error.

## JSON result

```json
{
  "repo": "/src/app",
  "issues": "/src/app/.fabrik/issues.db",
  "issues_store": "/src/app/.fabrik/issues.db",
  "graph": "/src/app/.fabrik/graph.db",
  "created": true
}
```

`issues` is a deprecated alias of `issues` (same value). `created` is false when `issues.db` already existed.

## Text result

```text
issues /src/app/.fabrik/issues.db
graph /src/app/.fabrik/graph.db
```

## Errors

| Case | Exit | Message |
| --- | --- | --- |
| Path is a file | 1 | `fabrik: not a directory: …` |
| Schema too new | 1 | `fabrik: store schema N is newer than this fabrik` |
| Unknown app | 2 | `fabrik: unknown app: …` |

## Examples

```text
fabrik init
fabrik init /src/app --apps cursor,opencode
```

## bd-neon

A project folder has `.fabrik/config.yaml` and `.fabrik/issues.db` with the issue store.
