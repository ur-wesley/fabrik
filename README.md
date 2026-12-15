# Fabrik

One cross-platform AI workflow for **Cursor**, **OpenCode**, **Pi**, **Antigravity**, **Gemini**, and **DeepSeek Harness** — with built-in SQLite stores for **issues**, **persistent memory**, **code graph**, **thinking canvas**, and **workflow blueprints** (`Flows`), all inside a single pure-Go binary (`fabrik`) and an optional Wails v3 + SolidJS desktop app (`fabrik-gui`).

Models stay in each app's picker. All orchestration, MCP tools, stores, and hub content are handled by the standalone **Go CLI**.

## Quick start (2 release lanes)

### 1. CLI + MCP only

```bash
npm i -g @ur-wesley/fabrik
# or: bun add -g @ur-wesley/fabrik
# or: go install github.com/ur-wesley/fabrik/cli/cmd/fabrik@latest
cd /path/to/your-repo && fabrik setup   # initializes stores + prompts for apps; --dry-run to preview
```

The single pure-Go `fabrik` binary includes all CLI commands and `fabrik mcp` (stdio MCP server).
No postinstall script — `npm`/`bun` install the prebuilt binary for your platform via `optionalDependencies` (`fabrik` on `PATH` comes from `bin/fabrik.js`).

Or download `fabrik-windows-amd64.exe`, `fabrik-linux-amd64`, `fabrik-linux-arm64`, or `fabrik-darwin-arm64` from the GitHub release, and update in-place anytime with `fabrik self-update`.

### 2. Desktop GUI (`fabrik-gui`)

Download the desktop installer from the GitHub release:

- **Windows (`windows-amd64`)**: `fabrik-gui-windows-amd64-installer.exe` (NSIS)
- **macOS (`darwin-arm64`)**: `fabrik-gui-darwin-arm64.dmg`
- **Linux (`linux-amd64`)**: `fabrik-gui-linux-amd64.AppImage` or `fabrik-gui-linux-amd64.deb`

The desktop app provides a multi-pane workbench with **Overview**, **Canvas** (spatial ideation + branching + decision matrix + issue promotion), **Flows** (visual workflow blueprints), **Chats**, **Tasks** (Kanban & table backed by `.fabrik/issues.db`), **Tracker**, **Next**, **Improve**, **Memory** (`~/.fabrik/memory.db`), **Lookup** (`.fabrik/graph.db`), a global **Drop** scratchpad drawer (`Ctrl+D`), an integrated terminal dock, and **Settings**.

On startup, the GUI checks for the `fabrik` CLI (plus `fabrik mcp` / `graph snapshot` capability and semver parity). If missing or outdated, it displays a non-blocking banner and **Settings → CLI & MCP** diagnostics with one-click checksum-verified installation into `~/.fabrik/bin/`. See [gui/README.md](gui/README.md) for GUI development details.

#### Updates

- The GUI checks for a new release 10 seconds after startup, then every 6 hours. A banner appears when one is available.
- Click **Install**. The app downloads the release, verifies its ed25519 signature and SHA-256 hash, updates the `fabrik` CLI first, then the GUI, and restarts.
- In-app updates work for the Windows installer (per-user), the macOS app, and the Linux AppImage.
- Linux `.deb` users: download the new package from the release page. The banner shows **Download** instead of **Install**.
- Versions 3.2.x and older have no updater. Install the first updater release by hand once. Later versions update themselves.
- Windows: an older "all users" install (Program Files) cannot be updated in place. Uninstall it first, or accept the installer's prompt to remove it.
- If the app folder is not writable (for example, `/Applications` for a standard macOS user), the banner falls back to **Download**.

Version lives in `package.json` (mirrored to `cli/`, `gui/`, and `npm/*` via `npm run versions:sync`); releases are tagged `v<version>`.

## Core CLI commands

### Setup, health & hub content

```bash
fabrik setup [--apps cursor,pi,antigravity,gemini,opencode,deepseek] [--repo PATH]
fabrik init [PATH] [--apps ...]          # per-repo .fabrik stores + selective app wiring
fabrik check [--json]                   # check .fabrik/issues.db, .fabrik/graph.db, ~/.fabrik/memory.db
fabrik reset [PATH]                     # remove Fabrik wiring from a repo
fabrik version                          # print CLI version
fabrik self-update [--check]            # checksum-verified self-update from GitHub releases
fabrik update-deps [--dry-run] [--yes|--non-interactive] [--deps PATH]
                                        # refresh pinned tool versions in cli/internal/deps/deps.json
fabrik show <key> [name]                # print embedded hub content (workflow, readme, context, config, skills-index, styleguide, prompt <plan|build>, skill <name>, agent <name>)
fabrik list <skills|agents|all>         # list keys available to `fabrik show`
fabrik migrate [--prune] [--dry-run]    # import legacy Beads/Graphify/Engram data into Fabrik-native stores
```

