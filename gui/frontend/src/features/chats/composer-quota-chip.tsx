import { For, Show, createMemo, onMount, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { useAppContext } from '../../context/app-context';
import { quotaProviderIdsFor } from '../../stores/quota-provider-map';
import { useProviderQuotaHistoryStore } from '../../stores/provider-quota-history-store';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import { cn } from '../../lib/utils';
import { UsageQuotaBar } from '../workspace/usage-quota-bar';
import { selectComposerQuota, type ComposerQuotaLevel } from './composer-quota-model';

export interface ComposerQuotaChipProps {
  readonly provider: string;
  readonly model: string;
}

const DOT_CLASS: Record<ComposerQuotaLevel, string> = {
  ok: 'bg-success',
  warn: 'bg-warning',
  over: 'bg-danger',
  expired: 'bg-warning',
};

const TEXT_CLASS: Record<ComposerQuotaLevel, string> = {
  ok: 'text-muted',
  warn: 'text-warning',
  over: 'text-danger',
  expired: 'text-warning',
};

/**
 * Compact quota state for the composer footer. Reads the cached usage report only: it
 * fetches quota once per app session (when the store has none yet) and never on
 * keystrokes. Renders nothing when no quota provider matches the current route.
 */
export function ComposerQuotaChip(props: ComposerQuotaChipProps): JSX.Element {
  const usage = useProviderUsageStore();
  const history = useProviderQuotaHistoryStore();
  const [, actions] = useAppContext();

  onMount(() => {
    if (!usage.quotaLoaded() && !usage.loading()) {
      void usage.refresh(false, true);
    }
  });

  const model = createMemo(() =>
    selectComposerQuota(
      usage.report()?.quota_providers ?? [],
      quotaProviderIdsFor(props.provider, props.model),
    ),
  );

  const chipText = (): string => {
    const current = model();
    if (current === null) {
      return '';
    }
    if (current.authExpired && current.percentLeft === null) {
      return 'expired';
    }
    const left = current.percentLeft === null ? '' : ` ${current.percentLeft}%`;
    return `${current.windowLabel ?? ''}${left}`.trim();
  };

  return (
    <Show when={model()}>
      {(current) => (
        <PopoverRoot placement="top-end" gutter={8}>
          <PopoverTrigger
            aria-label={`Quota: ${chipText()}`}
            data-testid="composer-quota-chip"
            data-level={current().level}
            class={cn(
              'flex h-7 shrink-0 cursor-pointer items-center gap-1.5 rounded-control border border-transparent px-2 text-meta tabular-nums transition-colors hover:bg-panel',
              TEXT_CLASS[current().level],
            )}
          >
            <span
              class={cn('size-1.5 shrink-0 rounded-pill', DOT_CLASS[current().level])}
              aria-hidden="true"
            />
            <span>{chipText()}</span>
          </PopoverTrigger>
          <PopoverContent size="md">
            <PopoverHeader title="Quota" />
            <PopoverBody class="flex flex-col gap-3">
              <For each={current().providers}>
                {(qp) => (
                  <div class="flex flex-col gap-2">
                    <span class="text-label text-muted">{qp.name}</span>
                    <Show
                      when={(qp.windows ?? []).length > 0}
                      fallback={
                        <span class="text-meta text-muted">
                          {qp.auth_expired === true ? 'Session expired' : (qp.note ?? 'No data')}
                        </span>
                      }
                    >
                      <For each={(qp.windows ?? []).filter((w) => (w.window_seconds ?? 0) > 0)}>
                        {(window) => (
                          <UsageQuotaBar
                            window={window}
                            history={history.snapshotsFor(qp.id)}
                            stale={qp.stale === true}
                            authExpired={qp.auth_expired === true}
                          />
                        )}
                      </For>
                    </Show>
                  </div>
                )}
              </For>
              <Button
                variant="ghost"
                size="sm"
                class="self-start"
                onClick={() => actions.openSettings('usage')}
              >
                Usage insights
              </Button>
            </PopoverBody>
          </PopoverContent>
        </PopoverRoot>
      )}
    </Show>
  );
}
