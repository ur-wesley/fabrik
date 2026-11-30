import { Show, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { TruncateTooltip } from './action-tooltip';
import { Button } from './button';

export type ErrorFallbackVariant = 'panel' | 'compact';

export interface ErrorFallbackProps {
  readonly title: string;
  readonly message: string;
  readonly details?: string;
  readonly variant?: ErrorFallbackVariant;
  readonly copied?: boolean;
  readonly onCopy?: () => void;
  readonly onRetry?: () => void;
  readonly onDismiss?: () => void;
  readonly dismissLabel?: string;
  readonly class?: string;
}

export function ErrorFallback(props: ErrorFallbackProps): JSX.Element {
  const [local] = splitProps(props, [
    'title',
    'message',
    'details',
    'variant',
    'copied',
    'onCopy',
    'onRetry',
    'onDismiss',
    'dismissLabel',
    'class',
  ]);
  const [localCopied, setLocalCopied] = createSignal(false);
  const [detailsOpen, setDetailsOpen] = createSignal(false);
  let copyResetTimer: ReturnType<typeof setTimeout> | undefined;

  onCleanup(() => {
    if (copyResetTimer !== undefined) {
      clearTimeout(copyResetTimer);
    }
  });

  const variant = (): ErrorFallbackVariant => local.variant ?? 'panel';
  const isCopied = (): boolean => local.copied ?? localCopied();
  const detailText = (): string => {
    const raw = local.details ?? local.message;
    return raw.trim() !== '' ? raw : local.message;
  };

  const handleCopy = (): void => {
    if (local.onCopy !== undefined) {
      local.onCopy();
      return;
    }
    const clip = typeof navigator !== 'undefined' ? navigator.clipboard : undefined;
    if (clip?.writeText === undefined) {
      return;
    }
    void clip
      .writeText(detailText())
      .then(() => {
        setLocalCopied(true);
        if (copyResetTimer !== undefined) {
          clearTimeout(copyResetTimer);
        }
        copyResetTimer = setTimeout(() => setLocalCopied(false), 1500);
      })
      .catch(() => {});
  };

  return (
    <Show
      when={variant() === 'compact'}
      fallback={
        <div
          role="alert"
          class={cn(
            'flex min-h-0 min-w-0 flex-1 items-center justify-center overflow-auto bg-base p-4 text-fg select-text',
            local.class,
          )}
        >
          <div class="flex max-h-full w-full max-w-xl flex-col gap-3 rounded-card border border-card-line bg-card p-4">
            <div class="flex items-start justify-between gap-3">
              <div class="flex min-w-0 items-start gap-2.5">
                <span
                  class="i-mdi-alert-circle-outline mt-0.5 size-5 shrink-0 text-danger"
                  aria-hidden="true"
                />
                <div class="min-w-0">
                  <h2 class="text-sm font-semibold text-fg">{local.title}</h2>
                  <p class="mt-0.5 break-words text-xs text-muted">{local.message}</p>
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                <Button variant="secondary" size="sm" onClick={handleCopy}>
                  {isCopied() ? 'Copied' : 'Copy'}
                </Button>
                <Show when={local.onRetry !== undefined}>
                  <Button variant="primary" size="sm" onClick={() => local.onRetry?.()}>
                    Retry
                  </Button>
                </Show>
                <Show when={local.onDismiss !== undefined}>
                  <Button variant="ghost" size="sm" onClick={() => local.onDismiss?.()}>
                    {local.dismissLabel ?? 'Close'}
                  </Button>
                </Show>
              </div>
            </div>

            <div class="flex items-center justify-between border-t border-line pt-2">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setDetailsOpen((prev) => !prev)}
                class="h-6 px-1.5 text-xs text-muted"
              >
                <span
                  class={cn(detailsOpen() ? 'i-mdi-chevron-up' : 'i-mdi-chevron-down', 'size-3.5')}
                  aria-hidden="true"
                />
                <span>{detailsOpen() ? 'Hide details' : 'Show details'}</span>
              </Button>
            </div>

            <Show when={detailsOpen()}>
              <pre class="max-h-64 overflow-auto rounded-control border border-line bg-base p-2.5 text-code whitespace-pre-wrap break-words text-danger">
                {detailText()}
              </pre>
            </Show>
          </div>
        </div>
      }
    >
      <div
        role="alert"
        class={cn(
          'flex min-w-0 items-center justify-between gap-2 rounded-control border border-line bg-danger-bg px-2.5 py-1 text-xs text-fg select-text',
          local.class,
        )}
      >
        <div class="flex min-w-0 items-center gap-1.5">
          <span
            class="i-mdi-alert-circle-outline size-3.5 shrink-0 text-danger"
            aria-hidden="true"
          />
          <span class="shrink-0 font-medium">{local.title}:</span>
          <TruncateTooltip title={local.message} triggerClass="min-w-0 truncate text-muted">
            {local.message}
          </TruncateTooltip>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <Button variant="ghost" size="sm" onClick={handleCopy} class="h-6 px-1.5 text-xs text-fg">
            {isCopied() ? 'Copied' : 'Copy'}
          </Button>
          <Show when={local.onRetry !== undefined}>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => local.onRetry?.()}
              class="h-6 px-1.5 text-xs"
            >
              Retry
            </Button>
          </Show>
          <Show when={local.onDismiss !== undefined}>
            <Button
              variant="ghost"
              size="icon"
              aria-label={local.dismissLabel ?? 'Dismiss'}
              onClick={() => local.onDismiss?.()}
              class="size-6 text-muted hover:text-fg"
            >
              <span class="i-mdi-close size-3.5" aria-hidden="true" />
            </Button>
          </Show>
        </div>
      </div>
    </Show>
  );
}
