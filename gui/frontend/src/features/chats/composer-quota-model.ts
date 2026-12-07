import type { CanvasQuotaProvider, CanvasQuotaWindow } from '../../types/canvas';

export type ComposerQuotaLevel = 'ok' | 'warn' | 'over' | 'expired';

export interface ComposerQuotaChipModel {
  /** Quota providers that govern the composer's current provider and model. */
  readonly providers: readonly CanvasQuotaProvider[];
  /** Window that drives the chip: the tightest timed window across `providers`. */
  readonly window: CanvasQuotaWindow | null;
  readonly percentLeft: number | null;
  readonly level: ComposerQuotaLevel;
  readonly windowLabel: string | null;
  readonly authExpired: boolean;
}

/** A window is timed when it has a reset cycle and no free-form value label. */
export function isTimedQuotaWindow(window: CanvasQuotaWindow): boolean {
  return (window.window_seconds ?? 0) > 0 && (window.value_label ?? '') === '';
}

function clampPercent(value: number): number {
  return Math.max(0, Math.min(100, value));
}

/** Same thresholds as the Settings usage summary: 70% used warns, 90% used is over. */
function levelForPercentLeft(percentLeft: number): 'ok' | 'warn' | 'over' {
  const used = 100 - percentLeft;
  if (used >= 90) {
    return 'over';
  }
  if (used >= 70) {
    return 'warn';
  }
  return 'ok';
}

/**
 * Picks the quota state shown next to the composer. Returns null when no quota provider
 * matches, so the chip renders nothing. Unknown quota never blocks and never warns.
 */
export function selectComposerQuota(
  allProviders: readonly CanvasQuotaProvider[],
  quotaProviderIds: readonly string[],
): ComposerQuotaChipModel | null {
  if (quotaProviderIds.length === 0) {
    return null;
  }
  const providers = allProviders.filter((qp) => quotaProviderIds.includes(qp.id));
  if (providers.length === 0) {
    return null;
  }

  let best: { provider: CanvasQuotaProvider; window: CanvasQuotaWindow; left: number } | null =
    null;
  for (const provider of providers) {
    if (!provider.supported) {
      continue;
    }
    for (const window of provider.windows ?? []) {
      if (!isTimedQuotaWindow(window)) {
        continue;
      }
      const left = clampPercent(window.percent_left);
      if (best === null || left < best.left) {
        best = { provider, window, left };
      }
    }
  }

  const authExpired = providers.some((qp) => qp.auth_expired === true);
  if (best === null) {
    if (!authExpired) {
      return null;
    }
    return {
      providers,
      window: null,
      percentLeft: null,
      level: 'expired',
      windowLabel: null,
      authExpired: true,
    };
  }

  const bestProviderExpired = best.provider.auth_expired === true;
  const alertLevel = levelForPercentLeft(best.left);
  let level: ComposerQuotaLevel = alertLevel;
  if (alertLevel === 'ok' && (bestProviderExpired || authExpired)) {
    level = 'expired';
  }
  return {
    providers,
    window: best.window,
    percentLeft: Math.round(best.left),
    level,
    windowLabel: best.window.label,
    authExpired: bestProviderExpired || authExpired,
  };
}
