# Fabrik Wails v3 GUI

Modern desktop interface for Fabrik (Kanban board, Memory graph/observations, and Code graph lookup) using **Wails v3** and **SolidJS**.

## Stack

- **Desktop Host**: Wails v3 (`github.com/wailsapp/wails/v3`)
- **Backend Language**: Go 1.27
- **Frontend Framework**: SolidJS 1.9
- **Design System & Styling**: Puppertino (macOS HIG) + Tailwind CSS v4 (`@tailwindcss/vite`, `@iconify/tailwind4` with MDI icons)
- **UI Primitives**: `@kobalte/core` + custom accessible atoms in `components/ui/` (`solid-ui`)
- **Functional Logic**: `@ur-wesley/ts-prelude` subpaths (`/result`)
- **Toasts**: `solid-sonner`
- **Package Manager & Runtime**: Bun 1.4+
- **Linter & Formatter**: Oxc (`oxlint` with type-aware analysis, `oxfmt`), configured from `svr.w4y.io/f/lints`

## Project Structure

```
gui/
├── go.mod                      # Go 1.27, github.com/wailsapp/wails/v3
├── go.sum
├── main.go                     # Wails v3 application setup & embedded dist asset server
├── service.go                  # Backend service exposing Fabrik CLI operations to frontend
├── Taskfile.yml                # Wails v3 task orchestration (dev, build, package)
├── build/
│   ├── config.yml              # Wails v3 project metadata & dev_mode pipeline
│   ├── Taskfile.yml            # Core build tasks (bun, bindings generation, asset sync)
│   ├── windows/                # Windows icon, manifest, MSIX, and NSIS configurations
│   ├── darwin/                 # macOS app bundle configuration
│   └── linux/                  # Linux desktop and packaging configuration
├── .gitignore
├── README.md
└── frontend/
    ├── package.json            # Bun-managed scripts (check, lint, fmt, build, build:dev, dev)
    ├── bun.lock
    ├── .oxlintrc.json          # Oxlint preset based on svr.w4y.io/f/lints
    ├── .oxfmtrc.jsonc          # Oxfmt configuration based on svr.w4y.io/f/lints
    ├── tsconfig.json           # Strict TypeScript configuration
    ├── vite.config.ts          # Vite + SolidJS + Tailwind CSS v4
    ├── index.html
    └── src/
        ├── index.tsx           # SolidJS root mount
        ├── index.css           # Puppertino theme tokens, dark mode, and MDI icon plugin
        ├── App.tsx             # Main layout, screen routing, and toasts
        ├── lib/
        │   ├── utils.ts        # cn() helper using clsx + tailwind-merge
        │   └── api.ts          # Backend bridge using @ur-wesley/ts-prelude/result
        ├── types/              # Issue, Memory, Graph, and Workspace interfaces
        ├── context/
        │   └── app-context.tsx # Readonly [state, actions] tuple store
        ├── components/ui/      # Domain-agnostic primitives (Button, Card, Badge, Dialog, Input, Textarea, Tabs)
        └── features/
            ├── workspace/      # HeaderBar, Repo switcher dialog
            ├── board/          # KanbanBoard, IssueCard, IssueDetailModal, CreateIssueModal
            ├── memory/         # MemoryView, Observation cards, CreateMemoryModal
            ├── lookup/         # LookupView, Graph overview, Node inspector
            └── settings/       # SettingsView, Diagnostics, Stack info
```

## Running the Dev App with Wails v3

Wails v3 includes a built-in development watcher pipeline (`wails3 dev`) that automatically:
1. Spawns the SolidJS Vite dev server via `bun run dev --port 9245 --strictPort` in the background with Hot Module Replacement (HMR).
2. Generates updated TypeScript bindings in `frontend/bindings/` whenever Go services change.
3. Compiles the Go backend with dev tags and hot reloading.
4. Launches the native desktop window pointing to the live asset server.

To start development mode (recommended — always uses the CLI built from this checkout):

```bash
mise dev:gui
```

(`mise run gui:dev` is an alias.) The dev script rebuilds `cli/fabrik.exe` (or `cli/fabrik` on other OS) with a pure-Go build (`CGO_ENABLED=0`), sets `FABRIK_BIN` to that binary, then runs `wails3 dev`.

Watcher-only (does not rebuild the CLI or set `FABRIK_BIN`; may pick up PATH or a stale install):

```bash
cd gui
wails3 dev
```

## Frontend Tooling (Bun Only)

All frontend verification and builds use Bun tools exclusively:

```bash
cd gui/frontend

# Run full quality check (oxlint + oxfmt check)
bun run check

# Run oxlint with strict type-aware rules
bun run lint
bun run lint:fix

# Run oxfmt formatter
bun run fmt
bun run fmt:check

# Run standalone Vite development server (browser-only)
bun run dev

# Build production assets
bun run build
```

