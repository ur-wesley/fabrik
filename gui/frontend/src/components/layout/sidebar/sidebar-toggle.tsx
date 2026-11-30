import { splitProps, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { IconButton } from '../../ui/icon-button';

export type SidebarSide = 'left' | 'right';

export interface SidebarToggleProps {
  readonly collapsed: boolean;
  readonly onToggle?: () => void;
  readonly side: SidebarSide;
  readonly paneId?: string;
  readonly expandLabel: string;
  readonly collapseLabel: string;
  readonly shortcut?: string;
  readonly variant?: 'rail' | 'header';
  readonly class?: string;
}

const RAIL_TOGGLE_CLASS =
  'inline-flex size-8 cursor-pointer items-center justify-center rounded-control border border-transparent bg-transparent p-0 font-medium text-muted outline-hidden transition-colors hover:bg-panel hover:text-fg focus-visible:ring-2 focus-visible:ring-accent';

const HEADER_TOGGLE_CLASS =
  'inline-flex size-7 cursor-pointer items-center justify-center rounded-control border border-transparent bg-transparent p-0 font-medium text-muted outline-hidden transition-colors hover:bg-panel hover:text-fg focus-visible:ring-2 focus-visible:ring-accent';

export function SidebarToggle(props: SidebarToggleProps): JSX.Element {
  const [local] = splitProps(props, [
    'collapsed',
    'onToggle',
    'side',
    'paneId',
    'expandLabel',
    'collapseLabel',
    'shortcut',
    'variant',
    'class',
  ]);
  const expanded = (): boolean => !local.collapsed;
  const label = (): string => (local.collapsed ? local.expandLabel : local.collapseLabel);
  const icon = (): string => {
    if (local.side === 'left') {
      return local.collapsed ? 'i-mdi-chevron-right size-4' : 'i-mdi-chevron-left size-4';
    }
    return local.collapsed ? 'i-mdi-chevron-left size-4' : 'i-mdi-chevron-right size-4';
  };
  return (
    <IconButton
      size="sm"
      label={label()}
      shortcut={local.shortcut}
      aria-label={label()}
      aria-expanded={expanded()}
      aria-controls={local.paneId}
      onClick={() => local.onToggle?.()}
      class={cn(local.variant === 'rail' ? RAIL_TOGGLE_CLASS : HEADER_TOGGLE_CLASS, local.class)}
    >
      <span class={icon()} aria-hidden="true" />
    </IconButton>
  );
}
