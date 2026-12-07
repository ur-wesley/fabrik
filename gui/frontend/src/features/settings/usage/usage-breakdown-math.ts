import type {
  CanvasUsageModelStat,
  CanvasUsageSourceStat,
  CanvasUsageTotals,
} from '../../../types/canvas';
import { finiteOr0, providerDisplayName } from './usage-insights-math';

/** KPI totals, Fabrik chat/queue share and the models table rows. No Solid imports. */

// ---------------------------------------------------------------------------
// KPI totals and Fabrik share
// ---------------------------------------------------------------------------

export interface UsageKpis {
  readonly tokensIn: number;
  readonly tokensOut: number;
  readonly costUsd: number;
  /** Cache reads over tokens in, 0..1. Null when there were no input tokens. */
  readonly cacheHitRate: number | null;
  /** Turns and queued jobs, summed over sources. */
  readonly events: number;
}

export function buildUsageKpis(
  totals: CanvasUsageTotals,
  sources: readonly CanvasUsageSourceStat[],
): UsageKpis {
  const events = sources.reduce((sum, source) => sum + finiteOr0(source.events), 0);
  const tokensIn = finiteOr0(totals.tokens_in);
  return {
    tokensIn,
    tokensOut: finiteOr0(totals.tokens_out),
    costUsd: finiteOr0(totals.cost_usd),
    cacheHitRate: tokensIn > 0 ? clamp01(finiteOr0(totals.cache_hit_rate)) : null,
    events,
  };
}

export function clamp01(value: number): number {
  return Math.min(1, Math.max(0, value));
}

export interface ProviderShare {
  readonly provider: string;
  readonly label: string;
  readonly chatTokens: number;
  readonly queueTokens: number;
  readonly totalTokens: number;
  /** Fraction of the provider's tokens from chat threads, 0..1. */
  readonly chatShare: number;
  readonly queueShare: number;
  readonly queueJobs: number;
}

/** Per provider chat and queue split, largest provider first. */
export function buildProviderShares(sources: readonly CanvasUsageSourceStat[]): ProviderShare[] {
  const byProvider = new Map<string, { chat: number; queue: number; queueJobs: number }>();
  for (const source of sources) {
    const bucket = byProvider.get(source.provider) ?? { chat: 0, queue: 0, queueJobs: 0 };
    const tokens = finiteOr0(source.tokens_in) + finiteOr0(source.tokens_out);
    if (source.source === 'queue') {
      bucket.queue += tokens;
      bucket.queueJobs += finiteOr0(source.events);
    } else {
      bucket.chat += tokens;
    }
    byProvider.set(source.provider, bucket);
  }
  const shares: ProviderShare[] = [];
  for (const [provider, bucket] of byProvider) {
    const total = bucket.chat + bucket.queue;
    shares.push({
      provider,
      label: providerDisplayName(provider),
      chatTokens: bucket.chat,
      queueTokens: bucket.queue,
      totalTokens: total,
      chatShare: total > 0 ? bucket.chat / total : 0,
      queueShare: total > 0 ? bucket.queue / total : 0,
      queueJobs: bucket.queueJobs,
    });
  }
  return shares.toSorted(
    (a, b) => b.totalTokens - a.totalTokens || a.provider.localeCompare(b.provider),
  );
}

// ---------------------------------------------------------------------------
// Models table
// ---------------------------------------------------------------------------

export interface ModelRow {
  readonly provider: string;
  readonly model: string;
  readonly tokensIn: number;
  readonly tokensOut: number;
  readonly tokens: number;
  /** Cache reads over tokens in, 0..1. Null when there were no input tokens. */
  readonly cacheHitRate: number | null;
  readonly costUsd: number;
  readonly events: number;
}

export function buildModelRows(models: readonly CanvasUsageModelStat[]): ModelRow[] {
  return models.map((stat) => {
    const tokensIn = finiteOr0(stat.tokens_in);
    const tokensOut = finiteOr0(stat.tokens_out);
    return {
      provider: stat.provider,
      model: stat.model,
      tokensIn,
      tokensOut,
      tokens: tokensIn + tokensOut,
      cacheHitRate: tokensIn > 0 ? clamp01(finiteOr0(stat.cache_read) / tokensIn) : null,
      costUsd: finiteOr0(stat.cost_usd),
      events: finiteOr0(stat.events),
    };
  });
}

export type ModelSortKey = 'provider' | 'model' | 'tokens' | 'cacheHitRate' | 'costUsd' | 'events';
export type SortDirection = 'asc' | 'desc';

export const DEFAULT_MODEL_SORT: { readonly key: ModelSortKey; readonly dir: SortDirection } = {
  key: 'tokens',
  dir: 'desc',
};

/** Sorts model rows. Null cache hit rates always sort last, whatever the direction. */
export function sortModelRows(
  rows: readonly ModelRow[],
  key: ModelSortKey,
  dir: SortDirection,
): ModelRow[] {
  const sign = dir === 'asc' ? 1 : -1;
  return [...rows].toSorted((a, b) => {
    if (key === 'provider' || key === 'model') {
      const cmp = a[key].localeCompare(b[key]);
      return cmp === 0 ? a.model.localeCompare(b.model) : sign * cmp;
    }
    if (key === 'cacheHitRate') {
      if (a.cacheHitRate === null || b.cacheHitRate === null) {
        if (a.cacheHitRate === b.cacheHitRate) {
          return 0;
        }
        return a.cacheHitRate === null ? 1 : -1;
      }
      return sign * (a.cacheHitRate - b.cacheHitRate);
    }
    const diff = numericField(a, key) - numericField(b, key);
    return diff === 0 ? a.model.localeCompare(b.model) : sign * diff;
  });
}

function numericField(row: ModelRow, key: 'tokens' | 'costUsd' | 'events'): number {
  return row[key];
}
