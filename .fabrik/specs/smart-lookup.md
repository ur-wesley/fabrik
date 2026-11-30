# Spec: Smart LLM Code Graph Lookup (GitNexus + Graphify parity)

Status: PROPOSED (plan agent, no code yet). Target: `cli/internal/graph` + `cli/cmd/fabrik/graph.go` + MCP graph tools.
Constraints (user, binding): NO backward compatibility. Break the old `graph.db` schema freely (bump version, fresh build). Latest modernest deps. NO HTML output ever (no report pages, no graph HTML export). JSON compact for LLMs + human-readable CLI text only.

## 0. Background and goal

### 0.1 Current state (as-built)

- Store: repo-local SQLite `.fabrik/graph.db` (`cli/internal/graph/db.go`, `types.go`).
- Nodes: `file:<path>` + `sym:<path>:<name>` (no signature, no endline, no doc comment).
- Edges: `contains`, `imports`, `calls` (extracted/inferred only, no confidence column, no candidates).
- Extraction (`extract.go`, ~11k): regex/line-scan based, Go + partial others; TS/JS/Python/Rust imports unresolved.
- Resolution (`resolve.go`): naive name matching, no field tracking, no return-type awareness.
- Search (`query.go`, `explore.go`): substring AND over symbol names, full table scan, no FTS, no ranking beyond BFS order.
- Traversal: BFS neighborhood (`query`), shortest path (`path`), 40-line naive snippets (`explore`), degree overview (`overview`), single-symbol context (`context`), depth impact (`impact`), git-diff to symbols (`detect.go`).
- CLI (`cli/cmd/fabrik/graph.go`): build, status, query, path, explain, explore, overview, context, impact, detect-changes. All with `--json`.
- Missing: FTS/BM25, trigram/fuzzy, PageRank/hubs, communities, processes/entry-point flows, inheritance/fields/routes, token-budget trim, cypher/rename/route-map, incremental freshness, FTS repair.

### 0.2 Reference models (parity targets, not ports)

GitNexus pipeline (6 phases, precompute at index time, one-call complete answer, ~17 tools):
1. Structure (files/dirs) 2. Parsing (tree-sitter, per-language) 3. Resolution (field + return-type aware call/import binding) 4. Clustering (communities) 5. Processes (entry-point flows: CLI commands, HTTP routes, event handlers, tests) 6. Hybrid search (BM25 + semantic + RRF).

Graphify pipeline (deterministic, audit-friendly):
detect (.gitignore respect) -> extract (tree-sitter deterministic, edge confidence EXTRACTED / INFERRED / AMBIGUOUS, AMBIGUOUS half-weight) -> resolve -> Leiden/Louvain cluster with split > 25% + cohesion + stable IDs + god-node flagging + GRAPH_REPORT -> query / path / explain with token budgets -> query log -> git-hook incremental.

### 0.3 Goal (one-call complete answer for LLMs)

`fabrik graph smart <question>` (working title; final name in section 4) returns a single compact JSON answer grouped by process/community: matched symbols with signatures + trimmed snippets, their community, the processes they participate in, and follow-up entry points (impact/trace/rename/route-map). No second call needed for the common "where is X, what calls it, what breaks if I change it" loop. Precompute everything expensive at `graph build` time (communities, hubs, processes, FTS index); queries are read-only SQLite selects.

### 0.4 Non-goals

- No vector embeddings, no external embedding service, no network at index or query time. (BM25 + trigram + graph signal only. RRF over those two + PageRank, not over dense vectors.)
- No HTML output, no SVG/retina report, no web viewer (user constraint).
- No Cypher write support; read-only cypher-lite subset only (section 4.8).
- No cross-repo / monorepo-spanning graph (single repo root only).
- No Python dependency for clustering (pure Go).
- No backward compat shims for the old `graph.db` schema (user constraint).

## 1. New schema (v2, breaking)

