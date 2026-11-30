---
wiki_schema: 2
slug: thinking-canvas
title: Thinking Canvas
kind: section
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/canvasapi/autolink.go
    - cli/internal/canvasstore/boards.go
    - cli/cmd/fabrik/canvas.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Thinking Canvas

This page covers what a thinking canvas board is, how projects group boards globally, and how board state persists in SQLite outside any repository. For day-to-day capture, linking, and promotion workflows, see [Using Thinking Canvas](using-thinking-canvas.md) and [Patch Protocol](canvas-patch-protocol.md). For how canvas fits the whole system and how promoted thoughts become trackable work, see [System Architecture](architecture.md) and [Issue Tracking](issue-tracking.md).

## Overview

A thinking canvas board is a free-form planning surface where you collect thoughts, connect them with edges, cluster and sort them, record decisions, and only later promote the settled result into tickets. It is deliberately kept beside issue tracking, never inside it: the board is for divergent exploration, tickets are for committed execution. You meet boards through the global sidecar CLI `fabrik canvas`, which operates on a single global `canvas.db` under `FABRIK_CANVAS_DIR` or `~/.fabrik`, never inside a repository working copy.

A new user typically starts with a virtual project for brainstorming, adds one or more boards to it, then links the project to a repository directory once the idea needs code grounding and promotion:

```bash
fabrik canvas project create --title "Search redesign"
fabrik canvas project list
fabrik canvas board create --title "Retrieval options"
fabrik canvas board list
fabrik canvas board list --project <project-id>
```

Linking is explicit and reversible. A virtual project has no linked repository path, gets no graph grounding, and cannot promote until linked:

```bash
fabrik canvas project link --id <project-id> --repo C:/Arbeit/fabrik
fabrik canvas project unlink --id <project-id>
```

Boards support layout-only helpers that do not change semantics, only positions:

```bash
fabrik canvas board cluster --board <board-id>
fabrik canvas board sort --board <board-id> --mode grid
fabrik canvas board sort --board <board-id> --mode flow
```

Every canvas command accepts the persistent `--json` flag. Without it you get human-readable lines such as `<id>  <title>` or `<id>  <title>  <repo>`; with `--json` you get a shared envelope `{"ok":true,"data":...}` on success and `{"ok":false,"error":...}` on failure. When `--project` is omitted, board commands operate on the default project, defined as the most-recent project by `last_opened_at`. The sources reviewed here expose only the CLI and storage layers; graphical screens, model provider keys, and chat streaming are documented in [Using Thinking Canvas](using-thinking-canvas.md), [Configuring Providers](configuring-providers.md), and [Chat Streaming Sessions](chat-streaming-sessions.md).

| Command | Example | What the user gets |
|---|---|---|
| `fabrik canvas project create` | `fabrik canvas project create --title T [--repo DIR]` | New virtual or linked project, prints `<id>  <title>` |
| `fabrik canvas project list` | `fabrik canvas project list [--json]` | Projects most-recent first, `(virtual)` when no repo path |
| `fabrik canvas project link` | `fabrik canvas project link --id ID --repo DIR` | Attaches repository directory, enables grounding and promote |
| `fabrik canvas project unlink` | `fabrik canvas project unlink --id ID` | Returns project to virtual state |
| `fabrik canvas board create` | `fabrik canvas board create --title T [--project PID]` | New board under explicit or default project |
| `fabrik canvas board list` | `fabrik canvas board list [--project PID]` | Boards of project ordered by creation time |
| `fabrik canvas board cluster` | `fabrik canvas board cluster --board BID` | `clusters N  positions M` or JSON `{clusters, positions}` |
| `fabrik canvas board sort` | `fabrik canvas board sort --board BID [--mode grid\|flow]` | `sorted N thoughts` or JSON position list |

