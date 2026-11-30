import { Show, type JSX } from 'solid-js';
import { Tooltip, type TooltipPlacement } from '../tooltip';

/** Always-on hint for a text element (wraps `Tooltip`; use `TruncateTooltip` to gate on truncation). */
export function TruncateTip(props: {
  readonly title: string;
  readonly triggerClass: string;
  readonly placement?: TooltipPlacement;
  readonly children: JSX.Element;
}): JSX.Element {
  return (
    <Show when={props.title !== ''} fallback={props.children}>
      <Tooltip content={props.title} placement={props.placement} triggerClass={props.triggerClass}>
        {props.children}
      </Tooltip>
    </Show>
  );
}
