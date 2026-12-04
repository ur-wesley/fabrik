import type { CanvasProviderUsage, CanvasQuotaProvider, CanvasQuotaWindow } from '../types/canvas';

export interface UsageAlertState {
  readonly ratio: number | null;
  readonly level: 'ok' | 'warn' | 'over';
  readonly reason: string | null;
}

export function providerPlanPercentUsed(usage: CanvasProviderUsage): number | null {
  const v = usage.plan_total_percent_used;
  if (v === undefined || v === null || !Number.isFinite(v)) {
    return null;
  }
  return v;
}

export function providerPlanPercentLeft(usage: CanvasProviderUsage): number | null {
  const used = providerPlanPercentUsed(usage);
  if (used === null) {
    return null;
  }
  return Math.max(0, 100 - used);
}

export function quotaWindowUsedPercent(window: CanvasQuotaWindow): number {
  return Math.max(0, Math.min(100, 100 - window.percent_left));
}

export interface ProviderQuotaLeftSummary {
  readonly id: string;
  readonly name: string;
  readonly supported: boolean;
  readonly percentLeft: number | null;
  readonly level: 'ok' | 'warn' | 'over' | 'muted';
  readonly windowLabel: string | null;
  readonly note: string | null;
}

export function tightestQuotaLeft(
  providers: readonly CanvasQuotaProvider[],
): { name: string; left: number } | null {
  let best: { name: string; left: number } | null = null;
  for (const qp of providers) {
    for (const w of qp.windows ?? []) {
      if ((w.value_label ?? '') !== '') {
        continue;
      }
      const left = Math.max(0, Math.min(100, w.percent_left));
      if (best === null || left < best.left) {
        best = { name: qp.name, left };
      }
    }
  }
  return best;
}

function quotaAlertLevel(used: number): 'ok' | 'warn' | 'over' {
  if (used >= 90) {
    return 'over';
  }
  if (used >= 70) {
    return 'warn';
  }
  return 'ok';
}

export function summarizeQuotaLeftByProvider(
  providers: readonly CanvasQuotaProvider[],
  cursorUsage?: CanvasProviderUsage | null,
): readonly ProviderQuotaLeftSummary[] {
  const summaries: ProviderQuotaLeftSummary[] = [];
  let hasCursor = false;

  for (const qp of providers) {
    if (qp.id === 'cursor') {
      hasCursor = true;
    }
    if (!qp.supported) {
      summaries.push({
        id: qp.id,
        name: qp.name,
        supported: false,
        percentLeft: null,
        level: 'muted',
        windowLabel: null,
        note: qp.note ?? 'not supported',
      });
      continue;
    }
    const windows = qp.windows ?? [];
    if (windows.length === 0) {
      summaries.push({
        id: qp.id,
        name: qp.name,
        supported: true,
        percentLeft: null,
        level: 'muted',
        windowLabel: null,
        note: qp.note ?? 'no data',
      });
      continue;
    }
    let minLeft = Number.POSITIVE_INFINITY;
    let minLabel: string | null = null;
    for (const w of windows) {
      if ((w.value_label ?? '') !== '') {
        continue;
      }
      const left = Math.max(0, Math.min(100, w.percent_left));
      if (left < minLeft) {
        minLeft = left;
        minLabel = w.label;
      }
    }
    if (!Number.isFinite(minLeft)) {
      summaries.push({
        id: qp.id,
        name: qp.name,
        supported: true,
        percentLeft: null,
        level: 'muted',
        windowLabel: windows[0]?.label ?? null,
        note: null,
      });
      continue;
    }
    const used = 100 - minLeft;
    summaries.push({
      id: qp.id,
      name: qp.name,
      supported: true,
      percentLeft: Math.round(minLeft),
      level: quotaAlertLevel(used),
      windowLabel: minLabel,
      note: null,
    });
  }

  if (!hasCursor && cursorUsage !== undefined && cursorUsage !== null) {
    const cursorTier = (cursorUsage.plan_tier ?? '').trim().toLowerCase();
    const freeWithoutPlan =
      (cursorTier === 'free' || cursorTier === 'hobby') &&
      (cursorUsage.plan_included_limit_cents ?? 0) <= 0;
    if (cursorUsage.enabled && cursorUsage.authenticated && !freeWithoutPlan) {
      let pctLeft = providerPlanPercentLeft(cursorUsage);
      if (pctLeft === null && (cursorUsage.plan_included_limit_cents ?? 0) > 0) {
        const limit = cursorUsage.plan_included_limit_cents ?? 0;
        const remaining = cursorUsage.plan_included_remaining_cents ?? 0;
        pctLeft = Math.max(0, Math.min(100, (remaining / limit) * 100));
      }
      if (pctLeft !== null) {
        const used = 100 - pctLeft;
        summaries.push({
          id: 'cursor',
          name: 'Grok Build',
          supported: true,
          percentLeft: Math.round(pctLeft),
          level: quotaAlertLevel(used),
          windowLabel: 'Included usage',
          note: null,
        });
      }
    }
  }

  return summaries;
}

export function computeQuotaAlert(providers: readonly CanvasQuotaProvider[]): UsageAlertState {
  let maxUsed = -1;
  let reason: string | null = null;
  for (const qp of providers) {
    for (const w of qp.windows ?? []) {
      const used = quotaWindowUsedPercent(w);
      if (used > maxUsed) {
        maxUsed = used;
        reason = `${qp.name}: ${w.label}`;
      }
    }
  }
  if (maxUsed < 0) {
    return { ratio: null, level: 'ok', reason: null };
  }
  const ratio = maxUsed / 100;
  if (maxUsed >= 90) {
    return { ratio, level: 'over', reason };
  }
  if (maxUsed >= 70) {
    return { ratio, level: 'warn', reason };
  }
  return { ratio, level: 'ok', reason: null };
}

export function formatCompactTokens(total: number): string {
  if (total < 1000) {
    return String(Math.max(0, Math.round(total)));
  }
  const k = total / 1000;
  if (k < 1000) {
    return k >= 100 ? `${Math.round(k)}k` : `${k.toFixed(1)}k`;
  }
  return `${(k / 1000).toFixed(2)}M`;
}
