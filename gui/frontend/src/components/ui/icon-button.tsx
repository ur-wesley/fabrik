import { type JSX, Show, splitProps } from 'solid-js';
import type { HotkeyActionId } from '../../lib/hotkey-format';
import { cn } from '../../lib/utils';
import { useActionBarContext } from './action-bar/action-bar-context';
import { type TooltipPlacement, type TooltipTriggerAttrs, Tooltip } from './tooltip';

export type IconButtonSize = 'sm' | 'md';
export type IconButtonVariant = 'ghost' | 'toolbar' | 'danger';

export interface IconButtonProps extends Omit<
  JSX.ButtonHTMLAttributes<HTMLButtonElement>,
  'children'
> {
  /** Iconify class, e.g. `i-mdi-close`. Rendered as an `aria-hidden` glyph. */
  readonly icon?: string;
  /** Required: becomes `aria-label` and the tooltip text. */
  readonly label: string;
  /** Raw key combo shown in the tooltip, e.g. `Mod+K`. */
  readonly shortcut?: string;
  /** Hotkey catalog id shown in the tooltip with the user's effective binding. */
  readonly hotkey?: HotkeyActionId;
  readonly size?: IconButtonSize;
  readonly variant?: IconButtonVariant;
  /** Pressed state for toggles: sets `aria-pressed`; `toolbar` also shows the accent wash. */
  readonly active?: boolean;
  /** Set to false for no tooltip (the `aria-label` stays). */
  readonly tooltip?: boolean;
  readonly placement?: TooltipPlacement;
  /**
   * Extra classes. A caller `size-*` class replaces the default size token, because
   * tailwind-merge cannot dedupe the custom `size-control-*` tokens against it.
   */
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLButtonElement | ((el: HTMLButtonElement) => void);
}

const sizeClasses: Record<IconButtonSize, string> = {
  sm: 'size-control-sm',
  md: 'size-control-md',
};

const iconSizeClasses: Record<IconButtonSize, string> = {
  sm: 'size-3.5',
  md: 'size-4',
};

const variantClasses: Record<IconButtonVariant, string> = {
  ghost: 'text-muted hover:bg-fg/8 hover:text-fg',
  toolbar: 'text-muted hover:bg-fg/8 hover:text-fg',
  danger: 'text-danger hover:bg-danger/12',
};

const BASE_CLASS =
  'inline-flex items-center justify-center rounded-control transition-fast cursor-pointer select-none disabled:cursor-not-allowed disabled:opacity-45';

/** Icon-only button with a required label (aria-label + tooltip). One primitive for every icon action. */
export function IconButton(props: IconButtonProps): JSX.Element {
  const actionBarCtx = useActionBarContext();
  const [local, others] = splitProps(props, [
    'icon',
    'label',
    'shortcut',
    'hotkey',
    'size',
    'variant',
    'active',
    'tooltip',
    'placement',
    'class',
    'children',
    'ref',
    'disabled',
  ]);

  const attached = (): boolean => actionBarCtx.inAttachedGroup();
  const size = (): IconButtonSize => local.size ?? (attached() ? actionBarCtx.density() : 'md');
  const callerSetsSize = (): boolean => /(?:^|\s)size-/.test(local.class ?? '');
  const tipOn = (): boolean => local.tooltip !== false && local.label !== '';

  const buttonClass = (): string =>
    cn(
      BASE_CLASS,
      callerSetsSize() ? undefined : sizeClasses[size()],
      variantClasses[local.variant ?? 'ghost'],
      local.variant === 'toolbar' && local.active === true && 'bg-accent/14 text-accent-text',
      attached() && 'rounded-none focus-visible:ring-inset',
      local.class,
    );

  const content = (): JSX.Element => (
    <>
      <Show when={local.icon !== undefined}>
        <span class={cn(local.icon, iconSizeClasses[size()], 'shrink-0')} aria-hidden="true" />
      </Show>
      {local.children}
    </>
  );

  const forwardRef = (el: HTMLButtonElement): void => {
    if (typeof local.ref === 'function') {
      local.ref(el);
    }
  };
  const setTriggerRef = (el: HTMLElement): void => {
    if (el instanceof HTMLButtonElement) {
      forwardRef(el);
    }
  };

  const plainButton = (): JSX.Element => (
    <button
      type="button"
      aria-label={local.label}
      aria-pressed={local.active}
      class={buttonClass()}
      disabled={local.disabled}
      ref={(el) => forwardRef(el)}
      {...others}
    >
      {content()}
    </button>
  );

  // Enabled: the button itself is the tooltip trigger (keeps focus and hover on the button).
  // Disabled: a wrapper span is the trigger, because disabled buttons swallow mouse events.
  const tooltipTriggerProps = (): TooltipTriggerAttrs => {
    const { type, ...rest } = others;
    return {
      'aria-label': local.label,
      'aria-pressed': local.active,
      ...rest,
      type: type === 'reset' || type === 'submit' ? type : 'button',
    };
  };

  return (
    <Show when={tipOn()} fallback={plainButton()}>
      <Show
        when={local.disabled !== true}
        fallback={
          <Tooltip
            content={local.label}
            shortcut={local.shortcut}
            hotkey={local.hotkey}
            placement={local.placement}
            triggerAs="span"
          >
            {plainButton()}
          </Tooltip>
        }
      >
        <Tooltip
          content={local.label}
          shortcut={local.shortcut}
          hotkey={local.hotkey}
          placement={local.placement}
          triggerAs="button"
          triggerClass={buttonClass()}
          triggerRef={setTriggerRef}
          triggerProps={tooltipTriggerProps()}
        >
          {content()}
        </Tooltip>
      </Show>
    </Show>
  );
}
