// Graph v3 compact mirrors — 1:1 with cli/internal/graph + service.go.
// Field names + json keys match the CLI exactly (snake_case preserved).
// Arrays are normalised non-null (service normalises nil slices to []).

export type EdgeTuple = readonly [string, string, string];

export interface CompactNode {
  readonly id: string;
  readonly kind: string;
  readonly path: string;
  readonly line: number;
  readonly sig?: string;
}

export interface TrimBudget {
  readonly asked: number;
  readonly used_est: number;
  readonly trimmed: boolean;
}

export interface BudgetEnvelope {
  readonly asked: number;
  readonly used_est: number;
  readonly trimmed: boolean;
}

export interface GraphFullNode {
  readonly id: string;
  readonly kind: string;
  readonly name: string;
  readonly path: string;
  readonly signature?: string;
  readonly lang: string;
  readonly line: number;
  readonly endline?: number;
  readonly doc?: string;
  readonly community?: number;
  readonly pagerank?: number;
  readonly godnode?: number;
}

export interface SmartProcess {
  readonly id: string;
  readonly kind: string;
  readonly label: string;
}

export interface SmartCommunity {
  readonly id: number;
  readonly label: string;
}

export interface SmartNode {
  readonly id: string;
  readonly kind: string;
  readonly path: string;
  readonly line: number;
  readonly sig?: string;
  readonly why: string;
  readonly pr: number;
  readonly community?: number;
}

export interface SmartGroup {
  readonly process: SmartProcess | null;
  readonly community: SmartCommunity;
  readonly nodes: readonly SmartNode[];
}

export interface SmartExtra {
  readonly groups: readonly SmartGroup[];
  readonly snippets?: Readonly<Record<string, string>>;
  readonly stale_warn?: boolean;
}

export interface SmartResult {
  readonly q: string;
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: SmartExtra;
  readonly budget: TrimBudget;
}

export interface C360Community {
  readonly id: number;
  readonly label: string;
  readonly size: number;
  readonly members: readonly CompactNode[];
}

export interface C360Process {
  readonly id: string;
  readonly kind: string;
  readonly label: string;
}

export interface C360Route {
  readonly method: string;
  readonly pattern: string;
  readonly framework: string;
}

export interface C360Extra {
  readonly file: readonly CompactNode[];
  readonly callers: readonly CompactNode[];
  readonly callees: readonly CompactNode[];
  readonly imports: readonly string[];
  readonly community?: C360Community | null;
  readonly processes: readonly C360Process[];
  readonly routes: readonly C360Route[];
  readonly snippets?: Readonly<Record<string, string>>;
  readonly stale_warn?: boolean;
}

export interface C360Result {
  readonly symbol: GraphFullNode;
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: C360Extra;
  readonly budget: TrimBudget;
}

export interface ImpactNode {
  readonly id: string;
  readonly kind: string;
  readonly path: string;
  readonly line: number;
  readonly sig?: string;
  readonly amb?: number;
  readonly pr?: number;
}

export interface ImpactDepth {
  readonly depth: number;
  readonly count: number;
  readonly nodes: readonly ImpactNode[];
}

export interface ImpactExtra {
  readonly depths: readonly ImpactDepth[];
  readonly via_hub: readonly ImpactNode[];
  readonly stale_warn?: boolean;
}

export interface ImpactResult {
  readonly symbol: string;
  readonly total: number;
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: ImpactExtra;
  readonly budget: TrimBudget;
}

export interface TraceHop {
  readonly kind: string;
  readonly conf: string;
}

export interface TraceStep {
  readonly node: CompactNode;
  readonly via?: TraceHop | null;
}

export interface TraceNearest {
  readonly node: CompactNode;
  readonly distance: number;
}

export interface TraceExtra {
  readonly found: boolean;
  readonly chain?: readonly TraceStep[];
  readonly alt?: readonly TraceStep[];
  readonly nearest?: TraceNearest | null;
  readonly stale_warn?: boolean;
}

export interface TraceResult {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: TraceExtra;
  readonly budget: TrimBudget;
}

export interface DetectProcess {
  readonly id: string;
  readonly kind: string;
  readonly label: string;
}

export interface DetectCommunity {
  readonly id: number;
  readonly label: string;
}

export interface DetectExtra {
  readonly files: readonly string[];
  readonly symbols: readonly CompactNode[];
  readonly processes: readonly DetectProcess[];
  readonly communities: readonly DetectCommunity[];
  readonly stale_warn?: boolean;
}

export interface DetectChangesResult {
  readonly ref: string;
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: DetectExtra;
  readonly budget: TrimBudget;
}

