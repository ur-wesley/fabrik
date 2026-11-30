import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';

export type PaneHeaderVariant = 'default' | 'toolbar';
export type PaneHeaderDivider = 'line' | 'subtle' | 'none';

export interface PaneHeaderProps extends Omit<JSX.HTMLAttributes<HTMLDivElement>, 'title'> {
  /** Icon or control placed before the title. */
  readonly leading?: JSX.Element;
  readonly title?: JSX.Element;
  readonly subtitle?: JSX.Element;
  /** Right-aligned slot (icon buttons, menus). */
  readonly actions?: JSX.Element;
  /** `default`: fixed pane-header height. `toolbar`: min height, wraps for tool rows. */
  readonly variant?: PaneHeaderVariant;
  /** Bottom separator weight: `line` (default), `subtle`, or `none`. */
  readonly divider?: PaneHeaderDivider;
  readonly class?: string;
  /** Custom content rendered between the title and the actions (tabs, search, filters). */
  readonly children?: JSX.Element;
}

const VARIANT_CLASS: Record<PaneHeaderVariant, string> = {
  default: 'h-pane-header gap-1.5 px-2.5',
  toolbar: 'min-h-pane-header flex-wrap gap-2 px-3 py-1',
};

const DIVIDER_CLASS: Record<PaneHeaderDivider, string> = {
  line: 'border-b border-line',
  subtle: 'border-b border-line-subtle',
  none: '',
};

/**
 * Shared top row for panes, panels and docked sheets. Background is transparent;
 * the host pane supplies its own surface. Extra attributes (test ids, role, aria)
 * pass through to the root element.
 */
export function PaneHeader(props: PaneHeaderProps): JSX.Element {
  const [local, rest] = splitProps(props, [
    'leading',
    'title',
    'subtitle',
    'actions',
    'variant',
    'divider',
    'class',
    'children',
  ]);
  const variant = (): PaneHeaderVariant => local.variant ?? 'default';
  const divider = (): PaneHeaderDivider => local.divider ?? 'line';

  return (
    <div
      {...rest}
      class={cn(
        'flex shrink-0 items-center',
        DIVIDER_CLASS[divider()],
        VARIANT_CLASS[variant()],
        local.class,
      )}
    >
      <Show when={local.leading}>
        {(leading) => <span class="flex shrink-0 items-center">{leading()}</span>}
      </Show>
      <Show when={local.title}>
        {(title) => <span class="min-w-0 truncate text-title text-fg">{title()}</span>}
      </Show>
      <Show when={local.subtitle}>
        {(subtitle) => <span class="min-w-0 truncate text-meta text-muted">{subtitle()}</span>}
      </Show>
      {local.children}
      <Show when={local.actions}>
        {(actions) => <div class="ml-auto flex shrink-0 items-center gap-1">{actions()}</div>}
      </Show>
    </div>
  );
}
