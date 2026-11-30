import { createSignal, Show, type JSX } from 'solid-js';
import { type TooltipPlacement, Tooltip } from '../tooltip';

function isElementTruncated(el: HTMLElement | undefined): boolean {
  if (el === undefined) {
    return false;
  }
  if (el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1) {
    return true;
  }
  const child = el.firstElementChild;
  return (
    child instanceof HTMLElement &&
    (child.scrollWidth > child.clientWidth + 1 || child.scrollHeight > child.clientHeight + 1)
  );
}

/** Shows the full text on hover only when the trigger is actually truncated. */
export function TruncateTooltip(props: {
  readonly title: string;
  readonly triggerClass?: string;
  readonly placement?: TooltipPlacement;
  readonly children: JSX.Element;
}): JSX.Element {
  const [open, setOpen] = createSignal(false);
  const [triggerEl, setTriggerEl] = createSignal<HTMLElement | undefined>(undefined);

  const handleOpenChange = (next: boolean): void => {
    if (!next) {
      setOpen(false);
      return;
    }
    if (isElementTruncated(triggerEl())) {
      setOpen(true);
    }
  };

  return (
    <Show when={props.title !== ''} fallback={props.children}>
      <Tooltip
        content={props.title}
        open={open()}
        onOpenChange={handleOpenChange}
        placement={props.placement}
        triggerClass={props.triggerClass}
        triggerRef={setTriggerEl}
      >
        {props.children}
      </Tooltip>
    </Show>
  );
}
