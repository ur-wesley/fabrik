/**
 * Normalizers converting Wails Go codegraph binding payloads into non-null frontend types.
 */

import type {
  BuildCheckResult as BindingBuildCheckResult,
  BuildResult as BindingBuildResult,
  C360Result as BindingC360Result,
  CypherResult as BindingCypherResult,
  DetectChangesResult as BindingDetectChangesResult,
  GodsResult as BindingGodsResult,
  ImpactResult as BindingImpactResult,
  RenameResult as BindingRenameResult,
  RouteMapResult as BindingRouteMapResult,
  SmartResult as BindingSmartResult,
  TraceResult as BindingTraceResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/codegraph/models';
import type {
  BuildCheckResult,
  BuildResult,
  C360Result,
  CypherResult,
  DetectChangesResult,
  EdgeTuple,
  GodsResult,
  ImpactResult,
  LangStats,
  RenameResult,
  RouteMapResult,
  SmartResult,
  TraceResult,
} from '../../types/graph';
import { isPlainRecord } from '../record-utils';

function normalizeEdges(raw: readonly string[][] | null | undefined): readonly EdgeTuple[] {
  if (!raw) {
    return [];
  }
  return raw.map((edge): EdgeTuple => [edge[0] ?? '', edge[1] ?? '', edge[2] ?? '']);
}

function normalizeStringMap(
  raw: Readonly<Record<string, string | undefined>> | null | undefined,
): Readonly<Record<string, string>> | undefined {
  if (!raw) {
    return undefined;
  }
  const out: Record<string, string> = {};
  for (const [key, val] of Object.entries(raw)) {
    if (typeof val === 'string') {
      out[key] = val;
    }
  }
  return out;
}

export function normalizeBuildResult(raw: BindingBuildResult): BuildResult {
  let langs: Record<string, LangStats> | undefined;
  if (raw.langs) {
    langs = {};
    for (const [key, val] of Object.entries(raw.langs)) {
      if (val) {
        langs[key] = val;
      }
    }
  }
  return {
    files: raw.files,
    parsed: raw.parsed,
    skipped: raw.skipped,
    nodes: raw.nodes,
    edges: raw.edges,
    unresolved_calls: raw.unresolved_calls,
    ambiguous_edges: raw.ambiguous_edges,
    langs,
    warns: raw.warns ?? undefined,
    fresh: raw.fresh,
    full: raw.full,
    jobs: raw.jobs,
  };
}

export function normalizeBuildCheckTuple(
  raw: readonly [BindingBuildCheckResult | null, boolean],
): readonly [BuildCheckResult | null, boolean] {
  const first = raw[0];
  if (!first) {
    return [null, raw[1]];
  }
  return [{ stale: first.stale ?? [], stale_files: first.stale_files }, raw[1]];
}

export function normalizeSmartResult(raw: BindingSmartResult): SmartResult {
  return {
    q: raw.q,
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      groups: (raw.extra.groups ?? []).map((g) => ({
        process: g.process,
        community: g.community,
        nodes: g.nodes ?? [],
      })),
      snippets: normalizeStringMap(raw.extra.snippets),
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

export function normalizeC360Result(raw: BindingC360Result): C360Result {
  const comm = raw.extra.community;
  return {
    symbol: raw.symbol,
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      file: raw.extra.file ?? [],
      callers: raw.extra.callers ?? [],
      callees: raw.extra.callees ?? [],
      imports: raw.extra.imports ?? [],
      community: comm
        ? { id: comm.id, label: comm.label, size: comm.size, members: comm.members ?? [] }
        : null,
      processes: raw.extra.processes ?? [],
      routes: raw.extra.routes ?? [],
      snippets: normalizeStringMap(raw.extra.snippets),
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

export function normalizeImpactResult(raw: BindingImpactResult): ImpactResult {
  return {
    symbol: raw.symbol,
    total: raw.total,
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      depths: (raw.extra.depths ?? []).map((d) => ({
        depth: d.depth,
        count: d.count,
        nodes: d.nodes ?? [],
      })),
      via_hub: raw.extra.via_hub ?? [],
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

export function normalizeTraceResult(raw: BindingTraceResult): TraceResult {
  return {
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      found: raw.extra.found,
      chain: raw.extra.chain ?? undefined,
      alt: raw.extra.alt ?? undefined,
      nearest: raw.extra.nearest,
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

export function normalizeDetectChangesResult(raw: BindingDetectChangesResult): DetectChangesResult {
  return {
    ref: raw.ref,
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      files: raw.extra.files ?? [],
      symbols: raw.extra.symbols ?? [],
      processes: raw.extra.processes ?? [],
      communities: raw.extra.communities ?? [],
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

export function normalizeGodsResult(raw: BindingGodsResult): GodsResult {
  return {
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      gods: raw.extra.gods ?? [],
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

export function normalizeRouteMapResult(raw: BindingRouteMapResult): RouteMapResult {
  return {
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      routes: raw.extra.routes ?? [],
      hint: raw.extra.hint,
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

export function normalizeRenameResult(raw: BindingRenameResult): RenameResult {
  return {
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      symbol: raw.extra.symbol,
      files_touched: raw.extra.files_touched,
      occurrences: raw.extra.occurrences ?? [],
      refused: raw.extra.refused,
      callers: raw.extra.callers ?? undefined,
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}

function rowToRecord(row: unknown): Readonly<Record<string, unknown>> {
  return isPlainRecord(row) ? { ...row } : {};
}

export function normalizeCypherResult(raw: BindingCypherResult): CypherResult {
  const rows: readonly unknown[] = raw.extra.rows ?? [];
  return {
    nodes: raw.nodes ?? [],
    edges: normalizeEdges(raw.edges),
    extra: {
      query: raw.extra.query,
      rows: rows.map(rowToRecord),
      limit: raw.extra.limit,
      stale_warn: raw.extra.stale_warn,
    },
    budget: raw.budget,
  };
}
