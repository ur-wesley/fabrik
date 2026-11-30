# GUI smart graph v3 — gui code-graph lookup on the v3 smart backend

Status: spec (no code). Parent: f-fd64bc6f (Wails3 GUI egui parity).
Scope: gui only (service.go + frontend + service_test.go). No CLI changes.

## 1. Context (verified from disk 2026-10-31)

Backend CLI is v3-only (`cli/cmd/fabrik/graph.go`):
commands = build | repair-fts | status + smart | context360 | impact | trace |
detect-changes | rename | route-map | cypher | god-nodes.
Old commands query | path | explain | explore | overview | context are REMOVED
with no compat shims (see graph.go footer comment).

Compact JSON shapes (`cli/internal/graph/types.go`, `trim.go`, `fresh.go`):
- CompactNode {id,kind,path,line,sig} (sig truncated to 200ch)
- EdgeTuple [src,dst,kind]
- TrimBudget {asked,used_est,trimmed}; defaults --budget 4000 (max 16000),
  --nodes 40 (max 200); --snip gates snippets
- SmartResult {q,nodes,edges,extra{groups[{process,community,nodes[{id,kind,path,line,sig,why,pr,community}]}],snippets,stale_warn},budget}
- C360Result {symbol:Node,extra{file,callers,callees,imports,community{id,label,size,members},processes,routes,snippets}}
- ImpactResult depth-grouped: extra{depths[{depth,count,nodes[{amb,pr}]}],via_hub}
- TraceResult extra{found,chain[{node,via{kind,conf}}],alt,nearest{node,distance}}
- DetectChangesResult extra{files,symbols,processes[{id,kind,label}],communities[{id,label}]}
- RenameResult extra{symbol,files_touched,occurrences[{path,line,conf,amb}],refused,callers}
- RouteMapResult extra{routes[{method,pattern,handler,framework,process}],hint}
- CypherResult extra{query,rows,limit}
- GodsResult extra{gods[{id,pr,in,out,community,reason}]}
- StatusResult {indexed,schema_version,files,symbols,edges,fts_ok,stale_files(int),stale,last_build,communities,processes}
- BuildResult {files,parsed,skipped,nodes,edges,unresolved_calls,ambiguous_edges,langs,warns,fresh,full,jobs}
- RepairResult {symbols,fts_rows,trigram_rows,repaired} (`graph repair-fts`)
- build --check prints the stale file list and exits 2 when stale (CI hook, no writes)
- cypher-lite is read-only with mandatory LIMIT (default 50, max 200); write
  clauses (CREATE/SET/DELETE/MERGE/semicolons) error naming the offending clause

GUI is broken today:
- service.go still calls removed commands: overview, explore, explain, path,
  query, context (all fail against the v3 CLI).
- GraphStatus/GraphNode/GraphEdge are v1 shapes (stale_files array, no
  signature/community/pagerank/godnode, no weight/candidates) plus alias
  UnmarshalJSON shims for shapes the CLI no longer emits.
- frontend lookup-view.tsx + lookup-panels.tsx + lookup-columns.tsx +
  lookup-status.tsx + lib/api.ts + types/graph.ts + bindings
  (models.ts, fabrikservice.ts) reference old shapes.
- No canvas, only node lists.
- service_test.go parity tests reference old commands
  (TestParityGraphOverviewParsesRealRepo, TestParityGraphLookupsParseRealRepo)
  and fail against the new CLI.

## 2. Non-goals / hard constraints

- NO backward compat with old CLI output. Delete old methods, types, shims —
  no aliases, fallbacks, or accept-both-shapes UnmarshalJSON.
- No HTML export of graph data.
- No canvas library addition. Rendering = grouped lists + edge lists
  (stdlib SolidJS; inline SVG only if trivially needed — prefer none).
  Keep simple, fast.
- No CLI changes. No mock-data changes except updating mocks to v3 shapes
  where typecheck demands it.

## 3. Backend: service.go rewrite

### 3.1 Delete
- Methods: GetGraphOverview, GraphExplore, GraphInspect, GraphPath, GraphQuery,
  GraphContext (old shape), old GraphImpact / GraphDetect.
- Types: GraphOverview, GraphExploreFile(s), GraphExploreResult, GraphBlastRadius,
  GraphPathLink, GraphInspectResult, GraphContextResult, GraphTestRef,
  old GraphImpactResult/GraphDetectResult, v1 GraphStatus/GraphNode/GraphEdge
  + all alias UnmarshalJSON shims.

### 3.2 Add Go result structs mirroring types.go compact shapes exactly
(field names + json tags 1:1 with the CLI; EdgeTuple as [3]string):
CompactNode, EdgeTuple, TrimBudget, SmartResult (+SmartGroup/SmartProcess/
SmartCommunity/SmartNode), C360Result (+C360Community/C360Process/C360Route),
ImpactResult (+ImpactDepth/ImpactNode), TraceResult (+TraceStep/TraceHop/
TraceNearest), DetectChangesResult (+DetectProcess/DetectCommunity),
RenameResult (+RenameOccurrence), RouteMapResult (+RouteRow), CypherResult,
GodsResult (+GodEntry), StatusResult v3, BuildResult, RepairResult.

