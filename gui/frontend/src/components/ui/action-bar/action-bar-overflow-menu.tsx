import { For, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { FastTip } from '../action-tooltip';
import {
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../dropdown-menu';
import { useActionBarContext } from './action-bar-context';
import type { ActionBarDensity, ActionBarItem } from './action-bar-types';

export interface ActionBarOverflowMenuProps {
  readonly items: readonly ActionBarItem[];
  readonly density: ActionBarDensity;
  readonly label: string;
  readonly disabled?: boolean;
}

function needsGroupSeparator(items: readonly ActionBarItem[], index: number): boolean {
  if (index <= 0) {
    return false;
  }
  const prevGroup = items[index - 1]?.group ?? '';
  const currGroup = items[index]?.group ?? '';
  return prevGroup !== currGroup && (prevGroup !== '' || currGroup !== '');
}

/**
 * Overflow menu (`···`) for items that do not fit on a single ActionBar row.
 */
export function ActionBarOverflowMenu(props: ActionBarOverflowMenuProps): JSX.Element {
  const ctx = useActionBarContext();
  const [local] = splitProps(props, ['items', 'density', 'label', 'disabled']);

  const triggerSizeClass = (): string =>
    local.density === 'sm' ? 'h-control-sm w-6' : 'h-control-md w-7';

  return (
    <DropdownMenuRoot placement="bottom-end">
      <FastTip label={local.label} disabled={local.disabled}>
        <DropdownMenuTrigger
          aria-label={local.label}
          disabled={local.disabled}
          class={cn(
            'inline-flex shrink-0 cursor-pointer items-center justify-center text-muted transition-fast hover:bg-fg/8 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-hidden disabled:cursor-not-allowed disabled:opacity-45',
            ctx.inAttachedGroup()
              ? 'rounded-none border-0 bg-transparent focus-visible:ring-inset'
              : 'rounded-control border border-line bg-panel/60',
            triggerSizeClass(),
          )}
        >
          <span class="i-mdi-dots-horizontal size-4" aria-hidden="true" />
        </DropdownMenuTrigger>
      </FastTip>
      <DropdownMenuContent class="min-w-44">
        <For each={local.items}>
          {(item, index) => (
            <>
              <Show when={needsGroupSeparator(local.items, index())}>
                <DropdownMenuSeparator />
              </Show>
              <Show
                when={item.active !== undefined}
                fallback={
                  <DropdownMenuItem
                    variant={item.variant === 'danger' ? 'destructive' : 'default'}
                    iconClass={item.icon}
                    shortcut={item.shortcut}
                    disabled={item.disabled}
                    onSelect={() => item.onClick()}
                  >
                    {item.label}
                  </DropdownMenuItem>
                }
              >
                <DropdownMenuCheckboxItem
                  checked={item.active === true}
                  iconClass={item.icon}
                  disabled={item.disabled}
                  onChange={() => item.onClick()}
                >
                  {item.label}
                </DropdownMenuCheckboxItem>
              </Show>
            </>
          )}
        </For>
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}