### 1.1 Versioning and fresh build

- `meta(key, value)`: `schema_version = '3'` (current v1/v2 rows unreadable by design). `Open()` refuses older versions with error `graph schema vX unsupported, run: fabrik graph build --fresh` (exact string, tested).
- `graph build` defaults to incremental (section 5); `graph build --fresh` deletes `graph.db*` and rebuilds from zero. No migration path from old schema: delete + rebuild only.
- `graph status` reports `schema_version`, `files`, `symbols`, `edges`, `fts_ok` (boolean), `stale_files`, `last_build`, `communities`, `processes`.
- WAL mode on (`PRAGMA journal_mode=WAL`), `synchronous=NORMAL`. Fresh build in one transaction per phase with batch inserts (prepared statements, 500-row batches).

### 1.2 Nodes

`nodes(id TEXT PRIMARY KEY, kind TEXT, path TEXT, name TEXT, signature TEXT, lang TEXT, line INT, endline INT, doc TEXT, community INT, pagerank REAL, godnode INT)`

- `id`: stable, content-independent: `file:<relpath>` for files; `sym:<relpath>:<QualifiedName>` for symbols (QualifiedName = `Receiver.Method` for methods, `Class.method`, `mod.func`, else bare name; disambiguate overloads with `:line` suffix only on collision).
- `kind`: `file | func | method | class | struct | enum | interface | trait | type | const | var | field | route | command | test | fixture`.
- `signature`: full declaration line(s) normalized to one line, max 500 chars (e.g. `func (s *Store) Claim(ctx context.Context, id string) (*Issue, error)`). Empty for files.
- `line/endline`: 1-based start/end lines of the declaration (endline = line for one-liners; for files 1/0).
- `doc`: leading doc comment, max 1000 chars, else empty. Used in snippet ranking.
- `community`, `pagerank`, `godnode`: filled by index phase (section 3), NULL/0 until then.
- Indexes: `(path)`, `(name)`, `(kind)`, `(community)`.

New vs old: adds `signature`, `endline`, `doc`, `lang`, `community`, `pagerank`, `godnode`; old `sym:path:name` ids without qualified receiver stay resolvable only via FTS seed, never as canonical ids.

### 1.3 Edges

`edges(src TEXT, dst TEXT, kind TEXT, confidence TEXT, weight REAL, candidates INT, line INT, PRIMARY KEY(src,dst,kind))`

- `kind`: `contains | calls | imports | inherits | implements | member | references`.
  - `contains`: file -> symbol, symbol -> nested symbol (methods into receiver type where known, else file-level).
  - `calls`: caller symbol -> callee symbol.
  - `imports`: file -> file (resolved module path) or file -> external package (dst = `ext:<pkg>`, no node row).
  - `inherits`: class/struct -> parent class (extends, Go embedding, Rust no-inherit unused).
  - `implements`: type -> interface/trait.
  - `member`: class/struct/interface -> field/method symbol.
  - `references`: symbol -> symbol for field reads, type mentions, route-handler binding, test-target guess (weakest structural edge, always INFERRED or AMBIGUOUS).
- `confidence`: `extracted | inferred | ambiguous` (Graphify parity).
  - `extracted`: parser saw the syntactic construct directly (call expression, import statement, class extends, struct field, decorator/attribute route).
  - `inferred`: resolver bound an unresolved name with exactly one candidate in scope (import-aware).
  - `ambiguous`: 2+ candidates; `dst` = best guess (highest score, deterministic tiebreak by id), `candidates` = count, full list in `edge_candidates(src,dst,kind,candidate_id,score)`.
- `weight`: `extracted=1.0, inferred=0.75, ambiguous=0.5` (ambiguous half-weight, Graphify parity). PageRank and community weights multiply by this.
- `line`: call/reference site line in src file (0 for contains/imports).
- Index: `(dst, kind)`, `(src, kind)`.