`.fabrik/` on disk holds `config.yaml` (or `config.toml`), `docs/`, `specs/`, `flows/`, `issues.db`, and `graph.db`. All skills, agents, and prompts are embedded in the CLI and printed on demand via `fabrik show` — no shell scripts or external runtime dependencies required.

### Project config & home API

```bash
fabrik config show                      # print resolved .fabrik/config.toml (--json for JSON)
fabrik config get <key>                 # print one dotted key (e.g. sync.issues)
fabrik config set <key> <value>         # atomically update .fabrik/config.toml
fabrik config path                      # print canonical .fabrik/config.toml path
fabrik config migrate                   # write .fabrik/config.toml from resolved YAML/TOML
fabrik home api [namespace]             # describe home API operations
fabrik home exec <file|->               # run a JS script against the home API (JSON result)
fabrik home changes [list|apply|discard|undo] [id]  # review/act on staged change sets
```

### Team, agents, squads, skills & quick actions

```bash
fabrik team <agent|squad|skill> ...     # grouped teammate commands
fabrik agent <list|show|create|update|duplicate|archive|restore> [--json]
fabrik squad <list|show|create|update|archive|member|briefs|activity> [--json]  # member <add|rm>
fabrik skill <list|show|import|refresh> [--json]
fabrik agents <list|add|remove|check> [--json]  # named ACP/exec provider instances
fabrik quick-action <list|create|update|run> [--json]
fabrik quick-action <archive|restore> <id>     # alias: fabrik quickaction
```

`fabrik agents add <id> --cmd <binary> [--driver acp|exec|opencode|cursor|antigravity|claude] [--model ...]` stores agent provider instances in the global Canvas config (`ACP.Instances`); `check <id>` verifies the binary on PATH. `fabrik quick-action run <id> --repo <path> --issue <id>` runs a saved prompt as a scheduler job.

### Desktop GUI & GUI chat

```bash
fabrik gui status [--json]              # desktop GUI installation and running status
fabrik gui open                         # open or focus the Fabrik Desktop GUI
fabrik gui start [--background] [--timeout 15s]  # start the GUI
fabrik chat [prompt] [--session ID|--continue] [--detach|--wait|--follow] [--provider ...] [--model ...]
fabrik chat <list|status|open|attach|logs|reply|cancel|models>
```

A bare `fabrik "<prompt>"` (or `fabrik -d "<prompt>"`) opens or continues a GUI chat when the desktop app is installed. `fabrik chat` routes the prompt to that same host IPC API with stream/draft/session flags (`--stdin`, `--draft`, `--steer`, `--worktree`, `--access`, `--json`, …).

### Code wiki

```bash
fabrik wiki build [--fresh|--replan] [--out DIR]      # generate/incrementally update pages, llms.txt, wiki.db, site
fabrik wiki status                       # report freshness (exits 2 when missing or stale)
fabrik wiki list                         # list generated pages and discovered capabilities
fabrik wiki show <slug|llms|llms-full>   # print a page or llms.txt
fabrik wiki search <query> [--limit N]   # fuzzy full-text search
fabrik wiki ask <question> [--provider ...] [--model ...]  # grounded Q&A over wiki + graph
fabrik wiki site [--site-out DIR]        # export the standalone GitBook-style static site
fabrik wiki serve [--port 4321] [--open] # serve the interactive wiki over HTTP
```

### Issues, sync & version control (`.fabrik/issues.db`)

```bash
fabrik issue ready [--json]             # list unblocked issues
fabrik issue create "Title" --kind task --priority 2
fabrik issue show <id>                  # inspect issue, dependencies, and notes
fabrik issue claim <id>                 # claim work atomically
fabrik issue move <id> <status>         # transition status (backlog, open, active, in_review, needs_testing, blocked, done, cancelled)
fabrik issue close <id> --reason "Done"
fabrik issue dep <blocked> <blocker>    # add dependency
fabrik issue note <id> "body"           # append note
fabrik history <id>                     # show issue/note history
fabrik export                           # export JSONL snapshot
fabrik sync [push|pull|remote]          # git-backed snapshot sync (.fabrik/export/issues.jsonl)
fabrik vc <status|log|diff|commit|branch|checkout|merge>
```

### Machine memory (`~/.fabrik/memory.db`)

