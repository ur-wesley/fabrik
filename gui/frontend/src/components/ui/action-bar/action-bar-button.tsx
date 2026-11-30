import { Show, splitProps, type JSX } from 'solid-js';
import type { HotkeyActionId } from '../../../lib/hotkey-format';
import { cn } from '../../../lib/utils';
import { Button, splitLayoutClasses, type ButtonVariant } from '../button';
import { Spinner } from '../spinner';
import { Tooltip } from '../tooltip';
import { useActionBarContext } from './action-bar-context';
import type { ActionBarCollapseLabel, ActionBarDensity } from './action-bar-types';

export interface ActionBarButtonProps {
  readonly label: string;
  readonly tooltip?: string;
  readonly shortcut?: string;
  readonly hotkey?: HotkeyActionId;
  readonly icon?: string;
  readonly iconClass?: string;
  readonly badge?: JSX.Element | string | number;
  readonly variant?: ButtonVariant;
  readonly active?: boolean;
  readonly disabled?: boolean;
  readonly loading?: boolean;
  readonly collapseLabel?: ActionBarCollapseLabel;
  readonly size?: ActionBarDensity;
  readonly class?: string;
  readonly onClick?: JSX.EventHandlerUnion<HTMLElement, MouseEvent>;
  readonly 'aria-label'?: string;
  readonly 'aria-controls'?: string;
  readonly 'aria-expanded'?: boolean;
  readonly 'data-testid'?: string;
}

function sizeClassFor(density: ActionBarDensity, iconOnly: boolean): string {
  if (density === 'sm') {
    return iconOnly ? 'size-control-sm px-0 gap-1 text-meta' : 'h-control-sm px-2 gap-1 text-meta';
  }
  return iconOnly
    ? 'size-control-md px-0 gap-1.5 text-meta'
    : 'h-control-md px-2.5 gap-1.5 text-meta';
}

function iconSizeClass(density: ActionBarDensity): string {
  return density === 'sm' ? 'size-3.5 shrink-0' : 'size-4 shrink-0';
}

function stateClassFor(
  variant: ButtonVariant,
  active: boolean | undefined,
  attached: boolean,
): string {
  if (!attached) {
    if (active !== true || variant === 'primary' || variant === 'danger') {
      return '';
    }
    return 'border-accent/40 bg-accent/14 text-accent-text hover:bg-accent/20 hover:border-accent/55';
  }
  const base = 'rounded-none border-0 shadow-none focus-visible:ring-inset';
  if (variant === 'primary') {
    return cn(base, 'bg-btn-primary text-btn-primary-fg hover:bg-btn-primary-hover');
  }
  if (variant === 'danger') {
    return cn(base, 'bg-transparent text-danger hover:bg-danger/12 active:bg-danger/18');
  }
  if (active === true) {
    return cn(base, 'bg-accent/14 text-accent-text hover:bg-accent/20');
  }
  return cn(base, 'bg-transparent hover:bg-fg/8 active:bg-fg/12');
}

/**
 * Unified button for ActionBar rows. Automatically matches parent density,
 * collapses labels to icons when the container narrows (keeping `sr-only` text
 * and tooltips), and flattens borders inside attached ActionBarGroups.
 */
export function ActionBarButton(props: ActionBarButtonProps): JSX.Element {
  const ctx = useActionBarContext();
  const [local] = splitProps(props, [
    'label',
    'tooltip',
    'shortcut',
    'hotkey',
    'icon',
    'iconClass',
    'badge',
    'variant',
    'active',
    'disabled',
    'loading',
    'collapseLabel',
    'size',
    'class',
    'onClick',
    'aria-label',
    'aria-controls',
    'aria-expanded',
    'data-testid',
  ]);

  const variant = (): ButtonVariant => local.variant ?? 'outline';
  const density = (): ActionBarDensity => local.size ?? ctx.density();
  const attached = (): boolean => ctx.inAttachedGroup();
  const isActive = (): boolean | undefined =>
    local.active === undefined ? undefined : local.active;
  const hasVisualIcon = (): boolean => local.icon !== undefined || local.loading === true;

  const collapseMode = (): ActionBarCollapseLabel =>
    local.collapseLabel ?? (hasVisualIcon() && variant() !== 'primary' ? 'auto' : 'never');

  const labelCollapsed = (): boolean => {
    if (!hasVisualIcon()) {
      return false;
    }
    const mode = collapseMode();
    return mode === 'always' || (mode === 'auto' && ctx.compact());
  };

  const iconOnlyBox = (): boolean => labelCollapsed() && local.badge === undefined;

  const tipText = (): string => local.tooltip ?? (labelCollapsed() ? local.label : '');

  const ariaLabel = (): string | undefined =>
    local['aria-label'] ?? (labelCollapsed() ? local.label : undefined);

  const layoutSplit = (): { layout: string; rest: string } => splitLayoutClasses(local.class);

  const buttonElement = (): JSX.Element => (
    <Button
      type="button"
      variant={variant()}
      disabled={local.disabled}
      aria-label={ariaLabel()}
      aria-pressed={isActive()}
      aria-controls={local['aria-controls']}
      aria-expanded={local['aria-expanded']}
      data-testid={local['data-testid']}
      onClick={local.onClick}
      class={cn(
        'shrink-0 whitespace-nowrap',
        sizeClassFor(density(), iconOnlyBox()),
        stateClassFor(variant(), local.active, attached()),
        layoutSplit().rest,
      )}
    >
      <Show
        when={local.loading === true}
        fallback={
          <Show when={local.icon !== undefined}>
            <span
              class={cn(local.icon, iconSizeClass(density()), local.iconClass)}
              aria-hidden="true"
            />
          </Show>
        }
      >
        <Spinner size={density() === 'sm' ? 'xs' : 'sm'} />
      </Show>
      <span class={labelCollapsed() ? 'sr-only' : 'truncate'}>{local.label}</span>
      <Show when={local.badge !== undefined}>{local.badge}</Show>
    </Button>
  );

  return (
    <>
      {tipText() !== '' ? (
        <Tooltip
          content={tipText()}
          shortcut={local.shortcut}
          hotkey={local.hotkey}
          triggerAs="span"
          triggerClass={cn('inline-flex shrink-0', layoutSplit().layout)}
        >
          {buttonElement()}
        </Tooltip>
      ) : (
        buttonElement()
      )}
    </>
  );
}