## Production Desktop Build

To compile a standalone production binary:

```bash
cd gui
wails3 build
```

Or manual build:

```bash
cd gui/frontend && bun run build && cd ..
go build -o bin/fabrik-gui.exe .
```

## Embedded Server (T3 Code iframe)

`build:embed` builds `bin/fabrik-embed` (`fabrik-embed.exe` on Windows) from the
Wails `server,production` build tags. It serves the same UI on `127.0.0.1` for
T3 Code's iframe, with no window, tray, dock or deep links.

```bash
cd gui
task build:embed          # or: go build -tags "server,production" -o bin/fabrik-embed.exe .
./bin/fabrik-embed start  # default command; requires the engine lock
./bin/fabrik-embed url    # prints the login URL (contains the secret)
```

- The public gate listens on `127.0.0.1` on a persisted port in the server dir
  (`embed.port`). A per-install 32-byte secret lives in `embed.secret` (mode
  `0600`). If the saved port is taken at start, the server fails instead of
  moving.
- Everything except `GET /embed/login?token=<secret>&next=<path>` requires a
  session cookie (`HttpOnly; Secure; SameSite=None; Partitioned`). Login answers
  `303` to `next` (a local path starting with a single `/`). Only wrong tokens
  are rate limited (429 per client IP); a correct token always succeeds and
  clears the failure window. Sessions have a sliding 12 h TTL: every valid
  request and every open `/wails/events` WebSocket extends it, and expired
  sessions are pruned on login and validation.
- POST and WebSocket requests also require `Origin` to equal the gate origin;
  `Host` must be `127.0.0.1` or `localhost` with the gate port. Responses send
  `Content-Security-Policy: frame-ancestors 'self' t3code:`,
  `Referrer-Policy: no-referrer` and `X-Content-Type-Options: nosniff`.
- The gate injects `<script src="/embed/config.js"></script>` as the first
  element in `<head>` of `index.html`, serves its own `/wails/custom.js` and
  `/wails/events` (events stay on the gate, never the inner Wails bus), and
  proxies other traffic to an inner Wails listener on a random loopback port
  that only accepts requests carrying a per-process random inner header.
- Event fan-out is lossless per page: a subscriber whose 4096-event buffer
  overflows is disconnected instead of silently dropping events.
  `/wails/custom.js` reconnects with backoff and, on every reconnect (not the
  first connect), dispatches the frontend's existing `env:resync` event
  (`{ id: "local" }`) so mounted screens re-read their state.
- On quit the embed server leaves the shared `fabrik mcp serve` daemon running,
  exactly like the desktop app: other agent sessions use it and it is never
  stopped or killed by PID from its shared discovery file.
- If the engine lock is busy (for example the desktop app is running), start
  exits non-zero and prints the holder's pid, kind and since timestamp. Never
  run it against the real home for tests: point `FABRIK_MEMORY_DIR`,
  `FABRIK_CANVAS_DIR`, `APPDATA`, `LOCALAPPDATA`, `USERPROFILE`, `HOME`, `TEMP`
  and `TMP` at a scratch directory.
- The existing `build:server` task (tag `headless`) still builds the separate
  `fabrik-server` RPC binary; it is unrelated.

## Chat Gate (T3 Chat inside Fabrik)

Desktop builds (`!server && !headless`) include `internal/chatgate`, a second
loopback gate that serves the T3 fork's web build and proxies the T3 routes the
web app needs to the running T3 server. The `server` build hides chat and
`headless` omits it.

- **Settings:** `[chat_gate] web_dir = "C:/path/to/apps/web/dist"` in
  `settings.toml`, or the `FABRIK_T3_WEB_DIR` env var (wins).
- **Own state:** the gate binds `127.0.0.1` on a persisted port in
  `<serverDir>/chatgate` (`chatgate.port`, `chatgate.secret`, mode 0600). Its
  session cookie is `fabrik_chat_session`, distinct from
  `fabrik_embed_session` because cookies are not separated by port on
  `127.0.0.1`.
- **Static build:** serves the configured folder with symlink-safe path checks,
  SPA fallback, MIME types, `immutable` caching for `/assets`, `no-cache` for
  HTML, and injects `<script src="/fabrik/config.js"></script>` first in
  `<head>`. `/fabrik/config.js` sets
  `window.__T3_FABRIK_MODE__ = { v: 1, parentOrigins: [...] }`. Missing folder
  or `index.html` is reported by `ChatGateService.Status()` (`no-web-build`) and
  as a clear 503 page, never a crash.
- **Web build version:** read from the entry JS chunk named by `index.html`
  (`APP_VERSION:\`x.y.z\`` / `serviceVersion` Vite literals stamped from
  `apps/web/src/branding.ts`); a difference from the T3 server version reports
  the warning state `version-mismatch` while the frame still loads.