### 1.4 Auxiliary tables (all new)

- `files(path PRIMARY KEY, lang TEXT, mtime INT, size INT, hash TEXT, dirty INT)` — incremental bookkeeping (section 5).
- `fts_symbols(name, signature, doc, path)` — FTS5 table (`tokenize="porter unicode61"`) shadowing symbol nodes for BM25. Rebuilt by trigger on demand or `repair-fts`, never hand-edited.
- `trigrams(symbol_id, trigram)` — char-3-gram index over lowercased symbol names for fuzzy fallback (edit-distance-1/2 tolerant match when FTS returns < 3 rows).
- `communities(id INTEGER PRIMARY KEY, label TEXT, size INT, cohesion REAL, godnode_id TEXT)` — Leiden/Louvain result (section 3.4). `label` = top-PageRank member name.
- `processes(id TEXT PRIMARY KEY, kind TEXT, entry TEXT, label TEXT, steps TEXT)` — `kind`: `cli-command | http-route | handler | test | job`. `entry`: node id. `steps`: JSON array of node ids in flow order (max 64, section 3.5).
- `process_members(process_id, node_id, ord INT)` — join for one-select process expansion.
- `routes(path_pattern TEXT, method TEXT, handler_id TEXT, framework TEXT)` — route table feeding `route_map` (section 4.7). Frameworks: net/http ServeMux patterns, chi, gin, echo, cobra command tree, solidjs/vite file routes where cheap (static string literals only).
- `query_log(ts INT, query TEXT, tool TEXT, ms INT, hits INT)` — append-only, capped at 1000 rows (delete oldest). Powers status diagnostics, never blocks queries on write failure.

## 2. Parsers (tree-sitter, latest gotreesitter grammars)

### 2.1 Stack (binding user constraint: latest modernest deps)

- `github.com/smacker/go-tree-sitter` runtime is OUT (archived). Use `github.com/tree-sitter/go-tree-sitter` (v0.24+ cgo bindings) + grammar modules `github.com/tree-sitter/tree-sitter-go`, `tree-sitter-javascript`, `tree-sitter-typescript`, `tree-sitter-python`, `tree-sitter-rust` at latest tagged versions in `cli/go.mod` at implementation time. Pin exact versions in go.mod; Dependabot-style bump is out of scope.
- If a grammar module is missing/broken at build time, that language falls back to the current line-scan extractor and logs `warn grammar-missing <lang>` in build JSON (never fails the build).
- Language set (v1 of this spec): Go, TypeScript, TSX, JavaScript, JSX, Python, Rust. New: previously Go-only serious coverage; now all seven get symbol + import + call extraction.
- File detection: extension map + `.gitignore` respect + `node_modules/|dist/|target/|__pycache__|/.git/` prune (Graphify detect parity). Symlinks not followed.

### 2.2 Per-language extraction (deterministic queries, no heuristics in parser)

- Go: package, func/method (receiver captured), struct/interface with fields, const/var, calls via selector + bare, imports with alias/dot/blank, struct embedding (-> inherits edge), interface satisfaction computed in resolve phase (-> implements, inferred).
- TS/JS/TSX/JSX (new resolver, section 2.3): func/class/interface/enum/const-arrow, methods, fields (class properties), JSX component usage -> calls edge (extracted, component name must be Capitalized), `export ... from`, `import ... from` with named/default/namespace, path-alias via `tsconfig.json` `paths` (baseUrl + paths, first match wins, logged), barrel re-export chains followed one hop.
- Python: module funcs/classes, methods (self-receiver -> member), fields (assignments to `self.x` in any method -> field node + member edge), decorators: `@app.route|@router.get|...` -> route node + references edge to handler; calls by attribute + bare name; imports incl. relative (`from . import x`, `from .mod import y` resolved against package dir).
- Rust: fn (free + impl methods with receiver), struct/enum/trait/impl blocks (-> implements for trait impls, member for inherent methods), `mod` tree, `use` paths incl. `crate::`/`super::`/`self::`, macro invocation sites recorded as references (never calls).