```bash
fabrik mem check                        # report memory.db health
fabrik mem context                      # load memory context for agents
fabrik mem search "<query>"             # FTS5 search observations
fabrik mem list                         # paged observation list
fabrik mem save                         # save an observation
fabrik mem get <id>                     # fetch observation by id
fabrik mem export                       # export observations JSONL snapshot
fabrik mem session <start|summary|end>  # session lifecycle
fabrik mem <update|delete|timeline|save-prompt|suggest-topic-key|stats|current-project>
```

### Repo code graph (`.fabrik/graph.db`)

```bash
fabrik graph build [--check]            # parse repo into graph.db (incremental; --check exits 2 when stale)
fabrik graph status                     # index health
fabrik graph smart "<question>"         # one-call lookup grouped by process + community
fabrik graph context360 <symbol>        # callers, callees, community, processes, and routes
fabrik graph impact <symbol>            # blast radius of a symbol
fabrik graph trace <from> <to>          # directed call/reference path
fabrik graph detect-changes             # map git diff to symbols + processes + communities
fabrik graph rename <symbol>            # dry-run rename occurrences
fabrik graph route-map                  # routes joined to handlers + processes
fabrik graph cypher "<query>"           # read-only cypher-lite query (LIMIT mandatory)
fabrik graph god-nodes                  # flagged hubs by degree + pagerank
fabrik graph repair-fts                 # rebuild FTS5 + trigram seed tables
```

### Thinking Canvas (`~/.fabrik/canvas.db`) & Flow Studio

```bash
fabrik canvas project <list|create|link|unlink>
fabrik canvas board <list|create|cluster|sort>
fabrik canvas thought <list|create|update|delete|split|move>
fabrik canvas edge <create|delete>
fabrik canvas branch <list|create|compare|merge>
fabrik canvas decide <classify|score|upsert|commit>
fabrik canvas autolink                  # verify file refs against graph.db and auto-link thoughts
fabrik canvas promote <plan|run>        # promote a branch to an Epic -> Features -> Tasks tree
fabrik canvas chat send                 # agent chat on a board via ACP providers
fabrik canvas handoff                   # build/dispatch execution context packet
fabrik canvas sync-status               # map linked thoughts to Fabrik issue status
fabrik flow <list|show|run|connectors>  # manage and run workflow blueprints
```

See [docs/CANVAS.md](docs/CANVAS.md) for the Canvas specification.

### Orchestration, MCP & usage

```bash
fabrik run [--auto -p "goals"]          # align -> plan -> build
fabrik loop <plan|build> [--max N]      # plan once, or build until no ready issues
fabrik mcp                              # stdio MCP server (mem_*, issue_*, graph_*, canvas_*, mcp_*)
fabrik listen                           # loopback SSE for local GUI refresh
fabrik usage <summary|providers|record|hook>
```

## Remote environments

Run Fabrik work on a VPS or a second PC and drive it from the desktop GUI. Pair a machine once, then pick it in the footer switcher. Work keeps running when the GUI closes. Connections use TLS with a pinned certificate over Tailscale or your LAN.

- **Pairing:** approve a discovered machine on the host with a matching six-digit code, use a pair link, QR or `fabrik://` link, or enter a code from `fabrik-server pair`.
- **Permissions:** each paired device gets Full access, Work on projects, View only or a custom set, limited to chosen projects inside the shared folders.
- **Discovery:** Settings → Environments finds machines on your LAN and Tailscale while it is open (UDP port 7421). Allow that port in the firewall.
- **Ports:** the main port is random and saved on first start.

Setup, pairing, permissions, and troubleshooting are in [docs/REMOTE.md](docs/REMOTE.md).

## Session loop (all apps)

1. **Orient** — `mem_current_project`, `mem_context`, `mem_search` (`~/.fabrik/memory.db`); `graph_smart` / `graph_context360` when `.fabrik/graph.db` is indexed.
2. **Align & Ideate** — Grill (`/grill-with-docs`), optional `/to-prd` → `.fabrik/docs/PRD.md`, or explore branches on **Fabrik Canvas** (`fabrik canvas` / GUI).
3. **Land** — `fabrik issue create` and `fabrik issue dep` (or MCP `issue_create` / `issue_dep`).
4. **Build** — `fabrik issue ready` → `fabrik issue claim <id>` → TDD/backpressure → `fabrik issue close <id>`.
5. **Remember** — `mem_save` / `mem_session_summary` (never duplicate facts into issue notes).

## DeepSeek Harness

```bash
fabrik init --apps deepseek
```

DeepSeek Harness (DSH) reads the same repo files as the other apps:

- **Instructions** — the root `AGENTS.md` Fabrik writes is loaded by DSH (`CLAUDE.md` too). No extra DSH config file is needed for the workflow text.
- **Skills** — `fabrik init` writes `.dsh/skills/<name>/SKILL.md` with the frontmatter DSH requires, and publishes the same skills to `~/.dsh/skills` so they are selectable from the `/` menu in every workspace. Existing user skills are never overwritten.
- **MCP** — Fabrik maintains a managed `fabrik-mcp` insert block (serverName `fabrik`, stdio `fabrik mcp`, `cwd` = the initialized repo) inside `- insert:` in every installed `~/.dsh/profiles/*/cordis.patch.yml`, exposed as `mcp__fabrik__*`.
- **Agent presets** — `fabrik init` declares one DSH preset per Fabrik agent inside a managed `fabrik-presets` insert block in every installed profile patch (pick `Fabrik Plan` or `Fabrik Build` when starting a DSH session). Do not hand-edit inside the managed markers; user patch entries outside them are preserved.
- **Multiple repos** — the DSH profile is machine-wide, so the last repo you ran `fabrik init` in becomes the default `cwd`. In another workspace, pass `project_path` to `mcp__fabrik__*` tools (every tool accepts it). Re-running `init` updates the managed blocks in place.

DSH presets are session compositions, not spawnable named subagents; inside a running session, delegation uses DSH's `subagent` tool. `fabrik reset` removes Fabrik's `.dsh/skills` bundles while leaving user skills and managed machine-level agent presets untouched.

## AFK factory (OpenCode)

```bash
fabrik run --auto -p "your goals"       # grill -> plan -> build, non-interactive
fabrik loop plan                        # plan wave only, then review before build
fabrik loop build --max 5               # build wave, capped at 5 iterations
```

## Native SQLite stack

All primary stores live inside the `fabrik` binary via pure-Go SQLite (`modernc.org/sqlite`, no CGO toolchain required):

| Layer | Store | Scope |
|-------|-------|-------|
| Issues & VC | `.fabrik/issues.db` (+ `.fabrik/export/issues.jsonl`) | Per-repo |
| Code graph | `.fabrik/graph.db` | Per-repo |
| Memory | `~/.fabrik/memory.db` (`FABRIK_MEMORY_DIR` override) | Machine-wide |
| Thinking Canvas | `~/.fabrik/canvas.db` (`FABRIK_CANVAS_DIR` override) | Machine-wide sidecar |
| Flow blueprints | `.fabrik/flows/` & `~/.fabrik/flows/` | Repo + machine-wide |

Tasks live in `.fabrik/issues.db`; decisions and architecture live in `~/.fabrik/memory.db`. If migrating from an older setup (Beads `.beads/`, Graphify `graphify-out/`, or Engram `~/.engram/`), run `fabrik migrate --dry-run` to preview importing into the Fabrik-native stores.

## Files

| Path | Role |
|------|------|
| `cli/` | Pure-Go CLI & MCP server (`cli/cmd/fabrik`, `cli/internal/*`), versioned via `cli/package.json` |
| `gui/` | Desktop GUI (Wails v3 + SolidJS) — see [gui/README.md](gui/README.md) |
| `bin/fabrik.js` | npm/bun `fabrik` launcher (no postinstall, resolves platform package) |
| `npm/fabrik-*/` | Per-platform npm packages (`win32-x64`, `linux-x64`, `linux-arm64`, `darwin-arm64`) |
| `scripts/sync-versions.mjs` | Keeps root `package.json`, `cli/`, `gui/`, and `npm/*` versions in sync |
| `scripts/dev-gui.mjs` | Rebuilds checkout CLI, sets `FABRIK_BIN`, and launches `wails3 dev` (`mise dev:gui`) |
| `install/templates/` | Template sources embedded in the CLI (`fabrik show`, `fabrik init`) |
| `docs/` | Architecture & product docs (`CANVAS.md`, `PRD.md`) |
| `mise.toml` | Task runner definitions (`test`, `vet`, `build`, `gui:check`, `dev:gui`, `release:check`) |

See [PLAYBOOK.md](PLAYBOOK.md) for the workflow method and [AGENTS.md](AGENTS.md) for repo agent instructions.

## Development & Tests

```bash
# CLI (pure Go, no CGO required)
cd cli && go test ./...
cd cli && go vet ./...
cd cli && go build ./cmd/fabrik

# GUI
cd gui/frontend && bun run guard && bun run check && bun test
cd gui && go vet ./... && go test ./...

# Or via mise
mise run release:check
mise run dev:gui
```
