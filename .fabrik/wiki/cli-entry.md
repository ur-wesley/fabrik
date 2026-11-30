---
wiki_schema: 2
slug: cli-entry
title: CLI Command Surface
kind: subsystem
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/cmd/fabrik/root.go
    - cli/cmd/fabrik/issue.go
    - cli/cmd/fabrik/graph.go
    - cli/cmd/fabrik/canvas.go
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# CLI Command Surface

This page covers how the `fabrik` command tree is organized, how commands dispatch to local stores, and how to navigate from the root through `issue`, `graph`, `canvas`, and `wiki` subtrees. For overall placement in the system, see [System Architecture](architecture.md). For the databases behind `openIssueStore` and `openGraph`, see [Store Landscape](store-landscape.md); for the agent-facing equivalents of these commands, see [MCP Server Tools](mcp-server.md).

## Overview

For the user, `fabrik` is a single binary with a nested command tree: `fabrik <area> <verb> [args] [--json]`. Daily use centers on four areas. Ticket work is `fabrik issue list --status open --kind task`, `fabrik issue create "Fix rename dry-run" --kind bug --priority 1 --body "..." --json`, `fabrik issue show f-1a2b3c4d`, `fabrik issue move f-1a2b3c4d active --by alice --note "taking"`, `fabrik issue claim f-1a2b3c4d --by alice`, `fabrik issue close f-1a2b3c4d --reason "verified"`, `fabrik issue dep f-aaaa1111 f-bbbb2222 --kind blocks`, and `fabrik issue note f-1a2b3c4d "repro confirmed"`. Code understanding is `fabrik graph build`, `fabrik graph status --json`, `fabrik graph smart "where is rename validation?" --budget 4000 --nodes 40 --json`, `fabrik graph context360 newIssueCmd --snip`, `fabrik graph impact newIssueCmd --depth 3`, `fabrik graph trace A B --via C`, and `fabrik graph cypher "MATCH (a)-[e:calls]->(b) RETURN a,b LIMIT 50"`. Thinking-canvas work is `fabrik canvas project create --title "Search" [--repo DIR]`, `fabrik canvas board create --title "Plan" --project <pid>`, `fabrik canvas board cluster --board <bid>`, `fabrik canvas promote plan --board BID --winner BR --epic "Title" --features '[{"title":"F1","tasks":[{"title":"T1"}]}]'`, `fabrik canvas chat send --board BID --message "split this" --provider P --model M`, and `fabrik canvas handoff --thought TID`. Wiki work is `fabrik wiki build`, `fabrik wiki status`, `fabrik wiki list`, `fabrik wiki show <slug|llms|llms-full>`, `fabrik wiki search "dispatch" --limit 15`, `fabrik wiki ask "how are commands dispatched?"`, `fabrik wiki site --site-out DIR`, and `fabrik wiki serve --port 4321`.

Every read or mutation follows the same contract: parse flags and positional args, validate with a usage error on exit code 2, open the correct store for the current directory, call one store method, publish or print, and close. `--json` switches from human lines to machine output; `--json` on `issue`/`graph`/`wiki` prints the raw result object, while `--json` on `canvas` wraps it in an envelope. The global `-C/--C DIR` flag overrides the starting directory for repo resolution; `-v/--version` prints the version template `fabrik {{.Version}}`.

