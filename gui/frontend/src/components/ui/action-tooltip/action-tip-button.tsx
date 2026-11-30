import type { JSX } from 'solid-js';
import { IconButton } from '../icon-button';
import type { TooltipPlacement } from '../tooltip';

export interface ActionTipButtonProps {
  readonly id?: string;
  /** Tooltip text. An empty string turns the tooltip off. */
  readonly label: string;
  readonly kbd?: string;
  readonly ariaLabel: string;
  readonly disabled?: boolean;
  readonly placement?: TooltipPlacement;
  readonly ariaPressed?: boolean;
  readonly ariaExpanded?: boolean;
  readonly ariaControls?: string;
  readonly ariaHasPopup?: JSX.AriaAttributes['aria-haspopup'];
  readonly 'data-testid'?: string;
  readonly onClick?: JSX.EventHandlerUnion<HTMLButtonElement, MouseEvent>;
  readonly onMouseDown?: JSX.EventHandlerUnion<HTMLButtonElement, MouseEvent>;
  readonly onPointerDown?: JSX.EventHandlerUnion<HTMLButtonElement, PointerEvent>;
  readonly onBlur?: JSX.EventHandlerUnion<HTMLButtonElement, FocusEvent>;
  readonly onKeyDown?: JSX.EventHandlerUnion<HTMLButtonElement, KeyboardEvent>;
  readonly class?: string;
  readonly style?: JSX.CSSProperties | string;
  readonly children: JSX.Element;
}

/**
 * Thin wrapper over `IconButton` that keeps the older call-site API: `label` is the tooltip
 * text, `ariaLabel` is the accessible name, `kbd` is the shortcut hint.
 */
export function ActionTipButton(props: Readonly<ActionTipButtonProps>): JSX.Element {
  return (
    <IconButton
      id={props.id}
      label={props.label}
      tooltip={props.label !== ''}
      shortcut={props.kbd}
      placement={props.placement}
      disabled={props.disabled}
      active={props.ariaPressed}
      aria-label={props.ariaLabel}
      aria-expanded={props.ariaExpanded}
      aria-controls={props.ariaControls}
      aria-haspopup={props.ariaHasPopup}
      data-testid={props['data-testid']}
      onClick={props.onClick}
      onMouseDown={props.onMouseDown}
      onPointerDown={props.onPointerDown}
      onBlur={props.onBlur}
      onKeyDown={props.onKeyDown}
      class={props.class}
      style={props.style}
    >
      {props.children}
    </IconButton>
  );
}