### 2.3 Resolvers (import-aware, field + return-type aware where cheap)

- Import resolution order per file: (1) exact qualified (`pkg.Sym`), (2) aliased import, (3) same package/module, (4) barrel re-export (TS one hop), (5) qualified-name fallback across repo. First stage with exactly-1 candidate wins as inferred; 0 candidates -> external (`ext:<pkg>`) or dropped call (logged in build stats `unresolved_calls`); 2+ -> ambiguous edge + candidates rows.
- Field tracking (cheap subset, GitNexus parity where cheap): `self.x` / `this.x` field writes create field nodes; call sites on `<recv>.<method>` where receiver type is known from constructor return type (`return Foo{}` / `return new Foo()` / `Foo()` factory single-return) bind to the method; else ambiguous across same-named methods.
- Return-type tracking (cheap subset): Go single custom-type returns and TS `: Foo` annotations + Python `-> Foo` annotations only. No dataflow, no generics solving. Anything fancier is a dropped candidate (counts as unresolved, not a wrong edge).
- Route extraction feeds `routes` table (static literals only; parameterized patterns kept verbatim, e.g. `/users/:id`).

### 2.4 Determinism rules

- Same repo state -> byte-identical `nodes`/`edges` (sort inputs by path; tiebreak candidates by node id; no map iteration in output order; no timestamps in graph rows).
- Build JSON reports per-language `files/symbols/edges/unresolved_calls/ambiguous_edges` + `warn` list (grammar-missing, tsconfig-unreadable, parse-failures capped at 50 paths).

## 3. Index (precompute at build time)

### 3.1 SQLite + FTS5 BM25 (replaces substring full-scan)

- `fts_symbols` FTS5 with `porter` stemming; query path: tokenize input, `MATCH '{colname query}'` with column weights (name x3, signature x2, doc x1 — FTS5 `bm25()` with weights), top 40 seeds. Multi-term = implicit AND first, fall back to OR when AND yields 0.
- Query log row per smart/context/cypher call.

### 3.2 Trigram / fuzzy fallback

- `trigrams` table over lowercased symbol short names. When FTS seeds < 3, generate query trigrams, count overlap, keep overlap/len >= 0.4, top 10 as additional seeds marked `fuzzy:1` in output. Exact-match short-circuit: if any symbol short name equals a query token (case-insensitive), it seeds first regardless of BM25.

### 3.3 Degree + PageRank-style hubs

- Weighted PageRank over `calls|imports|references|member` edges (weight = edge.weight; contains/inherits/implements excluded from rank flow, kept for traversal). 20 iterations, damping 0.85, in-memory adjacency (no recursive SQL), persisted to `nodes.pagerank`. Hubs = top PageRank; `godnode=1` flag when out-degree > p99 AND in-degree > p99 (both) — surfaced by `god-nodes`, excluded from default smart grouping unless directly matched (section 4.9).

### 3.4 Communities (pure-Go Leiden/Louvain, no python dep)

- Algorithm: Louvain (modularity, weighted) in pure Go inside `cli/internal/graph/community.go` (new file, no external dep — user constraint: stdlib-first, no python). Leiden refinement pass only if it fits in ~200 lines, else Louvain + documented follow-up issue. Deterministic node order, max 50 passes.
- Post-pass: split any community with `size > 25% of all symbols` by re-running Louvain on its induced subgraph (Graphify split rule); record `cohesion` = internal/(internal+external) edge weight; `label` = top-PageRank member short name; stable integer ids (reassign by sorted label so ids survive rebuilds when membership is similar — best effort, documented as unstable-on-big-refactor).
- Persist: `nodes.community`, `communities` rows. Exposed via smart grouping + `context360.community`.

