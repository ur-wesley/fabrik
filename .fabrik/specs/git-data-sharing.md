# Two-Tier Git Sharing for Fabrik Data, Project Settings (`config.toml`) & Client Interoperability

## Goal
Enable git-based sharing for Fabrik's **issues**, **memory**, and **thinking canvas** (while keeping **Quick Reach** strictly local-only), configured per project via `.fabrik/config.toml` and a new **Project Settings** GUI pane + `fabrik config` CLI, plus an optional Tier 2 personal global sync repo in `settings.toml` and automatic hash-gated import across all clients (CLI, MCP, GUI, headless `fabrik-server`, AI coding apps, and scripts).

## Scope & Rules
- **Synced in Tier 1 (`.fabrik/export/`)**: `issues.jsonl`, `observations.jsonl`, `canvas.jsonl` (controlled by `[sync]` in `.fabrik/config.toml`), plus `.fabrik/flows/*.yaml` and `.fabrik/wiki/`.
- **Synced in Tier 2 (`[sync.global]` in `settings.toml`)**: cross-project `memory` (`observations`, `sessions`), virtual/personal `canvas` boards, global `flows/*.yaml`.
- **Never synced**: `quick-reach.db`, ACP chat sessions/messages, queue jobs, workflow runs/triggers, notifications, GUI state, `canvas_mcp_connectors`, `usage_events`, secrets/credentials, `device-id`, `listen.json`, `flow-daemon.json`, `.fabrik/graph.db`.

## Proposed Fabrik Issues
1. Project Settings store (`.fabrik/config.toml`) + `ProjectIdentity` + `fabrik config` CLI + `.fabrik/config.yaml` fallback.
2. SQLite sync metadata migrations (`memory`, `issues`, `canvas`) + deterministic portable JSONL exporters and LWW/tombstone/FTS/edge-union merge importers.
3. Tier 1 + Tier 2 git transport (`fabrik sync`, orphan branch worktree, git hooks), hash-gated auto-import on read, debounced auto-export, and `sync_status`/`sync_import` MCP tools.
4. GUI `ProjectConfigService` + `SyncService` (`core_services.go` + `remoteServiceMap`) + Project Settings UI (`project-settings-pane.tsx`) + `GlobalSyncSettings` in `settings.toml`.