Sources: [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [cli/cmd/fabrik/repo.go:L7-L18](cli/cmd/fabrik/repo.go#L7-L18), [cli/cmd/fabrik/main.go:L13-L26](cli/cmd/fabrik/main.go#L13-L26)

## How it works

The binary is `cobra`-based. `main` executes `newRootCmd`, which assembles the tree with `AddCommand` and defines persistent flags. Each subtree constructor (`newIssueCmd`, `newGraphCmd`, `newCanvasCmd`, `newWikiCmd`) builds its own intermediate `root` command and registers leaf constructors. Leaves do no parsing beyond `cmd.Flags()` lookups and `args` validation; all business logic lives in `cli/internal/*` packages such as `issuestore`, `graph`, `canvasstore`, `canvasthink`, `canvaspromote`, `canvashandoff`, and `canvasapi`/`wiki`.

```mermaid
graph TD
  main --> newRootCmd
  newRootCmd --> newIssueCmd
  newRootCmd --> newGraphCmd
  newRootCmd --> newCanvasCmd
  newRootCmd --> newWikiCmd
  newIssueCmd --> openIssueStore
  openIssueStore --> issuestore.Store
  newIssueCmd --> issueStoreErr
  newIssueCmd --> publishIssueWrite
  newIssueCmd --> publishIssueNote
  newIssueCmd --> applyCreateTemplate
  newIssueCmd --> mergeLabels
  newGraphCmd --> openGraph
  openGraph --> graph.DB
  newGraphCmd --> graphReadFlags
  newGraphCmd --> addReadFlags
  newGraphCmd --> runGraphCheckCmd
  newCanvasCmd --> canvasWantsJSON
  newCanvasCmd --> canvasOK
  newCanvasCmd --> canvasErr
  newCanvasCmd --> resolveCanvasProjectID
  newWikiCmd --> canvasapi.WikiBuild
  canvasapi.WikiBuild --> wiki.BuildOpts
```

Dispatch lifecycle for `fabrik issue move f-abc12345 done --json`: `newIssueMoveCmd` checks `len(args)==2` and `issueIDRe` (`^f-[0-9a-f]{8,32}$`), validates status with `issuestore.IsValidStatus`, calls `openIssueStore` which calls `store.RequireRepo(repoStartDir())` then `issuestore.Open`, calls `st.Transition(ctx,id,status,by,note,force)`, calls `publishIssueWrite` which delegates to `export.PublishAfterSave(ctx,st,issueID,"write")`, then either `json.NewEncoder(cmd.OutOrStdout()).Encode(res.Issue)` or `issuestore.PrintIssueLine`. The same open-call-publish-print-close shape appears in `create`, `edit`, `claim`, `unclaim`, `close`, `dep`, and `note`, with `publishIssueNote` used only for notes. For `fabrik graph smart "q" --budget 4000 --nodes 40 --snip --json`: `addReadFlags` supplies `--budget/--nodes/--snip/--json` defaults `4000/40/false/false`, `graphReadFlags` reads them, `openGraph` calls `graph.Open(ctx,repoStartDir())`, then `db.Smart(ctx,question,graph.ReadOpts{Budget,Nodes,Snip})` returns `{nodes,edges,extra,budget}`, printed by `graph.PrintSmart` or `graph.PrintSmartJSON`. Canvas leaves instead resolve scope with `resolveCanvasProjectID` (explicit `--project` or `canvasstore.MostRecentProject` by `last_opened_at`), check `canvasWantsJSON` by walking `cmd` and parents for the persistent `--json` flag, and report via `canvasOK` (`{"ok":true,"data":...}`) or `canvasErr` (`{"ok":false,"error":...}` plus returned error). Wiki leaves delegate to `canvasapi.WikiBuild/WikiStatus/WikiList/WikiRead/WikiSearch/WikiAsk/WikiExportSite/WikiServeSite` with a `wiki.BuildOpts{RepoPath,OutDir,Mode,Fresh,Site,Provider,Model,Concurrency}` value object.

The key design decision is thin commands plus shared helpers: validation and output stay in `cli/cmd/fabrik/*`, storage and analysis stay in `cli/internal/*`, so adding a verb never touches the store schema.

Sources: [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [cli/cmd/fabrik/issue.go:L20-L60](cli/cmd/fabrik/issue.go#L20-L60), [cli/cmd/fabrik/graph.go:L79-L95](cli/cmd/fabrik/graph.go#L79-L95), [cli/cmd/fabrik/canvas.go:L50-L102](cli/cmd/fabrik/canvas.go#L50-L102)

## Issue commands

`newIssueCmd` in `cli/cmd/fabrik/issue.go` registers eleven verbs: `list`, `ready`, `show`, `create`, `move` (alias `status`), `edit` (alias `update`), `claim`, `unclaim`, `close`, `dep`, `note`. `list` filters by `--status/--kind/--label/--parent/--assignee/--tier` into `issuestore.ListFilter{Status,Kind,Label,ParentID,Assignee,Tier}` and calls `st.ListFiltered`; it rejects bad `--status` with `clierr.Usage("fabrik: status must be backlog, open, active, in_review, needs_testing, blocked, done, or cancelled")` and bad `--kind` with the `task, bug, feature, epic, or chore` message, and `--tier` must be `human|agent`. `ready` takes no filter and calls `st.Ready` to return only unblocked work. `show` requires one `f-*` id and calls `st.Show`, rendering with `issuestore.PrintShowText` or JSON.

`create` joins all positional args as the title (`strings.Join(args," ")`), applies `--template bug|feature|epic|task` through `applyCreateTemplate` which fills `--kind/--status/--body/--acceptance` only when the corresponding flag was not changed, honors `--backlog` as shorthand for `--status backlog`, then calls `st.Create` with `issuestore.CreateInput{Title,Body,Acceptance,Priority,Kind,Status,ParentID,Labels,Reporter}` where `priority` defaults to `2` and `kind` defaults to `task`. `move` calls `st.Transition` and prints the extra `note <id>` line when `res.NoteID` is set. `edit` builds `issuestore.UpdateInput` field-by-field using `flags.Changed("title"|"body"|"acceptance"|"priority"|"kind"|"status"|"parent"|"assignee"|"reporter")`, supports `--clear-parent/--clear-assignee`, and handles labels three ways: `--label` replaces the whole set, while `--add-label/--remove-label` loads the current issue with `st.Get` and merges via `mergeLabels(cur,add,remove)` with case-insensitive removal. `claim` with no id claims next ready work (`st.Claim(ctx,"",by)` with `--by` default `fabrik`); `unclaim` and `close` add `--force` to override the active-assignee check, and `close --reason` is stored as a note. `dep` defaults `--kind blocks` (or `relates`) and distinguishes missing `blocked` versus `blocker` ids by probing `st.Get`; `note` joins remaining args as the body and calls `st.Note`. Errors from missing ids map through `issueStoreErr` to `fabrik: issue <id> not found` when `errors.Is(err,issuestore.ErrNotFound)`.

| Verb | Example | Store call |
|---|---|---|
| `list` | `fabrik issue list --status active --assignee alice --json` | `ListFiltered` |
| `create` | `fabrik issue create "Add retry" --template task --label net,retry` | `Create` + `publishIssueWrite` |
| `move` | `fabrik issue move f-abc12345 in_review --by alice` | `Transition` + `publishIssueWrite` |
| `edit` | `fabrik issue edit f-abc12345 --add-label urgent --priority 1` | `Get` + `mergeLabels` + `Update` |
| `claim/unclaim/close/dep/note` | `fabrik issue claim --by bob --json` | `Claim/Unclaim/CloseIssueBy/Dep/Note` |

Sources: [cli/cmd/fabrik/issue.go:L62-L168](cli/cmd/fabrik/issue.go#L62-L168), [cli/cmd/fabrik/issue.go:L236-L293](cli/cmd/fabrik/issue.go#L236-L293), [cli/cmd/fabrik/issue.go:L454-L528](cli/cmd/fabrik/issue.go#L454-L528), [cli/cmd/fabrik/issue.go:L575-L656](cli/cmd/fabrik/issue.go#L575-L656)

## Graph commands

`newGraphCmd` registers `build`, `repair-fts`, `status`, `smart`, `context360`, `impact`, `trace`, `detect-changes`, `rename`, `route-map`, `cypher`, `god-nodes`, and `snapshot`. The `Long` help on the `graph` root is itself documentation: reads share `{nodes,edges,extra,budget}` with `--budget` default `4000` max `16000` plus `--nodes` default `40` max `200`, snippets only with `--snip`, human text is one line per node or edge. `build` is incremental by `mtime+size` with hash on change, rebuilding only the dirty closure of changed files plus reverse-import and call dependents and degrading to full rebuild when more than 30% is dirty (`full:true`); `--jobs N` tunes the parse pool with `0` meaning auto clamped `4–16`, `--fresh` deletes and rebuilds via `graph.FreshBuild`, and `--check` delegates to `runGraphCheckCmd` which calls `db.CheckStale` and returns `&check.ExitError{Code:2}` when stale without writing. `repair-fts` calls `db.RepairFTS` to rebuild search tables from nodes. `status` calls `graph.RepoStatus` without needing an open DB handle.

Reads all follow the `graphReadFlags` + `openGraph` + `db.<Method>` + `graph.Print*` pattern. `smart <question>` groups by process and community and replaces older query verbs; `context360 <symbol>` returns file plus callers, callees, community, processes, and routes; `impact <symbol> --depth 3` (max `10`) groups blast radius by depth with ambiguity flags; `trace <from> <to> [--via symbol]` returns a directed path with per-hop confidence; `detect-changes [--ref HEAD]` maps `git diff` to symbols, processes, and communities; `rename <symbol> [--include-gods]` dry-runs every occurrence and refuses god-node hubs unless opted in; `route-map [--framework X]` dumps routes joined to handlers and processes; `cypher <query> [--limit 50]` accepts only read-only `MATCH ... RETURN ... LIMIT n` with edge kinds `calls|references|member|contains|imports|inherits|implements` or `*`, rejecting `CREATE/SET/DELETE/MERGE`, semicolons, or missing `LIMIT`; `god-nodes [--top 20]` lists hubs with in/out degree and pagerank; `snapshot [--include-external]` dumps the full layout with `graph.SnapshotOpts{IncludeExternal}` and prints `nodes %d edges %d communities %d (%dms)` in text mode.

Sources: [cli/cmd/fabrik/graph.go:L13-L47](cli/cmd/fabrik/graph.go#L13-L47), [cli/cmd/fabrik/graph.go:L97-L162](cli/cmd/fabrik/graph.go#L97-L162), [cli/cmd/fabrik/graph.go:L211-L269](cli/cmd/fabrik/graph.go#L211-L269), [cli/cmd/fabrik/graph_queries.go:L11-L73](cli/cmd/fabrik/graph_queries.go#L11-L73)

## Canvas commands

`newCanvasCmd` is the global sidecar: data lives in `canvas.db` under `FABRIK_CANVAS_DIR` or `~/.fabrik`, never inside a repo, and every command accepts the persistent `--json` envelope. It registers `project`, `board`, `thought`, `edge`, `branch`, `decide`, `promote`, `autolink`, `chat`, `handoff`, and `sync-status`. `newCanvasProjectCmd` groups `list/create/link/unlink`: `list` orders most-recent first and prints `(virtual)` when `RepoPath` is nil or blank; `create` requires `--title` with optional `--repo DIR` (omit for virtual brainstorming) via `canvasstore.CreateProject`; `link` requires `--id/--repo` via `canvasstore.LinkRepo`; `unlink` requires `--id` via `canvasstore.UnlinkRepo`. Virtual projects get no graph grounding and no promote until linked, with `resolveCanvasProjectID` falling back to `MostRecentProject` by `last_opened_at` and emitting `fabrik: no canvas project (create one with: fabrik canvas project create --title T)` when empty.

`newCanvasBoardCmd` groups `list/create/cluster/sort`: `list/create` take `--project` defaulting to most-recent; `cluster --board BID` calls `canvasthink.ClusterThoughts` returning `clusters,positions` (layout only, no content change) and prints `clusters %d positions %d`; `sort --board BID [--mode grid|flow]` calls `canvasthink.SortBoard` and prints `sorted %d thoughts`. The workflow verbs in `canvas_workflow.go` bridge thought to execution: `autolink --board BID [--dry-run]` calls `canvaslink.AutoLinkBoard` and prints `scanned %d refs stripped %d refs updated %d edge suggestions %d edges applied %d`; `promote plan|run --board BID --winner BR --epic TITLE --features JSON [--epic-body/--epic-thought/--disagree/--dry-run]` parses `--features` with `parsePromoteSpec` into `canvaspromote.PromoteSpec{EpicTitle,EpicBody,EpicThoughtID,DisagreeAndCommit,DryRun,Features}` and calls `canvaspromote.PromoteBranch`, where `plan` always dry-runs and prints `epic %q features %d planned blocks %d (dry-run, writes nothing)`; `chat send --board BID --provider P --model M --message MSG [--scope JSON]` normalizes the provider with `canvasacp.NormalizeProvider`, creates an ACP session with `canvasstore.CreateACPSession`, appends user history, dispatches via `selectCanvasACPProvider` and `collectChatEvents`, then appends the assistant reply; `handoff --thought TID [--execute] [--provider/--model/--dry-run]` compiles with `canvashandoff.CompileContextPacket` or dispatches with `canvashandoff.ExecuteHandoff`; `sync-status --board BID` calls `canvashandoff.SyncBoardIssueStatusDetail` and prints `thought issue status` triples. Variables `title, repo string` on project create and `id, repo string` on project link are the concrete link between flags and store calls.

Sources: [cli/cmd/fabrik/canvas.go:L21-L48](cli/cmd/fabrik/canvas.go#L21-L48), [cli/cmd/fabrik/canvas.go:L108-L167](cli/cmd/fabrik/canvas.go#L108-L167), [cli/cmd/fabrik/canvas.go:L169-L216](cli/cmd/fabrik/canvas.go#L169-L216), [cli/cmd/fabrik/canvas.go:L222-L345](cli/cmd/fabrik/canvas.go#L222-L345), [cli/cmd/fabrik/canvas_workflow.go:L21-L105](cli/cmd/fabrik/canvas_workflow.go#L21-L105)

## Wiki commands and shared services

`newWikiCmd` registers `build`, `status`, `list`, `show`, `search`, `ask`, `site`, and `serve`. `build [--mode auto|deterministic|ai] [--fresh] [--site] [--out DIR] [--provider/--model] [--concurrency 3] [--root-llms-txt] [--json]` builds `wiki.BuildOpts` and calls `canvasapi.WikiBuild`, printing `wiki built (<mode> / <generator>): <total> pages (<written> written, <skipped> skipped), <caps> capabilities, <chunks> search chunks (<ms>ms)` plus `version|git|generated` provenance, output and site directories, and warnings. `status [--out] [--json]` calls `canvasapi.WikiStatus` and exits `2` via `check.ExitError` when missing or stale (`stale (%d pages, %d files)`). `list` calls `canvasapi.WikiList` and prints `slug kind ~tokens [STALE] — title` lines. `show <slug|llms|llms-full>` calls `canvasapi.WikiRead`, warns on stderr when `page.Stale` with reasons, and prints raw Markdown unless `--json`. `search <query> [--limit 15]` calls `canvasapi.WikiSearch` and prints `[matchKind] title > heading (slug#anchor)` plus snippet. `ask <question>` calls `canvasapi.WikiAsk` grounded in wiki plus code graph. `site [--out] [--site-out]` calls `canvasapi.WikiExportSite`; `serve [--out] [--port 4321] [--open] [--provider/--model]` calls `canvasapi.WikiServeSite` on `127.0.0.1:<port>` with `0` meaning random free port.

The shared-service pattern matters: wiki leaves never touch the database directly from `cli/cmd/fabrik/wiki.go`; they translate flags into `BuildOpts` or positional args and delegate to `canvasapi`, which owns generation, freshness, search, and serving. `printWikiJSON` indents all `--json` output, unlike the compact encoders in `issue`/`graph`.

Sources: [cli/cmd/fabrik/wiki.go:L16-L34](cli/cmd/fabrik/wiki.go#L16-L34), [cli/cmd/fabrik/wiki.go:L36-L89](cli/cmd/fabrik/wiki.go#L36-L89), [cli/cmd/fabrik/wiki.go:L91-L159](cli/cmd/fabrik/wiki.go#L91-L159), [cli/cmd/fabrik/wiki.go:L188-L249](cli/cmd/fabrik/wiki.go#L188-L249)

## Adding a new command

Add a leaf where its area lives: `issue.go` for tickets, `graph.go` plus `graph_queries.go` for reads, `canvas.go` plus `canvas_workflow.go`/`canvas_thoughts.go`/`canvas_decide.go` for canvas, `wiki.go` for wiki. Copy the nearest leaf: define `newXxxCmd` returning `*cobra.Command` with `Use`, `Short`, `RunE`, and `cmd.Flags()` bindings using the same variable idiom (`asJSON bool`, `title, repo string`, `id, repo string`, `force bool`, `kind string`, `labels []string`, `body, acceptance, kind, status, parentID, reporter, template string`). Validate early with `clierr.Usage("fabrik: usage: ...")` so misuse exits `2` via `main`; reuse `issueIDRe` for ticket ids and `issuestore.IsValidStatus/IsValidKind` for enums. Open scope with `openIssueStore(cmd)` for tickets, `openGraph(cmd)` for the code graph, `resolveCanvasProjectID(cmd,project)` for canvas project defaulting, or `repoStartDir()` for path-only services like wiki. Call exactly one `cli/internal/*` method, then publish when mutating tickets (`publishIssueWrite` for writes, `publishIssueNote` for notes), then branch on output: `canvasWantsJSON/canvasOK/canvasErr` for canvas envelope commands, `printWikiJSON` for wiki, or direct `json.NewEncoder(cmd.OutOrStdout()).Encode` plus `Print*` text helpers elsewhere. Register the constructor in the area root (`root.AddCommand(newIssueXxxCmd())` inside `newIssueCmd`, and analogously for `newGraphCmd`, `newCanvasProjectCmd`/`newCanvasBoardCmd`/`newCanvasCmd`, `newWikiCmd`), and add the area root to `newRootCmd` only when introducing a whole new area. Always `defer st.Close()` or `defer db.Close()` after a successful open, always normalize empty versus nil slices for JSON (`if issues==nil {issues=[]...}`), and always thread `cmd.Context()` so cancellation propagates.

| Component | Location | Responsibility |
|---|---|---|
| `newRootCmd` | `cli/cmd/fabrik/root.go` | Assemble tree, define `-C/--C` and `-v/--version` |
| `newIssueCmd/newGraphCmd/newCanvasCmd/newWikiCmd` | `cli/cmd/fabrik/issue.go,graph.go,canvas.go,wiki.go` | Group verbs per store |
| `openIssueStore/openGraph/resolveCanvasProjectID` | `cli/cmd/fabrik/issue.go,graph.go,canvas.go` | Resolve repo or project scope |
| `issueStoreErr/publishIssueWrite/canvasOK/canvasErr` | `cli/cmd/fabrik/issue.go,canvas.go` | Normalize errors, publish, format output |

Sources: [cli/cmd/fabrik/root.go:L9-L25](cli/cmd/fabrik/root.go#L9-L25), [cli/cmd/fabrik/issue.go:L20-L52](cli/cmd/fabrik/issue.go#L20-L52), [cli/cmd/fabrik/canvas.go:L67-L102](cli/cmd/fabrik/canvas.go#L67-L102), [cli/cmd/fabrik/canvas_workflow.go:L54-L70](cli/cmd/fabrik/canvas_workflow.go#L54-L70)