### 3.5 Processes (entry-point flows, GitNexus phase-5 parity)

- Entry discovery (static, no execution): CLI commands (cobra `Use:` literals + `main.main` fan-out), HTTP routes (`routes` table + `http.HandleFunc` literals), exported handlers (`Handle*`/`On*` symbols with call fan-out), tests (`Test*`/`*_test` + pytest `test_*`). Each entry with >= 2 reachable call steps becomes a `processes` row; steps = BFS call order capped at 64 nodes, cycles cut with visited set, depth-first emission order.
- `detect_changes` maps touched symbols -> containing processes (section 4.5) so "what flows did my diff touch" is one select.

### 3.6 Token-budget trim (all read tools)

- Every read tool takes `--budget` (tokens, default 4000, max 16000) + `--nodes` (max node rows, default 40, max 200). Snippet selection: signature (always) + first N lines of body trimmed to fit, doc comment one line, callees collapsed to `+k more`. Accounting: estimate `tokens = bytes/4` (documented heuristic, no tokenizer dep). Trim order: drop fuzzy seeds first, then lowest (BM25 rank + pagerank) blended score, then farthest BFS depth. Output JSON carries `budget:{asked,used_est,trimmed:bool}` so LLMs know when to narrow.

## 4. Tools (single smart query + companions; MCP + CLI parity; compact JSON)

Naming: new tools live under `graph smart|context360|impact|trace|detect-changes|rename|route-map|cypher|god-nodes`. Old commands (`query|path|explain|explore|overview|context`) are REMOVED (no compat shims — user constraint). `build|status` stay. Migration table old->new goes in section 6.3.

Output rules (all): `--json` default compact shape `{nodes:[{id,kind,path,line,sig}],edges:[[s,d,k]],extra:{...},budget:{...}}`; snippets only with `--snip`. Human text = one line per node/edge, no tables wider than 100 cols, no HTML ever.

### 4.1 `graph smart <question>` (THE one-call answer; replaces query/explore/overview)

- Pipeline: tokenize -> FTS BM25 seeds (40) + trigram fuzzy (10) + exact-name boost -> 1-hop call/reference expansion (weight >= 0.5 only) -> group by process then community -> rank groups by (seed count, max pagerank) -> trim to budget.
- Output groups: `[{process?,community:{id,label},nodes:[...],why:[seed|called-by-seed|...]}]`. Each node: id, sig (truncated 200ch), path:line, community label, process membership (ids), pagerank rounded 3dp. Snippets only with `--snip`.
- Acceptance demo: "where is issue claim implemented" returns `Claim` symbol + its community + `issue-claim` process in one call.

### 4.2 `graph context360 <symbol>` (replaces context/explain; the file the symbol lives in, structurally)

- Returns: symbol row (full sig, doc, lines), file siblings (all symbols in file with sigs), callers (top 10 by pagerank), callees (top 10), imports of file, community (id/label/size/top-5 members), processes containing it, routes bound to it. Depth-1 only; deeper = use trace/impact. Budget-trimmed with `trimmed` flag.

### 4.3 `graph impact <symbol> [--depth 3]` (depth-grouped blast radius)

- Reverse-call BFS grouped by depth `[{depth,nodes}]`, ambiguous edges flagged `amb:1` and excluded from depth-1 count but listed; god-nodes listed separately (`via_hub` note) so giant fan-outs do not drown the answer; total + per-depth counts; budget trim drops deepest first.

### 4.4 `graph trace <from> <to>` (directed path; replaces path)

- Shortest directed path over calls/references/member (undirected `contains` only when both endpoints in same file — else misleading). Returns node chain + edge kinds + confidence per hop; `--via` repeats excluding first path (k=2). No path -> `{found:false, nearest:{...}}` with nearest reachable + its distance, never an error.

### 4.5 `graph detect-changes [--ref HEAD]` (diff -> symbols -> processes)