### 3.3 Add methods (shell out to `fabrik graph ... --json`, parse, normalise nil slices to [])
- GraphSmart(repo, question string, budget, nodes int, snip bool) — `graph smart <q>`
- GraphContext360(repo, symbol string, budget, nodes int, snip bool) — `graph context360 <sym>`
- GraphImpact(repo, symbol string, depth, budget, nodes int) — `graph impact <sym> --depth d` (clamp 1..10)
- GraphTrace(repo, from, to, via string, budget, nodes int) — `graph trace <a> <b> [--via s]`
- GraphDetectChanges(repo, ref string, budget, nodes int) — `graph detect-changes [--ref]` (default HEAD)
- GraphGodNodes(repo string, top, budget, nodes int) — `graph god-nodes --top n`
- GraphRouteMap(repo, framework string, budget, nodes int) — `graph route-map [--framework]`
- GraphRename(repo, symbol string, includeGods bool, budget, nodes int) — `graph rename <sym> [--include-gods]` (dry-run only)
- GraphCypher(repo, query string, limit, budget, nodes int) — `graph cypher <q> --limit n`; surface CLI write-clause errors verbatim via ServiceError
- GetGraphStatus v3 — same name, new shape (schema_version/fts_ok/stale int+bool/communities/processes)
- BuildGraph(repo string, fresh bool, jobs int) (*BuildResult, error) — `graph build [--fresh] [--jobs n]`
- GraphBuildCheck(repo string) ([]string, error) — `graph build --check --json`; the stale list is returned and exit-2 maps to (list, nil) with a caller-visible stale flag, NOT a ServiceError
- RepairFTS(repo string) (*RepairResult, error) — `graph repair-fts`
- Regenerate Wails bindings after the rewrite (bindings/models.ts, bindings/fabrikservice.ts).

## 4. Frontend types: graph.ts v3

Replace types/graph.ts with 1:1 TS mirrors of section 3.2 (readonly interfaces):
CompactNode, EdgeTuple = [string,string,string], TrimBudget, SmartGroup…,
C360…, Impact…, Trace…, Detect…, Rename…, Routes…, Cypher…, Gods…,
Status v3, Budget envelope {asked,used_est,trimmed}. Delete all v1 interfaces.
Update lib/api.ts to the section 3.3 method set with (budget,nodes,snip) params
(defaults budget=4000, nodes=40).

## 5. LookupView rework

- Search box (debounced ~300ms) fires GraphSmart; empty query clears
  (no instant overview — v3 has no overview command).
- Results render grouped by process then community: group headers show
  process label/kind + community label/size; node cards show sig (truncated
  200ch), path:line, kind badge, community badge, PR score, why badge
  (seed/called-by-seed/calls-seed/ref); god-node badge; god-nodes excluded by
  default (backend default — surface as a gods-excluded hint chip).
- Node select fires GraphContext360 → symbol bundle panel (file, callers,
  callees, imports, community + top members, processes, routes, snippets).
- Impact button: depth control (1..10) → depth-grouped panel with amb badges
  and via_hub section.
- Trace panel: from (=anchor) + to + optional via inputs; per-hop kind+confidence
  chain, alt chain, nearest fallback when found=false.
- Detect panel: ref input (default HEAD) → files + symbols + processes +
  communities sections.
- God-nodes strip: top-N control → id/pr/in/out/community/reason chips; click
  selects node.
- Route-map tab: framework filter → method/pattern/handler/process rows.
- Rename dry-run dialog: symbol + include-gods toggle → occurrences table
  (path:line/conf/amb) + files_touched count + refused warning display.
- Cypher-lite input: query box + limit (default 50, max 200) → rows table;
  write-clause errors render as an error card naming the clause (from ServiceError).
- Status bar shows schema_version / fts_ok / stale (+count) / communities /
  processes + Build / Rebuild(fresh) / Repair-FTS / Check buttons with toasts.
- Controls: budget (default 4000) + nodes (default 40) + snip toggle, clamped
  to CLI maxima; trimmed flag shown when budget.trimmed is true.

## 6. Graph rendering

Group rendering by process then community (headers with labels + cohesion/size
per section 5). Node cards per section 5. Edges list shows kind + confidence;
pagerank-ordered node ordering. No HTML export, no canvas lib — grouped lists +
edge lists only.

## 7. Tests

- service_test.go parity rewrite: delete TestParityGraphOverviewParsesRealRepo
  and TestParityGraphLookupsParseRealRepo; add parity tests for all 9 tools
  (smart, context360, impact, trace, detect-changes, rename, route-map, cypher,
  god-nodes) + status v3 + build against the real repo; assert compact shapes
  parse (nodes/edges/extra/budget present) and key fields (groups, depths,
  found/chain, refused-or-occurrences, rows, gods, schema_version).
- Frontend: typecheck clean (`bun run check` or `tsc --noEmit`) + oxlint clean.
- Go: `go build ./...` + `go vet ./...` in gui before close.

## 8. Work split (landed as Fabrik issues under f-fd64bc6f)

(a) service.go + bindings v3 (section 3). (b) frontend types+api + LookupView /
panels rendering (sections 4–6). (c) status/build/repair-fts/check + tests
(section 7 + status-bar controls). (b),(c) blocked by (a).
