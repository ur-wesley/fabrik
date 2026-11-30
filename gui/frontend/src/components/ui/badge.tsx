import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';

export type BadgeVariant =
  | 'default'
  | 'neutral'
  | 'success'
  | 'warning'
  | 'danger'
  | 'info'
  | 'purple';

export interface BadgeProps extends JSX.HTMLAttributes<HTMLSpanElement> {
  readonly variant?: BadgeVariant;
  /** Leading dot in the badge's text colour. */
  readonly dot?: boolean;
  readonly class?: string;
  readonly children?: JSX.Element;
}

const variantStyles: Record<BadgeVariant, string> = {
  default: 'bg-fg/5 text-fg border-line',
  neutral: 'bg-fg/5 text-muted border-line',
  success: 'bg-success-bg text-success border-success/25',
  warning: 'bg-warning-bg text-warning border-warning/25',
  danger: 'bg-danger-bg text-danger border-danger/25',
  info: 'bg-accent/12 text-accent-text border-accent/25',
  purple: 'bg-purple-bg text-purple border-purple/25',
};

export function Badge(props: BadgeProps): JSX.Element {
  const [local, others] = splitProps(props, ['variant', 'dot', 'class', 'children']);

  return (
    <span
      class={cn(
        'inline-flex h-5 items-center gap-1 px-2 rounded-pill border text-xs font-medium',
        variantStyles[local.variant ?? 'default'],
        local.class,
      )}
      {...others}
    >
      <Show when={local.dot}>
        <span class="size-1.5 shrink-0 rounded-pill bg-current" aria-hidden="true" />
      </Show>
      {local.children}
    </span>
  );
}