- `git diff --name-only` + hunk line ranges -> touched symbols (line overlap) -> containing processes + communities. Output: `files/symbols/processes` triple; CI mode `--json` stable-sorted. Unindexed repo -> error naming `graph build` (not silent empty).

### 4.6 `graph rename <symbol> --dry-run` (blast-radius preview for renames)

- Default IS dry-run (no `--apply` in v1; actual rewrite is a follow-up issue). Lists every reference/call/route/doc occurrence with file:line + confidence; ambiguous candidates marked; count of files touched; refuses god-node renames with `refused:godnode` + top-5 caller sample (force flag `--force-god` only lists, still no apply).

### 4.7 `graph route-map` (routes -> handlers)

- Dumps `routes` table joined to handler symbols + their processes: `{method,pattern,handler,process}` rows sorted by pattern; `--framework x` filter. Empty table -> `{routes:[],hint:"no static routes found"}`.

### 4.8 `graph cypher <query>` (cypher-lite, read-only)

- Subset grammar (documented in `--help` + spec appendix): `MATCH (a:Kind {name:"x"})-[e:calls|references]->(b) [WHERE ...] RETURN a,b LIMIT n`. Parser hand-written (~150 lines, no dep). Anything else -> `error: unsupported cypher subset` naming the offending clause. Read-only by construction (no CREATE/SET/DELETE/MERGE keywords in grammar; semicolons rejected). LIMIT mandatory (default 50, max 200).

### 4.9 `graph god-nodes [--top 20]`

- Lists flagged hubs with in/out degree, pagerank, community, reason (`in+out>p99`); smart/context exclude god-nodes from grouping by default (`--include-gods` opts back in). Used for architecture review + rename refusal data.

### 4.10 MCP + CLI parity

- MCP server exposes the same 9 tools (`graph_smart`, `graph_context360`, `graph_impact`, `graph_trace`, `graph_detect_changes`, `graph_rename`, `graph_route_map`, `graph_cypher`, `graph_god_nodes`) plus `graph_build`, `graph_status` (11 total). Same params (snake_case), same JSON shapes as CLI `--json` (one shared `EncodeJSON` path, tested by golden parity test CLI-vs-MCP).
- Removal: old MCP tools for query/explore/overview/context/path/explain deleted, no aliases.

## 5. Freshness and performance

- Incremental: `graph build` compares `files.mtime+size` (+ hash on size change only) against working tree; re-parse changed files, delete removed, re-resolve only affected files + their importers (reverse-import closure, capped: if > 30% files dirty, full rebuild + `full:true` in output). FTS/trigrams/pagerank/communities/processes recomputed fully after any incremental parse (documented: global scores are cheap relative to parsing; measured in perf test).
- SQLite: WAL + NORMAL + `cache_size=-64000` + batched writes; readers never block on queries (busy_timeout 5s).
- Workers: parse phase uses worker pool (`runtime.NumCPU`, min 4 max 16) over files; resolve + index single-threaded (deterministic). `--jobs n` override, 0 = auto.
- Freshness UX: `graph status` shows `stale_files` + `stale:true|false`; read tools add `stale_warn:true` (JSON extra) when dirty > 0 instead of failing; `graph build --check` exits 2 when stale (CI hook).
- Repair: `graph repair-fts` (rebuild fts/trigrams only); `graph build --fresh` full; `watch` is OPTIONAL follow-up (poll mtime, no fsnotify dep in v1 — explicit non-goal for this spec, file a separate issue if wanted).

## 6. Compat break, build order, risks

### 6.1 No compat, no HTML (binding)

- Old `graph.db` unreadable: version gate (section 1.1). No `graph export-html`, no HTML snippet rendering, no GRAPH_REPORT.html. Human-readable CLI text + compact JSON only.
- Deps: latest `go-tree-sitter` + grammar modules + FTS5 (SQLite compiled in via `modernc.org/sqlite` pure-Go if current cgo driver lacks FTS5 — implementation issue decides, constraint: no CGo regression for existing Windows builders; prefer pure-Go if benchmarks allow).

