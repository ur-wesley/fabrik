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
  default: 'bg-fg/[0.06] text-fg ring-1 ring-inset ring-fg/10',
  neutral: 'bg-fg/[0.06] text-muted ring-1 ring-inset ring-fg/10',
  success: 'bg-success/10 text-success ring-1 ring-inset ring-success/20',
  warning: 'bg-warning/10 text-warning ring-1 ring-inset ring-warning/20',
  danger: 'bg-danger/10 text-danger ring-1 ring-inset ring-danger/20',
  info: 'bg-accent/10 text-accent-text ring-1 ring-inset ring-accent/20',
  purple: 'bg-purple/10 text-purple ring-1 ring-inset ring-purple/20',
};

export function Badge(props: BadgeProps): JSX.Element {
  const [local, others] = splitProps(props, ['variant', 'dot', 'class', 'children']);

  return (
    <span
      class={cn(
        // guard-allow no-tiny-text: premium badge spec mandates 11px label text
        'inline-flex h-5 items-center gap-1 px-1.5 rounded-control whitespace-nowrap select-none tabular-nums text-[11px] leading-none font-medium tracking-[0.01em]',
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
