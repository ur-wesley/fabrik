import {
  PopoverBody,
  PopoverCloseButton,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { For, Show, createEffect, createMemo, on, onMount, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { useAppContext } from '../../context/app-context';
import { cn } from '../../lib/utils';
import {
  computeQuotaAlert,
  summarizeQuotaLeftByProvider,
  useProviderUsageStore,
  type ProviderQuotaLeftSummary,
  type ProviderUsageStore,
} from '../../stores/provider-usage-store';
import {
  useProviderQuotaHistoryStore,
  type ProviderQuotaHistoryStore,
} from '../../stores/provider-quota-history-store';
import type { CanvasQuotaProvider } from '../../types/canvas';
import { UsageQuotaBar } from './usage-quota-bar';
import { Spinner } from '../../components/ui/spinner';

export interface FooterUsagePillProps {
  readonly usageStore?: ProviderUsageStore;
  readonly quotaHistoryStore?: ProviderQuotaHistoryStore;
  readonly onOpenSettings?: () => void;
}

function quotaPercentTextClass(level: 'ok' | 'warn' | 'over' | 'muted'): string {
  if (level === 'over') {
    return 'font-semibold text-danger';
  }
  if (level === 'warn') {
    return 'font-semibold text-warning';
  }
  if (level === 'muted') {
    return 'text-muted';
  }
  return 'text-fg';
}

function summaryBadgeVariant(item: ProviderQuotaLeftSummary): BadgeVariant {
  if (item.authExpired) {
    return 'warning';
  }
  if (!item.supported || item.percentLeft === null) {
    return 'neutral';
  }
  if (item.level === 'over') {
    return 'danger';
  }
  if (item.level === 'warn') {
    return 'warning';
  }
  return 'success';
}

function summaryDotClass(item: ProviderQuotaLeftSummary): string {
  if (item.authExpired) {
    return 'bg-warning';
  }
  if (!item.supported || item.percentLeft === null) {
    return 'bg-muted';
  }
  if (item.level === 'over') {
    return 'bg-danger';
  }
  if (item.level === 'warn') {
    return 'bg-warning';
  }
  return 'bg-success';
}

function summaryBadgeText(item: ProviderQuotaLeftSummary): string {
  if (item.authExpired) {
    return 'session expired';
  }
  if (!item.supported) {
    return 'not supported';
  }
  if (item.percentLeft === null) {
    return 'no data';
  }
  return `${item.percentLeft}% left`;
}

export function FooterUsagePill(props: FooterUsagePillProps): JSX.Element {
  const [local] = splitProps(props, ['usageStore', 'quotaHistoryStore', 'onOpenSettings']);
  const [, actions] = useAppContext();
  const defaultUsageStore = useProviderUsageStore();
  const defaultHistoryStore = useProviderQuotaHistoryStore();
  const historyStore = (): ProviderQuotaHistoryStore =>
    local.quotaHistoryStore ?? defaultHistoryStore;

  const openSettingsFromQuota = (): void => {
    if (local.onOpenSettings !== undefined) {
      local.onOpenSettings();
      return;
    }
    actions.openSettings('provider');
  };
  const openUsageInsights = (): void => {
    actions.openSettings('usage');
  };
  const usageStore = (): ProviderUsageStore => local.usageStore ?? defaultUsageStore;

  onMount(() => {
    const store = usageStore();
    if (store.report() === null || !store.quotaLoaded()) {
      void store.refresh(false, true);
    }
  });

  const rawQuotaProviders = createMemo(() => {
    const report = usageStore().report();
    const list = report?.quota_providers ?? [];
    const disabledACP = new Set(
      (report?.providers ?? []).filter((p) => !p.enabled).map((p) => p.provider),
    );
    if (disabledACP.size === 0) {
      return list;
    }
    return list.filter((qp) => {
      if (qp.id === 'cursor') {
        return !disabledACP.has('cursor');
      }
      if (qp.id === 'antigravity') {
        return !disabledACP.has('antigravity');
      }
      if (qp.id === 'anthropic') {
        return !(disabledACP.has('claude') && disabledACP.has('opencode'));
      }
      return !disabledACP.has('opencode');
    });
  });

  const allSummaries = createMemo(() => summarizeQuotaLeftByProvider(rawQuotaProviders()));

  const supportedSummaries = createMemo(() => allSummaries().filter((item) => item.supported));

  const windowsByProviderId = createMemo((): ReadonlyMap<string, CanvasQuotaProvider> => {
    const map = new Map<string, CanvasQuotaProvider>();
    for (const qp of rawQuotaProviders()) {
      map.set(qp.id, qp);
    }
    return map;
  });

  const pillSummaries = createMemo(() =>
    supportedSummaries().filter((summary) => {
      const windows = windowsByProviderId().get(summary.id)?.windows ?? [];
      return windows.length > 0;
    }),
  );

  const noteSummaries = createMemo(() =>
    allSummaries().filter((summary) => {
      const windows = windowsByProviderId().get(summary.id)?.windows ?? [];
      return windows.length === 0 && (summary.note ?? '') !== '';
    }),
  );

  // Pill providers, plus expired sessions even when they have no windows to show.
  const alertSummaries = createMemo(() => {
    const pillIds = new Set(pillSummaries().map((item) => item.id));
    return supportedSummaries().filter((item) => pillIds.has(item.id) || item.authExpired);
  });

  const overallAlert = createMemo(
    (): 'ok' | 'warn' | 'over' => computeQuotaAlert(alertSummaries()).level,
  );

  const triggerText = createMemo((): string => (usageStore().loading() ? 'Quota…' : 'Quota'));

  const dotClass = createMemo(() => {
    const alert = overallAlert();
    if (alert === 'over') {
      return 'bg-danger';
    }
    if (alert === 'warn') {
      return 'bg-warning';
    }
    if (pillSummaries().length > 0) {
      return 'bg-success';
    }
    return 'bg-muted';
  });

  // Quota history is only needed while the popover is open, so it is fetched per
  // provider card, and each card re-checks freshness when a usage refresh lands.
  createEffect(
    on(
      () => usageStore().report(),
      () => historyStore().invalidate(),
      { defer: true },
    ),
  );

  return (
    <PopoverRoot placement="top-start" gutter={6} flip fitViewport overflowPadding={8}>
      <FastTip label="Live quota per provider" triggerClass="min-w-0 shrink">
        <PopoverTrigger
          as={Button}
          variant="ghost"
          size="sm"
          aria-label="Live quota per provider"
          class="h-5 shrink-0 gap-1.5 px-1.5 py-0 text-dense"
        >
          <span class={cn('size-1.5 shrink-0 rounded-pill', dotClass())} aria-hidden="true" />
          <span
            data-testid="footer-quota-trigger-text"
            class={cn(
              'whitespace-nowrap font-mono tabular-nums tnum',
              quotaPercentTextClass(overallAlert()),
            )}
          >
            {triggerText()}
          </span>
        </PopoverTrigger>
      </FastTip>

      <PopoverContent
        size="lg"
        class="max-h-[min(32rem,var(--kb-popper-content-available-height))]"
      >
        <PopoverHeader
          title="Live quota"
          actions={
            <FastTip label="Refresh live quota" disabled={usageStore().loading()}>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="Refresh live quota"
                disabled={usageStore().loading()}
                onClick={() => void usageStore().refresh(true, true)}
                class="size-6"
              >
                <Show
                  when={usageStore().loading()}
                  fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
                >
                  <Spinner size="sm" />
                </Show>
              </Button>
            </FastTip>
          }
        />
        <PopoverBody class="overscroll-contain">
          <Show
            when={pillSummaries().length > 0 || noteSummaries().length > 0}
            fallback={
              <p class="py-3 text-center text-meta">
                {usageStore().loading()
                  ? 'Checking provider quota…'
                  : 'No live quota. Sign in to a supported provider and refresh.'}
              </p>
            }
          >
            <div data-testid="footer-quota-popover-list" class="flex flex-col gap-2">
              <For each={pillSummaries()}>
                {(summary) => {
                  const qp = () => windowsByProviderId().get(summary.id);
                  const windows = () => qp()?.windows ?? [];
                  const snapshots = () => historyStore().snapshotsFor(summary.id);
                  createEffect(() => {
                    historyStore().generation();
                    historyStore().ensure(summary.id);
                  });
                  return (
                    <div
                      data-testid={`quota-popover-provider-${summary.id}`}
                      class="flex shrink-0 flex-col overflow-hidden rounded-card border border-line-subtle bg-card"
                    >
                      <div class="flex items-center justify-between gap-2 border-b border-line-subtle bg-sunken px-3 py-1.5">
                        <div class="flex min-w-0 items-center gap-2">
                          <span
                            class={cn('size-1.5 shrink-0 rounded-pill', summaryDotClass(summary))}
                            aria-hidden="true"
                          />
                          <p class="text-body-strong text-fg">{summary.name}</p>
                        </div>
                        <Badge variant={summaryBadgeVariant(summary)}>
                          {summaryBadgeText(summary)}
                        </Badge>
                      </div>
                      <Show when={windows().length > 0}>
                        <div class="flex flex-col gap-3 px-3 py-2">
                          <For each={windows()}>
                            {(w) => (
                              <UsageQuotaBar
                                window={w}
                                history={snapshots()}
                                stale={summary.stale}
                                authExpired={summary.authExpired}
                              />
                            )}
                          </For>
                          <Show when={summary.stale}>
                            <p class="text-meta text-muted">
                              {summary.authExpired && (summary.note ?? '') !== ''
                                ? `${summary.note} · last known data`
                                : 'last known data'}
                            </p>
                          </Show>
                        </div>
                      </Show>
                    </div>
                  );
                }}
              </For>
              <For each={noteSummaries()}>
                {(summary) => (
                  <div
                    data-testid={`quota-popover-provider-${summary.id}`}
                    class="flex shrink-0 flex-col overflow-hidden rounded-card border border-line-subtle bg-card"
                  >
                    <div class="flex items-center justify-between gap-2 border-b border-line-subtle bg-sunken px-3 py-1.5">
                      <div class="flex min-w-0 items-center gap-2">
                        <span
                          class={cn('size-1.5 shrink-0 rounded-pill', summaryDotClass(summary))}
                          aria-hidden="true"
                        />
                        <p class="text-body-strong text-fg">{summary.name}</p>
                      </div>
                      <Badge variant={summaryBadgeVariant(summary)}>
                        {summaryBadgeText(summary)}
                      </Badge>
                    </div>
                    <p class="px-3 py-2 text-body text-muted">{summary.note}</p>
                  </div>
                )}
              </For>
            </div>
          </Show>
        </PopoverBody>
        <PopoverFooter>
          <PopoverCloseButton
            as={Button}
            type="button"
            variant="ghost"
            size="sm"
            data-testid="footer-quota-open-settings"
            onClick={openSettingsFromQuota}
            class="h-6 px-2 text-body"
          >
            Settings
          </PopoverCloseButton>
          <PopoverCloseButton
            as={Button}
            type="button"
            variant="ghost"
            size="sm"
            data-testid="footer-quota-open-usage"
            onClick={openUsageInsights}
            class="h-6 px-2 text-body"
          >
            Open usage insights
          </PopoverCloseButton>
        </PopoverFooter>
      </PopoverContent>
    </PopoverRoot>
  );
}