### 6.2 File layout (new/changed, all under `cli/`)

- `internal/graph/schema.sql` (v3 DDL, single source of truth), `db.go` (open/version gate/WAL), `parse_<lang>.go` x7 (tree-sitter queries), `resolve.go` (rewrite: import/field/return-type), `community.go` (new Louvain), `processes.go` (new), `rank.go` (new PageRank), `fts.go` (new BM25+trigram), `trim.go` (new token budget), `smart.go/context360.go/trace.go/rename.go/routes.go/cypher.go/gods.go` (new tools), `query.go/explore.go/overview.go/context.go/explain.go/path.go` DELETED, `build.go/scan.go/status.go/detect.go/impact.go` rewritten, `*_test.go` fixtures under `testdata/<lang>/` + `testdata/polyglot/`.
- `cmd/fabrik/graph.go`: command table rewritten to section-4 set; `internal/mcp/` tool registrations mirrored.

### 6.3 Old -> new command map (for release notes; no aliases shipped)

build->build, status->status(+stale), query/explore/overview->smart, context/explain->context360, impact->impact(depth-grouped), path->trace, detect-changes->detect-changes(+processes), NEW: rename(route dry-run), route-map, cypher, god-nodes.

### 6.4 Test plan (per issue, gates before close)

- Golden polyglot fixture repo (`testdata/polyglot/`: Go + TS path-alias + Python fields/routes + Rust traits) with expected node/edge counts, confidence mix (assert ambiguous half-weight rows exist), FTS ranking (seed order), community split (>25% rule forced by fixture shape), process extraction (>= 2 processes), token trim (`budget.trimmed=true` at tiny budget), cypher subset accept/reject table, rename dry-run counts, detect-changes on synthetic diff.
- Perf: build p95 on fabrik repo itself < 60s cold / < 5s no-op incremental (CI assert, Windows runner); query p95 < 200ms on warmed cache.
- Quality gates per repo AGENTS.md: `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`. Fix before close.

### 6.5 Risks

- go-tree-sitter API churn across 5 grammar modules (mitigate: thin `parser.go` iface, per-lang file, grammar-missing fallback).
- Louvain quality without Leiden (mitigate: cohesion metric + split rule make mediocrity visible; document follow-up).
- FTS5 availability on Windows builds (mitigate: pure-Go sqlite fallback decision in schema issue).
- No embeddings means semantic recall gap vs GitNexus (accepted: BM25+trigram+graph signal; document as known gap, no scope creep).

## Appendix A. Compact JSON shapes (normative field names)

smart: `{q, groups:[{process, community:{id,label}, nodes:[{id,kind,path,line,sig,why,pr}], }], budget:{asked,used_est,trimmed}, stale_warn}`
context360: `{symbol:{...full}, file:[...sibs], callers:[], callees:[], community:{...}, processes:[], routes:[], budget}`
impact: `{symbol, total, depths:[{depth, nodes:[]}], via_hub:[], budget}`
trace: `{found, chain:[{node, via:{kind,conf}}], alt?}`
detect-changes: `{ref, files:[], symbols:[], processes:[], communities:[]}`
rename: `{symbol, files_touched, occurrences:[{path,line,conf}], refused?}`
route-map: `{routes:[{method,pattern,handler,framework,process}]}`.
cypher: `{rows:[...], limit, rejected?}`
god-nodes: `{gods:[{id,pr,in,out,community,reason}]}`

## Appendix B. References

GitNexus 6-phase + 17-tool model and Graphify detect/extract/resolve/cluster/query/log/hook model as described in plan discussion (no external links; behavior summarized in sections 1-5). Current as-built file list: `cli/internal/graph/*.go`, `cli/cmd/fabrik/graph.go`.
