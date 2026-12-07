import {
  Show,
  createEffect,
  createMemo,
  createResource,
  createSignal,
  onMount,
  type JSX,
} from 'solid-js';
import { ErrorFallback } from '../../components/ui/error-fallback';
import { Switch } from '../../components/ui/switch';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { SelectField } from '../../components/ui/select';
import { Skeleton } from '../../components/ui/skeleton';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { useAppContext } from '../../context/app-context';
import { api, normalizeAttribution, type UsageAndErrorAnalytics } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { cn } from '../../lib/utils';
import { useProviderQuotaHistoryStore } from '../../stores/provider-quota-history-store';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import type { CanvasUsageInsights } from '../../types/canvas';
import { useSettingsConfigStore } from './settings-config-store';
import { PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';
import { UsageDailyChart } from './usage/usage-daily-chart';
import { UsageKpiTiles } from './usage/usage-kpi-tiles';
import { UsageModelsTable } from './usage/usage-models-table';
import { UsageQuotaHistory, type QuotaHistoryRow } from './usage/usage-quota-history';
import { UsageSourceSplit } from './usage/usage-source-split';
import { UsageErrorsTab } from './usage/usage-errors-tab';
import { UsageLeaderboardCard } from './usage/usage-leaderboard-card';
import {
  DEFAULT_USAGE_RANGE_HOURS,
  USAGE_RANGE_OPTIONS,
  buildDailyBarChart,
  buildDayKeys,
  parseUsageRangeHours,
  type DailyBarChartModel,
  type UsageRangeHours,
} from './usage/usage-insights-math';
import {
  buildModelRows,
  buildProviderShares,
  buildUsageKpis,
  type ModelRow,
  type ProviderShare,
  type UsageKpis,
} from './usage/usage-breakdown-math';
import { buildQuotaWindowSeries } from './usage/usage-quota-math';

const MS_PER_HOUR = 3_600_000;
/** Read-only insight probe: cached per range so a revisit paints from cache. */
const USAGE_INSIGHTS_STALE_MS = 30_000;
const ANALYTICS_STALE_MS = 30_000;

interface LoadedInsights {
  readonly ok: true;
  readonly hours: UsageRangeHours;
  readonly nowMs: number;
  readonly data: CanvasUsageInsights;
}

interface FailedInsights {
  readonly ok: false;
  readonly message: string;
}

type InsightsLoad = LoadedInsights | FailedInsights;

async function loadInsights(hours: UsageRangeHours): Promise<InsightsLoad> {
  try {
    const res = await queryClient.fetchQuery({
      queryKey: ['settings', 'usage-insights', hours] as const,
      queryFn: () => api.canvasUsageInsights(hours),
      staleTime: USAGE_INSIGHTS_STALE_MS,
    });
    if (!res.isOk()) {
      return { ok: false, message: res.error.message };
    }
    return { ok: true, hours, nowMs: Date.now(), data: res.value };
  } catch (error) {
    return { ok: false, message: error instanceof Error ? error.message : String(error) };
  }
}

interface LoadedView {
  readonly kpis: UsageKpis;
  readonly daily: DailyBarChartModel;
  readonly models: readonly ModelRow[];
  readonly shares: readonly ProviderShare[];
}

function buildLoadedView(loaded: LoadedInsights): LoadedView {
  const sources = loaded.data.sources ?? [];
  const dayKeys = buildDayKeys(loaded.hours, loaded.nowMs);
  return {
    kpis: buildUsageKpis(loaded.data.totals, sources),
    daily: buildDailyBarChart(loaded.data.daily ?? [], dayKeys),
    models: buildModelRows(loaded.data.models ?? []),
    shares: buildProviderShares(sources),
  };
}

const RANGE_OPTIONS = USAGE_RANGE_OPTIONS.map((option) => ({
  value: option.value,
  label: option.label,
}));

type UsageTab = 'usage' | 'errors';
type UsageScope = 'all' | 'repo';

/** Settings → Usage. Token and cost insights with Usage | Errors tabs and attribution filters. */
export function UsagePane(): JSX.Element {
  const [appState] = useAppContext();
  const [rangeHours, setRangeHours] = createSignal<UsageRangeHours>(DEFAULT_USAGE_RANGE_HOURS);
  const [tab, setTab] = createSignal<UsageTab>('usage');
  const [scope, setScope] = createSignal<UsageScope>('all');
  const [attribution, setAttribution] = createSignal('all');
  const [insights, { refetch }] = createResource(rangeHours, loadInsights);
  const usageStore = useProviderUsageStore();
  const historyStore = useProviderQuotaHistoryStore();
  const configStore = useSettingsConfigStore();
  // Stored as quota_alerts_disabled so that unset config keeps alerts on.
  const quotaAlertsOn = (): boolean => configStore.config().acp?.quota_alerts_disabled !== true;

  const currentRepo = (): string => appState.currentRepo ?? '';
  const days = (): number => Math.max(1, Math.round(rangeHours() / 24));
  const analyticsRepo = (): string => (scope() === 'repo' ? currentRepo() : '');

  const [analytics] = createResource(
    () => ({
      repo: analyticsRepo(),
      days: days(),
      attribution: normalizeAttribution(attribution()),
      squadID: attribution() !== 'all' && attribution() !== 'standalone' ? attribution() : '',
    }),
    async (key): Promise<UsageAndErrorAnalytics | null> => {
      if (scope() === 'repo' && key.repo.trim() === '') return null;
      try {
        const res = await queryClient.fetchQuery({
          queryKey: ['settings', 'usage-analytics', key.repo, key.days, key.attribution] as const,
          queryFn: () =>
            api.usageAndErrorAnalytics(key.repo, key.days, key.attribution, key.squadID),
          staleTime: ANALYTICS_STALE_MS,
        });
        return res.isOk() ? res.value : null;
      } catch {
        return null;
      }
    },
  );

  const squadOptions = createMemo(() =>
    (analytics()?.by_squad ?? []).map((squad) => ({
      value: squad.squad_id,
      label: `Squad · ${squad.squad_id}`,
    })),
  );

  const attributionOptions = createMemo(() => [
    { value: 'all', label: 'All attribution' },
    { value: 'standalone', label: 'Standalone agents' },
    ...squadOptions(),
  ]);

  const loaded = createMemo((): LoadedInsights | null => {
    const load = insights();
    return load !== undefined && load.ok ? load : null;
  });
  const loadError = createMemo((): string | null => {
    const load = insights();
    return load !== undefined && !load.ok ? load.message : null;
  });
  const view = createMemo((): LoadedView | null => {
    const current = loaded();
    return current === null ? null : buildLoadedView(current);
  });

  onMount(() => {
    if (usageStore.report() === null || !usageStore.quotaLoaded()) {
      void usageStore.refresh(false, true);
    }
  });

  const timeQuotaProviders = createMemo(() =>
    (usageStore.report()?.quota_providers ?? []).filter(
      (provider) =>
        provider.supported &&
        (provider.windows ?? []).some((window) => (window.window_seconds ?? 0) > 0),
    ),
  );

  createEffect(() => {
    const hours = rangeHours();
    historyStore.generation();
    for (const provider of timeQuotaProviders()) {
      historyStore.ensure(provider.id, hours);
    }
  });

  const quotaSpan = createMemo(() => {
    const endMs = Date.now();
    return { startMs: endMs - rangeHours() * MS_PER_HOUR, endMs };
  });

  const quotaRows = createMemo((): QuotaHistoryRow[] => {
    const hours = rangeHours();
    const span = quotaSpan();
    return timeQuotaProviders().map((provider) => ({
      providerId: provider.id,
      name: provider.name,
      stale: provider.stale === true,
      windowLabels: (provider.windows ?? [])
        .filter((window) => (window.window_seconds ?? 0) > 0)
        .map((window) => window.label),
      series: buildQuotaWindowSeries(historyStore.snapshotsFor(provider.id, hours), span.startMs),
    }));
  });

  return (
    <section data-testid="settings-usage" class="flex flex-col gap-6">
      <PaneTitle section={sectionById('usage')} />

      <SettingCard>
        <SettingRow
          label="Quota alerts"
          hint="Notify when a quota window drops to 20% or 5% left, and when a provider session expires"
          searchKeywords="quota alerts warning critical expired notification"
        >
          <Switch
            checked={quotaAlertsOn()}
            disabled={configStore.saving()}
            aria-label="Quota alerts"
            data-testid="quota-alerts-switch"
            onChange={(next) => {
              void configStore.persistAcp((acp) => ({ ...acp, quota_alerts_disabled: !next }));
            }}
          />
        </SettingRow>
      </SettingCard>

      <Tabs value={tab()} onChange={(next) => setTab(next === 'errors' ? 'errors' : 'usage')}>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <TabsList aria-label="Usage views">
            <TabsTrigger value="usage">Usage</TabsTrigger>
            <TabsTrigger value="errors">Errors</TabsTrigger>
          </TabsList>
          <SegmentedControl
            options={RANGE_OPTIONS}
            value={String(rangeHours())}
            onChange={(next) => setRangeHours(parseUsageRangeHours(next))}
            size="sm"
            aria-label="Usage range"
            data-testid="usage-range"
          />
        </div>
        <div class="mt-3 flex flex-wrap items-center gap-3">
          <SegmentedControl
            options={[
              { value: 'all', label: 'All projects' },
              { value: 'repo', label: 'Current repo' },
            ]}
            value={scope()}
            onChange={(next) => setScope(next === 'repo' ? 'repo' : 'all')}
            size="sm"
            aria-label="Usage scope"
            data-testid="usage-scope"
          />
          <SelectField
            aria-label="Attribution"
            value={attribution()}
            onChange={setAttribution}
            options={attributionOptions()}
            class="w-full max-w-52"
          />
          <p class="text-meta text-muted">
            History starts when this build first ran. Earlier usage is not backfilled.
          </p>
        </div>
      </Tabs>

      <Show when={tab() === 'errors'}>
        <Show
          when={!analytics.loading}
          fallback={
            <div class="flex flex-col gap-2" data-testid="usage-errors-loading">
              <Skeleton variant="block" class="h-20" />
              <Skeleton variant="block" class="h-56" />
            </div>
          }
        >
          <UsageErrorsTab analytics={analytics() ?? null} />
        </Show>
      </Show>

      <Show when={tab() === 'usage'}>
        <Show when={loadError()}>
          {(message) => (
            <ErrorFallback
              variant="compact"
              title="Could not load usage insights"
              message={message()}
              onRetry={() => void refetch()}
            />
          )}
        </Show>

        <div
          data-testid="usage-body"
          aria-busy={insights.loading}
          class={cn(
            'flex flex-col gap-6 transition-[opacity] duration-base ease-standard motion-reduce:transition-none',
            insights.loading && 'opacity-60',
          )}
        >
          <Show
            when={view()}
            fallback={
              <Show when={loadError() === null}>
                <div class="flex flex-col gap-2" data-testid="usage-loading">
                  <Skeleton variant="block" class="h-20" />
                  <Skeleton variant="block" class="h-56" />
                </div>
              </Show>
            }
          >
            {(current) => (
              <>
                <UsageKpiTiles kpis={current().kpis} />
                <UsageDailyChart model={current().daily} />
              </>
            )}
          </Show>
        </div>

        <UsageQuotaHistory
          rows={quotaRows()}
          rangeHours={rangeHours()}
          startMs={quotaSpan().startMs}
          endMs={quotaSpan().endMs}
        />

        <UsageModelsTable rows={view()?.models ?? []} />

        <UsageSourceSplit shares={view()?.shares ?? []} />

        <Show
          when={!analytics.loading}
          fallback={
            <div class="flex flex-col gap-2" data-testid="usage-leaderboard-loading">
              <Skeleton variant="block" class="h-24" />
            </div>
          }
        >
          <UsageLeaderboardCard analytics={analytics() ?? null} />
        </Show>
      </Show>
    </section>
  );
}
