import { Show, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { type TooltipPlacement, Tooltip } from '../tooltip';

/**
 * Short hint for an icon or label. Empty `label` renders the children untouched.
 * `disabled` is accepted for call-site compatibility only: the hint still shows on a
 * disabled control because the trigger is a wrapper span, which keeps receiving hover.
 */
export function FastTip(props: {
  readonly label: string;
  readonly kbd?: string;
  readonly disabled?: boolean;
  readonly placement?: TooltipPlacement;
  readonly triggerClass?: string;
  readonly children: JSX.Element;
}): JSX.Element {
  return (
    <Show when={props.label !== ''} fallback={props.children}>
      <Tooltip
        content={props.label}
        shortcut={props.kbd}
        placement={props.placement}
        triggerClass={cn('inline-flex shrink-0', props.triggerClass)}
      >
        {props.children}
      </Tooltip>
    </Show>
  );
}
