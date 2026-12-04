import { Command as CommandPrimitive } from 'cmdk-solid';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import { glassSurfaceClass } from '../glass-surface';

const overlayClass = 'scrim-blur fixed inset-0 z-50';
const contentClass = glassSurfaceClass({
  class:
    'fixed left-1/2 top-[14%] z-50 w-[min(40rem,94vw)] -translate-x-1/2 overflow-hidden text-pop-fg p-0',
});

export interface CommandDialogProps {
  readonly open?: boolean;
  readonly onOpenChange?: (open: boolean) => void;
  readonly label: string;
  readonly value?: string;
  readonly onValueChange?: (value: string) => void;
  readonly shouldFilter?: boolean;
  readonly filter?: (value: string, search: string, keywords?: string[]) => number;
  readonly class?: string;
  readonly children?: JSX.Element;
}

export function CommandDialog(props: CommandDialogProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'class',
    'children',
    'open',
    'onOpenChange',
    'label',
    'value',
    'onValueChange',
  ]);

  return (
    <CommandPrimitive.Dialog
      open={local.open}
      onOpenChange={local.onOpenChange}
      label={local.label}
      value={local.value}
      onValueChange={local.onValueChange}
      overlayClassName={overlayClass}
      contentClassName={cn(contentClass, local.class)}
      {...others}
    >
      {local.children}
    </CommandPrimitive.Dialog>
  );
}
