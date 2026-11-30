import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';

export type EmptyStateVariant = 'default' | 'compact';

export interface EmptyStateProps {
  /** Iconify class, e.g. `i-mdi-inbox-outline`. Decorative only. */
  readonly icon?: string;
  readonly title: JSX.Element;
  readonly hint?: JSX.Element;
  /** Optional call to action, typically a Button. */
  readonly action?: JSX.Element;
  readonly variant?: EmptyStateVariant;
  readonly class?: string;
}

const rootClasses: Record<EmptyStateVariant, string> = {
  default: 'flex flex-col items-center justify-center gap-2 px-6 py-10 text-center',
  compact: 'flex items-center gap-2 px-3 py-2 text-meta',
};

export function EmptyState(props: EmptyStateProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'icon',
    'title',
    'hint',
    'action',
    'variant',
    'class',
  ]);
  const variant = (): EmptyStateVariant => local.variant ?? 'default';

  return (
    <div class={cn(rootClasses[variant()], local.class)} {...others}>
      <Show when={local.icon}>
        {(icon) =>
          variant() === 'default' ? (
            <span class="flex size-10 shrink-0 items-center justify-center rounded-pill bg-fg/6">
              <span class={cn(icon(), 'size-5 text-muted')} aria-hidden="true" />
            </span>
          ) : (
            <span class={cn(icon(), 'size-4 shrink-0 text-muted')} aria-hidden="true" />
          )
        }
      </Show>
      <Show when={variant() === 'default'} fallback={<span>{local.title}</span>}>
        <p class="m-0 text-title text-fg">{local.title}</p>
      </Show>
      <Show when={local.hint}>
        {(hint) =>
          variant() === 'default' ? (
            <p class="m-0 max-w-sm text-meta text-muted">{hint()}</p>
          ) : (
            <span class="text-muted">{hint()}</span>
          )
        }
      </Show>
      <Show when={local.action}>
        <div class="mt-1 flex items-center justify-center gap-2">{local.action}</div>
      </Show>
    </div>
  );
}