Sources: [cli/cmd/fabrik/canvas.go:L21-L48](cli/cmd/fabrik/canvas.go#L21-L48), [cli/cmd/fabrik/canvas.go:L119-L167](cli/cmd/fabrik/canvas.go#L119-L167), [cli/cmd/fabrik/canvas.go:L233-L287](cli/cmd/fabrik/canvas.go#L233-L287), [cli/cmd/fabrik/canvas.go:L289-L345](cli/cmd/fabrik/canvas.go#L289-L345)

## How it works

Behind the user-facing commands is a three-layer flow: Cobra command constructors parse flags and resolve defaults, `canvasstore` performs validated SQL against the global database, and specialized packages implement thinking and linking. The board lifecycle is deliberately small so boards stay cheap to create and safe to delete.

```mermaid
graph TD
  newCanvasCmd["newCanvasCmd<br/>cli/cmd/fabrik/canvas.go"]
  newCanvasProjectCmd["newCanvasProjectCmd"]
  newCanvasBoardCmd["newCanvasBoardCmd"]
  resolveCanvasProjectID["resolveCanvasProjectID"]
  canvasWantsJSON["canvasWantsJSON"]
  canvasOK["canvasOK"]
  canvasErr["canvasErr"]
  CreateBoard["CreateBoard<br/>canvasstore/boards.go"]
  GetBoard["GetBoard"]
  ListBoards["ListBoards"]
  RenameBoard["RenameBoard"]
  TouchBoard["TouchBoard"]
  DeleteBoard["DeleteBoard"]
  scanBoard["scanBoard"]
  scanBoardRows["scanBoardRows"]
  AutoLinkBoard["AutoLinkBoard<br/>canvasapi/autolink.go"]

  newCanvasCmd --> newCanvasProjectCmd
  newCanvasCmd --> newCanvasBoardCmd
  newCanvasProjectCmd --> newCanvasProjectListCmd["newCanvasProjectListCmd"]
  newCanvasProjectCmd --> newCanvasProjectCreateCmd["newCanvasProjectCreateCmd"]
  newCanvasProjectCmd --> newCanvasProjectLinkCmd["newCanvasProjectLinkCmd"]
  newCanvasBoardCmd --> newCanvasBoardListCmd["newCanvasBoardListCmd"]
  newCanvasBoardCmd --> newCanvasBoardCreateCmd["newCanvasBoardCreateCmd"]
  newCanvasBoardListCmd --> resolveCanvasProjectID
  newCanvasBoardCreateCmd --> resolveCanvasProjectID
  resolveCanvasProjectID --> ListBoards
  resolveCanvasProjectID --> CreateBoard
  CreateBoard --> GetBoard
  RenameBoard --> GetBoard
  TouchBoard --> GetBoard
  GetBoard --> scanBoard
  ListBoards --> scanBoardRows
  newCanvasBoardCmd --> AutoLinkBoard
  newCanvasBoardListCmd --> canvasWantsJSON
  newCanvasBoardListCmd --> canvasOK
  newCanvasBoardListCmd --> canvasErr
```

A `Board` row carries five columns: `ID`, `ProjectID`, `Title`, `CreatedAt`, and `UpdatedAt`. `scanBoard` maps a single `sql.Row` into that struct by scanning `id, project_id, title, created_at, updated_at` in order, while `scanBoardRows` loops the same column order over `sql.Rows`, closes the rows, and returns `rows.Err()` so iteration errors are not swallowed. Both helpers are the only places that interpret the `canvas_boards` row shape, so all callers share one mapping.

`CreateBoard(ctx, projectID, title)` trims the project ID, rejects an empty value with `fabrik: project id is required`, opens the global database with `ensureDB(ctx)` and defers `releaseDB(db)`, verifies the parent exists with `rowExists(ctx, db, "canvas_projects", projectID)`, generates an ID with `store.NewHashID("cb-")`, stamps both times with `nowRFC3339()`, and inserts `id, project_id, title, created_at, updated_at` after trimming the title. It returns the freshly constructed `Board` rather than re-reading it, because the values are already known. `GetBoard(ctx, id)` normalizes the ID with `requireID(id, "board")`, queries by primary key, and translates `sql.ErrNoRows` into `fabrik: canvas board <id> not found`. `ListBoards(ctx, projectID)` requires a project ID, queries `WHERE project_id = ? ORDER BY created_at ASC`, and normalizes a nil slice to `[]Board{}` so JSON callers always see an array. `RenameBoard` and `TouchBoard` both update plus re-fetch via `GetBoard`, which means the returned timestamps reflect the write; `RenameBoard` sets `title` and `updated_at`, `TouchBoard` only bumps `updated_at`. `DeleteBoard` issues `DELETE FROM canvas_boards WHERE id = ?` and reports not-found when `RowsAffected()` is zero; thoughts and edges disappear through foreign-key cascade, which is why board deletion is a single statement with no manual cleanup.

Sources: [cli/internal/canvasstore/boards.go:L13-L32](cli/internal/canvasstore/boards.go#L13-L32), [cli/internal/canvasstore/boards.go:L35-L83](cli/internal/canvasstore/boards.go#L35-L83), [cli/cmd/fabrik/canvas.go:L21-L48](cli/cmd/fabrik/canvas.go#L21-L48), [cli/canvasapi/autolink.go:L12-L14](cli/canvasapi/autolink.go#L12-L14)

## Projects, Boards, and Defaults

Projects are the global namespace; boards are always children of exactly one project. The CLI makes this hierarchy explicit: `newCanvasProjectCmd` groups `list`, `create`, `link`, and `unlink`, while `newCanvasBoardCmd` groups `list`, `create`, `cluster`, and `sort`. There is no standalone board without a project, and every board list or create resolves a project ID first.

`resolveCanvasProjectID(cmd, flagVal)` implements the defaulting rule. If `--project` is non-blank after trimming, it is used verbatim. Otherwise the function calls `canvasstore.MostRecentProject(cmd.Context())`; if that returns nil it fails with a usage error telling the user to run `fabrik canvas project create --title T`. This is why a fresh machine with no projects cannot list or create boards until a project exists, and why most users never pass `--project` after their first project: the most-recent project by `last_opened_at` is the implicit context.

Project creation distinguishes virtual from linked at the flag level. `newCanvasProjectCreateCmd` defines `--title` and `--repo`, requires a non-empty title, and passes both to `canvasstore.CreateProject`. Omitting `--repo` creates a virtual brainstorming project; the list renderer shows `(virtual)` whenever `RepoPath` is nil or blank, otherwise it shows the path. `newCanvasProjectLinkCmd` requires both `--id` and `--repo` and delegates to `LinkRepo`, while `newCanvasProjectUnlinkCmd` requires `--id` and delegates to `UnlinkRepo`. Linking does not move boards; it only changes what the project is allowed to do, notably graph grounding and promotion.

Board storage mirrors that discipline. Board IDs use the `cb-` hash prefix, titles are trimmed on both create and rename, and an empty title after trimming is stored as empty rather than rejected — the CLI requires `--title` for creation, but the store itself does not enforce non-emptiness, leaving human-friendly validation at the command layer. Creation order is the display order: because `ListBoards` sorts by `created_at ASC`, the first board you create stays first, which matches the mental model of a project accumulating boards over time.

| Component | Location | Responsibility |
|---|---|---|
| `newCanvasProjectCmd` + 4 subcommands | `cli/cmd/fabrik/canvas.go` | Parse `--title`, `--repo`, `--id`; delegate to `canvasstore` project functions |
| `newCanvasBoardCmd` + 4 subcommands | `cli/cmd/fabrik/canvas.go` | Resolve project default; delegate to `CreateBoard`, `ListBoards`, `canvasthink` |
| `CreateBoard`, `GetBoard`, `ListBoards` | `cli/internal/canvasstore/boards.go` | Validated insert, point fetch, ordered list with single row mapping |
| `RenameBoard`, `TouchBoard`, `DeleteBoard` | `cli/internal/canvasstore/boards.go` | Title update, recency bump, cascading delete with not-found checks |
| `resolveCanvasProjectID` | `cli/cmd/fabrik/canvas.go` | Explicit flag wins, otherwise most-recent project or usage error |

Sources: [cli/cmd/fabrik/canvas.go:L90-L117](cli/cmd/fabrik/canvas.go#L90-L117), [cli/cmd/fabrik/canvas.go:L144-L216](cli/cmd/fabrik/canvas.go#L144-L216), [cli/internal/canvasstore/boards.go:L86-L139](cli/internal/canvasstore/boards.go#L86-L139), [cli/internal/canvasstore/boards.go:L142-L192](cli/internal/canvasstore/boards.go#L142-L192)

## Global Persistence and CLI Contract

Canvas state persists globally because every store function opens the same sidecar database instead of looking for state in the current directory. The root command's help text states the contract directly: global thinking-canvas sidecar backed by `canvas.db` under `FABRIK_CANVAS_DIR` or `~/.fabrik`, never inside a repository. `ensureDB` and `releaseDB` bracket every board operation, so each CLI invocation is a short open-use-close cycle with no daemon, no lock file in the repo, and no per-repo duplication. Linking a project to `C:/Arbeit/fabrik` does not move canvas data into that folder; it only records the path string on the project row so later steps know which codebase to ground against.

The CLI contract has three stable rules. First, output mode is orthogonal to operation: `canvasWantsJSON` walks from the leaf command up through parents looking for a `json` flag in either persistent or local flags and parses it as a boolean, so `fabrik canvas --json board list` and `fabrik canvas board list --json` behave identically. `canvasOK` wraps any payload as `{"ok":true,"data":...}` and substitutes an empty object for nil, which keeps JSON parsers from seeing a missing `data` field on empty results. Second, errors are dual-channel: `canvasErr` emits `{"ok":false,"error":...}` when JSON was requested and always returns the original error so Cobra still prints usage and sets the exit code. Third, validation happens before I/O where possible: missing `--title` on project or board create, missing `--board` on cluster and sort, and missing `--id` or `--repo` on link and unlink all fail with a `clierr.Usage` message that includes the correct invocation, without touching the database.

Edge cases are handled with explicit messages rather than empty results. Creating a board under a non-existent project fails with `fabrik: canvas project <id> not found` because `CreateBoard` checks `canvas_projects` first. Fetching, renaming, touching, or deleting a missing board fails with `fabrik: canvas board <id> not found`, either via `sql.ErrNoRows` translation or via zero `RowsAffected()`. An empty board list is not an error: the human renderer prints nothing, the JSON renderer emits an empty array thanks to the nil-to-empty normalization in `ListBoards` and the nil-to-empty handling for clusters and positions in the cluster and sort commands.

| Option / Key | Defined in | Meaning |
|---|---|---|
| `FABRIK_CANVAS_DIR` or `~/.fabrik` | `newCanvasCmd` long help | Directory holding global `canvas.db`; never a repo subdirectory |
| `--json` (persistent) | `newCanvasCmd` | Machine envelope `{"ok","data","error"}` for every subcommand |
| `--project` | `board list`, `board create` | Explicit project ID; default is most-recent `last_opened_at` |
| `--title` | `project create`, `board create` | Display name; trimmed before storage |
| `--repo`, `--id` | `project create`, `project link`, `project unlink` | Repository directory to attach; project ID to operate on |
| `--board`, `--mode` | `board cluster`, `board sort` | Target board ID; `grid\|flow` sort mode, default grid |

Sources: [cli/cmd/fabrik/canvas.go:L51-L102](cli/cmd/fabrik/canvas.go#L51-L102), [cli/cmd/fabrik/canvas.go:L222-L258](cli/cmd/fabrik/canvas.go#L222-L258), [cli/internal/canvasstore/boards.go:L35-L62](cli/internal/canvasstore/boards.go#L35-L62), [cli/internal/canvasstore/boards.go:L169-L192](cli/internal/canvasstore/boards.go#L169-L192)

## Layout Helpers and Auto-Link

Boards stay readable as they grow through two layout-only operations and one linking helper, none of which change thought text or ticket state. `newCanvasBoardClusterCmd` requires `--board`, calls `canvasthink.ClusterThoughts(ctx, boardID)`, and receives a tuple of clusters plus positions. In human mode it prints `clusters <n>  positions <m>`; in JSON mode it emits `{"clusters":..., "positions":...}`, substituting empty slices for nil so downstream visualizers never branch on null. `newCanvasBoardSortCmd` follows the same pattern with `canvasthink.SortBoard(ctx, boardID, mode)`, where `mode` is an optional `grid|flow` string defaulting to grid inside the think package. Human output is `sorted <n> thoughts`; JSON output is the position array directly.

`AutoLinkBoard(boardID, dryRun)` in `cli/canvasapi/autolink.go` is the programmatic entry point for suggesting edges between thoughts on the same board. It trims the board ID, aliases its result and edge-suggestion types to `canvaslink.Result` and `canvaslink.EdgeSuggestion` so callers depend on the stable `canvasapi` surface, and delegates entirely to `canvaslink.AutoLinkBoard(background(), boardID, dryRun)`. The `dryRun` parameter preserves the preview-then-apply pattern used elsewhere in canvas automation: callers can inspect suggested edges before persisting them. Like clustering and sorting, auto-link is advisory over existing thoughts; promotion to issues remains a separate explicit step, which is why the root help emphasizes that thoughts end in tickets only via the promote wizard.

Together these helpers explain the intended board lifecycle: create cheap boards under a virtual project, cluster and sort to see structure, auto-link to surface relationships, link the project when grounding is needed, then promote. Persistence functions never reorder or relink on their own — `TouchBoard` only bumps `updated_at` for recency, and `ListBoards` never re-sorts by update time — so layout choices remain stable until the user explicitly re-runs a helper.

Sources: [cli/cmd/fabrik/canvas.go:L289-L345](cli/cmd/fabrik/canvas.go#L289-L345), [cli/canvasapi/autolink.go:L12-L14](cli/canvasapi/autolink.go#L12-L14), [cli/internal/canvasstore/boards.go:L142-L166](cli/internal/canvasstore/boards.go#L142-L166)
