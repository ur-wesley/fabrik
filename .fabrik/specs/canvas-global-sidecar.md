# Engineering Spec: Global Thinking Canvas Sidecar (canvas-global-sidecar)

Status: HARDENED v3 FINAL (2026-11-19; supersedes DRAFT and `.fabrik/specs/decision-canvas.md` C01..C21 plan)
Product vision: docs/CANVAS.md (vision kept; its storage section `2.x / 6.1 / 6.3` is REPLACED by this spec)
Targets: cli/internal/canvasstore/*, cli/internal/sqlmigrate/sql/canvas/*, cli/internal/canvasacp/*,
  cli/internal/canvasthink/*, cli/internal/canvasdecide/* (NEW), cli/internal/canvaspromote/* (NEW),
  cli/cmd/fabrik/canvas.go, cli/internal/mcpserver/canvas_*.go,
  gui/service.go + frontend Canvas tab

> Canonical package paths (DRAFT said `cli/internal/acp/*` - WRONG, that package does not exist).
> ACP lives at `cli/internal/canvasacp/*` (`provider.go`, `opencode.go`, `cursor.go`, `fake.go`).
> Think ops live at `cli/internal/canvasthink/*` (`split.go`, `cluster.go`, `branch.go`).
> Decide lives at `cli/internal/canvasdecide/*` (NEW: `classify.go`, `decide.go`).
> Promote lives at `cli/internal/canvaspromote/*` (NEW: `promote.go`).
> There is NO `classify.go` / `decisions.go` / `decompose.go` / `handoff.go` under canvasthink yet.
> Path-correction table (OLD docs -> NEW truth): `cli/internal/acp/*` -> `cli/internal/canvasacp/*`;
`cli/internal/canvas/*` + `cli/internal/canvas/agent.go|classifier.go|decision.go` (CANVAS.md 6.3) ->
  `cli/internal/canvasacp/*` + `cli/internal/canvasdecide/*`; `canvas_nodes` table (CANVAS.md 2.1/6.1) ->
  `canvas_thoughts` + `canvas_layout` (this spec section 2); `.fabrik/issues.db` canvas tables (OLD C-plan) ->
  global `canvas.db` (this spec section 1).

---

## 1. Why sidecar, why global (REVIEW verdict)

- Canvas lives BESIDE tickets (thoughts can end in tickets via Promote), never inside them.
- Canvas has its own GLOBAL DB: `~/.fabrik/canvas.db` with `FABRIK_CANVAS_DIR` override,
  resolved by `store.CanvasDir()` / `store.CanvasDBPath()` in `cli/internal/store/paths.go`
  (sibling of `FABRIK_MEMORY_DIR` / `MemoryDBPath()`; never inside a repo, never git-synced).
- SQLite open flags (ALL connections, via `sqliteutil.DSN` in `cli/internal/sqliteutil/dsn.go`):
  `_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)`.
  FK cascades below RELY on `foreign_keys(1)` - tests must fail closed if the DSN changes.
- Connection policy: CLI opens per-call and closes (`ensureDB`/`releaseDB` in
  `canvasstore/db.go`); long-lived hosts (Wails, MCP server) call
  `canvasstore.EnableSharedPool(true)` once and share ONE connection (`SetMaxOpenConns(1)`).
  `ResetSharedPoolForTest()` re-points tests at temp dirs. No other pooling.
- Migrations: `sqlmigrate.ApplySQLite(ctx, canvas, path)` applies
  `cli/internal/sqlmigrate/sql/canvas/*.sql` in order, tracked in `schema_migrations`
  (`version INTEGER PK, filename, applied_at`). Current head: `001_init.sql`; next: `002` (section 2.2).
- Rule: Canvas NEVER owns open|active|done status values - issues do. Thought kinds are
  `idea|decision|feature|todo-draft` only; `NormalizeThoughtKind` REJECTS
  `open|active|done` with an explicit error. Only the Promote wizard (P01) materializes
  real issues, and only then writes `thought.issue_id / thought.issue_repo`.
- Virtual projects: `canvas_projects.repo_path` is NULLABLE. NULL means virtual
  (brainstorming with no directory): no graph grounding, no promote until linked via G03.
  Projects sort by `last_opened_at` DESC, `created_at` DESC for fast switching.
- The OLD plan (Epic f-daea4cb3 + C01..C21 f-8eb97b0b..f-39171a4f) put `canvas_*` tables in
  `.fabrik/issues.db` repo-local with git sync - WRONG per REVIEW. Those issues stay OPEN
  but are SUPERSEDED by the new Epic; do not build them.

## 2. Global schema (`001_init.sql` normative + `002` planned)

### 2.1 `001_init.sql` (implemented, normative summary)

All timestamps UTC RFC3339Nano (`nowRFC3339()`). IDs `store.NewHashID` (rand16+sha256, 8 hex chars):
projects `cp-`, boards `cb-`, branches `cbr-`, thoughts `ct-`, edges `ce-`, sessions `cas-`, messages `ccm-`.
JSON columns carry DB defaults so readers never see NULL: `'[]'` lists, `'{}'` objects; app re-validates
via `normalizeJSONDoc(raw, def)`. DSN pragmas `foreign_keys(1)+WAL+busy_timeout(5000)` REQUIRED.

- `canvas_projects(id PK, title NOT NULL DEFAULT '', repo_path NULL, last_opened_at NOT NULL, created_at NOT NULL)`
  + `INDEX canvas_projects_last_opened ON (last_opened_at DESC)`.
- `canvas_boards(id PK, project_id REF canvas_projects(id) ON DELETE CASCADE, title, created_at, updated_at)`
  + `INDEX canvas_boards_project ON (project_id)`.
- `canvas_branches(id PK, board_id REF canvas_boards(id) ON DELETE CASCADE,`
  ` parent_branch_id REF canvas_branches(id) ON DELETE SET NULL,`
  ` name DEFAULT '', status DEFAULT 'draft', commit_rationale DEFAULT '', created_at, updated_at)`
  status `draft|candidate|promoted|archived` (`NormalizeBranchStatus`, empty -> `draft`).
  + `INDEX canvas_branches_board ON (board_id)`.
- `canvas_thoughts(id PK, board_id REF canvas_boards(id) ON DELETE CASCADE,`
  ` branch_id REF canvas_branches(id) ON DELETE SET NULL,`
  ` kind DEFAULT 'idea', title DEFAULT '', body DEFAULT '', issue_id NULL, issue_repo NULL,`
  ` file_refs_json DEFAULT '[]', meta_json DEFAULT '{}', created_at, updated_at)`
  kind `idea|decision|feature|todo-draft` (`NormalizeThoughtKind` rejects `open|active|done`).
  `issue_id/issue_repo` written ONLY by P01.
  + `INDEX canvas_thoughts_board ON (board_id)`, `INDEX canvas_thoughts_branch ON (branch_id)`.
- `canvas_layout(thought_id PK REF canvas_thoughts(id) ON DELETE CASCADE, x REAL DEFAULT 0, y REAL DEFAULT 0)`
  No timestamps by design; `SetPosition` upserts (`ON CONFLICT(thought_id) DO UPDATE`).
- `canvas_edges(id PK, board_id REF canvas_boards(id) ON DELETE CASCADE,`
  ` from_id REF canvas_thoughts(id) ON DELETE CASCADE, to_id REF canvas_thoughts(id) ON DELETE CASCADE,`
  ` kind DEFAULT 'relates', auto_linked INTEGER DEFAULT 0, confidence REAL DEFAULT 0, created_at)`
  kind `leads_to|branch_of|implements|relates` + `blocks` LOCAL-ONLY (never to `issue_deps` until P01).
  `NormalizeEdgeKind` empty -> `relates`. `CreateEdge` rejects self-loops + cross-board endpoints.
  + `INDEX canvas_edges_board ON (board_id)` (001).
- `canvas_decisions(thought_id PK REF canvas_thoughts(id) ON DELETE CASCADE,`
  ` reversibility DEFAULT '', info_confidence INTEGER 0..100, working_backwards_json DEFAULT '{}',`
  ` criteria_json DEFAULT '[]', options_json DEFAULT '[]',`
  ` selected_branch_id REF canvas_branches(id) ON DELETE SET NULL,`
  ` disagree_and_commit DEFAULT '', decided_by DEFAULT '', decided_at NULL)`
  `UpsertDecision`: `info_confidence` 0..100, JSON valid, selected branch same-board, thought exists;
  upsert `ON CONFLICT(thought_id) DO UPDATE`.
- `canvas_acp_sessions(id PK, board_id REF canvas_boards(id) ON DELETE CASCADE,`
  ` provider DEFAULT '', model DEFAULT '', scope_json DEFAULT '{}', created_at)`
  provider `opencode|cursor` (`NormalizeACPProvider`). Append-only: no `updated_at`.
  + `INDEX canvas_acp_sessions_board ON (board_id)`.
- `canvas_chat_messages(id PK, session_id REF canvas_acp_sessions(id) ON DELETE CASCADE,`
  ` role DEFAULT '', body DEFAULT '', patch_json NULL, created_at)`
  `patch_json` NULL = pure chat; non-empty MUST be valid JSON. Order `(created_at ASC, rowid ASC)`.
  + `INDEX canvas_chat_messages_session ON (session_id)`.

### 2.2 `002_hardening.sql` (PLANNED, X01 - exact DDL intent)

Closes the 001 gaps; additive only, no rewrites of existing tables/columns:

```sql
CREATE UNIQUE INDEX IF NOT EXISTS canvas_edges_nodup
  ON canvas_edges(board_id, from_id, to_id, kind);
CREATE INDEX IF NOT EXISTS canvas_edges_endpoints ON canvas_edges(from_id, to_id);
CREATE INDEX IF NOT EXISTS canvas_thoughts_issue ON canvas_thoughts(issue_id);
CREATE INDEX IF NOT EXISTS canvas_branches_status ON canvas_branches(board_id, status);
ALTER TABLE canvas_decisions ADD COLUMN signals_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE canvas_acp_sessions ADD COLUMN status TEXT NOT NULL DEFAULT 'active';
ALTER TABLE canvas_acp_sessions ADD COLUMN last_used_at TEXT NOT NULL DEFAULT '';
```

Semantics: nodup index makes duplicate `(board,from,to,kind)` inserts FAIL at the DB (app keeps
pre-check for the `fabrik:` message); endpoints index speeds `ListEdgesForThought`; issue index
speeds promote re-run scans; status index speeds winner/loser queries. `signals_json` carries the
D01 classifier signals (readers: column first, `meta_json.signals` fallback for 001 DBs).
Session `status in active|cancelled|closed` + `last_used_at` (touch on every Send); Cancel sets
`cancelled`, never deletes (history preserved).

Referential rules (all writers): boards -> one project; thoughts/branches/edges -> one board
(thoughts reject cross-board `branch_id`; edges reject cross-board endpoints);
`DeleteProject`/`DeleteBoard` cascade; branch delete SETs NULL on `thoughts.branch_id` +
`decisions.selected_branch_id`; thought delete cascades layout+decisions+edges endpoints.

## 3. Packages (corrected paths)

- `cli/internal/canvasstore/`: global DB open (shared-pool like `memory/open.go`), migration
  runner for `sql/canvas/`, CRUD for projects/boards/branches/thoughts/layout/edges/
  decisions/acp-sessions/chat. Touch rules: project touch -> `last_opened_at`; board
  rename/touch -> `updated_at`; thought update -> `updated_at`; ACP Send -> session
  `last_used_at` (after 002). Files: `db.go projects.go boards.go branches.go thoughts.go
  layout.go edges.go decisions.go acpsessions.go chat.go types.go`.
- `cli/internal/canvasacp/`: `ACPProvider` interface + `OpenCodeAdapter` + `CursorAdapter`
  + `FakeProvider` (scripted replies; `go test ./...` 100 percent offline). See section 4.
- `cli/internal/canvasthink/`: split (`split.go`), cluster/sort (`cluster.go`), branch
  compare/merge (`branch.go`). Local-only EXCEPT future P01/D02 side effects.
  MUST NEVER import `issuestore`. See section 5.
- `cli/internal/canvasdecide/` (NEW, PLANNED): classifier + trade-off/WB commit. See section 6.
- `cli/internal/canvaspromote/` (NEW, PLANNED): P01 wizard. See section 7.

## 4. ACP: dual provider + model picker + discovery/state (A01-A03)

```go
type ACPProvider interface {
  Name() Provider                                         // opencode | cursor
  Version(ctx) (string, error)                            // CLI --version, "" when missing
  Health(ctx) (HealthStatus, error)                       // ok|degraded|missing (+ fallback flag)
  ListModels(ctx) ([]ModelInfo, error)                     // discovery for the picker
  StartSession(ctx, boardID, model string, scope []string) (SessionHandle, error)
  Send(ctx, handle SessionHandle, userMsg string) (<-chan PatchEvent, error)
  Cancel(handle SessionHandle) error
}
type HealthStatus struct { Status string; Binary string; Version string; Fallback bool }
type ModelInfo struct { ID string; Label string }          // Label shown in the picker
type SessionHandle struct { ID, Provider, BoardID, Model string; Scope []string }
```

- Transports (`exec.Runner` injected, nil = `exec.OSRunner`):
  `ListModels` = `opencode models --format json` / `cursor-agent models --format json`;
  `Send` = `opencode run --format json <scoped prompt>` / `cursor-agent run --format json <scoped prompt>`,
  one CLI call per message, parsed output streamed on a channel closed when done;
  `Version` = `<bin> --version` trimmed (missing binary -> `""`, nil error).
- Discovery/health matrix (exact behavior): binary missing from PATH -> `Health={missing}`,
  `ListModels` returns static fallback (`DefaultOpenCodeModels` opencode-default/reasoner;
  `DefaultCursorModels` cursor-default/reasoner), NO error (CI + picker never crash).
  Binary present + parseable -> `Health={ok, version}` + live list. Binary present but
  `models` fails/unparsable -> `Health={degraded, version?}` + error `fabrik: <bin> models: ...`.
  Tolerant parser (`parseModelsOutput`, shared): bare array of objects OR plain id strings,
  OR envelope under `models`/`data`; id spelled `id|model|name`, label `label|name|id`.
  Picker shows offline-list badge whenever `Fallback=true`.
- Session lifecycle (TWO layers): (a) in-memory live handle (`opencode-sess-N`/`cursor-sess-N`,
  mutex + `cancelled` + `active` cancel funcs); (b) persisted `canvas_acp_sessions` row (`cas-...`)
  + `AppendChatMessage` history. `StartSession` requires boardID + model, does NOT validate
  model against `ListModels` (offline-safe); `FakeProvider.StartSession` DOES require a scripted
  model (deterministic tests). Unknown ID on Send/Cancel -> error; double-Cancel ->
  `already cancelled`; Cancel aborts in-flight CLI call + marks persisted row `cancelled`;
  ctx cancellation drops remaining events; empty message -> error.
- PatchEvent schema (exact, `provider.go`): `{op?, payload?, reply?}`,
  `op in create|split|merge|move|link` (`PatchOp.Valid()`). `Validate()`: reply-only = `op==""` +
  non-empty reply + NO payload; patch = valid op + non-empty valid-JSON payload.
  Per-op payload schemas (shared by `canvas_patch` applier, section 8.2):
  `create {branch_id?, kind, title, body?, file_refs?, meta?}` |
  `split {thought_id, parts[{kind,title,body}]}` | `merge {winner_id, loser_id, rationale}` |
  `move {thought_id, x, y}` | `link {from, to, kind?, confidence?}`.
- Adapter output parser (`parsePatchEvents`, shared): (1) whole-document JSON array (invalid
  entries filtered), (2) one event/envelope per line, (3) single event object,
  (4) generic `reply|text|message|content` envelope -> reply-only, (5) raw text -> reply-only;
  empty stdout -> `(empty response from opencode)`.
- `FakeProvider` (tests only): `NewFakeProvider(name, models...)` (default opencode +
  `DefaultFakeModels`); `Send` streams exactly 3 scripted events (reply echo + create
  `{title, body}` + link `{from,to,kind}`), honoring ctx.
- Consumer contract (TODAY): `SuggestSplit` reads ONLY `PatchOpCreate` (`{title,body,kind}`, skip
  empty titles, error on zero parts); `SuggestClusters` reads `PatchOpCreate` as ordered label
  overrides + `PatchOpLink` (`{from,to,kind}`, unknown endpoints ignored) as merges;
  `SuggestSortOrder` matches `PatchOpCreate` titles case-insensitive-substring either-direction.
  `PatchOpSplit|Merge|Move` have NO think-op applier yet - `canvas_patch` (U02) is the applier.

## 5. Think ops: split / cluster / sort / branch (T01-T02, implemented)

All ops local-only (canvas DB only, never issues); never rewrite thought content except
`UpdateThought`. Layout writes via `canvas_layout` only. ID rule: `NewHashID` = 32-bit
random suffix - on PK-conflict insert error, regenerating ONE new ID and retrying (max 3
tries) is REQUIRED in all NEW writers; existing writers document best-effort.

- Split (`split.go`, `splitChildDX=280, splitChildDY=240`): validates ALL parts first (kind
  normalized, `open|active|done` rejected, every title non-empty) BEFORE writing; parent row
  untouched; children inherit board+branch; each child linked parent->child `leads_to`
  (`auto_linked=false, confidence=1.0`); positioned `x=px+(i-(n-1)/2)*280, y=py+240`.
  PARTIAL-FAILURE (no Tx yet): mid-loop failure leaves created children (user-deletable).
  `SuggestSplit` writes NOTHING - returns parts for `SplitThought`; board-mismatch errors.
- Cluster/sort (`cluster.go`, `clusterColumnDX=360, clusterRowDY=220, sortGridDX=280, sortGridDY=220`):
  groups `kind|firstKeyword` (len>=4, lowercase, non-stopword); deterministic on creation
  order, labels DISPLAY-ONLY (never stored). `SuggestClusters` overlays provider labels +
  link-merges (unknown IDs rejected on apply). `SortBoard` grid (`cols=ceil(sqrt(n))`) / flow;
  provider order overlay keeps unmatched thoughts at creation-order end. Layout-only writes.
- Branch (`branch.go`, `mergeCopyDX=40, mergeCopyDY=40`): `CreateBranch` empty parent = root,
  always `draft`. `CompareBranches` read-only, fingerprint `kind+\0+lower(title)+\0+body`
  (layout/file-refs/meta/issues EXCLUDED). `MergeBranch` rationale required, archived guards,
  loser-only copies (NEW id, NO issue linkage, pos+(40,40)), copy->original `relates` edges,
  loser ARCHIVED with rationale (never deleted).
- File-refs (planned auto-linker, T01-followup): every symbol/path in `file_refs_json` MUST
  verify against `<repo>/.fabrik/graph.db` (CompactNode IDs/paths) when project linked;
  hallucinated paths stripped/flagged; overlapping symbols suggest `relates`/`blocks` edges
  with confidence score. Unlinked (virtual) boards skip verification entirely.

## 6. Decision model: Bezos + Google (D01/D02 - PLANNED, no code yet)

NEW package `cli/internal/canvasdecide/` (`classify.go`, `decide.go`). Never in `canvasthink`.
`canvasdecide` MAY read graph.db + memory + issuestore-notes; MUST NOT write issues (only P01
writes issues).

- Classifier (`classify.go`): input decision thought + board file-refs; linked + graph.db
  exists -> deterministic signals (impact depth-3, god-nodes top PageRank, route-map touch,
  migration-file touch); else heuristic (schema/public-API/auth keywords, blast-size estimate).
  Output `reversibility in {type-1, type-2}` + `signals` -> `signals_json` (002) with
  `meta_json.signals` fallback for 001 DBs.
- Trade-off + WB (`decide.go`): `criteria [{key, weight}]`, `options [{branch_id,
  scores{key:1..5}, pros, cons, summary}]`, weighted totals local; Type-1 promote REQUIRES WB
  (`customer_problem, press_release_headline, faq_risks[], reversal_cost`) else P01 refuses.
  70% rule: Type-2 at `info_confidence >= 70` = Fast-Path badge; Type-1 always needs WB.
- Commit (side effects ONLY here + P01): append `issue_notes` on linked issue IF
  `thought.issue_id` set + `mem_save kind=decision`. `selected_branch_id` same-board enforced.

## 7. Promote wizard: Epic -> Features -> Tasks (P01 - PLANNED, no code yet)

NEW package `cli/internal/canvaspromote/` (`promote.go`) + existing
`LinkThoughtIssue(thoughtID, issueID, issueRepo)`. All writes in ONE `sql.Tx`
(`BEGIN IMMEDIATE`, rollback on first error); cross-store (canvas+issues) has no 2PC -
commit order canvas-linkage LAST so issue-side failure leaves canvas clean (re-run safe).

- GUARD: `RequireRepo`/`RequireLinked` first (names project + link-first remedy); refuse Type-1
  without WB block (section 6).
- Order top-down (Epic, Features, Tasks) via issuestore; AT MOST ONE `blocks` edge per new
  issue; cross-links `relates`; NEVER transitive second edge (deadlock f-baf435c0); in-memory
  DAG cycle/redundancy guard before writing `issue_deps`.
- Write-back in place (content kept); already-linked thoughts SKIPPED (idempotent re-run);
  winner -> `promoted`, losers -> `archived` with `disagree_and_commit`.
- `--dry-run` prints exact issue/edge plan; writes nothing. SCOPE (FINAL D-OPEN-3): full Epic -> Features -> Tasks only - NO single-thought create-issue fast path in P01. Single-thought linkage stays manual via `thought link-issue` (already-linked thoughts are SKIPPED on P01 re-run).

## 8. Surfaces

### 8.1 CLI (U01 - PLANNED, `cli/cmd/fabrik/canvas.go` missing)

```
fabrik canvas project create --title T [--repo DIR] | list | get|rename|touch|link|unlink|delete --id ID
fabrik canvas board create --project PID --title T | list --project PID | get|rename|touch|delete --id ID
fabrik canvas thought create --board BID [--branch BR] --kind K --title T [--body B] [--file-refs JSON] [--meta JSON]
            | list --board BID [--branch BR] | get|update|delete --id ID | link-issue --id ID --issue IID --repo R
fabrik canvas edge create --board BID --from F --to T [--kind K] [--auto] [--confidence C]
            | list --board BID [--thought TID] | delete --id ID
fabrik canvas layout set --thought TID --x X --y Y | get --thought TID | list --board BID
fabrik canvas branch create --board BID --name N [--parent P] | list --board BID
            | compare --a A --b B | merge --winner W --loser L --rationale R | status --id ID --status S [--rationale R]
fabrik canvas decide upsert --thought TID [--reversibility R] [--confidence N] --criteria JSON --options JSON
            [--branch B] [--disagree T] [--by U] [--decided-at TS] | get|delete --thought TID
fabrik canvas chat start --board BID --provider P --model M [--scope JSON] | list --board BID
            | send --session SID --message MSG [--apply] | history --session SID | close --session SID
fabrik canvas promote --board BID [--branch BR] [--dry-run]
fabrik canvas models --provider P | fabrik canvas acp-health [--provider P]
fabrik canvas state --board BID | fabrik canvas backup --to FILE | fabrik canvas export --board BID --to FILE
```

JSON contract: `--json` on every command; envelope `{"ok":bool,"data"?:any,"error"?:string}`;
errors carry `fabrik: ...` strings; `--json` errors also use the envelope (exit != 0). Success
`data` = the store struct(s) verbatim (`Project/Board/Thought(+position?)/Edge/Branch/DecisionRecord/
ACPSession/ChatMessage`), lists = `[]` never null. Default project = most-recent `last_opened_at`.
`chat send` prints `{events[], applied[]?, session_id}`; `--apply` runs the 8.2 applier and persists
both messages (user + assistant with `patch_json`); without `--apply` patches stay preview-only.
`promote --dry-run` prints `{plan:{issues[],deps[]}, writes:0}` and writes nothing.

### 8.2 MCP (U02 - PLANNED, `cli/internal/mcpserver/canvas_*.go` missing)

- `canvas_state {board_id}` -> `{project, board, branches[], thoughts[] (+positions joined,
  missing pos = {x:0,y:0,default:true}), edges[], decisions{thought_id:record},
  acp_sessions[] (no message bodies)}` - read-only.
- `canvas_patch {board_id, events[]}` with `events[]: [{op, payload, client_event_id?}]` ->
  validates each (`PatchEvent.Validate` + board membership), ONE Tx, rollback on first error,
  returns `{applied[{index, op, id}], skipped[{index, reason}]}`. `client_event_id` persisted in
  target `meta_json` (or edge `meta` when added) and skipped when seen (idempotent replay).
- `canvas_decide {thought_id, reversibility?, info_confidence?, criteria?, options?,
  selected_branch_id?, disagree_and_commit?, decided_by?, decided_at?}` -> `UpsertDecision` +
  classifier signals when graph available.
- `canvas_promote {board_id, branch_id?, dry_run?}` -> plan or commit (section 7).
- `canvas_chat {action: start|send|cancel|history|close, board_id?, provider?, model?,
  session_id?, message?, apply?, limit?}` -> lifecycle + history; persisted rows written on
  start/send (not on Fake/live-handle alone); `send` applies patches only when `apply=true`.
  Transport: chunked stream of `PatchEvent[]`; Wails uses service events (FINAL D-OPEN-2: service events, no polling).

### 8.3 Wails (U03 - PLANNED, no Canvas code in `gui/` yet)

`gui/service.go` gains `CanvasService` (shared-pool on at startup). Frontend `/canvas` tab.
Route/subroute map (URL -> panel -> service method group -> canvas_state section):

- `/canvas` -> project switcher (`ListProjects`), create/rename/link/unlink/delete;
  virtual badge + link-first CTA when `repo_path` NULL.
- `/canvas/:boardId` -> infinite viewport (thoughts+positions, edges, branch filter); drag
  writes layout only (optimistic, debounced persist -> `SetPosition`).
- `/canvas/:boardId/branches` -> branch list/create, compare diff (`BranchDiff`), merge dialog
  (rationale required), status chips.
- `/canvas/:boardId/decide?thought=TID` -> decision-gate panel (Type badge + signals,
  trade-off editor, WB form required for Type-1, 70% Fast-Path badge, commit).
- `/canvas/:boardId/promote` -> wizard (dry-run preview -> commit -> per-thought issue links).
- `/canvas/:boardId/chat` -> drawer (provider picker + model picker via `ListModels` with
  offline badge from `Health.Fallback`, scope chips, streaming replies, patch preview -> Apply
  via the 8.2 applier).
- `/canvas/acp` (alt: picker inside chat drawer) -> provider health cards (`acp-health` shape).

Push: service emits `canvas-changed {board_id}` after every mutation; viewport re-pulls
`canvas_state`. No direct DB access from the frontend. Offline-list badge whenever
`Health.Fallback=true`.

## 9. Transactions, idempotency, concurrency

- TODAY: one Exec per store call, no explicit Tx. `SplitThought`/`MergeBranch` multi-write loops
  can leave partial children/copies on mid-loop failure (top-level rows only, user-deletable).
- RULE (all NEW writers: P01, `canvas_patch`, decide commit): ONE `sql.Tx` (`BEGIN IMMEDIATE`;
  rollback on first error; re-run safe). CLI/MCP MUST NOT claim atomicity until then.
  Cross-store canvas+issues has no 2PC: commit issues first, canvas linkage LAST.
- Idempotency: `NewHashID` retries create duplicates, never corrupt; on PK-conflict regenerating
  the ID (max 3 tries) is REQUIRED in new writers. `UpsertDecision` idempotent by PK; promote
  re-runs SKIP linked thoughts; `canvas_patch` honors `client_event_id` (skip when seen).
- Concurrency: WAL + `busy_timeout(5000)`; Wails/MCP single shared connection serializes
  writers; adapter mutexes guard session maps; chat order `(created_at, rowid)`;
  `EnableSharedPool` MUST be on before concurrent serving.

## 10. Backup, export, no-sync rule

- NO git sync for `canvas.db`, ever (cross-repo leakage). OLD `canvas.jsonl`-in-export is DEAD.
- Backup = file copy: `fabrik canvas backup --to FILE` (planned U01): WAL checkpoint, copy DB
  file, verify by reopen+`PRAGMA integrity_check`; restore = copy back while no host runs.
  Scheduled backups = user job (Wails settings note).
- Export (FINAL D-OPEN-1 = single JSON): `fabrik canvas export --board BID --to FILE` writes
  the `canvas_state` shape verbatim (section 8.2) for handoff/archival (FINAL D-OPEN-1: single JSON, JSONL-per-table rejected). Import is OUT OF SCOPE (FINAL D-OPEN-4)
  (restore via backup copy). Merge-import stays out of scope. JSONL-per-table
  sync format is explicitly NOT planned.

## 11. Virtual-project guard details (G03, implemented)

`IsVirtual(p)` = `repo_path` NULL or blank. `ValidateRepoPath` = trim -> abs -> must exist ->
must be dir (distinct `fabrik: ...` errors). `LinkRepo`/`UnlinkRepo` re-read and return the
project. `RequireRepo`/`RequireLinked` fail with link-first message naming the project id.
MUST gate: P01 promote, classifier graph grounding, auto-linker, handoff, ANY `graph.db` read.
NEVER gates: projects/boards/thoughts/branches/chat without graph context. Unlinked boards
skip file-ref verification entirely (section 5); chat scope chips may still reference thoughts.

## 12. Issue tree

New Epic + children (PLANNED except noted IMPLEMENTED):

- G01 global DB + projects CRUD (IMPLEMENTED: `db.go projects.go 001_init.sql`,
  `projects_test.go g03_test.go`) - remaining: 002 session/status migration (X01).
- G02 thoughts/layout/edges CRUD (IMPLEMENTED: `thoughts.go layout.go edges.go`, `g02_test.go`)
  - remaining: nodup + endpoint + issue indexes (X01).
- G03 link/unlink + virtual guard (IMPLEMENTED: `LinkRepo/UnlinkRepo/RequireRepo`, `g03_test.go`).
- A01 ACPProvider + Fake (IMPLEMENTED: `provider.go fake.go`) - remaining: `Version`/`Health`.
- A02 OpenCode adapter (IMPLEMENTED: `opencode.go`) - remaining: `Version`/`Health`.
- A03 Cursor adapter (IMPLEMENTED: `cursor.go`) - remaining: `Version`/`Health`.
- T01 split/cluster/sort (IMPLEMENTED: `split.go cluster.go`, `think_test.go`)
  - remaining: auto-linker + ID-retry.
- T02 branch compare/merge (IMPLEMENTED: `branch.go`, `branch_test.go`) - remaining: ID-retry.
- D01 classifier -> NEW `canvasdecide/classify.go` + `signals_json` (X01).
- D02 trade-off + WB + commit -> NEW `canvasdecide/decide.go`.
- P01 promote wizard -> NEW `canvaspromote/promote.go` + Tx rule (section 9).
- U01 CLI (`cli/cmd/fabrik/canvas.go`: 8.1 + backup/export).
- U02 MCP (`canvas_state|patch|decide|promote|chat`, 8.2 + `client_event_id`).
- U03 Wails (`CanvasService` + routes section 8.3).
- X01 `002_hardening.sql`: section 2.2 DDL (`canvas_edges_nodup`, `canvas_edges_endpoints`,
  `canvas_thoughts_issue`, `canvas_branches_status`, `signals_json`, session `status/last_used_at`).
Old C01..C21 stay open, SUPERSEDED - do not build.

## 13. Decisions Log (FINAL 2026-11-19 - all D-OPEN resolved, Recommended defaults adopted)

- D-OPEN-1 RESOLVED (single-JSON canvas_state export): `fabrik canvas export --board BID --to FILE` writes the `canvas_state` shape verbatim (section 8.2). JSONL-per-table REJECTED. See section 10.
- D-OPEN-2 RESOLVED (Wails service events streaming): ACP streaming goes through Wails service events (`canvas-changed {board_id}` + chat patch-event stream via `CanvasService`); polling REJECTED. Transport stays chunked `PatchEvent[]` (section 8.2); Wails subscribes to service events, never polls. See sections 8.2-8.3.
- D-OPEN-3 RESOLVED (full Epic-Features-Tasks only, no fast path): P01 promotes full Epic -> Features -> Tasks only. NO single-thought create-issue fast path inside P01; single-thought linkage stays manual via `thought link-issue`. See section 7.
- D-OPEN-4 RESOLVED (import out of scope): snapshot import/merge is OUT OF SCOPE. Restore via backup copy only (section 10). If users later demand merge-import it becomes a NEW issue, not part of this spec.

---

## Appendix A - gap logs

### Pass 1 (84-line DRAFT -> HARDENED v2, 2026-11-19)

Closed: wrong `cli/internal/acp/*` -> `canvasacp/*`; missing FK actions/indexes/timestamps/ID
prefixes/JSON defaults; DSN pragmas + shared-pool; normalizer rules; ACP fallback/health, two-layer
sessions, Cancel/ctx, PatchEvent.Validate + parser order, per-op consumer contract; think constants +
partial-failure note; `canvasdecide`/`canvaspromote` placement; CLI tree + MCP shapes + six Wails
subroutes; Tx/idempotency/concurrency; no-sync + backup/export; `signals_json` 002 plan; virtual gates.
Parked D-OPEN-1..3.

### Pass 2+3 (v2 -> HARDENED v3, 2026-11-19)

Closed: (1) exact 002 DDL intent (nodup unique + 3 indexes + `signals_json` + session
`status/last_used_at`); (2) CANVAS.md path-correction table (agent/classifier/decision,
canvas_nodes, issues.db tables); (3) `ACPProvider.Version/Health` + discovery/health matrix +
offline badge rule; (4) Wails URL routes `/canvas /canvas/:boardId /branches /decide?thought= /promote
/chat /acp` mapped to panels + service groups + state sections; (5) PatchEvent per-op payload
schemas shared by CLI/MCP/Wails; (6) `--json` envelope + per-command `data` shapes + dry-run shape;
(7) `ListLayout`/`ListEdgesForThought` read paths + `DeleteBranch` SET-NULL semantics;
(8) backup verify (`integrity_check`) + export default + import explicitly out of scope (D-OPEN-4);
(9) ID-retry rule (max 3) for NewHashID collisions; (10) cross-store commit order (issues first,
canvas linkage last); (11) `canvasdecide` read-vs-write boundary (may read graph/memory/notes,
must not write issues); (12) unlinked-board file-ref skip + chat-without-graph never gated.

### Pass 4 (v3 -> HARDENED v3 FINAL, 2026-11-19)

Resolved D-OPEN-1..4 per user answers (all Recommended defaults adopted): (1) export = single-JSON `canvas_state` verbatim, JSONL-per-table rejected (sections 8.1, 10); (2) Wails ACP streaming = service events, polling rejected (sections 8.2, 8.3); (3) P01 = full Epic -> Features -> Tasks only, no single-thought fast path, manual `thought link-issue` kept (section 7); (4) snapshot import/merge = OUT OF SCOPE, restore via backup copy (section 10). Replaced section 13 Open-decisions block with FINAL Decisions Log; status HARDENED v3 FINAL. No code, no issues.