export interface RenameOccurrence {
  readonly path: string;
  readonly line: number;
  readonly conf: string;
  readonly amb?: number;
}

export interface RenameExtra {
  readonly symbol: string;
  readonly files_touched: number;
  readonly occurrences: readonly RenameOccurrence[];
  readonly refused?: string;
  readonly callers?: readonly CompactNode[];
  readonly stale_warn?: boolean;
}

export interface RenameResult {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: RenameExtra;
  readonly budget: TrimBudget;
}

export interface RouteRow {
  readonly method: string;
  readonly pattern: string;
  readonly handler: string;
  readonly framework: string;
  readonly process?: string;
}

export interface RouteExtra {
  readonly routes: readonly RouteRow[];
  readonly hint?: string;
  readonly stale_warn?: boolean;
}

export interface RouteMapResult {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: RouteExtra;
  readonly budget: TrimBudget;
}

export interface CypherExtra {
  readonly query: string;
  readonly rows: readonly Readonly<Record<string, unknown>>[];
  readonly limit: number;
  readonly stale_warn?: boolean;
}

export interface CypherResult {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: CypherExtra;
  readonly budget: TrimBudget;
}

export interface GodEntry {
  readonly id: string;
  readonly pr: number;
  readonly in: number;
  readonly out: number;
  readonly community?: number;
  readonly reason: string;
}

export interface GodsExtra {
  readonly gods: readonly GodEntry[];
  readonly stale_warn?: boolean;
}

export interface GodsResult {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly extra: GodsExtra;
  readonly budget: TrimBudget;
}

export interface GraphStatus {
  readonly indexed: boolean;
  readonly schema_version?: number;
  readonly needs_fresh?: boolean;
  readonly files?: number;
  readonly symbols?: number;
  readonly edges?: number;
  readonly fts_ok?: boolean;
  readonly stale_files?: number;
  readonly stale?: boolean;
  readonly last_build?: string;
  readonly communities?: number;
  readonly processes?: number;
}

export interface LangStats {
  readonly files: number;
  readonly symbols: number;
  readonly edges: number;
  readonly unresolved_calls: number;
  readonly ambiguous_edges: number;
}

export interface BuildResult {
  readonly files: number;
  readonly parsed: number;
  readonly skipped: number;
  readonly nodes: number;
  readonly edges: number;
  readonly unresolved_calls: number;
  readonly ambiguous_edges: number;
  readonly langs?: Readonly<Record<string, LangStats>>;
  readonly warns?: readonly string[];
  readonly fresh?: boolean;
  readonly full?: boolean;
  readonly jobs?: number;
}

export interface RepairResult {
  readonly symbols: number;
  readonly fts_rows: number;
  readonly trigram_rows: number;
  readonly repaired: boolean;
}

export interface BuildCheckResult {
  readonly stale: readonly string[];
  readonly stale_files: number;
}

export const GRAPH_BUDGET_DEFAULT = 4000;
export const GRAPH_BUDGET_MAX = 16000;
export const GRAPH_NODES_DEFAULT = 40;
export const GRAPH_NODES_MAX = 200;
export const GRAPH_CYPHER_LIMIT_DEFAULT = 50;
export const GRAPH_CYPHER_LIMIT_MAX = 200;

export function clampBudget(budget: number): number {
  if (!Number.isFinite(budget)) {
    return GRAPH_BUDGET_DEFAULT;
  }
  return Math.min(GRAPH_BUDGET_MAX, Math.max(1, Math.floor(budget)));
}

export function clampNodes(nodes: number): number {
  if (!Number.isFinite(nodes)) {
    return GRAPH_NODES_DEFAULT;
  }
  return Math.min(GRAPH_NODES_MAX, Math.max(1, Math.floor(nodes)));
}

export function clampDepth(depth: number): number {
  if (!Number.isFinite(depth)) {
    return 3;
  }
  return Math.min(10, Math.max(1, Math.floor(depth)));
}

export function clampCypherLimit(limit: number): number {
  if (!Number.isFinite(limit)) {
    return GRAPH_CYPHER_LIMIT_DEFAULT;
  }
  return Math.min(GRAPH_CYPHER_LIMIT_MAX, Math.max(1, Math.floor(limit)));
}

export function clampTop(top: number): number {
  if (!Number.isFinite(top)) {
    return 20;
  }
  return Math.min(GRAPH_NODES_MAX, Math.max(1, Math.floor(top)));
}

export type { SnapshotResult } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
export type {
  SnapshotCommunity,
  SnapshotEdge,
  SnapshotNode,
  SnapshotProcess,
  SnapshotStats,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/codegraph/models';
