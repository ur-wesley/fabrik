# Fabrik Product Requirements Document

> **Status:** Current product PRD. The obsolete oxc/Biome tooling migration note that previously lived here is archived at [docs/archive/oxc-migration-prd.md](archive/oxc-migration-prd.md).

## Product summary

Fabrik is a cross-platform AI agent workbench delivered as a single pure-Go CLI (`fabrik`) plus an optional Wails v3 + SolidJS desktop app (`fabrik-gui`). It gives Cursor, OpenCode, Pi, Antigravity, Gemini, and DeepSeek Harness one shared workflow: orient from repo + machine memory, plan, land work as tracked issues, build under test backpressure, and remember decisions.

All primary stores are embedded in the binary via pure-Go SQLite (`modernc.org/sqlite`, no CGO toolchain required). Models stay in each app's picker; Fabrik owns orchestration, MCP tools, stores, and hub content.

## Problem

Agent workflows are fragmented across separate issue trackers, memory servers, code-graph services, and shell installers. Teams need one binary that:

- tracks work per repo with dependencies and durable, git-syncable history,
- keeps machine-wide memory for decisions and handoffs,
- indexes the repo as a queryable code graph and grounded wiki,
- exposes the same capabilities to agents through CLI and stdio MCP,
- ships a desktop workbench for planning, chat, and review without duplicating state.

## Shipped capabilities

### 1. Setup, migration, and hub content

- `fabrik setup` / `fabrik init` wire per-repo stores and app integrations (Cursor, OpenCode, Pi, Antigravity, Gemini, DeepSeek Harness) and register the Fabrik MCP server.
- `fabrik check`, `fabrik reset`, `fabrik migrate` (legacy Beads/Graphify/Engram import with `--dry-run` / `--prune`), and `fabrik self-update` (checksum-verified).
- Skills, agents, prompts, and workflow docs are embedded in the CLI and rendered with `fabrik show`; `.fabrik/` on disk keeps only `config.yaml`/`config.toml`, `docs/`, `specs/`, `flows/`, and repo stores.
- `fabrik config show|get|set|path|migrate` manages per-project settings in `.fabrik/config.toml`; `fabrik update-deps` refreshes pinned dependency metadata.

### 2. Repo issues, sync, and version control

- SQLite issue store at `.fabrik/issues.db`: `fabrik issue` subcommands `ready`, `list`, `create`, `show`, `edit`, `move`, `claim`, `unclaim`, `close`, `dep`, `note`, `assign`, `comment`, `runs`, `wakeup`; top-level `fabrik history <id>` and `fabrik export`.
- Issue kinds (`bug`, `feature`, `task`, `epic`, `chore`), priorities, acceptance criteria, dependency edges (`blocks` / `relates`), and notes.
- Git-backed sync via `.fabrik/export/issues.jsonl` (`fabrik sync`, `push`, `pull`, `status`, `import`, `export`, `hooks`, `remote`, `global`).
- Git-backed issue-store version control (`fabrik vc status|log|diff|commit|branch|checkout|merge`).

### 3. Machine memory

- Machine-wide SQLite + FTS5 store at `~/.fabrik/memory.db` (override `FABRIK_MEMORY_DIR`).
- CLI `fabrik mem` (`context`, `search`, `list`, `save`, `get`, `export`, session lifecycle) and MCP `mem_*` tools for scoped session context, observations, and summaries.

### 4. Repo code graph and code wiki

- SQLite graph at `.fabrik/graph.db` built with tree-sitter (`graph build`, `status`, `snapshot`, `repair-fts`, `smart`, `context360`, `impact`, `trace`, `detect-changes`, `rename`, `route-map`, `cypher`, `god-nodes`).
- Graph queries are designed for one-call agent lookups (processes, communities, callers/callees, routes) with incremental freshness checks.
- `fabrik wiki` generates an auto-maintained code wiki + `llms.txt` + fuzzy FTS index from the graph and git provenance (`build`, `status`, `list`, `show`, `search`, `ask`, `site`, `serve`).

### 5. Thinking Canvas and Flow Studio

