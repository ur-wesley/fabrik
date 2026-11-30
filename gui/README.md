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
