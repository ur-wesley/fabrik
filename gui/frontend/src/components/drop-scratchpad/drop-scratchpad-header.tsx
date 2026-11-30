import { Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';

export interface DropScratchpadHeaderProps {
  readonly count: number;
  readonly showPin: boolean;
  readonly pinned: boolean;
  readonly dropCollapsed: boolean;
  readonly isOpen: boolean;
  readonly onTogglePin: () => void;
  readonly onToggleDropCollapsed: () => void;
  readonly onToggleOpen: () => void;
}

export function DropScratchpadHeader(props: DropScratchpadHeaderProps): JSX.Element {
  const [local] = splitProps(props, [
    'count',
    'showPin',
    'pinned',
    'dropCollapsed',
    'isOpen',
    'onTogglePin',
    'onToggleDropCollapsed',
    'onToggleOpen',
  ]);

  return (
    <div class="flex shrink-0 items-center gap-1 px-2.5 py-1.5">
      <span class="i-mdi-tray-arrow-down size-4 shrink-0 text-muted" aria-hidden="true" />
      <p class="flex-1 text-label">Drop</p>
      <span class="rounded-pill bg-fg/8 px-1.5 py-0.5 text-meta font-medium text-muted tnum">
        {local.count}
      </span>
      <Show when={local.showPin}>
        <FastTip label={local.pinned ? 'Float as overlay drawer' : 'Pin sidebar'}>
          <Button
            variant="ghost"
            size="icon"
            aria-label={local.pinned ? 'Float drop drawer' : 'Pin drop sidebar'}
            onClick={local.onTogglePin}
            class="size-7"
          >
            <span
              class={cn('size-4', local.pinned ? 'i-mdi-pin-outline' : 'i-mdi-pin-off-outline')}
              aria-hidden="true"
            />
          </Button>
        </FastTip>
      </Show>
      <FastTip label={local.dropCollapsed ? 'Expand Drop section' : 'Collapse Drop section'}>
        <Button
          variant="ghost"
          size="icon"
          aria-label={local.dropCollapsed ? 'Expand Drop section' : 'Collapse Drop section'}
          onClick={local.onToggleDropCollapsed}
          class="size-7"
        >
          <span
            class={cn('size-4', local.dropCollapsed ? 'i-mdi-chevron-down' : 'i-mdi-chevron-up')}
            aria-hidden="true"
          />
        </Button>
      </FastTip>
      <FastTip label={local.isOpen ? 'Collapse sidebar' : 'Expand sidebar'}>
        <Button
          variant="ghost"
          size="icon"
          aria-label={local.isOpen ? 'Collapse drop panel' : 'Expand drop panel'}
          onClick={local.onToggleOpen}
          class="size-7"
        >
          <span
            class={cn('size-4', local.isOpen ? 'i-mdi-chevron-left' : 'i-mdi-chevron-right')}
            aria-hidden="true"
          />
        </Button>
      </FastTip>
    </div>
  );
}
