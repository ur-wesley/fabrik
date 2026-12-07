import { createRoot, createSignal } from 'solid-js';
import { api } from '../lib/api';
import { createAsyncDecisionPreset } from '../lib/decision-machine';
import type { CanvasProviderUsageReport, CanvasQuotaProvider } from '../types/canvas';

export {
  computeQuotaAlert,
  formatCompactTokens,
  providerPlanPercentLeft,
  providerPlanPercentUsed,
  quotaWindowUsedPercent,
  summarizeQuotaLeftByProvider,
  tightestQuotaLeft,
  type ProviderQuotaLeftSummary,
  type UsageAlertState,
} from './provider-usage-math';

export interface ProviderUsageStore {
  readonly report: () => CanvasProviderUsageReport | null;
  readonly loading: () => boolean;
  readonly error: () => string | null;
  readonly quotaLoaded: () => boolean;
  readonly refresh: (force?: boolean, includeQuota?: boolean) => Promise<void>;
}

export interface ProviderUsageStoreDeps {
  readonly fetchUsage?: (
    force: boolean,
    includeQuota: boolean,
  ) => Promise<CanvasProviderUsageReport>;
}

export function createIsolatedProviderUsageStore(
  deps?: ProviderUsageStoreDeps,
): ProviderUsageStore {
  const fetchUsageFn =
    deps?.fetchUsage ??
    (async (force: boolean, includeQuota: boolean): Promise<CanvasProviderUsageReport> => {
      const res = await api.canvasACPUsage(force, includeQuota);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    });

  const [quotaLoaded, setQuotaLoaded] = createSignal(false);

  const usageMachine = createAsyncDecisionPreset<
    {
      readonly force: boolean;
      readonly includeQuota: boolean;
      readonly prevQuota: readonly CanvasQuotaProvider[] | null | undefined;
    },
    CanvasProviderUsageReport
  >({
    id: 'provider-usage:refresh',
    run: async ({ force, includeQuota, prevQuota }): Promise<CanvasProviderUsageReport> => {
      const next = await fetchUsageFn(force, includeQuota);
      if (includeQuota) {
        setQuotaLoaded(true);
      }
      if (
        !includeQuota &&
        (next.quota_providers?.length ?? 0) === 0 &&
        prevQuota !== undefined &&
        prevQuota !== null &&
        prevQuota.length > 0
      ) {
        return { ...next, quota_providers: [...prevQuota] };
      }
      return next;
    },
  });

  const report = (): CanvasProviderUsageReport | null => usageMachine.context().data;
  const loading = (): boolean =>
    usageMachine.status() === 'loading' || usageMachine.status() === 'revalidating';
  const error = (): string | null => usageMachine.context().error;

  const refresh = async (force = false, includeQuota = false): Promise<void> => {
    const busy = loading();
    if (busy && !force) {
      await usageMachine.tryWaitFor(
        (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
      );
      return;
    }
    usageMachine.send({
      type: 'LOAD',
      input: {
        force,
        includeQuota,
        prevQuota: report()?.quota_providers,
      },
      force: true,
    });
    await usageMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  return {
    report,
    loading,
    error,
    quotaLoaded,
    refresh,
  };
}

let cachedStore: ProviderUsageStore | null = null;

export function useProviderUsageStore(): ProviderUsageStore {
  if (cachedStore === null) {
    cachedStore = createRoot(() => createIsolatedProviderUsageStore());
  }
  return cachedStore;
}
