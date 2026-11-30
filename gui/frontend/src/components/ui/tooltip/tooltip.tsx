import { Tooltip as KobalteTooltip } from '@kobalte/core/tooltip';
import type { ComponentProps, JSX } from 'solid-js';
import { Show } from 'solid-js';
import type { HotkeyActionId } from '../../../lib/hotkey-format';
import { Kbd } from '../kbd';

/** The one open delay for every tooltip in the GUI. */
export const TOOLTIP_OPEN_DELAY_MS = 400;
/** Moving straight from one tooltip trigger to the next opens it without the full delay. */
export const TOOLTIP_SKIP_DELAY_MS = 300;

export type TooltipPlacement = ComponentProps<typeof KobalteTooltip>['placement'];

/** Attributes accepted on a `button` trigger. */
export type TooltipTriggerAttrs = Omit<JSX.ButtonHTMLAttributes<HTMLButtonElement>, 'type'> & {
  readonly type?: 'button' | 'reset' | 'submit';
  readonly [data: `data-${string}`]: string | undefined;
};

export const TOOLTIP_CONTENT_CLASS =
  'surface-floating z-50 flex max-w-xs items-center gap-1.5 rounded-floating px-2 py-1 text-meta text-fg outline-hidden';

export interface TooltipProps {
  /** Hint text (or rich content). Wrappers skip the tooltip entirely when this is empty. */
  readonly content: JSX.Element;
  /** Raw key combo shown after the text, e.g. `Mod+K`. */
  readonly shortcut?: string;
  /** Hotkey catalog id; shown after the text using the user's effective binding. */
  readonly hotkey?: HotkeyActionId;
  readonly placement?: TooltipPlacement;
  /** When false, keeps the requested placement (e.g. side tooltips stay left/right). */
  readonly flip?: boolean;
  /** Hover-open delay; defaults to `TOOLTIP_OPEN_DELAY_MS`. */
  readonly delay?: number;
  /** Turns the tooltip off while keeping the trigger in place. */
  readonly disabled?: boolean;
  /** Controlled open state (used by truncation-gated tooltips). */
  readonly open?: boolean;
  readonly onOpenChange?: (open: boolean) => void;
  /** Trigger element. `span` wraps any child (including disabled controls); `button` makes the trigger itself the button. */
  readonly triggerAs?: 'span' | 'button';
  readonly triggerClass?: string;
  readonly triggerRef?: (el: HTMLElement) => void;
  /** Extra attributes for a `button` trigger (aria-*, type, onClick, ...). */
  readonly triggerProps?: TooltipTriggerAttrs;
  readonly children: JSX.Element;
}

/**
 * The single tooltip implementation. Built on Kobalte; every hover hint in the GUI
 * goes through this component (or a thin wrapper in `ui/action-tooltip`).
 */
function isHorizontalPlacement(placement: TooltipPlacement | undefined): boolean {
  if (placement === undefined) {
    return false;
  }
  return placement.startsWith('left') || placement.startsWith('right');
}

export function Tooltip(props: TooltipProps): JSX.Element {
  const hasShortcut = (): boolean => props.shortcut !== undefined || props.hotkey !== undefined;
  const flip = (): boolean => {
    if (props.flip !== undefined) {
      return props.flip;
    }
    return !isHorizontalPlacement(props.placement);
  };

  return (
    <KobalteTooltip
      openDelay={props.delay ?? TOOLTIP_OPEN_DELAY_MS}
      skipDelayDuration={TOOLTIP_SKIP_DELAY_MS}
      closeDelay={0}
      gutter={6}
      flip={flip()}
      placement={props.placement}
      disabled={props.disabled}
      open={props.open}
      onOpenChange={props.onOpenChange}
    >
      {props.triggerAs === 'button' ? (
        <KobalteTooltip.Trigger
          as="button"
          ref={props.triggerRef}
          class={props.triggerClass}
          {...props.triggerProps}
        >
          {props.children}
        </KobalteTooltip.Trigger>
      ) : (
        <KobalteTooltip.Trigger as="span" ref={props.triggerRef} class={props.triggerClass}>
          {props.children}
        </KobalteTooltip.Trigger>
      )}
      <KobalteTooltip.Portal>
        <KobalteTooltip.Content class={TOOLTIP_CONTENT_CLASS}>
          <span class="min-w-0 break-words">{props.content}</span>
          <Show when={hasShortcut()}>
            <Kbd variant="inline" combo={props.shortcut} hotkey={props.hotkey} />
          </Show>
        </KobalteTooltip.Content>
      </KobalteTooltip.Portal>
    </KobalteTooltip>
  );
}
