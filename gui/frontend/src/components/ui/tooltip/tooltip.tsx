import { Tooltip as KobalteTooltip } from '@kobalte/core/tooltip';
import type { ComponentProps, JSX } from 'solid-js';
import { Show } from 'solid-js';
import type { HotkeyActionId } from '../../../lib/hotkey-format';
import { glassSurfaceClass, GlassSurface } from '../glass-surface';
import { Kbd } from '../kbd';
import { createTooltipControl } from './tooltip-control';
import { DEFAULT_TOOLTIP_COOLDOWN_MS, DEFAULT_TOOLTIP_OPEN_DELAY_MS } from './tooltip-timing';

/** The one initial open delay for every cold tooltip hover in the GUI. */
export const TOOLTIP_OPEN_DELAY_MS = DEFAULT_TOOLTIP_OPEN_DELAY_MS;
/** Warm cool-down window after closing; hovering another tooltip within this opens instantly. */
export const TOOLTIP_COOLDOWN_MS = DEFAULT_TOOLTIP_COOLDOWN_MS;
/** @deprecated Use `TOOLTIP_COOLDOWN_MS` (kept for compatibility). */
export const TOOLTIP_SKIP_DELAY_MS = 300;

export type TooltipPlacement = ComponentProps<typeof KobalteTooltip>['placement'];

/** Attributes accepted on a `button` trigger. */
export type TooltipTriggerAttrs = Omit<JSX.ButtonHTMLAttributes<HTMLButtonElement>, 'type'> & {
  readonly type?: 'button' | 'reset' | 'submit';
  readonly [data: `data-${string}`]: string | undefined;
};

export const TOOLTIP_CONTENT_CLASS = glassSurfaceClass({
  class: 'z-50 flex max-w-xs items-center gap-1.5 px-2 py-1 text-meta text-fg outline-hidden',
});

export interface TooltipProps {
  /** Hint text (or rich content). Wrappers skip the tooltip entirely when this is empty. */
  readonly content: JSX.Element;
  /** Raw key combo shown after the text, e.g. `Mod+K`. */
  readonly shortcut?: string;
  /** Hotkey catalog id; shown after the text using the user's effective binding. */
  readonly hotkey?: HotkeyActionId;
  readonly placement?: TooltipPlacement;
  /** Flip behavior on viewport overflow: `false` disables flipping, `true` flips opposite, or space-delimited fallbacks. */
  readonly flip?: boolean | string;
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

const FALLBACK_PLACEMENTS = {
  top: 'bottom left right',
  bottom: 'top left right',
  left: 'right top bottom',
  right: 'left top bottom',
} as const;

/**
 * Resolves Kobalte `flip` so every tooltip—including `left` and `right`—stays
 * inside the window, falling back to the opposite side and then perpendicular sides.
 */
export function resolveTooltipFlip(
  placement: TooltipPlacement | undefined,
  flip: boolean | string | undefined,
): boolean | string {
  if (flip !== undefined) {
    return flip;
  }
  const base = placement?.split('-')[0] ?? 'bottom';
  if (base === 'top' || base === 'bottom' || base === 'left' || base === 'right') {
    return FALLBACK_PLACEMENTS[base];
  }
  return true;
}

function forwardTriggerEvent<T extends HTMLElement, E extends Event>(
  handler: JSX.EventHandlerUnion<T, E> | undefined,
  event: E & { currentTarget: T; target: Element },
): void {
  if (typeof handler === 'function') {
    handler(event);
  } else if (Array.isArray(handler)) {
    handler[0](handler[1], event);
  }
}

/**
 * The single tooltip implementation. Built on Kobalte; every hover hint in the GUI
 * goes through this component (or a thin wrapper in `ui/action-tooltip`).
 */
export function Tooltip(props: TooltipProps): JSX.Element {
  const hasShortcut = (): boolean => props.shortcut !== undefined || props.hotkey !== undefined;
  const control = createTooltipControl({
    delayMs: () => props.delay ?? TOOLTIP_OPEN_DELAY_MS,
    disabled: () => props.disabled === true,
    controlledOpen: () => props.open,
    onControlledOpenChange: (next) => props.onOpenChange?.(next),
  });

  return (
    <KobalteTooltip
      openDelay={0}
      skipDelayDuration={0}
      closeDelay={0}
      gutter={6}
      overflowPadding={8}
      overlap
      flip={resolveTooltipFlip(props.placement, props.flip)}
      placement={props.placement}
      disabled={props.disabled}
      open={control.visible()}
      onOpenChange={control.handleOpenChange}
    >
      {props.triggerAs === 'button' ? (
        <KobalteTooltip.Trigger
          as="button"
          ref={props.triggerRef}
          class={props.triggerClass}
          {...props.triggerProps}
          onPointerDown={(event) => {
            control.handlePointerDown();
            forwardTriggerEvent(props.triggerProps?.onPointerDown, event);
          }}
          onPointerLeave={(event) => {
            control.handlePointerLeave();
            forwardTriggerEvent(props.triggerProps?.onPointerLeave, event);
          }}
          onFocus={(event) => {
            control.handleFocus();
            forwardTriggerEvent(props.triggerProps?.onFocus, event);
          }}
          onBlur={(event) => {
            control.handleBlur();
            forwardTriggerEvent(props.triggerProps?.onBlur, event);
          }}
        >
          {props.children}
        </KobalteTooltip.Trigger>
      ) : (
        <KobalteTooltip.Trigger
          as="span"
          ref={props.triggerRef}
          class={props.triggerClass}
          onPointerDown={() => control.handlePointerDown()}
          onPointerLeave={() => control.handlePointerLeave()}
          onFocus={() => control.handleFocus()}
          onBlur={() => control.handleBlur()}
        >
          {props.children}
        </KobalteTooltip.Trigger>
      )}
      <KobalteTooltip.Portal>
        <KobalteTooltip.Content
          as={GlassSurface}
          class="z-50 flex max-w-xs items-center gap-1.5 px-2 py-1 text-meta text-fg outline-hidden"
          style={{ 'max-width': 'min(20rem, calc(100vw - 1rem))' }}
        >
          <span class="min-w-0 break-words">{props.content}</span>
          <Show when={hasShortcut()}>
            <Kbd variant="inline" combo={props.shortcut} hotkey={props.hotkey} />
          </Show>
        </KobalteTooltip.Content>
      </KobalteTooltip.Portal>
    </KobalteTooltip>
  );
}