- Global sidecar at `~/.fabrik/canvas.db` (never inside a repo): projects, boards, thoughts, edges, branches, decision classification/scoring/commit, autolink, promotion to Epic -> Features -> Tasks, board chat, handoff packets, and issue-status sync.
- Workflow blueprints (`fabrik flow list|show|run|connectors`, authoring, validation, triggers/daemon, git hooks) with headless runs and human CTA resume.

### 6. Team, agents, squads, skills, and quick actions

- Teammate agents (`fabrik agent` / `fabrik team agent`), squads with members, briefs and activity (`fabrik squad` / `fabrik team squad`), and managed skills (`fabrik skill` / `fabrik team skill`).
- Named ACP/exec provider instances stored in the global Canvas config (`fabrik agents list|add|remove|check`).
- Saved prompt buttons (`fabrik quick-action list|create|update|archive|restore|run`) backed by the scheduler.
- Home automation API (`fabrik home api|exec|changes`) for scripted, reviewable operations.

### 7. Orchestration, MCP, and usage tracking

- `fabrik run` (align -> plan -> build workflow) and `fabrik loop plan|build` for AFK waves.
- Shared loopback MCP daemon (`fabrik mcp`, `serve`, `status`, `stop`, `register`) exposing `issue_*`, `mem_*`, `graph_*`, `canvas_*`, and related tools over stdio or HTTP/SSE.
- `fabrik listen` for loopback SSE refresh, `fabrik usage` for provider usage summaries and host hooks, and `fabrik issue wakeup` rules for issue wakeups.

### 8. Desktop GUI and GUI chat

- Wails v3 + SolidJS workbench with Overview, Canvas, Flows, Chats, Tasks (Kanban/table backed by `.fabrik/issues.db`), Tracker, Next, Improve, Memory, Lookup, Drop scratchpad, terminal dock, and Settings.
- CLI-to-GUI chat: bare `fabrik "<prompt>"` or `fabrik chat` opens/continues/prefills sessions through host IPC; `fabrik gui status|open|start` manages the app; `fabrik chat list|status|open|attach|logs|reply|cancel|models` inspects and drives sessions.
- Remote environments: paired hosts over TLS with pinned certificates on Tailscale/LAN, device permissions, discovery, and remote chat/file/git access (see [docs/REMOTE.md](REMOTE.md)).
- Signed auto-updates: ed25519-signed `gui-update.json` verified against embedded public keys, SHA-256-checked downloads, and CLI-then-GUI replacement (see [docs/RELEASING-UPDATES.md](RELEASING-UPDATES.md)).

### 9. Distribution and release engineering

- Release targets: four CLI binaries (Windows amd64, Linux amd64/arm64, macOS arm64), desktop installers (NSIS, dmg + app tar.gz, AppImage + deb), five headless `fabrik-server` binaries, a multi-arch sandbox Docker image, and npm/bun packages with platform optional dependencies.
- `ci.yml` gates pushes/PRs and is reusable (`workflow_call`) so `release.yml` runs the full test suite at the release tag before any signing or publishing. Signing/publishing jobs run in the protected `release` environment restricted to `v*` tags.
- Pinned third-party tool versions and SHA-256 digests live in `cli/internal/deps/deps.json`; downloads verify against those repo-pinned digests rather than upstream checksum files.

## Non-goals

- Hosting model inference or replacing each app's model picker.
- Reimplementing every legacy Beads/Engram/Graphify/GitNexus feature; `v2/GAPS.md` is a historical comparison, not a roadmap.
- Pre-release update channels: the GUI currently reads GitHub `/releases/latest` and does not discover pre-releases.
- Multi-repo merged code graphs or cloud-hosted state; stores are local (repo or machine) and git-synced exports are the portability boundary.

## Quality and backpressure

- CLI: `cd cli && go vet ./...`, `go test -timeout 20m ./...`, `go build ./cmd/fabrik`; golangci-lint v2.15.0 with `cli/.golangci.yml`.
- GUI backend: `cd gui && go vet ./... && go test ./...`; golangci-lint with `gui/.golangci.yml`; Linux race-detector job covers concurrency-critical CLI packages and the GUI backend.
- Frontend: `cd gui/frontend && bun run guard && bun run check && bun run typecheck && bun test && bun run build`.
- Release scripts: `npm run test:scripts`, `node scripts/sync-versions.mjs --check`, plus YAML-validated release/CI workflows.
