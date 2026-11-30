import { Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { SidebarToggle, type SidebarSide } from './sidebar-toggle';

export interface SidebarRailProps {
  readonly side: SidebarSide;
  readonly paneId?: string;
  readonly expandLabel?: string;
  readonly collapseLabel?: string;
  readonly shortcut?: string;
  readonly onToggle?: () => void;
  readonly railIcon?: string;
  readonly railActions?: JSX.Element;
  readonly widthPx?: number;
  readonly ariaLabel?: string;
  readonly 'data-testid'?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
}

export function SidebarRail(props: SidebarRailProps): JSX.Element {
  const [local] = splitProps(props, [
    'side',
    'paneId',
    'expandLabel',
    'collapseLabel',
    'shortcut',
    'onToggle',
    'railIcon',
    'railActions',
    'widthPx',
    'ariaLabel',
    'data-testid',
    'class',
    'children',
  ]);

  const widthStyle = (): JSX.CSSProperties | undefined =>
    local.widthPx !== undefined ? { width: `${local.widthPx}px` } : undefined;

  return (
    <div
      data-testid={local['data-testid']}
      aria-label={local.ariaLabel}
      style={widthStyle()}
      class={cn(
        'flex h-full min-h-0 flex-col items-stretch gap-1 overflow-hidden border-line-subtle bg-base px-1 py-2',
        local.widthPx === undefined ? 'w-10' : '',
        local.side === 'left' ? 'border-r' : 'border-l',
        local.class,
      )}
    >
      <Show
        when={local.children}
        fallback={
          <>
            <Show when={local.expandLabel !== undefined && local.collapseLabel !== undefined}>
              <SidebarToggle
                collapsed
                side={local.side}
                paneId={local.paneId}
                expandLabel={local.expandLabel ?? 'Expand sidebar'}
                collapseLabel={local.collapseLabel ?? 'Collapse sidebar'}
                shortcut={local.shortcut}
                variant="rail"
                onToggle={local.onToggle}
              />
            </Show>
            {local.railActions}
            <Show when={local.railIcon !== undefined && local.railIcon !== ''}>
              <span
                class={cn(local.railIcon, 'size-4 self-center text-muted')}
                aria-hidden="true"
              />
            </Show>
          </>
        }
      >
        {local.children}
      </Show>
    </div>
  );
}
