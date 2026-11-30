import { cn } from '../../../lib/utils';

/**
 * Document-style tab strips (project tabs, terminal tabs, lattice tabs). These are
 * open/close/drag document strips rather than content switchers, so they stay out of
 * the ui/tabs variants. Compose with cn(); the close button uses DOC_TAB_CLASS.closeButton.
 */
export const DOC_TAB_CLASS = {
  root: 'group relative inline-flex h-control-lg min-w-0 shrink-0 cursor-pointer items-center gap-1.5 rounded-control px-2.5 text-body-strong transition-fast focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-accent',
  inactive: 'text-muted/85 hover:bg-fg/5 hover:text-fg',
  active: 'bg-surface text-fg shadow-xs ring-1 ring-line-subtle',
  closeButton:
    'inline-flex size-control-sm shrink-0 items-center justify-center rounded-control text-muted transition-fast hover:bg-fg/10 hover:text-fg focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-accent',
} as const;

export function docTabClass(active: boolean, extra?: string): string {
  return cn(DOC_TAB_CLASS.root, active ? DOC_TAB_CLASS.active : DOC_TAB_CLASS.inactive, extra);
}
