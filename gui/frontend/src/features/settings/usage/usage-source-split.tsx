import { For, Show, type JSX } from 'solid-js';
import { EmptyState } from '../../../components/ui/empty-state';
import { SectionLabel } from '../../../components/ui/section-label';
import type { ProviderShare } from './usage-breakdown-math';
import { formatCompactNumber, formatRatioPercent } from './usage-format';

export interface UsageSourceSplitProps {
  readonly shares: readonly ProviderShare[];
}

/**
 * Per provider split of tokens between chat threads and queued Fabrik jobs. Each bar is a
 * thin 100% segmented bar with no text inside; the labels beside it carry the numbers.
 */
export function UsageSourceSplit(props: UsageSourceSplitProps): JSX.Element {
  return (
    <div class="flex flex-col gap-3" data-testid="usage-fabrik-share">
      <SectionLabel as="h3">Fabrik share</SectionLabel>
      <Show
        when={props.shares.length > 0}
        fallback={
          <EmptyState
            variant="compact"
            icon="i-mdi-chart-donut"
            title="No chat or queue usage in this range"
          />
        }
      >
        <div class="surface-card flex flex-col gap-4 rounded-card px-4 py-3">
          <div class="flex flex-wrap items-center gap-4 text-meta text-muted">
            <span class="flex items-center gap-1.5">
              <span class="size-2 rounded-pill bg-accent" aria-hidden="true" />
              Chat threads
            </span>
            <span class="flex items-center gap-1.5">
              <span class="size-2 rounded-pill bg-fg/35" aria-hidden="true" />
              Queued jobs
            </span>
          </div>
          <For each={props.shares}>
            {(share) => (
              <div class="flex flex-col gap-1.5" data-testid={`usage-share-${share.provider}`}>
                <div class="flex flex-wrap items-baseline justify-between gap-2">
                  <p class="text-body-strong text-fg">{share.label}</p>
                  <p class="text-meta tabular-nums text-muted">
                    Queue jobs: {formatCompactNumber(share.queueJobs)}
                  </p>
                </div>
                <div
                  role="img"
                  aria-label={`${share.label}: ${formatRatioPercent(share.chatShare)} chat, ${formatRatioPercent(share.queueShare)} queue`}
                  class="flex h-2 w-full gap-0.5 overflow-hidden rounded-pill bg-fg/6"
                >
                  <Show when={share.chatShare > 0}>
                    <span
                      class="h-full rounded-pill bg-accent"
                      style={{ width: `${share.chatShare * 100}%` }}
                    />
                  </Show>
                  <Show when={share.queueShare > 0}>
                    <span
                      class="h-full rounded-pill bg-fg/35"
                      style={{ width: `${share.queueShare * 100}%` }}
                    />
                  </Show>
                </div>
                <p class="text-meta tabular-nums text-muted">
                  <span class="text-fg">Chat {formatRatioPercent(share.chatShare)}</span>
                  {' · '}
                  {formatCompactNumber(share.chatTokens)} tokens
                  {' · '}
                  <span class="text-fg">Queue {formatRatioPercent(share.queueShare)}</span>
                  {' · '}
                  {formatCompactNumber(share.queueTokens)} tokens
                </p>
              </div>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