- **Allowlist (only these proxy to T3):** `GET /.well-known/t3/environment`,
  `GET /api/auth/session` (the only `/api/auth` route), `GET /api/projects`,
  `POST /api/projects/mutate`, `GET /api/orchestration/shell`,
  `GET /api/orchestration/threads/*`, `POST /api/observability/v1/traces`,
  `POST /api/pull-requests/diff`, `POST /api/preview/open`,
  `GET /api/preview/tunnel`, `/api/preview-stream/*`, `/api/assets/*`
  (GET/HEAD), `POST /api/attachments/upload/*`, `/api/voice/*` (GET/POST),
  `GET /ws` and `GET /ws/voice` (WebSocket upgrades). `/mcp`, `/oauth/*`,
  pairing/client/connect-device auth routes and everything else answer 404.
- **T3 credentials stay in Go:** client `Authorization`, `Cookie`, DPoP headers
  and `wsTicket`/`dpop` query values are stripped; Go adds `Authorization:
  Bearer <token>` and drops upstream `Set-Cookie`. The gate issues a separate
  narrow session via `t3 auth session issue` (label `fabrik-chat`) with
  `orchestration:read/operate`, `filesystem:read/write`, `settings:write`,
  `providers:manage`, `preview:operate`, `terminal:read/operate`,
  `source-control:write`, `diagnostics:read`, `access:read`, `relay:read` —
  never `access:write`, `relay:write`, `relay:configure` or
  `environment:maintain`. The token is refreshed before expiry and after a 401
  without user action; T3 restarts on another port are followed per request
  through the supervisor's current endpoint.
- **Framing and WebSockets:** `frame-ancestors` and `parentOrigins` list only
  Wails window origins (`http://wails.localhost` on Windows, `wails://localhost`
  on macOS/Linux; dev builds add the port-qualified origins and
  `FRONTEND_DEVSERVER_URL`). WebSocket upgrades require a valid gate session and
  the gate's own `Origin`.
- **Service:** local Wails service `ChatGateService` (`Status`, `FrameURL`,
  `T3Projects`, `EnsureT3Project`); `FrameURL()` starts T3 and the gate when
  needed and contains the secret, so never log it. `T3Projects` /
  `EnsureT3Project` use the shared T3 project list and never delete projects.
- **Live shell:** one persistent `orchestration.subscribeShell` subscription in
  `internal/t3engine` (attaches only while T3 is up, reconnects with backoff)
  emits coalesced `t3-shell-changed` events
  `{ projects: [{ id, title, path }], threadIds: [...] }` at most about 4/s and
  full state after a reconnect.

## Verification Gates (Windows)

All commands below work on Windows with `bun` + `go` on PATH:

```bash
cd gui

# Full gate: frontend check (oxlint + oxfmt) + go vet
task check

# Frontend only
task frontend:check

# Go only
task vet

# Frontend production bundle (Vite)
task frontend:build
```

Direct equivalents without Task:

```bash
cd gui/frontend && bun install && bun run check
cd gui && go vet ./...
cd gui/frontend && bun run build
```

## Fabrik CLI Resolution & Preflight Check

The Go backend locates the `fabrik` CLI in this order:

1. `FABRIK_BIN` env var (when the file exists)
2. Custom binary override saved in `~/.fabrik/gui-cli.json` (via **Locate binary…** in GUI)
3. `<repo>/cli/fabrik.exe` (Windows) or `<repo>/cli/fabrik` (other OS)
4. Adjacent to the GUI executable / cwd walk (`cli/fabrik[.exe]`)
5. Managed GUI install path `~/.fabrik/bin/fabrik[.exe]`
6. `fabrik` / `fabrik.exe` on `PATH`

At startup (and under **Settings → CLI & MCP**), the GUI runs `WorkspaceService.CheckCLI` to verify binary presence, `fabrik mcp` & `graph snapshot` capability, and semver parity with the GUI release. If missing or outdated, users can install/update the checksum-verified CLI directly into `~/.fabrik/bin/` or pick an existing binary.

When a CLI call fails, the error message lists every attempted path,
e.g. `tried FABRIK_BIN=..., C:\repo\cli\fabrik.exe, PATH:fabrik=(not found)`.
Set `FABRIK_BIN` or install the CLI on `PATH` to fix it.

## Mock Data Banner

When the frontend runs outside Wails (plain `bun run dev` in a browser),
`src/lib/api.ts` falls back to built-in mock data. In that mode it sets
exported `isMock = true` (see `isWailsRuntime()` / `isMockData()` /
`onMockChange()` helpers) and `App.tsx` shows an amber
"Mock data — run under Wails for live data" banner. Under `wails3 dev`
or `wails3 build` the banner disappears automatically.
